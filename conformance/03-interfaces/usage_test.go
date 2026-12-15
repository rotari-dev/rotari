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
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, "") == 1, "the retried attempt did not start"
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
