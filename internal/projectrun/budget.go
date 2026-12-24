package projectrun

import (
	"path/filepath"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/budget"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// budgetCheckInterval is how often a run looks whether an hours budget was
// used up while its submitted jobs wait to start.
var budgetCheckInterval = 5 * time.Second

// budgetWatch applies usage budgets to one run: it decides whether each
// attempt may start and, once hours are used up, stops those the scheduler
// has not started.
type budgetWatch struct {
	runner Runner
	paths  state.ProjectPaths
	runID  string
	runDir string
	gate   *budget.Gate

	stop chan struct{}
	done sync.WaitGroup

	mu sync.Mutex
	// inFlight are the attempts let start that have not been seen to start,
	// ended, or been asked to stop.
	inFlight map[string]model.JobSpec
}

func newBudgetWatch(runner Runner, paths state.ProjectPaths, runID, runDir string, runBudget *budget.Table) *budgetWatch {
	watch := &budgetWatch{
		runner: runner, paths: paths, runID: runID, runDir: runDir,
		gate: budget.NewGate(runner.Store, paths, runID, runBudget),
		stop: make(chan struct{}), inFlight: map[string]model.JobSpec{},
	}
	watch.done.Add(1)
	go func() {
		defer watch.done.Done()
		ticker := time.NewTicker(budgetCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-watch.stop:
				return
			case <-ticker.C:
				watch.check()
			}
		}
	}()
	return watch
}

func (watch *budgetWatch) close() {
	close(watch.stop)
	watch.done.Wait()
}

func budgetAttemptKey(job model.JobSpec) string {
	return job.ID + "\x00" + job.AttemptID
}

// admit returns why job may not start, "" when it may.
func (watch *budgetWatch) admit(job model.JobSpec) string {
	reason := watch.gate.Admit(job)
	if reason == "" {
		watch.track(job)
	}
	return reason
}

func (watch *budgetWatch) track(job model.JobSpec) {
	watch.mu.Lock()
	defer watch.mu.Unlock()
	watch.inFlight[budgetAttemptKey(job)] = job
}

func (watch *budgetWatch) ended(job model.JobSpec) {
	watch.mu.Lock()
	defer watch.mu.Unlock()
	delete(watch.inFlight, budgetAttemptKey(job))
}

// check asks for each attempt submitted and not started to be stopped when a
// budget no longer allows it. The wait for its scheduler job does so, since
// it knows whether the scheduler still holds the job.
func (watch *budgetWatch) check() {
	watch.mu.Lock()
	jobs := make([]model.JobSpec, 0, len(watch.inFlight))
	for _, job := range watch.inFlight {
		jobs = append(jobs, job)
	}
	watch.mu.Unlock()
	if len(jobs) == 0 || !watch.gate.Active() {
		return
	}
	for _, job := range jobs {
		attemptDir, err := state.AttemptJobDir(watch.runDir, job)
		if err != nil {
			continue
		}
		if _, started := executor.LoadWrapperStatus(watch.runner.Store, filepath.Join(attemptDir, "status.json")); started {
			watch.ended(job)
			continue
		}
		reason := watch.gate.Overdue(job)
		if reason == "" {
			continue
		}
		err = watch.runner.withOwnership(watch.paths, watch.runID, func() error {
			return executor.RequestUnstartedStop(watch.runner.Store, attemptDir, reason)
		})
		if err != nil {
			watch.runner.warnf("failed to stop job %s, which has not started, for a usage budget: %v", job.ID, err)
			continue
		}
		watch.ended(job)
	}
}
