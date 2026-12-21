package interfaces

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// A released run has no summary, so its lifecycle alone is "incomplete".
// runs says what it left: that it was released, how many jobs it left
// unfinished, and, once a retry took them, which run did (CLI-58).
func TestRunsSaysWhatAReleasedRunLeft(t *testing.T) {
	covers(t, "CLI-58")
	e := support.NewEnv(t)
	first := support.AddedJobID(t, e.MustRotari("add", "-p", "rel", "--job-name", "first", "--", "sleep", "1"))
	e.MustRotari("add", "-p", "rel", "--job-name", "second", "--depends-on", "first", "--", "true")
	client := e.Command("run", "-p", "rel", "--quiet")
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Wait() })
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, first) == 1, "the first job did not start"
	})
	runID := e.LastRunID("rel")
	var lock struct {
		PID int `json:"pid"`
	}
	data, err := os.ReadFile(filepath.Join(e.Base, "projects", "rel", "run-locks", runID))
	if err != nil || json.Unmarshal(data, &lock) != nil || lock.PID <= 0 {
		t.Fatalf("run lock: %s %v", data, err)
	}
	if err := syscall.Kill(lock.PID, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	support.WaitForInterrupted(t, e, "rel")
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		result := e.Rotari("unlock", "-p", "rel", "--run-id", runID)
		return result.Code == 0, result.Stderr
	})

	type releasedJSON struct {
		RunID     string `json:"run_id"`
		Lifecycle string `json:"lifecycle"`
		StartedAt string `json:"started_at"`
		Released  *struct {
			ReleasedAt string `json:"released_at"`
			Counts     struct {
				Jobs       int `json:"jobs"`
				Unfinished int `json:"unfinished"`
			} `json:"counts"`
			RetriedBy []string `json:"retried_by"`
		} `json:"released"`
	}
	released := func() (releasedJSON, string) {
		var rows []releasedJSON
		if err := json.Unmarshal([]byte(e.MustRotari("runs", "--basedir", e.Base, "--json").Stdout), &rows); err != nil {
			t.Fatal(err)
		}
		for _, row := range rows {
			if row.RunID == runID {
				return row, e.MustRotari("runs", "--basedir", e.Base).Stdout
			}
		}
		t.Fatalf("runs --json lacks %s: %+v", runID, rows)
		return releasedJSON{}, ""
	}
	row, table := released()
	if row.Lifecycle != "incomplete" || row.StartedAt == "" || row.Released == nil || row.Released.ReleasedAt == "" ||
		row.Released.Counts.Jobs != 2 || row.Released.Counts.Unfinished != 1 || len(row.Released.RetriedBy) != 0 {
		t.Fatalf("released run = %+v", row)
	}
	if !strings.Contains(table, "incomplete (released, 1 of 2 jobs unfinished)") {
		t.Errorf("runs table:\n%s", table)
	}
	if result := e.Rotari("runs", "--basedir", e.Base, "--incomplete"); !strings.Contains(result.Stdout, runID) {
		t.Errorf("runs --incomplete lost the released run:\n%s", result.Stdout)
	}

	e.MustRotari("retry", "-p", "rel", "--run-id", runID, "--quiet")
	retry := e.LastRunID("rel")
	row, table = released()
	if len(row.Released.RetriedBy) != 1 || row.Released.RetriedBy[0] != retry {
		t.Fatalf("retried_by = %v, want [%s]", row.Released.RetriedBy, retry)
	}
	if !strings.Contains(table, "incomplete (released, retried by "+retry+")") {
		t.Errorf("runs table after retry:\n%s", table)
	}
	// The Web run page says the same.
	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=rel&run_id=" + url.QueryEscape(runID))
	var detail struct {
		Lifecycle     string `json:"lifecycle"`
		ReleasedLabel string `json:"released_label"`
	}
	if err := json.Unmarshal([]byte(response.Body), &detail); err != nil || response.Status != 200 ||
		detail.Lifecycle != "incomplete" || detail.ReleasedLabel != "released, retried by "+retry {
		t.Errorf("Web run = %d %+v (%v)", response.Status, detail, err)
	}
}
