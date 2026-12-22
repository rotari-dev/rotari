package projectrun

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/state"
)

func writePlanQueue(t *testing.T, paths state.ProjectPaths, commands ...model.QueuedCommand) {
	t.Helper()
	if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: commands}); err != nil {
		t.Fatal(err)
	}
}

func TestConcurrentPlanningRejectsOnlyItsUnsettledSource(t *testing.T) {
	runner, paths := testRunner(t)
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "job", Command: []string{"true"}}}}
	if err := runner.Begin(paths, Start{RunID: "source-run", Snapshot: &queue}); err != nil {
		t.Fatal(err)
	}
	for _, phase := range []string{"running", "interrupted"} {
		if phase == "interrupted" {
			if err := os.Remove(testRunLockPath(t, paths, "source-run")); err != nil {
				t.Fatal(err)
			}
		}
		if _, _, err := runner.PreviewRun(paths, &queue, PlanRequest{}, ""); err != nil {
			t.Fatalf("unrelated queued work beside %s source was refused: %v", phase, err)
		}
		for _, embedded := range []bool{false, true} {
			request := PlanRequest{Selection: "failed", SourcePolicy: SourceKeepQueue, SourceRunID: "source-run"}
			candidate := model.Queue{Commands: append([]model.QueuedCommand(nil), queue.Commands...)}
			if embedded {
				request.SourceRunID = ""
				candidate.Commands[0].Origin = &model.JobOrigin{RunID: "source-run", JobID: "job"}
			}
			if _, _, err := runner.PreviewRun(paths, &candidate, request, ""); err == nil || !strings.Contains(err.Error(), phase) {
				t.Fatalf("source %s, embedded=%v: error=%v", phase, embedded, err)
			}
		}
	}
}

func TestRerunWarningsFollowUnfinishedSourceTasks(t *testing.T) {
	runner, paths := testRunner(t)
	array := model.QueuedCommand{
		ID: "copy", Command: []string{"false"}, Array: &model.ArraySpec{First: 1, Last: 4},
		Origin: &model.JobOrigin{RunID: "source", JobID: "original"},
		TaskOrigins: map[string]*model.JobOrigin{
			"copy-4": {RunID: "another", JobID: "original-4"},
		},
	}
	active := model.Queue{Commands: []model.QueuedCommand{array}}
	beginPlanned(t, runner, paths, Start{RunID: "active", Snapshot: &active}, PlanRequest{})
	// Both attempts failed, but only the first job has exhausted its retries.
	for _, id := range []string{"copy-1", "copy-2"} {
		dir := filepath.Join(paths.RunsDir, "active", id, "attempts", state.MakeAttemptID("active", id, 0))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "status"), []byte("1\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if id == "copy-1" {
			if err := state.WriteJSON(filepath.Join(dir, state.FinalResultFileName), model.JobResult{ID: id, ExitCode: 1}); err != nil {
				t.Fatal(err)
			}
		}
	}
	array.ID, array.TaskOrigins = "next", nil
	next := model.Queue{Commands: []model.QueuedCommand{array}}
	preview := func() PlannedRun {
		t.Helper()
		planned, err := runner.PlanRun(paths, next, PlanRequest{})
		if err != nil {
			t.Fatal(err)
		}
		return planned
	}
	planned := preview()
	if len(planned.Warnings) != 1 || !strings.Contains(planned.Warnings[0], "original-2, original-3") ||
		strings.Contains(planned.Warnings[0], "original-1") || strings.Contains(planned.Warnings[0], "original-4") {
		t.Fatalf("warnings = %q, want only the retrying and pending source tasks", planned.Warnings)
	}
	if err := os.Remove(testRunLockPath(t, paths, "active")); err != nil {
		t.Fatal(err)
	}
	// The interrupted run's coordinator is gone: the job with an attempt may
	// still run, but the pending task without one was never dispatched.
	interrupted := preview()
	if len(interrupted.Warnings) != 1 || !strings.Contains(interrupted.Warnings[0], "interrupted run active may still be rerunning job original-2 from run source (rotari continue -r active --dry-run)") ||
		PlanRevision("same", interrupted) != PlanRevision("same", planned) {
		t.Fatalf("warnings = %q, want only the dispatched unfinished task, without changing the plan", interrupted.Warnings)
	}
}

func TestCheckQueueBesideConcurrentRuns(t *testing.T) {
	runner, paths := testRunner(t)
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "job", Command: []string{"true"}}}}
	for _, id := range []string{"active", "interrupted"} {
		if err := runner.Begin(paths, Start{RunID: id, Snapshot: &queue}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Remove(testRunLockPath(t, paths, "interrupted")); err != nil {
		t.Fatal(err)
	}
	writePlanQueue(t, paths, model.QueuedCommand{ID: "next", Command: []string{"true"}})
	checked := false
	check, err := runner.Check(paths, func(model.Queue) error { checked = true; return nil })
	if err != nil || check.State != "ready" || !check.Runnable || !checked || check.Queued != 1 ||
		check.RunID != "" || !reflect.DeepEqual(check.ActiveRuns, []string{"active"}) ||
		!reflect.DeepEqual(check.InterruptedRuns, []string{"interrupted"}) {
		t.Fatalf("check = %+v, %v; deep checked = %v", check, err, checked)
	}
	writePlanQueue(t, paths)
	check, err = runner.Check(paths, nil)
	if err != nil || check.State != "empty" || check.Runnable || len(check.ActiveRuns) != 1 || len(check.InterruptedRuns) != 1 {
		t.Fatalf("empty queue check = %+v, %v", check, err)
	}
}

func TestCheckReportsEachProjectState(t *testing.T) {
	runner, paths := testRunner(t)

	check, err := runner.Check(paths, nil)
	if err != nil || check.State != "empty" || check.Runnable || !check.QueuedKnown || check.Revision == "" {
		t.Fatalf("Check(empty) = %+v, %v", check, err)
	}

	writePlanQueue(t, paths, model.QueuedCommand{ID: "job-1", Name: "train", Command: []string{"true"}})
	var deepQueue model.Queue
	check, err = runner.Check(paths, func(queue model.Queue) error { deepQueue = queue; return nil })
	if err != nil || check.State != "ready" || !check.Runnable || check.Queued != 1 {
		t.Fatalf("Check(ready) = %+v, %v", check, err)
	}
	if len(deepQueue.Commands) != 1 {
		t.Fatalf("deep check saw %+v", deepQueue)
	}
	if _, err := runner.Check(paths, func(model.Queue) error { return errors.New("python not found") }); err == nil || err.Error() != "validate execution environment: python not found" {
		t.Fatalf("Check(deep failure) error = %v", err)
	}

	writePlanQueue(t, paths, model.QueuedCommand{ID: "job-1", Command: []string{"true"}, Executor: "nonexistent"})
	if _, err := runner.Check(paths, nil); err == nil || !strings.HasPrefix(err.Error(), "validate queue: ") {
		t.Fatalf("Check(invalid queue) error = %v", err)
	}

	// An interrupted run reports its queue even when that queue cannot run.
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: "running", LastRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if err := state.SaveContext(runner.Store, runDir, model.RunContext{CWD: "/work"}); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{}); err != nil {
		t.Fatal(err)
	}
	check, err = runner.Check(paths, nil)
	if err != nil || check.State != "interrupted" || check.RunID != "run-1" || check.Queued != 1 || check.Runnable {
		t.Fatalf("Check(interrupted) = %+v, %v", check, err)
	}

	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ host, want string }{{host, "running"}, {host + "-other", "locked"}} {
		if err := state.WriteJSON(paths.LockFile, model.LockInfo{PID: os.Getpid(), RunID: "run-1", Host: test.host}); err != nil {
			t.Fatal(err)
		}
		check, err = runner.Check(paths, nil)
		if err != nil || check.State != test.want || check.RunID != "run-1" || check.Queued != 1 {
			t.Fatalf("Check(lock on %s) = %+v, %v; want %s", test.host, check, err, test.want)
		}
	}
}

func TestPreviewRunPlansTheQueueUnderTheRevision(t *testing.T) {
	runner, paths := testRunner(t)
	writePlanQueue(t, paths,
		model.QueuedCommand{ID: "job-1", Name: "train", Stage: "fit", Command: []string{"true"}},
		model.QueuedCommand{ID: "job-2", Name: "eval", Stage: "score", Command: []string{"true"}},
	)

	planned, revision, err := runner.PreviewRun(paths, nil, PlanRequest{}, "")
	if err != nil || revision == "" {
		t.Fatalf("PreviewRun = %+v, %q, %v", planned, revision, err)
	}
	if want := map[string]bool{"job-1": true, "job-2": true}; !reflect.DeepEqual(planned.Plan.Execute, want) {
		t.Fatalf("Execute = %v, want %v", planned.Plan.Execute, want)
	}
	if len(planned.Queue.Commands) != 2 || planned.SourceRunID != "" {
		t.Fatalf("planned = %+v", planned)
	}

	// A replacement queue is planned instead of the project's. Its plan
	// differs from the first preview's, so only the queue's revision, as
	// check reports it, still holds.
	replacement := model.Queue{Commands: []model.QueuedCommand{{ID: "job-9", Command: []string{"true"}}}}
	planned, _, err = runner.PreviewRun(paths, &replacement, PlanRequest{}, queuePart(revision))
	if err != nil || !reflect.DeepEqual(planned.Plan.Execute, map[string]bool{"job-9": true}) {
		t.Fatalf("PreviewRun(replacement) = %+v, %v", planned, err)
	}
	if _, _, err := runner.PreviewRun(paths, &replacement, PlanRequest{}, revision); !errors.Is(err, ErrPlanChanged) {
		t.Fatalf("PreviewRun(replacement) at the first preview's revision: %v, want ErrPlanChanged", err)
	}

	if _, _, err := runner.PreviewRun(paths, nil, PlanRequest{}, "stale-revision"); err == nil {
		t.Fatal("PreviewRun accepted a stale revision")
	}
	if _, _, err := runner.PreviewRun(paths, nil, PlanRequest{Scope: model.CommandSelector{Stage: "missing"}}, ""); err == nil {
		t.Fatal("PreviewRun accepted a scope that matches no command")
	}
	if _, _, err := runner.PreviewRun(paths, &model.Queue{}, PlanRequest{}, ""); err == nil || err.Error() != `queue "demo" has no queued commands` {
		t.Fatalf("PreviewRun(empty queue) error = %v", err)
	}
	if _, _, err := runner.PreviewRun(paths, nil, PlanRequest{Executor: "nonexistent"}, ""); err == nil {
		t.Fatal("PreviewRun accepted an unknown executor")
	}

	if err := os.WriteFile(paths.QueueFile, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runner.PreviewRun(paths, nil, PlanRequest{}, ""); err == nil {
		t.Fatal("PreviewRun accepted a malformed queue")
	}
}

func TestPreviewRunRefusesActiveProject(t *testing.T) {
	runner, paths := testRunner(t)
	writePlanQueue(t, paths, model.QueuedCommand{ID: "job-1", Command: []string{"true"}})
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: "running", LastRunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runner.PreviewRun(paths, nil, PlanRequest{}, ""); err == nil {
		t.Fatal("PreviewRun planned a run of an interrupted project")
	}
}

// TestPlanRunReadsResultsOfARunWithoutSummary checks that a run that ended
// without writing summary.json, such as an interrupted run after unlock, can
// be the reference of a filtered rerun: its jobs' results resolve from their
// attempts, and jobs that never finished stay unfinished.
func TestPlanRunReadsResultsOfARunWithoutSummary(t *testing.T) {
	runner, paths := testRunner(t)
	runner.Executors = executor.NewRegistry(runner.Store, func(string, ...any) {})
	commands := []model.QueuedCommand{
		{ID: "ok", Command: []string{"true"}},
		{ID: "bad", Command: []string{"sh", "-c", "exit 3"}},
	}
	writePlanQueue(t, paths, commands...)
	beginPlanned(t, runner, paths, Start{RunID: "run-1", CWD: t.TempDir()}, PlanRequest{})
	if _, err := runner.Run(paths, Options{RunID: "run-1", LocalConcurrency: 1, EnvMode: model.EnvModeNone}, Observer{}); err != nil {
		t.Fatal(err)
	}
	// Leave the run as an interrupted one would: no summary, and a job that
	// never started.
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if err := os.Remove(filepath.Join(runDir, "summary.json")); err != nil {
		t.Fatal(err)
	}
	commands = append(commands, model.QueuedCommand{ID: "never", Command: []string{"true"}})
	if err := state.WriteJSON(filepath.Join(runDir, "commands.json"), model.Queue{Commands: commands}); err != nil {
		t.Fatal(err)
	}
	writePlanQueue(t, paths, commands...)

	planned, _, err := runner.PreviewRun(paths, nil, PlanRequest{Selection: model.ResultSelection(true, true, false), SourceRunID: "run-1"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]bool{"bad": true, "never": true}; !reflect.DeepEqual(planned.Plan.Execute, want) {
		t.Fatalf("Execute = %v, want %v", planned.Plan.Execute, want)
	}
}

func TestPreviewRunCopiesSavedSourceWithoutChangingNextQueue(t *testing.T) {
	runner, paths := testRunner(t)
	runner.Executors = executor.NewRegistry(runner.Store, func(string, ...any) {})
	runner.NewJobID = func() string { return "copy-id" }
	source := model.Queue{Commands: []model.QueuedCommand{{ID: "source-job", Command: []string{"true"}}}}
	if err := state.WriteJSON(paths.QueueFile, source); err != nil {
		t.Fatal(err)
	}
	beginPlanned(t, runner, paths, Start{RunID: "source-run", CWD: t.TempDir()}, PlanRequest{})
	if code, err := runner.Run(paths, Options{RunID: "source-run", LocalConcurrency: 1, EnvMode: model.EnvModeNone}, Observer{}); err != nil || code != 0 {
		t.Fatalf("source run = %d, %v", code, err)
	}
	next := model.Queue{DefaultExecutor: "local", Commands: []model.QueuedCommand{{ID: "next-job", Command: []string{"false"}}}}
	if err := state.WriteJSON(paths.QueueFile, next); err != nil {
		t.Fatal(err)
	}
	before, err := project.QueueRevision(paths)
	if err != nil {
		t.Fatal(err)
	}
	planned, revision, err := runner.PreviewRun(paths, nil, PlanRequest{SourceRunID: "source-run", SourcePolicy: SourceCopyRun}, before)
	if err != nil {
		t.Fatal(err)
	}
	if !planned.SnapshotFromSource || !strings.HasPrefix(revision, before+".") || len(planned.Queue.Commands) != 1 || planned.Queue.Commands[0].Origin == nil || planned.Queue.Commands[0].Origin.RunID != "source-run" {
		t.Fatalf("planned source snapshot = %+v, revision %s; want copied source snapshot at revision %s", planned, revision, before)
	}
	left, err := state.LoadQueue(paths.QueueFile)
	if err != nil || !reflect.DeepEqual(left.Commands, next.Commands) {
		t.Fatalf("next queue = %+v, %v; want unchanged %+v", left, err, next)
	}
	if after, _ := project.QueueRevision(paths); after != before {
		t.Fatalf("preview changed revision: %s -> %s", before, after)
	}
}

func TestSavedResubmitOptionsStayWithExecutedTasks(t *testing.T) {
	runner, paths := testRunner(t)
	source := model.Queue{Commands: []model.QueuedCommand{
		{ID: "grid", Command: []string{"true"}, Executor: "slurm", Array: &model.ArraySpec{First: 1, Last: 3}},
	}}
	dir := filepath.Join(paths.RunsDir, "source-run")
	if err := state.WriteJSON(filepath.Join(dir, "commands.json"), source); err != nil {
		t.Fatal(err)
	}
	results := []model.JobResult{{ID: "grid-1", ExitCode: 1}, {ID: "grid-2"}, {ID: "grid-3", ExitCode: 1}}
	if err := state.WriteJSON(filepath.Join(dir, "summary.json"), model.RunSummary{RunID: "source-run", Results: results}); err != nil {
		t.Fatal(err)
	}
	saved := map[string][]string{"grid-1": {"--exclude=ks600"}, "grid-2": {"--mem=8G"}}
	if err := runner.Store.SaveResubmitOptions(dir, saved); err != nil {
		t.Fatal(err)
	}
	writePlanQueue(t, paths, source.Commands...)
	request := PlanRequest{SourceRunID: "source-run", SourcePolicy: SourceCopyRun, Selection: "failed", PartialArray: true, UseResubmitOptions: true}
	planned, revision, err := runner.PreviewRun(paths, nil, request, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string][]string{"grid-1": {"--exclude=ks600"}}; !reflect.DeepEqual(planned.Plan.ResubmitOptions, want) || !planned.Plan.Execute["grid-3"] {
		t.Fatalf("plan = %+v; want only grid-1 to receive options, grid-2 carried and grid-3 unchanged", planned.Plan)
	}
	request.UseResubmitOptions = false
	if _, _, err := runner.PreviewRun(paths, nil, request, revision); !errors.Is(err, ErrPlanChanged) {
		t.Fatalf("dropping the previewed options did not invalidate the revision: %v", err)
	}
	request.UseResubmitOptions = true
	request.SourcePolicy = SourceKeepQueue
	if _, _, err := runner.PreviewRun(paths, nil, request, ""); err == nil || !strings.Contains(err.Error(), "--run-id") {
		t.Fatalf("a queued array with matching IDs must not receive saved options: %v", err)
	}
}

func TestPlanRunFromAnotherProjectAppliesTheSelectionToTheSource(t *testing.T) {
	runner, source := testRunner(t)
	runner.Executors = executor.NewRegistry(runner.Store, func(string, ...any) {})
	runner.Environment = run.EnvironmentNames{ArrayTaskID: "ROTARI_ARRAY_TASK_ID"}
	if err := state.WriteJSON(source.QueueFile, model.Queue{Commands: []model.QueuedCommand{
		{ID: "ok", Command: []string{"true"}},
		{ID: "bad", Command: []string{"sh", "-c", "exit 2"}},
		{ID: "sweep", Command: []string{"sh", "-c", `test "$ROTARI_ARRAY_TASK_ID" != 2`}, Array: &model.ArraySpec{First: 1, Last: 3}},
	}}); err != nil {
		t.Fatal(err)
	}
	beginPlanned(t, runner, source, Start{RunID: "source-run", CWD: t.TempDir()}, PlanRequest{})
	if code, err := runner.Run(source, Options{RunID: "source-run", LocalConcurrency: 1, EnvMode: model.EnvModeNone}, Observer{}); err != nil || code == 0 {
		t.Fatalf("source run = %d, %v; want failed run", code, err)
	}
	destination, err := state.ResolveProjectPaths(source.BaseDir, "elsewhere")
	if err != nil {
		t.Fatal(err)
	}
	request := PlanRequest{
		Selection: model.ResultSelection(true, true, false), SourceRunID: "source-run", SourcePolicy: SourceCopyRun,
		SourceProject: source.ProjectName, PartialArray: true, MatchBy: model.MatchByIDAndFingerprint,
	}
	planned, _, err := runner.PreviewRun(destination, nil, request, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]bool{"bad": true, "sweep-2": true}; !reflect.DeepEqual(planned.Plan.Execute, want) || len(planned.Plan.CarriedResults) != 0 {
		t.Fatalf("Execute = %v, carried %v; want %v and nothing carried", planned.Plan.Execute, planned.Plan.CarriedResults, want)
	}
	for _, command := range planned.Queue.Commands {
		if command.Origin != nil || command.MarkedStatus != model.StatusUnfinished {
			t.Errorf("snapshot job %s: origin %#v, mark %q; want no origin and unfinished", command.ID, command.Origin, command.MarkedStatus)
		}
	}
	if planned.Request.Selection != "" || planned.Request.SourceRunID != "" || planned.Request.MatchBy != "" {
		t.Errorf("planned request = %+v; want no selection, source run, or matching left for the run", planned.Request)
	}
	if _, err := os.Stat(destination.ProjectDir); !os.IsNotExist(err) {
		t.Errorf("preview created the destination: %v", err)
	}
	request.Filter.Changed = true
	if _, _, err := runner.PreviewRun(destination, nil, request, ""); err == nil || !strings.Contains(err.Error(), "--filter-changed") {
		t.Errorf("--filter-changed from another project: error %v, want a rejection", err)
	}
}

func TestPlanRunReportsFailedSourceJobsOmittedByNonEmptyQueue(t *testing.T) {
	runner, paths := testRunner(t)
	runner.Executors = executor.NewRegistry(runner.Store, func(string, ...any) {})
	source := model.Queue{Commands: []model.QueuedCommand{
		{ID: "kept", Command: []string{"sh", "-c", "exit 2"}},
		{ID: "omitted-a", Command: []string{"sh", "-c", "exit 3"}},
		{ID: "omitted-b", Command: []string{"sh", "-c", "exit 4"}},
	}}
	if err := state.WriteJSON(paths.QueueFile, source); err != nil {
		t.Fatal(err)
	}
	beginPlanned(t, runner, paths, Start{RunID: "source-run", CWD: t.TempDir()}, PlanRequest{})
	if code, err := runner.Run(paths, Options{RunID: "source-run", LocalConcurrency: 1, EnvMode: model.EnvModeNone}, Observer{}); err != nil || code == 0 {
		t.Fatalf("source run = %d, %v; want failed run", code, err)
	}
	queue := model.Queue{Commands: []model.QueuedCommand{
		{ID: "kept", Command: []string{"sh", "-c", "exit 2"}},
		{ID: "new", Command: []string{"true"}},
	}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	planned, _, err := runner.PreviewRun(paths, nil, PlanRequest{
		Selection: model.ResultSelection(true, true, false), SourceRunID: "source-run",
		SourcePolicy: SourceCopyIfEmpty,
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(planned.OmittedSourceJobs, []string{"omitted-a", "omitted-b"}) {
		t.Fatalf("omitted source jobs = %v; want [omitted-a omitted-b]", planned.OmittedSourceJobs)
	}
	if !reflect.DeepEqual(planned.Plan.Execute, map[string]bool{"kept": true, "new": true}) {
		t.Fatalf("queue plan changed while reporting omissions: %v", planned.Plan.Execute)
	}
}

// TestPlanRunRefusesASelectionThatExecutesNoJob checks that a run or retry
// whose selection leaves every job carried fails before it is recorded, and
// lists the carried jobs' failure causes so a mistyped cause can be fixed
// (RUN-23).
func TestPlanRunRefusesASelectionThatExecutesNoJob(t *testing.T) {
	runner, paths := testRunner(t)
	runner.Executors = executor.NewRegistry(runner.Store, func(string, ...any) {})
	runSource := func(runID string, wantFailed bool, commands ...model.QueuedCommand) {
		t.Helper()
		writePlanQueue(t, paths, commands...)
		beginPlanned(t, runner, paths, Start{RunID: runID, CWD: t.TempDir()}, PlanRequest{})

		if code, err := runner.Run(paths, Options{RunID: runID, LocalConcurrency: 1, EnvMode: model.EnvModeNone}, Observer{}); err != nil || (code != 0) != wantFailed {
			t.Fatalf("run %s = %d, %v", runID, code, err)
		}
	}
	retry := func(sourceRunID string, policy SourcePolicy, filter jobfilter.Filter) error {
		_, _, err := runner.PreviewRun(paths, nil, PlanRequest{
			Selection: model.ResultSelection(true, true, false), Filter: filter,
			SourceRunID: sourceRunID, SourcePolicy: policy,
		}, "")
		return err
	}

	runSource("failed-run", true,
		model.QueuedCommand{ID: "ok", Command: []string{"true"}},
		model.QueuedCommand{ID: "bad", Command: []string{"sh", "-c", "exit 3"}},
	)
	if err := retry("failed-run", SourceCopyRun, jobfilter.Filter{FailureCauses: []string{"error"}}); err != nil {
		t.Fatalf("retry of the failed job's cause: %v", err)
	}
	err := retry("failed-run", SourceCopyRun, jobfilter.Filter{FailureCauses: []string{"oom"}})
	if err == nil || !strings.HasPrefix(err.Error(), "run failed-run has no jobs matching selection\n") ||
		!strings.Contains(err.Error(), "1 succeeded, 1 failed") || !strings.Contains(err.Error(), "  1 'error'") {
		t.Fatalf("retry of a cause no job has: error %v, want no match listing the cause error", err)
	}

	runSource("passed-run", false, model.QueuedCommand{ID: "ok", Command: []string{"true"}})
	if err := retry("passed-run", SourceCopyRun, jobfilter.Filter{}); err == nil ||
		!strings.HasPrefix(err.Error(), "run passed-run has no jobs matching selection\n") || !strings.Contains(err.Error(), "1 succeeded") {
		t.Fatalf("retry of a run that passed: error %v, want no match", err)
	}
	writePlanQueue(t, paths, model.QueuedCommand{ID: "ok", Command: []string{"true"}})
	if err := retry("", SourceCopyIfEmpty, jobfilter.Filter{}); err == nil ||
		!strings.HasPrefix(err.Error(), `queue "demo" has no jobs matching selection`+"\n") {
		t.Fatalf("retry of a queue whose jobs passed: error %v, want no match", err)
	}
}

// TestPlanRunAcceptsRootLevelOutputsAndRefusesUnsearchablePatterns checks
// that a pattern with no directory needs no watched directory, and that a
// pattern the wrapper cannot search is refused before acceptance.
func TestPlanRunAcceptsRootLevelOutputsAndRefusesUnsearchablePatterns(t *testing.T) {
	runner, paths := testRunner(t)
	queue := model.Queue{Commands: []model.QueuedCommand{{
		ID: "job", Command: []string{"true"}, WorkingDirectory: "work", RequireWritten: []string{"summary.csv"},
	}}}
	if _, err := runner.PlanRun(paths, queue, PlanRequest{CWD: t.TempDir()}); err != nil {
		t.Fatalf("plan with a root-level output and no watched directory: %v", err)
	}
	queue.Commands[0].RequireWritten = []string{"out/$ROTARI_JOB_DIR/x"}
	if _, err := runner.PlanRun(paths, queue, PlanRequest{CWD: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "other than at its start") {
		t.Fatalf("plan with $ROTARI_JOB_DIR inside a pattern = %v; want it refused", err)
	}
}
