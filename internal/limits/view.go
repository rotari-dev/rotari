package limits

import (
	"slices"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// Snapshot is what views know of a run's shared limits: the limits the run
// had and each level's counts, read without locking the records.
type Snapshot struct {
	limits []model.SharedLimits
	counts []Counts
}

// Read counts the records of shared, the limits a run had. Once a limit is
// at its count, entries of attempts that ended are left out, as a run that
// needs a slot would prune them. Views show the existing wait reasons when
// it fails.
func Read(shared []model.SharedLimits, store state.Store) (*Snapshot, error) {
	host, err := localHost()
	if err != nil {
		return nil, err
	}
	snapshot := &Snapshot{limits: shared, counts: make([]Counts, len(shared))}
	for index, limits := range shared {
		entries, err := (&record{dir: RecordDir(limits)}).entries()
		if err != nil {
			return nil, err
		}
		counted := count(entries, limits)
		if counted.full(limits) {
			for name, entry := range entries {
				if ended(store, entry, host) {
					delete(entries, name)
				}
			}
			counted = count(entries, limits)
		}
		snapshot.counts[index] = counted
	}
	return snapshot, nil
}

// Holding returns the first of the run's shared limits, widest level
// first, that has no room for job on executor.
func (snapshot *Snapshot) Holding(executor string, job model.JobSpec) (Holding, bool) {
	if snapshot == nil {
		return Holding{}, false
	}
	for index, limits := range snapshot.limits {
		if holding, held := snapshot.counts[index].holding(limits, executor, job.Tags); held {
			return holding, true
		}
	}
	return Holding{}, false
}

// Usage is one level's limits, as its config files set them now, and the
// attempts its record counts.
type Usage struct {
	// Limits are the level's limits; Limits.Level names the level.
	Limits model.SharedLimits
	// Project is the project of the project level.
	Project string
	// Running counts the attempts the record counts that have not ended.
	Running Counts
	// Err is why the level's config or record could not be read; the other
	// fields are then partial.
	Err error
}

// Current reads the limits the config files set now for the global and
// basedir levels of baseDir, then for the project level of each of
// projects, and counts each level that has limits, leaving out entries of
// attempts that ended. A level whose config or record cannot be read has
// Err set.
func Current(baseDir string, projects []string, store state.Store) ([]Usage, error) {
	files, levels, err := locate(baseDir, "")
	if err != nil {
		return nil, err
	}
	host, hostErr := localHost()
	var usages []Usage
	merged := make(map[string]model.SharedLimits, len(Levels))
	failed := make(map[string]error)
	for _, file := range files {
		tables, path, err := readScope(file)
		if err != nil {
			// The error shows on each level the file may set.
			for _, name := range Levels {
				if slices.Contains(placement[name], file.scope) && failed[name] == nil {
					failed[name] = err
				}
			}
			continue
		}
		for _, name := range Levels {
			if table, ok := tables[name]; ok {
				table.Sources = []string{path}
				merged[name] = Merge(merged[name], table)
			}
		}
	}
	for _, item := range levels {
		usage, ok := currentLevel(item, merged[item.name], failed[item.name], store, host, hostErr)
		if ok {
			usages = append(usages, usage)
		}
	}
	for _, project := range projects {
		files, levels, err := locate(baseDir, project)
		if err != nil {
			usages = append(usages, Usage{Limits: model.SharedLimits{Level: model.LimitLevelProject}, Project: project, Err: err})
			continue
		}
		limits := merged[model.LimitLevelProject]
		tables, path, err := readScope(files[len(files)-1])
		if table, ok := tables[model.LimitLevelProject]; ok {
			table.Sources = []string{path}
			limits = Merge(limits, table)
		}
		if err == nil {
			err = failed[model.LimitLevelProject]
		}
		if usage, ok := currentLevel(levels[len(levels)-1], limits, err, store, host, hostErr); ok {
			usage.Project = project
			usages = append(usages, usage)
		}
	}
	return usages, nil
}

// readScope reads one config file that may set levels above the run, and
// returns its tables and its path; a missing file sets none.
func readScope(file scopeFile) (map[string]model.SharedLimits, string, error) {
	loaded, err := config.LoadScope(file.scope, file.dir)
	if err != nil || len(loaded.Sources) == 0 {
		return nil, "", err
	}
	path := loaded.Sources[0].Path
	tables, err := CheckFile(file.scope, path, loaded.Values)
	return tables, path, err
}

// currentLevel counts the record of item, which has limits, unless its
// config could not be read; ok is false when the level has no limits and no
// error. host is this host, or hostErr why it is unknown.
func currentLevel(item level, limits model.SharedLimits, failed error, store state.Store, host string, hostErr error) (Usage, bool) {
	limits.Level = item.name
	usage := Usage{Limits: limits, Err: failed}
	if failed != nil {
		return usage, true
	}
	if !hasLimit(limits) {
		return usage, false
	}
	if hostErr != nil {
		usage.Err = hostErr
		return usage, true
	}
	var err error
	if usage.Limits.ScopeDir, err = item.scopeDir(); err != nil {
		usage.Err = err
		return usage, true
	}
	entries, err := (&record{dir: RecordDir(usage.Limits)}).entries()
	if err != nil {
		usage.Err = err
		return usage, true
	}
	for name, entry := range entries {
		if ended(store, entry, host) {
			delete(entries, name)
		}
	}
	usage.Running = count(entries, usage.Limits)
	return usage, true
}
