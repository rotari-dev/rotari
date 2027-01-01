package queueschedule

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/rounds"
	"github.com/rotari-dev/rotari/internal/schedulefile"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/workflow"
)

// KindName is the name of scheduled queues among the kinds of periodic work.
const KindName = "queues"

// Kind is scheduled queues as periodic work. Each schedule is the workflow
// definition of a project, which has its records and lock.
type Kind struct {
	baseDirs   func() []string
	rotariPath string
	usable     func(executorName string) error
	// Logf, when set, says what a pass started or could not.
	Logf func(format string, args ...any)

	mu sync.Mutex
	// said is the problem last logged of each definition, by its path.
	said map[string]string
}

// NewKind returns the scheduled queues of the state directories baseDirs
// lists at each pass, run with rotariPath. usable says why this host cannot
// submit to an executor, with exec.ErrNotFound when it lacks its commands.
func NewKind(baseDirs func() []string, rotariPath string, usable func(executorName string) error) *Kind {
	return &Kind{baseDirs: baseDirs, rotariPath: rotariPath, usable: usable, said: map[string]string{}}
}

// Name implements periodic.Kind.
func (kind *Kind) Name() string { return KindName }

// Scopes implements periodic.Kind: the state directories.
func (kind *Kind) Scopes() []string { return kind.baseDirs() }

// On implements periodic.Kind.
func (kind *Kind) On(baseDir string) int {
	all, err := list(baseDir)
	if err != nil {
		return 0
	}
	on := 0
	for _, found := range all {
		if found.problem == nil && found.runs() {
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

func lockPath(paths state.ProjectPaths) string {
	return filepath.Join(paths.ProjectDir, "schedule.lock")
}

// Pass implements periodic.Kind.
func (kind *Kind) Pass(baseDir string, now time.Time) string {
	all, err := list(baseDir)
	if err != nil {
		return err.Error()
	}
	var problems []string
	if problem := former(baseDir); problem != "" {
		problems = append(problems, problem)
	}
	for _, found := range all {
		// A definition that cannot run keeps no other from it, and its row
		// on the page says why.
		kind.say(Path(found.paths), found.problem)
		if found.problem != nil {
			continue
		}
		if problem := kind.pass(found, now); problem != "" {
			problems = append(problems, problem)
		}
	}
	return strings.Join(problems, "; ")
}

// say logs a definition's problem when it appears or changes.
func (kind *Kind) say(path string, problem error) {
	text := ""
	if problem != nil {
		text = problem.Error()
	}
	kind.mu.Lock()
	changed := kind.said[path] != text
	kind.said[path] = text
	kind.mu.Unlock()
	if changed && text != "" {
		kind.logf("%s", text)
	}
}

func (kind *Kind) pass(found scheduled, now time.Time) string {
	spec, paths := found.spec, found.paths
	when, err := spec.when()
	if err != nil {
		return err.Error()
	}
	return rounds.Pass(paths, lockPath(paths), []rounds.Task{{Name: spec.Name, On: found.runs(), When: when, Start: func() (string, error) {
		runID, warnings, err := kind.start(found)
		if err == nil {
			kind.logf("schedule %s of %s started run %s", spec.Name, paths.BaseDir, runID)
			if spec.Once {
				if offErr := turnOffRan(found); offErr != nil {
					kind.logf("schedule %s of %s ran once but could not be turned off, so it runs again tomorrow: %v", spec.Name, paths.BaseDir, offErr)
				}
			}
		} else if !errors.As(err, &rounds.NotHere{}) {
			kind.logf("schedule %s of %s: %v", spec.Name, paths.BaseDir, err)
		}
		for _, warning := range warnings {
			kind.logf("schedule %s of %s: %s", spec.Name, paths.BaseDir, warning)
		}
		return runID, err
	}}}, now)
}

// turnOffRan turns off ran, a schedule to run once whose round has started. One
// deleted or made again meanwhile is left as it is: its jobs have not run.
func turnOffRan(ran scheduled) error {
	return edit(ran.paths, func() error {
		now, err := read(ran.paths)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if now.problem != nil {
			return now.problem
		}
		if !now.spec.made.Equal(ran.spec.made) {
			return nil
		}
		off := false
		now.spec.Enabled = &off
		return writeState(now.paths, now.spec)
	})
}

func (kind *Kind) start(found scheduled) (string, []string, error) {
	manifest, spec := found.jobs, found.spec
	var checked []string
	for _, job := range manifest.Jobs {
		if job.Executor == "" || slices.Contains(checked, job.Executor) {
			continue
		}
		checked = append(checked, job.Executor)
		if err := kind.usable(job.Executor); errors.Is(err, exec.ErrNotFound) {
			return "", nil, rounds.NotHere{Err: fmt.Errorf("schedule %s is not run from this host, but by a rotari web on one with the %s commands: %w", spec.Name, job.Executor, err)}
		} else if err != nil {
			return "", nil, err
		}
	}
	// The jobs are handed over as they were read, not by the file's name,
	// under which another could stand by then.
	data, err := workflow.Encode(manifest, "json")
	if err != nil {
		return "", nil, err
	}
	submission := rounds.Submission{RotariPath: kind.rotariPath, Paths: found.paths, Dir: spec.Directory, RunName: spec.Name, Note: "scheduled round of " + spec.Name}
	submission.Fill = func(rotari rounds.Rotari) ([]string, error) {
		return importJobs(rotari, data, submission.Location())
	}
	return submission.Submit()
}

// importJobs puts the jobs of a JSON manifest in the queue location names and
// returns their IDs.
func importJobs(rotari rounds.Rotari, manifest []byte, location []string) ([]string, error) {
	output, err := rotari(manifest, append(append([]string{"import", "-"}, location...), "--json")...)
	if err != nil {
		return nil, err
	}
	var plan struct {
		Jobs []struct {
			ID string `json:"id"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(output, &plan); err != nil || len(plan.Jobs) == 0 {
		return nil, fmt.Errorf("rotari import did not report its jobs: %s", strings.TrimSpace(string(output)))
	}
	ids := make([]string, len(plan.Jobs))
	for index, job := range plan.Jobs {
		ids[index] = job.ID
	}
	return ids, nil
}

// Job is what the Web UI shows of one job of a schedule.
type Job struct {
	Name     string   `json:"name,omitempty"`
	Command  []string `json:"command"`
	Executor string   `json:"executor,omitempty"`
}

// shownJobs bounds the jobs of a Status.
const shownJobs = 20

// Status is a schedule with what is recorded of it.
type Status struct {
	Spec
	periodic.Record
	// Path is the definition's file.
	Path string `json:"path"`
	// Enabled is Spec's, its default applied.
	Enabled bool `json:"enabled"`
	// Jobs are the first of the JobCount jobs, arrays and matrices as one.
	Jobs     []Job `json:"jobs"`
	JobCount int   `json:"job_count"`
	// Problem is why its definition, state, or records cannot be read; it
	// does not run then.
	Problem string `json:"problem,omitempty"`
	// NextRoundAt is when its next round falls due, zero while it is off or
	// has no jobs.
	NextRoundAt time.Time `json:"next_round_at,omitzero"`
	// Pending reports that its jobs, which may be nowhere else, are still to
	// run once.
	Pending bool `json:"pending,omitempty"`
	// Running is why its newest round has not ended.
	Running string `json:"running,omitempty"`
}

// Overview is a state directory's schedules, for the Web UI.
type Overview struct {
	Problem   string   `json:"problem,omitempty"`
	Schedules []Status `json:"schedules"`
}

// Inspect reads baseDir's schedules and what is recorded of them.
func Inspect(baseDir string, now time.Time) Overview {
	overview := Overview{Problem: former(baseDir), Schedules: []Status{}}
	all, err := list(baseDir)
	if err != nil {
		overview.Problem = err.Error()
		return overview
	}
	for _, found := range all {
		overview.Schedules = append(overview.Schedules, statusOf(found, now))
	}
	return overview
}

func statusOf(found scheduled, now time.Time) Status {
	status := Status{Spec: found.spec, Path: Path(found.paths), Enabled: found.spec.on(), Jobs: []Job{}, JobCount: len(found.jobs.Jobs)}
	for _, job := range found.jobs.Jobs[:min(len(found.jobs.Jobs), shownJobs)] {
		status.Jobs = append(status.Jobs, Job{Name: job.Name, Command: job.Command, Executor: job.Executor})
	}
	records, err := rounds.Records(found.paths)
	status.Record = records[found.spec.Name]
	if err = errors.Join(found.problem, err); err != nil {
		status.Problem = err.Error()
		return status
	}
	when, err := found.spec.when()
	if err != nil {
		status.Problem = err.Error()
		return status
	}
	if found.runs() {
		status.NextRoundAt = status.Next(when, now)
	}
	status.Pending = found.pending(status.Record)
	status.Running = rounds.PreviousActive(found.paths, status.RunID)
	return status
}

// Create schedules the queue of the project spec.From: it writes the queue
// out as the definition of the project spec.Name. The queue keeps its jobs,
// but for a schedule to run once, which takes them as a run does, so that the
// next ones can be collected there. replace allows changing the schedule of that name, which stays off when it is and spec does not say,
// unless it is or was one to run once, which is off for having run;
// one still without jobs from the same project takes them without it. An empty
// queue makes a schedule without jobs, but takes none from one that has some.
// It returns what the user should know.
func Create(baseDir string, spec Spec, replace, dropComments bool) (warnings []string, err error) {
	if err := spec.validate(); err != nil {
		return nil, err
	}
	if info, err := os.Stat(spec.Directory); err != nil {
		return nil, fmt.Errorf("invalid directory: %w", err)
	} else if !info.IsDir() {
		return nil, fmt.Errorf("invalid directory: %s is not a directory", spec.Directory)
	}
	from, err := state.ResolveProjectPaths(baseDir, spec.From)
	if err != nil {
		return nil, err
	}
	queue, err := state.LoadQueue(from.QueueFile)
	if err != nil {
		return nil, err
	}
	var manifest workflow.Manifest
	if len(queue.Commands) > 0 {
		if manifest, err = workflow.FromQueue(workflow.FlattenQueueDefaults(queue)); err != nil {
			return nil, err
		}
	} else if _, err := os.Stat(from.ProjectDir); err != nil {
		return nil, fmt.Errorf("cannot schedule the queue of project %s: %w", spec.From, err)
	}
	definition, err := workflow.EncodeDefinition(workflow.Definition{
		Version: workflow.DefinitionVersion, Directory: spec.Directory, Jobs: manifest.Jobs,
		Triggers: []workflow.Trigger{{Schedule: &workflow.Schedule{At: spec.At, Interval: spec.Interval, Once: spec.Once}}},
	}, header)
	if err != nil {
		return nil, err
	}
	paths, err := state.ResolveProjectPaths(baseDir, spec.Name)
	if err != nil {
		return nil, err
	}
	if _, err := os.Lstat(Path(paths)); errors.Is(err, os.ErrNotExist) {
		if err := unusedProject(paths); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(paths.ProjectDir, state.DirectoryMode()); err != nil {
		return nil, err
	}
	err = edit(paths, func() error {
		records, err := rounds.Records(paths)
		if err != nil {
			return err
		}
		existing, err := read(paths)
		_, stateErr := readState(paths)
		switch {
		case errors.Is(err, os.ErrNotExist):
			// An earlier schedule of the name may have left its record.
			if err := rounds.TurnOff(paths, lockPath(paths), time.Now(), lockWait); err != nil {
				return fmt.Errorf("cannot reset the record of the earlier schedule %s: %w", spec.Name, err)
			}
		case err != nil:
			return err
		case len(manifest.Jobs) == 0 && len(existing.jobs.Jobs) > 0:
			return fmt.Errorf("the queue of project %s is empty, and schedule %s has jobs, which this would remove; add jobs to the queue first, or change only the time on the Scheduled page", spec.From, spec.Name)
		case !replace && existing.problem == nil && existing.pending(records[spec.Name]):
			return fmt.Errorf("%w: schedule %s, %d in number", ErrPending, spec.Name, len(existing.jobs.Jobs))
		case !replace && !(existing.problem == nil && len(existing.jobs.Jobs) == 0 && existing.spec.From == spec.From):
			return ErrExists
		case stateErr != nil:
			// Whether it was off is not to be guessed.
			return stateErr
		case existing.data == nil:
			return existing.problem
		case !dropComments && schedulefile.OwnComments(existing.data, definition):
			return ErrOwnComments
		case spec.Enabled == nil && !spec.Once && !existing.spec.Once:
			spec.Enabled = existing.spec.Enabled
		}
		spec.made = time.Now()
		save := func() error {
			// The state goes first: a schedule to be off never appears on.
			if err := writeState(paths, spec); err != nil {
				return err
			}
			return writePrivate(paths.ProjectDir, FileName, definition)
		}
		if !spec.Once || len(queue.Commands) == 0 {
			return save()
		}
		return project.EditQueue(from, func(current *model.Queue) error {
			if !reflect.DeepEqual(*current, queue) {
				return fmt.Errorf("the queue of project %s changed meanwhile; schedule it again", spec.From)
			}
			// The jobs are saved before the queue loses them.
			if err := save(); err != nil {
				return err
			}
			current.Commands = nil
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	for _, name := range []string{"config.toml", "config.yaml", "config.yml", "config.json", "notifications.toml"} {
		if _, err := os.Stat(filepath.Join(from.ProjectDir, name)); err == nil {
			warnings = append(warnings, fmt.Sprintf("%s of project %s does not apply to the rounds, which run in project %s; copy it to %s if they need it", name, spec.From, spec.Name, paths.ProjectDir))
		}
	}
	return warnings, nil
}

// unusedProject refuses a project that holds anything but the rounds of an
// earlier schedule of its name.
func unusedProject(paths state.ProjectPaths) error {
	records, err := rounds.Records(paths)
	if err != nil {
		return err
	}
	if _, own := records[paths.ProjectName]; own {
		return nil
	}
	entries, err := os.ReadDir(paths.ProjectDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for _, entry := range entries {
		// What a schedule that never ran leaves is not a project's.
		if !slices.Contains([]string{editLockName, stateFileName, filepath.Base(lockPath(paths))}, entry.Name()) {
			return fmt.Errorf("a project %s exists already; its rounds need one of their own, so choose another name", paths.ProjectName)
		}
	}
	return nil
}

// Change is an edit of a schedule: what is nil stays. When Interval or At is
// given, it replaces both, and Once with them.
type Change struct {
	Enabled  *bool   `json:"enabled,omitempty"`
	Interval *string `json:"interval,omitempty"`
	At       *string `json:"at,omitempty"`
	Once     bool    `json:"once,omitempty"`
}

// Update changes the schedule name. Its definition is written only for
// another time, and keeps its comments.
func Update(baseDir, name string, change Change, dropComments bool) error {
	found, err := known(baseDir, name)
	if err != nil {
		return err
	}
	return edit(found.paths, func() error {
		found, err := known(baseDir, name)
		if err != nil {
			return err
		}
		if found.problem != nil {
			return found.problem
		}
		spec := found.spec
		if change.Once && change.At == nil {
			return errors.New("once needs at, the time of day to run at")
		}
		if change.Interval != nil || change.At != nil {
			spec.Interval, spec.At, spec.Once = "", "", change.Once
			if change.Interval != nil {
				spec.Interval = *change.Interval
			}
			if change.At != nil {
				spec.At = *change.At
			}
			if err := spec.check(); err != nil {
				return err
			}
			if spec.At != found.spec.At || spec.Interval != found.spec.Interval || spec.Once != found.spec.Once {
				data, err := workflow.SetSchedule(found.data, workflow.Schedule{At: spec.At, Interval: spec.Interval, Once: spec.Once})
				if err != nil {
					return err
				}
				if !dropComments && schedulefile.OwnComments(found.data, data) {
					return ErrOwnComments
				}
				if err := writePrivate(found.paths.ProjectDir, FileName, data); err != nil {
					return err
				}
			}
		}
		if change.Enabled == nil {
			return nil
		}
		spec.Enabled = change.Enabled
		return writeState(found.paths, spec)
	})
}

// Delete forgets the schedule name: its definition and state. Its project and
// runs stay.
func Delete(baseDir, name string) error {
	found, err := known(baseDir, name)
	if err != nil {
		return err
	}
	return edit(found.paths, func() error {
		// The definition goes first: without its state it would be on.
		for _, path := range []string{Path(found.paths), statePath(found.paths)} {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	})
}

// ToQueue puts the jobs of the schedule name in the empty queue of the
// project they came from, to be edited there, and returns that project.
func ToQueue(baseDir, name, rotariPath string) (projectName string, err error) {
	found, err := known(baseDir, name)
	if err != nil {
		return "", err
	}
	if found.problem != nil {
		return "", found.problem
	}
	if len(found.jobs.Jobs) == 0 {
		return "", fmt.Errorf("schedule %s has no jobs yet", name)
	}
	projectName = found.spec.From
	if projectName == "" {
		return "", fmt.Errorf("schedule %s does not say which project its jobs came from; edit them in %s", name, Path(found.paths))
	}
	data, err := workflow.Encode(found.jobs, "json")
	if err != nil {
		return "", err
	}
	command := exec.Command(rotariPath, "import", "-", "--basedir", baseDir, "--project-name", projectName, "--json")
	command.Dir, command.Stdin = baseDir, strings.NewReader(string(data))
	var problem strings.Builder
	command.Stderr = &problem
	if err := command.Run(); err != nil {
		return "", fmt.Errorf("rotari import: %w: %s", err, strings.TrimSpace(problem.String()))
	}
	return projectName, nil
}
