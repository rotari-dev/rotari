package queueschedule

import (
	"errors"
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

func value(text string) *string { return &text }

// A schedule keeps the jobs its queue had, is edited one at a time, and
// refuses names and times it could not run under.
func TestSchedulesAreMadeFromAQueueAndEdited(t *testing.T) {
	baseDir := t.TempDir()
	queueOf(t, baseDir, "exp")
	nightly := Spec{Name: "nightly", Directory: baseDir, At: "02:00", From: "exp"}
	for want, spec := range map[string]Spec{
		"give interval or at":         {Name: "x", Directory: baseDir, From: "exp"},
		"not both":                    {Name: "x", Directory: baseDir, From: "exp", At: "02:00", Interval: "6h"},
		"at least 10m":                {Name: "x", Directory: baseDir, From: "exp", Interval: "1m"},
		"invalid name":                {Name: "../x", Directory: baseDir, From: "exp", At: "02:00"},
		"reserved":                    {Name: "latest", Directory: baseDir, From: "exp", At: "02:00"},
		"scheduled host probes":       {Name: "probe-hosts", Directory: baseDir, From: "exp", At: "02:00"},
		"choose another name":         {Name: "exp", Directory: baseDir, From: "exp", At: "02:00"},
		"queue of project other is e": {Name: "x", Directory: baseDir, From: "other", At: "02:00"},
		"notify":                      {Name: "x", Directory: baseDir, From: "exp", At: "02:00", Notify: "sometimes"},
		"want the absolute path":      {Name: "x", Directory: "work", From: "exp", At: "02:00"},
		"invalid directory: stat":     {Name: "x", Directory: baseDir + "/gone", From: "exp", At: "02:00"},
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
	if info, err := os.Stat(JobsPath(baseDir, "nightly")); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("jobs file = %v, %v", info, err)
	}

	now := time.Now()
	schedules := Inspect(baseDir, now).Schedules
	if len(schedules) != 1 || schedules[0].Problem != "" || !schedules[0].Enabled || schedules[0].JobCount != 1 || schedules[0].Jobs[0].Name != "eval" || !schedules[0].NextRoundAt.After(now) {
		t.Fatalf("schedules = %+v", schedules)
	}

	off := false
	if err := Update(baseDir, "nightly", Change{Enabled: &off, Interval: value("6h"), Notify: value("never")}, false); err != nil {
		t.Fatal(err)
	}
	changed := Inspect(baseDir, now).Schedules[0]
	if changed.Enabled || changed.Interval != "6h" || changed.At != "" || changed.Notify != "never" || !changed.NextRoundAt.IsZero() {
		t.Errorf("changed = %+v", changed)
	}
	if err := Update(baseDir, "nightly", Change{Interval: value("1m")}, false); err == nil {
		t.Error("an interval below the least was saved")
	}
	if err := Update(baseDir, "other", Change{}, false); !errors.Is(err, ErrUnknown) {
		t.Errorf("Update of an unknown schedule = %v", err)
	}

	data, _ := os.ReadFile(Path(baseDir))
	if err := os.WriteFile(Path(baseDir), append([]byte("# mine\n"), data...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Delete(baseDir, "nightly", false); !errors.Is(err, ErrOwnComments) {
		t.Errorf("Delete over a comment = %v", err)
	}
	if _, err := os.Stat(JobsPath(baseDir, "nightly")); err != nil {
		t.Errorf("a refused Delete removed the jobs: %v", err)
	}
	if err := Delete(baseDir, "nightly", true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(JobsPath(baseDir, "nightly")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the jobs outlived their schedule: %v", err)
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

	if err := os.Chmod(JobsPath(baseDir, "often"), 0o666); err != nil {
		t.Fatal(err)
	}
	kind.Pass(baseDir, now)
	if status := Inspect(baseDir, now).Schedules[0]; !strings.Contains(status.Error, "cannot read the schedule's jobs") || status.Problem == "" {
		t.Errorf("jobs others may write = %+v", status)
	}
}

// A daily schedule made again under a name used before, whether the page or
// the user deleted the old one, waits for its time, and keeps the old rounds.
func TestScheduleMadeAgainWaitsForItsTime(t *testing.T) {
	now := time.Now()
	for how, remove := range map[string]func(baseDir string) error{
		"deleted":         func(baseDir string) error { return Delete(baseDir, "nightly", false) },
		"removed by hand": func(baseDir string) error { return os.Remove(Path(baseDir)) },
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
