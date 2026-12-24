package budget

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

func parseText(t *testing.T, text string) map[string]Table {
	t.Helper()
	values, err := config.Parse("config.toml", []byte(text))
	if err != nil {
		t.Fatal(err)
	}
	tables, err := ParseSection(values[Section], "file")
	if err != nil {
		t.Fatal(err)
	}
	return tables
}

// The nearer file replaces only the bounds it sets, whatever unit it writes a
// window in.
func TestMergeReplacesBoundByBound(t *testing.T) {
	lower := parseText(t, "[budget.project]\ngpu_hours = 10\nattempts = 5\nsince = \"2026-01-01\"\n[budget.project.per.\"7d\"]\ngpu_hours = 3\n")["project"]
	higher := parseText(t, "[budget.project.per.\"168h\"]\ngpu_hours = 4.5\n[budget.project.tag.idea]\ngpu_hours = 2\n")["project"]
	merged := merge(lower, higher)
	got := map[string]float64{}
	for _, limit := range merged.Limits {
		got[limit.Name("project", "x")] = limit.Allowed
	}
	want := map[string]float64{"project gpu_hours": 10, "project attempts": 5, "project gpu_hours in 7d": 4.5, "project gpu_hours for idea=x": 2}
	if len(got) != len(want) || merged.Since.IsZero() {
		t.Fatalf("merged = %v since %v, want %v", got, merged.Since, want)
	}
	for name, allowed := range want {
		if got[name] != allowed {
			t.Errorf("%s = %v, want %v", name, got[name], allowed)
		}
	}
}

func TestMeasureCountsWhatFallsInThePeriod(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	ago := func(hours float64) time.Time { return now.Add(-time.Duration(hours * float64(time.Hour))) }
	two, zero := 2, 0
	attempts := []attempt{
		{Run: "r", Job: "over the edge", ID: "1", Started: ago(30), Ended: ago(20), GPUs: &two},
		{Run: "r", Job: "running", ID: "2", Started: ago(1), GPUs: &two},
		{Run: "r", Job: "no gpu", ID: "3", Started: ago(5), Ended: ago(4), GPUs: &zero},
		{Run: "r", Job: "pending", ID: "4", Started: ago(1), Pending: true},
		{Run: "r", Job: "never ran", ID: "5", NeverRan: true},
		{Run: "r", Job: "long ago", ID: "6", Started: ago(100), Ended: ago(90)},
	}
	for _, test := range []struct {
		name    string
		limit   Limit
		since   time.Time
		used    float64
		unknown bool
	}{
		{"window takes the part inside it", Limit{Quantity: GPUHours, Window: 24 * time.Hour}, time.Time{}, 2*4 + 2*1, false},
		{"an unknown count in the period", Limit{Quantity: GPUHours}, time.Time{}, 2*10 + 2*1, true},
		{"since leaves the unknown out", Limit{Quantity: GPUHours}, ago(50), 2*10 + 2*1, false},
		{"wall time needs no count", Limit{Quantity: WallHours}, time.Time{}, 10 + 1 + 1 + 10, false},
		{"attempts count those pending", Limit{Quantity: Attempts}, time.Time{}, 5, false},
		{"attempts in a window", Limit{Quantity: Attempts, Window: 24 * time.Hour}, time.Time{}, 3, false},
	} {
		use := measure(test.limit, test.since, attempts, now)[""]
		if diff := use.used - test.used; diff > 1e-9 || diff < -1e-9 || (use.unknown != "") != test.unknown {
			t.Errorf("%s: %+v, want %v used, unknown %t", test.name, use, test.used, test.unknown)
		}
	}
}

// A run that cannot be read may hold any tag's jobs, so it stops each value.
func TestUnreadableRunStopsEveryTagValue(t *testing.T) {
	table := Table{Level: "project", Limits: []Limit{{Quantity: Attempts, Allowed: 10, Tag: "idea"}}}
	attempts := []attempt{{Project: "p", Run: "broken", Unmeasured: "bad JSON"}}
	job := model.JobSpec{ID: "j", Tags: map[string]string{"idea": "x"}}
	if reason := table.refusal(job, attempts, time.Now(), Quantities); !strings.Contains(reason, "run broken of project p cannot be read: bad JSON") {
		t.Errorf("reason = %q", reason)
	}
	if reason := table.refusal(model.JobSpec{ID: "j"}, attempts, time.Now(), Quantities); reason != "" {
		t.Errorf("a job without the tag is refused: %q", reason)
	}
}

// An unfinished last line, as an interrupted write leaves, is not read and
// is replaced by the next write; any other bad line is an error.
func TestRecordSurvivesAnInterruptedWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "record.jsonl")
	if err := appendLines(path, []attempt{{Run: "a", Job: "1"}}); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(`{"run":"torn` + strings.Repeat("x", 9000)); err != nil {
		t.Fatal(err)
	}
	file.Close()
	if lines, err := readLines(path); err != nil || len(lines) != 1 {
		t.Fatalf("read %v, %v; want the one whole line", lines, err)
	}
	if err := appendLines(path, []attempt{{Run: "b", Job: "2"}}); err != nil {
		t.Fatal(err)
	}
	if lines, err := readLines(path); err != nil || len(lines) != 2 || lines[1].Run != "b" {
		t.Fatalf("read %v, %v; want both whole lines", lines, err)
	}
	if err := os.WriteFile(path, []byte("bad\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readLines(path); err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Fatalf("a bad line reads as %v", err)
	}
}

// A budget that becomes unreadable while a run is active starts nothing more
// and does not stop what is submitted.
func TestGateRefusesWhenTheBudgetCannotBeRead(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	base := t.TempDir()
	paths, err := state.ResolveProjectPaths(base, "p")
	if err != nil {
		t.Fatal(err)
	}
	gate := NewGate(state.NewStore(0o700, 0o600), paths, "run", nil)
	job := model.JobSpec{ID: "j", AttemptID: "a"}
	if reason := gate.Admit(job); reason != "" || gate.Active() {
		t.Fatalf("without a budget: %q, active %t", reason, gate.Active())
	}
	if err := os.WriteFile(filepath.Join(base, "config.toml"), []byte("[budget.project]\ngpu_hours = -1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gate.staleAt = time.Time{}
	if reason := gate.Admit(job); !model.IsBudgetError(reason) || !strings.Contains(reason, "must be a positive number") {
		t.Errorf("Admit = %q", reason)
	}
	if reason := gate.Overdue(job); reason != "" {
		t.Errorf("Overdue = %q", reason)
	}
}

// A run recorded as deleted and still there counts once, and an attempt that
// was let start but never ran counts neither before nor after its deletion.
func TestDeletedAttemptsCountOnce(t *testing.T) {
	base := t.TempDir()
	runDir := filepath.Join(base, "projects", "p", "runs", "r")
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "summary.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ran := attempt{Project: "p", Run: "r", Job: "j", ID: "ran", Started: now.Add(-time.Hour), Ended: now}
	never := attempt{Project: "p", Run: "r", Job: "k", ID: "never", NeverRan: true}
	dir, unlock, err := lockRecord(base)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	for range 2 {
		if err := appendLines(filepath.Join(dir, deletedFileName), []attempt{ran, never}); err != nil {
			t.Fatal(err)
		}
	}
	meter := newMeter(state.NewStore(0o700, 0o600))
	version, err := fileVersion(filepath.Join(runDir, "summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	meter.finished[runDir] = finishedRun{version: version, attempts: []attempt{ran, never}}
	journal := []attempt{{Project: "p", Run: "r", Job: "j", ID: "ran", Started: now}, {Project: "p", Run: "r", Job: "k", ID: "never", Started: now}}
	for _, when := range []string{"left behind", "deleted"} {
		attempts, err := meter.baseDirAttempts(base, "p", now)
		if err != nil {
			t.Fatal(err)
		}
		if used := measure(Limit{Quantity: Attempts}, time.Time{}, withAllowed(attempts, journal), now)[""].used; used != 1 {
			t.Errorf("run %s: %v attempts used, want 1", when, used)
		}
		if err := os.RemoveAll(runDir); err != nil {
			t.Fatal(err)
		}
	}
}

// An attempt let start by a coordinator that died before it submitted it is
// let start again, though the record already counts it.
func TestAnAttemptDoesNotStandInItsOwnWay(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	base := t.TempDir()
	if err := os.WriteFile(filepath.Join(base, "config.toml"), []byte("[budget.project]\nattempts = 1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	paths, err := state.ResolveProjectPaths(base, "p")
	if err != nil {
		t.Fatal(err)
	}
	store := state.NewStore(0o700, 0o600)
	for range 2 {
		if reason := NewGate(store, paths, "run", nil).Admit(model.JobSpec{ID: "j", AttemptID: "a"}); reason != "" {
			t.Fatalf("Admit = %q", reason)
		}
	}
	if reason := NewGate(store, paths, "run", nil).Admit(model.JobSpec{ID: "k", AttemptID: "b"}); !strings.Contains(reason, "attempts is used up") {
		t.Errorf("another attempt: %q", reason)
	}
}
