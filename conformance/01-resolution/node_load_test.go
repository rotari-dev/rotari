package resolution

import (
	"encoding/json"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

type nodeLoadView struct {
	Load *struct {
		One float64 `json:"one"`
	} `json:"load"`
	CPUs      int    `json:"cpus"`
	Available uint64 `json:"memory_available_bytes"`
	Total     uint64 `json:"memory_total_bytes"`
}

func (view *nodeLoadView) complete() bool {
	return view != nil && view.Load != nil && view.CPUs > 0 && view.Available > 0 && view.Total >= view.Available
}

// Each attempt records how busy its node was as it started and finished.
// show JOB prints both for a failed attempt only, whose cause stays its own,
// show --json and the Web API give them for every attempt, and rotari probe
// reports the same of the node now.
func TestAttemptsRecordTheirNodesLoad(t *testing.T) {
	covers(t, "RES-42")
	if _, err := os.Stat("/proc/loadavg"); err != nil {
		t.Skip("the node's load is read from /proc")
	}
	e := support.NewEnv(t)
	const project = "load"
	bad := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "bad", "--", "sh", "-c", "exit 3"))
	e.MustRotari("add", "-p", project, "--job-name", "good", "--", "true")
	if run := e.RotariRun("run", "-p", project, "--quiet"); run.Code != 1 {
		t.Fatalf("run with a failing job: %s", run)
	}
	runID := e.LastRunID(project)
	type attempts struct {
		Jobs []struct {
			Attempts []struct {
				ID     string        `json:"id"`
				Start  *nodeLoadView `json:"node_at_start"`
				Finish *nodeLoadView `json:"node_at_finish"`
			} `json:"attempts"`
		} `json:"jobs"`
	}
	line := regexp.MustCompile(`(?m)^Node at (start|failure): load [0-9.]+ \([0-9]+ CPUs\), memory [0-9.]+ of [0-9.]+ GiB available$`)
	for source, body := range map[string]string{
		"show --json": e.MustRotari("show", "-p", project, "--json", runID).Stdout,
		"/api/run":    e.HTTPGet(e.StartWeb() + "/api/run?project_name=" + project + "&run_id=" + url.QueryEscape(runID)).Body,
	} {
		var shown attempts
		if err := json.Unmarshal([]byte(body), &shown); err != nil {
			t.Fatalf("%s: %v\n%s", source, err, body)
		}
		if len(shown.Jobs) != 2 {
			t.Fatalf("%s lists %d jobs, want 2:\n%s", source, len(shown.Jobs), body)
		}
		for index, job := range shown.Jobs {
			if len(job.Attempts) != 1 || !job.Attempts[0].Start.complete() || !job.Attempts[0].Finish.complete() {
				t.Errorf("%s: job %d attempts = %+v, want one with its node's load at both ends", source, index, job.Attempts)
				continue
			}
			want := 0
			if strings.Contains(job.Attempts[0].ID, "-"+bad+"-") {
				want = 2
			}
			if text := e.Rotari("show", "-j", job.Attempts[0].ID).Stdout; len(line.FindAllString(text, -1)) != want {
				t.Errorf("show -j of %s prints the node's load %d times, want %d:\n%s", job.Attempts[0].ID, len(line.FindAllString(text, -1)), want, text)
			}
		}
	}
	var probe struct {
		Node *nodeLoadView `json:"node"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("probe", "--json").Stdout), &probe); err != nil || !probe.Node.complete() {
		t.Errorf("probe --json node = %+v, %v", probe.Node, err)
	}
	if text := e.MustRotari("probe").Stdout; !regexp.MustCompile(`(?m)^node: load `).MatchString(text) {
		t.Errorf("probe does not print the node's load:\n%s", text)
	}
}
