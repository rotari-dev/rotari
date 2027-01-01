// Package queueschedule runs a project's workflow definition on a schedule.
// The definition holds the jobs, written out from a queue or by hand, and
// each round imports them into the queue of the definition's project and runs
// that. It knows nothing of HTTP.
package queueschedule

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/lease"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/schedulefile"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/workflow"
)

const (
	// FileName is the workflow definition in a project's directory.
	FileName = "workflow.yaml"
	// stateFileName holds, beside it, what is not part of the definition.
	stateFileName = "workflow-state.json"
	// editLockName keeps edits of both apart.
	editLockName = "workflow.lock"
	// MinInterval bounds a schedule's interval from below.
	MinInterval = 10 * time.Minute

	maxFileSize  = 64 << 20
	maxStateSize = 1 << 20
	lockWait     = 10 * time.Second

	// formerFileName listed the schedules of a state directory in
	// development builds after v0.1.42; no release read it.
	formerFileName = "schedules.toml"
)

// scheduleName is what a schedule made here may be called: it names its
// project too.
var scheduleName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Spec is a schedule: the settings of a definition and of its state.
type Spec struct {
	// Name is the project's.
	Name     string `json:"name"`
	Enabled  *bool  `json:"enabled"`
	Interval string `json:"interval,omitempty"`
	At       string `json:"at,omitempty"`
	// Once turns the schedule off when a round has started; it needs At.
	Once bool `json:"once,omitempty"`
	// Directory is where the rounds run, as rotari run would be typed there:
	// a queue does not say where its jobs run.
	Directory string `json:"directory"`
	// From is the project whose queue was scheduled.
	From string `json:"from,omitempty"`
	// made is when Create last wrote it, zero for one written by hand. It tells
	// its rounds from those of an earlier schedule of its name.
	made time.Time
}

func (spec Spec) on() bool { return spec.Enabled == nil || *spec.Enabled }

func (spec Spec) when() (periodic.When, error) {
	if spec.At == "" && spec.Interval == "" {
		return periodic.When{}, errors.New("give interval or at")
	}
	if spec.Once && spec.At == "" {
		return periodic.When{}, errors.New("once needs at, the time of day to run at")
	}
	return schedulefile.When(spec.Interval, spec.At, 0, MinInterval)
}

// validate checks a schedule to be made here.
func (spec Spec) validate() error {
	if !scheduleName.MatchString(spec.Name) {
		return fmt.Errorf("invalid name %q: want up to 64 letters, digits, '.', '_', or '-', starting with a letter or digit", spec.Name)
	}
	if err := model.ValidateReservedName("project", spec.Name); err != nil {
		return err
	}
	if spec.From != "" && !state.IsValidPathElement(spec.From) {
		return fmt.Errorf("invalid from %q: want a project name", spec.From)
	}
	if !filepath.IsAbs(spec.Directory) {
		return fmt.Errorf("invalid directory %q: want the absolute path of the directory the jobs run in", spec.Directory)
	}
	return spec.check()
}

// check is what holds for a definition written by hand too.
func (spec Spec) check() error {
	if spec.Name == model.ProbeHostsProject {
		return fmt.Errorf("invalid name %q: the scheduled host probes run in the project of that name", spec.Name)
	}
	_, err := spec.when()
	return err
}

const header = `# What this project runs, and when. rotari web starts a run of these jobs each
# time a trigger fires, unless started with --allow-exec=false. The Web UI's
# Scheduled page changes the time here, and keeps comments.
`

// Path is the definition of a project.
func Path(paths state.ProjectPaths) string { return filepath.Join(paths.ProjectDir, FileName) }

func statePath(paths state.ProjectPaths) string {
	return filepath.Join(paths.ProjectDir, stateFileName)
}

// savedState is the state file. Without one a schedule is on.
type savedState struct {
	Version int    `json:"version"`
	Enabled *bool  `json:"enabled,omitempty"`
	From    string `json:"from,omitempty"`
	// MadeAt is Spec's made.
	MadeAt time.Time `json:"made_at,omitzero"`
}

// scheduled is a project with a definition.
type scheduled struct {
	paths state.ProjectPaths
	spec  Spec
	jobs  workflow.Manifest
	// data is the definition as written, nil when it cannot be read.
	data []byte
	// problem is why it cannot run; spec has what could be read.
	problem error
}

// runs reports whether rounds start: a schedule without jobs waits for some as
// one that is off waits to be turned on.
func (found scheduled) runs() bool { return found.spec.on() && len(found.jobs.Jobs) > 0 }

// pending reports whether the schedule holds jobs that it took out of a queue
// and that have not run: one to run once which is on, or off with no round
// since it was made. An earlier schedule of its name may have left record.
func (found scheduled) pending(record periodic.Record) bool {
	return found.spec.Once && len(found.jobs.Jobs) > 0 && (found.spec.on() || !record.LastRoundAt.After(found.spec.made))
}

// Has reports whether the project holds a schedule, readable or not.
func Has(paths state.ProjectPaths) bool {
	_, err := os.Lstat(Path(paths))
	return err == nil
}

// read reads a project's definition and state. The error satisfies
// errors.Is(err, os.ErrNotExist) for a project without one; what is wrong
// with one that exists is its problem.
func read(paths state.ProjectPaths) (scheduled, error) {
	found := scheduled{paths: paths, spec: Spec{Name: paths.ProjectName}}
	if _, err := os.Lstat(Path(paths)); err != nil {
		return found, err
	}
	saved, stateErr := readState(paths)
	found.spec.Enabled, found.spec.From, found.spec.made = saved.Enabled, saved.From, saved.MadeAt
	found.problem = errors.Join(found.readDefinition(), stateErr)
	return found, nil
}

func (found *scheduled) readDefinition() error {
	data, err := schedulefile.Read(Path(found.paths), maxFileSize)
	if err != nil {
		return fmt.Errorf("cannot read the schedule's jobs: %w", err)
	}
	found.data = data
	definition, err := workflow.DecodeDefinition(data)
	if err != nil {
		return fmt.Errorf("%s: %w", Path(found.paths), err)
	}
	trigger := definition.Triggers[0].Schedule
	found.jobs = definition.Manifest()
	found.spec.Directory = definition.Directory
	found.spec.At, found.spec.Interval, found.spec.Once = trigger.At, trigger.Interval, trigger.Once
	if err := found.spec.check(); err != nil {
		return fmt.Errorf("%s: %w", Path(found.paths), err)
	}
	return nil
}

func readState(paths state.ProjectPaths) (savedState, error) {
	data, err := schedulefile.Read(statePath(paths), maxStateSize)
	if errors.Is(err, os.ErrNotExist) {
		return savedState{}, nil
	}
	if err != nil {
		return savedState{}, fmt.Errorf("cannot read whether the schedule is on: %w", err)
	}
	var saved savedState
	if err := json.Unmarshal(data, &saved); err != nil {
		return savedState{}, fmt.Errorf("cannot read whether the schedule is on: %s: %w", statePath(paths), err)
	}
	if saved.Version != 1 {
		return savedState{}, fmt.Errorf("cannot read whether the schedule is on: %s: unsupported version %d", statePath(paths), saved.Version)
	}
	return saved, nil
}

func writeState(paths state.ProjectPaths, spec Spec) error {
	data, err := json.MarshalIndent(savedState{Version: 1, Enabled: spec.Enabled, From: spec.From, MadeAt: spec.made}, "", "  ")
	if err != nil {
		return err
	}
	return writePrivate(paths.ProjectDir, stateFileName, append(data, '\n'))
}

// list reads the definitions of baseDir's projects, in the order of their
// names.
func list(baseDir string) ([]scheduled, error) {
	names, err := state.ProjectNamesOrNone(baseDir)
	if err != nil {
		return nil, err
	}
	var all []scheduled
	for _, name := range names {
		paths, err := state.ResolveProjectPaths(baseDir, name)
		if err != nil {
			return nil, err
		}
		found, err := read(paths)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			found.problem = err
		}
		all = append(all, found)
	}
	return all, nil
}

// former says that baseDir still has the file that schedules were in, "" when
// it has not: they stopped, which should not go unnoticed.
func former(baseDir string) string {
	path := filepath.Join(baseDir, formerFileName)
	if _, err := os.Lstat(path); err != nil {
		return ""
	}
	return path + " is no longer read, so its schedules do not run: schedule each queue again (its jobs are in " + filepath.Join(baseDir, "schedules") + "), then delete the file"
}

var (
	// ErrOwnComments says a save would drop comments that the caller has
	// not agreed to drop.
	ErrOwnComments = errors.New(FileName + " holds comments that saving drops")
	// ErrExists says that a schedule of the name exists already.
	ErrExists = errors.New("a schedule of this name exists")
	// ErrPending says that the schedule of the name has jobs still to run
	// once, which are in no queue, so that replacing it loses them.
	ErrPending = errors.New("its jobs have not run yet")
	// ErrUnknown says that there is no schedule of the name.
	ErrUnknown = errors.New("no such schedule")
)

// edit does change while no other edit of the project's schedule is under
// way. The project's directory exists.
func edit(paths state.ProjectPaths, change func() error) error {
	lock, err := lease.Hold(filepath.Join(paths.ProjectDir, editLockName), 0o600, lockWait)
	if err != nil {
		return fmt.Errorf("another edit of %s is under way: %w", Path(paths), err)
	}
	defer lock.Close()
	return change()
}

// known reads the schedule name to change it, ErrUnknown when there is none.
func known(baseDir, name string) (scheduled, error) {
	paths, err := state.ResolveProjectPaths(baseDir, name)
	if err != nil {
		return scheduled{}, err
	}
	found, err := read(paths)
	if errors.Is(err, os.ErrNotExist) {
		return scheduled{}, fmt.Errorf("%w: %s", ErrUnknown, name)
	}
	return found, err
}

// writePrivate replaces a file that Read accepts.
func writePrivate(dir, name string, content []byte) error {
	path, err := fileops.Replace(dir, name, bytes.NewReader(content))
	if err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}
