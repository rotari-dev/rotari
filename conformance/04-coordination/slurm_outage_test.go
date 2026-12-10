package coordination

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestSlurmQueueOutageDoesNotFailRunningJob(t *testing.T) {
	covers(t, "DUR-11")
	e := support.NewEnv(t)
	bin := filepath.Join(e.Root, "scheduler-bin")
	fake := filepath.Join(e.Root, "fake-scheduler")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(fake, 0o755); err != nil {
		t.Fatal(err)
	}
	writeSchedulerCommand := func(name, script string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	done := filepath.Join(fake, "done")
	outage := filepath.Join(fake, "outage")
	writeSchedulerCommand("sbatch", fmt.Sprintf(`wrapper=""
for arg in "$@"; do case "$arg" in --output=*|--error=*) ;; *) wrapper="$arg" ;; esac; done
status="${wrapper%%/*}/status.json"
(sleep 100; printf '%%s\n' '{"phase":"finished","hosts":["fake-node"],"exit_code":0,"started_at":"2026-12-11T00:00:00Z","finished_at":"2026-12-11T00:01:40Z"}' > "$status"; : > %q) >/dev/null 2>&1 &
echo 12345
`, done))
	writeSchedulerCommand("squeue", fmt.Sprintf(`if [ -e %q ]; then : > %q; echo 'squeue: fatal: Unable to process configuration file' >&2; exit 1; fi
if [ ! -e %q ]; then echo RUNNING; fi
`, outage, filepath.Join(fake, "squeue-failed"), done))
	writeSchedulerCommand("sacct", fmt.Sprintf(`if [ -e %q ]; then : > %q; echo 'sacct: fatal: Unable to process configuration file' >&2; exit 1; fi
if [ -e %q ]; then echo 'COMPLETED|0:0'; else echo 'RUNNING|0:0'; fi
`, outage, filepath.Join(fake, "sacct-failed"), done))
	e.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	project := "slurm-outage"
	e.MustRotari("add", "-p", project, "-e", "slurm", "--", "true")
	if result := e.Rotari("run", "-p", project, "--async", "--quiet"); result.Code != 0 {
		t.Fatalf("run --async: %s", result)
	}
	time.Sleep(3 * time.Second)
	if err := os.WriteFile(outage, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(90 * time.Second)
	for _, name := range []string{"squeue-failed", "sacct-failed"} {
		if _, err := os.Stat(filepath.Join(fake, name)); err != nil {
			t.Fatalf("%s was not queried during the outage: %v", name, err)
		}
	}
	var jobs []struct {
		State string `json:"state"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("jobs", project, "--json").Stdout), &jobs); err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || !strings.HasPrefix(jobs[0].State, "running") {
		t.Fatalf("job state after queue failure outlasted the accounting wait = %+v, want running", jobs)
	}
	if err := os.Remove(outage); err != nil {
		t.Fatal(err)
	}
	waited := e.Rotari("wait", project, "--timeout", "30s")
	if waited.Code != 0 || !strings.Contains(waited.Stdout, "succeeded 1, failed 0") {
		t.Fatalf("wait after scheduler recovery: %s", waited)
	}
}
