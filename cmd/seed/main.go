//go:build perf && (kitseed || kittest)

// Command seed reports the current file-per-workspace dataset limitation.
// The pinned performance harness moves only a shared app.db into its run
// directory. Advertising a populated dataset this way would measure an
// empty workspace and label it as seeded.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "Requests seed data needs a performance harness that installs the workspace files alongside app.db.")
	os.Exit(1)
}
