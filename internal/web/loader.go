package web

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/rotari-dev/rotari/internal/diagnose"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/state"
)

type QueueLoader struct {
	ProjectName string
	Paths       state.ProjectPaths
	Queue       func() (model.Queue, error)
	Inspection  project.Inspection
	Runs        func() ([]string, error) // newest first
	Summary     func(runID string) (model.RunSummary, error)
	Jobs        func(runID string, summary model.RunSummary) ([]Job, error)
	Context     func(runID string) (model.RunContext, error)
	Sources     func(runID string) (model.RunSources, bool, error)
	Notes       func(runID string) ([]model.RunNote, error)
	Samples     func(runID string) []model.LoadSample
	// Smoke reads a run's smoke record, nil for a run that is no smoke run.
	Smoke func(runID string) (*SmokeRun, error)
}

func LoadQueueState(loader QueueLoader) (QueueState, error) {
	queue, err := loader.Queue()
	if err != nil {
		return QueueState{}, err
	}
	state := QueueState{QueueName: loader.ProjectName, Queue: queue, Runs: make([]Run, 0), Servers: []ServerState{}}
	state.SetRunInspection(loader.Inspection)
	runIDs, err := loader.Runs()
	if err != nil {
		return QueueState{}, err
	}
	state.RunCount = len(runIDs)
	state.RunOrder = runIDs
	for _, runID := range runIDs {
		summary, summaryErr := loader.Summary(runID)
		if newerStateVersion(summaryErr) {
			state.Runs = append(state.Runs, unreadableRun(runID, summaryErr, loader.Inspection))
			continue
		}
		if summaryErr != nil {
			if !errors.Is(summaryErr, os.ErrNotExist) {
				return QueueState{}, fmt.Errorf("read run %s summary: %w", runID, summaryErr)
			}
			summary = UnfinishedSummary(loader.Inspection, runID)
		}
		if summary.RunID == "" {
			summary.RunID = runID
		}
		jobs, err := loader.Jobs(runID, summary)
		if newerStateVersion(err) {
			state.Runs = append(state.Runs, unreadableRun(runID, err, loader.Inspection))
			continue
		}
		if err != nil {
			return QueueState{}, err
		}
		context, contextErr := loader.Context(runID)
		if contextErr != nil {
			context = model.RunContext{}
		}
		context.LoadSamples = loader.Samples(runID)
		var notes []model.RunNote
		if loader.Notes != nil {
			if loaded, notesErr := loader.Notes(runID); notesErr == nil {
				notes = loaded
			}
		}
		for index := range jobs {
			jobs[index].NoteLabels = jobNoteLabels(notes, jobs[index])
		}
		var smokeRun *SmokeRun
		if loader.Smoke != nil {
			loaded, smokeErr := loader.Smoke(runID)
			if smokeErr != nil {
				loaded = &SmokeRun{ReadError: smokeErr.Error()}
			}
			smokeRun = loaded
		}
		phase := project.PhaseFrom(loader.Inspection, runID, summaryErr == nil)
		lifecycle := runview.LifecycleLabel(phase, summary)
		var waits *runview.WaitSummary
		if phase == project.RunPhaseRunning {
			if waits, err = setWaits(jobs, context.Concurrency); err != nil {
				return QueueState{}, fmt.Errorf("run %s: %w", runID, err)
			}
		}
		summary.Error = runview.RunError(summary)
		heartbeatWarning := ""
		var interruption *model.RunInterruption
		var released *runview.ReleasedRun
		releasedLabel := ""
		clientStatus := model.RunClientStatus{State: "unknown"}
		if loader.Paths.ProjectDir != "" {
			if lifecycle == "running" {
				heartbeatWarning = runview.HeartbeatWarning(loader.Paths, runID, time.Now())
			}
			if lifecycle == "interrupted" {
				if interruption, err = runview.LoadInterruption(loader.Paths, runID, nil); err != nil {
					return QueueState{}, err
				}
			}
			if lifecycle == "incomplete" {
				if released, err = runview.LoadReleased(loader.Paths, runID); err != nil {
					return QueueState{}, err
				}
				releasedLabel = released.Label()
			}
			if resolved, statusErr := runview.ClientStatusIn(loader.Paths, runID, phase); statusErr == nil {
				clientStatus = resolved
			}
		}
		run := Run{
			RunSummary: summary, LineageSummary: buildLineageSummary(summary, context.CWD, jobs), Jobs: jobs,
			Usage:     runUsageTotals(jobs),
			Lifecycle: lifecycle, HeartbeatWarning: heartbeatWarning, ClientStatus: clientStatus,
			Interruption: interruption, Released: released, ReleasedLabel: releasedLabel,
			ClientLabel: runview.ClientStatusLabel(clientStatus),
			CWD:         context.CWD, Context: context, Timeline: buildTimeline(summary, jobs, context.LoadSamples), Lanes: BuildJobLanes(summary.FinishedAt, timelineInputs(jobs)), Graph: BuildGraph(jobs), Running: phase == project.RunPhaseRunning, Waits: waits,
			Notes: notes, Smoke: smokeRun,
		}
		if loader.Sources != nil {
			recorded, _, sourcesErr := loader.Sources(runID)
			run.SetSources(recorded, sourcesErr)
		}
		state.Runs = append(state.Runs, run)
	}
	sort.Slice(state.Runs, func(i, j int) bool { return state.Runs[i].RunID > state.Runs[j].RunID })
	return state, nil
}

func (queue *QueueState) SetRunInspection(inspection project.Inspection) {
	queue.ActiveRuns, queue.InterruptedRuns = []RunOwner{}, []RunOwner{}
	queue.RunningRunID, queue.RunnerHost, queue.RunnerStartedAt, queue.RunnerPID = "", "", "", 0
	for _, current := range inspection.OpenRuns() {
		owner := RunOwner{RunID: current.RunID, RunName: current.Info.RunName, PID: current.Info.PID, Host: current.Info.Host, StartedAt: current.Info.StartedAt}
		if current.State == project.Running {
			queue.ActiveRuns = append(queue.ActiveRuns, owner)
		} else {
			queue.InterruptedRuns = append(queue.InterruptedRuns, owner)
		}
	}
	if len(queue.ActiveRuns) == 1 {
		owner := queue.ActiveRuns[0]
		queue.RunningRunID, queue.RunnerPID = owner.RunID, owner.PID
		queue.RunnerHost, queue.RunnerStartedAt = owner.Host, owner.StartedAt
	}
}

// UnfinishedSummary projects a missing summary without borrowing a sibling's
// name, start time, or running state.
func UnfinishedSummary(inspection project.Inspection, runID string) model.RunSummary {
	phase := project.PhaseFrom(inspection, runID, false)
	summary := model.RunSummary{RunID: runID, Status: runview.LifecycleLabel(phase, model.RunSummary{})}
	if current, ok := inspection.Run(runID); ok {
		summary.RunName, summary.StartedAt = current.Info.RunName, current.Info.StartedAt
	}
	return summary
}

func buildLineageSummary(summary model.RunSummary, cwd string, jobs []Job) runlineage.RunSummary {
	run := runlineage.Run{ID: summary.RunID, Name: summary.RunName, StartedAt: summary.StartedAt, FinishedAt: summary.FinishedAt, CWD: cwd}
	for _, job := range jobs {
		status := job.lineageStatus
		diagnoses := make([]string, 0)
		diagnosisStatus := ""
		result := model.JobResult{}
		if job.Result != nil {
			result = *job.Result
			diagnosisStatus = job.Result.DiagnosisStatus
			for _, diagnosis := range job.Result.Diagnoses {
				diagnoses = append(diagnoses, diagnosis.Name)
			}
		}
		run.Jobs = append(run.Jobs, runlineage.Job{
			Spec: model.JobSpec{ID: job.ID, Name: job.Name, ArrayTaskID: job.ArrayTaskID, Command: job.Command, WorkingDirectory: job.WorkingDirectory,
				Executor: job.Executor, ExecutorOptions: job.ExecutorOptions, Stage: job.Stage, Tags: job.Tags, GPUs: job.GPUs, CPUs: job.CPUs, DependsOn: job.DependsOn, DependsOnFinished: job.DependsOnFinished},
			Status: status, Origin: job.Origin, DiagnosisStatus: diagnosisStatus, Diagnoses: diagnoses, Result: result, Carried: job.Carried,
			Label: job.Label, LabelError: job.LabelError, Ran: job.ran,
		})
	}
	return runlineage.RunSummary{Run: runlineage.Info(run), Counts: runlineage.Summarize(run), Diagnoses: runlineage.SummarizeDiagnoses(run), Failures: runlineage.FailureGroups(run),
		Nodes: runlineage.NodeFailures(run), Origins: runlineage.SummarizeOrigins(run)}
}

// newerStateVersion reports whether err is a run file from a newer rotari.
func newerStateVersion(err error) bool {
	return errors.Is(err, state.ErrNewerStateVersion)
}

// unreadableRun keeps a run whose files come from a newer rotari in the list,
// with the reason, so the project's other runs still show.
func unreadableRun(runID string, err error, inspection project.Inspection) Run {
	return Run{RunSummary: model.RunSummary{RunID: runID, Status: "unreadable"}, Jobs: []Job{}, Unreadable: err.Error(),
		Running: project.PhaseFrom(inspection, runID, false) == project.RunPhaseRunning}
}

// LoadRunJobs reads runDir's run files and projects its jobs with LoadJobs.
func LoadRunJobs(store state.Store, runDir string, selectedAttemptID string) ([]Job, error) {
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return nil, err
	}
	return LoadJobs(store, runDir, files, selectedAttemptID)
}

// LoadJobs projects a run's jobs for the Web UI. Each job's result follows
// the shared jobstatus fallback chain. A non-empty selectedAttemptID shows
// that attempt, instead of the latest one, for its job.
func LoadJobs(store state.Store, runDir string, files state.RunSnapshot, selectedAttemptID string) ([]Job, error) {
	commands, err := files.Queue()
	if err != nil {
		return nil, err
	}
	summary := files.Summary
	results := jobstatus.RecordedResults(files)
	resubmitOptions, err := store.LoadResubmitOptions(runDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read resubmit options: %w", err)
	}
	origins := model.QueueOriginsByJobID(commands)
	taskJobs := model.QueueToJobs(commands.Commands)
	usageNow := time.Now()
	measure := jobstatus.NewRunUsage(store, runDir, usageNow)
	selectedJobID := ""
	if selectedAttemptID != "" {
		if payload, err := state.DecodeAttemptID(selectedAttemptID); err == nil {
			selectedJobID = payload.JobID
		}
	}
	matrices := make(map[string]*Matrix)
	for _, command := range commands.Commands {
		if spec := command.Matrix; spec != nil {
			matrices[command.ID] = &Matrix{GroupID: spec.GroupID, BaseName: spec.BaseName, Dimensions: spec.Dimensions, Values: spec.Values}
		}
	}
	waitRun := &runWaitSource{store: store, runDir: runDir, files: files}
	loadJob := func(jobSpec model.JobSpec) (Job, error) {
		selected := jobSpec.ID == selectedJobID
		latestAttemptID, jobDir, pathErr := state.LatestAttempt(runDir, jobSpec.ID)
		latestDir := jobDir
		if selected {
			jobDir, pathErr = state.SpecificAttemptJobDir(runDir, jobSpec.ID, selectedAttemptID)
		}
		if pathErr != nil {
			return Job{}, fmt.Errorf("invalid job ID %q: %w", jobSpec.ID, pathErr)
		}
		origin := origins[jobSpec.ID]
		summaryResult, hasSummary := results[jobSpec.ID]
		attemptID := jobstatus.AttemptID(latestAttemptID, summaryResult, hasSummary)
		attempt := jobstatus.ReadAttempt(store, jobDir)
		// Whether the job has its final result is the job's, not the
		// selected attempt's: an older attempt's own record has no summary.
		final, finalErr := jobstatus.ResolveJob(attempt, summaryResult, hasSummary).Final()
		if finalErr != nil {
			return Job{}, fmt.Errorf("job %q: %w", jobSpec.ID, finalErr)
		}
		job := Job{ID: jobSpec.ID, AttemptID: attemptID, AttemptDir: jobDir, Name: jobSpec.Name, Stage: jobSpec.Stage, Tags: jobSpec.Tags, GPUs: jobSpec.GPUs, CPUs: jobSpec.CPUs, Command: jobSpec.Command, Environment: jobSpec.Environment, WorkingDirectory: jobSpec.WorkingDirectory, Executor: jobSpec.Executor, ExecutorOptions: jobSpec.ExecutorOptions, LogMode: jobSpec.LogMode, DependsOn: jobSpec.DependsOn, DependsOnFinished: jobSpec.DependsOnFinished, DependsOnTask: jobSpec.DependsOnTask, DependsOnTaskFinished: jobSpec.DependsOnTaskFinished, Origin: origin, ArrayTaskID: jobSpec.ArrayTaskID, ArrayFirst: jobSpec.ArrayFirst, ArrayLast: jobSpec.ArrayLast, ArrayConcurrency: jobSpec.ArrayConcurrency, SchedulerState: attempt.SchedulerState, Final: final}
		job.prerequisites, job.finishedPrerequisites, job.arrayGroup = jobSpec.Prerequisites, jobSpec.FinishedPrerequisites, jobSpec.ArrayGroup
		job.ResubmitExecutorOptions = resubmitOptions[jobSpec.ID]
		job.Matrix = matrices[jobSpec.ID]
		if jobSpec.ArrayGroup != "" {
			job.Matrix = matrices[jobSpec.ArrayGroup]
		}
		latest := true
		if selected {
			// A selected older attempt shows its own outcome; the summary
			// result belongs to the latest attempt.
			latest = selectedAttemptID == latestAttemptID
			job.AttemptID = selectedAttemptID
		}
		resolved := jobstatus.ResolveAttempt(attempt, latest, summaryResult, hasSummary)
		// A job's wait is its latest attempt's, whichever attempt it shows.
		waitState := resolved
		if !latest {
			waitState = jobstatus.ReadJob(store, latestDir, summaryResult, hasSummary)
		}
		job.waitSource = &jobWaitSource{run: waitRun, spec: jobSpec, job: waitState}
		job.Carried = runlineage.IsCarried(origin, latestAttemptID, resolved.Blocked(), hasSummary)
		if label, err := jobstatus.ShownLabel(filepath.Dir(runDir), jobDir, origin, job.Carried && !selected); err != nil {
			job.LabelError = err.Error()
		} else {
			job.Label = label
		}
		if selected {
			job.SubmittedAt = state.ResolveAttemptTimestamp(jobDir, "submitted_at")
			job.FinishedAt = state.ResolveAttemptTimestamp(jobDir, "finished_at")
			job.startedAt = jobstatus.StartedAt(runDir, attempt, nil, false)
		} else {
			job.SubmittedAt, job.FinishedAt = jobstatus.Timestamps(runDir, jobDir, origin, job.Carried)
			job.startedAt = jobstatus.StartedAt(runDir, attempt, origin, job.Carried)
		}
		if !job.Carried {
			job.ran = runview.Execution(attempt, jobSpec, job.FinishedAt)
		}
		job.Result = resolved.DetailResult(store, jobDir, jobSpec, latest)
		if selected && job.Result != nil {
			job.Result.AttemptID = selectedAttemptID
		}
		job.ExecutionStatus = jobstatus.DisplayLabel(resolved.DisplayStatus(jobSpec), resolved.Accepted(), job.Carried)
		job.lineageStatus = runview.LineageStatus(resolved, jobSpec)
		if job.ran != nil && job.lineageStatus == runlineage.StatusFailed {
			job.ran.Probes = runview.Probes(jobDir, attempt)
			job.ran.GPUFault = runview.GPUFault(jobDir)
		}
		if job.Result != nil {
			job.DiagnosisOutdated = diagnose.Outdated(*job.Result)
		}
		if job.Result != nil && job.FinishedAt == "" && attempt.HasWrapper {
			job.FinishedAt = attempt.Wrapper.FinishedAt
		}
		var usages []jobstatus.AttemptUsage
		job.Attempts, usages = loadAttempts(store, runDir, jobSpec, measure)
		job.Usage = jobstatus.SumUsage(usages)
		if job.Carried && origin != nil {
			job.CarriedUsage, job.UsageError = carriedUsage(store, runDir, jobSpec, *origin, usageNow)
		}
		return job, nil
	}
	jobs := make([]Job, len(taskJobs))
	errs := make([]error, len(taskJobs))
	state.ReadEach(len(taskJobs), func(index int) {
		jobs[index], errs[index] = loadJob(taskJobs[index])
	})
	for index, err := range errs {
		if err != nil {
			return nil, err
		}
		delete(results, taskJobs[index].ID)
	}
	for _, result := range summary.Results {
		if _, exists := results[result.ID]; !exists {
			continue
		}
		resultCopy := result
		// A result without a job in the command snapshot resolves from the
		// summary alone.
		resolved := jobstatus.ResolveJob(jobstatus.Attempt{}, resultCopy, true)
		resultSpec := model.JobSpec{ID: result.ID, Command: result.Command}
		displayStatus := jobstatus.DisplayLabel(resolved.DisplayStatus(resultSpec), resolved.Accepted(), false)
		jobs = append(jobs, Job{ID: result.ID, Command: result.Command, Result: &resultCopy, ExecutionStatus: displayStatus, lineageStatus: runview.LineageStatus(resolved, resultSpec), DiagnosisOutdated: diagnose.Outdated(result), SubmittedAt: state.ReadJobTimestamp(runDir, result.ID, "submitted_at"), FinishedAt: state.ReadJobTimestamp(runDir, result.ID, "finished_at"), startedAt: state.ReadJobTimestamp(runDir, result.ID, "started_at")})
	}
	return jobs, nil
}

// loadAttempts lists a job's attempts newest first, each with its own
// hosts and times (jobstatus.ListAttempts) and usage, which measure gives;
// it also returns their usage for the job's totals.
func loadAttempts(store state.Store, runDir string, jobSpec model.JobSpec, measure *jobstatus.RunUsage) ([]Attempt, []jobstatus.AttemptUsage) {
	facts := jobstatus.ListAttempts(store, runDir, jobSpec)
	if len(facts) == 0 {
		return nil, nil
	}
	attempts := make([]Attempt, 0, len(facts))
	usages := make([]jobstatus.AttemptUsage, 0, len(facts))
	for index := len(facts) - 1; index >= 0; index-- {
		fact := facts[index]
		attempt := Attempt{
			ID: fact.ID, Number: fact.Number, Result: fact.Result, ExecutionStatus: fact.Status, Hosts: fact.Hosts, GPUs: fact.GPUs, GPUsSource: fact.GPUsSource, CPUs: fact.CPUs, CPUsSource: fact.CPUsSource,
			NodeAtStart: fact.NodeAtStart, NodeAtFinish: fact.NodeAtFinish,
			SubmittedAt: fact.SubmittedAt, StartedAt: fact.StartedAt, FinishedAt: fact.FinishedAt, SchedulerState: fact.Outcome.SchedulerState,
			Label: fact.Label,
		}
		if fact.LabelErr != nil {
			attempt.LabelError = fact.LabelErr.Error()
		}
		attempt.Source = fact.Source
		if fact.Source != nil {
			attempt.SourceLabel = fact.Source.Label()
		}
		if fact.SourceErr != nil {
			attempt.SourceError = fact.SourceErr.Error()
		}
		attempt.Probes, attempt.ProbeVerdict = fact.Probes, jobstatus.ProbeVerdict(fact.Probes)
		if fact.ProbesErr != nil {
			attempt.ProbesError = fact.ProbesErr.Error()
		}
		if dir, err := state.SpecificAttemptJobDir(runDir, jobSpec.ID, fact.ID); err != nil {
			attempt.UsageError = err.Error()
			usages = append(usages, jobstatus.AttemptUsage{Started: true, Unmeasured: attempt.UsageError})
		} else {
			usage := measure.MeasureRead(dir, jobSpec, fact.Outcome)
			attempt.Usage, attempt.UsageError = usage.Measurement, usage.Unmeasured
			usages = append(usages, usage)
		}
		attempts = append(attempts, attempt)
	}
	return attempts, usages
}

// carriedUsage measures the attempt a carried job's result came from, or
// says why it cannot.
func carriedUsage(store state.Store, runDir string, job model.JobSpec, origin model.JobOrigin, now time.Time) (*jobstatus.Measurement, string) {
	usage, err := jobstatus.MeasureResultAttempt(store, filepath.Dir(runDir), origin, job, now)
	if err != nil {
		return nil, err.Error()
	}
	return usage.Measurement, usage.Unmeasured
}

// runUsageTotals sums the usage of the run's own attempts of jobs, as
// jobstatus.SumUsage does; carried results add none.
func runUsageTotals(jobs []Job) UsageTotals {
	var usages []jobstatus.AttemptUsage
	for _, job := range jobs {
		for _, attempt := range job.Attempts {
			if attempt.Usage != nil || attempt.UsageError != "" {
				usages = append(usages, jobstatus.AttemptUsage{Started: true, Measurement: attempt.Usage, Unmeasured: attempt.UsageError})
			}
		}
	}
	return jobstatus.SumUsage(usages)
}

// timelineInputs are the facts the job timeline reads from each job.
func timelineInputs(jobs []Job) []JobTimelineInput {
	inputs := make([]JobTimelineInput, 0, len(jobs))
	for _, job := range jobs {
		inputs = append(inputs, JobTimelineInput{JobID: job.ID, Finished: job.Result != nil, Carried: job.Carried, SubmittedAt: job.SubmittedAt, FinishedAt: job.FinishedAt, Success: job.Result != nil && job.Result.ExitCode == 0})
	}
	return inputs
}

func buildTimeline(summary model.RunSummary, jobs []Job, loadSamples []model.LoadSample) []TimelinePoint {
	inputs := timelineInputs(jobs)
	startedAt := summary.StartedAt
	if len(loadSamples) > 0 {
		sampleAt := loadSamples[0].At
		summaryStart, summaryErr := time.Parse(time.RFC3339, summary.StartedAt)
		sampleStart, sampleErr := time.Parse(time.RFC3339Nano, sampleAt)
		if summaryErr == nil && sampleErr == nil && summaryStart.Sub(sampleStart) > time.Second {
			startedAt = sampleStart.UTC().Format(time.RFC3339)
		}
	}
	return BuildTimeline(startedAt, summary.FinishedAt, inputs)
}

// SetSources gives the run the sources it recorded, or the error that
// reading them gave.
func (run *Run) SetSources(recorded model.RunSources, err error) {
	if err != nil {
		run.SourceError = err.Error()
		return
	}
	run.Sources = recorded.Sources
	run.SourceLabels = sourceLabels(recorded.Sources)
	run.SourceKey = recorded.CodeKey()
}

func sourceLabels(sources []model.SourceRevision) []string {
	labels := make([]string, 0, len(sources))
	for _, source := range sources {
		labels = append(labels, model.SourceLabel(source))
	}
	return labels
}

func jobNoteLabels(notes []model.RunNote, job Job) []string {
	var labels []string
	for _, note := range model.RunNotesFor(notes, job.ID) {
		attemptID := note.AttemptID
		note.JobID = ""
		label := model.FormatRunNote(note, "")
		if attemptID != "" && attemptID != job.AttemptID {
			label += " (attempt " + attemptID + ")"
		}
		labels = append(labels, label)
	}
	return labels
}

// runWaitSource is the run files LoadJobs read, shared by its jobs.
type runWaitSource struct {
	store  state.Store
	runDir string
	files  state.RunSnapshot
}

// jobWaitSource is one job's latest state for the run's wait snapshot.
type jobWaitSource struct {
	run  *runWaitSource
	spec model.JobSpec
	job  jobstatus.Job
}

// setWaits sets the waits of an active run's jobs from the observations
// LoadJobs made, with the run's saved concurrency limits, through the same
// runview.WaitSnapshot as status and show.
func setWaits(jobs []Job, limits *model.RunConcurrency) (*runview.WaitSummary, error) {
	var source *runWaitSource
	snapshot := runview.NewWaitSnapshot(limits, true)
	for _, job := range jobs {
		if job.waitSource != nil {
			source = job.waitSource.run
			snapshot.Observe(job.waitSource.spec, job.waitSource.job)
		}
	}
	if source == nil {
		return nil, nil
	}
	waits, summary, err := snapshot.Summary(source.store, source.runDir, source.files)
	if err != nil {
		return nil, err
	}
	for index := range jobs {
		if wait, ok := waits[jobs[index].ID]; ok && jobs[index].waitSource != nil {
			jobs[index].WaitReason, jobs[index].Wait = wait.Reason, &wait
		}
	}
	return summary, nil
}
