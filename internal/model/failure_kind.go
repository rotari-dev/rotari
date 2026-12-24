package model

import (
	"regexp"
	"strings"
)

// TimeoutExitCode is the exit code recorded for a job stopped by its timeout,
// matching GNU timeout.
const TimeoutExitCode = 124

// Failure kinds that --filter-failure-kind selects.
const (
	FailureKindTimeout        = "timeout"
	FailureKindCancelled      = "cancelled"
	FailureKindBlocked        = "blocked"
	FailureKindOOM            = "oom"
	FailureKindSignal         = "signal"
	FailureKindMissingWritten = "missing_written"
	FailureKindUnreadablePath = "unreadable_path"
	// FailureKindUnmetRequirement is a job whose add --require-gpus or
	// --require-free requirement rotari probe found not met on the node, or
	// could not check there, before the command started.
	FailureKindUnmetRequirement = "unmet_requirement"
	// FailureKindBudget is a job that never ran because a usage budget was
	// used up or could not be checked.
	FailureKindBudget = "budget"
	FailureKindError  = "error"
)

// BudgetErrorPrefix starts the error of a job a usage budget kept from
// starting; what follows names the budget.
const BudgetErrorPrefix = "not started: budget: "

// IsBudgetError reports whether a result's error is one a usage budget that
// kept the job from starting records.
func IsBudgetError(text string) bool {
	return strings.HasPrefix(text, BudgetErrorPrefix)
}

// A job's wrapper checks on the node, before the command starts, that the
// job's working directory is accessible and its add --require-readable paths
// are readable. A failed check ends the attempt with exit code 1, records
// the error that the matching *ErrorPrefix starts, and writes the line that
// the matching *LogPrefix starts to the job's stderr, both followed by
// "HOST: PATH". Both the wrapper and the classification as
// FailureKindUnreadablePath use these prefixes.
const (
	UnreadablePathErrorPrefix      = "required path not readable on "
	InaccessibleWorkdirErrorPrefix = "working directory not accessible on "
	UnreadablePathLogPrefix        = "rotari: required path is not readable on "
	InaccessibleWorkdirLogPrefix   = "rotari: working directory is not accessible on "
)

// The wrapper of a job with add --require-gpus or --require-free runs
// rotari probe on the node before the command starts. When a requirement is
// not met or cannot be checked, the attempt ends with exit code 1, records
// the error UnmetRequirementErrorPrefix starts, and writes the stderr line
// UnmetRequirementLogPrefix starts, both followed by "HOST: REQUIREMENT".
const (
	UnmetRequirementErrorPrefix = "requirement not met on "
	UnmetRequirementLogPrefix   = "rotari: requirement not met on "
)

// IsUnmetRequirementError reports whether a result's error is one a failed
// probe before the command started records.
func IsUnmetRequirementError(text string) bool {
	return strings.HasPrefix(text, UnmetRequirementErrorPrefix)
}

// PrestartErrorFromLog returns the error for a line that a failed check
// before the command started (a path, the working directory, or a probe
// requirement) wrote to the job's stderr, and false for any other line.
func PrestartErrorFromLog(line string) (string, bool) {
	if rest, ok := strings.CutPrefix(line, UnmetRequirementLogPrefix); ok {
		return UnmetRequirementErrorPrefix + rest, true
	}
	return UnreadablePathErrorFromLog(line)
}

// IsUnreadablePathError reports whether a result's error is one a failed
// check before the command started records.
func IsUnreadablePathError(text string) bool {
	return strings.HasPrefix(text, UnreadablePathErrorPrefix) || strings.HasPrefix(text, InaccessibleWorkdirErrorPrefix)
}

// UnreadablePathErrorFromLog returns the error for a line a failed check
// before the command started wrote to the job's stderr, and false for any
// other line.
func UnreadablePathErrorFromLog(line string) (string, bool) {
	if rest, ok := strings.CutPrefix(line, UnreadablePathLogPrefix); ok {
		return UnreadablePathErrorPrefix + rest, true
	}
	if rest, ok := strings.CutPrefix(line, InaccessibleWorkdirLogPrefix); ok {
		return InaccessibleWorkdirErrorPrefix + rest, true
	}
	return "", false
}

// oomWord matches OOM as a word, or the OOM killer's forms such as oom-kill and
// OOMKilled, and not words that contain the letters, such as room or zoom.
var oomWord = regexp.MustCompile(`\boom(?:[-_ ]?kill(?:ed|er)?)?\b`)

var failureKinds = []string{FailureKindTimeout, FailureKindCancelled, FailureKindBlocked, FailureKindOOM, FailureKindSignal, FailureKindMissingWritten, FailureKindUnreadablePath, FailureKindUnmetRequirement, FailureKindBudget, FailureKindError}

// FailureKindValues returns the failure kinds in the order the CLI lists them.
func FailureKindValues() []string {
	return append([]string(nil), failureKinds...)
}

// FailureKinds returns the kinds a failed result falls into, in
// FailureKindValues order: those its recorded error and exit code show, and
// those its saved diagnoses' rules imply, such as oom for a memory rule that
// matched only the log; error when no other applies; none for a success.
func FailureKinds(result JobResult) []string {
	if result.ExitCode == 0 || result.OutcomeUnknown {
		return nil
	}
	found := map[string]bool{}
	if len(result.RequiredWrittenMissing) > 0 {
		found[FailureKindMissingWritten] = true
	}
	recorded := result.Error
	switch {
	case IsUnreadablePathError(recorded):
		found[FailureKindUnreadablePath] = true
		// The error names a host and a path, whose words are no cause.
		recorded = ""
	case IsUnmetRequirementError(recorded):
		found[FailureKindUnmetRequirement] = true
		// The error names a host and a requirement, such as a timed-out
		// disk, whose words are no cause.
		recorded = ""
	case IsBudgetError(recorded):
		found[FailureKindBudget] = true
		// The error names a config file, whose path is no cause.
		recorded = ""
	}
	text := strings.ToLower(strings.TrimSpace(recorded))
	if result.ExitCode == TimeoutExitCode || strings.Contains(text, "timed out") || strings.Contains(text, "timeout") {
		found[FailureKindTimeout] = true
	}
	if IsCancelledError(recorded) {
		found[FailureKindCancelled] = true
	}
	if strings.HasPrefix(text, "blocked") {
		found[FailureKindBlocked] = true
	}
	if strings.Contains(text, "out of memory") || strings.Contains(text, "out_of_memory") || oomWord.MatchString(text) || strings.Contains(text, "memory limit") {
		found[FailureKindOOM] = true
	}
	if result.ExitCode > 128 {
		found[FailureKindSignal] = true
	}
	for _, diagnosis := range result.Diagnoses {
		for _, kind := range diagnosis.Kinds {
			found[kind] = true
		}
	}
	kinds := make([]string, 0, len(found)+1)
	for _, kind := range failureKinds {
		if found[kind] && kind != FailureKindError {
			kinds = append(kinds, kind)
		}
	}
	if len(kinds) == 0 {
		kinds = append(kinds, FailureKindError)
	}
	return kinds
}
