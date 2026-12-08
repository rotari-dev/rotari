package jobfilter

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestParseRetryConditionChecksValuesAsTheFiltersDo(t *testing.T) {
	for input, want := range map[string]string{
		"exit:3":                          "exit:3",
		"exit: 3, 4":                      "exit:3,4",
		"kind:oom":                        "kind:oom",
		"cause:CUDA/GPU memory exhausted": "cause:CUDA/GPU memory exhausted",
	} {
		got, err := ParseRetryCondition(input)
		if err != nil || got != want {
			t.Errorf("ParseRetryCondition(%q) = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", "3", "exit:", "exit:x", "kind:nope", "cause:--", "host:gpu1"} {
		if got, err := ParseRetryCondition(input); err == nil {
			t.Errorf("ParseRetryCondition(%q) = %q, want an error", input, got)
		}
	}
	if err := ValidateRetryConditions([]string{"exit:1"}, []string{"kind:bogus"}); err == nil || !strings.Contains(err.Error(), "--no-retry-on") {
		t.Errorf("ValidateRetryConditions error = %v, want one naming --no-retry-on", err)
	}
}

func TestRetryRuleDecidesAsResultFiltersSelect(t *testing.T) {
	oomDiagnosed := model.JobResult{ExitCode: 1, Error: "exit status 1", DiagnosisStatus: model.DiagnosisMatched,
		Diagnoses: []model.RuleDiagnosis{{Name: "CUDA/GPU memory exhausted", Kinds: []string{model.FailureKindOOM}}}}
	exit3 := model.JobResult{ExitCode: 3, Error: "exit status 3", DiagnosisStatus: model.DiagnosisNoMatch}
	signalled := model.JobResult{ExitCode: 137, Error: "exit status 137", DiagnosisStatus: model.DiagnosisNoMatch}
	tests := []struct {
		name    string
		rule    RetryRule
		result  model.JobResult
		allowed bool
		skipped string
	}{
		{name: "no rule", result: exit3, allowed: true},
		{name: "no-retry-on exit matches", rule: RetryRule{NoRetryOn: []string{"exit:3"}}, result: exit3, skipped: "no-retry-on exit:3"},
		{name: "no-retry-on exit list", rule: RetryRule{NoRetryOn: []string{"exit:2,3"}}, result: exit3, skipped: "no-retry-on exit:2,3"},
		{name: "no-retry-on other exit", rule: RetryRule{NoRetryOn: []string{"exit:4"}}, result: exit3, allowed: true},
		{name: "retry-on kind matches", rule: RetryRule{RetryOn: []string{"kind:signal"}}, result: signalled, allowed: true},
		{name: "retry-on nothing matches", rule: RetryRule{RetryOn: []string{"kind:signal", "exit:2"}}, result: exit3, skipped: "no retry-on condition matched (kind:signal, exit:2)"},
		{name: "no-retry-on checked first", rule: RetryRule{RetryOn: []string{"exit:3"}, NoRetryOn: []string{"exit:3"}}, result: exit3, skipped: "no-retry-on exit:3"},
		{name: "kind from a diagnosis", rule: RetryRule{NoRetryOn: []string{"kind:oom"}}, result: oomDiagnosed, skipped: "no-retry-on kind:oom"},
		{name: "cause by its ID", rule: RetryRule{RetryOn: []string{"cause:cuda-gpu-memory-exhausted"}}, result: oomDiagnosed, allowed: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := test.rule.Decide(test.result)
			if got.Allowed != test.allowed || got.Skipped != test.skipped {
				t.Fatalf("Decide() = %+v, want allowed=%v skipped=%q", got, test.allowed, test.skipped)
			}
		})
	}
}

// TestRetryRuleAndFilterAgree checks that a condition decides a result
// exactly as the result filter of the same value selects it.
func TestRetryRuleAndFilterAgree(t *testing.T) {
	results := []model.JobResult{
		{ExitCode: 3, Error: "exit status 3"},
		{ExitCode: 137, Error: "exit status 137"},
		{ExitCode: model.TimeoutExitCode, Error: "timed out after 5s"},
		{ExitCode: 1, Error: "cancelled by user"},
		{ExitCode: 1, DiagnosisStatus: model.DiagnosisMatched, Diagnoses: []model.RuleDiagnosis{{Name: "Python exception"}}},
	}
	conditions := map[string]Filter{
		"exit:3":                 {ExitCodes: []int{3}},
		"kind:signal":            {FailureKinds: []string{"signal"}},
		"kind:timeout":           {FailureKinds: []string{"timeout"}},
		"cause:timeout":          {FailureCauses: []string{"timeout"}},
		"cause:cancelled":        {FailureCauses: []string{"cancelled"}},
		"cause:python-exception": {FailureCauses: []string{"python-exception"}},
	}
	for condition, filter := range conditions {
		for _, result := range results {
			stopped := !RetryRule{NoRetryOn: []string{condition}}.Decide(result).Allowed
			if selected := filter.matchesResult(result, true); stopped != selected {
				t.Errorf("%s on %+v: retry rule matched %v, filter selected %v", condition, result, stopped, selected)
			}
		}
	}
}

// TestRetryRuleSaysWhatItCouldNotCheck checks that a kind or cause condition
// is undecided, not a non-match, when the log could not be diagnosed.
func TestRetryRuleSaysWhatItCouldNotCheck(t *testing.T) {
	unreadable := model.JobResult{ExitCode: 1, Error: "exit status 1", DiagnosisStatus: model.DiagnosisUnavailable}
	retryOn := RetryRule{RetryOn: []string{"cause:cuda-error"}}.Decide(unreadable)
	if retryOn.Allowed || !strings.Contains(retryOn.Skipped, "retry-on cause:cuda-error could not be checked") {
		t.Fatalf("retry-on undecided = %+v, want no retry saying the condition could not be checked", retryOn)
	}
	noRetryOn := RetryRule{NoRetryOn: []string{"cause:cuda-error", "exit:1"}}.Decide(unreadable)
	if noRetryOn.Allowed || noRetryOn.Skipped != "no-retry-on exit:1" {
		t.Fatalf("decidable condition after an undecided one = %+v, want it to stop the retry", noRetryOn)
	}
	allowed := RetryRule{NoRetryOn: []string{"cause:cuda-error"}}.Decide(unreadable)
	if !allowed.Allowed || !reflect.DeepEqual(allowed.Undecided, []string{"no-retry-on cause:cuda-error"}) {
		t.Fatalf("no-retry-on undecided = %+v, want a retry with the condition named as undecided", allowed)
	}
}

func TestRetryRuleForPrefersTheJobsOwnConditions(t *testing.T) {
	run := []string{"kind:signal"}
	if got := RetryRuleFor(model.JobSpec{}, run, nil); !reflect.DeepEqual(got.RetryOn, run) {
		t.Fatalf("job without conditions = %+v, want the run's", got)
	}
	got := RetryRuleFor(model.JobSpec{NoRetryOn: []string{"exit:3"}}, run, nil)
	if len(got.RetryOn) != 0 || !reflect.DeepEqual(got.NoRetryOn, []string{"exit:3"}) {
		t.Fatalf("job with conditions = %+v, want only its own", got)
	}
}
