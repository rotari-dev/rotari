package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/projectrun"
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
	// StdoutTail is the end of stdout, kept when StdoutTruncated, so log
	// output can show its last lines.
	StdoutTail      string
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
	Profile           string   `json:"profile,omitempty" jsonschema:"executor profile, a [profiles.NAME] table of the config files: the job gets its executor and executor options, followed by any executor_options; not with executor"`
	JobName           string   `json:"job_name,omitempty"`
	Tags              []string `json:"tags,omitempty" jsonschema:"One job tag per array element, in KEY=VALUE form"`
	RequireWritten    []string `json:"require_written,omitempty"`
	ExpectWritten     []string `json:"expect_written,omitempty"`
	RequireReadable   []string `json:"require_readable,omitempty" jsonschema:"paths, absolute or relative to the working directory and taken literally, that must be readable on the node before the command starts; each maps to one --require-readable"`
	RequireGPUs       *int     `json:"require_gpus,omitempty" jsonschema:"GPUs the job's process must be able to use on its node, checked by rotari probe before the command starts; maps to --require-gpus"`
	RequireFree       []string `json:"require_free,omitempty" jsonschema:"entries in DIR=SIZE form, such as /scratch=50G, each a directory that must be writable with that much free space on the node before the command starts; each maps to one --require-free"`
	DependsOn         []string `json:"depends_on,omitempty" jsonschema:"prerequisites that must succeed first: job, stage, array, or matrix names, or job IDs such as those an earlier add returned"`
	DependsOnFinished []string `json:"depends_on_finished,omitempty" jsonschema:"prerequisites, by name or job ID, that must finish first, whatever their result"`
	Stage             string   `json:"stage,omitempty"`
	WorkingDirectory  string   `json:"working_directory,omitempty"`
	Timeout           string   `json:"timeout,omitempty"`
	PendingLimit      string   `json:"pending_limit,omitempty" jsonschema:"cancel the job if the scheduler has not started it this long after rotari submitted it, such as 30m; slurm, pbs, lsf, sge, and condor only; maps to --pending-limit"`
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
	TotalConcurrency int      `json:"total_concurrency,omitempty" jsonschema:"most jobs of this run running at once, on any executor"`
	TagConcurrency   []string `json:"tag_concurrency,omitempty" jsonschema:"limits in KEY=N form: most jobs of this run running at once per value of tag KEY; to count the jobs of every run of the project or basedir, set tag.KEY in the config table [concurrency.project] or [concurrency.basedir] instead"`
	Executor         string   `json:"executor,omitempty"`
	ExecutorOptions  []string `json:"executor_options,omitempty"`
	SlurmOptions     []string `json:"slurm_options,omitempty"`
	Stage            string   `json:"stage,omitempty"`
	JobIDs           []string `json:"job_ids,omitempty"`
	JobName          string   `json:"job_name,omitempty"`
	WatchDirs        []string `json:"watch_dirs,omitempty" jsonschema:"directories, absolute or relative to each job's working directory (by default cwd), in which each attempt's written files are recorded, as --watch-dir does; require_written and expect_written need none"`
	DryRun           bool     `json:"dry_run,omitempty"`
	IfRevision       string   `json:"if_revision,omitempty"`
}

type retryToolInput struct {
	runToolInput
	RunID              string `json:"run_id,omitempty"`
	UseResubmitOptions bool   `json:"use_resubmit_options,omitempty" jsonschema:"reuse each executed job's additional resubmit options from the saved run, not the next queue"`
	Failed             bool   `json:"failed,omitempty"`
	Unfinished         bool   `json:"unfinished,omitempty"`
}

type continueToolInput struct {
	cliCommonInput
	RunID                   string `json:"run_id,omitempty" jsonschema:"interrupted run ID; omit only for a project with one interrupted run"`
	DryRun                  bool   `json:"dry_run,omitempty" jsonschema:"preview the takeover without changing the run; check allowed before applying"`
	AssumeStopped           bool   `json:"assume_stopped,omitempty" jsonschema:"attest that an unverifiable coordinator has stopped; never overrides a live coordinator"`
	AcceptEnvironmentChange bool   `json:"accept_environment_change,omitempty" jsonschema:"accept the environment differences named in the preview for newly dispatched jobs"`
}

type changeToolInput struct {
	CWD                 string   `json:"cwd" jsonschema:"absolute working directory on the MCP server host"`
	Project             string   `json:"project" jsonschema:"project name"`
	BaseDir             string   `json:"basedir,omitempty" jsonschema:"state directory on the MCP server host"`
	MaxLines            int      `json:"max_lines,omitempty" jsonschema:"maximum text lines to return, 1 to 400 (default 40)"`
	JobID               string   `json:"job_id,omitempty" jsonschema:"one exact queued job ID; give this or job_name"`
	JobName             string   `json:"job_name,omitempty" jsonschema:"queued job name, instead of job_id; job names need not be unique, so this edits every queued job of that name, which the response lists"`
	SetEnv              []string `json:"set_env,omitempty" jsonschema:"environment keys to add or replace as KEY=VALUE; other keys are kept, values are not returned"`
	ClearRequireWritten bool     `json:"clear_require_written,omitempty" jsonschema:"request clearing this job's required-written outputs"`
	SetExecutorOptions  []string `json:"set_executor_options,omitempty" jsonschema:"executor options to set, each one --NAME=VALUE word such as --mem=56G: each of the job's own options giving --NAME a value is replaced, others are kept, and the option is appended when none does; refused for a job without executor options of its own"`
	RequireGPUs         *int     `json:"require_gpus,omitempty" jsonschema:"replace the GPU count rotari probe checks on the node before the job's command starts; maps to --require-gpus"`
	ClearRequireGPUs    bool     `json:"clear_require_gpus,omitempty" jsonschema:"remove the GPU count checked before the job's command starts"`
	RequireFree         []string `json:"require_free,omitempty" jsonschema:"replace the directories and free space checked on the node before the job's command starts, in DIR=SIZE form such as /scratch=50G; each maps to one --require-free"`
	ClearRequireFree    bool     `json:"clear_require_free,omitempty" jsonschema:"remove the free space checked before the job's command starts"`
	Timeout             string   `json:"timeout,omitempty" jsonschema:"replace the job timeout, such as 90m or 2h"`
	PendingLimit        string   `json:"pending_limit,omitempty" jsonschema:"replace the job's pending limit, such as 30m; maps to --pending-limit"`
	RestoreRunID        string   `json:"restore_run_id,omitempty" jsonschema:"explicitly restore this run's queue before editing; this replaces the next queue, not just this job"`
	DryRun              bool     `json:"dry_run,omitempty" jsonschema:"preview without changing the queue"`
	IfRevision          string   `json:"if_revision,omitempty" jsonschema:"apply only at the revision returned by the preview"`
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
	JobName    string `json:"job_name,omitempty" jsonschema:"job name, instead of job_id; with run_id, the job of that name in that run"`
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
	DryRun        bool   `json:"dry_run,omitempty" jsonschema:"change nothing; report whether unlock may recover the run, whether it would finalize or release it, and the evidence about its coordinator and jobs; call it before unlocking"`
}

type noteToolInput struct {
	cliCommonInput
	RunID     string `json:"run_id,omitempty" jsonschema:"exact run ID to add the note to; give this or attempt_id"`
	AttemptID string `json:"attempt_id,omitempty" jsonschema:"exact attempt ID (att_...) to add the note to one job's attempt; give this or run_id"`
	Text      string `json:"text" jsonschema:"the note, kept as given (newlines too) and shown by show and lineage; Markdown in reports"`
}

// The sticky-note tools always return JSON, which holds the IDs that
// stickies_append needs, so their inputs have no format or max_lines.
type stickiesListToolInput struct {
	CWD         string `json:"cwd" jsonschema:"absolute working directory on the MCP server host"`
	BaseDir     string `json:"basedir,omitempty" jsonschema:"state directory on the MCP server host; not with all_basedirs"`
	Page        string `json:"page,omitempty" jsonschema:"list only this Web UI page's notes, such as /, project/NAME, or project/NAME/run/RUN_ID"`
	Search      string `json:"search,omitempty" jsonschema:"list only notes whose text contains every word, ignoring case"`
	AllBaseDirs bool   `json:"all_basedirs,omitempty" jsonschema:"list the notes of every known state directory, as the Web UI's Stickies menu does"`
}

type stickiesAddToolInput struct {
	CWD     string `json:"cwd" jsonschema:"absolute working directory on the MCP server host"`
	BaseDir string `json:"basedir,omitempty" jsonschema:"state directory on the MCP server host"`
	Project string `json:"project,omitempty" jsonschema:"put the note on this project's page, project/NAME, when page is not given"`
	Page    string `json:"page,omitempty" jsonschema:"the Web UI page to put the note on, such as /, project/NAME, or project/NAME/run/RUN_ID; without it and project, /"`
	Notify  bool   `json:"notify,omitempty" jsonschema:"also put the note in the Web inbox and rotari notifications as an unread message"`
	Text    string `json:"text" jsonschema:"the note, kept as given (newlines too); at most 4000 characters"`
}

type stickiesAppendToolInput struct {
	CWD     string `json:"cwd" jsonschema:"absolute working directory on the MCP server host"`
	BaseDir string `json:"basedir,omitempty" jsonschema:"state directory on the MCP server host"`
	ID      string `json:"id" jsonschema:"the note's ID, from stickies_add or stickies_list"`
	Page    string `json:"page,omitempty" jsonschema:"look for the note only on this page; needed when the ID is on more than one page"`
	Text    string `json:"text" jsonschema:"text to add on a new line; the note may hold at most 4000 characters"`
}

type hostReportToolInput struct {
	cliCommonInput
	Since string `json:"since,omitempty" jsonschema:"count attempts last seen within this window, such as 24h or 30d (default 7d)"`
	All   bool   `json:"all,omitempty" jsonschema:"list every host in text output, not only the first 20; json always lists every host"`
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

// cliCall is one CLI-shaped tool call: the command's argv, whether it
// changes state, and whether its text is a log, whose end matters most.
type cliCall struct {
	command  string
	warnings []string
	// notices, when set, gives the default-environment warning once per
	// session for each project (MCP-20).
	notices  *sessionNotices
	args     *cliArguments
	mutating bool
	log      bool
}

// NewCLIServer creates the CLI-shaped tool profile served over the resident
// socket. It invokes the installed CLI instead of duplicating its behavior.
// options.CLICommand supplies the CLI's command definitions, against which
// every call's arguments are built.
func NewCLIServer(masterDir string, options Options) *mcpsdk.Server {
	server := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "rotari", Version: "0.1.0"}, &mcpsdk.ServerOptions{
		Instructions: "These tools invoke rotari commands on the MCP server host, in the supplied absolute cwd. Jobs default to NONE, not the connecting shell's environment. Check environment with dry_run before starting; ask the user to declare [environment] if needed. Read add's warnings. change edits one queued job, such as its environment, timeout, or one executor option like --mem=56G: preview with dry_run, then apply with if_revision from that preview; restore_run_id replaces the next queue, and retry the edited queue without run_id. add uses the configured executor, local by default, which runs the job on this server host; pass executor slurm (with executor_options) to run it on the cluster. run has no concurrency limit unless one is set: cap it with slurm_concurrency, batch_concurrency, or local_concurrency. The same user who can connect to this socket can run arbitrary commands as that user. Run, retry and continue start asynchronously and return a run_id; inspect status or show before repeating a call whose response was lost. For an interrupted run, preview continue with dry_run before considering unlock and retry. To see why a job failed, call show with the run_id, failed_logs and tail; log output keeps its last lines. Once you have read the results, leave what you concluded with note on the run or on one attempt; for a word to whoever opens a Web UI page next, use stickies_add, and check stickies_list for notes left for you.",
	})
	// arguments starts command's argv with the options every tool shares.
	arguments := func(command string, input cliCommonInput) *cliArguments {
		args := newCLIArguments(options.CLICommand, command)
		args.Value("basedir", input.BaseDir)
		args.Value("project-name", input.Project)
		return args
	}
	notices := newSessionNotices()
	run := func(ctx context.Context, input cliCommonInput, call cliCall) cliCallOutput {
		input = normalizedCLIInput(input)
		if call.command == "run" || call.command == "retry" || call.command == "continue" {
			call.warnings = options.RunWarnings
		}
		call.notices = notices
		return invokeCLITool(ctx, options.RunCLI, input, call)
	}
	addCLITool(server, "add", "Add one job to a project's queue. command is argv, never a shell string. Returns queued IDs, CLI warnings and the new revision.", addToolInput{}, func(ctx context.Context, input addToolInput) cliCallOutput {
		if len(input.Command) == 0 {
			return cliInputError("command must contain at least one argv element")
		}
		if input.Project == "" {
			return cliInputError("project is required")
		}
		args := arguments("add", input.cliCommonInput)
		args.Flag("json", true)
		args.Value("executor", input.Executor)
		args.Values("executor-option", input.ExecutorOptions)
		args.Value("profile", input.Profile)
		args.Values("env", input.Env)
		args.Value("job-name", input.JobName)
		args.Values("tag", input.Tags)
		args.Values("require-written", input.RequireWritten)
		args.Values("expect-written", input.ExpectWritten)
		args.Values("require-readable", input.RequireReadable)
		if input.RequireGPUs != nil {
			args.Value("require-gpus", strconv.Itoa(*input.RequireGPUs))
		}
		args.Values("require-free", input.RequireFree)
		args.Values("depends-on", input.DependsOn)
		args.Values("depends-on-finished", input.DependsOnFinished)
		args.Value("stage", input.Stage)
		args.Value("working-directory", input.WorkingDirectory)
		args.Value("timeout", input.Timeout)
		args.Value("pending-limit", input.PendingLimit)
		args.Number("retry", input.Retry)
		args.Value("array", input.Array)
		args.Flag("dry-run", input.DryRun)
		args.Value("if-revision", input.IfRevision)
		args.Positional(input.Command...)
		return run(ctx, input.cliCommonInput, cliCall{command: "add", args: args, mutating: !input.DryRun})
	})
	addCLITool(server, "change", "Edit one queued job, given by job_id, or the queued jobs named job_name. Preview with dry_run, then apply the same request with if_revision from that preview. set_env adds or replaces keys without returning values; clear_require_written requests clearing required outputs; set_executor_options sets single executor options such as --mem=56G, keeping the job's others; require_gpus and require_free replace what rotari probe checks on the node before the command, and clear_require_gpus and clear_require_free remove it; timeout replaces the job timeout, and pending_limit its pending limit. restore_run_id is explicit and replaces the next queue before editing; the response reports the replacement count. Retry the edited queue without run_id.", changeToolInput{}, func(ctx context.Context, input changeToolInput) cliCallOutput {
		common := cliCommonInput{CWD: input.CWD, Project: input.Project, BaseDir: input.BaseDir, MaxLines: input.MaxLines}
		if err := validateCLIInput(common); err != nil {
			return cliInputError(err.Error())
		}
		switch {
		case input.Project == "":
			return cliInputError("project is required")
		case (input.JobID == "") == (input.JobName == ""):
			return cliInputError("give exactly one of job_id or job_name")
		case len(input.SetEnv) == 0 && !input.ClearRequireWritten && len(input.SetExecutorOptions) == 0 && input.RequireGPUs == nil && !input.ClearRequireGPUs && len(input.RequireFree) == 0 && !input.ClearRequireFree && input.Timeout == "" && input.PendingLimit == "":
			return cliInputError("at least one of set_env, clear_require_written, set_executor_options, require_gpus, clear_require_gpus, require_free, clear_require_free, timeout, or pending_limit is required")
		case input.DryRun == (input.IfRevision != ""):
			return cliInputError("give exactly one of dry_run or if_revision")
		}
		args := arguments("change", common)
		args.Value("job-id", input.JobID)
		args.Value("job-name", input.JobName)
		args.Value("run-id", input.RestoreRunID)
		args.Values("set-env", input.SetEnv)
		args.Flag("clear-require-written", input.ClearRequireWritten)
		args.Values("set-executor-option", input.SetExecutorOptions)
		if input.RequireGPUs != nil {
			args.Value("require-gpus", strconv.Itoa(*input.RequireGPUs))
		}
		args.Flag("clear-require-gpus", input.ClearRequireGPUs)
		args.Values("require-free", input.RequireFree)
		args.Flag("clear-require-free", input.ClearRequireFree)
		args.Value("timeout", input.Timeout)
		args.Value("pending-limit", input.PendingLimit)
		args.Flag("dry-run", input.DryRun)
		args.Value("if-revision", input.IfRevision)
		invoker := func(ctx context.Context, invocation CLIInvocation) (CLIResult, error) {
			result, err := options.RunCLI(ctx, invocation)
			if err == nil && result.ExitCode == 0 {
				result = safeChangeCLIResult(result, input)
			}
			return result, err
		}
		return invokeCLITool(ctx, invoker, normalizedCLIInput(common), cliCall{command: "change", args: args, mutating: !input.DryRun})
	})
	addCLITool(server, "run", "Start the queued run asynchronously on the MCP server host and return its run_id immediately. Use status or show to follow it.", runToolInput{}, func(ctx context.Context, input runToolInput) cliCallOutput {
		if input.Project == "" {
			return cliInputError("project is required")
		}
		if input.Actor == "" {
			input.Actor = options.Actor
		}
		args := arguments("run", input.cliCommonInput)
		runArguments(args, input)
		return run(ctx, input.cliCommonInput, cliCall{command: "run", args: args, mutating: !input.DryRun})
	})
	addCLITool(server, "retry", "Retry selected jobs asynchronously on the MCP server host and return the new run_id immediately.", retryToolInput{}, func(ctx context.Context, input retryToolInput) cliCallOutput {
		if input.Project == "" {
			return cliInputError("project is required")
		}
		if input.Actor == "" {
			input.Actor = options.Actor
		}
		args := arguments("retry", input.cliCommonInput)
		runArguments(args, input.runToolInput)
		args.Value("run-id", input.RunID)
		args.Flag("use-resubmit-options", input.UseResubmitOptions)
		args.Flag("failed", input.Failed)
		args.Flag("unfinished", input.Unfinished)
		return run(ctx, input.cliCommonInput, cliCall{command: "retry", args: args, mutating: !input.DryRun})
	})
	addCLITool(server, "continue", "Continue an interrupted run asynchronously on the MCP server host, keeping its run_id and reattaching supported active jobs without resubmitting them. Preview with dry_run first. Give run_id or a project with one interrupted run.", continueToolInput{}, func(ctx context.Context, input continueToolInput) cliCallOutput {
		if input.RunID == "" && input.Project == "" {
			return cliInputError("run_id or project is required")
		}
		args := arguments("continue", input.cliCommonInput)
		args.Value("run-id", input.RunID)
		args.Flag("assume-stopped", input.AssumeStopped)
		args.Flag("accept-environment-change", input.AcceptEnvironmentChange)
		args.Flag("dry-run", input.DryRun)
		args.Flag("async", !input.DryRun)
		args.Flag("json", !input.DryRun || input.Format == "json")
		return run(ctx, input.cliCommonInput, cliCall{command: "continue", args: args, mutating: !input.DryRun})
	})
	addCLITool(server, "status", "List run states, optionally filtered to one exact run_id.", statusToolInput{}, func(ctx context.Context, input statusToolInput) cliCallOutput {
		if err := validateCLIInput(input.cliCommonInput); err != nil {
			return cliInputError(err.Error())
		}
		args := arguments("status", input.cliCommonInput)
		args.Flag("json", true)
		output := run(ctx, input.cliCommonInput, cliCall{command: "status", args: args})
		return filterStatus(output, input.RunID, normalizedCLIInput(input.cliCommonInput))
	})
	addCLITool(server, "show", "Show a project, run, job or attempt. Use selector for an exact run/job/attempt ID; no pager is used. With logs, failed_logs or tail, text keeps the output's last lines.", showToolInput{}, func(ctx context.Context, input showToolInput) cliCallOutput {
		args := arguments("show", input.cliCommonInput)
		args.Value("run-id", input.RunID)
		args.Value("job-id", input.JobID)
		args.Value("job-name", input.JobName)
		args.Flag("failed", input.Failed)
		args.Flag("unfinished", input.Unfinished)
		args.Flag("success", input.Success)
		args.Flag("logs", input.Logs)
		args.Flag("failed-logs", input.FailedLogs)
		args.Flag("report", input.Report)
		args.Value("stage", input.Stage)
		args.Number("tail", input.Tail)
		args.Flag("no-pager", true)
		args.Flag("json", input.Format == "json")
		if input.Selector != "" {
			args.Positional(input.Selector)
		}
		log := input.Logs || input.FailedLogs || input.Tail > 0
		return run(ctx, input.cliCommonInput, cliCall{command: "show", args: args, log: log})
	})
	addCLITool(server, "cancel", "Cancel the named active run or selected jobs. The tool call confirms cancellation; success means accepted, not that jobs have exited.", cancelToolInput{}, func(ctx context.Context, input cancelToolInput) cliCallOutput {
		if input.RunID == "" {
			return cliInputError("run_id is required")
		}
		if input.JobIDs != nil && (len(*input.JobIDs) == 0 || len(input.JobNames) > 0 || input.Stage != "") {
			return cliInputError("job_ids must be nonempty and cannot be combined with job_names or stage")
		}
		args := arguments("cancel", input.cliCommonInput)
		args.Flag("yes", true)
		args.Values("job-name", input.JobNames)
		args.Value("stage", input.Stage)
		args.Positional(input.RunID)
		if input.JobIDs != nil {
			args.Positional(*input.JobIDs...)
		}
		output := run(ctx, input.cliCommonInput, cliCall{command: "cancel", args: args, mutating: true})
		if input.Format == "json" && output["outcome"] != "unknown" {
			message, _ := output["text"].(string)
			if result, ok := output["result"].(map[string]any); ok {
				message, _ = result["message"].(string)
			}
			output["result"] = map[string]any{"run_id": input.RunID, "accepted": output["exit_code"] == 0, "message": strings.TrimSpace(message)}
			output["run_id"] = input.RunID
		}
		return output
	})
	addCLITool(server, "unlock", "Recover an interrupted run. It keeps rotari's coordinator ownership and managed-execution checks; preview with dry_run first; assume_stopped is an explicit user attestation.", unlockToolInput{}, func(ctx context.Context, input unlockToolInput) cliCallOutput {
		args := arguments("unlock", input.cliCommonInput)
		args.Value("run-id", input.RunID)
		args.Flag("assume-stopped", input.AssumeStopped)
		args.Flag("dry-run", input.DryRun)
		args.Flag("json", input.Format == "json")
		return run(ctx, input.cliCommonInput, cliCall{command: "unlock", args: args, mutating: !input.DryRun})
	})
	addCLITool(server, "note", "Add a note to a run (run_id) or to one job attempt (attempt_id), as rotari note does: what a result showed or why the run was made. Notes are appended, never replaced; show lists them. If the outcome is unknown, check show before calling again, or the note is added twice.", noteToolInput{}, func(ctx context.Context, input noteToolInput) cliCallOutput {
		target := input.RunID
		switch {
		case input.RunID != "" && input.AttemptID != "":
			return cliInputError("give run_id or attempt_id, not both")
		case input.AttemptID != "":
			if !strings.HasPrefix(input.AttemptID, "att_") {
				return cliInputError("attempt_id must be an attempt ID (att_...); give a run ID as run_id")
			}
			target = input.AttemptID
		case input.RunID == "":
			return cliInputError("run_id or attempt_id is required")
		case strings.HasPrefix(input.RunID, "att_"):
			return cliInputError("run_id must be a run ID; give an attempt ID as attempt_id")
		}
		if strings.TrimSpace(input.Text) == "" {
			return cliInputError("text must not be empty")
		}
		args := arguments("note", input.cliCommonInput)
		args.Positional(target, input.Text)
		output := run(ctx, input.cliCommonInput, cliCall{command: "note", args: args, mutating: true})
		if result, ok := output["result"].(map[string]any); ok {
			if input.AttemptID != "" {
				result["attempt_id"] = input.AttemptID
			} else {
				result["run_id"] = input.RunID
			}
		}
		if input.RunID != "" {
			output["run_id"] = input.RunID
		}
		return output
	})
	stickiesCall := func(ctx context.Context, cwd, baseDir, subcommand string, build func(*cliArguments), mutating bool) cliCallOutput {
		common := cliCommonInput{CWD: cwd, BaseDir: baseDir, Format: "json"}
		args := newCLIArguments(options.CLICommand, "stickies")
		args.Subcommand(subcommand)
		args.Value("basedir", baseDir)
		args.Flag("json", true)
		build(args)
		return run(ctx, common, cliCall{command: "stickies", args: args, mutating: mutating})
	}
	addCLITool(server, "stickies_list", "List the sticky notes people and agents left on Web UI pages, as rotari stickies list does, most recently updated first, with their IDs. Changes nothing.", stickiesListToolInput{}, func(ctx context.Context, input stickiesListToolInput) cliCallOutput {
		if input.AllBaseDirs && input.BaseDir != "" {
			return cliInputError("all_basedirs cannot be combined with basedir")
		}
		return stickiesCall(ctx, input.CWD, input.BaseDir, "list", func(args *cliArguments) {
			args.Value("page", input.Page)
			args.Value("search", input.Search)
			args.Flag("all-basedirs", input.AllBaseDirs)
		}, false)
	})
	addCLITool(server, "stickies_add", "Put a sticky note on a Web UI page for whoever opens it next, as rotari stickies add does: a question, or what to look at first. With notify, it also appears in the Web inbox. Returns the note with its ID. If the outcome is unknown, check stickies_list before calling again, or the note is added twice.", stickiesAddToolInput{}, func(ctx context.Context, input stickiesAddToolInput) cliCallOutput {
		if strings.TrimSpace(input.Text) == "" {
			return cliInputError("text must not be empty")
		}
		return stickiesCall(ctx, input.CWD, input.BaseDir, "add", func(args *cliArguments) {
			args.Value("project-name", input.Project)
			args.Value("page", input.Page)
			args.Flag("notify", input.Notify)
			args.Positional(input.Text)
		}, true)
	})
	addCLITool(server, "stickies_append", "Add text on a new line to an existing sticky note, found by its ID, as rotari stickies append does; use it to follow up on a note rather than adding another. Returns the note as saved. If the outcome is unknown, check stickies_list before calling again, or the line is added twice.", stickiesAppendToolInput{}, func(ctx context.Context, input stickiesAppendToolInput) cliCallOutput {
		if input.ID == "" {
			return cliInputError("id is required; stickies_list shows the notes and their IDs")
		}
		if strings.TrimSpace(input.Text) == "" {
			return cliInputError("text must not be empty")
		}
		return stickiesCall(ctx, input.CWD, input.BaseDir, "append", func(args *cliArguments) {
			args.Value("page", input.Page)
			args.Positional(input.ID, input.Text)
		}, true)
	})
	addCLITool(server, "host_report", "Gather, per host, how job attempts across the known state directories (or basedir's, or project's) ended there within since (default 7d), as rotari host-report does: failures by cause, runs whose failures by node flagged the host, and node facts from rotari probe reports; what jobs saw, not the hosts' current state.", hostReportToolInput{}, func(ctx context.Context, input hostReportToolInput) cliCallOutput {
		args := arguments("host-report", input.cliCommonInput)
		args.Value("since", input.Since)
		args.Flag("all", input.All && input.Format != "json")
		args.Flag("json", input.Format == "json")
		return run(ctx, input.cliCommonInput, cliCall{command: "host-report", args: args})
	})
	addCLITool(server, "usage", "Summarize resource use grouped by the by keys, such as [\"run-id\"]; run_id filters one project's whole run when since is omitted.", usageToolInput{}, func(ctx context.Context, input usageToolInput) cliCallOutput {
		if input.RunID != "" && input.Project == "" {
			return cliInputError("project is required when run_id is set")
		}
		args := arguments("usage", input.cliCommonInput)
		args.Value("run-id", input.RunID)
		args.Value("since", input.Since)
		args.Values("by", input.By)
		args.Flag("estimate", input.Estimate)
		args.Flag("attempts", input.Attempts)
		args.Flag("success", input.Success)
		args.Flag("json", input.Format == "json")
		return run(ctx, input.cliCommonInput, cliCall{command: "usage", args: args})
	})
	return server
}

func safeChangeCLIResult(result CLIResult, input changeToolInput) CLIResult {
	var output, jobIDs []string
	seen := make(map[string]bool)
	for _, captured := range []string{result.Stdout, result.StdoutTail} {
		for _, line := range strings.Split(captured, "\n") {
			line = strings.TrimSuffix(line, "\r")
			line = strings.TrimPrefix(line, "dry run: ")
			if seen[line] {
				continue
			}
			if changed, ok := strings.CutPrefix(line, "changed queue="); ok {
				// The line is "changed queue=P job=ID CHANGES", and its
				// changes can show values, such as an environment's: keep
				// only the job ID, which holds no space, from the first
				// " job=", which comes before them.
				if _, rest, ok := strings.Cut(changed, " job="); ok {
					id, _, _ := strings.Cut(rest, " ")
					if id != "" && !seen["job="+id] {
						seen["job="+id] = true
						jobIDs = append(jobIDs, id)
					}
				}
				continue
			}
			switch {
			case strings.HasPrefix(line, "restored queue="),
				strings.HasPrefix(line, "Only the queue was changed"),
				strings.HasPrefix(line, "revision="):
				output = append(output, line)
				seen[line] = true
			}
		}
	}
	requested := make([]string, 0, 4)
	envKeys := make([]string, 0, len(input.SetEnv))
	seenKeys := make(map[string]bool)
	for _, assignment := range input.SetEnv {
		key, _, _ := strings.Cut(assignment, "=")
		if key != "" && !seenKeys[key] {
			envKeys = append(envKeys, key)
			seenKeys[key] = true
		}
	}
	if len(envKeys) > 0 {
		requested = append(requested, "environment keys: "+strings.Join(envKeys, ", "))
	}
	if input.ClearRequireWritten {
		requested = append(requested, "clear required-written outputs requested")
	}
	if len(input.SetExecutorOptions) > 0 {
		requested = append(requested, "executor options set: "+strings.Join(input.SetExecutorOptions, " "))
	}
	if input.RequireGPUs != nil {
		requested = append(requested, "required GPUs: "+strconv.Itoa(*input.RequireGPUs))
	}
	if input.ClearRequireGPUs {
		requested = append(requested, "clear required GPUs requested")
	}
	if len(input.RequireFree) > 0 {
		requested = append(requested, "required free space: "+strings.Join(input.RequireFree, ", "))
	}
	if input.ClearRequireFree {
		requested = append(requested, "clear required free space requested")
	}
	if input.Timeout != "" {
		requested = append(requested, "timeout: "+input.Timeout)
	}
	if input.PendingLimit != "" {
		requested = append(requested, "pending limit: "+input.PendingLimit)
	}
	prefix := "Previewed requested changes"
	if !input.DryRun {
		prefix = "Applied requested changes"
	}
	jobs := "one queued job"
	switch {
	case len(jobIDs) == 1:
		jobs = "queued job " + jobIDs[0]
	case len(jobIDs) > 1:
		jobs = fmt.Sprintf("%d queued jobs (%s)", len(jobIDs), strings.Join(jobIDs, ", "))
	}
	output = append(output, prefix+" for "+jobs+" ("+strings.Join(requested, "; ")+").")
	result.Stdout = strings.Join(output, "\n")
	result.StdoutBytes = int64(len(result.Stdout))
	result.StdoutLines = countLines(result.Stdout)
	result.StdoutTruncated = false
	result.StdoutTail = ""
	return result
}

type cliCallOutput map[string]any

func addCLITool[In any](server *mcpsdk.Server, name, description string, _ In, handle func(context.Context, In) cliCallOutput) {
	mcpsdk.AddTool(server, &mcpsdk.Tool{Name: name, Description: description}, func(ctx context.Context, request *mcpsdk.CallToolRequest, input In) (*mcpsdk.CallToolResult, cliCallOutput, error) {
		started := time.Now()
		output := handle(withSession(ctx, request.Session), input)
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

func invokeCLITool(ctx context.Context, invoke func(context.Context, CLIInvocation) (CLIResult, error), input cliCommonInput, call cliCall) cliCallOutput {
	if err := validateCLIInput(input); err != nil {
		return cliInputError(err.Error())
	}
	if invoke == nil {
		return cliInputError("this MCP server cannot invoke rotari CLI commands")
	}
	command := call.command
	args, err := call.args.Build()
	if err != nil {
		return cliInputError(err.Error())
	}
	if input.Format == "" {
		input.Format = "text"
	}
	if input.MaxLines == 0 {
		input.MaxLines = defaultCLIMaxLines
	}
	callCtx := ctx
	if call.mutating {
		// A dispatched mutation runs to completion even if the MCP request
		// is cancelled; only the timeout below bounds it.
		callCtx = context.WithoutCancel(ctx)
	}
	callCtx, cancel := context.WithTimeout(callCtx, 120*time.Second)
	defer cancel()
	result, err := invoke(callCtx, CLIInvocation{CWD: input.CWD, Args: append([]string{command}, args...), Mutating: call.mutating})
	if err != nil {
		if call.mutating && errors.Is(err, context.DeadlineExceeded) {
			return cliCallOutput{
				"format": input.Format, "exit_code": 4, "is_error": true, "outcome": "unknown",
				"error":    "the CLI timed out after dispatch; inspect " + cliRecheck(command) + " before retrying",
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
	if result.StdoutLines == 0 {
		result.StdoutLines = countLines(result.Stdout)
	}
	if result.StderrLines == 0 {
		result.StderrLines = countLines(result.Stderr)
	}
	jsonOutput := call.args.Has("json")
	warnings, diagnostics := cliDiagnostics(result.Stderr)
	warnings = append(warnings, call.warnings...)
	output := cliCallOutput{
		"format": input.Format, "exit_code": result.ExitCode,
		"warnings": warnings, "diagnostics": diagnostics, "truncated": false,
	}
	totalBytes := result.StdoutBytes + result.StderrBytes
	totalLines := result.StdoutLines + result.StderrLines
	// markTruncated records that the response leaves part of the output out.
	markTruncated := func() {
		output["truncated"] = true
		output["total_bytes"] = totalBytes
		output["total_lines"] = totalLines
		output["narrow_with"] = cliNarrowHint(command)
	}
	jsonTruncated := false
	// A refused continuation prints execution evidence and a diagnostic,
	// not a JSON receipt. Keep the CLI's reason and exit status.
	if command == "continue" && result.ExitCode != 0 {
		text, omitted := boundedCLIText(result, input.MaxLines, command, false)
		if omitted || result.StdoutTruncated || result.StderrTruncated {
			markTruncated()
		}
		output["error"] = text
		output["is_error"] = true
		if result.ExitCode == 4 {
			output["outcome"] = "unknown"
		}
		return output
	}
	// A continuation preview already has a run ID; it is not a receipt.
	runOutput := command == "run" || command == "retry" || (command == "continue" && call.mutating)
	if jsonOutput {
		var decoded any
		if result.StdoutTruncated || result.StdoutBytes > maxCLIOutputBytes {
			jsonTruncated = true
			markTruncated()
			if runOutput {
				var env model.RunEnvironment
				if extractTopLevel(result.Stdout, "environment", &env) && env.Mode != "" {
					output["environment"] = env
					output["environment_summary"] = env.Summary(true)
					output["warnings"] = append(warnings, env.Warnings()...)
				}
				var runID string
				if extractTopLevel(result.Stdout, "run_id", &runID) && runID != "" {
					output["run_id"] = runID
					output["outcome"] = "accepted"
					// The run's ID is the receipt; the rest of the JSON is
					// left out, and truncated says so.
					output["result"] = map[string]any{"run_id": runID}
				} else if call.mutating {
					output["exit_code"] = 4
					output["is_error"] = true
					output["outcome"] = "unknown"
					output["error"] = "the run was dispatched but its run_id was not present in the bounded response; inspect status before retrying"
				}
			} else if (command == "add" || command == "stickies") && call.mutating {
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
				if runOutput && object["environment"] != nil {
					output["environment"] = object["environment"]
					output["environment_summary"] = object["environment_summary"]
				}
				if runID, ok := object["run_id"].(string); ok {
					output["run_id"] = runID
				}
				if commandWarnings, ok := object["warnings"].([]any); ok {
					output["warnings"] = mergeWarnings(warnings, commandWarnings)
				}
			}
		}
	}
	if call.notices != nil {
		sessionWarnings(ctx, call.notices, input, output)
	}
	truncatedJSONError := func() string {
		return fmt.Sprintf("rotari %s's JSON output (%d bytes) exceeded the %d-byte response limit and was truncated, so it is not returned; narrow %s with %s",
			command, result.StdoutBytes, maxCLIOutputBytes, command, cliNarrowHint(command))
	}
	if input.Format == "json" {
		switch {
		case !jsonOutput && command == "cancel":
			output["result"] = map[string]any{"message": strings.TrimSpace(result.Stdout), "accepted": result.ExitCode == 0}
		case !jsonOutput && command == "note":
			output["result"] = map[string]any{"message": strings.TrimSpace(result.Stdout), "added": result.ExitCode == 0}
		case output["result"] != nil || output["outcome"] == "unknown":
		case jsonTruncated:
			output["exit_code"] = 1
			output["error"] = truncatedJSONError()
		default:
			output["exit_code"] = 1
			if output["error"] == nil {
				output["error"] = fmt.Sprintf("rotari %s did not return JSON output", command)
			}
		}
	} else if jsonOutput {
		text := renderCLIJSON(command, output["result"])
		switch {
		case output["outcome"] == "unknown":
			text, _ = output["error"].(string)
		case runOutput && output["outcome"] == "accepted":
			text = fmt.Sprintf("Run accepted: %s (details truncated)", output["run_id"])
		case jsonTruncated:
			text = truncatedJSONError()
		}
		if summary, ok := output["environment_summary"].(string); jsonTruncated && ok {
			text += "\n" + summary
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
		bounded, omitted := boundLines(lines, len(lines), input.MaxLines, false, command)
		if omitted > 0 {
			output["truncated"] = true
			output["total_lines"] = len(lines)
			output["narrow_with"] = cliNarrowHint(command)
		}
		output["text"] = strings.Join(bounded, "\n")
	} else {
		text, omitted := boundedCLIText(result, input.MaxLines, command, call.log)
		output["text"] = text
		if omitted || result.StdoutTruncated || result.StderrTruncated {
			markTruncated()
		}
	}
	if output["exit_code"] != 0 {
		output["is_error"] = true
	}
	return output
}

func countLines(text string) int {
	if text == "" {
		return 0
	}
	lines := strings.Count(text, "\n")
	if !strings.HasSuffix(text, "\n") {
		lines++
	}
	return lines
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

// runArguments adds the options run and retry share. Neither waits: a
// non-dry run is started with --async.
func runArguments(args *cliArguments, input runToolInput) {
	args.Value("run-name", input.RunName)
	args.Value("note", input.Note)
	args.Value("actor", input.Actor)
	args.Number("slurm-concurrency", input.SlurmConcurrency)
	args.Number("batch-concurrency", input.BatchConcurrency)
	args.Number("local-concurrency", input.LocalConcurrency)
	args.Number("total-concurrency", input.TotalConcurrency)
	args.Values("tag-concurrency", input.TagConcurrency)
	args.Value("executor", input.Executor)
	args.Values("executor-option", input.ExecutorOptions)
	args.Values("slurm-options", input.SlurmOptions)
	args.Values("watch-dir", input.WatchDirs)
	args.Value("stage", input.Stage)
	args.Values("job-id", input.JobIDs)
	args.Value("job-name", input.JobName)
	args.Flag("dry-run", input.DryRun)
	args.Flag("async", !input.DryRun)
	args.Value("if-revision", input.IfRevision)
	args.Flag("json", true)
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

// boundedCLIText joins the command's stderr and stdout lines and bounds them
// with boundLines. A log keeps its last lines, with stdout before stderr, so
// a failure's last words and the command's own error stay; when the
// captured stdout was cut, its kept end is used.
func boundedCLIText(result CLIResult, maxLines int, command string, log bool) (string, bool) {
	lines := []string{}
	appendLines := func(value string) {
		for _, line := range strings.Split(strings.TrimSuffix(value, "\n"), "\n") {
			if line != "" {
				lines = append(lines, line)
			}
		}
	}
	total := result.StderrLines + result.StdoutLines
	if log {
		stdout := result.Stdout
		if result.StdoutTruncated && result.StdoutTail != "" {
			stdout = result.StdoutTail
			// The kept end may start inside a line.
			if newline := strings.IndexByte(stdout, '\n'); newline >= 0 {
				stdout = stdout[newline+1:]
			}
		}
		appendLines(stdout)
		appendLines(result.Stderr)
	} else {
		appendLines(result.Stderr)
		appendLines(result.Stdout)
	}
	if total < len(lines) {
		total = len(lines)
	}
	cut := result.StdoutTruncated || result.StderrTruncated
	if len(lines) == 0 && !cut {
		return "", false
	}
	bounded, omitted := boundLines(lines, total, maxLines, log, command)
	if cut && omitted == 0 {
		// Every line is shown, but a long one was cut.
		if len(bounded) >= maxLines {
			if log {
				bounded = bounded[len(bounded)-maxLines+1:]
			} else {
				bounded = bounded[:maxLines-1]
			}
		}
		bounded = append(bounded, fmt.Sprintf("output cut at the %d-byte limit (%d bytes in all); narrow %s with %s",
			maxCLIOutputBytes, result.StdoutBytes+result.StderrBytes, command, cliNarrowHint(command)))
	}
	return strings.Join(bounded, "\n"), cut || omitted > 0
}

// boundLines keeps at most maxLines of lines, which are the kept part of
// total lines. Beyond that it keeps maxLines-1 lines, the last ones when
// keepEnd is set and otherwise the first, and states in the remaining line
// how many were left out and how to narrow the command. It returns the
// lines and how many of the total were left out.
func boundLines(lines []string, total, maxLines int, keepEnd bool, command string) ([]string, int) {
	if total < len(lines) {
		total = len(lines)
	}
	if len(lines) <= maxLines && total == len(lines) {
		return lines, 0
	}
	keep := maxLines - 1
	if keep > len(lines) {
		keep = len(lines)
	}
	if keep < 0 {
		keep = 0
	}
	if keepEnd {
		lines = lines[len(lines)-keep:]
	} else {
		lines = lines[:keep]
	}
	omitted := total - keep
	return withOmissionLine(lines, omitted, total, keepEnd, command), omitted
}

func withOmissionLine(lines []string, omitted, total int, keepEnd bool, command string) []string {
	if keepEnd {
		note := fmt.Sprintf("%d earlier lines omitted (%d total); the last lines follow; narrow %s with %s", omitted, total, command, cliNarrowHint(command))
		return append([]string{note}, lines...)
	}
	note := fmt.Sprintf("%d lines omitted (%d total); narrow %s with %s", omitted, total, command, cliNarrowHint(command))
	return append(append([]string(nil), lines...), note)
}

func cliNarrowHint(command string) string {
	switch command {
	case "show":
		return "selector, run_id, job_id, failed, stage or tail"
	case "status":
		return "project or run_id"
	case "usage":
		return "project, run_id, by or since"
	case "host-report":
		return "project, basedir or since, or format json"
	case "stickies":
		return "page or search"
	default:
		return "project or selector; inspect the operation before retrying"
	}
}

// cliRecheck names the tools that show whether a write whose response was
// lost took effect.
func cliRecheck(command string) string {
	if command == "stickies" {
		return "stickies_list"
	}
	return "status or show"
}

func filterStatus(output cliCallOutput, runID string, input cliCommonInput) cliCallOutput {
	if output["exit_code"] != 0 {
		return output
	}
	if output["truncated"] == true {
		// The text says that the JSON was truncated.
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
	bounded, omitted := boundLines(lines, len(lines), maxLines, false, "status")
	output["truncated"] = omitted > 0
	output["text"] = strings.Join(bounded, "\n")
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

func extractTopLevel(data, key string, dest any) bool {
	decoder := json.NewDecoder(strings.NewReader(data))
	token, err := decoder.Token()
	if err != nil || token != json.Delim('{') {
		return false
	}
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return false
		}
		name, ok := token.(string)
		if !ok {
			return false
		}
		if name == key {
			return decoder.Decode(dest) == nil
		}
		var ignored json.RawMessage
		if err := decoder.Decode(&ignored); err != nil {
			return false
		}
	}
	return false
}

func renderCLIJSON(command string, result any) string {
	object, _ := result.(map[string]any)
	var notice string
	switch command {
	case "run", "retry", "continue":
		runID, _ := object["run_id"].(string)
		state, _ := object["state"].(string)
		source, _ := object["source_run_id"].(string)
		bypassed, _ := object["bypassed_queue_jobs"].(float64)
		notice = projectrun.SavedRunNotice(source, int(bypassed))
		if runID != "" {
			summary, _ := object["environment_summary"].(string)
			return strings.TrimSpace(fmt.Sprintf("Run accepted: %s (%s)\n%s%s", runID, state, notice, summary))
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
	return notice + string(encoded)
}

func cliInputError(message string) cliCallOutput {
	return cliCallOutput{"format": "text", "exit_code": 1, "is_error": true, "error": message, "warnings": []string{}}
}

// sessionWarnings gives output's default-environment warning only the first
// time ctx's session meets it for input's project, in the response's
// warnings and in the CLI's own JSON (result.warnings) alike. The project
// is keyed by the call's cwd, basedir and project as given, so two
// spellings of one project each hear it once.
func sessionWarnings(ctx context.Context, notices *sessionNotices, input cliCommonInput, output cliCallOutput) {
	warnings, _ := output["warnings"].([]string)
	result, _ := output["result"].(map[string]any)
	var resultWarnings []string
	if listed, ok := result["warnings"].([]any); ok {
		for _, warning := range listed {
			if text, ok := warning.(string); ok {
				resultWarnings = append(resultWarnings, text)
			}
		}
	}
	if !hasDefaultEnvironmentWarning(warnings) && !hasDefaultEnvironmentWarning(resultWarnings) {
		return
	}
	keep := notices.first(ctx, input.CWD+"\x00"+input.BaseDir+"\x00"+input.Project)
	if warnings != nil {
		output["warnings"] = withDefaultEnvironmentWarning(warnings, keep, onceNote)
	}
	if hasDefaultEnvironmentWarning(resultWarnings) {
		kept := []any{}
		for _, warning := range result["warnings"].([]any) {
			if text, ok := warning.(string); ok && isDefaultEnvironmentWarning(text) && !keep {
				continue
			}
			kept = append(kept, warning)
		}
		result["warnings"] = kept
	}
}
