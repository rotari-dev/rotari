package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestLineageLatestFollowsJobsToTheirNewestRun keeps the first run's ID, as
// an outside record would, while a retry reruns one job and carries another,
// and a separate run executes the two still-failing jobs added again: one
// unchanged, which run matches to its earlier definition and so records an
// origin, and one with a new command, which only its name connects.
// lineage --latest on the first run reports each job's newest run and result.
func TestLineageLatestFollowsJobsToTheirNewestRun(t *testing.T) {
	covers(t, "CLI-50")
	e := support.NewEnv(t)
	project := "loop"
	flag := filepath.Join(e.Root, "flag")
	later := filepath.Join(e.Root, "later")
	e.MustRotari("add", "-p", project, "--job-name", "steady", "--", "true")
	e.MustRotari("add", "-p", project, "--job-name", "flaky", "--", "test", "-f", flag)
	e.MustRotari("add", "-p", project, "--job-name", "unchanged", "--", "test", "-f", later)
	e.MustRotari("add", "-p", project, "--job-name", "readded", "--", "false")
	e.RotariRun("run", "-p", project, "--quiet")
	first := e.LastRunID(project)
	if err := os.WriteFile(flag, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.RotariRun("retry", "-p", project, "--quiet")
	second := e.LastRunID(project)
	if err := os.WriteFile(later, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("add", "-p", project, "--job-name", "unchanged", "--", "test", "-f", later)
	e.MustRotari("add", "-p", project, "--job-name", "readded", "--", "sh", "-c", "exit 0")
	e.MustRotari("run", "-p", project, "--quiet")
	third := e.LastRunID(project)

	var latest struct {
		RunID       string   `json:"run_id"`
		LatestRunID string   `json:"latest_run_id"`
		LaterRuns   []string `json:"later_runs"`
		Lifecycle   string   `json:"latest_run_lifecycle"`
		Counts      struct {
			Jobs      int `json:"jobs"`
			Succeeded int `json:"succeeded"`
			Failed    int `json:"failed"`
		} `json:"counts"`
		Jobs []struct {
			Name        string `json:"name"`
			JobID       string `json:"job_id"`
			LatestRunID string `json:"latest_run_id"`
			LatestJobID string `json:"latest_job_id"`
			Status      string `json:"status"`
			Carried     bool   `json:"carried"`
			MatchedBy   string `json:"matched_by"`
		} `json:"jobs"`
	}
	output := e.MustRotari("lineage", "-p", project, "--latest", first, "--json").Stdout
	if err := json.Unmarshal([]byte(output), &latest); err != nil {
		t.Fatalf("lineage --latest --json: %v\n%s", err, output)
	}
	if latest.RunID != first || latest.LatestRunID != third || !slices.Equal(latest.LaterRuns, []string{second, third}) || latest.Lifecycle != "finished" {
		t.Fatalf("lineage --latest runs = %+v, want run %s followed by %s and %s (finished)", latest, first, second, third)
	}
	if latest.Counts.Jobs != 4 || latest.Counts.Succeeded != 4 || latest.Counts.Failed != 0 {
		t.Fatalf("lineage --latest counts = %+v, want the four jobs' newest results, all successes", latest.Counts)
	}
	type want struct {
		runID, status, matchedBy string
		carried, newID           bool
	}
	wants := map[string]want{
		"steady":    {runID: second, status: "success", matchedBy: "origin", carried: true},
		"flaky":     {runID: second, status: "success", matchedBy: "origin"},
		"unchanged": {runID: third, status: "success", matchedBy: "origin", newID: true},
		"readded":   {runID: third, status: "success", matchedBy: "name", newID: true},
	}
	for _, job := range latest.Jobs {
		w, ok := wants[job.Name]
		if !ok {
			t.Fatalf("lineage --latest reported unexpected job %+v", job)
		}
		delete(wants, job.Name)
		if job.LatestRunID != w.runID || job.Status != w.status || job.MatchedBy != w.matchedBy || job.Carried != w.carried || (job.LatestJobID != job.JobID) != w.newID {
			t.Errorf("lineage --latest job %+v, want %+v", job, w)
		}
	}
	if len(wants) > 0 {
		t.Fatalf("lineage --latest omitted jobs %v", wants)
	}

	text := e.MustRotari("lineage", "-p", project, "--latest", first).Stdout
	for _, line := range []string{"Latest run: " + third + " (finished)", "Later runs: " + second + ", " + third} {
		if !strings.Contains(text, line) {
			t.Errorf("lineage --latest text lacks %q:\n%s", line, text)
		}
	}
	for _, row := range []string{
		`(?m)^steady\s+success \(carried\)\s+` + second + `\s+\S+\s+origin$`,
		`(?m)^readded\s+success\s+` + third + `\s+\S+\s+name$`,
	} {
		if !regexp.MustCompile(row).MatchString(text) {
			t.Errorf("lineage --latest text lacks a row matching %q:\n%s", row, text)
		}
	}

	for _, args := range [][]string{{}, {first, second}} {
		result := e.Rotari(append([]string{"lineage", "-p", project, "--latest"}, args...)...)
		if result.Code == 0 || !strings.Contains(result.Stderr, "exactly one run ID") {
			t.Errorf("lineage --latest %v = %s, want an error asking for one run ID", args, result)
		}
	}
}
