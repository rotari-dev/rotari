package usage

import "github.com/rotari-dev/rotari/internal/jobstatus"

// Outcomes of an attempt in an attempt list, as jobstatus measures them.
// Only failed attempts count as failed: cancelled, running, and unknown
// outcomes do not.
const (
	OutcomeSuccess   = jobstatus.OutcomeSuccess
	OutcomeFailed    = jobstatus.OutcomeFailed
	OutcomeCancelled = jobstatus.OutcomeCancelled
	OutcomeRunning   = jobstatus.OutcomeRunning
	OutcomeUnknown   = jobstatus.OutcomeUnknown
)
