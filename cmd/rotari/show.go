package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/diagnose"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobfilter"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/report"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

const (
	pagerLineLimit     = 24
	statusJSONName     = "status.json"
	runNotFoundMessage = "run %q not found"
	jobNotFoundMessage = "job %q not found in run %q"
	noLogsJobError     = "--no-logs requires --job-id, a job selector, or an attempt ID selecting one job or task, not a project, run, or whole array"
)

func resolveShowJobTargets(scope resolve.Scope, cliProjectName, runID, selector string, byName bool) ([]resolve.Job, error) {
	if runID != "" {
		baseDir, projectName, err := resolveCLIExistingRun(scope.BaseDir, cliProjectName, runID)
		if err != nil {
			return nil, err
		}
		paths, err := state.ResolveProjectPaths(baseDir, projectName)
		if err != nil {
			return nil, err
		}
		target, found, err := resolve.JobInRun(paths, runID, selector, byName)
		if err != nil || !found {
			return nil, err
		}
		return []resolve.Job{target}, nil
	}
	return resolve.Jobs(scope, cliProjectName, selector, byName, true)
}

func showJobNameTargets(scope resolve.Scope, cliProjectName, runID, jobName string) ([]resolve.Job, error) {
	return resolveShowJobTargets(scope, cliProjectName, runID, jobName, true)
}

func applyShowSelectorTarget(target resolve.Job, basedir, projectName, runID, jobID *string, showQueue *bool) {
	*basedir, *projectName, *runID, *jobID = target.BaseDir, target.ProjectName, target.RunID, target.JobID
	if target.FromQueue {
		*showQueue = true
	}
}

// cmdShow displays project, queue, run, job, log, report, and registry views.
func cmdShow(args []string) int {
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	queueNameOption := cliString(fs, "project-name", "")
	runIDOption := cliString(fs, "run-id", "")
	showQueueOption := cliBool(fs, "queue", false)
	jobIDOption := cliString(fs, "job-id", "")
	jobNameOption := cliString(fs, "job-name", "")
	filterOptions := cliJobFilterOptions(fs, queueRunJobFilters)
	showLogs := cliBool(fs, "logs", false)
	showFailedLogs := cliBool(fs, "failed-logs", false)
	noLogs := cliBool(fs, "no-logs", false)
	logOnly := cliBool(fs, "log-only", false)
	followLogs := cliBool(fs, "follow", false)
	streamOption := cliString(fs, "stream", "both")
	tailLines := cliInt(fs, "tail", 0)
	noPager := cliBool(fs, "no-pager", false)
	jsonOutput := cliBool(fs, "json", false)
	reportOutput := cliBool(fs, "report", false)
	artifactsOutput := cliBool(fs, "artifacts", false)
	wide := cliBool(fs, "wide", false)
	if err := cliParse(fs, args); err != nil {
		return usageCode(*jsonOutput)
	}
	if *jsonOutput && (*showLogs || *showFailedLogs || *followLogs || cliOptionSet(fs, "stream")) {
		printError("--json cannot be combined with log output")
		return usageCode(true)
	}
	if *noLogs && (*showLogs || *showFailedLogs || *followLogs || cliOptionSet(fs, "stream") || cliOptionSet(fs, "tail") || *jsonOutput || *reportOutput || *artifactsOutput || *wide) {
		printError("--no-logs cannot be combined with --logs, --failed-logs, --follow, --stream, --tail, --json, --report, --artifacts, or --wide")
		return usageCode(*jsonOutput)
	}
	if *logOnly && (*showLogs || *showFailedLogs || *noLogs || *followLogs || *jsonOutput || *reportOutput || *artifactsOutput || *wide || *showQueueOption) {
		printError("--log-only cannot be combined with --logs, --failed-logs, --no-logs, --follow, --json, --report, --artifacts, --wide, or --queue")
		return usageCode(*jsonOutput)
	}
	if *wide && (*jsonOutput || *reportOutput || *showLogs || *showFailedLogs || *followLogs || *artifactsOutput) {
		printError("--wide applies to the run and queue tables; it cannot be combined with JSON, report, log, follow, or artifacts options")
		return usageCode(*jsonOutput)
	}
	if *streamOption != "both" && *streamOption != "stdout" && *streamOption != "stderr" {
		printError("--stream must be both, stdout, or stderr")
		return usageCode(*jsonOutput)
	}
	if *tailLines < 0 {
		printError("--tail must be a positive number of lines")
		return usageCode(*jsonOutput)
	}
	if cliOptionSet(fs, "tail") && (*followLogs || *jsonOutput || *reportOutput || *artifactsOutput) {
		printError("--tail cannot be combined with --follow, --json, --report, or --artifacts")
		return usageCode(*jsonOutput)
	}
	if *followLogs && *streamOption == "both" && cliOptionSet(fs, "stream") {
		printError("--follow requires --stream stdout or --stream stderr")
		return 1
	}
	scope, err := filterOptions.scope()
	if err != nil {
		printError(err)
		return usageCode(*jsonOutput)
	}
	filter := filterOptions.filter()
	// resultSelection filters the job table by result, like copy and run;
	// logs and reports only know --failed.
	failedOnly, unfinishedOnly, successOnly := filterOptions.resultFilters()
	resultSelection := filterOptions.resultSelection()
	// Result and execution conditions need a run's results, so they select a
	// run view like a result selection does.
	resultFilter := resultSelection != "" || filter.HasRunConditions()
	if (unfinishedOnly || successOnly) && (*showLogs || *showFailedLogs || *followLogs || *reportOutput || *jsonOutput) {
		printError("--unfinished and --success filter the job table; logs, reports, and JSON take --failed only")
		return usageCode(*jsonOutput)
	}
	if scope.Kinds() > 1 {
		printError("--stage cannot be combined with --matrix")
		return usageCode(*jsonOutput)
	}
	if len(fs.Args()) > 1 {
		printError("usage: " + cliUsage("show"))
		return usageCode(*jsonOutput)
	}
	selector := ""
	if len(fs.Args()) == 1 {
		selector = fs.Args()[0]
		if *runIDOption != "" || *jobIDOption != "" || *jobNameOption != "" || *showQueueOption {
			printError("a positional selector cannot be combined with run, job, queue, or list options")
			return usageCode(*jsonOutput)
		}
	}
	if *jobIDOption != "" && *jobNameOption != "" {
		printError("--job-id cannot be combined with --job-name")
		return usageCode(*jsonOutput)
	}
	attemptID := ""
	if selector != "" && strings.HasPrefix(selector, "att_") {
		attemptID = selector
		baseDir, projectName, resolvedRunID, resolvedJobID, err := resolveCLIAttempt(selector, *basedir, *queueNameOption, "")
		if err != nil {
			printError(err)
			return 1
		}
		*basedir, *queueNameOption, *runIDOption, *jobIDOption = baseDir, projectName, resolvedRunID, resolvedJobID
		selector = ""
	}
	if selector != "" {
		if location, found, err := resolveRunLocation(selector); err != nil {
			printError(err)
			return 1
		} else if found {
			baseDir, projectName, err := resolveCLIExistingRun(*basedir, *queueNameOption, selector)
			if err != nil {
				printError(err)
				return 1
			}
			*basedir, *queueNameOption, *runIDOption = baseDir, projectName, location.RunID
			selector = ""
		}
	}
	if selector == model.Latest {
		*runIDOption, selector = model.Latest, ""
	}
	if selector != "" && !cliOptionSet(fs, "project-name") {
		// A project name comes next, as in wait: "show sweep" is
		// "show -p sweep".
		baseDir, found, err := resolve.ProjectBaseDir(cliScope(fs, *basedir), selector)
		if err != nil {
			printError(err)
			return 1
		}
		if found {
			*basedir, *queueNameOption = baseDir, selector
			selector = ""
		}
	}
	// An attempt ID, run ID, latest, or project has been applied above like
	// its option. A selector left here is searched for as a run name, job
	// ID, or job name, which the output options do not take.
	if selector != "" && (*showLogs || *showFailedLogs || *followLogs || *jsonOutput || *reportOutput) {
		printError("a run name, job ID, or job name selector cannot be combined with log, follow, JSON, or report options; use --run-id or --job-id")
		return usageCode(*jsonOutput)
	}
	if strings.HasPrefix(*jobIDOption, "att_") {
		attemptID = *jobIDOption
		baseDir, projectName, resolvedRunID, resolvedJobID, err := resolveCLIAttempt(*jobIDOption, *basedir, *queueNameOption, *runIDOption)
		if err != nil {
			printError(err)
			return 1
		}
		*basedir, *queueNameOption, *runIDOption, *jobIDOption = baseDir, projectName, resolvedRunID, resolvedJobID
	}
	if *jobIDOption != "" && attemptID == "" && *runIDOption == "" {
		targets, err := resolveShowJobTargets(cliScope(fs, *basedir), *queueNameOption, "", *jobIDOption, false)
		if err != nil {
			printError(err)
			return 1
		}
		if len(targets) == 0 {
			printError(resolve.JobIDNotFound(cliScope(fs, *basedir), *queueNameOption, *jobIDOption, "queues or latest runs", true))
			return 1
		}
		if len(targets) > 1 {
			printError(resolve.AmbiguousError(fmt.Sprintf("job %q", *jobIDOption), targets))
			return 1
		}
		applyShowSelectorTarget(targets[0], basedir, queueNameOption, runIDOption, jobIDOption, showQueueOption)
	}
	if selector != "" {
		targets, err := resolve.RunsOrJobs(cliScope(fs, *basedir), *queueNameOption, selector)
		if err != nil {
			var missingProject *resolve.ProjectNotFoundError
			if errors.As(err, &missingProject) {
				err = fmt.Errorf("selector %q not found: %w", selector, err)
			}
			printError(err)
			return 1
		}
		if len(targets) == 0 {
			printErrorf("selector %q not found", selector)
			return 1
		}
		if len(targets) > 1 {
			printError(resolve.AmbiguousError(fmt.Sprintf("selector %q", selector), targets))
			return 1
		}
		applyShowSelectorTarget(targets[0], basedir, queueNameOption, runIDOption, jobIDOption, showQueueOption)
	}
	if *jobNameOption != "" {
		targets, err := showJobNameTargets(cliScope(fs, *basedir), *queueNameOption, *runIDOption, *jobNameOption)
		if err != nil {
			printError(err)
			return 1
		}
		if len(targets) == 0 {
			printErrorf("job name %q not found", *jobNameOption)
			return 1
		}
		if len(targets) > 1 {
			printError(resolve.AmbiguousError(fmt.Sprintf("job name %q", *jobNameOption), targets))
			return 1
		}
		applyShowSelectorTarget(targets[0], basedir, queueNameOption, runIDOption, jobIDOption, showQueueOption)
	}
	if *noLogs && *jobIDOption == "" {
		printError(noLogsJobError)
		return 1
	}
	if *logOnly && *jobIDOption == "" {
		printError(logOnlyJobError)
		return 1
	}
	if *artifactsOutput {
		if *jobIDOption == "" {
			printError("--artifacts requires --job-id, a job selector, or an attempt ID")
			return usageCode(*jsonOutput)
		}
		if *showLogs || *showFailedLogs || *followLogs || *jsonOutput || *reportOutput || *showQueueOption || resultFilter || cliOptionSet(fs, "stream") {
			printError("--artifacts cannot be combined with log, follow, stream, JSON, report, queue, list, or result filter options")
			return usageCode(*jsonOutput)
		}
	}
	if cliOptionSet(fs, "tail") && !*showLogs && !*showFailedLogs && *jobIDOption == "" {
		printError("--tail requires --logs, --failed-logs, or --job-id")
		return 1
	}
	if cliOptionSet(fs, "stream") && (*reportOutput || (!*showLogs && !*showFailedLogs && !*followLogs && *jobIDOption == "")) {
		printError("--stream requires a job log, --logs, or --failed-logs view")
		return 1
	}
	if scope.Kinds() > 0 && (*jobIDOption != "" || *showLogs || *showFailedLogs || *followLogs || *jsonOutput || *reportOutput) {
		printError("--stage and --matrix cannot be combined with job, log, follow, JSON, or report options")
		return usageCode(*jsonOutput)
	}
	if !filter.Empty() && (*jobIDOption != "" || *showLogs || *showFailedLogs || *followLogs || *jsonOutput || *reportOutput) {
		printError("--filter-* options cannot be combined with job, log, follow, JSON, or report options")
		return usageCode(*jsonOutput)
	}
	if *reportOutput && (*showQueueOption || *showLogs || *showFailedLogs || *followLogs || *jsonOutput) {
		printError("--report cannot be combined with queue, log, follow, or JSON options")
		return usageCode(*jsonOutput)
	}
	if *showQueueOption && (*runIDOption != "" || resultFilter || *showLogs || *showFailedLogs || *followLogs) {
		printError("--queue cannot be combined with run, log, or filter options")
		return usageCode(*jsonOutput)
	}
	baseDir, queueName, err := resolveCLIExistingRun(*basedir, *queueNameOption, *runIDOption)
	if err != nil {
		if strings.Contains(err.Error(), "multiple projects exist") {
			printErrorf("%v\nList projects with: rotari projects", err)
			return 1
		}
		printError(err)
		return 1
	}
	paths, err := state.ResolveProjectPaths(baseDir, queueName)
	if err != nil {
		printErrorf("failed to resolve paths: %v", err)
		return 1
	}
	if *logOnly {
		reportInterruptedProject(paths)
		runID, err := logOnlyRun(paths, *runIDOption, *jobIDOption, *showQueueOption)
		if err != nil {
			printError(err)
			return 1
		}
		return showWithPager(!*noPager, func(writer io.Writer) int {
			if err := writeJobLog(writer, paths, runID, *jobIDOption, attemptID, *streamOption, *tailLines); err != nil {
				printError(err)
				return 1
			}
			return 0
		})
	}
	if *showQueueOption {
		if cliOptionSet(fs, "stream") {
			printError("--stream cannot be combined with --queue")
			return 1
		}
		queue, err := state.LoadQueue(paths.QueueFile)
		if err != nil {
			printErrorf("failed to load queue: %v", err)
			return 1
		}
		if arrayScope, ok := arrayCommandScope(queue.Commands, *jobIDOption); ok {
			if *jsonOutput {
				return showQueueSelectionJSON(paths, queue, *jobIDOption)
			}
			if *noLogs {
				printError(noLogsJobError)
				return 1
			}
			return showQueue(paths, queue, arrayScope, jobfilter.Filter{}, *wide)
		}
		if *jobIDOption != "" {
			if *jsonOutput {
				return showQueueSelectionJSON(paths, queue, *jobIDOption)
			}
			if *wide {
				printError(wideJobError)
				return 1
			}
			return showQueueJob(paths, queue, *jobIDOption)
		}
		if *jsonOutput {
			return showQueueJSON(paths, queue)
		}
		return showQueue(paths, queue, scope, filter, *wide)
	}
	reportInterruptedProject(paths)
	selectedRunID := *runIDOption
	if selectedRunID == "" {
		inspection, err := project.Inspect(paths)
		projectState, stateRunID := inspection.State, inspection.RunID
		if err != nil {
			printErrorf("failed to check project state: %v", err)
			return 1
		}
		open := inspection.OpenRuns()
		if inspection.Runs != nil && len(open) > 0 {
			singleRunView := *showLogs || *showFailedLogs || *followLogs || *reportOutput || *artifactsOutput || *jobIDOption != ""
			if !singleRunView {
				return showOpenRuns(paths, open, showJobFilter{selection: resultSelection, scope: scope, filter: filter}, *wide, *jsonOutput)
			}
			if len(open) > 1 {
				candidates := make([]resolve.Job, 0, len(open))
				for _, current := range open {
					candidates = append(candidates, resolve.Job{Run: resolve.Run{BaseDir: baseDir, ProjectName: queueName, RunID: current.RunID}})
				}
				printError(resolve.AmbiguousError("run-specific view", candidates))
				return 1
			}
		}
		if projectState == project.Running {
			selectedRunID = stateRunID
		} else if projectState == project.Interrupted {
			selectedRunID = stateRunID
			if !*jsonOutput {
				printInterruptedRunNotice(stateRunID)
				// These views omit the lifecycle header and its recovery commands.
				if *showLogs || *showFailedLogs || *reportOutput || *artifactsOutput {
					fmt.Println(runview.InterruptionRecovery(stateRunID, hintLocation(paths)))
				}
			}
		} else {
			queue, err := state.LoadQueue(paths.QueueFile)
			if err != nil {
				printErrorf("failed to load queue: %v", err)
				return 1
			}
			// Options that only apply to runs look past a non-empty queue to
			// the latest run; other views show the queue.
			runOnly := *showLogs || *showFailedLogs || *followLogs || resultFilter || *reportOutput || *artifactsOutput || cliOptionSet(fs, "stream")
			if len(queue.Commands) > 0 && !runOnly {
				if arrayScope, ok := arrayCommandScope(queue.Commands, *jobIDOption); ok {
					if *jsonOutput {
						return showQueueSelectionJSON(paths, queue, *jobIDOption)
					}
					if *noLogs {
						printError(noLogsJobError)
						return 1
					}
					return showQueue(paths, queue, arrayScope, jobfilter.Filter{}, *wide)
				}
				if *jobIDOption != "" {
					if *jsonOutput {
						return showQueueSelectionJSON(paths, queue, *jobIDOption)
					}
					if *wide {
						printError(wideJobError)
						return 1
					}
					return showQueueJob(paths, queue, *jobIDOption)
				}
				if *jsonOutput {
					return showQueueJSON(paths, queue)
				}
				return showQueue(paths, queue, scope, filter, *wide)
			}
			if project.CountRuns(paths) == 0 && runOnly {
				printErrorf("project %q has no runs; logs, failed filters, and reports need one", paths.ProjectName)
				return 1
			}
			if project.CountRuns(paths) == 0 {
				if *jsonOutput {
					return showQueueJSON(paths, queue)
				}
				printErrorf("WARNING: project %q has no runs or queued jobs; nothing to show", paths.ProjectName)
				writeShowTargetHeaderWithMode(os.Stdout, paths, "project")
				fmt.Println("\nNo runs or queued jobs found.")
				return 0
			}
		}
	}
	runID, err := resolve.RunID(paths, selectedRunID)
	if err != nil {
		printError(err)
		return 1
	}
	if runQueue, err := state.LoadQueue(filepath.Join(paths.RunsDir, runID, "commands.json")); err == nil && !*reportOutput {
		if arrayScope, ok := arrayCommandScope(runQueue.Commands, *jobIDOption); ok {
			if *noLogs {
				printError(noLogsJobError)
				return 1
			}
			if *artifactsOutput {
				printErrorf("--artifacts requires --job-id of one task, not of the array %q", *jobIDOption)
				return 1
			}
			if *jsonOutput {
				return showRunJobJSON(paths, runID, *jobIDOption, "", resultSelection)
			}
			return showRun(paths, runID, showJobFilter{selection: resultSelection, scope: arrayScope}, *wide)
		}
	}
	if *jobIDOption != "" {
		if *wide {
			printError(wideJobError)
			return 1
		}
		if *artifactsOutput {
			return showWithPager(!*noPager, func(writer io.Writer) int {
				return showJobArtifacts(writer, paths, runID, *jobIDOption, attemptID)
			})
		}
		if *reportOutput {
			report, err := report.Build(jsonStore(), paths, runID, *jobIDOption, false, attemptID, true)
			if err != nil {
				printError(err)
				return 1
			}
			fmt.Print(report)
			return 0
		}
		if *jsonOutput {
			return showRunJobJSON(paths, runID, *jobIDOption, attemptID, resultSelection)
		}
		phase, err := project.RunPhaseOf(paths, runID)
		if err != nil {
			printErrorf("failed to check queue state: %v", err)
			return 1
		}
		if !*noLogs && shouldFollowLogs(*followLogs, phase == project.RunPhaseRunning, isTerminal(os.Stdout)) {
			stream := *streamOption
			if stream == "both" {
				stream = "stdout"
			}
			return followJobLog(os.Stdout, paths, runID, *jobIDOption, attemptID, stream)
		}
		return showWithPager(!*noPager, func(writer io.Writer) int {
			return showJobAttemptInPhase(writer, paths, phase, nil, runID, *jobIDOption, attemptID, *tailLines, *noLogs, *streamOption)
		})
	}
	if *followLogs {
		printError("--follow requires --job-id")
		return 1
	}
	if *showLogs || *showFailedLogs {
		if *jsonOutput {
			printError("--json cannot be combined with log output")
			return 1
		}
		return showWithPager(!*noPager, func(writer io.Writer) int {
			return showRunLogs(writer, paths, runID, *showFailedLogs || failedOnly, *tailLines, *streamOption)
		})
	}
	if *reportOutput {
		report, err := report.Build(jsonStore(), paths, runID, "", failedOnly, "", true)
		if err != nil {
			printError(err)
			return 1
		}
		fmt.Print(report)
		return 0
	}
	if *jsonOutput {
		return showRunJSON(paths, runID, resultSelection)
	}
	nextQueue, err := nextQueueForRun(paths, runID)
	if err != nil {
		printErrorf("failed to load next queue: %v", err)
		return 1
	}
	if code := showRun(paths, runID, showJobFilter{selection: resultSelection, scope: scope, filter: filter}, *wide); code != 0 {
		return code
	}
	if nextQueue != nil {
		fmt.Println("\n=== Next queue ===")
		return showQueue(paths, *nextQueue, model.CommandSelector{}, jobfilter.Filter{}, *wide)
	}
	return 0
}

const wideJobError = "--wide cannot be combined with one job's view; it applies to the run and queue tables"

func hasMultipleProjects(baseDir string) (bool, error) {
	projects, err := state.ProjectNamesOrNone(baseDir)
	return len(projects) > 1, err
}

type showJSON struct {
	Concurrency   *model.RunConcurrency `json:"concurrency,omitempty"`
	SchemaVersion int                   `json:"schema_version"`
	State         string                `json:"state"`
	BaseDir       string                `json:"base_dir"`
	Project       string                `json:"project_name"`
	RunID         string                `json:"run_id"`
	RunDir        string                `json:"run_dir"`
	Summary       *model.RunSummary     `json:"summary,omitempty"`
	Lifecycle     string                `json:"lifecycle,omitempty"`
	// HeartbeatWarning is runview.HeartbeatWarning for a running run.
	HeartbeatWarning string                    `json:"heartbeat_warning,omitempty"`
	Interruption     *model.RunInterruption    `json:"interruption,omitempty"`
	Client           *model.RunClientStatus    `json:"client_status,omitempty"`
	Jobs             []showJSONJob             `json:"jobs,omitempty"`
	Failures         []runlineage.FailureGroup `json:"failures,omitempty"`
	Commands         model.Queue               `json:"commands"`
	NextQueue        *model.Queue              `json:"next_queue,omitempty"`
}

type showJobCounts struct {
	success   int
	failed    int
	blocked   int
	cancelled int
	running   int
	waiting   int
	pending   int
	suspended int
	unknown   int
	// notStarted counts jobs a failed run never started; the summary line
	// names them only when there are any.
	notStarted int
}

// showJobFilter selects the rows of a run job table.
type showJobFilter struct {
	// selection, when set, keeps the jobs whose result matches it, such as
	// "failed" or "failed,unfinished"; see model.ResultSelection.
	selection string
	// scope, when set, keeps only the jobs of one stage or matrix.
	scope model.CommandSelector
	// filter keeps only the jobs that pass its conditions.
	filter jobfilter.Filter
}

// arrayCommandScope reports whether jobID names an array command, whose
// tasks show lists as a table instead of one job's details.
func arrayCommandScope(commands []model.QueuedCommand, jobID string) (model.CommandSelector, bool) {
	for _, command := range commands {
		if jobID != "" && command.ID == jobID && command.Array != nil {
			return model.CommandSelector{IDs: []string{jobID}}, true
		}
	}
	return model.CommandSelector{}, false
}

// scopedJobIDs returns the IDs of the jobs, array tasks included, of the
// commands that scope selects and filter keeps, or nil when neither is set.
func scopedJobIDs(commands []model.QueuedCommand, scope model.CommandSelector, filter jobfilter.Filter) (map[string]bool, error) {
	if scope.Kinds() == 0 && filter.Empty() {
		return nil, nil
	}
	indexes := make([]int, 0, len(commands))
	if scope.Kinds() > 0 {
		selected, err := model.SelectCommands(commands, scope)
		if err != nil {
			return nil, err
		}
		indexes = selected
	} else {
		for index := range commands {
			indexes = append(indexes, index)
		}
	}
	ids := make(map[string]bool)
	for _, index := range indexes {
		if !filter.MatchesCommand(commands[index]) {
			continue
		}
		for _, job := range model.QueueToJobs(commands[index : index+1]) {
			if filter.MatchesDefinition(job.ID) {
				ids[job.ID] = true
			}
		}
	}
	return ids, nil
}

// showRunJSON prints a run's summary, failure groups, and command snapshot.
// A non-empty selection keeps only the summary results and failure groups of
// the jobs it selects; the command snapshot stays whole.
func showRunJSON(paths state.ProjectPaths, runID, selection string) int {
	result, err := loadRunShowJSON(paths, runID, selection)
	if err != nil {
		printError(err)
		return 1
	}
	return printMachineJSON(result)
}

func loadRunShowJSON(paths state.ProjectPaths, runID, selection string) (showJSON, error) {
	result := showJSON{SchemaVersion: machineSchemaVersion, BaseDir: paths.BaseDir, Project: paths.ProjectName, RunID: runID, RunDir: filepath.Join(paths.RunsDir, runID)}
	var err error
	result.Lifecycle, err = runview.RunLifecycleLabel(paths, runID)
	if err != nil {
		return result, fmt.Errorf("failed to determine run lifecycle: %w", err)
	}
	if result.State, err = machineRunStateOf(paths, runID, result.Lifecycle); err != nil {
		return result, err
	}
	if result.Lifecycle == "running" {
		result.HeartbeatWarning = runview.HeartbeatWarning(paths, runID, time.Now())
	}
	if result.Lifecycle == "interrupted" {
		if result.Interruption, err = runview.LoadInterruption(paths, runID, nil); err != nil {
			return result, err
		}
	}
	clientStatus, _ := runview.ClientStatus(paths, runID)
	if clientStatus.State == "" {
		clientStatus.State = "unknown"
	}
	result.Client = &clientStatus
	files, err := state.LoadRunSnapshot(result.RunDir)
	if err != nil {
		return result, fmt.Errorf("failed to read run: %w", err)
	}
	var selected map[string]bool
	if summary, err := files.Summary, files.SummaryErr; err == nil {
		if selection != "" {
			selected = make(map[string]bool)
			kept := make([]model.JobResult, 0, len(summary.Results))
			for _, jobResult := range summary.Results {
				keep, err := selectsShownJob(paths, runID, jobResult.ID, jobResult, true, selection, jobfilter.Filter{})
				if err != nil {
					return result, fmt.Errorf("failed to select jobs: %w", err)
				}
				if keep {
					kept = append(kept, jobResult)
					selected[jobResult.ID] = true
				}
			}
			summary.Results = kept
		}
		result.Summary = &summary
	} else if !os.IsNotExist(err) {
		return result, fmt.Errorf("failed to read summary: %w", err)
	}
	commands, err := files.Queue()
	if err != nil {
		return result, fmt.Errorf("failed to read commands: %w", err)
	}
	result.Commands = commands
	result.Concurrency, err = loadRunConcurrency(result.RunDir)
	if err != nil {
		return result, err
	}
	waits := runview.NewWaitSnapshot(result.Concurrency, result.Lifecycle == "running")
	result.Jobs, err = resolveRunJSONJobs(result.RunDir, model.QueueToJobs(commands.Commands), model.QueueOriginsByJobID(commands), files, "", waits)
	if err != nil {
		return result, fmt.Errorf("failed to read job states: %w", err)
	}
	if result.Jobs, err = filterRunJSONJobs(paths, runID, result.Jobs, selection); err != nil {
		return result, fmt.Errorf("failed to select jobs: %w", err)
	}
	nextQueue, err := nextQueueForRun(paths, runID)
	if err != nil {
		return result, fmt.Errorf("failed to load next queue: %w", err)
	}
	result.NextQueue = nextQueue
	failures, err := runFailureGroups(paths, runID, selected)
	if err != nil {
		return result, fmt.Errorf("failed to group failures: %w", err)
	}
	result.Failures = failures
	return result, nil
}

func showOpenRuns(paths state.ProjectPaths, open []project.RunInspection, filter showJobFilter, wide, jsonOutput bool) int {
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		printErrorf("failed to load next queue: %v", err)
		return 1
	}
	if jsonOutput {
		result := struct {
			SchemaVersion int         `json:"schema_version"`
			BaseDir       string      `json:"base_dir"`
			Project       string      `json:"project_name"`
			Runs          []showJSON  `json:"runs"`
			NextQueue     model.Queue `json:"next_queue"`
		}{SchemaVersion: machineSchemaVersion, BaseDir: paths.BaseDir, Project: paths.ProjectName, Runs: []showJSON{}, NextQueue: queue}
		for _, current := range open {
			run, err := loadRunShowJSON(paths, current.RunID, filter.selection)
			if err != nil {
				printErrorf("run %s: %v", current.RunID, err)
				return 1
			}
			run.NextQueue = nil
			result.Runs = append(result.Runs, run)
		}
		return printMachineJSON(result)
	}
	for _, current := range open {
		if current.State == project.Interrupted {
			printInterruptedRunNotice(current.RunID)
		}
		if code := showRun(paths, current.RunID, filter, wide); code != 0 {
			return code
		}
		fmt.Println()
	}
	fmt.Println("=== Next queue ===")
	return showQueue(paths, queue, model.CommandSelector{}, jobfilter.Filter{}, wide)
}

func nextQueueForRun(paths state.ProjectPaths, runID string) (*model.Queue, error) {
	inspection, err := project.Inspect(paths)
	if err != nil {
		return nil, err
	}
	if current, ok := inspection.Run(runID); !ok || current.State == project.Idle {
		return nil, nil
	}
	queue, err := state.LoadQueue(paths.QueueFile)
	if err != nil {
		return nil, err
	}
	if len(queue.Commands) == 0 {
		return nil, nil
	}
	return &queue, nil
}

// selectsShownJob reports whether a show view of runID keeps the job, given
// its result. jobfilter.Filter.Selects decides; this only gathers the facts.
func selectsShownJob(paths state.ProjectPaths, runID, jobID string, result model.JobResult, finished bool, selection string, filter jobfilter.Filter) (bool, error) {
	job := jobstatus.FilterJob(jsonStore(), paths.RunsDir, model.JobOrigin{RunID: runID, JobID: jobID}, jobID, result, finished, time.Now())
	return filter.Selects(selection, job)
}

func showQueueJSON(paths state.ProjectPaths, queue model.Queue) int {
	result := showJSON{SchemaVersion: machineSchemaVersion, State: "queued", BaseDir: paths.BaseDir, Project: paths.ProjectName, Commands: queue}
	return printMachineJSON(result)
}

func showQueueSelectionJSON(paths state.ProjectPaths, queue model.Queue, jobID string) int {
	selected := selectRunJSONJobs(queue, jobID)
	if len(selected) == 0 {
		printErrorf("job %q not found in queue", jobID)
		return 1
	}
	return printMachineJSON(struct {
		SchemaVersion int             `json:"schema_version"`
		Project       string          `json:"project_name"`
		State         string          `json:"state"`
		Jobs          []model.JobSpec `json:"jobs"`
	}{machineSchemaVersion, paths.ProjectName, "queued", selected})
}

func shouldFollowLogs(explicit bool, queueRunning bool, isTTY bool) bool {
	if explicit {
		return true
	}
	return queueRunning && isTTY
}

func showWithPager(usePager bool, show func(io.Writer) int) int {
	if !usePager || !isTerminal(os.Stdout) {
		return show(os.Stdout)
	}

	writer := &pagerWriter{output: os.Stdout}
	exitCode := show(writer)
	if err := writer.Close(); err != nil {
		printError(err)
		if exitCode == 0 {
			return 1
		}
	}
	return exitCode
}

type pagerWriter struct {
	output   io.Writer
	buffer   bytes.Buffer
	newlines int
	input    io.WriteCloser
	command  *exec.Cmd
}

func (writer *pagerWriter) Write(data []byte) (int, error) {
	if writer.input != nil {
		return writer.input.Write(data)
	}
	if writer.command != nil {
		return writer.output.Write(data)
	}

	for offset, value := range data {
		if value == '\n' {
			writer.newlines++
		}
		if writer.newlines > pagerLineLimit {
			writer.buffer.Write(data[:offset+1])
			if err := writer.startPager(); err != nil {
				return 0, err
			}
			if offset+1 == len(data) {
				return len(data), nil
			}
			written, err := writer.Write(data[offset+1:])
			return offset + 1 + written, err
		}
	}
	writer.buffer.Write(data)
	return len(data), nil
}

func (writer *pagerWriter) Close() error {
	if writer.input == nil && writer.command == nil && exceedsPagerLineLimit(writer.buffer.Bytes(), writer.newlines) {
		if err := writer.startPager(); err != nil {
			if _, writeErr := writer.output.Write(writer.buffer.Bytes()); writeErr != nil {
				return fmt.Errorf("%v; failed to write output directly: %w", err, writeErr)
			}
			writer.buffer.Reset()
			return nil
		}
	}
	if writer.input == nil {
		_, err := writer.output.Write(writer.buffer.Bytes())
		return err
	}
	if err := writer.input.Close(); err != nil {
		return err
	}
	if err := writer.command.Wait(); err != nil {
		return fmt.Errorf("pager %q failed: %w", writer.command.Args[0], err)
	}
	return nil
}

func exceedsPagerLineLimit(data []byte, newlines int) bool {
	return newlines > pagerLineLimit || newlines == pagerLineLimit && len(data) > 0 && data[len(data)-1] != '\n'
}

func (writer *pagerWriter) startPager() error {
	args := strings.Fields(os.Getenv("PAGER"))
	if len(args) == 0 {
		args = []string{"less", "-R"}
	}
	command := exec.Command(args[0], args[1:]...)
	command.Stdout = os.Stdout
	command.Stderr = os.Stderr
	input, err := command.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to start pager: %w", err)
	}
	if err := command.Start(); err != nil {
		return fmt.Errorf("failed to start pager %q: %w", args[0], err)
	}
	writer.input = input
	writer.command = command
	if _, err := writer.input.Write(writer.buffer.Bytes()); err != nil {
		return err
	}
	writer.buffer.Reset()
	return nil
}

func writeShowTargetHeader(writer io.Writer, paths state.ProjectPaths) {
	writeShowTargetHeaderWithMode(writer, paths, "")
}

func writeShowTargetHeaderWithMode(writer io.Writer, paths state.ProjectPaths, mode string) {
	if mode != "" {
		fmt.Fprintf(writer, "%s\n", cyan("=== SHOW MODE: "+showViewLabel(mode)+" ==="))
	}
	fmt.Fprintf(writer, "%s %s\n%s %s\n", cyan("Base directory:"), paths.BaseDir, cyan("Project:"), paths.ProjectName)
	if queue, err := state.LoadQueue(paths.QueueFile); err == nil {
		fmt.Fprintf(writer, "%s %s (%d jobs)\n", cyan("Queue:"), paths.QueueFile, len(queue.Commands))
	} else {
		fmt.Fprintf(writer, "%s %s\n", cyan("Queue:"), paths.QueueFile)
	}
	if inspection, err := project.Inspect(paths); err == nil {
		fmt.Fprintf(writer, "%s %s\n", cyan("Project state:"), projectStateName(inspection.State))
	}
	supervisors, err := projectSupervisors(paths)
	if err != nil {
		fmt.Fprintf(writer, "%s unreadable (%v)\n", cyan("Runner server:"), err)
	} else if len(supervisors) == 0 {
		fmt.Fprintf(writer, "%s stopped\n", cyan("Runner server:"))
	} else {
		for _, supervisor := range supervisors {
			if supervisor.pid > 0 {
				fmt.Fprintf(writer, "%s running (pid=%d instance=%s)\n", cyan("Runner server:"), supervisor.pid, supervisor.instanceID)
			} else {
				fmt.Fprintf(writer, "%s starting or finishing\n", cyan("Runner server:"))
			}
		}
	}
	fmt.Fprintf(writer, "%s %d\n", cyan("Runs:"), project.CountRuns(paths))
	if cwd, err := os.Getwd(); err == nil {
		if loaded, err := config.Load(cwd, paths.BaseDir, paths.ProjectName); err == nil {
			for _, source := range loaded.Sources {
				fmt.Fprintf(writer, "%s %s (%s)\n", cyan("Config:"), source.Path, source.Scope)
			}
		}
	}
}

func showViewLabel(mode string) string {
	switch mode {
	case "basedirs":
		return "BASE DIRECTORIES"
	case "projects":
		return "PROJECTS"
	case "runs":
		return "PROJECT / RUNS"
	case "queue":
		return "PROJECT / QUEUE"
	case "queue job":
		return "PROJECT / QUEUE / JOB"
	case "run":
		return "PROJECT / RUN"
	case "run job":
		return "PROJECT / RUN / JOB"
	case "project":
		return "PROJECT"
	case "lineage":
		return "PROJECT / LINEAGE"
	default:
		return strings.ToUpper(mode)
	}
}

func printInterruptedRunNotice(runID string) {
	fmt.Printf("%s\n", yellow(fmt.Sprintf("Run %s appears to have been interrupted.", runID)))
}

func showRun(paths state.ProjectPaths, runID string, filter showJobFilter, wide bool) int {
	if filter.filter.Changed || filter.filter.New {
		printError("--filter-changed and --filter-new apply to the queue view; drop --run-id or use --queue")
		return 1
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		printErrorf(runNotFoundMessage, runID)
		return 1
	}
	inspection, err := project.Inspect(paths)
	if err != nil {
		printErrorf("failed to determine run lifecycle: %v", err)
		return 1
	}
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		printErrorf("failed to read run: %v", err)
		return 1
	}
	summary, summaryErr := files.Summary, files.SummaryErr
	summaryOK := summaryErr == nil
	if summaryErr != nil && !errors.Is(summaryErr, os.ErrNotExist) {
		printErrorf("failed to read summary: %v", summaryErr)
		return 1
	}
	runQueue, runQueueErr := files.Queue()
	jobSpecs, attempts := runJobSpecs(runDir, runQueue, runQueueErr)
	scoped, err := scopedJobIDs(runScopeCommands(runQueue, runQueueErr, jobSpecs), filter.scope, filter.filter)
	if err != nil {
		printErrorf("run %s: %v", runID, err)
		return 1
	}

	phase := project.PhaseFrom(inspection, runID, summaryOK)
	if summary.RunName == "" {
		// An active run has no summary yet; its lock records the name.
		if run, ok := inspection.Run(runID); ok {
			summary.RunName = run.Info.RunName
		}
	}
	writeShowTargetHeaderWithMode(os.Stdout, paths, "run")
	fmt.Printf("%s %s\n", cyan("Run:"), model.RunLabel(runID, summary.RunName))
	if summary.RunName != "" {
		fmt.Printf("%s %s\n", cyan("Run name:"), summary.RunName)
	}
	fmt.Printf("%s %s\n", cyan("Directory:"), runDir)
	lifecycle := runview.LifecycleLabel(phase, summary)
	clientStatus, clientErr := runview.ClientStatusIn(paths, runID, phase)
	if clientErr != nil {
		clientStatus = model.RunClientStatus{State: "unknown"}
	}
	fmt.Printf("%s %s\n%s %s\n", cyan("Lifecycle:"), runLifecycleText(paths, runID, lifecycle), cyan("Client:"), colorClientStatus(runview.ClientStatusLabel(clientStatus)))
	context, contextErr := state.LoadContext(jsonStore(), runDir)
	if contextErr != nil && !errors.Is(contextErr, os.ErrNotExist) {
		fmt.Printf("%s unreadable (%v)\n", cyan("Run context:"), contextErr)
	} else if context.StartedBy != nil {
		fmt.Printf("%s %s\n", cyan("Started by:"), context.StartedBy.Label())
	}
	fmt.Printf("%s %s\n", cyan("Concurrency:"), concurrencyText(context.Concurrency))
	waits := runview.NewWaitSnapshot(context.Concurrency, lifecycle == "running")
	if context.Concurrency != nil {
		runQueue.DefaultExecutor = context.Concurrency.DefaultExecutor
	}
	if summaryOK {
		fmt.Printf("%s %s\n%s %s\n%s %s\n%s %d\n", cyan("Status:"), summary.Status, cyan("Started:"), model.FormatDisplayTimestamp(summary.StartedAt), cyan("Finished:"), model.FormatDisplayTimestamp(summary.FinishedAt), cyan("Exit code:"), summary.ExitCode)
		if runError := runview.RunError(summary); runError != "" {
			fmt.Printf("%s %s\n", red("Run error:"), runError)
		}
	}
	if warnings, err := runview.RunWarnings(runDir); err != nil {
		fmt.Printf("%s unreadable (%v)\n", yellow("Warnings:"), err)
	} else {
		writeRunWarnings(os.Stdout, warnings)
	}
	fmt.Printf("%s %s\n", cyan("Output directory:"), runDir)
	if sources, ok, err := state.LoadRunSources(runDir); err != nil {
		fmt.Printf("%s unreadable (%v)\n", cyan("Source:"), err)
	} else if ok {
		for _, source := range sources.Sources {
			fmt.Printf("%s %s\n", cyan("Source:"), model.SourceLabel(source))
		}
	}
	if notes, err := state.LoadRunNotes(runDir); err != nil {
		fmt.Printf("%s unreadable (%v)\n", cyan("Note:"), err)
	} else {
		writeRunNotes(os.Stdout, notes, jobSpecs)
	}
	if _, failed := model.CountRunResults(summary.Results); failed > 0 {
		// The job table can be long; point to the compact summary before it.
		fmt.Printf("%s rotari lineage %s%s\n", cyan("Failure summary:"), runHintLocation(paths), executor.ShellQuote(runID))
	}
	for _, result := range summary.Results {
		for _, overlap := range result.WrittenOverlaps {
			fmt.Printf("%s job %s %s\n", yellow("Written files:"), jobDisplayName(result), written.Describe(overlap))
		}
		if result.WrittenOverlapsOmitted > 0 {
			fmt.Printf("%s job %s %s\n", yellow("Written files:"), jobDisplayName(result), written.DescribeOmitted(result.WrittenOverlapsOmitted))
		}
		if len(result.MissingWritten) > 0 {
			fmt.Printf("%s job %s %s\n", yellow("Written files:"), jobDisplayName(result), written.DescribeMissing(result.MissingWritten))
		}
		if len(result.RequiredWrittenMissing) > 0 {
			fmt.Printf("%s job %s required output missing: %s\n", yellow("Written files:"), jobDisplayName(result), strings.Join(result.RequiredWrittenMissing, ", "))
		}
		if result.WrittenError != "" {
			fmt.Printf("%s job %s: %s\n", yellow("Written files:"), jobDisplayName(result), result.WrittenError)
		}
	}
	queue, queueErr := state.LoadQueue(paths.QueueFile)
	if queueErr == nil && len(queue.Commands) > 0 && runQueueErr == nil {
		if diff := compareQueueWithRun(queue, runQueue); diff.HasChanges() {
			fmt.Printf("\n%s\n", yellow("Queue differs from this run:"))
			fmt.Printf("  Added: %d\n  Removed: %d\n  Changed: %d\n", diff.Added, diff.Removed, diff.Changed)
		}
	}
	jobCounts := showJobCounts{}
	resultByID := jobstatus.RecordedResults(files)
	jobIDs := make([]string, 0, len(runQueue.Commands))
	originByID := make(map[string]*model.JobOrigin, len(runQueue.Commands))
	declaredDependencies := map[string]string{}
	if !wide {
		declaredDependencies = model.DeclaredDependencies(runQueue.Commands, ",")
	}
	if runQueueErr == nil {
		for _, job := range model.QueueToJobs(runQueue.Commands) {
			jobIDs = append(jobIDs, job.ID)
		}
		for _, command := range runQueue.Commands {
			originByID[command.ID] = command.Origin
			for taskID, origin := range command.TaskOrigins {
				originByID[taskID] = origin
			}
		}
	} else {
		entries, err := os.ReadDir(runDir)
		if err != nil {
			printErrorf("failed to read run directory: %v", err)
			return 1
		}
		for _, entry := range entries {
			if state.IsJobDirEntry(entry) {
				jobIDs = append(jobIDs, entry.Name())
			}
		}
	}
	displayed := make(map[string]bool)
	fmt.Println("\n" + cyan("Jobs:"))
	changeHints := make([]model.JobSpec, 0)
	table := runJobTable(wide)
	now := time.Now()
	// Each job's row is read concurrently; counts and the table are built in
	// job order below.
	type jobRow struct {
		counted     bool
		countStatus string
		shown       bool
		changeHint  bool
		cells       []string
		err         error
	}
	rows := make([]jobRow, len(jobIDs))
	state.ReadEach(len(jobIDs), func(index int) {
		jobID := jobIDs[index]
		latest, listed := attempts[jobID]
		if !listed {
			attemptID, jobDir, err := state.LatestAttempt(runDir, jobID)
			if err != nil {
				return
			}
			latest = latestAttempt{id: attemptID, dir: jobDir}
		}
		jobDir := latest.dir
		jobSpec := jobSpecs[jobID]
		if scoped != nil && !scoped[jobID] {
			return
		}
		latestAttemptID := latest.id
		name := state.ReadJobName(jobDir)
		if name == "" {
			name = jobSpec.Name
		}
		if name == "" {
			name = "-"
		}
		stage := jobSpec.Stage
		if stage == "" {
			stage = "-"
		}
		dependsOn, declared := declaredDependencies[jobID]
		if !declared {
			dependsOn = model.FormatDependencies(jobSpec.DependsOn, jobSpec.DependsOnFinished, ",")
		}
		if dependsOn == "" {
			dependsOn = "-"
		}
		summaryResult, hasSummary := resultByID[jobSpec.ID]
		latestAttemptLabel := jobstatus.AttemptID(latestAttemptID, summaryResult, hasSummary)
		if latestAttemptLabel == "" {
			latestAttemptLabel = "-"
		}
		resolved := jobstatus.ReadJob(jsonStore(), jobDir, summaryResult, hasSummary)
		waits.Observe(jobSpec, resolved)
		status, statusOK, blocked := resolved.ExitCode, resolved.Finished(), resolved.Blocked()
		// An attempt's command.json, which jobSpecs holds for it, records the
		// executor it ran on, which a run-level --executor can make differ
		// from the job's definition.
		executorText := executorLabel(runQueue, jobSpec)
		jobResult, _ := resolved.Result(jobSpec)
		origin := originByID[jobID]
		carried := runlineage.IsCarried(origin, latestAttemptID, blocked, hasSummary)
		row := jobRow{counted: true, countStatus: resolved.DisplayStatus(jobSpec)}
		selected, err := selectsShownJob(paths, runID, jobID, jobResult, statusOK, filter.selection, filter.filter)
		if err != nil || !selected {
			row.err = err
			rows[index] = row
			return
		}
		submittedAt, finishedAt := jobstatus.Timestamps(runDir, jobDir, origin, carried)
		hosts := "-"
		if resolvedHosts := resolved.Hosts(); len(resolvedHosts) > 0 {
			hosts = strings.Join(resolvedHosts, ",")
		}
		command := strings.Join(jobSpec.Command, " ")
		if !wide {
			command = joblist.ShortenText(command, showCommandWidth)
		}
		statusText := jobstatus.DisplayLabel(resolved.DisplayStatus(jobSpec), resolved.Accepted(), carried)
		elapsed := showJobElapsed(jobstatus.RunStart(jobstatus.StartedAt(runDir, resolved.Attempt, origin, carried), submittedAt), finishedAt, statusOK, runDir, jobDir, now)
		row.shown = true
		row.changeHint = statusOK && status != 0
		label, labelErr := jobstatus.ShownLabel(paths.RunsDir, jobDir, origin, carried)
		row.cells = []string{jobID, latestAttemptLabel, name, labelCell(label, labelErr, wide), stage, tagsCell(jobSpec.Tags), dependsOn, statusText, executorText,
			model.FormatDisplayTimestamp(submittedAt), model.FormatDisplayTimestamp(finishedAt), elapsed, hosts, command}
		rows[index] = row
	})
	reasons, err := waits.Reasons(jsonStore(), runDir, files)
	if err != nil {
		printError(err)
		return 1
	}
	if len(reasons) != 0 {
		table.columns = append(table.columns, tableColumn{header: "WAIT REASON", fold: "Wait reason"})
	}
	for _, row := range rows {
		if row.err != nil {
			printErrorf("failed to select jobs: %v", row.err)
			return 1
		}
	}
	for index, row := range rows {
		if !row.counted {
			continue
		}
		switch row.countStatus {
		case "success":
			jobCounts.success++
		case "failed":
			jobCounts.failed++
		case "blocked":
			jobCounts.blocked++
		case "cancelled":
			jobCounts.cancelled++
		case "running (recorded)":
			jobCounts.running++
		case "waiting (recorded)":
			jobCounts.waiting++
		case "pending", "pending (carried)":
			jobCounts.pending++
		case "suspended (recorded)":
			jobCounts.suspended++
		case jobstatus.StatusNotStarted:
			jobCounts.notStarted++
		default:
			jobCounts.unknown++
		}
		if !row.shown {
			continue
		}
		jobID := jobIDs[index]
		displayed[jobID] = true
		if row.changeHint {
			changeHints = append(changeHints, jobSpecs[jobID])
		}
		if len(reasons) != 0 {
			row.cells = append(row.cells, firstNonEmpty(reasons[jobID].Reason, "-"))
		}
		table.rows = append(table.rows, row.cells)
	}
	table.write(os.Stdout)
	notStarted := ""
	if jobCounts.notStarted > 0 {
		notStarted = fmt.Sprintf(", not started: %d", jobCounts.notStarted)
	}
	fmt.Printf("\n%s success: %d, failed: %d, blocked: %d, cancelled: %d, running (recorded): %d, waiting (recorded): %d, pending: %d, suspended (recorded): %d, unknown: %d%s\n", cyan("Job status:"), jobCounts.success, jobCounts.failed, jobCounts.blocked, jobCounts.cancelled, jobCounts.running, jobCounts.waiting, jobCounts.pending, jobCounts.suspended, jobCounts.unknown, notStarted)
	// Grouping needs the job definitions, which a run without a readable
	// command snapshot lacks; its table above lists job IDs only.
	if runQueueErr == nil {
		failures, err := runFailureGroups(paths, runID, displayed)
		if err != nil {
			printErrorf("failed to group failures: %v", err)
			return 1
		}
		if len(failures) > 0 {
			fmt.Println()
			writeFailureGroups(os.Stdout, failures, failureRetryHints(paths, runID))
		}
	}
	fmt.Println("\n" + cyan("To show a job:"))
	// Without --wide the table has no attempt IDs.
	if wide {
		fmt.Println("  rotari show -j ATTEMPT_ID")
	} else {
		fmt.Printf("  rotari show -r %s -j JOB_ID\n", runID)
	}
	printChangeHints(paths, runID, runQueue, changeHints)
	printFailedLogHints(runID, changeHints, resultByID)
	fmt.Printf("\n%s\n  rotari delete -r %s\n", cyan("To delete this run's saved logs:"), runID)
	return 0
}

func printFailedLogHints(runID string, failedJobs []model.JobSpec, results map[string]model.JobResult) {
	if len(failedJobs) == 0 {
		return
	}
	selector := "-j JOB_ID"
	if len(failedJobs) == 1 {
		selector = "-j " + failedJobs[0].ID
		if result, ok := results[failedJobs[0].ID]; ok && result.AttemptID != "" {
			selector = "-j " + result.AttemptID
		}
	}
	fmt.Println("\n" + cyan("Logs:"))
	fmt.Println("  " + cyan("e.g., Show logs for every failed job:"))
	fmt.Printf("    rotari show -r %s --failed-logs\n", runID)
	fmt.Println("  " + cyan("e.g., Show the log for one failed job:"))
	if strings.HasPrefix(selector, "-j att_") {
		fmt.Printf("    rotari show %s\n", selector)
	} else {
		fmt.Printf("    rotari show -r %s %s\n", runID, selector)
	}
}

func printChangeHints(paths state.ProjectPaths, runID string, queue model.Queue, jobs []model.JobSpec) {
	if len(jobs) == 0 {
		return
	}
	hasSlurm := false
	hasDependencies := false
	selector := "-j JOB_ID"
	if len(jobs) == 1 && jobs[0].Name != "" {
		selector = "--job-name " + jobs[0].Name
	}
	for _, job := range jobs {
		executor := job.Executor
		if executor == "" {
			executor = queue.DefaultExecutor
		}
		if executor == "slurm" {
			hasSlurm = true
		}
		if len(job.DependsOn) > 0 {
			hasDependencies = true
		}
	}
	fmt.Println("\n" + cyan("Change:"))
	fmt.Println("  " + cyan("e.g., Replace the command:"))
	fmt.Printf("    rotari change -r %s %s -- <new-command ...>\n", runID, selector)
	if hasSlurm {
		fmt.Println("  " + cyan("e.g., Replace the executor options:"))
		fmt.Printf("    rotari change -r %s %s --executor-option=\"<options>\"\n", runID, selector)
	}
	if hasDependencies {
		fmt.Println("  " + cyan("e.g., Replace the dependencies:"))
		fmt.Printf("    rotari change -r %s %s --depends-on <job-name>\n", runID, selector)
	}
	fmt.Println("\n" + cyan("Retry:"))
	fmt.Printf("    rotari retry %s\n", hintLocation(paths))
}

func showQueue(paths state.ProjectPaths, queue model.Queue, scope model.CommandSelector, filter jobfilter.Filter, wide bool) int {
	jobs := model.QueueToJobs(queue.Commands)
	if filter.Changed || filter.New {
		referenceRunID, err := projectrun.FingerprintReferenceRun(paths, "")
		if err == nil {
			filter, err = projectrun.ClassifyDefinitions(paths, queue, filter, referenceRunID, "")
		}
		if err != nil {
			printErrorf("current queue: %v", err)
			return 1
		}
	}
	scoped, err := scopedJobIDs(queue.Commands, scope, filter)
	if err != nil {
		printErrorf("current queue: %v", err)
		return 1
	}
	if scoped != nil {
		selected := make([]model.JobSpec, 0, len(scoped))
		for _, job := range jobs {
			if scoped[job.ID] {
				selected = append(selected, job)
			}
		}
		jobs = selected
	}
	writeShowTargetHeaderWithMode(os.Stdout, paths, "queue")
	fmt.Println("\n" + cyan("Queue:"))
	return showQueueContent(paths, queue, jobs, wide)
}

// runScopeCommands returns a run's command snapshot. A run saved without
// one is described by its per-job specs, which carry stages but no matrix.
func runScopeCommands(queue model.Queue, queueErr error, jobSpecs map[string]model.JobSpec) []model.QueuedCommand {
	if queueErr == nil {
		return queue.Commands
	}
	commands := make([]model.QueuedCommand, 0, len(jobSpecs))
	for id, spec := range jobSpecs {
		commands = append(commands, model.QueuedCommand{ID: id, Name: spec.Name, Stage: spec.Stage, Tags: spec.Tags, Command: spec.Command})
	}
	return commands
}

// showQueueContent prints jobs, taken from queue, as a table.
func showQueueContent(paths state.ProjectPaths, queue model.Queue, jobs []model.JobSpec, wide bool) int {
	originByID := model.QueueOriginsByJobID(model.Queue(queue))
	markedStatusByID := model.QueueMarkedStatusByJobID(queue)
	declaredDependencies := model.DeclaredDependencies(queue.Commands, ",")
	table := textTable{wide: wide, rowNoun: "listed jobs", width: stdoutTableWidth(), columns: []tableColumn{
		{header: "JOB ID"},
		{header: "NAME", fold: "Name", shrink: shrinkName},
		{header: "STAGE", fold: "Stage"},
		{header: "TAGS", wideOnly: true},
		{header: "DEPENDS ON", fold: "Depends on"},
		{header: "EXECUTOR", fold: "Executor", color: colorExecutorCell},
		{header: "OUTPUTS", fold: "Outputs"},
		{header: "SOURCE RUN", fold: "Source run"},
		{header: "SOURCE STATUS", fold: "Source status"},
		{header: "COMMAND", fold: "Command", shrink: shrinkCommand},
	}}
	for _, job := range jobs {
		name := job.Name
		if name == "" {
			name = "-"
		}
		stage := job.Stage
		if stage == "" {
			stage = "-"
		}
		dependsOn := declaredDependencies[job.ID]
		if wide {
			dependsOn = model.FormatDependencies(job.DependsOn, job.DependsOnFinished, ",")
		}
		if dependsOn == "" {
			dependsOn = "-"
		}
		sourceRun := "-"
		origin := originByID[job.ID]
		if origin != nil {
			sourceRun = origin.RunID + "/" + origin.JobID
		}
		sourceStatus := model.QueuedStatusText(origin, markedStatusByID[job.ID])
		command := strings.Join(job.Command, " ")
		if !wide {
			command = joblist.ShortenText(command, showCommandWidth)
		}
		table.rows = append(table.rows, []string{job.ID, name, stage, tagsCell(job.Tags), dependsOn, executorLabel(queue, job), outputDeclarationsCell(job), sourceRun, sourceStatus, command})
	}
	table.write(os.Stdout)
	fmt.Printf("\n%s\n  rotari run -b %s -p %s\n", cyan("To execute these jobs:"), executor.ShellQuote(paths.BaseDir), executor.ShellQuote(paths.ProjectName))
	return 0
}

func outputDeclarationsCell(job model.JobSpec) string {
	var declarations []string
	if len(job.ExpectWritten) > 0 {
		declarations = append(declarations, "expect:"+strings.Join(job.ExpectWritten, ","))
	}
	if len(job.RequireWritten) > 0 {
		declarations = append(declarations, "require:"+strings.Join(job.RequireWritten, ","))
	}
	if len(declarations) == 0 {
		return "-"
	}
	return strings.Join(declarations, " ")
}

func showQueueJob(paths state.ProjectPaths, queue model.Queue, jobID string) int {
	if !state.IsValidPathElement(jobID) {
		printErrorf("job %q not found in current queue", jobID)
		return 1
	}
	for _, job := range model.QueueToJobs(queue.Commands) {
		if job.ID != jobID {
			continue
		}
		writeShowTargetHeaderWithMode(os.Stdout, paths, "queue job")
		fmt.Printf("%s %s\n", cyan("Job:"), job.ID)
		if job.Name != "" {
			fmt.Printf("%s %s\n", cyan("Name:"), job.Name)
		}
		if job.Stage != "" {
			fmt.Printf("%s %s\n", cyan("Stage:"), job.Stage)
		}
		if len(job.Tags) > 0 {
			fmt.Printf("%s %s\n", cyan("Tags:"), strings.Join(model.FormatTags(job.Tags), ", "))
		}
		if job.GPUs != nil {
			fmt.Printf("%s %d\n", cyan("Assumed GPUs:"), *job.GPUs)
		}
		if job.CPUs != nil {
			fmt.Printf("%s %d\n", cyan("Assumed CPUs:"), *job.CPUs)
		}
		if job.ArrayTaskID != nil {
			fmt.Printf("%s %d (range %d-%d)\n", cyan("Array task:"), *job.ArrayTaskID, job.ArrayFirst, job.ArrayLast)
		}
		if job.ArrayConcurrency > 0 {
			fmt.Printf("%s %d tasks at once\n", cyan("Array concurrency:"), job.ArrayConcurrency)
		}
		fmt.Printf("%s %s\n", cyan("Executor:"), queueExecutorText(queue, job))
		if dependencies := model.FormatDependencies(model.NameDependencyIDs(job.DependsOn, queue.Commands), model.NameDependencyIDs(job.DependsOnFinished, queue.Commands), ", "); dependencies != "" {
			fmt.Printf("%s %s\n", cyan("Depends on:"), dependencies)
		}
		if job.WorkingDirectory != "" {
			fmt.Printf("%s %s\n", cyan("Working directory:"), job.WorkingDirectory)
		}
		if len(job.RequireReadable) > 0 {
			fmt.Printf("%s %s\n", cyan("Require readable:"), strings.Join(job.RequireReadable, ", "))
		}
		if job.RequireGPUs != nil {
			fmt.Printf("%s %d\n", cyan("Require GPUs:"), *job.RequireGPUs)
		}
		if len(job.RequireFree) > 0 {
			fmt.Printf("%s %s\n", cyan("Require free:"), strings.Join(job.RequireFree, ", "))
		}
		if job.Timeout != "" {
			fmt.Printf("%s %s\n", cyan("Timeout:"), job.Timeout)
		}
		if job.PendingLimit != "" {
			fmt.Printf("%s %s\n", cyan("Pending limit:"), job.PendingLimit)
		}
		if retry := model.FormatRetryPolicy(job); retry != "" {
			fmt.Printf("%s %s\n", cyan("Retry:"), retry)
		}
		fmt.Printf("%s %s\n", cyan("Command:"), strings.Join(job.Command, " "))
		return 0
	}
	printErrorf("job %q not found in current queue", jobID)
	return 1
}

func queueExecutorText(queue model.Queue, job model.JobSpec) string {
	return colorExecutorCell(0, executorLabel(queue, job))
}

// executorLabel names the executor a job runs on, with its options.
func executorLabel(queue model.Queue, job model.JobSpec) string {
	executor := job.Executor
	options := job.ExecutorOptions
	if executor == "" {
		executor = queue.DefaultExecutor
	}
	if executor == "" {
		executor = "local"
	}
	if executor == "slurm" && len(options) == 0 {
		options = queue.DefaultExecutorOptions
	}
	if len(options) > 0 {
		return executor + " (" + strings.Join(options, " ") + ")"
	}
	return executor
}

// colorExecutorCell colors the executor name of an executorLabel.
func colorExecutorCell(_ int, label string) string {
	name, options, hasOptions := strings.Cut(label, " ")
	if hasOptions {
		return colorExecutor(name) + " " + options
	}
	return colorExecutor(name)
}

type queueRunDiff struct {
	Added   int
	Removed int
	Changed int
}

func (diff queueRunDiff) HasChanges() bool {
	return diff.Added != 0 || diff.Removed != 0 || diff.Changed != 0
}

func compareQueueWithRun(current, runQueue model.Queue) queueRunDiff {
	currentJobs := model.QueueToJobs(current.Commands)
	runJobs := model.QueueToJobs(runQueue.Commands)
	currentByID := make(map[string]model.JobSpec, len(currentJobs))
	for _, job := range currentJobs {
		currentByID[job.ID] = job
	}
	runByID := make(map[string]model.JobSpec, len(runJobs))
	for _, job := range runJobs {
		runByID[job.ID] = job
	}
	var diff queueRunDiff
	for id, currentJob := range currentByID {
		runJob, ok := runByID[id]
		if !ok {
			diff.Added++
		} else if !sameJobSpec(currentJob, runJob) {
			diff.Changed++
		}
	}
	for id := range runByID {
		if _, ok := currentByID[id]; !ok {
			diff.Removed++
		}
	}
	return diff
}

func sameJobSpec(left, right model.JobSpec) bool {
	if left.ID != right.ID || left.Name != right.Name || left.WorkingDirectory != right.WorkingDirectory || left.Executor != right.Executor || left.ArrayGroup != right.ArrayGroup || left.ArrayFirst != right.ArrayFirst || left.ArrayLast != right.ArrayLast {
		return false
	}
	if (left.ArrayTaskID == nil) != (right.ArrayTaskID == nil) || (left.ArrayTaskID != nil && *left.ArrayTaskID != *right.ArrayTaskID) {
		return false
	}
	return len(runlineage.SpecChanges(left, right)) == 0
}

func projectStateName(state project.RunState) string {
	switch state {
	case project.Running:
		return "running"
	case project.Interrupted:
		return "interrupted"
	default:
		return "idle"
	}
}

func colorExecutor(executor string) string {
	switch executor {
	case "local":
		return green(executor)
	case "slurm":
		return cyan(executor)
	default:
		return yellow(executor)
	}
}

func loadRunJobSpecs(runDir string) map[string]model.JobSpec {
	queue, err := state.LoadQueue(filepath.Join(runDir, "commands.json"))
	specs, _ := runJobSpecs(runDir, queue, err)
	return specs
}

// latestAttempt is a job's latest attempt ID and the directory holding its
// state, as state.LatestAttempt returns them.
type latestAttempt struct{ id, dir string }

// runJobSpec is runJobSpecs for one job, whose latest attempt's state is in
// latestDir: only that job's command.json is read. ok reports whether the
// run has the job.
func runJobSpec(queue model.Queue, queueErr error, jobID, latestDir string) (spec model.JobSpec, ok bool) {
	if queueErr == nil {
		for _, job := range model.QueueToJobs(queue.Commands) {
			if job.ID == jobID {
				spec, ok = job, true
				break
			}
		}
	}
	if data, err := os.ReadFile(filepath.Join(latestDir, commandJSONName)); err == nil {
		var job model.JobSpec
		if json.Unmarshal(data, &job) == nil {
			return job, true
		}
	}
	return spec, ok
}

// runJobSpecs is loadRunJobSpecs from the run's command snapshot as already
// read. It also returns the latest attempt of each job directory it listed.
func runJobSpecs(runDir string, queue model.Queue, queueErr error) (map[string]model.JobSpec, map[string]latestAttempt) {
	specs := make(map[string]model.JobSpec)
	attempts := make(map[string]latestAttempt)
	if queueErr == nil {
		for _, job := range model.QueueToJobs(queue.Commands) {
			specs[job.ID] = job
		}
	}
	entries, err := os.ReadDir(runDir)
	if err != nil {
		return specs, attempts
	}
	type jobFiles struct {
		listed  bool
		latest  latestAttempt
		spec    model.JobSpec
		hasSpec bool
	}
	read := make([]jobFiles, len(entries))
	state.ReadEach(len(entries), func(index int) {
		entry := entries[index]
		if !state.IsJobDirEntry(entry) {
			return
		}
		attemptID, jobDir, err := state.LatestAttempt(runDir, entry.Name())
		if err != nil {
			return
		}
		read[index] = jobFiles{listed: true, latest: latestAttempt{id: attemptID, dir: jobDir}}
		data, err := os.ReadFile(filepath.Join(jobDir, commandJSONName))
		if err != nil {
			return
		}
		var job model.JobSpec
		if json.Unmarshal(data, &job) == nil {
			read[index].spec, read[index].hasSpec = job, true
		}
	})
	for index, files := range read {
		if !files.listed {
			continue
		}
		name := entries[index].Name()
		attempts[name] = files.latest
		if files.hasSpec {
			specs[name] = files.spec
		}
	}
	return specs, attempts
}

func showJob(writer io.Writer, paths state.ProjectPaths, runID, jobID string) int {
	return showJobAttempt(writer, paths, runID, jobID, "", 0, false)
}

func showJobAttempt(writer io.Writer, paths state.ProjectPaths, runID, jobID, attemptID string, tail int, noLogs bool, selectedStreams ...string) int {
	phase, phaseErr := project.RunPhaseOf(paths, runID)
	return showJobAttemptInPhase(writer, paths, phase, phaseErr, runID, jobID, attemptID, tail, noLogs, selectedStreams...)
}

func showJobAttemptInPhase(writer io.Writer, paths state.ProjectPaths, phase project.RunPhase, phaseErr error, runID, jobID, attemptID string, tail int, noLogs bool, selectedStreams ...string) int {
	if !state.IsValidPathElement(runID) {
		printErrorf(runNotFoundMessage, runID)
		return 1
	}
	if !state.IsValidPathElement(jobID) {
		printErrorf(jobNotFoundMessage, jobID, runID)
		return 1
	}
	runDir := filepath.Join(paths.RunsDir, runID)
	latestAttemptID, latestDir, err := state.LatestAttempt(runDir, jobID)
	jobDir := latestDir
	if attemptID != "" {
		jobDir, err = state.SpecificAttemptJobDir(runDir, jobID, attemptID)
	}
	if err != nil {
		printErrorf(jobNotFoundMessage, jobID, runID)
		return 1
	}
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		printErrorf("failed to read run: %v", err)
		return 1
	}
	runQueue, runQueueErr := files.Queue()
	jobSpec, inRun := runJobSpec(runQueue, runQueueErr, jobID, latestDir)
	// A job of the run that never started, such as one blocked by a failed
	// dependency, has no attempt directory; its summary result decides it.
	neverRan := false
	if info, err := os.Stat(jobDir); err != nil || !info.IsDir() {
		if origin := runQueue.OriginOf(jobID); runQueueErr == nil && origin != nil {
			if runResultAccepted(runDir, jobID) {
				// The destination result is an accepted success; the source
				// details below keep the original attempt and exit code.
				fmt.Fprintf(writer, "%s %s\n", cyan("Status:"), green("success (accepted)"))
				fmt.Fprintf(writer, "%s manually accepted from run %s attempt %s (no re-execution)\n\n", cyan("Note:"), origin.RunID, origin.AttemptID)
				return showJobAttempt(writer, paths, origin.RunID, origin.JobID, origin.AttemptID, tail, noLogs, selectedStreams...)
			}
			fmt.Fprintf(writer, "%s carried forward from run %s (no re-execution)\n\n", cyan("Note:"), origin.RunID)
			return showJobAttempt(writer, paths, origin.RunID, origin.JobID, "", tail, noLogs, selectedStreams...)
		}
		if !inRun || attemptID != "" {
			printErrorf(jobNotFoundMessage, jobID, runID)
			return 1
		}
		neverRan = true
	}
	writeShowTargetHeaderWithMode(writer, paths, "run job")
	fmt.Fprintf(writer, "%s %s\n%s %s\n", cyan("Run:"), runID, cyan("Job:"), jobID)
	lifecycle := "unknown"
	if phaseErr == nil && (phase != project.RunPhaseFinished || files.SummaryErr == nil) {
		lifecycle = runview.LifecycleLabel(phase, files.Summary)
	}
	clientStatus, clientErr := runview.ClientStatusIn(paths, runID, phase)
	if phaseErr != nil || clientErr != nil {
		clientStatus = model.RunClientStatus{State: "unknown"}
	}
	fmt.Fprintf(writer, "%s %s\n%s %s\n", cyan("Lifecycle:"), runLifecycleText(paths, runID, lifecycle), cyan("Client:"), colorClientStatus(runview.ClientStatusLabel(clientStatus)))
	selectedAttemptID := attemptID
	if selectedAttemptID == "" {
		selectedAttemptID = latestAttemptID
	}
	latest := selectedAttemptID == latestAttemptID
	if selectedAttemptID != "" {
		fmt.Fprintf(writer, "%s %s\n", cyan("Attempt ID:"), selectedAttemptID)
	}
	summaryResult, hasSummary := jobstatus.RecordedResults(files)[jobSpec.ID]
	resolved := jobstatus.ResolveAttempt(jobstatus.ReadAttempt(jsonStore(), jobDir), latest, summaryResult, hasSummary)
	limits, err := loadRunConcurrency(runDir)
	if err != nil {
		printError(err)
		return 1
	}
	fmt.Fprintf(writer, "%s %s\n", cyan("Concurrency:"), concurrencyText(limits))
	if limits != nil && jobSpec.Executor == "" {
		jobSpec.Executor = limits.DefaultExecutor
	}
	if latest && !resolved.Finished() && lifecycle == "running" {
		waits := runview.NewWaitSnapshot(limits, true)
		waits.Observe(jobSpec, resolved)
		reasons, err := waits.Reasons(jsonStore(), runDir, files)
		if err != nil {
			printError(err)
			return 1
		}
		if wait := reasons[jobID]; wait.Reason != "" {
			fmt.Fprintf(writer, "%s %s\n", cyan("Wait reason:"), waitReasonText(wait))
		}
	}
	outcome := resolved.Outcome(jobSpec)
	if attempts := jobstatus.ListAttempts(jsonStore(), runDir, jobSpec); len(attempts) > 0 {
		// A failure recorded only in the run's summary, such as a submission
		// that failed, leaves the attempt's own record without an outcome.
		if last := len(attempts) - 1; latest && outcome.RecordedOnlyByRun() != "" && !attempts[last].Outcome.Finished() && attempts[last].ID == latestAttemptID {
			attempts[last].Status = resolved.DisplayStatus(jobSpec)
		}
		fmt.Fprintln(writer, cyan("Attempts:"))
		writeAttemptTable(writer, attempts, latestAttemptID, selectedAttemptID, attemptID != "")
	}
	name := state.ReadJobName(jobDir)
	if name == "" {
		name = jobSpec.Name
	}
	if name != "" {
		fmt.Fprintf(writer, "%s %s\n", cyan("Name:"), name)
	}
	if stage := jobSpec.Stage; stage != "" {
		fmt.Fprintf(writer, "%s %s\n", cyan("Stage:"), stage)
	}
	if len(jobSpec.Tags) > 0 {
		fmt.Fprintf(writer, "%s %s\n", cyan("Tags:"), strings.Join(model.FormatTags(jobSpec.Tags), ", "))
	}
	executor, options := jobSpec.Executor, jobSpec.ExecutorOptions
	if executor == "" {
		executor = "local"
	}
	fmt.Fprintf(writer, "%s %s\n", cyan("Executor:"), executor)
	if len(options) > 0 {
		fmt.Fprintf(writer, "%s %s\n", cyan("Executor options:"), strings.Join(options, " "))
	}
	if added, err := jsonStore().LoadResubmitOptions(runDir); err != nil {
		fmt.Fprintf(writer, "%s unreadable (%v)\n", cyan("Resubmit options:"), err)
	} else if len(added[jobSpec.ID]) > 0 {
		fmt.Fprintf(writer, "%s %s\n", cyan("Resubmit options:"), strings.Join(added[jobSpec.ID], " "))
	}
	if dependencies := model.FormatDependencies(model.NameDependencyIDs(jobSpec.DependsOn, runQueue.Commands), model.NameDependencyIDs(jobSpec.DependsOnFinished, runQueue.Commands), ", "); dependencies != "" {
		fmt.Fprintf(writer, "%s %s\n", cyan("Depends on:"), dependencies)
	}
	if len(jobSpec.RequireReadable) > 0 {
		fmt.Fprintf(writer, "%s %s\n", cyan("Require readable:"), strings.Join(jobSpec.RequireReadable, ", "))
	}
	if jobSpec.RequireGPUs != nil {
		fmt.Fprintf(writer, "%s %d\n", cyan("Require GPUs:"), *jobSpec.RequireGPUs)
	}
	if len(jobSpec.RequireFree) > 0 {
		fmt.Fprintf(writer, "%s %s\n", cyan("Require free:"), strings.Join(jobSpec.RequireFree, ", "))
	}
	if timeout := jobSpec.Timeout; timeout != "" {
		fmt.Fprintf(writer, "%s %s\n", cyan("Timeout:"), timeout)
	}
	if limit := jobSpec.PendingLimit; limit != "" {
		fmt.Fprintf(writer, "%s %s\n", cyan("Pending limit:"), limit)
	}
	if jobSpec.ArrayConcurrency > 0 {
		fmt.Fprintf(writer, "%s %d tasks at once\n", cyan("Array concurrency:"), jobSpec.ArrayConcurrency)
	}
	if retry := model.FormatRetryPolicy(jobSpec); retry != "" {
		fmt.Fprintf(writer, "%s %s\n", cyan("Retry:"), retry)
	}
	submittedAt, finishedAt := state.ResolveAttemptTimestamp(latestDir, "submitted_at"), state.ResolveAttemptTimestamp(latestDir, "finished_at")
	if !latest {
		submittedAt, finishedAt = state.ReadAttemptTimestamp(jobDir, "submitted_at"), state.ReadAttemptTimestamp(jobDir, "finished_at")
	}
	if neverRan {
		submittedAt, finishedAt = "-", "-"
	}
	fmt.Fprintf(writer, "%s %s\n", cyan("Submitted:"), model.FormatDisplayTimestamp(submittedAt))
	fmt.Fprintf(writer, "%s %s\n", cyan("Finished:"), model.FormatDisplayTimestamp(finishedAt))
	fmt.Fprintf(writer, "%s %s\n", cyan("Execution state:"), colorJobStatus(resolved.DisplayStatus(jobSpec)))
	if resolved.NotStarted != "" {
		fmt.Fprintf(writer, "%s %s\n", cyan("Not started:"), jobstatus.SanitizeText(resolved.NotStarted, 4096))
	}
	if !neverRan {
		startedAt := jobstatus.StartedAt("", resolved.Attempt, nil, false)
		elapsedLabel := "Elapsed:"
		if slurm := resolved.Attempt.Slurm; startedAt == "" && slurm != nil && slurm.ElapsedSeconds != nil {
			elapsedLabel = "Elapsed since submission:"
		}
		fmt.Fprintf(writer, "%s %s\n", cyan(elapsedLabel), showJobElapsed(jobstatus.RunStart(startedAt, submittedAt), finishedAt, resolved.Finished(), runDir, jobDir, time.Now()))
	}
	// An older attempt has no summary result; its own status file names its
	// hosts.
	if resolved.HasSummary || resolved.Attempt.HasWrapper {
		hosts := strings.Join(resolved.Hosts(), ",")
		if hosts == "" {
			hosts = "-"
		}
		fmt.Fprintf(writer, "%s %s\n", cyan("Hosts:"), hosts)
	}
	// A failed attempt shows how busy its node was, for the reader to weigh.
	if result, ok := resolved.Result(jobSpec); ok && !neverRan && result.ExitCode != 0 && resolved.Attempt.HasWrapper {
		wrapper := resolved.Attempt.Wrapper
		for _, moment := range []struct {
			label string
			node  *model.NodeLoad
		}{{"Node at start:", wrapper.NodeAtStart}, {"Node at failure:", wrapper.NodeAtFinish}} {
			if moment.node != nil && moment.node.String() != "" {
				fmt.Fprintf(writer, "%s %s\n", cyan(moment.label), moment.node)
			}
		}
	}
	// The attempt's own record names its GPU count; before the wrapper
	// records one, a job given --assume-gpus has that fallback count.
	if gpus, source := attemptGPUs(resolved.Attempt, jobSpec); gpus != nil {
		fmt.Fprintf(writer, "%s %s\n", cyan("GPUs:"), gpusCell(gpus, source))
	}
	if cpus, source := attemptCPUs(resolved.Attempt, jobSpec); cpus != nil {
		fmt.Fprintf(writer, "%s %s\n", cyan("CPUs:"), gpusCell(cpus, source))
	}
	if !neverRan {
		writeAttemptProbes(writer, jobDir)
	}
	if status, ok := jobAttemptStatusText(outcome); ok {
		fmt.Fprintf(writer, "%s %s\n", cyan("Status:"), status)
	}
	if !neverRan {
		if label, err := jobstatus.ReadLabel(jobDir); err != nil {
			fmt.Fprintf(writer, "%s unreadable (%v)\n", cyan("Label:"), err)
		} else if label != "" {
			fmt.Fprintf(writer, "%s %s\n", cyan("Label:"), label)
		}
	}
	if resolved.HasSummary && resolved.Summary.RetrySkipped != "" {
		fmt.Fprintf(writer, "%s %s\n", cyan("Retry skipped:"), resolved.Summary.RetrySkipped)
	}
	// The resolved result, not only the run's summary, names the declared
	// outputs an attempt left out, so a run still in progress shows them.
	if outputs, ok := resolved.Result(jobSpec); ok {
		for _, overlap := range outputs.WrittenOverlaps {
			fmt.Fprintf(writer, "%s %s\n", yellow("Written files:"), written.Describe(overlap))
		}
		if outputs.WrittenOverlapsOmitted > 0 {
			fmt.Fprintf(writer, "%s %s\n", yellow("Written files:"), written.DescribeOmitted(outputs.WrittenOverlapsOmitted))
		}
		if len(outputs.MissingWritten) > 0 {
			fmt.Fprintf(writer, "%s %s\n", yellow("Written files:"), written.DescribeMissing(outputs.MissingWritten))
		}
		if len(outputs.RequiredWrittenMissing) > 0 {
			fmt.Fprintf(writer, "%s required output missing: %s\n", yellow("Written files:"), strings.Join(outputs.RequiredWrittenMissing, ", "))
		}
		if outputs.WrittenError != "" {
			fmt.Fprintf(writer, "%s %s\n", yellow("Written files:"), outputs.WrittenError)
		}
	}
	command := readJSONCommand(filepath.Join(jobDir, commandJSONName))
	if neverRan {
		command = strings.Join(jobSpec.Command, " ")
	}
	result := resolved.DetailResult(jsonStore(), jobDir, jobSpec, latest)
	nodeHint := ""
	if result != nil {
		writeJobDiagnoses(writer, *result)
	}
	if latest && result != nil && !result.Accepted && result.Slurm.LoglessFailure() != "" {
		nodeHint, err = startupNodeHint(paths, runID, *result, files.RecordedSummary())
		if err != nil {
			fmt.Fprintf(writer, "Cannot check other startup failures: %v\n", err)
		}
		if noLogs {
			printSlurmAllocation(writer, jobDir, result.Slurm.LoglessFailure(), nodeHint)
		}
	}
	fmt.Fprintf(writer, "%s %s\n", cyan("Command:"), command)
	if !neverRan {
		if source, ok, err := state.AttemptSource(runDir, jobDir); err != nil {
			fmt.Fprintf(writer, "%s unreadable (%v)\n", yellow("Source:"), err)
		} else if ok && source.Differs {
			fmt.Fprintf(writer, "%s %s\n", yellow("Source:"), source.Label())
		} else if ok {
			fmt.Fprintf(writer, "%s %s\n", cyan("Source:"), source.Label())
		}
	}
	if notes, err := state.LoadRunNotes(runDir); err != nil {
		fmt.Fprintf(writer, "%s unreadable (%v)\n", cyan("Note:"), err)
	} else {
		for _, note := range model.RunNotesFor(notes, jobID) {
			label := note.FullText()
			if note.AttemptID != selectedAttemptID {
				label += " (attempt " + note.AttemptID + ")"
			}
			fmt.Fprintf(writer, "%s %s %s\n", cyan("Note:"), model.FormatDisplayTimestamp(note.CreatedAt), strings.ReplaceAll(label, "\n", "\n  "))
		}
	}
	if neverRan {
		if !noLogs {
			fmt.Fprintf(writer, "%s -\n", cyan("Logs:"))
		}
		return 0
	}
	listing := jobstatus.ListArtifacts(jsonStore(), paths.RunsDir, model.JobOrigin{RunID: runID, JobID: jobID, AttemptID: selectedAttemptID})
	writeArtifactListing(writer, listing, shownArtifacts, "rotari show -j "+selectedAttemptID+" --artifacts")
	if !noLogs {
		why := ""
		if latest {
			why = outcome.RecordedOnlyByRun()
		}
		if !printJobStreams(writer, jobDir, selectedStreamNames(selectedStreams...), tail, why) {
			if result != nil && !result.Accepted && (result.ExitCode != 0 || result.OutcomeUnknown) {
				printSlurmLogHint(writer, jobDir, result.Slurm, nodeHint)
			}
		}
	}
	return 0
}

func selectedStreamNames(selected ...string) []string {
	stream := "both"
	if len(selected) > 0 && selected[0] != "" {
		stream = selected[0]
	}
	if stream == "both" {
		return []string{state.StdoutFileName, state.StderrFileName}
	}
	return []string{stream}
}

// printJobStreams prints a job's merged output, or each selected stream, and
// with a positive tail only the last tail lines of each. A missing log says
// why when the job's recorded failure explains it. It reports whether any
// selected log had content.
func printJobStreams(writer io.Writer, jobDir string, streams []string, tail int, why string) bool {
	if data, err := os.ReadFile(filepath.Join(jobDir, "output")); err == nil {
		fmt.Fprintf(writer, "%s %s\n", cyan("OUTPUT:"), filepath.Join(jobDir, "output"))
		data = lastLines(data, tail)
		fmt.Fprint(writer, string(data))
		if !strings.HasSuffix(string(data), "\n") {
			fmt.Fprintln(writer)
		}
		return len(data) > 0
	}
	hasContent := false
	for _, stream := range streams {
		path := filepath.Join(jobDir, stream)
		fmt.Fprintf(writer, "%s %s\n", cyan(strings.ToUpper(stream)+":"), path)
		data, err := os.ReadFile(path)
		if err != nil || len(data) == 0 {
			if why != "" {
				fmt.Fprintf(writer, "(No %s log: %s)\n", stream, why)
			} else {
				fmt.Fprintf(writer, "(No %s log)\n", stream)
			}
		} else {
			hasContent = true
			data = lastLines(data, tail)
			fmt.Fprint(writer, string(data))
			if !strings.HasSuffix(string(data), "\n") {
				fmt.Fprintln(writer)
			}
		}
	}
	return hasContent
}

func startupNodeHint(paths state.ProjectPaths, runID string, result model.JobResult, summary *model.RunSummary) (string, error) {
	count := 0
	if summary == nil {
		run, err := runview.LoadRun(paths, runID, jsonStore())
		if err != nil {
			return "", err
		}
		node := result.Slurm.SingleNode()
		affected, ownOptions := false, false
		for _, job := range run.Jobs {
			if node != "" && job.Final && !job.Carried && job.Result.StartupFailureNode() == node {
				count++
				affected = affected || job.Spec.ID == result.ID
				ownOptions = ownOptions || len(job.Spec.ExecutorOptions) > 0
			}
		}
		if !affected {
			return "", nil
		}
		return runlineage.StartupNodeHint(node, count, ownOptions), nil
	}
	node := result.StartupFailureNode()
	if node == "" {
		return "", nil
	}
	specs := loadRunJobSpecs(filepath.Join(paths.RunsDir, runID))
	ownOptions := false
	for _, other := range summary.Results {
		if other.StartupFailureNode() != node {
			continue
		}
		// A carried result's attempt belongs to another run.
		if _, err := state.DecodeAttemptIDForRun(other.AttemptID, summary.RunID); err == nil {
			count++
			ownOptions = ownOptions || len(specs[other.ID].ExecutorOptions) > 0
		}
	}
	return runlineage.StartupNodeHint(node, count, ownOptions), nil
}

func printSlurmLogHint(writer io.Writer, jobDir string, evidence *model.SlurmEvidence, nodeHint string) {
	if evidence == nil {
		return
	}
	id := evidence.JobID
	if !executor.ValidSlurmJobID(id) {
		fmt.Fprintf(writer, "Invalid recorded Slurm job ID: %q\n", id)
		return
	}
	if summary := evidence.LoglessFailure(); summary != "" {
		printSlurmAllocation(writer, jobDir, summary, nodeHint)
	}
	fmt.Fprintf(writer, "Slurm job %s", id)
	for _, query := range []struct {
		name string
		last *model.SchedulerObservation
	}{{"squeue", evidence.Squeue}, {"sacct", evidence.Sacct}} {
		if query.last != nil {
			fmt.Fprintf(writer, " %s=%s", query.name, jobstatus.SanitizeLabel([]byte(query.last.State)))
			if query.last.Error != "" {
				fmt.Fprintf(writer, " (%q)", query.last.Error)
			}
		}
	}
	fmt.Fprintln(writer)
	if strings.Contains(id, "_") {
		fmt.Fprintln(writer, "For native arrays sbatch output goes to /dev/null by default; the wrapper writes the task logs.")
	} else {
		fmt.Fprintf(writer, "By default sbatch writes to this attempt's output (merged) or stdout and stderr (separate), not slurm-%s.out.\n", id)
	}
	fmt.Fprintf(writer, "Check accounting and, if still available, the StdOut and StdErr paths:\n  sacct -j %s --format=JobID,State,ExitCode,NodeList,Elapsed,MaxRSS\n  scontrol show job %s\n", id, id)
}

func printSlurmAllocation(writer io.Writer, jobDir, summary, nodeHint string) {
	// An empty selected stream does not mean the other stream is empty.
	for _, name := range []string{"output", state.StdoutFileName, state.StderrFileName} {
		info, err := os.Stat(filepath.Join(jobDir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			fmt.Fprintf(writer, "Cannot check job logs: %v\n", err)
			return
		}
		if !info.Mode().IsRegular() || info.Size() != 0 {
			return
		}
	}
	fmt.Fprintf(writer, "Slurm: %s\n", summary)
	if nodeHint != "" {
		fmt.Fprintln(writer, nodeHint)
	}
}

// jobAttemptStatusText colors a resolved job's outcome text for `show` of one
// job, or reports false when nothing records an outcome yet.
func jobAttemptStatusText(outcome jobstatus.Outcome) (string, bool) {
	text := outcome.Text()
	if text == "" {
		return "", false
	}
	switch outcome.Tone() {
	case jobstatus.ToneSuccess:
		return green(text), true
	case jobstatus.ToneFailure:
		return red(text), true
	default:
		return yellow(text), true
	}
}

// runLifecycleText is a run's colored lifecycle, followed for a running run
// by runview.HeartbeatWarning when its remote coordinator's heartbeat looks
// stopped.
func runLifecycleText(paths state.ProjectPaths, runID, lifecycle string) string {
	text := colorRunLifecycle(lifecycle)
	if lifecycle == "interrupted" {
		details, err := runview.LoadInterruption(paths, runID, nil)
		if err != nil {
			return text + "\nCoordinator: interruption evidence unavailable: " + err.Error()
		}
		return text + "\nCoordinator: " + details.Message + "\nRecover: " + details.Recovery
	}
	if lifecycle != "running" {
		return text
	}
	if warning := runview.HeartbeatWarning(paths, runID, time.Now()); warning != "" {
		text += " " + yellow("("+warning+")")
	}
	return text
}

func colorRunLifecycle(status string) string {
	switch status {
	case "finished":
		return green(status)
	case "failed":
		return red(status)
	default:
		return yellow(status)
	}
}

func colorClientStatus(status string) string {
	if strings.HasPrefix(status, "unknown") {
		return yellow(status)
	}
	return status
}

func colorJobStatus(status string) string {
	switch {
	case strings.HasPrefix(status, "success"):
		return green(status)
	case strings.HasPrefix(status, "failed"), status == "cancelled", strings.HasPrefix(status, "blocked"):
		return red(status)
	default:
		return yellow(status)
	}
}

func writeJobDiagnoses(writer io.Writer, result model.JobResult) {
	switch {
	case result.DiagnosisStatus == model.DiagnosisNoMatch:
		fmt.Fprintf(writer, "%s no known rule matched\n  Next: %s\n", cyan("Diagnosis:"), diagnose.NoMatchNext)
	case result.DiagnosisStatus == model.DiagnosisUnavailable:
		fmt.Fprintf(writer, "%s unavailable: %s\n  Next: %s\n", cyan("Diagnosis:"), result.DiagnosisNote, diagnose.UnavailableNext)
	case len(result.Diagnoses) > 0:
		fmt.Fprintf(writer, "%s\n", cyan("Diagnosis:"))
		for _, diagnosis := range result.Diagnoses {
			fmt.Fprintf(writer, "  %s\n    Evidence: %s\n    Next: %s\n", diagnosis.Name, diagnosis.Evidence, diagnosis.Suggestion)
		}
	default:
		return
	}
	if diagnose.Outdated(result) {
		fmt.Fprintf(writer, "  Note: %s\n", diagnose.OutdatedNote)
	}
}

func readJSONCommand(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var job model.JobSpec
	if json.Unmarshal(data, &job) != nil {
		return ""
	}
	return strings.Join(job.Command, " ")
}

func showRunLogs(writer io.Writer, paths state.ProjectPaths, runID string, failedOnly bool, tail int, selectedStreams ...string) int {
	runDir := filepath.Join(paths.RunsDir, runID)
	entries, err := os.ReadDir(runDir)
	if err != nil {
		printErrorf("failed to read run directory: %v", err)
		return 1
	}
	jobSpecs := loadRunJobSpecs(runDir)
	writeShowTargetHeaderWithMode(writer, paths, "run")
	fmt.Fprintf(writer, "%s %s\n\n", cyan("Run:"), runID)

	executed := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if state.IsJobDirEntry(entry) {
			executed[entry.Name()] = true
		}
	}
	// Jobs follow their definition order, as in the run table, so the tasks
	// of an array and the members of a matrix stay together.
	queue, queueErr := state.LoadQueue(filepath.Join(runDir, "commands.json"))
	if queueErr != nil || len(queue.Commands) == 0 {
		// Without the run's definitions, list the directories it executed.
		for _, entry := range entries {
			if state.IsJobDirEntry(entry) {
				printExecutedJobLogs(writer, runDir, entry.Name(), jobSpecs[entry.Name()], failedOnly, tail, selectedStreams...)
			}
		}
		return 0
	}
	for _, command := range queue.Commands {
		ids := []string{command.ID}
		origins := map[string]*model.JobOrigin{command.ID: command.Origin}
		if command.Array != nil {
			ids = ids[:0]
			for _, task := range model.ArrayTaskIDs(command.Array) {
				taskID := fmt.Sprintf("%s-%d", command.ID, task)
				ids = append(ids, taskID)
				origins[taskID] = command.TaskOrigins[taskID]
			}
		}
		for _, id := range ids {
			if executed[id] {
				printExecutedJobLogs(writer, runDir, id, jobSpecs[id], failedOnly, tail, selectedStreams...)
				continue
			}
			printCarriedForwardOutput(writer, paths, id, command.Name, command.Command, command.WorkingDirectory, origins[id], executed, failedOnly, tail, selectedStreams...)
		}
	}
	return 0
}

// printExecutedJobLogs prints the header and logs of a job the run executed.
func printExecutedJobLogs(writer io.Writer, runDir, jobID string, spec model.JobSpec, failedOnly bool, tail int, selectedStreams ...string) {
	jobDir, err := state.LatestAttemptJobDir(runDir, jobID)
	if err != nil {
		return
	}
	attempt := jobstatus.ReadAttempt(jsonStore(), jobDir)
	outcome := jobstatus.ResolveJob(attempt, model.JobResult{}, false).Outcome(spec)
	status, statusOK := outcome.ExitCode, outcome.Finished
	if failedOnly && (!statusOK || status == 0) {
		return
	}
	name := state.ReadJobName(jobDir)
	if name == "" {
		name = spec.Name
	}
	command := readJSONCommand(filepath.Join(jobDir, commandJSONName))

	header := fmt.Sprintf("=== Job: %s", jobID)
	if name != "" {
		header += fmt.Sprintf(" (Name: %s)", name)
	}
	headerColor := cyan
	if statusOK {
		if status == 0 {
			header += fmt.Sprintf(" [Status: %d (success)]", status)
			headerColor = green
		} else {
			header += fmt.Sprintf(" [Status: %d (failed)]", status)
			headerColor = red
		}
	} else {
		header += " [Status: running]"
	}
	header += " ==="
	fmt.Fprintln(writer, headerColor(header))
	if spec.WorkingDirectory != "" {
		fmt.Fprintf(writer, "Working directory: %s\n", spec.WorkingDirectory)
	}
	fmt.Fprintf(writer, "Command: %s\n", command)
	if !printJobStreams(writer, jobDir, selectedStreamNames(selectedStreams...), tail, outcome.RecordedOnlyByRun()) && statusOK && (status != 0 || attempt.OutcomeUnknown()) {
		printSlurmLogHint(writer, jobDir, attempt.Slurm, "")
	}
	fmt.Fprintln(writer)
}

// printCarriedForwardOutput prints a carried-forward job's output read from
// its origin run/job, if it was not itself re-executed in this run (i.e. it
// has no directory of its own here).
func printCarriedForwardOutput(writer io.Writer, paths state.ProjectPaths, id, name string, command []string, workingDirectory string, origin *model.JobOrigin, seen map[string]bool, failedOnly bool, tail int, selectedStreams ...string) {
	if seen[id] || origin == nil {
		return
	}
	if !state.IsValidPathElement(origin.RunID) || !state.IsValidPathElement(origin.JobID) {
		return
	}
	if failedOnly && origin.Status != "failed" {
		return
	}
	header := fmt.Sprintf("=== Job: %s", id)
	if name != "" {
		header += fmt.Sprintf(" (Name: %s)", name)
	}
	header += fmt.Sprintf(" [carried forward from run %s: %s] ===", origin.RunID, origin.Status)
	headerColor := cyan
	switch origin.Status {
	case "failed":
		headerColor = red
	case "success":
		headerColor = green
	}
	fmt.Fprintln(writer, headerColor(header))
	if workingDirectory != "" {
		fmt.Fprintf(writer, "Working directory: %s\n", workingDirectory)
	}
	fmt.Fprintf(writer, "Command: %s\n", strings.Join(command, " "))
	originDir, err := jobstatus.ResultAttemptDir(paths.RunsDir, *origin)
	if err != nil {
		printErrorf("cannot find the log of job %s: %v", origin.JobID, err)
		return
	}
	if originDir == "" {
		return
	}
	if !printJobStreams(writer, originDir, selectedStreamNames(selectedStreams...), tail, "") && origin.Status == model.StatusFailed {
		printSlurmLogHint(writer, originDir, jobstatus.ReadAttempt(jsonStore(), originDir).Slurm, "")
	}
	fmt.Fprintln(writer)
}

func followJobLog(writer io.Writer, paths state.ProjectPaths, runID, jobID, attemptID string, streams ...string) int {
	if !state.IsValidPathElement(runID) {
		printErrorf(runNotFoundMessage, runID)
		return 1
	}
	if !state.IsValidPathElement(jobID) {
		printErrorf(jobNotFoundMessage, jobID, runID)
		return 1
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		printErrorf(runNotFoundMessage, runID)
		return 1
	}
	stream := streamForFollow(streams...)
	if stream != state.StdoutFileName && stream != state.StderrFileName {
		printError("--follow requires --stream stdout or --stream stderr")
		return 1
	}
	latestAttemptID, attemptErr := state.LatestAttemptID(runDir, jobID)
	if attemptID == "" && (attemptErr != nil || latestAttemptID == "") {
		origin, err := state.LoadRunOrigin(runDir, jobID)
		if err != nil {
			printErrorf("%v", err)
			return 1
		}
		if origin != nil {
			fmt.Fprintf(writer, "%s carried forward from run %s (no re-execution)\n\n", cyan("Note:"), origin.RunID)
			originDir, err := jobstatus.ResultAttemptDir(paths.RunsDir, *origin)
			if err != nil {
				printErrorf("%v", err)
				return 1
			}
			if originDir != "" {
				if path, err := followLogPath(originDir, stream); err == nil {
					if originOutput, readErr := os.ReadFile(path); readErr == nil {
						_, _ = writer.Write(originOutput)
					}
				}
			}
			return 0
		}
		if _, exists := loadRunJobSpecs(runDir)[jobID]; !exists {
			printErrorf(jobNotFoundMessage, jobID, runID)
			return 1
		}
		if _, finished := loadRunResult(runDir, jobID); finished {
			return 0
		}
		printErrorf("job %q has not started an attempt in run %q", jobID, runID)
		return 1
	}
	selectedAttemptID := attemptID
	if selectedAttemptID == "" {
		selectedAttemptID = latestAttemptID
	}
	jobDir, err := state.SpecificAttemptJobDir(runDir, jobID, selectedAttemptID)
	if err != nil {
		printErrorf(jobNotFoundMessage, jobID, runID)
		return 1
	}
	outputPath, err := followLogPath(jobDir, stream)
	if err != nil {
		printErrorf("failed to read job log: %v", err)
		return 1
	}
	output, err := os.ReadFile(outputPath)
	if err != nil && !os.IsNotExist(err) {
		printErrorf("failed to read job %s: %v", stream, err)
		return 1
	}
	if _, err := writer.Write(output); err != nil {
		return 1
	}
	offset := int64(len(output))
	for {
		data, err := os.ReadFile(outputPath)
		if err != nil {
			if !os.IsNotExist(err) {
				printErrorf("failed to read job %s: %v", stream, err)
				return 1
			}
			if jobstatus.ReadAttempt(jsonStore(), jobDir).Finished() {
				return 0
			}
			time.Sleep(250 * time.Millisecond)
			continue
		}
		if len(data) > int(offset) {
			if _, err := writer.Write(data[offset:]); err != nil {
				return 1
			}
			offset = int64(len(data))
		}
		if jobstatus.ReadAttempt(jsonStore(), jobDir).Finished() {
			// The job can write its last output between the read above and
			// its finished marker, so read once more before returning.
			final, readErr := os.ReadFile(outputPath)
			if readErr == nil && len(final) > int(offset) {
				if _, err := writer.Write(final[offset:]); err != nil {
					return 1
				}
			}
			return 0
		}
		time.Sleep(250 * time.Millisecond)
	}
}

func streamForFollow(streams ...string) string {
	if len(streams) > 0 && streams[0] != "" {
		return streams[0]
	}
	return state.StdoutFileName
}

func runResultAccepted(runDir, jobID string) bool {
	result, ok := loadRunResult(runDir, jobID)
	return ok && result.Accepted
}

// loadRunResult returns the job's result from the run's summary.json.
func loadRunResult(runDir, jobID string) (model.JobResult, bool) {
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return model.JobResult{}, false
	}
	result, ok := jobstatus.RecordedResults(files)[jobID]
	return result, ok
}

// showCommandWidth caps the COMMAND column of the run table, as `jobs` does;
// `show -j` prints a job's full command.
const showCommandWidth = 60

// showJobElapsed describes how long a job ran from startAt
// (jobstatus.RunStart) and, while it runs, how long ago it last wrote
// output, as `jobs` does. A timestamp that does not parse is unknown.
func showJobElapsed(startAt, finishedAt string, finished bool, runDir, jobDir string, now time.Time) string {
	parse := func(value string) time.Time {
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(value))
		if err != nil {
			return time.Time{}
		}
		return parsed
	}
	return joblist.FormatRunTime(jobstatus.MeasureRunTime(runDir, jobDir, parse(startAt), parse(finishedAt), finished, now))
}

// writeAttemptTable lists a job's attempts, one row each: number, attempt
// ID with the latest and selected marks, hosts, start and finish times, and
// status with the failure kinds of a failed attempt. Each attempt's facts
// are its own, so an attempt that a retry moved off a host still names it.
func writeAttemptTable(writer io.Writer, attempts []jobstatus.AttemptFacts, latestAttemptID, selectedAttemptID string, selected bool) {
	table := textTable{wide: true, rowNoun: "attempts", columns: []tableColumn{
		{header: "#"}, {header: "ATTEMPT"}, {header: "HOSTS"}, {header: "STARTED"}, {header: "FINISHED"}, {header: "STATUS", color: colorShowJobStatus},
	}}
	// Each attempt keeps its own label; the column appears once one has.
	labeled := slices.ContainsFunc(attempts, func(attempt jobstatus.AttemptFacts) bool { return attempt.Label != "" || attempt.LabelErr != nil })
	if labeled {
		table.columns = append(table.columns, tableColumn{header: "LABEL"})
	}
	// Likewise, the GPU column appears once an attempt has recorded a count.
	withGPUs := slices.ContainsFunc(attempts, func(attempt jobstatus.AttemptFacts) bool { return attempt.GPUs != nil })
	if withGPUs {
		table.columns = append(table.columns, tableColumn{header: "GPUS"})
	}
	withCPUs := slices.ContainsFunc(attempts, func(attempt jobstatus.AttemptFacts) bool { return attempt.CPUs != nil })
	if withCPUs {
		table.columns = append(table.columns, tableColumn{header: "CPUS"})
	}
	for _, attempt := range attempts {
		label := attempt.ID
		marks := make([]string, 0, 2)
		if attempt.ID == latestAttemptID {
			marks = append(marks, "latest")
		}
		if selected && attempt.ID == selectedAttemptID {
			marks = append(marks, "selected")
		}
		if len(marks) > 0 {
			label += " (" + strings.Join(marks, ", ") + ")"
		}
		hosts := strings.Join(attempt.Hosts, ",")
		if hosts == "" {
			hosts = "-"
		}
		// Attempts recorded before the wrapper kept its start in the
		// finished record have none: "-", not the submission time.
		started := attempt.StartedAt
		status := attempt.Status
		if attempt.Result != nil && attempt.Result.ExitCode != 0 {
			status = fmt.Sprintf("%s (exit %d", status, attempt.Result.ExitCode)
			if kinds := model.FailureKinds(*attempt.Result); len(kinds) > 0 {
				status += ", " + strings.Join(kinds, ",")
			}
			status += ")"
		}
		row := []string{strconv.Itoa(attempt.Number), label, hosts, displayTimestampOrDash(started), displayTimestampOrDash(attempt.FinishedAt), status}
		if labeled {
			row = append(row, labelCell(attempt.Label, attempt.LabelErr, true))
		}
		if withGPUs {
			row = append(row, gpusCell(attempt.GPUs, attempt.GPUsSource))
		}
		if withCPUs {
			row = append(row, gpusCell(attempt.CPUs, attempt.CPUsSource))
		}
		table.rows = append(table.rows, row)
	}
	var buffer strings.Builder
	table.write(&buffer)
	for _, line := range strings.SplitAfter(buffer.String(), "\n") {
		if line != "" {
			fmt.Fprint(writer, "  "+line)
		}
	}
}

// attemptGPUs is the GPU count an attempt recorded and its source, or,
// when it recorded none, the job's --assume-gpus count, which the wrapper
// records as executor.GPUsFromAssumption.
func attemptGPUs(attempt jobstatus.Attempt, job model.JobSpec) (*int, string) {
	if attempt.HasWrapper && attempt.Wrapper.GPUs != nil {
		return attempt.Wrapper.GPUs, attempt.Wrapper.GPUsSource
	}
	if job.GPUs != nil {
		return job.GPUs, executor.GPUsFromAssumption
	}
	return nil, ""
}

func attemptCPUs(attempt jobstatus.Attempt, job model.JobSpec) (*int, string) {
	if attempt.HasWrapper && attempt.Wrapper.CPUs != nil {
		return attempt.Wrapper.CPUs, attempt.Wrapper.CPUsSource
	}
	if job.CPUs != nil {
		return job.CPUs, executor.CPUsFromAssumption
	}
	return nil, ""
}

// gpusCell is a GPU count with its source, such as "2 (slurm)", or "-" for
// an unknown count.
func gpusCell(gpus *int, source string) string {
	if gpus == nil {
		return "-"
	}
	if source == "" {
		return strconv.Itoa(*gpus)
	}
	return fmt.Sprintf("%d (%s)", *gpus, source)
}

// tagsCell is a job's tags in a table cell: sorted KEY=VALUE entries, or
// "-" for none.
func tagsCell(tags map[string]string) string {
	if len(tags) == 0 {
		return "-"
	}
	return strings.Join(model.FormatTags(tags), ",")
}

// displayTimestampOrDash formats a recorded timestamp, or "-" for none.
func displayTimestampOrDash(value string) string {
	if value == "" {
		return "-"
	}
	return model.FormatDisplayTimestamp(value)
}

// runJobTable returns the run table's columns, in the order of a row's
// cells, fitted to the terminal stdout is.
func runJobTable(wide bool) textTable {
	return textTable{wide: wide, rowNoun: "listed jobs", width: stdoutTableWidth(), columns: []tableColumn{
		{header: "JOB ID"},
		{header: "LATEST ATTEMPT", wideOnly: true},
		{header: "NAME", fold: "Name", shrink: shrinkName},
		{header: "LABEL", fold: "Label"},
		{header: "STAGE", fold: "Stage"},
		{header: "TAGS", wideOnly: true},
		{header: "DEPENDS ON", fold: "Depends on"},
		{header: "STATUS", color: colorShowJobStatus},
		{header: "EXECUTOR", fold: "Executor", color: colorExecutorCell},
		{header: "SUBMITTED", wideOnly: true},
		{header: "FINISHED", shrink: shrinkFinished},
		{header: "ELAPSED"},
		{header: "HOSTS", fold: "Hosts", shrink: shrinkHosts},
		{header: "COMMAND", fold: "Command", shrink: shrinkCommand},
	}}
}

func colorShowJobStatus(_ int, value string) string {
	switch {
	case strings.HasPrefix(value, "success"):
		return green(value)
	case strings.HasPrefix(value, "failed"), value == "cancelled":
		return red(value)
	default:
		return yellow(value)
	}
}

// lastLines returns the last n lines of data, or all of it when n is not
// positive. A final line without a newline counts as a line.
func lastLines(data []byte, n int) []byte {
	if n <= 0 {
		return data
	}
	end := len(data)
	if end > 0 && data[end-1] == '\n' {
		end--
	}
	for index := end - 1; index >= 0; index-- {
		if data[index] == '\n' {
			n--
			if n == 0 {
				return data[index+1:]
			}
		}
	}
	return data
}

// writeRunNotes prints a run's notes, oldest first, naming the job of a job
// note by its name when the run's snapshot has one.
func writeRunNotes(writer io.Writer, notes []model.Note, specs map[string]model.JobSpec) {
	for _, note := range notes {
		fmt.Fprintf(writer, "%s %s\n", cyan("Note:"), model.FormatRunNote(note, noteJobLabel(specs[note.JobID])))
	}
}

// noteJobLabel names a job for a note: its name, which for an array task
// already carries the task number, or empty to fall back to the job ID.
func noteJobLabel(spec model.JobSpec) string {
	return spec.Name
}

// followLogPath is the file follow reads for stream in an attempt: the
// default log mode stores stdout and stderr together in output, which
// showJobAttempt reads regardless of the selected stream, so follow reads it
// too when it exists.
func followLogPath(jobDir, stream string) (string, error) {
	merged := filepath.Join(jobDir, "output")
	if _, err := os.Stat(merged); err == nil {
		return merged, nil
	} else if !os.IsNotExist(err) {
		return "", err
	}
	return filepath.Join(jobDir, stream), nil
}

// showLabelWidth is how much of a label the run table shows without --wide.
const showLabelWidth = 40

// labelCell is a job's label in a table: "-" for none, "(unreadable)" for
// a label file that cannot be read, and the label shortened unless wide.
func labelCell(label string, err error, wide bool) string {
	switch {
	case err != nil:
		return "(unreadable)"
	case label == "":
		return "-"
	case wide:
		return label
	case len(label) <= showLabelWidth:
		return label
	default:
		// Cut at a character boundary: a label is UTF-8 text.
		cut := showLabelWidth - len("...")
		for cut > 0 && !utf8.RuneStart(label[cut]) {
			cut--
		}
		return label[:cut] + "..."
	}
}

// jobDisplayName names result's job by its name, or its ID without one.
func jobDisplayName(result model.JobResult) string {
	if result.Name != "" {
		return result.Name
	}
	return result.ID
}

// writeRunWarnings lists the warnings the run journaled, most recent last,
// noting when only the most recent are shown.
func writeRunWarnings(output io.Writer, warnings state.RunWarnings) {
	if warnings.Count == 0 {
		return
	}
	shown := ""
	if len(warnings.Recent) < warnings.Count {
		shown = fmt.Sprintf(" (the last %d shown)", len(warnings.Recent))
	}
	fmt.Fprintf(output, "%s %d%s\n", yellow("Warnings:"), warnings.Count, shown)
	for _, warning := range warnings.Recent {
		fmt.Fprintf(output, "  %s\n", strings.ReplaceAll(warning, "\n", "\n    "))
	}
}

// waitReasonText is a wait's reason, with when the scheduler last reported
// it, since a recorded reason can be one poll old.
func waitReasonText(wait runview.Wait) string {
	if wait.ObservedAt == "" {
		return wait.Reason
	}
	return fmt.Sprintf("%s, observed %s", wait.Reason, model.FormatDisplayTimestamp(wait.ObservedAt))
}

// writeAttemptProbes prints what rotari probe, run in the attempt, found:
// its verdict, then one line for each saved report.
func writeAttemptProbes(writer io.Writer, jobDir string) {
	probes, err := jobstatus.ReadProbes(jobDir)
	if err != nil {
		fmt.Fprintf(writer, "%s unreadable (%v)\n", cyan("Probe:"), err)
		return
	}
	if len(probes) == 0 {
		return
	}
	fmt.Fprintf(writer, "%s %s\n", cyan("Probe:"), jobstatus.ProbeVerdict(probes))
	for _, line := range jobstatus.ProbeLines(probes) {
		fmt.Fprintf(writer, "  %s\n", line)
	}
}
