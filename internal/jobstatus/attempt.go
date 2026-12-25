package jobstatus

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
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
	// SourceOutputCheck is a successful process exit classified as failed by
	// the attempt's required-output verdict.
	SourceOutputCheck
	// SourceOutputCheckUnknown means the per-attempt verdict exists but could
	// not be read, so its successful process exit is not trusted.
	SourceOutputCheckUnknown
	// sourceCount follows the last source; Job.Outcome maps every source
	// before it, which a test checks.
	sourceCount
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
	// neverStarted is the final result recorded in this attempt for the one
	// that was to follow it and was cancelled before it started, such as
	// while it waited for a slot. It is the job's result until the run writes
	// its summary, which holds the same; see ResolveJob.
	neverStarted *model.JobResult
	// Wrapper is the attempt's `status.json`, valid when HasWrapper is set,
	// whether or not its phase is terminal.
	Wrapper        executor.WrapperStatus
	HasWrapper     bool
	SchedulerState string
	// SchedulerReason is the scheduler's recorded reason for not starting
	// the job, such as Slurm's Resources, observed at SchedulerObservedAt.
	SchedulerReason     string
	SchedulerObservedAt string
	Slurm               *model.SlurmEvidence
	finalResult         *model.JobResult
	// outputCheck is the run's recorded verdict on the attempt's declared
	// outputs, or the one readers made for an attempt that finished
	// unjudged (judgeUnrecordedOutputs).
	outputCheck      *model.OutputCheck
	outputCheckError string
	// outputUnjudged is why readers could not judge an attempt the run
	// left unjudged.
	outputUnjudged string
	// finalRecorded reports that the run recorded the job's final result in
	// this directory, which it does once no retry follows; finalRecordErr is
	// why that could not be checked. See Job.Final.
	finalRecorded  bool
	finalRecordErr error
	// Resubmitted marks a failed attempt that a resubmit request stopped;
	// its job ran again in the same run.
	Resubmitted bool
	// Reopened marks an attempt whose final result a resubmit request
	// discarded: its job runs again in the same run. Until its next attempt
	// exists the job waits, unfinished, as one waiting out a retry delay.
	Reopened bool
	// awaitingFinal marks the latest attempt of a run that has not ended
	// whose exit is recorded but whose final result the run has not: the run
	// is still deciding on it (output check, retry, diagnosis) or will retry
	// it. Until then the job is unfinished; see ResolveJob.
	awaitingFinal bool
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
		result := *attempt.finalResult
		applyOutputCheck(&result, attempt.outputCheck)
		applyMissingOutputCheck(&result, job, attempt)
		if attempt.outputCheckError != "" {
			result.OutcomeUnknown = true
			result.Error = attempt.outputCheckError
		}
		return result, true
	}
	result := model.JobResult{ID: job.ID, Command: job.Command, ExitCode: attempt.ExitCode, Slurm: attempt.Slurm,
		OutcomeUnknown: attempt.OutcomeUnknown()}
	applyOutputCheck(&result, attempt.outputCheck)
	if attempt.outputCheckError != "" {
		result.OutcomeUnknown = true
		result.Error = attempt.outputCheckError
	}
	if attempt.HasWrapper {
		result.Hosts = attempt.Wrapper.Hosts
		result.SlurmNode = attempt.Wrapper.SlurmNode
		// A local attempt's exit-code file repeats the code its finished
		// wrapper recorded, beside the error the wrapper gave, such as a
		// required path that was not readable.
		if attempt.Source == SourceWrapper || attempt.Source == SourceStatus && attempt.Wrapper.Phase == "finished" && attempt.Wrapper.ExitCode == attempt.ExitCode {
			result.Error = attempt.Wrapper.Error
		}
	}
	applyMissingOutputCheck(&result, job, attempt)
	return result, true
}

// OutcomeUnknown reports that the record supplying the attempt's exit code
// says the outcome could not be established: a scheduler state, or a
// wrapper `status.json` written from accounting, of `unknown`.
func (attempt Attempt) OutcomeUnknown() bool {
	switch attempt.Source {
	case SourceOutputCheckUnknown:
		return true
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
	attempt := Attempt{SchedulerState: snapshot.State, SchedulerReason: snapshot.Reason, SchedulerObservedAt: snapshot.UpdatedAt, Slurm: snapshot.Slurm}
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
	if path, err := state.ValidatedStateFile(jobDir, state.FinalResultFileName); err == nil {
		attempt.finalRecorded, attempt.finalRecordErr = statFinalRecord(path)
		if attempt.HasAttempt && attempt.finalRecorded {
			attempt.Reopened, attempt.finalRecordErr = statFinalRecord(filepath.Join(jobDir, ReopenedMarkerName))
			attempt.finalRecorded = !attempt.Reopened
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
	if attempt.Finished() && attempt.ExitCode == 0 && !attempt.OutcomeUnknown() {
		if path, err := state.ValidatedStateFile(jobDir, model.OutputCheckFileName); err == nil {
			if _, statErr := os.Stat(path); statErr == nil {
				var check model.OutputCheck
				if err := store.ReadJSON(path, &check); err != nil {
					attempt.ExitCode, attempt.Source = 1, SourceOutputCheckUnknown
					attempt.outputCheckError = fmt.Sprintf("output check record is unreadable: %v", err)
				} else {
					attempt.outputCheck = &check
					if len(check.MissingRequired) > 0 {
						attempt.ExitCode, attempt.Source = 1, SourceOutputCheck
					}
				}
			} else if !errors.Is(statErr, os.ErrNotExist) {
				attempt.ExitCode, attempt.Source = 1, SourceOutputCheckUnknown
				attempt.outputCheckError = fmt.Sprintf("output check record is unreadable: %v", statErr)
			} else if attempt.HasAttempt && !attempt.finalRecorded && attempt.finalRecordErr == nil {
				// The run judges before it records the final result, so
				// only an attempt without one can have been left unjudged.
				if check, err := judgeUnrecordedOutputs(store, jobDir); err != nil {
					attempt.outputUnjudged = err.Error()
				} else if check != nil {
					attempt.outputCheck = check
					if len(check.MissingRequired) > 0 {
						attempt.ExitCode, attempt.Source = 1, SourceOutputCheck
					}
				}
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
	if attempt.HasAttempt && attempt.finalRecorded && attempt.Finished() && attempt.ExitCode != 0 {
		attempt.neverStarted = cancelledNextAttempt(store, jobDir)
	}
	if attempt.HasAttempt && attempt.Finished() && !attempt.finalRecorded && attempt.finalRecordErr == nil && !attempt.Resubmitted {
		attempt.awaitingFinal = awaitingFinal(store, jobDir)
	}
	return attempt
}

// cancelledNextAttempt returns the final result in attemptDir when a cancel
// marked the attempt and the result names another one, nil otherwise.
func cancelledNextAttempt(store state.Store, attemptDir string) *model.JobResult {
	if marker, err := state.ValidatedStateFile(attemptDir, "cancelled"); err != nil {
		return nil
	} else if _, err := os.Stat(marker); err != nil {
		return nil
	}
	path, err := state.ValidatedStateFile(attemptDir, state.FinalResultFileName)
	if err != nil {
		return nil
	}
	var result model.JobResult
	if store.ReadJSON(path, &result) != nil || result.AttemptID == "" || result.AttemptID == filepath.Base(attemptDir) {
		return nil
	}
	return &result
}

// awaitingFinal reports whether attemptDir, an attempt without a final
// result, is its job's latest attempt in a run whose coordinator still holds
// its lock (runCoordinated) and that has not ended (ReadRunEnd), so the run
// may still record its final result or retry it. A record that cannot be
// read leaves the attempt as its exit says.
func awaitingFinal(store state.Store, attemptDir string) bool {
	jobDir := filepath.Dir(filepath.Dir(attemptDir))
	runDir := filepath.Dir(jobDir)
	latest, _, err := state.LatestAttempt(runDir, filepath.Base(jobDir))
	if err != nil || latest != filepath.Base(attemptDir) || !runCoordinated(runDir) {
		return false
	}
	_, ended, err := ReadRunEnd(store, runDir, time.Now())
	return err == nil && !ended
}

// runCoordinated reports whether runDir's run lock names a coordinator that
// may still be running it: a live local process, or one on another host or
// PID namespace, whose heartbeat ReadRunEnd then judges. A run without its
// lock, or whose local coordinator has exited, is not coordinated: nothing
// will record a final result until it is continued.
func runCoordinated(runDir string) bool {
	projectDir := filepath.Dir(filepath.Dir(runDir))
	paths, err := state.ResolveProjectPaths(filepath.Dir(filepath.Dir(projectDir)), filepath.Base(projectDir))
	if err != nil || filepath.Clean(paths.RunsDir) != filepath.Dir(runDir) {
		return false
	}
	lockPath, err := state.RunLockPath(paths, filepath.Base(runDir))
	if err != nil {
		return false
	}
	lockState, lock, err := state.InspectLock(lockPath)
	if err != nil || lock.RunID != filepath.Base(runDir) {
		return false
	}
	return lockState == state.LockActive || lockState == state.LockRemote
}

// judgeUnrecordedOutputs judges the declared outputs of a finished attempt
// whose run recorded no verdict for them, as the run does after each
// attempt: a run whose coordinator stopped while the attempt ran never
// judges it. The attempt's command.json is the spec it was dispatched
// with, and its wrapper wrote the listing judged before its final status.
// Readers do not record the verdict. It returns nil without error for an
// attempt whose wrapper searched for no declared outputs, which then stays
// unverified.
func judgeUnrecordedOutputs(store state.Store, attemptDir string) (*model.OutputCheck, error) {
	if !searchedDeclaredOutputs(attemptDir) {
		return nil, nil
	}
	path, err := state.ValidatedStateFile(attemptDir, "command.json")
	if err != nil {
		return nil, err
	}
	var job model.JobSpec
	if err := store.ReadJSON(path, &job); err != nil {
		return nil, fmt.Errorf("the attempt's command is unreadable: %w", err)
	}
	declared, err := written.ExpandDeclarations(job, attemptDir)
	if err != nil {
		return nil, err
	}
	check := written.Judge(attemptDir, job.WorkingDirectory, job.ExpectWritten, job.RequireWritten, declared)
	return &check, nil
}

// searchedDeclaredOutputs reports whether the attempt's wrapper listed what
// it found for the job's declared outputs, which it does only for a job
// that declares some.
func searchedDeclaredOutputs(attemptDir string) bool {
	// codeql[go/path-injection]: attemptDir is a validated attempt directory and the name is fixed.
	_, err := os.Stat(filepath.Join(attemptDir, state.DeclaredWrittenFileName))
	return err == nil
}

func applyMissingOutputCheck(result *model.JobResult, job model.JobSpec, attempt Attempt) {
	if attempt.outputCheck != nil || attempt.outputCheckError != "" || len(job.ExpectWritten)+len(job.RequireWritten) == 0 {
		return
	}
	if attempt.OutcomeUnknown() {
		result.WrittenError = "declared outputs were not checked because the attempt outcome is unknown"
		return
	}
	if attempt.ExitCode != 0 {
		return
	}
	result.WrittenError = "declared outputs were not checked: output check record is missing"
	if attempt.outputUnjudged != "" {
		result.WrittenError += " and " + attempt.outputUnjudged
	}
	if len(job.RequireWritten) > 0 {
		result.ExitCode = 1
		result.RequiredWrittenMissing = append([]string(nil), job.RequireWritten...)
		result.Error = "required output could not be verified: " + result.WrittenError
	}
}

func applyOutputCheck(result *model.JobResult, check *model.OutputCheck) {
	if check == nil {
		return
	}
	result.MissingWritten = append([]string(nil), check.MissingExpected...)
	result.RequiredWrittenMissing = append([]string(nil), check.MissingRequired...)
	if check.Error != "" {
		result.WrittenError = check.Error
	}
	if len(check.MissingRequired) > 0 {
		result.ExitCode = 1
		result.Error = "required output missing: " + strings.Join(check.MissingRequired, ", ")
		if check.Error != "" {
			result.Error += " (" + check.Error + ")"
		}
	}
}

// ResubmittedMarkerName is the file a run writes into an attempt that a
// resubmit request stopped.
const ResubmittedMarkerName = "resubmitted"

// ReopenedMarkerName is the file a run writes into the latest attempt of a
// job that has its final result and is to run again: a job a request
// resubmits, or one that depends on it. The final result beside it no longer
// counts as the job's; it stays as the attempt's own record.
const ReopenedMarkerName = "reopened"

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
