package projectrun

import (
	"fmt"
	"strings"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

type ContinuationActions struct {
	Keep      int `json:"keep"`
	Import    int `json:"import"`
	Monitor   int `json:"monitor"`
	Dispatch  int `json:"dispatch"`
	Uncertain int `json:"uncertain"`
}

type ContinuationAssessment struct {
	RunID              string                        `json:"run_id"`
	Revision           string                        `json:"revision"`
	Allowed            bool                          `json:"allowed"`
	RefusalCode        string                        `json:"refusal_code,omitempty"`
	Coordinator        project.CoordinatorAssessment `json:"coordinator"`
	Executions         project.ExecutionAssessment   `json:"executions"`
	EnvironmentChanged []string                      `json:"environment_changed,omitempty"`
	// EnvironmentSaved says that continuing restores the environment saved
	// by run --save-env; EnvironmentChanged then names only what it does not.
	EnvironmentSaved bool                `json:"environment_saved,omitempty"`
	Actions          ContinuationActions `json:"actions"`
}

// AssessContinuation returns the read-only continuation decision shared by
// the CLI, MCP, Web API, and supervisor request adapters.
func AssessContinuation(paths state.ProjectPaths, runID string, assumeStopped, acceptEnvironmentChange bool) (ContinuationAssessment, error) {
	assessment := ContinuationAssessment{RunID: runID}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return assessment, err
	}
	options, err := LoadRunOptions(runDir)
	if err != nil {
		return assessment, err
	}
	assessment.Coordinator, err = project.AssessCoordinator(state.NewStore(state.DirectoryMode(), state.FileMode()), runDir)
	if err != nil {
		return assessment, err
	}
	saved, changed, err := ContinuationEnvironment(runDir, options)
	if err != nil {
		return assessment, err
	}
	assessment.EnvironmentSaved, assessment.EnvironmentChanged = saved != nil, changed
	assessment.Executions, err = project.AssessExecutionsIn(paths, runID, saved.Environ())
	if err != nil {
		return assessment, err
	}
	files, err := state.LoadRunSnapshot(runDir)
	if err != nil {
		return assessment, err
	}
	if files.CommandsErr != nil {
		return assessment, fmt.Errorf("read run command snapshot: %w", files.CommandsErr)
	}
	results := jobstatus.RecordedResults(files)
	assessment.Actions.Keep = len(results)
	assessment.Actions.Import = assessment.Executions.Stopped
	assessment.Actions.Monitor = assessment.Executions.Active
	assessment.Actions.Dispatch = len(assessment.Executions.NeverSubmitted)
	assessment.Actions.Uncertain = assessment.Executions.Unknown
	for _, execution := range assessment.Executions.Executions {
		if execution.State == "active" && execution.Backend == "ssh" {
			assessment.Actions.Uncertain++
		}
	}
	assessment.Revision, err = project.RecoveryRevision(paths, runID)
	if err != nil {
		return assessment, err
	}
	assessment.Allowed = assessment.Coordinator.State != project.CoordinatorLive &&
		(assessment.Coordinator.State == project.CoordinatorStopped || assumeStopped) &&
		(len(assessment.EnvironmentChanged) == 0 || acceptEnvironmentChange) &&
		assessment.Actions.Uncertain == 0
	switch {
	case assessment.Coordinator.State == project.CoordinatorLive:
		assessment.RefusalCode = "coordinator_live"
	case assessment.Coordinator.State != project.CoordinatorStopped && !assumeStopped:
		assessment.RefusalCode = "coordinator_unknown"
	case len(assessment.EnvironmentChanged) > 0 && !acceptEnvironmentChange:
		assessment.RefusalCode = "environment_changed"
	case assessment.Actions.Uncertain > 0:
		assessment.RefusalCode = "execution_uncertain"
	}
	return assessment, nil
}

// ContinuationRefusal describes why an assessment does not permit takeover.
func ContinuationRefusal(assessment ContinuationAssessment) string {
	switch assessment.RefusalCode {
	case "coordinator_live":
		return fmt.Sprintf("run %s has a live coordinator: %s", assessment.RunID, assessment.Coordinator.Reason)
	case "coordinator_unknown":
		return fmt.Sprintf("run %s coordinator state is unknown: %s; use --assume-stopped only after independently confirming it stopped", assessment.RunID, assessment.Coordinator.Reason)
	case "environment_changed":
		return EnvironmentChangedRefusal(assessment.EnvironmentChanged, assessment.EnvironmentSaved)
	case "execution_uncertain":
		return fmt.Sprintf("run %s has executions that cannot be safely monitored; use rotari unlock and rotari retry --run-id instead", assessment.RunID)
	case "cancelling":
		return fmt.Sprintf("run %s was being cancelled when its supervisor stopped; finish it with rotari unlock, or continue it by its run ID", assessment.RunID)
	case "continued_often":
		return fmt.Sprintf("run %s was already continued %d times within the last hour; something keeps ending its supervisor. Continue it by its run ID once that is settled", assessment.RunID, UnattendedLimit)
	default:
		return fmt.Sprintf("run %s cannot be continued", assessment.RunID)
	}
}

// EnvironmentChangedRefusal says which variables keep a run from being
// continued, and how to continue it.
func EnvironmentChangedRefusal(changed []string, saved bool) string {
	refusal := fmt.Sprintf("coordinator environment differs for %s; rerun with --accept-environment-change to record and accept the change", strings.Join(changed, ", "))
	if saved {
		return refusal + ". The rest is restored from what --save-env saved; these decide the master directory and are not"
	}
	return refusal + ". A run started with --save-env has its environment restored instead"
}
