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
	"github.com/rotari-dev/rotari/internal/model"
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

func TestMCPCLIEnvironmentDropsOnlyJobContextVariables(t *testing.T) {
	got := mcpCLIEnvironment("/state/master", []string{
		"PATH=/bin", "ROTARI_BASEDIR=/job/state", "ROTARI_PROJECT_NAME=job", "ROTARI_RUN_ID=run-1",
		"ROTARI_ARRAY_TASK_ID=3", "ROTARI_WATCHED_DIRS=/job/out", "ROTARI_MASTERDIR=/elsewhere",
		"ROTARI_ACTOR=client", "ROTARI_RUN_SLURM_OPTIONS=--account=lab", "ROTARI_PRIVATE_STATE=true",
		"ROTARI_WATCH_DIR=out", "HOME=/home/user",
	})
	values := make(map[string]string)
	for _, entry := range got {
		name, value, ok := strings.Cut(entry, "=")
		if !ok {
			t.Fatalf("environment entry %q has no equals sign", entry)
		}
		if _, seen := values[name]; seen {
			t.Fatalf("environment sets %s twice: %q", name, got)
		}
		values[name] = value
	}
	for name, want := range map[string]string{
		"PATH": "/bin", "HOME": "/home/user", envActor: "client", envRunSlurmOptions: "--account=lab",
		envPrivateState: "true", envWatchDir: "out",
		envMasterDir: "/state/master", envInternalStartedBy: model.StartedByMCP,
	} {
		if values[name] != want {
			t.Errorf("%s = %q, want %q (kept)", name, values[name], want)
		}
	}
	for _, name := range []string{envBaseDir, envProjectName, envRunID, envArrayTaskID, "ROTARI_WATCHED_DIRS"} {
		if _, ok := values[name]; ok {
			t.Errorf("job-context %s was kept: %q", name, values[name])
		}
	}
	// Every variable a job's environment sets is dropped; every other
	// documented default is kept.
	for _, definition := range environmentDefinitions() {
		if definition.Name == envMasterDir {
			continue
		}
		environment := mcpCLIEnvironment("/state/master", []string{definition.Name + "=x"})
		kept := slices.Contains(environment, definition.Name+"=x")
		if job := definition.Job || definition.Array; kept == job {
			t.Errorf("%s (job %t, array %t) kept = %t", definition.Name, definition.Job, definition.Array, kept)
		}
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
	retry := map[string]any{"run_id": "-r", "failed": true, "unfinished": true}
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
			"depends_on": []string{"-d", "e"}, "depends_on_finished": []string{"-f", "g"}, "stage": "-s", "working_directory": "-w",
			"timeout": "1m", "retry": 2, "array": "1-3", "dry_run": true, "if_revision": "rev",
		}},
		{"add", map[string]any{"command": []string{"-c"}, "profile": "-p", "executor_options": []string{"-x"}}},
		{"change", map[string]any{
			"job_id": "-j", "set_env": []string{"A=-1"}, "clear_require_written": true,
			"restore_run_id": "-r", "dry_run": true,
		}},
		{"change", map[string]any{
			"job_id": "-j", "set_env": []string{"A=-1"}, "clear_require_written": true,
			"if_revision": "rev",
		}},
		{"run", run},
		{"run", map[string]any{"dry_run": true}},
		{"retry", retry},
		{"retry", map[string]any{"dry_run": true}},
		{"status", map[string]any{"run_id": "-r"}},
		{"show", map[string]any{
			"selector": "--project-name=other", "run_id": "-r", "job_id": "-j", "failed": true, "unfinished": true, "success": true,
			"stage": "-s", "logs": true, "failed_logs": true, "tail": 5, "report": true,
		}},
		{"show", map[string]any{"format": "json"}},
		{"cancel", map[string]any{"run_id": "--help", "job_ids": []string{"-j1", "-j2"}}},
		{"cancel", map[string]any{"run_id": "-r", "job_names": []string{"-n1", "n2"}, "stage": "-s"}},
		{"unlock", map[string]any{"run_id": "-r", "assume_stopped": true, "dry_run": true, "format": "json"}},
		{"usage", map[string]any{"run_id": "-r", "by": []string{"project", "script"}, "since": "1d", "estimate": true, "attempts": true, "success": true, "format": "json"}},
		{"note", map[string]any{"run_id": "-r", "text": "-t\nmore"}},
		{"note", map[string]any{"attempt_id": "att_-a", "text": "--help", "format": "json"}},
		{"stickies_list", map[string]any{"basedir": "-b", "page": "-p", "search": "-s"}},
		{"stickies_list", map[string]any{"all_basedirs": true}},
		{"stickies_add", map[string]any{"basedir": "-b", "project": "-p", "page": "-g", "notify": true, "text": "--help"}},
		{"stickies_append", map[string]any{"basedir": "-b", "page": "-g", "id": "-c", "text": "-j1"}},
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
			// The sticky-note tools take only the inputs they list.
			if (!strings.HasPrefix(call.tool, "stickies_") || key == "cwd") &&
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
		// positional argument follows "--".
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
