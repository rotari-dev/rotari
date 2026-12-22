package executor

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

// fakeProbeRotari makes probeExecutable a script that records its arguments
// in a file beside it and runs body, and returns the file.
func fakeProbeRotari(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	argsFile := filepath.Join(dir, "args")
	script := filepath.Join(dir, "rotari")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > "+ShellQuote(argsFile)+"\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	previous := probeExecutable
	probeExecutable = func() (string, error) { return script, nil }
	t.Cleanup(func() { probeExecutable = previous })
	return argsFile
}

// runProbeWrapper runs the status wrapper of a job with requirements whose
// command creates a marker, and returns its status, its stderr, and whether
// the command ran.
func runProbeWrapper(t *testing.T, job model.JobSpec) (WrapperStatus, string, bool) {
	t.Helper()
	jobDir := filepath.Join(t.TempDir(), "job")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(jobDir, "ran")
	checks, err := JobPrestart(job, job.EnvMode)
	if err != nil {
		t.Fatal(err)
	}
	command := []string{"sh", "-c", ": > " + ShellQuote(marker)}
	wrapperPath := filepath.Join(jobDir, "wrapper.sh")
	if err := os.WriteFile(wrapperPath, []byte(StatusWrapperScript(command, jobDir, nil, t.TempDir(), checks, "", job.EnvMode)), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", wrapperPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	_ = cmd.Run()
	status, ok := LoadWrapperStatus(testStore(), filepath.Join(jobDir, "status.json"))
	if !ok {
		data, _ := os.ReadFile(filepath.Join(jobDir, "status.json"))
		t.Fatalf("status.json does not parse: %q", data)
	}
	_, err = os.Stat(marker)
	return status, stderr.String(), err == nil
}

func TestJobWithoutRequirementsNeedsNoRotariBinary(t *testing.T) {
	previous := probeExecutable
	probeExecutable = func() (string, error) { return "", errors.New("not asked") }
	t.Cleanup(func() { probeExecutable = previous })
	checks, err := JobPrestart(model.JobSpec{RequireReadable: []string{"in"}}, "")
	if err != nil || checks.Probe != "" || len(checks.RequireReadable) != 1 {
		t.Fatalf("JobPrestart = %+v, %v; want the readable path and no probe", checks, err)
	}
	if _, err := JobPrestart(model.JobSpec{RequireFree: []string{"/s=1G"}}, ""); err == nil {
		t.Fatal("JobPrestart with a requirement but no binary succeeded")
	}
}

func TestWrapperRunsCommandWhenProbeMeetsRequirements(t *testing.T) {
	argsFile := fakeProbeRotari(t, "echo 'WARNING: rotari probe: the report is not saved in the attempt: test' >&2\nexit 0\n")
	gpus := 1
	status, stderr, ran := runProbeWrapper(t, model.JobSpec{RequireGPUs: &gpus, RequireFree: []string{"/scratch dir=1G", "tmp=5M"}})
	if !ran || status.ExitCode != 0 || status.Error != "" {
		t.Fatalf("ran=%v status=%#v stderr=%q, want the command run", ran, status, stderr)
	}
	if !strings.Contains(stderr, "WARNING: rotari probe: the report is not saved") {
		t.Errorf("stderr = %q, want the probe's own stderr kept", stderr)
	}
	args, err := os.ReadFile(argsFile)
	if want := "probe\n--require-gpus\n1\n--require-free\n/scratch dir=1G\n--require-free\ntmp=5M\n"; err != nil || string(args) != want {
		t.Errorf("probe arguments = %q (%v), want %q", args, err, want)
	}
}

func TestWrapperFailsBeforeCommandWhenProbeFails(t *testing.T) {
	host := wrapperHostname(t)
	gpus := 1
	for _, test := range []struct {
		name, body, detail string
	}{
		{
			name:   "unmet requirements give the first",
			body:   "printf '%s\\n' 'rotari probe: requirement not met: free /a\"b\\c >= 1 GiB: 10 MiB free' 'rotari probe: requirement not met: gpus >= 1: 0 usable' >&2\nexit 1\n",
			detail: `free /a"b\c >= 1 GiB: 10 MiB free`,
		},
		{name: "a failure without a requirement line", body: "echo 'rotari: invalid option' >&2\nexit 2\n", detail: "rotari probe could not check the requirements (exit 2)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fakeProbeRotari(t, test.body)
			status, stderr, ran := runProbeWrapper(t, model.JobSpec{RequireGPUs: &gpus})
			if ran {
				t.Fatal("the command ran")
			}
			if want := model.UnmetRequirementErrorPrefix + host + ": " + test.detail; status.Phase != "finished" || status.ExitCode != 1 || status.Error != want {
				t.Fatalf("status = %#v, want exit 1 and error %q", status, want)
			}
			if !strings.HasSuffix(stderr, model.UnmetRequirementLogPrefix+host+": "+test.detail+"\n") {
				t.Fatalf("stderr = %q, want it to end with the wrapper's line", stderr)
			}
			if kinds := model.FailureKinds(model.JobResult{ExitCode: status.ExitCode, Error: status.Error}); len(kinds) != 1 || kinds[0] != model.FailureKindUnmetRequirement {
				t.Errorf("failure kinds = %v, want unmet_requirement", kinds)
			}
		})
	}
}

func TestWrapperFailsWhenRotariCannotRunOnTheNode(t *testing.T) {
	host := wrapperHostname(t)
	missing := filepath.Join(t.TempDir(), "no", "rotari")
	previous := probeExecutable
	probeExecutable = func() (string, error) { return missing, nil }
	t.Cleanup(func() { probeExecutable = previous })
	for _, envMode := range []string{"", model.EnvModeNone} {
		status, stderr, ran := runProbeWrapper(t, model.JobSpec{RequireFree: []string{"/scratch=1G"}, EnvMode: envMode})
		want := model.UnmetRequirementErrorPrefix + host + ": cannot run " + missing + " to check the requirements"
		if ran || status.ExitCode != 1 || status.Error != want {
			t.Fatalf("env mode %q: ran=%v status=%#v stderr=%q, want error %q", envMode, ran, status, stderr, want)
		}
	}
}

func TestPrestartErrorFromSSHLog(t *testing.T) {
	text, ok := model.PrestartErrorFromLog(model.UnmetRequirementLogPrefix + "gpu12: gpus >= 1: 0 usable")
	if !ok || text != model.UnmetRequirementErrorPrefix+"gpu12: gpus >= 1: 0 usable" {
		t.Errorf("PrestartErrorFromLog = %q, %v", text, ok)
	}
	if _, ok := model.PrestartErrorFromLog("rotari probe: requirement not met: gpus >= 1: 0 usable"); ok {
		t.Error("the probe's own line was taken for the wrapper's")
	}
}

// The wrapper passes the probe the GPUs it detected as allocated in its own
// full environment, also when --env-mode NONE hides that environment from
// the probe, and nothing for a count --assume-gpus supplied or a job that
// requires no GPUs.
func TestWrapperPassesTheProbeTheAllocatedGPUs(t *testing.T) {
	gpus := 2
	for _, test := range []struct {
		name    string
		job     model.JobSpec
		env     []string
		wantArg string
	}{
		{"Slurm allocation", model.JobSpec{RequireGPUs: &gpus}, []string{"SLURM_JOB_ID=7", "SLURM_GPUS_ON_NODE=1"}, "--allocated-gpus=1"},
		{"Slurm allocation under NONE", model.JobSpec{RequireGPUs: &gpus, EnvMode: model.EnvModeNone}, []string{"SLURM_JOB_ID=7", "SLURM_GPUS_ON_NODE=1"}, "--allocated-gpus=1"},
		{"Slurm job without GPUs", model.JobSpec{RequireGPUs: &gpus}, []string{"SLURM_JOB_ID=7"}, "--allocated-gpus=0"},
		{"CUDA_VISIBLE_DEVICES", model.JobSpec{RequireGPUs: &gpus}, []string{"CUDA_VISIBLE_DEVICES=0,1,2"}, "--allocated-gpus=3"},
		{"assumed count", model.JobSpec{RequireGPUs: &gpus}, []string{AssumedGPUsVariable + "=4"}, ""},
		{"no GPU requirement", model.JobSpec{RequireFree: []string{"/tmp=1K"}}, []string{"SLURM_JOB_ID=7", "SLURM_GPUS_ON_NODE=1"}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			argsFile := fakeProbeRotari(t, "exit 0\n")
			jobDir := filepath.Join(t.TempDir(), "job")
			if err := os.MkdirAll(jobDir, 0o755); err != nil {
				t.Fatal(err)
			}
			checks, err := JobPrestart(test.job, test.job.EnvMode)
			if err != nil {
				t.Fatal(err)
			}
			wrapperPath := filepath.Join(jobDir, "wrapper.sh")
			if err := os.WriteFile(wrapperPath, []byte(StatusWrapperScript([]string{"true"}, jobDir, nil, t.TempDir(), checks, "", test.job.EnvMode)), 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("/bin/sh", wrapperPath)
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, test.env...)
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("wrapper: %v\n%s", err, output)
			}
			data, err := os.ReadFile(argsFile)
			if err != nil {
				t.Fatalf("the probe did not run: %v", err)
			}
			args := strings.Split(strings.TrimSpace(string(data)), "\n")
			var allocated []string
			for _, arg := range args {
				if strings.HasPrefix(arg, "--allocated-gpus") {
					allocated = append(allocated, arg)
				}
			}
			if want := []string{test.wantArg}; test.wantArg == "" && len(allocated) != 0 || test.wantArg != "" && !slices.Equal(allocated, want) {
				t.Fatalf("probe arguments = %q, want allocation argument %q", args, test.wantArg)
			}
		})
	}
}
