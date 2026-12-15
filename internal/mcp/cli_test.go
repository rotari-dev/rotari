package mcp

import (
	"context"
	"encoding/json"
	"path/filepath"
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
	server := NewCLIServer(t.TempDir(), Options{RunCLI: func(_ context.Context, invocation CLIInvocation) (CLIResult, error) {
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
	for _, property := range []string{"cwd", "project", "command", "env", "executor_options", "job_name", "tags", "require_written", "expect_written", "depends_on", "stage"} {
		if _, ok := schemas["add"][property]; !ok {
			t.Errorf("add schema has no %q property: %#v", property, schemas["add"])
		}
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
			"env": []any{"TOKEN=abc"}, "executor_options": []any{"--partition=short"},
			"job_name": "train", "tags": []any{"group=one"},
			"require_written": []any{"result.txt"}, "expect_written": []any{"summary.txt"},
			"depends_on": []any{"prepare"}, "stage": "fit",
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
	for _, want := range []string{"--env", "TOKEN=abc", "--executor-option", "--partition=short", "--expect-written", "summary.txt", "--depends-on", "prepare", "--stage", "fit", "--", "echo", "hello"} {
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
			"slurm_concurrency": float64(3),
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
	for _, want := range []string{"--async", "--json", "--run-name", "nightly", "--note", "from MCP", "--slurm-concurrency", "3"} {
		if !containsSequence(invocations[1].Args, want) {
			t.Errorf("run args %q do not contain %q", invocations[1].Args, want)
		}
	}
	if text := run.Content[0].(*mcpsdk.TextContent).Text; !strings.Contains(text, "Run accepted: run-1") {
		t.Errorf("run text = %q, want immediate run ID", text)
	}
}

func TestCLIStatusFiltersExactRunAndCapsText(t *testing.T) {
	ctx := context.Background()
	cwd, err := filepath.Abs(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server := NewCLIServer(t.TempDir(), Options{RunCLI: func(_ context.Context, invocation CLIInvocation) (CLIResult, error) {
		if invocation.Args[0] != "status" || !hasFlag(invocation.Args, "--json") {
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
	server := NewCLIServer(t.TempDir(), Options{RunCLI: func(_ context.Context, invocation CLIInvocation) (CLIResult, error) {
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
		stdout := `{"schema_version":1,"project":"demo","run_id":"run-1","attempts":[` + strings.Repeat("x", maxCLIOutputBytes)
		return CLIResult{
			Stdout: stdout, StdoutBytes: int64(len(stdout)), StdoutTruncated: true,
		}, nil
	}, cliCommonInput{CWD: t.TempDir(), Format: "text"}, "run", []string{"--async", "--json"}, true)
	if output["run_id"] != "run-1" || output["outcome"] != "accepted" || output["truncated"] != true {
		t.Fatalf("truncated run output = %#v; want accepted run-1 and truncated detail", output)
	}
	if text, _ := output["text"].(string); !strings.Contains(text, "Run accepted: run-1") {
		t.Fatalf("truncated run text = %q; want accepted run ID", text)
	}
}

func TestCLIMutatingTimeoutHasUnknownOutcome(t *testing.T) {
	output := invokeCLITool(context.Background(), func(_ context.Context, _ CLIInvocation) (CLIResult, error) {
		return CLIResult{}, context.DeadlineExceeded
	}, cliCommonInput{CWD: t.TempDir()}, "run", []string{"--async", "--json"}, true)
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
	server := NewCLIServer(t.TempDir(), Options{RunCLI: func(_ context.Context, invocation CLIInvocation) (CLIResult, error) {
		if invocation.Args[0] == "cancel" {
			return CLIResult{Stdout: "Cancellation requested\n"}, nil
		}
		stdout := `{}`
		switch invocation.Args[0] {
		case "add":
			stdout = `{"job_id":"job-1","job_ids":["job-1"]}`
		case "run", "retry":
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
		{"status", map[string]any{}},
		{"show", map[string]any{"selector": "run-1"}},
		{"cancel", map[string]any{"run_id": "run-1"}},
		{"unlock", map[string]any{}},
		{"usage", map[string]any{"by": []any{"project"}}},
	} {
		arguments := make(map[string]any, len(common)+len(test.args))
		for key, value := range common {
			arguments[key] = value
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
