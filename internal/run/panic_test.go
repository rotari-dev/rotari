package run

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
)

// panickingExecutor panics in the step named by where.
type panickingExecutor struct {
	*testExecutor
	where string
}

func (fake *panickingExecutor) Submit(runDir string, job model.JobSpec, options []string) (executor.JobHandle, error) {
	if fake.where == "submit" {
		panic("submit exploded")
	}
	return fake.testExecutor.Submit(runDir, job, options)
}

func (fake *panickingExecutor) SubmitArray(runDir string, jobs []model.JobSpec, options []string) ([]executor.JobHandle, error) {
	if fake.where == "submit array" {
		panic("submit array exploded")
	}
	return fake.testExecutor.SubmitArray(runDir, jobs, options)
}

func (fake *panickingExecutor) Wait(runDir string, handle executor.JobHandle) model.JobResult {
	if fake.where == "wait" {
		panic("wait exploded")
	}
	return fake.testExecutor.Wait(runDir, handle)
}

// TestDispatcherGoroutinePanicsReachTheRun checks that a panic in a lane,
// array, or wait goroutine is handed to Callbacks.Panicked with its stack
// before it goes on: the run can log it with its ID. Panicked ends the
// goroutine here, so the panic it would raise again does not end the test.
func TestDispatcherGoroutinePanicsReachTheRun(t *testing.T) {
	two := func(id int) *int { return &id }
	for _, test := range []struct {
		where string
		name  string
		array bool
		jobs  []model.JobSpec
	}{
		{"submit", "local", false, []model.JobSpec{{ID: "one", Executor: "local", Command: []string{"true"}}}},
		{"submit array", "slurm", true, []model.JobSpec{
			{ID: "task-1", Executor: "slurm", Command: []string{"true"}, ArrayGroup: "grid", ArrayTaskID: two(1), ArrayFirst: 1, ArrayLast: 2},
			{ID: "task-2", Executor: "slurm", Command: []string{"true"}, ArrayGroup: "grid", ArrayTaskID: two(2), ArrayFirst: 1, ArrayLast: 2},
		}},
		{"wait", "slurm", true, []model.JobSpec{
			{ID: "task-1", Executor: "slurm", Command: []string{"true"}, ArrayGroup: "grid", ArrayTaskID: two(1), ArrayFirst: 1, ArrayLast: 2},
			{ID: "task-2", Executor: "slurm", Command: []string{"true"}, ArrayGroup: "grid", ArrayTaskID: two(2), ArrayFirst: 1, ArrayLast: 2},
		}},
	} {
		t.Run(test.where, func(t *testing.T) {
			fake := &panickingExecutor{testExecutor: &testExecutor{name: test.name, array: test.array}, where: test.where}
			type report struct {
				value any
				stack string
			}
			reports := make(chan report, len(test.jobs))
			callbacks := testCallbacks()
			callbacks.Panicked = func(recovered any, stack []byte) {
				reports <- report{recovered, string(stack)}
				runtime.Goexit()
			}
			dispatcher := NewDispatcher("/runs/run-1", model.Queue{}, DispatchOptions{
				LocalConcurrency: 2, BatchMaxActive: 2,
				ResolveExecutor: func(string) (executor.JobExecutor, bool) { return fake, true }, Callbacks: callbacks,
			}, nil)
			dispatcher.Start(test.jobs, func(model.JobResult) {})
			select {
			case got := <-reports:
				if !strings.Contains(got.value.(string), "exploded") || !strings.Contains(got.stack, "panicking") {
					t.Fatalf("Panicked(%v) with stack:\n%s\nwant the executor's panic and a stack through it", got.value, got.stack)
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("a panic in %s did not reach Callbacks.Panicked", test.where)
			}
		})
	}
}
