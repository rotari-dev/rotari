package coordination

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestTransientSubmitFailuresAreRetried submits Slurm jobs while sbatch
// cannot read its configuration, and while PATH names an sbatch it cannot
// reach. The first succeeds on a retry; the second runs out of retries and
// fails with an error that says so and how to allow more.
func TestTransientSubmitFailuresAreRetried(t *testing.T) {
	covers(t, "COORD-8")
	t.Run("unreadable configuration", func(t *testing.T) {
		for _, async := range []bool{false, true} {
			for _, array := range []bool{false, true} {
				t.Run(fmt.Sprintf("async=%t/array=%t", async, array), func(t *testing.T) {
					testSubmissionFailureLog(t, async, array)
				})
			}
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

func testSubmissionFailureLog(t *testing.T, async, array bool) {
	t.Helper()
	type submissionEvent struct {
		At         string `json:"at"`
		Query      string `json:"query"`
		State      string `json:"state"`
		Attempt    int    `json:"attempt"`
		RetryLimit int    `json:"retry_limit"`
		Delay      string `json:"delay"`
		Error      string `json:"error"`
	}
	bin, failed := t.TempDir(), filepath.Join(t.TempDir(), "failed-once")
	for name, script := range map[string]string{
		"sbatch": fmt.Sprintf("#!/bin/sh\nif [ ! -e %[1]q ]; then\n    : > %[1]q\n    echo 'sbatch: error: Invalid user for SlurmUser slurm, ignored' >&2\n    echo 'sbatch: fatal: Unable to process configuration file' >&2\n    exit 1\nfi\nif [ ! -e %[1]q.twice ]; then\n    : > %[1]q.twice\n    echo 'sbatch: error: controller unavailable' >&2\n    exit 1\nfi\necho 12345\n", failed),
		"squeue": "#!/bin/sh\n",
		"sacct":  "#!/bin/sh\necho 'COMPLETED|0:0'\n",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	add := []string{"add", "-p", "s", "-e", "slurm"}
	if array {
		add = append(add, "--array", "1-2")
	}
	e.MustRotari(append(add, "--", "true")...)
	run := []string{"run", "-p", "s"}
	if async {
		run = append(run, "--async", "--quiet")
	}
	e.MustRotari(run...)
	if async {
		e.MustRotari("wait", "s", "--quiet")
	}
	if _, err := os.Stat(failed); err != nil {
		t.Fatalf("sbatch never failed: %v", err)
	}
	var shown struct {
		RunID   string `json:"run_id"`
		Summary struct {
			Results []struct {
				ID        string `json:"id"`
				AttemptID string `json:"attempt_id"`
				ExitCode  int    `json:"exit_code"`
			} `json:"results"`
		} `json:"summary"`
	}
	out := e.MustRotari("show", "-p", "s", "--json").Stdout
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatal(err)
	}
	wantJobs := 1
	if array {
		wantJobs = 2
	}
	if len(shown.Summary.Results) != wantJobs {
		t.Fatalf("want %d successful jobs: %s", wantJobs, out)
	}
	for _, result := range shown.Summary.Results {
		if result.ExitCode != 0 {
			t.Fatalf("retry changed the final result: %s", out)
		}
		path := filepath.Join(e.Base, "projects", "s", "runs", shown.RunID, result.ID, "attempts", result.AttemptID, "scheduler_events.jsonl")
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var failures []submissionEvent
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			var event submissionEvent
			if err := json.Unmarshal([]byte(line), &event); err != nil {
				t.Fatal(err)
			}
			if event.Query == "submit" {
				failures = append(failures, event)
			}
		}
		if len(failures) != 2 {
			t.Fatalf("submission failure history was lost after a successful retry:\n%s", data)
		}
		for i, want := range []string{"sbatch: fatal: Unable to process configuration file", "sbatch: error: controller unavailable"} {
			event := failures[i]
			if _, err := time.Parse(time.RFC3339, event.At); err != nil {
				t.Errorf("invalid submission timestamp: %+v", event)
			}
			if delay, err := time.ParseDuration(event.Delay); err != nil || delay <= 0 {
				t.Errorf("missing retry delay: %+v", event)
			}
			if event.State != "retrying" || event.Attempt != i+1 || event.RetryLimit != 6 || !strings.Contains(event.Error, want) {
				t.Errorf("missing retry context or failure %q: %+v", want, event)
			}
		}
	}
	report := e.MustRotari("bug-report", "-p", "s", "--job-id", shown.Summary.Results[0].AttemptID).Stdout
	for _, want := range []string{"Unable to process configuration file", "controller unavailable"} {
		if !strings.Contains(report, want) {
			t.Errorf("bug-report lost recovered submission failure %q:\n%s", want, report)
		}
	}
}
