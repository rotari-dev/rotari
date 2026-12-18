package interfaces

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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
			waitForMCPRun(t, e, workdir, "every", started.RunID)
		}
		code, stdout, stderr := mcpCLICall(t, e, workdir, test.tool, test.arguments)
		if cliOptionError(stdout+stderr) || (test.succeeds && code != 0) {
			t.Errorf("%s %v: exit %d stdout=%q stderr=%q", test.tool, test.arguments, code, stdout, stderr)
		}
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

func TestMCPAgentResolvesRunOptionsAtPreviewAndStart(t *testing.T) {
	covers(t, "MCP-16")
	e := support.NewEnv(t)
	dir := mcpWorkdir(t, e)
	write := func(retry int) {
		t.Helper()
		text := fmt.Sprintf("[run]\nretry = %d\nstage = 'first'\nwatch-dir = ['.']\nexpect-written = ['missing']\n", retry)
		if err := os.WriteFile(filepath.Join(dir, ".rotari.toml"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	trace := filepath.Join(dir, "attempts")
	e.MustRotari("add", "-p", "cfg", "--stage", "first", "--", "true")
	e.MustRotari("add", "-p", "cfg", "--stage", "second", "--", "sh", "-c", `echo attempt >> "$1"; exit 3`, "fail", trace)
	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, "cfg"), "project": "cfg", "cwd": dir}
	var preview struct {
		Revision string
		Warnings []string
		Execute  []struct{ ID string }
	}
	var start struct {
		RunID    string `json:"run_id"`
		Warnings []string
	}
	write(1)
	if message := session.call("rotari_preview_run", target, &preview); message != "" || len(preview.Execute) != 2 {
		t.Fatalf("preview: %s %+v", message, preview)
	}
	write(2)
	target["if_revision"] = preview.Revision
	if message := session.call("rotari_start_run", target, nil); !strings.Contains(message, "preview") {
		t.Fatalf("changed retry count did not invalidate preview: %q", message)
	}
	delete(target, "if_revision")
	if message := session.call("rotari_preview_run", target, &preview); message != "" || !strings.Contains(strings.Join(preview.Warnings, "\n"), "stage") {
		t.Fatalf("second preview: %s %+v", message, preview)
	}
	target["if_revision"] = preview.Revision
	if message := session.call("rotari_start_run", target, &start); message != "" || !strings.Contains(strings.Join(start.Warnings, "\n"), "stage") {
		t.Fatalf("start: %s %+v", message, start)
	}
	waitWithMCP(t, session, start.RunID, false)
	shown := e.MustRotari("show", "--json", "-p", "cfg", "--run-id", start.RunID).Stdout
	if !strings.Contains(shown, `"missing_written"`) || !strings.Contains(shown, `"missing"`) {
		t.Fatalf("no expected-write warning on the successful job: %s", shown)
	}
	if got, err := os.ReadFile(trace); err != nil || string(got) != strings.Repeat("attempt\n", 3) {
		t.Fatalf("attempts = %q, %v; want the original attempt and two retries", got, err)
	}
}

func TestMCPAgentRunSettingsMatchCLI(t *testing.T) {
	covers(t, "MCP-16")
	for _, launcher := range []string{"cli", "agent"} {
		t.Run(launcher, func(t *testing.T) {
			e := support.NewEnv(t)
			dir := mcpWorkdir(t, e)
			const settings = `[run]
retry = 1
slurm-options = ["--partition=testing"]
watch-dir = ["."]
expect-written = ["missing"]
[retry]
executor-option = ["--account=team"]
partial-array = false
`
			const submit = `#!/bin/sh
echo "$@" >> "$TRACE"
exit 1
`
			for name, text := range map[string]string{".rotari.toml": settings, "sbatch": submit} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			trace := filepath.Join(dir, "submissions")
			e.Setenv("TRACE", trace)
			e.Setenv("PATH", dir+":"+os.Getenv("PATH"))
			e.MustRotari("add", "-p", "settings", "-e", "slurm", "--", "true")
			e.MustRotari("add", "-p", "settings", "--array", "1-2", "--", "sh", "-c",
				`echo "$ROTARI_ARRAY_TASK_ID" >> tasks; test "$ROTARI_ARRAY_TASK_ID" = 1`)
			session := startMCP(t, e)
			target := map[string]any{"basedir_ref": baseDirRef(t, session, "settings"), "project": "settings", "cwd": dir}
			for _, command := range []string{"run", "retry"} {
				if launcher == "cli" {
					if r := e.In(dir).RotariRun(command, "-p", "settings", "--quiet"); r.Code == 0 {
						t.Fatalf("%s succeeded despite failing task", command)
					}
				} else {
					target["retry"] = command == "retry"
					var preview struct{ Revision string }
					if message := session.call("rotari_preview_run", target, &preview); message != "" {
						t.Fatal(message)
					}
					target["if_revision"] = preview.Revision
					var start struct {
						RunID string `json:"run_id"`
					}
					if message := session.call("rotari_start_run", target, &start); message != "" {
						t.Fatal(message)
					}
					delete(target, "if_revision")
					waitWithMCP(t, session, start.RunID, false)
				}
				data, err := os.ReadFile(trace)
				want := map[string]string{"run": "--partition=testing", "retry": "--account=team"}[command]
				if err != nil || !strings.Contains(string(data), want) {
					t.Fatalf("scheduler options: %q, %v; want %s", data, err, want)
				}
				if command == "run" {
					shown := e.MustRotari("show", "-p", "settings", "--json").Stdout
					if !strings.Contains(shown, `"missing_written"`) {
						t.Fatalf("no expected-write warning: %s", shown)
					}
				}
			}
			tasks, err := os.ReadFile(filepath.Join(dir, "tasks"))
			if err != nil || strings.Count(string(tasks), "1\n") != 2 || strings.Count(string(tasks), "2\n") != 3 {
				t.Fatalf("array tasks = %q, %v; want two attempts for task 2, then both tasks on retry", tasks, err)
			}
		})
	}
}

func TestRunEnvironmentAcrossLaunchers(t *testing.T) {
	covers(t, "RUN-3", "MCP-20")
	for _, launcher := range []string{"cli", "listener", "agent"} {
		for _, test := range []struct {
			name, declaration, mode, warning string
		}{
			{"default", "", "", ""},
			{"pass", `[environment]
mode = "NONE"
pass = ["FROM_START", "NOT_PRESENT"]
set = { DATA = "~/$FROM_START", OVERRIDE = "configured", ROTARI_PROJECT_NAME = "wrong" }
`, "NONE", "NOT_PRESENT"},
			{"inherit", `[environment]
mode = "ALL"
pass = ["FROM_START"]
set = { DATA = "literal-value", OVERRIDE = "configured" }
`, "ALL", "unnecessary"},
			{"invalid", "[environment]\nset = { DATA = 'wrong' }\n", "", ""},
		} {
			t.Run(launcher+"/"+test.name, func(t *testing.T) {
				e := support.NewEnv(t)
				e.UseShortMaster()
				dir := mcpWorkdir(t, e)
				path := filepath.Join(dir, ".rotari.toml")
				if err := os.WriteFile(path, []byte(test.declaration), 0o600); err != nil {
					t.Fatal(err)
				}
				e.Setenv("FROM_START", "server-value")
				e.Setenv("DATA", "inherited-value")
				e.MustRotari("add", "-p", "env", "--env", "OVERRIDE=job", "--", "sh", "-c",
					`echo "$FROM_START|$DATA|$OVERRIDE|$ROTARI_PROJECT_NAME|${HOME:+home}|$PATH" > trace`)
				var session *mcpSession
				var ref string
				if launcher == "agent" {
					session = startMCP(t, e)
					ref = baseDirRef(t, session, "env")
				} else if launcher == "listener" {
					listener, _ := startMCPListener(t, e)
					defer stopMCPListener(listener)
					e.Setenv("FROM_START", "connecting-shell")
				}
				call := func(preview bool, revision string) (string, string) {
					t.Helper()
					switch launcher {
					case "cli":
						args := []string{"run", "-p", "env", "--json"}
						if preview {
							args = append(args, "--dry-run")
						} else {
							args = append(args, "--async")
						}
						if test.name == "invalid" {
							args = append(args, "--env=ALL")
						}
						r := e.In(dir).Rotari(args...)
						if r.Code != 0 {
							return "", r.Stderr + r.Stdout
						}
						return r.Stdout, ""
					case "listener":
						code, out, stderr := mcpCLICall(t, e, dir, "run", map[string]any{"project": "env", "dry_run": preview}, "--json")
						if code != 0 {
							return "", out + stderr
						}
						return out, ""
					default:
						target := map[string]any{"basedir_ref": ref, "project": "env", "cwd": dir}
						tool := "rotari_preview_run"
						if !preview {
							tool, target["if_revision"] = "rotari_start_run", revision
						}
						var data json.RawMessage
						message := session.call(tool, target, &data)
						return string(data), message
					}
				}
				mode, warning := test.mode, test.warning
				if test.name == "default" {
					mode = "ALL"
					if launcher != "cli" {
						mode, warning = "NONE", "HOME"
					}
				}
				revision := "unused"
				for _, preview := range []bool{true, false} {
					data, message := call(preview, revision)
					if test.name == "invalid" {
						if !strings.Contains(message, "environment.mode") {
							t.Fatalf("expected missing mode refusal: %s %s", message, data)
						}
						if runs, err := os.ReadDir(filepath.Join(e.Base, "projects", "env", "runs")); len(runs) > 0 || err != nil && !os.IsNotExist(err) {
							t.Fatalf("invalid config created runs: %v, %v", runs, err)
						}
						continue
					}
					var result struct {
						Environment struct {
							Mode, Source string
							Declared     bool
							Pass, Set    []string
						}
						Summary  string `json:"environment_summary"`
						Warnings []string
						Revision string
						RunID    string `json:"run_id"`
					}
					if message != "" || json.Unmarshal([]byte(data), &result) != nil || result.Environment.Mode != mode ||
						result.Environment.Declared != (test.declaration != "") || result.Summary == "" ||
						!strings.Contains(strings.Join(result.Warnings, "\n"), warning) || strings.Contains(data, "server-value") ||
						strings.Contains(data, "literal-value") || strings.Contains(data, "~/$FROM_START") {
						t.Fatalf("preview=%t: %s %s", preview, message, data)
					}
					if test.declaration != "" && (result.Environment.Source != "config" ||
						len(result.Environment.Pass) == 0 || len(result.Environment.Set) < 2) {
						t.Fatalf("missing names: %s", data)
					}
					if preview {
						revision = result.Revision
						if launcher == "agent" && test.name == "pass" {
							changed := strings.Replace(test.declaration, "~/$FROM_START", "changed", 1)
							if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
								t.Fatal(err)
							}
							if _, message := call(false, revision); !strings.Contains(message, "preview") {
								t.Fatalf("stale environment accepted: %s", message)
							}
							if err := os.WriteFile(path, []byte(test.declaration), 0o600); err != nil {
								t.Fatal(err)
							}
						}
						continue
					}
					e.MustRotari("wait", "--run-id", result.RunID, "--timeout", "20s", "--quiet")
					ctx, err := os.ReadFile(filepath.Join(e.Base, "projects", "env", "runs", result.RunID, "context.json"))
					if err != nil || test.declaration != "" && !bytes.Contains(ctx, []byte(path)) || bytes.Contains(ctx, []byte("literal-value")) || bytes.Contains(ctx, []byte("server-value")) {
						t.Fatalf("context = %s, %v", ctx, err)
					}
				}
				if test.name == "invalid" {
					return
				}
				want := "server-value|inherited-value|job|env|home|" + os.Getenv("PATH")
				switch {
				case test.name == "pass":
					want = "server-value|~/$FROM_START|job|env||/usr/local/bin:/usr/bin:/bin"
				case test.name == "inherit":
					want = "server-value|literal-value|job|env|home|" + os.Getenv("PATH")
				case mode == "NONE":
					want = "||job|env||/usr/local/bin:/usr/bin:/bin"
				}
				if got, err := os.ReadFile(filepath.Join(dir, "trace")); err != nil || string(got) != want+"\n" {
					t.Fatalf("job environment = %q (%v), want %q", got, err, want)
				}
			})
		}
	}
}

func TestMCPCLIEnvironmentIgnoresCommandDefaults(t *testing.T) {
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
	listener, startup := startMCPListener(t, e)
	defer stopMCPListener(listener)
	workdir := mcpWorkdir(t, e)
	if !strings.Contains(startup.String(), "ROTARI_WATCH_DIR") {
		t.Fatalf("no startup warning: %s", startup.String())
	}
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
	if !strings.Contains(stdout, "ROTARI_WATCH_DIR") || strings.Contains(stdout, watched) {
		t.Fatalf("run should warn by name, not value: %s", stdout)
	}
	waitForMCPRun(t, e, workdir, "env", started.RunID)
	code, stdout, stderr = mcpCLICall(t, e, workdir, "show", map[string]any{"project": "env", "selector": started.RunID, "logs": true})
	if code != 0 || !strings.Contains(stdout, "watched= name=") || strings.Contains(stdout, "name=job-name") {
		t.Fatalf("show logs: exit %d stdout=%q stderr=%q; inherited command defaults should not apply", code, stdout, stderr)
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
	e.Setenv("ONLY_IN_SERVER", "not-for-context")
	type environment struct {
		Mode, Source string
		Declared     bool
	}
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
			Revision    string `json:"revision"`
			CWDSource   string `json:"cwd_source"`
			Environment environment
			Summary     string `json:"environment_summary"`
		}
		if message := session.call("rotari_preview_run", target, &preview); message != "" || preview.CWDSource != test.source {
			t.Fatalf("preview with cwd %q: %q %+v", test.cwd, message, preview)
		}
		target["if_revision"] = preview.Revision
		var started struct {
			RunID       string `json:"run_id"`
			CWDSource   string `json:"cwd_source"`
			Environment environment
			Summary     string `json:"environment_summary"`
		}
		if message := session.call("rotari_start_run", target, &started); message != "" || started.CWDSource != test.source {
			t.Fatalf("start with cwd %q: %q %+v", test.cwd, message, started)
		}
		if summary := waitWithMCP(t, session, started.RunID, false); summary.State != "finished" {
			t.Fatalf("smoke run from %q: %+v", test.cwd, summary)
		}
		data, err := os.ReadFile(filepath.Join(e.Base, "projects", "exp.smoke", "runs", started.RunID, "context.json"))
		var recorded struct{ Environment environment }
		if err != nil || json.Unmarshal(data, &recorded) != nil || bytes.Contains(data, []byte("not-for-context")) ||
			recorded.Environment != (environment{Mode: "NONE", Source: "default"}) ||
			preview.Environment != recorded.Environment || started.Environment != recorded.Environment ||
			preview.Summary == "" || started.Summary != preview.Summary {
			t.Fatalf("job environment: preview %+v, start %+v, context %+v (%v)", preview, started, recorded, err)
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
