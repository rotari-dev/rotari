package projectrun

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/rotari-dev/rotari/internal/budget"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/run"
	"github.com/rotari-dev/rotari/internal/state"
)

// AcceptedPlanFileName is the run-directory file in which Begin keeps what
// PlanRun accepted, and which Execute runs instead of planning again.
const AcceptedPlanFileName = "accepted_plan.json"

// acceptedPlanVersion is the version of acceptedPlan's format.
const acceptedPlanVersion = 1

// acceptedPlan is what PlanRun accepted for a run: its queue, with any
// fingerprint matches applied, which of its jobs execute, and the results
// it carries. Execute reads it, so a check PlanRun made before acceptance
// cannot be contradicted by a second planning pass after it.
type acceptedPlan struct {
	Version        int                         `json:"version"`
	Queue          model.Queue                 `json:"queue"`
	Execute        []string                    `json:"execute"`
	CarriedResults map[string]model.JobResult  `json:"carried_results,omitempty"`
	CarriedOrigins map[string]*model.JobOrigin `json:"carried_origins,omitempty"`
	// SharedLimits are the limits the run shares with other runs, as they
	// were when it started.
	SharedLimits []model.SharedLimits `json:"shared_limits,omitempty"`
	// RunBudget is the run's own usage budget, as it was when it started.
	RunBudget *budget.Table `json:"run_budget,omitempty"`
}

func newAcceptedPlan(planned PlannedRun) acceptedPlan {
	accepted := acceptedPlan{
		Version: acceptedPlanVersion, Queue: planned.Queue, Execute: []string{},
		CarriedResults: planned.Plan.CarriedResults, CarriedOrigins: planned.Plan.CarriedOrigins,
		SharedLimits: planned.SharedLimits, RunBudget: planned.RunBudget,
	}
	for id, executes := range planned.Plan.Execute {
		if executes {
			accepted.Execute = append(accepted.Execute, id)
		}
	}
	sort.Strings(accepted.Execute)
	return accepted
}

// plan is the accepted selection as Execute uses it.
func (accepted acceptedPlan) plan() run.Plan {
	plan := run.Plan{Execute: make(map[string]bool, len(accepted.Execute)), CarriedResults: accepted.CarriedResults, CarriedOrigins: accepted.CarriedOrigins}
	if plan.CarriedResults == nil {
		plan.CarriedResults = map[string]model.JobResult{}
	}
	if plan.CarriedOrigins == nil {
		plan.CarriedOrigins = map[string]*model.JobOrigin{}
	}
	for _, id := range accepted.Execute {
		plan.Execute[id] = true
	}
	return plan
}

// readAcceptedPlan reads the plan Begin kept in runDir. A run without one
// was not accepted by this rotari's supervisor (Begin without a plan, or an
// older rotari), and Execute refuses it rather than plan it again.
func readAcceptedPlan(runDir string) (acceptedPlan, error) {
	path := filepath.Join(runDir, AcceptedPlanFileName)
	var accepted acceptedPlan
	if err := state.NewStore(state.DirectoryMode(), state.FileMode()).ReadJSON(path, &accepted); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return acceptedPlan{}, fmt.Errorf("the run has no accepted plan (%s): it was started without one, as by an older rotari; rerun its jobs with rotari retry --run-id %s --unfinished", AcceptedPlanFileName, filepath.Base(runDir))
		}
		return acceptedPlan{}, fmt.Errorf("read the run's accepted plan: %w", err)
	}
	if accepted.Version != acceptedPlanVersion {
		return acceptedPlan{}, fmt.Errorf("the run's accepted plan has version %d; this rotari reads version %d", accepted.Version, acceptedPlanVersion)
	}
	return accepted, nil
}

// WriteAcceptedPlan keeps planned as the accepted plan of the run in runDir,
// as Begin does with Start.Plan, for a caller that records a run without
// Begin, such as a test that executes a queue directly. planned must come
// from PlanRun.
func WriteAcceptedPlan(runDir string, planned PlannedRun) error {
	return state.WriteJSON(filepath.Join(runDir, AcceptedPlanFileName), newAcceptedPlan(planned))
}
