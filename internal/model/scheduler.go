package model

import (
	"fmt"
	"regexp"
	"strings"
)

// SlurmEvidence contains observations from a single submitted attempt. A nil
// observation means the command was not queried, not that it failed.
type SlurmEvidence struct {
	Memory          *SlurmMemoryEvidence  `json:"memory,omitempty"`
	JobID           string                `json:"job_id"`
	Squeue          *SchedulerObservation `json:"squeue"`
	Sacct           *SchedulerObservation `json:"sacct"`
	WrapperExitCode *int                  `json:"wrapper_exit"`
	// Source identifies terminal evidence: wrapper, squeue, sacct, or cancel_marker.
	Source string `json:"source,omitempty"`
	SlurmAllocation
}

// SlurmAllocation comes from the terminal sacct row, not time spent
// waiting after submission. A missing elapsed time is distinct from zero.
type SlurmAllocation struct {
	SacctExitCode  string `json:"sacct_exit_code,omitempty"`
	NodeList       string `json:"node_list,omitempty"`
	ElapsedSeconds *int64 `json:"elapsed_seconds,omitempty"`
}

var singleSlurmNode = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

// SingleNode excludes compressed host lists and unallocated placeholders.
func (a SlurmAllocation) SingleNode() string {
	if !singleSlurmNode.MatchString(a.NodeList) {
		return ""
	}
	return a.NodeList
}

// SlurmNodeName is Slurm's name for the single node the result's attempt
// ran on, the name --exclude takes: the wrapper's SlurmNode, else the node
// of the terminal accounting row; "" when neither names one node.
func (result JobResult) SlurmNodeName() string {
	if singleSlurmNode.MatchString(result.SlurmNode) {
		return result.SlurmNode
	}
	if result.Slurm != nil {
		return result.Slurm.SingleNode()
	}
	return ""
}

// allocationFailed excludes a cancellation, timeout or failure inferred
// only from losing track of a job.
func (e *SlurmEvidence) allocationFailed() bool {
	if e == nil || e.Source != "sacct" || e.Sacct == nil {
		return false
	}
	switch e.Sacct.State {
	case "failed", "node_fail", "boot_fail":
		return true
	}
	return false
}

func (e *SlurmEvidence) startupFailure() bool {
	return e.allocationFailed() && e.ElapsedSeconds != nil && *e.ElapsedSeconds >= 0 && *e.ElapsedSeconds <= 5
}

// StartupFailureNode identifies only an unambiguous node for a failed job
// whose diagnosis found no output.
func (result JobResult) StartupFailureNode() string {
	if !result.NoLog || result.Accepted || ResultStatus(result, true) != StatusFailed || !result.Slurm.startupFailure() {
		return ""
	}
	return result.Slurm.SingleNode()
}

// LoglessFailure describes the allocation once the caller has checked both
// output streams. Older records may have neither a node nor a duration.
func (e *SlurmEvidence) LoglessFailure() string {
	if !e.allocationFailed() || (e.NodeList == "" && e.ElapsedSeconds == nil && e.SacctExitCode == "") {
		return ""
	}
	outcome := "Failed"
	if seconds := e.ElapsedSeconds; seconds != nil {
		if e.startupFailure() {
			outcome = fmt.Sprintf("Failed at startup (%ds)", *seconds)
		} else {
			outcome += fmt.Sprintf(" after %ds", *seconds)
		}
	}
	outcome += ", no logs"
	if node := e.SingleNode(); node != "" {
		outcome += ", node " + node
	} else if e.NodeList != "" {
		outcome += fmt.Sprintf(", nodes %q", e.NodeList)
	}
	outcome += "; sacct State=" + strings.ToUpper(e.Sacct.State)
	if e.SacctExitCode != "" {
		outcome += " ExitCode=" + e.SacctExitCode
	}
	if e.startupFailure() {
		outcome += ". The wrapper may have failed before writing logs; a node issue is possible."
	}
	return outcome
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
