package jobcontrol

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

type fakeExecutor struct {
	name      string
	cancelled []string
	// unmarked lists jobs cancelled before their cancel marker was written.
	unmarked []string
	// fail, when set, answers a cancel of the job directory.
	fail func(jobDir string) error
}

func (fake *fakeExecutor) Name() string { return fake.name }

func (fake *fakeExecutor) Submit(string, model.JobSpec, []string) (executor.JobHandle, error) {
	return executor.JobHandle{}, nil
}

func (fake *fakeExecutor) Wait(string, executor.JobHandle) model.JobResult { return model.JobResult{} }

func (fake *fakeExecutor) Cancel(jobDir string) error {
	fake.cancelled = append(fake.cancelled, filepath.Base(jobDir))
	if _, err := os.Stat(filepath.Join(jobDir, "cancelled")); err != nil {
		fake.unmarked = append(fake.unmarked, filepath.Base(jobDir))
	}
	if fake.fail != nil {
		return fake.fail(jobDir)
	}
	return nil
}

func testController() (Controller, *fakeExecutor) {
	slurm := &fakeExecutor{name: "slurm"}
	return Controller{Store: state.NewStore(0o700, 0o600), Executors: executor.Registry{"slurm": slurm}}, slurm
}

const testRunID = "20260925-000000-00000000"

func writeJobJSON(t *testing.T, dir, executorName string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "job.json"), []byte(fmt.Sprintf(`{"executor":%q}`, executorName)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNormalizeRunningAttemptIDsRequiresCurrentRunningAttempt(t *testing.T) {
	controller, _ := testController()
	runDir := filepath.Join(t.TempDir(), testRunID)
	jobID := "job-1"
	oldAttempt := state.MakeAttemptID(testRunID, jobID, 0)
	currentAttempt := state.MakeAttemptID(testRunID, jobID, 1)
	oldDir := filepath.Join(runDir, jobID, "attempts", oldAttempt)
	currentDir := filepath.Join(runDir, jobID, "attempts", currentAttempt)
	writeJobJSON(t, oldDir, "slurm")
	writeJobJSON(t, currentDir, "slurm")

	got, err := controller.normalizeRunningAttemptIDs(runDir, testRunID, []string{currentAttempt, "plain"})
	if err != nil || len(got) != 2 || got[0] != jobID || got[1] != "plain" {
		t.Fatalf("current attempt normalization = %#v, %v", got, err)
	}
	if _, err := controller.normalizeRunningAttemptIDs(runDir, testRunID, []string{oldAttempt}); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("Latest attempt: %q (running)", currentAttempt)) {
		t.Fatalf("stale attempt error = %v", err)
	}
	if _, err := controller.normalizeRunningAttemptIDs(runDir, "other-run", []string{currentAttempt}); err == nil || !strings.Contains(err.Error(), "belongs to run") {
		t.Fatalf("foreign attempt error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(currentDir, "finished_at"), []byte(now()), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.normalizeRunningAttemptIDs(runDir, testRunID, []string{currentAttempt}); err == nil || !strings.Contains(err.Error(), "is finished") {
		t.Fatalf("finished attempt error = %v", err)
	}
	pendingID := state.MakeAttemptID(testRunID, "pending", 0)
	if err := os.MkdirAll(filepath.Join(runDir, "pending", "attempts", pendingID), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := controller.normalizeRunningAttemptIDs(runDir, testRunID, []string{pendingID}); err == nil || !strings.Contains(err.Error(), "is pending") {
		t.Fatalf("pending attempt error = %v", err)
	}
}

func TestCancelJobsCancelsOwnedAndMarksUnsubmittedJobs(t *testing.T) {
	controller, slurm := testController()
	runDir := filepath.Join(t.TempDir(), testRunID)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "commands.json"), []byte(`{"commands":[{"id":"submitted","command":["true"]},{"id":"waiting","command":["true"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	writeJobJSON(t, filepath.Join(runDir, "submitted"), "slurm")
	message, err := controller.cancelJobs(runDir, "demo", testRunID, []string{"submitted", "waiting"}, &cancelRecorder{})
	if err != nil || !strings.Contains(message, "Jobs: 2") {
		t.Fatalf("cancelJobs() = %q, %v", message, err)
	}
	if len(slurm.cancelled) != 1 || slurm.cancelled[0] != "submitted" {
		t.Fatalf("cancelled = %#v, want the submitted job", slurm.cancelled)
	}
	// A scheduler without job history keeps no result for a job deleted while
	// queued, so only the marker tells the run that the job was cancelled.
	if len(slurm.unmarked) != 0 {
		t.Fatalf("jobs cancelled without a cancel marker: %#v", slurm.unmarked)
	}
	if _, err := os.Stat(filepath.Join(runDir, "waiting", "cancelled")); err != nil {
		t.Fatalf("unsubmitted job was not marked cancelled: %v", err)
	}
	if _, err := controller.cancelJobs(runDir, "demo", testRunID, []string{"unknown"}, &cancelRecorder{}); err == nil || err.Error() != `job "unknown" is not found` {
		t.Fatalf("unknown job error = %v", err)
	}
}

func TestSelectJobsFiltersUnfinishedJobs(t *testing.T) {
	controller, _ := testController()
	runDir := filepath.Join(t.TempDir(), testRunID)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "commands.json"), []byte(`{"commands":[
		{"id":"train-a","name":"train","stage":"fit","command":["python","train.py"]},
		{"id":"train-b","name":"train","stage":"fit","command":["python","train.py"]},
		{"id":"eval","name":"eval","stage":"score","command":["python","eval.py"]},
		{"id":"done","name":"done","stage":"fit","command":["true"]},
		{"id":"waiting","name":"waiting","stage":"fit","command":["sh","wait.sh"]}
	]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 9, 30, 10, 0, 0, 0, time.UTC)
	writeRunning := func(jobID, host string, start time.Time) {
		dir := filepath.Join(runDir, jobID)
		writeJobJSON(t, dir, "slurm")
		status := fmt.Sprintf(`{"phase":"running","hosts":[%q],"started_at":%q}`, host, start.Format(time.RFC3339))
		if err := os.WriteFile(filepath.Join(dir, "status.json"), []byte(status), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeRunning("train-a", "gpu-1", started)
	writeRunning("train-b", "cpu-1", started.Add(time.Hour))
	writeRunning("eval", "gpu-2", started)
	writeRunning("done", "gpu-1", started)
	if err := os.WriteFile(filepath.Join(runDir, "done", "finished_at"), []byte(now()), 0o600); err != nil {
		t.Fatal(err)
	}
	// The run has taken done's result, so no retry follows.
	if err := os.WriteFile(filepath.Join(runDir, "done", state.FinalResultFileName), []byte(`{"id":"done","exit_code":0}`), 0o600); err != nil {
		t.Fatal(err)
	}
	now := started.Add(3 * time.Hour)
	for _, test := range []struct {
		name      string
		selection Selection
		want      string
	}{
		{"by name", Selection{Names: []string{"train"}}, "train-a,train-b"},
		{"by stage includes pending", Selection{Scope: model.CommandSelector{Stage: "fit"}}, "train-a,train-b,waiting"},
		{"running only", Selection{Scope: model.CommandSelector{Stage: "fit"}, States: []string{StateRunning}}, "train-a,train-b"},
		{"pending only", Selection{States: []string{StatePending}}, "waiting"},
		{"command", Selection{Filter: jobfilter.Filter{Command: `eval\.py`}}, "eval"},
		{"host", Selection{Filter: jobfilter.Filter{Hosts: []string{"gpu-*"}}}, "eval,train-a"},
		{"longer than", Selection{Filter: jobfilter.Filter{LongerThan: 150 * time.Minute}}, "eval,train-a"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := controller.selectJobs(runDir, test.selection, now)
			if err != nil || strings.Join(got, ",") != test.want {
				t.Fatalf("selectJobs() = %v, %v, want %s", got, err, test.want)
			}
		})
	}
	if _, err := controller.selectJobs(runDir, Selection{Names: []string{"missing"}}, now); err == nil || err.Error() != `job name "missing" not found` {
		t.Fatalf("unknown name error = %v", err)
	}
	if _, err := controller.selectJobs(runDir, Selection{Names: []string{"done"}}, now); err == nil || err.Error() != "no unfinished jobs match the selection" {
		t.Fatalf("finished-only selection error = %v", err)
	}
	if _, err := controller.selectJobs(runDir, Selection{Scope: model.CommandSelector{Stage: "fit", Matrix: "grid"}}, now); err == nil || err.Error() != "--stage cannot be combined with --matrix" {
		t.Fatalf("stage and matrix scope error = %v", err)
	}

	// A status.json that cannot be decoded fails a host or time condition,
	// naming it, and is not read without one.
	damaged := filepath.Join(runDir, "train-b", "status.json")
	if err := os.WriteFile(damaged, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := controller.selectJobs(runDir, Selection{Filter: jobfilter.Filter{Hosts: []string{"gpu-*"}}}, now); err == nil || !strings.Contains(err.Error(), damaged) || !strings.Contains(err.Error(), "job train-b") {
		t.Fatalf("selectJobs() with a damaged status.json = %v, %v, want an error naming train-b and %s", got, err, damaged)
	}
	if got, err := controller.selectJobs(runDir, Selection{Filter: jobfilter.Filter{Command: `train\.py`}}, now); err != nil || strings.Join(got, ",") != "train-a,train-b" {
		t.Fatalf("selectJobs() without a host or time condition = %v, %v, want train-a,train-b", got, err)
	}
}

func TestControlRejectsUnsupportedOperationAndIdleProject(t *testing.T) {
	controller, _ := testController()
	baseDir := t.TempDir()
	if _, err := controller.Control(baseDir, "demo", "", nil, "pause"); err == nil || err.Error() != "unsupported job operation: pause" {
		t.Fatalf("pause error = %v", err)
	}
	if _, err := controller.Control(baseDir, "demo", "", nil, "suspend"); err == nil || err.Error() != `project "demo" is not running` {
		t.Fatalf("idle project error = %v", err)
	}
}

func TestFinishCancelMessage(t *testing.T) {
	paths, err := state.ResolveProjectPaths(t.TempDir(), "default")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ProjectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	message, err := finishCancelMessage("Cancel requested", paths, "run-1", false)
	if err != nil || !strings.Contains(message, "Inspect status") || !strings.Contains(message, "rotari show --run-id run-1") || strings.Contains(message, "Cancellation complete") {
		t.Fatalf("message = %q, %v, want inspect hint without waiting", message, err)
	}

	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(paths.LockFile, model.LockInfo{PID: os.Getpid(), Host: host, RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		_ = os.Remove(paths.LockFile)
	}()
	message, err = finishCancelMessage("Cancel requested", paths, "run-1", true)
	if err != nil || !strings.Contains(message, "Cancellation complete") {
		t.Fatalf("message = %q, %v, want cancellation complete", message, err)
	}
}

func TestRunnerHostMismatch(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if _, mismatch := runnerHostMismatch(model.LockInfo{Host: strings.ToUpper(host)}); mismatch {
		t.Fatal("same host with different case was a mismatch")
	}
	if recorded, mismatch := runnerHostMismatch(model.LockInfo{Host: host + "-other"}); !mismatch || recorded != host+"-other" {
		t.Fatalf("other host = %q, %v", recorded, mismatch)
	}
}

// TestSelectJobsReadsWhetherTheRunTookTheResult checks that a job is
// finished for job control only once the run has recorded its final result:
// a failed attempt waiting out its retry delay is pending, as the run will
// run it again, and a job blocked before any attempt is finished.
func TestSelectJobsReadsWhetherTheRunTookTheResult(t *testing.T) {
	controller, _ := testController()
	runDir := filepath.Join(t.TempDir(), testRunID)
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "commands.json"), []byte(`{"commands":[
		{"id":"retrying","name":"retrying","command":["false"]},
		{"id":"final","name":"final","command":["false"]},
		{"id":"blocked","name":"blocked","command":["true"]}
	]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	writeFile := func(path, data string) {
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, jobID := range []string{"retrying", "final"} {
		dir := filepath.Join(runDir, jobID, "attempts", state.MakeAttemptID(testRunID, jobID, 0))
		writeJobJSON(t, dir, "slurm")
		writeFile(filepath.Join(dir, "status.json"), `{"phase":"finished","exit_code":1}`)
		writeFile(filepath.Join(dir, "finished_at"), now())
		if jobID == "final" {
			writeFile(filepath.Join(dir, state.FinalResultFileName), `{"id":"final","exit_code":1}`)
		}
	}
	if err := os.MkdirAll(filepath.Join(runDir, "blocked"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeFile(filepath.Join(runDir, "blocked", state.FinalResultFileName), `{"id":"blocked","exit_code":1,"blocked":true}`)

	for _, test := range []struct {
		name   string
		states []string
		want   string
	}{
		{"unfinished", nil, "retrying"},
		{"pending", []string{StatePending}, "retrying"},
		{"finished", []string{StateFinished}, "blocked,final"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := controller.selectJobs(runDir, Selection{States: test.states}, time.Now())
			if err != nil || strings.Join(got, ",") != test.want {
				t.Fatalf("selectJobs() = %v, %v, want %s", got, err, test.want)
			}
		})
	}
}

// cancelFixture writes a run of the named Slurm jobs, each with one attempt,
// and returns its directory and the attempts' directories by job ID.
func cancelFixture(t *testing.T, jobIDs ...string) (string, map[string]string) {
	t.Helper()
	runDir := filepath.Join(t.TempDir(), testRunID)
	var commands []string
	attempts := map[string]string{}
	for _, id := range jobIDs {
		commands = append(commands, fmt.Sprintf(`{"id":%q,"command":["true"]}`, id))
		attempts[id] = filepath.Join(runDir, id, "attempts", state.MakeAttemptID(testRunID, id, 0))
		writeJobJSON(t, attempts[id], "slurm")
	}
	if err := os.WriteFile(filepath.Join(runDir, "commands.json"), []byte(`{"commands":[`+strings.Join(commands, ",")+`]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return runDir, attempts
}

// TestCancelLeavesAFinishedAttemptsSchedulerJobAlone cancels jobs whose
// attempt has ended, before the request or while the scheduler was asked,
// and which wait out a retry delay. The scheduler no longer knows such a job
// and fails its cancel; marking the job is enough to stop the retry.
func TestCancelLeavesAFinishedAttemptsSchedulerJobAlone(t *testing.T) {
	controller, slurm := testController()
	runDir, attempts := cancelFixture(t, "ended", "ending")
	finish := func(jobDir string) {
		if err := os.WriteFile(filepath.Join(jobDir, "finished_at"), []byte("2026-12-26T00:00:00Z\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	finish(attempts["ended"])
	slurm.fail = func(jobDir string) error {
		finish(jobDir)
		return errors.New("invalid job id specified")
	}
	recorder := &cancelRecorder{}
	message, err := controller.cancelJobs(runDir, "demo", testRunID, []string{"ended", "ending"}, recorder)
	if err != nil || !strings.Contains(message, "Jobs: 2") {
		t.Fatalf("cancelJobs() = %q, %v", message, err)
	}
	if len(slurm.cancelled) != 1 || slurm.cancelled[0] != filepath.Base(attempts["ending"]) {
		t.Fatalf("cancelled through the scheduler = %v, want only the attempt that had not ended", slurm.cancelled)
	}
	for _, target := range recorder.record.Targets {
		if target.Action != model.CancelByMarker || target.LatestAttemptState != model.CancelAttemptFinished || target.Error != "" {
			t.Errorf("target = %+v, want a finished attempt's job marked", target)
		}
		if _, err := os.Stat(filepath.Join(runDir, target.JobID, "cancelled")); err != nil {
			t.Errorf("job %s was not marked cancelled: %v", target.JobID, err)
		}
		if _, err := os.Stat(filepath.Join(attempts[target.JobID], "cancelled")); err != nil {
			t.Errorf("job %s's ended attempt was not marked cancelled: %v", target.JobID, err)
		}
	}
}

// TestCancelReachesTheJobsAfterOneThatFails cancels jobs of which one cannot
// be cancelled: the others are, and the error names the one. Once the
// scheduler's command times out, its other jobs are marked without waiting
// for it again.
func TestCancelReachesTheJobsAfterOneThatFails(t *testing.T) {
	controller, slurm := testController()
	runDir, attempts := cancelFixture(t, "a", "b", "c")
	slurm.fail = func(jobDir string) error {
		if jobDir == attempts["a"] {
			return errors.New("access denied")
		}
		return nil
	}
	recorder := &cancelRecorder{}
	_, err := controller.cancelJobs(runDir, "demo", testRunID, []string{"a", "b", "c"}, recorder)
	if err == nil || err.Error() != "cancel job a: access denied" {
		t.Fatalf("cancelJobs() error = %v, want only job a's", err)
	}
	if len(slurm.cancelled) != 3 || len(recorder.record.Targets) != 3 || recorder.record.Targets[0].Error == "" || recorder.record.Targets[2].Action != model.CancelByExecutor {
		t.Fatalf("cancelled %v, recorded %+v; want every job tried", slurm.cancelled, recorder.record.Targets)
	}

	controller, slurm = testController()
	runDir, attempts = cancelFixture(t, "a", "b", "c")
	slurm.fail = func(string) error { return fmt.Errorf("scancel %w after 30s", executor.ErrCommandTimeout) }
	recorder = &cancelRecorder{}
	_, err = controller.cancelJobs(runDir, "demo", testRunID, []string{"a", "b", "c"}, recorder)
	if !errors.Is(err, executor.ErrCommandTimeout) || !strings.Contains(err.Error(), "job c") {
		t.Fatalf("cancelJobs() error = %v, want the timeout and the jobs not asked for", err)
	}
	if len(slurm.cancelled) != 1 {
		t.Fatalf("asked the scheduler %d times after it timed out", len(slurm.cancelled))
	}
	for id, attempt := range attempts {
		if _, err := os.Stat(filepath.Join(attempt, "cancelled")); err != nil {
			t.Errorf("job %s was not marked cancelled: %v", id, err)
		}
	}
}
