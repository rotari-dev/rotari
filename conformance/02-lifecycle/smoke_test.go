package lifecycle

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// runCount returns how many runs project has recorded.
func runCount(t *testing.T, e *support.Env, project string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(e.Base, "projects", project, "runs"))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestSmokeRunTriesJobsInItsOwnProject runs run --smoke on queued jobs that
// have their own environment and executor options: each trial job runs in
// project exp.smoke with the [smoke] settings, the --smoke-* flags over
// them, and ROTARI_SMOKE=1, and the summary judges each one. The real
// project's queue and history stay as they were, so the real run and a
// retry see only real results, and project inference and job lookups
// without --project-name still choose the real project.
func TestSmokeRunTriesJobsInItsOwnProject(t *testing.T) {
	covers(t, "RUN-27", "RUN-28", "RUN-29")
	slurm := t.TempDir()
	bin := fakeSlurm(t, slurm)
	e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	trace := filepath.Join(e.Root, "trace.txt")
	config := filepath.Join(e.Root, "smoke.toml")
	writeFile(t, config, "[smoke]\nenv = { STEPS = \"2\" }\nslurm_options = [\"--time=00:05:00\"]\n")

	train := support.AddedJobID(t, e.MustRotari("add", "-p", "exp", "--job-name", "train", "--env", "STEPS=1000", "--env", "LR=0.1", "--",
		"sh", "-c", fmt.Sprintf(`echo "$STEPS $LR ${ROTARI_SMOKE:-real}" >> %q`, trace)))
	gpu := support.AddedJobID(t, e.MustRotari("add", "-p", "exp", "--job-name", "gpu", "-e", "slurm", "--executor-option=--partition=gpu", "--", "true"))
	queueFile := filepath.Join(e.Base, "projects", "exp", "queue.json")
	queue, err := os.ReadFile(queueFile)
	if err != nil {
		t.Fatal(err)
	}

	if r := e.Rotari("run", "-p", "exp", "--smoke-env", "LR=0.5"); r.Code == 0 || !strings.Contains(r.Stderr, "--smoke-env needs --smoke") {
		t.Fatalf("--smoke-env without --smoke: %s", r)
	}
	// The fake Slurm fails its first submission: the trial's.
	trial := e.RotariRun("run", "-p", "exp", "--smoke", "--config", config, "--smoke-env", "LR=0.5")
	output := trial.Stdout + trial.Stderr
	for _, want := range []string{"=== Smoke run failed ===", "Smoke run of: exp", "PASS " + train + " (train) success, exit 0", "FAIL " + gpu + " (gpu) failed, exit 3", "    log: "} {
		if !strings.Contains(output, want) {
			t.Fatalf("smoke run output lacks %q (exit %d):\n%s", want, trial.Code, output)
		}
	}
	if trial.Code != 1 || strings.Contains(output, "Real run:") || strings.Contains(output, "rotari retry") {
		t.Fatalf("a failed smoke run without --then-run: %s", trial)
	}
	if submitted, err := os.ReadFile(filepath.Join(slurm, "sbatch-1")); err != nil || !strings.Contains(string(submitted), "--time=00:05:00") || strings.Contains(string(submitted), "--partition=gpu") {
		t.Fatalf("the trial's submission %q, %v: want the [smoke] option instead of the job's", submitted, err)
	}
	if after, err := os.ReadFile(queueFile); err != nil || string(after) != string(queue) || runCount(t, e, "exp") != 0 || runCount(t, e, "exp.smoke") != 1 {
		t.Fatalf("the smoke run changed the real project: queue changed %v (%v), runs exp=%d exp.smoke=%d", string(after) != string(queue), err, runCount(t, e, "exp"), runCount(t, e, "exp.smoke"))
	}

	e.MustRotari("run", "-p", "exp", "--quiet")
	if submitted, err := os.ReadFile(filepath.Join(slurm, "sbatch-2")); err != nil || !strings.Contains(string(submitted), "--partition=gpu") || strings.Contains(string(submitted), "--time=00:05:00") {
		t.Fatalf("the real submission %q, %v: want the job's own option", submitted, err)
	}
	if lines, err := os.ReadFile(trace); err != nil || string(lines) != "2 0.5 1\n1000 0.1 real\n" {
		t.Fatalf("trace = %q, %v: want the trial's settings, then the job's own", lines, err)
	}
	// The trial's failure is not the real project's: nothing is left to retry.
	if retry := e.Rotari("retry", "-p", "exp", "--dry-run"); retry.Code != 1 || !strings.Contains(retry.Stdout+retry.Stderr, "no job") {
		t.Fatalf("retry after a failed trial and a passing run: %s", retry)
	}
	// Without --project-name, the trial's copies do not make the job or
	// the project ambiguous.
	if shown := e.MustRotari("show", "-j", gpu).Stdout; !strings.Contains(shown, "Project: exp\n") {
		t.Fatalf("show -j %s:\n%s", gpu, shown)
	}
	if shown := e.MustRotari("show").Stdout; !strings.Contains(shown, "Project: exp\n") {
		t.Fatalf("show without a project:\n%s", shown)
	}

	// A trial job that outlasts the smoke timeout fails, with advice that
	// names it.
	e.MustRotari("add", "-p", "slow", "--job-name", "sleeper", "--timeout", "1h", "--", "sleep", "30")
	timedOut := e.RotariRun("run", "-p", "slow", "--smoke", "--smoke-timeout", "1s")
	if out := timedOut.Stdout + timedOut.Stderr; timedOut.Code != 1 || !strings.Contains(out, "(sleeper) failed") || !strings.Contains(out, "cause: timeout") || !strings.Contains(out, "Raise it with --smoke-timeout") {
		t.Fatalf("a trial past --smoke-timeout: %s", timedOut)
	}
}

// TestSmokeRunChecksWrittenFilesBeforeTheRealRun covers expect_written and
// --then-run: a trial job that wrote no file matching a pattern fails and
// the real run does not start; once every job passed, the real run starts
// in the real project, the CLI follows it, and --json prints the smoke run,
// then the real run. The Web API carries the verdicts, and the trial's
// written files are kept out of the real projects' overlap index.
func TestSmokeRunChecksWrittenFilesBeforeTheRealRun(t *testing.T) {
	covers(t, "RUN-27", "RUN-29", "RUN-30", "RUN-32")
	e := support.NewEnv(t)
	config := filepath.Join(e.Root, "smoke.toml")
	writeFile(t, config, "[smoke]\nexpect_written = [\"results/*.json\"]\n")
	// Each job works in its own directory, so neither lists the other's
	// files.
	writerDir, silentDir := filepath.Join(e.Root, "writer"), filepath.Join(e.Root, "silent")
	for _, dir := range []string{writerDir, silentDir} {
		if err := os.MkdirAll(filepath.Join(dir, "results"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	writer := support.AddedJobID(t, e.MustRotari("add", "-p", "exp", "--job-name", "writer", "--working-directory", writerDir, "--", "sh", "-c", "echo 1 > results/out.json"))
	silent := support.AddedJobID(t, e.MustRotari("add", "-p", "exp", "--job-name", "silent", "--working-directory", silentDir, "--", "true"))

	if r := e.Rotari("run", "-p", "exp", "--smoke", "--config", config); r.Code == 0 || !strings.Contains(r.Stderr, "--watch-dir") {
		t.Fatalf("expect_written without --watch-dir: %s", r)
	}
	failed := e.RotariRun("run", "-p", "exp", "--smoke", "--then-run", "--config", config, "--watch-dir", "results")
	output := failed.Stdout + failed.Stderr
	for _, want := range []string{"PASS " + writer + " (writer)", "FAIL " + silent + " (silent) success, exit 0", "wrote nothing matching: results/*.json", "Real run: not started, as not every job passed"} {
		if !strings.Contains(output, want) {
			t.Fatalf("smoke run output lacks %q (exit %d):\n%s", want, failed.Code, output)
		}
	}
	if failed.Code != 1 || runCount(t, e, "exp") != 0 {
		t.Fatalf("a failed --then-run started the real run: exit %d, %d real runs", failed.Code, runCount(t, e, "exp"))
	}

	// The trial wrote results/out.json; a real job that writes it is not
	// warned about the trial.
	e.MustRotari("add", "-p", "other", "--job-name", "rewriter", "--working-directory", writerDir, "--", "sh", "-c", "echo 2 > results/out.json")
	if other := e.RotariRun("run", "-p", "other", "--watch-dir", "results"); other.Code != 0 || strings.Contains(other.Stdout+other.Stderr, "overwrote") {
		t.Fatalf("a real job warned about a trial's file: %s", other)
	}

	// The next trial writes the same file: it is warned about the earlier
	// trial only, and the real run it starts about the real job only.
	only := support.AddedJobID(t, e.MustRotari("add", "-p", "solo", "--job-name", "writer", "--working-directory", writerDir, "--", "sh", "-c", "echo 3 > results/out.json"))
	passed := e.RotariRun("run", "-p", "solo", "--smoke", "--then-run", "--config", config, "--watch-dir", "results", "--expect-written", "results/warning-only.csv", "--json")
	lines := strings.Split(strings.TrimSpace(passed.Stdout), "\n")
	if passed.Code != 0 || len(lines) != 2 {
		t.Fatalf("a passing --then-run --json: want the smoke run, then the real run: %s", passed)
	}
	var smokeRun struct {
		RunID string `json:"run_id"`
		Smoke struct {
			SourceProject string `json:"source_project"`
			Passed        bool   `json:"passed"`
			ThenRunID     string `json:"then_run_id"`
			Jobs          []struct {
				ID     string `json:"id"`
				Passed bool   `json:"passed"`
			} `json:"jobs"`
		} `json:"smoke"`
	}
	var realRun struct {
		RunID       string `json:"run_id"`
		Status      string `json:"status"`
		CLIExitCode int    `json:"cli_exit_code"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &smokeRun); err != nil || !smokeRun.Smoke.Passed || smokeRun.Smoke.SourceProject != "solo" || len(smokeRun.Smoke.Jobs) != 1 || smokeRun.Smoke.Jobs[0].ID != only {
		t.Fatalf("smoke run JSON %s: %v", lines[0], err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &realRun); err != nil || realRun.RunID != smokeRun.Smoke.ThenRunID || realRun.Status != "finished" || realRun.CLIExitCode != 0 {
		t.Fatalf("real run JSON %s after then_run_id %q: %v", lines[1], smokeRun.Smoke.ThenRunID, err)
	}
	if last := e.LastRunID("solo"); last != realRun.RunID || runCount(t, e, "solo") != 1 {
		t.Fatalf("the real project's runs: last %s, %d runs; want only %s", last, runCount(t, e, "solo"), realRun.RunID)
	}
	for _, project := range []string{"solo.smoke", "solo"} {
		result := readExpectedWrittenRun(t, e, project).Summary.Results[0]
		if result.ExitCode != 0 || len(result.MissingWritten) != 1 || result.MissingWritten[0] != "results/warning-only.csv" {
			t.Fatalf("warning option was lost in %s: %+v", project, result)
		}
	}
	// Trials are compared with trials, and real runs with real runs.
	if _, _, overlaps := lastResult(t, e, "solo.smoke"); len(overlaps) != 1 || overlaps[0].Project != "exp.smoke" {
		t.Fatalf("the trial's overlaps: want only the earlier trial's file: %+v", overlaps)
	}
	if _, _, overlaps := lastResult(t, e, "solo"); len(overlaps) != 1 || overlaps[0].Project != "other" {
		t.Fatalf("the real run's overlaps: want only the real job's file: %+v", overlaps)
	}

	response := e.HTTPGet(e.StartWeb() + "/api/run?project_name=solo.smoke&run_id=" + url.QueryEscape(smokeRun.RunID))
	var page struct {
		Smoke struct {
			SourceProject string `json:"source_project"`
			Passed        bool   `json:"passed"`
			ThenRunID     string `json:"then_run_id"`
		} `json:"smoke"`
	}
	if err := json.Unmarshal([]byte(response.Body), &page); response.Status != 200 || err != nil || page.Smoke.SourceProject != "solo" || !page.Smoke.Passed || page.Smoke.ThenRunID != realRun.RunID {
		t.Fatalf("Web run API: %d %v\n%s", response.Status, err, response.Body)
	}
}

// TestPreviewAfterATrialIsANewRequest tries a project whose job fails on a
// file that is then fixed. The queue is unchanged, but the next preview names
// another revision, so a trial started with it runs instead of returning the
// failed one; a repeated start with the first revision still does return it,
// and --then-run starts the real run at the revision that was tried.
func TestPreviewAfterATrialIsANewRequest(t *testing.T) {
	covers(t, "RUN-27", "RUN-49")
	e := support.NewEnv(t)
	script := filepath.Join(e.Root, "job.sh")
	writeFile(t, script, "exit 3\n")
	e.MustRotari("add", "-p", "exp", "--", "sh", script)
	preview := func() string {
		t.Helper()
		return revisionLine(t, e.MustRotari("run", "-p", "exp", "--smoke", "--then-run", "--dry-run"))
	}
	start := func(revision string) string {
		t.Helper()
		e.MustRotari("run", "-p", "exp", "--smoke", "--async", "--quiet", "--if-revision", revision)
		runID := e.LastRunID("exp.smoke")
		support.WaitUntil(t, 60*time.Second, func() (bool, string) {
			_, err := os.Stat(filepath.Join(e.Base, "projects", "exp.smoke", "runs", runID, "summary.json"))
			return err == nil, fmt.Sprintf("trial %s has no summary: %v", runID, err)
		})
		return runID
	}
	first := preview()
	failed := start(first)
	writeFile(t, script, "exit 0\n")
	if again := start(first); again != failed || runCount(t, e, "exp.smoke") != 1 {
		t.Fatalf("repeating the trial's start ran %s after %s, %d trials", again, failed, runCount(t, e, "exp.smoke"))
	}
	second := preview()
	if second == first {
		t.Fatalf("the preview after a trial repeats its revision %s", first)
	}
	if fixed := start(second); fixed == failed || runCount(t, e, "exp.smoke") != 2 {
		t.Fatalf("a trial from a fresh preview ran %s after %s, %d trials", fixed, failed, runCount(t, e, "exp.smoke"))
	}
	if passed := e.RotariRun("run", "-p", "exp", "--smoke", "--then-run", "--if-revision", preview()); passed.Code != 0 || runCount(t, e, "exp") != 1 {
		t.Fatalf("a passing --then-run after earlier trials: %d real runs, %s", runCount(t, e, "exp"), passed)
	}
}
