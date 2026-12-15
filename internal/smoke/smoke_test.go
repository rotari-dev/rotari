package smoke

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestParseConfigAndOverrides(t *testing.T) {
	settings, err := ParseConfig(map[string]any{
		"env":              map[string]any{"EPOCHS": int64(1), "DATA": "tiny"},
		"slurm_options":    []any{"--partition=debug"},
		"executor_options": []any{"--generic"},
		"timeout":          "5m",
		"expect_written":   []any{"out/*.csv"},
		"per_matrix":       "first",
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{
		Env: []string{"DATA=tiny", "EPOCHS=1"}, ExecutorOptions: []string{"--generic"},
		ExecutorOptionsByExecutor: map[string][]string{"slurm": {"--partition=debug"}},
		Timeout:                   "5m", ExpectWritten: []string{"out/*.csv"}, PerMatrix: PerMatrixFirst,
	}
	if !reflect.DeepEqual(settings, want) {
		t.Fatalf("settings = %#v, want %#v", settings, want)
	}

	applied := settings.Apply(Overrides{Env: []string{"EPOCHS=2", "SEED=7"}, ExecutorOptions: []string{"--qos=test"}, Timeout: "30s"})
	if !reflect.DeepEqual(applied.Env, []string{"DATA=tiny", "EPOCHS=2", "SEED=7"}) || !reflect.DeepEqual(applied.ExecutorOptions, []string{"--qos=test"}) || applied.ExecutorOptionsByExecutor != nil || applied.Timeout != "30s" {
		t.Fatalf("applied = %#v, want env merged by key and executor options and timeout replaced", applied)
	}

	for _, test := range []struct {
		value any
		want  string
	}{
		{"x", "must be a table"},
		{map[string]any{"envs": map[string]any{}}, "unknown config key smoke.envs"},
		{map[string]any{"local_options": []any{"x"}}, "unknown config key smoke.local_options"},
		{map[string]any{"timeout": int64(5)}, "smoke.timeout must be a string"},
		{map[string]any{"expect_written": "out"}, "smoke.expect_written must be a list of strings"},
		{map[string]any{"env": map[string]any{"A": []any{"x"}}}, "smoke.env.A must be a string or a number"},
	} {
		if _, err := ParseConfig(test.value); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("ParseConfig(%#v) error = %v, want %q", test.value, err, test.want)
		}
	}
}

func TestValidate(t *testing.T) {
	for _, test := range []struct {
		settings Settings
		watching bool
		want     string
	}{
		{Settings{Env: []string{"ROTARI_SMOKE=0"}}, false, "ROTARI_SMOKE is set to 1"},
		{Settings{Env: []string{"1BAD=x"}}, false, "invalid smoke environment entry"},
		{Settings{Timeout: "10ms"}, false, "timeout"},
		{Settings{PerMatrix: "some"}, false, "invalid smoke per_matrix"},
		{Settings{ExpectWritten: []string{"out/["}}, true, "smoke expect_written"},
		{Settings{ExpectWritten: []string{"out/*"}}, false, "--watch-dir"},
	} {
		if err := test.settings.Validate(test.watching); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("Validate(%#v) error = %v, want %q", test.settings, err, test.want)
		}
	}
	if err := (Settings{ExpectWritten: []string{"/abs/{a,b}/*.csv", "rel/**"}, Timeout: "1m", PerMatrix: PerMatrixAll}).Validate(true); err != nil {
		t.Fatal(err)
	}
}

func trialSource() (model.Queue, run.Plan) {
	matrix := func(value string) *model.MatrixSpec {
		return &model.MatrixSpec{GroupID: "g1", BaseName: "train", BaseEnvironment: []string{"DATA=full"},
			Dimensions: []model.MatrixDimension{{Name: "SEED", Values: []string{"1", "2"}}}, Values: []model.MatrixValue{{Name: "SEED", Value: value}}}
	}
	retry := 3
	queue := model.Queue{DefaultExecutor: "slurm", Commands: []model.QueuedCommand{
		{ID: "prep", Name: "prep", Command: []string{"true"}},
		{ID: "t1", Name: "train-SEED1", Command: []string{"train"}, Environment: []string{"DATA=full", "SEED=1"}, Matrix: matrix("1"), DependsOn: []string{"prep"}, Retry: &retry},
		{ID: "t2", Name: "train-SEED2", Command: []string{"train"}, Environment: []string{"DATA=full", "SEED=2"}, Matrix: matrix("2"), DependsOn: []string{"prep"}, Retry: &retry},
		{ID: "arr", Name: "arr", Command: []string{"task"}, Array: &model.ArraySpec{First: 1, Last: 3}, Executor: "local", ExecutorOptions: []string{"--x"}},
		{ID: "eval", Name: "eval", Command: []string{"eval"}, DependsOn: []string{"train"}, Timeout: "2h"},
	}}
	plan := run.Plan{
		Execute:        map[string]bool{"t1": true, "t2": true, "arr-1": true, "arr-2": true, "arr-3": true, "eval": true},
		CarriedResults: map[string]model.JobResult{"prep": {ID: "prep"}},
	}
	return queue, plan
}

func sequentialIDs() func() string {
	next := 0
	return func() string {
		next++
		return "new-" + string(rune('0'+next))
	}
}

func commandByID(t *testing.T, queue model.Queue, id string) model.QueuedCommand {
	t.Helper()
	for _, command := range queue.Commands {
		if command.ID == id {
			return command
		}
	}
	t.Fatalf("queue has no job %q: %#v", id, queue.Commands)
	return model.QueuedCommand{}
}

func TestBuildQueueAppliesSettingsToEveryExecutedJob(t *testing.T) {
	source, plan := trialSource()
	settings := Settings{Env: []string{"DATA=tiny"}, ExecutorOptionsByExecutor: map[string][]string{"slurm": {"--partition=debug"}}, Timeout: "1m"}
	trial, err := BuildQueue("demo", source, plan, settings, "slurm", sequentialIDs())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(trial.Commands))
	for _, command := range trial.Commands {
		ids = append(ids, command.ID)
		if command.Retry == nil || *command.Retry != 0 || command.Timeout != "1m" || command.MarkedStatus != model.StatusUnfinished {
			t.Errorf("job %s retry=%v timeout=%q marked=%q, want no retries, the smoke timeout, and unfinished", command.ID, command.Retry, command.Timeout, command.MarkedStatus)
		}
	}
	if !reflect.DeepEqual(ids, []string{"t1", "t2", "arr", "eval"}) {
		t.Fatalf("jobs = %q, want the executed jobs, without the carried prep", ids)
	}
	t1 := commandByID(t, trial, "t1")
	if t1.Matrix == nil || !reflect.DeepEqual(t1.Matrix.BaseEnvironment, []string{"DATA=tiny", "ROTARI_SMOKE=1"}) || !reflect.DeepEqual(t1.Environment, []string{"DATA=tiny", "ROTARI_SMOKE=1", "SEED=1"}) {
		t.Fatalf("t1 = %#v, want the override in the matrix base environment", t1)
	}
	if err := model.ValidateQueueDependencies(trial.Commands); err != nil {
		t.Fatalf("trial queue is invalid: %v", err)
	}
	if !reflect.DeepEqual(t1.ExecutorOptions, []string{"--partition=debug"}) || !reflect.DeepEqual(commandByID(t, trial, "arr").ExecutorOptions, []string{"--x"}) {
		t.Fatal("want slurm options only on the jobs that use slurm")
	}
	if eval := commandByID(t, trial, "eval"); !reflect.DeepEqual(eval.Environment, []string{"DATA=tiny", "ROTARI_SMOKE=1"}) {
		t.Fatalf("eval environment = %q", eval.Environment)
	}
	if source.Commands[1].Environment[0] != "DATA=full" || *source.Commands[1].Retry != 3 {
		t.Fatal("BuildQueue changed the source queue")
	}
}

func TestBuildQueuePerMatrixFirst(t *testing.T) {
	source, plan := trialSource()
	trial, err := BuildQueue("demo", source, plan, Settings{PerMatrix: PerMatrixFirst}, "slurm", sequentialIDs())
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(trial.Commands))
	for _, command := range trial.Commands {
		ids = append(ids, command.ID)
	}
	if !reflect.DeepEqual(ids, []string{"t1", "arr", "eval"}) {
		t.Fatalf("jobs = %q, want one matrix member", ids)
	}
	if arr := commandByID(t, trial, "arr"); !reflect.DeepEqual(model.ArrayTaskIDs(arr.Array), []int{1}) {
		t.Fatalf("array = %#v, want its first task", arr.Array)
	}
	if t1 := commandByID(t, trial, "t1"); !reflect.DeepEqual(t1.Environment, []string{"DATA=full", "SEED=1", "ROTARI_SMOKE=1"}) {
		t.Fatalf("t1 environment = %q", t1.Environment)
	}
}

func TestBuildQueueRefusesMatrixDimensionOverride(t *testing.T) {
	source, plan := trialSource()
	if _, err := BuildQueue("demo", source, plan, Settings{Env: []string{"SEED=9"}}, "slurm", sequentialIDs()); err == nil || !strings.Contains(err.Error(), `SEED: it is a dimension of matrix "train"`) {
		t.Fatalf("error = %v", err)
	}
	plan.Execute = map[string]bool{"eval": true}
	plan.CarriedResults = map[string]model.JobResult{"prep": {ID: "prep"}, "t1": {ID: "t1"}, "t2": {ID: "t2"}}
	if _, err := BuildQueue("demo", source, plan, Settings{Env: []string{"SEED=9"}}, "slurm", sequentialIDs()); err != nil {
		t.Fatalf("a matrix the trial does not run should not refuse its dimension: %v", err)
	}
}

func TestEvaluate(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "run1")
	// attempt makes jobID's attempt with a log and, when check is not nil,
	// the output check the run recorded for it.
	attempt := func(jobID string, check *model.OutputCheck) string {
		attemptID := "att_" + jobID
		dir := filepath.Join(runDir, jobID, "attempts", attemptID)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "output"), []byte("log\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if check != nil {
			if err := state.WriteJSON(filepath.Join(dir, model.OutputCheckFileName), *check); err != nil {
				t.Fatal(err)
			}
		}
		return attemptID
	}
	declared := []string{"out/*.csv", "/data/**/*.pt"}
	job := func(id, status string, exitCode int, attemptID string) runlineage.Job {
		return runlineage.Job{Spec: model.JobSpec{ID: id, Name: id, ExpectWritten: declared}, Status: status, Result: model.JobResult{ID: id, ExitCode: exitCode, AttemptID: attemptID, LastOutputLine: "boom"}}
	}
	blockedJob := job("blocked", runlineage.StatusBlocked, 1, "")
	blockedJob.Result.Error = "blocked by failed dependency bad"
	trial := runlineage.Run{Jobs: []runlineage.Job{
		job("good", runlineage.StatusSuccess, 0, attempt("good", &model.OutputCheck{})),
		job("nowrite", runlineage.StatusSuccess, 0, attempt("nowrite", &model.OutputCheck{MissingExpected: declared})),
		job("nolist", runlineage.StatusSuccess, 0, attempt("nolist", nil)),
		job("bad", runlineage.StatusFailed, 2, attempt("bad", nil)),
		blockedJob,
	}}
	verdicts := Evaluate(trial, runDir, Settings{ExpectWritten: declared})

	passed := map[string]bool{}
	for _, verdict := range verdicts {
		passed[verdict.ID] = verdict.Passed
	}
	if !reflect.DeepEqual(passed, map[string]bool{"good": true, "nowrite": false, "nolist": false, "bad": false, "blocked": false}) {
		t.Fatalf("passed = %v", passed)
	}
	if got := verdicts[1].MissingWritten; !reflect.DeepEqual(got, []string{"out/*.csv", "/data/**/*.pt"}) {
		t.Fatalf("nowrite missing = %q", got)
	}
	if verdicts[2].WrittenNote == "" {
		t.Fatal("want a note when the job left no list of written files")
	}
	bad := verdicts[3]
	if bad.ExitCode == nil || *bad.ExitCode != 2 || bad.Cause == "" || bad.Evidence != "boom" || len(bad.Logs) != 1 || filepath.Base(bad.Logs[0]) != "output" || bad.MissingWritten != nil {
		t.Fatalf("bad = %#v, want its exit code, cause, evidence, and log", bad)
	}
	if blocked := verdicts[4]; blocked.ExitCode != nil || blocked.Cause != model.FailureKindBlocked || blocked.Logs != nil || !strings.Contains(blocked.Suggestion, "rotari run --smoke again") {
		t.Fatalf("blocked = %#v", blocked)
	}
	if Passed(verdicts) || !Passed(verdicts[:1]) || Passed(nil) {
		t.Fatal("Passed should require at least one verdict, all passing")
	}

	record := Record{SourceProject: "demo", Finished: true, Jobs: verdicts[:1], Passed: true}
	if err := WriteRecord(state.NewStore(0o755, 0o644), runDir, record); err != nil {
		t.Fatal(err)
	}
	read, err := ReadRecord(runDir)
	if err != nil || read == nil || !reflect.DeepEqual(*read, record) {
		t.Fatalf("ReadRecord = %#v, %v", read, err)
	}
	if read, err := ReadRecord(t.TempDir()); read != nil || err != nil {
		t.Fatalf("ReadRecord without a record = %#v, %v", read, err)
	}
}

func TestEvaluateIncludesPerJobOutputDeclarations(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "run")
	attemptDir := filepath.Join(runDir, "job", "attempts", "att_job")
	if err := os.MkdirAll(attemptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// The run recorded that the job's warning-only declaration had no match.
	if err := state.WriteJSON(filepath.Join(attemptDir, model.OutputCheckFileName), model.OutputCheck{MissingExpected: []string{"out/optional.csv"}}); err != nil {
		t.Fatal(err)
	}
	job := runlineage.Job{
		Spec: model.JobSpec{
			ID: "job", ExpectWritten: []string{"out/optional.csv"}, RequireWritten: []string{"out/*.csv"},
		},
		Status: runlineage.StatusSuccess,
		Result: model.JobResult{ID: "job", ExitCode: 0, AttemptID: "att_job"},
	}
	verdicts := Evaluate(runlineage.Run{Jobs: []runlineage.Job{job}}, runDir, Settings{})
	if len(verdicts) != 1 || verdicts[0].Passed ||
		!reflect.DeepEqual(verdicts[0].MissingWritten, []string{"out/optional.csv"}) {
		t.Fatalf("verdicts = %#v, want smoke failure for the per-job optional declaration", verdicts)
	}
}

// TestBuildQueueDeclaresTheSmokeExpectWrittenOnEachJob checks that a smoke
// expect_written pattern becomes each trial job's warning declaration, so
// the trial checks it before acceptance as it checks the job's own, without
// repeating a pattern the job already declares.
func TestBuildQueueDeclaresTheSmokeExpectWrittenOnEachJob(t *testing.T) {
	source, plan := trialSource()
	for index := range source.Commands {
		if source.Commands[index].ID == "eval" {
			source.Commands[index].ExpectWritten = []string{"out/own.txt"}
			source.Commands[index].RequireWritten = []string{"./out/a.csv"}
		}
	}
	trial, err := BuildQueue("demo", source, plan, Settings{ExpectWritten: []string{"out/a.csv", "out/b.csv"}}, "slurm", sequentialIDs())
	if err != nil {
		t.Fatal(err)
	}
	if got := commandByID(t, trial, "eval").ExpectWritten; !reflect.DeepEqual(got, []string{"out/own.txt", "out/b.csv"}) {
		t.Fatalf("eval expect_written = %q, want its own then the smoke pattern it lacks", got)
	}
	if got := commandByID(t, trial, "t2").ExpectWritten; !reflect.DeepEqual(got, []string{"out/a.csv", "out/b.csv"}) {
		t.Fatalf("t2 expect_written = %q, want the smoke patterns", got)
	}
	for _, command := range source.Commands {
		if command.ID != "eval" && len(command.ExpectWritten) > 0 {
			t.Fatalf("BuildQueue changed the source queue: %#v", command)
		}
	}
}
