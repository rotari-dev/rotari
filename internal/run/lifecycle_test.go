package run

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

// runAttempts executes jobs with results decided by exitCodes (job ID to exit
// code per attempt; missing means success) and records the order jobs ran in.
// Retries are immediate.
func runAttempts(t *testing.T, jobs []model.JobSpec, retry int, exitCodes map[string][]int) (map[string]model.JobResult, []string) {
	t.Helper()
	results := make(map[string]model.JobResult)
	runs := make(map[string]int)
	var order []string
	var mu sync.Mutex
	pending := ExecuteJobs(resolved(jobs), results, EngineOptions{
		RunRetry: retry,
		Start: func(ready []model.JobSpec, done func(model.JobResult)) {
			go func() {
				for _, job := range ready {
					mu.Lock()
					exitCode := 0
					if codes := exitCodes[job.ID]; runs[job.ID] < len(codes) {
						exitCode = codes[runs[job.ID]]
					}
					runs[job.ID]++
					order = append(order, job.ID)
					mu.Unlock()
					done(model.JobResult{ID: job.ID, AttemptID: job.AttemptID, ExitCode: exitCode})
				}
			}()
		},
	})
	FinalizePendingResults(pending, results)
	return results, order
}

func TestExecuteJobsRunsDependenciesAndReportsRetries(t *testing.T) {
	jobs := []model.JobSpec{{ID: "first", Name: "first"}, {ID: "second", Name: "second", DependsOn: []string{"first"}}}
	var progress []string
	var mu sync.Mutex
	results := make(map[string]model.JobResult)
	ExecuteJobs(resolved(jobs), results, EngineOptions{
		RunRetry: 1,
		Start: func(ready []model.JobSpec, done func(model.JobResult)) {
			for _, job := range ready {
				exitCode := 0
				if job.ID == "first" {
					exitCode = 1
				}
				go done(model.JobResult{ID: job.ID, ExitCode: exitCode, Error: "submit failed"})
			}
		},
		Progress: func(result model.JobResult, _, _, _, _ int) {
			mu.Lock()
			progress = append(progress, result.ID+":"+result.Error)
			if strings.HasPrefix(result.Error, FinalFailurePrefix) && result.Name != "first" {
				t.Errorf("final failure name = %q, want first", result.Name)
			}
			mu.Unlock()
		},
	})
	want := []string{"first:retry:1", "first:", "first:" + FinalFailurePrefix + "submit failed"}
	if len(progress) != len(want) || progress[0] != want[0] || progress[2] != want[2] {
		t.Fatalf("progress = %v, want %v", progress, want)
	}
	if results["second"].Error != "blocked by failed dependency" {
		t.Fatalf("second = %#v, want blocked after first failed for good", results["second"])
	}
}

func TestExecuteJobsResumesCurrentAttemptBeforeRetrying(t *testing.T) {
	job := model.JobSpec{ID: "recover", AttemptID: "att_run-recover-1"}
	results := make(map[string]model.JobResult)
	var reattached bool
	var assigned []int
	pending := ExecuteJobs(resolved([]model.JobSpec{job}), results, EngineOptions{
		RunRetry: 1,
		ResumeAttempts: []ResumeAttempt{{
			Job: job, AttemptsStarted: 1, NextAttemptNumber: 3,
		}},
		Reattach: func(attempt ResumeAttempt, done func(model.JobResult)) {
			reattached = attempt.Job.AttemptID == job.AttemptID
			go done(model.JobResult{ID: job.ID, AttemptID: job.AttemptID, ExitCode: 1, Error: "recovered failure"})
		},
		AssignAttemptID: func(job *model.JobSpec, number int) {
			assigned = append(assigned, number)
			job.AttemptID = "retry-" + string(rune('0'+number))
		},
		Start: func(ready []model.JobSpec, done func(model.JobResult)) {
			if len(ready) != 1 {
				t.Errorf("retry batch = %+v, want one job", ready)
				return
			}
			go done(model.JobResult{ID: ready[0].ID, AttemptID: ready[0].AttemptID})
		},
	})
	FinalizePendingResults(pending, results)
	if !reattached || len(assigned) != 1 || assigned[0] != 3 {
		t.Fatalf("reattached=%t, next attempt numbers=%v; want existing attempt then attempt 3", reattached, assigned)
	}
	if result := results[job.ID]; result.ExitCode != 0 || result.AttemptID != "retry-3" {
		t.Fatalf("final result = %+v; want successful attempt 3", result)
	}
}

func TestExecuteJobsImportsCompletedResumeAttempt(t *testing.T) {
	job := model.JobSpec{ID: "recover", AttemptID: "att_run-recover-1"}
	result := model.JobResult{ID: job.ID, AttemptID: job.AttemptID, ExitCode: 0}
	results := make(map[string]model.JobResult)
	reattached, started := false, false
	ExecuteJobs(resolved([]model.JobSpec{job}), results, EngineOptions{
		ResumeAttempts: []ResumeAttempt{{Job: job, AttemptsStarted: 1, NextAttemptNumber: 2, Result: &result}},
		Reattach: func(ResumeAttempt, func(model.JobResult)) {
			reattached = true
		},
		Start: func([]model.JobSpec, func(model.JobResult)) {
			started = true
		},
	})
	if reattached || started || results[job.ID].ExitCode != 0 {
		t.Fatalf("reattached=%t started=%t result=%+v", reattached, started, results[job.ID])
	}
}

func TestExecuteJobsDoesNotRepeatCompletedResultHooks(t *testing.T) {
	job := model.JobSpec{ID: "already-final"}
	result := model.JobResult{ID: job.ID, ExitCode: 0}
	results := make(map[string]model.JobResult)
	finalized := false
	ExecuteJobs(resolved([]model.JobSpec{job}), results, EngineOptions{
		CompletedResults: map[string]model.JobResult{job.ID: result},
		Start: func([]model.JobSpec, func(model.JobResult)) {
			t.Error("started a job whose final result was already recorded")
		},
		FinalResult: func(model.JobSpec, model.JobResult) model.JobResult {
			finalized = true
			return result
		},
	})
	if finalized || results[job.ID].ExitCode != 0 {
		t.Fatalf("finalized=%t result=%+v", finalized, results[job.ID])
	}
}

func TestExecuteJobsReportsOnlyFinalResults(t *testing.T) {
	jobs := []model.JobSpec{{ID: "flaky", Name: "flaky"}, {ID: "blocked", Name: "blocked", DependsOn: []string{"flaky"}}}
	results := make(map[string]model.JobResult)
	attempt := 0
	var final []string
	ExecuteJobs(resolved(jobs), results, EngineOptions{
		RunRetry: 1,
		Start: func(ready []model.JobSpec, done func(model.JobResult)) {
			attempt++
			go done(model.JobResult{ID: ready[0].ID, ExitCode: 1})
		},
		FinalResult: func(job model.JobSpec, result model.JobResult) model.JobResult {
			final = append(final, job.ID)
			result.DiagnosisStatus = "tested"
			return result
		},
	})
	if attempt != 2 {
		t.Fatalf("attempts = %d, want 2", attempt)
	}
	if len(final) != 2 || final[0] != "flaky" || final[1] != "blocked" {
		t.Fatalf("final results = %v", final)
	}
	if results["flaky"].DiagnosisStatus != "tested" || results["blocked"].DiagnosisStatus != "tested" {
		t.Fatalf("results = %#v", results)
	}
}

// gatedStart runs jobs on goroutines; a job listed in hold keeps running
// until its channel is closed, and every job fails on its first attempt when
// listed in failOnce.
type gatedStart struct {
	mu       sync.Mutex
	hold     map[string]chan struct{}
	failOnce map[string]bool
	started  []string
}

func (gate *gatedStart) start(ready []model.JobSpec, done func(model.JobResult)) {
	for _, job := range ready {
		gate.mu.Lock()
		gate.started = append(gate.started, job.ID)
		release := gate.hold[job.ID]
		exitCode := 0
		if gate.failOnce[job.ID] {
			exitCode = 1
			delete(gate.failOnce, job.ID)
		}
		gate.mu.Unlock()
		go func(id string) {
			if release != nil {
				<-release
			}
			done(model.JobResult{ID: id, ExitCode: exitCode})
		}(job.ID)
	}
}

func (gate *gatedStart) startedJobs() []string {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	return append([]string(nil), gate.started...)
}

func waitFor(t *testing.T, condition func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal(message)
		}
		time.Sleep(time.Millisecond)
	}
}

func count(values []string, value string) int {
	total := 0
	for _, candidate := range values {
		if candidate == value {
			total++
		}
	}
	return total
}

func TestExecuteJobsProgressCountsOnlyFinalExecutedResults(t *testing.T) {
	jobs := []model.JobSpec{{ID: "flaky", Name: "flaky"}, {ID: "failing", Name: "failing"}}
	results := map[string]model.JobResult{
		"carried-ok":   {ID: "carried-ok", ExitCode: 0},
		"carried-fail": {ID: "carried-fail", ExitCode: 1},
	}
	var progress [][4]int
	var mu sync.Mutex
	attempts := make(map[string]int)
	ExecuteJobs(resolved(jobs), results, EngineOptions{
		RunRetry: 1,
		Start: func(ready []model.JobSpec, done func(model.JobResult)) {
			for _, job := range ready {
				mu.Lock()
				attempts[job.ID]++
				exitCode := 1
				if job.ID == "flaky" && attempts[job.ID] > 1 {
					exitCode = 0
				}
				mu.Unlock()
				go done(model.JobResult{ID: job.ID, ExitCode: exitCode})
			}
		},
		Progress: func(_ model.JobResult, completed, total, succeeded, failed int) {
			mu.Lock()
			progress = append(progress, [4]int{completed, total, succeeded, failed})
			mu.Unlock()
		},
	})
	for _, counts := range progress {
		if counts[0] > counts[1] || counts[0] != counts[2]+counts[3] {
			t.Fatalf("progress = %v, want completed within total and equal to succeeded+failed", progress)
		}
	}
	if last := progress[len(progress)-1]; last != [4]int{2, 2, 1, 1} {
		t.Fatalf("final progress = %v, want completed=2 total=2 succeeded=1 failed=1", last)
	}
}

func TestExecuteJobsRetriesAndUnblocksWithoutWaitingForOtherJobs(t *testing.T) {
	gate := &gatedStart{hold: map[string]chan struct{}{"slow": make(chan struct{})}, failOnce: map[string]bool{"flaky": true}}
	jobs := []model.JobSpec{
		{ID: "slow", Name: "slow"},
		{ID: "flaky", Name: "flaky"},
		{ID: "next", Name: "next", DependsOn: []string{"flaky"}},
	}
	finished := make(chan map[string]model.JobResult)
	go func() {
		results := make(map[string]model.JobResult)
		ExecuteJobs(resolved(jobs), results, EngineOptions{RunRetry: 1, Start: gate.start})
		finished <- results
	}()
	// While "slow" is still running, "flaky" is retried and "next" starts.
	waitFor(t, func() bool {
		started := gate.startedJobs()
		return count(started, "flaky") == 2 && count(started, "next") == 1
	}, "flaky was not retried and next did not start while slow was running")
	close(gate.hold["slow"])
	results := <-finished
	if results["flaky"].ExitCode != 0 || results["next"].ExitCode != 0 || results["slow"].ExitCode != 0 {
		t.Fatalf("results = %#v", results)
	}
}

func TestExecuteJobsSpacesRetriesWithBackoff(t *testing.T) {
	retries := 3
	job := model.JobSpec{ID: "job", Name: "job", Retry: &retries, RetryDelay: "10s", RetryBackoff: 2, RetryMaxDelay: "30s"}
	var delays []time.Duration
	var attemptIDs []string
	results := make(map[string]model.JobResult)
	ExecuteJobs(resolved([]model.JobSpec{job}), results, EngineOptions{
		Start: func(ready []model.JobSpec, done func(model.JobResult)) {
			attemptIDs = append(attemptIDs, ready[0].AttemptID)
			go done(model.JobResult{ID: "job", ExitCode: 1})
		},
		AssignAttemptID: func(job *model.JobSpec, attempt int) { job.AttemptID = string(rune('a' + attempt)) },
		After: func(delay time.Duration, f func()) {
			delays = append(delays, delay)
			go f()
		},
	})
	want := []time.Duration{10 * time.Second, 20 * time.Second, 30 * time.Second}
	if len(delays) != len(want) || delays[0] != want[0] || delays[1] != want[1] || delays[2] != want[2] {
		t.Fatalf("retry delays = %v, want %v", delays, want)
	}
	if len(attemptIDs) != 4 || attemptIDs[0] != "a" || attemptIDs[3] != "d" {
		t.Fatalf("attempt IDs = %v, want one per attempt numbered per job", attemptIDs)
	}
}

func TestExecuteJobsStopsRetryingWhenStopped(t *testing.T) {
	jobs := []model.JobSpec{{ID: "failing", Name: "failing"}, {ID: "later", Name: "later", DependsOnFinished: []string{"failing"}}}
	stopped := false
	results := make(map[string]model.JobResult)
	pending := ExecuteJobs(resolved(jobs), results, EngineOptions{
		RunRetry: 5,
		Start: func(ready []model.JobSpec, done func(model.JobResult)) {
			stopped = true
			go done(model.JobResult{ID: ready[0].ID, ExitCode: 1})
		},
		Stopped: func() bool { return stopped },
	})
	if len(pending) != 0 || results["failing"].ExitCode != 1 {
		t.Fatalf("pending=%v results=%#v, want no retry after the run stopped", pending, results)
	}
	if results["later"].Error != cancelledBeforeStart {
		t.Fatalf("later = %#v, want it cancelled before start", results["later"])
	}
}

func TestFinishedDependencyRunsAfterPrerequisiteFails(t *testing.T) {
	jobs := []model.JobSpec{
		{ID: "sweep", Name: "sweep"},
		{ID: "strict", Name: "strict", DependsOn: []string{"sweep"}},
		{ID: "collect", Name: "collect", DependsOnFinished: []string{"sweep"}},
	}
	results, order := runAttempts(t, jobs, 0, map[string][]int{"sweep": {1}})
	if results["collect"].ExitCode != 0 || results["collect"].Error != "" {
		t.Fatalf("collect result = %#v, want it to run after sweep failed", results["collect"])
	}
	if results["strict"].Error != "blocked by failed dependency" {
		t.Fatalf("strict result = %#v, want blocked", results["strict"])
	}
	if len(order) != 2 || order[0] != "sweep" || order[1] != "collect" {
		t.Fatalf("execution order = %v, want sweep then collect", order)
	}
}

func TestFinishedDependencyWaitsForRetries(t *testing.T) {
	jobs := []model.JobSpec{
		{ID: "sweep", Name: "sweep"},
		{ID: "collect", Name: "collect", DependsOnFinished: []string{"sweep"}},
	}
	results, order := runAttempts(t, jobs, 1, map[string][]int{"sweep": {1, 1}})
	want := []string{"sweep", "sweep", "collect"}
	if len(order) != len(want) || order[0] != want[0] || order[1] != want[1] || order[2] != want[2] {
		t.Fatalf("execution order = %v, want %v (collect waits for the retry)", order, want)
	}
	if results["collect"].ExitCode != 0 {
		t.Fatalf("collect result = %#v, want success", results["collect"])
	}
	results, order = runAttempts(t, jobs, 1, map[string][]int{"sweep": {1, 0}})
	if len(order) != 3 || order[2] != "collect" || results["sweep"].ExitCode != 0 {
		t.Fatalf("order=%v sweep=%#v, want collect after the successful retry", order, results["sweep"])
	}
}

func TestFinishedDependencyRunsAfterBlockedPrerequisite(t *testing.T) {
	jobs := []model.JobSpec{
		{ID: "prepare", Name: "prepare"},
		{ID: "train", Name: "train", DependsOn: []string{"prepare"}},
		{ID: "cleanup", Name: "cleanup", DependsOnFinished: []string{"train"}},
	}
	results, order := runAttempts(t, jobs, 0, map[string][]int{"prepare": {1}})
	if results["train"].Error != "blocked by failed dependency" {
		t.Fatalf("train result = %#v, want blocked", results["train"])
	}
	if results["cleanup"].ExitCode != 0 || len(order) != 2 || order[1] != "cleanup" {
		t.Fatalf("cleanup result=%#v order=%v, want cleanup to run after train was blocked", results["cleanup"], order)
	}
}

func TestUnknownTrackingCannotRetryOrUnblockDependents(t *testing.T) {
	for _, tt := range []struct {
		result   model.JobResult
		attempts int
		status   string
	}{
		{model.JobResult{ExitCode: 1, OutcomeUnknown: true}, 1, model.StatusUnknown},
		{model.JobResult{ExitCode: 1, SubmissionFailure: model.SubmissionRejected}, 1, model.StatusFailed},
		{model.JobResult{ExitCode: 1, SubmissionFailure: model.SubmissionUnavailable}, 2, model.StatusFailed},
	} {
		jobs := []model.JobSpec{{ID: "train", Name: "train"}, {ID: "cleanup", DependsOnFinished: []string{"train"}}}
		results := map[string]model.JobResult{}
		attempts := 0
		ExecuteJobs(resolved(jobs), results, EngineOptions{
			RunRetry: 1,
			Start: func(ready []model.JobSpec, done func(model.JobResult)) {
				for _, job := range ready {
					result := model.JobResult{}
					if job.ID == "train" {
						attempts++
						result = tt.result
					}
					result.ID = job.ID
					go done(result)
				}
			},
		})
		summary := BuildRunSummary("run", "", "", jobs, results, false, nil)
		if attempts != tt.attempts || summary.Status != tt.status || model.IsBlockedResult(results["cleanup"]) != tt.result.OutcomeUnknown {
			t.Errorf("%+v: attempts=%d summary=%+v", tt.result, attempts, summary)
		}
	}
}

func TestPerJobRetryOverridesRunRetry(t *testing.T) {
	two, zero := 2, 0
	jobs := []model.JobSpec{
		{ID: "flaky", Name: "flaky", Retry: &two},
		{ID: "strict", Name: "strict", Retry: &zero},
		{ID: "default", Name: "default"},
	}
	results, order := runAttempts(t, jobs, 1, map[string][]int{
		"flaky": {1, 1, 0}, "strict": {1, 0}, "default": {1, 1, 0},
	})
	runs := map[string]int{}
	for _, id := range order {
		runs[id]++
	}
	if runs["flaky"] != 3 || results["flaky"].ExitCode != 0 {
		t.Fatalf("flaky ran %d times with %#v, want 3 runs ending in success", runs["flaky"], results["flaky"])
	}
	if runs["strict"] != 1 || results["strict"].ExitCode != 1 {
		t.Fatalf("strict ran %d times, want no retry", runs["strict"])
	}
	if runs["default"] != 2 || results["default"].ExitCode != 1 {
		t.Fatalf("default ran %d times, want the run's single retry", runs["default"])
	}
}

// TestShouldRetryKeepsTheResultItDecidedOn checks that a failure the
// ShouldRetry hook refuses is final at once with the hook's enriched result,
// which FinalResult receives, so a --depends-on-finished dependent starts
// without waiting for a retry that never happens, and that the hook is not
// asked once the retry limit is spent.
func TestShouldRetryKeepsTheResultItDecidedOn(t *testing.T) {
	jobs := []model.JobSpec{
		{ID: "bad-input", Name: "bad-input"},
		{ID: "flaky", Name: "flaky"},
		{ID: "collect", Name: "collect", DependsOnFinished: []string{"bad-input"}},
	}
	results := map[string]model.JobResult{}
	var mu sync.Mutex
	runs := map[string]int{}
	asked := map[string]int{}
	finals := map[string]model.JobResult{}
	pending := ExecuteJobs(resolved(jobs), results, EngineOptions{
		RunRetry: 2,
		Start: func(ready []model.JobSpec, done func(model.JobResult)) {
			go func() {
				for _, job := range ready {
					mu.Lock()
					runs[job.ID]++
					exitCode := 0
					switch job.ID {
					case "bad-input":
						exitCode = 3
					case "flaky":
						exitCode = 1
					}
					mu.Unlock()
					done(model.JobResult{ID: job.ID, ExitCode: exitCode})
				}
			}()
		},
		ShouldRetry: func(job model.JobSpec, result model.JobResult) (model.JobResult, bool) {
			asked[job.ID]++
			if result.ExitCode == 3 {
				result.RetrySkipped = "no-retry-on exit:3"
				return result, false
			}
			return result, true
		},
		FinalResult: func(job model.JobSpec, result model.JobResult) model.JobResult {
			finals[job.ID] = result
			return result
		},
	})
	FinalizePendingResults(pending, results)
	if runs["bad-input"] != 1 || finals["bad-input"].RetrySkipped != "no-retry-on exit:3" || results["bad-input"].RetrySkipped != "no-retry-on exit:3" {
		t.Fatalf("bad-input ran %d times with final %#v, want one run whose final result says why", runs["bad-input"], finals["bad-input"])
	}
	if runs["collect"] != 1 || results["collect"].ExitCode != 0 {
		t.Fatalf("collect ran %d times with %#v, want it to run once bad-input was final", runs["collect"], results["collect"])
	}
	if runs["flaky"] != 3 || asked["flaky"] != 2 || finals["flaky"].RetrySkipped != "" {
		t.Fatalf("flaky ran %d times, hook asked %d times, final %#v; want 3 runs, 2 questions, no skip reason", runs["flaky"], asked["flaky"], finals["flaky"])
	}
}

// resolved resolves jobs' dependencies, as QueueToJobs does for a queue.
func resolved(jobs []model.JobSpec) []model.JobSpec {
	model.ResolvePrerequisites(jobs)
	return jobs
}

// TestExecuteJobsEndsARetryDelayOnCancel checks that a retry waiting out its
// delay is started as soon as RetryCancelled reports a cancel of its job,
// within one poll, so the pre-submit check records the cancel then and not
// when the delay ends; without a cancel the delay is waited out in full.
func TestExecuteJobsEndsARetryDelayOnCancel(t *testing.T) {
	for _, cancel := range []bool{true, false} {
		t.Run(fmt.Sprintf("cancel=%t", cancel), func(t *testing.T) {
			retries := 1
			job := model.JobSpec{ID: "job", Name: "job", Retry: &retries, RetryDelay: "10s"}
			var mu sync.Mutex
			var delays []time.Duration
			starts := 0
			ExecuteJobs(resolved([]model.JobSpec{job}), make(map[string]model.JobResult), EngineOptions{
				Start: func(ready []model.JobSpec, done func(model.JobResult)) {
					mu.Lock()
					starts++
					mu.Unlock()
					go done(model.JobResult{ID: "job", ExitCode: 1})
				},
				RetryCancelled: func(model.JobSpec) bool { return cancel },
				After: func(delay time.Duration, f func()) {
					mu.Lock()
					delays = append(delays, delay)
					mu.Unlock()
					go f()
				},
			})
			var waited time.Duration
			for _, delay := range delays {
				waited += delay
			}
			if starts != 2 {
				t.Fatalf("starts = %d, want the retry started once", starts)
			}
			if cancel && waited != retryCancelPoll {
				t.Fatalf("waited %v (%v), want one poll of %v before the cancelled retry started", waited, delays, retryCancelPoll)
			}
			if !cancel && waited != 10*time.Second {
				t.Fatalf("waited %v (%v), want the whole 10s delay", waited, delays)
			}
		})
	}
	// A whole-run cancel during the delay ends it at the next poll too.
	t.Run("run stopped", func(t *testing.T) {
		retries := 1
		job := model.JobSpec{ID: "job", Name: "job", Retry: &retries, RetryDelay: "10s"}
		var mu sync.Mutex
		var delays []time.Duration
		ExecuteJobs(resolved([]model.JobSpec{job}), make(map[string]model.JobResult), EngineOptions{
			Start: func(ready []model.JobSpec, done func(model.JobResult)) {
				go done(model.JobResult{ID: "job", ExitCode: 1})
			},
			Stopped: func() bool {
				mu.Lock()
				defer mu.Unlock()
				return len(delays) > 0
			},
			After: func(delay time.Duration, f func()) {
				mu.Lock()
				delays = append(delays, delay)
				mu.Unlock()
				go f()
			},
		})
		if len(delays) != 1 || delays[0] != retryCancelPoll {
			t.Fatalf("delays = %v, want one poll before the stopped run ended the delay", delays)
		}
	})
}
