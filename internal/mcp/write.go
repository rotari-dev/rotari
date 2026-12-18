package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/usage"
	"github.com/rotari-dev/rotari/internal/workflow"
	"github.com/rotari-dev/rotari/internal/workflowstate"
)

// The tools here change a project. Each comes as a read-only preview, which
// returns the project revision, and a write that applies only at a revision,
// so an MCP client can ask its user before each write while previews run
// freely. They use the shared operations `rotari import`, `run`, and `retry`
// use, under the same project.Guard.

// Options supplies what the tools that change state need from the rotari
// process that serves them.
type Options struct {
	// NewJobID returns a fresh job ID for an imported queue.
	NewJobID func() string
	// StartRun starts a supervisor for paths' project and sends it request,
	// returning its response. Without it, runs cannot be started.
	StartRun func(paths state.ProjectPaths, request server.Request) (server.Response, error)
	// Actor labels the runs this server starts (ROTARI_ACTOR); empty leaves
	// them unlabelled.
	Actor       string
	RunWarnings []string
	// SmokeSettings returns the [smoke] settings of paths' project, as its
	// configuration in cwd's workspace sets them. Without it, smoke runs
	// cannot be started.
	SmokeSettings func(paths state.ProjectPaths, cwd string) (smoke.Settings, error)
	// FileConfig returns the config a run of paths' project started in cwd
	// reads, so planning rejects a [concurrency.LEVEL] table in a file
	// that may not set that level, as the run would. Without it, planning
	// checks only the global, basedir, and project config files.
	FileConfig func(paths state.ProjectPaths, cwd string) (*model.FileConfigSnapshot, error)
	// RunCLI invokes a rotari command for the CLI-shaped MCP tool profile.
	RunCLI func(context.Context, CLIInvocation) (CLIResult, error)
	// CLICommand returns a rotari command's definition, as the CLI defines
	// it, for the CLI-shaped profile to build arguments against.
	CLICommand func(name string) (CLICommand, bool)
}

type ImportInput struct {
	BaseDirRef string `json:"basedir_ref" jsonschema:"basedir_ref of the destination state directory, from rotari_list_projects"`
	Project    string `json:"project" jsonschema:"destination project; created if it does not exist"`
	Manifest   string `json:"manifest" jsonschema:"workflow manifest text, as rotari export writes it"`
	Format     string `json:"format,omitempty" jsonschema:"manifest format: yaml (default), json, or toml"`
	Overwrite  bool   `json:"overwrite,omitempty" jsonschema:"replace a queue that already has jobs"`
	Detail     bool   `json:"detail,omitempty" jsonschema:"also return the full plan, with each job's command and each task's source attempt"`
}

// ImportOutput is an import plan's summary and, when asked for, the plan.
type ImportOutput struct {
	workflowstate.PlanSummary
	Plan *workflowstate.Plan `json:"plan,omitempty"`
}

type ApplyImportInput struct {
	ImportInput
	IfRevision string `json:"if_revision" jsonschema:"revision from rotari_preview_import; the import applies only if the project is still at it"`
}

type RunInput struct {
	BaseDirRef string   `json:"basedir_ref" jsonschema:"basedir_ref of the project, from rotari_list_projects"`
	Project    string   `json:"project" jsonschema:"project name"`
	RunID      string   `json:"run_id,omitempty" jsonschema:"settled source run ID, or latest; build the new run from it without changing the next queue"`
	Retry      bool     `json:"retry,omitempty" jsonschema:"run only failed and unfinished jobs and carry other results, as rotari retry does: use a non-empty next queue as-is, or build a run snapshot from the last run when the queue is empty"`
	Smoke      bool     `json:"smoke,omitempty" jsonschema:"first try the jobs the run would execute, as rotari run --smoke does: copies run in project PROJECT.smoke with the project's [smoke] settings (shorter env values, executor options, timeout) and ROTARI_SMOKE=1, leaving the queue and the project's results untouched"`
	ThenRun    bool     `json:"then_run,omitempty" jsonschema:"with smoke: once every trial job passed, start the real run in the project, as rotari run --smoke --then-run does"`
	WatchDirs  []string `json:"watch_dirs,omitempty" jsonschema:"directories, absolute or relative to each job's working directory (by default cwd), in which each attempt's written files are recorded, as rotari run --watch-dir does; require_written and expect_written need none"`
	CWD        string   `json:"cwd,omitempty" jsonschema:"absolute directory on the MCP server host to start the run from, as if rotari run were run there: its workspace config applies, and jobs without a working directory run in it; defaults to the MCP server's working directory, and cwd_source in the result says which was used"`
}

type StartRunInput struct {
	RunInput
	IfRevision string `json:"if_revision" jsonschema:"revision from rotari_preview_run; the run starts only if the project is still at it"`
	RunName    string `json:"run_name,omitempty" jsonschema:"label for the run"`
	Note       string `json:"note,omitempty" jsonschema:"why the run is made, recorded with it and shown by rotari show and lineage"`
}

type PlannedJob struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	// DependsOnRerun names the dependency that executes, for a job the
	// selection left out but that executes because of it.
	DependsOnRerun string                  `json:"depends_on_rerun,omitempty" jsonschema:"for a job that executes only because a job it depends on executes: that dependency"`
	Estimate       *usage.DurationEstimate `json:"estimate" jsonschema:"median, range, successful sample count, and historical match level; null when there is no successful history"`
}

type RunPreviewOutput struct {
	Project           string                          `json:"project"`
	Execute           []PlannedJob                    `json:"execute" jsonschema:"jobs the run would execute"`
	Jobs              int                             `json:"jobs" jsonschema:"jobs in the run snapshot"`
	Carried           int                             `json:"carried" jsonschema:"results the run would carry forward instead of executing"`
	SourceRun         string                          `json:"source_run,omitempty" jsonschema:"saved run whose results the selection references"`
	BypassedQueueJobs int                             `json:"bypassed_queue_jobs,omitempty" jsonschema:"jobs left in the next queue because the run uses the saved source instead"`
	OmittedSourceJobs []string                        `json:"omitted_source_jobs,omitempty" jsonschema:"failed or unfinished jobs in the latest run not represented in a non-empty queue"`
	Revision          string                          `json:"revision" jsonschema:"revision to pass to rotari_start_run"`
	Warnings          []string                        `json:"warnings,omitempty" jsonschema:"non-blocking collisions among declared outputs"`
	TotalEstimate     *projectrun.RunDurationEstimate `json:"total_estimate" jsonschema:"estimated run duration from the job medians, as if every job ran at once (concurrency 0); null when any job has no estimate"`
	// UncommittedFiles is always a list, empty when every file is held.
	UncommittedFiles []projectrun.UncommittedFile `json:"uncommitted_files" jsonschema:"scripts and Python files the executed jobs run that the commit the run records would not hold: commit them first to record the code the run executes"`
	Smoke            *SmokePreviewOutput          `json:"smoke,omitempty" jsonschema:"with smoke: the trial that runs first"`
	CWDSource        string                       `json:"cwd_source" jsonschema:"request when the run is planned from the cwd given, server when from the MCP server's working directory"`
}

type StartRunOutput struct {
	Project           string   `json:"project" jsonschema:"project the run runs in: for a smoke run, PROJECT.smoke"`
	RunID             string   `json:"run_id"`
	SmokeOf           string   `json:"smoke_of,omitempty" jsonschema:"for a smoke run: the project whose run it tries; rotari_wait_run returns its verdicts as smoke"`
	SourceRun         string   `json:"source_run,omitempty"`
	BypassedQueueJobs int      `json:"bypassed_queue_jobs,omitempty" jsonschema:"jobs left in the next queue because the run uses the saved source instead"`
	OmittedSourceJobs []string `json:"omitted_source_jobs,omitempty"`
	InterruptedRuns   []string `json:"interrupted_runs,omitempty" jsonschema:"unresolved interrupted runs whose jobs may still be running; recover before reusing their results"`
	Warnings          []string `json:"warnings,omitempty" jsonschema:"scheduler allocation and declared-output collision warnings"`
	CWDSource         string   `json:"cwd_source" jsonschema:"request when the run started from the cwd given, server when from the MCP server's working directory"`
}

// projectPaths resolves a project named by basedir_ref and name.
func projectPaths(masterDir, baseDirRef, projectName string) (string, state.ProjectPaths, error) {
	baseDir, err := basedirregistry.Find(masterDir, baseDirRef)
	if err != nil {
		return "", state.ProjectPaths{}, err
	}
	paths, err := state.ResolveProjectPaths(baseDir, projectName)
	return baseDir, paths, err
}

func (tools writeTools) runner() projectrun.Runner {
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	// MCP run planning has no user-facing scheduler log stream; tool responses
	// carry the plan and run ID, so executor diagnostics remain in run state.
	quietLogger := func(string, ...any) {}
	return projectrun.Runner{Store: store, Executors: executor.NewRegistry(store, quietLogger), NewJobID: tools.options.NewJobID}
}

type writeTools struct {
	masterDir string
	options   Options
}

// importManifest previews or applies an import as `rotari import` does and
// returns the plan's summary, with the plan itself when input.Detail is set.
func (tools writeTools) importManifest(input ImportInput, guard project.Guard) (ImportOutput, error) {
	plan, err := tools.importPlan(input, guard)
	if err != nil {
		return ImportOutput{}, err
	}
	output := ImportOutput{PlanSummary: plan.Summary()}
	if input.Detail {
		output.Plan = &plan
	}
	return output, nil
}

func (tools writeTools) importPlan(input ImportInput, guard project.Guard) (workflowstate.Plan, error) {
	baseDir, paths, err := projectPaths(tools.masterDir, input.BaseDirRef, input.Project)
	if err != nil {
		return workflowstate.Plan{}, err
	}
	if containsRedaction(input.Manifest) {
		return workflowstate.Plan{}, errors.New("the manifest contains redacted placeholders from rotari_export_run; replace them with real values, or export the full manifest with the rotari CLI")
	}
	format := input.Format
	if format == "" {
		format = "yaml"
	}
	manifest, err := workflow.Decode(strings.NewReader(input.Manifest), format)
	if err != nil {
		return workflowstate.Plan{}, err
	}
	runner := tools.runner()
	plan, err := workflowstate.Import{
		Store: runner.Store, BaseDir: baseDir, Project: paths.ProjectName, Manifest: manifest,
		Overwrite: input.Overwrite, Guard: guard, NewJobID: tools.options.NewJobID,
		Validate: func(queue model.Queue) error { return runner.ValidateQueue(queue, "", nil, nil) },
		Register: basedirregistry.Open(tools.masterDir).Register,
	}.Apply()
	return plan, err
}

// fileConfig returns the config a run of paths' project started in cwd
// reads, or nil when this server cannot tell.
func (tools writeTools) fileConfig(paths state.ProjectPaths, cwd string) (*model.FileConfigSnapshot, error) {
	if tools.options.FileConfig == nil {
		return nil, nil
	}
	return tools.options.FileConfig(paths, cwd)
}

// runPlanRequest returns the plan request of a run as `rotari run`, or with
// retry `rotari retry`, would make in cwd with its default options and
// watchDirs as --watch-dir. PlanRun validates watchDirs.
func runPlanRequest(retry bool, cwd string, watchDirs []string) projectrun.PlanRequest {
	request := projectrun.PlanRequest{CWD: cwd, WatchDirs: watchDirs, PartialArray: true, MatchBy: model.MatchByIDAndFingerprint}
	if retry {
		request.Selection = model.ResultSelection(true, true, false)
	}
	return request
}

// configureRunSource selects queue or saved-run snapshot construction. The
// supervisor resolves CopyIfEmpty while holding the state lock.
func configureRunSource(paths state.ProjectPaths, request *projectrun.PlanRequest, requestedRunID string) error {
	if requestedRunID != "" {
		resolved, err := resolve.RunID(paths, requestedRunID)
		if err != nil {
			return err
		}
		requestedRunID = resolved
	}
	sourceRunID, policy, err := projectrun.RunSource(paths, request.Selection, requestedRunID)
	if err != nil {
		return err
	}
	request.SourceRunID = sourceRunID
	request.SourcePolicy = policy
	return nil
}

// runDirectory returns the directory a run is started from: input.CWD, an
// existing absolute directory, or else this server's working directory.
// The second result says which ("request" or "server").
func runDirectory(input RunInput) (string, string, error) {
	if input.CWD == "" {
		cwd, err := os.Getwd()
		if err != nil {
			return "", "", fmt.Errorf("failed to determine the MCP server's working directory: %w", err)
		}
		return cwd, "server", nil
	}
	if !filepath.IsAbs(input.CWD) {
		return "", "", fmt.Errorf("cwd %q must be an absolute directory on the MCP server host", input.CWD)
	}
	info, err := os.Stat(input.CWD)
	if err != nil {
		return "", "", fmt.Errorf("cwd: %w", err)
	}
	if !info.IsDir() {
		return "", "", fmt.Errorf("cwd %q is not a directory", input.CWD)
	}
	return filepath.Clean(input.CWD), "request", nil
}

// previewRun plans a run as rotari_start_run would start it.
func (tools writeTools) previewRun(input RunInput) (RunPreviewOutput, error) {
	_, paths, err := projectPaths(tools.masterDir, input.BaseDirRef, input.Project)
	if err != nil {
		return RunPreviewOutput{}, err
	}
	if input.ThenRun && !input.Smoke {
		return RunPreviewOutput{}, errors.New("then_run needs smoke")
	}
	cwd, cwdSource, err := runDirectory(input)
	if err != nil {
		return RunPreviewOutput{}, err
	}
	request := runPlanRequest(input.Retry, cwd, input.WatchDirs)
	request.IncludeEstimates = true
	if request.FileConfig, err = tools.fileConfig(paths, cwd); err != nil {
		return RunPreviewOutput{}, err
	}
	if err := configureRunSource(paths, &request, input.RunID); err != nil {
		return RunPreviewOutput{}, err
	}
	var trial *SmokePreviewOutput
	var planned projectrun.PlannedRun
	var revision string
	if input.Smoke {
		smokeTrial, _, err := tools.planSmoke(paths, request, "", cwd)
		if err != nil {
			return RunPreviewOutput{}, err
		}
		planned, revision = smokeTrial.Planned, smokeTrial.Revision
		trial = &SmokePreviewOutput{Project: smoke.ProjectName(paths.ProjectName), Try: smokeTrial.JobIDs(), ThenRun: input.ThenRun}
	} else if planned, revision, err = tools.runner().PreviewRun(paths, nil, request, ""); err != nil {
		return RunPreviewOutput{}, err
	}
	output := RunPreviewOutput{
		Project: paths.ProjectName, Execute: []PlannedJob{}, Carried: len(planned.Plan.CarriedResults),
		SourceRun: planned.SourceRunID, OmittedSourceJobs: planned.OmittedSourceJobs, Revision: revision,
		BypassedQueueJobs: planned.BypassedQueueJobs,
		Warnings:          append(planned.Warnings, tools.options.RunWarnings...), UncommittedFiles: projectrun.UncommittedCode(planned, cwd), TotalEstimate: planned.TotalEstimate, Smoke: trial,
		CWDSource: cwdSource,
	}
	for _, job := range model.QueueToJobs(planned.Queue.Commands) {
		output.Jobs++
		if planned.Plan.Execute[job.ID] {
			output.Execute = append(output.Execute, PlannedJob{
				ID: job.ID, Name: job.Name, DependsOnRerun: planned.Plan.RerunDependencies[job.ID], Estimate: planned.Estimates[job.ID],
			})
		}
	}
	return output, nil
}

// startRun starts a run asynchronously, as `rotari run --async`, or with
// retry `rotari retry --async`, does, only at input.IfRevision.
func (tools writeTools) startRun(input StartRunInput) (StartRunOutput, error) {
	if tools.options.StartRun == nil {
		return StartRunOutput{}, errors.New("this MCP server cannot start runs")
	}
	if input.IfRevision == "" {
		return StartRunOutput{}, errors.New("if_revision is required; take it from rotari_preview_run")
	}
	baseDir, paths, err := projectPaths(tools.masterDir, input.BaseDirRef, input.Project)
	if err != nil {
		return StartRunOutput{}, err
	}
	if input.ThenRun && !input.Smoke {
		return StartRunOutput{}, errors.New("then_run needs smoke")
	}
	note := ""
	if input.Note != "" {
		if note, err = model.NoteText(input.Note); err != nil {
			return StartRunOutput{}, err
		}
	}
	cwd, cwdSource, err := runDirectory(input.RunInput)
	if err != nil {
		return StartRunOutput{}, err
	}
	request := runPlanRequest(input.Retry, cwd, input.WatchDirs)
	if request.FileConfig, err = tools.fileConfig(paths, cwd); err != nil {
		return StartRunOutput{}, err
	}
	if err := configureRunSource(paths, &request, input.RunID); err != nil {
		return StartRunOutput{}, err
	}
	runPaths := paths
	var trial *smoke.Request
	var planned projectrun.PlannedRun
	if input.Smoke {
		smokeTrial, settings, err := tools.planSmoke(paths, request, input.IfRevision, cwd)
		if err != nil {
			return StartRunOutput{}, err
		}
		planned = smokeTrial.Planned
		trial = &smoke.Request{Project: paths.ProjectName, Settings: settings, ThenRun: input.ThenRun}
		if runPaths, err = state.ResolveProjectPaths(baseDir, smoke.ProjectName(paths.ProjectName)); err != nil {
			return StartRunOutput{}, err
		}
	} else if planned, _, err = tools.runner().PreviewRun(paths, nil, request, input.IfRevision); err != nil {
		return StartRunOutput{}, err
	}
	response, err := tools.options.StartRun(runPaths, server.Request{
		Op: server.OpRun, QueueName: runPaths.ProjectName, Async: true,
		RunName: input.RunName, Note: note, EnvMode: model.EnvModeAll, CWD: cwd, WatchDirs: request.WatchDirs,
		StartedBy: &model.StartedBy{Interface: model.StartedByMCP, Actor: tools.options.Actor},
		Selection: request.Selection, SourceRunID: request.SourceRunID, PartialArray: request.PartialArray, MatchBy: request.MatchBy,
		SourcePolicy: string(request.SourcePolicy),
		IfRevision:   input.IfRevision, Smoke: trial,
	})
	if err != nil {
		return StartRunOutput{}, err
	}
	if !response.OK {
		return StartRunOutput{}, errors.New(response.Message)
	}
	smokeOf := ""
	if trial != nil {
		smokeOf = paths.ProjectName
	}
	return StartRunOutput{
		Project: runPaths.ProjectName, RunID: response.RunID, SmokeOf: smokeOf,
		SourceRun: planned.SourceRunID, OmittedSourceJobs: planned.OmittedSourceJobs,
		BypassedQueueJobs: response.BypassedQueueJobs,
		InterruptedRuns:   response.InterruptedRuns,
		Warnings:          append(response.Warnings, tools.options.RunWarnings...),
		CWDSource:         cwdSource,
	}, nil
}
