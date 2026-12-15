package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/backbar-dev/circuit/gateway"
)

func TestStartupWithMissingGatewayVerificationFile(t *testing.T) {
	const child = "REQUESTS_TEST_MISSING_GATEWAY_VERIFICATION"
	if os.Getenv(child) == "1" {
		flag.CommandLine = flag.NewFlagSet(os.Args[0], flag.ExitOnError)
		os.Args = os.Args[:1]
		main()
		return
	}

	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestStartupWithMissingGatewayVerificationFile$")
	cmd.Env = []string{
		child + "=1",
		"PUBLIC_URL=https://requests.example.invalid",
		"GATEWAY_SENDS_TEAM=true",
		"LISTEN_ADDR=127.0.0.1:0",
		"SQLITE_PATH=" + filepath.Join(dir, "requests.db"),
		"SNAPSHOT_PATH=" + filepath.Join(dir, "snapshots", "requests.db"),
		"TMPDIR=" + dir,
		gateway.EnvAssertion + "=enforce",
		gateway.EnvSigningKeysFile + "=" + filepath.Join(dir, "missing.pub"),
	}
	output, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() <= 0 ||
		!bytes.Contains(output, []byte("did not load")) ||
		!bytes.Contains(output, []byte("missing.pub")) {
		t.Fatalf("want startup failure for absent gateway verification file, got %v\n%s", err, output)
	}
	if bytes.Contains(output, []byte(`"state":"ready"`)) {
		t.Fatalf("startup logged ready before rejecting missing gateway verification file\n%s", output)
	}
}
