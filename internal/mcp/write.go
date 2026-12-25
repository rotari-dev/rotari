package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/report"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/runview"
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
	// RunConfig resolves run and smoke options from a single config snapshot.
	RunConfig func(paths state.ProjectPaths, cwd string, input RunInput) (RunConfig, error)
	// RunCLI invokes a rotari command for the CLI-shaped MCP tool profile.
	RunCLI func(context.Context, CLIInvocation) (CLIResult, error)
	// CLICommand returns a rotari command's definition, as the CLI defines
	// it, for the CLI-shaped profile to build arguments against.
	CLICommand func(name string) (CLICommand, bool)
}

type RunConfig struct {
	Request  server.Request
	Options  map[string]RunOption
	Warnings []string
}

type RunOption struct {
	Value  string `json:"value"`
	Source string `json:"source"`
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
	BaseDirRef         string   `json:"basedir_ref" jsonschema:"basedir_ref of the project, from rotari_list_projects"`
	Project            string   `json:"project" jsonschema:"project name"`
	RunID              string   `json:"run_id,omitempty" jsonschema:"settled source run ID, or latest; build the new run from it without changing the next queue"`
	Retry              bool     `json:"retry,omitempty" jsonschema:"run only failed and unfinished jobs and carry other results, as rotari retry does: use a non-empty next queue as-is, or build a run snapshot from the last run when the queue is empty"`
	UseResubmitOptions bool     `json:"use_resubmit_options,omitempty" jsonschema:"reuse each executed job's additional resubmit options from the saved run, not the next queue; not with smoke"`
	Smoke              bool     `json:"smoke,omitempty" jsonschema:"first try the jobs the run would execute, as rotari run --smoke does: copies run in project PROJECT.smoke with the project's [smoke] settings (shorter env values, executor options, timeout) and ROTARI_SMOKE=1, leaving the queue and the project's results untouched"`
	ThenRun            bool     `json:"then_run,omitempty" jsonschema:"with smoke: once every trial job passed, start the real run in the project, as rotari run --smoke --then-run does"`
	WatchDirs          []string `json:"watch_dirs,omitempty" jsonschema:"directories, absolute or relative to each job's working directory (by default cwd), in which each attempt's written files are recorded, as rotari run --watch-dir does; require_written and expect_written need none"`
	CWD                string   `json:"cwd,omitempty" jsonschema:"absolute directory on the MCP server host for workspace execution defaults and jobs without a working directory; config selection filters are ignored with a warning; defaults to the server's working directory"`
}

type StartRunInput struct {
	RunInput
	IfRevision string `json:"if_revision" jsonschema:"revision from rotari_preview_run; the project, plan and execution settings must still match"`
	RunName    string `json:"run_name,omitempty" jsonschema:"label for the run"`
	Note       string `json:"note,omitempty" jsonschema:"why the run is made, recorded with it and shown by rotari show and lineage"`
}

type PlannedJob struct {
	ID                  string `json:"id"`
	Name                string `json:"name,omitempty"`
	ResubmitOptionCount int    `json:"resubmit_option_count,omitempty" jsonschema:"number of saved resubmit options to append to this job"`
	// DependsOnRerun names the dependency that executes, for a job the
	// selection left out but that executes because of it.
	DependsOnRerun string                  `json:"depends_on_rerun,omitempty" jsonschema:"for a job that executes only because a job it depends on executes: that dependency"`
	Estimate       *usage.DurationEstimate `json:"estimate" jsonschema:"median, range, successful sample count, and historical match level; null when there is no successful history"`
}

type RunPreviewOutput struct {
	Environment        model.RunEnvironment            `json:"environment"`
	EnvironmentSummary string                          `json:"environment_summary"`
	Options            map[string]RunOption            `json:"options,omitempty" jsonschema:"effective execution options and their sources; dispatch options are counts only"`
	Project            string                          `json:"project"`
	Execute            []PlannedJob                    `json:"execute" jsonschema:"jobs the run would execute"`
	Jobs               int                             `json:"jobs" jsonschema:"jobs in the run snapshot"`
	Carried            int                             `json:"carried" jsonschema:"results the run would carry forward instead of executing"`
	CarriedJobs        []projectrun.CarriedJobPreview  `json:"carried_jobs" jsonschema:"each carried result and the attempt that produced it, when recorded"`
	SourceRun          string                          `json:"source_run,omitempty" jsonschema:"saved run whose results the selection references"`
	BypassedQueueJobs  int                             `json:"bypassed_queue_jobs,omitempty" jsonschema:"jobs left in the next queue because the run uses the saved source instead"`
	OmittedSourceJobs  []string                        `json:"omitted_source_jobs,omitempty" jsonschema:"failed or unfinished jobs in the latest run not represented in a non-empty queue"`
	Revision           string                          `json:"revision" jsonschema:"revision to pass to rotari_start_run"`
	Warnings           []string                        `json:"warnings,omitempty" jsonschema:"environment, ignored defaults, overlapping reruns and declared-output warnings"`
	TotalEstimate      *projectrun.RunDurationEstimate `json:"total_estimate" jsonschema:"estimated run duration from the job medians, as if every job ran at once (concurrency 0); null when any job has no estimate"`
	// UncommittedFiles is always a list, empty when every file is held.
	UncommittedFiles []projectrun.UncommittedFile `json:"uncommitted_files" jsonschema:"scripts and Python files the executed jobs run that the commit the run records would not hold: commit them first to record the code the run executes"`
	Smoke            *SmokePreviewOutput          `json:"smoke,omitempty" jsonschema:"with smoke: the trial that runs first"`
	CWDSource        string                       `json:"cwd_source" jsonschema:"request when the run is planned from the cwd given, server when from the MCP server's working directory"`
}

type StartRunOutput struct {
	Environment        model.RunEnvironment `json:"environment"`
	EnvironmentSummary string               `json:"environment_summary"`
	Options            map[string]RunOption `json:"options,omitempty"`
	Project            string               `json:"project" jsonschema:"project the run runs in: for a smoke run, PROJECT.smoke"`
	RunID              string               `json:"run_id"`
	SmokeOf            string               `json:"smoke_of,omitempty" jsonschema:"for a smoke run: the project whose run it tries; rotari_wait_run returns its verdicts as smoke"`
	SourceRun          string               `json:"source_run,omitempty"`
	BypassedQueueJobs  int                  `json:"bypassed_queue_jobs,omitempty" jsonschema:"jobs left in the next queue because the run uses the saved source instead"`
	OmittedSourceJobs  []string             `json:"omitted_source_jobs,omitempty"`
	InterruptedRuns    []string             `json:"interrupted_runs,omitempty" jsonschema:"unresolved interrupted runs whose jobs may still be running; recover before reusing their results"`
	Warnings           []string             `json:"warnings,omitempty" jsonschema:"environment, ignored defaults, scheduler allocation, overlapping reruns and declared-output warnings"`
	CWDSource          string               `json:"cwd_source" jsonschema:"request when the run started from the cwd given, server when from the MCP server's working directory"`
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
	plan.Warnings = agentWarnings(plan.Warnings, baseDir)
	return plan, err
}

func (tools writeTools) runPlanRequest(paths state.ProjectPaths, cwd string, input RunInput) (RunConfig, projectrun.PlanRequest, error) {
	resolved := RunConfig{Request: server.Request{PartialArray: true}}
	var plan projectrun.PlanRequest
	if tools.options.RunConfig != nil {
		var err error
		resolved, err = tools.options.RunConfig(paths, cwd, input)
		if err != nil {
			return resolved, plan, err
		}
	}
	resolved.Warnings = append(resolved.Warnings, tools.options.RunWarnings...)
	request := &resolved.Request
	resolved.Warnings = append(resolved.Warnings, request.Environment.Warnings()...)
	resolved.Warnings = append(resolved.Warnings, interruptedRunWarnings(paths.BaseDir)...)
	request.CWD, request.MatchBy = cwd, model.MatchByIDAndFingerprint
	request.UseResubmitOptions = input.UseResubmitOptions
	if input.WatchDirs != nil {
		request.WatchDirs = input.WatchDirs
		if resolved.Options != nil {
			resolved.Options["watch-dir"] = RunOption{Value: strings.Join(input.WatchDirs, ","), Source: "request"}
		}
	}
	if input.Retry {
		request.Selection = model.ResultSelection(true, true, false)
	}
	if input.Smoke {
		if request.Smoke == nil {
			return resolved, plan, errors.New("this MCP server cannot start smoke runs")
		}
		settings := request.Smoke.Settings
		if len(settings.ExpectWritten) > 0 && len(request.WatchDirs) == 0 {
			return resolved, plan, errors.New("the [smoke] expect_written patterns check the files jobs wrote in watched directories; pass watch_dirs, as rotari run --smoke --watch-dir DIR does")
		}
		if err := settings.Validate(len(request.WatchDirs) > 0); err != nil {
			return resolved, plan, err
		}
	}
	for key, option := range resolved.Options {
		option.Value = report.RedactPatterns(option.Value)
		resolved.Options[key] = option
	}
	// Bind approval to effective settings, not unrelated config edits or
	// the names of the files that supplied those settings.
	options := *request
	options.Environment = request.Environment.WithoutPath()
	options.FileConfig, options.ConcurrencySources = nil, nil
	data, err := json.Marshal(options)
	if err != nil {
		return resolved, plan, err
	}
	request.OptionsRevision = fmt.Sprintf("%x", sha256.Sum256(data))
	plan = projectrun.PlanRequest{
		CWD: cwd, Executor: request.Executor, ExecutorOptions: request.ExecutorOptions, Settings: request.ExecutorSettings,
		WatchDirs: request.WatchDirs, ExpectWritten: request.ExpectWritten, LocalConcurrency: request.LocalConcurrency,
		Selection: request.Selection, PartialArray: request.PartialArray, MatchBy: request.MatchBy,
		UseResubmitOptions: request.UseResubmitOptions,
		FileConfig:         request.FileConfig, OptionsRevision: request.OptionsRevision,
	}
	if err := configureRunSource(paths, &plan, input.RunID); err != nil {
		return resolved, plan, err
	}
	request.SourceRunID, request.SourcePolicy = plan.SourceRunID, string(plan.SourcePolicy)
	return resolved, plan, nil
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
	configured, request, err := tools.runPlanRequest(paths, cwd, input)
	if err != nil {
		return RunPreviewOutput{}, err
	}
	request.IncludeEstimates = true
	var trial *SmokePreviewOutput
	var planned projectrun.PlannedRun
	var revision string
	if input.Smoke {
		smokeTrial, err := smoke.Plan(tools.runner(), paths, request, "", configured.Request.Smoke.Settings)
		if err != nil {
			return RunPreviewOutput{}, err
		}
		planned, revision = smokeTrial.Planned, smokeTrial.Revision
		trial = &SmokePreviewOutput{Project: smoke.ProjectName(paths.ProjectName), Try: smokeTrial.JobIDs(), ThenRun: input.ThenRun}
	} else if planned, revision, err = tools.runner().PreviewRun(paths, nil, request, ""); err != nil {
		return RunPreviewOutput{}, err
	}
	carriedJobs, err := projectrun.CarriedJobPreviews(planned)
	if err != nil {
		return RunPreviewOutput{}, err
	}
	output := RunPreviewOutput{
		Environment: configured.Request.Environment.WithoutPath(), EnvironmentSummary: configured.Request.Environment.Summary(true),
		Project: paths.ProjectName, Execute: []PlannedJob{}, Carried: len(planned.Plan.CarriedResults), CarriedJobs: carriedJobs,
		SourceRun: planned.SourceRunID, OmittedSourceJobs: planned.OmittedSourceJobs, Revision: revision,
		BypassedQueueJobs: planned.BypassedQueueJobs,
		Warnings:          agentWarnings(append(planned.Warnings, configured.Warnings...), paths.BaseDir), UncommittedFiles: projectrun.UncommittedCode(planned, cwd), TotalEstimate: planned.TotalEstimate, Smoke: trial,
		Options:   configured.Options,
		CWDSource: cwdSource,
	}
	for _, job := range model.QueueToJobs(planned.Queue.Commands) {
		output.Jobs++
		if planned.Plan.Execute[job.ID] {
			output.Execute = append(output.Execute, PlannedJob{
				ID: job.ID, Name: job.Name, DependsOnRerun: planned.Plan.RerunDependencies[job.ID], Estimate: planned.Estimates[job.ID],
				ResubmitOptionCount: len(planned.Plan.ResubmitOptions[job.ID]),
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
	configured, request, err := tools.runPlanRequest(paths, cwd, input.RunInput)
	if err != nil {
		return StartRunOutput{}, err
	}
	runPaths := paths
	start := configured.Request
	if input.RunName != "" {
		start.RunName = input.RunName
		if configured.Options != nil {
			configured.Options["run-name"] = RunOption{Value: report.RedactPatterns(input.RunName), Source: "request"}
		}
	}
	if err := model.ValidateReservedName("run name", start.RunName); err != nil {
		return StartRunOutput{}, err
	}
	if input.Smoke {
		if runPaths, err = state.ResolveProjectPaths(baseDir, smoke.ProjectName(paths.ProjectName)); err != nil {
			return StartRunOutput{}, err
		}
	}
	repeated, err := projectrun.StartAccepted(runPaths, input.IfRevision)
	if err != nil {
		return StartRunOutput{}, errors.New(hideBaseDir(err.Error(), baseDir))
	}
	var planned projectrun.PlannedRun
	var previewErr error
	if input.Smoke {
		var smokeTrial smoke.Trial
		smokeTrial, previewErr = smoke.Plan(tools.runner(), paths, request, input.IfRevision, start.Smoke.Settings)
		planned = smokeTrial.Planned
	} else {
		planned, _, previewErr = tools.runner().PreviewRun(paths, nil, request, input.IfRevision)
	}
	if previewErr != nil && !repeated && !errors.Is(previewErr, project.ErrRevisionChanged) {
		return StartRunOutput{}, previewErr
	}
	start.Op, start.QueueName, start.Async = server.OpRun, runPaths.ProjectName, true
	start.Note, start.IfRevision = note, input.IfRevision
	start.SourceRunExplicit = input.RunID != "" || start.SourceProject != ""
	start.StartedBy = &model.StartedBy{Interface: model.StartedByMCP, Actor: tools.options.Actor}
	response, err := tools.options.StartRun(runPaths, start)
	if err != nil {
		return StartRunOutput{}, err
	}
	if !response.OK {
		return StartRunOutput{}, errors.New(response.Message)
	}
	smokeOf := ""
	if start.Smoke != nil {
		smokeOf = paths.ProjectName
	}
	return StartRunOutput{
		Environment: start.Environment.WithoutPath(), EnvironmentSummary: start.Environment.Summary(true),
		Project: runPaths.ProjectName, RunID: response.RunID, SmokeOf: smokeOf,
		SourceRun: planned.SourceRunID, OmittedSourceJobs: planned.OmittedSourceJobs,
		BypassedQueueJobs: response.BypassedQueueJobs,
		InterruptedRuns:   response.InterruptedRuns,
		Warnings:          agentWarnings(append(response.Warnings, configured.Warnings...), baseDir),
		Options:           configured.Options,
		CWDSource:         cwdSource,
	}, nil
}

// interruptedRunWarnings names the interrupted runs of baseDir, whichever
// project a run is for, as the CLI's warnInterruptedRuns does, pointing to
// rotari_preview_continue instead of a command with a path.
func interruptedRunWarnings(baseDir string) []string {
	runs, err := runview.InterruptedRuns(baseDir)
	var warnings []string
	notice := runview.InterruptedRunsNotice(runs, func(run runview.InterruptedRun) string {
		return "rotari_preview_continue with project " + strconv.Quote(run.Project) + " and run_id " + run.RunID
	})
	if notice != "" {
		warnings = append(warnings, notice)
	}
	if err != nil {
		warnings = append(warnings, "cannot check every project for interrupted runs: "+hideBaseDir(err.Error(), baseDir))
	}
	return warnings
}
