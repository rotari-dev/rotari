package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	defaultCLIMaxLines = 40
	maxCLIMaxLines     = 400
	maxCLIOutputBytes  = 64 * 1024
)

// CLIInvocation is one typed MCP request translated to a rotari command.
type CLIInvocation struct {
	CWD      string
	Args     []string
	Mutating bool
}

// CLIResult is the bounded output of the invoked CLI process.
type CLIResult struct {
	ExitCode        int
	Stdout          string
	Stderr          string
	StdoutBytes     int64
	StderrBytes     int64
	StdoutLines     int
	StderrLines     int
	StdoutTruncated bool
	StderrTruncated bool
}

type cliCommonInput struct {
	CWD      string `json:"cwd" jsonschema:"absolute working directory on the MCP server host"`
	Project  string `json:"project,omitempty" jsonschema:"project name"`
	BaseDir  string `json:"basedir,omitempty" jsonschema:"state directory on the MCP server host"`
	Format   string `json:"format,omitempty" jsonschema:"text by default, or json"`
	MaxLines int    `json:"max_lines,omitempty" jsonschema:"maximum text lines to return, 1 to 400 (default 40)"`
}

type addToolInput struct {
	cliCommonInput
	Command           []string `json:"command" jsonschema:"argv words, passed directly without a shell"`
	Env               []string `json:"env,omitempty" jsonschema:"One job environment entry per array element, in KEY=VALUE form"`
	Executor          string   `json:"executor,omitempty"`
	ExecutorOptions   []string `json:"executor_options,omitempty" jsonschema:"executor options; each value maps to one --executor-option"`
	JobName           string   `json:"job_name,omitempty"`
	Tags              []string `json:"tags,omitempty" jsonschema:"One job tag per array element, in KEY=VALUE form"`
	RequireWritten    []string `json:"require_written,omitempty"`
	ExpectWritten     []string `json:"expect_written,omitempty"`
	DependsOn         []string `json:"depends_on,omitempty"`
	DependsOnFinished []string `json:"depends_on_finished,omitempty"`
	Stage             string   `json:"stage,omitempty"`
	WorkingDirectory  string   `json:"working_directory,omitempty"`
	Timeout           string   `json:"timeout,omitempty"`
	Retry             int      `json:"retry,omitempty"`
	Array             string   `json:"array,omitempty"`
	DryRun            bool     `json:"dry_run,omitempty"`
	IfRevision        string   `json:"if_revision,omitempty"`
}

type runToolInput struct {
	cliCommonInput
	RunName          string   `json:"run_name,omitempty"`
	Note             string   `json:"note,omitempty"`
	Actor            string   `json:"actor,omitempty"`
	SlurmConcurrency int      `json:"slurm_concurrency,omitempty"`
	BatchConcurrency int      `json:"batch_concurrency,omitempty"`
	LocalConcurrency int      `json:"local_concurrency,omitempty"`
	Executor         string   `json:"executor,omitempty"`
	ExecutorOptions  []string `json:"executor_options,omitempty"`
	SlurmOptions     []string `json:"slurm_options,omitempty"`
	Stage            string   `json:"stage,omitempty"`
	JobIDs           []string `json:"job_ids,omitempty"`
	JobName          string   `json:"job_name,omitempty"`
	DryRun           bool     `json:"dry_run,omitempty"`
	IfRevision       string   `json:"if_revision,omitempty"`
}

type retryToolInput struct {
	runToolInput
	RunID      string `json:"run_id,omitempty"`
	Failed     bool   `json:"failed,omitempty"`
	Unfinished bool   `json:"unfinished,omitempty"`
}

type statusToolInput struct {
	cliCommonInput
	RunID string `json:"run_id,omitempty"`
}

type showToolInput struct {
	cliCommonInput
	Selector   string `json:"selector,omitempty" jsonschema:"project, run ID, job ID, or attempt ID"`
	RunID      string `json:"run_id,omitempty"`
	JobID      string `json:"job_id,omitempty"`
	Failed     bool   `json:"failed,omitempty"`
	Unfinished bool   `json:"unfinished,omitempty"`
	Success    bool   `json:"success,omitempty"`
	Stage      string `json:"stage,omitempty"`
	Logs       bool   `json:"logs,omitempty"`
	FailedLogs bool   `json:"failed_logs,omitempty"`
	Tail       int    `json:"tail,omitempty"`
	Report     bool   `json:"report,omitempty"`
}

type cancelToolInput struct {
	cliCommonInput
	RunID    string    `json:"run_id" jsonschema:"active run ID; without job selectors cancel the whole run"`
	JobIDs   *[]string `json:"job_ids,omitempty" jsonschema:"specific job or attempt IDs; omitted means the entire run"`
	JobNames []string  `json:"job_names,omitempty"`
	Stage    string    `json:"stage,omitempty"`
}

type unlockToolInput struct {
	cliCommonInput
	RunID         string `json:"run_id,omitempty"`
	AssumeStopped bool   `json:"assume_stopped,omitempty"`
	DryRun        bool   `json:"dry_run,omitempty"`
}

type usageToolInput struct {
	cliCommonInput
	RunID    string   `json:"run_id,omitempty" jsonschema:"count only this run of project, which is then required; without since, the whole run"`
	By       []string `json:"by" jsonschema:"one or more group keys, each once: project, script, stage, job-name, run-id, job-id, or a job tag's KEY; any other name is read as a tag key, and jobs without that tag are grouped as (none) with a warning"`
	Since    string   `json:"since,omitempty" jsonschema:"count attempts started within this window, such as 24h or 7d (default 30d)"`
	Estimate bool     `json:"estimate,omitempty" jsonschema:"add each script's historical duration estimate; by must be exactly script"`
	Attempts bool     `json:"attempts,omitempty" jsonschema:"also list each group's attempts"`
	Success  bool     `json:"success,omitempty" jsonschema:"count only successful attempts"`
}

// NewCLIServer creates the CLI-shaped tool profile served over the resident
// socket. It invokes the installed CLI instead of duplicating its behavior.
func NewCLIServer(masterDir string, options Options) *mcpsdk.Server {
	server := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "rotari", Version: "0.1.0"}, &mcpsdk.ServerOptions{
		Instructions: "These tools invoke rotari commands on the MCP server host, in the supplied absolute cwd. Jobs inherit the server's environment, not the connecting client's: pass every variable a job needs in add's env, and read the warnings add returns before calling run. add uses the configured executor, local by default, which runs the job on this server host; pass executor slurm (with executor_options) to run it on the cluster. run keeps at most 8 scheduler jobs at once by default; raise it with slurm_concurrency or batch_concurrency. The same user who can connect to this socket can run arbitrary commands as that user. Run and retry always start asynchronously and return a run_id; inspect status or show before repeating a call whose response was lost. To see why a job failed, call show with the run_id, failed_logs and tail.",
	})
	run := func(ctx context.Context, input cliCommonInput, command string, flags []string, mutating bool) cliCallOutput {
		input = normalizedCLIInput(input)
		return invokeCLITool(ctx, options.RunCLI, input, command, flags, mutating)
	}
	addCLITool(server, "add", "Add one job to a project's queue. command is argv, never a shell string. Returns queued IDs, CLI warnings and the new revision.", addToolInput{}, func(ctx context.Context, input addToolInput) cliCallOutput {
		if len(input.Command) == 0 {
			return cliInputError("command must contain at least one argv element")
		}
		if input.Project == "" {
			return cliInputError("project is required")
		}
		flags := appendCommonFlags(input.cliCommonInput, false)
		flags = append(flags, "--json")
		appendStringFlag(&flags, "executor", input.Executor)
		appendRepeatedFlags(&flags, "executor-option", input.ExecutorOptions)
		appendRepeatedFlags(&flags, "env", input.Env)
		appendStringFlag(&flags, "job-name", input.JobName)
		appendRepeatedFlags(&flags, "tag", input.Tags)
		appendRepeatedFlags(&flags, "require-written", input.RequireWritten)
		appendRepeatedFlags(&flags, "expect-written", input.ExpectWritten)
		appendRepeatedFlags(&flags, "depends-on", input.DependsOn)
		appendRepeatedFlags(&flags, "depends-on-finished", input.DependsOnFinished)
		appendStringFlag(&flags, "stage", input.Stage)
		appendStringFlag(&flags, "working-directory", input.WorkingDirectory)
		appendStringFlag(&flags, "timeout", input.Timeout)
		appendIntFlag(&flags, "retry", input.Retry)
		appendStringFlag(&flags, "array", input.Array)
		if input.DryRun {
			flags = append(flags, "--dry-run")
		}
		appendStringFlag(&flags, "if-revision", input.IfRevision)
		flags = append(flags, "--")
		flags = append(flags, input.Command...)
		return run(ctx, input.cliCommonInput, "add", flags, !input.DryRun)
	})
	addCLITool(server, "run", "Start the queued run asynchronously on the MCP server host and return its run_id immediately. Use status or show to follow it.", runToolInput{}, func(ctx context.Context, input runToolInput) cliCallOutput {
		if input.Project == "" {
			return cliInputError("project is required")
		}
		if input.Actor == "" {
			input.Actor = options.Actor
		}
		return run(ctx, input.cliCommonInput, "run", runFlags(input), !input.DryRun)
	})
	addCLITool(server, "retry", "Retry selected jobs asynchronously on the MCP server host and return the new run_id immediately.", retryToolInput{}, func(ctx context.Context, input retryToolInput) cliCallOutput {
		if input.Project == "" {
			return cliInputError("project is required")
		}
		if input.Actor == "" {
			input.Actor = options.Actor
		}
		flags := runFlags(input.runToolInput)
		appendStringFlag(&flags, "run-id", input.RunID)
		if input.Failed {
			flags = append(flags, "--failed")
		}
		if input.Unfinished {
			flags = append(flags, "--unfinished")
		}
		return run(ctx, input.cliCommonInput, "retry", flags, !input.DryRun)
	})
	addCLITool(server, "status", "List run states, optionally filtered to one exact run_id.", statusToolInput{}, func(ctx context.Context, input statusToolInput) cliCallOutput {
		if err := validateCLIInput(input.cliCommonInput); err != nil {
			return cliInputError(err.Error())
		}
		flags := appendCommonFlags(input.cliCommonInput, false)
		flags = append(flags, "--json")
		output := run(ctx, input.cliCommonInput, "status", flags, false)
		return filterStatus(output, input.RunID, normalizedCLIInput(input.cliCommonInput))
	})
	addCLITool(server, "show", "Show a project, run, job or attempt. Use selector for an exact run/job/attempt ID; no pager is used.", showToolInput{}, func(ctx context.Context, input showToolInput) cliCallOutput {
		flags := appendCommonFlags(input.cliCommonInput, false)
		appendStringFlag(&flags, "run-id", input.RunID)
		appendStringFlag(&flags, "job-id", input.JobID)
		for _, option := range []struct {
			name    string
			enabled bool
		}{{"failed", input.Failed}, {"unfinished", input.Unfinished}, {"success", input.Success}, {"logs", input.Logs}, {"failed-logs", input.FailedLogs}, {"report", input.Report}} {
			if option.enabled {
				flags = append(flags, "--"+option.name)
			}
		}
		appendStringFlag(&flags, "stage", input.Stage)
		appendIntFlag(&flags, "tail", input.Tail)
		flags = append(flags, "--no-pager")
		if input.Format == "json" {
			flags = append(flags, "--json")
		}
		if input.Selector != "" {
			flags = append(flags, input.Selector)
		}
		return run(ctx, input.cliCommonInput, "show", flags, false)
	})
	addCLITool(server, "cancel", "Cancel the named active run or selected jobs. The tool call confirms cancellation; success means accepted, not that jobs have exited.", cancelToolInput{}, func(ctx context.Context, input cancelToolInput) cliCallOutput {
		if input.RunID == "" {
			return cliInputError("run_id is required")
		}
		if input.JobIDs != nil && (len(*input.JobIDs) == 0 || len(input.JobNames) > 0 || input.Stage != "") {
			return cliInputError("job_ids must be nonempty and cannot be combined with job_names or stage")
		}
		flags := appendCommonFlags(input.cliCommonInput, false)
		flags = append(flags, "--yes")
		appendRepeatedFlags(&flags, "job-name", input.JobNames)
		appendStringFlag(&flags, "stage", input.Stage)
		flags = append(flags, input.RunID)
		if input.JobIDs != nil {
			flags = append(flags, *input.JobIDs...)
		}
		output := run(ctx, input.cliCommonInput, "cancel", flags, true)
		if input.Format == "json" {
			message, _ := output["text"].(string)
			if result, ok := output["result"].(map[string]any); ok {
				message, _ = result["message"].(string)
			}
			output["result"] = map[string]any{"run_id": input.RunID, "accepted": output["exit_code"] == 0, "message": strings.TrimSpace(message)}
			output["run_id"] = input.RunID
		}
		return output
	})
	addCLITool(server, "unlock", "Recover an interrupted run. It keeps rotari's coordinator ownership and managed-execution checks; assume_stopped is an explicit user attestation.", unlockToolInput{}, func(ctx context.Context, input unlockToolInput) cliCallOutput {
		flags := appendCommonFlags(input.cliCommonInput, false)
		appendStringFlag(&flags, "run-id", input.RunID)
		if input.AssumeStopped {
			flags = append(flags, "--assume-stopped")
		}
		if input.DryRun {
			flags = append(flags, "--dry-run")
		}
		if input.Format == "json" {
			flags = append(flags, "--json")
		}
		return run(ctx, input.cliCommonInput, "unlock", flags, !input.DryRun)
	})
	addCLITool(server, "usage", "Summarize resource use grouped by the by keys, such as [\"run-id\"]; run_id filters one project's whole run when since is omitted.", usageToolInput{}, func(ctx context.Context, input usageToolInput) cliCallOutput {
		if input.RunID != "" && input.Project == "" {
			return cliInputError("project is required when run_id is set")
		}
		flags := appendCommonFlags(input.cliCommonInput, false)
		appendStringFlag(&flags, "run-id", input.RunID)
		appendStringFlag(&flags, "since", input.Since)
		appendRepeatedFlags(&flags, "by", input.By)
		for _, option := range []struct {
			name    string
			enabled bool
		}{{"estimate", input.Estimate}, {"attempts", input.Attempts}, {"success", input.Success}} {
			if option.enabled {
				flags = append(flags, "--"+option.name)
			}
		}
		if input.Format == "json" {
			flags = append(flags, "--json")
		}
		return run(ctx, input.cliCommonInput, "usage", flags, false)
	})
	return server
}

type cliCallOutput map[string]any

func addCLITool[In any](server *mcpsdk.Server, name, description string, _ In, handle func(context.Context, In) cliCallOutput) {
	mcpsdk.AddTool(server, &mcpsdk.Tool{Name: name, Description: description}, func(ctx context.Context, request *mcpsdk.CallToolRequest, input In) (*mcpsdk.CallToolResult, cliCallOutput, error) {
		started := time.Now()
		output := handle(ctx, input)
		client := ""
		if request.Session != nil {
			if initialize := request.Session.InitializeParams(); initialize != nil && initialize.ClientInfo != nil {
				client = initialize.ClientInfo.Name
			}
		}
		runID, _ := output["run_id"].(string)
		exitCode, _ := output["exit_code"].(int)
		log.Printf("MCP tool call client=%q tool=%q run_id=%q exit_code=%d duration=%s", client, name, runID, exitCode, time.Since(started))
		encoded, err := json.Marshal(output)
		if err != nil {
			return &mcpsdk.CallToolResult{
				IsError: true, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: "encode CLI tool result: " + err.Error()}},
				StructuredContent: map[string]any{"exit_code": 1, "error": err.Error()},
			}, cliCallOutput{"exit_code": 1, "error": err.Error()}, nil
		}
		isError := output["exit_code"] != 0
		// The text content carries the error too, so a client that reads
		// only the text still learns why the call failed.
		message, _ := output["error"].(string)
		text, ok := output["text"].(string)
		switch {
		case ok && message != "" && !strings.Contains(text, message):
			if text != "" && !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			text += message
		case !ok && output["format"] == "text" && message != "":
			text = message
		case !ok:
			text = string(encoded)
		}
		return &mcpsdk.CallToolResult{IsError: isError, Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: text}}, StructuredContent: map[string]any(output)}, output, nil
	})
}

func invokeCLITool(ctx context.Context, invoke func(context.Context, CLIInvocation) (CLIResult, error), input cliCommonInput, command string, args []string, mutating bool) cliCallOutput {
	if err := validateCLIInput(input); err != nil {
		return cliInputError(err.Error())
	}
	if invoke == nil {
		return cliInputError("this MCP server cannot invoke rotari CLI commands")
	}
	if input.Format == "" {
		input.Format = "text"
	}
	if input.MaxLines == 0 {
		input.MaxLines = defaultCLIMaxLines
	}
	callCtx := ctx
	cancel := func() {}
	if mutating {
		callCtx = context.Background()
	}
	callCtx, cancel = context.WithTimeout(callCtx, 120*time.Second)
	defer cancel()
	result, err := invoke(callCtx, CLIInvocation{CWD: input.CWD, Args: append([]string{command}, args...), Mutating: mutating})
	if err != nil {
		if mutating && errors.Is(err, context.DeadlineExceeded) {
			return cliCallOutput{
				"format": input.Format, "exit_code": 4, "is_error": true, "outcome": "unknown",
				"error":    "the CLI timed out after dispatch; inspect status or show before retrying",
				"warnings": []string{},
			}
		}
		return cliInputError(err.Error())
	}
	if result.StdoutBytes == 0 {
		result.StdoutBytes = int64(len(result.Stdout))
	}
	if result.StderrBytes == 0 {
		result.StderrBytes = int64(len(result.Stderr))
	}
	if result.StdoutLines == 0 && result.Stdout != "" {
		result.StdoutLines = strings.Count(result.Stdout, "\n")
		if !strings.HasSuffix(result.Stdout, "\n") {
			result.StdoutLines++
		}
	}
	if result.StderrLines == 0 && result.Stderr != "" {
		result.StderrLines = strings.Count(result.Stderr, "\n")
		if !strings.HasSuffix(result.Stderr, "\n") {
			result.StderrLines++
		}
	}
	jsonOutput := hasFlag(args, "--json")
	warnings, diagnostics := cliDiagnostics(result.Stderr)
	output := cliCallOutput{
		"format": input.Format, "exit_code": result.ExitCode,
		"warnings": warnings, "diagnostics": diagnostics,
	}
	totalBytes := result.StdoutBytes + result.StderrBytes
	totalLines := result.StdoutLines + result.StderrLines
	if jsonOutput {
		var decoded any
		if result.StdoutTruncated || result.StdoutBytes > maxCLIOutputBytes {
			output["truncated"] = true
			output["total_bytes"] = totalBytes
			output["total_lines"] = totalLines
			output["narrow_with"] = cliNarrowHint(command)
			if command == "run" || command == "retry" {
				if runID := extractTopLevelString(result.Stdout, "run_id"); runID != "" {
					output["run_id"] = runID
					output["outcome"] = "accepted"
				} else if mutating {
					output["exit_code"] = 4
					output["is_error"] = true
					output["outcome"] = "unknown"
					output["error"] = "the run was dispatched but its run_id was not present in the bounded response; inspect status before retrying"
				}
			} else if command == "add" && mutating {
				output["exit_code"] = 4
				output["is_error"] = true
				output["outcome"] = "unknown"
				output["error"] = "the write may have completed but its identifiers were not present in the bounded response; inspect the project before retrying"
			}
		} else if err := json.Unmarshal([]byte(result.Stdout), &decoded); err != nil {
			output["exit_code"] = 1
			output["error"] = fmt.Sprintf("rotari %s returned invalid JSON: %v", command, err)
		} else {
			output["result"] = decoded
			if object, ok := decoded.(map[string]any); ok {
				if runID, ok := object["run_id"].(string); ok {
					output["run_id"] = runID
				}
				if commandWarnings, ok := object["warnings"].([]any); ok {
					output["warnings"] = mergeWarnings(warnings, commandWarnings)
				}
			}
		}
	}
	if input.Format == "json" {
		if !jsonOutput && command == "cancel" {
			output["result"] = map[string]any{"message": strings.TrimSpace(result.Stdout), "accepted": result.ExitCode == 0}
		} else if output["result"] == nil {
			output["exit_code"] = 1
			output["error"] = fmt.Sprintf("rotari %s did not return JSON output", command)
		}
	} else if jsonOutput {
		text := renderCLIJSON(command, output["result"])
		if (command == "run" || command == "retry") && output["run_id"] != nil {
			text = fmt.Sprintf("Run accepted: %s (details truncated)", output["run_id"])
		} else if output["outcome"] == "unknown" {
			text, _ = output["error"].(string)
		} else if output["truncated"] == true && output["result"] == nil {
			text = fmt.Sprintf("%s output exceeded the response limit (%d bytes); narrow with %s", command, totalBytes, cliNarrowHint(command))
		}
		if warnings, ok := output["warnings"].([]string); ok {
			for _, warning := range warnings {
				if text != "" {
					text += "\n"
				}
				text += warning
			}
		}
		lines := strings.Split(text, "\n")
		if len(lines) > input.MaxLines {
			total := len(lines)
			lines = append(lines[:input.MaxLines-1], fmt.Sprintf("%d lines omitted (%d total); narrow %s with %s", total-input.MaxLines+1, total, command, cliNarrowHint(command)))
			output["truncated"] = true
			output["total_lines"] = total
		}
		output["text"] = strings.Join(lines, "\n")
	} else {
		text, truncated := boundedCLIText(result, input.MaxLines, command)
		output["text"] = text
		output["truncated"] = truncated || result.StdoutTruncated || result.StderrTruncated
		if output["truncated"] == true {
			output["total_bytes"] = totalBytes
			output["total_lines"] = totalLines
			output["narrow_with"] = cliNarrowHint(command)
		}
	}
	if result.ExitCode != 0 {
		output["is_error"] = true
	}
	return output
}

func validateCLIInput(input cliCommonInput) error {
	if input.CWD == "" || !filepath.IsAbs(input.CWD) {
		return errors.New("cwd must be an absolute directory on the MCP server host")
	}
	if input.Format != "" && input.Format != "text" && input.Format != "json" {
		return errors.New("format must be text or json")
	}
	if input.MaxLines != 0 && (input.MaxLines < 1 || input.MaxLines > maxCLIMaxLines) {
		return fmt.Errorf("max_lines must be between 1 and %d", maxCLIMaxLines)
	}
	return nil
}

func appendCommonFlags(input cliCommonInput, includeFormat bool) []string {
	flags := make([]string, 0, 8)
	appendStringFlag(&flags, "basedir", input.BaseDir)
	appendStringFlag(&flags, "project-name", input.Project)
	if includeFormat && input.Format == "json" {
		flags = append(flags, "--json")
	}
	return flags
}

func appendStringFlag(flags *[]string, name, value string) {
	if value == "" {
		return
	}
	*flags = append(*flags, "--"+name, value)
}

func appendRepeatedFlags(flags *[]string, name string, values []string) {
	for _, value := range values {
		*flags = append(*flags, "--"+name, value)
	}
}

func appendIntFlag(flags *[]string, name string, value int) {
	if value != 0 {
		*flags = append(*flags, "--"+name, fmt.Sprint(value))
	}
}

func runFlags(input runToolInput) []string {
	flags := appendCommonFlags(input.cliCommonInput, false)
	appendStringFlag(&flags, "run-name", input.RunName)
	appendStringFlag(&flags, "note", input.Note)
	appendStringFlag(&flags, "actor", input.Actor)
	appendIntFlag(&flags, "slurm-concurrency", input.SlurmConcurrency)
	appendIntFlag(&flags, "batch-concurrency", input.BatchConcurrency)
	appendIntFlag(&flags, "local-concurrency", input.LocalConcurrency)
	appendStringFlag(&flags, "executor", input.Executor)
	appendRepeatedFlags(&flags, "executor-option", input.ExecutorOptions)
	appendRepeatedFlags(&flags, "slurm-options", input.SlurmOptions)
	appendStringFlag(&flags, "stage", input.Stage)
	appendRepeatedFlags(&flags, "job-id", input.JobIDs)
	appendStringFlag(&flags, "job-name", input.JobName)
	if input.DryRun {
		flags = append(flags, "--dry-run")
	} else {
		flags = append(flags, "--async")
	}
	if input.IfRevision != "" {
		appendStringFlag(&flags, "if-revision", input.IfRevision)
	}
	flags = append(flags, "--json")
	return flags
}

func cliDiagnostics(stderr string) ([]string, []string) {
	warnings, diagnostics := []string{}, []string{}
	for _, line := range strings.Split(strings.TrimSpace(stderr), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(line), "warning:") {
			warnings = append(warnings, line)
		} else {
			diagnostics = append(diagnostics, line)
		}
	}
	return warnings, diagnostics
}

func mergeWarnings(stderrWarnings []string, jsonWarnings []any) []string {
	merged := append([]string(nil), stderrWarnings...)
	seen := make(map[string]bool, len(merged))
	for _, warning := range merged {
		seen[warning] = true
	}
	for _, warning := range jsonWarnings {
		if text, ok := warning.(string); ok && !seen[text] {
			merged = append(merged, text)
			seen[text] = true
		}
	}
	return merged
}

func boundedCLIText(result CLIResult, maxLines int, command string) (string, bool) {
	lines := make([]string, 0, maxLines+1)
	appendLines := func(value string) {
		for _, line := range strings.Split(strings.TrimSuffix(value, "\n"), "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
	}
	appendLines(result.Stderr)
	appendLines(result.Stdout)
	total := result.StderrLines + result.StdoutLines
	if total == 0 && len(lines) == 0 {
		return "", false
	}
	truncated := result.StdoutTruncated || result.StderrTruncated || total > maxLines
	if !truncated && len(lines) <= maxLines {
		return strings.Join(lines, "\n"), false
	}
	if len(lines) > maxLines-1 {
		lines = lines[:maxLines-1]
	}
	omitted := total - len(lines)
	if omitted < 0 {
		omitted = 0
	}
	lines = append(lines, fmt.Sprintf("%d lines omitted (%d total); narrow %s with %s", omitted, total, command, cliNarrowHint(command)))
	return strings.Join(lines, "\n"), true
}

func cliNarrowHint(command string) string {
	switch command {
	case "show":
		return "selector, run_id, job_id, failed, stage or tail"
	case "status":
		return "project or run_id"
	case "usage":
		return "project, run_id, by or since"
	default:
		return "project or selector; inspect the operation before retrying"
	}
}

func filterStatus(output cliCallOutput, runID string, input cliCommonInput) cliCallOutput {
	if output["exit_code"] != 0 {
		return output
	}
	if output["truncated"] == true {
		if input.Format == "text" {
			output["text"] = fmt.Sprintf("status output exceeded the response limit (%v bytes); narrow status with project or run_id", output["total_bytes"])
		}
		return output
	}
	result, ok := output["result"].(map[string]any)
	if !ok {
		return cliInputError("rotari status returned an unexpected JSON shape")
	}
	runs, ok := result["runs"].([]any)
	if !ok {
		return cliInputError("rotari status returned no runs array")
	}
	selected := make([]any, 0, len(runs))
	for _, item := range runs {
		row, ok := item.(map[string]any)
		if ok && (runID == "" || row["run_id"] == runID) {
			selected = append(selected, row)
		}
	}
	if len(selected) == 0 && runID != "" {
		output["exit_code"] = 1
		output["is_error"] = true
		output["error"] = fmt.Sprintf("run %q was not found in rotari status", runID)
		return output
	}
	result["runs"] = selected
	output["result"] = result
	if input.Format == "json" {
		return output
	}
	lines := []string{"PROJECT\tRUN ID\tSTATE"}
	for _, item := range selected {
		row := item.(map[string]any)
		project, _ := row["project"].(string)
		id, _ := row["run_id"].(string)
		state, _ := row["state"].(string)
		lines = append(lines, fmt.Sprintf("%s\t%s\t%s", project, id, state))
	}
	maxLines := input.MaxLines
	if maxLines == 0 {
		maxLines = defaultCLIMaxLines
	}
	if len(lines) > maxLines {
		omitted := len(lines) - (maxLines - 1)
		lines = append(lines[:maxLines-1], fmt.Sprintf("%d lines omitted (%d total); narrow status with project or run_id", omitted, len(lines)))
		output["truncated"] = true
	} else {
		output["truncated"] = false
	}
	output["text"] = strings.Join(lines, "\n")
	return output
}

func normalizedCLIInput(input cliCommonInput) cliCommonInput {
	if input.Format == "" {
		input.Format = "text"
	}
	if input.MaxLines == 0 {
		input.MaxLines = defaultCLIMaxLines
	}
	return input
}

func hasFlag(args []string, flag string) bool {
	for _, arg := range args {
		if arg == flag {
			return true
		}
	}
	return false
}

func extractTopLevelString(data string, key string) string {
	decoder := json.NewDecoder(strings.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return ""
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return ""
		}
		name, ok := token.(string)
		if !ok {
			return ""
		}
		if name == key {
			var value string
			if decoder.Decode(&value) == nil {
				return value
			}
			return ""
		}
		var ignored json.RawMessage
		if err := decoder.Decode(&ignored); err != nil {
			return ""
		}
	}
	return ""
}

func renderCLIJSON(command string, result any) string {
	object, _ := result.(map[string]any)
	switch command {
	case "run", "retry":
		runID, _ := object["run_id"].(string)
		state, _ := object["state"].(string)
		if runID != "" {
			return fmt.Sprintf("Run accepted: %s (%s)", runID, state)
		}
	case "add":
		ids, _ := object["job_ids"].([]any)
		if len(ids) > 0 {
			values := make([]string, 0, len(ids))
			for _, id := range ids {
				values = append(values, fmt.Sprint(id))
			}
			return "Added job IDs: " + strings.Join(values, ", ")
		}
	case "status":
		return ""
	}
	if result == nil {
		return ""
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		return "rotari returned JSON output"
	}
	return string(encoded)
}

func cliInputError(message string) cliCallOutput {
	return cliCallOutput{"format": "text", "exit_code": 1, "is_error": true, "error": message, "warnings": []string{}}
}
