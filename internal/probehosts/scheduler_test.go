package probehosts

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// A schedule falls due an interval after its newest round started or was
// left out, at once when it never ran, never while off, and a failed start
// is tried again after RetryAfterError, however long the interval.
func TestScheduleFallsDue(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	on := Schedule{Name: "a", Enabled: true, Interval: 6 * time.Hour}
	for _, test := range []struct {
		name     string
		schedule Schedule
		state    ScheduleState
		due      bool
		next     time.Time
	}{
		{"never ran", on, ScheduleState{}, true, now},
		{"off", Schedule{Name: "a", Interval: 6 * time.Hour}, ScheduleState{}, false, time.Time{}},
		{"ran 5h ago", on, ScheduleState{LastRoundAt: now.Add(-5 * time.Hour)}, false, now.Add(time.Hour)},
		{"ran 6h ago", on, ScheduleState{LastRoundAt: now.Add(-6 * time.Hour)}, true, now},
		{"skipped 1h ago", on, ScheduleState{LastRoundAt: now.Add(-7 * time.Hour), SkippedAt: now.Add(-time.Hour)}, false, now.Add(5 * time.Hour)},
		{"failed 5m ago", on, ScheduleState{LastRoundAt: now.Add(-7 * time.Hour), LastTriedAt: now.Add(-5 * time.Minute), Error: "x"}, false, now.Add(5 * time.Minute)},
		{"failed 10m ago", on, ScheduleState{LastRoundAt: now.Add(-7 * time.Hour), LastTriedAt: now.Add(-10 * time.Minute), Error: "x"}, true, now},
	} {
		if got := due(test.schedule, test.state, now); got != test.due {
			t.Errorf("%s: due = %v, want %v", test.name, got, test.due)
		}
		if got := nextRound(test.schedule, test.state, now); !got.Equal(test.next) {
			t.Errorf("%s: next round = %v, want %v", test.name, got, test.next)
		}
	}
}

// A save names the revision it read and keeps a person's comments unless
// told to drop them; what it saves is validated.
func TestSaveSpecsGuardsTheFile(t *testing.T) {
	dir := t.TempDir()
	one := 1
	specs := []Spec{{Name: "gpu", Partition: "gpu", Concurrency: &one}}
	if err := SaveSpecs(dir, "", specs, false); err != nil {
		t.Fatal(err)
	}
	if err := SaveSpecs(dir, "", specs, false); !errors.Is(err, ErrChanged) {
		t.Errorf("a save of a file that now exists = %v, want ErrChanged", err)
	}
	overview := Inspect(dir, time.Now())
	if !overview.Exists || overview.Problem != "" || len(overview.Schedules) != 1 || overview.Schedules[0].Partition != "gpu" || *overview.Schedules[0].Concurrency != 1 {
		t.Fatalf("overview = %+v", overview)
	}
	data, _ := os.ReadFile(Path(dir))
	commented := "# keep the gpu nodes honest\n" + string(data)
	if err := os.WriteFile(Path(dir), []byte(commented), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveSpecs(dir, overview.Revision, specs, false); !errors.Is(err, ErrChanged) {
		t.Errorf("a save after an edit on disk = %v, want ErrChanged", err)
	}
	overview = Inspect(dir, time.Now())
	if !overview.OwnComments {
		t.Fatal("the comment someone added is not reported")
	}
	if err := SaveSpecs(dir, overview.Revision, specs, false); !errors.Is(err, ErrOwnComments) {
		t.Errorf("a save over a comment = %v, want ErrOwnComments", err)
	}
	if err := SaveSpecs(dir, overview.Revision, []Spec{{Name: "gpu"}}, true); err == nil || !strings.Contains(err.Error(), "give --hosts") {
		t.Errorf("an invalid save = %v", err)
	}
	if err := SaveSpecs(dir, overview.Revision, specs, true); err != nil {
		t.Fatal(err)
	}
	if overview := Inspect(dir, time.Now()); overview.OwnComments {
		t.Error("the comment survived a save that dropped it")
	}
}
