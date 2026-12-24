package interfaces

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// probeReport is the part of rotari probe --json these tests read.
type probeReport struct {
	SchemaVersion int `json:"schema_version"`
	Host          string
	GPUs          struct {
		Usable            *int    `json:"usable"`
		DriverCUDAVersion *string `json:"driver_cuda_version"`
		Devices           []struct {
			UUID string `json:"uuid"`
		} `json:"devices"`
		Sources []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"sources"`
	} `json:"gpus"`
	Disks []struct {
		Path  string   `json:"path"`
		Roles []string `json:"roles"`
		Write *struct {
			Status string `json:"status"`
		} `json:"write"`
	} `json:"disks"`
	Requirements []struct {
		Kind  string `json:"kind"`
		Have  string `json:"have"`
		Met   bool   `json:"met"`
		Scope string `json:"scope"`
	} `json:"requirements"`
	Met bool `json:"met"`
}

func parseProbe(t *testing.T, r support.Result) probeReport {
	t.Helper()
	var report probeReport
	if err := json.Unmarshal([]byte(r.Stdout), &report); err != nil {
		t.Fatalf("probe --json: %v\n%s", err, r)
	}
	return report
}

// fakeNVIDIASMI writes an nvidia-smi that prints script's output into a
// directory of its own and returns the directory.
func fakeNVIDIASMI(t *testing.T, e *support.Env, name, script string) string {
	t.Helper()
	dir := filepath.Join(e.Root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nvidia-smi"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

const twoGPUs = `if [ "$1" = -q ]; then
  printf '%s\n' 'Driver Version : 550.1' 'CUDA Version : 12.4'
  exit 0
fi
printf '%s\n' '0, GPU-aaaa, Test GPU, 16384, 550.1, 00000000:0C:00.0' '1, GPU-bbbb, Test GPU, 16384, 550.1, 00000000:0C:00.0'
`

func TestProbeReportsGPUsAndChecksRequirements(t *testing.T) {
	covers(t, "CLI-60")
	e := support.NewEnv(t)
	gpuPath := fakeNVIDIASMI(t, e, "gpus", twoGPUs)
	empty := filepath.Join(e.Root, "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("usable GPUs follow CUDA_VISIBLE_DEVICES", func(t *testing.T) {
		in := e.WithVar("PATH", gpuPath).WithVar("CUDA_VISIBLE_DEVICES", "1")
		r := in.Rotari("probe", "--json", "--require-gpus", "1", "--require-cuda", "12.4")
		report := parseProbe(t, r)
		if r.Code != 0 || !report.Met || report.GPUs.Usable == nil || *report.GPUs.Usable != 1 || len(report.GPUs.Devices) != 2 || report.SchemaVersion != 1 ||
			report.GPUs.DriverCUDAVersion == nil || *report.GPUs.DriverCUDAVersion != "12.4" {
			t.Errorf("probe with one of two GPUs visible = %s, want exit 0, met, usable 1 of 2 devices, driver CUDA 12.4", r)
		}
		r = in.Rotari("probe", "--require-cuda", "12.6")
		if r.Code != 1 || !strings.Contains(r.Stderr, "rotari probe: requirement not met: cuda >= 12.6: driver supports 12.4") {
			t.Errorf("probe --require-cuda 12.6 = %s, want exit 1 naming the driver's version", r)
		}
		// Listing GPUs does not show that CUDA starts with them.
		python := filepath.Join(gpuPath, "python3")
		for _, test := range []struct{ answer, says string }{
			{"echo error cuInit 3 CUDA_ERROR_NOT_INITIALIZED", "cuInit failed: CUDA_ERROR_NOT_INITIALIZED (3)"},
			{"echo ok 1", ""},
			{"", "unknown: python3, which starts CUDA for the check, is not on PATH"},
		} {
			_ = os.Remove(python)
			if test.answer != "" {
				if err := os.WriteFile(python, []byte("#!/bin/sh\n"+test.answer+"\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			r = in.Rotari("probe", "--require-cuda-init")
			if met := test.says == ""; met != (r.Code == 0) || !met && !strings.Contains(r.Stderr, "rotari probe: requirement not met: CUDA starts: "+test.says) {
				t.Errorf("probe --require-cuda-init with python3 %q = %s, want %q", test.answer, r, test.says)
			}
		}
		r = in.Rotari("probe", "--require-gpus", "2")
		if r.Code != 1 || !strings.Contains(r.Stderr, "rotari probe: requirement not met: gpus >= 2: 1 usable") || !strings.Contains(r.Stdout, "FAIL  gpus >= 2: 1 usable") {
			t.Errorf("probe --require-gpus 2 = %s, want exit 1 naming the requirement on stderr and in the report", r)
		}
		// Beyond the GPUs allocated to the job, every node falls as short.
		const beyond = "rotari probe: requirement not met: gpus >= 2: 1 usable (the job's allocation has 1 GPU, the same on every node)"
		r = in.Rotari("probe", "--json", "--require-gpus", "2", "--allocated-gpus", "1")
		if report := parseProbe(t, r); r.Code != 1 || !strings.Contains(r.Stderr, beyond) || len(report.Requirements) != 1 || report.Requirements[0].Scope != "allocation" {
			t.Errorf("probe --require-gpus 2 --allocated-gpus 1 = %s, want exit 1 with the allocation's note and scope", r)
		}
		r = in.Rotari("probe", "--json", "--require-gpus", "2", "--allocated-gpus", "2")
		if report := parseProbe(t, r); r.Code != 1 || strings.Contains(r.Stderr, "the same on every node") || len(report.Requirements) != 1 || report.Requirements[0].Scope != "" {
			t.Errorf("probe --require-gpus 2 --allocated-gpus 2 = %s, want exit 1 without a note or scope", r)
		}
	})

	t.Run("without nvidia-smi the count is unknown, and a requirement on it fails", func(t *testing.T) {
		in := e.WithVar("PATH", empty)
		r := in.Rotari("probe", "--json")
		report := parseProbe(t, r)
		if r.Code != 0 || !report.Met || report.GPUs.Usable != nil {
			t.Errorf("probe without nvidia-smi = %s, want exit 0 and an unknown count", r)
		}
		r = in.Rotari("probe", "--require-gpus", "0")
		if r.Code != 1 || !strings.Contains(r.Stderr, "rotari probe: requirement not met: gpus >= 0: unknown: nvidia-smi missing") {
			t.Errorf("probe --require-gpus 0 without nvidia-smi = %s, want exit 1 naming the missing source", r)
		}
	})

	t.Run("invalid values are refused", func(t *testing.T) {
		for _, args := range [][]string{
			{"--require-gpus", "-1"},
			{"--allocated-gpus", "1"},
			{"--require-gpus", "1", "--allocated-gpus", "x"},
			{"--require-memory", "lots"},
			{"--require-cuda", "twelve"},
			{"--require-free", "/scratch"},
			{"--require-free", "=1G"},
			{"--timeout", "0s"},
			{"extra"},
		} {
			r := e.Rotari(append([]string{"probe"}, args...)...)
			if r.Code != 1 || r.Stdout != "" {
				t.Errorf("probe %q = %s, want exit 1 without a report", args, r)
			}
		}
	})
}

func TestProbeChecksDirectoriesAndWritesOnlyWhereNamed(t *testing.T) {
	covers(t, "CLI-60")
	e := support.NewEnv(t)
	scratch := filepath.Join(e.Root, "scratch")
	readOnly := filepath.Join(e.Root, "read-only")
	for _, dir := range []string{scratch, readOnly} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(readOnly, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(readOnly, 0o755) })

	r := e.Rotari("probe", "--json", "--require-free", scratch+"=1K", "--require-writable", scratch)
	report := parseProbe(t, r)
	if r.Code != 0 || !report.Met || len(report.Requirements) != 2 {
		t.Errorf("probe of a writable directory = %s, want both requirements met", r)
	}
	if entries, err := os.ReadDir(scratch); err != nil || len(entries) != 0 {
		t.Errorf("scratch holds %v (%v) after the write check, want nothing", entries, err)
	}

	r = e.Rotari("probe", "--require-free", scratch+"=16000P")
	if r.Code != 1 || !strings.Contains(r.Stderr, "rotari probe: requirement not met: free "+scratch+" >= 15.6 EiB:") {
		t.Errorf("probe asking for more space than any disk has = %s, want exit 1", r)
	}

	// The working directory, here a read-only one, is read but never written.
	r = e.In(readOnly).Rotari("probe", "--json")
	report = parseProbe(t, r)
	if r.Code != 0 || len(report.Disks) < 1 || report.Disks[0].Path != readOnly || !slices.Contains(report.Disks[0].Roles, "working_directory") || report.Disks[0].Write != nil {
		t.Errorf("probe in a read-only directory = %s, want its working directory reported without a write check", r)
	}

	if os.Geteuid() == 0 {
		t.Skip("root writes into a read-only directory")
	}
	r = e.Rotari("probe", "--require-writable", readOnly)
	if r.Code != 1 || !strings.Contains(r.Stderr, "rotari probe: requirement not met: writable "+readOnly+": not writable: create:") {
		t.Errorf("probe --require-writable on a read-only directory = %s, want exit 1 naming the create failure", r)
	}
}

func TestProbeInFrontOfAJobStopsItWithADiagnosis(t *testing.T) {
	covers(t, "CLI-60")
	e := support.NewEnv(t)
	noGPUs := fakeNVIDIASMI(t, e, "no-gpus", "echo 'No devices were found'\nexit 6\n")
	in := e.WithVar("PATH", noGPUs+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "guarded"
	ran := filepath.Join(e.Root, "ran")
	job := support.AddedJobID(t, in.MustRotari("add", "-p", project, "--", "sh", "-c", `"$0" probe --require-gpus 1 && touch "$1"`, e.Binary(), ran))
	if run := in.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("run of a job whose probe fails: %s", run)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Errorf("the job's command ran after its probe failed")
	}
	text := e.MustRotari("show", "-p", project, "-j", job).Stdout
	for _, want := range []string{
		"Probe requirement not met on the node",
		"rotari probe: requirement not met: gpus >= 1: 0 usable",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("show -j lacks %q:\n%s", want, text)
		}
	}
	var lineage struct {
		Failures []struct {
			Kind  string `json:"kind"`
			Cause string `json:"cause"`
			Hosts []struct {
				Host string `json:"host"`
			} `json:"hosts"`
		} `json:"failures"`
	}
	output := e.MustRotari("lineage", "-p", project, "--json", e.LastRunID(project)).Stdout
	if err := json.Unmarshal([]byte(output), &lineage); err != nil {
		t.Fatalf("lineage --json: %v\n%s", err, output)
	}
	if len(lineage.Failures) != 1 || lineage.Failures[0].Kind != "diagnosis" || lineage.Failures[0].Cause != "Probe requirement not met on the node" || len(lineage.Failures[0].Hosts) != 1 {
		t.Errorf("lineage failures = %+v, want one group under the probe diagnosis with its host", lineage.Failures)
	}
}

// probeAttempt is the part of a job's attempt, in show --json and /api/run,
// that holds what rotari probe saved in it.
type probeAttempt struct {
	Probes []struct {
		Name   string       `json:"name"`
		Report *probeReport `json:"report"`
		Error  string       `json:"error"`
	} `json:"probes"`
	ProbeVerdict string `json:"probe_verdict"`
	ProbesError  string `json:"probes_error"`
}

func checkProbeAttempt(t *testing.T, where string, attempts []probeAttempt) {
	t.Helper()
	if len(attempts) != 1 {
		t.Fatalf("%s attempts = %+v, want one", where, attempts)
	}
	attempt := attempts[0]
	if attempt.ProbeVerdict != "FAIL gpus >= 3: 2 usable" || attempt.ProbesError != "" || len(attempt.Probes) != 2 {
		t.Fatalf("%s attempt = %+v, want two probes and the failed one's verdict", where, attempt)
	}
	for i, wantMet := range []bool{true, false} {
		probe := attempt.Probes[i]
		if probe.Error != "" || probe.Report == nil || probe.Report.Met != wantMet || probe.Report.GPUs.Usable == nil || *probe.Report.GPUs.Usable != 2 {
			t.Errorf("%s probe %d = %+v, want a report with 2 usable GPUs and met %v", where, i, probe, wantMet)
		}
	}
}

func TestProbeInAJobIsSavedInTheAttempt(t *testing.T) {
	covers(t, "CLI-61")
	e := support.NewEnv(t)
	gpus := fakeNVIDIASMI(t, e, "gpus", twoGPUs)
	in := e.WithVar("PATH", gpus+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "probed"
	job := support.AddedJobID(t, in.MustRotari("add", "-p", project, "--", "sh", "-c", `"$0" probe --require-gpus 1 && "$0" probe --require-gpus 3`, e.Binary()))
	if run := in.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("run of a job whose second probe fails: %s", run)
	}

	text := e.MustRotari("show", "-p", project, "-j", job).Stdout
	if !strings.Contains(text, "Probe: FAIL gpus >= 3: 2 usable") || strings.Count(text, "2 GPUs usable (driver CUDA 12.4)") != 2 {
		t.Errorf("show -j lacks the probe verdict and both reports:\n%s", text)
	}

	var shown struct {
		RunID string `json:"run_id"`
		Jobs  []struct {
			Attempts []probeAttempt `json:"attempts"`
		} `json:"jobs"`
	}
	output := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Jobs) != 1 {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	checkProbeAttempt(t, "show --json", shown.Jobs[0].Attempts)

	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(shown.RunID))
	var run struct {
		Jobs []struct {
			Attempts []probeAttempt `json:"attempts"`
		} `json:"jobs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &run) != nil || len(run.Jobs) != 1 {
		t.Fatalf("/api/run: status %d: %s", response.Status, response.Body)
	}
	checkProbeAttempt(t, "/api/run", run.Jobs[0].Attempts)

	// The job report, which show --report prints and MCP's
	// rotari_get_job_info returns, lists them too.
	report := e.MustRotari("show", "-p", project, "--run-id", shown.RunID, "-j", job, "--report").Stdout
	session := startMCP(t, e)
	var info struct {
		Report string `json:"report"`
	}
	if message := session.call("rotari_get_job_info", map[string]any{"run_id": shown.RunID, "job_id": job}, &info); message != "" {
		t.Fatalf("rotari_get_job_info: %s", message)
	}
	for where, text := range map[string]string{"show --report": report, "rotari_get_job_info": info.Report} {
		if !strings.Contains(text, "- Probe: FAIL gpus >= 3: 2 usable") || strings.Count(text, "2 GPUs usable (driver CUDA 12.4)") != 2 {
			t.Errorf("%s lacks the probe verdict and both reports:\n%s", where, text)
		}
	}
}

func TestProbeOutsideAnAttemptSavesNothing(t *testing.T) {
	covers(t, "CLI-61")
	e := support.NewEnv(t)
	// Outside a job, nothing is saved and nothing is said about it.
	r := e.Rotari("probe")
	if r.Code != 0 || strings.Contains(r.Stderr, "not saved") {
		t.Errorf("probe outside a job = %s, want exit 0 without a warning", r)
	}
	// A job directory that is not an attempt's is refused with a warning,
	// and the probe's own exit code stands.
	notAnAttempt := filepath.Join(e.Root, "not-an-attempt")
	if err := os.MkdirAll(notAnAttempt, 0o755); err != nil {
		t.Fatal(err)
	}
	r = e.WithVar("ROTARI_JOB_DIR", notAnAttempt).Rotari("probe")
	if r.Code != 0 || !strings.Contains(r.Stderr, "WARNING: rotari probe: the report is not saved in the attempt:") {
		t.Errorf("probe with a job directory that is not an attempt's = %s, want exit 0 and a warning", r)
	}
	if entries, err := os.ReadDir(notAnAttempt); err != nil || len(entries) != 0 {
		t.Errorf("the directory holds %v (%v), want nothing", entries, err)
	}
}
