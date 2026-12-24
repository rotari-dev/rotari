package model

import (
	"fmt"
	"strconv"
	"strings"
)

// NodeLoad is how busy a node was at one moment, as its /proc files gave it;
// what could not be read is left out. It is material for a reader to judge a
// failure by, and decides nothing itself.
type NodeLoad struct {
	// Load counts processes running or, on Linux, waiting on I/O, the job's
	// own among them.
	Load *LoadAverage `json:"load,omitempty"`
	// CPUs are the node's online CPUs, not those the job may use.
	CPUs                 int     `json:"cpus,omitempty"`
	MemoryAvailableBytes *uint64 `json:"memory_available_bytes,omitempty"`
	MemoryTotalBytes     *uint64 `json:"memory_total_bytes,omitempty"`
}

// String is such as "load 182.4 (32 CPUs), memory 3.1 of 251.0 GiB
// available"; the load is the one-minute average.
func (node NodeLoad) String() string {
	var parts []string
	if node.Load != nil {
		text := "load " + strconv.FormatFloat(node.Load.One, 'f', 1, 64)
		if node.CPUs > 0 {
			text += fmt.Sprintf(" (%d CPUs)", node.CPUs)
		}
		parts = append(parts, text)
	}
	if node.MemoryAvailableBytes != nil && node.MemoryTotalBytes != nil {
		const gib = 1 << 30
		parts = append(parts, fmt.Sprintf("memory %.1f of %.1f GiB available", float64(*node.MemoryAvailableBytes)/gib, float64(*node.MemoryTotalBytes)/gib))
	}
	return strings.Join(parts, ", ")
}
