package runview

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/rotari-dev/rotari/internal/jobstatus"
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

type waitJob struct {
	status     string
	slurm      bool
	native     bool
	unfinished bool
	checkFinal bool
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
	snapshot.mu.Lock()
	defer snapshot.mu.Unlock()
	snapshot.jobs[spec.ID] = waitJob{
		status:     jobstatus.WithoutRecordedMark(job.DisplayStatus(spec)),
		slurm:      slurm != nil,
		native:     slurm != nil && strings.Contains(slurm.JobID, "_"),
		unfinished: !job.Finished() || job.Attempt.Resubmitted,
		checkFinal: job.Finished() && job.ExitCode != 0 && !job.HasSummary && job.Source != jobstatus.SourceFinalResult,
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
func (snapshot *WaitSnapshot) Reasons(store state.Store, dir string, files state.RunSnapshot) (map[string]string, error) {
	if snapshot == nil {
		return nil, nil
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
	byName := make(map[string]string)
	reasons := make(map[string]string)
	results := jobstatus.RecordedResults(files)
	for _, spec := range specs {
		job, seen := snapshot.jobs[spec.ID]
		if !seen && pending {
			_, jobDir, err := state.LatestAttempt(dir, spec.ID)
			if err != nil {
				return nil, err
			}
			result, saved := results[spec.ID]
			snapshot.Observe(spec, jobstatus.ReadJob(store, jobDir, result, saved))
			job = snapshot.jobs[spec.ID]
		}
		byName[spec.Name] = spec.ID
		name := snapshot.executor(spec)
		switch job.status {
		case "waiting":
			switch name {
			case "slurm":
				reasons[spec.ID] = "Slurm queue (recorded)"
			case "":
				reasons[spec.ID] = "scheduler queue (recorded)"
			default:
				reasons[spec.ID] = name + " queue (recorded)"
			}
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
		}
	}
	for _, spec := range specs {
		if snapshot.jobs[spec.ID].status != jobstatus.StatusPending {
			continue
		}
		reason := "awaiting dispatch"
		name := snapshot.executor(spec)
		if snapshot.limits != nil && (spec.ArrayGroup == "" || name == "local" || name == "ssh" || name == "sge") {
			if limit := snapshot.limits.Executors[name].Limit; limit > 0 && active[name] >= limit {
				reason = fmt.Sprintf("%s concurrency limit (%d/%d)", name, active[name], limit)
			}
		}
		if limit := spec.ArrayConcurrency; limit > 0 && arrays[spec.ArrayGroup] >= limit {
			reason = fmt.Sprintf("array concurrency limit (%d/%d)", arrays[spec.ArrayGroup], limit)
		}
		for _, dep := range spec.AllDependencies() {
			id := byName[dep]
			prerequisite := snapshot.jobs[id]
			// A failed attempt may be between retries. Even a dependency
			// that accepts failure waits for the job's final result.
			if prerequisite.checkFinal {
				_, jobDir, err := state.LatestAttempt(dir, id)
				if err != nil {
					return nil, err
				}
				if _, err := os.Stat(filepath.Join(jobDir, state.FinalResultFileName)); os.IsNotExist(err) {
					prerequisite.unfinished = true
				} else if err != nil {
					return nil, err
				}
				prerequisite.checkFinal = false
				snapshot.jobs[id] = prerequisite
			}
			if prerequisite.unfinished {
				reason = "dependency: " + dep
				break
			}
		}
		reasons[spec.ID] = reason
	}
	return reasons, nil
}
