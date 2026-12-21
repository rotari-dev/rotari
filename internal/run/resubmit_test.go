package run

import (
	"reflect"
	"slices"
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
	origins   map[string][]model.AttemptOrigin
	started   chan string
	seen      map[string]int
	requests  chan ResubmitRequest
	finished  chan struct{}
	results   map[string]model.JobResult
	finals    map[string][]model.JobResult
	stopEnded map[string]bool
	options   map[string][]string
	// queued holds started jobs not submitted yet, which UpdateUnsubmitted
	// updates; other started jobs count as submitted.
	queued map[string]bool
	// delays receives each retry that waits out a delay; calling it ends
	// the delay.
	delays chan func()
}

func startControlledRun(t *testing.T, jobs []model.JobSpec, retry int) *controlledRun {
	t.Helper()
	run := &controlledRun{
		t: t, done: map[string]func(model.JobResult){}, attempts: map[string][]string{}, origins: map[string][]model.AttemptOrigin{},
		started: make(chan string, 100), seen: map[string]int{},
		requests: make(chan ResubmitRequest), finished: make(chan struct{}),
		results: map[string]model.JobResult{}, finals: map[string][]model.JobResult{},
		stopEnded: map[string]bool{}, options: map[string][]string{},
		queued: map[string]bool{}, delays: make(chan func(), 10),
	}
	go func() {
		defer close(run.finished)
		pending := ExecuteJobs(resolved(jobs), run.results, EngineOptions{
			RunRetry: retry,
			Start: func(ready []model.JobSpec, done func(model.JobResult)) {
				run.mu.Lock()
				defer run.mu.Unlock()
				for _, job := range ready {
					run.done[job.ID] = done
					run.attempts[job.ID] = append(run.attempts[job.ID], job.AttemptID)
					run.origins[job.ID] = append(run.origins[job.ID], job.AttemptOrigin)
					run.started <- job.ID
				}
			},
			After: func(delay time.Duration, f func()) {
				if delay > 0 {
					run.delays <- f
					return
				}
				time.AfterFunc(delay, f)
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
			UpdateUnsubmitted: func(jobID string, update func()) bool {
				run.mu.Lock()
				queued := run.queued[jobID]
				run.mu.Unlock()
				if queued {
					update()
				}
				return queued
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

// waitDelay waits for a retry to wait out its delay and returns the call
// that ends it.
func (run *controlledRun) waitDelay() func() {
	run.t.Helper()
	select {
	case f := <-run.delays:
		return f
	case <-time.After(5 * time.Second):
		run.t.Fatal("no retry waited out a delay")
		return nil
	}
}

func (run *controlledRun) setQueued(id string, queued bool) {
	run.mu.Lock()
	defer run.mu.Unlock()
	run.queued[id] = queued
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
// that only waited for it to finish runs again. The selected jobs waiting
// to run, again or for the first time, take the request's options in place.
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

	want := map[string]string{"asr": model.ResubmitReopened, "keep": model.ResubmitSkipped, "cleanup": model.ResubmitUpdated, "report": model.ResubmitUpdated, "missing": model.ResubmitSkipped}
	reply := make(chan []model.ResubmitTarget, 1)
	run.requests <- ResubmitRequest{DryRun: true, JobIDs: []string{"asr", "keep", "cleanup", "report", "missing"}, ExecutorOptions: []string{"--exclude=dry"}, Reply: reply}
	if preview := <-reply; !reflect.DeepEqual(actions(preview), want) {
		t.Fatalf("preview = %+v, want %v", preview, want)
	}
	got := run.resubmit(false, []string{"--exclude=gpu12"}, "asr", "keep", "cleanup", "report", "missing")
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
	wantOrigins := map[string][]model.AttemptOrigin{
		"asr":   {model.AttemptOriginFirst, model.AttemptOriginResubmit},
		"score": {model.AttemptOriginRerun}, "report": {model.AttemptOriginRerun},
		"cleanup": {model.AttemptOriginFirst, model.AttemptOriginRerun}, "keep": {model.AttemptOriginFirst},
	}
	if !reflect.DeepEqual(run.origins, wantOrigins) {
		t.Errorf("attempt origins = %v, want %v", run.origins, wantOrigins)
	}
	wantOptions := map[string][]string{"asr": {"--exclude=gpu12"}, "cleanup": {"--exclude=gpu12"}, "report": {"--exclude=gpu12"}}
	if !reflect.DeepEqual(run.options, wantOptions) {
		t.Errorf("Resubmitting options = %v, want %v", run.options, wantOptions)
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
	if want := []model.AttemptOrigin{model.AttemptOriginFirst, model.AttemptOriginRetry, model.AttemptOriginResubmit}; !reflect.DeepEqual(run.origins["flaky"], want) {
		t.Errorf("flaky attempt origins = %v, want %v", run.origins["flaky"], want)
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

// A request with executor options gives them, without --cancel, to each
// selected job whose next attempt has not been submitted yet: one waiting
// for a dependency, one waiting out a retry delay, and one started but
// still queued behind its executor's limit, with --cancel too. A submitted
// job is skipped with a reason that names --cancel. No job is stopped or
// runs an extra attempt.
func TestResubmitOptionsUpdateJobsNotSubmittedYet(t *testing.T) {
	run := startControlledRun(t, []model.JobSpec{
		{ID: "busy", Name: "busy"},
		{ID: "queued", Name: "queued"},
		{ID: "flaky", Name: "flaky", RetryDelay: "1m"},
		{ID: "next", Name: "next", DependsOn: []string{"busy"}},
	}, 1)
	run.setQueued("queued", true)
	run.waitStart("busy")
	run.waitStart("queued")
	run.waitStart("flaky")
	run.end("flaky", 1, "exit status 1")
	endDelay := run.waitDelay()

	got := run.resubmit(false, []string{"--partition=new"}, "busy", "queued", "flaky", "next")
	want := map[string]string{"busy": model.ResubmitSkipped, "queued": model.ResubmitUpdated, "flaky": model.ResubmitUpdated, "next": model.ResubmitUpdated}
	if !reflect.DeepEqual(actions(got), want) {
		t.Fatalf("resubmit targets = %+v, want %v", got, want)
	}
	for _, target := range got {
		if target.JobID == "busy" && target.Reason != SubmittedSkipReason {
			t.Fatalf("busy skipped because %q, want %q", target.Reason, SubmittedSkipReason)
		}
	}
	if got := actions(run.resubmit(true, []string{"--mem=8G"}, "queued")); got["queued"] != model.ResubmitUpdated {
		t.Fatalf("resubmit --cancel of a job not submitted = %v, want updated rather than stopped", got)
	}
	run.setQueued("queued", false)
	if got := run.resubmit(false, []string{"--mem=8G"}, "queued"); actions(got)["queued"] != model.ResubmitSkipped || got[0].Reason != SubmittedSkipReason {
		t.Fatalf("resubmit of the job once submitted = %+v, want skipped as submitted", got)
	}

	endDelay()
	run.waitStart("flaky")
	run.end("flaky", 0, "")
	run.end("queued", 0, "")
	run.end("busy", 0, "")
	run.waitStart("next")
	run.end("next", 0, "")
	run.wait()
	for id, want := range map[string]int{"busy": 1, "queued": 1, "flaky": 2, "next": 1} {
		if got := run.count(id); got != want {
			t.Errorf("%s ran %d attempts, want %d", id, got, want)
		}
		if run.results[id].ExitCode != 0 {
			t.Errorf("%s result = %+v, want success", id, run.results[id])
		}
	}
	wantOptions := map[string][]string{"queued": {"--partition=new", "--mem=8G"}, "flaky": {"--partition=new"}, "next": {"--partition=new"}}
	if !reflect.DeepEqual(run.options, wantOptions) {
		t.Errorf("Resubmitting options = %v, want %v", run.options, wantOptions)
	}
	if len(run.stopEnded) != 0 {
		t.Errorf("StopEnded = %v, want no stop", run.stopEnded)
	}
}

// holdingExecutor records each submission's options and holds a job's
// attempt until its release channel is closed.
type holdingExecutor struct {
	testExecutor
	release map[string]chan struct{}
}

func (holding *holdingExecutor) Wait(_ string, handle executor.JobHandle) model.JobResult {
	if release := holding.release[handle.Job.ID]; release != nil {
		<-release
	}
	return model.JobResult{ID: handle.Job.ID, Command: handle.Job.Command}
}

// submittedOptions returns the options each job was submitted with.
func (fake *testExecutor) submittedOptions() map[string][]string {
	fake.mu.Lock()
	defer fake.mu.Unlock()
	got := map[string][]string{}
	for index, id := range fake.submitted {
		got[id] = fake.options[index]
	}
	return got
}

// extraOptions holds the options UpdateUnsubmitted records in tests.
type extraOptions struct {
	mu      sync.Mutex
	options map[string][]string
}

func (extra *extraOptions) get(jobID string) []string {
	extra.mu.Lock()
	defer extra.mu.Unlock()
	return extra.options[jobID]
}

func (extra *extraOptions) adder(jobID string, options ...string) func() {
	return func() {
		extra.mu.Lock()
		defer extra.mu.Unlock()
		extra.options[jobID] = append(extra.options[jobID], options...)
	}
}

// A job queued behind its executor's limit takes the options
// UpdateUnsubmitted records and is submitted with them after the lane's;
// a submitted job refuses them.
func TestUpdateUnsubmittedReachesAQueuedJobsSubmission(t *testing.T) {
	release := make(chan struct{})
	holding := &holdingExecutor{testExecutor: testExecutor{name: "slurm"}, release: map[string]chan struct{}{"first": release}}
	extra := &extraOptions{options: map[string][]string{}}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		BatchMaxActive: 1, ExecutorOptions: []string{"--partition=old"},
		ResolveExecutor:      func(string) (executor.JobExecutor, bool) { return holding, true },
		Callbacks:            testCallbacks(),
		ExtraExecutorOptions: extra.get,
	}, nil)
	results := make(chan model.JobResult, 2)
	dispatcher.Start([]model.JobSpec{{ID: "first", Executor: "slurm"}, {ID: "second", Executor: "slurm"}}, func(result model.JobResult) { results <- result })
	deadline := time.Now().Add(5 * time.Second)
	for len(holding.submittedOptions()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("first was not submitted")
		}
		time.Sleep(time.Millisecond)
	}
	if dispatcher.UpdateUnsubmitted("first", extra.adder("first", "--partition=new")) {
		t.Fatal("first took options after its submission")
	}
	if !dispatcher.UpdateUnsubmitted("second", extra.adder("second", "--partition=new")) {
		t.Fatal("second, queued behind the limit, did not take options")
	}
	close(release)
	for range 2 {
		select {
		case <-results:
		case <-time.After(5 * time.Second):
			t.Fatal("the jobs did not finish")
		}
	}
	want := map[string][]string{"first": {"--partition=old"}, "second": {"--partition=old", "--partition=new"}}
	if got := holding.submittedOptions(); !reflect.DeepEqual(got, want) {
		t.Fatalf("submitted options = %v, want %v", got, want)
	}
	if dispatcher.UpdateUnsubmitted("second", extra.adder("second", "--mem=8G")) {
		t.Fatal("second took options after its submission")
	}
	// A new attempt has not been submitted.
	dispatcher.Start([]model.JobSpec{{ID: "second", Executor: "slurm"}}, func(result model.JobResult) { results <- result })
	<-results
	if !dispatcher.UpdateUnsubmitted("third", func() {}) {
		t.Fatal("a job never started counts as submitted")
	}
}

// An update racing a job's submission either reaches the submission or is
// refused: the dispatcher never reports a job updated and then submits it
// with the old options.
func TestUpdateUnsubmittedRacingTheSubmission(t *testing.T) {
	var updated, refused int
	for range 300 {
		fake := &testExecutor{name: "slurm"}
		extra := &extraOptions{options: map[string][]string{}}
		dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
			BatchMaxActive:       1,
			ResolveExecutor:      func(string) (executor.JobExecutor, bool) { return fake, true },
			Callbacks:            testCallbacks(),
			ExtraExecutorOptions: extra.get,
		}, nil)
		done := make(chan model.JobResult, 1)
		var took bool
		var wait sync.WaitGroup
		wait.Add(1)
		go func() {
			defer wait.Done()
			took = dispatcher.UpdateUnsubmitted("job", extra.adder("job", "--partition=new"))
		}()
		dispatcher.Start([]model.JobSpec{{ID: "job", Executor: "slurm"}}, func(result model.JobResult) { done <- result })
		wait.Wait()
		<-done
		submitted := fake.submittedOptions()["job"]
		if took && !slices.Equal(submitted, []string{"--partition=new"}) {
			t.Fatalf("the update was accepted, but the job was submitted with %v", submitted)
		}
		if took {
			updated++
		} else {
			refused++
		}
	}
	t.Logf("updated %d, refused %d", updated, refused)
}

// A native array claims its tasks under the lock UpdateUnsubmitted takes,
// so tasks given options after the array was grouped are found then and go
// one by one, and claimed tasks refuse options.
func TestNativeArrayClaimRechecksUpdatedOptions(t *testing.T) {
	fake := &testExecutor{name: "slurm", array: true}
	extra := &extraOptions{options: map[string][]string{}}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		BatchMaxActive:       10,
		ResolveExecutor:      func(string) (executor.JobExecutor, bool) { return fake, true },
		Callbacks:            testCallbacks(),
		ExtraExecutorOptions: extra.get,
	}, nil)
	selected, ok := dispatcher.lane("slurm")
	if !ok {
		t.Fatal("no slurm lane")
	}
	tasks := limitedArray("slurm", 3, 0)
	if !dispatcher.UpdateUnsubmitted("array-1", extra.adder("array-1", "--exclude=node12")) {
		t.Fatal("an unclaimed task refused options")
	}
	if _, grouped := dispatcher.claimArray(selected, tasks, false); grouped {
		t.Fatal("tasks with different options were claimed as one array")
	}
	if !dispatcher.UpdateUnsubmitted("array-2", extra.adder("array-2", "--exclude=node12")) {
		t.Fatal("a failed claim kept a task")
	}
	if _, grouped := dispatcher.claimArray(selected, tasks[1:], false); !grouped {
		t.Fatal("tasks with the same options were not claimed as one array")
	}
	if dispatcher.UpdateUnsubmitted("array-2", extra.adder("array-2", "--mem=8G")) {
		t.Fatal("a claimed task took options")
	}
}

// TestResubmitWithoutOptionsSaysWhyItSkipsJobs: a request with neither new
// options nor --cancel skips a job submitted to its executor, one still
// waiting to be submitted, and one that has not started its next attempt,
// each with what it is doing, and offers --cancel only where it acts.
func TestResubmitWithoutOptionsSaysWhyItSkipsJobs(t *testing.T) {
	run := startControlledRun(t, []model.JobSpec{
		{ID: "busy", Name: "busy"},
		{ID: "queued", Name: "queued"},
		{ID: "next", Name: "next", DependsOn: []string{"busy"}},
	}, 0)
	run.setQueued("queued", true)
	run.waitStart("busy")
	run.waitStart("queued")

	want := map[string]string{
		"busy":   "it has been submitted to its executor; add --cancel to stop and resubmit it",
		"queued": "it is waiting to be submitted to its executor; add --cancel to stop and resubmit it",
		"next":   "it has not started its next attempt; there is nothing to resubmit",
	}
	for _, target := range run.resubmit(false, nil, "busy", "queued", "next") {
		if target.Action != model.ResubmitSkipped || target.Reason != want[target.JobID] {
			t.Errorf("%s: %s because %q, want skipped because %q", target.JobID, target.Action, target.Reason, want[target.JobID])
		}
	}
	if len(run.options) != 0 {
		t.Errorf("Resubmitting options = %v, want none", run.options)
	}

	run.end("queued", 0, "")
	run.end("busy", 0, "")
	run.waitStart("next")
	run.end("next", 0, "")
	run.wait()
}
