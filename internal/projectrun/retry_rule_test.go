package projectrun

import (
	"fmt"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/model"
)

// TestDecideRetryDiagnosesOnlyWhenARuleNeedsIt checks that an exit-code rule
// decides without reading the log, that a cause rule diagnoses first and
// keeps the diagnosis on the result, and that an undecided condition that
// still allows the retry is said in the run log.
func TestDecideRetryDiagnosesOnlyWhenARuleNeedsIt(t *testing.T) {
	diagnosed := 0
	var logged []string
	runner := Runner{
		Logf: func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) },
		Diagnose: func(runDir string, result model.JobResult) model.JobResult {
			diagnosed++
			if result.ExitCode == 9 {
				result.DiagnosisStatus = model.DiagnosisUnavailable
				return result
			}
			result.DiagnosisStatus = model.DiagnosisMatched
			result.Diagnoses = []model.RuleDiagnosis{{Name: "CUDA error"}}
			return result
		},
	}
	job := model.JobSpec{ID: "job"}

	result, retry := runner.decideRetry("run", job, model.JobResult{ID: "job", ExitCode: 3}, jobfilter.RetryRule{NoRetryOn: []string{"exit:3"}})
	if retry || result.RetrySkipped != "no-retry-on exit:3" || diagnosed != 0 {
		t.Fatalf("exit rule: retry=%v result=%+v diagnosed=%d, want no retry, a reason, and no diagnosis", retry, result, diagnosed)
	}
	result, retry = runner.decideRetry("run", job, model.JobResult{ID: "job", ExitCode: 1}, jobfilter.RetryRule{RetryOn: []string{"cause:cuda-error"}})
	if !retry || diagnosed != 1 || result.DiagnosisStatus != model.DiagnosisMatched || result.RetrySkipped != "" {
		t.Fatalf("cause rule: retry=%v result=%+v diagnosed=%d, want a retry decided on the diagnosis", retry, result, diagnosed)
	}
	result, retry = runner.decideRetry("run", job, model.JobResult{ID: "job", ExitCode: 9}, jobfilter.RetryRule{NoRetryOn: []string{"cause:cuda-error"}})
	if !retry || len(logged) != 1 || !strings.Contains(logged[0], "no-retry-on cause:cuda-error could not be checked") {
		t.Fatalf("undecided rule: retry=%v result=%+v log=%q, want a retry and a warning", retry, result, logged)
	}
	if _, retry := runner.decideRetry("run", job, model.JobResult{ID: "job", ExitCode: 3}, jobfilter.RetryRule{}); !retry || diagnosed != 2 {
		t.Fatalf("no rule: retry=%v diagnosed=%d, want a retry without diagnosis", retry, diagnosed)
	}
}
