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
