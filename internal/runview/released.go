package runview

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
	"github.com/rotari-dev/rotari/internal/state"
)

// ReleasedRun describes an incomplete run: one that ended without a summary,
// usually because `unlock` released it after its coordinator stopped. Its
// lifecycle alone does not say whether work was left behind.
type ReleasedRun struct {
	// ReleasedAt and AssumeStopped come from the run's recovery record;
	// ReleasedAt is empty when the run has none.
	ReleasedAt    string `json:"released_at,omitempty"`
	AssumeStopped bool   `json:"assume_stopped,omitempty"`
	// Counts resolves the run's jobs through the shared status chain.
	Counts runlineage.Counts `json:"counts"`
	// RetriedBy lists the later runs of the project that took jobs from this
	// one, oldest first.
	RetriedBy []string `json:"retried_by"`
}

// LoadReleased reads what an incomplete run left behind. It probes no
// executors.
func LoadReleased(paths state.ProjectPaths, runID string) (*ReleasedRun, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return nil, err
	}
	store := state.NewStore(state.DirectoryMode(), state.FileMode())
	released := &ReleasedRun{RetriedBy: []string{}}
	record, err := state.LoadContext(store, runDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read run %s recovery record: %w", runID, err)
	}
	if recovery := record.Recovery; recovery != nil && recovery.Action == "release" {
		released.ReleasedAt, released.AssumeStopped = recovery.At, recovery.AssumeStopped
	}
	// A run that stopped before it recorded its jobs has no commands.json:
	// it left no jobs.
	run, err := LoadRun(paths, runID, store)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		released.Counts = runlineage.Summarize(run)
	}
	if released.RetriedBy, err = laterRunsTakingFrom(paths, store, runID); err != nil {
		return nil, err
	}
	return released, nil
}

// laterRunsTakingFrom lists the project's runs after runID whose commands
// record a job taken from it (model.JobOrigin), as a retry of it does.
func laterRunsTakingFrom(paths state.ProjectPaths, store state.Store, runID string) ([]string, error) {
	runIDs, err := state.RunsNewestFirst(paths)
	if err != nil {
		return nil, err
	}
	later := []string{}
	for index := len(runIDs) - 1; index >= 0; index-- {
		candidate := runIDs[index]
		if candidate <= runID {
			continue
		}
		var commands struct {
			Commands []struct {
				Origin *model.JobOrigin `json:"origin"`
			} `json:"commands"`
		}
		path := filepath.Join(paths.RunsDir, candidate, "commands.json")
		if err := store.ReadJSON(path, &commands); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return nil, fmt.Errorf("read run %s commands: %w", candidate, err)
		}
		for _, command := range commands.Commands {
			if command.Origin != nil && command.Origin.RunID == runID {
				later = append(later, candidate)
				break
			}
		}
	}
	return later, nil
}

// Label says, for the lifecycle column, what the run left: "released, retried
// by RUN" once a later run took its jobs, otherwise how many are unfinished.
func (released ReleasedRun) Label() string {
	parts := []string{"no summary"}
	if released.ReleasedAt != "" {
		parts[0] = "released"
	}
	switch {
	case len(released.RetriedBy) > 0:
		retried := "retried by " + released.RetriedBy[0]
		if more := len(released.RetriedBy) - 1; more > 0 {
			retried += fmt.Sprintf(" and %d later run(s)", more)
		}
		parts = append(parts, retried)
	case released.Counts.Jobs == 0:
		parts = append(parts, "no jobs recorded")
	case released.Counts.Unfinished > 0:
		parts = append(parts, fmt.Sprintf("%d of %d jobs unfinished", released.Counts.Unfinished, released.Counts.Jobs))
	}
	return strings.Join(parts, ", ")
}
