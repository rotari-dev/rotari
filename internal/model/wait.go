package model

// WaitKind classifies why an unfinished job of an active run has not started,
// so a caller can tell a limit of its own run from the cluster's state.
type WaitKind string

const (
	// WaitDependency: a prerequisite has not reached its final result.
	WaitDependency WaitKind = "dependency"
	// WaitRotariLimit: the run's executor or array concurrency limit, or a
	// concurrency limit it shares with other runs, is full. A native
	// scheduler array's own task throttle counts too.
	WaitRotariLimit WaitKind = "rotari_limit"
	// WaitAwaitingDispatch: rotari has not dispatched the job and no limit
	// or dependency explains it, such as between dispatcher passes.
	WaitAwaitingDispatch WaitKind = "awaiting_dispatch"
	// WaitSchedulerCapacity: the scheduler has the job and is waiting for
	// free resources or for higher-priority jobs.
	WaitSchedulerCapacity WaitKind = "scheduler_capacity"
	// WaitSchedulerAccountLimit: a limit of the user's account, QOS or
	// association on the cluster holds the job.
	WaitSchedulerAccountLimit WaitKind = "scheduler_account_limit"
	// WaitSchedulerBlocked: the job cannot start until something changes,
	// such as a hold, an unavailable node or partition, or a request the
	// partition cannot satisfy.
	WaitSchedulerBlocked WaitKind = "scheduler_blocked"
	// WaitSchedulerOther: the scheduler gave a reason rotari does not
	// classify; its text is kept.
	WaitSchedulerOther WaitKind = "scheduler_other"
	// WaitSchedulerQueue: the scheduler has the job and no reason was
	// recorded, as on SGE and LSF and for attempts recorded before reasons.
	WaitSchedulerQueue WaitKind = "scheduler_queue"
)
