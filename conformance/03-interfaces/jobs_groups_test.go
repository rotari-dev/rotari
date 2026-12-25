package interfaces

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestJobsShowsStateGroupsAndFailureCauses checks `rotari jobs --show`, the
// failed jobs' cause and follow-up in --json and the --failed table, and
// that one unreadable state directory is named while the rest is listed.
func TestJobsShowsStateGroupsAndFailureCauses(t *testing.T) {
	covers(t, "CLI-56")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	// The retry fails the job again, so the first failure has a follow-up.
	if result := e.Rotari("retry", "-p", run.Project, "--quiet"); result.Code == 0 {
		t.Fatalf("retry of a failing job should fail: %s", result)
	}
	retryRun := e.LastRunID(run.Project)
	if retryRun == run.RunID {
		t.Fatal("retry made no run")
	}

	type listed struct {
		RunID        string `json:"run_id"`
		JobID        string `json:"job_id"`
		State        string `json:"state"`
		FailureCause *struct {
			Kind string `json:"kind"`
			Name string `json:"name"`
		} `json:"failure_cause"`
		Followup *struct {
			State       string `json:"state"`
			LatestRunID string `json:"latest_run_id"`
		} `json:"followup"`
	}
	list := func(args ...string) []listed {
		t.Helper()
		output := e.MustRotari(append([]string{"jobs", "--basedir", e.Base, "--json"}, args...)...).Stdout
		var jobs []listed
		if err := json.Unmarshal([]byte(output), &jobs); err != nil {
			t.Fatalf("jobs JSON is invalid: %v\n%s", err, output)
		}
		return jobs
	}

	failed := list("--show", "failed")
	if len(failed) != 2 {
		t.Fatalf("--show failed = %+v, want the failure and its retry", failed)
	}
	for _, job := range failed {
		if job.FailureCause == nil || job.FailureCause.Kind != "error" || job.Followup == nil {
			t.Fatalf("failed job %+v has no cause or follow-up", job)
		}
		want, wantRun := "still_failing", job.RunID
		if job.RunID == run.RunID {
			want, wantRun = "failed_again", retryRun
		}
		if job.Followup.State != want || job.Followup.LatestRunID != wantRun {
			t.Errorf("follow-up of %s/%s = %+v, want %s in %s", job.RunID, job.JobID, *job.Followup, want, wantRun)
		}
	}
	if jobs := list("--show", "succeeded"); len(jobs) == 0 || jobs[0].FailureCause != nil || jobs[0].Followup != nil {
		t.Errorf("--show succeeded = %+v, want the successful job without a cause", jobs)
	}
	if jobs := list("--show", "running"); len(jobs) != 0 {
		t.Errorf("--show running = %+v, want none", jobs)
	}
	// The retry carried the successful job on, so each run lists both.
	if jobs := list("--show", "failed,succeeded"); len(jobs) != 4 {
		t.Errorf("--show failed,succeeded = %+v, want both jobs of both runs", jobs)
	}
	for _, bad := range []string{"done", "", "failed,failed"} {
		if result := e.Rotari("jobs", "--basedir", e.Base, "--show", bad); result.Code == 0 || !strings.Contains(result.Stderr, "--show") {
			t.Errorf("--show %q: %s, want refused", bad, result)
		}
	}

	table := e.MustRotari("jobs", "--basedir", e.Base, "--failed", "--wide").Stdout
	for _, want := range []string{"CAUSE", "SINCE", "error", "still failing", "failed again in " + retryRun} {
		if !strings.Contains(table, want) {
			t.Errorf("--failed table lacks %q:\n%s", want, table)
		}
	}
	if table := e.MustRotari("jobs", "--basedir", e.Base, "--wide").Stdout; strings.Contains(table, "CAUSE") {
		t.Errorf("the default table has CAUSE:\n%s", table)
	}

	// One registered state directory that cannot be read is named; the
	// others are still listed. Alone, it fails the command.
	broken := filepath.Join(e.Root, "broken-basedir")
	e.MustRotari("basedirs", "create", broken)
	if err := os.MkdirAll(filepath.Join(broken, "projects", "q"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "projects", "q", "runs"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	result := e.MustRotari("jobs", "--json", "--show", "failed")
	if !strings.Contains(result.Stderr, broken) || !strings.Contains(result.Stdout, run.RunID) {
		t.Errorf("jobs with an unreadable state directory: %s, want it named and the rest listed", result)
	}
	if result := e.Rotari("jobs", "--basedir", broken); result.Code == 0 || !strings.Contains(result.Stderr, broken) {
		t.Errorf("jobs of the unreadable state directory alone: %s, want a failure naming it", result)
	}
}

// TestJobsNamesAnUnreadableRunAndKeepsFailedAgain checks that a job a retry
// failed again stays failed_again after a newer run that only carries that
// failure on, and that a run whose job list cannot be read is named while the
// other runs are listed.
func TestJobsNamesAnUnreadableRunAndKeepsFailedAgain(t *testing.T) {
	covers(t, "CLI-56")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	if result := e.Rotari("retry", "-p", run.Project, "--quiet"); result.Code == 0 {
		t.Fatalf("retry of a failing job should fail: %s", result)
	}
	retryRun := e.LastRunID(run.Project)
	// Running only the successful job again carries the failure on.
	e.Rotari("retry", "-p", run.Project, "--job-id", run.OKJob, "--quiet")
	carryingRun := e.LastRunID(run.Project)
	if carryingRun == retryRun {
		t.Fatal("the second retry made no run")
	}

	followups := func() (map[string]string, string) {
		t.Helper()
		result := e.MustRotari("jobs", "--basedir", e.Base, "--json", "--show", "failed")
		var jobs []struct {
			RunID    string `json:"run_id"`
			State    string `json:"state"`
			Followup struct {
				State       string `json:"state"`
				LatestRunID string `json:"latest_run_id"`
			} `json:"followup"`
		}
		if err := json.Unmarshal([]byte(result.Stdout), &jobs); err != nil {
			t.Fatalf("jobs JSON is invalid: %v\n%s", err, result.Stdout)
		}
		states := map[string]string{}
		for _, job := range jobs {
			states[job.RunID] = job.State + " " + job.Followup.State + " " + job.Followup.LatestRunID
		}
		return states, result.Stderr
	}
	states, warnings := followups()
	want := map[string]string{
		run.RunID:   "failed failed_again " + carryingRun,
		retryRun:    "failed still_failing " + carryingRun,
		carryingRun: "failed (carried) still_failing " + carryingRun,
	}
	if !maps.Equal(states, want) || warnings != "" {
		t.Errorf("follow-ups = %v, warnings %q, want %v without warnings", states, warnings, want)
	}

	commands := filepath.Join(e.Base, "projects", run.Project, "runs", retryRun, "commands.json")
	if err := os.WriteFile(commands, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	states, warnings = followups()
	if len(states) != 2 || states[retryRun] != "" || !strings.Contains(warnings, "could not list jobs of run "+retryRun) {
		t.Errorf("with an unreadable run: follow-ups %v, warnings %q, want run %s named and the others listed", states, warnings, retryRun)
	}
}
