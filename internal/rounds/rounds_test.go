package rounds

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/lease"
	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/state"
)

func projectPaths(t *testing.T) state.ProjectPaths {
	t.Helper()
	paths, err := state.ResolveProjectPaths(t.TempDir(), "nightly")
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

// A pass starts what is due once, records a failure without starting it
// again at once, leaves a round this host cannot start due and unrecorded,
// and does nothing for what is off or while another server is passing.
func TestPassStartsDueRoundsOnce(t *testing.T) {
	paths := projectPaths(t)
	lockPath := filepath.Join(paths.ProjectDir, "test.lock")
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	hourly := periodic.When{Every: time.Hour}
	started := map[string]int{}
	task := func(name string, on bool, err error) Task {
		return Task{Name: name, On: on, When: hourly, Start: func() (string, error) {
			started[name]++
			return "run-" + name, err
		}}
	}
	tasks := []Task{task("good", true, nil), task("bad", true, errors.New("no such thing")), task("off", false, nil), task("elsewhere", true, NotHere{errors.New("no sbatch here")})}

	if err := os.MkdirAll(paths.ProjectDir, 0o700); err != nil {
		t.Fatal(err)
	}
	held, err := lease.Hold(lockPath, 0o600, 0)
	if err != nil {
		t.Fatal(err)
	}
	if problem := Pass(paths, lockPath, tasks, now); problem != "" || len(started) != 0 {
		t.Fatalf("a pass beside another server = %q, started %v", problem, started)
	}
	held.Close()

	for range 2 {
		if problem := Pass(paths, lockPath, tasks, now); problem != "no sbatch here" {
			t.Errorf("problem = %q", problem)
		}
	}
	if started["good"] != 1 || started["bad"] != 1 || started["off"] != 0 || started["elsewhere"] != 2 {
		t.Errorf("started = %v", started)
	}
	records, err := Records(paths)
	if err != nil {
		t.Fatal(err)
	}
	if records["good"].RunID != "run-good" || !records["good"].LastRoundAt.Equal(now) || records["good"].Error != "" {
		t.Errorf("good = %+v", records["good"])
	}
	if records["bad"].Error != "no such thing" || records["bad"].RunID != "" {
		t.Errorf("bad = %+v", records["bad"])
	}
	if _, recorded := records["elsewhere"]; recorded {
		t.Errorf("elsewhere = %+v", records["elsewhere"])
	}
}

// fakeRotari records its arguments and fails the command failing names.
func fakeRotari(t *testing.T, failing string) (path, log string) {
	t.Helper()
	dir := t.TempDir()
	path, log = filepath.Join(dir, "rotari"), filepath.Join(dir, "log")
	script := `#!/bin/sh
echo "$*" >> '` + log + `'
[ "$1" = '` + failing + `' ] && { echo refused >&2; exit 1; }
[ "$1" = run ] && echo '{"run_id":"r1"}'
exit 0
`
	if err := os.WriteFile(path, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return path, log
}

// A round fills an empty queue and starts its run with what the schedule
// asks of it; it is refused over a person's jobs, and takes back its own
// when the run does not start.
func TestSubmitKeepsToItsOwnJobs(t *testing.T) {
	paths := projectPaths(t)
	path, log := fakeRotari(t, "")
	filled := 0
	queue := func(id string) {
		if err := os.MkdirAll(paths.ProjectDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(paths.QueueFile, []byte(`{"commands":[{"id":"`+id+`","command":["true"]}]}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	round := Submission{RotariPath: path, Paths: paths, RunName: "nightly", Note: "a round", Notify: "never", Fill: func(Rotari) ([]string, error) {
		filled++
		queue("mine")
		return []string{"mine"}, nil
	}}
	runID, warnings, err := round.Submit()
	if err != nil || runID != "r1" || len(warnings) != 0 {
		t.Fatalf("Submit = %q, %v, %v", runID, warnings, err)
	}
	ran, _ := os.ReadFile(log)
	for _, want := range []string{"run --basedir " + paths.BaseDir + " --project-name nightly", "--async", "--run-name nightly", "--note a round", "--notify never"} {
		if !strings.Contains(string(ran), want) {
			t.Errorf("commands lack %q:\n%s", want, ran)
		}
	}

	queue("theirs")
	if _, _, err := round.Submit(); err == nil || !strings.Contains(err.Error(), "already holds 1 jobs") || filled != 1 {
		t.Errorf("a round over a person's queue = %v, filled %d times", err, filled)
	}

	if err := os.Remove(paths.QueueFile); err != nil {
		t.Fatal(err)
	}
	round.RotariPath, log = fakeRotari(t, "run")
	if _, _, err := round.Submit(); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("a refused run = %v", err)
	}
	if ran, _ := os.ReadFile(log); !strings.Contains(string(ran), "remove --basedir "+paths.BaseDir+" --project-name nightly --quiet --job-id mine") {
		t.Errorf("the round's job was not taken back:\n%s", ran)
	}
}

// A schedule taken out of the file is off: made again under its name, it does
// not make up for a time of day that passed meanwhile.
func TestScheduleTakenOutIsOff(t *testing.T) {
	paths := projectPaths(t)
	lockPath := filepath.Join(paths.ProjectDir, "test.lock")
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	started := 0
	tasks := []Task{{Name: "nightly", On: true, When: periodic.When{At: "02:00"}, Start: func() (string, error) {
		started++
		return "r1", nil
	}}}
	pass := func(tasks []Task, after time.Duration, want int) {
		t.Helper()
		if problem := Pass(paths, lockPath, tasks, now.Add(after)); problem != "" || started != want {
			t.Errorf("after %s: %d rounds, %q; want %d", after, started, problem, want)
		}
	}
	day := 24 * time.Hour
	pass(tasks, 0, 0)
	pass(tasks, day, 1)
	pass(nil, day+time.Hour, 1)
	pass(tasks, 5*day, 1)
	pass(tasks, 6*day, 2)
}
