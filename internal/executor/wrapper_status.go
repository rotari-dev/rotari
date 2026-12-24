package executor

import (
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// WrapperStatus is the contents of status.json, written by StatusWrapperScript
// as a job runs and read back by both the local and scheduler executors (and
// by cmd/rotari's show/web/run-summary code, which polls it directly).
type WrapperStatus struct {
	Phase    string   `json:"phase"`
	ExitCode int      `json:"exit_code,omitempty"`
	Error    string   `json:"error,omitempty"`
	Hosts    []string `json:"hosts,omitempty"`
	// SlurmNode is SLURMD_NODENAME where the wrapper ran under Slurm: the
	// node's name that --exclude takes, which Hosts' hostname may not be.
	SlurmNode  string `json:"slurm_node,omitempty"`
	StartedAt  string `json:"started_at,omitempty"`
	FinishedAt string `json:"finished_at,omitempty"`
	// GPUs is the attempt's GPU count as the wrapper found it, and
	// GPUsSource where from (GPU detection or assumption); nil when
	// unknown.
	GPUs       *int   `json:"gpus,omitempty"`
	GPUsSource string `json:"gpus_source,omitempty"`
	// CPUs is the attempt's CPU count from scheduler detection or assumption.
	CPUs       *int   `json:"cpus,omitempty"`
	CPUsSource string `json:"cpus_source,omitempty"`
	// NodeAtStart and NodeAtFinish are how busy the wrapper's node was at
	// StartedAt and FinishedAt, nil where it could not be read.
	NodeAtStart  *model.NodeLoad `json:"node_at_start,omitempty"`
	NodeAtFinish *model.NodeLoad `json:"node_at_finish,omitempty"`
}

func LoadWrapperStatus(store state.Store, path string) (WrapperStatus, bool) {
	var status WrapperStatus
	if err := store.ReadJSON(path, &status); err != nil {
		return WrapperStatus{}, false
	}
	return status, true
}

func jobResultFromStatus(jobID string, command []string, status WrapperStatus) model.JobResult {
	return model.JobResult{
		ID: jobID, Command: command, ExitCode: status.ExitCode, Error: status.Error, Hosts: status.Hosts, SlurmNode: status.SlurmNode,
		OutcomeUnknown: strings.EqualFold(strings.TrimSpace(status.Phase), "unknown"),
	}
}

// AllocatedGPUs is gpus, a count recorded with source (WrapperStatus), when
// it is one the job was allocated or restricted to, and nil for one that
// add --assume-gpus gave, which says nothing of the node.
func AllocatedGPUs(gpus *int, source string) *int {
	if source == GPUsFromAssumption {
		return nil
	}
	return gpus
}
