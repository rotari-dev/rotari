package interfaces

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestShowReportsElapsedAndQuietTime runs one job that writes output and then
// sleeps, and one that never writes output. While they run, the run table,
// show -j, and jobs --wide report how long each has run and how long ago it
// last wrote output, or that it wrote none.
func TestShowReportsElapsedAndQuietTime(t *testing.T) {
	covers(t, "CLI-23")
	e := support.NewEnv(t)
	project := "elapsed"
	quiet := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "quiet", "--", "sh", "-c", "echo started; sleep 300"))
	silent := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "silent", "--", "sleep", "300"))
	e.MustRotari("run", "-p", project, "--async", "--quiet")
	t.Cleanup(func() { e.Rotari("cancel", "-p", project, "--wait") })

	quietRow := regexp.MustCompile(`(?m)^` + quiet + `\s.*\s\d+s, quiet \d+s\s`)
	silentRow := regexp.MustCompile(`(?m)^` + silent + `\s.*\s\d+s, no output\s`)
	deadline := time.Now().Add(15 * time.Second)
	var table string
	for {
		table = e.MustRotari("show", "-p", project, "--no-pager").Stdout
		if quietRow.MatchString(table) && silentRow.MatchString(table) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("show does not report elapsed and quiet time of the running jobs:\n%s", table)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !strings.Contains(table, "ELAPSED") {
		t.Fatalf("show table has no ELAPSED column:\n%s", table)
	}
	job := e.MustRotari("show", "-p", project, "-j", quiet, "--no-pager").Stdout
	if !regexp.MustCompile(`(?m)^Elapsed: \d+s, quiet \d+s$`).MatchString(job) {
		t.Fatalf("show -j does not report elapsed and quiet time:\n%s", job)
	}

	jobs := e.MustRotari("jobs", project, "--wide").Stdout
	for _, row := range []*regexp.Regexp{
		regexp.MustCompile(`(?m)\squiet\s.*\s\d+s, quiet \d+s$`),
		regexp.MustCompile(`(?m)\ssilent\s.*\s\d+s, no output$`),
	} {
		if !row.MatchString(jobs) {
			t.Fatalf("jobs does not report elapsed and quiet time of the running jobs (want %s):\n%s", row, jobs)
		}
	}
	var listed []struct {
		JobName      string   `json:"job_name"`
		QuietSeconds *float64 `json:"quiet_seconds"`
	}
	output := e.MustRotari("jobs", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &listed); err != nil {
		t.Fatalf("jobs --json: %v\n%s", err, output)
	}
	quietSeconds := map[string]*float64{}
	for _, row := range listed {
		quietSeconds[row.JobName] = row.QuietSeconds
	}
	if seconds, ok := quietSeconds["quiet"]; !ok || seconds == nil || *seconds < 0 {
		t.Fatalf("jobs --json gives the quiet job no quiet_seconds:\n%s", output)
	}
	if seconds, ok := quietSeconds["silent"]; !ok || seconds != nil {
		t.Fatalf("jobs --json gives the silent job quiet_seconds:\n%s", output)
	}
}

// TestElapsedRunsFromTheRecordedStart gives a job an attempt that waited an
// hour between submission and its wrapper's start, as a task held back by
// its array's concurrency limit in the scheduler does, and ran five minutes.
// The run table, show -j, jobs --wide, jobs --json, and the Web API give
// five minutes, for the run that executed it and for a retry that carried
// it. The time jobs --format %t gives is the submission, and is named so.
func TestElapsedRunsFromTheRecordedStart(t *testing.T) {
	covers(t, "CLI-23")
	e := support.NewEnv(t)
	const project = "waited"
	waited := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "waited", "--", "true"))
	e.MustRotari("add", "-p", project, "--job-name", "fails", "--", "sh", "-c", "exit 3")
	e.RotariRun("run", "-p", project, "--quiet")
	var first struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--json").Stdout), &first); err != nil || first.RunID == "" {
		t.Fatalf("show --json: %v", err)
	}
	attempts, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", first.RunID, waited, "attempts", "*"))
	if err != nil || len(attempts) != 1 {
		t.Fatalf("attempts of %s: %v, %v", waited, attempts, err)
	}
	stamp := func(at time.Time) string { return at.UTC().Format(time.RFC3339) }
	finished := time.Now().Add(-time.Hour).Truncate(time.Second)
	started, submitted := finished.Add(-5*time.Minute), finished.Add(-65*time.Minute)
	for name, content := range map[string]string{
		"submitted_at": stamp(submitted) + "\n",
		"finished_at":  stamp(finished) + "\n",
		"status.json":  `{"phase":"finished","exit_code":0,"hosts":["n1"],"started_at":"` + stamp(started) + `","finished_at":"` + stamp(finished) + `"}` + "\n",
	} {
		if err := os.WriteFile(filepath.Join(attempts[0], name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e.RotariRun("retry", "-p", project, "--quiet")
	var second struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--json").Stdout), &second); err != nil || second.RunID == first.RunID {
		t.Fatalf("show --json after retry: %v, run %q", err, second.RunID)
	}

	row := regexp.MustCompile(`(?m)^` + waited + `\s.*\s5m 00s\s`)
	web := e.StartWeb()
	for _, runID := range []string{first.RunID, second.RunID} {
		if table := e.MustRotari("show", "-p", project, "--run-id", runID, "--no-pager").Stdout; !row.MatchString(table) {
			t.Errorf("show of run %s does not give the job 5m 00s:\n%s", runID, table)
		}
		response := e.HTTPGet(web + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(runID))
		var detail struct {
			Jobs []struct {
				ID       string `json:"id"`
				Elapsed  string `json:"elapsed"`
				Attempts []struct {
					Elapsed string `json:"elapsed"`
				} `json:"attempts"`
			} `json:"jobs"`
		}
		if response.Status != 200 || json.Unmarshal([]byte(response.Body), &detail) != nil {
			t.Fatalf("/api/run: status %d: %s", response.Status, response.Body)
		}
		for _, job := range detail.Jobs {
			if job.ID == waited && job.Elapsed != "5m 00s" {
				t.Errorf("/api/run of run %s gives the job elapsed %q, want 5m 00s", runID, job.Elapsed)
			}
			if job.ID == waited && runID == first.RunID && (len(job.Attempts) != 1 || job.Attempts[0].Elapsed != "5m 00s") {
				t.Errorf("/api/run gives the attempt %+v, want elapsed 5m 00s", job.Attempts)
			}
		}
	}
	if job := e.MustRotari("show", "-p", project, "--run-id", first.RunID, "-j", waited, "--no-pager").Stdout; !strings.Contains(job, "Elapsed: 5m 00s\n") {
		t.Errorf("show -j does not give 5m 00s:\n%s", job)
	}
	if jobs := e.MustRotari("jobs", project, "--wide", "--since", "7d").Stdout; !regexp.MustCompile(`(?m)\swaited\s.*\s5m 00s$`).MatchString(jobs) {
		t.Errorf("jobs --wide does not give the job 5m 00s:\n%s", jobs)
	}
	if jobs := e.MustRotari("jobs", project, "--format", "%n %t", "--since", "7d").Stdout; !regexp.MustCompile(`(?m)^JOB_NAME\s+SUBMITTED\s*$`).MatchString(jobs) {
		t.Errorf("jobs --format %%t does not name its time SUBMITTED:\n%s", jobs)
	}
	var listed []struct {
		JobName        string   `json:"job_name"`
		SubmittedAt    string   `json:"submitted_at"`
		ElapsedSeconds *float64 `json:"elapsed_seconds"`
	}
	output := e.MustRotari("jobs", project, "--json", "--since", "7d").Stdout
	if err := json.Unmarshal([]byte(output), &listed); err != nil {
		t.Fatalf("jobs --json: %v\n%s", err, output)
	}
	for _, job := range listed {
		if job.JobName == "waited" && (job.ElapsedSeconds == nil || *job.ElapsedSeconds != 300) {
			t.Errorf("jobs --json does not give the job elapsed_seconds 300:\n%s", output)
		}
		if job.JobName == "waited" && job.SubmittedAt != stamp(submitted) {
			t.Errorf("jobs --json gives submitted_at %q, want %q", job.SubmittedAt, stamp(submitted))
		}
	}
}
