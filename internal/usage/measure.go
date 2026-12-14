package usage

import (
	"fmt"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

type AttemptInput struct {
	StartedAt  string
	FinishedAt string
	Finished   bool
	Result     *model.JobResult
	CPUs       *int
	CPUsSource string
	GPUs       *int
	GPUsSource string
}

type AttemptMeasurement struct {
	StartedAt   time.Time `json:"started_at"`
	FinishedAt  string    `json:"finished_at,omitempty"`
	WallSeconds float64   `json:"wall_seconds"`
	CPUs        *int      `json:"cpus"`
	CPUsSource  string    `json:"cpus_source,omitempty"`
	CPUHours    *float64  `json:"cpu_hours"`
	GPUs        *int      `json:"gpus"`
	GPUsSource  string    `json:"gpus_source,omitempty"`
	GPUHours    *float64  `json:"gpu_hours"`
	Outcome     string    `json:"outcome"`
	Running     bool      `json:"running"`
}

type UsageTotals struct {
	Attempts           int      `json:"attempts"`
	CPUHours           *float64 `json:"cpu_hours"`
	CPUUnknownAttempts int      `json:"cpu_unknown_attempts"`
	GPUHours           *float64 `json:"gpu_hours"`
	GPUUnknownAttempts int      `json:"gpu_unknown_attempts"`
}

// MeasureAttempt derives allocated resource-hours and outcome from one
// attempt's recorded facts. Missing resource counts remain unknown.
func MeasureAttempt(input AttemptInput, now time.Time) (AttemptMeasurement, error) {
	startedText := strings.TrimSpace(input.StartedAt)
	if startedText == "" {
		return AttemptMeasurement{}, fmt.Errorf("attempt has no started_at timestamp")
	}
	started, err := time.Parse(time.RFC3339Nano, startedText)
	if err != nil {
		return AttemptMeasurement{}, fmt.Errorf("invalid start time %q: %w", startedText, err)
	}
	if now.IsZero() {
		now = time.Now()
	}
	end := now
	measurement := AttemptMeasurement{
		StartedAt: started,
		CPUs:      model.CloneCPUs(input.CPUs), CPUsSource: input.CPUsSource,
		GPUs: model.CloneGPUs(input.GPUs), GPUsSource: input.GPUsSource,
		Outcome: OutcomeRunning,
	}
	if input.Finished {
		finishedText := strings.TrimSpace(input.FinishedAt)
		if finishedText == "" {
			return AttemptMeasurement{}, fmt.Errorf("finished attempt has no finished_at timestamp")
		}
		end, err = time.Parse(time.RFC3339Nano, finishedText)
		if err != nil {
			return AttemptMeasurement{}, fmt.Errorf("invalid finish time %q: %w", finishedText, err)
		}
		measurement.FinishedAt = finishedText
		measurement.Outcome = OutcomeUnknown
		if input.Result != nil {
			switch model.ResultStatus(*input.Result, true) {
			case model.StatusSuccess:
				measurement.Outcome = OutcomeSuccess
			case model.StatusFailed:
				measurement.Outcome = OutcomeFailed
			case model.StatusCancelled:
				measurement.Outcome = OutcomeCancelled
			}
		}
	} else {
		measurement.Running = true
	}
	if end.Before(started) {
		return AttemptMeasurement{}, fmt.Errorf("finish time %s is before start time %s", end.Format(time.RFC3339Nano), started.Format(time.RFC3339Nano))
	}
	elapsed := end.Sub(started)
	measurement.WallSeconds = elapsed.Seconds()
	if measurement.CPUs != nil {
		hours := measurement.WallSeconds * float64(*measurement.CPUs) / 3600
		measurement.CPUHours = &hours
	}
	if measurement.GPUs != nil {
		hours := measurement.WallSeconds * float64(*measurement.GPUs) / 3600
		measurement.GPUHours = &hours
	}
	return measurement, nil
}

func SumMeasurements(measurements []AttemptMeasurement) UsageTotals {
	var totals UsageTotals
	var cpuHours, gpuHours float64
	hasCPU, hasGPU := false, false
	for _, measurement := range measurements {
		totals.Attempts++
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
