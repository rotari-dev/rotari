package run

import (
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
)

// controlledRun runs jobs whose attempts end only when the test ends them,
// so resubmit requests can arrive at chosen points.
type controlledRun struct {
	t         *testing.T
	mu        sync.Mutex
	done      map[string]func(model.JobResult)
	attempts  map[string][]string
	started   chan string
	seen      map[string]int
	requests  chan ResubmitRequest
	finished  chan struct{}
	results   map[string]model.JobResult
	finals    map[string][]model.JobResult
	stopEnded map[string]bool
	options   map[string][]string
}

func startControlledRun(t *testing.T, jobs []model.JobSpec, retry int) *controlledRun {
	t.Helper()
	run := &controlledRun{
		t: t, done: map[string]func(model.JobResult){}, attempts: map[string][]string{},
		started: make(chan string, 100), seen: map[string]int{},
		requests: make(chan ResubmitRequest), finished: make(chan struct{}),
		results: map[string]model.JobResult{}, finals: map[string][]model.JobResult{},
		stopEnded: map[string]bool{}, options: map[string][]string{},
	}
	byName := map[string]model.JobSpec{}
	for _, job := range jobs {
		byName[job.Name] = job
	}
	go func() {
		defer close(run.finished)
		pending := ExecuteJobs(jobs, byName, run.results, EngineOptions{
			RunRetry: retry,
			Start: func(ready []model.JobSpec, done func(model.JobResult)) {
				run.mu.Lock()
				defer run.mu.Unlock()
				for _, job := range ready {
					run.done[job.ID] = done
					run.attempts[job.ID] = append(run.attempts[job.ID], job.AttemptID)
					run.started <- job.ID
				}
			},
			AssignAttemptID: func(job *model.JobSpec, attempt int) {
				job.AttemptID = job.ID + "-" + string(rune('0'+attempt))
			},
			ShouldRetry: func(job model.JobSpec, result model.JobResult) (model.JobResult, bool) {
				return result, !model.IsCancelledError(result.Error)
			},
			FinalResult: func(job model.JobSpec, result model.JobResult) model.JobResult {
				run.mu.Lock()
				run.finals[job.ID] = append(run.finals[job.ID], result)
				run.mu.Unlock()
				return result
			},
			Resubmits: run.requests,
			Resubmitting: func(jobID, action string, request ResubmitRequest) {
				run.mu.Lock()
				run.options[jobID] = append(run.options[jobID], request.ExecutorOptions...)
				run.mu.Unlock()
			},
			StopEnded: func(job model.JobSpec, result model.JobResult, resubmitted bool) {
				run.mu.Lock()
				run.stopEnded[job.ID] = resubmitted
				run.mu.Unlock()
			},
		})
		FinalizePendingResults(pending, run.results)
	}()
	return run
}

// waitStart waits for the next attempt of id to start.
func (run *controlledRun) waitStart(id string) {
	run.t.Helper()
	want := run.seen[id] + 1
	timeout := time.After(5 * time.Second)
	for run.count(id) < want {
		select {
		case <-run.started:
		case <-timeout:
			run.t.Fatalf("attempt %d of %s did not start", want, id)
		}
	}
	run.seen[id] = want
}

func (run *controlledRun) count(id string) int {
	run.mu.Lock()
	defer run.mu.Unlock()
	return len(run.attempts[id])
}

// end ends id's current attempt with exitCode and errText.
func (run *controlledRun) end(id string, exitCode int, errText string) {
	run.mu.Lock()
	done := run.done[id]
	run.mu.Unlock()
	done(model.JobResult{ID: id, ExitCode: exitCode, Error: errText})
}

func (run *controlledRun) resubmit(cancel bool, options []string, ids ...string) []model.ResubmitTarget {
	run.t.Helper()
	reply := make(chan []model.ResubmitTarget, 1)
	select {
	case run.requests <- ResubmitRequest{JobIDs: ids, Cancel: cancel, ExecutorOptions: options, Reply: reply}:
	case <-time.After(5 * time.Second):
		run.t.Fatal("the engine took no resubmit request")
	}
	return <-reply
}

func (run *controlledRun) wait() {
	run.t.Helper()
	select {
	case <-run.finished:
	case <-time.After(5 * time.Second):
		run.t.Fatal("the run did not finish")
	}
}

func actions(targets []model.ResubmitTarget) map[string]string {
	got := map[string]string{}
	for _, target := range targets {
		got[target.JobID] = target.Action
	}
	return got
}

// TestResubmitReopensACancelledJobAndItsDependents cancels a job with
// dependents while another job keeps the run alive, then resubmits it: it
// runs again, the dependent it blocked runs after its success, and the job
// that only waited for it to finish runs again.
func TestResubmitReopensACancelledJobAndItsDependents(t *testing.T) {
	run := startControlledRun(t, []model.JobSpec{
		{ID: "keep", Name: "keep"},
		{ID: "asr", Name: "asr"},
		{ID: "score", Name: "score", DependsOn: []string{"asr"}},
		{ID: "report", Name: "report", DependsOn: []string{"score"}},
		{ID: "cleanup", Name: "cleanup", DependsOnFinished: []string{"asr"}},
	}, 0)
	run.waitStart("keep")
	run.waitStart("asr")
	run.end("asr", 143, "cancelled by user")
	run.waitStart("cleanup")
	run.end("cleanup", 0, "")

	got := run.resubmit(false, []string{"--exclude=gpu12"}, "asr", "keep", "cleanup", "report", "missing")
	want := map[string]string{"asr": model.ResubmitReopened, "keep": model.ResubmitSkipped, "cleanup": model.ResubmitSkipped, "report": model.ResubmitSkipped, "missing": model.ResubmitSkipped}
	if !reflect.DeepEqual(actions(got), want) {
		t.Fatalf("resubmit targets = %+v, want %v", got, want)
	}
	run.waitStart("asr")
	run.end("asr", 0, "")
	run.waitStart("score")
	run.end("score", 0, "")
	run.waitStart("report")
	run.end("report", 0, "")
	run.waitStart("cleanup")
	run.end("cleanup", 0, "")
	run.end("keep", 0, "")
	run.wait()
	for _, id := range []string{"asr", "score", "report", "cleanup", "keep"} {
		if run.results[id].ExitCode != 0 {
			t.Errorf("%s result = %+v, want success", id, run.results[id])
		}
	}
	if !reflect.DeepEqual(run.attempts["asr"], []string{"asr-0", "asr-1"}) || len(run.attempts["cleanup"]) != 2 {
		t.Errorf("attempts = %v, want asr and cleanup twice with increasing attempt numbers", run.attempts)
	}
	if !reflect.DeepEqual(run.options["asr"], []string{"--exclude=gpu12"}) || len(run.options["keep"]) != 0 {
		t.Errorf("Resubmitting options = %v, want only asr's", run.options)
	}
	if len(run.finals["asr"]) != 2 || len(run.finals["score"]) != 2 {
		t.Errorf("final results = %v, want asr's cancel and success, score blocked then success", run.finals)
	}
}

// TestResubmitWithCancelRunsTheStoppedJobAgain asks to stop and resubmit a
// running job and a job whose attempt then succeeds before the stop: the
// stopped one runs again without becoming final, the other keeps its success.
func TestResubmitWithCancelRunsTheStoppedJobAgain(t *testing.T) {
	run := startControlledRun(t, []model.JobSpec{{ID: "stuck", Name: "stuck"}, {ID: "fast", Name: "fast"}, {ID: "next", Name: "next", DependsOn: []string{"stuck"}}}, 0)
	run.waitStart("stuck")
	run.waitStart("fast")
	if got := actions(run.resubmit(false, nil, "stuck")); got["stuck"] != model.ResubmitSkipped {
		t.Fatalf("resubmit without cancel = %v, want stuck skipped", got)
	}
	if got := actions(run.resubmit(true, nil, "stuck", "fast", "next")); got["stuck"] != model.ResubmitStopping || got["fast"] != model.ResubmitStopping || got["next"] != model.ResubmitWaiting {
		t.Fatalf("resubmit --cancel = %v, want stuck and fast stopping, next waiting", got)
	}
	run.end("fast", 0, "")
	run.end("stuck", 143, "cancelled by user")
	run.waitStart("stuck")
	run.end("stuck", 0, "")
	run.waitStart("next")
	run.end("next", 0, "")
	run.wait()
	if !run.stopEnded["stuck"] || run.stopEnded["fast"] {
		t.Errorf("StopEnded = %v, want stuck resubmitted and fast not", run.stopEnded)
	}
	if len(run.finals["stuck"]) != 1 || run.finals["stuck"][0].ExitCode != 0 || run.results["next"].ExitCode != 0 {
		t.Errorf("stuck finals = %v, next = %+v; want one final success and next run", run.finals["stuck"], run.results["next"])
	}
}

// TestResubmitDoesNotUseTheRetryLimit resubmits a job that used up its
// retries: it runs once more without further automatic retries.
func TestResubmitDoesNotUseTheRetryLimit(t *testing.T) {
	run := startControlledRun(t, []model.JobSpec{{ID: "keep", Name: "keep"}, {ID: "flaky", Name: "flaky"}}, 1)
	run.waitStart("keep")
	run.waitStart("flaky")
	run.end("flaky", 1, "exit status 1")
	run.waitStart("flaky")
	run.end("flaky", 1, "exit status 1")
	if got := actions(run.resubmit(false, nil, "flaky")); got["flaky"] != model.ResubmitReopened {
		t.Fatalf("resubmit = %v, want flaky reopened", got)
	}
	run.waitStart("flaky")
	run.end("flaky", 1, "exit status 1")
	run.end("keep", 0, "")
	run.wait()
	if got := run.count("flaky"); got != 3 {
		t.Fatalf("flaky ran %d attempts, want 3: two from --retry 1 and one resubmitted", got)
	}
}

// Tasks of an array that a resubmit gave options of their own are not
// submitted in one native array with tasks that have other options, which
// would give them all the first task's.
func TestResubmitOptionsKeepTasksOutOfASharedNativeArray(t *testing.T) {
	for _, extra := range []map[string][]string{nil, {"array-1": {"--exclude=node12"}}} {
		throttling := &throttlingExecutor{countingExecutor{testExecutor: testExecutor{name: "slurm", array: true}}}
		dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
			BatchMaxActive: 10, ResolveExecutor: func(string) (executor.JobExecutor, bool) { return throttling, true }, Callbacks: testCallbacks(),
			ExtraExecutorOptions: func(jobID string) []string { return extra[jobID] },
		}, nil)
		jobs := limitedArray("slurm", 3, 0)
		dispatchAll(t, dispatcher, jobs)
		if extra == nil {
			if len(throttling.arrays) != 1 || len(throttling.arrays[0]) != 3 {
				t.Fatalf("without resubmit options: native submissions = %v, want one array of 3", throttling.arrays)
			}
			continue
		}
		// array-1 shares no native array, and every task is submitted once.
		submissions := len(throttling.submitted)
		for _, array := range throttling.arrays {
			submissions += len(array)
			for _, task := range array {
				if task.ID == "array-1" && len(array) > 1 {
					t.Fatalf("array-1 shares a native array: %v", throttling.arrays)
				}
			}
		}
		if submissions != 3 {
			t.Fatalf("native submissions = %v, one by one = %v; want each task once", throttling.arrays, throttling.submitted)
		}
	}
}
