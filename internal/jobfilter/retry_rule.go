package jobfilter

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// Retry condition prefixes: exit:N[,N...], kind:KIND, and cause:NAME, the
// conditions of --filter-exit-code, --filter-failure-kind, and
// --filter-failure-cause.
const (
	retryConditionExit  = "exit"
	retryConditionKind  = "kind"
	retryConditionCause = "cause"
)

// ParseRetryCondition checks one --retry-on or --no-retry-on condition and
// returns it in its canonical form. Its values are checked as the filter
// options check theirs: exit codes are integers, a kind is a failure kind,
// and a cause names a cause.
func ParseRetryCondition(text string) (string, error) {
	_, canonical, err := parseRetryCondition(text)
	return canonical, err
}

// ValidateRetryConditions checks every condition of a job's or run's lists.
func ValidateRetryConditions(retryOn, noRetryOn []string) error {
	for _, list := range []struct {
		option     string
		conditions []string
	}{{"retry-on", retryOn}, {"no-retry-on", noRetryOn}} {
		for _, condition := range list.conditions {
			if _, _, err := parseRetryCondition(condition); err != nil {
				return fmt.Errorf("invalid --%s: %w", list.option, err)
			}
		}
	}
	return nil
}

// parseRetryCondition returns the result filter a condition stands for.
func parseRetryCondition(text string) (Filter, string, error) {
	prefix, value, ok := strings.Cut(strings.TrimSpace(text), ":")
	if !ok || value == "" {
		return Filter{}, "", fmt.Errorf("condition %q must be exit:N[,N...], kind:KIND, or cause:NAME", text)
	}
	switch prefix {
	case retryConditionExit:
		var codes []int
		parts := strings.Split(value, ",")
		for _, part := range parts {
			code, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil {
				return Filter{}, "", fmt.Errorf("condition %q: exit code %q is not an integer", text, part)
			}
			codes = append(codes, code)
		}
		formatted := make([]string, len(codes))
		for index, code := range codes {
			formatted[index] = strconv.Itoa(code)
		}
		return Filter{ExitCodes: codes}, retryConditionExit + ":" + strings.Join(formatted, ","), nil
	case retryConditionKind:
		if !slices.Contains(model.FailureKindValues(), value) {
			return Filter{}, "", fmt.Errorf("condition %q: unknown failure kind %q; use one of %s", text, value, strings.Join(model.FailureKindValues(), ", "))
		}
		return Filter{FailureKinds: []string{value}}, retryConditionKind + ":" + value, nil
	case retryConditionCause:
		if model.FailureCauseID(value) == "" {
			return Filter{}, "", fmt.Errorf("condition %q: failure cause %q names no cause", text, value)
		}
		return Filter{FailureCauses: []string{value}}, retryConditionCause + ":" + value, nil
	}
	return Filter{}, "", fmt.Errorf("condition %q must start with exit:, kind:, or cause:", text)
}

// RetryRule gates a failed job's retries: a failure matching a NoRetryOn
// condition is not retried, and with RetryOn conditions only a failure
// matching one of them is. Conditions mean what the same result filters
// mean in selection (matchesResult), so retries and --filter-* cannot
// disagree about a failure.
type RetryRule struct {
	RetryOn   []string
	NoRetryOn []string
}

// RetryRuleFor returns the rule a job's retries follow: its own lists when
// it has any, which replace the run's, as a job's --retry replaces the
// run's limit; otherwise the run's.
func RetryRuleFor(job model.JobSpec, runRetryOn, runNoRetryOn []string) RetryRule {
	if len(job.RetryOn) > 0 || len(job.NoRetryOn) > 0 {
		return RetryRule{RetryOn: job.RetryOn, NoRetryOn: job.NoRetryOn}
	}
	return RetryRule{RetryOn: runRetryOn, NoRetryOn: runNoRetryOn}
}

// Empty reports whether the rule leaves every failure to the retry limit.
func (rule RetryRule) Empty() bool {
	return len(rule.RetryOn) == 0 && len(rule.NoRetryOn) == 0
}

// NeedsDiagnosis reports whether a condition reads what diagnosis adds to a
// result: a cause, or a kind a diagnosis can imply.
func (rule RetryRule) NeedsDiagnosis() bool {
	for _, condition := range append(append([]string(nil), rule.RetryOn...), rule.NoRetryOn...) {
		if prefix, _, _ := strings.Cut(strings.TrimSpace(condition), ":"); prefix != retryConditionExit {
			return true
		}
	}
	return false
}

// RetryDecision is what a rule decided for one failed result.
type RetryDecision struct {
	// Allowed reports whether the rule lets the failure be retried.
	Allowed bool
	// Skipped says which condition stopped the retry, when one did, such as
	// "no-retry-on exit:3".
	Skipped string
	// Undecided lists the cause conditions that could not be checked
	// because the result has no diagnosis to check them against.
	Undecided []string
}

// Decide applies the rule to a failed result. Kind and cause conditions
// read the result's diagnosis too; when diagnosis was unavailable (the log
// could not be read), such a condition that the recorded facts do not
// match is undecided: it neither stops a retry as NoRetryOn nor allows one
// as RetryOn, and Undecided names it so the caller can say so instead of
// treating it as a non-match.
func (rule RetryRule) Decide(result model.JobResult) RetryDecision {
	undecidable := result.DiagnosisStatus == model.DiagnosisUnavailable
	decision := RetryDecision{Allowed: true}
	check := func(condition string) (matched, undecided bool) {
		filter, _, err := parseRetryCondition(condition)
		if err != nil {
			return false, false
		}
		if filter.matchesResult(result, true) {
			return true, false
		}
		// Without a diagnosis, a kind or cause the log would show is not
		// known: the condition is undecided, not a non-match.
		return false, undecidable && (len(filter.FailureKinds) > 0 || len(filter.FailureCauses) > 0)
	}
	for _, condition := range rule.NoRetryOn {
		matched, undecided := check(condition)
		if undecided {
			decision.Undecided = append(decision.Undecided, "no-retry-on "+condition)
		}
		if matched {
			decision.Allowed, decision.Skipped = false, "no-retry-on "+condition
			return decision
		}
	}
	if len(rule.RetryOn) == 0 {
		return decision
	}
	for _, condition := range rule.RetryOn {
		matched, undecided := check(condition)
		if undecided {
			decision.Undecided = append(decision.Undecided, "retry-on "+condition)
		}
		if matched {
			return decision
		}
	}
	decision.Allowed = false
	decision.Skipped = "no retry-on condition matched (" + strings.Join(rule.RetryOn, ", ") + ")"
	if len(decision.Undecided) > 0 {
		decision.Skipped += "; " + strings.Join(decision.Undecided, ", ") + " could not be checked: the job's log could not be read"
	}
	return decision
}
