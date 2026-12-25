package joblist

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/state"
)

var acrossNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

// acrossJob is one job of a fixture run: executed jobs get an attempt
// directory, carried ones only their origin and result.
type acrossJob struct {
	id      string
	origin  *model.JobOrigin
	carried bool
	result  model.JobResult
}

func writeAcrossRun(t *testing.T, store state.Store, baseDir, project, runID string, started time.Time, jobs []acrossJob) {
	t.Helper()
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, runID)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	var commands []model.QueuedCommand
	var results []model.JobResult
	for _, job := range jobs {
		commands = append(commands, model.QueuedCommand{ID: job.id, Name: job.id, Command: []string{"python", "train.py"}, Origin: job.origin})
		result := job.result
		result.ID = job.id
		if !job.carried {
			attemptID := state.MakeAttemptID(runID, job.id, 0)
			attemptDir, err := state.SpecificAttemptJobDir(runDir, job.id, attemptID)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(attemptDir, 0o700); err != nil {
				t.Fatal(err)
			}
			result.AttemptID = attemptID
		}
		results = append(results, result)
	}
	if err := store.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: commands}); err != nil {
		t.Fatal(err)
	}
	if err := store.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{
		RunID: runID, Status: "finished",
		StartedAt: started.Format(time.RFC3339Nano), FinishedAt: started.Add(10 * time.Minute).Format(time.RFC3339Nano),
		Results: results,
	}); err != nil {
		t.Fatal(err)
	}
}

func failedResult() model.JobResult {
	return model.JobResult{ExitCode: 1, Error: "exit status 1"}
}

func timedOutResult() model.JobResult {
	return model.JobResult{ExitCode: model.TimeoutExitCode, Error: "timed out after 1h0m0s"}
}

// TestAnnotateFailuresGivesCauseAndFollowup checks each failed row's cause
// and follow-up: fixed, failed again, still failing (only carried on, or no
// later run), and that the runs are taken in start order, so a retry whose ID
// sorts first still follows its source. A run that cannot be loaded is a
// problem and its rows have no annotation.
func TestAnnotateFailuresGivesCauseAndFollowup(t *testing.T) {
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	writeAcrossRun(t, store, base, "p", "run1", acrossNow.Add(-3*time.Hour), []acrossJob{
		{id: "a", result: failedResult()},
		{id: "b", result: timedOutResult()},
		{id: "c", result: model.JobResult{ExitCode: 0}},
		{id: "e", result: failedResult()},
	})
	// The retry's ID sorts before run1's, but it started later.
	writeAcrossRun(t, store, base, "p", "retry", acrossNow.Add(-time.Hour), []acrossJob{
		{id: "a2", origin: &model.JobOrigin{RunID: "run1", JobID: "a"}, result: model.JobResult{ExitCode: 0}},
		{id: "b2", origin: &model.JobOrigin{RunID: "run1", JobID: "b"}, result: timedOutResult()},
		{id: "e2", origin: &model.JobOrigin{RunID: "run1", JobID: "e", Status: "failed"}, carried: true, result: failedResult()},
	})
	writeAcrossRun(t, store, base, "p", "run-bad", acrossNow.Add(-2*time.Hour), []acrossJob{{id: "y", result: failedResult()}})
	badCommands := filepath.Join(base, "projects", "p", "runs", "run-bad", "commands.json")
	if err := os.WriteFile(badCommands, []byte(`{"commands":[{"id":"y","command":["true"],"tags":["idea=I-16"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	row := func(runID, jobID, state string) Row {
		return Row{State: state, BaseDir: base, Project: "p", RunID: runID, JobID: jobID}
	}
	rows := []Row{
		row("run1", "a", "failed"),
		row("run1", "b", "failed"),
		row("run1", "c", "success"),
		row("run1", "e", "failed"),
		row("retry", "b2", "failed"),
		row("retry", "e2", "failed (carried)"),
		row("run-bad", "y", "failed"),
	}
	problems := AnnotateFailures(store, rows)
	if len(problems) != 1 || problems[0].RunID != "run-bad" || !strings.Contains(problems[0].Error(), "run run-bad of project p") {
		t.Fatalf("problems = %v, want run-bad alone", problems)
	}
	want := map[string]Failure{
		"run1/a":   {Kind: model.FailureKindError, Cause: model.FailureKindError, Followup: Fixed, LatestRunID: "retry", LatestJobID: "a2"},
		"run1/b":   {Kind: model.FailureKindTimeout, Cause: model.FailureKindTimeout, Followup: FailedAgain, LatestRunID: "retry", LatestJobID: "b2"},
		"run1/e":   {Kind: model.FailureKindError, Cause: model.FailureKindError, Followup: StillFailing, LatestRunID: "retry", LatestJobID: "e2"},
		"retry/b2": {Kind: model.FailureKindTimeout, Cause: model.FailureKindTimeout, Followup: StillFailing, LatestRunID: "retry", LatestJobID: "b2"},
		"retry/e2": {Kind: model.FailureKindError, Cause: model.FailureKindError, Followup: StillFailing, LatestRunID: "retry", LatestJobID: "e2"},
	}
	for _, row := range rows {
		key := row.RunID + "/" + row.JobID
		expected, ok := want[key]
		switch {
		case !ok && row.Failure != nil:
			t.Errorf("%s: failure = %+v, want none", key, *row.Failure)
		case ok && row.Failure == nil:
			t.Errorf("%s: no failure, want %+v", key, expected)
		case ok && *row.Failure != expected:
			t.Errorf("%s: failure = %+v, want %+v", key, *row.Failure, expected)
		}
	}
	if got := rows[0].Failure.FollowupText(); got != "fixed in retry" {
		t.Errorf("follow-up text = %q, want fixed in retry", got)
	}
	if got := (Failure{Kind: runlineage.FailureKindDiagnosis, Cause: "CUDA OOM"}).CauseText(); got != "CUDA OOM (rule)" {
		t.Errorf("rule cause text = %q", got)
	}
}

// TestCollectAcrossReportsUnreadableBaseDir checks that one state directory
// whose jobs cannot be read is returned as a problem and the others are
// still listed, and that one not created yet adds nothing.
func TestCollectAcrossReportsUnreadableBaseDir(t *testing.T) {
	store := state.NewStore(0o700, 0o600)
	good, bad := t.TempDir(), t.TempDir()
	writeAcrossRun(t, store, good, "p", "run1", acrossNow.Add(-time.Hour), []acrossJob{{id: "a", result: failedResult()}})
	if err := os.MkdirAll(filepath.Join(bad, "projects", "q"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bad, "projects", "q", "runs"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	notYet := filepath.Join(t.TempDir(), "not-yet")
	rows, problems := CollectAcross(store, []string{bad, good, notYet}, "", acrossNow, []Interval{{Start: acrossNow.Add(-24 * time.Hour)}})
	if len(rows) != 1 || rows[0].BaseDir != good || rows[0].JobID != "a" {
		t.Errorf("rows = %+v, want job a of the readable state directory", rows)
	}
	if len(problems) != 1 || problems[0].BaseDir != bad || problems[0].Project != "" {
		t.Errorf("problems = %v, want the unreadable state directory alone", problems)
	}
}

// TestSelectByStateGroup checks the groups `--show` and the Web page share,
// and that they narrow together with the result selection.
func TestSelectByStateGroup(t *testing.T) {
	rows := []Row{
		{JobID: "running", State: "running"},
		{JobID: "waiting", State: "waiting (recorded)"},
		{JobID: "pending", State: "pending"},
		{JobID: "failed", State: "failed (carried)"},
		{JobID: "blocked", State: "blocked"},
		{JobID: "cancelled", State: "cancelled"},
		{JobID: "success", State: "success (accepted)"},
		{JobID: "unknown", State: "unknown"},
		{JobID: "interrupted", State: "interrupted"},
	}
	ids := func(rows []Row) []string {
		var out []string
		for _, row := range rows {
			out = append(out, row.JobID)
		}
		return out
	}
	tests := []struct {
		selection Selection
		want      []string
	}{
		{Selection{Groups: []string{GroupRunning}}, []string{"running", "waiting", "pending"}},
		{Selection{Groups: []string{GroupFailed}}, []string{"failed", "blocked", "cancelled"}},
		{Selection{Groups: []string{GroupSucceeded, GroupOther}}, []string{"success", "unknown", "interrupted"}},
		{Selection{Groups: []string{GroupRunning, GroupFailed}, Result: model.ResultSelection(true, false, false)}, []string{"failed", "blocked", "cancelled"}},
		{Selection{States: []string{"waiting"}}, []string{"waiting"}},
		{Selection{}, ids(rows)},
	}
	for _, test := range tests {
		if got := ids(Select(rows, test.selection)); !slices.Equal(got, test.want) {
			t.Errorf("Select(%+v) = %v, want %v", test.selection, got, test.want)
		}
	}
	if !(Selection{Groups: []string{GroupFailed}}).OnlyFailed() || !(Selection{Result: "failed"}).OnlyFailed() || (Selection{Groups: []string{GroupFailed, GroupRunning}}).OnlyFailed() {
		t.Error("OnlyFailed does not match --failed and --show failed alone")
	}
	for _, text := range []string{"", "running,", "done", "failed,failed"} {
		if _, err := ParseGroups(text); err == nil {
			t.Errorf("ParseGroups(%q) succeeded, want an error", text)
		}
	}
	if groups, err := ParseGroups("failed, running"); err != nil || !slices.Equal(groups, []string{"failed", "running"}) {
		t.Errorf("ParseGroups = %v, %v", groups, err)
	}
}

// TestAnnotateFailuresKeepsAFailureAgainThroughCarryingRuns checks that a
// job a later run failed again stays failed again once a run after that one
// only carries the failure on, while one that was never run again stays still
// failing.
func TestAnnotateFailuresKeepsAFailureAgainThroughCarryingRuns(t *testing.T) {
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	origin := func(runID, jobID string) *model.JobOrigin {
		return &model.JobOrigin{RunID: runID, JobID: jobID, Status: "failed"}
	}
	writeAcrossRun(t, store, base, "p", "run1", acrossNow.Add(-3*time.Hour), []acrossJob{
		{id: "again", result: failedResult()}, {id: "carried", result: failedResult()},
	})
	writeAcrossRun(t, store, base, "p", "run2", acrossNow.Add(-2*time.Hour), []acrossJob{
		{id: "again", origin: origin("run1", "again"), result: failedResult()},
		{id: "carried", origin: origin("run1", "carried"), carried: true, result: failedResult()},
	})
	writeAcrossRun(t, store, base, "p", "run3", acrossNow.Add(-time.Hour), []acrossJob{
		{id: "again", origin: origin("run2", "again"), carried: true, result: failedResult()},
		{id: "carried", origin: origin("run2", "carried"), carried: true, result: failedResult()},
	})
	var rows []Row
	for _, name := range []string{"run1/again", "run2/again", "run1/carried", "run2/carried"} {
		runID, jobID, _ := strings.Cut(name, "/")
		rows = append(rows, Row{State: "failed", BaseDir: base, Project: "p", RunID: runID, JobID: jobID})
	}
	if problems := AnnotateFailures(store, rows); len(problems) != 0 {
		t.Fatalf("problems = %v", problems)
	}
	for index, want := range []string{FailedAgain, StillFailing, StillFailing, StillFailing} {
		row := rows[index]
		if row.Failure == nil || row.Failure.Followup != want || row.Failure.LatestRunID != "run3" {
			t.Errorf("%s/%s: failure = %+v, want %s, latest in run3", row.RunID, row.JobID, row.Failure, want)
		}
	}
}

// TestCollectAcrossReportsAnUnreadableRun checks that a run whose job list
// cannot be read is returned as a problem while the other runs are listed,
// and that a run directory without one yet, as one being created, is not.
func TestCollectAcrossReportsAnUnreadableRun(t *testing.T) {
	store := state.NewStore(0o700, 0o600)
	base := t.TempDir()
	for _, runID := range []string{"run-good", "run-bad", "run-new"} {
		writeAcrossRun(t, store, base, "p", runID, acrossNow.Add(-time.Hour), []acrossJob{{id: "a", result: failedResult()}})
	}
	runs := filepath.Join(base, "projects", "p", "runs")
	if err := os.WriteFile(filepath.Join(runs, "run-bad", "commands.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"commands.json", "summary.json"} {
		if err := os.Remove(filepath.Join(runs, "run-new", name)); err != nil {
			t.Fatal(err)
		}
	}
	rows, problems := CollectAcross(store, []string{base}, "", acrossNow, []Interval{{Start: acrossNow.Add(-24 * time.Hour)}})
	if len(rows) != 1 || rows[0].RunID != "run-good" {
		t.Errorf("rows = %+v, want run-good's job alone", rows)
	}
	if len(problems) != 1 || problems[0].RunID != "run-bad" || problems[0].Project != "p" || problems[0].Followup {
		t.Errorf("problems = %+v, want run-bad's jobs alone", problems)
	}
}
