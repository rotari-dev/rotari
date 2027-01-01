package queueschedule

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/rounds"
	"github.com/rotari-dev/rotari/internal/state"
)

// queueOf gives the project a queue of one job.
func queueOf(t *testing.T, baseDir, project string) {
	t.Helper()
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ProjectDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.QueueFile, []byte(`{"commands":[{"id":"j1","name":"eval","command":["python","eval.py"],"executor":"slurm"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

// definitionOf is the path of a project's definition.
func definitionOf(t *testing.T, baseDir, project string) string {
	t.Helper()
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		t.Fatal(err)
	}
	return Path(paths)
}

func value(text string) *string { return &text }

// A schedule keeps the jobs its queue had, is edited one at a time, and
// refuses names and times it could not run under.
func TestSchedulesAreMadeFromAQueueAndEdited(t *testing.T) {
	baseDir := t.TempDir()
	queueOf(t, baseDir, "exp")
	nightly := Spec{Name: "nightly", Directory: baseDir, At: "02:00", From: "exp"}
	for want, spec := range map[string]Spec{
		"give interval or at":          {Name: "x", Directory: baseDir, From: "exp"},
		"not both":                     {Name: "x", Directory: baseDir, From: "exp", At: "02:00", Interval: "6h"},
		"at least 10m":                 {Name: "x", Directory: baseDir, From: "exp", Interval: "1m"},
		"invalid name":                 {Name: "../x", Directory: baseDir, From: "exp", At: "02:00"},
		"reserved":                     {Name: "latest", Directory: baseDir, From: "exp", At: "02:00"},
		"scheduled host probes":        {Name: "probe-hosts", Directory: baseDir, From: "exp", At: "02:00"},
		"choose another name":          {Name: "exp", Directory: baseDir, From: "exp", At: "02:00"},
		"cannot schedule the queue of": {Name: "x", Directory: baseDir, From: "other", At: "02:00"},
		"want the absolute path":       {Name: "x", Directory: "work", From: "exp", At: "02:00"},
		"invalid directory: stat":      {Name: "x", Directory: baseDir + "/gone", From: "exp", At: "02:00"},
	} {
		if _, err := Create(baseDir, spec, false, false); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Create(%+v) = %v, want %q", spec, err, want)
		}
	}
	if err := os.WriteFile(filepath.Join(baseDir, "projects", "exp", "config.toml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	warnings, err := Create(baseDir, nightly, false, false)
	if err != nil || len(warnings) != 1 || !strings.Contains(warnings[0], "config.toml of project exp") {
		t.Fatalf("Create = %v, %v", warnings, err)
	}
	if _, err := Create(baseDir, nightly, false, false); !errors.Is(err, ErrExists) {
		t.Errorf("a second Create = %v, want ErrExists", err)
	}
	if info, err := os.Stat(definitionOf(t, baseDir, "nightly")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("definition = %v, %v", info, err)
	}

	now := time.Now()
	schedules := Inspect(baseDir, now).Schedules
	if len(schedules) != 1 || schedules[0].Problem != "" || !schedules[0].Enabled || schedules[0].JobCount != 1 || schedules[0].Jobs[0].Name != "eval" || !schedules[0].NextRoundAt.After(now) {
		t.Fatalf("schedules = %+v", schedules)
	}

	off := false
	if err := Update(baseDir, "nightly", Change{Enabled: &off, Interval: value("6h")}, false); err != nil {
		t.Fatal(err)
	}
	changed := Inspect(baseDir, now).Schedules[0]
	if changed.Enabled || changed.Interval != "6h" || changed.At != "" || !changed.NextRoundAt.IsZero() {
		t.Errorf("changed = %+v", changed)
	}
	if err := Update(baseDir, "nightly", Change{Interval: value("1m")}, false); err == nil {
		t.Error("an interval below the least was saved")
	}
	if err := Update(baseDir, "other", Change{}, false); !errors.Is(err, ErrUnknown) {
		t.Errorf("Update of an unknown schedule = %v", err)
	}

	// Its own comments stay when the time changes, and are dropped with the
	// jobs only when the caller agrees.
	path := definitionOf(t, baseDir, "nightly")
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append([]byte("# mine\n"), data...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Update(baseDir, "nightly", Change{At: value("04:00")}, false); err != nil {
		t.Fatal(err)
	}
	if data, _ = os.ReadFile(path); !strings.HasPrefix(string(data), "# mine\n") || !strings.Contains(string(data), "04:00") {
		t.Errorf("changed definition =\n%s", data)
	}
	if _, err := Create(baseDir, nightly, true, false); !errors.Is(err, ErrOwnComments) {
		t.Errorf("Create over a comment = %v", err)
	}
	// One that is broken is replaced under the same rules.
	broken := append([]byte("extra: 1\n"), data...)
	if err := os.WriteFile(path, broken, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(baseDir, nightly, true, false); !errors.Is(err, ErrOwnComments) {
		t.Errorf("Create over a comment of a broken definition = %v", err)
	}
	stateFile := filepath.Join(filepath.Dir(path), stateFileName)
	saved, _ := os.ReadFile(stateFile)
	if err := os.WriteFile(stateFile, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(baseDir, nightly, true, true); err == nil || !strings.Contains(err.Error(), "whether the schedule is on") {
		t.Errorf("Create over an unreadable state = %v", err)
	}
	if err := os.WriteFile(stateFile, saved, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Create(baseDir, nightly, true, true); err != nil {
		t.Fatal(err)
	}
	if again := Inspect(baseDir, now).Schedules[0]; again.Enabled || again.At != "02:00" || again.From != "exp" {
		t.Errorf("replaced = %+v, want it still off", again)
	}
	if err := Delete(baseDir, "nightly"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{FileName, stateFileName} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(path), name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s outlived its schedule: %v", name, err)
		}
	}
	if err := Delete(baseDir, "nightly"); !errors.Is(err, ErrUnknown) {
		t.Errorf("a second Delete = %v", err)
	}
	if left := Inspect(baseDir, now).Schedules; len(left) != 0 {
		t.Errorf("left = %+v", left)
	}
}

// Jobs that others could have written are not run, and a host without a
// job's executor leaves the round due, unrecorded.
func TestPassRefusesWhatItCannotTrustOrSubmit(t *testing.T) {
	baseDir := t.TempDir()
	queueOf(t, baseDir, "exp")
	if _, err := Create(baseDir, Spec{Name: "often", Directory: baseDir, Interval: "1h", From: "exp"}, false, false); err != nil {
		t.Fatal(err)
	}
	var asked []string
	kind := NewKind(func() []string { return []string{baseDir} }, filepath.Join(t.TempDir(), "no-rotari"), func(name string) error {
		asked = append(asked, name)
		return exec.ErrNotFound
	})
	now := time.Now()
	if problem := kind.Pass(baseDir, now); !strings.Contains(problem, "often is not run from this host") || !slices.Equal(asked, []string{"slurm"}) {
		t.Errorf("Pass without sbatch = %q, asked %v", problem, asked)
	}
	if status := Inspect(baseDir, now).Schedules[0]; status.Error != "" || !status.LastTriedAt.IsZero() {
		t.Errorf("a host without sbatch recorded %+v", status)
	}
	if on := kind.On(baseDir); on != 1 {
		t.Errorf("On = %d", on)
	}

	// What cannot be trusted or read runs nothing, and says why.
	path := definitionOf(t, baseDir, "often")
	stateFile := filepath.Join(filepath.Dir(path), stateFileName)
	for want, damage := range map[string]func() error{
		"cannot read the schedule's jobs":          func() error { return os.Chmod(path, 0o666) },
		"cannot read whether the schedule is on":   func() error { return os.WriteFile(stateFile, []byte("{"), 0o600) },
		"schedule is on: " + stateFile + " can be": func() error { return os.Chmod(stateFile, 0o666) },
	} {
		definition, _ := os.ReadFile(path)
		saved, _ := os.ReadFile(stateFile)
		if err := damage(); err != nil {
			t.Fatal(err)
		}
		asked = nil
		if problem := kind.Pass(baseDir, now); problem != "" || len(asked) != 0 || kind.On(baseDir) != 0 {
			t.Errorf("%s: Pass = %q, asked %v, On = %d", want, problem, asked, kind.On(baseDir))
		}
		if status := Inspect(baseDir, now).Schedules[0]; !strings.Contains(status.Problem, want) {
			t.Errorf("problem = %q, want %q", status.Problem, want)
		}
		for file, content := range map[string][]byte{path: definition, stateFile: saved} {
			if err := writePrivate(filepath.Dir(file), filepath.Base(file), content); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// A definition written by hand needs no state, and one that is broken is
// logged once and keeps no other from being passed over. The file schedules
// were in before is pointed out.
func TestPassTakesDefinitionsWrittenByHand(t *testing.T) {
	baseDir := t.TempDir()
	write := func(project, content string) {
		path := definitionOf(t, baseDir, project)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	definition := "version: 2\ndirectory: " + baseDir + "\ntriggers:\n  - schedule: {interval: 1h}\njobs:\n  - command: [\"true\"]\n    executor: slurm\n"
	write("a-broken", strings.Replace(definition, "schedule", "event", 1))
	write("hand", definition)
	write("probe-hosts", definition)
	var asked, logged []string
	kind := NewKind(func() []string { return []string{baseDir} }, "rotari", func(name string) error {
		asked = append(asked, name)
		return exec.ErrNotFound
	})
	kind.Logf = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
	kind.Pass(baseDir, time.Now())
	kind.Pass(baseDir, time.Now())
	if len(asked) != 2 || kind.On(baseDir) != 1 {
		t.Errorf("asked %v, On = %d", asked, kind.On(baseDir))
	}
	if len(logged) != 2 || !strings.Contains(logged[0], `unknown trigger "event"`) || !strings.Contains(logged[1], "scheduled host probes") {
		t.Errorf("logged = %q", logged)
	}
	overview := Inspect(baseDir, time.Now())
	if len(overview.Schedules) != 3 || overview.Schedules[0].Problem == "" || overview.Schedules[1].Problem != "" || !overview.Schedules[1].Enabled || overview.Problem != "" {
		t.Errorf("overview = %+v", overview)
	}
	if err := os.WriteFile(filepath.Join(baseDir, formerFileName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if problem := Inspect(baseDir, time.Now()).Problem; !strings.Contains(problem, "no longer read") || !strings.Contains(kind.Pass(baseDir, time.Now()), problem) {
		t.Errorf("a file left over = %q", problem)
	}
}

// A daily schedule made again under a name used before, whether the page or
// the user deleted the old one, waits for its time, and keeps the old rounds.
func TestScheduleMadeAgainWaitsForItsTime(t *testing.T) {
	now := time.Now()
	for how, remove := range map[string]func(baseDir string) error{
		"deleted":         func(baseDir string) error { return Delete(baseDir, "nightly") },
		"removed by hand": func(baseDir string) error { return os.Remove(definitionOf(t, baseDir, "nightly")) },
	} {
		baseDir := t.TempDir()
		queueOf(t, baseDir, "exp")
		spec := Spec{Name: "nightly", Directory: baseDir, At: now.Add(-time.Hour).Format("15:04"), From: "exp"}
		if _, err := Create(baseDir, spec, false, false); err != nil {
			t.Fatal(err)
		}
		paths, err := state.ResolveProjectPaths(baseDir, "nightly")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(paths.ProjectDir, 0o700); err != nil {
			t.Fatal(err)
		}
		old := periodic.Record{LastRoundAt: now.AddDate(0, 0, -7), RunID: "r1", DailyAt: spec.At, DailySince: now.AddDate(0, 0, -9)}
		if err := rounds.SaveRecords(paths, map[string]periodic.Record{"nightly": old}); err != nil {
			t.Fatal(err)
		}
		if err := remove(baseDir); err != nil {
			t.Fatal(err)
		}
		if _, err := Create(baseDir, spec, false, false); err != nil {
			t.Fatal(err)
		}
		if again := Inspect(baseDir, now).Schedules[0]; !again.NextRoundAt.After(now) || again.RunID != "r1" {
			t.Errorf("%s and made again = %+v, want its next round after %s", how, again, now)
		}
	}
}

// localQueueOf gives the project a queue of one job for this host.
func localQueueOf(t *testing.T, baseDir, project string) {
	t.Helper()
	queueOf(t, baseDir, project)
	path := filepath.Join(baseDir, "projects", project, "queue.json")
	if err := os.WriteFile(path, []byte(`{"commands":[{"id":"j1","name":"eval","command":["python","eval.py"]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

// Jobs taken to run once are pending until they ran themselves: a round of an
// earlier schedule of the name does not count, also once the new one is off.
func TestJobsToRunOncePendUnderANameUsedBefore(t *testing.T) {
	baseDir := t.TempDir()
	queueOf(t, baseDir, "exp")
	spec := Spec{Name: "tonight", Directory: baseDir, At: "22:00", Once: true, From: "exp"}
	paths, err := state.ResolveProjectPaths(baseDir, spec.Name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(baseDir, spec, false, false); err != nil {
		t.Fatal(err)
	}
	off := false
	turnOff := func() {
		t.Helper()
		if err := Update(baseDir, spec.Name, Change{Enabled: &off}, false); err != nil {
			t.Fatal(err)
		}
	}
	ran := func() {
		t.Helper()
		if err := rounds.SaveRecords(paths, map[string]periodic.Record{spec.Name: {LastRoundAt: time.Now(), RunID: "r1"}}); err != nil {
			t.Fatal(err)
		}
	}
	pending := func() bool { return Inspect(baseDir, time.Now()).Schedules[0].Pending }
	turnOff()
	if !pending() {
		t.Error("jobs that never ran are not pending")
	}
	ran()
	if pending() {
		t.Error("jobs that ran are pending")
	}

	queueOf(t, baseDir, "exp")
	if _, err := Create(baseDir, spec, true, false); err != nil {
		t.Fatal(err)
	}
	turnOff()
	if !pending() {
		t.Error("jobs under a name used before are not pending once turned off")
	}
	queueOf(t, baseDir, "exp")
	if _, err := Create(baseDir, spec, false, false); !errors.Is(err, ErrPending) {
		t.Errorf("Create over them = %v, want ErrPending", err)
	}
	ran()
	if pending() {
		t.Error("they are still pending after their round")
	}
}

// A schedule to run once that is replaced or deleted while its round starts
// does not turn off the one that took its name, whose jobs have not run.
func TestARoundTurnsOffOnlyTheScheduleItIsOf(t *testing.T) {
	for how, replace := range map[string]func(baseDir string, spec Spec) error{
		"kept": func(string, Spec) error { return nil },
		"replaced": func(baseDir string, spec Spec) error {
			_, err := Create(baseDir, spec, true, false)
			return err
		},
		"deleted": func(baseDir string, spec Spec) error { return Delete(baseDir, spec.Name) },
	} {
		t.Run(how, func(t *testing.T) {
			baseDir, bin := t.TempDir(), t.TempDir()
			localQueueOf(t, baseDir, "exp")
			now := time.Now()
			spec := Spec{Name: "tonight", Directory: baseDir, At: now.Add(-time.Minute).Format("15:04"), Once: true, From: "exp"}
			if _, err := Create(baseDir, spec, false, false); err != nil {
				t.Fatal(err)
			}
			paths, err := state.ResolveProjectPaths(baseDir, spec.Name)
			if err != nil {
				t.Fatal(err)
			}
			// As if it had been made two days ago, its time has come.
			due := periodic.Record{DailyAt: spec.At, DailySince: now.AddDate(0, 0, -2)}
			if err := rounds.SaveRecords(paths, map[string]periodic.Record{spec.Name: due}); err != nil {
				t.Fatal(err)
			}
			// The round's import waits until the schedule has been changed.
			rotari := filepath.Join(bin, "rotari")
			script := "#!/bin/sh\ncd '" + bin + "'\nif [ \"$1\" = import ]; then\n  : > importing\n  while [ ! -e go ]; do sleep 0.02; done\n  echo '{\"jobs\": [{\"id\": \"a\"}]}'\nelse\n  echo '{\"run_id\": \"r1\"}'\nfi\n"
			if err := os.WriteFile(rotari, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			kind := NewKind(func() []string { return []string{baseDir} }, rotari, func(string) error { return nil })
			var logged []string
			kind.Logf = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
			passed := make(chan string, 1)
			go func() { passed <- kind.Pass(baseDir, time.Now()) }()
			for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				if _, err := os.Stat(filepath.Join(bin, "importing")); err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("the round did not start")
				}
			}
			localQueueOf(t, baseDir, "exp")
			changeErr := replace(baseDir, spec)
			if err := os.WriteFile(filepath.Join(bin, "go"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if problem := <-passed; problem != "" || changeErr != nil {
				t.Fatalf("Pass = %q, change = %v", problem, changeErr)
			}
			if len(logged) != 1 || !strings.Contains(logged[0], "started run r1") {
				t.Errorf("logged = %q", logged)
			}
			schedules := Inspect(baseDir, time.Now()).Schedules
			if how == "deleted" {
				if len(schedules) != 0 {
					t.Errorf("schedules = %+v", schedules)
				}
				return
			}
			got := schedules[0]
			if kept := how == "kept"; got.RunID != "r1" || got.Enabled == kept || got.Pending != (how == "replaced") {
				t.Errorf("after the round = %+v", got)
			}
		})
	}
}
