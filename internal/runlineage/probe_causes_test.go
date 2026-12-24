package runlineage

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/model"
)

func failedFor(kind, cause string, requirements ...hostprobe.Verdict) ProbeNeed {
	need := ProbeNeed{Failure: JobFailure{Kind: kind, Cause: cause}}
	if len(requirements) > 0 {
		need.Probes = []hostprobe.Probed{{Report: hostprobe.Report{Requirements: requirements}}}
	}
	return need
}

// A probe names the causes it does not look at, and leaves out only a failure
// whose own probe missed requirements that are all asked again.
func TestProbeTargetNamesTheCausesItDoesNotCheck(t *testing.T) {
	unwritable := hostprobe.Verdict{Kind: hostprobe.RequireWritable, Path: "/data"}
	shared := hostprobe.Verdict{Kind: hostprobe.RequireFree, Path: "/data", Want: "50 GiB", Scope: "shared"}
	met := hostprobe.Verdict{Kind: hostprobe.RequireWritable, Path: "/data", Met: true}
	const unmet = model.FailureKindUnmetRequirement
	for _, test := range []struct {
		name  string
		needs []ProbeNeed
		want  []string
	}{
		{"no failure", []ProbeNeed{{}}, nil},
		{"most frequent first, then by name", []ProbeNeed{
			failedFor("diagnosis", "b"), failedFor("diagnosis", "c"), failedFor("diagnosis", "a"), failedFor("diagnosis", "c"), {},
		}, []string{"c", "a", "b"}},
		{"unmet requirement asked again", []ProbeNeed{failedFor(unmet, "requirement", unwritable)}, nil},
		{"unmet requirement found by its log", []ProbeNeed{failedFor("diagnosis", model.ProbeRequirementNotMetRule, unwritable)}, nil},
		{"unmet requirement beside another cause", []ProbeNeed{failedFor(unmet, "requirement", unwritable), failedFor("diagnosis", "Python exception")}, []string{"Python exception"}},
		{"another cause after a missed requirement", []ProbeNeed{failedFor("diagnosis", "Python exception", unwritable)}, []string{"Python exception"}},
		{"unmet requirement of every node", []ProbeNeed{failedFor(unmet, "requirement", unwritable, shared)}, []string{"requirement"}},
		{"unmet requirement without a report", []ProbeNeed{failedFor(unmet, "requirement")}, []string{"requirement"}},
		{"unmet requirement with a report that met all", []ProbeNeed{failedFor(unmet, "requirement", met)}, []string{"requirement"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := NewProbeTarget("gpu12", test.needs, nil).NotChecked; !reflect.DeepEqual(got, test.want) {
				t.Errorf("not checked = %q, want %q", got, test.want)
			}
		})
	}
}

// A fault of the GPU or its driver asks for a probe that starts CUDA and
// counts as checked by it, unless the job had no GPU or its driver was only
// too old; a fault its log alone shows leaves the recorded cause unchecked.
func TestProbeTargetStartsCUDAForAGPUFault(t *testing.T) {
	gpu := func(cause, evidence string) ProbeNeed {
		need := failedFor("diagnosis", cause)
		need.GPUs, need.Failure.Evidence = true, evidence
		return need
	}
	noGPU := gpu(model.GPUUnavailableRule, "no CUDA-capable device is detected")
	noGPU.GPUs = false
	inLog := ProbeNeed{GPUs: true, GPUFault: true}
	for _, test := range []struct {
		name  string
		needs []ProbeNeed
		init  bool
		want  []string
	}{
		{"device error", []ProbeNeed{gpu(model.GPUDeviceErrorRule, "GPU has fallen off the bus")}, true, nil},
		{"unavailable", []ProbeNeed{gpu(model.GPUUnavailableRule, "Failed to initialize NVML")}, true, nil},
		{"driver too old", []ProbeNeed{gpu(model.GPUUnavailableRule, "The NVIDIA driver on your system is too old")}, false, []string{model.GPUUnavailableRule}},
		{"no GPU asked for", []ProbeNeed{noGPU}, false, []string{model.GPUUnavailableRule}},
		{"only in the log", []ProbeNeed{gpu("Command or executable not found", "uv: command not found"), inLog}, true, []string{"Command or executable not found"}},
		{"another cause", []ProbeNeed{gpu("Python exception", "")}, false, []string{"Python exception"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := NewProbeTarget("gpu12", test.needs, nil)
			if target.RequireCUDAInit != test.init || !reflect.DeepEqual(target.NotChecked, test.want) {
				t.Errorf("target = %+v, want CUDA started %v and not checked %q", target, test.init, test.want)
			}
			if got := strings.Contains(target.Command("", func(text string) string { return text }), " --require-cuda-init"); got != test.init {
				t.Errorf("command has --require-cuda-init: %v, want %v", got, test.init)
			}
		})
	}
}

// Logs are read only for a suggested host's quick failures with a GPU, a
// bounded number of them, until one shows a fault.
func TestNodeFailuresReadLogsForAGPUFault(t *testing.T) {
	run := func(faultAt, quick int, others string) (Run, *int) {
		read := new(int)
		var jobs []Job
		for id := 1; id <= quick; id++ {
			job := ranOn(id, "gpu12", time.Second, StatusFailed)
			job.Result.SlurmNode = "gpu12"
			// The first job had no GPU.
			job.Ran.GPUs = id > 1
			job.Ran.GPUFault = func() string {
				*read++
				if id >= faultAt {
					return "GPU is lost"
				}
				return ""
			}
			jobs = append(jobs, job)
		}
		return Run{Jobs: append(jobs, ranOn(99, "gpu07", 2*time.Minute, others))}, read
	}
	loaded, read := run(3, 5, StatusSuccess)
	nodes := NodeFailures(loaded)
	if fault := nodes[0].GPUFault; fault == nil || fault.JobID != loaded.Jobs[2].Spec.ID || fault.Evidence != "GPU is lost" || *read != 2 || !nodes[0].ProbeTarget.RequireCUDAInit {
		t.Errorf("node = %+v after %d logs, want the fault of the third job after 2", nodes[0], *read)
	}
	loaded, read = run(100, 30, StatusSuccess)
	if nodes := NodeFailures(loaded); nodes[0].GPUFault != nil || *read != maxGPUFaultLogs || nodes[0].ProbeTarget.RequireCUDAInit {
		t.Errorf("node = %+v after %d logs, want no fault after %d", nodes[0], *read, maxGPUFaultLogs)
	}
	loaded, read = run(1, 1, StatusSuccess)
	if nodes := NodeFailures(loaded); nodes[0].Suggestion != "" || nodes[0].GPUFault != nil || *read != 0 {
		t.Errorf("node = %+v after %d logs, want none read without a suggestion", nodes[0], *read)
	}
}

// A job stopped at a path it could not read asks for a probe that reads its
// working directory and its --require-readable paths, relative ones under
// that directory, and counts as checked while there is room for all.
func TestProbeTargetReadsThePathsAJobCouldNot(t *testing.T) {
	run := Run{CWD: "/run"}
	need := func(dir string, paths ...string) ProbeNeed {
		job := ranOn(1, "gpu12", time.Second, StatusFailed)
		job.Result.Error = model.UnreadablePathErrorPrefix + "gpu12: x"
		job.Spec.WorkingDirectory, job.Spec.RequireReadable = dir, paths
		return run.Need(job, *job.Ran)
	}
	var many []string
	for index := range maxProbeUnmet {
		many = append(many, fmt.Sprintf("/data/%d", index))
	}
	for _, test := range []struct {
		name string
		need ProbeNeed
		want []string
		left bool
	}{
		{"absolute and relative", need("/work", "/data", "conf/a b.yaml", "/work"), []string{"/work", "/data", "/work/conf/a b.yaml"}, false},
		{"the run's directory", need("", "/data"), []string{"/run", "/data"}, false},
		{"more than fit", need("/work", many...), nil, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			target := NewProbeTarget("gpu12", []ProbeNeed{test.need}, test.need.Probes)
			got := slices.Clone(target.RequireReadable)
			slices.Sort(got)
			want := slices.Sorted(slices.Values(test.want))
			if test.want != nil && !slices.Equal(got, want) || len(got) > maxProbeUnmet || (len(target.NotChecked) > 0) != test.left {
				t.Errorf("target = %+v, want to read %q, a cause left out %v", target, test.want, test.left)
			}
		})
	}
	if target := NewProbeTarget("gpu12", []ProbeNeed{need("/work", "/a b")}, need("/work", "/a b").Probes); !strings.Contains(target.Command("", func(text string) string { return "'" + text + "'" }), " --require-readable '/a b'") {
		t.Errorf("command = %s", target.Command("", func(text string) string { return text }))
	}
}
