package interfaces

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// mcpCLICall makes one CLI-profile tool call through `rotari mcp --call`
// from dir, adding the env's basedir, and returns the exit code, stdout,
// and stderr.
func mcpCLICall(t *testing.T, e *support.Env, dir, tool string, arguments map[string]any, extra ...string) (int, string, string) {
	t.Helper()
	if _, ok := arguments["basedir"]; !ok {
		arguments["basedir"] = e.Base
	}
	data, err := json.Marshal(arguments)
	if err != nil {
		t.Fatal(err)
	}
	command := e.Command(append([]string{"mcp", "--call", tool, "--arguments", string(data)}, extra...)...)
	command.Dir = dir
	command.Env = support.CommandEnv(command.Env, dir)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err = command.Run()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, stdout.String(), stderr.String()
}

// cliOptionError reports whether output holds an error of the CLI's option
// parsing, which a CLI-shaped tool must never cause.
func cliOptionError(output string) bool {
	for _, marker := range []string{"unknown option", "needs a value", "invalid boolean value", "cannot be specified more than once", "flag provided but not defined", "usage: rotari", "Options:\n"} {
		if strings.Contains(output, marker) {
			return true
		}
	}
	return false
}

func mcpWorkdir(t *testing.T, e *support.Env) string {
	t.Helper()
	workdir := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(workdir, 0o755); err != nil {
		t.Fatal(err)
	}
	return workdir
}

// waitForMCPRun waits until status reports runID as no longer running.
func waitForMCPRun(t *testing.T, e *support.Env, dir, project, runID string) {
	t.Helper()
	support.WaitUntil(t, 30*time.Second, func() (bool, string) {
		code, stdout, stderr := mcpCLICall(t, e, dir, "status", map[string]any{"project": project, "run_id": runID})
		return code == 0 && strings.Contains(stdout, runID) && !strings.Contains(stdout, "running"),
			fmt.Sprintf("status exit %d stdout=%q stderr=%q", code, stdout, stderr)
	})
}

func TestMCPCLIRetryIdentifiesBypassedQueue(t *testing.T) {
	covers(t, "RUN-13")
	e := support.NewEnv(t)
	e.UseShortMaster()
	run := e.CreateFinishedRun()
	e.MustRotari("add", "-p", run.Project, "--", "true")
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := mcpWorkdir(t, e)
	want := "Using saved run " + run.RunID + ". One queued job and its edits will stay in the queue and won't be used for this run."
	for _, preview := range []bool{true, false} {
		code, stdout, stderr := mcpCLICall(t, e, workdir, "retry", map[string]any{
			"project": run.Project, "run_id": "latest", "dry_run": preview,
		}, "--json")
		var reply struct {
			Text   string `json:"text"`
			RunID  string `json:"run_id"`
			Result struct {
				Source string `json:"source_run_id"`
				Count  int    `json:"bypassed_queue_jobs"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(stdout), &reply); err != nil || code != 0 ||
			strings.Count(reply.Text, want) != 1 || reply.Result.Source != run.RunID || reply.Result.Count != 1 {
			t.Fatalf("retry dry_run=%v: exit %d stdout=%q stderr=%q (%v)", preview, code, stdout, stderr, err)
		}
		if !preview {
			waitForMCPRun(t, e, workdir, run.Project, reply.RunID)
		}
	}
}

// TestMCPCLIPositionalValuesAreNeverOptions checks that a value an MCP
// client gives, even one starting with "-", reaches the command as that
// value: positional values follow "--" and option values are --name=VALUE.
func TestMCPCLIPositionalValuesAreNeverOptions(t *testing.T) {
	covers(t, "MCP-15")
	e := support.NewEnv(t)
	e.UseShortMaster()
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := mcpWorkdir(t, e)
	e.MustRotari("add", "-p", "demo", "--", "true")
	e.MustRotari("add", "-p", "other", "--", "true")

	// A selector that looks like an option is a selector, not another
	// project.
	code, stdout, stderr := mcpCLICall(t, e, workdir, "show", map[string]any{"project": "demo", "selector": "--project-name=other"})
	if code == 0 || strings.Contains(stdout+stderr, "Project: other") || cliOptionError(stdout+stderr) {
		t.Fatalf("show selector --project-name=other: exit %d stdout=%q stderr=%q; want an unknown selector, not project other", code, stdout, stderr)
	}
	// A run ID that looks like --help cancels nothing and fails.
	code, stdout, stderr = mcpCLICall(t, e, workdir, "cancel", map[string]any{"project": "demo", "run_id": "--help", "format": "json"}, "--json")
	var cancelled struct {
		Result struct {
			Accepted bool `json:"accepted"`
		} `json:"result"`
	}
	_ = json.Unmarshal([]byte(stdout), &cancelled)
	if code == 0 || cancelled.Result.Accepted || cliOptionError(stdout+stderr) {
		t.Fatalf("cancel run_id --help: exit %d stdout=%q stderr=%q; want a refused cancel, not help", code, stdout, stderr)
	}
	// Option values starting with "-" are values: the job's name and
	// environment keep them, and a command word "--help" reaches the job.
	code, stdout, stderr = mcpCLICall(t, e, workdir, "add", map[string]any{
		"project": "dash", "job_name": "-name", "env": []string{"V=-v"},
		"command": []string{"sh", "-c", `echo "value=$V arg=$0"`, "--help"},
	})
	if code != 0 {
		t.Fatalf("add with dash values: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = mcpCLICall(t, e, workdir, "run", map[string]any{"project": "dash", "run_name": "-run"}, "--json")
	var started struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(stdout), &started); code != 0 || err != nil || started.RunID == "" {
		t.Fatalf("run --run-name=-run: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	waitForMCPRun(t, e, workdir, "dash", started.RunID)
	code, stdout, stderr = mcpCLICall(t, e, workdir, "show", map[string]any{"project": "dash", "selector": started.RunID, "logs": true})
	if code != 0 || !strings.Contains(stdout, "value=-v arg=--help") || !strings.Contains(stdout, "-name") {
		t.Fatalf("show logs: exit %d stdout=%q stderr=%q; want the job's dash values", code, stdout, stderr)
	}
}

// TestMCPCLIToolsAcceptEveryInput calls each CLI-shaped tool through the
// real binary with each of its inputs set, and checks that the command
// parsed every option: none is unknown, malformed, or repeated.
func TestMCPCLIToolsAcceptEveryInput(t *testing.T) {
	covers(t, "MCP-11", "MCP-15")
	e := support.NewEnv(t)
	e.UseShortMaster()
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := mcpWorkdir(t, e)
	// The add below requires it to be readable before its command starts.
	if err := os.WriteFile(filepath.Join(workdir, "-in"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	prepare := support.AddedJobID(t, e.MustRotari("add", "-p", "every", "--job-name", "prepare", "--", "true"))
	e.MustRotari("add", "-p", "every", "--job-name", "other", "--", "true")
	revision := func() string {
		var checked struct {
			Revision string `json:"revision"`
		}
		if err := json.Unmarshal([]byte(e.MustRotari("check", "--json", "every").Stdout), &checked); err != nil || checked.Revision == "" {
			t.Fatalf("check revision: %v", err)
		}
		return checked.Revision
	}

	type call struct {
		tool      string
		arguments map[string]any
		// succeeds is set where the call must exit 0; elsewhere it may
		// fail on its values, but never on its options.
		succeeds bool
	}
	runInputs := func() map[string]any {
		return map[string]any{
			"project": "every", "run_name": "-every", "note": "-why", "actor": "agent", "slurm_concurrency": 2,
			"batch_concurrency": 3, "local_concurrency": 4, "total_concurrency": 5, "tag_concurrency": []string{"k=2", "l=1"},
			"executor": "local", "stage": "fit", "dry_run": true,
			"watch_dirs": []string{".", "-out"},
		}
	}
	calls := []call{
		{"add", map[string]any{
			"project": "every", "command": []string{"sh", "-c", "echo work"}, "env": []string{"A=-1", "B=2"},
			"executor": "local", "job_name": "work", "tags": []string{"k=-v", "l=w"},
			"require_written": []string{"out/-a.txt", "out/b.txt"}, "expect_written": []string{"out/-c.txt", "out/d.txt"},
			"require_readable": []string{"-in", "."}, "depends_on": []string{"prepare"}, "depends_on_finished": []string{"other"}, "stage": "fit",
			"working_directory": workdir, "timeout": "1m", "retry": 1, "array": "1-2", "max_lines": 5,
		}, true},
		{"add", map[string]any{
			"project": "every", "command": []string{"true"}, "executor": "slurm", "executor_options": []string{"--partition=short", "-t 5"},
			"dry_run": true, "format": "json",
		}, true},
		// Here the project's first run starts (see below), whose results
		// the selections that follow need.
		{"run", runInputs(), true},
		{"run", map[string]any{"project": "every", "job_name": "work", "dry_run": true}, false},
		{"run", map[string]any{"project": "every", "executor": "slurm", "executor_options": []string{"--partition=short", "-t 5"}, "slurm_options": []string{"--account=a", "--qos=b"}, "job_ids": []string{prepare, prepare + "x"}, "dry_run": true}, false},
		{"retry", func() map[string]any {
			inputs := runInputs()
			inputs["failed"], inputs["unfinished"], inputs["run_id"] = true, true, "latest"
			return inputs
		}(), false},
		{"status", map[string]any{"project": "every", "format": "json"}, true},
		{"show", map[string]any{"project": "every", "failed": true, "unfinished": true, "success": true, "stage": "fit", "logs": true, "failed_logs": true, "tail": 5, "report": true}, false},
		{"show", map[string]any{"project": "every", "run_id": "latest", "job_id": prepare, "format": "json"}, false},
		{"cancel", map[string]any{"project": "every", "run_id": "nosuch", "job_ids": []string{"-a", "b"}}, false},
		{"cancel", map[string]any{"project": "every", "run_id": "nosuch", "job_names": []string{"-a", "b"}, "stage": "fit"}, false},
		{"unlock", map[string]any{"project": "every", "run_id": "nosuch", "assume_stopped": true, "dry_run": true, "format": "json"}, false},
		{"usage", map[string]any{"project": "every", "run_id": "nosuch", "by": []string{"project", "script"}, "since": "1d", "estimate": true, "attempts": true, "success": true}, false},
		{"usage", map[string]any{"project": "every", "by": []string{"project"}, "since": "7d", "attempts": true, "format": "json"}, true},
	}
	startedRunID := ""
	for index, test := range calls {
		if index == 2 {
			// A run at the project's revision starts.
			code, stdout, stderr := mcpCLICall(t, e, workdir, "run", map[string]any{"project": "every", "if_revision": revision()}, "--json")
			var started struct {
				RunID string `json:"run_id"`
			}
			if err := json.Unmarshal([]byte(stdout), &started); code != 0 || err != nil || started.RunID == "" {
				t.Fatalf("run at the revision: exit %d stdout=%q stderr=%q", code, stdout, stderr)
			}
			startedRunID = started.RunID
			waitForMCPRun(t, e, workdir, "every", started.RunID)
		}
		code, stdout, stderr := mcpCLICall(t, e, workdir, test.tool, test.arguments)
		if cliOptionError(stdout+stderr) || (test.succeeds && code != 0) {
			t.Errorf("%s %v: exit %d stdout=%q stderr=%q", test.tool, test.arguments, code, stdout, stderr)
		}
	}
	code, stdout, stderr := mcpCLICall(t, e, workdir, "change", map[string]any{
		"project": "every", "job_id": prepare, "restore_run_id": startedRunID,
		"set_env": []string{"TOKEN=one=two"}, "clear_require_written": true, "dry_run": true, "max_lines": 5,
	}, "--json")
	if code != 0 || cliOptionError(stdout+stderr) || !strings.Contains(stdout, "TOKEN") || strings.Contains(stdout, "one=two") {
		t.Errorf("change preview with every input: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

func TestMCPChangePreviewsGuardsAndRetriesEditedQueue(t *testing.T) {
	covers(t, "MCP-11", "MCP-13", "MCP-15", "RUN-13")
	e := support.NewEnv(t)
	e.UseShortMaster()
	workdir := mcpWorkdir(t, e)
	marker := filepath.Join(workdir, "repaired")
	jobID := support.AddedJobID(t, e.MustRotari("add", "-p", "mcp-change",
		"--job-name", "train", "--env", "EXP_ID=E1", "--env", "MODE=train",
		"--env", "MARKER="+marker, "--require-written", "must-not-exist.txt",
		"--", "sh", "-c", `test "$MODE" = eval && test "$EXP_ID" = E1 && touch "$MARKER"`))
	if result := e.Rotari("run", "-p", "mcp-change", "--quiet"); result.Code != 1 {
		t.Fatalf("initial run exit = %d, want failed job (stdout=%q stderr=%q)", result.Code, result.Stdout, result.Stderr)
	}
	var source struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "mcp-change", "--json").Stdout), &source); err != nil || source.RunID == "" {
		t.Fatalf("failed source run ID: %v", err)
	}
	sourceBefore := e.MustRotari("show", source.RunID, "--json").Stdout
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)

	call := func(dryRun bool, revision string) map[string]any {
		args := map[string]any{
			"project": "mcp-change", "job_id": jobID, "restore_run_id": source.RunID,
			"set_env": []string{"MODE=eval"}, "clear_require_written": true,
		}
		if dryRun {
			args["dry_run"] = true
		} else {
			args["if_revision"] = revision
		}
		return args
	}
	parseTextAndRevision := func(stdout string) (string, string) {
		t.Helper()
		var reply struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(stdout), &reply); err != nil {
			t.Fatalf("MCP change response is not JSON: %v\n%s", err, stdout)
		}
		revision := ""
		for _, line := range strings.Split(reply.Text, "\n") {
			if strings.HasPrefix(line, "revision=") {
				revision = strings.TrimPrefix(line, "revision=")
			}
		}
		return reply.Text, revision
	}

	code, stdout, stderr := mcpCLICall(t, e, workdir, "change", call(true, ""), "--json")
	preview, revision := parseTextAndRevision(stdout)
	if code != 0 || revision == "" || !strings.Contains(preview, "replacing 0 queued job(s)") ||
		!strings.Contains(preview, "MODE") || strings.Contains(preview, "MODE=eval") {
		t.Fatalf("change preview: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	e.MustRotari("add", "-p", "mcp-change", "--job-name", "concurrent", "--", "true")
	code, stdout, stderr = mcpCLICall(t, e, workdir, "change", call(false, revision), "--json")
	if code == 0 || !strings.Contains(stdout+stderr, "changed since the planned revision") {
		t.Fatalf("stale change apply: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}

	code, stdout, stderr = mcpCLICall(t, e, workdir, "change", call(true, ""), "--json")
	preview, revision = parseTextAndRevision(stdout)
	if code != 0 || revision == "" || !strings.Contains(preview, "replacing 1 queued job(s)") {
		t.Fatalf("change preview after queue race: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = mcpCLICall(t, e, workdir, "change", call(false, revision), "--json")
	if code != 0 || strings.Contains(stdout, "MODE=eval") || strings.Contains(stdout, "Only the queue was changed. The saved run is unchanged.") == false {
		t.Fatalf("change apply: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if got := e.MustRotari("show", source.RunID, "--json").Stdout; got != sourceBefore {
		t.Fatalf("change modified the saved source run:\nbefore=%s\nafter=%s", sourceBefore, got)
	}

	code, stdout, stderr = mcpCLICall(t, e, workdir, "retry", map[string]any{"project": "mcp-change"}, "--json")
	var retry struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(stdout), &retry); code != 0 || err != nil || retry.RunID == "" {
		t.Fatalf("retry edited queue: exit %d stdout=%q stderr=%q (%v)", code, stdout, stderr, err)
	}
	waitForMCPRun(t, e, workdir, "mcp-change", retry.RunID)
	var shown struct {
		Jobs []struct {
			Job struct {
				ID             string   `json:"id"`
				Environment    []string `json:"environment"`
				RequireWritten []string `json:"require_written"`
			} `json:"job"`
			Attempts []struct {
				Status string `json:"status"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", retry.RunID, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil {
		t.Fatalf("retry show JSON: %v\n%s", err, output)
	}
	found := false
	for _, job := range shown.Jobs {
		if job.Job.ID != jobID {
			continue
		}
		found = true
		if !slices.Contains(job.Job.Environment, "EXP_ID=E1") ||
			!slices.Contains(job.Job.Environment, "MODE=eval") ||
			len(job.Job.RequireWritten) != 0 || len(job.Attempts) != 1 || job.Attempts[0].Status != "success" {
			t.Errorf("retried job = %+v, want preserved EXP_ID, updated MODE, cleared requirement, and success", job)
		}
	}
	if !found {
		t.Fatalf("retry did not execute the same job ID %q:\n%s", jobID, output)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("repaired command did not run: %v", err)
	}
}

// TestMCPCLIShowKeepsAFailedJobsLastLogLines checks that log output keeps
// its end, where a failure's reason is, also beyond the capture limit, and
// that a run's receipt says "truncated" only when something was cut.
func TestMCPCLIShowKeepsAFailedJobsLastLogLines(t *testing.T) {
	covers(t, "MCP-13")
	e := support.NewEnv(t)
	e.UseShortMaster()
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := mcpWorkdir(t, e)
	// About 100 KiB of log, more than one capture holds, then the reason.
	script := `i=0; while [ $i -lt 2000 ]; do echo "line $i ....................................."; i=$((i+1)); done; echo REAL_ERROR; exit 1`
	if code, stdout, stderr := mcpCLICall(t, e, workdir, "add", map[string]any{"project": "logs", "command": []string{"sh", "-c", script}}); code != 0 {
		t.Fatalf("add: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr := mcpCLICall(t, e, workdir, "run", map[string]any{"project": "logs"})
	runID := strings.TrimSpace(strings.TrimPrefix(strings.SplitN(stdout, " (", 2)[0], "Run accepted: "))
	if code != 0 || runID == "" || strings.Contains(stdout, "truncated") {
		t.Fatalf("run: exit %d stdout=%q stderr=%q; want its receipt without a truncation note", code, stdout, stderr)
	}
	waitForMCPRun(t, e, workdir, "logs", runID)
	for _, arguments := range []map[string]any{
		{"project": "logs", "selector": runID, "failed_logs": true},
		{"project": "logs", "selector": runID, "logs": true, "max_lines": 5},
	} {
		code, stdout, stderr = mcpCLICall(t, e, workdir, "show", arguments, "--json")
		var result struct {
			Text      string `json:"text"`
			Truncated bool   `json:"truncated"`
		}
		if err := json.Unmarshal([]byte(stdout), &result); err != nil || code != 0 {
			t.Fatalf("show %v: exit %d (%v) stdout=%q stderr=%q", arguments, code, err, stdout, stderr)
		}
		lines := strings.Split(result.Text, "\n")
		if !result.Truncated || lines[len(lines)-1] != "REAL_ERROR" || !strings.Contains(lines[len(lines)-2], "line 1999") ||
			!strings.Contains(lines[0], "earlier lines omitted") || strings.Contains(result.Text, "line 0 ") {
			t.Fatalf("show %v text = %q; want the log's last lines after an omission line", arguments, result.Text)
		}
		if maxLines, ok := arguments["max_lines"].(int); ok && len(lines) != maxLines {
			t.Fatalf("show %v returned %d lines, want %d", arguments, len(lines), maxLines)
		}
	}
	// Text that is not a log keeps its first lines.
	code, stdout, stderr = mcpCLICall(t, e, workdir, "show", map[string]any{"project": "logs", "selector": runID, "max_lines": 3})
	if code != 0 || !strings.HasPrefix(stdout, "=== ") || !strings.Contains(stdout, "lines omitted") {
		t.Fatalf("show without logs: exit %d stdout=%q stderr=%q; want its first lines", code, stdout, stderr)
	}
}

// TestMCPCLIEnvironmentKeepsUserDefaults checks that a listener started in
// a job's environment drops the job-context variables, which would select
// another project or job, and keeps the user's defaults.
func TestMCPCLIEnvironmentKeepsUserDefaults(t *testing.T) {
	covers(t, "MCP-11")
	e := support.NewEnv(t)
	e.UseShortMaster()
	watched := filepath.Join(e.Root, "watched")
	if err := os.MkdirAll(watched, 0o755); err != nil {
		t.Fatal(err)
	}
	e.Setenv("ROTARI_WATCH_DIR", watched)
	e.Setenv("ROTARI_PROJECT_NAME", "job-project")
	e.Setenv("ROTARI_JOB_NAME", "job-name")
	e.Setenv("ROTARI_RUN_ID", "20200101-000000-00000000")
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := mcpWorkdir(t, e)
	if code, stdout, stderr := mcpCLICall(t, e, workdir, "add", map[string]any{"project": "env", "command": []string{"sh", "-c", `echo "watched=$ROTARI_WATCHED_DIRS name=$ROTARI_JOB_NAME"`}}); code != 0 {
		t.Fatalf("add: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr := mcpCLICall(t, e, workdir, "run", map[string]any{"project": "env"}, "--json")
	var started struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(stdout), &started); code != 0 || err != nil || started.RunID == "" {
		t.Fatalf("run: exit %d stdout=%q stderr=%q; want the job ROTARI_JOB_NAME did not select away", code, stdout, stderr)
	}
	waitForMCPRun(t, e, workdir, "env", started.RunID)
	code, stdout, stderr = mcpCLICall(t, e, workdir, "show", map[string]any{"project": "env", "selector": started.RunID, "logs": true})
	if code != 0 || !strings.Contains(stdout, "watched="+watched+" ") || strings.Contains(stdout, "name=job-name") {
		t.Fatalf("show logs: exit %d stdout=%q stderr=%q; want the run to watch ROTARI_WATCH_DIR's %s", code, stdout, stderr, watched)
	}
	if _, err := os.Stat(filepath.Join(e.Base, "projects", "job-project")); !os.IsNotExist(err) {
		t.Fatalf("the inherited ROTARI_PROJECT_NAME selected a project: %v", err)
	}
}

// TestMCPAgentRunStartsFromTheGivenCWD checks that rotari_preview_run and
// rotari_start_run use the cwd given, with its workspace config, and say
// whether the cwd came from the request or the server.
func TestMCPAgentRunStartsFromTheGivenCWD(t *testing.T) {
	covers(t, "MCP-16")
	e := support.NewEnv(t)
	workspace := filepath.Join(e.Root, "workspace")
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workspace, ".rotari.toml"), []byte("[smoke]\nenv = { STEPS = \"2\" }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	trace := filepath.Join(e.Root, "trace.txt")
	e.MustRotari("add", "-p", "exp", "--env", "STEPS=1000", "--", "sh", "-c", `echo "$STEPS $(pwd)" >> "$0"`, trace)
	session := startMCP(t, e)
	ref := baseDirRef(t, session, "exp")
	for _, test := range []struct {
		cwd, source, want string
	}{
		{"", "server", "1000 " + e.Root},
		{workspace, "request", "2 " + workspace},
	} {
		target := map[string]any{"basedir_ref": ref, "project": "exp", "smoke": true}
		if test.cwd != "" {
			target["cwd"] = test.cwd
		}
		var preview struct {
			Revision  string `json:"revision"`
			CWDSource string `json:"cwd_source"`
		}
		if message := session.call("rotari_preview_run", target, &preview); message != "" || preview.CWDSource != test.source {
			t.Fatalf("preview with cwd %q: %q %+v", test.cwd, message, preview)
		}
		target["if_revision"] = preview.Revision
		var started struct {
			RunID     string `json:"run_id"`
			CWDSource string `json:"cwd_source"`
		}
		if message := session.call("rotari_start_run", target, &started); message != "" || started.CWDSource != test.source {
			t.Fatalf("start with cwd %q: %q %+v", test.cwd, message, started)
		}
		if summary := waitWithMCP(t, session, started.RunID, false); summary.State != "finished" {
			t.Fatalf("smoke run from %q: %+v", test.cwd, summary)
		}
		got, err := os.ReadFile(trace)
		if err != nil || !strings.HasSuffix(string(got), test.want+"\n") {
			t.Fatalf("trace after the run from %q = %q (%v); want a last line %q", test.cwd, got, err, test.want)
		}
	}
	if message := session.call("rotari_preview_run", map[string]any{"basedir_ref": ref, "project": "exp", "cwd": "relative"}, nil); !strings.Contains(message, "must be an absolute directory") {
		t.Fatalf("preview with a relative cwd: %q", message)
	}
}

// TestMCPAddDependsOnAReturnedJobID checks that an agent can chain jobs by
// the job IDs add returns, without naming them: the second job waits for the
// first and is blocked when it fails.
func TestMCPAddDependsOnAReturnedJobID(t *testing.T) {
	covers(t, "RUN-37")
	e := support.NewEnv(t)
	e.UseShortMaster()
	listener, _ := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := mcpWorkdir(t, e)
	code, stdout, stderr := mcpCLICall(t, e, workdir, "add", map[string]any{"project": "chain", "command": []string{"false"}})
	first, found := strings.CutPrefix(strings.TrimSpace(stdout), "Added job IDs: ")
	if code != 0 || !found || first == "" {
		t.Fatalf("add: exit %d stdout=%q stderr=%q", code, stdout, stderr)
	}
	code, stdout, stderr = mcpCLICall(t, e, workdir, "add", map[string]any{"project": "chain", "command": []string{"true"}, "depends_on": []string{first}})
	second, found := strings.CutPrefix(strings.TrimSpace(stdout), "Added job IDs: ")
	if code != 0 || !found || second == "" {
		t.Fatalf("add depending on %s: exit %d stdout=%q stderr=%q", first, code, stdout, stderr)
	}
	if r := e.RotariRun("run", "-p", "chain", "--quiet"); r.Code == 0 {
		t.Fatalf("run with a failing prerequisite should exit 1: %s", r)
	}
	var shown struct {
		Summary struct {
			Results []struct {
				ID       string `json:"id"`
				ExitCode int    `json:"exit_code"`
				Error    string `json:"error"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "chain", "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	for _, result := range shown.Summary.Results {
		if result.ID == second && result.ExitCode == 1 && strings.HasPrefix(result.Error, "blocked") {
			return
		}
	}
	t.Fatalf("results = %+v, want %s blocked by %s", shown.Summary.Results, second, first)
}
