package jobstatus

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// Job is the resolved outcome of a job in one run: its latest attempt first,
// then the run's `summary.json` result.
type Job struct {
	ExitCode   int
	Source     Source
	Attempt    Attempt
	Summary    model.JobResult
	HasSummary bool
	// NotStarted is the cause recorded for a job its run was to execute but
	// never started, because the run failed first; see
	// model.JobResult.NotStarted. The job stays unfinished.
	NotStarted string
}

// ResolveJob applies the job-level fallback chain to an attempt already read
// with ReadAttempt and the job's summary result, if any. Without one, the
// final result recorded for a job that never had an attempt, or whose next
// attempt was cancelled before it started, takes its place.
func ResolveJob(attempt Attempt, summary model.JobResult, hasSummary bool) Job {
	if !hasSummary {
		for _, recorded := range []*model.JobResult{attempt.neverRan, attempt.neverStarted} {
			if recorded != nil {
				summary, hasSummary = *recorded, true
			}
		}
	}
	// A run that failed before starting a job records why, but the job has
	// no outcome: it stays unfinished, so a rerun selects it as such.
	if hasSummary && summary.NotStarted && !attempt.Finished() {
		cause := strings.TrimPrefix(summary.Error, model.NotStartedPrefix)
		if cause == "" {
			cause = "the run failed before starting it"
		}
		return Job{Attempt: attempt, NotStarted: cause}
	}
	job := Job{Attempt: attempt, Summary: summary, HasSummary: hasSummary}
	switch {
	// An attempt the run has yet to take is not the job's outcome yet, so
	// show agrees with what the run answers a resubmit or cancel.
	case attempt.awaitingFinal && !hasSummary:
	case attempt.Finished():
		job.ExitCode, job.Source = attempt.ExitCode, attempt.Source
	case hasSummary:
		job.ExitCode, job.Source = summary.ExitCode, SourceSummary
	}
	return job
}

// ResolveAttempt resolves a displayed attempt of a job. The run's summary
// result belongs to the job's latest attempt, so an older attempt resolves
// from its own files only and stays unfinished without a terminal state.
func ResolveAttempt(attempt Attempt, latest bool, summary model.JobResult, hasSummary bool) Job {
	if !latest {
		attempt.neverStarted = nil
		return ResolveJob(attempt, model.JobResult{}, false)
	}
	return ResolveJob(attempt, summary, hasSummary)
}

// ReadJob reads the job's attempt directory and resolves it against the
// job's summary result, if any.
func ReadJob(store state.Store, jobDir string, summary model.JobResult, hasSummary bool) Job {
	return ResolveJob(ReadAttempt(store, jobDir), summary, hasSummary)
}

// Finished reports whether any step of the chain has a terminal exit code.
func (job Job) Finished() bool {
	return job.Source != SourceNone
}

// Accepted reports whether the run accepted the job's earlier failure as a
// success.
func (job Job) Accepted() bool {
	return job.HasSummary && job.Summary.Accepted
}

// Blocked reports whether the job never ran because a dependency failed.
func (job Job) Blocked() bool {
	return job.Source == SourceSummary && strings.HasPrefix(job.Summary.Error, "blocked")
}

// DisplayLabel is the label views show for a job: its DisplayStatus, or
// success (accepted) for an accepted earlier failure, marked when the result
// was carried from another run.
func DisplayLabel(status string, accepted, carried bool) string {
	if accepted {
		status = "success (accepted)"
	}
	if carried {
		status += " (carried)"
	}
	return status
}

// StatusNotStarted is the display status of a job its run was to execute
// but never started, because the run failed first.
const StatusNotStarted = "not started"

// StatusPending is the display status of a job rotari has not dispatched
// yet, such as one waiting for a dependency, or for its next attempt after a
// resubmit. A job queued by a scheduler is
// "waiting (recorded)" instead.
const StatusPending = "pending"

// DisplayStatus classifies the latest persisted state for human/API views.
// Nonterminal executor states are explicitly marked as recorded, not live.
// A job directory missing from its run is pending; other missing or
// unusable records are unknown.
func (job Job) DisplayStatus(spec model.JobSpec) string {
	if job.Blocked() {
		return "blocked"
	}
	phase, schedulerState := job.recordedPhases()
	if job.Finished() && job.ExitCode != 0 && job.Attempt.Resubmitted {
		return model.StatusResubmitted
	}
	if job.Finished() {
		status := job.terminalStatus(spec, schedulerState)
		if job.ExitCode != 0 && status != model.StatusSuccess && job.recordedCancellation(phase, schedulerState) {
			return model.StatusCancelled
		}
		return status
	}
	if job.Attempt.awaitingFinal && !job.HasSummary {
		if job.Attempt.Reopened {
			return StatusPending
		}
		return "running"
	}
	if state := recordedState(phase, schedulerState); state != "" {
		return state
	}
	if job.NotStarted != "" {
		return StatusNotStarted
	}
	if job.Attempt.Undispatched {
		return StatusPending
	}
	return "unknown"
}

func (job Job) recordedCancellation(phase, schedulerState string) bool {
	switch job.Source {
	case SourceStatus, SourceWrapper:
		return job.Attempt.HasWrapper && WrapperTerminal(job.Attempt.Wrapper) && isCancelledState(phase)
	case SourceScheduler:
		return isCancelledState(schedulerState)
	default:
		return false
	}
}

func (job Job) recordedPhases() (string, string) {
	phase := ""
	if job.Attempt.HasWrapper {
		phase = strings.ToLower(strings.TrimSpace(job.Attempt.Wrapper.Phase))
	}
	return phase, strings.ToLower(strings.TrimSpace(job.Attempt.SchedulerState))
}

func (job Job) terminalStatus(spec model.JobSpec, schedulerState string) string {
	if job.Source == SourceScheduler && schedulerState == "unknown" {
		return "unknown"
	}
	result, ok := job.Result(spec)
	if !ok {
		result = model.JobResult{ID: spec.ID, Command: spec.Command, ExitCode: job.ExitCode}
		if job.Attempt.HasWrapper {
			result.Error = job.Attempt.Wrapper.Error
		}
	}
	return model.ResultStatus(result, true)
}

func isCancelledState(value string) bool {
	return value == "cancelled" || value == "canceled"
}

func recordedState(values ...string) string {
	for _, value := range values {
		switch value {
		case "unknown":
			return "unknown"
		case "running":
			return "running" + recordedMark
		case "pending", "queued", "waiting", "submitted", "configuring", "launching", "held", "queued_and_held":
			return "waiting" + recordedMark
		case "suspended", "suspending":
			return "suspended" + recordedMark
		}
	}
	return ""
}

const recordedMark = " (recorded)"

// WithoutRecordedMark drops the mark every recorded unfinished state carries,
// for a compact view where it tells no two states apart.
func WithoutRecordedMark(label string) string {
	return strings.Replace(label, recordedMark, "", 1)
}

// Hosts returns the summary's hosts, falling back to the wrapper's.
func (job Job) Hosts() []string {
	if job.HasSummary && len(job.Summary.Hosts) > 0 {
		return job.Summary.Hosts
	}
	if job.Attempt.HasWrapper {
		return job.Attempt.Wrapper.Hosts
	}
	return nil
}

// Result returns the resolved outcome as a job result, or false while the job
// has not finished. A summary result keeps its metadata, such as acceptance
// and diagnoses, with the resolved exit code.
func (job Job) Result(spec model.JobSpec) (model.JobResult, bool) {
	if job.HasSummary {
		result := job.Summary
		result.ExitCode = job.ExitCode
		if job.Attempt.outputCheck != nil {
			applyOutputCheck(&result, job.Attempt.outputCheck)
		}
		if job.Attempt.outputCheckError != "" {
			result.OutcomeUnknown = true
			result.Error = job.Attempt.outputCheckError
		}
		if job.Attempt.Slurm != nil && (result.Slurm == nil || job.Attempt.Slurm.Source != "" || job.Source != SourceSummary) {
			result.Slurm = job.Attempt.Slurm
		}
		if job.Attempt.OutcomeUnknown() {
			result.OutcomeUnknown = true
		} else if job.Summary.OutcomeUnknown && (job.Source == SourceWrapper || job.Source == SourceStatus || job.Source == SourceScheduler) {
			// A wrapper may report its real outcome after the supervisor gave
			// up polling. Prefer that proof to the recorded tracking loss.
			result.OutcomeUnknown, result.SubmissionFailure = false, ""
			result.Error = job.Attempt.Wrapper.Error
		}
		return result, true
	}
	return job.Attempt.Result(spec)
}

// DetailResult adds the latest failed attempt's saved analysis before the
// run has a summary, without changing the resolved outcome or retry decisions:
// the diagnosis and the error as the run classified it, such as a
// cancellation, which its summary will record. It is the only rule for a
// job's diagnosis; every view of a run's jobs, its diagnosis counts and
// failure groups included, reads it.
func (job Job) DetailResult(store state.Store, jobDir string, spec model.JobSpec, latest bool) *model.JobResult {
	result, finished := job.Result(spec)
	if !finished {
		return nil
	}
	if !latest || job.HasSummary || job.Source == SourceFinalResult || result.ExitCode == 0 || result.OutcomeUnknown || job.Attempt.Resubmitted {
		return &result
	}
	var saved model.JobResult
	if err := store.ReadJSON(filepath.Join(jobDir, state.FinalResultFileName), &saved); err != nil {
		// A retryable failure has no final record yet. An unreadable one
		// should not prevent inspecting the rest of the run.
		if !errors.Is(err, os.ErrNotExist) {
			result.DiagnosisStatus = model.DiagnosisUnavailable
			result.DiagnosisNote = "the saved diagnosis could not be read: " + err.Error()
		}
		return &result
	}
	if saved.Error != "" {
		result.Error = saved.Error
	}
	result.Diagnoses, result.DiagnosisStatus = saved.Diagnoses, saved.DiagnosisStatus
	result.DiagnosisNote, result.DiagnosisRules = saved.DiagnosisNote, saved.DiagnosisRules
	result.LastOutputLine, result.NoLog = saved.LastOutputLine, saved.NoLog
	return &result
}

// AttemptID is the attempt a job's row shows: its latest attempt in the run,
// which exists from dispatch on, or without one the attempt its recorded
// result names, as for a carried job.
func AttemptID(latestAttemptID string, recorded model.JobResult, hasRecorded bool) string {
	if latestAttemptID == "" && hasRecorded {
		return recorded.AttemptID
	}
	return latestAttemptID
}

// RecordedResults returns the results a run has recorded for its jobs, which
// the chain reads as each job's run result: its summary's once it has one,
// and before that the results it carries forward from earlier runs, which it
// records before dispatching any job. A job the run executes has no recorded
// result until the summary.
func RecordedResults(run state.RunSnapshot) map[string]model.JobResult {
	if summary := run.RecordedSummary(); summary != nil {
		return model.ResultsByID(summary.Results)
	}
	if run.CarriedErr != nil {
		return map[string]model.JobResult{}
	}
	return model.ResultsByID(run.Carried.Results)
}
