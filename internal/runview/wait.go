package runview

import (
	"fmt"
	"strings"
	"sync"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/limits"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// WaitSnapshot uses the same observations as the rows being displayed. Only
// a pending job needs sibling observations (dependencies and occupied slots).
type WaitSnapshot struct {
	mu     sync.Mutex
	limits *model.RunConcurrency
	jobs   map[string]waitJob
}

// Wait explains why one unfinished job of an active run has not started.
// Reason is the one-line text views print; Kind is for programs.
type Wait struct {
	Reason string         `json:"-"`
	Kind   model.WaitKind `json:"kind"`
	// SchedulerReason is the scheduler's own recorded reason, such as
	// Slurm's Resources, as text from outside rotari made one line.
	SchedulerReason string `json:"scheduler_reason,omitempty"`
	// ObservedAt is when the scheduler state and reason were recorded.
	ObservedAt string `json:"observed_at,omitempty"`
}

// WaitSummary counts a run's waits by kind and the slots each executor's
// concurrency limit has occupied, from the same observations as the waits.
type WaitSummary struct {
	ByKind    map[model.WaitKind]int `json:"by_kind"`
	Executors map[string]LaneUse     `json:"executors"`
}

// LaneUse is how many of an executor's slots running, suspended and queued
// scheduler jobs occupy, against its limit (0 for none).
type LaneUse struct {
	Occupied int `json:"occupied"`
	Limit    int `json:"limit"`
}

type waitJob struct {
	status     string
	reason     string
	observedAt string
	slurm      bool
	native     bool
	unfinished bool
	// finalErr is why the job's final result could not be checked.
	finalErr error
}

func NewWaitSnapshot(limits *model.RunConcurrency, running bool) *WaitSnapshot {
	if !running {
		return nil
	}
	return &WaitSnapshot{limits: limits, jobs: make(map[string]waitJob)}
}

func (snapshot *WaitSnapshot) Observe(spec model.JobSpec, job jobstatus.Job) {
	if snapshot == nil {
		return
	}
	slurm := job.Attempt.Slurm
	final, finalErr := job.Final()
	snapshot.mu.Lock()
	defer snapshot.mu.Unlock()
	snapshot.jobs[spec.ID] = waitJob{
		status:     jobstatus.WithoutRecordedMark(job.DisplayStatus(spec)),
		reason:     job.Attempt.SchedulerReason,
		observedAt: job.Attempt.SchedulerObservedAt,
		slurm:      slurm != nil,
		native:     slurm != nil && strings.Contains(slurm.JobID, "_"),
		// A failed attempt may be between retries. Even a dependency that
		// accepts failure waits for the job's final result.
		unfinished: !job.Finished() || job.Attempt.Resubmitted || job.ExitCode != 0 && !final,
		finalErr:   finalErr,
	}
}

func (snapshot *WaitSnapshot) executor(spec model.JobSpec) string {
	if snapshot.jobs[spec.ID].slurm {
		return "slurm"
	}
	if spec.Executor == "" && snapshot.limits != nil {
		return snapshot.limits.DefaultExecutor
	}
	return spec.Executor
}

// Reasons reports recorded waits, not live scheduler probes. For a filtered
// or single-job view, fill in omitted siblings only if they can affect it.
func (snapshot *WaitSnapshot) Reasons(store state.Store, dir string, files state.RunSnapshot) (map[string]Wait, error) {
	waits, _, err := snapshot.waits(store, dir, files)
	return waits, err
}

// Summary returns the waits with their counts by kind and each executor's
// occupied slots. It is nil, as the waits are, for a run that is not active.
func (snapshot *WaitSnapshot) Summary(store state.Store, dir string, files state.RunSnapshot) (map[string]Wait, *WaitSummary, error) {
	waits, active, err := snapshot.waits(store, dir, files)
	if err != nil || snapshot == nil {
		return waits, nil, err
	}
	summary := &WaitSummary{ByKind: map[model.WaitKind]int{}, Executors: map[string]LaneUse{}}
	for _, wait := range waits {
		summary.ByKind[wait.Kind]++
	}
	if snapshot.limits != nil {
		for name, limit := range snapshot.limits.Executors {
			summary.Executors[name] = LaneUse{Occupied: active[name], Limit: limit.Limit}
		}
	}
	for name, count := range active {
		if _, ok := summary.Executors[name]; !ok && name != "" {
			summary.Executors[name] = LaneUse{Occupied: count}
		}
	}
	return waits, summary, nil
}

func (snapshot *WaitSnapshot) waits(store state.Store, dir string, files state.RunSnapshot) (map[string]Wait, map[string]int, error) {
	if snapshot == nil {
		return nil, nil, nil
	}
	var pending bool
	for _, job := range snapshot.jobs {
		if job.status == jobstatus.StatusPending {
			pending = true
			break
		}
	}
	specs := model.QueueToJobs(files.Commands.Commands)
	active, arrays := map[string]int{}, map[string]int{}
	// counted and tagged are the run's jobs its total and tag limits count.
	counted, tagged := 0, map[string]map[string]int{}
	byID := make(map[string]model.JobSpec, len(specs))
	waits := make(map[string]Wait)
	results := jobstatus.RecordedResults(files)
	for _, spec := range specs {
		job, seen := snapshot.jobs[spec.ID]
		if !seen && pending {
			_, jobDir, err := state.LatestAttempt(dir, spec.ID)
			if err != nil {
				return nil, nil, err
			}
			result, saved := results[spec.ID]
			snapshot.Observe(spec, jobstatus.ReadJob(store, jobDir, result, saved))
			job = snapshot.jobs[spec.ID]
		}
		byID[spec.ID] = spec
		name := snapshot.executor(spec)
		switch job.status {
		case "waiting":
			waits[spec.ID] = schedulerWait(name, job)
			fallthrough
		case "running", "suspended":
			// A native array bypasses the executor lane. On PBS and LSF
			// the view cannot distinguish individual tasks from native ones.
			if !job.native && !(spec.ArrayGroup != "" && (name == "pbs" || name == "lsf")) {
				active[name]++
			}
			if spec.ArrayGroup != "" && (!job.native || job.status != "waiting") {
				arrays[spec.ArrayGroup]++
			}
			counted++
			if snapshot.limits != nil {
				for key := range snapshot.limits.Tags {
					if value, ok := spec.Tags[key]; ok {
						if tagged[key] == nil {
							tagged[key] = map[string]int{}
						}
						tagged[key][value]++
					}
				}
			}
		}
	}
	// The records of the limits the run shares with other runs are read
	// once, and only for a pending job. A view that cannot read them shows
	// the other reasons; the run itself fails on such a record.
	var shared *limits.Snapshot
	sharedRead := snapshot.limits == nil || len(snapshot.limits.Shared) == 0
	for _, spec := range specs {
		if snapshot.jobs[spec.ID].status != jobstatus.StatusPending {
			continue
		}
		wait := Wait{Reason: "awaiting dispatch", Kind: model.WaitAwaitingDispatch}
		if !sharedRead {
			shared, _ = limits.Read(snapshot.limits.Shared, store)
			sharedRead = true
		}
		name := snapshot.executor(spec)
		if holding, held := shared.Holding(name, spec); held {
			wait = Wait{Reason: holding.String(), Kind: model.WaitRotariLimit}
		}
		if holding, held := snapshot.runHolding(spec, counted, tagged); held {
			wait = Wait{Reason: holding.String(), Kind: model.WaitRotariLimit}
		}
		if snapshot.limits != nil && (spec.ArrayGroup == "" || name == "local" || name == "ssh" || name == "sge" || name == "condor") {
			if limit := snapshot.limits.Executors[name].Limit; limit > 0 && active[name] >= limit {
				wait = Wait{Reason: fmt.Sprintf("%s concurrency limit (%d/%d)", name, active[name], limit), Kind: model.WaitRotariLimit}
			}
		}
		if limit := spec.ArrayConcurrency; limit > 0 && arrays[spec.ArrayGroup] >= limit {
			wait = Wait{Reason: fmt.Sprintf("array concurrency limit (%d/%d)", arrays[spec.ArrayGroup], limit), Kind: model.WaitRotariLimit}
		}
		for _, id := range spec.AllPrerequisites() {
			prerequisite := snapshot.jobs[id]
			if prerequisite.finalErr != nil && prerequisite.unfinished {
				return nil, nil, fmt.Errorf("dependency %s: %w", byID[id].Label(), prerequisite.finalErr)
			}
			if prerequisite.unfinished {
				wait = Wait{Reason: "dependency: " + byID[id].Label(), Kind: model.WaitDependency}
				break
			}
		}
		waits[spec.ID] = wait
	}
	return waits, active, nil
}

// runHolding returns the run's total or tag limit that has no room for
// spec, given counted, the run's jobs that are submitted and have not
// ended, and tagged, those of each value of each limited tag.
func (snapshot *WaitSnapshot) runHolding(spec model.JobSpec, counted int, tagged map[string]map[string]int) (limits.Holding, bool) {
	if snapshot.limits == nil {
		return limits.Holding{}, false
	}
	if total := snapshot.limits.Total; total != nil && total.Limit > 0 && counted >= total.Limit {
		return limits.Holding{Level: model.LimitLevelRun, Count: counted, Limit: total.Limit}, true
	}
	tags := make(map[string]int, len(snapshot.limits.Tags))
	for key, limit := range snapshot.limits.Tags {
		tags[key] = limit.Limit
	}
	return limits.TagHolding(model.LimitLevelRun, tags, tagged, spec.Tags)
}

// schedulerWait explains a job a scheduler holds in its queue, by the reason
// the scheduler gave when it last answered.
func schedulerWait(name string, job waitJob) Wait {
	queue := name + " queue"
	switch name {
	case "slurm":
		queue = "Slurm queue"
	case "":
		queue = "scheduler queue"
	}
	if job.reason != "" {
		queue += ": " + job.reason
	}
	return Wait{
		Reason: queue + " (recorded)", Kind: executor.SchedulerWaitKind(name, job.reason),
		SchedulerReason: job.reason, ObservedAt: job.observedAt,
	}
}
