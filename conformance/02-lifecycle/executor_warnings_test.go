package lifecycle

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestSchedulerSubmissionRetryIsARunWarning checks that a scheduler
// submission the executor retries after a transient failure is one of the
// run's warnings, which show lists, also for a run started in the
// background, whose supervisor's output nobody reads.
func TestSchedulerSubmissionRetryIsARunWarning(t *testing.T) {
	covers(t, "RUN-36")
	dir := t.TempDir()
	bin := writeFakeSlurm(t, dir, "#!/bin/sh\n", "#!/bin/sh\necho 'COMPLETED|0:0'\n")
	// The first submission fails as an unreachable controller does.
	flaky := fmt.Sprintf(`#!/bin/sh
if [ ! -f %[1]q/failed-once ]; then
  touch %[1]q/failed-once
  echo 'sbatch: error: Batch job submission failed: Unable to contact slurm controller (connect failure)' >&2
  exit 1
fi
exec %[2]q "$@"
`, dir, filepath.Join(bin, "sbatch-real"))
	if err := os.Rename(filepath.Join(bin, "sbatch"), filepath.Join(bin, "sbatch-real")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "sbatch"), []byte(flaky), 0o755); err != nil {
		t.Fatal(err)
	}
	e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	e.MustRotari("add", "-p", "p", "-e", "slurm", "--", "true")
	e.MustRotari("run", "-p", "p", "--quiet", "--async")
	e.MustRotari("wait", "-p", "p", "--timeout", "60s")
	shown := e.MustRotari("show", "-p", "p").Stdout
	if !strings.Contains(shown, "Warnings: 1") || !strings.Contains(shown, "slurm submission failed; retry 1/") || !strings.Contains(shown, "Unable to contact slurm controller") {
		t.Fatalf("show does not list the submission retry as a run warning:\n%s", shown)
	}
}
