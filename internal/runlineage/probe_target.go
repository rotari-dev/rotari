package runlineage

import (
	"path"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// maxProbeDirectories is how many working directories a ProbeTarget checks,
// so that a run whose jobs each have their own does not make a probe of all.
const maxProbeDirectories = 3

// ProbeTarget is one probe that looks at a host now, checking what the jobs
// that ran there needed: `rotari probe-hosts` options, by name. A probe that
// meets them says only that; one GPU does not stand for the node's others.
type ProbeTarget struct {
	// Executor is slurm: a probe is pinned only to a node whose Slurm name
	// is known.
	Executor string `json:"executor"`
	Host     string `json:"host"`
	// RequireGPUs is "1" when one of the jobs had GPUs.
	RequireGPUs string `json:"require_gpus,omitempty"`
	// RequireWritable are the jobs' working directories, at most
	// maxProbeDirectories.
	RequireWritable []string `json:"require_writable,omitempty"`
}

// ProbeNeed is what one job needed of its host.
type ProbeNeed struct {
	GPUs             bool
	WorkingDirectory string
}

// Need is what an attempt of run's job needed of the host it ran on, ran
// being where it did.
func (run Run) Need(job Job, ran Execution) ProbeNeed {
	need := ProbeNeed{GPUs: ran.GPUs, WorkingDirectory: job.Spec.WorkingDirectory}
	if need.WorkingDirectory == "" {
		need.WorkingDirectory = run.CWD
	}
	return need
}

// NewProbeTarget is the probe of slurmNode, a host by its Slurm name, for
// what needs name; nil when the name is unknown, since a hostname may be one
// that sbatch rejects.
func NewProbeTarget(slurmNode string, needs []ProbeNeed) *ProbeTarget {
	if slurmNode == "" {
		return nil
	}
	target := &ProbeTarget{Executor: slurmExecutor, Host: slurmNode}
	for _, need := range needs {
		if need.GPUs {
			target.RequireGPUs = "1"
		}
		dir := need.WorkingDirectory
		if len(target.RequireWritable) < maxProbeDirectories && path.IsAbs(dir) &&
			model.CheckRequirementDir(dir) == nil && !slices.Contains(target.RequireWritable, dir) {
			target.RequireWritable = append(target.RequireWritable, dir)
		}
	}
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
	for _, dir := range target.RequireWritable {
		option("--require-writable", dir)
	}
	return strings.Join(words, " ")
}
