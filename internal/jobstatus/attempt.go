package jobstatus

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// Source names the step of the fallback chain that supplied an exit code.
type Source int

const (
	// SourceNone means no step has a terminal outcome yet.
	SourceNone Source = iota
	// SourceStatus is the attempt's plain `status` exit-code file.
	SourceStatus
	// SourceWrapper is the attempt's wrapper `status.json` in a terminal phase.
	SourceWrapper
	// SourceScheduler is a terminal state in the attempt's
	// `scheduler_status.json`.
	SourceScheduler
	// SourceSummary is the job's result in the run's `summary.json`.
	SourceSummary
	// SourceFinalResult is a classified submission/tracking failure whose
	// attempt produced neither a wrapper nor a terminal scheduler state.
	SourceFinalResult
)

// Attempt is what one attempt directory records about its outcome.
type Attempt struct {
	ExitCode int
	Source   Source
	// HasAttempt indicates an existing concrete attempt directory,
	// even when it has not yet written a status file. False is not evidence
	// that the job has never started.
	HasAttempt bool
	// Undispatched means the job's directory in an existing run directory
	// is absent or holds only a cancel marker. Executors write attempt
	// records before starting a job, so this is positive evidence that no
	// attempt was dispatched.
	Undispatched bool
	// neverRan is the final result the run recorded in the directory of a
	// job without an attempt, such as one blocked by a failed dependency. It
	// stands in for the run's result until the run writes its summary; see
	// ResolveJob.
	neverRan *model.JobResult
	// Wrapper is the attempt's `status.json`, valid when HasWrapper is set,
	// whether or not its phase is terminal.
	Wrapper        executor.WrapperStatus
	HasWrapper     bool
	SchedulerState string
	Slurm          *model.SlurmEvidence
	finalResult    *model.JobResult
	// Resubmitted marks a failed attempt that a resubmit request stopped;
	// its job ran again in the same run.
	Resubmitted bool
}

// Finished reports whether the attempt has a terminal exit code.
func (attempt Attempt) Finished() bool {
	return attempt.Source != SourceNone
}

// Result returns the attempt's outcome as a job result, or false while the
// attempt has not finished.
func (attempt Attempt) Result(job model.JobSpec) (model.JobResult, bool) {
	if !attempt.Finished() {
		return model.JobResult{}, false
	}
	if attempt.finalResult != nil {
		return *attempt.finalResult, true
	}
	result := model.JobResult{ID: job.ID, Command: job.Command, ExitCode: attempt.ExitCode, Slurm: attempt.Slurm,
		OutcomeUnknown: attempt.OutcomeUnknown()}
	if attempt.HasWrapper {
		result.Hosts = attempt.Wrapper.Hosts
		if attempt.Source == SourceWrapper {
			result.Error = attempt.Wrapper.Error
		}
	}
	return result, true
}

// OutcomeUnknown reports that the record supplying the attempt's exit code
// says the outcome could not be established: a scheduler state, or a
// wrapper `status.json` written from accounting, of `unknown`.
func (attempt Attempt) OutcomeUnknown() bool {
	switch attempt.Source {
	case SourceScheduler:
		return strings.EqualFold(strings.TrimSpace(attempt.SchedulerState), model.StatusUnknown)
	case SourceWrapper:
		return strings.EqualFold(strings.TrimSpace(attempt.Wrapper.Phase), model.StatusUnknown)
	}
	return false
}

// ReadAttempt resolves an attempt directory's outcome: `status`, then a
// terminal wrapper `status.json`, then a terminal `scheduler_status.json`.
func ReadAttempt(store state.Store, jobDir string) Attempt {
	snapshot := executor.ReadSchedulerSnapshot(store, jobDir)
	attempt := Attempt{SchedulerState: snapshot.State, Slurm: snapshot.Slurm}
	if state.ValidateStatePath(jobDir) == nil && filepath.Base(filepath.Dir(jobDir)) == "attempts" {
		if info, err := os.Stat(jobDir); err == nil && info.IsDir() {
			attempt.HasAttempt = true
		}
	} else if undispatched(jobDir) {
		attempt.Undispatched = true
	} else if path, err := state.ValidatedStateFile(jobDir, state.FinalResultFileName); err == nil {
		var result model.JobResult
		if store.ReadJSON(path, &result) == nil {
			attempt.neverRan = &result
		}
	}
	if path, err := state.ValidatedStateFile(jobDir, "status.json"); err == nil {
		attempt.Wrapper, attempt.HasWrapper = executor.LoadWrapperStatus(store, path)
	}
	if attempt.Slurm != nil && attempt.HasWrapper && attempt.Wrapper.Phase == "finished" {
		attempt.Slurm.WrapperExitCode = &attempt.Wrapper.ExitCode
		attempt.Slurm.Source = "wrapper"
	}
	if exitCode, ok := ReadStatusFile(jobDir); ok {
		attempt.ExitCode, attempt.Source = exitCode, SourceStatus
	} else if attempt.HasWrapper && WrapperTerminal(attempt.Wrapper) {
		attempt.ExitCode, attempt.Source = attempt.Wrapper.ExitCode, SourceWrapper
	} else if exitCode, ok := executor.SchedulerStateExitCode(attempt.SchedulerState); ok {
		attempt.ExitCode, attempt.Source = exitCode, SourceScheduler
	} else if path, err := state.ValidatedStateFile(jobDir, state.FinalResultFileName); err == nil {
		var result model.JobResult
		if store.ReadJSON(path, &result) == nil && (result.OutcomeUnknown || result.SubmissionFailure != "") {
			attempt.ExitCode, attempt.Source, attempt.finalResult = result.ExitCode, SourceFinalResult, &result
			if attempt.Slurm == nil {
				attempt.Slurm = result.Slurm
			}
		}
	}
	// Only a failed attempt can have been stopped by a resubmit request.
	if attempt.HasAttempt && attempt.Finished() && attempt.ExitCode != 0 {
		// codeql[go/path-injection]: jobDir is a validated attempt directory and the name is fixed.
		if _, err := os.Stat(filepath.Join(jobDir, ResubmittedMarkerName)); err == nil {
			attempt.Resubmitted = true
		}
	}
	return attempt
}

// ResubmittedMarkerName is the file a run writes into an attempt that a
// resubmit request stopped.
const ResubmittedMarkerName = "resubmitted"

// undispatched reports whether jobDir, a job's base directory in an existing
// run directory, shows no dispatch: it is missing, or it holds nothing but
// the marker a cancel writes for a job not dispatched yet. Executors write
// attempt and command records before starting a job.
func undispatched(jobDir string) bool {
	if filepath.Base(filepath.Dir(jobDir)) == "attempts" {
		return false
	}
	if info, err := os.Stat(filepath.Dir(jobDir)); err != nil || !info.IsDir() {
		return false
	}
	if _, err := os.Lstat(jobDir); errors.Is(err, os.ErrNotExist) {
		return true
	} else if err != nil {
		return false
	}
	entries, err := os.ReadDir(jobDir)
	return err == nil && len(entries) == 1 && entries[0].Name() == "cancelled"
}

// ReadStatusFile reads the attempt's plain `status` exit-code file.
func ReadStatusFile(jobDir string) (int, bool) {
	path, err := state.ValidatedStateFile(jobDir, "status")
	if err != nil {
		return 0, false
	}
	// codeql[go/path-injection]: path is restricted by ValidatedStateFile to the status file.
	data, err := os.ReadFile(path) // NOSONAR: path is restricted by ValidatedStateFile.
	if err != nil {
		return 0, false
	}
	exitCode, err := strconv.Atoi(strings.TrimSpace(string(data)))
	return exitCode, err == nil
}

// WrapperTerminal reports whether a wrapper `status.json` records a finished
// job.
func WrapperTerminal(status executor.WrapperStatus) bool {
	return status.FinishedAt != "" || executor.SchedulerStateTerminal(status.Phase)
}
