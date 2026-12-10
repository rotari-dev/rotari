package coordination

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestTransientSubmitFailuresAreRetried submits Slurm jobs while sbatch
// cannot read its configuration, and while PATH names an sbatch it cannot
// reach. The first succeeds on a retry; the second runs out of retries and
// fails with an error that says so and how to allow more.
func TestTransientSubmitFailuresAreRetried(t *testing.T) {
	covers(t, "COORD-8")
	t.Run("unreadable configuration", func(t *testing.T) {
		bin, failed := t.TempDir(), filepath.Join(t.TempDir(), "failed-once")
		for name, script := range map[string]string{
			"sbatch": fmt.Sprintf("#!/bin/sh\nif [ ! -e %[1]q ]; then\n    : > %[1]q\n    echo 'sbatch: error: Invalid user for SlurmUser slurm, ignored' >&2\n    echo 'sbatch: fatal: Unable to process configuration file' >&2\n    exit 1\nfi\necho 12345\n", failed),
			"squeue": "#!/bin/sh\n",
			"sacct":  "#!/bin/sh\necho 'COMPLETED|0:0'\n",
		} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		e.MustRotari("add", "-p", "s", "-e", "slurm", "--", "true")
		e.MustRotari("run", "-p", "s", "--quiet")
		if _, err := os.Stat(failed); err != nil {
			t.Fatalf("sbatch never failed: %v", err)
		}
	})
	t.Run("unreachable sbatch", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "bin")
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, tool := range []string{"sh", "true"} {
			found, err := exec.LookPath(tool)
			if err != nil {
				t.Skipf("%s not found: %v", tool, err)
			}
			if err := os.Symlink(found, filepath.Join(path, tool)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(filepath.Join(t.TempDir(), "unmounted", "sbatch"), filepath.Join(path, "sbatch")); err != nil {
			t.Fatal(err)
		}
		e := support.NewEnv(t).WithVar("PATH", path)
		job := support.AddedJobID(t, e.MustRotari("add", "-p", "s", "-e", "slurm", "--", "true"))
		if r := e.RotariRun("run", "-p", "s", "--quiet", "--slurm-submit-retry-limit", "1"); r.Code == 0 {
			t.Fatalf("a slurm job ran without a reachable sbatch: %s", r)
		}
		out := e.MustRotari("show", "-p", "s", "--run-id", "latest", "--job-id", job).Stdout
		for _, want := range []string{"still failing after 1 retries", "--slurm-submit-retry-limit", "Scheduler submission failed"} {
			if !strings.Contains(out, want) {
				t.Errorf("show of the failed job lacks %q:\n%s", want, out)
			}
		}
	})
}
