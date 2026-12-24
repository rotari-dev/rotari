package budget

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/usage"
)

// attempt is what a budget needs of one attempt, and one line of the record
// of deleted runs.
type attempt struct {
	Project string            `json:"project"`
	Run     string            `json:"run"`
	Job     string            `json:"job,omitempty"`
	ID      string            `json:"attempt,omitempty"`
	Tags    map[string]string `json:"tags,omitempty"`
	// Started is when it started; when it was submitted, while Pending; or
	// for a use that is not known, about when it was. Ended is zero while
	// it runs.
	Started time.Time `json:"started,omitzero"`
	Ended   time.Time `json:"ended,omitzero"`
	CPUs    *int      `json:"cpus,omitempty"`
	GPUs    *int      `json:"gpus,omitempty"`
	// Unmeasured is why its time is not known.
	Unmeasured string `json:"unmeasured,omitempty"`
	// Pending is an attempt submitted and not started; NeverRan one that
	// ended without starting, which uses nothing.
	Pending  bool `json:"-"`
	NeverRan bool `json:"never_ran,omitempty"`

	baseDir string
}

func (item attempt) key() string {
	return item.Project + "\x00" + item.Run + "\x00" + item.Job + "\x00" + item.ID
}

func (item attempt) name() string {
	if item.ID == "" {
		return fmt.Sprintf("run %s of project %s", item.Run, item.Project)
	}
	return fmt.Sprintf("attempt %s of job %s in run %s, project %s", item.ID, item.Job, item.Run, item.Project)
}

// meter reads the attempts of runs, keeping those of runs that finished.
type meter struct {
	store state.Store
	// finished are the attempts of each finished run, by its directory,
	// with its summary's identity when they were read.
	finished map[string]finishedRun
	deleted  map[string]deletedRecord
}

type finishedRun struct {
	version  string
	attempts []attempt
}

func newMeter(store state.Store) *meter {
	return &meter{store: store, finished: map[string]finishedRun{}, deleted: map[string]deletedRecord{}}
}

func fileVersion(path string) (string, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d %d", info.Size(), info.ModTime().UnixNano()), nil
}

// run reads one run's attempts as of now. Those of a run that cannot be read
// are one attempt whose use is not known.
func (meter *meter) run(baseDir, project, runID, runDir string, now time.Time) []attempt {
	version, versionErr := fileVersion(filepath.Join(runDir, "summary.json"))
	if kept, ok := meter.finished[runDir]; ok && version != "" && kept.version == version {
		return kept.attempts
	}
	attempts, err := meter.readRun(baseDir, project, runID, runDir, now)
	if err == nil {
		err = versionErr
	}
	if err != nil {
		if _, statErr := os.Stat(runDir); errors.Is(statErr, os.ErrNotExist) {
			// Deleted while it was read; the record of deleted runs has it.
			return nil
		}
		return []attempt{{baseDir: baseDir, Project: project, Run: runID, Unmeasured: err.Error()}}
	}
	if version != "" {
		meter.finished[runDir] = finishedRun{version: version, attempts: attempts}
	}
	return attempts
}

func (meter *meter) readRun(baseDir, project, runID, runDir string, now time.Time) ([]attempt, error) {
	_, runEnded, err := jobstatus.ReadRunEnd(meter.store, runDir, now)
	if err != nil {
		return nil, err
	}
	measure := jobstatus.NewRunUsage(meter.store, runDir, now)
	var attempts []attempt
	// latest is each job's newest attempt, by index: only that one can
	// still wait to start.
	latest := map[string]int{}
	err = usage.EachRunAttempt(baseDir, project, runID, runDir, func(job model.JobSpec, attemptID, attemptDir string) error {
		if previous, ok := latest[job.ID]; ok && attempts[previous].Pending {
			attempts[previous].Pending, attempts[previous].NeverRan = false, true
		}
		item := attempt{baseDir: baseDir, Project: project, Run: runID, Job: job.ID, ID: attemptID, Tags: job.Tags}
		read := jobstatus.ReadAttempt(meter.store, attemptDir)
		measured := measure.MeasureRead(attemptDir, job, read)
		switch {
		case !measured.Started:
			var intent model.SubmissionIntent
			err := meter.store.ReadJSON(filepath.Join(attemptDir, "submission_intent.json"), &intent)
			if errors.Is(err, os.ErrNotExist) {
				// Not submitted yet, or never: a job about to be is counted
				// by the journal.
				return nil
			}
			if err != nil {
				return fmt.Errorf("read the submission of attempt %s: %w", attemptID, err)
			}
			_, finalErr := os.Stat(filepath.Join(attemptDir, state.FinalResultFileName))
			if runEnded || read.Finished() || finalErr == nil {
				item.NeverRan = true
			} else {
				item.Pending = true
				if item.Started, err = time.Parse(time.RFC3339Nano, intent.IntendedAt); err != nil {
					item.Started = now
				}
			}
		case measured.Measurement == nil:
			item.Unmeasured = measured.Unmeasured
			// Without a readable start, it is counted whatever the period.
			item.Started, _ = time.Parse(time.RFC3339Nano, measured.StartedText)
		default:
			measurement := measured.Measurement
			item.Started, item.CPUs, item.GPUs = measurement.StartedAt, measurement.CPUs, measurement.GPUs
			if !measurement.Running {
				item.Ended = measurement.StartedAt.Add(time.Duration(measurement.WallSeconds * float64(time.Second)))
			}
		}
		latest[job.ID] = len(attempts)
		attempts = append(attempts, item)
		return nil
	})
	return attempts, err
}

// baseDirAttempts reads the attempts of baseDir's runs, of one project when
// project is set, with those of its deleted runs.
func (meter *meter) baseDirAttempts(baseDir, project string, now time.Time) ([]attempt, error) {
	projects := []string{project}
	if project == "" {
		var err error
		if projects, err = state.ProjectNamesOrNone(baseDir); err != nil {
			return nil, err
		}
	}
	deleted, err := meter.readDeleted(baseDir)
	if err != nil {
		return nil, err
	}
	var attempts []attempt
	for _, name := range projects {
		projectDir, err := state.SafeJoin(filepath.Join(baseDir, "projects"), name)
		if err != nil {
			return nil, err
		}
		runsDir := filepath.Join(projectDir, "runs")
		entries, err := os.ReadDir(runsDir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read the runs of project %s: %w", name, err)
		}
		for _, entry := range entries {
			if entry.IsDir() && state.IsValidPathElement(entry.Name()) {
				attempts = append(attempts, meter.run(baseDir, name, entry.Name(), filepath.Join(runsDir, entry.Name()), now)...)
			}
		}
	}
	if len(deleted) == 0 {
		return attempts, nil
	}
	// A deletion that failed after it was recorded leaves the run, or a
	// second record of it, which must not count twice.
	known := make(map[string]bool, len(attempts)+len(deleted))
	for _, item := range attempts {
		known[item.key()] = true
	}
	for _, item := range deleted {
		if (project == "" || item.Project == project) && !known[item.key()] {
			known[item.key()] = true
			attempts = append(attempts, item)
		}
	}
	return attempts, nil
}

// level reads the attempts table's level counts.
func (meter *meter) level(table Table, baseDir, project string, now time.Time) ([]attempt, error) {
	switch table.Level {
	case model.LimitLevelProject:
		return meter.baseDirAttempts(baseDir, project, now)
	case model.LimitLevelBaseDir:
		return meter.baseDirAttempts(baseDir, "", now)
	}
	registered, _, err := basedirregistry.Discover(table.scopeDir)
	if err != nil {
		return nil, err
	}
	var attempts []attempt
	var seen []os.FileInfo
	for _, dir := range append([]string{baseDir}, registered...) {
		info, err := os.Stat(dir)
		if errors.Is(err, os.ErrNotExist) {
			// A state directory removed by hand; its records went with it.
			continue
		}
		if err != nil {
			return nil, err
		}
		if containsFile(seen, info) {
			continue
		}
		seen = append(seen, info)
		found, err := meter.baseDirAttempts(dir, "", now)
		if err != nil {
			return nil, err
		}
		attempts = append(attempts, found...)
	}
	return attempts, nil
}

func containsFile(files []os.FileInfo, info os.FileInfo) bool {
	for _, file := range files {
		if os.SameFile(file, info) {
			return true
		}
	}
	return false
}

// spent is what a bound's attempts used, or why that cannot be told.
type spent struct {
	used    float64
	unknown string
}

func (limit Limit) exceeded(use spent) bool {
	return use.unknown != "" || use.used >= limit.Allowed
}

// add counts item against limit, for a table that counts from since, at now.
func (use *spent) add(limit Limit, since time.Time, item attempt, now time.Time) {
	if item.NeverRan || !item.Started.IsZero() && item.Started.Before(since) {
		return
	}
	var from time.Time
	if limit.Window > 0 {
		from = now.Add(-limit.Window)
	}
	if limit.Quantity == Attempts {
		if item.ID == "" {
			use.miss(item, "cannot be read: "+item.Unmeasured)
		} else if item.Started.IsZero() || !item.Started.Before(from) {
			use.used++
		}
		return
	}
	if item.Pending {
		return
	}
	if item.Unmeasured != "" {
		// Its end is not known, so one that started before the window may
		// have run into it.
		use.miss(item, "cannot be measured: "+item.Unmeasured)
		return
	}
	end := item.Ended
	if end.IsZero() {
		end = now
	}
	start := item.Started
	if start.Before(from) {
		start = from
	}
	if end.Before(start) {
		return
	}
	hours := end.Sub(start).Hours()
	switch limit.Quantity {
	case WallHours:
		use.used += hours
	case GPUHours:
		if item.GPUs == nil {
			use.miss(item, "recorded no GPU count; give such jobs --assume-gpus N (0 for none)")
			return
		}
		use.used += hours * float64(*item.GPUs)
	case CPUHours:
		if item.CPUs == nil {
			use.miss(item, "recorded no CPU count; give such jobs --assume-cpus N")
			return
		}
		use.used += hours * float64(*item.CPUs)
	}
}

func (use *spent) miss(item attempt, reason string) {
	if use.unknown == "" {
		use.unknown = item.name() + " " + reason
	}
}

// measure sums attempts against limit, by the value of its tag, or under ""
// without one.
func measure(limit Limit, since time.Time, attempts []attempt, now time.Time) map[string]spent {
	uses := map[string]spent{}
	if limit.Tag == "" {
		uses[""] = spent{}
	}
	for _, item := range attempts {
		value := ""
		if limit.Tag != "" {
			var tagged bool
			value, tagged = item.Tags[limit.Tag]
			if !tagged && item.ID != "" {
				continue
			}
			// A run that cannot be read may hold jobs of any value.
		}
		use := uses[value]
		use.add(limit, since, item, now)
		uses[value] = use
	}
	return uses
}

// of returns the use that bounds job, or false when limit does not apply to
// it.
func (limit Limit) of(job model.JobSpec, uses map[string]spent) (spent, string, bool) {
	if limit.Tag == "" {
		return uses[""], "", true
	}
	value, ok := job.Tags[limit.Tag]
	if !ok {
		return spent{}, "", false
	}
	use := uses[value]
	if use.unknown == "" {
		use.unknown = uses[""].unknown
	}
	return use, value, true
}
