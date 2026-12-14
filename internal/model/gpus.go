package model

import (
	"fmt"
	"strconv"
)

// MaxGPUs is the largest GPU count add --assume-gpus accepts. The wrapper
// records counts of up to six digits.
const MaxGPUs = 100000

// ValidateGPUs checks a job's GPU count: none, or 0 to MaxGPUs.
func ValidateGPUs(gpus *int) error {
	if gpus != nil && (*gpus < 0 || *gpus > MaxGPUs) {
		return fmt.Errorf("invalid GPU count %d: want 0 to %d", *gpus, MaxGPUs)
	}
	return nil
}

// CloneGPUs returns a copy of a GPU count, or nil for none.
func CloneGPUs(gpus *int) *int {
	if gpus == nil {
		return nil
	}
	count := *gpus
	return &count
}

// EqualGPUs reports whether two GPU counts are both unset or equal.
func EqualGPUs(left, right *int) bool {
	return (left == nil) == (right == nil) && (left == nil || *left == *right)
}

// FormatGPUs shows a GPU count, and none as empty.
func FormatGPUs(gpus *int) string {
	if gpus == nil {
		return ""
	}
	return strconv.Itoa(*gpus)
}
