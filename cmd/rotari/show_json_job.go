package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/usage"
)

type showJSONJob struct {
	machineAttempt
	Job      model.JobSpec    `json:"job"`
	Finished bool             `json:"finished"`
	Status   string           `json:"status"`
	Carried  bool             `json:"carried,omitempty"`
	Result   *model.JobResult `json:"result,omitempty"`
	// Artifacts are the candidates of the attempt that produced the job's
	// result, as `show -j JOB --artifacts` lists them.
	Artifacts jobstatus.ArtifactListing `json:"artifacts"`
	// Attempts lists the job's attempts in this run, oldest first, each
	// with its own hosts, times, and allocated resource-hours.
	Attempts []showJSONAttempt `json:"attempts,omitempty"`
	Usage    usage.UsageTotals `json:"usage"`
	// ResubmitExecutorOptions are the executor options resubmit requests
	// added to the job's later attempts in this run.
	ResubmitExecutorOptions []string `json:"resubmit_executor_options,omitempty"`
	// Label is the label of the attempt the job shows (the one that
	// produced a carried result), and LabelError why its file cannot be
	// read.
	Label      string `json:"label,omitempty"`
	LabelError string `json:"label_error,omitempty"`
}

// showJSONAttempt is one attempt of a job, as jobstatus.ListAttempts reads
// it.
type showJSONAttempt struct {
	machineAttempt
	ID           string           `json:"id"`
	Number       int              `json:"attempt_number"`
	Status       string           `json:"status"`
	Hosts        []string         `json:"hosts,omitempty"`
	GPUs         *int             `json:"gpus,omitempty"`
	GPUsSource   string           `json:"gpus_source,omitempty"`
	CPUs         *int             `json:"cpus,omitempty"`
	CPUsSource   string           `json:"cpus_source,omitempty"`
	SubmittedAt  string           `json:"submitted_at,omitempty"`
	StartedAt    string           `json:"started_at,omitempty"`
	FinishedAt   string           `json:"finished_at,omitempty"`
	WallSeconds  *float64         `json:"wall_seconds,omitempty"`
	CPUHours     *float64         `json:"cpu_hours"`
	GPUHours     *float64         `json:"gpu_hours"`
	FailureKinds []string         `json:"failure_kinds,omitempty"`
	Result       *model.JobResult `json:"result,omitempty"`
	Label        string           `json:"label,omitempty"`
	LabelError   string           `json:"label_error,omitempty"`
}

func showJSONAttempts(runDir string, spec model.JobSpec, latest string, saved model.JobResult, hasSaved bool) ([]showJSONAttempt, error) {
	facts := jobstatus.ListAttempts(jsonStore(), runDir, spec)
	attempts := make([]showJSONAttempt, 0, len(facts))
	for _, fact := range facts {
		attempt := showJSONAttempt{ID: fact.ID, Number: fact.Number, Status: fact.Status, Hosts: fact.Hosts, GPUs: fact.GPUs, GPUsSource: fact.GPUsSource, CPUs: fact.CPUs, CPUsSource: fact.CPUsSource, SubmittedAt: fact.SubmittedAt, StartedAt: fact.StartedAt, FinishedAt: fact.FinishedAt, Result: fact.Result}
		if fact.StartedAt != "" {
			measurement, err := usage.MeasureAttempt(usage.AttemptInput{
				StartedAt: fact.StartedAt, FinishedAt: fact.FinishedAt,
				Finished: fact.Outcome.Finished(), Result: fact.Result,
				CPUs: fact.CPUs, CPUsSource: fact.CPUsSource,
				GPUs: fact.GPUs, GPUsSource: fact.GPUsSource,
			}, time.Now())
			if err != nil {
				return nil, fmt.Errorf("measure attempt %s: %w", fact.ID, err)
			}
			attempt.WallSeconds = &measurement.WallSeconds
			attempt.CPUHours = measurement.CPUHours
			attempt.GPUHours = measurement.GPUHours
		}
		dir, err := state.SpecificAttemptJobDir(runDir, spec.ID, fact.ID)
		if err != nil {
			return nil, err
		}
		attempt.machineAttempt, err = machineJob(spec, fact.ID, dir, jobstatus.ResolveAttempt(fact.Outcome, fact.ID == latest, saved, hasSaved))
		if err != nil {
			return nil, err
		}
		if fact.Result != nil && fact.Result.ExitCode != 0 {
			attempt.FailureKinds = model.FailureKinds(*fact.Result)
		}
		attempt.Label = fact.Label
		if fact.LabelErr != nil {
			attempt.LabelError = fact.LabelErr.Error()
		}
		attempts = append(attempts, attempt)
	}
	return attempts, nil
}

func loadRunConcurrency(runDir string) (*model.RunConcurrency, error) {
	context, err := state.LoadContext(jsonStore(), runDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	return context.Concurrency, err
}

// showRunJobJSON resolves each expanded job through the same status fallback
// used by the human-readable run and job views. An array command includes
// its tasks, rather than pretending that the command has one attempt. A
// non-empty attemptID resolves that attempt of the job instead of its latest.
// A non-empty selection keeps only the jobs it selects.
func showRunJobJSON(paths state.ProjectPaths, runID, jobID, attemptID, selection string) int {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		printError(err)
		return 1
	}
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		printErrorf("failed to read run: %v", err)
		return 1
	}
	queue, err := files.Queue()
	if err != nil {
		printErrorf("failed to read commands: %v", err)
		return 1
	}
	selected := selectRunJSONJobs(queue, jobID)
	if len(selected) == 0 {
		printErrorf("job %q not found in run %q", jobID, runID)
		return 1
	}
	if files.SummaryErr != nil && !os.IsNotExist(files.SummaryErr) {
		printErrorf("failed to read summary: %v", files.SummaryErr)
		return 1
	}
	output := struct {
		SchemaVersion int    `json:"schema_version"`
		State         string `json:"state"`
		BaseDir       string `json:"base_dir"`
		Project       string `json:"project_name"`
		RunID         string `json:"run_id"`
		JobID         string `json:"job_id"`
		AttemptID     string `json:"attempt_id,omitempty"`
		Lifecycle     string `json:"lifecycle"`
		// HeartbeatWarning is runview.HeartbeatWarning for a running run.
		HeartbeatWarning string                 `json:"heartbeat_warning,omitempty"`
		Interruption     *model.RunInterruption `json:"interruption,omitempty"`
		ClientStatus     model.RunClientStatus  `json:"client_status"`
		Jobs             []showJSONJob          `json:"jobs"`
		Concurrency      *model.RunConcurrency  `json:"concurrency,omitempty"`
	}{SchemaVersion: machineSchemaVersion, BaseDir: paths.BaseDir, Project: paths.ProjectName, RunID: runID, JobID: jobID, AttemptID: attemptID}
	output.Lifecycle, _ = runview.RunLifecycleLabel(paths, runID)
	output.State = machineState(output.Lifecycle)
	if output.Lifecycle == "running" {
		output.HeartbeatWarning = runview.HeartbeatWarning(paths, runID, time.Now())
	}
	if output.Lifecycle == "interrupted" {
		if output.Interruption, err = runview.LoadInterruption(paths, runID, nil); err != nil {
			printError(err)
			return 1
		}
	}
	output.ClientStatus, _ = runview.ClientStatus(paths, runID)
	if output.ClientStatus.State == "" {
		output.ClientStatus.State = "unknown"
	}
	output.Concurrency, err = loadRunConcurrency(runDir)
	if err != nil {
		printError(err)
		return 1
	}
	waits := runview.NewWaitSnapshot(output.Concurrency, output.Lifecycle == "running")
	output.Jobs, err = resolveRunJSONJobs(runDir, selected, model.QueueOriginsByJobID(queue), files, attemptID, waits)
	if err != nil {
		printError(err)
		return 1
	}
	if output.Jobs, err = filterRunJSONJobs(paths, runID, output.Jobs, selection); err != nil {
		printErrorf("failed to select jobs: %v", err)
		return 1
	}
	if err := json.NewEncoder(os.Stdout).Encode(output); err != nil {
		printErrorf("failed to write JSON: %v", err)
		return 1
	}
	return 0
}

func filterRunJSONJobs(paths state.ProjectPaths, runID string, jobs []showJSONJob, selection string) ([]showJSONJob, error) {
	if selection == "" {
		return jobs, nil
	}
	kept := make([]showJSONJob, 0, len(jobs))
	for _, entry := range jobs {
		var result model.JobResult
		if entry.Result != nil {
			result = *entry.Result
		}
		keep, err := selectsShownJob(paths, runID, entry.Job.ID, result, entry.Finished, selection, jobfilter.Filter{})
		if err != nil {
			return nil, err
		}
		if keep {
			kept = append(kept, entry)
		}
	}
	return kept, nil
}

func selectRunJSONJobs(queue model.Queue, jobID string) []model.JobSpec {
	// Expand the whole queue, so task dependencies resolve to counterparts.
	jobs := model.QueueToJobs(queue.Commands)
	var tasks []model.JobSpec
	for _, job := range jobs {
		if job.ArrayGroup == jobID {
			tasks = append(tasks, job)
		}
	}
	if len(tasks) > 0 {
		return tasks
	}
	for _, job := range jobs {
		if job.ID == jobID {
			return []model.JobSpec{job}
		}
	}
	return nil
}

func resolveRunJSONJobs(runDir string, selected []model.JobSpec, origins map[string]*model.JobOrigin, files state.RunSnapshot, attemptID string, waits *runview.WaitSnapshot) ([]showJSONJob, error) {
	results := jobstatus.RecordedResults(files)
	resubmitOptions, err := jsonStore().LoadResubmitOptions(runDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read resubmit options: %w", err)
	}
	entries := make([]showJSONJob, 0, len(selected))
	for _, spec := range selected {
		latestAttemptID, jobDir, err := state.LatestAttempt(runDir, spec.ID)
		if attemptID != "" {
			jobDir, err = state.SpecificAttemptJobDir(runDir, spec.ID, attemptID)
		}
		if err != nil {
			return nil, err
		}
		latest := attemptID == "" || attemptID == latestAttemptID
		saved, hasSummary := results[spec.ID]
		resolved := jobstatus.ResolveAttempt(jobstatus.ReadAttempt(jsonStore(), jobDir), latest, saved, hasSummary)
		if latest {
			waits.Observe(spec, resolved)
		}
		carried := latest && runlineage.IsCarried(origins[spec.ID], latestAttemptID, resolved.Blocked(), hasSummary)
		status := resolved.DisplayStatus(spec)
		if carried {
			status += " (carried)"
		}
		item := showJSONJob{Job: spec, Finished: resolved.Finished(), Status: status, Carried: carried,
			Artifacts: jobstatus.ListArtifacts(jsonStore(), filepath.Dir(runDir), model.JobOrigin{RunID: filepath.Base(runDir), JobID: spec.ID, AttemptID: attemptID})}
		if result, ok := resolved.Result(spec); ok {
			item.Result = &result
		}
		id := attemptID
		if id == "" {
			id = jobstatus.AttemptID(latestAttemptID, saved, hasSummary)
		}
		item.machineAttempt, err = machineSelectedJob(filepath.Dir(runDir), spec, id, jobDir, resolved, origins[spec.ID], carried)
		if err != nil {
			return nil, err
		}
		item.Attempts, err = showJSONAttempts(runDir, spec, latestAttemptID, saved, hasSummary)
		if err != nil {
			return nil, err
		}
		measurements := make([]usage.AttemptMeasurement, 0, len(item.Attempts))
		for _, attempt := range item.Attempts {
			if attempt.WallSeconds == nil {
				continue
			}
			measurements = append(measurements, usage.AttemptMeasurement{
				WallSeconds: *attempt.WallSeconds,
				CPUHours:    attempt.CPUHours,
				GPUHours:    attempt.GPUHours,
			})
		}
		item.Usage = usage.SumMeasurements(measurements)
		item.ResubmitExecutorOptions = resubmitOptions[spec.ID]
		var labelErr error
		item.Label, labelErr = jobstatus.ShownLabel(filepath.Dir(runDir), jobDir, origins[spec.ID], carried)
		if labelErr != nil {
			item.LabelError = labelErr.Error()
		}
		entries = append(entries, item)
	}
	reasons, err := waits.Reasons(jsonStore(), runDir, files)
	if err != nil {
		return nil, err
	}
	for i := range entries {
		entries[i].WaitReason = reasons[entries[i].JobID]
	}
	return entries, nil
}
