package interfaces

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestUsageCountsResourceHoursByTagAndProject(t *testing.T) {
	covers(t, "CLI-38")
	e := support.NewEnv(t)
	const alpha, beta, gamma = "usage-alpha", "usage-beta", "usage-other"
	flag := filepath.Join(e.Root, "retry-flag")
	carried := support.AddedJobID(t, e.MustRotari(
		"add", "-p", alpha, "--job-name", "carried", "--tag", "idea=I-14", "--stage", "train", "--assume-gpus", "2", "--assume-cpus", "2", "--", "true",
	))
	failed := support.AddedJobID(t, e.MustRotari(
		"add", "-p", alpha, "--job-name", "retry", "--tag", "idea=I-14", "--stage", "train", "--assume-gpus", "1", "--assume-cpus", "1",
		"--", "sh", "-c", `test -e "$1" && sleep 30 || exit 1`, "sh", flag,
	))
	if carried == failed {
		t.Fatal("added jobs have the same ID")
	}
	e.RotariRun("run", "-p", alpha, "--quiet")
	e.MustRotari("add", "-p", beta, "--job-name", "known", "--tag", "idea=I-14", "--stage", "train", "--assume-gpus", "1", "--assume-cpus", "1", "--", "true")
	e.MustRotari("add", "-p", beta, "--job-name", "unknown", "--tag", "idea=I-14", "--stage", "train", "--", "true")
	e.MustRotari("run", "-p", beta, "--quiet")
	otherBase := filepath.Join(e.Root, "other-basedir")
	e.MustRotari("basedirs", "create", otherBase)
	e.MustRotari("add", "--basedir", otherBase, "-p", gamma, "--job-name", "registered", "--tag", "idea=I-14", "--stage", "train", "--assume-gpus", "1", "--assume-cpus", "1", "--", "true")
	e.MustRotari("run", "--basedir", otherBase, "-p", gamma, "--quiet")

	type usageGroup struct {
		By             map[string]string `json:"by"`
		Jobs           int               `json:"jobs"`
		Attempts       int               `json:"attempts"`
		Failed         int               `json:"failed"`
		CPUHours       *float64          `json:"cpu_hours"`
		CPUUnknownJobs int               `json:"cpu_unknown_jobs"`
		GPUHours       *float64          `json:"gpu_hours"`
		GPUUnknownJobs int               `json:"gpu_unknown_jobs"`
		Running        bool              `json:"running"`
	}
	type usageReport struct {
		By     []string     `json:"by"`
		Since  string       `json:"since"`
		Groups []usageGroup `json:"groups"`
		Total  usageGroup   `json:"total"`
	}
	read := func(args ...string) usageReport {
		t.Helper()
		output := e.MustRotari(args...).Stdout
		var report usageReport
		if err := json.Unmarshal([]byte(output), &report); err != nil {
			t.Fatalf("usage JSON is invalid: %v\n%s", err, output)
		}
		return report
	}
	report := read("usage", "--by", "idea", "--by", "project", "--json")
	if report.Since != "30d" || len(report.Groups) != 3 || report.Total.Jobs != 5 || report.Total.Attempts != 5 || report.Total.Failed != 1 ||
		report.Total.CPUHours == nil || report.Total.CPUUnknownJobs != 1 || report.Total.GPUHours == nil || report.Total.GPUUnknownJobs != 1 {
		t.Fatalf("usage report = %+v, want all registered projects, 5 jobs/attempts, one failure, and one unknown-CPU and unknown-GPU job", report)
	}
	for _, group := range report.Groups {
		switch group.By["project"] {
		case alpha:
			if group.Jobs != 2 || group.Attempts != 2 || group.Failed != 1 || group.CPUHours == nil || group.CPUUnknownJobs != 0 {
				t.Errorf("alpha group = %+v, want 2 jobs/attempts and one failed attempt", group)
			}
		case beta:
			if group.Jobs != 2 || group.Attempts != 2 || group.CPUUnknownJobs != 1 || group.GPUUnknownJobs != 1 {
				t.Errorf("beta group = %+v, want 2 jobs/attempts and one unknown-CPU and unknown-GPU job", group)
			}
		case gamma:
			if group.Jobs != 1 || group.Attempts != 1 || group.Failed != 0 || group.CPUHours == nil || group.CPUUnknownJobs != 0 {
				t.Errorf("registered-basedir group = %+v, want one successful attempt", group)
			}
		default:
			t.Errorf("unexpected usage group: %+v", group)
		}
	}
	successes := read("usage", "--by", "project", "--success", "--json")
	if successes.Total.Jobs != 4 || successes.Total.Attempts != 4 || successes.Total.Failed != 0 || successes.Total.CPUUnknownJobs != 1 || successes.Total.GPUUnknownJobs != 1 {
		t.Errorf("successful usage = %+v, want only four successful attempts", successes.Total)
	}
	emptyWindow := read("usage", "--by", "project", "--since", "0s", "--json")
	if len(emptyWindow.Groups) != 0 || emptyWindow.Total.Attempts != 0 {
		t.Errorf("usage --since 0s = %+v, want no attempts", emptyWindow)
	}
	if output := e.MustRotari("usage", "--by", "project", "--since", "0s", "--json").Stdout; !strings.Contains(output, `"groups": []`) || !strings.Contains(output, `"tag_keys": []`) {
		t.Errorf("an empty usage report does not list empty groups and tag keys:\n%s", output)
	}

	// --attempts lists each group's attempts; GPU hours split by outcome.
	var listed struct {
		TagKeys []string `json:"tag_keys"`
		Groups  []struct {
			By                map[string]string `json:"by"`
			CPUHours          *float64          `json:"cpu_hours"`
			SucceededCPUHours float64           `json:"succeeded_cpu_hours"`
			FailedCPUHours    float64           `json:"failed_cpu_hours"`
			OtherCPUHours     float64           `json:"other_cpu_hours"`
			CPUUnknownJobs    int               `json:"cpu_unknown_jobs"`
			CPUUnknownWall    float64           `json:"cpu_unknown_wall_seconds"`
			GPUHours          *float64          `json:"gpu_hours"`
			SucceededGPUHours float64           `json:"succeeded_gpu_hours"`
			FailedGPUHours    float64           `json:"failed_gpu_hours"`
			OtherGPUHours     float64           `json:"other_gpu_hours"`
			AttemptList       []struct {
				BaseDir     string   `json:"basedir"`
				Project     string   `json:"project"`
				RunID       string   `json:"run_id"`
				JobID       string   `json:"job_id"`
				JobName     string   `json:"job_name"`
				AttemptID   string   `json:"attempt_id"`
				StartedAt   string   `json:"started_at"`
				FinishedAt  string   `json:"finished_at"`
				WallSeconds float64  `json:"wall_seconds"`
				CPUs        *int     `json:"cpus"`
				CPUsSource  string   `json:"cpus_source"`
				CPUHours    *float64 `json:"cpu_hours"`
				GPUs        *int     `json:"gpus"`
				GPUHours    *float64 `json:"gpu_hours"`
				Outcome     string   `json:"outcome"`
			} `json:"attempt_list"`
		} `json:"groups"`
	}
	attemptsOutput := e.MustRotari("usage", "--by", "project", "--attempts", "--json").Stdout
	if err := json.Unmarshal([]byte(attemptsOutput), &listed); err != nil {
		t.Fatalf("usage --attempts JSON is invalid: %v\n%s", err, attemptsOutput)
	}
	if strings.Join(listed.TagKeys, ",") != "idea" || len(listed.Groups) != 3 {
		t.Fatalf("usage --attempts = %s, want three project groups and the idea tag key", attemptsOutput)
	}
	for _, group := range listed.Groups {
		outcomes := map[string]string{}
		for _, attempt := range group.AttemptList {
			outcomes[attempt.JobName] = attempt.Outcome
			if attempt.Project != group.By["project"] || attempt.BaseDir == "" || attempt.RunID == "" || attempt.JobID == "" || attempt.AttemptID == "" ||
				attempt.StartedAt == "" || attempt.FinishedAt == "" || attempt.WallSeconds < 0 ||
				(attempt.CPUs == nil) != (attempt.CPUHours == nil) || (attempt.CPUs == nil) != (attempt.CPUsSource == "") ||
				(attempt.GPUs == nil) != (attempt.GPUHours == nil) {
				t.Errorf("attempt = %+v, want its project, run, job, attempt, times, and resource hours only with a recorded count", attempt)
			}
			if attempt.CPUs != nil && math.Abs(*attempt.CPUHours-attempt.WallSeconds*float64(*attempt.CPUs)/3600) > 1e-9 {
				t.Errorf("attempt CPU hours = %v, want wall seconds %v * CPUs %d / 3600", *attempt.CPUHours, attempt.WallSeconds, *attempt.CPUs)
			}
		}
		cpuSplit := group.SucceededCPUHours + group.FailedCPUHours + group.OtherCPUHours
		if group.CPUHours == nil || math.Abs(*group.CPUHours-cpuSplit) > 1e-9 {
			t.Errorf("%s CPU hours %v != succeeded %v + failed %v + other %v", group.By["project"], group.CPUHours, group.SucceededCPUHours, group.FailedCPUHours, group.OtherCPUHours)
		}
		split := group.SucceededGPUHours + group.FailedGPUHours + group.OtherGPUHours
		if group.GPUHours == nil || math.Abs(*group.GPUHours-split) > 1e-9 || group.OtherGPUHours != 0 {
			t.Errorf("%s GPU hours %v != succeeded %v + failed %v + other %v", group.By["project"], group.GPUHours, group.SucceededGPUHours, group.FailedGPUHours, group.OtherGPUHours)
		}
		switch group.By["project"] {
		case alpha:
			if len(group.AttemptList) != 2 || outcomes["carried"] != "success" || outcomes["retry"] != "failed" {
				t.Errorf("alpha attempts = %+v, want its success and its failure", group.AttemptList)
			}
		case beta:
			unknown := 0
			unknownCPUWall := 0.0
			for _, attempt := range group.AttemptList {
				if attempt.GPUs == nil {
					unknown++
				}
				if attempt.CPUs == nil {
					unknownCPUWall += attempt.WallSeconds
				}
			}
			if len(group.AttemptList) != 2 || unknown != 1 || group.CPUUnknownJobs != 1 || math.Abs(group.CPUUnknownWall-unknownCPUWall) > 1e-9 ||
				outcomes["known"] != "success" || outcomes["unknown"] != "success" || group.FailedGPUHours != 0 {
				t.Errorf("beta attempts = %+v, want two successes, one without a GPU count", group)
			}
		case gamma:
			if len(group.AttemptList) != 1 || group.AttemptList[0].BaseDir != otherBase {
				t.Errorf("registered-basedir attempts = %+v, want one in %s", group.AttemptList, otherBase)
			}
		}
	}
	if output := e.MustRotari("usage", "--by", "project", "--json").Stdout; strings.Contains(output, "attempt_list") {
		t.Errorf("usage without --attempts lists attempts:\n%s", output)
	}
	table := e.MustRotari("usage", alpha, "--by", "project", "--attempts").Stdout
	if !strings.Contains(table, "ATTEMPT") || !strings.Contains(table, "OUTCOME") || !strings.Contains(table, "failed") || !strings.Contains(table, failed) {
		t.Errorf("usage --attempts does not print the attempts table:\n%s", table)
	}
	positionalProject := read("usage", gamma, "--by", "project", "--json")
	if positionalProject.Total.Jobs != 1 || len(positionalProject.Groups) != 1 || positionalProject.Groups[0].By["project"] != gamma {
		t.Errorf("usage positional project = %+v, want only %q", positionalProject, gamma)
	}
	if result := e.Rotari("usage", "--basedir", e.Base, "--json"); result.Code == 0 {
		t.Fatalf("usage accepted a missing --by key:\n%s", result.Stdout)
	}

	if err := os.WriteFile(flag, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { e.Rotari("cancel", "-p", alpha, "--wait") })
	e.MustRotari("retry", "-p", alpha, "--async", "--quiet")
	// usage counts an attempt once its status.json records the start, which
	// the wrapper writes after its process exists.
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		statuses, err := filepath.Glob(filepath.Join(e.Base, "projects", alpha, "runs", "*", failed, "attempts", "*", "status.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range statuses {
			var status struct {
				Phase string `json:"phase"`
			}
			if data, err := os.ReadFile(path); err == nil && json.Unmarshal(data, &status) == nil && status.Phase == "running" {
				return true, ""
			}
		}
		return false, "the retried attempt did not record its start"
	})
	retried := read("usage", "--by", "idea", "--by", "project", "--since", "30d", "--json")
	if retried.Total.Jobs != 6 || retried.Total.Attempts != 6 || retried.Total.Failed != 1 || !retried.Total.Running {
		t.Fatalf("usage during retry = %+v, want the new started attempt but not a duplicate carried result", retried.Total)
	}
}

func TestUsageGroupsAndFiltersByRunAndJob(t *testing.T) {
	covers(t, "CLI-42")
	e := support.NewEnv(t)
	const project = "usage-run-filter"
	marker := filepath.Join(e.Root, "first-attempt")
	jobID := support.AddedJobID(t, e.MustRotari(
		"add", "-p", project, "--job-name", "retry", "--tag", "run-id=legacy",
		"--assume-cpus", "2", "--", "sh", "-c",
		`test -e "$1" && exit 1; touch "$1"; exit 1`, "sh", marker,
	))
	e.RotariRun("run", "-p", project, "--retry", "1", "--quiet")
	firstRun := e.LastRunID(project)
	e.RotariRun("retry", "-p", project, "--quiet")
	secondRun := e.LastRunID(project)
	if firstRun == secondRun {
		t.Fatal("retry used the same run ID")
	}

	type report struct {
		RunID    string   `json:"run_id"`
		Since    string   `json:"since"`
		Warnings []string `json:"warnings"`
		Groups   []struct {
			By       map[string]string `json:"by"`
			Jobs     int               `json:"jobs"`
			Runs     int               `json:"runs"`
			Attempts int               `json:"attempts"`
		} `json:"groups"`
	}
	read := func(args ...string) report {
		t.Helper()
		output := e.MustRotari(args...).Stdout
		var got report
		if err := json.Unmarshal([]byte(output), &got); err != nil {
			t.Fatalf("usage JSON is invalid: %v\n%s", err, output)
		}
		return got
	}
	filtered := read("usage", "--project-name", project, "--run-id", firstRun, "--by", "run-id", "--by", "job-id", "--json")
	if filtered.RunID != firstRun || filtered.Since != "whole run" || len(filtered.Groups) != 1 ||
		filtered.Groups[0].By["run-id"] != firstRun || filtered.Groups[0].By["job-id"] != jobID ||
		filtered.Groups[0].Attempts != 2 {
		t.Fatalf("run-filtered report = %+v, want both attempts in %s", filtered, firstRun)
	}
	if len(filtered.Warnings) != 1 || !strings.Contains(filtered.Warnings[0], `"run-id"`) {
		t.Errorf("run-id tag collision warnings = %v, want a shadowing warning", filtered.Warnings)
	}
	byRun := read("usage", project, "--by", "run-id", "--by", "job-id", "--since", "40d", "--json")
	if len(byRun.Groups) != 2 {
		t.Fatalf("grouped by run and job = %+v, want two groups", byRun.Groups)
	}
	byJob := read("usage", project, "--by", "job-id", "--since", "40d", "--json")
	if len(byJob.Groups) != 1 || byJob.Groups[0].By["job-id"] != jobID ||
		byJob.Groups[0].Jobs != 2 || byJob.Groups[0].Runs != 2 || byJob.Groups[0].Attempts != 3 {
		t.Fatalf("grouped by job ID = %+v, want both runs merged", byJob.Groups)
	}
	absentTag := read("usage", project, "--by", "missing-tag", "--json")
	if warnings := strings.Join(absentTag.Warnings, "\n"); !strings.Contains(warnings, "missing-tag") || !strings.Contains(warnings, "run-id, job-id") {
		t.Errorf("absent tag warnings = %v, want a no-match warning naming the built-in keys", absentTag.Warnings)
	}
	if result := e.Rotari("usage", "--by", "project", "--run-id", firstRun); result.Code == 0 ||
		!strings.Contains(result.Stderr, "--run-id requires a project") {
		t.Errorf("run filter without project = %d %q, want project requirement", result.Code, result.Stderr)
	}
	if result := e.Rotari("usage", "--project-name", project, "--run-id", "missing", "--by", "project"); result.Code == 0 ||
		!strings.Contains(result.Stderr, `run "missing" does not exist`) {
		t.Errorf("unknown run filter = %d %q, want missing-run error", result.Code, result.Stderr)
	}
	if result := e.Rotari("usage", "--project-name", project, "--run-id=", "--by", "project"); result.Code == 0 ||
		!strings.Contains(result.Stderr, "--run-id must not be empty") {
		t.Errorf("empty run filter = %d %q, want explicit empty-run error", result.Code, result.Stderr)
	}
	empty := read("usage", "--project-name", project, "--run-id", firstRun, "--since", "0s", "--by", "job-id", "--json")
	if empty.RunID != firstRun || empty.Since != "0s" || len(empty.Groups) != 0 {
		t.Errorf("explicit run window = %+v, want an empty 0s window", empty)
	}
}

func TestShowJSONIncludesSharedUsageMeasurements(t *testing.T) {
	covers(t, "CLI-43")
	e := support.NewEnv(t)
	const project = "show-json-usage"
	e.MustRotari("add", "-p", project, "--job-name", "measured", "--assume-cpus", "2", "--assume-gpus", "1",
		"--", "sleep", "1")
	e.MustRotari("add", "-p", project, "--job-name", "unknown", "--", "true")
	e.MustRotari("run", "-p", project, "--quiet")
	runID := e.LastRunID(project)

	var shown struct {
		Jobs []struct {
			Usage struct {
				Attempts int      `json:"attempts"`
				CPUHours *float64 `json:"cpu_hours"`
				GPUHours *float64 `json:"gpu_hours"`
			} `json:"usage"`
			Attempts []struct {
				WallSeconds *float64 `json:"wall_seconds"`
				CPUHours    *float64 `json:"cpu_hours"`
				GPUHours    *float64 `json:"gpu_hours"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", project, "--run-id", runID, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil {
		t.Fatalf("show --json is invalid: %v\n%s", err, output)
	}
	var raw struct {
		Jobs []struct {
			Attempts []json.RawMessage `json:"attempts"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(output), &raw); err != nil {
		t.Fatal(err)
	}
	reportOutput := e.MustRotari("usage", "--project-name", project, "--run-id", runID, "--by", "job-id", "--json").Stdout
	var report struct {
		Total struct {
			Attempts int      `json:"attempts"`
			CPUHours *float64 `json:"cpu_hours"`
			GPUHours *float64 `json:"gpu_hours"`
		} `json:"total"`
	}
	if err := json.Unmarshal([]byte(reportOutput), &report); err != nil {
		t.Fatalf("usage report is invalid: %v\n%s", err, reportOutput)
	}
	if len(shown.Jobs) != 2 || shown.Jobs[0].Usage.Attempts != 1 ||
		shown.Jobs[0].Usage.CPUHours == nil || shown.Jobs[0].Usage.GPUHours == nil ||
		report.Total.CPUHours == nil || report.Total.GPUHours == nil ||
		math.Abs(*shown.Jobs[0].Usage.CPUHours-*report.Total.CPUHours) > 1e-9 ||
		math.Abs(*shown.Jobs[0].Usage.GPUHours-*report.Total.GPUHours) > 1e-9 ||
		len(shown.Jobs[0].Attempts) != 1 || shown.Jobs[0].Attempts[0].WallSeconds == nil ||
		shown.Jobs[0].Attempts[0].CPUHours == nil || shown.Jobs[0].Attempts[0].GPUHours == nil {
		t.Fatalf("show usage = %+v, report totals = %+v; want shared per-attempt and total measurements", shown, report.Total)
	}
	if shown.Jobs[1].Usage.Attempts != 1 || shown.Jobs[1].Usage.CPUHours != nil || shown.Jobs[1].Usage.GPUHours != nil ||
		len(shown.Jobs[1].Attempts) != 1 || shown.Jobs[1].Attempts[0].WallSeconds == nil ||
		shown.Jobs[1].Attempts[0].CPUHours != nil || shown.Jobs[1].Attempts[0].GPUHours != nil {
		t.Errorf("unknown resource usage = %+v; want one started attempt with explicit unknown counts", shown.Jobs[1])
	}
	var unknownAttempt map[string]json.RawMessage
	if err := json.Unmarshal(raw.Jobs[1].Attempts[0], &unknownAttempt); err != nil {
		t.Fatal(err)
	}
	if string(unknownAttempt["cpu_hours"]) != "null" || string(unknownAttempt["gpu_hours"]) != "null" {
		t.Errorf("unknown attempt hours = %s, want explicit null values", raw.Jobs[1].Attempts[0])
	}
	attempt := shown.Jobs[0].Attempts[0]
	if math.Abs(*attempt.CPUHours-*attempt.WallSeconds*2/3600) > 1e-9 ||
		math.Abs(*attempt.GPUHours-*attempt.WallSeconds/3600) > 1e-9 {
		t.Errorf("show attempt = %+v; want CPU/GPU hours derived from wall seconds and recorded counts", attempt)
	}
}

// TestOneUnmeasurableAttemptDoesNotFailUsage checks that an attempt the
// scheduler finished without a finish time, as when Slurm kills a job out of
// memory before its wrapper records the end, is measured up to the end of
// its run and marked estimated; that an attempt whose record cannot be
// measured is counted as unmeasured with its reason; and that neither fails
// `usage`, `/api/usage`, `show --json`, dry-run estimates, queue estimates,
// or the run page (CLI-45).
func TestOneUnmeasurableAttemptDoesNotFailUsage(t *testing.T) {
	covers(t, "CLI-45")
	e := support.NewEnv(t)
	const project = "unmeasurable"
	oom := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "oom", "--assume-gpus", "2", "--", "true"))
	broken := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "broken", "--", "true"))
	fine := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "fine", "--assume-cpus", "1", "--", "true"))
	e.RotariRun("run", "-p", project, "--quiet")
	runID := e.LastRunID(project)
	runDir := filepath.Join(e.Base, "projects", project, "runs", runID)
	attemptDir := func(jobID string) string {
		t.Helper()
		dirs, err := filepath.Glob(filepath.Join(runDir, jobID, "attempts", "*"))
		if err != nil || len(dirs) != 1 {
			t.Fatalf("attempts of %s = %v, %v; want one", jobID, dirs, err)
		}
		return dirs[0]
	}
	started := time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)
	rewrite := func(dir, status string) {
		t.Helper()
		for _, name := range []string{"status", "finished_at"} {
			if err := os.Remove(filepath.Join(dir, name)); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
		}
		if err := os.WriteFile(filepath.Join(dir, "status.json"), []byte(status), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The scheduler recorded the end; the wrapper never did.
	oomDir := attemptDir(oom)
	rewrite(oomDir, `{"phase":"running","hosts":["node1"],"started_at":"`+started+`","gpus":2,"gpus_source":"assumed"}`)
	if err := os.WriteFile(filepath.Join(oomDir, "scheduler_status.json"), []byte(`{"state":"out_of_memory"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	rewrite(attemptDir(broken), `{"phase":"finished","exit_code":0,"started_at":"not a time","finished_at":"`+started+`"}`)

	type attempt struct {
		JobID        string  `json:"job_id"`
		WallSeconds  float64 `json:"wall_seconds"`
		Outcome      string  `json:"outcome"`
		EndEstimated bool    `json:"end_estimated"`
		Unmeasured   string  `json:"unmeasured"`
	}
	var report struct {
		Warnings []string `json:"warnings"`
		Total    struct {
			Attempts   int  `json:"attempts"`
			Unmeasured int  `json:"unmeasured"`
			Failed     int  `json:"failed"`
			Running    bool `json:"running"`
		} `json:"total"`
		Groups []struct {
			By          map[string]string `json:"by"`
			AttemptList []attempt         `json:"attempt_list"`
		} `json:"groups"`
		UnmeasuredAttempts []attempt `json:"unmeasured_attempts"`
	}
	output := e.MustRotari("usage", project, "--by", "job-id", "--attempts", "--json").Stdout
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("usage JSON is invalid: %v\n%s", err, output)
	}
	if report.Total.Attempts != 3 || report.Total.Unmeasured != 1 || report.Total.Failed != 1 || report.Total.Running {
		t.Errorf("usage total = %+v, want three attempts, one unmeasured, the out-of-memory one failed, none running", report.Total)
	}
	if len(report.UnmeasuredAttempts) != 1 || report.UnmeasuredAttempts[0].JobID != broken || !strings.Contains(report.UnmeasuredAttempts[0].Unmeasured, "start time") {
		t.Errorf("unmeasured attempts = %+v, want %s with its reason", report.UnmeasuredAttempts, broken)
	}
	if warnings := strings.Join(report.Warnings, "\n"); !strings.Contains(warnings, "1 started attempt could not be measured") {
		t.Errorf("warnings = %q, want the unmeasured attempt", report.Warnings)
	}
	for _, group := range report.Groups {
		if group.By["job-id"] != oom {
			continue
		}
		if len(group.AttemptList) != 1 || !group.AttemptList[0].EndEstimated || group.AttemptList[0].Outcome != "failed" || group.AttemptList[0].WallSeconds < 3600 {
			t.Errorf("out-of-memory attempt = %+v, want it failed and measured to the run's end, marked estimated", group.AttemptList)
		}
	}
	if result := e.MustRotari("usage", project, "--by", "job-id"); !strings.Contains(result.Stderr, "could not be measured") || !strings.Contains(result.Stderr, "start time") {
		t.Errorf("usage table stderr = %q, want the unmeasured attempt and its reason", result.Stderr)
	}

	var shown struct {
		Jobs []struct {
			Job struct {
				ID string `json:"id"`
			} `json:"job"`
			Usage struct {
				Attempts   int `json:"attempts"`
				Unmeasured int `json:"unmeasured_attempts"`
			} `json:"usage"`
			Attempts []struct {
				WallSeconds *float64 `json:"wall_seconds"`
				UsageError  string   `json:"usage_error"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	output = e.MustRotari("show", "-p", project, "--run-id", runID, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Jobs) != 3 {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	for _, job := range shown.Jobs {
		unmeasured := job.Job.ID == broken
		if len(job.Attempts) != 1 || (job.Attempts[0].UsageError != "") != unmeasured || (job.Attempts[0].WallSeconds == nil) != unmeasured ||
			job.Usage.Attempts != 1 || (job.Usage.Unmeasured == 1) != unmeasured {
			t.Errorf("show --json job %s = %+v, want unmeasured %t", job.Job.ID, job, unmeasured)
		}
	}
	// Estimates read the history, which holds the unmeasurable attempt.
	e.MustRotari("add", "-p", project, "--job-name", "next", "--", "true")
	if result := e.Rotari("run", "-p", project, "--dry-run"); result.Code != 0 {
		t.Errorf("run --dry-run with an unmeasurable attempt = %d\n%s%s", result.Code, result.Stdout, result.Stderr)
	}

	base := e.StartWeb()
	if response := e.HTTPGet(base + "/api/usage?by=job-id&project=" + project); response.Status != 200 || !strings.Contains(response.Body, `"unmeasured_attempts"`) {
		t.Errorf("GET /api/usage = %d %s, want the unmeasured attempt", response.Status, response.Body)
	}
	if response := e.HTTPGet(base + "/api/queue-estimates?project_name=" + project); response.Status != 200 {
		t.Errorf("GET /api/queue-estimates = %d %s", response.Status, response.Body)
	}
	response := e.HTTPGet(base + "/api/run?project_name=" + project + "&run_id=" + runID)
	var run struct {
		Usage struct {
			Attempts   int `json:"attempts"`
			Unmeasured int `json:"unmeasured_attempts"`
		} `json:"usage"`
		Jobs []struct {
			ID       string `json:"id"`
			Attempts []struct {
				UsageError string `json:"usage_error"`
				Usage      *struct {
					EndEstimated bool `json:"end_estimated"`
				} `json:"usage"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(response.Body), &run); response.Status != 200 || err != nil {
		t.Fatalf("GET /api/run = %d %v\n%s", response.Status, err, response.Body)
	}
	if run.Usage.Attempts != 3 || run.Usage.Unmeasured != 1 {
		t.Errorf("run page usage = %+v, want three attempts, one unmeasured", run.Usage)
	}
	for _, job := range run.Jobs {
		if len(job.Attempts) != 1 {
			continue
		}
		got := job.Attempts[0]
		switch job.ID {
		case broken:
			if got.UsageError == "" || got.Usage != nil {
				t.Errorf("run page attempt of %s = %+v, want its usage error", job.ID, got)
			}
		case oom:
			if got.Usage == nil || !got.Usage.EndEstimated {
				t.Errorf("run page attempt of %s = %+v, want an estimated end", job.ID, got)
			}
		case fine:
			if got.Usage == nil || got.UsageError != "" {
				t.Errorf("run page attempt of %s = %+v, want its usage", job.ID, got)
			}
		}
	}
}

// TestOneUnreadableRunDoesNotFailUsage checks that a run whose commands
// cannot be read is left out of `usage`, `/api/usage`, and duration
// estimates and named with its reason in each, while the other runs are
// counted, and that a report of that run alone fails with the reason
// (CLI-55).
func TestOneUnreadableRunDoesNotFailUsage(t *testing.T) {
	covers(t, "CLI-55")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "good", "--", "true")
	e.RotariRun("run", "-p", "good", "--quiet")
	e.MustRotari("add", "-p", "bad", "--", "true")
	e.RotariRun("run", "-p", "bad", "--quiet")
	badRun := e.LastRunID("bad")
	// An unreleased build wrote tags as a list.
	commands := filepath.Join(e.Base, "projects", "bad", "runs", badRun, "commands.json")
	if err := os.WriteFile(commands, []byte(`{"commands":[{"id":"x","command":["true"],"tags":["idea=I-16"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}

	type unreadableRun struct {
		BaseDir string `json:"basedir"`
		Project string `json:"project"`
		RunID   string `json:"run_id"`
		Error   string `json:"error"`
	}
	var report struct {
		Warnings []string `json:"warnings"`
		Total    struct {
			Attempts int `json:"attempts"`
		} `json:"total"`
		UnreadableRuns []unreadableRun `json:"unreadable_runs"`
	}
	output := e.MustRotari("usage", "--by", "project", "--json").Stdout
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("usage JSON is invalid: %v\n%s", err, output)
	}
	if report.Total.Attempts != 1 {
		t.Errorf("usage total = %+v, want the good run's one attempt", report.Total)
	}
	if len(report.UnreadableRuns) != 1 || report.UnreadableRuns[0].Project != "bad" || report.UnreadableRuns[0].RunID != badRun || !strings.Contains(report.UnreadableRuns[0].Error, "tags") {
		t.Errorf("unreadable runs = %+v, want run %s of bad with its reason", report.UnreadableRuns, badRun)
	}
	if warnings := strings.Join(report.Warnings, "\n"); !strings.Contains(warnings, "1 run could not be read and is left out") || !strings.Contains(warnings, badRun) {
		t.Errorf("warnings = %q, want the unreadable run", report.Warnings)
	}
	if result := e.MustRotari("usage", "--by", "project"); !strings.Contains(result.Stderr, badRun) || !strings.Contains(result.Stdout, "good") {
		t.Errorf("usage table = %q / stderr %q, want the good project and a warning naming %s", result.Stdout, result.Stderr, badRun)
	}
	if result := e.Rotari("usage", "bad", "--by", "job-id", "--run-id", badRun); result.Code == 0 || !strings.Contains(result.Stderr, "tags") {
		t.Errorf("usage of the unreadable run alone = %d %q, want its read error", result.Code, result.Stderr)
	}

	// Estimates read the history of every project in the state directory.
	e.MustRotari("add", "-p", "good", "--", "true")
	if result := e.Rotari("run", "-p", "good", "--dry-run"); result.Code != 0 || !strings.Contains(result.Stdout+result.Stderr, "duration estimates: 1 run could not be read") {
		t.Errorf("run --dry-run with an unreadable run = %d\n%s%s", result.Code, result.Stdout, result.Stderr)
	}

	base := e.StartWeb()
	if response := e.HTTPGet(base + "/api/usage?by=project"); response.Status != 200 || !strings.Contains(response.Body, `"unreadable_runs"`) || !strings.Contains(response.Body, badRun) {
		t.Errorf("GET /api/usage = %d %s, want the unreadable run", response.Status, response.Body)
	}
	if response := e.HTTPGet(base + "/api/queue-estimates?project_name=good"); response.Status != 200 || !strings.Contains(response.Body, `"unreadable_runs"`) {
		t.Errorf("GET /api/queue-estimates = %d %s, want the unreadable run", response.Status, response.Body)
	}
}

// TestUsageEndsAnInterruptedRunAtItsLastHeartbeat checks that a job still
// running in a run whose coordinator stopped is measured up to the
// coordinator's last heartbeat, not to the reader's clock, once the
// heartbeat has stopped for longer than a live coordinator ever leaves it,
// and that an unlock days later does not lengthen it.
func TestUsageEndsAnInterruptedRunAtItsLastHeartbeat(t *testing.T) {
	covers(t, "CLI-45")
	e := support.NewEnv(t)
	jobID := e.OrphanRun("p", "sleep 30")
	t.Cleanup(func() { support.KillStrays(t, e.Root) })
	runID := e.LastRunID("p")
	runDir := filepath.Join(e.Base, "projects", "p", "runs", runID)
	// Its only attempt started 30 minutes ago, and its coordinator last
	// beat 20 minutes ago, as if the run had been interrupted then.
	lastBeat := time.Now().Add(-20 * time.Minute).UTC()
	statusPath := filepath.Join(runDir, jobID, "attempts", state.MakeAttemptID(runID, jobID, 0), "status.json")
	var status map[string]any
	data, err := os.ReadFile(statusPath)
	if err != nil || json.Unmarshal(data, &status) != nil {
		t.Fatalf("status.json: %s, %v", data, err)
	}
	status["started_at"] = lastBeat.Add(-10 * time.Minute).Format(time.RFC3339Nano)
	if data, err = json.Marshal(status); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statusPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	beat := `{"seq":9,"at":"` + lastBeat.Format(time.RFC3339Nano) + `"}`
	if err := os.WriteFile(filepath.Join(runDir, "heartbeat.json"), []byte(beat), 0o644); err != nil {
		t.Fatal(err)
	}
	type attempt struct {
		StartedAt    string  `json:"started_at"`
		FinishedAt   string  `json:"finished_at"`
		WallSeconds  float64 `json:"wall_seconds"`
		Outcome      string  `json:"outcome"`
		EndEstimated bool    `json:"end_estimated"`
	}
	measured := func() (attempt, bool) {
		t.Helper()
		var report struct {
			Groups []struct {
				Running     bool      `json:"running"`
				AttemptList []attempt `json:"attempt_list"`
			} `json:"groups"`
		}
		out := e.MustRotari("usage", "--project-name", "p", "--run-id", runID, "--by", "run-id", "--attempts", "--json").Stdout
		if err := json.Unmarshal([]byte(out), &report); err != nil || len(report.Groups) != 1 || len(report.Groups[0].AttemptList) != 1 {
			t.Fatalf("usage --json: %v\n%s", err, out)
		}
		return report.Groups[0].AttemptList[0], report.Groups[0].Running
	}
	check := func(when string) {
		t.Helper()
		got, running := measured()
		finished, err := time.Parse(time.RFC3339Nano, got.FinishedAt)
		if running || got.Outcome != "unknown" || !got.EndEstimated || err != nil || !finished.Equal(lastBeat) || got.WallSeconds != 600 {
			t.Fatalf("%s: attempt %+v (group running %t), want it ended unknown at the last heartbeat %s, 600 s after it started", when, got, running, lastBeat.Format(time.RFC3339Nano))
		}
	}
	check("interrupted")
	// The job dies without recording an end, as on a crashed host.
	support.KillStrays(t, e.Root)
	e.MustRotari("unlock", "-p", "p", "--assume-stopped")
	check("after unlock")
}
