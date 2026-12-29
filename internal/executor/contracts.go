package executor

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

type JobHandle struct {
	Job    model.JobSpec
	Native string
	local  *localJob
}

type JobExecutor interface {
	Name() string
	// Submit returns once the job's executor owns it (Registry.Owner finds
	// it), so a cancel can reach it from then on.
	Submit(runDir string, job model.JobSpec, options []string) (JobHandle, error)
	Wait(runDir string, handle JobHandle) model.JobResult
}

type JobReattacher interface {
	Reattach(runDir string, job model.JobSpec) (JobHandle, error)
}

// RunSettingsConfigurer returns an executor copy configured for one run.
// Implementations must not mutate a shared registry instance.
type RunSettingsConfigurer interface {
	WithRunSettings(RunSettings) JobExecutor
}

// WarningConfigurer returns an executor copy that reports its warnings,
// such as a scheduler submission it retries, with warnf, so a run keeps them
// with its own warnings, instead of as log lines a background run's
// supervisor discards. Implementations must not mutate a shared registry
// instance.
type WarningConfigurer interface {
	WithWarnf(warnf func(string, ...any)) JobExecutor
}

type ArraySubmitter interface {
	SubmitArray(runDir string, jobs []model.JobSpec, options []string) ([]JobHandle, error)
}

type SparseArraySupporter interface {
	SupportsSparseArray() bool
}

// ArrayThrottler is an ArraySubmitter whose scheduler can limit how many
// tasks of one native array run at once. SubmitArray then passes the tasks'
// shared model.JobSpec.ArrayConcurrency to the scheduler. An executor
// without it gets the tasks of a limited array one by one, and rotari
// enforces the limit.
type ArrayThrottler interface {
	SupportsArrayThrottle() bool
}

type Suspender interface {
	Suspend(jobDir string) error
	Resume(jobDir string) error
}

type Canceller interface {
	Cancel(jobDir string) error
}

type RunSettings struct {
	Concurrency      int           `json:"concurrency,omitempty"`
	Options          []string      `json:"options,omitempty"`
	SubmitInterval   time.Duration `json:"submit_interval,omitempty"`
	SubmitRetryLimit int           `json:"submit_retry_limit,omitempty"`
}

// RunSettingsMap holds per-run settings by executor name.
type RunSettingsMap map[string]RunSettings

// RunSettingNames lists the executors that take per-run settings, such as
// --slurm-concurrency.
var RunSettingNames = []string{"ssh", "slurm", "pbs", "lsf", "sge", "condor"}

// Validate rejects a negative concurrency; 0 means the executor has none of
// its own and takes the batch limit.
func (settings RunSettingsMap) Validate() error {
	for _, name := range slices.Sorted(maps.Keys(settings)) {
		if settings[name].Concurrency < 0 {
			return fmt.Errorf("--%s-concurrency must not be negative (0 or unset uses --batch-concurrency)", name)
		}
	}
	return nil
}

// Concurrency returns the concurrency set for name, or fallback when none is.
func (settings RunSettingsMap) Concurrency(name string, fallback int) int {
	if concurrency := settings[name].Concurrency; concurrency > 0 {
		return concurrency
	}
	return fallback
}

// LaneLimit determines both the dispatcher's capacity, 0 for no limit, and
// the option that supplied it. Native scheduler arrays do not take these
// slots.
func (settings RunSettingsMap) LaneLimit(name string, local, batch int) (int, string) {
	fallback, option := batch, "batch-concurrency"
	if name == "local" {
		fallback, option = local, "local-concurrency"
	}
	if settings[name].Concurrency > 0 {
		option = name + "-concurrency"
	}
	return max(0, settings.Concurrency(name, fallback)), option
}

// Options returns the options set for name, or fallback when none are.
func (settings RunSettingsMap) Options(name string, fallback []string) []string {
	if options := settings[name].Options; len(options) > 0 {
		return options
	}
	return fallback
}

// JobOptions resolves the options before any per-attempt additions. A job's
// own list replaces, rather than extends, the run and queue defaults.
func (settings RunSettingsMap) JobOptions(name string, own, run, queue []string) []string {
	if len(own) > 0 {
		return own
	}
	if name != "local" {
		if options := settings.Options(name, run); len(options) > 0 {
			return options
		}
	}
	return queue
}

func MergeEnvironment(base, overrides []string) []string {
	values := make(map[string]string)
	order := make([]string, 0, len(base)+len(overrides))
	for _, entry := range append(append([]string(nil), base...), overrides...) {
		parts := strings.SplitN(entry, "=", 2)
		if len(parts) != 2 || parts[0] == "" {
			continue
		}
		if _, exists := values[parts[0]]; !exists {
			order = append(order, parts[0])
		}
		values[parts[0]] = parts[1]
	}
	merged := make([]string, 0, len(order))
	for _, name := range order {
		merged = append(merged, name+"="+values[name])
	}
	return merged
}

func jobEnvironment(job model.JobSpec) []string {
	return MergeEnvironment(job.InheritedEnvironment, job.Environment)
}

// LSFExplicitEnvironmentVariable reports variables omitted by LSF's
// documented `-env all` transfer rules. The run environment adapter adds
// caller values for these names to the job wrapper as a targeted correction.
func LSFExplicitEnvironmentVariable(name string) bool {
	switch name {
	case "HOME", "LS_JOBPID", "LSB_ACCT_MAP", "LSB_EXIT_PRE_ABORT", "LSB_EXIT_REQUEUE",
		"LSB_EVENT_ATTRIB", "LSB_HOSTS", "LSB_INTERACTIVE", "LSB_INTERACTIVE_SSH",
		"LSB_INTERACTIVE_TTY", "LSB_JOBFILENAME", "LSB_JOBGROUP", "LSB_JOBID",
		"LSB_JOBNAME", "LSB_JOB_STARTER", "LSB_QUEUE", "LSB_RESTART", "LSB_TRAPSIGS",
		"LSB_XJOB_SSH", "LSF_VERSION", "PWD", "USER", "VIRTUAL_HOSTNAME", "TERM", "TERMCAP":
		return true
	default:
		return strings.HasPrefix(name, "LSB_SUB_")
	}
}
