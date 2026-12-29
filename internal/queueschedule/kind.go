package queueschedule

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/rounds"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/workflow"
)

// KindName is the name of scheduled queues among the kinds of periodic work.
const KindName = "queues"

// Kind is scheduled queues as periodic work. Each schedule has a project, and
// so its records and lock, of its own.
type Kind struct {
	baseDirs   func() []string
	rotariPath string
	usable     func(executorName string) error
	// Logf, when set, says what a pass started or could not.
	Logf func(format string, args ...any)
}

// NewKind returns the scheduled queues of the state directories baseDirs
// lists at each pass, run with rotariPath. usable says why this host cannot
// submit to an executor, with exec.ErrNotFound when it lacks its commands.
func NewKind(baseDirs func() []string, rotariPath string, usable func(executorName string) error) *Kind {
	return &Kind{baseDirs: baseDirs, rotariPath: rotariPath, usable: usable}
}

// Name implements periodic.Kind.
func (kind *Kind) Name() string { return KindName }

// Scopes implements periodic.Kind: the state directories.
func (kind *Kind) Scopes() []string { return kind.baseDirs() }

// On implements periodic.Kind.
func (kind *Kind) On(baseDir string) int {
	specs, _, err := load(baseDir)
	if err != nil {
		return 0
	}
	on := 0
	for _, spec := range specs {
		if spec.on() {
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
	specs, _, err := load(baseDir)
	if err != nil {
		return err.Error()
	}
	var problems []string
	for _, spec := range specs {
		if problem := kind.pass(baseDir, spec, now); problem != "" {
			problems = append(problems, problem)
		}
	}
	return strings.Join(problems, "; ")
}

func (kind *Kind) pass(baseDir string, spec Spec, now time.Time) string {
	when, err := spec.when()
	if err != nil {
		return err.Error()
	}
	paths, err := state.ResolveProjectPaths(baseDir, spec.Name)
	if err != nil {
		return err.Error()
	}
	return rounds.Pass(paths, lockPath(paths), []rounds.Task{{Name: spec.Name, On: spec.on(), When: when, Start: func() (string, error) {
		runID, warnings, err := kind.start(baseDir, spec, paths)
		if err == nil {
			kind.logf("schedule %s of %s started run %s", spec.Name, baseDir, runID)
		} else if !errors.As(err, &rounds.NotHere{}) {
			kind.logf("schedule %s of %s: %v", spec.Name, baseDir, err)
		}
		for _, warning := range warnings {
			kind.logf("schedule %s of %s: %s", spec.Name, baseDir, warning)
		}
		return runID, err
	}}}, now)
}

func (kind *Kind) start(baseDir string, spec Spec, paths state.ProjectPaths) (string, []string, error) {
	manifest, err := loadJobs(baseDir, spec.Name)
	if err != nil {
		return "", nil, err
	}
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
	submission := rounds.Submission{RotariPath: kind.rotariPath, Paths: paths, Dir: spec.Directory, RunName: spec.Name, Note: "scheduled round of " + spec.Name, Notify: spec.Notify}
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
	// Enabled is Spec's, its default applied.
	Enabled bool `json:"enabled"`
	// Jobs are the first of the JobCount jobs, arrays and matrices as one.
	Jobs     []Job `json:"jobs"`
	JobCount int   `json:"job_count"`
	// Problem is why its jobs or records cannot be read.
	Problem string `json:"problem,omitempty"`
	// NextRoundAt is when its next round falls due, zero while it is off.
	NextRoundAt time.Time `json:"next_round_at,omitzero"`
	// Running is why its newest round has not ended.
	Running string `json:"running,omitempty"`
}

// Overview is a state directory's schedules, for the Web UI.
type Overview struct {
	Path      string   `json:"path"`
	Problem   string   `json:"problem,omitempty"`
	Schedules []Status `json:"schedules"`
}

// Inspect reads baseDir's schedules and what is recorded of them.
func Inspect(baseDir string, now time.Time) Overview {
	overview := Overview{Path: Path(baseDir), Schedules: []Status{}}
	specs, _, err := load(baseDir)
	if err != nil {
		overview.Problem = err.Error()
		return overview
	}
	for _, spec := range specs {
		overview.Schedules = append(overview.Schedules, statusOf(baseDir, spec, now))
	}
	return overview
}

func statusOf(baseDir string, spec Spec, now time.Time) Status {
	status := Status{Spec: spec, Enabled: spec.on(), Jobs: []Job{}}
	manifest, err := loadJobs(baseDir, spec.Name)
	if err != nil {
		status.Problem = err.Error()
	}
	status.JobCount = len(manifest.Jobs)
	for _, job := range manifest.Jobs[:min(len(manifest.Jobs), shownJobs)] {
		status.Jobs = append(status.Jobs, Job{Name: job.Name, Command: job.Command, Executor: job.Executor})
	}
	paths, err := state.ResolveProjectPaths(baseDir, spec.Name)
	var records map[string]periodic.Record
	if err == nil {
		records, err = rounds.Records(paths)
	}
	when, whenErr := spec.when()
	if err = errors.Join(err, whenErr); err != nil {
		status.Problem = err.Error()
		return status
	}
	status.Record = records[spec.Name]
	if status.Enabled {
		status.NextRoundAt = status.Next(when, now)
	}
	status.Running = rounds.PreviousActive(paths, status.RunID)
	return status
}

// Create schedules the queue of the project spec.From: it writes the queue
// out as the schedule's jobs and leaves it as it is. replace allows changing
// the schedule of that name, which stays off when it is and spec does not say.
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
	if len(queue.Commands) == 0 {
		return nil, fmt.Errorf("the queue of project %s is empty", spec.From)
	}
	manifest, err := workflow.FromQueue(workflow.FlattenQueueDefaults(queue))
	if err != nil {
		return nil, err
	}
	jobs, err := workflow.Encode(manifest, "yaml")
	if err != nil {
		return nil, err
	}
	paths, err := state.ResolveProjectPaths(baseDir, spec.Name)
	if err != nil {
		return nil, err
	}
	err = edit(baseDir, dropComments, func(specs []Spec) ([]Spec, error) {
		place := slices.IndexFunc(specs, func(other Spec) bool { return other.Name == spec.Name })
		if place >= 0 && !replace {
			return nil, ErrExists
		}
		if place < 0 {
			if err := unusedProject(paths); err != nil {
				return nil, err
			}
			// An earlier schedule of the name may have left its record.
			if err := rounds.TurnOff(paths, lockPath(paths), time.Now(), lockWait); err != nil {
				return nil, fmt.Errorf("cannot reset the record of the earlier schedule %s: %w", spec.Name, err)
			}
		}
		if err := writePrivate(filepath.Join(baseDir, jobsDir), spec.Name+".yaml", jobs); err != nil {
			return nil, err
		}
		if place < 0 {
			return append(specs, spec), nil
		}
		if spec.Enabled == nil {
			spec.Enabled = specs[place].Enabled
		}
		specs[place] = spec
		return specs, nil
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
	if _, err := os.Stat(paths.ProjectDir); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return fmt.Errorf("a project %s exists already; its rounds need one of their own, so choose another name", paths.ProjectName)
}

// Change is an edit of a schedule: what is nil stays. When Interval or At is
// given, it replaces both.
type Change struct {
	Enabled  *bool   `json:"enabled,omitempty"`
	Interval *string `json:"interval,omitempty"`
	At       *string `json:"at,omitempty"`
	Notify   *string `json:"notify,omitempty"`
}

// Update changes the schedule name.
func Update(baseDir, name string, change Change, dropComments bool) error {
	return edit(baseDir, dropComments, func(specs []Spec) ([]Spec, error) {
		place := slices.IndexFunc(specs, func(spec Spec) bool { return spec.Name == name })
		if place < 0 {
			return nil, fmt.Errorf("%w: %s", ErrUnknown, name)
		}
		spec := &specs[place]
		if change.Enabled != nil {
			spec.Enabled = change.Enabled
		}
		if change.Interval != nil || change.At != nil {
			spec.Interval, spec.At = "", ""
			if change.Interval != nil {
				spec.Interval = *change.Interval
			}
			if change.At != nil {
				spec.At = *change.At
			}
		}
		if change.Notify != nil {
			spec.Notify = *change.Notify
		}
		return specs, spec.validate()
	})
}

// Delete forgets the schedule name and its jobs. Its project and runs stay.
func Delete(baseDir, name string, dropComments bool) error {
	return edit(baseDir, dropComments, func(specs []Spec) ([]Spec, error) {
		place := slices.IndexFunc(specs, func(spec Spec) bool { return spec.Name == name })
		if place < 0 {
			return nil, fmt.Errorf("%w: %s", ErrUnknown, name)
		}
		return slices.Delete(specs, place, place+1), nil
	}, JobsPath(baseDir, name))
}

// ToQueue puts the jobs of the schedule name in the empty queue of the
// project they came from, to be edited there, and returns that project.
func ToQueue(baseDir, name, rotariPath string) (projectName string, err error) {
	specs, _, err := load(baseDir)
	if err != nil {
		return "", err
	}
	place := slices.IndexFunc(specs, func(spec Spec) bool { return spec.Name == name })
	if place < 0 {
		return "", fmt.Errorf("%w: %s", ErrUnknown, name)
	}
	projectName = specs[place].From
	if projectName == "" {
		return "", fmt.Errorf("schedule %s does not say which project its jobs came from; use rotari import %s PROJECT", name, JobsPath(baseDir, name))
	}
	manifest, err := loadJobs(baseDir, name)
	if err != nil {
		return "", err
	}
	data, err := workflow.Encode(manifest, "json")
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
