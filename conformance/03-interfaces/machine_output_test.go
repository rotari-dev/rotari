package interfaces

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
	"github.com/rotari-dev/rotari/internal/runregistry"
)

func TestMachineConcurrentRunStatus(t *testing.T) {
	covers(t, "CLI-34")
	e := support.NewEnv(t)
	type runState struct {
		Version   int    `json:"schema_version"`
		RunID     string `json:"run_id"`
		State     string `json:"state"`
		StartedAt string `json:"started_at"`
	}
	var accepted []runState
	for _, name := range []string{"older", "newer"} {
		gate := filepath.Join(e.Root, name)
		e.MustRotari("add", "-p", "shared", "--job-name", name, "--", "sh", "-c",
			`while [ ! -f "$1" ]; do sleep 0.05; done`, "sh", gate)
		result := e.MustRotari("run", "-p", "shared", "--async", "--json")
		var run runState
		if err := json.Unmarshal([]byte(result.Stdout), &run); err != nil || run.RunID == "" {
			t.Fatalf("async receipt: %s, %v", result, err)
		}
		t.Cleanup(func() { _ = e.Rotari("cancel", run.RunID, "--yes", "--wait") })
		if _, err := time.Parse(time.RFC3339Nano, run.StartedAt); err != nil || run.Version != 1 || run.State != "running" {
			t.Fatalf("accepted run lost its start/lifecycle: %+v, %v", run, err)
		}
		accepted = append(accepted, run)
	}
	for _, command := range []string{"show", "status"} {
		result := e.MustRotari(command, "-p", "shared", "--json")
		var project struct {
			Version int        `json:"schema_version"`
			Runs    []runState `json:"runs"`
		}
		if err := json.Unmarshal([]byte(result.Stdout), &project); err != nil || project.Version != 1 || len(project.Runs) != 2 {
			t.Fatalf("project %s is not a versioned collection: %s, %v", command, result, err)
		}
		for _, want := range accepted {
			found := false
			for _, run := range project.Runs {
				if run.RunID != want.RunID {
					continue
				}
				found = true
				if run.Version != 1 || run.State != "running" || command == "status" && run.StartedAt != want.StartedAt {
					t.Errorf("%s lost per-run facts: %+v, want %+v", command, run, want)
				}
			}
			if !found {
				t.Errorf("%s omitted run %s: %s", command, want.RunID, result)
			}
		}
	}
	for i, name := range []string{"older", "newer"} {
		if err := os.WriteFile(filepath.Join(e.Root, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		result := e.MustRotari("wait", accepted[i].RunID, "--json")
		var finished runState
		if err := json.Unmarshal([]byte(result.Stdout), &finished); err != nil || finished.Version != 1 ||
			finished.RunID != accepted[i].RunID || finished.State != "succeeded" || finished.StartedAt != accepted[i].StartedAt {
			t.Fatalf("completed run changed its identity or start: %s, %v", result, err)
		}
	}
}

func TestRunConcurrencyAndWaitReasons(t *testing.T) {
	covers(t, "CLI-44")
	e := support.NewEnv(t)
	bin := t.TempDir()
	for name, script := range map[string]string{
		"sbatch": "echo 12345", "squeue": `if [ ! -f "$GATE" ]; then echo 'PENDING|QOSMaxJobsPerUserLimit'; fi`,
		"sacct": "echo 'COMPLETED|0:0'", "scancel": "exit 0",
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	gate := filepath.Join(e.Root, "done")
	e.Setenv("GATE", gate)
	e.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "limits"
	e.MustRotari("add", "-p", project, "--job-name", "first", "--", "sh", "-c", `while [ ! -f "$GATE" ]; do sleep 0.05; done`)
	second := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--", "true"))
	after := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--depends-on", "first", "--", "true"))
	batch := support.AddedJobID(t, e.MustRotari("add", "-p", project, "-e", "slurm", "--", "true"))
	config := filepath.Join(e.Base, "projects", project, "config.toml")
	if err := os.WriteFile(config, []byte("[run]\nlocal-concurrency = 1\nslurm-concurrency = 4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("run", "-p", project, "--async", "--slurm-concurrency", "40", "--batch-concurrency", "40")
	id := e.LastRunID(project)
	t.Cleanup(func() {
		_ = os.WriteFile(gate, nil, 0o600)
		_ = e.Rotari("wait", id, "--timeout", "10s")
	})
	if err := os.Remove(config); err != nil {
		t.Fatal(err)
	}
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		out := e.Rotari("show", "-r", id).Stdout
		return strings.Contains(out, "Slurm queue: QOSMaxJobsPerUserLimit (recorded)") && strings.Contains(out, "running (recorded): 1"), out
	})
	type wait struct {
		Kind            string `json:"kind"`
		SchedulerReason string `json:"scheduler_reason"`
		ObservedAt      string `json:"observed_at"`
	}
	type job struct {
		ID     string `json:"job_id"`
		Wait   string `json:"wait_reason"`
		Detail *wait  `json:"wait"`
	}
	type run struct {
		Concurrency struct {
			Executors map[string]struct {
				Limit  int    `json:"limit"`
				Source string `json:"source"`
				Option string `json:"option"`
			} `json:"executors"`
		} `json:"concurrency"`
		Jobs     []job `json:"jobs"`
		Attempts []job `json:"attempts"`
		Waits    *struct {
			ByKind    map[string]int `json:"by_kind"`
			Executors map[string]struct {
				Occupied int `json:"occupied"`
				Limit    int `json:"limit"`
			} `json:"executors"`
		} `json:"waits"`
	}
	for _, command := range []string{"status", "show"} {
		text := e.MustRotari(command, "--run-id", id).Stdout
		queue := "Slurm queue: QOSMaxJobsPerUserLimit (recorded)"
		if command == "status" {
			// status groups one queue's jobs and lists the scheduler's reasons.
			queue = "1 Slurm queue (recorded): 1 QOSMaxJobsPerUserLimit"
		}
		for _, want := range []string{"local=1 (project config --local-concurrency)", "slurm=40 (CLI --slurm-concurrency)", "local concurrency limit (1/1)", "dependency: first", queue} {
			if !strings.Contains(text, want) {
				t.Errorf("%s missing %q: %s", command, want, text)
			}
		}
		var result struct {
			run
			Runs []run `json:"runs"`
		}
		out := e.MustRotari(command, "-r", id, "--json").Stdout
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatal(err)
		}
		if command == "status" {
			if len(result.Runs) != 1 {
				t.Fatalf("status: %s", out)
			}
			result.run = result.Runs[0]
		}
		limits := result.Concurrency.Executors
		if limits["local"].Source != "project" || limits["local"].Limit != 1 || limits["slurm"].Limit != 40 || limits["slurm"].Source != "cli" || limits["slurm"].Option != "slurm-concurrency" {
			t.Errorf("%s limits: %+v", command, limits)
		}
		waits, kinds := map[string]string{}, map[string]wait{}
		for _, j := range append(result.Jobs, result.Attempts...) {
			waits[j.ID] = j.Wait
			if j.Detail != nil {
				kinds[j.ID] = *j.Detail
			}
		}
		if waits[second] != "local concurrency limit (1/1)" || waits[after] != "dependency: first" || waits[batch] != "Slurm queue: QOSMaxJobsPerUserLimit (recorded)" {
			t.Errorf("%s waits: %+v", command, waits)
		}
		if kinds[second].Kind != "rotari_limit" || kinds[after].Kind != "dependency" || kinds[second].SchedulerReason != "" ||
			kinds[batch].Kind != "scheduler_account_limit" || kinds[batch].SchedulerReason != "QOSMaxJobsPerUserLimit" || kinds[batch].ObservedAt == "" {
			t.Errorf("%s wait kinds: %+v", command, kinds)
		}
		if command == "status" {
			summary := result.Waits
			if summary == nil || summary.ByKind["rotari_limit"] != 1 || summary.ByKind["dependency"] != 1 || summary.ByKind["scheduler_account_limit"] != 1 ||
				summary.Executors["local"].Occupied != 1 || summary.Executors["local"].Limit != 1 ||
				summary.Executors["slurm"].Occupied != 1 || summary.Executors["slurm"].Limit != 40 {
				t.Errorf("status waits summary: %s", out)
			}
		}
	}
	if out := e.MustRotari("show", "-r", id, "-j", batch, "--no-logs").Stdout; !strings.Contains(out, "Wait reason: Slurm queue: QOSMaxJobsPerUserLimit (recorded), observed ") {
		t.Errorf("selected Slurm job lacks its reason and observation time: %s", out)
	}
	// The Web API reads the same waits.
	web := e.StartWeb()
	response := e.HTTPGet(web + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(id))
	var detail struct {
		Waits *struct {
			ByKind    map[string]int `json:"by_kind"`
			Executors map[string]struct {
				Occupied int `json:"occupied"`
				Limit    int `json:"limit"`
			} `json:"executors"`
		} `json:"waits"`
		Jobs []struct {
			ID     string `json:"id"`
			Reason string `json:"wait_reason"`
			Wait   *wait  `json:"wait"`
		} `json:"jobs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &detail) != nil {
		t.Fatalf("/api/run: status %d: %s", response.Status, response.Body)
	}
	webWaits := map[string]string{}
	for _, j := range detail.Jobs {
		if j.Wait != nil {
			webWaits[j.ID] = j.Reason + " " + j.Wait.Kind + " " + j.Wait.SchedulerReason
		}
	}
	if webWaits[second] != "local concurrency limit (1/1) rotari_limit " || webWaits[after] != "dependency: first dependency " ||
		webWaits[batch] != "Slurm queue: QOSMaxJobsPerUserLimit (recorded) scheduler_account_limit QOSMaxJobsPerUserLimit" {
		t.Errorf("/api/run waits: %+v", webWaits)
	}
	if detail.Waits == nil || detail.Waits.ByKind["scheduler_account_limit"] != 1 || detail.Waits.Executors["slurm"].Limit != 40 || detail.Waits.Executors["slurm"].Occupied != 1 {
		t.Errorf("/api/run waits summary: %s", response.Body)
	}
	for _, args := range [][]string{{"-j", after, "--no-logs"}, {"-j", after, "--json"}} {
		if out := e.MustRotari(append([]string{"show", "-r", id}, args...)...).Stdout; !strings.Contains(out, "dependency: first") {
			t.Errorf("missing dependency in selected view: %s", out)
		}
	}
	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("wait", id, "--timeout", "20s")
	if out := e.MustRotari("status", "-r", id, "--json").Stdout; strings.Contains(out, "wait_reason") || strings.Contains(out, `"waits"`) || !strings.Contains(out, `"source":"project"`) {
		t.Errorf("finished run lost limits or retained waits: %s", out)
	}

	user := filepath.Join(e.Root, "config", "rotari")
	if err := os.MkdirAll(user, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(user, "config.toml"), []byte("[run]\nslurm-concurrency = 4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("add", "-p", project, "-e", "slurm", "--array", "1-2", "--array-concurrency", "1", "--", "true")
	e.MustRotari("run", "-p", project, "--batch-concurrency", "40", "--quiet")
	out := e.MustRotari("status", "-r", e.LastRunID(project)).Stdout
	if !strings.Contains(out, "slurm=4 (user config --slurm-concurrency)") || !strings.Contains(out, "=1 (job --array-concurrency)") || strings.Contains(out, id) {
		t.Errorf("expected executor-specific override and independent array limit on only the new run: %s", out)
	}
}

func TestMachineSubmissionAndStatus(t *testing.T) {
	covers(t, "CLI-34")
	e := support.NewEnv(t)
	added := e.MustRotari("add", "-p", "pilot", "--json", "--job-name", "probe", "--", "sh", "-c", "exit 3")
	var receipt struct {
		Version int      `json:"schema_version"`
		Project string   `json:"project"`
		JobID   string   `json:"job_id"`
		Name    string   `json:"job_name"`
		Command []string `json:"command"`
	}
	if err := json.Unmarshal([]byte(added.Stdout), &receipt); err != nil || receipt.Version != 1 || receipt.Project != "pilot" || receipt.JobID == "" || receipt.Name != "probe" || !slices.Equal(receipt.Command, []string{"sh", "-c", "exit 3"}) {
		t.Fatalf("add receipt: %v: %s", err, added)
	}
	accepted := e.MustRotari("run", "-p", "pilot", "--note", "first measurement", "--async", "--json")
	var start struct {
		Version int    `json:"schema_version"`
		RunID   string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(accepted.Stdout), &start); err != nil || start.Version != 1 || start.RunID == "" {
		t.Fatalf("async receipt: %v: %s", err, accepted)
	}
	for _, args := range [][]string{{"wait", "--json", start.RunID}, {"show", start.RunID, "--json"}, {"lineage", "--json", start.RunID}, {"lineage", "--json", "-r", start.RunID}, {"status", "--json"}} {
		result := e.Rotari(args...)
		var row struct {
			Version  int    `json:"schema_version"`
			RunID    string `json:"run_id"`
			State    string `json:"state"`
			Attempts []struct {
				ID       string          `json:"attempt_id"`
				JobID    string          `json:"job_id"`
				Slurm    json.RawMessage `json:"slurm_job_id"`
				ExitCode *int            `json:"exit_code"`
			} `json:"attempts"`
			Runs []json.RawMessage `json:"runs"`
		}
		if err := json.Unmarshal([]byte(result.Stdout), &row); err != nil || row.Version != 1 {
			t.Fatalf("%s: expected one versioned JSON reply: %v", result, err)
		}
		wantExit := 0
		if args[0] == "wait" {
			wantExit = 1 // The job's 3 is not a transient submission failure.
		}
		if args[0] == "status" {
			if len(row.Runs) != 1 || json.Unmarshal(row.Runs[0], &row) != nil {
				t.Fatalf("status rows: %s", result)
			}
		}
		if row.State != "failed" || row.RunID != start.RunID || result.Code != wantExit {
			t.Fatalf("inconsistent run outcome: %s", result)
		}
		if args[0] != "show" && (len(row.Attempts) != 1 || row.Attempts[0].ID == "" || row.Attempts[0].JobID != receipt.JobID || string(row.Attempts[0].Slurm) != "null" || row.Attempts[0].ExitCode == nil || *row.Attempts[0].ExitCode != 3) {
			t.Fatalf("attempt outcome missing or misclassified: %s", result)
		}
	}
	bad := e.Rotari("run", "-p", "pilot", "--async", "--dry-run", "--json")
	if bad.Code != 2 || !json.Valid([]byte(bad.Stdout)) {
		t.Fatalf("invalid invocation: %s", bad)
	}
}

func TestMachineSubmitUnavailable(t *testing.T) {
	covers(t, "CLI-34")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "batch", "--executor", "slurm", "--", "true")
	// No scheduler client on PATH: submission cannot have reached Slurm.
	run := e.WithVar("PATH", t.TempDir()).Rotari("run", "-p", "batch", "--json")
	var receipt struct {
		RunID string `json:"run_id"`
		State string `json:"state"`
	}

	if err := json.Unmarshal([]byte(run.Stdout), &receipt); err != nil || run.Code != 3 || receipt.State != "failed" || receipt.RunID == "" {
		t.Fatalf("missing sbatch: %v: %s", err, run)
	}
	if result := e.Rotari("wait", "--json", receipt.RunID); result.Code != 3 || !json.Valid([]byte(result.Stdout)) {
		t.Fatalf("wait lost the submit error: %s", result)
	}
}

func TestMachineUnknownEvidence(t *testing.T) {
	covers(t, "CLI-34")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "pilot", "--", "true")
	const id = "20261210-142025-39c54ac6"
	if err := runregistry.Open(e.Master).Register(runregistry.Location{BaseDir: e.Base, ProjectName: "pilot", RunID: id}); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(e.Base, "projects", "pilot")
	run := filepath.Join(project, "runs", id)
	attempt := filepath.Join(run, "pilot-job", "attempts", "att_001")
	if err := os.MkdirAll(attempt, 0o755); err != nil {
		t.Fatal(err)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	const facts = `{"job_id":"19792249_2","squeue":{"state":"missing"},"sacct":{"state":"unavailable","error":"accounting offline"},"wrapper_exit":null}`
	lock := filepath.Join(project, "running.lock")
	for path, content := range map[string]string{
		filepath.Join(run, "commands.json"):             `{"commands":[{"id":"pilot-job","command":["true"],"executor":"slurm"}]}`,
		filepath.Join(run, "summary.json"):              `{"run_id":"` + id + `","status":"unknown","exit_code":1,"results":[{"id":"pilot-job","attempt_id":"att_001","exit_code":1,"outcome_unknown":true,"slurm":` + facts + `}]}`,
		filepath.Join(attempt, "scheduler_status.json"): `{"state":"unknown","slurm":` + facts + `}`,
		lock: `{"pid":999999999,"host":"` + host + `","run_id":"older-run"}`,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, command := range []string{"status", "wait", "show", "lineage"} {
		args := []string{command, "-p", "pilot", "--json"}
		if command != "status" {
			args = append(args, id)
		}
		res := e.Rotari(args...)
		var row struct {
			State    string            `json:"state"`
			Runs     []json.RawMessage `json:"runs"`
			Attempts []json.RawMessage `json:"attempts"`
			Jobs     []json.RawMessage `json:"jobs"`
		}
		err := json.Unmarshal([]byte(res.Stdout), &row)
		want := 0
		if command == "wait" {
			want = 4
		}
		if command == "status" {
			if _, err := os.Stat(lock); err != nil {
				t.Fatalf("read-only inventory touched the stale lock: %v", err)
			}
			if len(row.Runs) == 1 {
				err = json.Unmarshal(row.Runs[0], &row)
			}
		}
		if command == "show" {
			row.Attempts = row.Jobs
		}
		if err != nil || res.Code != want || row.State != "unknown" || len(row.Attempts) != 1 {
			t.Fatalf("tracking loss should not be failure: %v: %s", err, res)
		}
		var got struct {
			State    string
			Slurm    string          `json:"slurm_job_id"`
			Exit     json.RawMessage `json:"exit_code"`
			Evidence struct {
				Squeue, Sacct struct{ State string }
				Wrapper       json.RawMessage `json:"wrapper_exit"`
			}
		}
		if err := json.Unmarshal(row.Attempts[0], &got); err != nil || got.State != "unknown" || got.Slurm != "19792249_2" || string(got.Exit) != "null" || got.Evidence.Squeue.State != "missing" || got.Evidence.Sacct.State != "unavailable" || string(got.Evidence.Wrapper) != "null" {
			t.Fatalf("lost attempt evidence: %v: %s", err, row.Attempts[0])
		}
	}
}
