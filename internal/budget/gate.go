package budget

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// refreshInterval is how long the attempts read, and the config, serve
// further checks; a scan that takes long is reused for refreshFactor times
// as long as it took.
var refreshInterval = 2 * time.Second

const refreshFactor = 20

// Gate decides whether one run's jobs may start under the budgets that
// apply to it, which it reads again as they change. It is safe for
// concurrent use.
type Gate struct {
	paths state.ProjectPaths
	runID string
	// runTable is the run's own budget, as it was when the run started.
	runTable *Table
	now      func() time.Time

	mu    sync.Mutex
	meter *meter
	// tables and levels are the budgets and the attempts each counts, as of
	// readAt, good until staleAt; err is why they could not be read.
	tables  []Table
	levels  [][]attempt
	err     error
	staleAt time.Time
	// allowed are the attempts of this run that Admit let start.
	allowed map[string]attempt
	// lockable are the records checked to enforce locks.
	lockable map[string]bool
}

// NewGate returns the gate of run runID of the project at paths, whose own
// budget is runTable, nil for none.
func NewGate(store state.Store, paths state.ProjectPaths, runID string, runTable *Table) *Gate {
	return &Gate{paths: paths, runID: runID, runTable: runTable, now: time.Now, meter: newMeter(store), allowed: map[string]attempt{}, lockable: map[string]bool{}}
}

// refresh reads the budgets and their attempts again once they are stale.
// The caller holds mu.
func (gate *Gate) refresh() {
	started := gate.now()
	if started.Before(gate.staleAt) {
		return
	}
	gate.tables, gate.levels, gate.err = gate.read(started)
	took := gate.now().Sub(started)
	gate.staleAt = gate.now().Add(max(refreshInterval, refreshFactor*took))
}

func (gate *Gate) read(now time.Time) ([]Table, [][]attempt, error) {
	tables, err := Load(gate.paths.BaseDir, gate.paths.ProjectName, nil)
	if err != nil {
		return nil, nil, err
	}
	levels := make([][]attempt, 0, len(tables)+1)
	for _, table := range tables {
		attempts, err := gate.meter.level(table, gate.paths.BaseDir, gate.paths.ProjectName, now)
		if err != nil {
			return nil, nil, err
		}
		levels = append(levels, attempts)
	}
	if gate.runTable != nil {
		tables = append(tables, *gate.runTable)
		var attempts []attempt
		if gate.runID != "" {
			runDir, err := state.SafeJoin(gate.paths.RunsDir, gate.runID)
			if err != nil {
				return nil, nil, err
			}
			attempts = gate.meter.run(gate.paths.BaseDir, gate.paths.ProjectName, gate.runID, runDir, now)
		}
		levels = append(levels, attempts)
	}
	return tables, levels, nil
}

// refusal is why table does not let job start given attempts, "" when it
// does. Only the quantities among quantities are checked.
func (table Table) refusal(job model.JobSpec, attempts []attempt, now time.Time, quantities []string) string {
	for _, limit := range table.Limits {
		if !slices.Contains(quantities, limit.Quantity) {
			continue
		}
		use, value, applies := limit.of(job, measure(limit, table.Since, attempts, now))
		if !applies || !limit.exceeded(use) {
			continue
		}
		return table.reason(limit, value, use)
	}
	return ""
}

func (table Table) reason(limit Limit, value string, use spent) string {
	name := limit.Name(table.Level, value)
	if use.unknown == "" {
		return fmt.Sprintf("%s%s is used up (%s of %s, set in %s)", model.BudgetErrorPrefix, name, AmountText(use.used), AmountText(limit.Allowed), limit.Source)
	}
	advice := ""
	if table.Level != model.LimitLevelRun {
		advice = fmt.Sprintf("; to leave out attempts that already ran, set since of the %s budget to a later time", table.Level)
	}
	return fmt.Sprintf("%s%s cannot be checked: %s%s (set in %s)", model.BudgetErrorPrefix, name, use.unknown, advice, limit.Source)
}

func unchecked(err error) string {
	return fmt.Sprintf("%scannot be checked: %v", model.BudgetErrorPrefix, err)
}

func hasQuantity(table Table, quantity string) bool {
	return slices.ContainsFunc(table.Limits, func(limit Limit) bool { return limit.Quantity == quantity })
}

// withAllowed returns attempts with those of more it does not know. A known
// attempt may have ended without ever running.
func withAllowed(attempts, more []attempt) []attempt {
	if len(more) == 0 {
		return attempts
	}
	known := make(map[string]bool, len(attempts))
	for _, item := range attempts {
		known[item.key()] = true
	}
	all := slices.Clone(attempts)
	for _, item := range more {
		if !known[item.key()] {
			known[item.key()] = true
			item.Pending = true
			all = append(all, item)
		}
	}
	return all
}

// Preview returns why each of jobs could not start now, by job ID; jobs
// that could are not in it. It records nothing.
func (gate *Gate) Preview(jobs []model.JobSpec) map[string]string {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	gate.refresh()
	refused := map[string]string{}
	now := gate.now()
	for _, job := range jobs {
		if gate.err != nil {
			refused[job.ID] = unchecked(gate.err)
			continue
		}
		for index, table := range gate.tables {
			if reason := table.refusal(job, gate.levels[index], now, Quantities); reason != "" {
				refused[job.ID] = reason
				break
			}
		}
	}
	return refused
}

// Admit lets job's attempt start and counts it, or returns why it may not. A
// budget that cannot be checked lets nothing start.
func (gate *Gate) Admit(job model.JobSpec) string {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	gate.refresh()
	if gate.err != nil {
		return unchecked(gate.err)
	}
	now := gate.now()
	item := attempt{baseDir: gate.paths.BaseDir, Project: gate.paths.ProjectName, Run: gate.runID, Job: job.ID, ID: job.AttemptID, Tags: job.Tags, Started: now}
	var journals []string
	for index, table := range gate.tables {
		attempts := gate.levels[index]
		if hasQuantity(table, Attempts) {
			more := make([]attempt, 0, len(gate.allowed))
			if table.scopeDir == "" {
				for _, own := range gate.allowed {
					more = append(more, own)
				}
			} else {
				// The levels are locked widest first, as concurrency limits
				// lock theirs, until the attempt is in every journal.
				path, unlock, err := gate.lockJournal(table.scopeDir)
				if err != nil {
					return unchecked(err)
				}
				defer unlock()
				if more, err = readLines(path); err != nil {
					return unchecked(err)
				}
				journals = append(journals, path)
			}
			attempts = withAllowed(attempts, more)
			// A coordinator that died between letting the attempt start and
			// submitting it left it counted; it does not stand in its own way.
			attempts = slices.DeleteFunc(slices.Clone(attempts), func(other attempt) bool { return other.key() == item.key() })
		}
		if reason := table.refusal(job, attempts, now, Quantities); reason != "" {
			return reason
		}
	}
	for _, path := range journals {
		if err := appendLines(path, []attempt{item}); err != nil {
			return unchecked(err)
		}
	}
	gate.allowed[item.key()] = item
	return ""
}

func (gate *Gate) lockJournal(scopeDir string) (string, func(), error) {
	if !gate.lockable[scopeDir] {
		if err := checkLocks(scopeDir); err != nil {
			return "", nil, err
		}
		gate.lockable[scopeDir] = true
	}
	dir, unlock, err := lockRecord(scopeDir)
	if err != nil {
		return "", nil, err
	}
	return filepath.Join(dir, journalFileName), unlock, nil
}

// Active reports whether a budget applies to the run now, or cannot be read.
func (gate *Gate) Active() bool {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	gate.refresh()
	return gate.err != nil || len(gate.tables) > 0
}

// Overdue returns why an attempt that was let start, and has not started,
// should no longer: an hours budget was used up, or cannot be told, since.
// An attempts budget already counts it, and a budget that cannot be read
// does not stop what is submitted.
func (gate *Gate) Overdue(job model.JobSpec) string {
	gate.mu.Lock()
	defer gate.mu.Unlock()
	gate.refresh()
	if gate.err != nil {
		return ""
	}
	now := gate.now()
	for index, table := range gate.tables {
		if reason := table.refusal(job, gate.levels[index], now, []string{GPUHours, CPUHours, WallHours}); reason != "" {
			return reason
		}
	}
	return ""
}

// Row is one bound and its use, by a tag's value for a bound per tag.
type Row struct {
	Limit Limit
	Value string
	Used  float64
	// Unknown is why the use cannot be told, which stops new starts.
	Unknown string
}

// Usage is one level's budget now and what is used of it.
type Usage struct {
	Table Table
	// Project is the project of the project level.
	Project string
	Rows    []Row
	// Err is why the budget or its use could not be read.
	Err error
}

// Current reads the budgets the config files set now for the global and
// basedir levels of baseDir and the project level of each of projects, and
// what is used of each.
func Current(store state.Store, baseDir string, projects []string) []Usage {
	meter, now := newMeter(store), time.Now()
	baseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return []Usage{{Table: Table{Level: model.LimitLevelBaseDir}, Err: err}}
	}
	var usages []Usage
	report := func(project string, only func(level string) bool) {
		tables, err := Load(baseDir, project, nil)
		if err != nil {
			level := model.LimitLevelBaseDir
			if project != "" {
				level = model.LimitLevelProject
			}
			usages = append(usages, Usage{Table: Table{Level: level}, Project: project, Err: err})
			return
		}
		for _, table := range tables {
			if !only(table.Level) {
				continue
			}
			usage := Usage{Table: table, Project: project}
			attempts, err := meter.level(table, baseDir, project, now)
			usage.Err = err
			for _, limit := range table.Limits {
				if err != nil {
					break
				}
				uses := measure(limit, table.Since, attempts, now)
				values := make([]string, 0, len(uses))
				for value := range uses {
					if limit.Tag == "" || value != "" || uses[value].unknown != "" {
						values = append(values, value)
					}
				}
				slices.SortFunc(values, strings.Compare)
				for _, value := range values {
					usage.Rows = append(usage.Rows, Row{Limit: limit, Value: value, Used: uses[value].used, Unknown: uses[value].unknown})
				}
			}
			usages = append(usages, usage)
		}
	}
	report("", func(level string) bool { return true })
	if len(usages) == 1 && usages[0].Err != nil && len(usages[0].Table.Limits) == 0 {
		// The files every project's budget reads too cannot be read.
		return usages
	}
	for _, project := range projects {
		report(project, func(level string) bool { return level == model.LimitLevelProject })
	}
	return usages
}
