package run

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
)

// countingExecutor records how many jobs run at once. Each job runs until
// its channel in release is closed, or for a moment when it has none.
type countingExecutor struct {
	testExecutor
	throttle bool
	mu       sync.Mutex
	running  int
	peak     int
	release  map[string]chan struct{}
	// arrays holds the tasks of each native array submission.
	arrays [][]model.JobSpec
}

func (counting *countingExecutor) Submit(_ string, job model.JobSpec, _ []string) (executor.JobHandle, error) {
	counting.mu.Lock()
	defer counting.mu.Unlock()
	counting.submitted = append(counting.submitted, job.ID)
	counting.running++
	if counting.running > counting.peak {
		counting.peak = counting.running
	}
	return executor.JobHandle{Job: job, Native: job.ID}, nil
}

func (counting *countingExecutor) Wait(_ string, handle executor.JobHandle) model.JobResult {
	if release := counting.release[handle.Job.ID]; release != nil {
		<-release
	} else {
		time.Sleep(5 * time.Millisecond)
	}
	counting.mu.Lock()
	counting.running--
	counting.mu.Unlock()
	return model.JobResult{ID: handle.Job.ID, Command: handle.Job.Command}
}

// throttlingExecutor submits native arrays and says whether its scheduler
// can limit them.
type throttlingExecutor struct {
	countingExecutor
}

func (throttling *throttlingExecutor) SubmitArray(_ string, jobs []model.JobSpec, _ []string) ([]executor.JobHandle, error) {
	throttling.mu.Lock()
	defer throttling.mu.Unlock()
	throttling.arrays = append(throttling.arrays, append([]model.JobSpec(nil), jobs...))
	handles := make([]executor.JobHandle, 0, len(jobs))
	for _, job := range jobs {
		handles = append(handles, executor.JobHandle{Job: job, Native: job.ID})
	}
	return handles, nil
}

func (throttling *throttlingExecutor) SupportsArrayThrottle() bool { return throttling.throttle }

func limitedArray(executorName string, count, limit int) []model.JobSpec {
	jobs := make([]model.JobSpec, 0, count)
	for task := range count {
		jobs = append(jobs, model.JobSpec{
			ID: fmt.Sprintf("array-%d", task), Executor: executorName, Command: []string{"run"},
			ArrayGroup: "array", ArrayTaskID: intPointer(task), ArrayFirst: 0, ArrayLast: count - 1, ArrayConcurrency: limit,
		})
	}
	return jobs
}

func TestArrayConcurrencyLimitsTasksSubmittedOneByOne(t *testing.T) {
	for _, executorName := range []string{"local", "sge"} {
		counting := &countingExecutor{testExecutor: testExecutor{name: executorName}}
		dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
			LocalConcurrency: 10, BatchMaxActive: 10,
			ResolveExecutor: func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: testCallbacks(),
		}, nil)
		jobs := limitedArray(executorName, 12, 3)
		if results := dispatchAll(t, dispatcher, jobs); len(results) != len(jobs) {
			t.Fatalf("%s: results = %d, want %d", executorName, len(results), len(jobs))
		}
		if counting.peak != 3 {
			t.Fatalf("%s: peak running tasks = %d, want the limit 3", executorName, counting.peak)
		}
	}
}

func TestArrayConcurrencyDoesNotHoldBackOtherJobs(t *testing.T) {
	release := map[string]chan struct{}{"array-0": make(chan struct{})}
	counting := &countingExecutor{testExecutor: testExecutor{name: "local"}, release: release}
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		LocalConcurrency: 4, ResolveExecutor: func(string) (executor.JobExecutor, bool) { return counting, true }, Callbacks: testCallbacks(),
	}, nil)
	jobs := append(limitedArray("local", 3, 1), model.JobSpec{ID: "plain", Executor: "local", Command: []string{"run"}})
	results := make(chan model.JobResult, len(jobs))
	dispatcher.Start(jobs, func(result model.JobResult) { results <- result })
	// array-0 holds the array's only slot; the plain job queued after the
	// waiting tasks must still start.
	select {
	case result := <-results:
		if result.ID != "plain" {
			t.Fatalf("first result = %q, want plain", result.ID)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a job outside the array waited for the array's limit")
	}
	close(release["array-0"])
	for range 3 {
		<-results
	}
}

func TestArrayConcurrencyGoesToTheSchedulerWhenItCanLimitArrays(t *testing.T) {
	for _, throttle := range []bool{true, false} {
		throttling := &throttlingExecutor{countingExecutor{testExecutor: testExecutor{name: "slurm", array: true}, throttle: throttle}}
		dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
			BatchMaxActive: 10, ResolveExecutor: func(string) (executor.JobExecutor, bool) { return throttling, true }, Callbacks: testCallbacks(),
		}, nil)
		jobs := limitedArray("slurm", 6, 2)
		dispatchAll(t, dispatcher, jobs)
		if throttle {
			if len(throttling.arrays) != 1 || len(throttling.arrays[0]) != 6 || throttling.arrays[0][0].ArrayConcurrency != 2 {
				t.Fatalf("native submissions = %v, want one array of 6 tasks with limit 2", throttling.arrays)
			}
			continue
		}
		// A scheduler that cannot limit arrays gets the tasks one by one.
		if len(throttling.arrays) != 0 || throttling.peak != 2 {
			t.Fatalf("without a scheduler limit: native submissions = %d, peak = %d, want 0 and 2", len(throttling.arrays), throttling.peak)
		}
	}
}

func TestArrayConcurrencyCountsStartedNativeTasksForRetries(t *testing.T) {
	release := map[string]chan struct{}{"array-0": make(chan struct{}), "array-1": make(chan struct{})}
	throttling := &throttlingExecutor{countingExecutor{testExecutor: testExecutor{name: "slurm", array: true}, throttle: true, release: release}}
	callbacks := testCallbacks()
	var startedMu sync.Mutex
	started := map[string]bool{"array-0": true, "array-1": true}
	callbacks.TaskStarted = func(job model.JobSpec) bool {
		startedMu.Lock()
		defer startedMu.Unlock()
		return started[job.ID]
	}
	previous := arrayRecheckInterval
	arrayRecheckInterval = 10 * time.Millisecond
	defer func() { arrayRecheckInterval = previous }()
	dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
		BatchMaxActive: 10, ResolveExecutor: func(string) (executor.JobExecutor, bool) { return throttling, true }, Callbacks: callbacks,
	}, nil)
	native := limitedArray("slurm", 3, 2)
	results := make(chan model.JobResult, 4)
	dispatcher.Start(native, func(result model.JobResult) { results <- result })
	// array-2 has not started (the scheduler holds it), so array-0 and
	// array-1 fill the limit, and a retry of a task submitted on its own
	// must wait.
	retry := native[2]
	retry.ID = "array-2-retry"
	dispatcher.Start([]model.JobSpec{retry}, func(result model.JobResult) { results <- result })
	<-results // array-2: no release channel, finishes at once
	time.Sleep(50 * time.Millisecond)
	throttling.mu.Lock()
	submittedEarly := len(throttling.submitted)
	throttling.mu.Unlock()
	if submittedEarly != 0 {
		t.Fatal("the retry was submitted while two started native tasks filled the limit")
	}
	close(release["array-0"])
	waitFor(t, func() bool {
		throttling.mu.Lock()
		defer throttling.mu.Unlock()
		return len(throttling.submitted) == 1
	}, "the retry was not submitted after a native task finished")
	close(release["array-1"])
	for range 3 {
		<-results
	}
}
