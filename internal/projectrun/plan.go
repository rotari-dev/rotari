package projectrun

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/budget"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/limits"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/queueedit"
	"github.com/rotari-dev/rotari/internal/queueops"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/usage"
	"github.com/rotari-dev/rotari/internal/written"
)

// PlanRequest is what planning a run of a queue needs.
type PlanRequest struct {
	OptionsRevision string
	CWD             string
	Executor        string
	ExecutorOptions []string
	WatchDirs       []string
	ExpectWritten   []string
	Settings        executor.RunSettingsMap
	Selection       string
	JobIDs          []string
	Scope           model.CommandSelector
	Filter          jobfilter.Filter
	SourceRunID     string
	SourcePolicy    SourcePolicy
	// SourceProject, when it names another project, holds SourceRunID; see
	// sourceSnapshot.
	SourceProject      string
	CopyAttempts       bool
	CopyJobIDs         []string
	UseResubmitOptions bool
	PartialArray       bool
	MatchBy            string
	LocalConcurrency   int
	IncludeEstimates   bool
	// FileConfig is the config the run reads, as loaded; limits.Load
	// rejects a level above the run in any of its files but those that may
	// set it, which it reads itself.
	FileConfig *model.FileConfigSnapshot
}

// PlannedRun is a planned run: the queue it runs, with fingerprint matches
// applied, which of its jobs execute and which carry results, and the
// resolved reference run.
type PlannedRun struct {
	Queue               model.Queue
	Plan                run.Plan
	SourceRunID         string
	SnapshotFromSource  bool
	UsedQueueWithSource bool
	// BypassedQueueJobs counts jobs left in the next queue by a saved-run start.
	BypassedQueueJobs int
	// OmittedSourceJobs are failed or unfinished jobs from SourceRunID that
	// are not represented by the non-empty queue used for this run.
	OmittedSourceJobs []string
	// Request is the request as planned, which the run executes with. A run
	// from another project's saved run has its selection applied already.
	Request       PlanRequest
	Estimates     map[string]*usage.DurationEstimate
	TotalEstimate *RunDurationEstimate
	Warnings      []string
	// SharedLimits are the concurrency limits the run shares with other
	// runs, widest level first; see limits.Load.
	SharedLimits []model.SharedLimits
	// RunBudget is the run's own usage budget; see budget.LoadRun.
	RunBudget *budget.Table
}

type RunDurationEstimate = usage.RunDurationEstimate

// PlanRun plans a run of queue as the run itself will: it validates the
// queue, resolves the reference run, applies fingerprint matching, and plans
// the selection. A run request and a preview of it both use it, so the
// preview shows what the run would do. The caller holds the project's state
// lock and has checked that the project permits another run.
func (runner Runner) PlanRun(paths state.ProjectPaths, queue model.Queue, request PlanRequest) (PlannedRun, error) {
	if err := model.ValidateWatchDirs(request.WatchDirs); err != nil {
		return PlannedRun{}, err
	}
	if err := written.ValidateExpected(request.ExpectWritten, len(request.WatchDirs) > 0); err != nil {
		return PlannedRun{}, fmt.Errorf("--expect-written: %w", err)
	}
	if !validSourcePolicy(request.SourcePolicy) {
		return PlannedRun{}, fmt.Errorf("invalid run source policy %q", request.SourcePolicy)
	}
	sharedLimits, err := limits.Load(paths.BaseDir, paths.ProjectName, request.FileConfig)
	if err != nil {
		return PlannedRun{}, err
	}
	if request.SourcePolicy == SourceCopyIfEmpty {
		// Automatic latest-run selection must be refreshed under this lock,
		// not pinned to the client's earlier metadata read.
		request.SourceRunID = ""
	}
	next := queue.Commands
	queue, request, copySource, err := runner.sourceSnapshot(paths, queue, request)
	if err != nil {
		return PlannedRun{}, err
	}
	where := "queue"
	if copySource {
		// The queue is the snapshot of the source run, not the project's queue.
		where = "run " + request.SourceRunID
	}
	planned, err := runner.planQueue(paths, queue, where, request)
	if err != nil {
		return PlannedRun{}, err
	}
	if err := checkExecutesAJob(paths, planned, request, copySource); err != nil {
		return PlannedRun{}, err
	}
	defaultExecutor := DefaultExecutor(planned.Queue, request.Executor)
	cwd := request.CWD
	if cwd == "" {
		cwd, err = os.Getwd()
		if err != nil {
			return PlannedRun{}, fmt.Errorf("determine the run working directory: %w", err)
		}
	}
	for _, job := range model.QueueToJobs(planned.Queue.Commands) {
		if !planned.Plan.Execute[job.ID] {
			continue
		}
		executorName := job.Executor
		if executorName == "" {
			executorName = defaultExecutor
		}
		if len(request.ExpectWritten) > 0 && executorName == "ssh" {
			return PlannedRun{}, fmt.Errorf("--expect-written cannot check SSH job %s: SSH does not record --watch-dir writes", job.ID)
		}
		patterns := append(append([]string(nil), job.ExpectWritten...), job.RequireWritten...)
		if err := written.ValidateDeclaredPatterns(patterns); err != nil {
			return PlannedRun{}, fmt.Errorf("job %s output declaration: %w", job.ID, err)
		}
		if len(patterns) == 0 {
			continue
		}
		if executorName == "ssh" {
			return PlannedRun{}, fmt.Errorf("output declarations cannot check SSH job %s: SSH does not record --watch-dir writes", job.ID)
		}
		// The run expands and watches what this checks; see
		// prepareOutputWatches.
		declared, err := written.ExpandDeclarations(job, "")
		if err != nil {
			return PlannedRun{}, err
		}
		if err := written.ValidateDeclaredPatterns(declared.Patterns()); err != nil {
			return PlannedRun{}, fmt.Errorf("job %s output declaration, expanded: %w", job.ID, err)
		}
		if _, err := written.OutputSearches(declared); err != nil {
			return PlannedRun{}, fmt.Errorf("job %s: %w", job.ID, err)
		}
	}
	var selectedIDs []string
	for _, job := range model.QueueToJobs(planned.Queue.Commands) {
		if planned.Plan.Execute[job.ID] {
			selectedIDs = append(selectedIDs, job.ID)
		}
	}
	planned.Warnings, err = written.QueueDeclaredCollisions(planned.Queue, paths.ProjectName, paths.BaseDir, time.Now(), selectedIDs...)
	if err != nil {
		return PlannedRun{}, fmt.Errorf("check declared output collisions: %w", err)
	}
	planned.Warnings = append(planned.Warnings, runner.rerunWarnings(paths, planned.Queue, selectedIDs)...)
	planned.SnapshotFromSource = copySource
	planned.Request = request
	planned.SharedLimits = sharedLimits
	if err := runner.checkBudgets(paths, &planned); err != nil {
		return PlannedRun{}, err
	}
	if err := runner.planResubmitOptions(paths, &planned); err != nil {
		return PlannedRun{}, err
	}
	planned.UsedQueueWithSource = len(next) > 0 && request.SourcePolicy == SourceCopyIfEmpty
	if request.SourcePolicy == SourceCopyRun && (request.SourceProject == "" || request.SourceProject == paths.ProjectName) {
		planned.BypassedQueueJobs = model.QueueJobCount(next)
	}
	if planned.UsedQueueWithSource && planned.SourceRunID != "" {
		planned.OmittedSourceJobs, err = runner.OmittedFailedOrUnfinished(paths, planned.Queue, planned.SourceRunID)
		if err != nil {
			return PlannedRun{}, err
		}
	}
	return planned, nil
}

// checkBudgets refuses a run none of whose jobs a usage budget lets start
// now, and warns of those it does not.
func (runner Runner) checkBudgets(paths state.ProjectPaths, planned *PlannedRun) error {
	// The levels above the run are checked as config here, --config included;
	// the gate then reads them as the run will.
	if _, err := budget.Load(paths.BaseDir, paths.ProjectName, planned.Request.FileConfig); err != nil {
		return err
	}
	var err error
	if planned.RunBudget, err = budget.LoadRun(planned.Request.FileConfig); err != nil {
		return err
	}
	var jobs []model.JobSpec
	for _, job := range model.QueueToJobs(planned.Queue.Commands) {
		if planned.Plan.Execute[job.ID] {
			jobs = append(jobs, job)
		}
	}
	refused := budget.NewGate(runner.Store, paths, "", planned.RunBudget).Preview(jobs)
	if len(refused) == 0 {
		return nil
	}
	first := ""
	for _, job := range jobs {
		if reason, ok := refused[job.ID]; ok {
			first = strings.TrimPrefix(reason, model.BudgetErrorPrefix)
			break
		}
	}
	if len(refused) == len(jobs) {
		return fmt.Errorf("no job can start: usage budget: %s", first)
	}
	planned.Warnings = append(planned.Warnings, fmt.Sprintf("%d of the %d jobs to run will fail without starting: usage budget: %s", len(refused), len(jobs), first))
	return nil
}

// Only a snapshot copied from this project has the source run's job IDs
// and definitions. A queued job with the same ID may have been edited.
func (runner Runner) planResubmitOptions(paths state.ProjectPaths, planned *PlannedRun) error {
	request := planned.Request
	if !planned.SnapshotFromSource || request.SourceProject != "" && request.SourceProject != paths.ProjectName {
		if request.UseResubmitOptions {
			return fmt.Errorf("--use-resubmit-options needs a saved run in this project; use --run-id RUN_ID instead of the next queue")
		}
		return nil
	}
	runDir, err := state.SafeJoin(paths.RunsDir, planned.SourceRunID)
	if err != nil {
		return err
	}
	saved, err := runner.Store.LoadResubmitOptions(runDir)
	if err != nil {
		return fmt.Errorf("read resubmit options of run %s: %w", planned.SourceRunID, err)
	}
	if len(saved) == 0 && !request.UseResubmitOptions {
		return nil
	}
	var omitted []string
	for _, job := range model.QueueToJobs(planned.Queue.Commands) {
		extra := saved[job.ID]
		if !planned.Plan.Execute[job.ID] || len(extra) == 0 {
			continue
		}
		if !request.UseResubmitOptions {
			omitted = append(omitted, job.ID)
			continue
		}
		name := job.Executor
		if name == "" {
			name = DefaultExecutor(planned.Queue, request.Executor)
		}
		if name == "local" {
			return fmt.Errorf("job %s: cannot reuse resubmit options on the local executor", job.ID)
		}
		base := request.Settings.JobOptions(name, job.ExecutorOptions, request.ExecutorOptions, planned.Queue.DefaultExecutorOptions)
		if err := validateExecutorOptions(name, slices.Concat(base, extra), job.ArrayGroup != ""); err != nil {
			return fmt.Errorf("job %s resubmit options: %w", job.ID, err)
		}
		if planned.Plan.ResubmitOptions == nil {
			planned.Plan.ResubmitOptions = make(map[string][]string)
		}
		planned.Plan.ResubmitOptions[job.ID] = extra
	}
	if request.UseResubmitOptions && len(planned.Plan.ResubmitOptions) == 0 {
		return fmt.Errorf("--use-resubmit-options: no saved resubmit options for any executed job of run %s", planned.SourceRunID)
	}
	if len(omitted) > 0 {
		planned.Warnings = append(planned.Warnings, fmt.Sprintf("Resubmit options from run %s are not applied to %s; use --use-resubmit-options to keep them.", planned.SourceRunID, strings.Join(omitted, ", ")))
	}
	return nil
}

func (runner Runner) estimateDurations(paths state.ProjectPaths, planned *PlannedRun, request PlanRequest) error {
	projects, err := joblist.Projects(paths.BaseDir, "")
	if err != nil {
		return fmt.Errorf("list projects for duration estimates: %w", err)
	}
	jobs := model.QueueToJobs(planned.Queue.Commands)
	executed := make([]model.JobSpec, 0, len(jobs))
	for _, job := range jobs {
		if planned.Plan.Execute[job.ID] {
			executed = append(executed, job)
		}
	}
	estimates, unreadable, err := usage.EstimateJobs(runner.Store, []usage.Scope{{BaseDir: paths.BaseDir, Projects: projects}}, planned.Queue, executed)
	if err != nil {
		return fmt.Errorf("estimate run durations: %w", err)
	}
	if len(unreadable) > 0 {
		planned.Warnings = append(planned.Warnings, "duration estimates: "+usage.UnreadableWarning(unreadable))
	}
	planned.Estimates = estimates
	planned.TotalEstimate = usage.EstimateTotal(executed, estimates, request.LocalConcurrency)
	return nil
}

// checkExecutesAJob refuses a plan that executes no job: a run of it would
// only carry results, and a selection that matched nothing, such as a
// mistyped --filter-failure-cause, would end as a run of the carried
// results instead of an error. The error lists what the jobs have, from the
// source run when the queue is its copy and the project's queue otherwise.
func checkExecutesAJob(paths state.ProjectPaths, planned PlannedRun, request PlanRequest, copySource bool) error {
	jobs := model.QueueToJobs(planned.Queue.Commands)
	ids := make([]string, 0, len(jobs))
	for _, job := range jobs {
		if planned.Plan.Execute[job.ID] {
			return nil
		}
		ids = append(ids, job.ID)
	}
	subject := fmt.Sprintf("queue %q", paths.ProjectName)
	if copySource && request.SourceRunID != "" {
		subject = "run " + request.SourceRunID
	}
	return run.NoMatchingJobsError(subject, ids, planned.Plan.CarriedResults)
}

func validSourcePolicy(policy SourcePolicy) bool {
	switch policy {
	case "", SourceKeepQueue, SourceCopyIfEmpty, SourceCopyRun:
		return true
	default:
		return false
	}
}

func (runner Runner) sourceSnapshot(paths state.ProjectPaths, queue model.Queue, request PlanRequest) (model.Queue, PlanRequest, bool, error) {
	if request.SourceProject != "" && request.SourceProject != paths.ProjectName {
		copied, err := runner.foreignSnapshot(paths, queue, request)
		if err != nil {
			return model.Queue{}, request, false, err
		}
		// The copies are marked unfinished in a project without their results,
		// so the run executes all of them.
		request.Selection, request.JobIDs, request.Scope, request.Filter = "", nil, model.CommandSelector{}, jobfilter.Filter{}
		request.SourceRunID, request.MatchBy, request.CopyAttempts, request.CopyJobIDs = "", "", false, nil
		return copied, request, true, nil
	}
	copySource := request.SourcePolicy == SourceCopyRun || (request.SourcePolicy == SourceCopyIfEmpty && len(queue.Commands) == 0)
	if !copySource {
		return queue, request, false, nil
	}
	sourceRunID, err := sourceRunIDForPlan(paths, request)
	if err != nil {
		return model.Queue{}, request, false, err
	}
	copyRequest := queueedit.CopyRequest{Selection: "all", Overwrite: true}
	if request.CopyAttempts {
		copyRequest.Selection, copyRequest.JobIDs = "job-id", request.CopyJobIDs
	}
	copied, _, err := (queueops.Editor{Store: runner.Store, Executors: runner.Executors, NewJobID: runner.NewJobID}).CopySnapshot(paths.BaseDir, paths.ProjectName, sourceRunID, paths.ProjectName, queue, copyRequest)
	if err != nil {
		return model.Queue{}, request, false, err
	}
	request.SourceRunID = sourceRunID
	return copied, request, true, nil
}

// foreignSnapshot builds the snapshot of a run from SourceRunID of another
// project. No result follows the copies into this project, so the request's
// selection is applied to the source run's results here, with arrays
// narrowed to their selected tasks under PartialArray.
func (runner Runner) foreignSnapshot(paths state.ProjectPaths, queue model.Queue, request PlanRequest) (model.Queue, error) {
	if request.SourcePolicy != SourceCopyRun || request.SourceRunID == "" {
		return model.Queue{}, fmt.Errorf("a run of project %q from project %q needs a saved source run", paths.ProjectName, request.SourceProject)
	}
	if request.Filter.Changed || request.Filter.New {
		return model.Queue{}, fmt.Errorf("--filter-changed and --filter-new compare with project %q's own runs and cannot be combined with a source run in project %q", paths.ProjectName, request.SourceProject)
	}
	copyRequest := queueedit.CopyRequest{
		Selection: request.Selection, JobIDs: request.JobIDs, Scope: request.Scope, Filter: request.Filter,
		PartialArray: request.PartialArray, Overwrite: true,
	}
	if request.CopyAttempts {
		copyRequest.Selection, copyRequest.JobIDs = "job-id", request.CopyJobIDs
	}
	copied, _, err := (queueops.Editor{Store: runner.Store, Executors: runner.Executors, NewJobID: runner.NewJobID}).CopySnapshot(paths.BaseDir, request.SourceProject, request.SourceRunID, paths.ProjectName, queue, copyRequest)
	return copied, err
}

func sourceRunIDForPlan(paths state.ProjectPaths, request PlanRequest) (string, error) {
	if request.SourceRunID != "" {
		return request.SourceRunID, nil
	}
	sourceRunID, err := ReferenceRun(paths, request.Selection, "")
	if err != nil {
		return "", err
	}
	if sourceRunID == "" {
		return "", project.NoSettledRunError(paths, startFromResults)
	}
	return sourceRunID, nil
}

func (runner Runner) planQueue(paths state.ProjectPaths, queue model.Queue, where string, request PlanRequest) (PlannedRun, error) {
	if err := runner.ValidateQueue(queue, request.Executor, request.ExecutorOptions, request.Settings); err != nil {
		return PlannedRun{}, err
	}
	if len(queue.Commands) == 0 {
		return PlannedRun{}, fmt.Errorf("queue %q has no queued commands", paths.ProjectName)
	}
	// A scope also needs validation for unfiltered runs, which do not use it
	// when planning their execution.
	if request.Scope.Kinds() > 0 {
		if _, err := model.SelectCommands(queue.Commands, request.Scope); err != nil {
			return PlannedRun{}, err
		}
	}
	sourceRunID, err := ReferenceRun(paths, request.Selection, request.SourceRunID)
	if err != nil {
		return PlannedRun{}, err
	}
	if request.MatchBy != "" || request.Filter.Changed || request.Filter.New {
		sourceRunID, err = FingerprintReferenceRun(paths, sourceRunID)
		if err != nil {
			return PlannedRun{}, err
		}
	}
	if sourceRunID != "" {
		if err := project.EnsureRunSettled(paths, sourceRunID, startFromResults); err != nil {
			return PlannedRun{}, err
		}
	}
	if request.MatchBy != "" {
		queue, err = runner.MatchFingerprintQueue(paths, queue, request.MatchBy, sourceRunID)
		if err != nil {
			return PlannedRun{}, err
		}
	}
	filter, err := ClassifyDefinitions(paths, queue, request.Filter, sourceRunID, request.MatchBy)
	if err != nil {
		return PlannedRun{}, err
	}
	plan, err := runner.PlanSelection(paths, queue, where, request.Selection, request.JobIDs, request.Scope, filter, sourceRunID, request.PartialArray)
	if err != nil {
		return PlannedRun{}, err
	}
	return PlannedRun{Queue: queue, Plan: plan, SourceRunID: sourceRunID}, nil
}

// OmittedFailedOrUnfinished reports source-run jobs selected by the shared
// failed/unfinished selection rule that are not represented in queue by ID or
// provenance. It selects recorded results, not an expanded execution plan:
// successful dependents must not be counted as failed or unfinished work.
func (runner Runner) OmittedFailedOrUnfinished(paths state.ProjectPaths, queue model.Queue, sourceRunID string) ([]string, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, sourceRunID)
	if err != nil {
		return nil, err
	}
	sourceQueue, err := state.LoadQueue(filepath.Join(runDir, "commands.json"))
	if err != nil {
		return nil, fmt.Errorf("failed to load source run commands: %w", err)
	}
	selection := model.ResultSelection(true, true, false)
	results, err := (originResults{paths: paths, store: runner.Store}).RunResults(sourceRunID)
	if err != nil {
		return nil, err
	}
	sourceIDs := make(map[string]bool)
	for _, job := range model.QueueToJobs(sourceQueue.Commands) {
		result, finished := results[job.ID]
		selected, err := (jobfilter.Filter{}).Selects(selection, jobfilter.Job{ID: job.ID, Result: result, Finished: finished})
		if err != nil {
			return nil, err
		}
		if selected {
			sourceIDs[job.ID] = true
		}
	}
	included := make(map[string]bool)
	for _, command := range queue.Commands {
		for _, job := range model.QueueToJobs([]model.QueuedCommand{command}) {
			origin := command.Origin
			if command.Array != nil {
				origin = model.TaskOrigin(command, *job.ArrayTaskID)
			}
			if origin == nil {
				included[job.ID] = true
			} else if origin.RunID == sourceRunID {
				included[origin.JobID] = true
			}
		}
	}
	var omitted []string
	for id := range sourceIDs {
		if !included[id] {
			omitted = append(omitted, id)
		}
	}
	sort.Strings(omitted)
	return omitted, nil
}

// PreviewRun plans a run of the project without starting it, as a run would
// plan it under the state lock: the project must permit a new run and, when
// ifRevision is set, still at that revision, with the same plan when the
// revision is a preview's. queue, when set, replaces the project's queue,
// such as the queue a copy from the reference run would leave. It returns
// the plan and its revision, RunRevision.Plan.
func (runner Runner) PreviewRun(paths state.ProjectPaths, queue *model.Queue, request PlanRequest, ifRevision string) (PlannedRun, string, error) {
	release, err := state.AcquireStateReadLock(paths.StateLockFile)
	if err != nil {
		return PlannedRun{}, "", fmt.Errorf("failed to lock project state: %w", err)
	}
	defer release()
	if err := project.EnsureStartable(paths); err != nil {
		return PlannedRun{}, "", err
	}
	revision, err := CheckRunQueueRevision(paths, ifRevision)
	if err != nil {
		return PlannedRun{}, "", err
	}
	if queue == nil {
		loaded, err := state.LoadQueue(paths.QueueFile)
		if err != nil {
			return PlannedRun{}, "", fmt.Errorf("failed to load queue: %w", err)
		}
		queue = &loaded
	}
	planned, err := runner.PlanRun(paths, *queue, request)
	if err != nil {
		return PlannedRun{}, "", err
	}
	if request.IncludeEstimates {
		if err := runner.estimateDurations(paths, &planned, planned.Request); err != nil {
			return PlannedRun{}, "", err
		}
	}
	if err := CheckRunPlanRevision(ifRevision, revision, planned); err != nil {
		return PlannedRun{}, "", err
	}
	return planned, revision.Plan(planned), nil
}
