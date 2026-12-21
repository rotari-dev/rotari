package coordination

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestCLIAndWebAgreeOnJobResults(t *testing.T) {
	covers(t, "DUR-5", "DUR-8")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	var shown struct {
		Lifecycle string `json:"lifecycle"`
		Client    struct {
			Mode  string `json:"mode"`
			State string `json:"state"`
		} `json:"client_status"`
		Summary struct {
			Results []struct {
				ID        string `json:"id"`
				AttemptID string `json:"attempt_id"`
				ExitCode  int    `json:"exit_code"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", run.Project, "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	if shown.Lifecycle != "failed" || shown.Client.Mode != "sync" || shown.Client.State != "completed" {
		t.Fatalf("show --json lifecycle/client = %q/%+v, want failed/sync completed", shown.Lifecycle, shown.Client)
	}
	jobRows := parseJobsTable(t, e.MustRotari("jobs", "--basedir", e.Base, run.Project, "--format", "%a %s %f").Stdout)
	webBody := e.HTTPGet(webRunURL(e.StartWeb(), run.Project, run.RunID)).Body
	var webRun struct {
		Lifecycle    string `json:"lifecycle"`
		ClientStatus struct {
			Mode  string `json:"mode"`
			State string `json:"state"`
		} `json:"client_status"`
	}
	if err := json.Unmarshal([]byte(webBody), &webRun); err != nil {
		t.Fatal(err)
	}
	if webRun.Lifecycle != shown.Lifecycle || webRun.ClientStatus.Mode != shown.Client.Mode || webRun.ClientStatus.State != shown.Client.State {
		t.Fatalf("CLI/Web run lifecycle/client differ: cli=%q/%+v web=%q/%+v", shown.Lifecycle, shown.Client, webRun.Lifecycle, webRun.ClientStatus)
	}
	webJobs := loadWebJobs(t, webBody, run.Project, run.RunID)
	if len(shown.Summary.Results) != 2 {
		t.Fatalf("show --json lists %d results, want 2", len(shown.Summary.Results))
	}
	for _, result := range shown.Summary.Results {
		wantState := "failed"
		if result.ExitCode == 0 {
			wantState = "success"
		}
		web, ok := webJobs[result.ID]
		if !ok || web.AttemptID != result.AttemptID || web.Result == nil || web.Result.ExitCode != result.ExitCode {
			t.Errorf("job %s differs between CLI and Web: cli=%+v web=%+v", result.ID, result, web)
		}
		if web.ExecutionStatus != wantState {
			t.Errorf("Web job %s execution status = %q, want %q", result.ID, web.ExecutionStatus, wantState)
		}
		var selected struct {
			RunID string `json:"run_id"`
			JobID string `json:"job_id"`
			Jobs  []struct {
				Finished bool   `json:"finished"`
				Status   string `json:"status"`
				Result   *struct {
					ID       string `json:"id"`
					ExitCode int    `json:"exit_code"`
				} `json:"result"`
			} `json:"jobs"`
		}
		if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", run.Project, "--run-id", run.RunID, "--job-id", result.ID, "--json").Stdout), &selected); err != nil {
			t.Fatal(err)
		}
		if selected.RunID != run.RunID || selected.JobID != result.ID || len(selected.Jobs) != 1 || !selected.Jobs[0].Finished || selected.Jobs[0].Result == nil || selected.Jobs[0].Result.ID != result.ID || selected.Jobs[0].Result.ExitCode != result.ExitCode {
			t.Errorf("job JSON view differs from run summary: %+v", selected)
		}
		if selected.Jobs[0].Status != wantState {
			t.Errorf("show JSON job status = %q, want %q", selected.Jobs[0].Status, wantState)
		}
		if jobRows[result.AttemptID]["STATE"] != wantState {
			t.Errorf("job %s state = %q, want %q", result.ID, jobRows[result.AttemptID]["STATE"], wantState)
		}
	}
}

func TestUnknownSchedulerOutcomeIsNotReportedAsFailure(t *testing.T) {
	covers(t, "DUR-12")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	summaryPath := filepath.Join(e.Base, "projects", run.Project, "runs", run.RunID, "summary.json")
	data, err := os.ReadFile(summaryPath)
	if err != nil {
		t.Fatal(err)
	}
	var summary model.RunSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
	found := false
	for index := range summary.Results {
		if summary.Results[index].ID == run.BadJob {
			summary.Results[index].OutcomeUnknown = true
			found = true
			// A lost job leaves no proof of its outcome: no exit-code file,
			// and a wrapper that never reported finishing.
			attemptDir := filepath.Join(e.Base, "projects", run.Project, "runs", run.RunID, run.BadJob, "attempts", summary.Results[index].AttemptID)
			removeFile(t, filepath.Join(attemptDir, "status"))
			writeFile(t, filepath.Join(attemptDir, "status.json"), `{"phase":"running"}`)
		}
	}
	if !found {
		t.Fatalf("summary has no result for job %s", run.BadJob)
	}
	data, err = json.Marshal(summary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(summaryPath, data, 0o600); err != nil {
		t.Fatal(err)
	}

	var shown struct {
		Summary struct {
			Results []model.JobResult `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", run.Project, "--run-id", run.RunID, "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	found = false
	for _, result := range shown.Summary.Results {
		if result.ID == run.BadJob {
			found = true
			if !result.OutcomeUnknown {
				t.Error("show --json lost outcome_unknown")
			}
		}
	}
	if !found {
		t.Fatal("show --json omitted the unknown result")
	}
	var selected struct {
		Jobs []struct {
			Status string `json:"status"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", run.Project, "--run-id", run.RunID, "--job-id", run.BadJob, "--json").Stdout), &selected); err != nil {
		t.Fatal(err)
	}
	if len(selected.Jobs) != 1 || selected.Jobs[0].Status != "unknown" {
		t.Fatalf("show selected job = %+v, want unknown", selected.Jobs)
	}

	var jobs []struct {
		JobID string `json:"job_id"`
		State string `json:"state"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("jobs", run.Project, "--unknown", "--json").Stdout), &jobs); err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].JobID != run.BadJob || jobs[0].State != "unknown" {
		t.Fatalf("jobs --unknown = %+v, want only %s with state unknown", jobs, run.BadJob)
	}
	if got := e.MustRotari("jobs", run.Project, "--failed", "--json").Stdout; strings.Contains(got, run.BadJob) {
		t.Fatalf("jobs --failed selected an unknown outcome: %s", got)
	}
	webJobs := loadWebJobs(t, e.HTTPGet(webRunURL(e.StartWeb(), run.Project, run.RunID)).Body, run.Project, run.RunID)
	if webJobs[run.BadJob].ExecutionStatus != "unknown" {
		t.Errorf("Web job status = %q, want unknown", webJobs[run.BadJob].ExecutionStatus)
	}
	lineage := e.MustRotari("lineage", run.RunID).Stdout
	if !strings.Contains(lineage, "unknown 1") {
		t.Errorf("lineage summary omitted unknown count: %s", lineage)
	}
}

func webRunURL(base, project, runID string) string {
	return base + "/api/run?project_name=" + url.QueryEscape(project) + "&run_id=" + url.QueryEscape(runID)
}

type statusWebJob struct {
	ID              string           `json:"id"`
	AttemptID       string           `json:"attempt_id"`
	ExecutionStatus string           `json:"execution_status"`
	Result          *model.JobResult `json:"result"`
}

var jobsColumnGap = regexp.MustCompile(`\s{2,}`)

func loadWebJobs(t *testing.T, body, project, runID string) map[string]statusWebJob {
	t.Helper()
	var run struct {
		RunID string         `json:"run_id"`
		Jobs  []statusWebJob `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(body), &run); err != nil {
		t.Fatal(err)
	}
	if run.RunID != runID {
		t.Fatalf("Web API detail has run %q, want %q for project %q", run.RunID, runID, project)
	}
	jobs := map[string]statusWebJob{}
	for _, job := range run.Jobs {
		jobs[job.ID] = job
	}
	return jobs
}

func parseJobsTable(t *testing.T, output string) map[string]map[string]string {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) < 2 {
		t.Fatalf("job table has no rows: %q", output)
	}
	headers := jobsColumnGap.Split(strings.TrimSpace(lines[0]), -1)
	rows := map[string]map[string]string{}
	for _, line := range lines[1:] {
		fields := jobsColumnGap.Split(strings.TrimSpace(line), -1)
		if len(fields) != len(headers) {
			continue
		}
		row := map[string]string{}
		for i, header := range headers {
			row[header] = fields[i]
		}
		rows[fields[0]] = row
	}
	return rows
}

type fallbackCase struct {
	name     string
	command  []string
	edit     func(*testing.T, string)
	exitCode int
	blocked  bool
}

func TestCLIShowSelectedOlderAttemptIgnoresLatestSummary(t *testing.T) {
	covers(t, "DUR-5")
	e := support.NewEnv(t)
	project := "older-select"
	runID, _ := e.FinishedJobRun(project)
	runDir := filepath.Join(e.Base, "projects", project, "runs", runID)
	path := filepath.Join(runDir, "summary.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var summary model.RunSummary
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
	if len(summary.Results) != 1 {
		t.Fatalf("summary has %d rows, want 1", len(summary.Results))
	}
	jobID := summary.Results[0].ID
	olderAttempt := state.MakeAttemptID(runID, jobID, 0)
	latestAttempt := state.MakeAttemptID(runID, jobID, 1)
	olderDir := filepath.Join(runDir, jobID, "attempts", olderAttempt)
	newerDir := filepath.Join(runDir, jobID, "attempts", latestAttempt)
	if err := os.MkdirAll(olderDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(newerDir, 0o755); err != nil {
		t.Fatal(err)
	}
	olderTimestamp := "2026-09-24T01:02:03Z"
	newerTimestamp := "2026-09-25T01:02:03Z"
	if err := os.WriteFile(filepath.Join(olderDir, "status.json"), []byte(`{"phase":"running","finished_at":"`+olderTimestamp+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(olderDir, "submitted_at"), []byte(olderTimestamp+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newerDir, "status"), []byte("0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(newerDir, "submitted_at"), []byte(newerTimestamp+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	summary.Results[0].AttemptID = latestAttempt
	summary.Results[0].Hosts = []string{"latest-host"}
	summary.Results[0].Diagnoses = []model.RuleDiagnosis{{Name: "latest-diagnosis"}}
	if err := state.WriteJSON(path, summary); err != nil {
		t.Fatal(err)
	}
	out := e.MustRotari("show", olderAttempt).Stdout
	if !strings.Contains(out, "Attempt ID: "+olderAttempt) {
		t.Fatalf("show %s omitted the selected attempt ID:\n%s", olderAttempt, out)
	}
	if !strings.Contains(out, "Submitted: ") || !strings.Contains(out, "Finished: ") {
		t.Fatalf("show %s omitted its own timestamp fields:\n%s", olderAttempt, out)
	}
	if strings.Contains(out, "latest-host") || strings.Contains(out, "latest-diagnosis") {
		t.Fatalf("show %s leaked latest summary metadata:\n%s", olderAttempt, out)
	}
	if !strings.Contains(e.MustRotari("show", "--run-id", runID, "--job-id", jobID, "--json").Stdout, "latest-host") {
		t.Fatalf("latest summary metadata was not visible in the current job view")
	}
	// A distinct exit code tells the older attempt's result from the latest's.
	if err := os.WriteFile(filepath.Join(olderDir, "status"), []byte("4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		args     []string
		attempt  string
		exitCode int
	}{
		{[]string{olderAttempt}, olderAttempt, 4},
		{[]string{"-j", olderAttempt}, olderAttempt, 4},
		{[]string{latestAttempt}, latestAttempt, 0},
	} {
		out := e.MustRotari(append(append([]string{"show"}, test.args...), "--json")...).Stdout
		var shown struct {
			ProjectName string `json:"project_name"`
			RunID       string `json:"run_id"`
			JobID       string `json:"job_id"`
			AttemptID   string `json:"attempt_id"`
			Jobs        []struct {
				Result *model.JobResult `json:"result"`
			} `json:"jobs"`
		}
		if err := json.Unmarshal([]byte(out), &shown); err != nil {
			t.Fatal(err)
		}
		if shown.ProjectName != project || shown.RunID != runID || shown.JobID != jobID || shown.AttemptID != test.attempt || len(shown.Jobs) != 1 {
			t.Fatalf("show %v --json = %s", test.args, out)
		}
		if shown.Jobs[0].Result == nil || shown.Jobs[0].Result.ExitCode != test.exitCode {
			t.Errorf("show %v --json resolved another attempt: %s", test.args, out)
		}
		if test.attempt == olderAttempt && strings.Contains(out, "latest-host") {
			t.Errorf("show %v --json leaked latest summary metadata: %s", test.args, out)
		}
	}
}

func TestStatusFallbackChainAgreesAcrossViews(t *testing.T) {
	covers(t, "DUR-5")
	e := support.NewEnv(t)
	project := "chain"
	cases := []fallbackCase{
		{name: "status", command: []string{"true"}, exitCode: 3, edit: func(t *testing.T, dir string) { writeFile(t, filepath.Join(dir, "status"), "3\n") }},
		{name: "wrapper", command: []string{"true"}, exitCode: 5, edit: func(t *testing.T, dir string) {
			removeFile(t, filepath.Join(dir, "status"))
			writeFile(t, filepath.Join(dir, "status.json"), `{"phase":"finished","exit_code":5,"finished_at":"2026-09-27T00:00:00Z"}`)
		}},
		{name: "scheduler", command: []string{"true"}, exitCode: 1, edit: func(t *testing.T, dir string) {
			removeFile(t, filepath.Join(dir, "status"))
			writeFile(t, filepath.Join(dir, "status.json"), `{"phase":"running"}`)
			writeFile(t, filepath.Join(dir, "scheduler_status.json"), `{"state":"failed","updated_at":"2026-09-27T00:00:00Z"}`)
		}},
		{name: "fail", command: []string{"false"}, exitCode: 1},
		{name: "blocked", command: []string{"true"}, exitCode: 1, blocked: true},
	}
	for _, c := range cases {
		args := []string{"add", "-p", project, "--job-name", c.name}
		if c.blocked {
			args = append(args, "--depends-on", "fail")
		}
		e.MustRotari(append(append(args, "--"), c.command...)...)
	}
	e.RotariRun("run", "-p", project, "--quiet")
	runID, ids := runJobIDs(t, e, project)
	for _, c := range cases {
		if c.edit == nil {
			continue
		}
		dirs, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", runID, ids[c.name], "attempts", "*"))
		if err != nil || len(dirs) != 1 {
			t.Fatalf("job %s attempts %q: %v", c.name, dirs, err)
		}
		c.edit(t, dirs[0])
	}
	if out := e.MustRotari("show", "-p", project, "--run-id", runID).Stdout; !strings.Contains(out, "Job status: success: 0, failed: 4, blocked: 1") {
		t.Errorf("show summary missing fallback counts:\n%s", out)
	}
	jobRows := parseJobsTable(t, e.MustRotari("jobs", "--basedir", e.Base, project, "--format", "%n %s").Stdout)
	base := e.StartWeb()
	webJobs := loadWebJobs(t, e.HTTPGet(webRunURL(base, project, runID)).Body, project, runID)
	for _, c := range cases {
		id := ids[c.name]
		web := webJobs[id]
		if web.Result == nil || web.Result.ExitCode != c.exitCode {
			t.Errorf("Web job %s result=%+v, want exit %d", c.name, web.Result, c.exitCode)
		}
		if c.blocked {
			report := e.HTTPGet(base + "/api/report?" + url.Values{"project_name": {project}, "run_id": {runID}, "job_id": {id}}.Encode())
			if report.Status != 200 || !strings.Contains(report.Body, "Status: blocked") {
				t.Errorf("blocked report: %d %s", report.Status, report.Body)
			}
		}
		shown := e.Rotari("show", "-p", project, "--run-id", runID, "--job-id", id)
		if shown.Code != 0 {
			t.Fatalf("show --job-id: %s", shown)
		}
		if c.blocked && !strings.Contains(shown.Stdout, "blocked") {
			t.Errorf("blocked result missing: %s", shown.Stdout)
		}
		if !c.blocked && !regexp.MustCompile(`Status:.*\b`+strconv.Itoa(c.exitCode)+`\b`).MatchString(shown.Stdout) {
			t.Errorf("exit code %d missing: %s", c.exitCode, shown.Stdout)
		}
		if c.blocked {
			if _, listed := jobRows[c.name]; listed {
				t.Errorf("jobs lists blocked job")
			}
		} else if jobRows[c.name]["STATE"] != "failed" {
			t.Errorf("jobs row=%v", jobRows[c.name])
		}
	}
}

func runJobIDs(t *testing.T, e *support.Env, project string) (string, map[string]string) {
	t.Helper()
	var shown struct {
		RunID    string `json:"run_id"`
		Commands struct {
			Commands []struct{ ID, Name string } `json:"commands"`
		} `json:"commands"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--json").Stdout), &shown); err != nil || shown.RunID == "" {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, command := range shown.Commands.Commands {
		ids[command.Name] = command.ID
	}
	return shown.RunID, ids
}

func removeFile(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

// TestReportNamesTheExecutorTheAttemptRanOn runs a job that names no
// executor and checks that its report names the executor its attempt ran
// on, as the run's job table does, instead of "default".
func TestReportNamesTheExecutorTheAttemptRanOn(t *testing.T) {
	covers(t, "DUR-5")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "exec", "--", "true")
	e.MustRotari("run", "-p", "exec", "--quiet")
	var shown struct {
		Summary struct {
			Results []struct {
				AttemptID string `json:"attempt_id"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "exec", "--json").Stdout), &shown); err != nil || len(shown.Summary.Results) != 1 {
		t.Fatalf("show --json: %v", err)
	}
	report := e.MustRotari("show", "-j", shown.Summary.Results[0].AttemptID, "--report").Stdout
	if !strings.Contains(report, "- Executor: local\n") {
		t.Fatalf("the report does not name the attempt's executor:\n%s", report)
	}
}

// TestRunResultsCarryJobNames runs a named job and an array and checks that
// the results wait --json and show --json report carry each job's name, so
// array tasks that share a command can be told apart.
func TestRunResultsCarryJobNames(t *testing.T) {
	covers(t, "DUR-5")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "names", "--job-name", "prep", "--", "true")
	e.MustRotari("add", "-p", "names", "--job-name", "train", "--array", "1-2", "--", "true")
	e.MustRotari("run", "-p", "names", "--async", "--quiet")
	var waited struct {
		Results []struct {
			Name string `json:"name"`
		} `json:"results"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("wait", "-p", "names", "--json").Stdout), &waited); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, result := range waited.Results {
		names = append(names, result.Name)
	}
	if strings.Join(names, ",") != "prep,train[1],train[2]" {
		t.Fatalf("wait --json result names = %v, want prep, train[1], train[2]", names)
	}
}

// TestNotStartedJobsAgreeAcrossViews checks that jobs waiting for a
// dependency are reported as pending by show, jobs, the Web API, and
// counted as pending by info, while the job they wait for is running.
func TestNotStartedJobsAgreeAcrossViews(t *testing.T) {
	covers(t, "DUR-5", "CLI-21")
	e := support.NewEnv(t)
	project := "not-started"
	waiting := map[string]string{}
	for _, name := range []string{"after-a", "after-b"} {
		waiting[name] = support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", name, "--depends-on", "hold1", "--", "true"))
	}
	run := e.StartRun(project, 1, true)

	jobRows := parseJobsTable(t, e.MustRotari("jobs", "--basedir", e.Base, project, "--since", "0", "--format", "%n %s %a").Stdout)
	shown := e.MustRotari("show", "-p", project).Stdout
	webJobs := loadWebJobs(t, e.HTTPGet(webRunURL(e.StartWeb(), project, run.RunID)).Body, project, run.RunID)
	for name, jobID := range waiting {
		if row := jobRows[name]; row["STATE"] != "pending" || row["ATTEMPT_ID"] != "-" {
			t.Errorf("jobs row for %s = %v, want pending without an attempt", name, row)
		}
		found := false
		for _, line := range strings.Split(shown, "\n") {
			if strings.HasPrefix(line, jobID+" ") {
				found = strings.Contains(line, " pending ")
			}
		}
		if !found {
			t.Errorf("show does not report %s as pending:\n%s", jobID, shown)
		}
		if got := webJobs[jobID].ExecutionStatus; got != "pending" {
			t.Errorf("Web execution status for %s = %q, want pending", jobID, got)
		}
	}
	if row := jobRows["hold1"]; row["STATE"] != "running (recorded)" {
		t.Errorf("jobs row for the running job = %v", row)
	}

	var info struct {
		ActiveRuns []struct {
			RunID string `json:"run_id"`
			Jobs  struct {
				Pending int `json:"pending"`
				Alive   int `json:"alive"`
			} `json:"jobs"`
		} `json:"active_runs"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("info", "-p", project, "--json").Stdout), &info); err != nil {
		t.Fatal(err)
	}
	if len(info.ActiveRuns) != 1 || info.ActiveRuns[0].RunID != run.RunID || info.ActiveRuns[0].Jobs.Pending != 2 || info.ActiveRuns[0].Jobs.Alive != 1 {
		t.Fatalf("info active runs = %+v, want run %s with two pending jobs and one alive", info.ActiveRuns, run.RunID)
	}
}

func TestDiagnosisBeforeRunFinishes(t *testing.T) {
	covers(t, "DUR-5")
	e := support.NewEnv(t)
	project := "early-diagnosis"
	failed := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--", "sh", "-c", "echo 'CUDA out of memory'; exit 3"))
	run := e.StartRun(project, 1, true)
	runDir := filepath.Join(e.Base, "projects", project, "runs", run.RunID)
	support.WaitUntil(t, 30*time.Second, func() (bool, string) {
		_, dir, err := state.LatestAttempt(runDir, failed)
		if err == nil {
			_, err = os.Stat(filepath.Join(dir, state.FinalResultFileName))
		}
		return err == nil, fmt.Sprintf("waiting for final result of %s: %v", failed, err)
	})
	base := e.StartWeb()
	jobs := loadWebJobs(t, e.HTTPGet(webRunURL(base, project, run.RunID)).Body, project, run.RunID)
	if got := jobs[run.Jobs[0]].ExecutionStatus; got != "running (recorded)" {
		t.Fatalf("other job = %q, want running (recorded)", got)
	}
	result := jobs[failed].Result
	if result == nil || result.ExitCode != 3 || result.DiagnosisStatus != "matched" || len(result.Diagnoses) == 0 || result.Diagnoses[0].Evidence != "CUDA out of memory" {
		t.Errorf("Web result before run completion = %+v, want saved CUDA diagnosis", result)
	}
	if shown := e.MustRotari("show", "-p", project, "-r", run.RunID, "-j", failed, "--no-logs").Stdout; !strings.Contains(shown, "CUDA/GPU memory exhausted") {
		t.Errorf("show before run completion lacks the saved diagnosis:\n%s", shown)
	}
	var shown struct {
		Jobs []struct {
			Result model.JobResult `json:"result"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "-r", run.RunID, "-j", failed, "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	if len(shown.Jobs) != 1 || shown.Jobs[0].Result.DiagnosisStatus != "matched" {
		t.Errorf("show --json before run completion = %+v, want saved diagnosis", shown)
	}
	// The run's diagnosis counts and failure groups (lineage, which MCP
	// lineage runs, and the Web's lineage summary) read the same saved
	// diagnosis.
	type diagnosisView struct {
		Diagnoses []struct {
			Name  string `json:"name"`
			Count int    `json:"count"`
		} `json:"diagnoses"`
		Failures []struct {
			Cause string `json:"cause"`
			Count int    `json:"count"`
		} `json:"failures"`
	}
	var lineage diagnosisView
	if err := json.Unmarshal([]byte(e.MustRotari("lineage", "-p", project, "--json", run.RunID).Stdout), &lineage); err != nil {
		t.Fatal(err)
	}
	var web struct {
		LineageSummary diagnosisView `json:"lineage_summary"`
	}
	if err := json.Unmarshal([]byte(e.HTTPGet(webRunURL(base, project, run.RunID)).Body), &web); err != nil {
		t.Fatal(err)
	}
	for view, got := range map[string]diagnosisView{"lineage": lineage, "Web": web.LineageSummary} {
		if len(got.Diagnoses) != 1 || got.Diagnoses[0].Name != "CUDA/GPU memory exhausted" || got.Diagnoses[0].Count != 1 ||
			len(got.Failures) != 1 || got.Failures[0].Cause != "CUDA/GPU memory exhausted" || got.Failures[0].Count != 1 {
			t.Errorf("%s before run completion = %+v, want one CUDA diagnosis counted and grouped", view, got)
		}
	}
}

// TestBlockedJobsAgreeAcrossViewsWhileTheRunIsActive checks that show and
// the Web API report a job blocked by a failed dependency as blocked
// while another job keeps its run active, before the run has a summary.
func TestBlockedJobsAgreeAcrossViewsWhileTheRunIsActive(t *testing.T) {
	covers(t, "DUR-5")
	e := support.NewEnv(t)
	project := "blocked-active"
	e.MustRotari("add", "-p", project, "--job-name", "fails", "--", "false")
	blocked := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "next", "--depends-on", "fails", "--", "true"))
	run := e.StartRun(project, 1, true)
	support.WaitUntil(t, 30*time.Second, func() (bool, string) {
		_, err := os.Stat(filepath.Join(e.Base, "projects", project, "runs", run.RunID, blocked, "final_result.json"))
		return err == nil, fmt.Sprintf("the run has not blocked %s: %v", blocked, err)
	})

	var shown struct {
		Jobs []struct {
			Job struct {
				ID string `json:"id"`
			} `json:"job"`
			Status   string `json:"status"`
			Finished bool   `json:"finished"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--run-id", run.RunID, "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, job := range shown.Jobs {
		if job.Job.ID == blocked {
			found = true
			if job.Status != "blocked" || !job.Finished {
				t.Errorf("show --json = %+v, want a finished blocked job", job)
			}
		}
	}
	if !found {
		t.Errorf("show --json lacks %s: %+v", blocked, shown)
	}
	table := ""
	for _, line := range strings.Split(e.MustRotari("show", "-p", project).Stdout, "\n") {
		if strings.HasPrefix(line, blocked+" ") {
			table = line
		}
	}
	if !strings.Contains(table, " blocked ") {
		t.Errorf("show row = %q, want blocked", table)
	}
	if one := e.MustRotari("show", "-p", project, "-r", run.RunID, "-j", blocked).Stdout; !strings.Contains(one, "Execution state: blocked") {
		t.Errorf("show -j does not report the job as blocked:\n%s", one)
	}
	webJobs := loadWebJobs(t, e.HTTPGet(webRunURL(e.StartWeb(), project, run.RunID)).Body, project, run.RunID)
	if got := webJobs[blocked].ExecutionStatus; got != "blocked" {
		t.Errorf("Web execution status = %q, want blocked", got)
	}
}

// TestReportLabelsJobsAsShowDoes checks that show --report labels each job
// with the label show prints for it, including cancelled and blocked jobs.
func TestReportLabelsJobsAsShowDoes(t *testing.T) {
	covers(t, "DUR-5")
	e := support.NewEnv(t)
	project := "report-labels"
	ids := map[string]string{
		"fails":   support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "fails", "--", "sh", "-c", "exit 3")),
		"blocked": support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "blocked", "--depends-on", "fails", "--", "true")),
		"ok":      support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "ok", "--", "true")),
	}
	run := e.StartRun(project, 1, true)
	ids["hold1"] = run.Jobs[0]
	e.MustRotari("cancel", "-p", project, "-j", ids["hold1"], "--yes")
	e.Rotari("wait", "-p", project, "--timeout", "30s", "--quiet")

	shown := e.MustRotari("show", "-p", project, "-r", run.RunID).Stdout
	report := e.MustRotari("show", "-p", project, "-r", run.RunID, "--report").Stdout
	for name, want := range map[string]string{"fails": "failed", "blocked": "blocked", "ok": "success", "hold1": "cancelled"} {
		id := ids[name]
		if !strings.Contains(report, "- Job ID: `"+id+"`\n- Status: "+want+"\n") {
			t.Errorf("report does not label %s (%s) as %s:\n%s", name, id, want, report)
		}
		row := ""
		for _, line := range strings.Split(shown, "\n") {
			if strings.HasPrefix(line, id+" ") {
				row = line
			}
		}
		if !strings.Contains(row, " "+want+" ") {
			t.Errorf("show row for %s = %q, want label %s", name, row, want)
		}
	}
}

// TestAcceptedJobLabelAgreesAcrossViews marks a failed job as success, so
// retry carries it as accepted while it runs a newly added job, and expects
// show, jobs, the Web API, and the report to label it alike.
func TestAcceptedJobLabelAgreesAcrossViews(t *testing.T) {
	covers(t, "DUR-5")
	e := support.NewEnv(t)
	project := "accepted-label"
	bad := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "bad", "--", "false"))
	e.MustRotari("add", "-p", project, "--job-name", "good", "--", "true")
	e.RotariRun("run", "-p", project, "--quiet")
	e.MustRotari("copy", "-p", project, "--quiet")
	e.MustRotari("change", "-p", project, "-j", bad, "--status", "success", "--quiet")
	e.MustRotari("add", "-p", project, "--job-name", "added", "--", "true")
	e.MustRotari("retry", "-p", project, "--quiet")
	var shownRun struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--json").Stdout), &shownRun); err != nil {
		t.Fatal(err)
	}
	const want = "success (accepted) (carried)"

	labels := map[string]string{}
	for _, line := range strings.Split(e.MustRotari("show", "-p", project, "-r", shownRun.RunID).Stdout, "\n") {
		if strings.HasPrefix(line, bad+" ") && strings.Contains(line, want) {
			labels["show"] = want
		}
	}
	var jobs []struct {
		RunID string `json:"run_id"`
		JobID string `json:"job_id"`
		State string `json:"state"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("jobs", "--basedir", e.Base, project, "--json").Stdout), &jobs); err != nil {
		t.Fatal(err)
	}
	for _, job := range jobs {
		if job.RunID == shownRun.RunID && job.JobID == bad {
			labels["jobs"] = job.State
		}
	}
	labels["web"] = loadWebJobs(t, e.HTTPGet(webRunURL(e.StartWeb(), project, shownRun.RunID)).Body, project, shownRun.RunID)[bad].ExecutionStatus
	if strings.Contains(e.MustRotari("show", "-p", project, "-r", shownRun.RunID, "--report").Stdout, "- Job ID: `"+bad+"`\n- Status: "+want+"\n") {
		labels["report"] = want
	}
	for _, view := range []string{"show", "jobs", "web", "report"} {
		if labels[view] != want {
			t.Errorf("%s labels the accepted job %q, want %q", view, labels[view], want)
		}
	}
}

// TestAttemptAwaitingItsRetryReadsAsRunning checks that a failed attempt
// the run has not yet taken as the job's final result, here one whose job
// waits out its retry delay, reads as running in every view, as the run
// itself treats the job, and as its result once the run records it.
func TestAttemptAwaitingItsRetryReadsAsRunning(t *testing.T) {
	covers(t, "DUR-5")
	e := support.NewEnv(t)
	project := "awaiting-retry"
	job := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "flaky",
		"--retry", "1", "--retry-delay", "20s", "--", "sh", "-c", "exit 3"))
	e.MustRotari("run", "-p", project, "--async", "--quiet")
	runID := e.LastRunID(project)
	attemptsDir := filepath.Join(e.Base, "projects", project, "runs", runID, job, "attempts")
	support.WaitUntil(t, 30*time.Second, func() (bool, string) {
		done, err := filepath.Glob(filepath.Join(attemptsDir, "*", "finished_at"))
		if err != nil {
			return false, err.Error()
		}
		return len(done) == 1, fmt.Sprintf("finished attempts = %d, want the first failed attempt", len(done))
	})

	views := func() (string, bool, string, string, string) {
		var shown struct {
			Jobs []struct {
				Job struct {
					ID string `json:"id"`
				} `json:"job"`
				Status   string `json:"status"`
				Finished bool   `json:"finished"`
			} `json:"jobs"`
		}
		if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--run-id", runID, "--json").Stdout), &shown); err != nil {
			t.Fatal(err)
		}
		status, finished := "", false
		for _, got := range shown.Jobs {
			if got.Job.ID == job {
				status, finished = got.Status, got.Finished
			}
		}
		row := ""
		for _, line := range strings.Split(e.MustRotari("show", "-p", project, "-r", runID).Stdout, "\n") {
			if strings.HasPrefix(line, job+" ") {
				row = line
			}
		}
		one := e.MustRotari("show", "-p", project, "-r", runID, "-j", job).Stdout
		web := loadWebJobs(t, e.HTTPGet(webRunURL(e.StartWeb(), project, runID)).Body, project, runID)[job].ExecutionStatus
		return status, finished, row, one, web
	}
	status, finished, row, one, web := views()
	if status != "running" || finished {
		t.Errorf("show --json = %q finished %t, want an unfinished running job", status, finished)
	}
	if !strings.Contains(row, " running ") {
		t.Errorf("show row = %q, want running", row)
	}
	if !strings.Contains(one, "Execution state: running") {
		t.Errorf("show -j does not report the job as running:\n%s", one)
	}
	if web != "running" {
		t.Errorf("Web execution status = %q, want running", web)
	}
	if listed := e.MustRotari("jobs", "--running", "-p", project).Stdout; !strings.Contains(listed, job) {
		t.Errorf("jobs --running does not list %s:\n%s", job, listed)
	}
	if got := e.Rotari("resubmit", "-p", project, job); got.Code == 0 {
		t.Errorf("resubmit without --cancel = %s, want it refused for a job that has not finished, as show reports", got)
	}

	// The run ends the retry delay and takes the cancel within a second.
	e.MustRotari("cancel", "-p", project, job, "--wait")
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		_, err := os.Stat(filepath.Join(e.Base, "projects", project, "runs", runID, "summary.json"))
		return err == nil, fmt.Sprintf("run summary not written: %v", err)
	})
	if status, finished, _, _, web := views(); status != "cancelled" || !finished || web != "cancelled" {
		t.Errorf("after cancel: show --json %q finished %t, Web %q; want a finished cancelled job", status, finished, web)
	}
}
