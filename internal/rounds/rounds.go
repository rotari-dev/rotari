// Package rounds starts the rounds of periodic work that are runs, whatever
// fills the queue: it decides which are due under a lock, leaves one out
// while the previous has not ended, starts the run through the rotari
// binary, so every rule of its commands applies, and records what became of
// each.
package rounds

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/lease"
	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/queueops"
	"github.com/rotari-dev/rotari/internal/state"
)

// recordsFileName keeps, in the project of the rounds, when each schedule's
// rounds ran, so a restarted server does not start one early.
const recordsFileName = "schedules.json"

type recordsFile struct {
	Version   int                        `json:"version"`
	Schedules map[string]periodic.Record `json:"schedules"`
}

// Records reads what is kept of the schedules whose rounds run in a project,
// by name.
func Records(paths state.ProjectPaths) (map[string]periodic.Record, error) {
	path := filepath.Join(paths.ProjectDir, recordsFileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]periodic.Record{}, nil
	}
	if err != nil {
		return nil, err
	}
	var file recordsFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if file.Schedules == nil {
		file.Schedules = map[string]periodic.Record{}
	}
	return file.Schedules, nil
}

// SaveRecords replaces what Records reads.
func SaveRecords(paths state.ProjectPaths, records map[string]periodic.Record) error {
	data, err := json.MarshalIndent(recordsFile{Version: 1, Schedules: records}, "", "  ")
	if err != nil {
		return err
	}
	_, err = fileops.Replace(paths.ProjectDir, recordsFileName, bytes.NewReader(append(data, '\n')))
	return err
}

// PreviousActive is why the round runID has not ended, "" when it has or
// there is none.
func PreviousActive(paths state.ProjectPaths, runID string) string {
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
		return fmt.Sprintf("the previous round, run %s, was interrupted; rotari continue or unlock it in project %s", runID, paths.ProjectName)
	}
	return ""
}

// Task is a schedule whose rounds are runs.
type Task struct {
	Name string
	On   bool
	When periodic.When
	// Start starts a round and returns its run. An error that is a NotHere
	// leaves the round due, for a server on another host.
	Start func() (runID string, err error)
}

// NotHere is why a round cannot start from this host though it may from
// another: recording it as the schedule's failure would hold that one back.
type NotHere struct{ Err error }

func (problem NotHere) Error() string { return problem.Err.Error() }
func (problem NotHere) Unwrap() error { return problem.Err }

// settleGone notes in records that the schedules tasks no longer has are off,
// and says whether that changed any: one made again under such a name has not
// had its time of day since the old one did.
func settleGone(records map[string]periodic.Record, tasks []Task, now time.Time) bool {
	any := false
	for name, record := range records {
		if slices.ContainsFunc(tasks, func(task Task) bool { return task.Name == name }) {
			continue
		}
		if settled, changed := record.Settle(periodic.When{}, false, now); changed {
			records[name] = settled
			any = true
		}
	}
	return any
}

// TurnOff notes that every schedule recorded in paths' project is off. It is
// for a project whose only schedule is gone, which no Pass looks at. It waits
// up to wait for a pass that still holds lockPath.
func TurnOff(paths state.ProjectPaths, lockPath string, now time.Time, wait time.Duration) error {
	records, err := Records(paths)
	if err != nil || !settleGone(records, nil, now) {
		return err
	}
	lock, err := lease.Hold(lockPath, state.FileMode(), wait)
	if err != nil {
		return err
	}
	defer lock.Close()
	if records, err = Records(paths); err != nil || !settleGone(records, nil, now) {
		return err
	}
	return SaveRecords(paths, records)
}

// Pass starts every due round of tasks, whose rounds all run in paths'
// project, once: another server that holds lockPath is passing over them. It
// says why the tasks could not be decided or started from this host, "" when
// they could.
func Pass(paths state.ProjectPaths, lockPath string, tasks []Task, now time.Time) string {
	records, err := Records(paths)
	if err != nil {
		return err.Error()
	}
	if !settleGone(records, tasks, now) && !slices.ContainsFunc(tasks, func(task Task) bool {
		_, changed := records[task.Name].Settle(task.When, task.On, now)
		return changed || task.On && records[task.Name].Due(task.When, now)
	}) {
		return ""
	}
	if err := os.MkdirAll(paths.ProjectDir, state.DirectoryMode()); err != nil {
		return err.Error()
	}
	lock, err := lease.Hold(lockPath, state.FileMode(), 0)
	if errors.Is(err, lease.ErrHeld) {
		// Another server, or a round started by hand, is submitting; the
		// next pass decides again.
		return ""
	}
	if err != nil {
		return err.Error()
	}
	defer lock.Close()
	// Decide again under the lock: another server may have started one.
	if records, err = Records(paths); err != nil {
		return err.Error()
	}
	changed := settleGone(records, tasks, now)
	var notHere []string
	for _, task := range tasks {
		current, settled := records[task.Name].Settle(task.When, task.On, now)
		if settled {
			records[task.Name] = current
			changed = true
		}
		if !task.On || !current.Due(task.When, now) {
			continue
		}
		if reason := PreviousActive(paths, current.RunID); reason != "" {
			// The round is left out, not delayed: the next is due when it
			// would have been after this one.
			current.SkippedAt, current.Skipped = now, reason
		} else {
			runID, err := task.Start()
			if elsewhere := (NotHere{}); errors.As(err, &elsewhere) {
				notHere = append(notHere, elsewhere.Error())
				continue
			}
			if err == nil {
				current = current.Started(now, runID)
			} else {
				current.LastTriedAt, current.Error = now, err.Error()
			}
		}
		records[task.Name] = current
		changed = true
	}
	if changed {
		if err := SaveRecords(paths, records); err != nil {
			return err.Error()
		}
	}
	return strings.Join(notHere, "; ")
}

// Submission is a round to start as a run of a project.
type Submission struct {
	// RotariPath is the binary whose commands fill the queue and start it.
	RotariPath string
	Paths      state.ProjectPaths
	// Dir is where those commands run, "" for this process's directory.
	Dir string
	// Fill puts the round's jobs in the project's empty queue and returns
	// their IDs, those already in when it fails too.
	Fill func(rotari Rotari) (jobIDs []string, err error)
	// RunName, Note, and Notify are the run's, the last one's "" leaving it
	// to the notification settings.
	RunName, Note, Notify string
}

// Rotari runs a rotari command on stdin and returns its standard output.
type Rotari func(stdin []byte, args ...string) ([]byte, error)

// Location names the submission's project in a rotari command.
func (round Submission) Location() []string {
	return []string{"--basedir", round.Paths.BaseDir, "--project-name", round.Paths.ProjectName}
}

// Submit starts the round and returns its run and what the commands warned
// of. It refuses when the project's queue already holds jobs, which the run
// would also execute, and leaves none of its own queued when the round cannot
// start. The caller holds a lock that keeps rounds of the project apart.
func (round Submission) Submit() (runID string, warnings []string, err error) {
	name := round.Paths.ProjectName
	queue, err := state.LoadQueue(round.Paths.QueueFile)
	if err != nil {
		return "", nil, err
	}
	if len(queue.Commands) > 0 {
		return "", nil, fmt.Errorf("the %s project's queue in %s already holds %d jobs, which a round's run would also execute; run or reset them first (rotari reset -b %s -p %s)", name, round.Paths.BaseDir, len(queue.Commands), round.Paths.BaseDir, name)
	}
	run := func(stdin []byte, args ...string) ([]byte, error) {
		command := exec.Command(round.RotariPath, args...)
		command.Dir, command.Stdin = round.Dir, bytes.NewReader(stdin)
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		err := command.Run()
		for _, line := range strings.Split(strings.TrimSpace(stderr.String()), "\n") {
			// Jobs of a round may share a command and differ only in options,
			// such as the host a probe is pinned to, which add does not compare.
			if line != "" && err == nil && !strings.HasPrefix(line, queueops.DuplicateCommandWarning) {
				warnings = append(warnings, line)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("rotari %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
		}
		return stdout.Bytes(), nil
	}
	added, err := round.Fill(run)
	// withdraw takes the round's jobs back out of the queue after err, so
	// that they do not keep every later round from being submitted.
	withdraw := func(err error) error {
		queued, loadErr := state.LoadQueue(round.Paths.QueueFile)
		args := append(append([]string{"remove"}, round.Location()...), "--quiet")
		none := len(args)
		for _, command := range queued.Commands {
			if slices.Contains(added, command.ID) {
				args = append(args, "--job-id", command.ID)
			}
		}
		removeErr := loadErr
		if loadErr == nil && len(args) > none {
			_, removeErr = run(nil, args...)
		}
		if removeErr != nil {
			return fmt.Errorf("%w; the round's jobs may still be queued (%w): rotari reset -b %s -p %s removes them", err, removeErr, round.Paths.BaseDir, name)
		}
		return err
	}
	if err != nil {
		return "", warnings, withdraw(err)
	}
	args := append(append([]string{"run"}, round.Location()...), "--async", "--json", "--quiet", "--run-name", round.RunName, "--note", round.Note)
	if round.Notify != "" {
		args = append(args, "--notify", round.Notify)
	}
	output, err := run(nil, args...)
	if err != nil {
		return "", warnings, withdraw(err)
	}
	var started struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal(output, &started); err != nil || started.RunID == "" {
		return "", warnings, fmt.Errorf("rotari run did not report its run ID: %s", strings.TrimSpace(string(output)))
	}
	return started.RunID, warnings, nil
}
