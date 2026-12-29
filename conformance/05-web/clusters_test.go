package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

type clustersListing struct {
	Enabled  bool   `json:"enabled"`
	Revision string `json:"revision"`
	Clusters []struct {
		Name   string `json:"name"`
		Error  string `json:"error"`
		Report *struct {
			Runs []struct {
				RunID string `json:"run_id"`
			} `json:"runs"`
		} `json:"report"`
		Continued []struct {
			RunID string `json:"run_id"`
		} `json:"continued"`
	} `json:"clusters"`
}

func clustersOf(t *testing.T, response support.HTTPResult) clustersListing {
	t.Helper()
	var listing clustersListing
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &listing) != nil {
		t.Fatalf("/api/clusters = %d %s", response.Status, response.Body)
	}
	return listing
}

// sshCluster is another environment that local reaches with ssh, and the
// rotari command there. That command is a script that sets the environment:
// the ssh session is this user's own, whose runs the test must not touch.
func sshCluster(t *testing.T, local *support.Env) (cluster, reaching *support.Env, host, command string) {
	t.Helper()
	cluster = support.NewEnv(t)
	options := support.SSHLoopback(t, cluster.Root)
	host = options[0]
	bin := t.TempDir()
	script := "#!/bin/sh\nexec /usr/bin/ssh " + options[1] + " \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	quote := func(text string) string { return "'" + strings.ReplaceAll(text, "'", `'"'"'`) + "'" }
	remote := cluster.Command("version")
	script = "#!/bin/sh\nexec env -i"
	for _, entry := range remote.Env {
		script += " " + quote(entry)
	}
	script += " " + quote(remote.Path) + " \"$@\"\n"
	command = filepath.Join(cluster.Root, "remote rotari")
	if err := os.WriteFile(command, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return cluster, local.WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH")), host, command
}

// rotari web, with --allow-exec on by default, logs in to each cluster that
// is on and continues its interrupted runs there, without a rotari web on
// it. One that cannot be checked says so, and with --allow-exec=false the
// clusters are saved but none is checked.
func TestWebContinuesInterruptedRunsOfClusters(t *testing.T) {
	covers(t, "WEB-100")
	cluster, local, host, command := sshCluster(t, support.NewEnv(t))
	release := filepath.Join(t.TempDir(), "release")
	job := support.AddedJobID(t, cluster.MustRotari("add", "-p", "p", "--", "sh", "-c", "while [ ! -e '"+release+"' ]; do sleep 0.1; done"))
	cluster.MustRotari("run", "-p", "p", "--async", "--save-env")
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, cluster.Root, job) > 0, "the job did not start"
	})
	runID := cluster.LastRunID("p")
	support.KillSupervisors(t, cluster.Root)
	support.WaitForInterrupted(t, cluster, "p")

	specs := []map[string]any{
		{"name": "cluster", "host": host, "rotari": command},
		{"name": "wrong", "host": host, "rotari": "/nonexistent/rotari"},
		{"name": "off", "host": host, "rotari": command, "enabled": false},
	}
	off := local.StartWeb("--allow-exec=false")
	saved := clustersOf(t, local.HTTPPostJSON(off+"/api/clusters", map[string]any{"revision": "", "clusters": specs}))
	if saved.Enabled || len(saved.Clusters) != 3 {
		t.Fatalf("saved without --allow-exec: %+v", saved)
	}
	for name, body := range map[string]any{
		"an option as the host": map[string]any{"revision": saved.Revision, "clusters": []map[string]any{{"name": "a", "host": "-oProxyCommand=x"}}},
		"another revision":      map[string]any{"revision": "x", "clusters": specs},
		"no list":               map[string]any{"revision": saved.Revision},
	} {
		if response := local.HTTPPostJSON(off+"/api/clusters", body); response.Status < 400 || response.Status >= 500 {
			t.Errorf("a save of %s = %d %s", name, response.Status, response.Body)
		}
	}
	readOnly := local.StartWeb("--allow-control=false")
	if response := local.HTTPPostJSON(readOnly+"/api/clusters", map[string]any{"revision": saved.Revision, "clusters": specs}); response.Status != 403 {
		t.Errorf("a save without job control = %d %s", response.Status, response.Body)
	}
	if now := clustersOf(t, local.HTTPGet(off+"/api/clusters")); now.Clusters[0].Report != nil || now.Clusters[0].Error != "" {
		t.Errorf("checked without --allow-exec: %+v", now.Clusters[0])
	}

	base := local.StartWeb()
	var listing clustersListing
	support.WaitUntil(t, 40*time.Second, func() (bool, string) {
		listing = clustersOf(t, local.HTTPGet(base+"/api/clusters"))
		return listing.Clusters[0].Report != nil || listing.Clusters[0].Error != "", "the cluster was not checked"
	})
	if checked := listing.Clusters[0]; checked.Error != "" || len(checked.Continued) != 1 || checked.Continued[0].RunID != runID {
		t.Fatalf("cluster = %+v", checked)
	}
	if wrong := listing.Clusters[1]; !strings.Contains(wrong.Error, "could not check") || wrong.Report != nil {
		t.Errorf("a cluster without rotari = %+v", wrong)
	}
	if off := listing.Clusters[2]; off.Report != nil || off.Error != "" {
		t.Errorf("a cluster that is off was checked: %+v", off)
	}
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	cluster.MustRotari("wait", "-p", "p", runID, "--timeout", "60s")
}
