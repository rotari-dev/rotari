package runlineage

import (
	"path"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/model"
)

// maxProbeDirectories is how many working directories a ProbeTarget checks,
// so that a run whose jobs each have their own does not make a probe of all.
const maxProbeDirectories = 3

// maxProbeUnmet is how many requirements that earlier probes found not met a
// ProbeTarget checks again, the newest, so that jobs that each required their
// own directory do not make a command too long to read.
const maxProbeUnmet = 10

// ProbeTarget is one probe that looks at a host now, checking what the jobs
// that ran there needed and what earlier probes there found not met:
// `rotari probe-hosts` options, by name. A probe that meets them says only
// that; one GPU does not stand for the node's others.
type ProbeTarget struct {
	// Executor is slurm for a node whose Slurm name is known, else the
	// executor of the jobs that ran there, "" when that was not recorded.
	Executor string `json:"executor"`
	Host     string `json:"host"`
	// HostUnconfirmed reports that Host is only the hostname the jobs
	// recorded, which Executor may not know the host by: such a target is no
	// command to run as it stands.
	HostUnconfirmed bool `json:"host_unconfirmed,omitempty"`
	// RequireGPUs is "1" when one of the jobs had GPUs, or the GPUs an
	// earlier probe missed.
	RequireGPUs string `json:"require_gpus,omitempty"`
	// RequireCUDA and RequireFree are only what earlier probes missed.
	RequireCUDA string `json:"require_cuda,omitempty"`
	// RequireCUDAInit is set when a job with a GPU failed for a fault of the
	// GPU or its driver, or its log shows one, or an earlier probe missed it.
	RequireCUDAInit bool     `json:"require_cuda_init,omitempty"`
	RequireFree     []string `json:"require_free,omitempty"`
	// RequireWritable are the directories earlier probes could not write,
	// then the jobs' working directories, at most maxProbeDirectories.
	RequireWritable []string `json:"require_writable,omitempty"`
	// RequireReadable are the paths that a job's check before its command
	// found it could not read, one of them at least, and those earlier probes
	// missed.
	RequireReadable []string `json:"require_readable,omitempty"`
	// NotChecked are the causes of the jobs' failures that the probe does not
	// look at, the most frequent first: when it passes, they may still be there.
	NotChecked []string `json:"not_checked,omitempty"`
}

// ProbeNeed is what one job needed of its host and, for one that failed
// there, why.
type ProbeNeed struct {
	// Executor is what ran the job, "" when that was not recorded.
	Executor         string
	GPUs             bool
	WorkingDirectory string
	// Failure is empty for a job that did not fail.
	Failure JobFailure
	// GPUFault reports that the log of a job with GPUs shows a fault of the
	// GPU or its driver, whatever Failure says (Execution.GPUFault).
	GPUFault bool
	// Probes are the attempt's own probe reports, and what its wrapper's
	// check of its paths missed (Unreadable).
	Probes []hostprobe.Probed
}

// Need is what an attempt of run's job, with that attempt's outcome, needed
// of the host it ran on, ran being where it did.
func (run Run) Need(job Job, ran Execution) ProbeNeed {
	need := ProbeNeed{Executor: run.executorOf(job), GPUs: ran.GPUs, WorkingDirectory: job.Spec.WorkingDirectory, Probes: ran.Probes}
	need.Failure, _ = Failure(job)
	need.Probes = append(slices.Clip(need.Probes), run.Unreadable(job, ran)...)
	if need.WorkingDirectory == "" {
		need.WorkingDirectory = run.CWD
	}
	return need
}

// executorOf is the executor that ran job: its own, else the run's.
func (run Run) executorOf(job Job) string {
	switch {
	case job.Result.Slurm != nil:
		return slurmExecutor
	case job.Spec.Executor != "":
		return job.Spec.Executor
	}
	return run.DefaultExecutor
}

// Unreadable is a report of the paths an attempt that failed because one of
// them could not be read had to read: its job's --require-readable paths and
// its working directory; nothing for any other attempt. Its error names only
// the first that failed.
func (run Run) Unreadable(job Job, ran Execution) []hostprobe.Probed {
	if failure, _ := Failure(job); failure.Kind != model.FailureKindUnreadablePath {
		return nil
	}
	dir := job.Spec.WorkingDirectory
	if dir == "" {
		dir = run.CWD
	}
	paths := []string{dir}
	for _, required := range job.Spec.RequireReadable {
		if !path.IsAbs(required) && dir != "" {
			required = path.Join(dir, required)
		}
		if !slices.Contains(paths, required) {
			paths = append(paths, required)
		}
	}
	return []hostprobe.Probed{hostprobe.Unreadable(ran.FinishedAt, paths)}
}

// NewHostProbeTarget is the probe of host, whose Slurm name is slurmNode.
// When that is unknown it is unconfirmed, with the executor of the last of
// needs that names one, since a hostname may be one that sbatch rejects.
func NewHostProbeTarget(host, slurmNode string, needs []ProbeNeed, probes []hostprobe.Probed) *ProbeTarget {
	if slurmNode != "" {
		return NewProbeTarget(slurmNode, needs, probes)
	}
	target := NewProbeTarget(host, needs, probes)
	target.Executor, target.HostUnconfirmed = "", true
	for _, need := range needs {
		if need.Executor != "" {
			target.Executor = need.Executor
		}
	}
	return target
}

// NewProbeTarget is the probe of slurmNode, a host by its Slurm name, for
// what needs name and what probes, reports from that node, found not met and
// did not since find met (hostprobe.StillUnmet).
func NewProbeTarget(slurmNode string, needs []ProbeNeed, probes []hostprobe.Probed) *ProbeTarget {
	target := &ProbeTarget{Executor: slurmExecutor, Host: slurmNode}
	var leftOut []hostprobe.Check
	asked := 0
	for _, check := range hostprobe.StillUnmet(probes) {
		if !check.AskAgain || asked == maxProbeUnmet {
			leftOut = append(leftOut, check)
			continue
		}
		asked++
		switch check.Kind {
		case hostprobe.RequireGPUs:
			target.RequireGPUs = check.Option()
		case hostprobe.RequireCUDA:
			target.RequireCUDA = check.Option()
		case hostprobe.RequireCUDAInit:
			target.RequireCUDAInit = true
		case hostprobe.RequireFree:
			target.RequireFree = append(target.RequireFree, check.Option())
		case hostprobe.RequireWritable:
			target.RequireWritable = append(target.RequireWritable, check.Option())
		case hostprobe.RequireReadable:
			target.RequireReadable = append(target.RequireReadable, check.Option())
		}
	}
	directories := len(target.RequireWritable) + maxProbeDirectories
	for _, need := range needs {
		if need.GPUs && target.RequireGPUs == "" {
			target.RequireGPUs = "1"
		}
		target.RequireCUDAInit = target.RequireCUDAInit || need.GPUFault || gpuFaultCause(need)
		dir := need.WorkingDirectory
		if len(target.RequireWritable) < directories && path.IsAbs(dir) &&
			model.CheckRequirementDir(dir) == nil && !slices.Contains(target.RequireWritable, dir) {
			target.RequireWritable = append(target.RequireWritable, dir)
		}
	}
	target.NotChecked = uncheckedCauses(needs, leftOut)
	return target
}

// Command is the shell command that submits target's probe, its values quoted
// by quote. An empty baseDir leaves --basedir out, for a state directory the
// command would use anyway.
func (target ProbeTarget) Command(baseDir string, quote func(string) string) string {
	words := []string{"rotari probe-hosts"}
	option := func(name, value string) {
		if value != "" {
			words = append(words, name+" "+quote(value))
		}
	}
	option("--basedir", baseDir)
	option("--executor", target.Executor)
	option("--hosts", target.Host)
	option("--require-gpus", target.RequireGPUs)
	option("--require-cuda", target.RequireCUDA)
	if target.RequireCUDAInit {
		words = append(words, "--require-cuda-init")
	}
	for _, free := range target.RequireFree {
		option("--require-free", free)
	}
	for _, dir := range target.RequireWritable {
		option("--require-writable", dir)
	}
	for _, required := range target.RequireReadable {
		option("--require-readable", required)
	}
	return strings.Join(words, " ")
}
