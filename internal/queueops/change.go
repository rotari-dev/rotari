package queueops

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/queueedit"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// Mutation is what change sets on each selected job. Empty values leave a
// field unchanged; a Clear field empties it.
type Mutation struct {
	Executor             string
	ExecutorOptions      []string
	ClearExecutorOptions bool
	// SetExecutorOptions sets single --NAME=VALUE options in each job's own
	// executor options, replacing the ones that give NAME a value and
	// keeping the others; see setExecutorOptions.
	SetExecutorOptions    []string
	Environment           []string
	ClearEnvironment      bool
	SetEnvironment        []string
	WorkingDirectory      string
	ClearWorkingDirectory bool
	SetJobName            string
	DependsOn             []string
	ClearDependsOn        bool
	// DependsOnFinished replaces DependsOnFinished when non-empty.
	DependsOnFinished      []string
	ClearDependsOnFinished bool
	// DependsOnTask and DependsOnTaskFinished replace the task dependencies
	// when non-empty.
	DependsOnTask              []string
	ClearDependsOnTask         bool
	DependsOnTaskFinished      []string
	ClearDependsOnTaskFinished bool
	// Artifacts replaces the declared artifact paths when non-empty.
	Artifacts           []string
	ClearArtifacts      bool
	ExpectWritten       []string
	ClearExpectWritten  bool
	RequireWritten      []string
	ClearRequireWritten bool
	// RequireReadable replaces the paths checked before the command starts
	// when non-empty; ClearRequireReadable removes them.
	RequireReadable      []string
	ClearRequireReadable bool
	// RequireGPUs replaces the GPU count rotari probe checks before the
	// command starts when non-nil, and RequireFree the DIR=SIZE entries when
	// non-empty; the Clear fields remove them.
	RequireGPUs      *int
	ClearRequireGPUs bool
	RequireFree      []string
	ClearRequireFree bool
	// Tags sets or replaces each of its keys; ClearTags removes keys.
	Tags      map[string]string
	ClearTags []string
	// GPUs replaces the GPU count when set; ClearGPUs removes it.
	GPUs      *int
	ClearGPUs bool
	// CPUs replaces the CPU count when set; ClearCPUs removes it.
	CPUs      *int
	ClearCPUs bool
	// Timeout replaces Timeout when non-empty.
	Timeout      string
	ClearTimeout bool
	// PendingLimit replaces PendingLimit when non-empty.
	PendingLimit      string
	ClearPendingLimit bool
	// Retry replaces Retry when set; ClearRetry also clears the delay
	// settings.
	Retry      *int
	ClearRetry bool
	// RetryDelay, RetryBackoff, and RetryMaxDelay replace their fields when
	// set.
	RetryDelay    string
	RetryBackoff  float64
	RetryMaxDelay string
	// RetryOn and NoRetryOn replace their lists when non-empty;
	// ClearRetryOn removes both.
	RetryOn      []string
	NoRetryOn    []string
	ClearRetryOn bool
	// ArrayConcurrency replaces the array's limit on tasks running at once
	// when positive; ClearArrayConcurrency removes it.
	ArrayConcurrency      int
	ClearArrayConcurrency bool
	// Status marks the job with a status in place of its recorded result's
	// when set; ClearStatus removes the mark. See model.MarkResult.
	Status      string
	ClearStatus bool
	Command     []string
}

// Change applies mutation to the selected jobs of the current queue, or of
// the batch restored from requestedRunID. It returns one line per changed
// job.
func (editor Editor) Change(baseDir, projectName, requestedRunID string, selector model.CommandSelector, mutation Mutation) (string, error) {
	return editor.ChangeWithFilter(baseDir, projectName, requestedRunID, selector, jobfilter.Filter{}, mutation)
}

// ChangeWithFilter applies mutation to the selected jobs, narrowing the
// selector with a filter before writing the queue.
func (editor Editor) ChangeWithFilter(baseDir, projectName, requestedRunID string, selector model.CommandSelector, filter jobfilter.Filter, mutation Mutation) (string, error) {
	if mutation.Executor != "" && !editor.Executors.Known(mutation.Executor) {
		return "", fmt.Errorf("unsupported executor: %s", mutation.Executor)
	}
	if err := model.ValidateEnvironment(mutation.Environment); err != nil {
		return "", fmt.Errorf("invalid environment: %w", err)
	}
	if err := model.ValidateEnvironment(mutation.SetEnvironment); err != nil {
		return "", fmt.Errorf("invalid environment update: %w", err)
	}
	if len(mutation.SetEnvironment) > 0 && (len(mutation.Environment) > 0 || mutation.ClearEnvironment) {
		return "", errors.New("--set-env cannot be combined with --env or --clear-env")
	}
	if len(mutation.SetExecutorOptions) > 0 {
		if len(mutation.ExecutorOptions) > 0 || mutation.ClearExecutorOptions {
			return "", errors.New("--set-executor-option cannot be combined with --executor-option or --clear-executor-options")
		}
		settings, err := parseExecutorOptionSettings(mutation.SetExecutorOptions)
		if err != nil {
			return "", err
		}
		mutation.SetExecutorOptions = settings
	}
	if err := written.ValidateDeclaredPatterns(append(append([]string(nil), mutation.ExpectWritten...), mutation.RequireWritten...)); err != nil {
		return "", err
	}
	if len(mutation.ExpectWritten) > 0 && mutation.ClearExpectWritten || len(mutation.RequireWritten) > 0 && mutation.ClearRequireWritten {
		return "", errors.New("a written pattern and clearing that pattern cannot be combined")
	}
	if err := model.ValidateRequireReadable(mutation.RequireReadable); err != nil {
		return "", err
	}
	if len(mutation.RequireReadable) > 0 && mutation.ClearRequireReadable {
		return "", errors.New("a required readable path and clearing the required readable paths cannot be combined")
	}
	if err := model.ValidateProbeRequirements(mutation.RequireGPUs, mutation.RequireFree); err != nil {
		return "", err
	}
	if mutation.RequireGPUs != nil && mutation.ClearRequireGPUs {
		return "", errors.New("a required GPU count and clearing it cannot be combined")
	}
	if len(mutation.RequireFree) > 0 && mutation.ClearRequireFree {
		return "", errors.New("a required free space and clearing the required free space cannot be combined")
	}
	if mutation.Status != "" && !model.ValidMarkedStatus(mutation.Status) {
		return "", fmt.Errorf("invalid status %q (choose success, failed, cancelled, or unfinished)", mutation.Status)
	}
	if mutation.Status != "" && mutation.ClearStatus {
		return "", errors.New("a status and clearing the status cannot be combined")
	}
	if err := model.ValidateTags(mutation.Tags); err != nil {
		return "", err
	}
	for _, key := range mutation.ClearTags {
		if !model.ValidTagKey(key) {
			return "", fmt.Errorf("invalid tag key %q", key)
		}
		if _, ok := mutation.Tags[key]; ok {
			return "", fmt.Errorf("setting and clearing tag %q cannot be combined", key)
		}
	}
	if err := model.ValidateGPUs(mutation.GPUs); err != nil {
		return "", err
	}
	if mutation.GPUs != nil && mutation.ClearGPUs {
		return "", errors.New("a GPU count and clearing the GPU count cannot be combined")
	}
	if err := model.ValidateCPUs(mutation.CPUs); err != nil {
		return "", err
	}
	if mutation.CPUs != nil && mutation.ClearCPUs {
		return "", errors.New("a CPU count and clearing the CPU count cannot be combined")
	}
	paths, err := state.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		return "", err
	}
	var changedIDs, lines []string
	var executorChanges []executorChange
	var restored string
	var envLabels []string
	var declaredWarnings []string
	var changedQueue model.Queue
	envBefore, envAfter := make(map[string][]string), make(map[string][]string)
	err = project.EditQueueGuarded(paths, editor.Guard, func(queue *model.Queue) error {
		var err error
		if restored, err = restoreSnapshot(editor, paths, requestedRunID, queue); err != nil {
			return err
		}
		if err := checkEditable(*queue, projectName, selector); err != nil {
			return err
		}
		indexes, err := model.SelectCommandsIn(queue.Commands, selector, editedQueue(projectName, requestedRunID))
		if err != nil {
			return err
		}
		if !filter.Empty() {
			filtered := make([]int, 0, len(indexes))
			for _, jobIndex := range indexes {
				if filter.MatchesCommand(queue.Commands[jobIndex]) {
					filtered = append(filtered, jobIndex)
				}
			}
			indexes = filtered
		}
		var groupIDs []string
		before := make(map[int]model.JobSpec, len(indexes))
		environmentBefore := make(map[int][]string, len(indexes))
		for _, jobIndex := range indexes {
			before[jobIndex] = commandSpec(queue.Commands[jobIndex])
			environmentBefore[jobIndex] = queue.Commands[jobIndex].Environment
			if matrix := queue.Commands[jobIndex].Matrix; matrix != nil {
				groupIDs = append(groupIDs, matrix.GroupID)
			}
			if err := applyMutation(*queue, jobIndex, mutation); err != nil {
				return err
			}
		}
		changed := make([]model.QueuedCommand, 0, len(indexes))
		for _, jobIndex := range indexes {
			changed = append(changed, queue.Commands[jobIndex])
		}
		if err := model.ValidateReservedNames(changed); err != nil {
			return err
		}
		// A group changed the same way throughout still matches its
		// provenance; a partly changed one no longer does.
		model.ClearInconsistentMatrixGroups(queue.Commands, groupIDs)
		if err := ValidateJobs(*queue); err != nil {
			return err
		}
		if err := model.ValidateQueueDependencies(queue.Commands); err != nil {
			return fmt.Errorf("invalid dependencies: %w", err)
		}
		changedIDs = changedIDs[:0]
		lines = lines[:0]
		envLabels = envLabels[:0]
		executorChanges = executorChanges[:0]
		if len(mutation.Environment) > 0 || len(mutation.SetEnvironment) > 0 {
			for _, jobIndex := range indexes {
				label := jobLabel(queue.Commands[jobIndex])
				envLabels = append(envLabels, label)
				envBefore[label] = environmentBefore[jobIndex]
				envAfter[label] = queue.Commands[jobIndex].Environment
			}
		}
		for _, jobIndex := range indexes {
			changedIDs = append(changedIDs, queue.Commands[jobIndex].ID)
			if change, ok := changedExecutorSettings(before[jobIndex], queue.Commands[jobIndex], settingOptions(mutation.SetExecutorOptions)); ok {
				executorChanges = append(executorChanges, change)
			}
			lines = append(lines, fmt.Sprintf("changed queue=%s job=%s%s", projectName, queue.Commands[jobIndex].ID,
				formatChanges(runlineage.SpecChanges(before[jobIndex], commandSpec(queue.Commands[jobIndex])))))
		}
		if editor.Warn != nil {
			declaredWarnings, err = written.QueueDeclaredCollisions(*queue, projectName, paths.BaseDir, time.Now(), changedIDs...)
			if err != nil {
				return fmt.Errorf("check declared output collisions: %w", err)
			}
		}
		changedQueue = *queue
		return nil
	})
	if err != nil {
		return "", err
	}
	if restored != "" {
		lines = append([]string{restored}, lines...)
	}
	if editor.Warn != nil && len(mutation.Command) > 0 {
		for _, warning := range unexpandedVariableWarning([]model.QueuedCommand{{Command: mutation.Command}}) {
			editor.Warn(warning)
		}
	}
	if editor.Warn != nil {
		for _, warning := range changedEnvWarnings(envBefore, envAfter, envLabels) {
			editor.Warn(warning)
		}
		for _, warning := range declaredWarnings {
			editor.Warn(warning)
		}
		for _, warning := range DeclaredOutputCollisionWarnings(paths.BaseDir, projectName, changedQueue, changedIDs, time.Now()) {
			editor.Warn(warning)
		}
		warnings, err := activeRunExecutorWarnings(paths, executorChanges)
		if err != nil {
			warnings = []string{fmt.Sprintf("warning: could not check whether an active run still uses the old executor settings: %v", err)}
		}
		for _, warning := range warnings {
			editor.Warn(warning)
		}
	}
	return strings.Join(lines, "\n"), nil
}

// commandSpec returns the definition of command that a run compares: an
// array's first task stands for the array, whose tasks share it.
func commandSpec(command model.QueuedCommand) model.JobSpec {
	// Alone, a command's task dependencies have no counterparts to resolve
	// to; the definition compares them as written.
	alone := command
	alone.DependsOnTask, alone.DependsOnTaskFinished = nil, nil
	if jobs := model.QueueToJobs([]model.QueuedCommand{alone}); len(jobs) > 0 {
		spec := jobs[0]
		spec.DependsOnTask, spec.DependsOnTaskFinished = command.DependsOnTask, command.DependsOnTaskFinished
		return spec
	}
	return model.JobSpec{}
}

// formatChanges renders definition changes as key=value fields, as
// " timeout=5s->60s environment+=LR=0.1", so a preview shows what a change
// does; a status mark, which is not a definition, is not among them.
func formatChanges(changes []runlineage.Change) string {
	var builder strings.Builder
	for _, change := range changes {
		if len(change.Added) > 0 || len(change.Removed) > 0 {
			if len(change.Added) > 0 {
				fmt.Fprintf(&builder, " %s+=%s", change.Field, strings.Join(change.Added, ","))
			}
			if len(change.Removed) > 0 {
				fmt.Fprintf(&builder, " %s-=%s", change.Field, strings.Join(change.Removed, ","))
			}
			continue
		}
		from, to := change.From, change.To
		if from == "" {
			from = "-"
		}
		if to == "" {
			to = "-"
		}
		fmt.Fprintf(&builder, " %s=%s->%s", change.Field, from, to)
	}
	return builder.String()
}

func applyMutation(queue model.Queue, jobIndex int, mutation Mutation) error {
	changed := &queue.Commands[jobIndex]
	if mutation.Status != "" || mutation.ClearStatus {
		// A mark covers the whole command, replacing any task's own.
		changed.MarkedStatus = mutation.Status
		changed.TaskMarkedStatus = nil
	}
	if mutation.Executor != "" {
		changed.Executor = mutation.Executor
	}
	if len(mutation.ExecutorOptions) > 0 || mutation.ClearExecutorOptions {
		changed.ExecutorOptions = append([]string(nil), mutation.ExecutorOptions...)
	}
	if len(mutation.SetExecutorOptions) > 0 {
		options, err := setExecutorOptions(changed.ID, changed.ExecutorOptions, mutation.SetExecutorOptions)
		if err != nil {
			return err
		}
		changed.ExecutorOptions = options
	}
	if len(mutation.Environment) > 0 || mutation.ClearEnvironment {
		changed.Environment = append([]string(nil), mutation.Environment...)
	}
	if len(mutation.SetEnvironment) > 0 {
		if changed.Matrix == nil {
			changed.Environment = mergeEnvironment(changed.Environment, mutation.SetEnvironment)
		} else {
			for _, assignment := range mutation.SetEnvironment {
				key, _, _ := strings.Cut(assignment, "=")
				for _, dimension := range changed.Matrix.Dimensions {
					if key == dimension.Name {
						return fmt.Errorf("--set-env cannot override matrix dimension %q; edit its matrix values instead", key)
					}
				}
			}
			changed.Matrix.BaseEnvironment = mergeEnvironment(changed.Matrix.BaseEnvironment, mutation.SetEnvironment)
			changed.Environment = model.MatrixEnvironment(changed.Matrix.BaseEnvironment, changed.Matrix.Values)
		}
	}
	if mutation.WorkingDirectory != "" || mutation.ClearWorkingDirectory {
		changed.WorkingDirectory = mutation.WorkingDirectory
	}
	if mutation.SetJobName != "" && mutation.SetJobName != changed.Name {
		if err := validateRename(queue, jobIndex, mutation.SetJobName); err != nil {
			return err
		}
		changed.Name = mutation.SetJobName
	}
	if len(mutation.Command) > 0 {
		changed.Command = append([]string(nil), mutation.Command...)
	}
	if len(mutation.DependsOn) > 0 || mutation.ClearDependsOn {
		changed.DependsOn = append([]string(nil), mutation.DependsOn...)
	}
	if len(mutation.DependsOnFinished) > 0 || mutation.ClearDependsOnFinished {
		changed.DependsOnFinished = append([]string(nil), mutation.DependsOnFinished...)
	}
	if len(mutation.DependsOnTask) > 0 || mutation.ClearDependsOnTask {
		changed.DependsOnTask = append([]string(nil), mutation.DependsOnTask...)
	}
	if len(mutation.DependsOnTaskFinished) > 0 || mutation.ClearDependsOnTaskFinished {
		changed.DependsOnTaskFinished = append([]string(nil), mutation.DependsOnTaskFinished...)
	}
	if len(mutation.Artifacts) > 0 || mutation.ClearArtifacts {
		changed.Artifacts = append([]string(nil), mutation.Artifacts...)
	}
	if len(mutation.ExpectWritten) > 0 || mutation.ClearExpectWritten {
		changed.ExpectWritten = append([]string(nil), mutation.ExpectWritten...)
	}
	if len(mutation.RequireWritten) > 0 || mutation.ClearRequireWritten {
		changed.RequireWritten = append([]string(nil), mutation.RequireWritten...)
	}
	if len(mutation.RequireReadable) > 0 || mutation.ClearRequireReadable {
		changed.RequireReadable = append([]string(nil), mutation.RequireReadable...)
	}
	if mutation.RequireGPUs != nil || mutation.ClearRequireGPUs {
		changed.RequireGPUs = model.CloneGPUs(mutation.RequireGPUs)
	}
	if len(mutation.RequireFree) > 0 || mutation.ClearRequireFree {
		changed.RequireFree = append([]string(nil), mutation.RequireFree...)
	}
	if len(mutation.Tags) > 0 || len(mutation.ClearTags) > 0 {
		tags := model.CloneTags(changed.Tags)
		if tags == nil {
			tags = make(map[string]string, len(mutation.Tags))
		}
		for _, key := range mutation.ClearTags {
			delete(tags, key)
		}
		maps.Copy(tags, mutation.Tags)
		changed.Tags = model.CloneTags(tags)
	}
	if mutation.GPUs != nil || mutation.ClearGPUs {
		changed.GPUs = model.CloneGPUs(mutation.GPUs)
	}
	if mutation.CPUs != nil || mutation.ClearCPUs {
		changed.CPUs = model.CloneCPUs(mutation.CPUs)
	}
	if mutation.PendingLimit != "" || mutation.ClearPendingLimit {
		changed.PendingLimit = mutation.PendingLimit
	}
	if mutation.Timeout != "" || mutation.ClearTimeout {
		changed.Timeout = mutation.Timeout
	}
	if mutation.Retry != nil || mutation.ClearRetry {
		changed.Retry = mutation.Retry
	}
	if mutation.ClearRetry {
		changed.RetryDelay, changed.RetryBackoff, changed.RetryMaxDelay = "", 0, ""
	}
	if mutation.RetryDelay != "" {
		changed.RetryDelay = mutation.RetryDelay
	}
	if mutation.RetryBackoff != 0 {
		changed.RetryBackoff = mutation.RetryBackoff
	}
	if mutation.RetryMaxDelay != "" {
		changed.RetryMaxDelay = mutation.RetryMaxDelay
	}
	if mutation.ClearRetryOn {
		changed.RetryOn, changed.NoRetryOn = nil, nil
	}
	if len(mutation.RetryOn) > 0 {
		changed.RetryOn = append([]string(nil), mutation.RetryOn...)
	}
	if len(mutation.NoRetryOn) > 0 {
		changed.NoRetryOn = append([]string(nil), mutation.NoRetryOn...)
	}
	if mutation.ArrayConcurrency > 0 || mutation.ClearArrayConcurrency {
		if mutation.ArrayConcurrency > 0 && changed.Array == nil {
			return fmt.Errorf("job %q is not an array job; --array-concurrency needs one", changed.ID)
		}
		changed.ArrayConcurrency = mutation.ArrayConcurrency
	}
	return nil
}

func mergeEnvironment(environment, updates []string) []string {
	values := make(map[string]string, len(updates))
	order := make([]string, 0, len(updates))
	for _, update := range updates {
		key, value, _ := strings.Cut(update, "=")
		if _, exists := values[key]; !exists {
			order = append(order, key)
		}
		values[key] = value
	}
	merged := make([]string, 0, len(environment)+len(order))
	applied := make(map[string]bool, len(values))
	for _, assignment := range environment {
		key, _, _ := strings.Cut(assignment, "=")
		value, update := values[key]
		if !update {
			merged = append(merged, assignment)
		} else if !applied[key] {
			merged = append(merged, key+"="+value)
			applied[key] = true
		}
	}
	for _, key := range order {
		if !applied[key] {
			merged = append(merged, key+"="+values[key])
		}
	}
	return merged
}

func validateRename(queue model.Queue, jobIndex int, newName string) error {
	for index, command := range queue.Commands {
		if index == jobIndex {
			continue
		}
		for _, job := range model.QueueToJobs([]model.QueuedCommand{command}) {
			if job.Name == newName {
				return fmt.Errorf("job name %q is already in use", newName)
			}
		}
	}
	oldName := queue.Commands[jobIndex].Name
	for index, command := range queue.Commands {
		if index == jobIndex {
			continue
		}
		for _, dependency := range append(command.AllDependencies(), command.AllTaskDependencies()...) {
			if dependency == oldName {
				return fmt.Errorf("job %q is referenced by dependency; rename is not allowed", oldName)
			}
		}
	}
	return nil
}

// editedQueue names the queue change and remove select jobs from: the
// project's queue, or the jobs of requestedRunID restored into it.
func editedQueue(projectName, requestedRunID string) string {
	if requestedRunID != "" {
		return fmt.Sprintf("run %s (restored as the queue of project %q)", requestedRunID, projectName)
	}
	return fmt.Sprintf("the queue of project %q", projectName)
}

// restoreSnapshot replaces queue with the command snapshot of
// requestedRunID, or leaves it alone when requestedRunID is empty. It returns
// a line that says so, for the edit's output, or "" when it leaves the queue.
func restoreSnapshot(editor Editor, paths state.ProjectPaths, requestedRunID string, queue *model.Queue) (string, error) {
	if requestedRunID == "" {
		return "", nil
	}
	runID, err := resolve.RunID(paths, requestedRunID)
	if err != nil {
		return "", err
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return "", err
	}
	snapshot, err := state.ReadQueueFile(filepath.Join(runDir, "commands.json"))
	if err != nil {
		return "", fmt.Errorf("failed to load command snapshot: %w", err)
	}
	if len(snapshot.Commands) == 0 {
		return "", errors.New("command snapshot has no jobs")
	}
	phase, err := project.RunPhaseOf(paths, runID)
	if err != nil {
		return "", fmt.Errorf("failed to check run %s state: %w", runID, err)
	}
	// Active and interrupted runs may still change or have live work; keep
	// their saved origins rather than treating a partial view as final.
	if phase != project.RunPhaseRunning && phase != project.RunPhaseInterrupted {
		source, err := resolvedRunQueue(editor, paths, runID, snapshot)
		if err != nil {
			return "", err
		}
		queueedit.RebaseOrigins(snapshot.Commands, source)
	}
	// Marks applied to that run, whose results already show them.
	for index := range snapshot.Commands {
		snapshot.Commands[index].MarkedStatus = ""
		snapshot.Commands[index].TaskMarkedStatus = nil
	}
	message := fmt.Sprintf("restored queue=%s from run=%s jobs=%d, replacing %d queued job(s)", paths.ProjectName, runID, model.QueueJobCount(snapshot.Commands), model.QueueJobCount(queue.Commands))
	*queue = snapshot
	return message, nil
}

// resolvedRunQueue reads the result each job of runID resolved to, including
// completed attempts of a run that ended without a summary.
func resolvedRunQueue(editor Editor, paths state.ProjectPaths, runID string, snapshot model.Queue) (queueedit.Run, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return queueedit.Run{}, err
	}
	resolved, err := runview.LoadRun(paths, runID, editor.Store)
	if err != nil {
		return queueedit.Run{}, fmt.Errorf("failed to resolve results from run %s: %w", runID, err)
	}
	results := make(map[string]model.JobResult, len(resolved.Jobs))
	for _, job := range resolved.Jobs {
		if !job.Final && job.Status == runlineage.StatusUnfinished {
			continue
		}
		result := job.Result
		if result.ID == "" {
			result.ID = job.Spec.ID
		}
		if result.AttemptID == "" {
			attemptID, _, err := state.LatestAttempt(runDir, job.Spec.ID)
			if err != nil {
				return queueedit.Run{}, fmt.Errorf("failed to find latest attempt for job %s in run %s: %w", job.Spec.ID, runID, err)
			}
			result.AttemptID = attemptID
		}
		results[job.Spec.ID] = result
	}
	cwd := ""
	context, contextErr := state.LoadContext(editor.Store, runDir)
	if contextErr == nil {
		cwd = context.CWD
	} else if !errors.Is(contextErr, os.ErrNotExist) {
		return queueedit.Run{}, fmt.Errorf("failed to load context for run %s: %w", runID, contextErr)
	}
	return queueedit.Run{
		ID: runID, Snapshot: snapshot, Results: results, CWD: cwd,
		Timestamps: func(jobID string) (string, string) {
			return state.ReadJobTimestamp(runDir, jobID, "submitted_at"), state.ReadJobTimestamp(runDir, jobID, "finished_at")
		},
	}, nil
}

// RestoredQueueConfirmation follows a change that restored a run's jobs into
// the queue: the queue, not the saved run, changed, and it now holds every
// job of that run rather than only the edited one.
const RestoredQueueConfirmation = "Only the queue was changed: it now holds all of that run's jobs, successful ones included. The saved run is unchanged."

// checkEditable rejects a change or remove on an empty queue, which never
// restores a run on its own (copy or --run-id restores one explicitly), and
// an attempt ID in selector, which names an attempt rather than a queued job.
func checkEditable(queue model.Queue, projectName string, selector model.CommandSelector) error {
	if len(queue.Commands) == 0 {
		return fmt.Errorf("project %q has no queued jobs; pass --run-id RUN_ID to first copy all of that run's jobs, successful ones included, into the queue, or restore only some with 'rotari copy'", projectName)
	}
	for _, id := range selector.IDs {
		if payload, err := state.DecodeAttemptID(id); err == nil {
			return fmt.Errorf("%s is an attempt ID; queue edits take a job ID, such as %s", id, payload.JobID)
		}
	}
	return nil
}
