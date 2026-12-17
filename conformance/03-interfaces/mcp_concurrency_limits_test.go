package interfaces

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestMCPAgentRunsHonorConcurrencyLimits starts a run with the agent
// profile's rotari_start_run from a workspace whose config sets a run tag
// limit, in a basedir whose config sets a total limit, and checks that the
// run holds the jobs each limit has no room for, as rotari run would.
func TestMCPAgentRunsHonorConcurrencyLimits(t *testing.T) {
	covers(t, "RUN-38")
	e := support.NewEnv(t)
	workspace := filepath.Join(e.Root, "workspace")
	if err := os.MkdirAll(e.Base, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(workspace, 0o755); err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		filepath.Join(e.Base, "config.toml"):     "[concurrency.basedir]\ntotal = 2\n",
		filepath.Join(workspace, ".rotari.toml"): "[concurrency.run]\ntag.idea = 1\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	gate := filepath.Join(e.Root, "release")
	t.Cleanup(func() { _ = os.WriteFile(gate, nil, 0o600) })
	gated := []string{"sh", "-c", `until test -f "$1"; do sleep 0.05; done`, "gate", gate}
	jobs := []struct {
		name, tag, held string
		gated           bool
	}{
		{name: "a", tag: "idea=foo", gated: true},
		{name: "b", tag: "idea=foo", held: "run tag limit idea=foo (1/1)"},
		{name: "c", gated: true},
		{name: "d", held: "basedir total limit (2/2)"},
	}
	ids := map[string]string{}
	for _, job := range jobs {
		args := []string{"add", "-p", "agent", "--job-name", job.name}
		if job.tag != "" {
			args = append(args, "--tag", job.tag)
		}
		args = append(args, "--")
		if job.gated {
			args = append(args, gated...)
		} else {
			args = append(args, "touch", filepath.Join(e.Root, job.name+".ran"))
		}
		ids[job.name] = support.AddedJobID(t, e.MustRotari(args...))
	}

	session := startMCP(t, e)
	target := map[string]any{"basedir_ref": baseDirRef(t, session, "agent"), "project": "agent", "cwd": workspace}
	var preview struct {
		Revision string `json:"revision"`
	}
	if message := session.call("rotari_preview_run", target, &preview); message != "" {
		t.Fatal(message)
	}
	target["if_revision"] = preview.Revision
	var started struct {
		RunID string `json:"run_id"`
	}
	if message := session.call("rotari_start_run", target, &started); message != "" || started.RunID == "" {
		t.Fatalf("start: %q %+v", message, started)
	}

	support.WaitUntil(t, 20*time.Second, func() (bool, string) {
		var shown struct {
			Jobs []struct {
				ID     string `json:"job_id"`
				Status string `json:"status"`
				Wait   string `json:"wait_reason"`
			} `json:"jobs"`
		}
		out := e.MustRotari("show", "-p", "agent", "-r", started.RunID, "--json").Stdout
		if err := json.Unmarshal([]byte(out), &shown); err != nil {
			t.Fatalf("show --json: %v: %s", err, out)
		}
		byID := map[string]string{}
		for _, job := range shown.Jobs {
			byID[job.ID] = job.Status + " / " + job.Wait
		}
		for _, job := range jobs {
			want := "running"
			if job.held != "" {
				want = "pending / " + job.held
			}
			if !strings.HasPrefix(byID[ids[job.name]], want) {
				return false, fmt.Sprintf("%s is %q, want %q", job.name, byID[ids[job.name]], want)
			}
		}
		return true, ""
	})
	if status := e.MustRotari("status", "-p", "agent").Stdout; !strings.Contains(status, "tag idea=1 (workspace config --tag-concurrency)") {
		t.Errorf("status does not show the run's tag limit from the workspace config:\n%s", status)
	}

	if err := os.WriteFile(gate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if summary := waitWithMCP(t, session, started.RunID, false); summary.State != "finished" || summary.Summary.Counts.Failed != 0 {
		t.Fatalf("the run: %+v", summary)
	}
	for _, job := range jobs {
		if _, err := os.Stat(filepath.Join(e.Root, job.name+".ran")); !job.gated && err != nil {
			t.Errorf("%s did not run once the limits had room: %v", job.name, err)
		}
	}
}
