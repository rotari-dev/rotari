package jobstatus

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// Outcomes of a measured attempt. Only failed attempts count as failed:
// cancelled, running, and unknown outcomes do not.
const (
	OutcomeSuccess   = "success"
	OutcomeFailed    = "failed"
	OutcomeCancelled = "cancelled"
	OutcomeRunning   = "running"
	OutcomeUnknown   = "unknown"
)

// maxUnmeasuredReason bounds the reason an attempt could not be measured,
// which can quote recorded text.
const maxUnmeasuredReason = 300

// Measurement is the wall time and allocated resource-hours of one started
// attempt. Resource-hours are nil when the attempt recorded no count.
type Measurement struct {
	StartedAt  time.Time `json:"started_at"`
	FinishedAt string    `json:"finished_at,omitempty"`
	// EndEstimated means the attempt recorded no end of its own, so it is
	// measured up to the end of its run, which FinishedAt then gives.
	EndEstimated bool     `json:"end_estimated,omitempty"`
	WallSeconds  float64  `json:"wall_seconds"`
	CPUs         *int     `json:"cpus"`
	CPUsSource   string   `json:"cpus_source,omitempty"`
	CPUHours     *float64 `json:"cpu_hours"`
	GPUs         *int     `json:"gpus"`
	GPUsSource   string   `json:"gpus_source,omitempty"`
	GPUHours     *float64 `json:"gpu_hours"`
	Outcome      string   `json:"outcome"`
	Running      bool     `json:"running"`
}

// AttemptUsage is what measuring one attempt found. An attempt that has not
// started is not Started and has nothing to measure. A started attempt has
// either a Measurement or, when its records cannot be measured, the reason
// in Unmeasured; its Outcome is known either way.
type AttemptUsage struct {
	Started bool
	// StartedText is the start as recorded, which may not parse.
	StartedText string
	Outcome     string
	Measurement *Measurement
	Unmeasured  string
}

// UsageTotals sums the usage of some attempts. Attempts counts every started
// attempt, UnmeasuredAttempts those of them that could not be measured, whose
// time is in no total. Resource-hours are nil when no measured attempt
// recorded a count; the unknown counts are of measured attempts.
type UsageTotals struct {
	Attempts           int      `json:"attempts"`
	UnmeasuredAttempts int      `json:"unmeasured_attempts"`
	CPUHours           *float64 `json:"cpu_hours"`
	CPUUnknownAttempts int      `json:"cpu_unknown_attempts"`
	GPUHours           *float64 `json:"gpu_hours"`
	GPUUnknownAttempts int      `json:"gpu_unknown_attempts"`
}

// SumUsage totals the started attempts among usages.
func SumUsage(usages []AttemptUsage) UsageTotals {
	var totals UsageTotals
	var cpuHours, gpuHours float64
	hasCPU, hasGPU := false, false
	for _, usage := range usages {
		if !usage.Started {
			continue
		}
		totals.Attempts++
		measurement := usage.Measurement
		if measurement == nil {
			totals.UnmeasuredAttempts++
			continue
		}
		if measurement.CPUHours == nil {
			totals.CPUUnknownAttempts++
		} else {
			hasCPU = true
			cpuHours += *measurement.CPUHours
		}
		if measurement.GPUHours == nil {
			totals.GPUUnknownAttempts++
		} else {
			hasGPU = true
			gpuHours += *measurement.GPUHours
		}
	}
	if hasCPU {
		totals.CPUHours = &cpuHours
	}
	if hasGPU {
		totals.GPUHours = &gpuHours
	}
	return totals
}

// RunUsage measures the attempts of one run up to Now. The run's end, which
// an attempt without an end of its own is measured up to, is read once, on
// first need. It is safe for concurrent use.
type RunUsage struct {
	store  state.Store
	runDir string
	now    time.Time

	once     sync.Once
	end      time.Time
	endFound bool
	endErr   error
}

// NewRunUsage measures the attempts of runDir up to now, or up to the
// current time when now is zero.
func NewRunUsage(store state.Store, runDir string, now time.Time) *RunUsage {
	if now.IsZero() {
		now = time.Now()
	}
	return &RunUsage{store: store, runDir: runDir, now: now}
}

// Now is the time running attempts are measured up to.
func (run *RunUsage) Now() time.Time {
	return run.now
}

// Measure reads and measures the attempt in attemptDir, an attempt
// directory of the run.
func (run *RunUsage) Measure(attemptDir string, job model.JobSpec) AttemptUsage {
	return run.MeasureRead(attemptDir, job, ReadAttempt(run.store, attemptDir))
}

// MeasureRead measures the attempt in attemptDir from attempt, its outcome
// as ReadAttempt read it.
//
// The attempt's start is its wrapper's started_at; an attempt without one
// has not started. A finished attempt ends at its recorded finished_at; one
// the shared chain finished without a finish time, such as an attempt the
// scheduler recorded as out of memory before its wrapper recorded the end,
// ends when its run ended, marked EndEstimated. So does a running attempt of
// a run that has ended, which can no longer be running; its outcome is
// unknown. A running attempt of a live run is measured up to now, and for no
// time when its start is after now, as when its node's clock is ahead. A
// record that cannot be read or parsed, and a finished attempt without a
// finish time in a run that has not ended, leave the attempt unmeasured with
// the reason.
func (run *RunUsage) MeasureRead(attemptDir string, job model.JobSpec, attempt Attempt) AttemptUsage {
	usage := AttemptUsage{Outcome: OutcomeRunning}
	if attempt.Finished() {
		usage.Outcome = finishedOutcome(attempt, job)
	}
	startText, err := attemptStart(attemptDir, attempt)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return AttemptUsage{}
		}
		usage.Started = true
		return usage.unmeasured(fmt.Sprintf("read start time: %v", err))
	}
	if startText == "" {
		return AttemptUsage{}
	}
	usage.Started, usage.StartedText = true, startText
	started, err := time.Parse(time.RFC3339Nano, startText)
	if err != nil {
		return usage.unmeasured(fmt.Sprintf("invalid start time %q", startText))
	}
	measurement := &Measurement{
		StartedAt: started,
		CPUs:      model.CloneCPUs(attempt.Wrapper.CPUs), CPUsSource: attempt.Wrapper.CPUsSource,
		GPUs: model.CloneGPUs(attempt.Wrapper.GPUs), GPUsSource: attempt.Wrapper.GPUsSource,
	}
	var end time.Time
	if attempt.Finished() {
		finishText, _, err := state.LoadAttemptTimestamp(attemptDir, "finished_at")
		if err != nil {
			return usage.unmeasured(fmt.Sprintf("read finish time: %v", err))
		}
		finishText = strings.TrimSpace(finishText)
		if finishText != "" {
			if end, err = time.Parse(time.RFC3339Nano, finishText); err != nil {
				return usage.unmeasured(fmt.Sprintf("invalid finish time %q", finishText))
			}
			if end.Before(started) {
				return usage.unmeasured(fmt.Sprintf("finish time %s is before start time %s", finishText, startText))
			}
			measurement.FinishedAt = finishText
		} else {
			runEnd, ended, err := run.runEnd()
			if err != nil {
				return usage.unmeasured(fmt.Sprintf("finished attempt has no finish time, and its run's end cannot be read: %v", err))
			}
			if !ended {
				return usage.unmeasured("finished attempt has no finish time, and its run has not ended")
			}
			end = runEnd
			measurement.FinishedAt, measurement.EndEstimated = runEnd.UTC().Format(time.RFC3339Nano), true
		}
	} else {
		runEnd, ended, err := run.runEnd()
		if err != nil {
			return usage.unmeasured(fmt.Sprintf("read the end of the attempt's run: %v", err))
		}
		if ended {
			usage.Outcome = OutcomeUnknown
			end = runEnd
			measurement.FinishedAt, measurement.EndEstimated = runEnd.UTC().Format(time.RFC3339Nano), true
		} else {
			end = run.now
			measurement.Running = true
		}
	}
	measurement.Outcome = usage.Outcome
	if end.After(started) {
		measurement.WallSeconds = end.Sub(started).Seconds()
	}
	if measurement.CPUs != nil {
		hours := measurement.WallSeconds * float64(*measurement.CPUs) / 3600
		measurement.CPUHours = &hours
	}
	if measurement.GPUs != nil {
		hours := measurement.WallSeconds * float64(*measurement.GPUs) / 3600
		measurement.GPUHours = &hours
	}
	usage.Measurement = measurement
	return usage
}

func (usage AttemptUsage) unmeasured(reason string) AttemptUsage {
	if len(reason) > maxUnmeasuredReason {
		reason = reason[:maxUnmeasuredReason] + "…"
	}
	usage.Unmeasured = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return ' '
		}
		return r
	}, reason)
	return usage
}

// MeasureResultAttempt measures the attempt that produced the result origin
// names, following carried jobs as ResultAttemptDir does, as of now. It is
// not Started when no such attempt exists, and an error when a carry cannot
// be read.
func MeasureResultAttempt(store state.Store, runsDir string, origin model.JobOrigin, job model.JobSpec, now time.Time) (AttemptUsage, error) {
	dir, err := ResultAttemptDir(runsDir, origin)
	if err != nil || dir == "" {
		return AttemptUsage{}, err
	}
	// An attempt directory is RUN/JOB/attempts/ATTEMPT.
	runDir := filepath.Dir(filepath.Dir(filepath.Dir(dir)))
	return NewRunUsage(store, runDir, now).Measure(dir, job), nil
}

// attemptStart returns the attempt's recorded start: its wrapper's
// started_at, "" when the wrapper has not recorded one, and an error when
// its status.json exists but cannot be read; fs.ErrNotExist when there is
// none.
func attemptStart(attemptDir string, attempt Attempt) (string, error) {
	if attempt.HasWrapper {
		return strings.TrimSpace(attempt.Wrapper.StartedAt), nil
	}
	value, path, err := state.LoadAttemptTimestamp(attemptDir, "started_at")
	if err != nil {
		return "", err
	}
	if path == "" {
		return "", fs.ErrNotExist
	}
	if strings.TrimSpace(value) != "" {
		// The start is readable, but the rest of the record, which gives the
		// attempt's counts, is not.
		return "", fmt.Errorf("%s records a start but cannot be decoded", path)
	}
	return "", nil
}

func finishedOutcome(attempt Attempt, job model.JobSpec) string {
	result, ok := attempt.Result(job)
	if !ok {
		return OutcomeUnknown
	}
	switch model.ResultStatus(result, true) {
	case model.StatusSuccess:
		return OutcomeSuccess
	case model.StatusFailed:
		return OutcomeFailed
	case model.StatusCancelled:
		return OutcomeCancelled
	}
	return OutcomeUnknown
}

// runEnd returns when the run ended: its summary's finish time, or for a
// run unlock released without a summary, when it was released. ended is
// false while the run has not ended, including an interrupted run that has
// not been unlocked.
func (run *RunUsage) runEnd() (end time.Time, ended bool, err error) {
	run.once.Do(func() {
		run.end, run.endFound, run.endErr = ReadRunEnd(run.store, run.runDir, run.now)
	})
	return run.end, run.endFound, run.endErr
}

// ReadRunEnd returns when the run in runDir ended, as of now: its summary's
// finish time; for a run without a summary whose coordinator has stopped
// beating, its last heartbeat, when the coordinator was last known alive; or
// for a run unlock released without a summary, the time of that recovery,
// or the last heartbeat when that came first. A heartbeat has stopped once
// it is older than state.HeartbeatStaleAfter plus
// state.HeartbeatClockMargin, as runview.HeartbeatWarning reads it; a live
// coordinator rewrites it every state.HeartbeatInterval. ended is false
// while none of these is recorded. A record that exists but cannot be read
// or parsed is an error.
func ReadRunEnd(store state.Store, runDir string, now time.Time) (end time.Time, ended bool, err error) {
	head, err := state.LoadRunSummaryHead(filepath.Join(runDir, "summary.json"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return time.Time{}, false, fmt.Errorf("read run summary: %w", err)
	case strings.TrimSpace(head.FinishedAt) != "":
		end, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(head.FinishedAt))
		if err != nil {
			return time.Time{}, false, fmt.Errorf("invalid run finish time %q", head.FinishedAt)
		}
		return end, true, nil
	}
	beat, beatFound, err := store.LoadHeartbeat(runDir)
	if err != nil {
		return time.Time{}, false, fmt.Errorf("read run heartbeat: %w", err)
	}
	var lastBeat time.Time
	if beatFound {
		if lastBeat, err = time.Parse(time.RFC3339Nano, strings.TrimSpace(beat.At)); err != nil {
			return time.Time{}, false, fmt.Errorf("invalid run heartbeat time %q", beat.At)
		}
	}
	context, err := state.LoadContext(store, runDir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, false, fmt.Errorf("read run context: %w", err)
	}
	// A continue takeover hands the run to a new coordinator; it does not end it.
	if err == nil && context.Recovery != nil && strings.TrimSpace(context.Recovery.At) != "" && context.Recovery.Action != model.RunRecoveryActionContinue {
		end, err = time.Parse(time.RFC3339Nano, strings.TrimSpace(context.Recovery.At))
		if err != nil {
			return time.Time{}, false, fmt.Errorf("invalid run recovery time %q", context.Recovery.At)
		}
		if beatFound && lastBeat.Before(end) {
			end = lastBeat
		}
		return end, true, nil
	}
	if beatFound && now.Sub(lastBeat) >= state.HeartbeatStaleAfter+state.HeartbeatClockMargin {
		return lastBeat, true, nil
	}
	return time.Time{}, false, nil
}
