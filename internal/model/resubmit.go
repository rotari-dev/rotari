package model

import "strings"

// ResubmitRequest asks a run's coordinator to run jobs of the active run
// again, as new attempts in the same run. It is written by rotari resubmit
// or the Web API and answered by a ResubmitResponse of the same ID.
type ResubmitRequest struct {
	ID string `json:"id"`
	// At is when the request was made.
	At string `json:"at"`
	// Source is who asked: cli, web, or mcp.
	Source string   `json:"source"`
	JobIDs []string `json:"job_ids"`
	DryRun bool     `json:"dry_run,omitempty"`
	// Cancel lets the request stop a running or pending attempt first.
	Cancel bool `json:"cancel,omitempty"`
	// ExecutorOptions are appended to the executor options of each job's
	// later attempts in the run.
	ExecutorOptions []string `json:"executor_options,omitempty"`
}

// ResubmitResponse is the coordinator's answer to a ResubmitRequest: what it
// did to each job, or why it refused the request as a whole.
type ResubmitResponse struct {
	ID      string           `json:"id"`
	At      string           `json:"at"`
	Targets []ResubmitTarget `json:"targets,omitempty"`
	// Error is why the request was refused, such as a run that finished.
	Error string `json:"error,omitempty"`
}

// ResubmitTarget is what a resubmit request did to one job.
type ResubmitTarget struct {
	JobID string `json:"job_id"`
	// Action is one of the Resubmit* actions.
	Action string `json:"action"`
	// Reason says why a job was skipped, or what a stop led to.
	Reason string `json:"reason,omitempty"`
	// A preview includes what the coordinator would submit, in option order.
	Name            string   `json:"name,omitempty"`
	Command         []string `json:"command,omitempty"`
	Executor        string   `json:"executor,omitempty"`
	ExecutorOptions []string `json:"executor_options,omitempty"`
}

// Actions a ResubmitTarget records.
const (
	// ResubmitReopened reopened a cancelled or finally failed job; its next
	// attempt starts as its dependencies allow.
	ResubmitReopened = "resubmitted"
	// ResubmitStopping marks a running or pending job to be resubmitted
	// once the stop that follows the request ends its attempt.
	ResubmitStopping = "stopping"
	// ResubmitWaiting accepted, with --cancel and no executor options, a job
	// that has not started its next attempt yet; nothing was stopped.
	// Earlier versions also recorded it for a request with options.
	ResubmitWaiting = "waiting"
	// ResubmitUpdated gave the request's executor options to a job whose
	// next attempt had not been submitted to its executor yet; nothing was
	// stopped, and the attempt keeps its place.
	ResubmitUpdated = "updated"
	// ResubmitSkipped left a job as it was; Reason says why.
	ResubmitSkipped = "skipped"
	// ResubmitFinishedFirst is a stopped job whose attempt succeeded before
	// the stop reached it, so it was not resubmitted.
	ResubmitFinishedFirst = "finished before the stop"
)

// ResubmitRecord is one line of a run's resubmits.jsonl: a request with
// what it did, or, with Stop set, the outcome of a stop it asked for.
type ResubmitRecord struct {
	At              string           `json:"at"`
	RequestID       string           `json:"request_id"`
	Source          string           `json:"source,omitempty"`
	Requested       []string         `json:"requested,omitempty"`
	Cancel          bool             `json:"cancel,omitempty"`
	ExecutorOptions []string         `json:"executor_options,omitempty"`
	Stop            bool             `json:"stop,omitempty"`
	Targets         []ResubmitTarget `json:"targets,omitempty"`
	Error           string           `json:"error,omitempty"`
}

// IsBlockedResult reports whether a result records a job that never ran
// because a dependency failed, as FailureKinds classifies it.
func IsBlockedResult(result JobResult) bool {
	return result.ExitCode != 0 && strings.HasPrefix(strings.ToLower(strings.TrimSpace(result.Error)), "blocked")
}
