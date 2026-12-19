package jobcontrol

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/state"
)

// resubmitAnswerTimeout bounds the wait for the run's answer while the run
// is still active; a run that ends meanwhile refuses the request instead.
var resubmitAnswerTimeout = 2 * time.Minute

// resubmitPoll is how often Resubmit looks for the answer.
var resubmitPoll = 100 * time.Millisecond

type ResubmitOptions struct {
	Cancel          bool     `json:"cancel,omitempty"`
	DryRun          bool     `json:"dry_run,omitempty"`
	ExecutorOptions []string `json:"executor_options,omitempty"`
}

// Resubmit asks project's active run, which must be runID when runID is not
// empty, to run jobIDs again as new attempts in the same run, appending
// executorOptions to their later attempts. Array job IDs stand for their
// tasks and attempt IDs for their jobs. A job whose next attempt has not
// been submitted to its executor takes executorOptions for that attempt,
// without being stopped. With cancel, jobs submitted to their executor are
// stopped and then run again; without it they are skipped. It returns what
// the run did to each job; it fails when the run refused the request, has
// finished, or resubmitted or updated nothing. DryRun asks for the same
// decision without applying it or signalling any jobs.
func (controller Controller) Resubmit(baseDir, project, runID string, jobIDs []string, options ResubmitOptions, source CancelSource) (string, []model.ResubmitTarget, error) {
	executorOptions := options.ExecutorOptions
	if len(jobIDs) == 0 {
		return "", nil, errors.New("resubmit needs a job selection: job IDs, --job-name, --stage, --matrix, or --filter-* options")
	}
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		return "", nil, err
	}
	lock, err := activeLock(paths, project, runID)
	if err != nil {
		return "", nil, fmt.Errorf("%w\n%s", err, finishedRunHint(paths, runID, jobIDs, executorOptions))
	}
	runDir, err := runDirectory(paths, lock)
	if err != nil {
		return "", nil, err
	}
	targets, err := controller.resubmitTargets(runDir, lock.RunID, jobIDs)
	if err != nil {
		return "", nil, err
	}
	request := model.ResubmitRequest{
		ID: resubmitRequestID(), At: now(), Source: string(source),
		JobIDs: targets, Cancel: options.Cancel, DryRun: options.DryRun, ExecutorOptions: executorOptions,
	}
	if err := controller.Store.WriteResubmitRequest(runDir, request); err != nil {
		return "", nil, fmt.Errorf("failed to write the resubmit request: %w", err)
	}
	response, err := controller.awaitResubmit(paths, runDir, lock.RunID, request.ID)
	if options.DryRun {
		if cleanupErr := state.RemoveResubmitPreview(runDir, request.ID); cleanupErr != nil {
			err = errors.Join(err, fmt.Errorf("clean up resubmit preview: %w", cleanupErr))
		}
	}
	if err != nil {
		return "", nil, fmt.Errorf("%w\n%s", err, finishedRunHint(paths, lock.RunID, jobIDs, executorOptions))
	}
	if response.Error != "" {
		return "", response.Targets, fmt.Errorf("%s\n%s", response.Error, finishedRunHint(paths, lock.RunID, jobIDs, executorOptions))
	}
	var stops, acted []string
	for _, target := range response.Targets {
		switch target.Action {
		case model.ResubmitStopping:
			stops = append(stops, target.JobID)
			acted = append(acted, target.JobID)
		case model.ResubmitReopened, model.ResubmitWaiting, model.ResubmitUpdated:
			acted = append(acted, target.JobID)
		}
	}
	message := resubmitMessage(project, lock.RunID, response.Targets, options.DryRun)
	if !options.DryRun && len(stops) > 0 {
		if _, err := controller.CancelJobs(runDir, project, lock.RunID, stops, source); err != nil {
			return message, response.Targets, fmt.Errorf("the run will resubmit %s once stopped, but stopping failed: %w", strings.Join(stops, ", "), err)
		}
	}
	if len(acted) == 0 && options.DryRun {
		return message, response.Targets, errors.New("no selected job would be resubmitted or updated")
	}
	if len(acted) == 0 && len(executorOptions) > 0 {
		return message, response.Targets, errors.New("no selected job was resubmitted or updated")
	}
	if len(acted) == 0 {
		return message, response.Targets, errors.New("no selected job was resubmitted")
	}
	if len(executorOptions) > 0 {
		message += "\n  The queue is unchanged. A retry drops resubmit options unless you use --use-resubmit-options."
		if !options.DryRun {
			message += "\n    rotari retry " + projectHint(paths) + " --run-id " + quoteOption(lock.RunID) + " --use-resubmit-options --dry-run"
			message += "\n  To add just these options to the next queue instead (replaces the job's list; array edits apply to all tasks):"
			for _, command := range keepOptionsCommands(paths, lock.RunID, acted, executorOptions) {
				message += "\n    " + command
			}
		}
	}
	return message, response.Targets, nil
}

// resubmitTargets checks that each ID names a job of the run, replacing
// attempt IDs with their jobs and array jobs with their tasks.
func (controller Controller) resubmitTargets(runDir, runID string, jobIDs []string) ([]string, error) {
	snapshot, err := loadCommandSnapshot(runDir)
	if err != nil {
		return nil, err
	}
	known := map[string]bool{}
	arrays := map[string][]string{}
	for _, command := range snapshot.Commands {
		for _, job := range model.QueueToJobs([]model.QueuedCommand{command}) {
			known[job.ID] = true
			if command.Array != nil {
				arrays[command.ID] = append(arrays[command.ID], job.ID)
			}
		}
	}
	seen := map[string]bool{}
	var targets []string
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			targets = append(targets, id)
		}
	}
	for _, id := range jobIDs {
		if strings.HasPrefix(id, "att_") {
			payload, err := state.DecodeAttemptID(id)
			if err != nil {
				return nil, err
			}
			if payload.RunID != runID {
				return nil, fmt.Errorf("attempt %q belongs to run %q, not the active run %q", id, payload.RunID, runID)
			}
			id = payload.JobID
		}
		if tasks, ok := arrays[id]; ok {
			for _, task := range tasks {
				add(task)
			}
			continue
		}
		if !state.IsValidPathElement(id) || !known[id] {
			return nil, fmt.Errorf("job %q is not a job of run %s", id, runID)
		}
		add(id)
	}
	return targets, nil
}

// awaitResubmit waits for the run's answer to requestID. A run that is no
// longer the active one answers every request it had left; one that ended
// without answering is an error, never taken as success.
func (controller Controller) awaitResubmit(paths state.ProjectPaths, runDir, runID, requestID string) (model.ResubmitResponse, error) {
	deadline := time.Now().Add(resubmitAnswerTimeout)
	for {
		response, ok, err := controller.Store.LoadResubmitResponse(runDir, requestID)
		if err != nil {
			return response, fmt.Errorf("failed to read the run's answer: %w", err)
		}
		if ok {
			return response, nil
		}
		lockState, _, lockErr := project.InspectRunLockFor(paths, runID)
		if lockErr != nil {
			return model.ResubmitResponse{}, fmt.Errorf("inspect run while waiting for resubmit: %w", lockErr)
		}
		if lockState != state.LockActive && lockState != state.LockRemote {
			// The run may have answered just before it ended.
			if response, ok, err := controller.Store.LoadResubmitResponse(runDir, requestID); err == nil && ok {
				return response, nil
			}
			return model.ResubmitResponse{}, fmt.Errorf("run %s is no longer running; resubmit acts only on an active run", runID)
		}
		if time.Now().After(deadline) {
			return model.ResubmitResponse{}, fmt.Errorf("run %s did not answer the resubmit request within %s; its coordinator may be from an older rotari or not responding", runID, resubmitAnswerTimeout)
		}
		time.Sleep(resubmitPoll)
	}
}

func resubmitRequestID() string {
	return time.Now().UTC().Format("20060102-150405.000000000") + "-" + strconv.Itoa(os.Getpid())
}

func resubmitMessage(project, runID string, targets []model.ResubmitTarget, dryRun bool) string {
	var builder strings.Builder
	title := "Resubmit requested"
	if dryRun {
		title = "dry run: resubmit (no jobs changed)"
	}
	fmt.Fprintf(&builder, "%s\n  Project: %s\n  Run: %s", title, project, runID)
	for _, target := range targets {
		line := target.Action
		switch target.Action {
		case model.ResubmitStopping:
			line = "stopping, then resubmitting"
		case model.ResubmitWaiting:
			line = "not started yet; its next attempt takes the new options"
		case model.ResubmitUpdated:
			line = "updated: not submitted yet; its next attempt takes the new options"
		}
		if target.Reason != "" {
			line += ": " + target.Reason
		}
		fmt.Fprintf(&builder, "\n  %s: %s", target.JobID, line)
		if dryRun && target.Action != model.ResubmitSkipped {
			if target.Name != "" {
				fmt.Fprintf(&builder, " job_name=%s", quoteOption(target.Name))
			}
			fmt.Fprintf(&builder, " executor=%s executor_options=[%s] command=%s", target.Executor, strings.Join(target.ExecutorOptions, " "), executor.JoinShellWords(target.Command))
		}
	}
	return builder.String()
}

// ResubmitNotRunningHint is the hint Resubmit adds when project has no
// active run, for callers that found it out first, such as a selection.
func ResubmitNotRunningHint(baseDir, project string, jobIDs, executorOptions []string) string {
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		return ""
	}
	return finishedRunHint(paths, "", jobIDs, executorOptions)
}

// finishedRunHint names the commands that do what resubmit cannot once the
// run has finished. runID is the run jobIDs belong to; empty means the
// latest settled run, which retry starts from.
func finishedRunHint(paths state.ProjectPaths, runID string, jobIDs []string, executorOptions []string) string {
	var hint strings.Builder
	hint.WriteString("To run failed jobs again after the run, start a retry:")
	if len(executorOptions) > 0 {
		if runID == "" {
			// Without a settled run there is nothing to restore; the
			// commands then name the IDs as given.
			runID, _ = resolve.RunID(paths, model.Latest)
		}
		for _, command := range keepOptionsCommands(paths, runID, jobIDs, executorOptions) {
			hint.WriteString("\n  " + command)
		}
	}
	command := "\n  rotari retry " + projectHint(paths)
	for _, id := range jobIDs {
		if state.IsValidPathElement(id) && !strings.HasPrefix(id, "att_") {
			command += " -j " + id
		}
	}
	hint.WriteString(command)
	return hint.String()
}

// keepOptionsCommands returns the rotari change commands that give the
// queue executorOptions for jobIDs, jobs or attempts of runID. change takes
// one job ID, and an array's tasks share their queued command, so there is
// one command per queued command, naming the array for its tasks. When the
// queue is empty, as after a run consumed it, the first command restores
// runID with --run-id; the later ones edit what it restored. Only when no
// job is known does a command name JOB_ID for the user to fill in.
func keepOptionsCommands(paths state.ProjectPaths, runID string, jobIDs, executorOptions []string) []string {
	optionsOf := map[string][]string{}
	commandOf := map[string]string{}
	if state.IsValidPathElement(runID) {
		if runDir, err := state.SafeJoin(paths.RunsDir, runID); err == nil {
			if snapshot, err := loadCommandSnapshot(runDir); err == nil {
				for _, command := range snapshot.Commands {
					optionsOf[command.ID] = command.ExecutorOptions
					for _, job := range model.QueueToJobs([]model.QueuedCommand{command}) {
						commandOf[job.ID] = command.ID
					}
					commandOf[command.ID] = command.ID
				}
			}
		}
	}
	seen := map[string]bool{}
	var ids []string
	for _, id := range jobIDs {
		if payload, err := state.DecodeAttemptID(id); err == nil {
			id = payload.JobID
		}
		if command, ok := commandOf[id]; ok {
			id = command
		}
		// IDs come from the user; leave out any that could not be a job
		// or would read as an option.
		if !state.IsValidPathElement(id) || strings.HasPrefix(id, "-") || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return []string{"rotari change " + projectHint(paths) + " --job-id JOB_ID --executor-option=" + quoteOption(strings.Join(executorOptions, " "))}
	}
	restore := ""
	if queue, err := state.LoadQueue(paths.QueueFile); err == nil {
		if len(queue.Commands) == 0 && len(commandOf) > 0 {
			restore = " --run-id " + quoteOption(runID)
		}
		for _, command := range queue.Commands {
			optionsOf[command.ID] = command.ExecutorOptions
		}
	}
	commands := make([]string, 0, len(ids))
	for _, id := range ids {
		// change replaces the whole list, unlike resubmit.
		command := "rotari change " + projectHint(paths) + restore + " --job-id " + quoteOption(id)
		for _, option := range slices.Concat(optionsOf[id], executorOptions) {
			command += " --executor-option=" + quoteOption(option)
		}
		commands = append(commands, command)
		restore = ""
	}
	return commands
}

func projectHint(paths state.ProjectPaths) string {
	return "-b " + quoteOption(paths.BaseDir) + " -p " + quoteOption(paths.ProjectName)
}

// quoteOption quotes a value for a POSIX shell when it needs it.
func quoteOption(value string) string {
	if value != "" && strings.IndexFunc(value, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-_./=:,+@%", r))
	}) < 0 {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// RunJobs names jobs of one run.
type RunJobs struct {
	RunID string
	// Jobs maps a queued command's ID to the IDs naming its jobs.
	Jobs map[string][]string
}

// UnfinishedJobs returns each active run of the project, in ID order, with
// those of its jobs that the queued commands commandIDs define and that
// have no final result yet: running, submitted, or waiting to be
// submitted, for their dependencies, a free slot, or a retry delay. An
// array is named by its command ID when none of its tasks has a final
// result, since resubmit takes it for its tasks. Runs with no such job are
// left out.
func UnfinishedJobs(paths state.ProjectPaths, commandIDs []string) ([]RunJobs, error) {
	inspection, err := project.Inspect(paths)
	if err != nil {
		return nil, err
	}
	wanted := make(map[string]bool, len(commandIDs))
	for _, id := range commandIDs {
		wanted[id] = true
	}
	var runs []RunJobs
	for _, open := range inspection.OpenRuns() {
		if open.State != project.Running {
			continue
		}
		runDir, err := runDirectory(paths, model.LockInfo{RunID: open.RunID})
		if err != nil {
			return nil, err
		}
		snapshot, err := loadCommandSnapshot(runDir)
		if err != nil {
			return nil, fmt.Errorf("run %s: %w", open.RunID, err)
		}
		carried := carriedJobs(runDir)
		jobIDs := map[string][]string{}
		for _, command := range snapshot.Commands {
			if !wanted[command.ID] {
				continue
			}
			jobs := model.QueueToJobs([]model.QueuedCommand{command})
			var unfinished []string
			for _, job := range jobs {
				if _, ok := carried[job.ID]; ok {
					continue
				}
				final, err := hasFinalResult(runDir, job.ID)
				if err != nil {
					return nil, fmt.Errorf("run %s: %w", open.RunID, err)
				}
				if !final {
					unfinished = append(unfinished, job.ID)
				}
			}
			if command.Array != nil && len(unfinished) == len(jobs) && len(jobs) > 0 {
				unfinished = []string{command.ID}
			}
			if len(unfinished) > 0 {
				jobIDs[command.ID] = unfinished
			}
		}
		if len(jobIDs) > 0 {
			runs = append(runs, RunJobs{RunID: open.RunID, Jobs: jobIDs})
		}
	}
	return runs, nil
}

// hasFinalResult reports whether the run recorded jobID's final result:
// its latest attempt, or the job when it never started, holds one.
func hasFinalResult(runDir, jobID string) (bool, error) {
	jobDir, err := state.LatestAttemptJobDir(runDir, jobID)
	if err != nil {
		return false, err
	}
	path, err := state.ValidatedStateFile(jobDir, state.FinalResultFileName)
	if err != nil {
		return false, err
	}
	// codeql[go/path-injection]: path is returned by ValidatedStateFile for a fixed state file.
	if _, err := os.Stat(path); err == nil {
		return true, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return false, nil
}

// ResubmitCommand returns the rotari resubmit command that appends
// executorOptions to the later attempts of jobIDs, jobs of project's active
// run runID.
func ResubmitCommand(paths state.ProjectPaths, runID string, jobIDs, executorOptions []string) string {
	command := "rotari resubmit " + projectHint(paths) + " --run-id " + quoteOption(runID)
	for _, option := range executorOptions {
		command += " --executor-option=" + quoteOption(option)
	}
	separator := ""
	for _, id := range jobIDs {
		if strings.HasPrefix(id, "-") {
			separator = " --"
		}
	}
	command += separator
	for _, id := range jobIDs {
		command += " " + quoteOption(id)
	}
	return command
}
