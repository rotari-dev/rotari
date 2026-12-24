package run

import (
	"fmt"
	"math/rand/v2"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
)

// DispatchOptions configures a Dispatcher.
type DispatchOptions struct {
	Interrupt <-chan struct{}
	// LocalConcurrency and BatchMaxActive are the lane limits used when
	// Settings sets none; 0 means no limit.
	LocalConcurrency  int
	BatchMaxActive    int
	RequestedExecutor string
	ExecutorOptions   []string
	Settings          executor.RunSettingsMap
	ResolveExecutor   func(name string) (executor.JobExecutor, bool)
	Callbacks         BatchLaneCallbacks
	// ExtraExecutorOptions returns options appended to a job's effective
	// executor options, such as those resubmit requests added. Optional.
	ExtraExecutorOptions func(jobID string) []string
	// TotalLimit bounds all the run's running jobs, on every executor; 0
	// is none.
	TotalLimit int
	// TagLimits bounds, for each tag key, the run's running jobs of each
	// value of that tag; jobs without the tag are not bound by it.
	TagLimits map[string]int
	// SharedLimits counts the run's jobs against the concurrency limits it
	// shares with other runs; nil when it has none.
	SharedLimits Limits
	// Admit, when set, is asked for each attempt just before it is
	// submitted. It returns why the attempt may not start, such as a usage
	// budget that is used up, which then is the attempt's failure; "" lets
	// it start. Optional.
	Admit func(job model.JobSpec) string
}

// BatchLaneCallbacks lets scheduler lanes check and record cancellation of
// jobs that have not been submitted yet.
type BatchLaneCallbacks struct {
	// ValidatedJobDir resolves a job directory for scheduler submission checks.
	ValidatedJobDir func(runDir, jobID string) (string, error)
	// RecordSubmissionIntent writes the attempt's origin before an executor
	// can launch or submit it.
	RecordSubmissionIntent func(job model.JobSpec) error
	JobCancelled           func(jobDir string) bool
	RecordCancelled        func(jobDir string, job model.JobSpec) model.JobResult
	// CancelSubmitted cancels job, just submitted, through canceller when a
	// cancel reached it after the pre-start check. That cancel found the job
	// not submitted and could only record the request.
	CancelSubmitted func(job model.JobSpec, canceller executor.Canceller)
	// TaskStarted reports whether a task of a native scheduler array has
	// started running. A per-array limit counts started native tasks, which
	// the scheduler starts on its own, besides the tasks rotari submitted
	// one by one. Without it, every unfinished native task counts.
	TaskStarted func(job model.JobSpec) bool
	Logf        func(string, ...any)
	// Panicked, when set, receives a panic in one of the dispatcher's
	// goroutines (a lane's submission, a native array's submission, or the
	// wait for a submitted job) with its stack, before the panic goes on and
	// ends the process: the run logs it with its ID. Optional.
	Panicked func(recovered any, stack []byte)
	// Warnf, when set, takes the executors' warnings; see
	// executor.WarningConfigurer.
	Warnf func(string, ...any)
}

// arrayRecheckInterval is how often a lane looks again at the native tasks
// of an array whose limit holds back a task, since the scheduler starts
// them without telling rotari.
var arrayRecheckInterval = 2 * time.Second

// limitRecheckInterval is how often, plus up to half of it at random, a
// lane looks again at the jobs it holds queued: at those a limit other than
// its own holds back, since other runs free their slots without telling it,
// and at cancels that reached any queued job, which would otherwise be
// recorded only once a slot frees.
var limitRecheckInterval = 2 * time.Second

// Dispatcher runs jobs on one lane per executor for the whole run. Each lane
// starts queued jobs in the order they became ready, up to its concurrency,
// and a finished job frees its slot for the next queued job at once.
type Dispatcher struct {
	runDir          string
	queue           model.Queue
	options         DispatchOptions
	onStart         func(model.JobSpec)
	defaultExecutor string
	// limits are the run's limits other than its lanes' own: its total and
	// tag limits and the limits it shares with other runs; nil when it has
	// none of them.
	limits Limits

	mu    sync.Mutex
	lanes map[string]*lane

	// submitMu orders submissions against UpdateUnsubmitted: claimed holds
	// the jobs whose current attempt has been, or is being, submitted, and
	// a submission claims its jobs and reads their options under submitMu.
	submitMu sync.Mutex
	claimed  map[string]bool
}

type lane struct {
	interrupt <-chan struct{}
	name      string
	executor  executor.JobExecutor
	local     bool
	// panicked receives a panic in the lane's goroutines (see guarded).
	panicked func(any, []byte)
	// limits are the run's limits other than its lanes' own (see
	// Dispatcher.limits); with them, wake starts what other lanes can start
	// once a slot of the limits is free. cancelled reports whether a cancel
	// reached a queued job, and recordCancelled records the result of such
	// a job (Dispatcher.cancelledBeforeStart).
	limits          Limits
	cancelled       func(model.JobSpec) bool
	recordCancelled func(model.JobSpec) (model.JobResult, bool)
	wake            func(except *lane)

	mu sync.Mutex
	// capacity is the lane's limit, 0 for none.
	capacity int
	active   int
	queue    []laneTask
	// lastSubmitted closes once the most recently started job has been
	// submitted; the next job waits for it, so submissions keep queue order.
	lastSubmitted chan struct{}
	// arrays holds the per-array limits of the lane's array jobs, by array
	// group.
	arrays map[string]*arrayGate
	// taskStarted is BatchLaneCallbacks.TaskStarted.
	taskStarted func(job model.JobSpec) bool
	// recheck is set while a timer to look at native tasks again is pending.
	recheck bool
	// queueRecheck is set while a timer to look at the queued jobs is
	// pending (recheckQueued).
	queueRecheck bool
}

// arrayGate counts the running tasks of one array that has a limit
// (model.JobSpec.ArrayConcurrency): tasks rotari submitted one by one, and
// tasks of a native scheduler array, which the scheduler starts by itself
// and which count once started. The scheduler limits the native array on
// its own, so the count can exceed the limit only when a task submitted one
// by one, such as a retry, starts just before the scheduler starts another
// native task.
type arrayGate struct {
	limit  int
	single int
	native map[string]model.JobSpec
}

// running counts the gate's running tasks. The caller holds the lane's mu.
func (selected *lane) running(gate *arrayGate) int {
	count := gate.single
	for _, job := range gate.native {
		if selected.taskStarted == nil || selected.taskStarted(job) {
			count++
		}
	}
	return count
}

// gate returns the limit of job's array, or nil when it has none. The
// caller holds mu.
func (selected *lane) gate(job model.JobSpec) *arrayGate {
	if job.ArrayGroup == "" || job.ArrayConcurrency <= 0 {
		return nil
	}
	if selected.arrays == nil {
		selected.arrays = make(map[string]*arrayGate)
	}
	existing, ok := selected.arrays[job.ArrayGroup]
	if !ok {
		existing = &arrayGate{limit: job.ArrayConcurrency, native: make(map[string]model.JobSpec)}
		selected.arrays[job.ArrayGroup] = existing
	}
	return existing
}

// laneTask runs one queued job and returns its result; done reports it.
// run submits the job, calls submitted once it has been submitted (or has
// ended without a submission), and waits for its result.
type laneTask struct {
	job  model.JobSpec
	run  func(submitted func()) model.JobResult
	done func(model.JobResult)
	// preserveCount keeps an adopted submission's shared-limit reservation
	// if this coordinator is superseded while it waits for the job.
	preserveCount bool
	// limited is set once the run's limits count the job; err, when the
	// limits could not be checked, fails it unsubmitted.
	limited bool
	err     error
}

// enqueue queues jobs; each starts once a slot is free, in queue order,
// for a task of an array with a limit once the array has room, and, under
// the run's other limits, once they have room.
func (selected *lane) enqueue(tasks ...laneTask) {
	selected.mu.Lock()
	selected.queue = append(selected.queue, tasks...)
	selected.startQueued()
	selected.mu.Unlock()
}

// counting reports whether other tasks of the tasks' array than these are
// already counted against its limit.
func (selected *lane) counting(tasks []model.JobSpec) bool {
	selected.mu.Lock()
	defer selected.mu.Unlock()
	gate := selected.gate(tasks[0])
	if gate == nil {
		return false
	}
	if gate.single > 0 {
		return true
	}
	own := make(map[string]bool, len(tasks))
	for _, task := range tasks {
		own[task.ID] = true
	}
	for id := range gate.native {
		if !own[id] {
			return true
		}
	}
	return false
}

// addNative counts tasks submitted as one native array against their
// array's limit until each reports its result.
func (selected *lane) addNative(tasks []model.JobSpec) {
	selected.mu.Lock()
	defer selected.mu.Unlock()
	for _, task := range tasks {
		if gate := selected.gate(task); gate != nil {
			gate.native[task.ID] = task
		}
	}
}

// removeNative stops counting a native task and starts queued jobs its
// slot lets through.
func (selected *lane) removeNative(task model.JobSpec) {
	selected.mu.Lock()
	defer selected.mu.Unlock()
	if gate := selected.gate(task); gate != nil {
		delete(gate.native, task.ID)
	}
	selected.startQueued()
}

// next removes and returns the first queued task that may start: the lane
// has a free slot, the task's array, if limited, has room, and so do the
// run's other limits. A task held back by its array or another limit does
// not hold back later tasks. The caller holds mu.
func (selected *lane) next() (laneTask, *arrayGate, bool) {
	if interrupted(selected.interrupt) {
		return laneTask{}, nil, false
	}
	if selected.capacity > 0 && selected.active >= selected.capacity {
		if len(selected.queue) > 0 {
			selected.recheckQueued()
		}
		return laneTask{}, nil, false
	}
	waitingOnNative := false
	var candidates []int
	for index, task := range selected.queue {
		gate := selected.gate(task.job)
		if gate != nil && selected.running(gate) >= gate.limit {
			if len(gate.native) > 0 {
				waitingOnNative = true
			}
			continue
		}
		if selected.limits != nil {
			candidates = append(candidates, index)
			continue
		}
		selected.queue = append(selected.queue[:index:index], selected.queue[index+1:]...)
		return task, gate, true
	}
	if len(candidates) > 0 {
		if task, ok := selected.nextLimited(candidates); ok {
			return task, selected.gate(task.job), true
		}
	}
	if len(selected.queue) > 0 {
		selected.recheckQueued()
	}
	if waitingOnNative && !selected.recheck {
		selected.recheck = true
		time.AfterFunc(arrayRecheckInterval, func() {
			selected.mu.Lock()
			selected.recheck = false
			selected.startQueued()
			selected.mu.Unlock()
		})
	}
	return laneTask{}, nil, false
}

// nextLimited removes and returns the first of the candidate tasks,
// indexes into the queue, that the run's limits have room for, counted
// against them. When none fits, next looks again later. A failure to check
// the limits fails the first candidate. The caller holds mu.
func (selected *lane) nextLimited(candidates []int) (laneTask, bool) {
	jobs := make([]model.JobSpec, len(candidates))
	for position, index := range candidates {
		jobs[position] = selected.queue[index].job
	}
	position, err := selected.limits.Acquire(selected.name, jobs)
	if err != nil {
		position = 0
	} else if position < 0 || position >= len(candidates) {
		return laneTask{}, false
	}
	index := candidates[position]
	task := selected.queue[index]
	selected.queue = append(selected.queue[:index:index], selected.queue[index+1:]...)
	if err != nil {
		task.err = fmt.Errorf("not submitted: cannot check the concurrency limits shared with other runs: %w", err)
	} else {
		task.limited = true
	}
	return task, true
}

// recheckQueued looks again, after limitRecheckInterval and some jitter,
// at the queued jobs: the cancel of those a cancel reached is recorded at
// once, without a slot, and the rest start if the lane and the limits now
// have room. next arms it whenever it leaves jobs queued. The caller holds
// mu.
func (selected *lane) recheckQueued() {
	if selected.queueRecheck {
		return
	}
	selected.queueRecheck = true
	delay := limitRecheckInterval + time.Duration(rand.Int64N(int64(limitRecheckInterval/2)+1))
	time.AfterFunc(delay, func() {
		selected.mu.Lock()
		jobs := make([]model.JobSpec, len(selected.queue))
		for index, task := range selected.queue {
			jobs[index] = task.job
		}
		selected.mu.Unlock()
		// Checking for cancels reads files, so other lanes and finishing
		// jobs must not wait for it.
		cancelled := make(map[string]bool)
		for _, job := range jobs {
			if interrupted(selected.interrupt) {
				break
			}
			if selected.cancelled(job) {
				cancelled[taskKey(job)] = true
			}
		}
		selected.mu.Lock()
		selected.queueRecheck = false
		var claimed []laneTask
		if len(cancelled) > 0 {
			kept := selected.queue[:0]
			for _, task := range selected.queue {
				if cancelled[taskKey(task.job)] {
					claimed = append(claimed, task)
				} else {
					kept = append(kept, task)
				}
			}
			clear(selected.queue[len(kept):])
			selected.queue = kept
		}
		selected.mu.Unlock()
		// A job whose cancel was withdrawn meanwhile, as a resubmit does,
		// goes back to the queue.
		requeued := make([]laneTask, 0, len(claimed))
		for _, task := range claimed {
			result, stopped := selected.recordCancelled(task.job)
			if !stopped {
				requeued = append(requeued, task)
			} else if !interrupted(selected.interrupt) {
				task.done(result)
			}
		}
		selected.enqueue(requeued...)
	})
}

func taskKey(job model.JobSpec) string {
	return job.ID + "\x00" + job.AttemptID
}

// startQueued starts queued jobs while slots are free. The caller holds mu.
func (selected *lane) startQueued() {
	for {
		task, gate, ok := selected.next()
		if !ok {
			return
		}
		selected.start(task, gate)
	}
}

// start runs a task taken off the queue in a slot of the lane and, when
// set, of its array's gate. The caller holds mu.
func (selected *lane) start(task laneTask, gate *arrayGate) {
	selected.active++
	if gate != nil {
		gate.single++
	}
	previous := selected.lastSubmitted
	submitted := make(chan struct{})
	selected.lastSubmitted = submitted
	go guarded(selected.panicked, func() {
		var once sync.Once
		var submittedToExecutor atomic.Bool
		markSubmitted := func() {
			once.Do(func() {
				submittedToExecutor.Store(true)
				close(submitted)
			})
		}
		finish := func() {
			once.Do(func() { close(submitted) })
			// The attempt has ended or was never submitted: one that the
			// executor still waits for when the coordinator stops never
			// gets here, and stays counted.
			keepCount := interrupted(selected.interrupt) && (task.preserveCount || submittedToExecutor.Load())
			if task.limited && !keepCount {
				selected.limits.Release(task.job)
			}
			selected.mu.Lock()
			selected.active--
			if gate != nil {
				gate.single--
			}
			selected.startQueued()
			selected.mu.Unlock()
			if task.limited {
				selected.wake(selected)
			}
		}
		if task.err != nil && !interrupted(selected.interrupt) {
			finish()
			task.done(model.JobResult{ID: task.job.ID, AttemptID: task.job.AttemptID, Command: task.job.Command, ExitCode: 1, Error: task.err.Error()})
			return
		}
		// Jobs that start together would otherwise race to the scheduler;
		// submitting after the previous job keeps the scheduler's
		// submission order, which it uses for priority, equal to queue
		// order. Waiting for results still happens in parallel.
		if previous != nil {
			select {
			case <-previous:
			case <-selected.interrupt:
				finish()
				return
			}
		}
		if interrupted(selected.interrupt) {
			finish()
			return
		}
		result := task.run(markSubmitted)
		// Free the slot before reporting, so the next queued job starts
		// while the result is being handled.
		finish()
		task.done(result)
	})
}

// guarded runs f, handing a panic in it and its stack to panicked, when set,
// before raising the panic again: a dispatcher goroutine's panic still ends
// the process, but the run logs it first.
func guarded(panicked func(any, []byte), f func()) {
	if panicked != nil {
		defer func() {
			if recovered := recover(); recovered != nil {
				panicked(recovered, debug.Stack())
				panic(recovered)
			}
		}()
	}
	f()
}

// NewDispatcher returns a Dispatcher for a run. onStart, when set, is called
// once a job has been submitted.
func NewDispatcher(runDir string, queue model.Queue, options DispatchOptions, onStart func(model.JobSpec)) *Dispatcher {
	defaultExecutor := options.RequestedExecutor
	if defaultExecutor == "" {
		defaultExecutor = queue.DefaultExecutor
	}
	if defaultExecutor == "" {
		defaultExecutor = "local"
	}
	return &Dispatcher{runDir: runDir, queue: queue, options: options, onStart: onStart, defaultExecutor: defaultExecutor, lanes: make(map[string]*lane), claimed: make(map[string]bool), limits: newLimits(options)}
}

func (dispatcher *Dispatcher) lane(name string) (*lane, bool) {
	dispatcher.mu.Lock()
	defer dispatcher.mu.Unlock()
	if existing, ok := dispatcher.lanes[name]; ok {
		return existing, true
	}
	jobExecutor, ok := dispatcher.options.ResolveExecutor(name)
	if !ok {
		return nil, false
	}
	created := &lane{name: name, executor: configuredExecutor(jobExecutor, dispatcher.options.Settings[name], dispatcher.options.Callbacks.Warnf), local: name == "local", taskStarted: dispatcher.options.Callbacks.TaskStarted, interrupt: dispatcher.options.Interrupt, panicked: dispatcher.options.Callbacks.Panicked}
	created.cancelled, created.recordCancelled = dispatcher.cancelRequested, dispatcher.cancelledBeforeStart
	if dispatcher.limits != nil {
		created.limits, created.wake = dispatcher.limits, dispatcher.wake
	}
	created.capacity, _ = dispatcher.options.Settings.LaneLimit(name, dispatcher.options.LocalConcurrency, dispatcher.options.BatchMaxActive)
	dispatcher.lanes[name] = created
	return created, true
}

// Start runs jobs that became ready together and calls done once per job,
// from another goroutine, with its result. Array tasks that are ready
// together go to the scheduler as one native array when it supports that.
func (dispatcher *Dispatcher) Start(jobs []model.JobSpec, done func(model.JobResult)) {
	// Each job starts a new attempt, which has not been submitted; its
	// earlier attempt was claimed, if at all, before it reported a result.
	dispatcher.submitMu.Lock()
	for _, job := range jobs {
		delete(dispatcher.claimed, job.ID)
	}
	dispatcher.submitMu.Unlock()
	order := make([]string, 0)
	grouped := make(map[string][]model.JobSpec)
	for _, job := range jobs {
		name := job.Executor
		if name == "" {
			name = dispatcher.defaultExecutor
		}
		if _, ok := grouped[name]; !ok {
			order = append(order, name)
		}
		grouped[name] = append(grouped[name], job)
	}
	for _, name := range order {
		executorJobs := grouped[name]
		selected, ok := dispatcher.lane(name)
		if !ok {
			for _, job := range executorJobs {
				result := model.JobResult{ID: job.ID, AttemptID: job.AttemptID, Command: job.Command, ExitCode: 1, Error: fmt.Sprintf("unsupported executor: %s", name)}
				go done(result)
			}
			continue
		}
		if selected.local {
			tasks := make([]laneTask, 0, len(executorJobs))
			for _, job := range executorJobs {
				job := job
				tasks = append(tasks, laneTask{job: job, run: func(submitted func()) model.JobResult { return dispatcher.runLocal(selected, job, submitted) }, done: done})
			}
			selected.enqueue(tasks...)
			continue
		}
		dispatcher.startBatch(selected, executorJobs, done)
	}
}

// Reattach waits for an attempt that an earlier coordinator already
// submitted. It reserves lane and run-level capacity without acquiring a
// second shared-limit entry.
func (dispatcher *Dispatcher) Reattach(job model.JobSpec, wait func() model.JobResult, done func(model.JobResult)) bool {
	name := job.Executor
	if name == "" {
		name = dispatcher.defaultExecutor
	}
	selected, ok := dispatcher.lane(name)
	if !ok {
		return false
	}
	if adopter, ok := dispatcher.limits.(interface{ Adopt(model.JobSpec) }); ok {
		adopter.Adopt(job)
	}
	selected.mu.Lock()
	gate := selected.gate(job)
	if gate != nil {
		gate.single++
	}
	selected.start(laneTask{
		job: job, done: done, limited: dispatcher.limits != nil, preserveCount: true,
		run: func(submitted func()) model.JobResult {
			submitted()
			result := wait()
			result.AttemptID = job.AttemptID
			return result
		},
	}, gate)
	selected.mu.Unlock()
	return true
}

// wake starts what lanes other than except can start, once a job freed a
// slot of the run's limits.
func (dispatcher *Dispatcher) wake(except *lane) {
	dispatcher.mu.Lock()
	lanes := make([]*lane, 0, len(dispatcher.lanes))
	for _, other := range dispatcher.lanes {
		if other != except {
			lanes = append(lanes, other)
		}
	}
	dispatcher.mu.Unlock()
	for _, other := range lanes {
		other.mu.Lock()
		other.startQueued()
		other.mu.Unlock()
	}
}

// CancelRequested reports whether a cancel reached job, which is not
// submitted, such as one waiting out its retry delay (EngineOptions.RetryCancelled).
func (dispatcher *Dispatcher) CancelRequested(job model.JobSpec) bool {
	return dispatcher.cancelRequested(job)
}

// cancelRequested reports whether a cancel reached job, which has not been
// submitted, or its directory is invalid; cancelledBeforeStart then
// records its result. It records nothing itself.
func (dispatcher *Dispatcher) cancelRequested(job model.JobSpec) bool {
	callbacks := dispatcher.options.Callbacks
	jobDir, err := callbacks.ValidatedJobDir(dispatcher.runDir, job.ID)
	return err != nil || callbacks.JobCancelled(jobDir)
}

// cancelledBeforeStart reports the result of a job that is not submitted: one
// that a cancel reached while it waited, which records a cancelled result
// and never starts, or one whose job directory is invalid. Every path that
// submits jobs checks it first.
func (dispatcher *Dispatcher) cancelledBeforeStart(job model.JobSpec) (model.JobResult, bool) {
	if interrupted(dispatcher.options.Interrupt) {
		return model.JobResult{}, true
	}
	callbacks := dispatcher.options.Callbacks
	jobDir, err := callbacks.ValidatedJobDir(dispatcher.runDir, job.ID)
	if err != nil {
		return model.JobResult{ID: job.ID, AttemptID: job.AttemptID, Command: job.Command, ExitCode: 1, Error: err.Error()}, true
	}
	if !callbacks.JobCancelled(jobDir) {
		return model.JobResult{}, false
	}
	result := callbacks.RecordCancelled(jobDir, job)
	result.AttemptID = job.AttemptID
	return result, true
}

// refusedStart reports the result of a job that Admit does not let start.
// Every path that submits jobs checks it, after cancelledBeforeStart and
// before the submission leaves a record.
func (dispatcher *Dispatcher) refusedStart(job model.JobSpec) (model.JobResult, bool) {
	if dispatcher.options.Admit == nil {
		return model.JobResult{}, false
	}
	reason := dispatcher.options.Admit(job)
	if reason == "" {
		return model.JobResult{}, false
	}
	return model.JobResult{ID: job.ID, AttemptID: job.AttemptID, Command: job.Command, ExitCode: 1, Error: reason}, true
}

// afterSubmit acts on a cancel that reached job while it was submitted.
func (dispatcher *Dispatcher) afterSubmit(selected *lane, job model.JobSpec) {
	cancelSubmitted := dispatcher.options.Callbacks.CancelSubmitted
	if canceller, ok := selected.executor.(executor.Canceller); ok && cancelSubmitted != nil {
		cancelSubmitted(job, canceller)
	}
	if dispatcher.onStart != nil {
		dispatcher.onStart(job)
	}
}

func (dispatcher *Dispatcher) runLocal(selected *lane, job model.JobSpec, submitted func()) model.JobResult {
	if result, stopped := dispatcher.cancelledBeforeStart(job); stopped {
		return result
	}
	if result, refused := dispatcher.refusedStart(job); refused {
		return result
	}
	var result model.JobResult
	dispatcher.claim(selected, job)
	if err := dispatcher.recordSubmissionIntent(job); err != nil {
		submitted()
		return submissionIntentFailure(job, err)
	}
	handle, err := selected.executor.Submit(dispatcher.runDir, job, nil)
	submitted()
	if err != nil {
		result = executor.SubmissionResult(job, err)
	} else {
		dispatcher.afterSubmit(selected, job)
		result = selected.executor.Wait(dispatcher.runDir, handle)
	}
	result.AttemptID = job.AttemptID
	return result
}

func (dispatcher *Dispatcher) startBatch(selected *lane, jobs []model.JobSpec, done func(model.JobResult)) {
	var tasks []laneTask
	defer func() {
		if len(tasks) > 0 {
			selected.enqueue(tasks...)
		}
	}()
	for start := 0; start < len(jobs); {
		if jobs[start].ArrayGroup != "" {
			end := start + 1
			for end < len(jobs) && jobs[end].ArrayGroup == jobs[start].ArrayGroup {
				end++
			}
			if dispatcher.canSubmitArray(selected, jobs[start:end]) {
				// Count the tasks against their array's limit before
				// submitting, so tasks of the array that start meanwhile
				// see them.
				selected.addNative(jobs[start:end])
				arrayTasks := jobs[start:end]
				go guarded(selected.panicked, func() { dispatcher.runArray(selected, arrayTasks, done) })
				start = end
				continue
			}
		}
		job := jobs[start]
		tasks = append(tasks, laneTask{job: job, run: func(submitted func()) model.JobResult { return dispatcher.runBatchJob(selected, job, submitted) }, done: done})
		start++
	}
}

func (dispatcher *Dispatcher) canSubmitArray(selected *lane, tasks []model.JobSpec) bool {
	if _, ok := selected.executor.(executor.ArraySubmitter); !ok {
		return false
	}
	// The run's limits count each task, so tasks go one by one through
	// the lane, which counts them.
	if dispatcher.limits != nil {
		return false
	}
	// A native array takes one set of options, so tasks a resubmit gave
	// options of their own go one by one.
	if !dispatcher.sameOptions(selected, tasks) {
		return false
	}
	// A limited array goes to the scheduler as one array only when the
	// scheduler can enforce the limit; otherwise its tasks are submitted one
	// by one through the lane, which enforces it.
	// A scheduler's limit covers one native array, so tasks that join an
	// array with tasks already counted, such as retries, go one by one too.
	if tasks[0].ArrayConcurrency > 0 {
		throttler, ok := selected.executor.(executor.ArrayThrottler)
		if !ok || !throttler.SupportsArrayThrottle() || selected.counting(tasks) {
			return false
		}
	}
	if CompleteArrayGroup(tasks, tasks[0].ArrayFirst, tasks[0].ArrayLast) {
		return true
	}
	supporter, ok := selected.executor.(executor.SparseArraySupporter)
	return ok && supporter.SupportsSparseArray()
}

// sameOptions reports whether every task takes the options of the first.
func (dispatcher *Dispatcher) sameOptions(selected *lane, tasks []model.JobSpec) bool {
	options := dispatcher.jobOptions(selected, tasks[0])
	for _, task := range tasks[1:] {
		if !slices.Equal(dispatcher.jobOptions(selected, task), options) {
			return false
		}
	}
	return true
}

// claim marks jobs as being submitted, so UpdateUnsubmitted no longer
// changes them, and returns the options of the first, read under the same
// lock: an update either reaches the submission or is refused.
func (dispatcher *Dispatcher) claim(selected *lane, jobs ...model.JobSpec) []string {
	dispatcher.submitMu.Lock()
	defer dispatcher.submitMu.Unlock()
	for _, job := range jobs {
		dispatcher.claimed[job.ID] = true
	}
	return dispatcher.jobOptions(selected, jobs[0])
}

// claimArray claims tasks for one native array and returns their options,
// or reports false when they can no longer go as one: a resubmit may have
// given some of them options since startBatch grouped them, and regroup
// asks for every check of canSubmitArray, for tasks some of which were
// left out.
func (dispatcher *Dispatcher) claimArray(selected *lane, tasks []model.JobSpec, regroup bool) ([]string, bool) {
	dispatcher.submitMu.Lock()
	defer dispatcher.submitMu.Unlock()
	if regroup && !dispatcher.canSubmitArray(selected, tasks) || !regroup && !dispatcher.sameOptions(selected, tasks) {
		return nil, false
	}
	for _, task := range tasks {
		dispatcher.claimed[task.ID] = true
	}
	return dispatcher.jobOptions(selected, tasks[0]), true
}

// UpdateUnsubmitted calls update and reports true when jobID's current
// attempt has not been submitted yet, such as a job queued behind its
// executor's concurrency limit: its submission then reads the options
// update recorded. Once the attempt has been or is being submitted, it
// reports false without calling update.
func (dispatcher *Dispatcher) UpdateUnsubmitted(jobID string, update func()) bool {
	dispatcher.submitMu.Lock()
	defer dispatcher.submitMu.Unlock()
	if dispatcher.claimed[jobID] {
		return false
	}
	update()
	return true
}

func (dispatcher *Dispatcher) jobOptions(selected *lane, job model.JobSpec) []string {
	options := dispatcher.options.Settings.JobOptions(selected.name, job.ExecutorOptions, dispatcher.options.ExecutorOptions, dispatcher.queue.DefaultExecutorOptions)
	if dispatcher.options.ExtraExecutorOptions != nil {
		if extra := dispatcher.options.ExtraExecutorOptions(job.ID); len(extra) > 0 {
			return append(append([]string(nil), options...), extra...)
		}
	}
	return options
}

// runArray submits tasks as one native array. Like before, an array does not
// take concurrency slots; the scheduler limits its tasks, and an array's own
// limit (ArrayConcurrency) is passed to the scheduler, which enforces it.
// Its tasks still count against that limit for tasks of the same array
// submitted one by one later, such as retries.
func (dispatcher *Dispatcher) runArray(selected *lane, tasks []model.JobSpec, done func(model.JobResult)) {
	if interrupted(dispatcher.options.Interrupt) {
		return
	}
	// Cancelled tasks are left out of the native array. The rest are
	// submitted one by one if the array they leave cannot be submitted, or
	// if a resubmit has since given some of them options of their own.
	remaining := tasks[:0:0]
	for _, task := range tasks {
		if result, stopped := dispatcher.cancelledBeforeStart(task); stopped {
			selected.removeNative(task)
			dispatcher.logFailure(result)
			done(result)
			continue
		}
		remaining = append(remaining, task)
	}
	if len(remaining) == 0 {
		return
	}
	options, grouped := dispatcher.claimArray(selected, remaining, len(remaining) < len(tasks))
	if !grouped {
		single := make([]laneTask, 0, len(remaining))
		for _, job := range remaining {
			job := job
			selected.removeNative(job)
			single = append(single, laneTask{job: job, run: func(submitted func()) model.JobResult { return dispatcher.runBatchJob(selected, job, submitted) }, done: done})
		}
		selected.enqueue(single...)
		return
	}
	// Tasks refused here are left out too. The rest still go as one array:
	// a task left out changes no option the others share.
	admitted := remaining[:0:0]
	for _, task := range remaining {
		if result, refused := dispatcher.refusedStart(task); refused {
			selected.removeNative(task)
			dispatcher.logFailure(result)
			done(result)
			continue
		}
		admitted = append(admitted, task)
	}
	if len(admitted) == 0 {
		return
	}
	tasks = admitted
	if interrupted(dispatcher.options.Interrupt) {
		return
	}
	submitter := selected.executor.(executor.ArraySubmitter)
	for _, job := range tasks {
		if err := dispatcher.recordSubmissionIntent(job); err != nil {
			for _, failed := range tasks {
				selected.removeNative(failed)
				done(submissionIntentFailure(failed, fmt.Errorf("job %s: %w", job.ID, err)))
			}
			return
		}
	}
	handles, err := submitter.SubmitArray(dispatcher.runDir, tasks, options)
	if err != nil {
		for _, job := range tasks {
			selected.removeNative(job)
			done(executor.SubmissionResult(job, err))
		}
		return
	}
	for _, job := range tasks {
		dispatcher.afterSubmit(selected, job)
	}
	var waiters sync.WaitGroup
	for _, handle := range handles {
		waiters.Add(1)
		go guarded(selected.panicked, func() {
			defer waiters.Done()
			result := selected.executor.Wait(dispatcher.runDir, handle)
			result.AttemptID = handle.Job.AttemptID
			dispatcher.logFailure(result)
			selected.removeNative(handle.Job)
			done(result)
		})
	}
	waiters.Wait()
}

func (dispatcher *Dispatcher) runBatchJob(selected *lane, job model.JobSpec, submitted func()) model.JobResult {
	result := dispatcher.submitAndWait(selected, job, submitted)
	result.AttemptID = job.AttemptID
	dispatcher.logFailure(result)
	return result
}

func (dispatcher *Dispatcher) submitAndWait(selected *lane, job model.JobSpec, submitted func()) model.JobResult {
	if result, stopped := dispatcher.cancelledBeforeStart(job); stopped {
		return result
	}
	if result, refused := dispatcher.refusedStart(job); refused {
		return result
	}
	options := dispatcher.claim(selected, job)
	if err := dispatcher.recordSubmissionIntent(job); err != nil {
		return submissionIntentFailure(job, err)
	}
	handle, err := selected.executor.Submit(dispatcher.runDir, job, options)
	submitted()
	if err != nil {
		return executor.SubmissionResult(job, err)
	}
	dispatcher.afterSubmit(selected, job)
	return selected.executor.Wait(dispatcher.runDir, handle)
}

func (dispatcher *Dispatcher) recordSubmissionIntent(job model.JobSpec) error {
	if dispatcher.options.Callbacks.RecordSubmissionIntent == nil {
		return nil
	}
	return dispatcher.options.Callbacks.RecordSubmissionIntent(job)
}

func submissionIntentFailure(job model.JobSpec, err error) model.JobResult {
	return model.JobResult{
		ID: job.ID, AttemptID: job.AttemptID, Command: job.Command,
		ExitCode: 1, Error: fmt.Sprintf("record submission intent: %v", err),
	}
}

func (dispatcher *Dispatcher) logFailure(result model.JobResult) {
	if result.ExitCode != 0 && dispatcher.options.Callbacks.Logf != nil {
		dispatcher.options.Callbacks.Logf("fail job=%s exit=%d command=%s\n", result.ID, result.ExitCode, strings.Join(result.Command, " "))
	}
}
