package run

import (
	"sync"

	"github.com/rotari-dev/rotari/internal/model"
)

// Limits counts a run's jobs against concurrency limits other than its
// executor lanes' own. Limits shared with other runs free their slots
// without telling the run.
type Limits interface {
	// Acquire counts the first of jobs, in order, that every limit has room
	// for, and returns its index; -1 means none fits now. executor is the
	// jobs' executor. An error means the limits cannot be checked.
	Acquire(executor string, jobs []model.JobSpec) (int, error)
	// Release stops counting a job Acquire counted, once it has ended or
	// will not be submitted.
	Release(job model.JobSpec)
}

// newLimits returns the run's limits other than its lanes' own, or nil
// when it has none.
func newLimits(options DispatchOptions) Limits {
	if options.TotalLimit <= 0 && len(options.TagLimits) == 0 {
		return options.SharedLimits
	}
	return &runLimits{
		total: options.TotalLimit, tags: options.TagLimits, shared: options.SharedLimits,
		running: make(map[string]map[string]string), tagCounts: make(map[string]map[string]int),
	}
}

// runLimits counts the run's total and tag limits in memory, as its lanes
// count theirs, and those it shares with other runs through shared.
type runLimits struct {
	total  int
	tags   map[string]int
	shared Limits

	mu sync.Mutex
	// running are the tags of each counted job, by taskKey.
	running map[string]map[string]string
	// tagCounts counts the running jobs of each value of each limited tag.
	tagCounts map[string]map[string]int
}

func (limits *runLimits) Acquire(executor string, jobs []model.JobSpec) (int, error) {
	limits.mu.Lock()
	defer limits.mu.Unlock()
	var fitting []int
	if limits.total <= 0 || len(limits.running) < limits.total {
		for index, job := range jobs {
			if limits.fits(job) {
				fitting = append(fitting, index)
			}
		}
	}
	if len(fitting) == 0 {
		return -1, nil
	}
	chosen := fitting[0]
	if limits.shared != nil {
		candidates := make([]model.JobSpec, len(fitting))
		for position, index := range fitting {
			candidates[position] = jobs[index]
		}
		position, err := limits.shared.Acquire(executor, candidates)
		if err != nil || position < 0 || position >= len(fitting) {
			return -1, err
		}
		chosen = fitting[position]
	}
	job := jobs[chosen]
	limits.running[taskKey(job)] = job.Tags
	for key := range limits.tags {
		if value, ok := job.Tags[key]; ok {
			if limits.tagCounts[key] == nil {
				limits.tagCounts[key] = make(map[string]int)
			}
			limits.tagCounts[key][value]++
		}
	}
	return chosen, nil
}

// Adopt restores an already-counted attempt without acquiring another
// shared-limit reservation.
func (limits *runLimits) Adopt(job model.JobSpec) {
	limits.mu.Lock()
	defer limits.mu.Unlock()
	key := taskKey(job)
	if _, exists := limits.running[key]; exists {
		return
	}
	limits.running[key] = job.Tags
	for name := range limits.tags {
		if value, ok := job.Tags[name]; ok {
			if limits.tagCounts[name] == nil {
				limits.tagCounts[name] = make(map[string]int)
			}
			limits.tagCounts[name][value]++
		}
	}
}

// fits reports whether every tag limit has room for job. The caller holds
// mu.
func (limits *runLimits) fits(job model.JobSpec) bool {
	for key, limit := range limits.tags {
		if value, ok := job.Tags[key]; ok && limits.tagCounts[key][value] >= limit {
			return false
		}
	}
	return true
}

func (limits *runLimits) Release(job model.JobSpec) {
	limits.mu.Lock()
	tags, counted := limits.running[taskKey(job)]
	if counted {
		delete(limits.running, taskKey(job))
		for key := range limits.tags {
			if value, ok := tags[key]; ok {
				limits.tagCounts[key][value]--
			}
		}
	}
	limits.mu.Unlock()
	if counted && limits.shared != nil {
		limits.shared.Release(job)
	}
}
