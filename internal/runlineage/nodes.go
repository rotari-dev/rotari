package runlineage

import (
	"fmt"
	"sort"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

// QuickFailure is the longest run time of a failure that NodeFailures counts
// as quick: enough for a job to start and fail on its setup, such as a file
// system the host cannot see, but short for a job doing its work.
const QuickFailure = 60 * time.Second

// minQuickFailures is how many quick failures on one host NodeFailures
// needs before it suggests excluding the host.
const minQuickFailures = 2

// NodeFailure is how the jobs a run executed on one host ended.
type NodeFailure struct {
	Host string `json:"host"`
	// Failed counts the failures on the host, and QuickFailed those within
	// QuickFailure of the job's start.
	Failed      int `json:"failed"`
	QuickFailed int `json:"quick_failed"`
	Succeeded   int `json:"succeeded"`
	// Running counts the jobs still running on the host.
	Running int `json:"running,omitempty"`
	// Suggestion is set for a host where jobs failed quickly while jobs on
	// other hosts ran; see NodeFailures. ExcludeOption is then, for Slurm
	// jobs, the executor option that keeps jobs off the host, and
	// OwnExecutorOptions reports that some of them have their own executor
	// options, which a retry's --executor-option does not reach.
	Suggestion         string `json:"suggestion,omitempty"`
	ExcludeOption      string `json:"exclude_option,omitempty"`
	OwnExecutorOptions bool   `json:"own_executor_options,omitempty"`
}

// NodeFailures counts, per host, how the run's own jobs ended there, for
// each host where any failed, the most quick failures first. Each job counts
// on its single host; carried results, cancelled jobs, and jobs that ran on
// several hosts or recorded no host or start are left out. A run whose
// counted jobs all ran on one host has nothing to compare and gets none.
//
// A host gets a suggestion to exclude it when at least two jobs failed there
// within QuickFailure and none succeeded or ran longer, while a job on
// another host did: a node that cannot see a file system fails every job at
// once, whereas a job's own bug fails it on every host.
func NodeFailures(run Run) []NodeFailure {
	type tally struct {
		NodeFailure
		// ran reports that a job succeeded on the host or ran past
		// QuickFailure.
		ran bool
		// ownOptions reports that a job that failed quickly on the host has
		// its own executor options, and other that one was not a Slurm job.
		ownOptions, other bool
		// slurmNode is Slurm's name for the host, from the first of its
		// jobs that recorded one; see excludeName.
		slurmNode string
	}
	tallies := make(map[string]*tally)
	order := make([]string, 0)
	for _, job := range run.Jobs {
		if job.Carried || job.Ran == nil || len(job.Ran.Hosts) != 1 || job.Ran.Elapsed < 0 {
			continue
		}
		counted := job.Status == StatusSuccess || job.Status == StatusUnfinished
		if job.Status == StatusFailed {
			kind, _ := model.FailureCause(job.Result)
			counted = kind != model.FailureKindCancelled
		}
		if !counted {
			continue
		}
		host := job.Ran.Hosts[0]
		current, ok := tallies[host]
		if !ok {
			current = &tally{NodeFailure: NodeFailure{Host: host}}
			tallies[host] = current
			order = append(order, host)
		}
		if current.slurmNode == "" {
			current.slurmNode = job.Result.SlurmNodeName()
		}
		quick := job.Ran.Elapsed <= QuickFailure
		switch job.Status {
		case StatusSuccess:
			current.Succeeded++
			current.ran = true
		case StatusUnfinished:
			current.Running++
			current.ran = current.ran || !quick
		case StatusFailed:
			current.Failed++
			if quick {
				current.QuickFailed++
				current.ownOptions = current.ownOptions || len(job.Spec.ExecutorOptions) > 0
				current.other = current.other || (job.Result.Slurm == nil && job.Spec.Executor != slurmExecutor)
			} else {
				current.ran = true
			}
		}
	}
	if len(order) < 2 {
		return []NodeFailure{}
	}
	ranHosts := 0
	for _, host := range order {
		if tallies[host].ran {
			ranHosts++
		}
	}
	nodes := make([]NodeFailure, 0)
	for _, host := range order {
		current := tallies[host]
		if current.Failed == 0 {
			continue
		}
		if current.QuickFailed >= minQuickFailures && !current.ran && ranHosts > 0 {
			exclude := excludeName(host, current.slurmNode)
			current.Suggestion = nodeExcludeHint(host, exclude, current.QuickFailed, current.ownOptions, !current.other)
			if !current.other {
				current.ExcludeOption = "--exclude=" + exclude
				current.OwnExecutorOptions = current.ownOptions
			}
		}
		nodes = append(nodes, current.NodeFailure)
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		left, right := nodes[i], nodes[j]
		if left.QuickFailed != right.QuickFailed {
			return left.QuickFailed > right.QuickFailed
		}
		if left.Failed != right.Failed {
			return left.Failed > right.Failed
		}
		return left.Host < right.Host
	})
	return nodes
}

// slurmExecutor names the executor whose --exclude option nodeExcludeHint
// suggests.
const slurmExecutor = "slurm"

// excludeName is the name Slurm's --exclude takes for host: slurmNode, the
// node's name as Slurm recorded it, when known, since a recorded hostname
// can be a fully qualified name that sbatch rejects; else host itself, as
// for results recorded before the node's name was.
func excludeName(host, slurmNode string) string {
	if slurmNode != "" {
		return slurmNode
	}
	return host
}

// nodeExcludeHint suggests excluding host, where count jobs failed quickly,
// by exclude, its name for Slurm (excludeName).
// Only Slurm's option is named, for Slurm jobs, as slurmExcludeAdvice words
// it.
func nodeExcludeHint(host, exclude string, count int, ownOptions, slurm bool) string {
	hint := fmt.Sprintf("Possible node issue: %d jobs failed within %ds on %s, where no job succeeded or ran longer, while jobs on other hosts did. ", count, int(QuickFailure.Seconds()), host)
	if !slurm {
		return hint + "Check the host before running jobs there again."
	}
	return hint + "Consider excluding it" + slurmExcludeAdvice(exclude, ownOptions)
}

// slurmExcludeAdvice says how to exclude host from Slurm jobs, finishing
// "Consider excluding it". A run's --executor-option reaches only jobs
// without their own executor options, so when ownOptions says one of the
// jobs has its own, it says to add the option to them.
func slurmExcludeAdvice(host string, ownOptions bool) string {
	if ownOptions {
		return fmt.Sprintf(" by adding --exclude=%s to the jobs' executor options; a retry's --executor-option does not reach jobs with their own.", host)
	}
	return fmt.Sprintf(" on retry with --executor-option=--exclude=%s.", host)
}
