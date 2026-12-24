package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// probeGPUs puts an nvidia-smi listing two GPUs first on the PATH the
// coordinator, and so each job's wrapper, runs with.
func probeGPUs(t *testing.T, e *support.Env) *support.Env {
	t.Helper()
	dir := filepath.Join(e.Root, "gpus")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	script := `#!/bin/sh
if [ "$1" = -q ]; then
  printf '%s\n' 'CUDA Version : 12.4'
  exit 0
fi
printf '%s\n' '0, GPU-aaaa, Test GPU, 16384, 550.1, 00000000:0C:00.0' '1, GPU-bbbb, Test GPU, 16384, 550.1, 00000000:0C:00.0'
`
	if err := os.WriteFile(filepath.Join(dir, "nvidia-smi"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return e.WithVar("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH")).WithVar("CUDA_VISIBLE_DEVICES", "0,1")
}

type probeShown struct {
	RunID string `json:"run_id"`
	Jobs  []struct {
		Job struct {
			ID          string   `json:"id"`
			Name        string   `json:"name"`
			RequireGPUs *int     `json:"require_gpus"`
			RequireFree []string `json:"require_free"`
		} `json:"job"`
		Attempts []struct {
			Hosts        []string `json:"hosts"`
			Message      string   `json:"message"`
			FailureKinds []string `json:"failure_kinds"`
			ProbeVerdict string   `json:"probe_verdict"`
		} `json:"attempts"`
	} `json:"jobs"`
	Queue struct {
		Commands []struct {
			ID          string   `json:"id"`
			RequireGPUs *int     `json:"require_gpus"`
			RequireFree []string `json:"require_free"`
		} `json:"commands"`
	} `json:"commands"`
}

func showProbe(t *testing.T, e *support.Env, args ...string) probeShown {
	t.Helper()
	var shown probeShown
	output := e.MustRotari(append([]string{"show", "--json"}, args...)...).Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	return shown
}

// TestJobRequirementsAreCheckedByProbeBeforeTheCommand: the wrapper of a job
// with --require-gpus or --require-free runs rotari probe on the node after
// recording its host and before the command. A met job runs and keeps the
// probe's report; an unmet one fails with exit 1, its command never run, the
// error `requirement not met on HOST: ...`, kind and cause
// unmet_requirement, the probe's and the wrapper's lines in its log, and a
// lineage group naming its host. A smoke trial checks the same. A shortfall
// of the GPUs allocated to the job, which the wrapper detects and passes to
// the probe, is noted as the same on every node, and lineage then suggests
// requesting more GPUs rather than excluding the host; a shortfall within
// the allocation is the node's, and lineage suggests excluding it.
func TestJobRequirementsAreCheckedByProbeBeforeTheCommand(t *testing.T) {
	covers(t, "RUN-54", "RES-41")
	e := support.NewEnv(t)
	in := probeGPUs(t, e)
	const project = "guarded"
	host := mustHostname(t)
	scratch := filepath.Join(e.Root, "scratch")
	if err := os.MkdirAll(scratch, 0o755); err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(e.Root, "ran")
	in.MustRotari("add", "-p", project, "--job-name", "fits", "--require-gpus", "2", "--require-free", scratch+"=1K", "--", "touch", ran+"-fits")
	big := support.AddedJobID(t, in.MustRotari("add", "-p", project, "--job-name", "big", "--require-gpus", "3", "--", "touch", ran+"-big"))

	// A smoke trial checks the requirements unchanged.
	smoke := in.RotariRun("run", "-p", project, "--smoke")
	if output := smoke.Stdout + smoke.Stderr; smoke.Code == 0 || !strings.Contains(output, "FAIL "+big+" (big)") || !strings.Contains(output, "PASS ") {
		t.Fatalf("smoke run of an unmet job (exit %d):\n%s", smoke.Code, output)
	}
	for _, name := range []string{"-fits", "-big"} {
		_ = os.Remove(ran + name)
	}

	if run := in.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("run with an unmet requirement: %s", run)
	}
	if _, err := os.Stat(ran + "-fits"); err != nil {
		t.Errorf("the job whose requirements were met did not run: %v", err)
	}
	assertNotCreated(t, ran+"-big", "unmet --require-gpus")
	if entries, err := os.ReadDir(scratch); err != nil || len(entries) != 0 {
		t.Errorf("scratch holds %v (%v) after the write check, want nothing", entries, err)
	}

	const unmet = "gpus >= 3: 2 usable (the job's allocation has 2 GPUs, the same on every node)"
	wantError := "requirement not met on " + host + ": " + unmet
	shown := showProbe(t, e, "-p", project)
	for _, job := range shown.Jobs {
		if len(job.Attempts) != 1 {
			t.Fatalf("%s has %d attempts, want 1", job.Job.Name, len(job.Attempts))
		}
		attempt := job.Attempts[0]
		switch job.Job.Name {
		case "fits":
			if attempt.ProbeVerdict != "ok" || attempt.Message != "" {
				t.Errorf("met job attempt = %+v, want a saved report with verdict ok", attempt)
			}
		case "big":
			if job.Job.RequireGPUs == nil || *job.Job.RequireGPUs != 3 || !slices.Equal(attempt.Hosts, []string{host}) || attempt.Message != wantError ||
				!slices.Equal(attempt.FailureKinds, []string{"unmet_requirement"}) || attempt.ProbeVerdict != "FAIL "+unmet {
				t.Errorf("unmet job = %+v %+v, want require_gpus 3, host %s, error %q, kind unmet_requirement, and the probe's verdict", job.Job, attempt, host, wantError)
			}
		}
	}

	text := e.MustRotari("show", "-p", project, "-j", big).Stdout
	for _, want := range []string{
		"Require GPUs: 3",
		"failed (exit 1, unmet_requirement)",
		"rotari probe: requirement not met: " + unmet,
		"rotari: requirement not met on " + host + ": " + unmet,
		"Probe: FAIL " + unmet,
		"Probe requirement not met on any node",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("show -j lacks %q:\n%s", want, text)
		}
	}

	exclude := "--executor-option=--exclude=" + host
	allocation := "request more GPUs in its executor options"
	if failures := probeLineage(t, e, project, shown.RunID); len(failures) != 1 || failures[0].Kind != "unmet_requirement" || len(failures[0].Hosts) != 1 ||
		failures[0].Hosts[0].Host != host || !strings.Contains(failures[0].Suggestion, allocation) || strings.Contains(failures[0].Suggestion, "--exclude") {
		t.Errorf("lineage failures = %+v, want one unmet_requirement group on %s suggesting more GPUs and no --exclude", failures, host)
	}
	for _, selector := range []string{"--filter-failure-kind", "--filter-failure-cause"} {
		listed := e.MustRotari("retry", "-p", project, selector, "unmet_requirement", "--dry-run").Stdout
		if !strings.Contains(listed, "big") || strings.Contains(listed, "fits") {
			t.Errorf("retry %s unmet_requirement --dry-run:\n%s", selector, listed)
		}
	}

	// Three GPUs allocated and two usable: the node, not the request, falls
	// short, so the error has no note and lineage names the host to exclude.
	const lostProject = "lost"
	lost := support.AddedJobID(t, in.WithVar("CUDA_VISIBLE_DEVICES", "0,1,2").MustRotari("add", "-p", lostProject, "--job-name", "lost", "--require-gpus", "3", "--", "touch", ran+"-lost"))
	if run := in.WithVar("CUDA_VISIBLE_DEVICES", "0,1,2").RotariRun("run", "-p", lostProject, "--quiet"); run.Code != 1 {
		t.Fatalf("run short of usable GPUs: %s", run)
	}
	assertNotCreated(t, ran+"-lost", "GPUs short within the allocation")
	lostShown := showProbe(t, e, "-p", lostProject)
	if len(lostShown.Jobs) != 1 || len(lostShown.Jobs[0].Attempts) != 1 || lostShown.Jobs[0].Attempts[0].Message != "requirement not met on "+host+": gpus >= 3: 2 usable" {
		t.Errorf("job %s = %+v, want the error without a note", lost, lostShown.Jobs)
	}
	if failures := probeLineage(t, e, lostProject, lostShown.RunID); len(failures) != 1 || !strings.Contains(failures[0].Suggestion, exclude) || strings.Contains(failures[0].Suggestion, allocation) {
		t.Errorf("lineage failures = %+v, want the host excluded with %s", failures, exclude)
	}
}

type probeFailureGroup struct {
	Kind       string `json:"kind"`
	Suggestion string `json:"suggestion"`
	Hosts      []struct {
		Host string `json:"host"`
	} `json:"hosts"`
}

// probeLineage returns the failure groups lineage --json gives for a run.
func probeLineage(t *testing.T, e *support.Env, project, runID string) []probeFailureGroup {
	t.Helper()
	var lineage struct {
		Failures []probeFailureGroup `json:"failures"`
	}
	output := e.MustRotari("lineage", "-p", project, "--json", runID).Stdout
	if err := json.Unmarshal([]byte(output), &lineage); err != nil {
		t.Fatalf("lineage --json: %v\n%s", err, output)
	}
	return lineage.Failures
}

// TestJobRequirementsAreEditedKeptAndTakenFromProfiles: change replaces or
// clears the requirements, a manifest keeps them, invalid values are
// refused unchanged, and a profile's requirements apply, the command line's
// count replacing its count and each --require-free entry its entry for the
// same directory.
func TestJobRequirementsAreEditedKeptAndTakenFromProfiles(t *testing.T) {
	covers(t, "RUN-54")
	e := support.NewEnv(t)
	const project = "edit"
	queued := func(id string) (*int, []string) {
		t.Helper()
		for _, command := range showProbe(t, e, "-p", project).Queue.Commands {
			if command.ID == id {
				return command.RequireGPUs, command.RequireFree
			}
		}
		t.Fatalf("job %s is not queued", id)
		return nil, nil
	}
	assertQueued := func(id string, wantGPUs int, wantFree ...string) {
		t.Helper()
		gpus, free := queued(id)
		if (wantGPUs < 0) != (gpus == nil) || gpus != nil && *gpus != wantGPUs || !slices.Equal(free, wantFree) {
			t.Errorf("job %s requires gpus %v free %q, want %d %q", id, gpus, free, wantGPUs, wantFree)
		}
	}
	id := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--require-gpus", "1", "--require-free", "/scratch=50G", "--require-free", "~/tmp=1M", "--", "true"))
	assertQueued(id, 1, "/scratch=50G", "~/tmp=1M")
	for _, refused := range [][]string{
		{"add", "-p", project, "--require-gpus", "-1", "--", "true"},
		{"add", "-p", project, "--require-free", "/scratch", "--", "true"},
		{"add", "-p", project, "--require-free", "/a=1G", "--require-free", "/a=2G", "--", "true"},
		{"change", "-p", project, "-j", id, "--require-free", "/x=lots"},
		{"change", "-p", project, "-j", id, "--require-gpus", "2", "--clear-require-gpus"},
		{"change", "-p", project, "-j", id, "--require-free", "/x=1G", "--clear-require-free"},
	} {
		if r := e.Rotari(refused...); r.Code == 0 {
			t.Errorf("%q succeeded: %s", refused, r)
		}
	}
	assertQueued(id, 1, "/scratch=50G", "~/tmp=1M")
	e.MustRotari("change", "-p", project, "-j", id, "--require-gpus", "0", "--require-free", "/fast=1T")
	assertQueued(id, 0, "/fast=1T")
	if text := e.MustRotari("show", "-p", project, "-j", id).Stdout; !strings.Contains(text, "Require GPUs: 0") || !strings.Contains(text, "Require free: /fast=1T") {
		t.Errorf("show -j of a queued job lacks its requirements:\n%s", text)
	}

	manifest := filepath.Join(e.Root, "jobs.yaml")
	e.MustRotari("export", project, manifest)
	if data, err := os.ReadFile(manifest); err != nil || !strings.Contains(string(data), "require_gpus: 0") || !strings.Contains(string(data), "require_free") {
		t.Fatalf("manifest lacks the requirements (%v):\n%s", err, data)
	}
	e.MustRotari("import", "--overwrite", manifest, project)
	commands := showProbe(t, e, "-p", project).Queue.Commands
	if len(commands) != 1 {
		t.Fatalf("imported queue = %+v, want one job", commands)
	}
	id = commands[0].ID
	assertQueued(id, 0, "/fast=1T")
	e.MustRotari("change", "-p", project, "-j", id, "--clear-require-gpus", "--clear-require-free")
	assertQueued(id, -1)

	config := filepath.Join(e.Root, "config", "rotari", "config.toml")
	if err := os.MkdirAll(filepath.Dir(config), 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, config, "[profiles.gpu]\nexecutor = \"local\"\nrequire-gpus = 1\nrequire-free = [\"/scratch=50G\", \"/tmp=1G\"]\n")
	id = support.AddedJobID(t, e.MustRotari("add", "-p", project, "--profile", "gpu", "--require-free", "/tmp=2G", "--", "true"))
	assertQueued(id, 1, "/scratch=50G", "/tmp=2G")
	id = support.AddedJobID(t, e.MustRotari("add", "-p", project, "--profile", "gpu", "--require-gpus", "0", "--", "true"))
	assertQueued(id, 0, "/scratch=50G", "/tmp=1G")
	writeFile(t, config, "[profiles.gpu]\nexecutor = \"local\"\nrequire-gpus = 1.5\n")
	if r := e.Rotari("add", "-p", project, "--profile", "gpu", "--", "true"); r.Code == 0 || !strings.Contains(r.Stderr, "require-gpus") {
		t.Errorf("add with a profile whose require-gpus is not a count = %s, want it refused", r)
	}
}
