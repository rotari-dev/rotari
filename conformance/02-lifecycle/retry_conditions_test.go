package lifecycle

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestRetryConditionsGateRetries runs failing jobs under `--retry 2` with
// retry conditions on the run and on jobs: a failure that `--no-retry-on`
// matches, or that no `--retry-on` condition matches, runs once and its
// result says which rule stopped the retry, in `show`, `show --json`, and
// `/api/run`; a job's own conditions replace the run's; a matching failure
// is retried to the limit; and a job waiting with `--depends-on-finished`
// starts once the stopped failure is final (RUN-21).
func TestRetryConditionsGateRetries(t *testing.T) {
	covers(t, "RUN-21")
	e := support.NewEnv(t)
	const project = "conditions"
	add := func(name string, args ...string) string {
		return support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", name}, args...)...))
	}
	runStopped := add("run-stopped", "--", "sh", "-c", "exit 3")
	ownAllowed := add("own-allowed", "--retry-on", "exit:3", "--", "sh", "-c", "exit 3")
	unmatched := add("unmatched", "--retry-on", "exit:2", "--", "sh", "-c", "exit 1")
	matched := add("matched", "--retry-on", "exit:2", "--", "sh", "-c", "exit 2")
	collect := add("collect", "--depends-on-finished", "run-stopped", "--", "true")

	for _, args := range [][]string{
		{"add", "-p", project, "--retry-on", "kind:bogus", "--", "true"},
		{"add", "-p", project, "--no-retry-on", "exit", "--", "true"},
		{"run", "-p", project, "--retry-on", "host:gpu1", "--quiet"},
	} {
		if result := e.Rotari(args...); result.Code == 0 || !strings.Contains(result.Stderr, "retry-on") {
			t.Fatalf("rotari %v accepted an invalid condition: %s", args, result)
		}
	}

	if result := e.RotariRun("run", "-p", project, "--retry", "2", "--no-retry-on", "exit:3", "--quiet"); result.Code == 0 {
		t.Fatalf("run with failing jobs succeeded: %s", result)
	}
	summary := readSummary(t, e, project)
	attempts := func(jobID string) int {
		t.Helper()
		dirs, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", summary.RunID, jobID, "attempts", "*"))
		if err != nil {
			t.Fatal(err)
		}
		return len(dirs)
	}
	for _, test := range []struct {
		name, id string
		attempts int
		skipped  string
	}{
		{"run-stopped", runStopped, 1, "no-retry-on exit:3"},
		{"own-allowed", ownAllowed, 3, ""},
		{"unmatched", unmatched, 1, "no retry-on condition matched (exit:2)"},
		{"matched", matched, 3, ""},
		{"collect", collect, 1, ""},
	} {
		if got := attempts(test.id); got != test.attempts {
			t.Errorf("%s ran %d attempts, want %d", test.name, got, test.attempts)
		}
		if got := retrySkipped(t, e, project, test.id); got != test.skipped {
			t.Errorf("%s retry_skipped = %q, want %q", test.name, got, test.skipped)
		}
	}
	if _, exit := summaryResult(t, summary, collect); exit != 0 {
		t.Errorf("collect exit code = %d, want it to run once run-stopped was final", exit)
	}

	if text := e.MustRotari("show", "-p", project, runStopped, "--no-logs").Stdout; !strings.Contains(text, "Retry skipped: no-retry-on exit:3") {
		t.Errorf("show %s does not say why it was not retried:\n%s", runStopped, text)
	}
	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(summary.RunID))
	var detail struct {
		Jobs []struct {
			ID     string `json:"id"`
			Result *struct {
				RetrySkipped string `json:"retry_skipped"`
			} `json:"result"`
		} `json:"jobs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &detail) != nil {
		t.Fatalf("/api/run: status %d: %s", response.Status, response.Body)
	}
	for _, job := range detail.Jobs {
		if job.ID == runStopped && (job.Result == nil || job.Result.RetrySkipped != "no-retry-on exit:3") {
			t.Errorf("/api/run result of run-stopped = %+v, want retry_skipped", job.Result)
		}
	}
}

// retrySkipped returns a job's retry_skipped from `show --json`.
func retrySkipped(t *testing.T, e *support.Env, project, jobID string) string {
	t.Helper()
	var shown struct {
		Jobs []struct {
			Job struct {
				ID string `json:"id"`
			} `json:"job"`
			Result *struct {
				RetrySkipped string `json:"retry_skipped"`
			} `json:"result"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil {
		t.Fatalf("show --json: %v", err)
	}
	for _, job := range shown.Jobs {
		if job.Job.ID == jobID {
			if job.Result == nil {
				return ""
			}
			return job.Result.RetrySkipped
		}
	}
	t.Fatalf("show --json has no job %s:\n%s", jobID, output)
	return ""
}
