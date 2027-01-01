package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rotari-dev/rotari/internal/usage"
)

func TestCLIToolsExposeInputsAndReturnWarningsAndAsyncRunID(t *testing.T) {
	ctx := context.Background()
	cwd, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var invocations []CLIInvocation
	server := NewCLIServer(t.TempDir(), Options{CLICommand: testCLICommand, RunCLI: func(_ context.Context, invocation CLIInvocation) (CLIResult, error) {
		invocations = append(invocations, invocation)
		if invocation.Args[0] == "add" {
			return CLIResult{
				Stdout:   `{"job_id":"job-1","job_ids":["job-1"],"revision":"rev-1"}`,
				Stderr:   "Warning: environment variable X was not configured\n",
				ExitCode: 0,
			}, nil
		}
		return CLIResult{Stdout: `{"run_id":"run-1","state":"running","attempts":[]}`, ExitCode: 0}, nil
	}})
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientSession.Close()

	tools, err := clientSession.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	schemas := make(map[string]map[string]any)
	required := make(map[string][]string)
	for _, tool := range tools.Tools {
		encoded, err := json.Marshal(tool.InputSchema)
		if err != nil {
			t.Fatal(err)
		}
		var schema struct {
			Properties map[string]any `json:"properties"`
			Required   []string       `json:"required"`
		}
		if err := json.Unmarshal(encoded, &schema); err != nil {
			t.Fatal(err)
		}
		schemas[tool.Name] = schema.Properties
		required[tool.Name] = schema.Required
	}
	for _, property := range []string{"cwd", "project", "command", "env", "executor_options", "profile", "job_name", "tags", "require_written", "expect_written", "require_readable", "depends_on", "stage"} {
		if _, ok := schemas["add"][property]; !ok {
			t.Errorf("add schema has no %q property: %#v", property, schemas["add"])
		}
	}
	for _, property := range []string{"cwd", "project", "max_lines", "job_id", "job_name", "set_env", "clear_require_written", "restore_run_id", "dry_run", "if_revision"} {
		if _, ok := schemas["change"][property]; !ok {
			t.Errorf("change schema has no %q property: %#v", property, schemas["change"])
		}
	}
	if _, ok := schemas["show"]["job_name"]; !ok {
		t.Errorf("show schema has no job_name property: %#v", schemas["show"])
	}
	if _, ok := schemas["change"]["format"]; ok {
		t.Error("change schema accepts format even though change has no --json output")
	}
	// An agent cannot guess usage's group keys, and an unknown one is read
	// as a tag key rather than refused.
	byDescription, _ := schemas["usage"]["by"].(map[string]any)["description"].(string)
	for _, key := range usage.BuiltInByKeys() {
		if !strings.Contains(byDescription, key) {
			t.Errorf("usage by description %q does not name built-in key %q", byDescription, key)
		}
	}
	if !slices.Contains(required["usage"], "by") {
		t.Errorf("usage schema required = %q, want by", required["usage"])
	}

	add, err := clientSession.CallTool(ctx, &mcpsdk.CallToolParams{
		Name: "add",
		Arguments: map[string]any{
			"cwd": cwd, "project": "demo", "command": []any{"echo", "hello"},
			"env": []any{"TOKEN=abc"}, "executor_options": []any{"--partition=short"}, "profile": "large-gpu",
			"job_name": "train", "tags": []any{"group=one"},
			"require_written": []any{"result.txt"}, "expect_written": []any{"summary.txt"},
			"require_readable": []any{"/shared/data", "-in"}, "depends_on": []any{"prepare"}, "stage": "fit",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if add.IsError {
		t.Fatalf("add returned an error: %#v", add.Content)
	}
	if !strings.Contains(add.Content[0].(*mcpsdk.TextContent).Text, "Warning: environment variable X was not configured") {
		t.Fatalf("add content did not include CLI warning: %#v", add.Content)
	}
	if !strings.Contains(add.Content[0].(*mcpsdk.TextContent).Text, "job-1") {
		t.Fatalf("add content did not include job ID: %#v", add.Content)
	}
	if len(invocations) != 1 || invocations[0].CWD != cwd || !invocations[0].Mutating {
		t.Fatalf("add invocation = %+v", invocations)
	}
	for _, want := range []string{"--env=TOKEN=abc", "--executor-option=--partition=short", "--profile=large-gpu", "--expect-written=summary.txt", "--require-readable=/shared/data", "--require-readable=-in", "--depends-on=prepare", "--stage=fit", "--", "echo", "hello"} {
		if !containsSequence(invocations[0].Args, want) {
			t.Errorf("add args %q do not contain %q", invocations[0].Args, want)
		}
	}
	addOutput := add.StructuredContent.(map[string]any)
	if got := addOutput["warnings"].([]any); len(got) != 1 || got[0] != "Warning: environment variable X was not configured" {
		t.Errorf("add warnings = %#v", got)
	}

	run, err := clientSession.CallTool(ctx, &mcpsdk.CallToolParams{
		Name: "run",
		Arguments: map[string]any{
			"cwd": cwd, "project": "demo", "run_name": "nightly", "note": "from MCP",
			"slurm_concurrency": float64(3), "total_concurrency": float64(5), "tag_concurrency": []any{"idea=2", "stage=1"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if run.IsError {
		t.Fatalf("run returned an error: %#v", run.Content)
	}
	if got := run.StructuredContent.(map[string]any)["run_id"]; got != "run-1" {
		t.Fatalf("run_id = %#v, want run-1", got)
	}
	if len(invocations) != 2 || invocations[1].Args[0] != "run" || !invocations[1].Mutating {
		t.Fatalf("run invocation = %+v", invocations)
	}
	for _, want := range []string{"--async", "--json", "--run-name=nightly", "--note=from MCP", "--slurm-concurrency=3", "--total-concurrency=5", "--tag-concurrency=idea=2", "--tag-concurrency=stage=1"} {
		if !containsSequence(invocations[1].Args, want) {
			t.Errorf("run args %q do not contain %q", invocations[1].Args, want)
		}
	}
	if text := run.Content[0].(*mcpsdk.TextContent).Text; !strings.Contains(text, "Run accepted: run-1") {
		t.Errorf("run text = %q, want immediate run ID", text)
	}
}

func TestCLIChangeRequiresPreviewRevisionAndHidesEnvironmentValues(t *testing.T) {
	ctx := context.Background()
	cwd, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var invocations []CLIInvocation
	server := NewCLIServer(t.TempDir(), Options{CLICommand: testCLICommand, RunCLI: func(_ context.Context, invocation CLIInvocation) (CLIResult, error) {
		invocations = append(invocations, invocation)
		return CLIResult{
			Stdout: "restored queue=demo from run=run-1 jobs=1, replacing 2 queued job(s)\n" +
				"changed queue=demo job=job-1 environment+=TOKEN=secret-value require_written=[]\n" +
				"Only the queue was changed: it now holds all of that run's jobs, successful ones included. The saved run is unchanged.\nrevision=rev-2\n",
		}, nil
	}})
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientSession.Close()

	input := map[string]any{
		"cwd": cwd, "project": "demo", "job_id": "job-1", "restore_run_id": "run-1",
		"set_env": []string{"TOKEN=secret-value"}, "clear_require_written": true,
		"set_executor_options": []string{"--mem=56G", "--partition=long"}, "timeout": "2h", "dry_run": true,
	}
	preview, err := clientSession.CallTool(ctx, &mcpsdk.CallToolParams{Name: "change", Arguments: input})
	if err != nil {
		t.Fatal(err)
	}
	if preview.IsError {
		t.Fatalf("change preview returned an error: content=%#v structured=%#v", preview.Content, preview.StructuredContent)
	}
	text := preview.Content[0].(*mcpsdk.TextContent).Text
	if strings.Contains(text, "secret-value") || !strings.Contains(text, "TOKEN") ||
		!strings.Contains(text, "replacing 2 queued job(s)") || !strings.Contains(text, "revision=rev-2") ||
		!strings.Contains(text, "now holds all of that run's jobs, successful ones included") ||
		!strings.Contains(text, "executor options set: --mem=56G --partition=long") || !strings.Contains(text, "timeout: 2h") ||
		!strings.Contains(text, "for queued job job-1 (") {
		t.Fatalf("change preview text = %q; want key-only environment, restore count and contents, executor options, timeout, the job, and revision", text)
	}
	if len(invocations) != 1 || invocations[0].Mutating ||
		!containsSequence(invocations[0].Args, "--job-id=job-1") ||
		!containsSequence(invocations[0].Args, "--run-id=run-1") ||
		!containsSequence(invocations[0].Args, "--set-env=TOKEN=secret-value") ||
		!containsSequence(invocations[0].Args, "--clear-require-written") ||
		!containsSequence(invocations[0].Args, "--set-executor-option=--mem=56G") ||
		!containsSequence(invocations[0].Args, "--set-executor-option=--partition=long") ||
		!containsSequence(invocations[0].Args, "--timeout=2h") ||
		!containsSequence(invocations[0].Args, "--dry-run") {
		t.Fatalf("change preview invocation = %+v", invocations)
	}

	input["dry_run"] = false
	input["if_revision"] = "rev-2"
	applied, err := clientSession.CallTool(ctx, &mcpsdk.CallToolParams{Name: "change", Arguments: input})
	if err != nil {
		t.Fatal(err)
	}
	if applied.IsError {
		t.Fatalf("change apply returned an error: %#v", applied.Content)
	}
	if len(invocations) != 2 || !invocations[1].Mutating || !containsSequence(invocations[1].Args, "--if-revision=rev-2") {
		t.Fatalf("change apply invocation = %+v", invocations)
	}
	if text := applied.Content[0].(*mcpsdk.TextContent).Text; strings.Contains(text, "secret-value") || !strings.Contains(text, "revision=rev-2") {
		t.Fatalf("change apply text = %q; want hidden value and revision", text)
	}

	input["if_revision"] = ""
	refused, err := clientSession.CallTool(ctx, &mcpsdk.CallToolParams{Name: "change", Arguments: input})
	if err != nil {
		t.Fatal(err)
	}
	if !refused.IsError || !strings.Contains(refused.Content[0].(*mcpsdk.TextContent).Text, "give exactly one of dry_run or if_revision") {
		t.Fatalf("change without a preview mode = %#v", refused.Content)
	}
	if len(invocations) != 2 {
		t.Fatalf("refused change invoked CLI: %+v", invocations)
	}
	input["dry_run"] = true
	input["if_revision"] = "rev-2"
	refused, err = clientSession.CallTool(ctx, &mcpsdk.CallToolParams{Name: "change", Arguments: input})
	if err != nil {
		t.Fatal(err)
	}
	if !refused.IsError || !strings.Contains(refused.Content[0].(*mcpsdk.TextContent).Text, "give exactly one of dry_run or if_revision") {
		t.Fatalf("change with both preview modes = %#v", refused.Content)
	}
	if len(invocations) != 2 {
		t.Fatalf("refused change invoked CLI: %+v", invocations)
	}

	// A job name, which need not be unique, edits every queued job of
	// that name, and the response lists them. Exactly one of job_id and
	// job_name is taken.
	delete(input, "if_revision")
	delete(input, "job_id")
	input["job_name"] = "train"
	byName, err := clientSession.CallTool(ctx, &mcpsdk.CallToolParams{Name: "change", Arguments: input})
	if err != nil {
		t.Fatal(err)
	}
	if byName.IsError || len(invocations) != 3 || !containsSequence(invocations[2].Args, "--job-name=train") || containsSequence(invocations[2].Args, "--job-id=job-1") {
		t.Fatalf("change by job_name = %q, invocations %+v", byName.Content[0].(*mcpsdk.TextContent).Text, invocations)
	}
	for _, both := range []map[string]any{{"job_id": "job-1"}, {"job_name": ""}} {
		retried := map[string]any{}
		for key, value := range input {
			retried[key] = value
		}
		for key, value := range both {
			retried[key] = value
		}
		if value, _ := retried["job_name"].(string); value == "" {
			delete(retried, "job_name")
		}
		refused, err = clientSession.CallTool(ctx, &mcpsdk.CallToolParams{Name: "change", Arguments: retried})
		if err != nil {
			t.Fatal(err)
		}
		if !refused.IsError || !strings.Contains(refused.Content[0].(*mcpsdk.TextContent).Text, "give exactly one of job_id or job_name") {
			t.Fatalf("change with %v = %#v", both, refused.Content)
		}
	}
	if len(invocations) != 3 {
		t.Fatalf("refused change invoked CLI: %+v", invocations)
	}
}

func TestCLIStatusFiltersExactRunAndCapsText(t *testing.T) {
	ctx := context.Background()
	cwd, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := NewCLIServer(t.TempDir(), Options{CLICommand: testCLICommand, RunCLI: func(_ context.Context, invocation CLIInvocation) (CLIResult, error) {
		if invocation.Args[0] != "status" || !slices.Contains(invocation.Args, "--json") {
			t.Fatalf("status invocation = %+v", invocation)
		}
		return CLIResult{Stdout: `{"runs":[{"project":"demo","run_id":"run-1","state":"running"},{"project":"demo","run_id":"run-10","state":"finished"}]}`}, nil
	}})
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientSession.Close()

	result, err := clientSession.CallTool(ctx, &mcpsdk.CallToolParams{
		Name: "status", Arguments: map[string]any{"cwd": cwd, "run_id": "run-1", "max_lines": float64(1)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.IsError {
		t.Fatalf("status returned an error: %#v", result.Content)
	}
	structured := result.StructuredContent.(map[string]any)
	runs := structured["result"].(map[string]any)["runs"].([]any)
	if len(runs) != 1 || runs[0].(map[string]any)["run_id"] != "run-1" {
		t.Fatalf("status runs = %#v, want exact run-1 only", runs)
	}
	text := result.Content[0].(*mcpsdk.TextContent).Text
	if !strings.Contains(text, "lines omitted") || !structured["truncated"].(bool) {
		t.Fatalf("status text was not capped: %q, structured=%#v", text, result.StructuredContent)
	}
}

// TestCLIToolErrorTextStatesTheError checks that a client reading only the
// text content learns why a call failed, also when the command printed no
// text or never ran.
func TestCLIToolErrorTextStatesTheError(t *testing.T) {
	ctx := context.Background()
	cwd, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := NewCLIServer(t.TempDir(), Options{CLICommand: testCLICommand, RunCLI: func(_ context.Context, invocation CLIInvocation) (CLIResult, error) {
		return CLIResult{Stdout: `{"schema_version":1,"runs":[]}`}, nil
	}})
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	clientSession, err := client.Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer clientSession.Close()

	for _, test := range []struct {
		name      string
		tool      string
		arguments map[string]any
		want      string
	}{
		{"missing run", "status", map[string]any{"cwd": cwd, "run_id": "nosuch"}, `run "nosuch" was not found in rotari status`},
		{"refused input", "add", map[string]any{"cwd": cwd, "command": []string{"true"}}, "project is required"},
	} {
		result, err := clientSession.CallTool(ctx, &mcpsdk.CallToolParams{Name: test.tool, Arguments: test.arguments})
		if err != nil {
			t.Fatal(err)
		}
		if text := result.Content[0].(*mcpsdk.TextContent).Text; !result.IsError || text != test.want {
			t.Errorf("%s: error=%v text=%q; want the error %q as the text", test.name, result.IsError, text, test.want)
		}
		if structured := result.StructuredContent.(map[string]any); structured["error"] != test.want {
			t.Errorf("%s: structured error = %#v", test.name, structured["error"])
		}
	}
}

func TestCLIRunTruncationPreservesAcceptedRunID(t *testing.T) {
	output := invokeCLITool(context.Background(), func(_ context.Context, _ CLIInvocation) (CLIResult, error) {
		stdout := `{"schema_version":1,"project":"demo","run_id":"run-1","environment":{"mode":"NONE","source":"default"},"attempts":[` + strings.Repeat("x", maxCLIOutputBytes)
		return CLIResult{
			Stdout: stdout, StdoutBytes: int64(len(stdout)), StdoutTruncated: true,
		}, nil
	}, cliCommonInput{CWD: t.TempDir(), Format: "text"}, testRunCall(t))
	if output["run_id"] != "run-1" || output["outcome"] != "accepted" || output["truncated"] != true {
		t.Fatalf("truncated run output = %#v; want accepted run-1 and truncated detail", output)
	}
	if text, _ := output["text"].(string); !strings.Contains(text, "Run accepted: run-1") || !strings.Contains(text, "HOME") || output["environment"] == nil {
		t.Fatalf("truncated run text = %q; want accepted run ID", text)
	}
}

func TestCLIContinueTruncationDistinguishesPreviewFromReceipt(t *testing.T) {
	invoke := func(_ context.Context, _ CLIInvocation) (CLIResult, error) {
		return CLIResult{Stdout: `{"run_id":"run-1","more":`, StdoutTruncated: true}, nil
	}
	input := cliCommonInput{CWD: t.TempDir(), Format: "json"}
	args := newCLIArguments(testCLICommand, "continue")
	args.Flag("json", true)
	call := cliCall{command: "continue", args: args}
	preview := invokeCLITool(context.Background(), invoke, input, call)
	if preview["exit_code"] == 0 || preview["outcome"] == "accepted" || preview["result"] != nil {
		t.Fatalf("truncated assessment looked like an acceptance: %#v", preview)
	}
	call.mutating = true
	receipt := invokeCLITool(context.Background(), invoke, input, call)
	if receipt["exit_code"] != 0 || receipt["outcome"] != "accepted" || receipt["run_id"] != "run-1" {
		t.Fatalf("truncated receipt lost run ID: %#v", receipt)
	}
}

// TestCLIOutputBoundingKeepsALogsEnd checks the bounding of text: a log
// keeps its last lines, other text its first, each with a line saying what
// was left out; truncated JSON says so; and run says "truncated" only when
// something was cut.
func TestCLIOutputBoundingKeepsALogsEnd(t *testing.T) {
	var logLines []string
	for index := 1; index <= 100; index++ {
		logLines = append(logLines, fmt.Sprintf("line%d", index))
	}
	logText := "=== Job: j1 ===\n" + strings.Join(logLines, "\n") + "\nREAL_ERROR\n"
	invoke := func(result CLIResult) func(context.Context, CLIInvocation) (CLIResult, error) {
		return func(context.Context, CLIInvocation) (CLIResult, error) { return result, nil }
	}
	show := func(log bool) cliCall {
		return cliCall{command: "show", args: newCLIArguments(testCLICommand, "show"), log: log}
	}
	input := cliCommonInput{CWD: t.TempDir(), Format: "text", MaxLines: 10}

	output := invokeCLITool(context.Background(), invoke(CLIResult{Stdout: logText}), input, show(true))
	text, _ := output["text"].(string)
	lines := strings.Split(text, "\n")
	if len(lines) != 10 || lines[9] != "REAL_ERROR" || lines[8] != "line100" || !strings.HasPrefix(lines[0], "93 earlier lines omitted (102 total)") || output["truncated"] != true {
		t.Fatalf("log text = %q, truncated %v; want the last 9 lines after the omission line", text, output["truncated"])
	}
	output = invokeCLITool(context.Background(), invoke(CLIResult{Stdout: logText}), input, show(false))
	text, _ = output["text"].(string)
	lines = strings.Split(text, "\n")
	if len(lines) != 10 || lines[0] != "=== Job: j1 ===" || !strings.HasPrefix(lines[9], "93 lines omitted (102 total)") {
		t.Fatalf("text = %q; want the first 9 lines, then the omission line", text)
	}

	// Output cut at the capture limit shows the captured end of a log.
	head := strings.Repeat("early\n", maxCLIOutputBytes/6+10)
	cut := CLIResult{
		Stdout: head[:maxCLIOutputBytes], StdoutTail: "rly\nlate1\nREAL_ERROR\n", StdoutTruncated: true,
		StdoutBytes: int64(len(head)) + 17, StdoutLines: strings.Count(head, "\n") + 2,
	}
	output = invokeCLITool(context.Background(), invoke(cut), input, show(true))
	text, _ = output["text"].(string)
	if !strings.HasSuffix(text, "late1\nREAL_ERROR") || strings.Contains(text, "rly\n") || output["truncated"] != true {
		t.Fatalf("cut log text = %q; want its captured end", text)
	}

	// Truncated JSON is reported as truncated, not as missing.
	jsonInput := input
	jsonInput.Format = "json"
	usage := newCLIArguments(testCLICommand, "usage")
	usage.Flag("json", true)
	big := `{"groups":[` + strings.Repeat(`"x",`, maxCLIOutputBytes/4) + `"x"]}`
	output = invokeCLITool(context.Background(), invoke(CLIResult{Stdout: big[:maxCLIOutputBytes], StdoutBytes: int64(len(big)), StdoutTruncated: true}), jsonInput, cliCall{command: "usage", args: usage})
	if message, _ := output["error"].(string); output["truncated"] != true || !strings.Contains(message, "exceeded the 65536-byte response limit and was truncated") || strings.Contains(message, "did not return JSON") {
		t.Fatalf("truncated JSON output = %#v", output)
	}

	// A run whose JSON fits says only that it was accepted.
	output = invokeCLITool(context.Background(), invoke(CLIResult{Stdout: `{"run_id":"run-1","state":"running"}`}), input, testRunCall(t))
	if text, _ := output["text"].(string); text != "Run accepted: run-1 (running)" || output["truncated"] != false {
		t.Fatalf("run text = %q, truncated %v; want no truncation note", text, output["truncated"])
	}
	// One whose JSON was cut keeps its run ID, also as JSON.
	runJSON := `{"run_id":"run-1","attempts":[` + strings.Repeat("x", maxCLIOutputBytes)
	output = invokeCLITool(context.Background(), invoke(CLIResult{Stdout: runJSON[:maxCLIOutputBytes], StdoutBytes: int64(len(runJSON)), StdoutTruncated: true}), jsonInput, testRunCall(t))
	if result, _ := output["result"].(map[string]any); output["exit_code"] != 0 || result["run_id"] != "run-1" || output["truncated"] != true {
		t.Fatalf("cut run JSON output = %#v; want the accepted run ID and truncated", output)
	}
}

// TestCLIArgumentsRefuseOptionsTheCommandLacks checks that the argument
// builder passes values as --name=value and after "--", and refuses an
// option the command does not define or uses in another shape.
func TestCLIArgumentsRefuseOptionsTheCommandLacks(t *testing.T) {
	args := newCLIArguments(testCLICommand, "cancel")
	args.Value("stage", "-s")
	args.Flag("yes", true)
	args.Positional("--help", "-j")
	built, err := args.Build()
	if err != nil || strings.Join(built, " ") != "--stage=-s --yes -- --help -j" {
		t.Fatalf("Build() = %q, %v", built, err)
	}
	for _, test := range []struct {
		name  string
		build func(*cliArguments)
		want  string
	}{
		{"unknown option", func(args *cliArguments) { args.Value("follow", "x") }, "rotari status has no option --follow"},
		{"value for a flag", func(args *cliArguments) { args.Value("json", "x") }, "option --json takes no value"},
		{"flag for a value", func(args *cliArguments) { args.Flag("basedir", true) }, "option --basedir needs a value"},
		{"positional", func(args *cliArguments) { args.Positional("x") }, "rotari status takes no positional arguments"},
	} {
		args := newCLIArguments(testCLICommand, "status")
		test.build(args)
		if _, err := args.Build(); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: %v, want %q", test.name, err, test.want)
		}
	}
	repeated := newCLIArguments(testCLICommand, "add")
	repeated.Values("stage", []string{"a", "b"})
	if _, err := repeated.Build(); err == nil || !strings.Contains(err.Error(), "--stage cannot be repeated") {
		t.Errorf("repeated single-value option: %v", err)
	}
	if _, err := newCLIArguments(nil, "status").Build(); err == nil {
		t.Error("arguments built without the CLI's definitions")
	}
}

func TestCLIMutatingTimeoutHasUnknownOutcome(t *testing.T) {
	output := invokeCLITool(context.Background(), func(_ context.Context, _ CLIInvocation) (CLIResult, error) {
		return CLIResult{}, context.DeadlineExceeded
	}, cliCommonInput{CWD: t.TempDir()}, testRunCall(t))
	if output["exit_code"] != 4 || output["outcome"] != "unknown" || output["is_error"] != true {
		t.Fatalf("timed-out write output = %#v; want an explicit unknown outcome", output)
	}
}

func TestEveryCLIToolSupportsJSONOutput(t *testing.T) {
	ctx := context.Background()
	cwd, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := NewCLIServer(t.TempDir(), Options{CLICommand: testCLICommand, RunCLI: func(_ context.Context, invocation CLIInvocation) (CLIResult, error) {
		switch invocation.Args[0] {
		case "cancel":
			return CLIResult{Stdout: "Cancellation requested\n"}, nil
		case "notes", "stickies":
			return CLIResult{Stdout: `{"basedir":"/b","page":"/","note":{"id":"s1"}}`}, nil
		}
		stdout := `{}`
		switch invocation.Args[0] {
		case "add":
			stdout = `{"job_id":"job-1","job_ids":["job-1"]}`
		case "run", "retry", "continue":
			stdout = `{"run_id":"run-1","state":"running"}`
		case "status":
			stdout = `{"runs":[]}`
		}
		return CLIResult{Stdout: stdout}, nil
	}})
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil).
		Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	common := map[string]any{"cwd": cwd, "project": "demo", "format": "json"}
	for _, test := range []struct {
		name string
		args map[string]any
	}{
		{"add", map[string]any{"command": []any{"true"}}},
		{"run", map[string]any{}},
		{"retry", map[string]any{}},
		{"continue", map[string]any{"run_id": "run-1"}},
		{"status", map[string]any{}},
		{"show", map[string]any{"selector": "run-1"}},
		{"cancel", map[string]any{"run_id": "run-1"}},
		{"unlock", map[string]any{}},
		{"usage", map[string]any{"by": []any{"project"}}},
		{"notes_list", map[string]any{}},
		{"notes_add", map[string]any{"page": "run-1", "text": "checked"}},
		{"notes_update", map[string]any{"id": "s1", "text": "checked again"}},
		{"notes_append", map[string]any{"id": "s1", "text": "and here"}},
		{"notes_remove", map[string]any{"id": "s1"}},
		{"stickies_list", map[string]any{}},
		{"stickies_add", map[string]any{"text": "look here"}},
		{"stickies_update", map[string]any{"id": "s1", "text": "look there"}},
		{"stickies_append", map[string]any{"id": "s1", "text": "and here"}},
		{"stickies_remove", map[string]any{"id": "s1"}},
	} {
		arguments := make(map[string]any, len(common)+len(test.args))
		for key, value := range common {
			// The notes and sticky-note tools always return JSON and take
			// no project but the add tools'.
			pageNotes := strings.HasPrefix(test.name, "notes_") || strings.HasPrefix(test.name, "stickies_")
			if !pageNotes || key == "cwd" {
				arguments[key] = value
			}
		}
		for key, value := range test.args {
			arguments[key] = value
		}
		result, err := client.CallTool(ctx, &mcpsdk.CallToolParams{Name: test.name, Arguments: arguments})
		if err != nil {
			t.Fatalf("%s: %v", test.name, err)
		}
		if result.IsError {
			t.Fatalf("%s returned an error: %#v", test.name, result.Content)
		}
		structured := result.StructuredContent.(map[string]any)
		if structured["format"] != "json" || structured["result"] == nil {
			t.Errorf("%s structured JSON result = %#v", test.name, structured)
		}
		var text map[string]any
		if err := json.Unmarshal([]byte(result.Content[0].(*mcpsdk.TextContent).Text), &text); err != nil || text["format"] != "json" {
			t.Errorf("%s text content is not its JSON envelope: %q, %v", test.name, result.Content[0].(*mcpsdk.TextContent).Text, err)
		}
	}
}

func containsSequence(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

var pageNotesSubcommands = []string{"list", "show", "add", "update", "append", "remove"}

// testCLICommand defines, for these tests, the options the CLI-shaped tools
// pass. cmd/rotari checks the tools against the CLI's own definitions.
func testCLICommand(name string) (CLICommand, bool) {
	value, repeated, flag := CLIOption{TakesValue: true}, CLIOption{TakesValue: true, Repeated: true}, CLIOption{}
	common := map[string]CLIOption{"basedir": value, "project-name": value, "json": flag}
	run := map[string]CLIOption{
		"run-name": value, "note": value, "actor": value, "slurm-concurrency": value, "batch-concurrency": value,
		"local-concurrency": value, "total-concurrency": value, "tag-concurrency": repeated, "executor": value, "executor-option": repeated, "slurm-options": repeated,
		"watch-dir": repeated, "stage": value, "job-id": repeated, "job-name": value, "dry-run": flag, "async": flag,
		"if-revision": value, "run-id": value, "failed": flag, "unfinished": flag,
	}
	commands := map[string]CLICommand{
		"add": {Positional: true, Options: map[string]CLIOption{
			"executor": value, "executor-option": repeated, "profile": value, "env": repeated, "job-name": value, "tag": repeated,
			"require-written": repeated, "expect-written": repeated, "require-readable": repeated, "depends-on": repeated, "depends-on-finished": repeated,
			"stage": value, "working-directory": value, "timeout": value, "retry": value, "array": value, "dry-run": flag, "if-revision": value,
		}},
		"change": {Options: map[string]CLIOption{
			"job-id": value, "job-name": value, "run-id": value, "set-env": repeated, "clear-require-written": flag, "set-executor-option": repeated, "timeout": value,
			"dry-run": flag, "if-revision": value,
		}},
		"run":      {Options: run},
		"retry":    {Options: run},
		"continue": {Options: map[string]CLIOption{"run-id": value, "assume-stopped": flag, "accept-environment-change": flag, "dry-run": flag, "async": flag}},
		"status":   {},
		"show": {Positional: true, Options: map[string]CLIOption{
			"run-id": value, "job-id": value, "failed": flag, "unfinished": flag, "success": flag, "logs": flag,
			"failed-logs": flag, "report": flag, "stage": value, "tail": value, "no-pager": flag,
		}},
		"cancel": {Positional: true, Options: map[string]CLIOption{"yes": flag, "job-name": repeated, "stage": value}},
		"notes": {Positional: true, Subcommands: pageNotesSubcommands, Options: map[string]CLIOption{
			"page": value, "search": value, "all-basedirs": flag, "title": value, "from": value, "url": value, "app": value, "revision": value,
		}},
		"stickies": {Positional: true, Subcommands: pageNotesSubcommands, Options: map[string]CLIOption{
			"page": value, "search": value, "all-basedirs": flag, "notify": flag,
		}},
		"unlock": {Positional: true, Options: map[string]CLIOption{"run-id": value, "assume-stopped": flag, "dry-run": flag}},
		"usage": {Positional: true, Options: map[string]CLIOption{
			"run-id": value, "since": value, "by": repeated, "estimate": flag, "attempts": flag, "success": flag,
		}},
	}
	command, ok := commands[name]
	if !ok {
		return CLICommand{}, false
	}
	options := map[string]CLIOption{}
	for _, set := range []map[string]CLIOption{common, command.Options} {
		for key, option := range set {
			options[key] = option
		}
	}
	command.Options = options
	return command, true
}

func testRunCall(t *testing.T) cliCall {
	t.Helper()
	args := newCLIArguments(testCLICommand, "run")
	args.Flag("async", true)
	args.Flag("json", true)
	return cliCall{command: "run", args: args, mutating: true}
}

// TestCLIPageNoteToolsRunTheirSubcommand checks that each notes and sticky-note
// tool runs its own subcommand first, always with --json, passes the ID
// and text after "--" so they stay values, and refuses missing input before
// invoking the CLI.
func TestCLIPageNoteToolsRunTheirSubcommand(t *testing.T) {
	ctx := context.Background()
	cwd, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var invocations []CLIInvocation
	server := NewCLIServer(t.TempDir(), Options{CLICommand: testCLICommand, RunCLI: func(_ context.Context, invocation CLIInvocation) (CLIResult, error) {
		invocations = append(invocations, invocation)
		return CLIResult{Stdout: `{"basedir":"/b","pages":[]}`}, nil
	}})
	clientTransport, serverTransport := mcpsdk.NewInMemoryTransports()
	serverSession, err := server.Connect(ctx, serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer serverSession.Close()
	client, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1.0.0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	text := "-x first\nsecond"
	for _, test := range []struct {
		tool      string
		arguments map[string]any
		want      []string
		mutating  bool
		refused   string
	}{
		{"stickies_list", map[string]any{"basedir": "/b", "page": "-p", "search": "-s"}, []string{"stickies", "list", "--basedir=/b", "--json", "--page=-p", "--search=-s"}, false, ""},
		{"stickies_list", map[string]any{"all_basedirs": true}, []string{"stickies", "list", "--json", "--all-basedirs"}, false, ""},
		{"stickies_list", map[string]any{"all_basedirs": true, "basedir": "/b"}, nil, false, "all_basedirs cannot be combined with basedir"},
		{"stickies_add", map[string]any{"project": "demo", "notify": true, "text": text}, []string{"stickies", "add", "--json", "--project-name=demo", "--notify", "--", text}, true, ""},
		{"stickies_add", map[string]any{"page": "/", "text": text}, []string{"stickies", "add", "--json", "--page=/", "--", text}, true, ""},
		{"stickies_add", map[string]any{"text": " "}, nil, false, "text must not be empty"},
		{"stickies_append", map[string]any{"id": "-i", "text": text}, []string{"stickies", "append", "--json", "--", "-i", text}, true, ""},
		{"stickies_append", map[string]any{"id": "s1", "text": ""}, nil, false, "text must not be empty"},
		{"stickies_update", map[string]any{"id": "-i", "text": text, "page": "-p"}, []string{"stickies", "update", "--json", "--page=-p", "--", "-i", text}, true, ""},
		{"stickies_remove", map[string]any{"id": "-i"}, []string{"stickies", "remove", "--json", "--", "-i"}, true, ""},
		{"stickies_remove", map[string]any{"id": ""}, nil, false, "id is required; stickies_list shows the notes and their IDs"},
		{"notes_list", map[string]any{"basedir": "/b", "page": "run-1", "search": "-s"}, []string{"notes", "list", "--basedir=/b", "--json", "--page=run-1", "--search=-s"}, false, ""},
		{"notes_list", map[string]any{"all_basedirs": true, "basedir": "/b"}, nil, false, "all_basedirs cannot be combined with basedir"},
		{"notes_add", map[string]any{"page": "att_1", "title": "-t", "text": text}, []string{"notes", "add", "--json", "--page=att_1", "--title=-t", "--", text}, true, ""},
		{"notes_add", map[string]any{"project": "demo", "text": text}, []string{"notes", "add", "--json", "--project-name=demo", "--", text}, true, ""},
		{"notes_add", map[string]any{"page": "run-1", "text": " \n"}, nil, false, "text must not be empty"},
		{"notes_update", map[string]any{"id": "-i", "text": text}, []string{"notes", "update", "--json", "--", "-i", text}, true, ""},
		{"notes_update", map[string]any{"id": "n1", "title": ""}, []string{"notes", "update", "--json", "--title=", "--", "n1"}, true, ""},
		{"notes_update", map[string]any{"id": "n1"}, nil, false, "give a new title, text, from, url, or app"},
		{"notes_add", map[string]any{"text": "-t", "app": "-d", "command": []string{"sh", "--", "-c"}}, []string{"notes", "add", "--json", "--app=-d", " -t", "--", "sh", "--", "-c"}, true, ""},
		{"notes_add", map[string]any{"app": "d", "command": []string{"serve"}}, []string{"notes", "add", "--json", "--app=d", "--", "serve"}, true, ""},
		{"notes_update", map[string]any{"id": "--from=x", "app": "d", "command": []string{"serve"}}, []string{"notes", "update", "--json", "--app=d", " --from=x", "--", "serve"}, true, ""},
		{"notes_add", map[string]any{"app": "d"}, nil, false, "app and command go together: the directory, and the command that serves the app"},
		{"notes_add", map[string]any{"text": "x", "command": []string{"serve"}}, nil, false, "app and command go together: the directory, and the command that serves the app"},
		{"notes_add", map[string]any{"app": "d", "command": []string{"serve"}, "url": "https://example.com"}, nil, false, "app cannot be combined with from or url"},
		{"notes_update", map[string]any{"id": "n1", "title": "t", "text": " "}, nil, false, "text must not be empty"},
		{"notes_update", map[string]any{"id": "", "text": "x"}, nil, false, "id is required; notes_list shows the notes and their IDs"},
		{"notes_append", map[string]any{"id": "-i", "text": text}, []string{"notes", "append", "--json", "--", "-i", text}, true, ""},
		{"notes_append", map[string]any{"id": "n1", "text": ""}, nil, false, "text must not be empty"},
		{"notes_remove", map[string]any{"id": "-i"}, []string{"notes", "remove", "--json", "--", "-i"}, true, ""},
	} {
		invocations = nil
		test.arguments["cwd"] = cwd
		result, err := client.CallTool(ctx, &mcpsdk.CallToolParams{Name: test.tool, Arguments: test.arguments})
		if err != nil {
			t.Fatalf("%s %v: %v", test.tool, test.arguments, err)
		}
		if test.refused != "" {
			if !result.IsError || result.StructuredContent.(map[string]any)["error"] != test.refused || len(invocations) != 0 {
				t.Errorf("%s %v: result %#v, %d invocations; want the refusal %q before the CLI runs", test.tool, test.arguments, result.StructuredContent, len(invocations), test.refused)
			}
			continue
		}
		if result.IsError || len(invocations) != 1 {
			t.Fatalf("%s %v: result %#v, %d invocations", test.tool, test.arguments, result.StructuredContent, len(invocations))
		}
		if got := invocations[0].Args; !reflect.DeepEqual(got, test.want) || invocations[0].Mutating != test.mutating {
			t.Errorf("%s: argv %q mutating=%v; want %q, mutating=%v", test.tool, got, invocations[0].Mutating, test.want, test.mutating)
		}
		if structured := result.StructuredContent.(map[string]any); structured["format"] != "json" || structured["result"] == nil {
			t.Errorf("%s: structured result %#v; want the CLI's JSON", test.tool, structured)
		}
	}
}

// TestCLIPageNoteWriteTimeoutPointsToTheList checks that a write whose
// response is lost says to check the command's own list, not status or show.
func TestCLIPageNoteWriteTimeoutPointsToTheList(t *testing.T) {
	for _, command := range []string{"notes", "stickies"} {
		args := newCLIArguments(testCLICommand, command)
		args.Subcommand("add")
		args.Positional("x")
		output := invokeCLITool(context.Background(), func(_ context.Context, _ CLIInvocation) (CLIResult, error) {
			return CLIResult{}, context.DeadlineExceeded
		}, cliCommonInput{CWD: t.TempDir()}, cliCall{command: command, args: args, mutating: true})
		if want := "inspect " + command + "_list before retrying"; output["outcome"] != "unknown" || !strings.Contains(output["error"].(string), want) {
			t.Errorf("timed-out %s write = %#v; want an unknown outcome with %q", command, output, want)
		}
	}
}

func TestCLIArgumentsPlaceOnlyADefinedSubcommandFirst(t *testing.T) {
	args := newCLIArguments(testCLICommand, "stickies")
	args.Subcommand("move")
	if _, err := args.Build(); err == nil || !strings.Contains(err.Error(), `has no subcommand "move"`) {
		t.Fatalf("Build() with an undefined subcommand: %v", err)
	}
	args = newCLIArguments(testCLICommand, "stickies")
	args.Flag("json", true)
	if _, err := args.Build(); err == nil || !strings.Contains(err.Error(), "needs a subcommand") {
		t.Fatalf("Build() without a subcommand: %v", err)
	}
}

// The response to change names every requested change, as the preview is what
// is checked before it is applied.
func TestCLIChangeResponseNamesEveryRequestedChange(t *testing.T) {
	gpus := 0
	for _, test := range []struct {
		input changeToolInput
		want  string
	}{
		{changeToolInput{SetEnv: []string{"A=secret"}}, "environment keys: A"},
		{changeToolInput{ClearRequireWritten: true}, "clear required-written outputs requested"},
		{changeToolInput{SetExecutorOptions: []string{"--mem=56G"}}, "executor options set: --mem=56G"},
		{changeToolInput{RequireGPUs: &gpus}, "required GPUs: 0"},
		{changeToolInput{ClearRequireGPUs: true}, "clear required GPUs requested"},
		{changeToolInput{RequireFree: []string{"/a=1G", "/b=2G"}}, "required free space: /a=1G, /b=2G"},
		{changeToolInput{ClearRequireFree: true}, "clear required free space requested"},
		{changeToolInput{Timeout: "2h"}, "timeout: 2h"},
		{changeToolInput{PendingLimit: "30m"}, "pending limit: 30m"},
	} {
		test.input.DryRun = true
		got := safeChangeCLIResult(CLIResult{Stdout: "dry run: changed queue=p job=j1 x\n"}, test.input).Stdout
		if want := "Previewed requested changes for queued job j1 (" + test.want + ")."; got != want {
			t.Errorf("response = %q, want %q", got, want)
		}
	}
}
