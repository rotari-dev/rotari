package executor

import (
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

func (t *schedulerTracker) finishSlurmMemory(policy schedulerPollingPolicy, source string, result model.JobResult) model.JobResult {
	evidence := t.snapshot.Slurm
	if evidence == nil || policy.MemoryAccounting == nil ||
		model.IsCancelledError(result.Error) ||
		(result.ExitCode != 137 && !isSlurmOutOfMemoryState(result.Error)) {
		return t.finish(source, result)
	}

	var memory model.SlurmMemoryEvidence
	found := false
	for attempt := 0; attempt < 2; attempt++ {
		schedulerQueryGate.wait("query", 0)
		var err error
		memory, found, err = policy.MemoryAccounting()
		if err != nil {
			memory.Error = limitSchedulerEventText(err.Error())
			break
		}
		if found {
			break
		}
		if attempt == 0 {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if !found && memory.Error == "" {
		memory.Error = "sacct returned no matching allocation or steps"
	}
	evidence.Memory = &memory
	return t.finish(source, result)
}
