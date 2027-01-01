package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	rotarimcp "github.com/rotari-dev/rotari/internal/mcp"
)

func TestMCPStdioError(t *testing.T) {
	closing := &jsonrpc.Error{Code: -32004, Message: "server is closing"}
	for _, test := range []struct {
		name  string
		err   error
		clean bool
	}{
		{name: "normal shutdown", clean: true},
		{name: "SDK write after EOF", err: fmt.Errorf("%w: %v", closing, io.EOF), clean: true},
		{name: "unexpected EOF", err: fmt.Errorf("%w: %v", closing, io.ErrUnexpectedEOF)},
		{name: "broken output", err: fmt.Errorf("%w: broken pipe", closing)},
		{name: "closing without EOF", err: closing},
		{name: "cancelled", err: context.Canceled},
		{name: "parse error", err: &jsonrpc.Error{Code: jsonrpc.CodeParseError, Message: "server is closing: EOF"}},
		{name: "untyped lookalike", err: errors.New("server is closing: EOF")},
		{name: "joined failure", err: errors.Join(fmt.Errorf("%w: %v", closing, io.EOF), errors.New("broken pipe"))},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := mcpStdioError(test.err)
			if test.clean {
				if got != nil {
					t.Fatalf("mcpStdioError(%v) = %v, want nil", test.err, got)
				}
			} else if got != test.err {
				t.Fatalf("mcpStdioError(%v) = %v, want original error", test.err, got)
			}
		})
	}
}

func TestMCPIgnoredDefaults(t *testing.T) {
	drop, warnings := mcpIgnoredDefaults([]string{
		"PATH=/bin", "ROTARI_BASEDIR=/job/state", "ROTARI_PROJECT_NAME=job", "ROTARI_RUN_ID=run-1",
		"ROTARI_ARRAY_TASK_ID=3", "ROTARI_WATCHED_DIRS=/job/out", "ROTARI_MASTERDIR=/elsewhere",
		"ROTARI_ACTOR=client", "ROTARI_RUN_SLURM_OPTIONS=--account=lab", "ROTARI_PRIVATE_STATE=true",
		"ROTARI_WATCH_DIR=out", "HOME=/home/user", "ROTARI_WEBHOOK_URL=private",
	})
	if !slices.Equal(drop, []string{envBaseDir, envProjectName, envRunID, envArrayTaskID, "ROTARI_WATCHED_DIRS", envRunSlurmOptions, envWatchDir}) {
		t.Fatalf("dropped %v", drop)
	}
	text := strings.Join(warnings, "\n")
	if !strings.Contains(text, "ROTARI_RUN_SLURM_OPTIONS; set slurm-options") || strings.Contains(text, "account=lab") || strings.Contains(text, "private") {
		t.Errorf("expected names and config keys, not values: %s", text)
	}
}

// TestMCPCLIToolsPassOnlyOptionsTheCLIDefines calls every CLI-shaped tool
// with every input it has, against the CLI's own definitions, and checks
// that each argv parses as the command's options and positional values.
func TestMCPCLIToolsPassOnlyOptionsTheCLIDefines(t *testing.T) {
	ctx := context.Background()
	cwd := t.TempDir()
	var invocations []rotarimcp.CLIInvocation
	server := rotarimcp.NewCLIServer(t.TempDir(), rotarimcp.Options{CLICommand: mcpCLICommand, RunCLI: func(_ context.Context, invocation rotarimcp.CLIInvocation) (rotarimcp.CLIResult, error) {
		invocations = append(invocations, invocation)
		return rotarimcp.CLIResult{Stdout: `{"run_id":"run-1","runs":[{"run_id":"-r"}]}`}, nil
	}})
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	common := map[string]any{"cwd": cwd, "project": "-p", "basedir": "-b", "format": "text", "max_lines": 10}
	run := map[string]any{
		"run_name": "-n", "note": "-note", "actor": "agent", "slurm_concurrency": 2, "batch_concurrency": 3, "local_concurrency": 4,
		"total_concurrency": 5, "tag_concurrency": []string{"idea=1", "-t=2"},
		"executor": "local", "executor_options": []string{"-x", "-y"}, "slurm_options": []string{"-s", "-t"},
		"stage": "-stage", "job_ids": []string{"-j1", "-j2"}, "job_name": "-name", "if_revision": "rev", "watch_dirs": []string{"-w", "."},
	}
	retry := map[string]any{"run_id": "-r", "failed": true, "unfinished": true, "use_resubmit_options": true}
	for key, value := range run {
		retry[key] = value
	}
	calls := []struct {
		tool      string
		arguments map[string]any
	}{
		{"add", map[string]any{
			"command": []string{"-c", "--help"}, "env": []string{"A=-1", "B=2"}, "executor": "local", "executor_options": []string{"-x", "-y"},
			"job_name": "-n", "tags": []string{"k=-v", "l=w"}, "require_written": []string{"-a/x", "b/y"}, "expect_written": []string{"-c/x", "d/y"}, "require_readable": []string{"-r/x", "s y"},
			"require_gpus": 1, "require_free": []string{"-z=1G", "t y=2M"},
			"depends_on": []string{"-d", "e"}, "depends_on_finished": []string{"-f", "g"}, "stage": "-s", "working_directory": "-w",
			"timeout": "1m", "pending_limit": "-l", "retry": 2, "array": "1-3", "dry_run": true, "if_revision": "rev",
		}},
		{"add", map[string]any{"command": []string{"-c"}, "profile": "-p", "executor_options": []string{"-x"}}},
		{"change", map[string]any{
			"job_id": "-j", "set_env": []string{"A=-1"}, "clear_require_written": true,
			"restore_run_id": "-r", "dry_run": true,
		}},
		{"change", map[string]any{
			"job_id": "-j", "set_env": []string{"A=-1"}, "clear_require_written": true,
			"set_executor_options": []string{"--mem=-1", "--exclude=-n"}, "timeout": "-t", "if_revision": "rev",
		}},
		{"change", map[string]any{"job_name": "-n", "timeout": "-t", "pending_limit": "-l", "dry_run": true}},
		{"change", map[string]any{"job_id": "-j", "require_gpus": 2, "require_free": []string{"-z=1G", "t y=2M"}, "dry_run": true}},
		{"change", map[string]any{"job_id": "-j", "clear_require_gpus": true, "clear_require_free": true, "dry_run": true}},
		{"run", run},
		{"run", map[string]any{"dry_run": true}},
		{"retry", retry},
		{"retry", map[string]any{"dry_run": true}},
		{"continue", map[string]any{"run_id": "-r", "assume_stopped": true, "accept_environment_change": true, "dry_run": true, "format": "json"}},
		{"continue", map[string]any{"run_id": "-r"}},
		{"status", map[string]any{"run_id": "-r"}},
		{"show", map[string]any{
			"selector": "--project-name=other", "run_id": "-r", "job_id": "-j", "failed": true, "unfinished": true, "success": true,
			"stage": "-s", "logs": true, "failed_logs": true, "tail": 5, "report": true,
		}},
		{"show", map[string]any{"format": "json"}},
		{"show", map[string]any{"run_id": "-r", "job_name": "-n"}},
		{"cancel", map[string]any{"run_id": "--help", "job_ids": []string{"-j1", "-j2"}}},
		{"cancel", map[string]any{"run_id": "-r", "job_names": []string{"-n1", "n2"}, "stage": "-s"}},
		{"unlock", map[string]any{"run_id": "-r", "assume_stopped": true, "dry_run": true, "format": "json"}},
		{"usage", map[string]any{"run_id": "-r", "by": []string{"project", "script"}, "since": "1d", "estimate": true, "attempts": true, "success": true, "format": "json"}},
		{"host_report", map[string]any{"since": "1d", "all": true}},
		{"notes_list", map[string]any{"basedir": "-b", "page": "-p", "search": "-s"}},
		{"notes_list", map[string]any{"all_basedirs": true}},
		{"notes_add", map[string]any{"basedir": "-b", "project": "-p", "page": "-g", "title": "-t", "text": "-t\nmore"}},
		{"notes_add", map[string]any{"from": "-f"}},
		{"notes_add", map[string]any{"url": "-u"}},
		{"notes_add", map[string]any{"text": "-t", "app": "-d", "command": []string{"-c"}}},
		{"notes_update", map[string]any{"basedir": "-b", "page": "-g", "id": "-c", "title": "-t", "text": "--help"}},
		{"notes_update", map[string]any{"id": "-c", "from": "-f"}},
		{"notes_update", map[string]any{"id": "-c", "url": "-u"}},
		{"notes_update", map[string]any{"id": "-c", "app": "-d", "command": []string{"-c"}}},
		{"notes_append", map[string]any{"basedir": "-b", "page": "-g", "id": "-c", "text": "-j1"}},
		{"notes_remove", map[string]any{"basedir": "-b", "page": "-g", "id": "-c"}},
		{"stickies_list", map[string]any{"basedir": "-b", "page": "-p", "search": "-s"}},
		{"stickies_list", map[string]any{"all_basedirs": true}},
		{"stickies_add", map[string]any{"basedir": "-b", "project": "-p", "page": "-g", "notify": true, "text": "--help"}},
		{"stickies_update", map[string]any{"basedir": "-b", "page": "-g", "id": "-c", "text": "--help"}},
		{"stickies_append", map[string]any{"basedir": "-b", "page": "-g", "id": "-c", "text": "-j1"}},
		{"stickies_remove", map[string]any{"basedir": "-b", "page": "-g", "id": "-c"}},
	}
	tools, err := client.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range tools.Tools {
		encoded, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]any `json:"properties"`
		}
		if err := json.Unmarshal(encoded, &schema); err != nil {
			t.Fatal(err)
		}
		for property := range schema.Properties {
			if _, ok := common[property]; ok {
				continue
			}
			covered := false
			for _, call := range calls {
				if _, ok := call.arguments[property]; ok && call.tool == tool.Name {
					covered = true
				}
			}
			if !covered {
				t.Errorf("no call below sets %s's input %q", tool.Name, property)
			}
		}
	}
	for _, call := range calls {
		arguments := map[string]any{}
		for key, value := range common {
			// The notes and sticky-note tools take only the inputs they list.
			if (!strings.HasPrefix(call.tool, "stickies_") && !strings.HasPrefix(call.tool, "notes_") || key == "cwd") &&
				(call.tool != "change" || key != "format") {
				arguments[key] = value
			}
		}
		for key, value := range call.arguments {
			arguments[key] = value
		}
		invocations = nil
		result, err := client.CallTool(ctx, &mcpsdk.CallToolParams{Name: call.tool, Arguments: arguments})
		if err != nil {
			t.Fatal(err)
		}
		if result.IsError || len(invocations) != 1 {
			t.Fatalf("%s %v: error %v, %d invocations: %#v", call.tool, call.arguments, result.IsError, len(invocations), result.Content)
		}
		args := invocations[0].Args
		spec, ok := mcpCLICommand(args[0])
		if !ok {
			t.Fatalf("%s invokes unknown command %q", call.tool, args[0])
		}
		// A command with subcommands names one first. Every option has
		// the --name or --name=value form, and every value given as a
		// positional argument follows "--". Only what comes before the
		// command of a note's app cannot, and then it must not look like
		// an option.
		rest := args[1:]
		if len(spec.Subcommands) > 0 {
			if len(rest) == 0 || !slices.Contains(spec.Subcommands, rest[0]) {
				t.Fatalf("%s: %q does not start with a subcommand of rotari %s", call.tool, args, args[0])
			}
			rest = rest[1:]
		}
		positional := false
		for _, arg := range rest {
			if positional {
				continue
			}
			if arg == "--" {
				positional = true
				continue
			}
			if _, app := call.arguments["app"]; app && !strings.HasPrefix(arg, "-") {
				continue
			}
			name, value, hasValue := strings.Cut(strings.TrimPrefix(arg, "--"), "=")
			option, defined := spec.Options[name]
			if !strings.HasPrefix(arg, "--") || !defined || option.TakesValue != hasValue {
				t.Errorf("%s: argument %q is not a defined option of rotari %s in its form (%+v)", call.tool, arg, args[0], option)
			}
			_ = value
		}
		for _, value := range []string{"--project-name=other", "--help", "-j1", "-c"} {
			if index := slices.Index(args, value); index >= 0 && !slices.Contains(args[:index], "--") {
				t.Errorf("%s: positional value %q comes before --: %q", call.tool, value, args)
			}
		}
	}
}

func TestLimitedCLIWriterDrainsAndCountsTruncatedOutput(t *testing.T) {
	writer := &limitedCLIWriter{}
	data := strings.Repeat("x", maxCLIOutputBytes) + "tail\n"
	if n, err := writer.Write([]byte(data)); err != nil || n != len(data) {
		t.Fatalf("Write() = %d, %v; want %d, nil", n, err, len(data))
	}
	if n, err := writer.Write([]byte("last line\n")); err != nil || n != 10 {
		t.Fatalf("Write() = %d, %v", n, err)
	}
	output, totalBytes, lines, truncated, tail := writer.result()
	if len(output) != maxCLIOutputBytes || totalBytes != int64(len(data))+10 || lines != 2 || !truncated {
		t.Fatalf("result() = bytes %d, total %d, lines %d, truncated %t", len(output), totalBytes, lines, truncated)
	}
	// The end is kept too, so log output can show its last lines.
	if len(tail) != maxCLIOutputBytes || !strings.HasSuffix(tail, "xtail\nlast line\n") {
		t.Fatalf("tail = %d bytes ending %q", len(tail), tail[max(0, len(tail)-20):])
	}
}
