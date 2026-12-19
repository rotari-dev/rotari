package coordination

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// A job that finishes after its coordinator stopped is judged by readers as
// the run would have judged it: its declared outputs decide its result in
// every view and for retry, not the missing verdict record.
func TestOutputsOfJobsFinishingAfterTheCoordinatorAreJudged(t *testing.T) {
	covers(t, "RUN-46", "RUN-33", "CLI-51")
	e := support.NewEnv(t)
	t.Cleanup(func() { support.KillStrays(t, e.Root) })
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(filepath.Join(work, "results"), 0o700); err != nil {
		t.Fatal(err)
	}
	release := filepath.Join(e.Root, "release")
	wait := fmt.Sprintf("while [ ! -f %q ]; do sleep 0.1; done; ", release)
	in := e.In(work)
	in.MustRotari("add", "-p", "p", "--job-name", "writes", "--require-written", "results/out.txt",
		"--", "sh", "-c", wait+"echo ran >> ../writes-ran; echo ok > results/out.txt")
	in.MustRotari("add", "-p", "p", "--job-name", "misses", "--require-written", "results/never.txt",
		"--", "sh", "-c", wait+"echo ran >> ../misses-ran")
	in.MustRotari("run", "-p", "p", "--async", "--quiet", "--local-concurrency", "2")
	runID := e.LastRunID("p")
	runDir := filepath.Join(e.Base, "projects", "p", "runs", runID)
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		out := e.MustRotari("jobs", "--basedir", e.Base, "p", "--format", "%s").Stdout
		return strings.Count(out, "running") == 2, out
	})
	stopNoticeCoordinator(t, runDir, syscall.SIGKILL)
	// The lineage of the run says why it is interrupted and how to recover.
	stopped := e.MustRotari("lineage", "-p", "p", runID).Stdout
	for _, want := range []string{"Lifecycle: interrupted", "Coordinator: coordinator stop reason was not recorded; 0 jobs never submitted, 2 running", "rotari unlock"} {
		if !strings.Contains(stopped, want) {
			t.Errorf("lineage of the interrupted run omits %q:\n%s", want, stopped)
		}
	}
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	type shownJob struct {
		JobID  string `json:"job_id"`
		Status string `json:"status"`
		Result struct {
			ExitCode               int      `json:"exit_code"`
			Error                  string   `json:"error"`
			RequiredWrittenMissing []string `json:"required_written_missing"`
		} `json:"result"`
	}
	var shown struct {
		Lifecycle string     `json:"lifecycle"`
		Jobs      []shownJob `json:"jobs"`
	}
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		out := e.MustRotari("show", "-r", runID, "--json").Stdout
		shown.Jobs = nil
		if err := json.Unmarshal([]byte(out), &shown); err != nil {
			return false, err.Error()
		}
		for _, job := range shown.Jobs {
			if job.Status != "success" && job.Status != "failed" {
				return false, out
			}
		}
		return len(shown.Jobs) == 2, out
	})
	if _, err := os.Stat(filepath.Join(runDir, "summary.json")); !os.IsNotExist(err) {
		t.Fatalf("the stopped coordinator wrote a summary (stat: %v)", err)
	}
	byStatus := map[string]shownJob{}
	for _, job := range shown.Jobs {
		byStatus[job.Status] = job
	}
	succeeded, failed := byStatus["success"], byStatus["failed"]
	if shown.Lifecycle != "interrupted" || succeeded.JobID == "" || failed.JobID == "" || succeeded.Result.ExitCode != 0 ||
		succeeded.Result.Error != "" || len(succeeded.Result.RequiredWrittenMissing) != 0 ||
		failed.Result.Error != "required output missing: results/never.txt" ||
		strings.Join(failed.Result.RequiredWrittenMissing, ",") != "results/never.txt" {
		t.Fatalf("show --json did not judge the jobs that finished unjudged: %+v", shown)
	}
	for _, attempt := range []string{succeeded.JobID, failed.JobID} {
		matches, _ := filepath.Glob(filepath.Join(runDir, attempt, "attempts", "*", "output_check.json"))
		if len(matches) != 0 {
			t.Fatalf("a reader recorded a verdict: %v", matches)
		}
	}

	text := e.MustRotari("show", "-r", runID).Stdout
	for _, want := range []string{"writes  success", "misses  failed", "required output missing: results/never.txt"} {
		if !strings.Contains(text, want) {
			t.Errorf("show omits %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "could not be verified") {
		t.Errorf("show still reports an unverified output:\n%s", text)
	}
	var lineage struct {
		Counts struct {
			Succeeded int `json:"succeeded"`
			Failed    int `json:"failed"`
		} `json:"counts"`
		Failures []struct {
			Kind string `json:"kind"`
		} `json:"failures"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("lineage", "-p", "p", runID, "--json").Stdout), &lineage); err != nil {
		t.Fatal(err)
	}
	if lineage.Counts.Succeeded != 1 || lineage.Counts.Failed != 1 || len(lineage.Failures) != 1 || lineage.Failures[0].Kind != "missing_written" {
		t.Fatalf("lineage disagrees with show: %+v", lineage)
	}
	artifacts := e.MustRotari("show", "-r", runID, "-j", failed.JobID, "--artifacts").Stdout
	if !strings.Contains(artifacts, "required output missing: results/never.txt") {
		t.Fatalf("artifact listing omits the judged miss:\n%s", artifacts)
	}

	baseURL := e.StartWeb()
	web := e.HTTPGet(baseURL + "/api/run?project_name=p&run_id=" + runID)
	var webRun struct {
		Jobs []struct {
			ID              string `json:"id"`
			ExecutionStatus string `json:"execution_status"`
		} `json:"jobs"`
	}
	if web.Status != 200 || json.Unmarshal([]byte(web.Body), &webRun) != nil || len(webRun.Jobs) != 2 {
		t.Fatalf("Web run: %+v", web)
	}
	for _, job := range webRun.Jobs {
		want := map[string]string{succeeded.JobID: "success", failed.JobID: "failed"}[job.ID]
		if job.ExecutionStatus != want {
			t.Errorf("Web job %s = %q, want %q", job.ID, job.ExecutionStatus, want)
		}
	}

	e.MustRotari("unlock", "-p", "p", "-r", runID)
	if retry := in.Rotari("retry", "-p", "p", "--local-concurrency", "1"); retry.Code != 1 {
		t.Fatalf("retry of the job that still misses its output: %s", retry)
	}
	for name, want := range map[string]string{"writes-ran": "ran\n", "misses-ran": "ran\nran\n"} {
		if data, err := os.ReadFile(filepath.Join(e.Root, name)); err != nil || string(data) != want {
			t.Errorf("%s = %q (%v), want %q: retry must rerun only the job missing its output", name, data, err, want)
		}
	}
}
