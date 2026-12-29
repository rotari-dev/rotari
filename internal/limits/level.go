package limits

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/rotari-dev/rotari/internal/model"
)

// RecordDirName is the directory, in a level's scope directory, that holds
// the level's record.
const RecordDirName = "limits"

// Keys of a level's table, the same at every level.
const (
	// TotalKey bounds all running jobs of the level.
	TotalKey = "total"
	// BatchKey bounds each non-local executor kind without a key of its
	// own, counted per kind.
	BatchKey = "batch"
	// TagKey is the table of per-tag-key limits: tag.KEY bounds the
	// running jobs of each value of tag KEY.
	TagKey = "tag"
	// localKind is the executor kind batch does not cover.
	localKind = "local"
)

// ExecutorKinds are the executor kinds a level can bound by name.
var ExecutorKinds = []string{"local", "ssh", "slurm", "pbs", "lsf", "sge", "condor"}

// Levels are the levels above the run, from the widest scope to the
// narrowest. A run's shared limits are in this order, which is also the
// order in which a run takes the levels' locks, so two runs never wait on
// each other in opposite orders.
var Levels = []string{model.LimitLevelGlobal, model.LimitLevelBaseDir, model.LimitLevelProject}

// AllLevels are Levels and the run level.
var AllLevels = append(slices.Clone(Levels), model.LimitLevelRun)

// RecordDir is the directory where limits' level counts attempts.
func RecordDir(limits model.SharedLimits) string {
	return filepath.Join(limits.ScopeDir, RecordDirName)
}

// ExecutorLimit is the limit limits set for the running jobs of executor
// kind: its own key, or for a non-local kind the batch key; 0 is none.
func ExecutorLimit(limits map[string]int, kind string) int {
	if limit, ok := limits[kind]; ok {
		return limit
	}
	if kind != localKind {
		return limits[BatchKey]
	}
	return 0
}

// validate checks a run's shared limits: known levels, each at most once
// and in the order of Levels, each with its own absolute scope directory,
// and positive limits under known keys.
func validate(shared []model.SharedLimits) error {
	previous := -1
	records := make([]string, 0, len(shared))
	for _, limits := range shared {
		rank := slices.Index(Levels, limits.Level)
		switch {
		case rank < 0:
			return fmt.Errorf("unknown shared limit level %q; want one of %v", limits.Level, Levels)
		case rank <= previous:
			return fmt.Errorf("the %s limits (from %s) are out of order or repeated; want the levels in the order %v", limits.Level, sourcesText(limits.Sources), Levels)
		case limits.ScopeDir == "" || !filepath.IsAbs(limits.ScopeDir):
			return fmt.Errorf("the %s limits (from %s) need an absolute scope directory, not %q", limits.Level, sourcesText(limits.Sources), limits.ScopeDir)
		}
		previous = rank
		if err := validateCounts(limits); err != nil {
			return fmt.Errorf("the %s limits (from %s): %w", limits.Level, sourcesText(limits.Sources), err)
		}
		record := RecordDir(limits)
		for index, other := range records {
			if sameDir(record, other) {
				return fmt.Errorf("the %s and %s limits would share the record %s; set the limits at one of the two levels", shared[index].Level, limits.Level, record)
			}
		}
		records = append(records, record)
	}
	return nil
}

var errNoLimit = errors.New("sets no limit")

func validateCounts(limits model.SharedLimits) error {
	if limits.Total < 0 {
		return fmt.Errorf("%s %w, got %d", TotalKey, errNotPositive, limits.Total)
	}
	for key, n := range limits.Executors {
		if !slices.Contains(ExecutorKinds, key) && key != BatchKey {
			return fmt.Errorf("unknown executor kind %q; want one of %v or %s", key, ExecutorKinds, BatchKey)
		}
		if n <= 0 {
			return fmt.Errorf("%s %w, got %d", key, errNotPositive, n)
		}
	}
	for key, n := range limits.Tags {
		if !model.ValidTagKey(key) {
			return fmt.Errorf("invalid tag key %q", key)
		}
		if n <= 0 {
			return fmt.Errorf("%s.%s %w, got %d", TagKey, key, errNotPositive, n)
		}
	}
	if !hasLimit(limits) {
		return errNoLimit
	}
	return nil
}

func hasLimit(limits model.SharedLimits) bool {
	return limits.Total > 0 || len(limits.Executors) > 0 || len(limits.Tags) > 0
}

func sourcesText(sources []string) string {
	switch len(sources) {
	case 0:
		return "no config file"
	case 1:
		return sources[0]
	}
	return fmt.Sprintf("%v", sources)
}
