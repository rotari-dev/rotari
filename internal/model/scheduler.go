package model

// SlurmEvidence contains observations from a single submitted attempt. A nil
// observation means the command was not queried, not that it failed.
type SlurmEvidence struct {
	JobID           string                `json:"job_id"`
	Squeue          *SchedulerObservation `json:"squeue"`
	Sacct           *SchedulerObservation `json:"sacct"`
	WrapperExitCode *int                  `json:"wrapper_exit"`
	// Source identifies terminal evidence: wrapper, squeue, sacct, or cancel_marker.
	Source string `json:"source,omitempty"`
}

// SchedulerObservation records the latest query. State is the reported state,
// "missing" for a successful empty query, or "unavailable" on error.
type SchedulerObservation struct {
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

const (
	SubmissionUnavailable = "unavailable"
	SubmissionRejected    = "rejected"
	SubmissionAmbiguous   = "ambiguous"
)

// KnownExitCode returns the result's exit code unless tracking ended without
// an outcome, or submission failed before a job exit could be observed.
func (result JobResult) KnownExitCode() (int, bool) {
	if result.OutcomeUnknown || result.SubmissionFailure != "" || (result.Slurm != nil && result.Slurm.Source == "squeue") ||
		result.ExitCode != 0 && len(result.RequiredWrittenMissing) > 0 {
		return 0, false
	}
	return result.ExitCode, true
}
