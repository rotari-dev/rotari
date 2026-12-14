package model

import (
	"fmt"
	"strconv"
)

// MaxCPUs is the largest CPU count accepted for an accounting assumption.
const MaxCPUs = 100000

// ValidateCPUs checks a job's CPU count: none, or 1 to MaxCPUs.
func ValidateCPUs(cpus *int) error {
	if cpus != nil && (*cpus < 1 || *cpus > MaxCPUs) {
		return fmt.Errorf("invalid CPU count %d: want 1 to %d", *cpus, MaxCPUs)
	}
	return nil
}

// CloneCPUs returns a copy of a CPU count, or nil for none.
func CloneCPUs(cpus *int) *int {
	if cpus == nil {
		return nil
	}
	count := *cpus
	return &count
}

// EqualCPUs reports whether two CPU counts are both unset or equal.
func EqualCPUs(left, right *int) bool {
	return (left == nil) == (right == nil) && (left == nil || *left == *right)
}

// FormatCPUs shows a CPU count, and none as empty.
func FormatCPUs(cpus *int) string {
	if cpus == nil {
		return ""
	}
	return strconv.Itoa(*cpus)
}
