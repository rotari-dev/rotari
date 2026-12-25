package runlineage

import (
	"fmt"
	"sort"
	"time"

	"github.com/rotari-dev/rotari/internal/hostprobe"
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
	// ProbeTarget is, for a host with a suggestion, the probe that looks at
	// it now for what its failed jobs needed.
	ProbeTarget *ProbeTarget `json:"probe_target,omitempty"`
	// HighestLoad is, for a host with a suggestion, how busy it was at the
	// one of its quick failures with the highest load. It plays no part in
	// the suggestion.
	HighestLoad *model.NodeLoad `json:"highest_load,omitempty"`
	// GPUFault is, for a host with a suggestion, the first of its quick
	// failures with a GPU whose log shows a GPU fault, whatever the cause
	// recorded for it. It plays no part in the suggestion.
	GPUFault *GPUFault `json:"gpu_fault,omitempty"`
}

// GPUFault is a log line that shows a fault of a GPU or its driver.
type GPUFault struct {
	JobID    string `json:"job_id"`
	Evidence string `json:"evidence"`
}

// maxGPUFaultLogs is how many logs findGPUFault reads for one host.
const maxGPUFaultLogs = 10

func findGPUFault(jobs []Job) *GPUFault {
	read := 0
	for _, job := range jobs {
		if !job.Ran.GPUs || job.Ran.GPUFault == nil {
			continue
		}
		if read == maxGPUFaultLogs {
			break
		}
		read++
		if evidence := job.Ran.GPUFault(); evidence != "" {
			return &GPUFault{JobID: job.Spec.ID, Evidence: evidence}
		}
	}
	return nil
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
// once, whereas a job's own bug fails it on every host. A quick failure whose
// cause also failed a job on a working host, one where a job succeeded or ran
// longer, is taken for the job's own and not counted for the suggestion (see
// jobsOwnFailure); the same cause only on hosts where nothing worked is not,
// since several nodes can lose the same file system. An unmet requirement that
// every node shares (sharedScope) is not counted either.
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
		// failures are the jobs that failed on the host, and quick those
		// that did within QuickFailure.
		failures, quick []Job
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
			current.failures = append(current.failures, job)
			if quick {
				current.quick = append(current.quick, job)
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
	workingCauses := make(map[nodeFailureCause]bool)
	for _, host := range order {
		if !tallies[host].ran {
			continue
		}
		ranHosts++
		for _, job := range tallies[host].failures {
			workingCauses[causeOnNode(job)] = true
		}
	}
	nodes := make([]NodeFailure, 0)
	for _, host := range order {
		current := tallies[host]
		if current.Failed == 0 {
			continue
		}
		suspect := 0
		needs := make([]ProbeNeed, 0, len(current.quick))
		var probes []hostprobe.Probed
		for _, job := range current.failures {
			probes = append(probes, run.Need(job, *job.Ran).Probes...)
		}
		for _, job := range current.quick {
			needs = append(needs, run.Need(job, *job.Ran))
			if !jobsOwnFailure(job, workingCauses) {
				suspect++
			}
		}
		if suspect >= minQuickFailures && !current.ran && ranHosts > 0 {
			exclude := excludeName(host, current.slurmNode)
			current.Suggestion = nodeExcludeHint(host, exclude, current.QuickFailed, current.ownOptions, !current.other)
			if !current.other {
				current.ExcludeOption = "--exclude=" + exclude
				current.OwnExecutorOptions = current.ownOptions
			}
			for _, job := range current.quick {
				node := job.Ran.NodeAtFinish
				if node != nil && node.Load != nil && (current.HighestLoad == nil || node.Load.One > current.HighestLoad.Load.One) {
					current.HighestLoad = node
				}
			}
			if current.GPUFault = findGPUFault(current.quick); current.GPUFault != nil {
				needs = append(needs, ProbeNeed{GPUs: true, GPUFault: true})
			}
			current.ProbeTarget = NewHostProbeTarget(host, current.slurmNode, needs, probes)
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

// nodeFailureCause is what NodeFailures compares between hosts: the cause
// FailureGroups groups a failure under, and its exit code, which tells
// failures without a more specific cause apart. scope keeps an unmet
// requirement that every node shares apart from one of the node's own.
type nodeFailureCause struct {
	kind, cause, scope string
	exitCode           int
}

func causeOnNode(job Job) nodeFailureCause {
	failure, _ := Failure(job)
	return nodeFailureCause{kind: failure.Kind, cause: failure.Cause, scope: sharedScope(failure.Kind, job.Result), exitCode: job.Result.ExitCode}
}

// jobsOwnFailure reports that a quick failure is the job's own rather than its
// host's: it is an unmet requirement that every node shares, or its cause is
// among workingCauses, those of jobs that failed on hosts where other jobs
// worked. A Slurm job that failed at startup without
// logs never is: it shows no sign that its command ran, and its cause, a bare
// exit code, matches unrelated failures.
func jobsOwnFailure(job Job, workingCauses map[nodeFailureCause]bool) bool {
	cause := causeOnNode(job)
	return cause.scope != "" || job.Result.StartupFailureNode() == "" && workingCauses[cause]
}

// OnNode is node with its host known by name instead, the Slurm node name
// that --exclude takes, as for a host whose attempts recorded only its
// hostname; its suggestion then names that node.
func (node NodeFailure) OnNode(name string) NodeFailure {
	node.Host = name
	if node.ProbeTarget != nil {
		target := *node.ProbeTarget
		target.Executor, target.Host, target.HostUnconfirmed = slurmExecutor, name, false
		node.ProbeTarget = &target
	}
	if node.Suggestion != "" {
		slurm := node.ExcludeOption != ""
		node.Suggestion = nodeExcludeHint(name, name, node.QuickFailed, node.OwnExecutorOptions, slurm)
		if slurm {
			node.ExcludeOption = "--exclude=" + name
		}
	}
	return node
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
