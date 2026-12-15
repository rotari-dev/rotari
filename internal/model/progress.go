package model

// ProgressEvent is a run-start, job-start, job-result, warning, or
// run-failure event. Its fields preserve the attached supervisor's progress
// stream, without transport-only responses (handshakes, control messages,
// or run completion).
type ProgressEvent struct {
	OK bool `json:"ok"`
	// Level is ProgressLevelWarning or ProgressLevelError for an event that
	// reports a problem rather than progress; empty otherwise, and in
	// journals written before it existed.
	Level           string   `json:"level,omitempty"`
	RunID           string   `json:"run_id,omitempty"`
	Notice          string   `json:"notice,omitempty"`
	InterruptedRuns []string `json:"interrupted_runs,omitempty"`
	Message         string   `json:"message,omitempty"`
	Progress        bool     `json:"progress,omitempty"`
	JobID           string   `json:"job_id,omitempty"`
	Completed       int      `json:"completed,omitempty"`
	Total           int      `json:"total,omitempty"`
	Succeeded       int      `json:"succeeded,omitempty"`
	Failed          int      `json:"failed,omitempty"`
}

// Levels of a ProgressEvent that reports a problem.
const (
	// ProgressLevelWarning is a problem the run continued after, such as a
	// final result it could not record or a notification it could not
	// deliver.
	ProgressLevelWarning = "warning"
	// ProgressLevelError is a failure of the run itself, such as one that
	// stopped it after it was accepted; see RunSummary.Error.
	ProgressLevelError = "error"
)
