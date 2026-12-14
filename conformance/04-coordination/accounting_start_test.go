package coordination

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// hungSlurm puts sbatch, squeue, and sacct on PATH for a node that hangs
// after the wrapper starts: sbatch writes only the wrapper's running record,
// on host gpu-hung, and the job then leaves the queue with sacct reporting it
// cancelled, so only accounting can resolve it.
func hungSlurm(t *testing.T, dir string) string {
	t.Helper()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	scripts := map[string]string{
		"sbatch": `#!/bin/sh
for script; do :; done
eval "$(grep '^status_path=' "$script")"
printf '{"phase":"running","hosts":["gpu-hung"],"started_at":"2026-01-02T03:04:05Z"}\n' > "$status_path"
echo 100001
`,
		"squeue": "#!/bin/sh\n",
		"sacct":  "#!/bin/sh\necho 'CANCELLED by 0|0:15|allocation-host|1'\n",
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

// TestAccountingResultKeepsTheWrapperStart resolves a Slurm job whose node
// hung from accounting: the attempt still names the host and start its
// wrapper recorded, so --filter-host and --filter-started-before select it
// and `show -j` lists the host (DUR-10).
func TestAccountingResultKeepsTheWrapperStart(t *testing.T) {
	covers(t, "DUR-10")
	dir := t.TempDir()
	e := support.NewEnv(t).WithVar("PATH", hungSlurm(t, dir)+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "hung"
	jobID := support.AddedJobID(t, e.MustRotari("add", "-p", project, "-e", "slurm", "--", "train"))
	other := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--", "true"))
	if r := e.Rotari("run", "-p", project, "--quiet"); r.Code == 0 {
		t.Fatalf("a job slurm cancelled succeeded: %s", r)
	}
	for _, filter := range [][]string{{"--filter-host", "gpu-hung"}, {"--filter-started-before", "2026-02-01T00:00:00Z"}} {
		args := append([]string{"show", "-p", project}, filter...)
		if shown := e.MustRotari(args...).Stdout; !strings.Contains(shown, jobID) || strings.Contains(shown, other) {
			t.Errorf("show %s should select only the job its wrapper started on gpu-hung:\n%s", strings.Join(filter, " "), shown)
		}
	}
	if shown := e.MustRotari("show", "-p", project, "-j", jobID).Stdout; !strings.Contains(shown, "Hosts: gpu-hung") || strings.Contains(shown, "Failed at startup") {
		t.Errorf("show -j does not name the host:\n%s", shown)
	}
}
