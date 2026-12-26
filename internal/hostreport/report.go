// Package hostreport gathers, per host, how the attempts of the user's jobs
// ended there across runs, projects, and state directories, for
// `rotari host-report`. It reports what those jobs observed on the hosts
// they ran on, when they ran, never a host's current state. Which hosts are
// flagged as a possible node issue is runlineage.NodeFailures' rule, applied
// to each run; this package does not restate it.
package hostreport

import (
	"slices"
	"sort"
	"time"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runlineage"
)

// DefaultSinceText is the default window as users write it: a week, short
// enough that failures from before a node was fixed weigh less.
const DefaultSinceText = "7d"

// RecentFailures is how many of a host's failures, the newest, a report
// lists one by one.
const RecentFailures = 20

// FailureMarks is how many of a host's failures, the newest, a report
// places on its timeline.
const FailureMarks = 1000

// SuccessMarks is how many of a host's successes, the newest, a report
// places on its timeline.
const SuccessMarks = 1000

// Attempt is one executed attempt counted on its host.
type Attempt struct {
	AttemptID string
	JobID     string
	JobName   string
	// Host is the host as the scheduler names it, and Hostname its own name
	// when that differs (runlineage.Execution).
	Host     string
	Hostname string
	// SlurmNode reports that Host is the host's Slurm name.
	SlurmNode bool
	// Need is what a probe of the host checks for the attempt's job.
	Need runlineage.ProbeNeed
	// Status is runlineage.StatusSuccess, StatusFailed, or StatusUnfinished.
	Status string
	// Elapsed is how long the attempt ran (runlineage.Execution).
	Elapsed time.Duration
	// At is when the attempt was last seen: its finish, or now while it
	// runs.
	At time.Time
	// Failure is why a failed attempt failed (runlineage.Failure).
	Failure runlineage.JobFailure
	// NodeAtFinish is how busy the host was as the attempt finished, nil when
	// not recorded.
	NodeAtFinish *model.NodeLoad
	// Probes are the readable reports rotari probe saved in the attempt,
	// oldest first, and FewerGPUs reports that one saw fewer usable GPUs
	// than the attempt was allocated (jobstatus.FewestGPUsSeen).
	Probes []hostprobe.Report
	// Unreadable is what runlineage.Run.Unreadable gives for the attempt.
	Unreadable []hostprobe.Probed
	FewerGPUs  bool
	// AllocatedGPUs is the GPU count the attempt's wrapper recorded, nil
	// when unknown or only assumed (executor.AllocatedGPUs).
	AllocatedGPUs *int
	// ProbeOnly reports that the attempt's whole command was rotari probe,
	// so its success says only that what it checked was met.
	ProbeOnly bool
}

// RunRecord is one run whose attempts are counted.
type RunRecord struct {
	BaseDir string
	Project string
	RunID   string
	// StartedAt is the run's recorded start, zero when unknown.
	StartedAt time.Time
	Attempts  []Attempt
	// Nodes is runlineage.NodeFailures for the run.
	Nodes []runlineage.NodeFailure
}

// Report is the per-host record of the attempts in a window.
type Report struct {
	Since string `json:"since"`
	Until string `json:"until"`
	// Runs counts the runs read that had an attempt in the window.
	Runs  int    `json:"runs"`
	Hosts []Host `json:"hosts"`
}

// Host is how the counted attempts ended on one host.
type Host struct {
	// Host is the host as the scheduler names it: a Slurm node's Slurm
	// name, which --exclude, --nodelist, and sinfo use.
	Host string `json:"host"`
	// Hostnames are the host's own names its attempts recorded where they
	// differ from Host, such as a Slurm node's fully qualified name, sorted.
	Hostnames   []string `json:"hostnames,omitempty"`
	Attempts    int      `json:"attempts"`
	Failed      int      `json:"failed"`
	QuickFailed int      `json:"quick_failed"`
	Succeeded   int      `json:"succeeded"`
	Running     int      `json:"running"`
	// Causes counts the failures by cause, the most first.
	Causes []Cause `json:"causes,omitempty"`
	// RecentFailures are the newest failures on the host, at most
	// RecentFailures, the newest first.
	RecentFailures []Failure `json:"recent_failures,omitempty"`
	// FailureMarks are when the newest failures on the host were, at most
	// FailureMarks, the newest first, for a timeline.
	FailureMarks []FailureMark `json:"failure_marks,omitempty"`
	// SuccessMarks are when the newest successes on the host were, at most
	// SuccessMarks, the newest first, for the same timeline, so a host that
	// recovered after a possible node issue shows it.
	SuccessMarks  []string `json:"success_marks,omitempty"`
	LastSeen      string   `json:"last_seen,omitempty"`
	LastFailed    string   `json:"last_failed,omitempty"`
	LastSucceeded string   `json:"last_succeeded,omitempty"`
	// Flags are the runs where runlineage.NodeFailures suggested the host as
	// a possible node issue, the newest first.
	Flags []Flag `json:"flags,omitempty"`
	// ExcludeOption is the newest flag's Slurm option that keeps jobs off
	// the host, when its jobs were Slurm jobs.
	ExcludeOption string `json:"exclude_option,omitempty"`
	// SucceededAfterFlag reports that the flags no longer stand, as on a node
	// that has recovered: after the last failure on the host in any run that
	// flagged it, a job other than a probe succeeded there, or probes met
	// every requirement those failures were for (flagSettledByProbe).
	SucceededAfterFlag bool `json:"succeeded_after_flag,omitempty"`
	// ProbePassedAfterFlag is when a probe last passed there after that
	// failure while no other job succeeded: what cleared the flags or, where
	// they stand, a probe that did not check why the jobs failed.
	ProbePassedAfterFlag string `json:"probe_passed_after_flag,omitempty"`
	Probe                *Probe `json:"probe,omitempty"`
	// ProbeTarget is the probe that looks at the host now.
	ProbeTarget *ProbeTarget `json:"probe_target,omitempty"`
}

// Cause is a count of failures with one cause (runlineage.Failure), and
// the newest of them.
type Cause struct {
	Kind  string  `json:"kind"`
	Cause string  `json:"cause"`
	Count int     `json:"count"`
	Last  Failure `json:"last"`
}

// Failure is one failed attempt on a host: when it was last seen, where it
// ran from, and why it failed.
type Failure struct {
	At             string  `json:"at"`
	BaseDir        string  `json:"base_dir"`
	Project        string  `json:"project_name"`
	RunID          string  `json:"run_id"`
	JobID          string  `json:"job_id"`
	JobName        string  `json:"job_name,omitempty"`
	AttemptID      string  `json:"attempt_id"`
	Kind           string  `json:"kind"`
	Cause          string  `json:"cause"`
	ElapsedSeconds float64 `json:"elapsed_seconds"`
	// NodeIssue reports that the failure's run flagged the host as a
	// possible node issue (runlineage.NodeFailures).
	NodeIssue bool `json:"node_issue,omitempty"`
	// NodeAtFinish is how busy the host was as the attempt finished: that
	// moment's, not the host's now. It decides nothing in the report.
	NodeAtFinish *model.NodeLoad `json:"node_at_finish,omitempty"`
}

// FailureMark is when one failure on a host was, and whether its run
// flagged the host as a possible node issue.
type FailureMark struct {
	At        string `json:"at"`
	NodeIssue bool   `json:"node_issue,omitempty"`
}

// Flag is one run that flagged the host.
type Flag struct {
	BaseDir      string `json:"base_dir"`
	Project      string `json:"project_name"`
	RunID        string `json:"run_id"`
	RunStartedAt string `json:"run_started_at,omitempty"`
	QuickFailed  int    `json:"quick_failed"`
	// LastFailed is the run's newest counted failure on the host.
	LastFailed string `json:"last_failed,omitempty"`
	Suggestion string `json:"suggestion"`
	// GPUFault is runlineage.NodeFailure.GPUFault.
	GPUFault *runlineage.GPUFault `json:"gpu_fault,omitempty"`
}

// Probe is what the attempts' rotari probe reports say about the host.
type Probe struct {
	// Attempts counts the counted attempts with a readable report, and
	// FewerGPUs those where a report saw fewer usable GPUs than the attempt
	// was allocated, whether or not the attempt then failed.
	Attempts  int `json:"attempts"`
	FewerGPUs int `json:"fewer_gpus_than_allocated"`
	// Latest is the newest report's facts of the node.
	Latest *NodeFacts `json:"latest,omitempty"`
	// Checked is what the newest report with requirements found of them, so
	// that a later probe that checked nothing does not hide one not met.
	Checked *ProbeChecks `json:"checked,omitempty"`
}

// ProbeChecks are the requirements one probe checked and what it found. They
// are about that probe's own request, such as the GPUs it was allocated, and
// say nothing of what it did not check.
type ProbeChecks struct {
	ProbedAt     string              `json:"probed_at"`
	AttemptID    string              `json:"attempt_id"`
	Met          bool                `json:"met"`
	Requirements []hostprobe.Verdict `json:"requirements"`
}

// NodeFacts are the facts of a probe report that belong to the node, the
// same whichever job measures them. Facts of the job's allocation (usable
// GPUs, CUDA_VISIBLE_DEVICES, cgroup limits, CPU affinity) and shared file
// systems are left out: they would compare what jobs asked for, or show a
// difference between nodes that is not there.
type NodeFacts struct {
	ProbedAt  string `json:"probed_at"`
	AttemptID string `json:"attempt_id"`
	// DriverVersion is the NVIDIA driver of the report's first GPU, and
	// DriverCUDAVersion the newest CUDA version that driver supports.
	DriverVersion     string  `json:"driver_version,omitempty"`
	DriverCUDAVersion string  `json:"driver_cuda_version,omitempty"`
	MemoryTotalBytes  *uint64 `json:"memory_total_bytes,omitempty"`
	// LocalDisks are the report's disks on file systems other than shared
	// ones, as the job's paths reached them.
	LocalDisks []Disk `json:"local_disks,omitempty"`
}

// Disk is a probed directory on a local file system.
type Disk struct {
	Path       string  `json:"path"`
	FSType     string  `json:"fs_type,omitempty"`
	FreeBytes  *uint64 `json:"free_bytes,omitempty"`
	TotalBytes *uint64 `json:"total_bytes,omitempty"`
}

// Build counts runs' attempts per host for the window from since to until.
// Each attempt counts once, on its host; the caller passes only attempts in
// the window, executed in their run on a single host, and leaves out
// cancelled ones, as runlineage.NodeFailures does. A Slurm node that some
// attempts recorded only by its hostname is one host (onSlurmNodes). Hosts
// that a run flagged and where nothing succeeded after the last flagged
// failure come first, then the most quick failures, then the most failures.
func Build(runs []RunRecord, since, until time.Time) Report {
	type tally struct {
		Host
		lastSeen, lastFailed, lastSucceeded time.Time
		causes                              map[[2]string]*causeTally
		failures                            []failureAt
		successes                           []time.Time
		probe                               Probe
		latest, checked                     time.Time
		flagAt                              []time.Time
		// flaggedFailure is the newest failure on the host in a run that
		// flagged it.
		flaggedFailure time.Time
		// flagged are the failures on the host in runs that flagged it.
		flagged []Attempt
		// jobSucceeded and probePassed are the newest success of a job and of
		// an attempt that only probed.
		jobSucceeded, probePassed time.Time
		reports                   []hostprobe.Probed
	}
	runs = onSlurmNodes(runs)
	tallies := make(map[string]*tally)
	counted := 0
	for _, run := range runs {
		if len(run.Attempts) == 0 {
			continue
		}
		counted++
		flagged := make(map[string]bool)
		for _, node := range run.Nodes {
			if node.Suggestion != "" {
				flagged[node.Host] = true
			}
		}
		for _, attempt := range run.Attempts {
			current := tallies[attempt.Host]
			if current == nil {
				current = &tally{Host: Host{Host: attempt.Host}, causes: map[[2]string]*causeTally{}}
				tallies[attempt.Host] = current
			}
			current.Attempts++
			if attempt.Hostname != "" && !slices.Contains(current.Hostnames, attempt.Hostname) {
				current.Hostnames = append(current.Hostnames, attempt.Hostname)
				slices.Sort(current.Hostnames)
			}
			if attempt.At.After(current.lastSeen) {
				current.lastSeen = attempt.At
			}
			switch attempt.Status {
			case runlineage.StatusSuccess:
				current.Succeeded++
				current.successes = append(current.successes, attempt.At)
				if attempt.At.After(current.lastSucceeded) {
					current.lastSucceeded = attempt.At
				}
				newest := &current.jobSucceeded
				if attempt.ProbeOnly || run.Project == model.ProbeHostsProject {
					newest = &current.probePassed
				}
				if attempt.At.After(*newest) {
					*newest = attempt.At
				}
			case runlineage.StatusUnfinished:
				current.Running++
			case runlineage.StatusFailed:
				current.Failed++
				if attempt.Elapsed <= runlineage.QuickFailure {
					current.QuickFailed++
				}
				failure := failureAt{at: attempt.At, Failure: Failure{
					At: formatTime(attempt.At), BaseDir: run.BaseDir, Project: run.Project, RunID: run.RunID,
					JobID: attempt.JobID, JobName: attempt.JobName, AttemptID: attempt.AttemptID,
					Kind: attempt.Failure.Kind, Cause: attempt.Failure.Cause, ElapsedSeconds: attempt.Elapsed.Seconds(),
					NodeIssue: flagged[attempt.Host], NodeAtFinish: attempt.NodeAtFinish,
				}}
				key := [2]string{attempt.Failure.Kind, attempt.Failure.Cause}
				cause := current.causes[key]
				if cause == nil {
					cause = &causeTally{last: failure}
					current.causes[key] = cause
				}
				cause.count++
				if failure.newer(cause.last) {
					cause.last = failure
				}
				current.failures = append(current.failures, failure)
				if flagged[attempt.Host] {
					current.flagged = append(current.flagged, attempt)
				}
				if attempt.At.After(current.lastFailed) {
					current.lastFailed = attempt.At
				}
			}
			current.reports = append(current.reports, attempt.probed()...)
			if len(attempt.Probes) > 0 {
				current.probe.Attempts++
				if attempt.FewerGPUs {
					current.probe.FewerGPUs++
				}
				for _, report := range attempt.Probes {
					if current.probe.Latest == nil || report.ProbedAt.After(current.latest) {
						current.latest = report.ProbedAt
						current.probe.Latest = nodeFacts(report, attempt.AttemptID)
					}
					if len(report.Requirements) > 0 && (current.probe.Checked == nil || report.ProbedAt.After(current.checked)) {
						current.checked = report.ProbedAt
						current.probe.Checked = &ProbeChecks{
							ProbedAt: formatTime(report.ProbedAt), AttemptID: attempt.AttemptID, Met: report.Met, Requirements: report.Requirements,
						}
					}
				}
			}
		}
	}
	for _, run := range runs {
		if len(run.Attempts) == 0 {
			continue
		}
		for _, node := range run.Nodes {
			current := tallies[node.Host]
			if node.Suggestion == "" || current == nil {
				continue
			}
			flag := Flag{BaseDir: run.BaseDir, Project: run.Project, RunID: run.RunID, QuickFailed: node.QuickFailed, Suggestion: node.Suggestion, GPUFault: node.GPUFault}
			var lastFailed time.Time
			for _, attempt := range run.Attempts {
				if attempt.Host == node.Host && attempt.Status == runlineage.StatusFailed && attempt.At.After(lastFailed) {
					lastFailed = attempt.At
				}
			}
			flag.LastFailed = formatTime(lastFailed)
			if lastFailed.After(current.flaggedFailure) {
				current.flaggedFailure = lastFailed
			}
			if !run.StartedAt.IsZero() {
				flag.RunStartedAt = formatTime(run.StartedAt)
			}
			// Insert newest first by the run's start, then by run ID.
			index := sort.Search(len(current.Flags), func(i int) bool {
				if !current.flagAt[i].Equal(run.StartedAt) {
					return current.flagAt[i].Before(run.StartedAt)
				}
				return current.Flags[i].RunID < run.RunID
			})
			current.Flags = append(current.Flags[:index], append([]Flag{flag}, current.Flags[index:]...)...)
			current.flagAt = append(current.flagAt[:index], append([]time.Time{run.StartedAt}, current.flagAt[index:]...)...)
			if index == 0 {
				current.ExcludeOption = node.ExcludeOption
			}
		}
	}
	reports := make(map[string][]hostprobe.Probed, len(tallies))
	for host, current := range tallies {
		reports[host] = current.reports
	}
	targets := probeTargets(runs, reports)
	hosts := make([]Host, 0, len(tallies))
	for _, current := range tallies {
		host := current.Host
		host.LastSeen = formatTime(current.lastSeen)
		host.LastFailed = formatTime(current.lastFailed)
		host.LastSucceeded = formatTime(current.lastSucceeded)
		if len(host.Flags) > 0 {
			host.SucceededAfterFlag = current.jobSucceeded.After(current.flaggedFailure)
			if !host.SucceededAfterFlag && current.probePassed.After(current.flaggedFailure) {
				host.ProbePassedAfterFlag = formatTime(current.probePassed)
				host.SucceededAfterFlag = flagSettledByProbe(current.flagged, current.reports)
			}
		}
		for key, cause := range current.causes {
			host.Causes = append(host.Causes, Cause{Kind: key[0], Cause: key[1], Count: cause.count, Last: cause.last.Failure})
		}
		sort.Slice(current.failures, func(i, j int) bool { return current.failures[i].newer(current.failures[j]) })
		for index := 0; index < len(current.failures) && index < RecentFailures; index++ {
			host.RecentFailures = append(host.RecentFailures, current.failures[index].Failure)
		}
		for index := 0; index < len(current.failures) && index < FailureMarks; index++ {
			failure := current.failures[index]
			host.FailureMarks = append(host.FailureMarks, FailureMark{At: failure.At, NodeIssue: failure.NodeIssue})
		}
		slices.SortFunc(current.successes, func(left, right time.Time) int { return right.Compare(left) })
		for index := 0; index < len(current.successes) && index < SuccessMarks; index++ {
			host.SuccessMarks = append(host.SuccessMarks, formatTime(current.successes[index]))
		}
		sort.Slice(host.Causes, func(i, j int) bool {
			if host.Causes[i].Count != host.Causes[j].Count {
				return host.Causes[i].Count > host.Causes[j].Count
			}
			return host.Causes[i].Cause < host.Causes[j].Cause
		})
		host.ProbeTarget = targets[host.Host]
		if current.probe.Attempts > 0 {
			probe := current.probe
			host.Probe = &probe
		}
		hosts = append(hosts, host)
	}
	sort.Slice(hosts, func(i, j int) bool {
		left, right := hosts[i], hosts[j]
		if left.FlaggedNow() != right.FlaggedNow() {
			return left.FlaggedNow()
		}
		if left.QuickFailed != right.QuickFailed {
			return left.QuickFailed > right.QuickFailed
		}
		if left.Failed != right.Failed {
			return left.Failed > right.Failed
		}
		return left.Host < right.Host
	})
	return Report{Since: formatTime(since), Until: formatTime(until), Runs: counted, Hosts: hosts}
}

// onSlurmNodes is runs with each host that is another attempt's recorded
// hostname of a Slurm node counted on that node, so that attempts from before
// the node's name was recorded share its row and its --exclude name. A
// hostname recorded for more than one node is left as it is.
func onSlurmNodes(runs []RunRecord) []RunRecord {
	nodes := make(map[string]string)
	for _, run := range runs {
		for _, attempt := range run.Attempts {
			if attempt.Hostname == "" || attempt.Hostname == attempt.Host {
				continue
			}
			if node, seen := nodes[attempt.Hostname]; seen && node != attempt.Host {
				nodes[attempt.Hostname] = ""
			} else {
				nodes[attempt.Hostname] = attempt.Host
			}
		}
	}
	renamed := slices.Clone(runs)
	for index := range renamed {
		run := &renamed[index]
		run.Attempts = slices.Clone(run.Attempts)
		for position := range run.Attempts {
			attempt := &run.Attempts[position]
			if node := nodes[attempt.Host]; node != "" {
				attempt.Host, attempt.Hostname = node, attempt.Host
			}
		}
		run.Nodes = slices.Clone(run.Nodes)
		for position, failure := range run.Nodes {
			if node := nodes[failure.Host]; node != "" {
				run.Nodes[position] = failure.OnNode(node)
			}
		}
	}
	return renamed
}

// causeTally counts one cause's failures on a host and keeps the newest.
type causeTally struct {
	count int
	last  failureAt
}

// failureAt is a Failure with its time, for ordering.
type failureAt struct {
	Failure
	at time.Time
}

// newer orders failures newest first, then by run, attempt, and state
// directory, so that equal times are listed the same way every time.
func (failure failureAt) newer(other failureAt) bool {
	if !failure.at.Equal(other.at) {
		return failure.at.After(other.at)
	}
	if failure.RunID != other.RunID {
		return failure.RunID > other.RunID
	}
	if failure.AttemptID != other.AttemptID {
		return failure.AttemptID > other.AttemptID
	}
	return failure.BaseDir+"\x00"+failure.Project < other.BaseDir+"\x00"+other.Project
}

// probed are the attempt's reports with its allocation, and the paths its
// wrapper's check could not read.
func (attempt Attempt) probed() []hostprobe.Probed {
	probed := make([]hostprobe.Probed, 0, len(attempt.Probes))
	for _, report := range attempt.Probes {
		probed = append(probed, hostprobe.Probed{Report: report, AllocatedGPUs: attempt.AllocatedGPUs})
	}
	return append(probed, attempt.Unreadable...)
}

// flagSettledByProbe reports that probes since found met what made each of
// failures, those behind a host's flags, fail. That is known only for a job
// that its own probe stopped, whose report names what was not met, or that
// its wrapper stopped at a path it could not read. Any other
// cause keeps the flags whatever a probe passed: a visible GPU, say, does not
// show that a job's CUDA error is gone. reports are all of the host's.
func flagSettledByProbe(failures []Attempt, reports []hostprobe.Probed) bool {
	unmet := hostprobe.StillUnmet(reports)
	for _, attempt := range failures {
		if !runlineage.StoppedByACheck(attempt.Failure) {
			return false
		}
		settled := false
		for _, probed := range attempt.probed() {
			if len(probed.Report.Requirements) == 0 || probed.Report.Met {
				continue
			}
			if !probed.Settled(unmet) {
				return false
			}
			settled = true
		}
		if !settled {
			return false
		}
	}
	return len(failures) > 0
}

// FlaggedNow reports that a run flagged the host and no attempt succeeded
// there after its last flagged failure: the hosts Build lists first. A host
// that has succeeded since is ordered by its failures like any other.
func (host Host) FlaggedNow() bool {
	return len(host.Flags) > 0 && !host.SucceededAfterFlag
}

// nodeFacts keeps the facts of report that belong to its node.
func nodeFacts(report hostprobe.Report, attemptID string) *NodeFacts {
	facts := &NodeFacts{ProbedAt: formatTime(report.ProbedAt), AttemptID: attemptID, MemoryTotalBytes: report.Memory.HostTotalBytes}
	for _, gpu := range report.GPUs.Devices {
		if gpu.DriverVersion != "" {
			facts.DriverVersion = gpu.DriverVersion
			break
		}
	}
	if report.GPUs.DriverCUDAVersion != nil {
		facts.DriverCUDAVersion = *report.GPUs.DriverCUDAVersion
	}
	for _, disk := range report.Disks {
		if disk.Status != hostprobe.StatusOK || disk.FSType == "" || hostprobe.SharedFileSystem(disk.FSType) {
			continue
		}
		facts.LocalDisks = append(facts.LocalDisks, Disk{Path: disk.Path, FSType: disk.FSType, FreeBytes: disk.FreeBytes, TotalBytes: disk.TotalBytes})
	}
	return facts
}

// formatTime is a report time in RFC 3339, "" for a zero time.
func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
}
