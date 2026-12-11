package projectrun

import (
	"fmt"

	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

// SourcePolicy says whether a run uses the current queue or constructs its
// snapshot from a saved run. CopyIfEmpty is resolved against the queue under
// the state lock, so a concurrent queue edit cannot change the decision.
type SourcePolicy string

const (
	SourceKeepQueue   SourcePolicy = "queue"
	SourceCopyIfEmpty SourcePolicy = "copy-if-empty"
	SourceCopyRun     SourcePolicy = "copy-run"
)

// RunSource describes the input requested by `rotari run` or `retry` without
// deciding from a potentially stale queue read. An explicit run is copied;
// a selection copies the latest settled run only if the queue is empty when the
// supervisor takes its state lock; a plain run, or a selection in a project
// without a previous run, keeps the queue. Planning then rejects a queued job
// whose result the selection needs and no run records.
func RunSource(paths state.ProjectPaths, selection, requestedRunID string) (sourceRunID string, policy SourcePolicy, err error) {
	if requestedRunID != "" {
		return requestedRunID, SourceCopyRun, nil
	}
	if selection == "" {
		return "", SourceKeepQueue, nil
	}
	runID, err := project.LatestSettledRunID(paths)
	if err != nil {
		return "", SourceKeepQueue, fmt.Errorf("failed to select a settled run: %w", err)
	}
	// Keep automatic resolution automatic even when no source exists yet:
	// another run may settle before the supervisor takes the state lock.
	return runID, SourceCopyIfEmpty, nil
}
