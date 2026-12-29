package executor

import (
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// SchedulerWaitKind classifies a queued job's recorded scheduler reason by
// the vocabulary of the executor that recorded it. A reason it does not know
// is WaitSchedulerOther, never guessed into another kind, and no reason is
// WaitSchedulerQueue.
func SchedulerWaitKind(executorName, reason string) model.WaitKind {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return model.WaitSchedulerQueue
	}
	switch executorName {
	case "slurm":
		return slurmWaitKind(reason)
	case "pbs":
		return pbsWaitKind(reason)
	case "condor":
		// Only a held job has a reason, and it waits for condor_release.
		return model.WaitSchedulerBlocked
	}
	return model.WaitSchedulerOther
}

// slurmWaitKind follows Slurm's job reason codes (squeue(1) "JOB REASON
// CODES" and resource_limits.html).
func slurmWaitKind(reason string) model.WaitKind {
	switch reason {
	case "Resources", "Priority", "Licenses", "BurstBufferResources":
		return model.WaitSchedulerCapacity
	case "JobArrayTaskLimit":
		// The %N throttle rotari sets from --array-concurrency.
		return model.WaitRotariLimit
	case "AssociationJobLimit", "AssociationResourceLimit", "AssociationTimeLimit",
		"QOSJobLimit", "QOSResourceLimit", "QOSTimeLimit", "QOSUsageThreshold":
		return model.WaitSchedulerAccountLimit
	case "InvalidQOS", "InvalidAccount", "QOSNotAllowed", "AccountNotAllowed", "PartitionNotAllowed",
		"PartitionDown", "PartitionInactive", "PartitionNodeLimit", "PartitionTimeLimit",
		"PartitionConfig", "BadConstraints", "DependencyNeverSatisfied", "JobHeldUser",
		"JobHeldAdmin", "ReqNodeNotAvail", "NodeDown", "FrontEndDown", "InactiveLimit",
		"SystemFailure", "launch failed requeued held":
		return model.WaitSchedulerBlocked
	}
	switch {
	case strings.HasPrefix(reason, "ReqNodeNotAvail"), strings.HasPrefix(reason, "Nodes_required_for_job_are_DOWN"):
		return model.WaitSchedulerBlocked
	case !strings.HasPrefix(reason, "QOS") && !strings.HasPrefix(reason, "Assoc"):
	case strings.Contains(reason, "PerJob") || strings.Contains(reason, "Min"):
		// QOSMaxWallDurationPerJobLimit, QOSMinGRES: the job's own request
		// is outside the limit, so it waits until the limit changes.
		return model.WaitSchedulerBlocked
	case strings.Contains(reason, "Max") || strings.Contains(reason, "Grp"):
		// QOSMaxJobsPerUserLimit, QOSMaxGRESPerUser, AssocGrpGRES,
		// AssocMaxJobsLimit: the user's other jobs use the limit.
		return model.WaitSchedulerAccountLimit
	}
	return model.WaitSchedulerOther
}

// pbsWaitKind reads the scheduler comment of OpenPBS and PBS Professional,
// such as "Not Running: Insufficient amount of resource: ngpus".
func pbsWaitKind(reason string) model.WaitKind {
	text := strings.ToLower(reason)
	switch {
	case strings.Contains(text, "insufficient amount of resource"),
		strings.Contains(text, "too few free resources"),
		strings.Contains(text, "not enough free nodes"),
		strings.Contains(text, "conflict with reservation or top job"):
		return model.WaitSchedulerCapacity
	case strings.Contains(text, "limit"):
		// "User has reached queue workq running job limit",
		// "would exceed ... limit", max_run limits.
		return model.WaitSchedulerAccountLimit
	case strings.Contains(text, "held"), strings.Contains(text, "is not started"),
		strings.Contains(text, "can never run"):
		return model.WaitSchedulerBlocked
	}
	return model.WaitSchedulerOther
}
