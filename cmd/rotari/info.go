package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/runview"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
)

type infoReport struct {
	MasterDir      string           `json:"masterdir"`
	BaseDir        string           `json:"basedir"`
	Project        string           `json:"project,omitempty"`
	ProjectExists  bool             `json:"project_exists"`
	ProjectChoices []string         `json:"project_choices,omitempty"`
	VisibleConfigs infoConfigFiles  `json:"visible_config_files"`
	Supervisors    []infoSupervisor `json:"running_supervisors"`
	RunLocks       []infoRunLock    `json:"run_locks"`
	ActiveRuns     []infoRun        `json:"active_runs"`
	// Unreadable names the projects whose supervisors or runs could not be
	// read; the report leaves out only what they would have added.
	Unreadable []infoUnreadable `json:"unreadable_projects"`
}

type infoConfigFiles struct {
	Common   []string            `json:"common,omitempty"`
	Projects map[string][]string `json:"projects,omitempty"`
}

type infoSupervisor struct {
	Project    string `json:"project"`
	PID        int    `json:"pid"`
	InstanceID string `json:"instance_id,omitempty"`
}

type infoRunLock struct {
	Project     string          `json:"project"`
	State       state.LockState `json:"state"`
	RunID       string          `json:"run_id,omitempty"`
	PID         int             `json:"pid,omitempty"`
	Host        string          `json:"host,omitempty"`
	Coordinator *bool           `json:"coordinator_alive,omitempty"`
}

type infoRun struct {
	Project      string                        `json:"project"`
	RunID        string                        `json:"run_id"`
	Phase        project.RunPhase              `json:"phase"`
	Jobs         *infoJobLiveness              `json:"jobs,omitempty"`
	Coordinator  project.CoordinatorAssessment `json:"coordinator"`
	Executions   project.ExecutionAssessment   `json:"execution_assessment"`
	Interruption *model.RunInterruption        `json:"interruption,omitempty"`
}

type infoJobLiveness struct {
	Finished int `json:"finished"`
	// Failed counts the finished jobs whose result is a failure.
	Failed  int `json:"failed"`
	Pending int `json:"pending"`
	Alive   int `json:"alive"`
	Gone    int `json:"gone"`
	Unknown int `json:"unknown"`
}

// infoUnreadable is a project the report could not read in full.
type infoUnreadable struct {
	Project string `json:"project"`
	Error   string `json:"error"`
}

func cmdInfo(args []string) int {
	fs := flag.NewFlagSet("info", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	baseDirFlag := cliString(fs, "basedir", "")
	projectFlag := cliString(fs, "project-name", "")
	masterDirFlag := cliString(fs, "masterdir", "")
	jsonOutput := cliBool(fs, "json", false)
	if err := cliParse(fs, args); err != nil || len(fs.Args()) != 0 {
		printError("usage: " + cliUsage("info"))
		return 1
	}

	baseDir, _, err := state.ResolveBaseDir(*baseDirFlag)
	if err != nil {
		printErrorf("failed to resolve basedir: %v", err)
		return 1
	}
	masterDir, err := state.ResolveMasterDir(*masterDirFlag)
	if err != nil {
		printErrorf("failed to resolve masterdir: %v", err)
		return 1
	}
	selectedProject := *projectFlag
	if selectedProject == "" {
		selectedProject = configString("project-name", "")
	}
	if selectedProject == "" {
		selectedProject, err = configProjectName(baseDir, "")
		if err != nil {
			printErrorf("failed to resolve project: %v", err)
			return 1
		}
	}
	if selectedProject != "" && !state.IsValidPathElement(selectedProject) {
		printErrorf("invalid project name %q", selectedProject)
		return 1
	}

	report, err := buildInfoReport(baseDir, masterDir, selectedProject)
	if err != nil {
		printError(err)
		return 1
	}
	reported := map[string]bool{}
	for _, run := range report.ActiveRuns {
		if run.Phase == project.RunPhaseInterrupted && !reported[run.Project] {
			paths, err := state.ResolveProjectPaths(baseDir, run.Project)
			if err != nil {
				printError(err)
				return 1
			}
			reportInterruptedProject(paths)
			reported[run.Project] = true
		}
	}
	if *jsonOutput {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			printErrorf("failed to encode info: %v", err)
			return 1
		}
		return reportInfoUnreadable(report.Unreadable)
	}
	printInfo(report)
	return reportInfoUnreadable(report.Unreadable)
}

// reportInfoUnreadable names each project the report could not read in full
// and fails when there is one, after the rest of the report is out.
func reportInfoUnreadable(unreadable []infoUnreadable) int {
	for _, project := range unreadable {
		printErrorf("failed to read project %q: %s", project.Project, project.Error)
	}
	if len(unreadable) > 0 {
		return 1
	}
	return 0
}

func buildInfoReport(baseDir, masterDir, selectedProject string) (infoReport, error) {
	common, projectConfigs := config.ListPaths(baseDir, selectedProject, notification.FileName)
	projects, err := infoProjects(baseDir)
	if err != nil {
		return infoReport{}, fmt.Errorf("failed to list projects in %q: %w", baseDir, err)
	}
	choices := []string(nil)
	if selectedProject == "" {
		choices = projects
	}
	projectExists := containsInfoProject(projects, selectedProject)
	report := infoReport{
		MasterDir:      masterDir,
		BaseDir:        baseDir,
		Project:        selectedProject,
		ProjectExists:  projectExists,
		ProjectChoices: choices,
		VisibleConfigs: infoConfigFiles{Common: common, Projects: projectConfigs},
	}
	report.Unreadable = make([]infoUnreadable, 0)
	unreadable := func(name, what string, err error) {
		report.Unreadable = append(report.Unreadable, infoUnreadable{Project: name, Error: fmt.Sprintf("failed to inspect %s: %v", what, err)})
	}
	report.Supervisors = infoSupervisors(baseDir, projects, unreadable)
	report.RunLocks, report.ActiveRuns = infoRuns(baseDir, projects, unreadable)
	return report, nil
}

func infoProjects(baseDir string) ([]string, error) {
	return state.ProjectNamesOrNone(baseDir)
}

func containsInfoProject(projects []string, name string) bool {
	index := sort.SearchStrings(projects, name)
	return name != "" && index < len(projects) && projects[index] == name
}

// infoSupervisors lists the projects' supervisors, passing each project it
// cannot read to unreadable and going on with the others.
func infoSupervisors(baseDir string, projects []string, unreadable func(name, what string, err error)) []infoSupervisor {
	supervisors := make([]infoSupervisor, 0)
	for _, name := range projects {
		paths, err := state.ResolveProjectPaths(baseDir, name)
		if err != nil {
			continue
		}
		instances, err := serverinternal.ProjectInstances(paths)
		if err != nil {
			unreadable(name, "supervisors", err)
			continue
		}
		for _, instance := range instances {
			supervisors = append(supervisors, infoSupervisor{Project: name, PID: instance.PID, InstanceID: instance.ID})
		}
	}
	return supervisors
}

// infoRuns lists the projects' run locks and active runs, passing each
// project it cannot read to unreadable and going on with the others.
func infoRuns(baseDir string, projects []string, unreadable func(name, what string, err error)) ([]infoRunLock, []infoRun) {
	locks := make([]infoRunLock, 0)
	runs := make([]infoRun, 0)
	for _, name := range projects {
		paths, err := state.ResolveProjectPaths(baseDir, name)
		if err != nil {
			continue
		}
		projectLocks, err := inspectInfoRunLocks(name, paths)
		if err != nil {
			unreadable(name, "runs", err)
			continue
		}
		projectRuns, err := infoProjectRuns(name, paths)
		if err != nil {
			unreadable(name, "runs", err)
			continue
		}
		locks = append(locks, projectLocks...)
		runs = append(runs, projectRuns...)
	}
	return locks, runs
}

func inspectInfoRunLocks(name string, paths state.ProjectPaths) ([]infoRunLock, error) {
	inspection, err := project.Inspect(paths)
	if err != nil {
		return nil, err
	}
	var locks []infoRunLock
	for _, current := range inspection.RunLocks() {
		var coordinatorAlive *bool
		if current.Lock == state.LockActive || current.Lock == state.LockStale {
			alive := current.Lock == state.LockActive && state.ProcessAlive(current.Info.PID)
			coordinatorAlive = &alive
		}
		locks = append(locks, infoRunLock{
			Project: name, State: current.Lock, RunID: current.RunID,
			PID: current.Info.PID, Host: current.Info.Host, Coordinator: coordinatorAlive,
		})
	}
	return locks, nil
}

func infoProjectRuns(name string, paths state.ProjectPaths) ([]infoRun, error) {
	entries, err := os.ReadDir(paths.RunsDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("list runs: %w", err)
	}
	runs := make([]infoRun, 0)
	var inspection *project.Inspection
	for _, entry := range entries {
		if !entry.IsDir() || !state.IsValidPathElement(entry.Name()) {
			continue
		}
		if inspection == nil {
			inspected, err := project.Inspect(paths)
			if err != nil {
				return nil, fmt.Errorf("inspect run %q: %w", entry.Name(), err)
			}
			inspection = &inspected
		}
		run, active, err := inspectInfoRun(name, paths, *inspection, entry.Name())
		if err != nil {
			return nil, err
		}
		if active {
			runs = append(runs, run)
		}
	}
	return runs, nil
}

// inspectInfoRun reports runID when it is running or interrupted.
func inspectInfoRun(name string, paths state.ProjectPaths, inspection project.Inspection, runID string) (infoRun, bool, error) {
	phase := project.PhaseFrom(inspection, runID, false)
	if phase != project.RunPhaseRunning && phase != project.RunPhaseInterrupted {
		return infoRun{}, false, nil
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return infoRun{}, false, err
	}
	executions, err := project.AssessExecutions(paths, runID)
	if err != nil {
		return infoRun{}, false, fmt.Errorf("inspect executions in run %q for project %q: %w", runID, name, err)
	}
	jobs, err := infoRunJobLivenessWithAssessment(runDir, executions)
	if err != nil {
		return infoRun{}, false, fmt.Errorf("inspect jobs in run %q for project %q: %w", runID, name, err)
	}
	coordinator, err := project.AssessCoordinator(jsonStore(), runDir)
	if err != nil {
		return infoRun{}, false, fmt.Errorf("inspect coordinator in run %q for project %q: %w", runID, name, err)
	}
	result := infoRun{Project: name, RunID: runID, Phase: phase, Jobs: jobs, Coordinator: coordinator, Executions: executions}
	if phase == project.RunPhaseInterrupted {
		if result.Interruption, err = runview.LoadInterruption(paths, runID, &executions); err != nil {
			return infoRun{}, false, err
		}
	}
	return result, true, nil
}

func infoRunJobLiveness(runDir string) (*infoJobLiveness, error) {
	assessment, err := project.AssessExecutions(state.ProjectPaths{RunsDir: filepath.Dir(runDir)}, filepath.Base(runDir))
	if err != nil {
		return nil, err
	}
	return infoRunJobLivenessWithAssessment(runDir, assessment)
}

func infoRunJobLivenessWithAssessment(runDir string, assessment project.ExecutionAssessment) (*infoJobLiveness, error) {
	attemptDirs, err := state.LatestAttemptDirs(runDir)
	if err != nil {
		return nil, err
	}
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return nil, err
	}
	carried := jobstatus.RecordedResults(files)
	result := &infoJobLiveness{}
	for _, carriedResult := range carried {
		result.countFinished(jobstatus.ResolveJob(jobstatus.Attempt{}, carriedResult, true))
	}
	executionStates := make(map[string]string, len(assessment.Executions))
	for _, execution := range assessment.Executions {
		dir := filepath.Join(filepath.Dir(runDir), execution.RunID, execution.JobID)
		if execution.AttemptID != "" {
			dir = filepath.Join(dir, "attempts", execution.AttemptID)
		}
		executionStates[dir] = execution.State
	}
	for _, attemptDir := range attemptDirs {
		attempt := jobstatus.ReadAttempt(jsonStore(), attemptDir)
		if attempt.Finished() {
			var finalResult model.JobResult
			if !attempt.Reopened && jsonStore().ReadJSON(filepath.Join(attemptDir, state.FinalResultFileName), &finalResult) == nil {
				result.countFinished(jobstatus.ResolveJob(attempt, finalResult, true))
			} else {
				// A finished attempt without a final result awaits a retry,
				// or, once resubmitted, its next attempt.
				result.Pending++
			}
			continue
		}
		switch executionStates[attemptDir] {
		case "active":
			result.Alive++
		case "stopped":
			result.Gone++
		default:
			result.Unknown++
		}
	}
	result.Pending += infoNotStartedJobs(runDir, carried)
	if result.Finished+result.Pending+result.Alive+result.Gone+result.Unknown == 0 {
		return nil, nil
	}
	return result, nil
}

// countFinished counts a job with a final result, and whether it failed.
// The run recorded that result after judging the job's declared outputs,
// so the job's spec adds nothing.
func (liveness *infoJobLiveness) countFinished(job jobstatus.Job) {
	liveness.Finished++
	if runview.LineageStatus(job, model.JobSpec{}) == runlineage.StatusFailed {
		liveness.Failed++
	}
}

// infoNotStartedJobs counts the run's jobs that have no attempt and no
// carried result.
func infoNotStartedJobs(runDir string, carried map[string]model.JobResult) int {
	queue, err := state.LoadQueue(filepath.Join(runDir, "commands.json"))
	if err != nil {
		return 0
	}
	count := 0
	for _, job := range model.QueueToJobs(queue.Commands) {
		if _, ok := carried[job.ID]; ok {
			continue
		}
		jobDir, err := state.LatestAttemptJobDir(runDir, job.ID)
		if err != nil {
			continue
		}
		if jobstatus.ReadJob(jsonStore(), jobDir, model.JobResult{}, false).DisplayStatus(job) == jobstatus.StatusPending {
			count++
		}
	}
	return count
}

func printInfo(report infoReport) {
	printInfoLocation(report)
	printInfoConfigs(report)
	printInfoSupervisors(report.Supervisors)
	printInfoRunLocks(report.RunLocks)
	printInfoRuns(report.ActiveRuns)
}

func printInfoLocation(report infoReport) {
	fmt.Printf("%s %s\n%s %s\n", cyan("Masterdir:"), report.MasterDir, cyan("Basedir:  "), report.BaseDir)
	if report.Project == "" {
		fmt.Printf("%s %s\n", cyan("Project:  "), yellow("(not selected)"))
		if len(report.ProjectChoices) > 0 {
			fmt.Printf("  %s %s\n", cyan("Available:"), strings.Join(report.ProjectChoices, ", "))
		}
	} else {
		fmt.Printf("%s %s", cyan("Project:  "), report.Project)
		if !report.ProjectExists {
			fmt.Printf(" %s", yellow("(not created)"))
		}
		fmt.Println()
	}
	fmt.Println()
}

func printInfoConfigs(report infoReport) {
	fmt.Println(cyan("Config files visible:"))
	if len(report.VisibleConfigs.Common) == 0 && len(report.VisibleConfigs.Projects) == 0 {
		fmt.Println("  (none found)")
	}
	for _, path := range report.VisibleConfigs.Common {
		fmt.Printf("  %s\n", path)
	}
	projectNames := make([]string, 0, len(report.VisibleConfigs.Projects))
	for name := range report.VisibleConfigs.Projects {
		projectNames = append(projectNames, name)
	}
	sort.Strings(projectNames)
	for _, name := range projectNames {
		for _, path := range report.VisibleConfigs.Projects[name] {
			fmt.Printf("  %s (%s)\n", path, name)
		}
	}
	fmt.Println()
}

func printInfoSupervisors(supervisors []infoSupervisor) {
	fmt.Println(cyan("Running supervisors:"))
	if len(supervisors) == 0 {
		fmt.Println(infoNone)
	}
	for _, supervisor := range supervisors {
		fmt.Printf("  project=%s pid=%d\n", supervisor.Project, supervisor.PID)
	}
	fmt.Println()
}

func printInfoRunLocks(locks []infoRunLock) {
	fmt.Println(cyan("Run locks:"))
	if len(locks) == 0 {
		fmt.Println(infoNone)
	}
	for _, lock := range locks {
		alive := yellow("unknown")
		if lock.Coordinator != nil {
			if *lock.Coordinator {
				alive = green("true")
			} else {
				alive = red("false")
			}
		}
		fmt.Printf("  project=%s run=%s state=%s pid=%d host=%s coordinator_alive=%s\n", lock.Project, lock.RunID, infoLockState(lock.State), lock.PID, lock.Host, alive)
	}
	fmt.Println()
}

func printInfoRuns(runs []infoRun) {
	fmt.Println(cyan("Active or interrupted runs:"))
	if len(runs) == 0 {
		fmt.Println(infoNone)
	}
	for _, run := range runs {
		fmt.Printf("  project=%s run=%s phase=%s", run.Project, run.RunID, infoRunPhase(run.Phase))
		if run.Jobs != nil {
			fmt.Printf(" jobs=%s:%s %s:%s %s:%s %s:%s %s:%s %s:%s", cyan("finished"), cyan(fmt.Sprint(run.Jobs.Finished)), red("failed"), red(fmt.Sprint(run.Jobs.Failed)), cyan("pending"), cyan(fmt.Sprint(run.Jobs.Pending)), green("alive"), green(fmt.Sprint(run.Jobs.Alive)), red("gone"), red(fmt.Sprint(run.Jobs.Gone)), yellow("unknown"), yellow(fmt.Sprint(run.Jobs.Unknown)))
		}
		fmt.Printf(" coordinator=%s reason=%q", run.Coordinator.State, run.Coordinator.Reason)
		if identity := run.Coordinator.Identity; identity != nil {
			fmt.Printf(" host=%s pid=%d namespace=%s", identity.Host, identity.PID, identity.PIDNamespace)
		}
		fmt.Printf(" executions=stopped:%d active:%d unknown:%d", run.Executions.Stopped, run.Executions.Active, run.Executions.Unknown)
		fmt.Println()
		if run.Interruption != nil {
			fmt.Printf("    Coordinator: %s\n    Recover: %s\n", run.Interruption.Message, run.Interruption.Recovery)
		}
		printExecutionEvidence(run.Executions.Executions)
	}
}

func printExecutionEvidence(executions []model.RecoveryExecution) {
	for _, execution := range executions {
		fmt.Printf("    job=%s run=%s attempt=%s backend=%s execution=%s source=%s observed_at=%s reason=%q", execution.JobID, execution.RunID, execution.AttemptID, execution.Backend, execution.State, execution.Source, execution.ObservedAt, execution.Reason)
		if execution.NativeID != "" {
			fmt.Printf(" native_id=%s", execution.NativeID)
		}
		if execution.PossiblyActive {
			fmt.Print(" possibly_active=true")
		}
		if execution.Conflict {
			fmt.Print(" conflict=true")
		}
		if execution.Scope != "" {
			fmt.Printf(" scope=%q", execution.Scope)
		}
		fmt.Println()
	}
}

func infoLockState(lockState state.LockState) string {
	switch lockState {
	case state.LockActive:
		return green(string(lockState))
	case state.LockStale:
		return red(string(lockState))
	default:
		return yellow(string(lockState))
	}
}

func infoRunPhase(phase project.RunPhase) string {
	switch phase {
	case project.RunPhaseRunning:
		return yellow(string(phase))
	case project.RunPhaseInterrupted:
		return red(string(phase))
	default:
		return green(string(phase))
	}
}

const infoNone = "  none"
