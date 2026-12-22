package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/state"
)

const machineSchemaVersion = 1

// Only the foreground command writes this record. Wait workers produce
// their own per-run replies, including errors.
type machineInvocation struct {
	message string
	replied bool
}

var machineCLI *machineInvocation

func wantsMachineReply(command string, args []string) bool {
	switch command {
	case "add", "run", "retry", "show", "wait", "lineage", "status":
		options, _ := configInvocationOptions(args)
		if values := options["json"]; len(values) != 0 {
			value := values[len(values)-1]
			on, _ := strconv.ParseBool(value)
			return value == "" || on
		}
	}
	return false
}

func printMachineJSON(value any) int {
	if machineCLI != nil {
		machineCLI.replied = true
	}
	if err := json.NewEncoder(os.Stdout).Encode(value); err != nil {
		printErrorf("failed to write JSON: %v", err)
		return 4
	}
	return 0
}

func usageCode(jsonMode bool) int {
	if jsonMode || machineCLI != nil {
		return 2
	}
	return 1
}

func optionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

type machineRunResult struct {
	Concurrency *model.RunConcurrency `json:"concurrency,omitempty"`
	// Waits counts the active run's waits by kind and its executors'
	// occupied slots.
	Waits         *runview.WaitSummary `json:"waits,omitempty"`
	SchemaVersion int                  `json:"schema_version"`
	Project       string               `json:"project"`
	RunID         string               `json:"run_id"`
	runEnvironmentReport
	serverinternal.QueueBypass
	State      string  `json:"state"`
	StartedAt  *string `json:"started_at"`
	FinishedAt *string `json:"finished_at"`
	// Error is why the run failed after it was accepted; see
	// runview.RunError.
	Error    string           `json:"error,omitempty"`
	Attempts []machineAttempt `json:"attempts"`
	Warnings []string         `json:"warnings,omitempty"`
	// RunWarnings are the warnings the run journaled in its progress; see
	// runview.RunWarnings.
	RunWarnings  *state.RunWarnings     `json:"run_warnings,omitempty"`
	Interruption *model.RunInterruption `json:"interruption,omitempty"`
	// Smoke is a smoke run's trial and verdicts.
	Smoke *smoke.Record `json:"smoke,omitempty"`
}

type machineAttempt struct {
	WaitReason string `json:"wait_reason,omitempty"`
	// Wait classifies WaitReason for programs; see runview.Wait.
	Wait              *runview.Wait    `json:"wait,omitempty"`
	JobID             string           `json:"job_id"`
	AttemptID         *string          `json:"attempt_id"`
	SlurmJobID        *string          `json:"slurm_job_id"`
	State             string           `json:"state"`
	ExitCode          *int             `json:"exit_code"`
	Message           *string          `json:"message"`
	FailureStage      *string          `json:"failure_stage"`
	SubmissionFailure *string          `json:"submission_failure"`
	Evidence          *machineEvidence `json:"evidence"`
}

type machineEvidence struct {
	model.SlurmAllocation
	JobID       string              `json:"job_id"`
	Squeue      *machineObservation `json:"squeue"`
	Sacct       *machineObservation `json:"sacct"`
	WrapperExit *int                `json:"wrapper_exit"`
	Source      *string             `json:"source"`
}

type machineObservation struct {
	State string  `json:"state"`
	Error *string `json:"error"`
}

func machineObservationOf(query *model.SchedulerObservation) *machineObservation {
	if query == nil {
		return nil
	}
	return &machineObservation{query.State, optionalString(query.Error)}
}

// machineStateInterrupted is the machine state of a run whose coordinator
// stopped before it finished.
const machineStateInterrupted = "interrupted"

// machineRunState is the machine state of a run from its lifecycle label
// and smoke record: a smoke run that finished but whose checks failed is
// failed, as its exit code says.
func machineRunState(lifecycle string, record *smoke.Record) string {
	state := machineState(lifecycle)
	if state == "succeeded" && smokeFailed(record) {
		return "failed"
	}
	return state
}

// machineRunStateOf is machineRunState for a run whose smoke record has not
// been read.
func machineRunStateOf(paths state.ProjectPaths, runID, lifecycle string) (string, error) {
	dir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return "", err
	}
	record, err := smoke.ReadRecord(dir)
	if err != nil {
		return "", fmt.Errorf("failed to read the smoke record of run %s: %w", runID, err)
	}
	return machineRunState(lifecycle, record), nil
}

func machineState(status string) string {
	switch jobstatus.WithoutRecordedMark(status) {
	case model.StatusSuccess, "finished":
		return "succeeded"
	case "running", "suspended":
		return "running"
	case jobstatus.StatusPending, "waiting":
		return "queued"
	case "blocked", jobstatus.StatusNotStarted, model.StatusFailed:
		// A job that never ran, blocked or not started, failed for the run.
		return "failed"
	case model.StatusCancelled, model.StatusResubmitted:
		return "cancelled"
	case machineStateInterrupted:
		return machineStateInterrupted
	default:
		return "unknown"
	}
}

func machineExit(summary model.RunSummary) int {
	switch summary.Status {
	case model.StatusUnknown:
		return 4
	case model.StatusCancelled:
		return 1
	}
	if summary.ExitCode == 0 {
		return 0
	}
	// Only advise retrying if every independent failure was a submission
	// that is known not to have reached the scheduler.
	temporary, permanent := false, false
	for _, result := range summary.Results {
		if result.OutcomeUnknown {
			return 4
		}
		if result.ExitCode == 0 || model.IsBlockedResult(result) {
			continue
		}
		if result.SubmissionFailure == model.SubmissionUnavailable {
			temporary = true
		} else {
			permanent = true
		}
	}
	if temporary && !permanent {
		return 3
	}
	return 1
}

// machineRunBetweenReads runs between machineRun's two reads of the run's
// state; tests set it to finish a run at that moment.
var machineRunBetweenReads = func() {}

func machineRun(paths state.ProjectPaths, runID string, assessInterruption bool) (machineRunResult, error) {
	output := machineRunResult{SchemaVersion: machineSchemaVersion, Project: paths.ProjectName, RunID: runID, Attempts: []machineAttempt{}}
	dir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return output, err
	}
	runContext, err := state.LoadContext(jsonStore(), dir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return output, err
	}
	if runContext.Coordinator != nil {
		output.Warnings = runContext.Coordinator.Scheduler.Warnings()
	}
	output.Concurrency = runContext.Concurrency
	if env := runContext.Environment; env != nil {
		output.runEnvironmentReport = environmentReport(*env, runContext.StartedBy != nil && runContext.StartedBy.Interface == model.StartedByMCP)
		output.Warnings = append(output.Warnings, env.Warnings()...)
	}
	// PhaseFrom needs the lock read before the summary: a run that ends
	// between the two reads then reads as running, not as neither.
	inspection, err := project.InspectWithoutCleanup(paths)
	if err != nil {
		return output, err
	}
	machineRunBetweenReads()
	files, err := state.LoadRunSnapshot(dir)
	if err != nil {
		return output, err
	}
	if output.Smoke, err = smoke.ReadRecord(dir); err != nil {
		return output, fmt.Errorf("failed to read the smoke record of run %s: %w", runID, err)
	}
	if files.SummaryErr != nil && !errors.Is(files.SummaryErr, os.ErrNotExist) {
		return output, files.SummaryErr
	}
	phase := project.PhaseFrom(inspection, runID, files.SummaryErr == nil)
	if assessInterruption && phase == project.RunPhaseInterrupted {
		if output.Interruption, err = runview.LoadInterruption(paths, runID, nil); err != nil {
			return output, err
		}
	}
	output.State = machineRunState(runview.LifecycleLabel(phase, files.Summary), output.Smoke)
	output.StartedAt = optionalString(files.Summary.StartedAt)
	output.FinishedAt = optionalString(files.Summary.FinishedAt)
	output.Error = runview.RunError(files.Summary)
	if warnings, err := runview.RunWarnings(dir); err != nil {
		return output, fmt.Errorf("failed to read the warnings of run %s: %w", runID, err)
	} else if warnings.Count > 0 {
		output.RunWarnings = &warnings
	}
	if output.StartedAt == nil {
		if current, ok := inspection.Run(runID); ok && current.Info.RunID == runID {
			output.StartedAt = optionalString(current.Info.StartedAt)
		}
	}
	queue, err := files.Queue()
	if err != nil {
		return output, err
	}
	results := jobstatus.RecordedResults(files)
	origins := model.QueueOriginsByJobID(queue)
	waits := runview.NewWaitSnapshot(output.Concurrency, phase == project.RunPhaseRunning)
	for _, spec := range model.QueueToJobs(queue.Commands) {
		id, jobDir, err := state.LatestAttempt(dir, spec.ID)
		if err != nil {
			return output, err
		}
		saved, ok := results[spec.ID]
		resolved := jobstatus.ReadJob(jsonStore(), jobDir, saved, ok)
		waits.Observe(spec, resolved)
		origin := origins[spec.ID]
		carried := runlineage.IsCarried(origin, id, resolved.Blocked(), ok)
		attempt, err := machineSelectedJob(paths.RunsDir, spec, jobstatus.AttemptID(id, saved, ok), jobDir, resolved, origin, carried)
		if err != nil {
			return output, err
		}
		output.Attempts = append(output.Attempts, attempt)
	}
	reasons, summary, err := waits.Summary(jsonStore(), dir, files)
	if err != nil {
		return output, err
	}
	output.Waits = summary
	for i := range output.Attempts {
		output.Attempts[i].setWait(reasons)
	}
	return output, nil
}

func (attempt *machineAttempt) setWait(waits map[string]runview.Wait) {
	if wait, ok := waits[attempt.JobID]; ok {
		attempt.WaitReason, attempt.Wait = wait.Reason, &wait
	}
}

func machineSelectedJob(runsDir string, spec model.JobSpec, id, dir string, resolved jobstatus.Job, origin *model.JobOrigin, carried bool) (machineAttempt, error) {
	if carried {
		var err error
		dir, err = jobstatus.ResultAttemptDir(runsDir, *origin)
		if err != nil {
			return machineAttempt{}, err
		}
		if id == "" {
			id = origin.AttemptID
		}
	}
	return machineJob(spec, id, dir, resolved)
}

func machineJob(spec model.JobSpec, id, dir string, resolved jobstatus.Job) (machineAttempt, error) {
	attempt := machineAttempt{JobID: spec.ID, AttemptID: optionalString(id), State: machineState(resolved.DisplayStatus(spec))}
	evidence := resolved.Attempt.Slurm
	if resolved.NotStarted != "" {
		attempt.Message = optionalString(model.NotStartedPrefix + resolved.NotStarted)
	}
	if result, ok := resolved.Result(spec); ok {
		attempt.Message = optionalString(result.Error)
		if code, known := result.KnownExitCode(); known && attempt.State != "unknown" && !model.IsBlockedResult(result) {
			attempt.ExitCode = &code
		}
		if result.Slurm != nil {
			evidence = result.Slurm
		}
		if result.SubmissionFailure != "" {
			attempt.FailureStage = optionalString("submit")
			attempt.SubmissionFailure = optionalString(result.SubmissionFailure)
		}
	}
	if evidence != nil {
		attempt.Evidence = &machineEvidence{
			SlurmAllocation: evidence.SlurmAllocation, JobID: evidence.JobID,
			Squeue: machineObservationOf(evidence.Squeue), Sacct: machineObservationOf(evidence.Sacct),
			WrapperExit: evidence.WrapperExitCode, Source: optionalString(evidence.Source),
		}
		attempt.SlurmJobID = optionalString(evidence.JobID)
		return attempt, nil
	}
	if dir == "" {
		return attempt, nil
	}
	path, err := state.ValidatedStateFile(dir, stateFileJobJSON)
	if err != nil {
		return attempt, err
	}
	var launch struct {
		SlurmJobID *string `json:"slurm_job_id"`
	}
	if err := jsonStore().ReadJSON(path, &launch); err != nil && !errors.Is(err, os.ErrNotExist) {
		return attempt, err
	}
	attempt.SlurmJobID = launch.SlurmJobID
	return attempt, nil
}
