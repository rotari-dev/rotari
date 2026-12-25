package jobstatus

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// OutcomeOrigin names the record an Outcome comes from.
type OutcomeOrigin int

const (
	// OriginNone means nothing records an outcome yet.
	OriginNone OutcomeOrigin = iota
	// OriginExitStatus is the attempt's plain `status` exit-code file.
	OriginExitStatus
	// OriginWrapper is the attempt's wrapper `status.json`, terminal or not;
	// Phase is its phase.
	OriginWrapper
	// OriginScheduler is a terminal scheduler state; Phase is that state.
	OriginScheduler
	// OriginOutputCheck is the attempt's required-output verdict, which
	// overrode a successful process exit or could not be read.
	OriginOutputCheck
	// OriginRun is a result only the run recorded, in its summary or beside
	// an attempt that recorded no outcome of its own, such as a failed
	// submission. The attempt's logs are missing for the reason it gives.
	OriginRun
)

// Outcome is how one attempt of a job ended, as the shared fallback chain
// resolved it, in the terms a view renders: every Source maps to one, so a
// view does not decide from the source itself.
type Outcome struct {
	Origin OutcomeOrigin
	// Finished is set once the outcome is terminal. An unfinished outcome
	// with OriginWrapper is a wrapper still running.
	Finished bool
	ExitCode int
	// Phase is the wrapper phase or scheduler state the outcome names.
	Phase string
	// Reason is why the job failed when its exit code alone does not say,
	// such as a missing required output or a failed submission.
	Reason string
	// Accepted is a failure the run accepted as a success, and Blocked a
	// job that never ran because a dependency failed; both only for
	// OriginRun.
	Accepted bool
	Blocked  bool
	// Unknown reports that the outcome could not be established.
	Unknown bool
}

// Outcome returns how the job's resolved attempt ended. It agrees with
// Result: a successful exit that the required-output verdict failed is a
// failure with that verdict as its reason.
func (job Job) Outcome(spec model.JobSpec) Outcome {
	if !job.Finished() {
		if job.Attempt.HasWrapper {
			wrapper := job.Attempt.Wrapper
			return Outcome{Origin: OriginWrapper, ExitCode: wrapper.ExitCode, Phase: wrapper.Phase}
		}
		return Outcome{}
	}
	result, _ := job.Result(spec)
	outcome := Outcome{Finished: true, ExitCode: result.ExitCode, Unknown: result.OutcomeUnknown}
	switch job.Source {
	case SourceStatus:
		outcome.Origin = OriginExitStatus
	case SourceWrapper:
		outcome.Origin, outcome.Phase = OriginWrapper, job.Attempt.Wrapper.Phase
	case SourceScheduler:
		outcome.Origin, outcome.Phase = OriginScheduler, job.Attempt.SchedulerState
	case SourceOutputCheck, SourceOutputCheckUnknown:
		outcome.Origin, outcome.Reason = OriginOutputCheck, result.Error
	case SourceSummary, SourceFinalResult:
		outcome.Origin, outcome.Reason = OriginRun, result.Error
		if outcome.Reason == "" {
			outcome.Reason = result.SubmissionFailure
		}
		outcome.Accepted = job.Source == SourceSummary && job.Accepted()
		outcome.Blocked = job.Blocked()
	default:
		panic(fmt.Sprintf("jobstatus: no outcome for result source %d", job.Source))
	}
	// A verdict on declared outputs that changed the exit code, such as a
	// missing output-check record, is the reason for the failure.
	if outcome.Origin != OriginRun && outcome.Origin != OriginOutputCheck && result.ExitCode != job.ExitCode {
		outcome.Origin, outcome.Phase, outcome.Reason = OriginOutputCheck, "", result.Error
	}
	return outcome
}

// Text is the outcome as `show` of one job prints it, without color: the
// exit code, or the wrapper phase or scheduler state with it, followed by
// the reason when one is recorded. It is empty when nothing records an
// outcome.
func (outcome Outcome) Text() string {
	switch {
	case outcome.Origin == OriginNone:
		return ""
	case outcome.Accepted:
		return "success (accepted)"
	case outcome.Blocked:
		return "blocked (dependency failed)"
	case outcome.Reason != "":
		return fmt.Sprintf("%d (%s)", outcome.ExitCode, statusLine(outcome.Reason))
	case outcome.Phase != "":
		return fmt.Sprintf("%s (exit code %d)", statusLine(outcome.Phase), outcome.ExitCode)
	default:
		return strconv.Itoa(outcome.ExitCode)
	}
}

// maxStatusLineRunes bounds recorded text, such as a scheduler's error
// output, that one status line repeats.
const maxStatusLineRunes = 500

// statusLine makes recorded text fit one terminal line: control characters,
// line breaks included, become spaces, runs of space collapse, and text
// longer than maxStatusLineRunes is cut with an ellipsis.
func statusLine(text string) string {
	text = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, text)), " ")
	if runes := []rune(text); len(runes) > maxStatusLineRunes {
		text = string(runes[:maxStatusLineRunes]) + "…"
	}
	return text
}

// OutcomeTone is how a view marks an outcome, such as by color.
type OutcomeTone int

const (
	// ToneNeutral marks an outcome that is neither a plain success nor a
	// failure: none yet, a wrapper in a phase other than finished, or a job
	// blocked by a dependency.
	ToneNeutral OutcomeTone = iota
	ToneSuccess
	ToneFailure
)

// Tone is how a view marks the outcome.
func (outcome Outcome) Tone() OutcomeTone {
	switch {
	case outcome.Origin == OriginNone || outcome.Blocked:
		return ToneNeutral
	case outcome.Accepted:
		return ToneSuccess
	case outcome.Reason != "":
		return ToneFailure
	case outcome.Origin == OriginWrapper && outcome.Phase != "finished":
		return ToneNeutral
	case outcome.ExitCode == 0 && !outcome.Unknown:
		return ToneSuccess
	default:
		return ToneFailure
	}
}

// RecordedOnlyByRun returns why the attempt has no outcome or logs of its
// own: the reason the run recorded for it, or "" when the attempt recorded
// its own outcome.
func (outcome Outcome) RecordedOnlyByRun() string {
	if outcome.Origin != OriginRun {
		return ""
	}
	return strings.TrimSpace(outcome.Reason)
}

// Final reports whether the job has its final result, which no retry
// replaces: the run's summary records it, or the run recorded it beside the
// job's latest attempt. A failure without one may be between retries. The
// error is why the attempt's final-result record could not be checked.
func (job Job) Final() (bool, error) {
	if job.HasSummary || job.Attempt.finalRecorded {
		return true, nil
	}
	return false, job.Attempt.finalRecordErr
}

// FinalRecorded reports whether jobDir, a job's latest attempt or the
// directory of a job without one, records the job's final result, as
// Job.Final reads it.
func FinalRecorded(jobDir string) (bool, error) {
	path, err := state.ValidatedStateFile(jobDir, state.FinalResultFileName)
	if err != nil {
		return false, err
	}
	recorded, err := statFinalRecord(path)
	if err != nil || !recorded {
		return false, err
	}
	reopened, err := statFinalRecord(filepath.Join(jobDir, ReopenedMarkerName))
	return !reopened, err
}

// statFinalRecord reports whether path, an attempt's final-result record or
// the marker that it was discarded, exists.
func statFinalRecord(path string) (bool, error) {
	// codeql[go/path-injection]: path is restricted by ValidatedStateFile to the final-result file.
	_, err := os.Stat(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	default:
		return false, fmt.Errorf("cannot check the final result record: %w", err)
	}
}
