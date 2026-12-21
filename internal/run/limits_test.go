package run

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
)

// fakeShared is a shared limit of limit jobs in all, of which others are
// counted for other runs.
type fakeShared struct {
	mu      sync.Mutex
	limit   int
	others  int
	counted map[string]bool
	// tagLimit holds jobs whose tag "idea" has that many counted.
	tagLimit int
	tags     map[string]int
	err      error
	acquired []string
}

func newFakeShared(limit int) *fakeShared {
	return &fakeShared{limit: limit, counted: map[string]bool{}, tags: map[string]int{}}
}

func (shared *fakeShared) Acquire(_ string, jobs []model.JobSpec) (int, error) {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if shared.err != nil {
		return -1, shared.err
	}
	if shared.others+len(shared.counted) >= shared.limit {
		return -1, nil
	}
	for index, job := range jobs {
		idea, tagged := job.Tags["idea"]
		if tagged && shared.tagLimit > 0 && shared.tags[idea] >= shared.tagLimit {
			continue
		}
		shared.counted[job.ID] = true
		if tagged {
			shared.tags[idea]++
		}
		shared.acquired = append(shared.acquired, job.ID)
		return index, nil
	}
	return -1, nil
}

func (shared *fakeShared) Release(job model.JobSpec) {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	if !shared.counted[job.ID] {
		panic("released a job that was not counted: " + job.ID)
	}
	delete(shared.counted, job.ID)
	if idea, tagged := job.Tags["idea"]; tagged {
		shared.tags[idea]--
	}
}

func (shared *fakeShared) setOthers(others int) {
	shared.mu.Lock()
	shared.others = others
	shared.mu.Unlock()
}

func (shared *fakeShared) countedJobs() int {
	shared.mu.Lock()
	defer shared.mu.Unlock()
	return len(shared.counted)
}

func fastLimitRecheck(t *testing.T) {
	previous := limitRecheckInterval
	limitRecheckInterval = 10 * time.Millisecond
	t.Cleanup(func() { limitRecheckInterval = previous })
}

func receive(t *testing.T, results <-chan model.JobResult, what string) model.JobResult {
	t.Helper()
	select {
	case result := <-results:
		return result
	case <-time.After(5 * time.Second):
		t.Fatalf("no result: %s", what)
		return model.JobResult{}
	}
}

func TestSharedLimitHoldsOnlyTheJobsItAppliesTo(t *testing.T) {
	fastLimitRecheck(t)
	shared := newFakeShared(10)
	shared.tagLimit = 1
	release := map[string]chan struct{}{"foo-1": make(chan struct{})}
	counting := &countingExecutor{testExecutor: testExecutor{name: "local"}, release: release}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		LocalConcurrency: 4, SharedLimits: shared,
		ResolveExecutor: func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: testCallbacks(),
	}, nil)
	jobs := []model.JobSpec{
		{ID: "foo-1", Executor: "local", Command: []string{"run"}, Tags: map[string]string{"idea": "foo"}},
		{ID: "foo-2", Executor: "local", Command: []string{"run"}, Tags: map[string]string{"idea": "foo"}},
		{ID: "bar-1", Executor: "local", Command: []string{"run"}, Tags: map[string]string{"idea": "bar"}},
		{ID: "plain", Executor: "local", Command: []string{"run"}},
	}
	results := make(chan model.JobResult, len(jobs))
	dispatcher.Start(jobs, func(result model.JobResult) { results <- result })
	// foo-1 holds foo's only slot; foo-2 waits, without blocking the jobs
	// queued after it or taking a lane slot.
	finished := map[string]bool{}
	for range 2 {
		finished[receive(t, results, "jobs the limit does not hold").ID] = true
	}
	if !finished["bar-1"] || !finished["plain"] {
		t.Fatalf("finished = %v, want bar-1 and plain while foo-2 waits", finished)
	}
	close(release["foo-1"])
	for range 2 {
		finished[receive(t, results, "foo's jobs").ID] = true
	}
	if !finished["foo-2"] {
		t.Fatalf("finished = %v, want foo-2 after foo-1", finished)
	}
	if shared.countedJobs() != 0 {
		t.Fatalf("%d jobs still counted after they ended", shared.countedJobs())
	}
}

func TestSharedLimitStartsHeldJobsOnceOtherRunsFreeSlots(t *testing.T) {
	fastLimitRecheck(t)
	shared := newFakeShared(1)
	shared.setOthers(1)
	counting := &countingExecutor{testExecutor: testExecutor{name: "slurm"}}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		BatchMaxActive: 5, SharedLimits: shared,
		ResolveExecutor: func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: testCallbacks(),
	}, nil)
	results := make(chan model.JobResult, 2)
	dispatcher.Start([]model.JobSpec{{ID: "a", Executor: "slurm", Command: []string{"run"}}, {ID: "b", Executor: "slurm", Command: []string{"run"}}}, func(result model.JobResult) { results <- result })
	select {
	case result := <-results:
		t.Fatalf("%s ran while another run held the only slot", result.ID)
	case <-time.After(50 * time.Millisecond):
	}
	// Another run's job ended; nothing tells this run but the recheck.
	shared.setOthers(0)
	for range 2 {
		receive(t, results, "held jobs after the slot was freed")
	}
	if counting.peak != 1 {
		t.Fatalf("peak = %d, want 1", counting.peak)
	}
}

func TestSharedLimitRecordsTheCancelOfAHeldJobAtOnce(t *testing.T) {
	fastLimitRecheck(t)
	shared := newFakeShared(1)
	shared.setOthers(1)
	counting := &countingExecutor{testExecutor: testExecutor{name: "local"}}
	var mu sync.Mutex
	cancelled := map[string]bool{}
	callbacks := testCallbacks()
	callbacks.ValidatedJobDir = func(_, jobID string) (string, error) { return "/runs/run-1/" + jobID, nil }
	callbacks.JobCancelled = func(jobDir string) bool {
		mu.Lock()
		defer mu.Unlock()
		return cancelled[jobDir]
	}
	callbacks.RecordCancelled = func(_ string, job model.JobSpec) model.JobResult {
		return model.JobResult{ID: job.ID, ExitCode: 130, Error: "cancelled"}
	}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		LocalConcurrency: 1, SharedLimits: shared,
		ResolveExecutor: func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: callbacks,
	}, nil)
	results := make(chan model.JobResult, 2)
	dispatcher.Start([]model.JobSpec{{ID: "held", Executor: "local", Command: []string{"run"}}}, func(result model.JobResult) { results <- result })
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	cancelled["/runs/run-1/held"] = true
	mu.Unlock()
	result := receive(t, results, "the cancelled held job")
	if result.ID != "held" || result.Error != "cancelled" {
		t.Fatalf("result = %+v, want held cancelled", result)
	}
	if len(counting.submitted) != 0 || len(shared.acquired) != 0 {
		t.Fatalf("submitted %v and counted %v; a cancelled held job takes no slot", counting.submitted, shared.acquired)
	}
}

// A cancel reaches a job queued behind its lane's full concurrency limit
// while the lane stays full: the job does not wait for a slot to be
// recorded as cancelled.
func TestFullLaneRecordsTheCancelOfAQueuedJobAtOnce(t *testing.T) {
	fastLimitRecheck(t)
	release := map[string]chan struct{}{"long": make(chan struct{})}
	counting := &countingExecutor{testExecutor: testExecutor{name: "local"}, release: release}
	var mu sync.Mutex
	cancelled := map[string]bool{}
	callbacks := testCallbacks()
	callbacks.ValidatedJobDir = func(_, jobID string) (string, error) { return "/runs/run-1/" + jobID, nil }
	callbacks.JobCancelled = func(jobDir string) bool {
		mu.Lock()
		defer mu.Unlock()
		return cancelled[jobDir]
	}
	callbacks.RecordCancelled = func(_ string, job model.JobSpec) model.JobResult {
		return model.JobResult{ID: job.ID, ExitCode: 130, Error: "cancelled"}
	}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		LocalConcurrency: 1,
		ResolveExecutor:  func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: callbacks,
	}, nil)
	results := make(chan model.JobResult, 2)
	dispatcher.Start([]model.JobSpec{
		{ID: "long", Executor: "local", Command: []string{"run"}},
		{ID: "queued", Executor: "local", Command: []string{"run"}},
	}, func(result model.JobResult) { results <- result })
	defer close(release["long"])
	time.Sleep(30 * time.Millisecond)
	mu.Lock()
	cancelled["/runs/run-1/queued"] = true
	mu.Unlock()
	result := receive(t, results, "the cancelled queued job while the lane is full")
	if result.ID != "queued" || result.Error != "cancelled" {
		t.Fatalf("result = %+v, want queued cancelled", result)
	}
	counting.mu.Lock()
	submitted := slices.Clone(counting.submitted)
	counting.mu.Unlock()
	if slices.Contains(submitted, "queued") {
		t.Fatalf("submitted %v; a cancelled queued job takes no slot", submitted)
	}
}

func TestSharedLimitThatCannotBeCheckedFailsTheJob(t *testing.T) {
	shared := newFakeShared(5)
	shared.err = errors.New("limits record entry /base/limits/x.json is unreadable")
	counting := &countingExecutor{testExecutor: testExecutor{name: "local"}}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		LocalConcurrency: 2, SharedLimits: shared,
		ResolveExecutor: func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: testCallbacks(),
	}, nil)
	results := dispatchAll(t, dispatcher, []model.JobSpec{{ID: "a", Executor: "local", Command: []string{"run"}}, {ID: "b", Executor: "local", Command: []string{"run"}}})
	for id, result := range results {
		if result.ExitCode == 0 || !strings.Contains(result.Error, "cannot check the concurrency limits shared with other runs") || !strings.Contains(result.Error, "unreadable") {
			t.Errorf("%s: result = %+v, want a failure naming the record error", id, result)
		}
	}
	if len(counting.submitted) != 0 {
		t.Fatalf("submitted %v without checking the shared limits", counting.submitted)
	}
}

func TestSharedLimitSubmitsArrayTasksOneByOne(t *testing.T) {
	fastLimitRecheck(t)
	shared := newFakeShared(2)
	throttling := &throttlingExecutor{countingExecutor{testExecutor: testExecutor{name: "slurm", array: true}, throttle: true}}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		BatchMaxActive: 10, SharedLimits: shared,
		ResolveExecutor: func(string) (executor.JobExecutor, bool) { return throttling, true }, Callbacks: testCallbacks(),
	}, nil)
	jobs := limitedArray("slurm", 6, 0)
	if results := dispatchAll(t, dispatcher, jobs); len(results) != len(jobs) {
		t.Fatalf("results = %d, want %d", len(results), len(jobs))
	}
	if len(throttling.arrays) != 0 || throttling.peak != 2 || len(shared.acquired) != 6 {
		t.Fatalf("native arrays = %d, peak = %d, counted = %v; want each task submitted and counted alone, 2 at once", len(throttling.arrays), throttling.peak, shared.acquired)
	}
}

func TestSharedLimitWakesOtherLanesWhenASlotIsFree(t *testing.T) {
	// No recheck happens during the test: only the local job's end can
	// start the held Slurm job.
	previous := limitRecheckInterval
	limitRecheckInterval = time.Hour
	t.Cleanup(func() { limitRecheckInterval = previous })
	shared := newFakeShared(1)
	release := map[string]chan struct{}{"local": make(chan struct{})}
	counting := &countingExecutor{testExecutor: testExecutor{name: "local"}, release: release}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		LocalConcurrency: 1, BatchMaxActive: 1, SharedLimits: shared,
		ResolveExecutor: func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: testCallbacks(),
	}, nil)
	results := make(chan model.JobResult, 2)
	dispatcher.Start([]model.JobSpec{{ID: "local", Executor: "local", Command: []string{"run"}}}, func(result model.JobResult) { results <- result })
	dispatcher.Start([]model.JobSpec{{ID: "batch", Executor: "slurm", Command: []string{"run"}}}, func(result model.JobResult) { results <- result })
	close(release["local"])
	for range 2 {
		receive(t, results, "the held job of another lane")
	}
}

func TestRunTotalLimitSpansExecutors(t *testing.T) {
	// Only a job's end, not a recheck, starts the next job.
	previous := limitRecheckInterval
	limitRecheckInterval = time.Hour
	t.Cleanup(func() { limitRecheckInterval = previous })
	counting := &countingExecutor{testExecutor: testExecutor{name: "local"}}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		LocalConcurrency: 4, BatchMaxActive: 4, TotalLimit: 2,
		ResolveExecutor: func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: testCallbacks(),
	}, nil)
	var jobs []model.JobSpec
	for index, name := range []string{"local", "slurm", "local", "slurm", "local", "slurm"} {
		jobs = append(jobs, model.JobSpec{ID: name + string(rune('a'+index)), Executor: name, Command: []string{"run"}})
	}
	if results := dispatchAll(t, dispatcher, jobs); len(results) != len(jobs) {
		t.Fatalf("results = %d, want %d", len(results), len(jobs))
	}
	if counting.peak != 2 {
		t.Fatalf("peak = %d, want 2 across both executors", counting.peak)
	}
}

func TestRunTagLimitHoldsOnlyThatValue(t *testing.T) {
	fastLimitRecheck(t)
	release := map[string]chan struct{}{"foo-1": make(chan struct{})}
	counting := &countingExecutor{testExecutor: testExecutor{name: "local"}, release: release}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		LocalConcurrency: 4, TagLimits: map[string]int{"idea": 1},
		ResolveExecutor: func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: testCallbacks(),
	}, nil)
	jobs := []model.JobSpec{
		{ID: "foo-1", Executor: "local", Command: []string{"run"}, Tags: map[string]string{"idea": "foo"}},
		{ID: "foo-2", Executor: "local", Command: []string{"run"}, Tags: map[string]string{"idea": "foo"}},
		{ID: "bar-1", Executor: "local", Command: []string{"run"}, Tags: map[string]string{"idea": "bar"}},
		{ID: "plain", Executor: "local", Command: []string{"run"}},
	}
	results := make(chan model.JobResult, len(jobs))
	dispatcher.Start(jobs, func(result model.JobResult) { results <- result })
	finished := map[string]bool{}
	for range 2 {
		finished[receive(t, results, "jobs the tag limit does not hold").ID] = true
	}
	if !finished["bar-1"] || !finished["plain"] {
		t.Fatalf("finished = %v, want bar-1 and plain while foo-2 waits", finished)
	}
	close(release["foo-1"])
	for range 2 {
		finished[receive(t, results, "foo's jobs").ID] = true
	}
	if !finished["foo-2"] {
		t.Fatalf("finished = %v, want foo-2 after foo-1", finished)
	}
}

func TestRunLimitsOfferSharedLimitsOnlyJobsTheyHaveRoomFor(t *testing.T) {
	fastLimitRecheck(t)
	shared := newFakeShared(10)
	counting := &countingExecutor{testExecutor: testExecutor{name: "local"}}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		LocalConcurrency: 4, TotalLimit: 1, SharedLimits: shared,
		ResolveExecutor: func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: testCallbacks(),
	}, nil)
	jobs := []model.JobSpec{{ID: "a", Executor: "local", Command: []string{"run"}}, {ID: "b", Executor: "local", Command: []string{"run"}}, {ID: "c", Executor: "local", Command: []string{"run"}}}
	if results := dispatchAll(t, dispatcher, jobs); len(results) != len(jobs) {
		t.Fatalf("results = %d, want %d", len(results), len(jobs))
	}

	// fakeShared panics on a release of a job it did not count.
	if counting.peak != 1 || len(shared.acquired) != 3 || shared.countedJobs() != 0 {
		t.Fatalf("peak = %d, counted %v, %d still counted; want one at a time, each counted and released", counting.peak, shared.acquired, shared.countedJobs())
	}
}

func TestDispatcherReattachCountsAttemptAgainstRunLimits(t *testing.T) {
	fake := &testExecutor{name: "slurm"}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		TotalLimit: 1,
		ResolveExecutor: func(name string) (executor.JobExecutor, bool) {
			return fake, name == fake.name
		},
		Callbacks: testCallbacks(),
	}, nil)
	job := model.JobSpec{ID: "existing", Executor: "slurm", AttemptID: "att-run-1-existing-0"}
	release := make(chan struct{})
	results := make(chan model.JobResult, 2)
	if !dispatcher.Reattach(job, func() model.JobResult {
		<-release
		return model.JobResult{ID: job.ID, ExitCode: 0}
	}, func(result model.JobResult) {
		results <- result
	}) {
		t.Fatal("could not create reattached executor lane")
	}
	dispatcher.Start([]model.JobSpec{{ID: "new", Executor: "slurm"}}, func(result model.JobResult) {
		results <- result
	})
	fake.mu.Lock()
	submittedWhileExistingActive := len(fake.submitted)
	fake.mu.Unlock()
	if submittedWhileExistingActive != 0 {
		t.Fatalf("submitted jobs while reattached attempt occupied the total limit: %v", fake.submitted)
	}
	close(release)
	for range 2 {
		select {
		case <-results:
		case <-time.After(5 * time.Second):
			t.Fatal("reattached and queued jobs did not finish")
		}
	}

	fake.mu.Lock()
	defer fake.mu.Unlock()
	if len(fake.submitted) != 1 || fake.submitted[0] != "new" {
		t.Fatalf("submitted jobs = %v; want only the queued job", fake.submitted)
	}
}

func TestDispatcherKeepsSubmittedSharedReservationOnInterrupt(t *testing.T) {
	interrupt := make(chan struct{})
	release := make(chan struct{})
	fake := &holdingExecutor{
		testExecutor: testExecutor{name: "slurm"},
		release:      map[string]chan struct{}{"existing": release},
	}
	shared := newFakeShared(2)
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		Interrupt: interrupt, SharedLimits: shared, Callbacks: testCallbacks(),
		ResolveExecutor: func(name string) (executor.JobExecutor, bool) {
			return fake, name == fake.name
		},
	}, nil)
	results := make(chan model.JobResult, 1)
	dispatcher.Start([]model.JobSpec{{ID: "existing", Executor: "slurm"}}, func(result model.JobResult) {
		results <- result
	})
	deadline := time.After(5 * time.Second)
	for {
		fake.mu.Lock()
		submitted := len(fake.submitted) > 0
		fake.mu.Unlock()
		if submitted {
			break
		}
		select {
		case <-deadline:
			t.Fatal("job was not submitted")
		case <-time.After(time.Millisecond):
		}
	}
	close(interrupt)
	close(release)
	select {
	case <-results:
	case <-time.After(5 * time.Second):
		t.Fatal("submitted job did not finish")
	}
	if shared.countedJobs() != 1 {
		t.Fatalf("shared reservations after coordinator interruption = %d, want 1", shared.countedJobs())
	}
}
