#!/usr/bin/env bash
# ci.sh — run, on this computer, every check the app's CI runs (make ci).
#
# It runs the checks in the order CI does and stops at the first failure.
# Checks that need Docker (gitleaks, the image, the locked-down probe,
# kitgate and the standalone profile) are skipped, with a message, when Docker is not running; CI still
# runs them. kitmutate runs only when backbar.yaml declares records, and takes a
# minute or two, so set SKIP_MUTATE=1 to leave it out.
set -euo pipefail

# The published image stays on loopback. Only its local test port is configurable.
smoke_http_port=${CI_SMOKE_HTTP_PORT-18080}
if [[ "$smoke_http_port" =~ ^0*([1-9][0-9]{0,4})$ ]] && (( BASH_REMATCH[1] <= 65535 )); then
  smoke_http_port=${BASH_REMATCH[1]}
else
  echo "CI_SMOKE_HTTP_PORT must be a decimal port between 1 and 65535" >&2
  exit 1
fi
probe_url="http://127.0.0.1:$smoke_http_port"

cd "$(dirname "$0")/.."

KIT=github.com/backbar-dev/circuit
KIT_VERSION="$(go list -m -f '{{.Version}}' "$KIT")"
# Every tool runs with the toolchain go.mod names, as CI does.
GOTOOLCHAIN="$(go env GOVERSION)"
export GOTOOLCHAIN
# The gitleaks image CI uses (app-ci.yml); change them together.
GITLEAKS="zricethezav/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f"

step() { printf '\n== %s\n' "$*"; }
skipped=()
skip() { skipped+=("$1"); printf 'skipped: %s\n' "$1"; }

step "Lint: formatting, staticcheck, govulncheck and kitlint"
make lint

step "Tests with the race detector"
go vet ./...
PERF_HARNESS=1 go test -tags kittest -race -count=1 ./...

step "Check the embedded declaration and registered routes"
go test -count=1 -run '^(TestEmbeddedManifest|TestDeclaredRoutes)$' . ./internal/web

step "The previous release on this release's migrations (kitcompat)"
if git rev-parse --verify --quiet "origin/main^{commit}" >/dev/null; then
  go run "$KIT/cmd/kitcompat@$KIT_VERSION" -base origin/main .
else
  skip "kitcompat (there is no origin/main to compare with)"
fi

step "Generated files match a fresh generation"
if ! make check-generated; then
  echo "The generated files above differ. Run make generate, check the diff and commit it." >&2
  exit 1
fi

if docker info >/dev/null 2>&1; then
  step "Secrets in the history (gitleaks)"
  docker run --rm -v "$PWD:/repo:ro" "$GITLEAKS" detect --source /repo --no-banner --redact

  step "Build the image"
  # Never use a shared container, volume name or image tag. A failed run
  # must be able to clean up its own resources without disturbing another.
  work="$(mktemp -d)"
  image="app:ci-${work##*/}"
  id=
  cleanup() {
    if [[ -n "$id" ]]; then docker rm -fv "$id" >/dev/null 2>&1 || true; fi
    docker image rm "$image" >/dev/null 2>&1 || true
    rm -f "$work/bin"
    rmdir "$work"
  }
  trap cleanup EXIT
  docker build -t "$image" .
  locked=(--read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges:true
          --memory 256m --pids-limit 128 -v /data -e PUBLIC_URL=https://app.example.org)
  # The probe connects from outside the trusted address.
  id="$(docker create "${locked[@]}" -e BACKBAR_PROXY_ADDRESS=192.0.2.1 \
    -p "127.0.0.1:$smoke_http_port:8080" "$image")"
  docker cp "$id:/app" "$work/bin"
  if grep -q 'kit_dev_identity' "$work/bin"; then
    echo "The image was built with the dev tag." >&2
    exit 1
  fi

  step "Run the image locked down and probe it"
  docker start "$id" >/dev/null
  for _ in $(seq 1 30); do docker exec "$id" /app -healthcheck >/dev/null 2>&1 && break; sleep 1; done
  docker exec "$id" /app -healthcheck
  user="$(docker inspect -f '{{.Config.User}}' "$id")"
  case "$user" in ""|0|root|0:*|root:*) echo "The image runs as root." >&2; exit 1 ;; esac
  code() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
  test "$(code "$probe_url/dev/identity")" = 404 || { echo "/dev/identity is served by the image." >&2; exit 1; }
  routes="$(docker exec "$id" /app -routes)"
  paths="$(awk '$3 != "public" && $1 == "GET" && $2 !~ /[{]/ {print $2}' <<< "$routes")"
  grep -Fxq /requests <<< "$paths" || { echo "Missing protected GET /requests." >&2; exit 1; }
  while IFS= read -r path; do
    got="$(code -H 'Remote-Email: x@example.org' -H 'Remote-Email: y@example.org' -H 'Remote-Groups: admin' "$probe_url$path")"
    test "$got" = 401 || { echo "GET $path with repeated identity headers answered $got" >&2; exit 1; }
  done <<< "$paths"
  docker rm -fv "$id" >/dev/null
  id=

  # A second, empty volume rules out startup failure from another app's data.
  id="$(docker create "${locked[@]}" "$image")"
  docker start "$id" >/dev/null
  for _ in $(seq 1 60); do
    [ "$(docker inspect -f '{{.State.Running}}' "$id")" = false ] && break
    sleep 1
  done
  state="$(docker inspect -f '{{.State.Running}} {{.State.ExitCode}}' "$id")"
  [[ "$state" =~ ^false\ [1-9][0-9]*$ ]] || {
    echo "The app started with a protected route and no BACKBAR_PROXY_ADDRESS." >&2; exit 1; }
  logs="$(docker logs "$id" 2>&1)"
  grep -q 'BACKBAR_PROXY_ADDRESS is not set' <<< "$logs" || {
    echo "The app without BACKBAR_PROXY_ADDRESS stopped without naming it." >&2; exit 1; }
  docker rm -fv "$id" >/dev/null
  id=

  step "Access rules through the real gateway (kitgate)"
  go run "$KIT/cmd/kitgate@$KIT_VERSION" -image "$image"

  step "The standalone profile, behind Caddy and Authelia without the platform"
  scripts/standalone-check.sh "$image"
else
  skip "gitleaks, the image build, the locked-down probe, kitgate and the standalone profile (Docker is not running)"
fi

if [[ "${SKIP_MUTATE:-}" == 1 ]]; then
  skip "kitmutate (SKIP_MUTATE=1 was set)"
elif grep -Eq '^[[:space:]]*records:' backbar.yaml; then
  step "The access matrix catches a missing check on every table and operation (kitmutate -ops)"
  go run "$KIT/cmd/kitmutate@$KIT_VERSION" -ops .
fi

echo
if [[ ${#skipped[@]} -gt 0 ]]; then
  echo "Every check that ran here passed. These were skipped here, and CI still runs them:"
  printf '  - %s\n' "${skipped[@]}"
else
  echo "Every check CI runs passed."
fi
