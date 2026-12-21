package runview

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

// LoadInterruptionNotice reads stop evidence without probing job executions.
func LoadInterruptionNotice(paths state.ProjectPaths, runID string) (*model.RunInterruption, error) {
	result, err := loadInterruption(paths, runID)
	if err != nil {
		return nil, err
	}
	result.Message += "; execution counts not assessed (use rotari info or rotari show for details)"
	return result, nil
}

func loadInterruption(paths state.ProjectPaths, runID string) (*model.RunInterruption, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return nil, err
	}
	record, err := state.LoadContext(state.NewStore(state.DirectoryMode(), state.FileMode()), runDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read coordinator stop evidence: %w", err)
	}
	result := &model.RunInterruption{Message: "coordinator stop reason was not recorded"}
	if record.Coordinator != nil && record.Coordinator.Stop != nil {
		result.Stop = record.Coordinator.Stop
		result.Message = "coordinator stopped by " + result.Stop.StoppedBy + " at " + model.FormatDisplayTimestamp(result.Stop.At)
		if result.Stop.Host != "" {
			result.Message += " on " + result.Stop.Host
		}
		if result.Stop.Scheduler != nil {
			result.Message += " inside " + result.Stop.Scheduler.Label() + " (possibly the allocation ending)"
		}
	}
	if result.Stop == nil {
		var clause string
		result.Crash, clause = coordinatorCrash(runDir)
		result.Message += clause
	}
	result.Recovery = InterruptionRecovery(runID, project.ExplicitCommandLocation(paths))
	return result, nil
}

// CoordinatorCrashClause returns the clause that interruption messages add
// for the crash report ending runID's coordinator log, such as "; it crashed:
// panic: ...", or for a log that could not be read; "" when there is neither.
func CoordinatorCrashClause(paths state.ProjectPaths, runID string) string {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return "; its " + state.CoordinatorLogFileName + " could not be read: " + err.Error()
	}
	_, clause := coordinatorCrash(runDir)
	return clause
}

func coordinatorCrash(runDir string) (crash, clause string) {
	crash, err := state.CoordinatorCrash(runDir)
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		// Messages reach MCP, which gives no paths.
		err = pathErr.Err
	}
	switch {
	case err != nil:
		return "", "; its " + state.CoordinatorLogFileName + " could not be read: " + err.Error()
	case crash != "":
		return crash, "; it crashed: " + crash + " (" + state.CoordinatorLogFileName + " in the run directory has the report)"
	}
	return "", ""
}

// LoadInterruption assesses remaining executions without changing lifecycle.
// A caller that already probed execution (such as info) passes that assessment.
func LoadInterruption(paths state.ProjectPaths, runID string, assessment *project.ExecutionAssessment) (*model.RunInterruption, error) {
	result, err := loadInterruption(paths, runID)
	if err != nil {
		return nil, err
	}
	if assessment == nil {
		loaded, err := project.AssessExecutions(paths, runID)
		if err != nil {
			return nil, err
		}
		assessment = &loaded
	}
	neverSubmitted, running, unknown := len(assessment.NeverSubmitted), 0, 0
	unsubmitted := make(map[string]bool, neverSubmitted)
	for _, id := range assessment.NeverSubmitted {
		unsubmitted[runID+"/"+id] = true
	}
	states := map[string]string{}
	for _, execution := range assessment.Executions {
		key := execution.RunID + "/" + execution.JobID
		if unsubmitted[key] {
			continue
		}
		// Count a job once across retries, retaining the strongest evidence
		// of remaining work. Carried executions keep their producing identity.
		if states[key] == "active" {
			continue
		}
		if execution.State == "active" || states[key] == "" || states[key] == "stopped" {
			states[key] = execution.State
		}
	}
	for _, status := range states {
		switch status {
		case "active":
			running++
		case "stopped":
		default:
			unknown++
		}
	}
	result.NeverSubmitted, result.Running, result.Unknown = &neverSubmitted, &running, &unknown
	result.Message += fmt.Sprintf("; %d jobs never submitted, %d running, %d unknown", neverSubmitted, running, unknown)
	return result, nil
}

func InterruptionRecovery(runID, location string) string {
	if location = strings.TrimSpace(location); location != "" {
		location += " "
	}
	selector := executor.JoinShellWords([]string{"--run-id", runID})
	target := location + selector
	return project.RecoveryHint(target, false) + "\nAfter unlocking, rerun unfinished jobs:\n  rotari run " + location + "--unfinished " + selector
}
