package runlineage

import (
	"cmp"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/model"
)

// gpuFaultCause reports that need's attempt had a GPU and failed for a fault
// that keeps CUDA from starting, so that a probe looks at it by starting CUDA.
// A driver too old for the job's CUDA is not one: CUDA starts with it.
func gpuFaultCause(need ProbeNeed) bool {
	if !need.GPUs {
		return false
	}
	switch need.Failure.Cause {
	case model.GPUDeviceErrorRule:
		return true
	case model.GPUUnavailableRule:
		evidence := strings.ToLower(need.Failure.Evidence)
		return !strings.Contains(evidence, "too old") && !strings.Contains(evidence, "insufficient")
	default:
		return false
	}
}

// StoppedByACheck reports that a job failed because a check of its node before
// its work missed something a probe can check again: its own rotari probe, or
// its wrapper's check of its paths.
func StoppedByACheck(failure JobFailure) bool {
	return failure.Kind == model.FailureKindUnmetRequirement || failure.Kind == model.FailureKindUnreadablePath || failure.Cause == model.ProbeRequirementNotMetRule
}

// causeChecked reports that a ProbeTarget made for need checks why its
// attempt failed: for a GPU fault, and for one that its own probe or its
// wrapper's check of its paths stopped, when each requirement missed can be
// asked again and is not among leftOut, those the target had no room for.
// Every other cause is left to the reader, since a probe that passes says
// nothing of it.
func causeChecked(need ProbeNeed, leftOut []hostprobe.Check) bool {
	if gpuFaultCause(need) {
		return true
	}
	if !StoppedByACheck(need.Failure) {
		return false
	}
	unmet := false
	for _, probed := range need.Probes {
		for _, check := range probed.Checks() {
			if check.Met {
				continue
			}
			if !check.AskAgain || slices.ContainsFunc(leftOut, func(left hostprobe.Check) bool { return left.Kind == check.Kind && left.Dir == check.Dir }) {
				return false
			}
			unmet = true
		}
	}
	return unmet
}

// uncheckedCauses are the causes of the failed attempts among needs that a
// probe made for them, without the checks leftOut, does not check, the most frequent first.
func uncheckedCauses(needs []ProbeNeed, leftOut []hostprobe.Check) []string {
	counts := make(map[string]int)
	var causes []string
	for _, need := range needs {
		if need.Failure.Cause == "" || causeChecked(need, leftOut) {
			continue
		}
		if counts[need.Failure.Cause] == 0 {
			causes = append(causes, need.Failure.Cause)
		}
		counts[need.Failure.Cause]++
	}
	slices.SortStableFunc(causes, func(left, right string) int {
		return cmp.Or(cmp.Compare(counts[right], counts[left]), cmp.Compare(left, right))
	})
	return causes
}
