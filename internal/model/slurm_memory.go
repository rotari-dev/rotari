package model

import (
	"fmt"
	"strings"
)

type SlurmMemoryEvidence struct {
	State          string `json:"state,omitempty"`
	MaxRSS         string `json:"max_rss,omitempty"`
	MaxRSSStepID   string `json:"max_rss_step_id,omitempty"`
	ReqMem         string `json:"req_mem,omitempty"`
	MemoryExceeded bool   `json:"memory_exceeded,omitempty"`
	OOMStepID      string `json:"oom_step_id,omitempty"`
	OOMStepState   string `json:"oom_step_state,omitempty"`
	Error          string `json:"error,omitempty"`
}

func (e SlurmMemoryEvidence) IsOutOfMemory() bool {
	return strings.Contains(strings.ToUpper(e.State), "OUT_OF_MEMORY") ||
		strings.Contains(strings.ToUpper(e.OOMStepState), "OUT_OF_MEMORY")
}

func (e SlurmMemoryEvidence) Summary() string {
	state := e.State
	if e.OOMStepState != "" {
		if state != "" && !strings.Contains(strings.ToUpper(state), "OUT_OF_MEMORY") {
			state = fmt.Sprintf("%s (step %s: %s)", state, e.OOMStepID, e.OOMStepState)
		} else {
			state = e.OOMStepState
		}
	}
	var parts []string
	if state != "" {
		parts = append(parts, state)
	}
	switch {
	case e.MaxRSS != "" && e.ReqMem != "" && e.MemoryExceeded:
		parts = append(parts, fmt.Sprintf("MaxRSS %s > ReqMem %s", e.MaxRSS, strings.TrimSuffix(e.ReqMem, "n")))
	case e.MaxRSS != "" && e.ReqMem != "":
		parts = append(parts, fmt.Sprintf("MaxRSS %s; ReqMem %s", e.MaxRSS, e.ReqMem))
	case e.MaxRSS != "":
		parts = append(parts, "MaxRSS "+e.MaxRSS)
	case e.ReqMem != "":
		parts = append(parts, "ReqMem "+e.ReqMem)
	}
	if e.Error != "" {
		parts = append(parts, e.Error)
	}
	return strings.Join(parts, "; ")
}
