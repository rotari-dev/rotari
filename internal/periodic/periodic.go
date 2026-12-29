// Package periodic runs work that is due every so often: when a task is due,
// what became of its newest round, and the loop that looks. What a round
// does, and where its settings and records are kept, belongs to each Kind.
package periodic

import (
	"context"
	"sync"
	"time"
)

// TickInterval is how often a scheduler looks for due rounds.
const TickInterval = time.Minute

// RetryAfterError is how soon a task whose round could not be started tries
// again, however long its interval.
const RetryAfterError = 10 * time.Minute

// Record is what is kept of one task between rounds.
type Record struct {
	// LastRoundAt is when its newest round started, RunID the run that
	// round started, for work that starts one.
	LastRoundAt time.Time `json:"last_round_at,omitzero"`
	RunID       string    `json:"run_id,omitempty"`
	// LastTriedAt and Error are the newest attempt that could not start a
	// round and why; cleared by a round that starts.
	LastTriedAt time.Time `json:"last_tried_at,omitzero"`
	Error       string    `json:"error,omitempty"`
	// SkippedAt and Skipped are the newest due round left out and why; the
	// next falls due an interval after it, as after a round. Cleared by a
	// round that starts.
	SkippedAt time.Time `json:"skipped_at,omitzero"`
	Skipped   string    `json:"skipped,omitempty"`
}

// last is when the newest round started or was left out.
func (record Record) last() time.Time {
	if record.SkippedAt.After(record.LastRoundAt) {
		return record.SkippedAt
	}
	return record.LastRoundAt
}

// Due reports whether a round of a task that is on should start at now.
func (record Record) Due(interval time.Duration, now time.Time) bool {
	if record.Error != "" && now.Sub(record.LastTriedAt) < RetryAfterError {
		return false
	}
	last := record.last()
	return last.IsZero() || !now.Before(last.Add(interval))
}

// Next is when the next round of a task that is on falls due, never before
// now.
func (record Record) Next(interval time.Duration, now time.Time) time.Time {
	next := now
	if last := record.last(); !last.IsZero() {
		next = last.Add(interval)
	}
	if record.Error != "" {
		if retry := record.LastTriedAt.Add(RetryAfterError); retry.After(next) {
			next = retry
		}
	}
	if next.Before(now) {
		next = now
	}
	return next
}

// Kind is one kind of periodic work. Its tasks are kept per scope, such as a
// state directory. Two schedulers may pass over one scope at once, so a kind
// decides and starts a round under a lock of its own.
type Kind interface {
	// Name tells the kinds apart.
	Name() string
	// Scopes lists where tasks are kept, read again at each pass.
	Scopes() []string
	// Pass starts every round of scope due at now, and says why scope's
	// tasks could not be read, decided, or started from this host, "" when
	// they could.
	Pass(scope string, now time.Time) (problem string)
	// On counts scope's tasks that are on.
	On(scope string) int
}

type place struct{ kind, scope string }

// Scheduler passes over the tasks of its kinds.
type Scheduler struct {
	kinds []Kind
	now   func() time.Time
	// Logf, when set, says a scope's problem when it appears or changes.
	Logf func(format string, args ...any)

	mu       sync.Mutex
	problems map[place]string
	lookedAt time.Time
}

// New returns a scheduler of kinds.
func New(kinds ...Kind) *Scheduler {
	return &Scheduler{kinds: kinds, now: time.Now, problems: map[place]string{}}
}

// Run passes now and every TickInterval until ctx ends, finishing a pass
// that has begun.
func (scheduler *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(TickInterval)
	defer ticker.Stop()
	for {
		scheduler.Pass()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Pass starts every due round once.
func (scheduler *Scheduler) Pass() {
	for _, kind := range scheduler.kinds {
		for _, scope := range kind.Scopes() {
			scheduler.note(place{kind.Name(), scope}, kind.Pass(scope, scheduler.now()))
		}
	}
	scheduler.mu.Lock()
	scheduler.lookedAt = scheduler.now()
	scheduler.mu.Unlock()
}

func (scheduler *Scheduler) note(at place, problem string) {
	scheduler.mu.Lock()
	changed := scheduler.problems[at] != problem
	if problem == "" {
		delete(scheduler.problems, at)
	} else {
		scheduler.problems[at] = problem
	}
	scheduler.mu.Unlock()
	if changed && problem != "" && scheduler.Logf != nil {
		scheduler.Logf("%s of %s: %s", at.kind, at.scope, problem)
	}
}

// Problem is what the last pass said of a kind's scope, "" for nothing.
func (scheduler *Scheduler) Problem(kind, scope string) string {
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	return scheduler.problems[place{kind, scope}]
}

// LookedAt is when the last pass ended, zero before the first.
func (scheduler *Scheduler) LookedAt() time.Time {
	scheduler.mu.Lock()
	defer scheduler.mu.Unlock()
	return scheduler.lookedAt
}

// On counts the tasks that are on, of every kind.
func (scheduler *Scheduler) On() int {
	total := 0
	for _, kind := range scheduler.kinds {
		for _, scope := range kind.Scopes() {
			total += kind.On(scope)
		}
	}
	return total
}
