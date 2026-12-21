package run

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

// EngineOptions configures ExecuteJobs.
type EngineOptions struct {
	// Interrupt abandons coordination without cancelling jobs or finalizing
	// pending work. The caller must not publish a completed run afterwards.
	Interrupt <-chan struct{}
	// RunRetry is the run's --retry limit for jobs without their own; -1
	// means no limit.
	RunRetry int
	// Start runs jobs that became ready together and calls done once per job,
	// from another goroutine, with its result.
	Start func(jobs []model.JobSpec, done func(model.JobResult))
	// ResumeAttempts are attempts already started in an earlier coordinator.
	// Reattach monitors them without submitting them again.
	ResumeAttempts []ResumeAttempt
	// AttemptCounts restores retries and attempt numbers even when the most
	// recent allocated attempt was positively never submitted.
	AttemptCounts map[string]ResumeAttempt
	Reattach      func(attempt ResumeAttempt, done func(model.JobResult))
	// CompletedResults are final attempts already recorded by the prior
	// coordinator. Their completion hooks must not run a second time.
	CompletedResults map[string]model.JobResult
	// AssignAttemptID sets the attempt ID and environment of a job's attempt,
	// numbered from 0 for each job.
	AssignAttemptID func(job *model.JobSpec, attempt int)
	// ShouldRetry reports whether a failed result may be retried at all, for
	// example false for an explicit cancellation or a failure a retry
	// condition stops. It is called only while the retry limit allows
	// another attempt, and returns the result to keep: it may enrich it,
	// with a diagnosis or the reason a retry was skipped, and the enriched
	// result is the one FinalResult receives when no retry follows.
	ShouldRetry func(job model.JobSpec, result model.JobResult) (model.JobResult, bool)
	// Stopped reports that the run is being cancelled: no new retries start,
	// and jobs that have not started are recorded as cancelled.
	Stopped  func() bool
	Progress func(result model.JobResult, completed, total, succeeded, failed int)
	// FinalResult is called exactly once when a job reaches its final result.
	// It may enrich the result before it is stored, for example with diagnosis.
	FinalResult func(job model.JobSpec, result model.JobResult) model.JobResult
	// After runs f after d; it defaults to time.AfterFunc.
	After func(d time.Duration, f func())
	// RetryCancelled reports whether a cancel reached a job waiting out its
	// retry delay. The engine asks every retryCancelPoll, as it asks Stopped,
	// and then ends the delay at once, so the pre-submit check records the
	// cancel instead of the job waiting out the rest of the delay. Optional.
	RetryCancelled func(job model.JobSpec) bool
	// Resubmits delivers resubmit requests: each runs selected jobs of the
	// run again, as new attempts that do not use their retry limit. A
	// request is answered on its Reply channel once the engine has decided
	// what to do with each job. Optional.
	Resubmits <-chan ResubmitRequest
	// Resubmitting is called for each job a request accepts, with the
	// model.Resubmit* action, before its next attempt is submitted, so the
	// caller can record the request's executor options; for an attempt
	// started and not submitted yet, it is called by UpdateUnsubmitted.
	// Optional.
	Resubmitting func(jobID, action string, request ResubmitRequest)
	// UpdateUnsubmitted calls update and reports true when the attempt of
	// jobID that Start was given has not been submitted to its executor
	// yet, deciding that atomically with the submission, so the attempt
	// takes what update records; see Dispatcher.UpdateUnsubmitted. Without
	// it, every started attempt counts as submitted. Optional.
	UpdateUnsubmitted func(jobID string, update func()) bool
	// Reopened is called for each job whose final result a request discards,
	// a resubmitted job or one that depends on it, before the job waits to
	// run again. Optional.
	Reopened func(jobID string)
	// StopEnded is called when an attempt a request asked to stop has
	// ended: resubmitted reports whether the job runs again, which it does
	// unless the attempt succeeded before the stop. Optional.
	StopEnded func(job model.JobSpec, result model.JobResult, resubmitted bool)
}

type ResumeAttempt struct {
	Job                 model.JobSpec
	AttemptsStarted     int
	ResubmittedAttempts int
	NextAttemptNumber   int
	Result              *model.JobResult
}

// ResubmitRequest asks ExecuteJobs to run jobs again within the run.
type ResubmitRequest struct {
	JobIDs []string
	DryRun bool
	// Cancel lets the request take running or pending jobs: they run again
	// once their current attempt ends, which the caller then stops.
	Cancel bool
	// ExecutorOptions are carried for the Resubmitting hook. A job whose
	// next attempt has not been submitted yet takes them for that attempt,
	// without Cancel too, and is not stopped.
	ExecutorOptions []string
	Reply           chan<- []model.ResubmitTarget
}

// SubmittedSkipReason is why a request with executor options skips a job
// whose attempt has been submitted to its executor, without Cancel.
const SubmittedSkipReason = "it has been submitted to its executor; add --cancel to stop it and run it again with the new options"

// cancelledBeforeStart is the result of a job the run never started because
// it was cancelled.
const cancelledBeforeStart = "cancelled before start"

// FinalFailurePrefix starts the Error of a result reported to
// EngineOptions.Progress for a job that failed with no retry left; the
// result's own error, which may be empty, follows it.
const FinalFailurePrefix = "final-failure:"

type engineEvent struct {
	result model.JobResult
	// retry carries a job whose retry delay has passed.
	retry *model.JobSpec
}

// ExecuteJobs runs pending jobs as soon as their dependencies allow and
// records each result in results, which may already hold results carried
// from earlier runs. A failed job with retries left is started again at
// once, or after its retry delay; a job is never held back by unrelated jobs.
//
// A DependsOn prerequisite must succeed; once its failure is final (no
// retries left) its dependents are blocked. A DependsOnFinished prerequisite
// only needs a final result. ExecuteJobs returns the jobs that could never
// become ready, for FinalizePendingResults.
func ExecuteJobs(pending []model.JobSpec, results map[string]model.JobResult, options EngineOptions) []model.JobSpec {
	after := options.After
	if after == nil {
		after = func(delay time.Duration, f func()) { time.AfterFunc(delay, f) }
	}
	stopped := func() bool { return options.Stopped != nil && options.Stopped() }
	// retryStopped ends a retry delay early: the run is being cancelled, or
	// a cancel reached the job.
	var retryStopped func(model.JobSpec) bool
	if options.Stopped != nil || options.RetryCancelled != nil {
		retryStopped = func(job model.JobSpec) bool {
			return stopped() || (options.RetryCancelled != nil && options.RetryCancelled(job))
		}
	}
	total := len(pending)
	jobsByID := make(map[string]model.JobSpec, len(pending))
	for _, job := range pending {
		jobsByID[job.ID] = job
	}
	// A result is final when its job will not run again: carried results,
	// successes, and failures without retries left.
	final := make(map[string]bool, len(results)+len(pending))
	for id := range results {
		if _, executable := jobsByID[id]; !executable {
			final[id] = true
		}
	}
	for id, result := range options.CompletedResults {
		results[id] = result
		final[id] = true
	}
	attempts := make(map[string]int, len(pending))
	nextAttemptNumber := make(map[string]int, len(pending))
	nextAttemptOrigin := make(map[string]model.AttemptOrigin, len(pending))
	// resubmitted counts the attempts of each job that resubmit requests
	// started, which do not use its retry limit.
	resubmitted := make(map[string]int, len(pending))
	// inFlight holds jobs with an attempt started and not ended.
	inFlight := make(map[string]bool, len(pending)+len(options.ResumeAttempts))
	// stopping holds jobs a request asked to resubmit once the stop of their
	// current attempt ends it; rerun holds jobs to run again after their
	// current attempt, because a job they depend on was reopened.
	stopping := make(map[string]bool)
	rerun := make(map[string]bool)
	waiting := append([]model.JobSpec(nil), pending...)
	resuming := make(map[string]ResumeAttempt, len(options.ResumeAttempts))
	running, delayed := 0, 0
	for id, attempt := range options.AttemptCounts {
		attempts[id] = attempt.AttemptsStarted
		nextAttemptNumber[id] = attempt.NextAttemptNumber
		resubmitted[id] = attempt.ResubmittedAttempts
	}
	for _, attempt := range options.ResumeAttempts {
		resuming[attempt.Job.ID] = attempt
		attempts[attempt.Job.ID] = attempt.AttemptsStarted
		nextAttemptNumber[attempt.Job.ID] = attempt.NextAttemptNumber
		resubmitted[attempt.Job.ID] = attempt.ResubmittedAttempts
		inFlight[attempt.Job.ID] = true
		running++
	}
	if len(resuming) > 0 || len(options.CompletedResults) > 0 {
		waiting = slices.DeleteFunc(waiting, func(job model.JobSpec) bool {
			_, resume := resuming[job.ID]
			return resume || final[job.ID]
		})
	}
	events := make(chan engineEvent)
	send := func(event engineEvent) {
		select {
		case events <- event:
		case <-options.Interrupt:
		}
	}
	readiness := func(job model.JobSpec) (ready bool, blockedReason string) {
		for _, id := range job.Prerequisites {
			result, done := results[id]
			if !done || !final[id] {
				return false, ""
			}
			if result.OutcomeUnknown {
				return false, "blocked by dependency with unknown outcome"
			}
			if result.ExitCode != 0 {
				return false, "blocked by failed dependency"
			}
		}
		for _, id := range job.FinishedPrerequisites {
			if result, done := results[id]; !done || !final[id] {
				return false, ""
			} else if result.OutcomeUnknown {
				return false, "blocked by dependency with unknown outcome"
			}
		}
		return true, ""
	}
	// progress counts only the jobs this run executes, and only once their
	// result is final, so carried results and failures awaiting a retry stay
	// out of the counts that total bounds.
	progress := func(result model.JobResult) {
		if options.Progress == nil {
			return
		}
		completed, succeeded, failed := 0, 0, 0
		for id := range jobsByID {
			if !final[id] {
				continue
			}
			completed++
			if results[id].ExitCode == 0 {
				succeeded++
			} else if !results[id].OutcomeUnknown {
				failed++
			}
		}
		options.Progress(result, completed, total, succeeded, failed)
	}
	finalize := func(job model.JobSpec, result model.JobResult, reportProgress bool) {
		if options.FinalResult != nil {
			result = options.FinalResult(job, result)
		}
		results[job.ID] = result
		final[job.ID] = true
		if reportProgress {
			reported := result
			if result.ExitCode != 0 && !result.OutcomeUnknown {
				reported.Error = FinalFailurePrefix + result.Error
				reported.Name = job.Name
			}
			progress(reported)
		}
	}
	// schedule starts every waiting job that is ready and blocks those whose
	// DependsOn prerequisite failed for good, repeating while blocking one job
	// may settle another.
	schedule := func() {
		for {
			if interrupted(options.Interrupt) {
				return
			}
			changed := false
			var ready []model.JobSpec
			next := make([]model.JobSpec, 0, len(waiting))
			for _, job := range waiting {
				switch isReady, reason := readiness(job); {
				case reason != "":
					finalize(job, model.JobResult{ID: job.ID, Command: job.Command, ExitCode: 1, Error: reason}, false)
					changed = true
				case isReady && stopped():
					finalize(job, model.JobResult{ID: job.ID, Command: job.Command, ExitCode: 143, Error: cancelledBeforeStart}, false)
					changed = true
				case isReady:
					attempt := job
					attempt.Environment = append([]string(nil), job.Environment...)
					origin := nextAttemptOrigin[job.ID]
					if origin == "" {
						origin = model.AttemptOriginRetry
						if attempts[job.ID] == 0 {
							origin = model.AttemptOriginFirst
						}
					}
					attempt.AttemptOrigin = origin
					delete(nextAttemptOrigin, job.ID)
					if options.AssignAttemptID != nil {
						options.AssignAttemptID(&attempt, nextAttemptNumber[job.ID])
					}
					nextAttemptNumber[job.ID]++
					attempts[job.ID]++
					running++
					inFlight[job.ID] = true
					ready = append(ready, attempt)
				default:
					next = append(next, job)
				}
			}
			waiting = next
			if len(ready) > 0 {
				options.Start(ready, func(result model.JobResult) { send(engineEvent{result: result}) })
			}
			if !changed {
				return
			}
		}
	}

	isWaiting := func(id string) bool {
		for _, job := range waiting {
			if job.ID == id {
				return true
			}
		}
		return false
	}
	// dependents returns the jobs of the run that depend on id, directly or
	// through other dependents, by either kind of dependency.
	dependents := func(id string) []string {
		found := map[string]bool{id: true}
		queue := []string{id}
		var order []string
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			for _, job := range pending {
				if found[job.ID] {
					continue
				}
				for _, prerequisite := range job.AllPrerequisites() {
					if prerequisite == current {
						found[job.ID] = true
						queue = append(queue, job.ID)
						order = append(order, job.ID)
						break
					}
				}
			}
		}
		return order
	}
	// reopen makes a job with a final result run again: it waits for its
	// dependencies as any job does, and every job depending on it waits for
	// its new result, running again if it had already run.
	discard := func(id string) {
		delete(final, id)
		if options.Reopened != nil {
			options.Reopened(id)
		}
	}
	reopen := func(job model.JobSpec) {
		discard(job.ID)
		nextAttemptOrigin[job.ID] = model.AttemptOriginResubmit
		resubmitted[job.ID]++
		if !isWaiting(job.ID) {
			waiting = append(waiting, job)
		}
		for _, id := range dependents(job.ID) {
			switch {
			case final[id]:
				discard(id)
				nextAttemptOrigin[id] = model.AttemptOriginRerun
				resubmitted[id]++
				if !isWaiting(id) {
					waiting = append(waiting, jobsByID[id])
				}
			case inFlight[id]:
				rerun[id] = true
			}
		}
	}
	// resubmit decides a request's effect on each job; see ResubmitRequest.
	resubmit := func(request ResubmitRequest) []model.ResubmitTarget {
		// Reopening a prerequisite changes what a later target in this
		// same request would do. Simulate those decisions on a copy.
		isFinal := final
		if request.DryRun {
			isFinal = maps.Clone(final)
		}
		targets := make([]model.ResubmitTarget, 0, len(request.JobIDs))
		skip := func(id, reason string) {
			targets = append(targets, model.ResubmitTarget{JobID: id, Action: model.ResubmitSkipped, Reason: reason})
		}
		accept := func(id, action string) {
			targets = append(targets, model.ResubmitTarget{JobID: id, Action: action})
			if !request.DryRun && options.Resubmitting != nil {
				options.Resubmitting(id, action, request)
			}
		}
		for _, id := range request.JobIDs {
			job, executes := jobsByID[id]
			switch {
			case !executes && isFinal[id]:
				skip(id, "it carries its result from an earlier run")
			case !executes:
				skip(id, "it is not a job of this run")
			case stopped():
				skip(id, "the run is being cancelled")
			case stopping[id]:
				skip(id, "an earlier request is already resubmitting it")
			case isFinal[id] && results[id].ExitCode == 0:
				skip(id, "it succeeded")
			case isFinal[id] && results[id].OutcomeUnknown:
				skip(id, "its outcome is unknown; the attempt may still be running")
			case isFinal[id] && model.IsBlockedResult(results[id]):
				skip(id, "it is blocked by a failed dependency; resubmit that job instead")
			case isFinal[id]:
				accept(id, model.ResubmitReopened)
				if request.DryRun {
					delete(isFinal, id)
					for _, dependent := range dependents(id) {
						delete(isFinal, dependent)
					}
				} else {
					reopen(job)
				}
			case len(request.ExecutorOptions) > 0 && !inFlight[id]:
				// It waits for its dependencies or a retry delay, so its
				// next attempt is submitted after this.
				accept(id, model.ResubmitUpdated)
			case len(request.ExecutorOptions) > 0 && options.UpdateUnsubmitted != nil &&
				options.UpdateUnsubmitted(id, func() { accept(id, model.ResubmitUpdated) }):
			case len(request.ExecutorOptions) > 0 && !request.Cancel:
				skip(id, SubmittedSkipReason)
			case !request.Cancel && inFlight[id] && options.UpdateUnsubmitted != nil && options.UpdateUnsubmitted(id, func() {}):
				// Started but still waiting, such as for a lane slot; the
				// empty update only asks.
				skip(id, "it is waiting to be submitted to its executor; add --cancel to stop and resubmit it")
			case !request.Cancel && inFlight[id]:
				skip(id, "it has been submitted to its executor; add --cancel to stop and resubmit it")
			case !request.Cancel:
				// Without new options there is nothing to give it.
				skip(id, "it has not started its next attempt; there is nothing to resubmit")
			case inFlight[id]:
				if !request.DryRun {
					stopping[id] = true
				}
				accept(id, model.ResubmitStopping)
			default:
				accept(id, model.ResubmitWaiting)
			}
		}
		return targets
	}

	schedule()
	for _, attempt := range options.ResumeAttempts {
		if attempt.Result != nil {
			result := *attempt.Result
			go send(engineEvent{result: result})
		} else if options.Reattach != nil {
			options.Reattach(attempt, func(result model.JobResult) { send(engineEvent{result: result}) })
		} else {
			result := model.JobResult{
				ID: attempt.Job.ID, AttemptID: attempt.Job.AttemptID, Command: attempt.Job.Command,
				ExitCode: 1, OutcomeUnknown: true, Error: "cannot reattach to the running attempt",
			}
			go send(engineEvent{result: result})
		}
	}
	for running > 0 || delayed > 0 {
		var event engineEvent
		select {
		case <-options.Interrupt:
			return waiting
		case event = <-events:
		case request := <-options.Resubmits:
			request.Reply <- resubmit(request)
			if !request.DryRun {
				schedule()
			}
			continue
		}
		if interrupted(options.Interrupt) {
			return waiting
		}
		if event.retry != nil {
			delayed--
			if stopped() {
				finalize(*event.retry, results[event.retry.ID], false)
			} else {
				waiting = append(waiting, *event.retry)
			}
			schedule()
			continue
		}
		running--
		result := event.result
		job := jobsByID[result.ID]
		results[job.ID] = result
		delete(inFlight, job.ID)
		if stopping[job.ID] {
			delete(stopping, job.ID)
			again := result.ExitCode != 0 && !result.OutcomeUnknown && !stopped()
			if options.StopEnded != nil {
				options.StopEnded(job, result, again)
			}
			if again {
				resubmitted[job.ID]++
				nextAttemptOrigin[job.ID] = model.AttemptOriginResubmit
				delete(rerun, job.ID)
				waiting = append(waiting, job)
				schedule()
				continue
			}
		}
		if rerun[job.ID] {
			// A job it depends on was reopened while this attempt ran: run
			// again after that job's new result, without using a retry.
			delete(rerun, job.ID)
			if !stopped() && !result.OutcomeUnknown {
				resubmitted[job.ID]++
				nextAttemptOrigin[job.ID] = model.AttemptOriginRerun
				waiting = append(waiting, job)
				schedule()
				continue
			}
		}
		used := attempts[job.ID] - resubmitted[job.ID]
		limit := job.RetryLimit(options.RunRetry)
		retrying := result.ExitCode != 0 && !result.OutcomeUnknown && result.SubmissionFailure != model.SubmissionRejected && (limit < 0 || used <= limit) && !stopped()
		if retrying && options.ShouldRetry != nil {
			result, retrying = options.ShouldRetry(job, result)
			results[job.ID] = result
		}
		if retrying {
			nextAttemptOrigin[job.ID] = model.AttemptOriginRetry
			progress(model.JobResult{ID: job.ID, Command: job.Command, Error: fmt.Sprintf("retry:%d", used)})
			progress(result)
			delayed++
			retry := job
			waitRetry(after, job.RetryDelayFor(used), retryStopped, retry, func() { send(engineEvent{retry: &retry}) })
		} else {
			finalize(job, result, true)
		}
		schedule()
	}
	if stopped() {
		for _, job := range waiting {
			finalize(job, model.JobResult{ID: job.ID, Command: job.Command, ExitCode: 143, Error: cancelledBeforeStart}, false)
		}
		return nil
	}
	return waiting
}

// retryCancelPoll is how often a retry delay checks for a cancel of its job.
const retryCancelPoll = time.Second

// waitRetry calls fire once remaining has passed, or sooner, at a poll, once
// cancelled reports a cancel of job. Without cancelled it waits in one step.
func waitRetry(after func(time.Duration, func()), remaining time.Duration, cancelled func(model.JobSpec) bool, job model.JobSpec, fire func()) {
	if cancelled == nil || remaining <= 0 {
		after(remaining, fire)
		return
	}
	step := min(remaining, retryCancelPoll)
	after(step, func() {
		remaining -= step
		if remaining <= 0 || cancelled(job) {
			fire()
			return
		}
		waitRetry(after, remaining, cancelled, job, fire)
	})
}

func interrupted(interrupt <-chan struct{}) bool {
	select {
	case <-interrupt:
		return true
	default:
		return false
	}
}
