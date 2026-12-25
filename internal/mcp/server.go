// Package mcp exposes rotari state through the Model Context Protocol.
package mcp

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/report"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/state"
)

type GetJobInfoInput struct {
	RunID string `json:"run_id" jsonschema:"exact run ID containing the job"`
	JobID string `json:"job_id" jsonschema:"exact job ID to inspect"`
}

type GetJobInfoOutput struct {
	Project string `json:"project"`
	RunID   string `json:"run_id"`
	JobID   string `json:"job_id"`
	Report  string `json:"report"`
}

// NewServer creates an MCP server for the runs and basedirs registered under
// masterDir. options supplies what its tools that change state need.
func NewServer(masterDir string, options Options) *mcpsdk.Server {
	writes := writeTools{masterDir: masterDir, options: options}
	notices := newSessionNotices()
	server := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:    "rotari",
		Version: "0.1.0",
	}, &mcpsdk.ServerOptions{
		Instructions: "Inspect and run rotari projects. Start with rotari_list_projects to find recent runs and their results, " +
			"then rotari_run_summary for a run's failures grouped by cause (rotari_wait_run waits for a running one), rotari_get_job_info for one job's evidence, " +
			"and rotari_compare_runs to see what a later run fixed; rotari_host_report shows whether a host has failed jobs in other runs and projects too; leave what you concluded with rotari_note on the run or one attempt. " +
			"For a word to whoever opens a Web UI page next, use rotari_stickies_add, and check rotari_stickies_list for notes left for you. Runs are named by run ID; the server finds their state directory " +
			"and project itself and returns no absolute paths. Paths and hostnames in logs and evidence are redacted where detected. " +
			"To change a project, preview first (rotari_preview_import, rotari_preview_run), show the user what will happen, " +
			"check the preview's environment (MCP defaults to NONE; ask the user to declare [environment] if needed), " +
			"then apply with the preview's revision (rotari_import, rotari_start_run); a changed project or run settings require a new preview. " +
			"To stop or pause a running run, list its jobs with rotari_preview_job_control, then call rotari_cancel, rotari_suspend, or rotari_resume with its run_id. " +
			"To clear a queue, use rotari_preview_reset and rotari_reset; to continue an interrupted run with supported recovery state, preview with rotari_preview_continue and apply with rotari_continue; use rotari_preview_unlock and rotari_unlock only to release it and rerun jobs.",
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_list_projects",
		Description: "List the projects of every registered rotari state directory with their state, queue size, run count, and last run's ID, status, and failed job count.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, _ ListProjectsInput) (ListProjectsOutput, error) {
		output, err := listProjects(masterDir)
		return output, err
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_run_summary",
		Description: "Summarize one run: job counts, and failed and blocked jobs grouped by cause, each with up to 10 of its jobs (all_jobs lists all), exit codes, an example evidence line, the attempt to inspect, and a suggested fix. For a smoke run, smoke holds each trial job's verdict and the real run it started.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input RunSummaryInput) (RunSummaryOutput, error) {
		output, err := runSummary(masterDir, input)
		return output, err
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_wait_run",
		Description: "Wait up to timeout_seconds for a run to stop running, or with until_failure for a job to fail with no retry left, as rotari wait does, then return the run's summary as rotari_run_summary does and the reason it returned. Use it instead of polling rotari_run_summary.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, input WaitRunInput) (WaitRunOutput, error) {
		return waitRun(ctx, masterDir, input)
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_get_job_info",
		Description: "Return a redacted AI-oriented report for one rotari job, including its status, result, what rotari probe found on its node, diagnosis, and the log lines around the diagnosis evidence.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input GetJobInfoInput) (GetJobInfoOutput, error) {
		output, err := getJobInfo(masterDir, input)
		return output, err
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_note",
		Description: "Add a note to a run (run_id) or to one job attempt (attempt_id), as rotari note does: what a result showed or why the run was made. Notes are appended, never replaced, and change no project revision, so there is no preview; rotari_run_summary and rotari_compare_runs return them. If the outcome is unknown, check rotari_run_summary before calling again, or the note is added twice.",
		Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(false)},
	}, func(_ context.Context, input NoteInput) (NoteOutput, error) {
		return addNote(masterDir, input)
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_host_report",
		Description: "Gather, per host, how job attempts in the registered state directories (or basedir_ref's, or one project's) ended there within since (default 7d), as rotari host-report does: each executed attempt counted once on its host, failures by cause, the runs whose failures by node flagged the host with the Slurm exclude_option (succeeded_after_flag when a job succeeded there since, or a probe since met every requirement the jobs failed on; probe_passed_after_flag alone means that a probe passed without checking why they failed), and the node facts of its newest rotari probe report. Flagged hosts with no success since come first. It is what the jobs saw on each host when they ran there, not the host's current state. Changes nothing.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input HostReportInput) (HostReportOutput, error) {
		return hostReport(masterDir, input, time.Now())
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_stickies_list",
		Description: "List the sticky notes people and agents left on Web UI pages, as rotari stickies list does: every registered state directory's, or one's (basedir_ref), most recently updated first, with their IDs. Paths and hostnames in the text are redacted. Check it for notes left for you. Changes nothing.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input StickiesListInput) (StickiesListOutput, error) {
		return listStickies(masterDir, input)
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_stickies_add",
		Description: "Put a sticky note on a Web UI page for whoever opens it next, as rotari stickies add does: a question, or what to look at first; project puts it on the project's page. With notify, it also appears in the Web inbox. Returns the note with its ID. If the outcome is unknown, check rotari_stickies_list before calling again, or the note is added twice.",
		Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(false)},
	}, func(_ context.Context, input StickiesAddInput) (StickyChangeOutput, error) {
		return addSticky(masterDir, input)
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_stickies_append",
		Description: "Add text on a new line to an existing sticky note, found by its ID, as rotari stickies append does; use it to follow up on a note rather than adding another. Returns the note as saved. If the outcome is unknown, check rotari_stickies_list before calling again, or the line is added twice.",
		Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(false)},
	}, func(_ context.Context, input StickiesAppendInput) (StickyChangeOutput, error) {
		return appendSticky(masterDir, input)
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_check_project",
		Description: "Report whether a project's queued run can start: its state (ready, empty, running, locked, or interrupted), queued job count, lock, and declared-output collision warnings, after validating the queue's jobs, dependencies, and executors.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input CheckProjectInput) (CheckProjectOutput, error) {
		output, err := checkProject(masterDir, input)
		return output, err
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_compare_runs",
		Description: "Compare two runs of one project: which jobs were fixed, still fail, or newly fail, each run's failure cause and whether it changed, and which job definitions changed. Jobs that did not change are only counted, and at most 20 changed jobs are listed, unless all_jobs is set.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input CompareRunsInput) (CompareRunsOutput, error) {
		output, err := compareRuns(masterDir, input)
		return output, err
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_export_run",
		Description: "Export a finished run as a workflow manifest, as rotari export RUN_ID does, for reading: environment values, executor options, and paths are redacted, so it cannot be imported until they are replaced with real values.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input ExportRunInput) (ExportRunOutput, error) {
		output, err := exportRun(masterDir, input)
		return output, err
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_preview_import",
		Description: "Preview importing a workflow manifest into a project's queue, as rotari import --dry-run does: the jobs it would queue with their statuses (an array's tasks counted by status), status counts, the source jobs it would drop, and the project revision; detail adds each command and source attempt. Changes nothing.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input ImportInput) (ImportOutput, error) {
		output, err := writes.importManifest(input, project.Guard{DryRun: true})
		return output, err
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_import",
		Description: "Import a workflow manifest into a project's queue, as rotari import does, only if the project is still at the revision rotari_preview_import returned. Returns the plan's summary, as the preview does, and the new revision.",
		Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(true)},
	}, func(_ context.Context, input ApplyImportInput) (ImportOutput, error) {
		if input.IfRevision == "" {
			return ImportOutput{}, errors.New("if_revision is required; take it from rotari_preview_import")
		}
		output, err := writes.importManifest(input.ImportInput, project.Guard{IfRevision: input.IfRevision})
		return output, err
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_preview_run",
		Description: "Preview a run of a project, as rotari run --dry-run (or with retry, rotari retry --dry-run) does: the jobs it would execute with historical duration estimates and an estimated total duration, each carried result's resolved status and source and producing attempt when recorded, the saved source run, any failed or unfinished jobs in that run omitted by a non-empty queue, the project revision, and the scripts and Python files the executed jobs run that the commit the run records would not hold (uncommitted_files; commit them first). A saved-run source is built into the run snapshot without changing the next queue. With smoke, it also returns the trial that would run first. Changes nothing in rotari; checking a jj repository snapshots its working copy, as any jj command does.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(ctx context.Context, input RunInput) (RunPreviewOutput, error) {
		output, err := writes.previewRun(input)
		if err == nil {
			output.Warnings = notices.filter(ctx, agentNoticeKey(input), output.Warnings)
		}
		return output, err
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_start_run",
		Description: "Start a run of a project in the background, as rotari run --async (or with retry, rotari retry --async) does, only if the project is still at the revision rotari_preview_run returned. Repeating the same accepted request with the same if_revision returns its run ID; different inputs at that revision are refused. A fresh preview is a distinct request. A saved-run source leaves the next queue untouched. With smoke, it starts the trial instead, as rotari run --smoke --async does, in project PROJECT.smoke; with then_run, the trial starts the real run once every job passed. Returns the run ID and the source jobs omitted by a non-empty queue; follow the run with rotari_wait_run, whose smoke field holds a smoke run's verdicts and the real run it started.",
		Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(false)},
	}, func(ctx context.Context, input StartRunInput) (StartRunOutput, error) {
		output, err := writes.startRun(input)
		if err == nil {
			output.Warnings = notices.filter(ctx, agentNoticeKey(input.RunInput), output.Warnings)
		}
		return output, err
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_preview_reset",
		Description: "Preview clearing a project's queue for the next run, as rotari reset --dry-run does: how many queued jobs it would remove and the project revision. An active or interrupted run is left untouched. Changes nothing.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input ResetInput) (ResetOutput, error) {
		return writes.reset(input, project.Guard{DryRun: true})
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_reset",
		Description: "Clear a project's queue for the next run, as rotari reset does, and keep run history. An active or interrupted run is left untouched. To recover an interrupted run, use rotari_preview_unlock and rotari_unlock; confirm first that its jobs have stopped.",
		Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(true)},
	}, func(_ context.Context, input ApplyResetInput) (ResetOutput, error) {
		return writes.applyReset(input)
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_preview_unlock",
		Description: "Preview releasing an interrupted run, as rotari unlock --dry-run does: coordinator identity and ownership, allowed/refusal_code, recorded job status and the project revision. Use rotari_preview_continue first when the run has saved recovery state and supported executions. Unknown ownership needs assume_stopped; verified live ownership cannot be overridden. Execution termination is not checked. Changes nothing.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input UnlockInput) (UnlockOutput, error) {
		return writes.unlock(input, project.Guard{DryRun: true})
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_unlock",
		Description: "Release an interrupted run only at the preview's revision, reassessing coordinator ownership before applying. Unknown ownership requires assume_stopped; verified live ownership is always refused, even without a run lock. Leaves the queue intact. Execution termination is not checked: independently confirm jobs stopped. Prefer rotari_preview_continue and rotari_continue when supported recovery state is available; after release use rotari_preview_run and rotari_start_run with retry and run_id.",
		Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(true)},
	}, func(_ context.Context, input ApplyUnlockInput) (UnlockOutput, error) {
		return writes.applyUnlock(input)
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_preview_continue",
		Description: "Assess continuing an interrupted run under a replacement coordinator. Reports results to keep, stopped attempts to import, active attempts to monitor, jobs never submitted, uncertain executions, environment differences, and a revision. Changes nothing.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input ContinueInput) (ContinueOutput, error) {
		return writes.previewContinue(input)
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_continue",
		Description: "Continue the same interrupted run only at rotari_preview_continue's revision. Reattaches supported active work without resubmitting it and starts the supervisor asynchronously. Live coordinator ownership always refuses takeover; unknown ownership requires assume_stopped; uncertain executions and active SSH work are refused.",
		Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(false)},
	}, func(_ context.Context, input ApplyContinueInput) (ContinueOutput, error) {
		return writes.continueRun(input)
	})
	addTool(server, masterDir, &mcpsdk.Tool{
		Name:        "rotari_preview_job_control",
		Description: "List the unfinished jobs of a running run that cancel (running and pending jobs), suspend, or resume (running jobs) would act on, optionally only those with given names. Changes nothing.",
		Annotations: &mcpsdk.ToolAnnotations{ReadOnlyHint: true},
	}, func(_ context.Context, input JobControlInput) (JobControlPreview, error) {
		return writes.previewJobControl(input)
	})
	for _, control := range []struct {
		operation, description string
		destructive            bool
	}{
		{"cancel", "Cancel jobs of a running run, as rotari cancel --run-id does: the job_ids from rotari_preview_job_control, or without them the whole run, which then starts no more jobs. Cancelled jobs do not resume; rerun them with rotari_start_run and retry.", true},
		{"suspend", "Suspend running jobs of a running run, as rotari suspend --run-id does: the job_ids from rotari_preview_job_control, or without them every running job. rotari_resume continues them.", false},
		{"resume", "Resume suspended jobs of a running run, as rotari resume --run-id does: the job_ids from rotari_preview_job_control, or without them every running job.", false},
	} {
		operation := control.operation
		addTool(server, masterDir, &mcpsdk.Tool{
			Name:        "rotari_" + operation,
			Description: control.description,
			Annotations: &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(control.destructive)},
		}, func(_ context.Context, input ControlJobsInput) (ControlJobsOutput, error) {
			return writes.controlJobs(input, operation)
		})
	}
	return server
}

// addTool adds a tool whose errors name no state directory; see
// hideStateDirs. Every tool is added through it.
func addTool[In, Out any](server *mcpsdk.Server, masterDir string, tool *mcpsdk.Tool, handle func(context.Context, In) (Out, error)) {
	mcpsdk.AddTool(server, tool, func(ctx context.Context, request *mcpsdk.CallToolRequest, input In) (*mcpsdk.CallToolResult, Out, error) {
		output, err := handle(withSession(ctx, request.Session), input)
		var refusal *project.UnlockRefusedError
		if errors.As(err, &refusal) {
			return &mcpsdk.CallToolResult{
				IsError:           true,
				Content:           []mcpsdk.Content{&mcpsdk.TextContent{Text: hideStateDirs(masterDir, err).Error()}},
				StructuredContent: output,
			}, output, nil
		}
		return nil, output, hideStateDirs(masterDir, err)
	})
}

// hideStateDirs replaces in err's message each directory registered under
// masterDir with BASEDIR, and masterDir with MASTERDIR.
func hideStateDirs(masterDir string, err error) error {
	if err == nil {
		return nil
	}
	baseDirs, _, _ := basedirregistry.Discover(masterDir)
	// A longer directory is replaced first, so one nested in another is not
	// left partly named.
	sort.Slice(baseDirs, func(i, j int) bool { return len(baseDirs[i]) > len(baseDirs[j]) })
	message := err.Error()
	for _, baseDir := range baseDirs {
		message = hideBaseDir(message, baseDir)
	}
	return errors.New(strings.ReplaceAll(message, masterDir, "MASTERDIR"))
}

// hideBaseDir replaces baseDir in text with BASEDIR.
func hideBaseDir(text, baseDir string) string {
	if baseDir == "" {
		return text
	}
	return strings.ReplaceAll(text, baseDir, "BASEDIR")
}

// agentWarnings is warnings as the agent tools return them, without baseDir's
// path or others detected in them, such as a declared output's.
func agentWarnings(warnings []string, baseDir string) []string {
	if warnings == nil {
		return nil
	}
	hidden := make([]string, len(warnings))
	for index, warning := range warnings {
		// This one is recognized by its exact text, and its PATH is no secret.
		if hidden[index] = warning; !isDefaultEnvironmentWarning(warning) {
			hidden[index] = report.RedactPatterns(hideBaseDir(warning, baseDir))
		}
	}
	return hidden
}

func boolPointer(value bool) *bool {
	return &value
}

// getJobInfo builds the redacted report for one explicitly selected job of a
// run registered under masterDir.
func getJobInfo(masterDir string, input GetJobInfoInput) (GetJobInfoOutput, error) {
	location, err := resolve.RegisteredRun(masterDir, input.RunID)
	if err != nil {
		return GetJobInfoOutput{}, err
	}
	paths, err := state.ResolveProjectPaths(location.BaseDir, location.ProjectName)
	if err != nil {
		return GetJobInfoOutput{}, err
	}
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	jobReport, err := report.Build(store, paths, location.RunID, input.JobID, false, "", true)
	if err != nil {
		return GetJobInfoOutput{}, err
	}
	return GetJobInfoOutput{
		Project: location.ProjectName,
		RunID:   location.RunID,
		JobID:   input.JobID,
		Report:  jobReport,
	}, nil
}

// agentNoticeKey names the project of a run request for sessionNotices.
func agentNoticeKey(input RunInput) string {
	return input.BaseDirRef + "\x00" + input.Project
}
