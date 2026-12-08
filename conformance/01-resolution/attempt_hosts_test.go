package resolution

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestEveryAttemptNamesItsOwnHosts checks that a job retried within a run
// lists each attempt with the hosts and times its own status file records,
// in `show JOB`, `show --json`, and `/api/run`, and that `jobs %h` and the
// failure groups name the hosts too (RES-31).
func TestEveryAttemptNamesItsOwnHosts(t *testing.T) {
	covers(t, "RES-31")
	e := support.NewEnv(t)
	const project = "hosts"
	marker := filepath.Join(e.Root, "failed-once")
	flaky := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "flaky", "--retry", "1", "--",
		"sh", "-c", `test -e "$0" && exit 0; : > "$0"; exit 3`, marker))
	e.MustRotari("add", "-p", project, "--job-name", "broken", "--", "sh", "-c", "exit 4")
	e.RotariRun("run", "-p", project, "--quiet")
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}

	var shown struct {
		RunID string `json:"run_id"`
		Jobs  []struct {
			Job struct {
				ID string `json:"id"`
			} `json:"job"`
			Attempts []struct {
				ID         string   `json:"id"`
				Number     int      `json:"attempt_number"`
				Hosts      []string `json:"hosts"`
				StartedAt  string   `json:"started_at"`
				FinishedAt string   `json:"finished_at"`
				Status     string   `json:"status"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	attemptIDs := []string{}
	for _, job := range shown.Jobs {
		if job.Job.ID != flaky {
			continue
		}
		if len(job.Attempts) != 2 {
			t.Fatalf("show --json attempts of flaky = %+v, want two", job.Attempts)
		}
		for index, attempt := range job.Attempts {
			if attempt.Number != index+1 || len(attempt.Hosts) != 1 || attempt.Hosts[0] != host || attempt.StartedAt == "" || attempt.FinishedAt == "" {
				t.Errorf("show --json attempt %d = %+v, want number %d on %s with start and finish", index, attempt, index+1, host)
			}
			attemptIDs = append(attemptIDs, attempt.ID)
		}
		if job.Attempts[0].Status != "failed" || job.Attempts[1].Status != "success" {
			t.Errorf("show --json attempt statuses = %q, %q, want failed then success", job.Attempts[0].Status, job.Attempts[1].Status)
		}
	}
	if len(attemptIDs) != 2 {
		t.Fatalf("show --json has no attempts for flaky:\n%s", output)
	}

	table := e.MustRotari("show", "-p", project, flaky, "--no-logs").Stdout
	for index, attemptID := range attemptIDs {
		row := ""
		for _, line := range strings.Split(table, "\n") {
			if strings.Contains(line, attemptID) {
				row = line
			}
		}
		if !strings.Contains(row, host) || !strings.HasPrefix(strings.TrimSpace(row), []string{"1 ", "2 "}[index]) {
			t.Errorf("show %s attempt row for %s = %q, want its number and host %s:\n%s", flaky, attemptID, row, host, table)
		}
	}
	if !strings.Contains(table, "exit 3") {
		t.Errorf("show %s attempt table does not give the failed attempt's exit code:\n%s", flaky, table)
	}

	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(shown.RunID))
	var detail struct {
		Jobs []struct {
			ID       string `json:"id"`
			Attempts []struct {
				ID     string   `json:"id"`
				Number int      `json:"attempt_number"`
				Hosts  []string `json:"hosts"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &detail) != nil {
		t.Fatalf("/api/run: status %d: %s", response.Status, response.Body)
	}
	for _, job := range detail.Jobs {
		if job.ID != flaky {
			continue
		}
		// The Web API lists attempts newest first.
		if len(job.Attempts) != 2 || job.Attempts[0].ID != attemptIDs[1] || job.Attempts[0].Number != 2 || job.Attempts[1].Number != 1 {
			t.Errorf("/api/run attempts of flaky = %+v, want %v newest first", job.Attempts, attemptIDs)
		}
		for _, attempt := range job.Attempts {
			if len(attempt.Hosts) != 1 || attempt.Hosts[0] != host {
				t.Errorf("/api/run attempt %s hosts = %v, want [%s]", attempt.ID, attempt.Hosts, host)
			}
		}
	}

	jobs := e.MustRotari("jobs", "--basedir", e.Base, project, "--format", "%n %h", "--since", "1h").Stdout
	if !strings.Contains(strings.Join(strings.Fields(jobs), " "), "broken "+host) {
		t.Errorf("jobs %%h does not name %s for broken:\n%s", host, jobs)
	}
	report := e.MustRotari("show", "-p", project, "--no-pager").Stdout
	if !strings.Contains(report, "hosts: "+host+" ×1") {
		t.Errorf("failure groups do not count broken's host:\n%s", report)
	}
}
