package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestChangeRestoreUsesTheSelectedRunsResults(t *testing.T) {
	covers(t, "RUN-48", "CLI-53")
	e := support.NewEnv(t)
	marker := filepath.Join(e.Root, "trained")
	train := support.AddedJobID(t, e.MustRotari("add", "-p", "restore", "--job-name", "train", "--", "sh", "-c", "test -f "+marker))
	eval := support.AddedJobID(t, e.MustRotari("add", "-p", "restore", "--job-name", "eval", "--", "true"))

	if result := e.RotariRun("run", "-p", "restore", "--quiet"); result.Code == 0 {
		t.Fatalf("first run unexpectedly succeeded: %s", result)
	}
	first := readSummary(t, e, "restore")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	e.RotariRun("retry", "-p", "restore", "--job-name", "train", "--quiet")
	second := readSummary(t, e, "restore")
	secondTrainAttempt, secondTrainExit := summaryResult(t, second, train)
	if secondTrainExit != 0 {
		t.Fatalf("train in second run exited %d, want success", secondTrainExit)
	}

	e.MustRotari("change", "-p", "restore", "-r", second.RunID, "--job-name", "eval", "--tag", "reviewed=yes")
	preview := e.MustRotari("retry", "-p", "restore", "--job-name", "eval", "--dry-run", "--json")
	var planned struct {
		SourceRunID string `json:"source_run_id"`
		Carried     int    `json:"carried"`
		CarriedJobs []struct {
			JobID     string `json:"job_id"`
			JobName   string `json:"job_name"`
			RunID     string `json:"run_id"`
			SourceRun string `json:"source_run_id"`
			SourceJob string `json:"source_job_id"`
			AttemptID string `json:"attempt_id"`
			Status    string `json:"status"`
			ExitCode  int    `json:"exit_code"`
		} `json:"carried_jobs"`
	}
	if err := json.Unmarshal([]byte(preview.Stdout), &planned); err != nil {
		t.Fatalf("decode retry preview: %v\n%s", err, preview.Stdout)
	}
	if planned.SourceRunID != second.RunID || planned.Carried != 1 || len(planned.CarriedJobs) != 1 {
		t.Fatalf("retry preview source=%q carried=%d jobs=%+v, want one carried result from %s", planned.SourceRunID, planned.Carried, planned.CarriedJobs, second.RunID)
	}
	carried := planned.CarriedJobs[0]
	if carried.JobID != train || carried.JobName != "train" || carried.RunID != second.RunID ||
		carried.SourceRun != second.RunID || carried.SourceJob != train ||
		carried.AttemptID != secondTrainAttempt || carried.Status != "success" || carried.ExitCode != 0 {
		t.Fatalf("retry preview carried job = %+v, want train's successful attempt %s from %s", carried, secondTrainAttempt, second.RunID)
	}

	e.RotariRun("retry", "-p", "restore", "--job-name", "eval", "--quiet")
	third := readSummary(t, e, "restore")
	trainAttempt, trainExit := summaryResult(t, third, train)
	if trainExit != 0 || trainAttempt != secondTrainAttempt {
		t.Fatalf("train carried attempt %q exit %d, want successful attempt %q from run %s", trainAttempt, trainExit, secondTrainAttempt, second.RunID)
	}
	if _, evalExit := summaryResult(t, third, eval); evalExit != 0 {
		t.Fatalf("eval in third run exited %d, want success", evalExit)
	}
	if first.RunID == second.RunID || second.RunID == third.RunID {
		t.Fatalf("runs did not advance: %q, %q, %q", first.RunID, second.RunID, third.RunID)
	}
}

func TestChangeRestoreKeepsSuccessBeforeRunCancellation(t *testing.T) {
	covers(t, "RUN-48", "CLI-50", "CLI-53")
	e := support.NewEnv(t)
	const project = "restore-cancelled"
	steady := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "steady", "--", "true"))
	train := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "train", "--",
		"sh", "-c", `test -f "$1" || { touch "$1" && exit 137; }`, "sh", filepath.Join(e.Root, "retried")))
	started := filepath.Join(e.Root, "evaluating")
	eval := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "eval", "--depends-on", "train",
		"--", "sh", "-c", `touch "$1" && exec sleep 60`, "sh", started))
	e.RotariRun("run", "-p", project, "--quiet")
	first := readSummary(t, e, project)
	steadyAttempt, steadyExit := summaryResult(t, first, steady)
	failedAttempt, failedExit := summaryResult(t, first, train)
	if steadyAttempt == "" || steadyExit != 0 || failedAttempt == "" || failedExit != 137 {
		t.Fatalf("initial results = %+v, want steady success and train exit 137", first)
	}

	// The dependent cannot start until train's replacement attempt succeeds.
	e.MustRotari("retry", "-p", project, "--async", "--quiet")
	runID := e.LastRunID(project)
	t.Cleanup(func() { _ = e.Command("cancel", "-r", runID, "--wait").Run() })
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		_, err := os.Stat(started)
		return err == nil, "eval did not start after train succeeded"
	})
	e.MustRotari("cancel", "-r", runID, "--wait")
	second := readSummary(t, e, project)
	successAttempt, trainExit := summaryResult(t, second, train)
	if _, evalExit := summaryResult(t, second, eval); evalExit == 0 || trainExit != 0 || successAttempt == "" || successAttempt == failedAttempt {
		t.Fatalf("cancelled run = %+v, want train's new success and eval stopped", second)
	}
	var latest struct {
		Counts struct {
			Succeeded int `json:"succeeded"`
		} `json:"counts"`
	}
	lineage := e.MustRotari("lineage", "--latest", runID, "--json")
	if err := json.Unmarshal([]byte(lineage.Stdout), &latest); err != nil || latest.Counts.Succeeded != 2 {
		t.Fatalf("want steady and train successful before restore: %v\n%s", err, lineage.Stdout)
	}

	e.MustRotari("change", "-r", runID, "-j", eval, "--", "true")
	paths, err := state.ResolveProjectPaths(e.Base, project)
	if err != nil {
		t.Fatal(err)
	}
	queue, err := state.ReadQueueFile(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	if origin := queue.OriginOf(train); origin == nil || origin.RunID != runID || origin.AttemptID != successAttempt || origin.Status != "success" {
		t.Fatalf("restored train origin = %+v, want %s, not %s", origin, successAttempt, failedAttempt)
	}
	preview := e.MustRotari("retry", "-p", project, "--job-id", eval, "--dry-run", "--json")
	var plan struct {
		Carried int `json:"carried"`
		Jobs    []struct {
			JobID     string `json:"job_id"`
			AttemptID string `json:"attempt_id"`
			Status    string `json:"status"`
		} `json:"carried_jobs"`
	}
	if err := json.Unmarshal([]byte(preview.Stdout), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.Carried != latest.Counts.Succeeded || len(plan.Jobs) != 2 {
		t.Fatalf("want two carried jobs: %s", preview.Stdout)
	}
	e.MustRotari("retry", "-p", project, "--job-id", eval, "--quiet")
	carried, err := state.LoadRunSummary(filepath.Join(paths.RunsDir, e.LastRunID(project), state.CarriedResultsFileName))
	if err != nil {
		t.Fatal(err)
	}
	if len(carried.Results) != 2 {
		t.Fatalf("expected two saved carried results: %+v", carried.Results)
	}
	saved := model.ResultsByID(carried.Results)
	for i, want := range []struct{ id, attempt string }{{steady, steadyAttempt}, {train, successAttempt}} {
		row := plan.Jobs[i]
		if row.JobID != want.id || row.AttemptID != want.attempt || row.Status != "success" {
			t.Fatalf("preview row = %+v, want success from %s", row, want.attempt)
		}
		if result := saved[want.id]; result.AttemptID != want.attempt || result.ExitCode != 0 {
			t.Fatalf("carried result = %+v, want %s exit 0", result, want.attempt)
		}
	}
}

func TestChangeRestoreUsesTheSelectedArrayTaskResults(t *testing.T) {
	covers(t, "RUN-48", "CLI-53")
	e := support.NewEnv(t)
	marker := filepath.Join(e.Root, "trained")
	array := support.AddedJobID(t, e.MustRotari(
		"add", "-p", "restore-array", "--job-name", "train", "--array", "1-2",
		"--env", "MARKER="+marker, "--", "sh", "-c", `test -f "$MARKER.$ROTARI_ARRAY_TASK_ID"`,
	))

	if result := e.RotariRun("run", "-p", "restore-array", "--quiet"); result.Code == 0 {
		t.Fatalf("first run unexpectedly succeeded: %s", result)
	}
	first := readSummary(t, e, "restore-array")
	if err := os.WriteFile(marker+".1", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.RotariRun("retry", "-p", "restore-array", "--job-id", array+"-1", "--quiet")
	second := readSummary(t, e, "restore-array")
	secondTaskAttempt, secondTaskExit := summaryResult(t, second, array+"-1")
	if secondTaskExit != 0 {
		t.Fatalf("array task 1 in second run exited %d, want success", secondTaskExit)
	}

	e.MustRotari("change", "-p", "restore-array", "-r", second.RunID, "--job-name", "train", "--timeout", "1m")
	preview := e.MustRotari("retry", "-p", "restore-array", "--job-id", array+"-2", "--dry-run", "--json")
	var planned struct {
		CarriedJobs []struct {
			JobID     string `json:"job_id"`
			RunID     string `json:"run_id"`
			AttemptID string `json:"attempt_id"`
			Status    string `json:"status"`
		} `json:"carried_jobs"`
	}
	if err := json.Unmarshal([]byte(preview.Stdout), &planned); err != nil {
		t.Fatalf("decode array retry preview: %v\n%s", err, preview.Stdout)
	}
	if len(planned.CarriedJobs) != 1 || planned.CarriedJobs[0].JobID != array+"-1" ||
		planned.CarriedJobs[0].RunID != second.RunID || planned.CarriedJobs[0].AttemptID != secondTaskAttempt ||
		planned.CarriedJobs[0].Status != "success" {
		t.Fatalf("array carried provenance = %+v, want task 1's successful attempt %s from %s", planned.CarriedJobs, secondTaskAttempt, second.RunID)
	}

	e.RotariRun("retry", "-p", "restore-array", "--job-id", array+"-2", "--quiet")
	third := readSummary(t, e, "restore-array")
	taskAttempt, taskExit := summaryResult(t, third, array+"-1")
	if taskExit != 0 || taskAttempt != secondTaskAttempt {
		t.Fatalf("array task 1 carried attempt %q exit %d, want successful attempt %q from %s", taskAttempt, taskExit, secondTaskAttempt, second.RunID)
	}
	if first.RunID == second.RunID || second.RunID == third.RunID {
		t.Fatalf("runs did not advance: %q, %q, %q", first.RunID, second.RunID, third.RunID)
	}
}

func TestRemoveRestoreUsesTheSelectedRunResults(t *testing.T) {
	covers(t, "RUN-48", "CLI-53")
	e := support.NewEnv(t)
	marker := filepath.Join(e.Root, "trained")
	train := support.AddedJobID(t, e.MustRotari("add", "-p", "remove-restore", "--job-name", "train", "--", "sh", "-c", "test -f "+marker))
	e.MustRotari("add", "-p", "remove-restore", "--job-name", "eval", "--", "true")
	bad := support.AddedJobID(t, e.MustRotari("add", "-p", "remove-restore", "--job-name", "bad", "--", "false"))

	if result := e.RotariRun("run", "-p", "remove-restore", "--quiet"); result.Code == 0 {
		t.Fatalf("first run unexpectedly succeeded: %s", result)
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.RotariRun("retry", "-p", "remove-restore", "--job-name", "train", "--quiet")
	second := readSummary(t, e, "remove-restore")
	secondTrainAttempt, secondTrainExit := summaryResult(t, second, train)
	if secondTrainExit != 0 {
		t.Fatalf("train in second run exited %d, want success", secondTrainExit)
	}

	e.MustRotari("remove", "-p", "remove-restore", "-r", second.RunID, "--job-name", "eval")
	preview := e.MustRotari("retry", "-p", "remove-restore", "--job-name", "bad", "--dry-run", "--json")
	var planned struct {
		CarriedJobs []struct {
			JobID     string `json:"job_id"`
			RunID     string `json:"run_id"`
			SourceRun string `json:"source_run_id"`
			AttemptID string `json:"attempt_id"`
			Status    string `json:"status"`
			ExitCode  *int   `json:"exit_code"`
		} `json:"carried_jobs"`
	}
	if err := json.Unmarshal([]byte(preview.Stdout), &planned); err != nil {
		t.Fatalf("decode remove retry preview: %v\n%s", err, preview.Stdout)
	}
	if len(planned.CarriedJobs) != 1 || planned.CarriedJobs[0].JobID != train ||
		planned.CarriedJobs[0].RunID != second.RunID || planned.CarriedJobs[0].SourceRun != second.RunID ||
		planned.CarriedJobs[0].AttemptID != secondTrainAttempt || planned.CarriedJobs[0].Status != "success" ||
		planned.CarriedJobs[0].ExitCode == nil || *planned.CarriedJobs[0].ExitCode != 0 {
		t.Fatalf("remove retry carried provenance = %+v, want train's successful attempt %s from %s", planned.CarriedJobs, secondTrainAttempt, second.RunID)
	}

	e.RotariRun("retry", "-p", "remove-restore", "--job-name", "bad", "--quiet")
	third := readSummary(t, e, "remove-restore")
	trainAttempt, trainExit := summaryResult(t, third, train)
	if trainExit != 0 || trainAttempt != secondTrainAttempt {
		t.Fatalf("train carried attempt %q exit %d, want successful attempt %q from run %s", trainAttempt, trainExit, secondTrainAttempt, second.RunID)
	}
	if _, badExit := summaryResult(t, third, bad); badExit == 0 {
		t.Fatalf("bad job %s exited %d, want failure", bad, badExit)
	}
}
