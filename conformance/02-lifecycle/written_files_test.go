package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

type writtenOverlap struct {
	Kind      string   `json:"kind"`
	Project   string   `json:"project"`
	JobName   string   `json:"job_name"`
	AttemptID string   `json:"attempt_id"`
	Paths     []string `json:"paths"`
	PathCount int      `json:"path_count"`
}

// lastResult returns the result of project's last run's only job, as
// show --json gives it.
func lastResult(t *testing.T, e *support.Env, project string) (attemptID string, exitCode int, overlaps []writtenOverlap) {
	t.Helper()
	var shown struct {
		Summary struct {
			Results []struct {
				AttemptID string           `json:"attempt_id"`
				ExitCode  int              `json:"exit_code"`
				Overlaps  []writtenOverlap `json:"written_overlaps"`
			} `json:"results"`
		} `json:"summary"`
	}
	out := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(out), &shown); err != nil || len(shown.Summary.Results) == 0 {
		t.Fatalf("show -p %s --json: %v\n%s", project, err, out)
	}
	result := shown.Summary.Results[len(shown.Summary.Results)-1]
	return result.AttemptID, result.ExitCode, result.Overlaps
}

// TestRunWarnsWhenAJobOverwritesAnotherJobsFiles covers run --watch-dir:
// each attempt records the files it changed in the watched directories,
// even when the path is built inside the program, and a job that writes a
// file another job of the basedir wrote, in any project, is warned about in
// the run's output, its result, and show --artifacts, without changing its
// result. The same work run again is not reported, and jobs that ran at the
// same time are reported as such.
func TestRunWarnsWhenAJobOverwritesAnotherJobsFiles(t *testing.T) {
	covers(t, "RUN-25")
	e := support.NewEnv(t)
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(filepath.Join(work, "results"), 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	// The name is chosen inside the script, as in the E-115 report: the job
	// definition never names it.
	writer := `name=summary_e72; echo "$1" > "results/$name.json"`

	in.MustRotari("add", "-p", "first", "--job-name", "e72", "--", "sh", "-c", writer, "sh", "a")
	if run := in.RotariRun("run", "-p", "first", "--watch-dir", "results"); run.Code != 0 || strings.Contains(run.Stdout+run.Stderr, "overwrote") {
		t.Fatalf("first run: %s", run)
	}
	first, _, _ := lastResult(t, e, "first")

	in.MustRotari("add", "-p", "second", "--job-name", "e115", "--", "sh", "-c", writer, "sh", "b")
	run := in.RotariRun("run", "-p", "second", "--watch-dir", "results")
	output := run.Stdout + run.Stderr
	if run.Code != 0 || !strings.Contains(output, "overwrote 1 file written by job e72 (project first") || !strings.Contains(output, "results/summary_e72.json") {
		t.Fatalf("second run did not warn about e72's file: %s", run)
	}
	attempt, code, overlaps := lastResult(t, e, "second")
	if code != 0 || len(overlaps) != 1 || overlaps[0].Kind != "overwrote" || overlaps[0].AttemptID != first || overlaps[0].Project != "first" ||
		overlaps[0].PathCount != 1 || overlaps[0].Paths[0] != filepath.Join(work, "results", "summary_e72.json") {
		t.Fatalf("second result: exit %d, overlaps %+v", code, overlaps)
	}
	artifacts := e.MustRotari("show", "-p", "second", "-j", attempt, "--artifacts").Stdout
	if !strings.Contains(artifacts, "Written by this attempt: 1") || !strings.Contains(artifacts, "results/summary_e72.json") || !strings.Contains(artifacts, "overwrote 1 file written by job e72") {
		t.Fatalf("show --artifacts:\n%s", artifacts)
	}

	// The same work again, a rerun or copy, is expected to write the file.
	in.MustRotari("add", "-p", "second", "--job-name", "e115-again", "--", "sh", "-c", writer, "sh", "b")
	in.MustRotari("run", "-p", "second", "--watch-dir", "results", "--quiet")
	if _, _, overlaps := lastResult(t, e, "second"); len(overlaps) != 1 || overlaps[0].JobName != "e72" {
		t.Fatalf("the same work again reported %+v, want only e72", overlaps)
	}

	// Two jobs that write the file while both run cannot tell who wrote it.
	in.MustRotari("add", "-p", "both", "--job-name", "slow", "--", "sh", "-c", `echo slow > results/shared.json; sleep 3`)
	in.MustRotari("add", "-p", "both", "--job-name", "quick", "--", "sh", "-c", `sleep 1; echo quick > results/shared.json; sleep 3`)
	both := in.RotariRun("run", "-p", "both", "--watch-dir", "results")
	if both.Code != 0 || !strings.Contains(both.Stdout+both.Stderr, "while both ran") || strings.Contains(both.Stdout+both.Stderr, "overwrote") {
		t.Fatalf("concurrent jobs: %s", both)
	}
}

// TestRunWithoutWatchedDirectoriesRecordsNoWrittenFiles covers the default:
// without --watch-dir no attempt lists its files and the basedir keeps no
// index, and an empty --watch-dir is refused.
func TestRunWithoutWatchedDirectoriesRecordsNoWrittenFiles(t *testing.T) {
	covers(t, "RUN-25")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "p1", "--", "sh", "-c", "echo x > out.txt")
	e.MustRotari("run", "-p", "p1", "--quiet")
	attempt, _, _ := lastResult(t, e, "p1")
	if artifacts := e.MustRotari("show", "-p", "p1", "-j", attempt, "--artifacts").Stdout; strings.Contains(artifacts, "Written by this attempt") {
		t.Fatalf("listing without --watch-dir:\n%s", artifacts)
	}
	if _, err := os.Stat(filepath.Join(e.Base, "written")); !os.IsNotExist(err) {
		t.Fatalf("basedir has a written-files index without --watch-dir: %v", err)
	}
	if empty := e.Rotari("run", "-p", "p1", "--watch-dir", ""); empty.Code == 0 || !strings.Contains(empty.Stderr, "must not be empty") {
		t.Fatalf("empty --watch-dir: %s", empty)
	}
}
