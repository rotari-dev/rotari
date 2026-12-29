package executor

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// runGPUWrapper runs the status wrapper with exactly the given environment
// (plus PATH) and returns the GPU count and source it recorded.
func runGPUWrapper(t *testing.T, environment []string, runEnvironment []string) (*int, string) {
	t.Helper()
	status := runWrapperStatus(t, StatusWrapperScript, environment, runEnvironment)
	return status.GPUs, status.GPUsSource
}

// runWrapperStatus runs the wrapper script makes with exactly the given
// environment (plus PATH) and returns the status.json it recorded.
func runWrapperStatus(t *testing.T, script func([]string, string, []string, string, Prestart, string, ...string) string, environment []string, runEnvironment []string) WrapperStatus {
	t.Helper()
	jobDir := filepath.Join(t.TempDir(), "job")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wrapperPath := filepath.Join(jobDir, "local-wrapper.sh")
	if err := os.WriteFile(wrapperPath, []byte(script([]string{"true"}, jobDir, runEnvironment, t.TempDir(), Prestart{}, "")), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", wrapperPath)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, environment...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("wrapper: %v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(jobDir, "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	var status WrapperStatus
	if err := json.Unmarshal(data, &status); err != nil {
		t.Fatalf("status.json %q: %v", data, err)
	}
	if status.ExitCode != 0 || status.FinishedAt == "" {
		t.Fatalf("unexpected status %s", data)
	}
	return status
}

func TestWrapperRecordsGPUCount(t *testing.T) {
	dir := t.TempDir()
	gpuFile := filepath.Join(dir, "gpufile")
	if err := os.WriteFile(gpuFile, []byte("n1-gpu0\nn1-gpu1\nn2-gpu0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	oneHost := filepath.Join(dir, "nodes1")
	twoHosts := filepath.Join(dir, "nodes2")
	if err := os.WriteFile(oneHost, []byte("n1\nn1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(twoHosts, []byte("n1\nn2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name       string
		env        []string
		runEnv     []string
		want       int
		wantSource string // "" means unknown
	}{
		{"none", nil, nil, 0, ""},
		{"assumption fallback", nil, []string{AssumedGPUsVariable + "=2"}, 2, GPUsFromAssumption},
		{"slurm wins over assumption", []string{"SLURM_JOB_ID=1", "SLURM_GPUS_ON_NODE=4"}, []string{AssumedGPUsVariable + "=2"}, 4, GPUsFromSlurm},
		{"invalid assumption is unknown", nil, []string{AssumedGPUsVariable + "=x"}, 0, ""},
		{"assumption with a leading zero is unknown", nil, []string{AssumedGPUsVariable + "=02"}, 0, ""},
		{"assumption beyond six digits is unknown", nil, []string{AssumedGPUsVariable + "=1234567"}, 0, ""},
		{"slurm", []string{"SLURM_JOB_ID=1", "SLURM_GPUS_ON_NODE=2", "SLURM_JOB_NUM_NODES=3"}, nil, 6, GPUsFromSlurm},
		{"slurm non-numeric count is unknown", []string{"SLURM_JOB_ID=1", "SLURM_GPUS_ON_NODE=2x"}, nil, 0, ""},
		{"invalid slurm count falls back to assumption", []string{"SLURM_JOB_ID=1", "SLURM_GPUS_ON_NODE=2x"}, []string{AssumedGPUsVariable + "=3"}, 3, GPUsFromAssumption},
		{"slurm non-numeric node count is unknown", []string{"SLURM_JOB_ID=1", "SLURM_GPUS_ON_NODE=2", "SLURM_JOB_NUM_NODES=n"}, nil, 0, ""},
		{"slurm without gpus", []string{"SLURM_JOB_ID=1"}, nil, 0, GPUsFromSlurm},
		{"slurm with only CUDA_VISIBLE_DEVICES", []string{"SLURM_JOB_ID=1", "CUDA_VISIBLE_DEVICES=0,1"}, nil, 2, GPUsFromCUDAVisibleDevices},
		{"slurm CUDA_VISIBLE_DEVICES on two nodes is unknown", []string{"SLURM_JOB_ID=1", "SLURM_JOB_NUM_NODES=2", "CUDA_VISIBLE_DEVICES=0"}, nil, 0, ""},
		{"pbs gpufile", []string{"PBS_GPUFILE=" + gpuFile, "CUDA_VISIBLE_DEVICES=0"}, nil, 3, GPUsFromPBSGPUFile},
		{"pbs gpufile missing", []string{"PBS_GPUFILE=" + filepath.Join(dir, "absent")}, nil, 0, GPUsFromPBSGPUFile},
		{"CUDA_VISIBLE_DEVICES wins over assumption", []string{"CUDA_VISIBLE_DEVICES=0,1"}, []string{AssumedGPUsVariable + "=3"}, 2, GPUsFromCUDAVisibleDevices},
		{"cuda uuids", []string{"CUDA_VISIBLE_DEVICES=GPU-a,GPU-b,GPU-c"}, nil, 3, GPUsFromCUDAVisibleDevices},
		{"cuda empty", []string{"CUDA_VISIBLE_DEVICES="}, nil, 0, GPUsFromCUDAVisibleDevices},
		{"cuda NoDevFiles", []string{"CUDA_VISIBLE_DEVICES=NoDevFiles"}, nil, 0, GPUsFromCUDAVisibleDevices},
		{"cuda -1", []string{"CUDA_VISIBLE_DEVICES=-1"}, nil, 0, GPUsFromCUDAVisibleDevices},
		{"condor without GPUs", []string{"CUDA_VISIBLE_DEVICES=10000"}, nil, 0, GPUsFromCUDAVisibleDevices},
		{"condor GPU names", []string{"CUDA_VISIBLE_DEVICES=GPU-aa11,GPU-bb22"}, nil, 2, GPUsFromCUDAVisibleDevices},
		{"cuda one pbs host", []string{"CUDA_VISIBLE_DEVICES=0", "PBS_NODEFILE=" + oneHost}, nil, 1, GPUsFromCUDAVisibleDevices},
		{"cuda two pbs hosts is unknown", []string{"CUDA_VISIBLE_DEVICES=0", "PBS_NODEFILE=" + twoHosts}, nil, 0, ""},
		{"cuda two lsf hosts is unknown", []string{"CUDA_VISIBLE_DEVICES=0", "LSB_HOSTS=a a b"}, nil, 0, ""},
		{"cuda one lsf host", []string{"CUDA_VISIBLE_DEVICES=0,1", "LSB_HOSTS=a a"}, nil, 2, GPUsFromCUDAVisibleDevices},
		{"cuda lsf hosts with a glob", []string{"CUDA_VISIBLE_DEVICES=0", "LSB_HOSTS=* *"}, nil, 1, GPUsFromCUDAVisibleDevices},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gpus, source := runGPUWrapper(t, tc.env, tc.runEnv)
			if tc.wantSource == "" {
				if gpus != nil || source != "" {
					t.Fatalf("got %s from %q, want unknown", describeGPUs(gpus), source)
				}
				return
			}
			if gpus == nil || *gpus != tc.want || source != tc.wantSource {
				t.Fatalf("got %s from %q, want %d from %q", describeGPUs(gpus), source, tc.want, tc.wantSource)
			}
		})
	}
}

func describeGPUs(gpus *int) string {
	if gpus == nil {
		return "nil"
	}
	return fmt.Sprint(*gpus)
}

// A local job inside a scheduler allocation inherits its variables, which
// describe the allocation, so the local wrapper hides them from detection
// and records what the job's own environment gives or its fallback, while a
// scheduler wrapper still detects the allocation's counts.
func TestLocalWrapperDoesNotRecordAnEnclosingAllocation(t *testing.T) {
	slotAd := filepath.Join(t.TempDir(), "machine.ad")
	if err := os.WriteFile(slotAd, []byte("Cpus = 6\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	slurm := []string{"SLURM_JOB_ID=7", "SLURM_GPUS_ON_NODE=8", "SLURM_JOB_NUM_NODES=1", "SLURM_JOB_CPUS_PER_NODE=64", "CUDA_VISIBLE_DEVICES=0,1,2,3,4,5,6,7"}
	cases := []struct {
		name        string
		local       bool
		env, runEnv []string
		gpus, cpus  string
	}{
		{"scheduler wrapper reads the allocation", false, slurm, nil, "8 slurm", "64 slurm"},
		{"local job in Slurm falls back", true, slurm, []string{AssumedGPUsVariable + "=1", AssumedCPUsVariable + "=2"}, "1 assumed", "2 assumed"},
		{"local job in Slurm is unknown without a fallback", true, slurm, nil, "-", "-"},
		{"local job in Slurm counts its own CUDA_VISIBLE_DEVICES", true, slurm, []string{"CUDA_VISIBLE_DEVICES=3"}, "1 cuda_visible_devices", "-"},
		{"local job reads scheduler variables its own environment sets", true, nil, []string{"SLURM_JOB_ID=1", "SLURM_GPUS_ON_NODE=2", "SLURM_JOB_CPUS_PER_NODE=4(x2)"}, "2 slurm", "8 slurm"},
		{"local job in PBS ignores PBS_GPUFILE", true, []string{"PBS_JOBID=1", "PBS_GPUFILE=/nonexistent", "CUDA_VISIBLE_DEVICES=0,1"}, nil, "-", "-"},
		{"local job in LSF ignores its CPUs", true, []string{"LSB_JOBID=1", "LSB_DJOB_NUMPROC=24", "CUDA_VISIBLE_DEVICES=0"}, nil, "-", "-"},
		{"local job in HTCondor ignores its slot", true, []string{"_CONDOR_JOB_AD=/x", "_CONDOR_MACHINE_AD=" + slotAd, "CUDA_VISIBLE_DEVICES=0"}, nil, "-", "-"},
		{"local job in SGE ignores CUDA_VISIBLE_DEVICES", true, []string{"SGE_ROOT=/sge", "JOB_ID=5", "CUDA_VISIBLE_DEVICES=0"}, nil, "-", "-"},
		{"local job outside an allocation reads CUDA_VISIBLE_DEVICES", true, []string{"CUDA_VISIBLE_DEVICES=0,1"}, nil, "2 cuda_visible_devices", "-"},
		{"local job outside an allocation ignores a stray JOB_ID", true, []string{"JOB_ID=5", "CUDA_VISIBLE_DEVICES=0"}, nil, "1 cuda_visible_devices", "-"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			script := StatusWrapperScript
			if tc.local {
				script = LocalStatusWrapperScript
			}
			status := runWrapperStatus(t, script, tc.env, tc.runEnv)
			if got := countDescription(status.GPUs, status.GPUsSource); got != tc.gpus {
				t.Errorf("GPUs = %q, want %q", got, tc.gpus)
			}
			if got := countDescription(status.CPUs, status.CPUsSource); got != tc.cpus {
				t.Errorf("CPUs = %q, want %q", got, tc.cpus)
			}
		})
	}
}

func countDescription(count *int, source string) string {
	if count == nil {
		return "-" + source
	}
	return fmt.Sprintf("%d %s", *count, source)
}

func TestAllocatedGPUsLeavesOutAnAssumedCount(t *testing.T) {
	count := 2
	if got := AllocatedGPUs(&count, GPUsFromSlurm); got == nil || *got != 2 {
		t.Errorf("Slurm's count = %v, want 2", got)
	}
	if got := AllocatedGPUs(&count, GPUsFromAssumption); got != nil {
		t.Errorf("an assumed count = %d, want none", *got)
	}
}
