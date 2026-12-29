package projectrun

import (
	"fmt"
	"slices"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

const (
	// UnattendedLimit is how many times a run may have been continued
	// within UnattendedWindow for one more continuation that nobody asked
	// for: a host that ends every supervisor would otherwise be given a new
	// one for ever.
	UnattendedLimit  = 3
	UnattendedWindow = time.Hour
)

// AssessUnattended is AssessContinuation for a continuation of runID that no
// one asked for in particular. It attests and accepts nothing, and also
// refuses a run that was being cancelled and one continued too often.
func AssessUnattended(paths state.ProjectPaths, runID string, now time.Time) (ContinuationAssessment, error) {
	assessment, err := AssessContinuation(paths, runID, false, false)
	if err != nil || !assessment.Allowed {
		return assessment, err
	}
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return assessment, fmt.Errorf("load project state for continuation: %w", err)
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return assessment, err
	}
	context, err := state.LoadContext(state.NewStore(state.DirectoryMode(), state.FileMode()), runDir)
	if err != nil {
		return assessment, fmt.Errorf("read run context: %w", err)
	}
	recent := 0
	for _, text := range continuationTimes(context) {
		if at, err := time.Parse(time.RFC3339Nano, text); err == nil && now.Sub(at) < UnattendedWindow {
			recent++
		}
	}
	switch {
	case meta.RunPhase(runID) == "cancelling":
		assessment.Allowed, assessment.RefusalCode = false, "cancelling"
	case recent >= UnattendedLimit:
		assessment.Allowed, assessment.RefusalCode = false, "continued_often"
	}
	return assessment, nil
}

// continuationTimes are when a run was continued, as its context records
// it: a rotari before ContinuedAt recorded only the last time.
func continuationTimes(context model.RunContext) []string {
	recovery := context.Recovery
	if recovery == nil || recovery.Action != model.RunRecoveryActionContinue {
		return nil
	}
	if len(recovery.ContinuedAt) == 0 {
		return []string{recovery.At}
	}
	return slices.Clone(recovery.ContinuedAt)
}
