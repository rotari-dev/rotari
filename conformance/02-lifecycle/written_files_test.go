package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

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

// TestWrittenOverlapsListTheNewestAttemptsAndCountTheRest checks that a
// job overwriting a file many earlier jobs wrote lists only the newest of
// them in its result, which the run summary repeats, and counts the rest,
// so a run's summary stays small however many jobs share an output.
func TestWrittenOverlapsListTheNewestAttemptsAndCountTheRest(t *testing.T) {
	covers(t, "RUN-25")
	e := support.NewEnv(t)
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(filepath.Join(work, "results"), 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	const earlier = 13
	for index := range earlier {
		// Each job is distinct work, so each is reported.
		in.MustRotari("add", "-p", "many", "--job-name", "w"+strconv.Itoa(index), "--", "sh", "-c", `echo "$1" > results/shared.json`, "sh", strconv.Itoa(index))
	}
	in.MustRotari("run", "-p", "many", "--watch-dir", "results", "--quiet")
	in.MustRotari("add", "-p", "last", "--job-name", "last", "--", "sh", "-c", `echo last > results/shared.json`)
	run := in.RotariRun("run", "-p", "last", "--watch-dir", "results")
	output := run.Stdout + run.Stderr
	if run.Code != 0 || strings.Count(output, "overwrote 1 file written by job w") != 10 || !strings.Contains(output, "and 3 more jobs' attempts wrote files this attempt wrote") {
		t.Fatalf("run warning, want 10 overlaps and 3 more: %s", run)
	}
	var shown struct {
		Summary struct {
			Results []struct {
				AttemptID string           `json:"attempt_id"`
				Overlaps  []writtenOverlap `json:"written_overlaps"`
				Omitted   int              `json:"written_overlaps_omitted"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "last", "--json").Stdout), &shown); err != nil || len(shown.Summary.Results) != 1 {
		t.Fatalf("show --json: %v %+v", err, shown)
	}
	if result := shown.Summary.Results[0]; len(result.Overlaps) != 10 || result.Omitted != earlier-10 {
		t.Fatalf("result lists %d overlaps and omits %d, want 10 and %d", len(result.Overlaps), result.Omitted, earlier-10)
	}
	for _, args := range [][]string{{"show", "-p", "last"}, {"show", "-p", "last", "-j", shown.Summary.Results[0].AttemptID}, {"show", "-p", "last", "-j", shown.Summary.Results[0].AttemptID, "--artifacts"}} {
		if out := e.MustRotari(args...).Stdout; !strings.Contains(out, "and 3 more jobs' attempts wrote files this attempt wrote") {
			t.Errorf("%v does not count the omitted overlaps:\n%s", args, out)
		}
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
	// A run started inside a job of a watching run inherits that run's
	// variables; the inner run's own, empty, list replaces them.
	outer := filepath.Join(e.Root, "outer")
	if err := os.MkdirAll(outer, 0o700); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("add", "-p", "inner", "--", "sh", "-c", "echo x > "+filepath.Join(outer, "made.txt"))
	if run := e.WithVar("ROTARI_WATCHED_DIRS", outer).WithVar("ROTARI_OUTPUT_SEARCHES", outer).RotariRun("run", "-p", "inner", "--quiet"); run.Code != 0 {
		t.Fatalf("inner run: %s", run)
	}
	attempt, _, _ = lastResult(t, e, "inner")
	if artifacts := e.MustRotari("show", "-p", "inner", "-j", attempt, "--artifacts").Stdout; strings.Contains(artifacts, "Written by this attempt") {
		t.Fatalf("listing of a run without --watch-dir that inherited ROTARI_WATCHED_DIRS:\n%s", artifacts)
	}
	if empty := e.Rotari("run", "-p", "p1", "--watch-dir", ""); empty.Code == 0 || !strings.Contains(empty.Stderr, "must not be empty") {
		t.Fatalf("empty --watch-dir: %s", empty)
	}
}

type expectedWrittenRun struct {
	Summary struct {
		RunID    string `json:"run_id"`
		ExitCode int    `json:"exit_code"`
		Results  []struct {
			ID             string   `json:"id"`
			AttemptID      string   `json:"attempt_id"`
			ExitCode       int      `json:"exit_code"`
			MissingWritten []string `json:"missing_written"`
		} `json:"results"`
	} `json:"summary"`
}

func readExpectedWrittenRun(t *testing.T, e *support.Env, project string) expectedWrittenRun {
	t.Helper()
	var shown expectedWrittenRun
	out := e.MustRotari("show", "-p", project, "--json").Stdout
	if err := json.Unmarshal([]byte(out), &shown); err != nil || len(shown.Summary.Results) == 0 {
		t.Fatalf("show expected-written results: %v\n%s", err, out)
	}
	return shown
}

func TestRunExpectedWrittenWarnings(t *testing.T) {
	covers(t, "RUN-32")
	for _, test := range []struct {
		name, command, invocation, settings string
		addFlags, runFlags                  []string
		jobs, missing, exit                 int
		watchAlias                          bool
	}{
		{name: "stale output", command: "true", jobs: 1, missing: 1},
		{name: "written output via config", command: "echo new > results/data.csv", settings: "config", jobs: 1},
		{name: "watched directory alias", command: "echo new > results/data.csv", watchAlias: true, jobs: 1},
		{name: "environment defaults", command: "true", settings: "env", jobs: 1, missing: 1},
		{name: "retry command", command: `if [ ! -e retry.marker ]; then touch retry.marker; exit 1; fi`, invocation: "retry", jobs: 1, missing: 1},
		{name: "array tasks", command: `if [ "$ROTARI_ARRAY_TASK_ID" = 1 ]; then echo new > results/data.csv; fi`, addFlags: []string{"--array", "1-2"}, jobs: 2, missing: 1},
		{name: "matrix members", command: `if [ "$SEED" = 1 ]; then echo new > results/data.csv; fi`, addFlags: []string{"--matrix", "SEED=1,2"}, jobs: 2, missing: 1},
		{name: "successful retry only", command: `if [ ! -e retry.marker ]; then echo new > results/data.csv; touch retry.marker; exit 1; fi`, runFlags: []string{"--retry", "1"}, jobs: 1, missing: 1},
		{name: "failure stays failure", command: "exit 3", jobs: 1, exit: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			work := filepath.Join(e.Root, "work")
			if err := os.MkdirAll(filepath.Join(work, "results"), 0o700); err != nil {
				t.Fatal(err)
			}
			output := filepath.Join(work, "results", "data.csv")
			if err := os.WriteFile(output, []byte("stale\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			old := time.Now().Add(-time.Hour)
			if err := os.Chtimes(output, old, old); err != nil {
				t.Fatal(err)
			}
			watchedDir, absolutePattern := "results", output
			if test.watchAlias {
				link := filepath.Join(e.Root, "watch-link")
				if err := os.Symlink(work, link); err != nil {
					t.Fatal(err)
				}
				watchedDir = filepath.Join(link, "results")
				absolutePattern = filepath.Join(watchedDir, "data.csv")
			}
			in := e.In(work)
			add := append([]string{"add", "-p", "p"}, test.addFlags...)
			in.MustRotari(append(add, "--", "sh", "-c", test.command)...)
			if test.invocation == "retry" {
				if first := in.RotariRun("run", "-p", "p", "--quiet"); first.Code != 1 {
					t.Fatalf("retry fixture did not fail first: %s", first)
				}
			}
			command := test.invocation
			if command == "" {
				command = "run"
			}
			args := append([]string{command, "-p", "p", "--local-concurrency", "1"}, test.runFlags...)
			patterns := []string{"results/*.{csv,tsv}", absolutePattern}
			switch test.settings {
			case "config":
				path := filepath.Join(e.Root, "expect.json")
				data, err := json.Marshal(map[string]any{"run": map[string]any{"watch-dir": []string{"results"}, "expect-written": patterns}})
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, data, 0o600); err != nil {
					t.Fatal(err)
				}
				args = append(args, "--config", path)
			case "env":
				in.Setenv("ROTARI_WATCH_DIR", "results")
				in.Setenv("ROTARI_EXPECT_WRITTEN", patterns[0])
				patterns = patterns[:1]
			default:
				args = append(args, "--watch-dir", watchedDir, "--expect-written", patterns[0], "--expect-written", patterns[1])
			}
			result := in.RotariRun(args...)
			if result.Code != test.exit {
				t.Fatalf("warnings changed the outcome: %s", result)
			}
			shown := readExpectedWrittenRun(t, e, "p")
			if len(shown.Summary.Results) != test.jobs || shown.Summary.ExitCode != test.exit {
				t.Fatalf("unexpected run results: %+v", shown)
			}
			missing := 0
			for _, job := range shown.Summary.Results {
				if len(job.MissingWritten) == 0 {
					continue
				}
				missing++
				if job.ExitCode != 0 || !reflect.DeepEqual(job.MissingWritten, patterns) {
					t.Fatalf("warning did not preserve the successful result: %+v", job)
				}
				if artifacts := e.MustRotari("show", "-j", job.AttemptID, "--artifacts").Stdout; !strings.Contains(artifacts, "wrote nothing matching:") {
					t.Fatalf("attempt artifacts lost the warning: %s", artifacts)
				}
			}
			warned := strings.Contains(result.Stdout+result.Stderr, "wrote nothing matching:")
			if missing != test.missing || warned != (test.missing > 0) {
				t.Fatalf("missing=%d want=%d, progress=%s", missing, test.missing, result)
			}
		})
	}
}

func TestExpectedWrittenWarningsFollowCarriedResults(t *testing.T) {
	covers(t, "RUN-32")
	e := support.NewEnv(t)
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(filepath.Join(work, "results"), 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	in.MustRotari("add", "-p", "p", "--job-name", "skip", "--", "true")
	if err := os.WriteFile(filepath.Join(e.Base, "notifications.toml"), []byte("[browser]\njob_success = true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	in.MustRotari("run", "-p", "p", "--watch-dir", "results", "--expect-written", "results/skipped.csv")
	first := readExpectedWrittenRun(t, e, "p").Summary
	if notices := e.MustRotari("notifications", "--basedir", e.Base, "--json").Stdout; !strings.Contains(notices, "results/skipped.csv") {
		t.Fatalf("success notification lost the warning: %s", notices)
	}
	in.MustRotari("copy", "-p", "p")
	in.MustRotari("add", "-p", "p", "--job-name", "new", "--", "sh", "-c", "echo new > results/new.csv")
	accepted := in.MustRotari("run", "-p", "p", "--unfinished", "--watch-dir", "results", "--expect-written", "results/new.csv", "--async", "--json")
	var receipt struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(accepted.Stdout), &receipt); err != nil || receipt.RunID == "" {
		t.Fatalf("async receipt: %s, %v", accepted, err)
	}
	in.MustRotari("wait", "-r", receipt.RunID)
	current := readExpectedWrittenRun(t, e, "p").Summary
	if len(current.Results) != 2 || current.ExitCode != 0 {
		t.Fatalf("carried run: %+v", current)
	}
	for _, result := range current.Results {
		if result.ID == first.Results[0].ID {
			if !reflect.DeepEqual(result.MissingWritten, first.Results[0].MissingWritten) || result.AttemptID != first.Results[0].AttemptID {
				t.Fatalf("carried warning was re-evaluated: %+v", result)
			}
		} else if len(result.MissingWritten) != 0 {
			t.Fatalf("new output did not match: %+v", result)
		}
	}
	if retry := in.Rotari("retry", "-p", "p"); retry.Code == 0 {
		t.Fatalf("a successful warning became retryable: %s", retry)
	}
	old := e.MustRotari("show", "-j", first.Results[0].AttemptID, "--json")
	if !strings.Contains(old.Stdout, `"missing_written"`) || !strings.Contains(old.Stdout, "results/skipped.csv") {
		t.Fatalf("old attempt lost its warning: %s", old)
	}
	baseURL := e.StartWeb()
	for _, endpoint := range []string{
		"/api/run?project_name=p&run_id=" + current.RunID,
		"/api/artifacts?project_name=p&run_id=" + current.RunID + "&job_id=" + first.Results[0].ID,
	} {
		reply := e.HTTPGet(baseURL + endpoint)
		if reply.Status != 200 || !strings.Contains(reply.Body, `"missing_written"`) || !strings.Contains(reply.Body, "results/skipped.csv") {
			t.Fatalf("Web lost carried warning: %+v", reply)
		}
	}
}

func TestExpectedWrittenRejectsUncheckableRequests(t *testing.T) {
	covers(t, "RUN-32")
	for _, test := range []struct {
		name, executor, want string
		flags                []string
	}{
		{name: "no watched directory", flags: []string{"--expect-written", "out.csv"}, want: "--watch-dir"},
		{name: "invalid pattern", flags: []string{"--watch-dir", ".", "--expect-written", "["}, want: "--expect-written"},
		{name: "SSH", executor: "ssh", flags: []string{"--watch-dir", ".", "--expect-written", "out.csv"}, want: "SSH"},
	} {
		for _, dry := range []bool{false, true} {
			t.Run(test.name+map[bool]string{true: "/preview", false: "/run"}[dry], func(t *testing.T) {
				e := support.NewEnv(t)
				args := []string{"add", "-p", "p"}
				if test.executor != "" {
					args = append(args, "--executor", test.executor)
				}
				e.MustRotari(append(args, "--", "true")...)
				before := e.MustRotari("show", "-p", "p", "--queue", "--json").Stdout
				args = append([]string{"run", "-p", "p"}, test.flags...)
				if dry {
					args = append(args, "--dry-run")
				}
				reply := e.Rotari(args...)
				if reply.Code == 0 || !strings.Contains(reply.Stderr, test.want) {
					t.Fatalf("uncheckable request was accepted: %s", reply)
				}
				after := e.MustRotari("show", "-p", "p", "--queue", "--json").Stdout
				if before != after || strings.TrimSpace(e.MustRotari("runs", "--basedir", e.Base, "--json").Stdout) != "[]" {
					t.Fatalf("invalid request consumed the queue or started a run: %s", reply)
				}
			})
		}
	}
	t.Run("unselected SSH does not prevent local checks", func(t *testing.T) {
		e := support.NewEnv(t)
		work := filepath.Join(e.Root, "work")
		if err := os.Mkdir(work, 0o700); err != nil {
			t.Fatal(err)
		}
		in := e.In(work)
		in.MustRotari("add", "-p", "p", "--", "true")
		in.MustRotari("run", "-p", "p", "--quiet")
		in.MustRotari("add", "-p", "p", "--job-name", "local", "--executor", "local", "--", "sh", "-c", "echo ok > out.csv")
		in.MustRotari("add", "-p", "p", "--job-name", "remote", "--executor", "ssh", "--executor-option", "unused.invalid", "--", "true")
		in.MustRotari("run", "-p", "p", "--filter-command", "echo ok", "--watch-dir", ".", "--expect-written", "out.csv")
		for _, result := range readExpectedWrittenRun(t, e, "p").Summary.Results {
			if len(result.MissingWritten) != 0 {
				t.Fatalf("unselected SSH affected output checks: %+v", result)
			}
		}
	})
}
