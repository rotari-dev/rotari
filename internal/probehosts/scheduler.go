package probehosts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/lease"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

// stateFileName keeps, in the probe-hosts project, when each schedule's
// rounds ran, so a restarted server does not start one early.
const stateFileName = "schedules.json"

// RetryAfterError is how soon a schedule whose round could not be started
// tries again, however long its interval.
const RetryAfterError = MinInterval

// TickInterval is how often the scheduler looks for due rounds.
const TickInterval = time.Minute

// ScheduleState is what the scheduler keeps of one schedule.
type ScheduleState struct {
	// LastRoundAt is when its newest round was submitted, RunID that
	// round's run.
	LastRoundAt time.Time `json:"last_round_at,omitzero"`
	RunID       string    `json:"run_id,omitempty"`
	// LastTriedAt and Error are the newest attempt that could not submit a
	// round and why; cleared by a round that is submitted.
	LastTriedAt time.Time `json:"last_tried_at,omitzero"`
	Error       string    `json:"error,omitempty"`
	// SkippedAt and Skipped are the newest due round left out because the
	// previous one had not ended; the next falls due an interval after it,
	// as after a round. Cleared by a round that is submitted.
	SkippedAt time.Time `json:"skipped_at,omitzero"`
	Skipped   string    `json:"skipped,omitempty"`
}

type stateFile struct {
	Version   int                      `json:"version"`
	Schedules map[string]ScheduleState `json:"schedules"`
}

func loadStates(paths state.ProjectPaths) (map[string]ScheduleState, error) {
	data, err := os.ReadFile(filepath.Join(paths.ProjectDir, stateFileName))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]ScheduleState{}, nil
	}
	if err != nil {
		return nil, err
	}
	var file stateFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Join(paths.ProjectDir, stateFileName), err)
	}
	if file.Schedules == nil {
		file.Schedules = map[string]ScheduleState{}
	}
	return file.Schedules, nil
}

func saveStates(paths state.ProjectPaths, states map[string]ScheduleState) error {
	data, err := json.MarshalIndent(stateFile{Version: 1, Schedules: states}, "", "  ")
	if err != nil {
		return err
	}
	_, err = fileops.Replace(paths.ProjectDir, stateFileName, bytes.NewReader(append(data, '\n')))
	return err
}

// due reports whether schedule's next round should be submitted at now.
func due(schedule Schedule, current ScheduleState, now time.Time) bool {
	if !schedule.Enabled {
		return false
	}
	if current.Error != "" && now.Sub(current.LastTriedAt) < RetryAfterError {
		return false
	}
	last := current.last()
	return last.IsZero() || !now.Before(last.Add(schedule.Interval))
}

// last is when the schedule's newest round was submitted or left out.
func (current ScheduleState) last() time.Time {
	if current.SkippedAt.After(current.LastRoundAt) {
		return current.SkippedAt
	}
	return current.LastRoundAt
}

// nextRound is when schedule's next round falls due, zero while it is off.
func nextRound(schedule Schedule, current ScheduleState, now time.Time) time.Time {
	if !schedule.Enabled {
		return time.Time{}
	}
	next := now
	if last := current.last(); !last.IsZero() {
		next = last.Add(schedule.Interval)
	}
	if current.Error != "" {
		if retry := current.LastTriedAt.Add(RetryAfterError); retry.After(next) {
			next = retry
		}
	}
	if next.Before(now) {
		next = now
	}
	return next
}

// previousActive is why the round runID has not ended, "" when it has or
// there is none.
func previousActive(paths state.ProjectPaths, runID string) string {
	if runID == "" {
		return ""
	}
	phase, err := project.RunPhaseOf(paths, runID)
	switch {
	case err != nil:
		return ""
	case phase == project.RunPhaseRunning:
		return fmt.Sprintf("the previous round, run %s, is still running", runID)
	case phase == project.RunPhaseInterrupted:
		return fmt.Sprintf("the previous round, run %s, was interrupted; rotari continue or unlock it in project %s", runID, Project)
	}
	return ""
}

// Scheduler submits the due rounds of the enabled schedules of the state
// directories it is given, as rotari web --allow-exec runs it. Rounds
// of one state directory are decided and submitted under the probe-hosts
// project's submit lock, so two servers reading it never both submit one.
type Scheduler struct {
	baseDirs   func() []string
	rotariPath string
	list       NodeLister
	now        func() time.Time
	// Logf, when set, says what a pass submitted or could not.
	Logf func(format string, args ...any)
	mu   sync.Mutex
	// problems are, per state directory, why its schedules could not be
	// read, decided, or submitted from this host at the last pass.
	problems map[string]string
}

// NewScheduler returns a scheduler of the state directories baseDirs
// lists at each pass, submitting with rotariPath's add and run and listing
// nodes through list.
func NewScheduler(baseDirs func() []string, rotariPath string, list NodeLister) *Scheduler {
	return &Scheduler{baseDirs: baseDirs, rotariPath: rotariPath, list: list, now: time.Now, problems: map[string]string{}}
}

// Run passes over the state directories now and every TickInterval until
// ctx ends.
func (scheduler *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(TickInterval)
	defer ticker.Stop()
	for {
		scheduler.Pass()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Pass submits every due round of every state directory once.
func (scheduler *Scheduler) Pass() {
	for _, baseDir := range scheduler.baseDirs() {
		problem := scheduler.pass(baseDir)
		scheduler.mu.Lock()
		if problem == "" {
			delete(scheduler.problems, baseDir)
		} else {
			scheduler.problems[baseDir] = problem
		}
		scheduler.mu.Unlock()
	}
}

func (scheduler *Scheduler) logf(format string, args ...any) {
	if scheduler.Logf != nil {
		scheduler.Logf(format, args...)
	}
}

// Problem is why baseDir's schedules could not be read, decided, or
// submitted from this host at the last pass, "" when they could.
func (scheduler *Scheduler) Problem(baseDir string) string {
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	return scheduler.problems[baseDir]
}

func (scheduler *Scheduler) pass(baseDir string) string {
	schedules, _, err := Load(baseDir)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		return err.Error()
	}
	paths, err := state.ResolveProjectPaths(baseDir, Project)
	if err != nil {
		return err.Error()
	}
	now := scheduler.now()
	states, err := loadStates(paths)
	if err != nil {
		return err.Error()
	}
	anyDue := false
	for _, schedule := range schedules {
		anyDue = anyDue || due(schedule, states[schedule.Name], now)
	}
	if !anyDue {
		return ""
	}
	if err := os.MkdirAll(paths.ProjectDir, state.DirectoryMode()); err != nil {
		return err.Error()
	}
	lock, err := holdSubmitLock(paths, 0)
	if errors.Is(err, lease.ErrHeld) {
		// Another server, or a round started by hand, is submitting; the
		// next pass decides again.
		return ""
	}
	if err != nil {
		return err.Error()
	}
	defer lock.Close()
	// Decide again under the lock: another server may have submitted.
	if states, err = loadStates(paths); err != nil {
		return err.Error()
	}
	changed := false
	var notHere []string
	for _, schedule := range schedules {
		current := states[schedule.Name]
		if !due(schedule, current, now) {
			continue
		}
		if reason := previousActive(paths, current.RunID); reason != "" {
			// The round is left out, not delayed: the next is due an
			// interval after this one would have started.
			current.SkippedAt, current.Skipped = now, reason
			states[schedule.Name] = current
			changed = true
			continue
		}
		plan, err := Prepare(schedule.Request(baseDir), scheduler.rotariPath, scheduler.list)
		if errors.Is(err, exec.ErrNotFound) {
			// This host lacks the scheduler's commands. Recording that as the
			// schedule's failure would hold back a server on a host that has
			// them, so the round stays due and only this server says why.
			notHere = append(notHere, fmt.Sprintf("schedule %s is not submitted from this host, but by a rotari web on one with the %s commands: %v", schedule.Name, schedule.Executor, err))
			continue
		}
		if err == nil {
			plan.Schedule = schedule.Name
			var round Round
			round, err = submit(plan, scheduler.rotariPath, paths)
			if err == nil {
				current = ScheduleState{LastRoundAt: now, RunID: round.RunID}
				scheduler.logf("schedule %s of %s started run %s on %d hosts", schedule.Name, baseDir, round.RunID, len(round.Jobs))
			} else if round.RunID != "" {
				current.RunID = round.RunID
			}
		}
		if err != nil {
			current.LastTriedAt, current.Error = now, err.Error()
			scheduler.logf("schedule %s of %s: %v", schedule.Name, baseDir, err)
		}
		states[schedule.Name] = current
		changed = true
	}
	if changed {
		if err := saveStates(paths, states); err != nil {
			return err.Error()
		}
	}
	return strings.Join(notHere, "; ")
}

// Status is a schedule with what the scheduler keeps of it.
type Status struct {
	Spec
	ScheduleState
	// NextRoundAt is when its next round falls due, zero while it is off.
	NextRoundAt time.Time `json:"next_round_at,omitzero"`
	// Running reports that its newest round has not ended.
	Running string `json:"running,omitempty"`
}

// Overview is a state directory's schedules file and its schedules' status,
// for the Web UI.
type Overview struct {
	Path   string `json:"path"`
	Exists bool   `json:"exists"`
	// Revision is the file's content hash, which a save must name.
	Revision string `json:"revision,omitempty"`
	// OwnComments reports comments a save would drop.
	OwnComments bool `json:"own_comments,omitempty"`
	// Problem is why the file or the scheduler's records cannot be read.
	Problem   string   `json:"problem,omitempty"`
	Schedules []Status `json:"schedules"`
}

// Revision is the content hash a save of data must name.
func Revision(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// Inspect reads baseDir's schedules file and its schedules' records at now.
func Inspect(baseDir string, now time.Time) Overview {
	overview := Overview{Path: Path(baseDir), Schedules: []Status{}}
	data, err := ReadFile(baseDir)
	if errors.Is(err, os.ErrNotExist) {
		return overview
	}
	overview.Exists = true
	if err != nil {
		overview.Problem = err.Error()
		return overview
	}
	overview.Revision = Revision(data)
	schedules, err := Parse(data)
	if err != nil {
		overview.Problem = fmt.Sprintf("%s: %v", overview.Path, err)
		return overview
	}
	overview.OwnComments = OwnComments(data, schedules)
	states := map[string]ScheduleState{}
	paths, err := state.ResolveProjectPaths(baseDir, Project)
	if err == nil {
		states, err = loadStates(paths)
	}
	if err != nil {
		overview.Problem = err.Error()
	}
	for _, schedule := range schedules {
		current := states[schedule.Name]
		status := Status{Spec: schedule.Spec(), ScheduleState: current, NextRoundAt: nextRound(schedule, current, now)}
		if err == nil {
			status.Running = previousActive(paths, current.RunID)
		}
		overview.Schedules = append(overview.Schedules, status)
	}
	return overview
}

// ErrChanged says the file changed since the revision a save names.
var ErrChanged = errors.New("probe-hosts.toml changed since it was read")

// ErrOwnComments says a save would drop comments that the caller has not
// agreed to drop.
var ErrOwnComments = errors.New("probe-hosts.toml holds comments that saving drops")

// SaveSpecs replaces baseDir's schedules with specs when the file is still
// at revision ("" for a file that does not exist yet) and, when it holds
// comments of its own, only if dropComments.
func SaveSpecs(baseDir, revision string, specs []Spec, dropComments bool) error {
	schedules, err := FromSpecs(specs)
	if err != nil {
		return err
	}
	data, err := ReadFile(baseDir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if revision != "" {
			return fmt.Errorf("%w: it no longer exists", ErrChanged)
		}
	case err != nil:
		return err
	case Revision(data) != revision:
		return ErrChanged
	default:
		if existing, parseErr := Parse(data); parseErr == nil && !dropComments && OwnComments(data, existing) {
			return ErrOwnComments
		} else if parseErr != nil && !dropComments && bytes.Contains(data, []byte("#")) {
			return ErrOwnComments
		}
	}
	return Save(baseDir, schedules)
}
