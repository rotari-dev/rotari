package interfaces

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestLiveFailureNamesItsError runs a Slurm job that sbatch rejects and a
// local job that exits non-zero: the block run prints as the first fails
// says why, on one line, and the second's, which has no error beyond its
// exit code, has no such line.
func TestLiveFailureNamesItsError(t *testing.T) {
	covers(t, "CLI-19")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "sbatch"), []byte("#!/bin/sh\necho 'sbatch: error: invalid partition specified: nope' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	failure := func(project string) string {
		t.Helper()
		output := e.RotariRun("run", "-p", project).Stdout
		_, block, found := strings.Cut(output, "Job failed:\n")
		block, _, ended := strings.Cut(block, "  Show output:\n")
		if !found || !ended {
			t.Fatalf("run printed no failure block:\n%s", output)
		}
		return block
	}
	e.MustRotari("add", "-p", "rejected", "-e", "slurm", "--", "true")
	block := failure("rejected")
	_, line, found := strings.Cut(block, "  Error: ")
	if !found || !strings.Contains(line, "invalid partition specified: nope") || strings.Count(line, "\n") != 1 {
		t.Errorf("the failure block does not give the submission error on one line:\n%s", block)
	}
	e.MustRotari("add", "-p", "exits", "--", "false")
	if block := failure("exits"); strings.Contains(block, "Error:") {
		t.Errorf("a plain non-zero exit has an error line:\n%s", block)
	}
}
