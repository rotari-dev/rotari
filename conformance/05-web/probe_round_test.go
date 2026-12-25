package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// POST /api/probe-hosts/round plans one host's probe for a dry run and
// otherwise submits it as a run of the probe-hosts project, without
// --allow-probe-hosts; it refuses a read-only server, a host the scheduler
// calls unusable, with its state, and an invalid request.
func TestWebProbesOneHost(t *testing.T) {
	covers(t, "WEB-97")
	e := support.NewEnv(t)
	cluster, submitted, _ := probeHostsWebCluster(t, e)
	// gpu02 is drained.
	sinfo := filepath.Join(filepath.Dir(submitted), "sinfo")
	if err := os.WriteFile(sinfo, []byte("#!/bin/sh\nargs=\"$*\"\nprintf 'gpu01|idle|big|up\\ngpu02|drain|big|up\\n' | grep \"^${args##*--nodes=}|\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := func(change map[string]any) map[string]any {
		request := map[string]any{"basedir": basedirIDOf(t, e.Base), "executor": "slurm", "host": "gpu01", "require_gpus": "1", "require_cuda": "12.1", "require_cuda_init": true, "require_free": []string{"/data=50G"}, "require_writable": []string{"/work"}, "require_readable": []string{"/shared/a"}}
		for key, value := range change {
			request[key] = value
		}
		return request
	}
	const path = "/api/probe-hosts/round"
	if refused := e.HTTPPostJSON(cluster.StartWeb("--allow-control=false")+path, body(nil)); refused.Status != 403 {
		t.Errorf("a read-only server answered %d %s, want 403", refused.Status, refused.Body)
	}
	base := cluster.StartWeb()
	for _, test := range []struct {
		change map[string]any
		want   string
	}{
		{map[string]any{"host": "gpu02"}, "drain"},
		{map[string]any{"host": ""}, "host is required"},
		{map[string]any{"host": "--wrap=x"}, "invalid host"},
		{map[string]any{"basedir": "nosuch"}, "unknown basedir"},
		{map[string]any{"partition": "big"}, "unknown field"},
		{map[string]any{"not_checked": []string{"error"}}, "not_checked"},
		{map[string]any{"host_unconfirmed": true}, "host_unconfirmed"},
		{map[string]any{"executor": ""}, "executor is required"},
		{map[string]any{"executor": "nosuch"}, "invalid executor"},
		{map[string]any{"executor": "local", "host": "another-host"}, "not another-host"},
	} {
		if refused := e.HTTPPostJSON(base+path, body(test.change)); refused.Status != 400 || !strings.Contains(refused.Body, test.want) {
			t.Errorf("%v answered %d %s, want 400 with %q", test.change, refused.Status, refused.Body, test.want)
		}
	}
	planned := e.HTTPPostJSON(base+path, body(map[string]any{"dry_run": true}))
	if planned.Status != 200 || !strings.Contains(planned.Body, "--partition=big") {
		t.Fatalf("dry run = %d %s", planned.Status, planned.Body)
	}
	if _, err := os.Stat(submitted); !os.IsNotExist(err) {
		t.Fatalf("a refused or planned probe was submitted: %v", err)
	}
	started := e.HTTPPostJSON(base+path, body(nil))
	var round struct {
		RunID   string   `json:"run_id"`
		Command []string `json:"command"`
	}
	if started.Status != 200 || json.Unmarshal([]byte(started.Body), &round) != nil || round.RunID == "" {
		t.Fatalf("probe = %d %s", started.Status, started.Body)
	}
	if command := strings.Join(round.Command, " "); !strings.HasSuffix(command, " probe --require-gpus 1 --allocated-gpus 1 --require-cuda 12.1 --require-cuda-init --require-free /data=50G --require-writable /work --require-readable /shared/a") {
		t.Errorf("command = %s", command)
	}
	e.MustRotari("wait", "-p", "probe-hosts", round.RunID)
	args, err := os.ReadFile(submitted)
	if err != nil || strings.Count(string(args), "\n") != 1 || !strings.Contains(string(args), "--nodelist=gpu01") || !strings.Contains(string(args), "--partition=big") {
		t.Errorf("sbatch = %q, %v; want one probe of gpu01 in partition big", args, err)
	}
}

// The round takes the other executors too: ssh pins its job to the host, and
// local probes the host the server runs on, which the request must name.
func TestWebProbesOneHostWithAnotherExecutor(t *testing.T) {
	covers(t, "WEB-97")
	e := support.NewEnv(t)
	base := e.StartWeb()
	own, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	type round struct {
		RunID    string `json:"run_id"`
		Executor string `json:"executor"`
		Jobs     []struct {
			Host    string   `json:"host"`
			Options []string `json:"executor_options"`
		} `json:"jobs"`
	}
	probe := func(executor, host string, dryRun bool) round {
		t.Helper()
		answer := e.HTTPPostJSON(base+"/api/probe-hosts/round", map[string]any{"basedir": basedirIDOf(t, e.Base), "executor": executor, "host": host, "require_writable": []string{e.Root}, "dry_run": dryRun})
		var got round
		if answer.Status != 200 || json.Unmarshal([]byte(answer.Body), &got) != nil || got.Executor != executor || len(got.Jobs) != 1 || got.Jobs[0].Host != host {
			t.Fatalf("%s probe of %s = %d %s", executor, host, answer.Status, answer.Body)
		}
		return got
	}
	if planned := probe("ssh", "ws01.invalid", true); len(planned.Jobs[0].Options) != 1 || planned.Jobs[0].Options[0] != "ws01.invalid" || planned.RunID != "" {
		t.Errorf("ssh plan = %+v, want one job on ws01.invalid", planned)
	}
	started := probe("local", own, false)
	e.MustRotari("wait", "-p", "probe-hosts", started.RunID)
}
