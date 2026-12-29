package periodic

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"
)

// A round falls due an interval after the newest started or was left out, at
// once when none ever did, and a failed start is tried again after
// RetryAfterError, however long the interval.
func TestRecordFallsDue(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	const interval = 6 * time.Hour
	for _, test := range []struct {
		name   string
		record Record
		due    bool
		next   time.Time
	}{
		{"never ran", Record{}, true, now},
		{"ran 5h ago", Record{LastRoundAt: now.Add(-5 * time.Hour)}, false, now.Add(time.Hour)},
		{"ran long ago", Record{LastRoundAt: now.Add(-90 * time.Hour)}, true, now},
		{"skipped 1h ago", Record{LastRoundAt: now.Add(-7 * time.Hour), SkippedAt: now.Add(-time.Hour)}, false, now.Add(5 * time.Hour)},
		{"failed 5m ago", Record{LastTriedAt: now.Add(-5 * time.Minute), Error: "x"}, false, now.Add(5 * time.Minute)},
		{"failed 10m ago", Record{LastTriedAt: now.Add(-10 * time.Minute), Error: "x"}, true, now},
	} {
		if got := test.record.Due(interval, now); got != test.due {
			t.Errorf("%s: due = %v, want %v", test.name, got, test.due)
		}
		if got := test.record.Next(interval, now); !got.Equal(test.next) {
			t.Errorf("%s: next = %v, want %v", test.name, got, test.next)
		}
	}
}

type fakeKind struct {
	name     string
	scopes   []string
	problems map[string]string
	passed   []string
	during   func()
}

func (kind *fakeKind) Name() string     { return kind.name }
func (kind *fakeKind) Scopes() []string { return kind.scopes }
func (kind *fakeKind) On(string) int    { return 2 }
func (kind *fakeKind) Pass(scope string, _ time.Time) string {
	kind.passed = append(kind.passed, scope)
	if kind.during != nil {
		kind.during()
	}
	return kind.problems[scope]
}

// Kinds are passed over apart: one's problem is not another's, though their
// scopes have one name. A problem is logged once while it stays the same, and
// forgotten once a pass has none.
func TestSchedulerKeepsKindsApart(t *testing.T) {
	first := &fakeKind{name: "first", scopes: []string{"a", "b"}, problems: map[string]string{"a": "broken"}}
	second := &fakeKind{name: "second", scopes: []string{"a"}}
	scheduler := New(first, second)
	var logged []string
	scheduler.Logf = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
	if !scheduler.LookedAt().IsZero() {
		t.Error("a scheduler that never passed says it looked")
	}
	scheduler.Pass()
	scheduler.Pass()
	if got := scheduler.Problem("first", "a"); got != "broken" {
		t.Errorf("first's problem = %q", got)
	}
	if got := scheduler.Problem("second", "a"); got != "" {
		t.Errorf("second has first's problem: %q", got)
	}
	if want := []string{"first of a: broken"}; !slices.Equal(logged, want) {
		t.Errorf("logged %q, want %q", logged, want)
	}
	if scheduler.LookedAt().IsZero() || scheduler.On() != 6 {
		t.Errorf("looked at %v, %d on", scheduler.LookedAt(), scheduler.On())
	}
	first.problems = nil
	scheduler.Pass()
	if got := scheduler.Problem("first", "a"); got != "" {
		t.Errorf("a solved problem stays: %q", got)
	}
}

// Ending the context lets a pass that has begun finish, and starts no other.
func TestRunFinishesItsPass(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	kind := &fakeKind{name: "k", scopes: []string{"a", "b"}, during: cancel}
	New(kind).Run(ctx)
	if !slices.Equal(kind.passed, []string{"a", "b"}) {
		t.Errorf("passed over %v", kind.passed)
	}
}
