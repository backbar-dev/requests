# Requests pilot build report

This report records the earlier pilot. See the [current walkthrough](docs/DEMO.md) for the development candidate and its limits. The [South Bay decisions](design-docs/_index.md#decisions) supersede the CSV and delivery descriptions below for this increment. The candidate retains the workspace administrator’s on-screen report. Release review remains separate.

- Started 2026-12-09T23:52:27Z.
- Builder Codex. Coordinator supplies the exact model identity.
- Baseline `1f43cc65df6d33a9a6ac04ec63576e6f33934b51`. Gas `91835e7` plus the reviewed `f059564` standalone-fixture patch, Circuit `v0.29.1`, Go `1.27.4`, sailcloth `v0.3.0`.
- `make doctor` found the Go pin, Git, Make, curl and Docker CLI. The sandbox could not reach the Docker daemon. Mise and k6 were unavailable locally.
- First `make generate` reached the server build and stopped at a duplicate local declaration in the Requests handler. The handler now declares those values once. The next run rejected the single-label SMTP declaration. The manifest omits the destination while mail is disabled.

## Platform dependencies

- Circuit has no role-plus-assignee record condition. Role-wide access would expose other members' requests to the volunteer. The volunteer record operations remain refused pending the shared ownership implementation. An assignment can be recorded in the correct workspace file.
- Circuit's matrix runner rejects `assigned`, reads write postconditions through one `*sql.DB`, and sends no team write binding. The app's design matrix keeps the requested rules. The shared runner and mutation integration remain pending.
- Circuit's transactional mail and event helpers insert into the queue table on the caller's transaction. In file-per-team mode the caller's transaction uses its own team file and the Circuit queue claims from the app database. Status mail remains disabled pending an atomic, file-aware shared queue contract. Circuit also requires a dotted manifest SMTP host while the capture transport requires a single Docker service name or private IP. The noticeboard uses Circuit’s best-effort emitter after a team transaction commits.
- The starter's performance seed and backup paths assume one SQLite file. The Requests data model needs the workspace file and lifecycle tombstones to travel with the shared database. Any dataset or restore run that copies only the shared database omits those records.

## Provisional decisions

The decisions in [design-docs/_index.md](design-docs/_index.md), record comments in [backbar.yaml](backbar.yaml), and the [access matrix](design-docs/access-matrix.md) describe the unattended choices and the volunteer confirmation navigation ambiguity. The two hard provisional decisions block publication and deployment. [STRINGS.md](STRINGS.md) is for owner review.

## What was implemented and checked

- Signed member submission, owner-scoped inbox and conversation, plain and htmx comments, valid state transitions and sender-only confirmation.
- Administrator club inbox, assignment destination, priority and category, isolated notes, unresolved report and streaming CSV with spreadsheet-formula protection.
- Workspace file storage, coordinator lifecycle, fixed fictional club history, framing and footer contract, and the post-commit best-effort noticeboard contract.
- Tests drove the real router, signed identity assertions and temporary SQLite files. They covered cross-team and same-team refusals, htmx fragments, request text escaping, unsafe origin and stale team binding, forged owner input, invalid status moves, CSV scoping, noticeboard payloads, authorised expiry and repeat expiry. The expiry test checked that a second workspace and fixed history survived.
- The small-screen layout uses the existing sailcloth shell. Its page list and App-specific k6 requests are prepared for the coordinator's browser and load runs. No browser, load, full CI, gateway or deployment result is claimed here.

## Commands run

1. `make doctor` exited 2 because the Docker daemon was unavailable locally.
2. `make generate` succeeded after the two issues above were fixed.
3. `go test -tags kittest ./internal/web ./internal/store -run 'Test(RequestsWorkflow|PublicPages|NativeShell|NativeMastheadBand|NativeWeight|PaginationAndFormulaProtection|MigrationsKeepData|ReadyOnceOpened|NoticeboardContainsOnlyApprovedKeys|WorkspaceExpiryKeepsOtherWorkspaceAndHistory)$'` passed.
4. The offline version-suffixed `go run github.com/backbar-dev/circuit/cmd/kitlint@v0.29.1 all .` could not load module deprecation metadata with `GOPROXY=off`. Running the same pinned dependency with `go run github.com/backbar-dev/circuit/cmd/kitlint all .` passed after restoring design front matter and removing the starter's extra SQLite opens. It warned about the provisional decisions and could not compare the release against Machine's online declaration.
5. `go run -tags perf,kitseed ./cmd/seed -size 10k` exited 1 with the workspace dataset installation blocker.
6. `PERF_HARNESS=1 go test -tags kittest ./internal/web -run '^TestQueryPlans$'` reported the lack of file-backed query capture, with a failing outcome.
7. `git diff --check` passed.

The local commands used the cached Go 1.27.4 toolchain and offline module resolution. The coordinator runs the heavier checks in the disposable drillbox.

## Remaining coverage

The volunteer's assigned record reads, comments and progress are intentionally refused pending the shared authorization condition. The application still accepts a volunteer's own request and checks that any confirmation is from the original sender. The resolved, unassigned volunteer navigation case has no approved path. Captured status mail is disabled and undeclared. The design matrix is explicit, but its executable test and ownership mutation evidence are blocked by the pinned runner's file-backed and assigned-record limitations. The targeted integration checks are not a replacement for that runner. The pinned performance harness copies only the app database and the query-plan tools cannot instrument the workspace files. Both seeded performance preparation and explicitly requested query-plan evidence now report the blocker. The template snapshot covers the shared app file only.

Checkpoint prepared 2026-12-10T00:10:09Z.
