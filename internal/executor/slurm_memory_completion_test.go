package executor

import (
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestFinishSlurmMemoryQueriesAfterWrapperExit137(t *testing.T) {
	jobDir := t.TempDir()
	tracker := &schedulerTracker{
		schedulerEventLog: newSchedulerEventLog(testStore(), jobDir, time.Now),
		dir:               jobDir,
	}
	tracker.snapshot.Slurm = &model.SlurmEvidence{JobID: "12345"}
	calls := 0
	policy := schedulerPollingPolicy{
		MemoryAccounting: func() (model.SlurmMemoryEvidence, bool, error) {
			calls++
			return model.SlurmMemoryEvidence{
				State: "OUT_OF_MEMORY", MaxRSS: "50.1G", ReqMem: "48Gn",
				MemoryExceeded: true,
			}, true, nil
		},
	}

	result := tracker.finishSlurmMemory(policy, "wrapper", model.JobResult{ID: "job-1", ExitCode: 137})
	if calls != 1 {
		t.Fatalf("MemoryAccounting called %d times, want once", calls)
	}
	if result.Slurm == nil || result.Slurm.Memory == nil ||
		result.Slurm.Memory.State != "OUT_OF_MEMORY" ||
		tracker.snapshot.Slurm.Memory == nil {
		t.Fatalf("completion did not preserve supplemental memory evidence: result=%+v snapshot=%+v", result.Slurm, tracker.snapshot.Slurm)
	}
}

func TestFinishSlurmMemorySkipsSuccessfulWrapper(t *testing.T) {
	jobDir := t.TempDir()
	tracker := &schedulerTracker{
		schedulerEventLog: newSchedulerEventLog(testStore(), jobDir, time.Now),
		dir:               jobDir,
	}
	tracker.snapshot.Slurm = &model.SlurmEvidence{JobID: "12345"}
	calls := 0
	policy := schedulerPollingPolicy{
		MemoryAccounting: func() (model.SlurmMemoryEvidence, bool, error) {
			calls++
			return model.SlurmMemoryEvidence{}, false, nil
		},
	}
	tracker.finishSlurmMemory(policy, "wrapper", model.JobResult{ID: "job-1", ExitCode: 0})
	if calls != 0 {
		t.Fatalf("MemoryAccounting called %d times for success", calls)
	}
}
