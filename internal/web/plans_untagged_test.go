//go:build !kittest

package web

import (
	"os"
	"testing"
)

// Preserve an explicit failure for callers of the plan check that omit the
// observation build tag. A successful "no tests to run" would hide the gap.
func TestQueryPlans(t *testing.T) {
	if os.Getenv("PERF_HARNESS") != "1" {
		t.Skip("set PERF_HARNESS=1 and build with -tags kittest to observe signed journeys")
	}
	t.Fatal("Requests query observation requires go test -tags kittest")
}
