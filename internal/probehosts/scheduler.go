package probehosts

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"

	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/rounds"
	"github.com/rotari-dev/rotari/internal/schedulefile"
	"github.com/rotari-dev/rotari/internal/state"
)

// KindName is the name of scheduled host probes among the kinds of periodic
// work.
const KindName = "probe-hosts"

// ScheduleState is what is kept of one schedule: RunID is its newest round's
// run, and a round is skipped when the previous one had not ended.
type ScheduleState = periodic.Record

// due reports whether schedule's next round should be submitted at now.
func due(schedule Schedule, current ScheduleState, now time.Time) bool {
	return schedule.Enabled && current.Due(schedule.When(), now)
}

// nextRound is when schedule's next round falls due, zero while it is off.
func nextRound(schedule Schedule, current ScheduleState, now time.Time) time.Time {
	if !schedule.Enabled {
		return time.Time{}
	}
	return current.Next(schedule.When(), now)
}

// Kind is scheduled host probes as periodic work: it submits the due rounds
// of the enabled schedules of the state directories it is given. Rounds of
// one state directory are decided and submitted under the probe-hosts
// project's submit lock, so two schedulers reading it never both submit one.
type Kind struct {
	baseDirs   func() []string
	rotariPath string
	list       NodeLister
	// Logf, when set, says what a pass submitted or could not.
	Logf func(format string, args ...any)
}

// NewKind returns the scheduled host probes of the state directories baseDirs
// lists at each pass, submitted with rotariPath's add and run and listing
// nodes through list.
func NewKind(baseDirs func() []string, rotariPath string, list NodeLister) *Kind {
	return &Kind{baseDirs: baseDirs, rotariPath: rotariPath, list: list}
}

// Name implements periodic.Kind.
func (kind *Kind) Name() string { return KindName }

// Scopes implements periodic.Kind: the state directories.
func (kind *Kind) Scopes() []string { return kind.baseDirs() }

// On implements periodic.Kind. A file that cannot be read has none on, as
// none of its schedules is run.
func (kind *Kind) On(baseDir string) int {
	schedules, _, err := Load(baseDir)
	if err != nil {
		return 0
	}
	on := 0
	for _, schedule := range schedules {
		if schedule.Enabled {
			on++
		}
	}
	return on
}

func (kind *Kind) logf(format string, args ...any) {
	if kind.Logf != nil {
		kind.Logf(format, args...)
	}
}

// Pass implements periodic.Kind: it submits every due round of baseDir once.
func (kind *Kind) Pass(baseDir string, now time.Time) string {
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
	tasks := make([]rounds.Task, len(schedules))
	for index, schedule := range schedules {
		tasks[index] = rounds.Task{Name: schedule.Name, On: schedule.Enabled, When: schedule.When(), Start: func() (string, error) {
			return kind.start(baseDir, schedule, paths)
		}}
	}
	return rounds.Pass(paths, submitLockPath(paths), tasks, now)
}

// start submits a round of schedule and returns its run.
func (kind *Kind) start(baseDir string, schedule Schedule, paths state.ProjectPaths) (string, error) {
	plan, err := Prepare(schedule.Request(baseDir), kind.rotariPath, kind.list)
	if errors.Is(err, exec.ErrNotFound) {
		return "", rounds.NotHere{Err: fmt.Errorf("schedule %s is not submitted from this host, but by a rotari web on one with the %s commands: %w", schedule.Name, schedule.Executor, err)}
	}
	var round Round
	if err == nil {
		plan.Schedule, plan.Notify = schedule.Name, schedule.Notify
		round, err = submit(plan, kind.rotariPath, paths)
	}
	if err != nil {
		kind.logf("schedule %s of %s: %v", schedule.Name, baseDir, err)
		return "", err
	}
	kind.logf("schedule %s of %s started run %s on %d hosts", schedule.Name, baseDir, round.RunID, len(round.Jobs))
	return round.RunID, nil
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
	overview.Revision = schedulefile.Revision(data)
	schedules, err := Parse(data)
	if err != nil {
		overview.Problem = fmt.Sprintf("%s: %v", overview.Path, err)
		return overview
	}
	overview.OwnComments = OwnComments(data, schedules)
	states := map[string]ScheduleState{}
	paths, err := state.ResolveProjectPaths(baseDir, Project)
	if err == nil {
		states, err = rounds.Records(paths)
	}
	if err != nil {
		overview.Problem = err.Error()
	}
	for _, schedule := range schedules {
		current := states[schedule.Name]
		status := Status{Spec: schedule.Spec(), ScheduleState: current, NextRoundAt: nextRound(schedule, current, now)}
		if err == nil {
			status.Running = rounds.PreviousActive(paths, current.RunID)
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
	case schedulefile.Revision(data) != revision:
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
