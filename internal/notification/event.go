package notification

import (
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

type EventKind string

const (
	JobFinished EventKind = "job.finished"
	RunFinished EventKind = "run.finished"
	// RunContinued records an explicit coordinator handover.
	RunContinued EventKind = "run.continued"
	// RunInterrupted is a run whose process stopped before finishing it,
	// recorded by a stopping coordinator or a reader that notices its death.
	RunInterrupted EventKind = "run.interrupted"
	// RunUnresponsive is an active run whose coordinator, on another host or
	// in another PID namespace, has stopped writing its heartbeat. Nothing
	// proves that it stopped.
	RunUnresponsive EventKind = "run.unresponsive"
	// RunResponsive is an unresponsive run whose heartbeat moved again.
	RunResponsive EventKind = "run.responsive"
)

// IsRunKind reports whether kind is about a whole run rather than a job.
func IsRunKind(kind EventKind) bool {
	return kind == RunFinished || kind == RunContinued || kind == RunInterrupted || kind == RunUnresponsive || kind == RunResponsive
}

type Event struct {
	Kind              EventKind        `json:"event"`
	OccurredAt        string           `json:"occurred_at"`
	Project           string           `json:"project,omitempty"`
	RunID             string           `json:"run_id,omitempty"`
	RunName           string           `json:"run_name,omitempty"`
	RunStatus         string           `json:"run_status,omitempty"`
	Generation        int              `json:"generation,omitempty"`
	AssumedStopped    bool             `json:"assumed_stopped,omitempty"`
	JobStatus         string           `json:"job_status,omitempty"`
	ExitCode          int              `json:"exit_code,omitempty"`
	Successes         int              `json:"success_count,omitempty"`
	Failures          int              `json:"failure_count,omitempty"`
	DiagnosisOutdated bool             `json:"diagnosis_outdated,omitempty"`
	Job               *model.JobSpec   `json:"job,omitempty"`
	Result            *model.JobResult `json:"result,omitempty"`
	StartedAt         string           `json:"started_at,omitempty"`
	FinishedAt        string           `json:"finished_at,omitempty"`
	// Host and LastHeartbeatAt are where an unresponsive run's coordinator
	// ran and the time its last heartbeat recorded, by that host's clock.
	Host            string `json:"host,omitempty"`
	LastHeartbeatAt string `json:"last_heartbeat_at,omitempty"`
	// SilentSeconds is how long the heartbeat had not changed when the run
	// was found unresponsive, by the clock of the process that found it.
	SilentSeconds int64                  `json:"silent_seconds,omitempty"`
	Interruption  *model.RunInterruption `json:"interruption,omitempty"`
	// Message explains an unresponsive or responsive run: what was seen,
	// that it proves nothing, and how to check.
	Message string `json:"message,omitempty"`
	// Notify is the run's model.RunContext.Notify, which goes before what a
	// channel selects.
	Notify string `json:"notify,omitempty"`
}

type Batch struct {
	SchemaVersion int     `json:"schema_version"`
	CreatedAt     string  `json:"created_at"`
	Project       string  `json:"project"`
	RunID         string  `json:"run_id"`
	RunName       string  `json:"run_name,omitempty"`
	Events        []Event `json:"events"`
	OmittedJobs   int     `json:"omitted_jobs,omitempty"`
}

func NewJobEvent(project, runID, runName string, job model.JobSpec, result model.JobResult, occurredAt time.Time) Event {
	status := "success"
	if result.ExitCode != 0 {
		status = "failed"
	}
	if result.OutcomeUnknown {
		status = model.StatusUnknown
	}
	return Event{Kind: JobFinished, OccurredAt: occurredAt.UTC().Format(time.RFC3339Nano), Project: project, RunID: runID, RunName: runName, Job: &job, Result: &result, JobStatus: status}
}

func (event *Event) SetTimestamps(startedAt, finishedAt string) {
	event.StartedAt = startedAt
	event.FinishedAt = finishedAt
}

func (event *Event) SetDiagnosisOutdated(outdated bool) {
	event.DiagnosisOutdated = outdated
}

func NewRunEvent(project string, summary model.RunSummary, occurredAt time.Time) Event {
	event := Event{Kind: RunFinished, OccurredAt: occurredAt.UTC().Format(time.RFC3339Nano), Project: project, RunID: summary.RunID, RunName: summary.RunName, RunStatus: summary.Status, ExitCode: summary.ExitCode, StartedAt: summary.StartedAt, FinishedAt: summary.FinishedAt}
	event.Successes, event.Failures = model.CountRunResults(summary.Results)
	return event
}

// NewInterruptedRunEvent reports run, which has its ID and, when they were
// recorded, its name and start time, as interrupted.
func NewInterruptedRunEvent(project string, run model.RunSummary, occurredAt time.Time) Event {
	return Event{Kind: RunInterrupted, OccurredAt: occurredAt.UTC().Format(time.RFC3339Nano), Project: project, RunID: run.RunID, RunName: run.RunName,
		RunStatus: "interrupted", StartedAt: run.StartedAt}
}

func NewContinuedRunEvent(project, runID string, generation int, assumedStopped bool, occurredAt time.Time) Event {
	return Event{Kind: RunContinued, OccurredAt: occurredAt.UTC().Format(time.RFC3339Nano), Project: project,
		RunID: runID, RunStatus: "running", Generation: generation, AssumedStopped: assumedStopped}
}

// NewUnresponsiveRunEvent reports run, which has its ID and, when they were
// recorded, its name and start time, as unresponsive: its coordinator on host
// last wrote a heartbeat at lastBeatAt, by its own clock, and the beat had
// not changed for silent.
func NewUnresponsiveRunEvent(project string, run model.RunSummary, host, lastBeatAt string, silent time.Duration, occurredAt time.Time) Event {
	return Event{Kind: RunUnresponsive, OccurredAt: occurredAt.UTC().Format(time.RFC3339Nano), Project: project, RunID: run.RunID, RunName: run.RunName,
		RunStatus: "unresponsive", StartedAt: run.StartedAt, Host: host, LastHeartbeatAt: lastBeatAt, SilentSeconds: int64(silent / time.Second)}
}

// NewResponsiveRunEvent reports that run, found unresponsive before, writes
// its heartbeat on host again, last at lastBeatAt by that host's clock.
func NewResponsiveRunEvent(project string, run model.RunSummary, host, lastBeatAt string, occurredAt time.Time) Event {
	event := Event{Kind: RunResponsive, OccurredAt: occurredAt.UTC().Format(time.RFC3339Nano), Project: project, RunID: run.RunID, RunName: run.RunName,
		RunStatus: "running", StartedAt: run.StartedAt, Host: host, LastHeartbeatAt: lastBeatAt}
	event.Message = ResponsiveExplanation(event)
	return event
}

// Includes reports whether the channel delivers event. Continued runs follow
// the run-success setting; interrupted, unresponsive, and responsive runs are
// run failures, and a responsive run follows an unresponsive one. The run's
// own Notify goes before all of them.
func (settings ChannelSettings) Includes(event Event) bool {
	if event.Notify == model.NotifyNever {
		return false
	}
	if event.Notify == model.NotifyAlways && IsRunKind(event.Kind) {
		return true
	}
	if event.Kind == RunContinued {
		return settings.RunSuccess
	}
	if event.Kind == RunInterrupted || event.Kind == RunUnresponsive || event.Kind == RunResponsive {
		return settings.RunFailure
	}
	if event.Kind == JobFinished {
		if event.JobStatus == model.StatusSuccess {
			return settings.JobSuccess
		}
		return settings.JobFailure
	}
	// A run's status text is "finished" or "failed", never "success"; its
	// exit code is its outcome, and any other run counts as a failure.
	if event.ExitCode == 0 {
		return settings.RunSuccess
	}
	return settings.RunFailure
}

func NewBatch(events []Event, settings ChannelSettings, createdAt time.Time) Batch {
	batch := Batch{SchemaVersion: 1, CreatedAt: createdAt.UTC().Format(time.RFC3339Nano)}
	if len(events) > 0 {
		batch.Project, batch.RunID, batch.RunName = events[0].Project, events[0].RunID, events[0].RunName
	}
	jobs := 0
	for _, event := range events {
		if !settings.Includes(event) {
			continue
		}
		if event.Kind == JobFinished {
			jobs++
			if jobs > settings.MaxJobs {
				batch.OmittedJobs++
				continue
			}
		}
		batch.Events = append(batch.Events, event)
	}
	return batch
}

func (batch Batch) Empty() bool {
	return len(batch.Events) == 0
}
