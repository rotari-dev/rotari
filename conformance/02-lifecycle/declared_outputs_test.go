package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestRequiredWrittenFailureBlocksDependentsAndIsRetryable(t *testing.T) {
	covers(t, "RUN-33")
	e := support.NewEnv(t)
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(filepath.Join(work, "results"), 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	in.MustRotari("add", "-p", "p", "--job-name", "generate", "--require-written", "results/summary.json", "--retry", "1", "--", "true")
	in.MustRotari("add", "-p", "p", "--job-name", "aggregate", "--depends-on", "generate", "--", "sh", "-c", "echo ran > results/aggregate.txt")
	in.MustRotari("add", "-p", "p", "--job-name", "cleanup", "--depends-on-finished", "generate", "--", "sh", "-c", "echo ran > results/cleanup.txt")

	run := in.RotariRun("run", "-p", "p", "--local-concurrency", "1")
	if run.Code != 1 {
		t.Fatalf("required output miss did not fail the run: %s", run)
	}
	if !strings.Contains(run.Stdout+run.Stderr, "required output missing: results/summary.json") {
		t.Fatalf("run output omitted the required-output failure: %s", run)
	}
	if _, err := os.Stat(filepath.Join(work, "results", "aggregate.txt")); !os.IsNotExist(err) {
		t.Fatalf("dependent ran despite missing required output (stat err: %v)", err)
	}
	if _, err := os.Stat(filepath.Join(work, "results", "cleanup.txt")); err != nil {
		t.Fatalf("depends-on-finished job did not run after the required-output failure: %v", err)
	}
	var shown struct {
		Summary struct {
			ExitCode int `json:"exit_code"`
			Results  []struct {
				ID                     string   `json:"id"`
				Name                   string   `json:"name"`
				ExitCode               int      `json:"exit_code"`
				Error                  string   `json:"error"`
				RequiredWrittenMissing []string `json:"required_written_missing"`
			} `json:"results"`
		} `json:"summary"`
	}
	output := e.MustRotari("show", "-p", "p", "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Summary.Results) != 3 || shown.Summary.ExitCode == 0 {
		t.Fatalf("show required-output run: %v\n%s", err, output)
	}

	var failedID string
	foundBlocked := false
	for _, result := range shown.Summary.Results {
		switch {
		case len(result.RequiredWrittenMissing) > 0:
			failedID = result.ID
			if result.ExitCode == 0 || !strings.Contains(result.Error, "required output") {
				t.Fatalf("required miss did not resolve as a failure: %+v", result)
			}
		case strings.Contains(result.Error, "blocked by failed dependency"):
			foundBlocked = true
		}
	}
	if failedID == "" || !foundBlocked {
		t.Fatalf("missing required failure or blocked dependent: %+v", shown.Summary.Results)
	}
	artifacts := e.MustRotari("show", "-j", failedID, "--artifacts").Stdout
	if !strings.Contains(artifacts, "required output missing: results/summary.json") {
		t.Fatalf("artifact listing omitted the required-output failure: %s", artifacts)
	}
	preview := in.Rotari("retry", "-p", "p", "--dry-run")
	if preview.Code != 0 || strings.Contains(preview.Stderr, "matches no jobs") {
		t.Fatalf("retry did not select the required-output failure: %s", preview)
	}
}

// A queued job the selection leaves out is not checked: its pattern, which
// names a variable a run refuses, must not stop the accepted run.
func TestRunChecksOutputDeclarationsOfTheJobsItExecutesOnly(t *testing.T) {
	covers(t, "RUN-33")
	e := support.NewEnv(t)
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	in.MustRotari("add", "-p", "p", "--", "true")
	if first := in.RotariRun("run", "-p", "p"); first.Code != 0 {
		t.Fatalf("first run failed: %s", first)
	}
	in.MustRotari("add", "-p", "p", "--job-name", "left-out", "--require-written", "$PWD/summary.csv", "--", "true")
	in.MustRotari("add", "-p", "p", "--job-name", "selected", "--require-written", "results/selected.txt", "--", "sh", "-c", "mkdir -p results && echo ok > results/selected.txt")

	run := in.RotariRun("run", "-p", "p", "--job-name", "selected")
	if run.Code != 0 {
		t.Fatalf("a left-out job's output declaration stopped the run: %s", run)
	}
	if _, err := os.Stat(filepath.Join(work, "results", "selected.txt")); err != nil {
		t.Fatalf("selected job did not run: %v", err)
	}
	var shown struct {
		Summary struct {
			ExitCode int `json:"exit_code"`
		} `json:"summary"`
	}
	output := e.MustRotari("show", "-p", "p", "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || shown.Summary.ExitCode != 0 {
		t.Fatalf("run has no successful summary: %v\n%s", err, output)
	}
	if refused := in.Rotari("run", "-p", "p", "--job-name", "left-out"); refused.Code == 0 || !strings.Contains(refused.Stderr, "$PWD") {
		t.Fatalf("selecting the refused declaration was not refused: %s", refused)
	}
}

// TestDeclaredOutputsAreSearchedByTheirPatterns checks that a declared
// output is judged by the files its pattern can match: a pattern with no
// directory needs no --watch-dir, and a job that writes more than 10,000
// other files beside its required output still passes.
func TestDeclaredOutputsAreSearchedByTheirPatterns(t *testing.T) {
	covers(t, "RUN-33")
	e := support.NewEnv(t)
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	in.MustRotari("add", "-p", "root", "--job-name", "written", "--require-written", "summary.csv", "--", "sh", "-c", "echo ok > summary.csv")
	in.MustRotari("add", "-p", "root", "--job-name", "stale", "--require-written", "stale.csv", "--", "true")
	if err := os.WriteFile(filepath.Join(work, "stale.csv"), []byte("before the run"), 0o600); err != nil {
		t.Fatal(err)
	}
	run := in.RotariRun("run", "-p", "root")
	if run.Code != 1 || !strings.Contains(run.Stdout+run.Stderr, "required output missing: stale.csv") ||
		strings.Contains(run.Stdout+run.Stderr, "required output missing: summary.csv") {
		t.Fatalf("root-level patterns without --watch-dir: want summary.csv found and the stale file missing: %s", run)
	}

	in.MustRotari("add", "-p", "many", "--require-written", "out/target.txt", "--", "sh", "-c",
		"mkdir -p out && i=0 && while [ $i -le 10050 ]; do : > out/f$i; i=$((i+1)); done && echo ok > out/target.txt")
	if run := in.RotariRun("run", "-p", "many"); run.Code != 0 {
		t.Fatalf("a required output beside more than 10,000 other files was not found: %s", run)
	}
}

func TestRequiredWrittenExpandsForArrayTasksAndMatrixMembers(t *testing.T) {
	covers(t, "RUN-33")
	for _, test := range []struct {
		name, pattern string
		flags         []string
		variable      string
	}{
		{name: "array", pattern: "results/$ROTARI_ARRAY_TASK_ID.csv", flags: []string{"--array", "1-2"}, variable: "ROTARI_ARRAY_TASK_ID"},
		{name: "matrix", pattern: "results/$SEED.csv", flags: []string{"--matrix", "SEED=1,2"}, variable: "SEED"},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			work := filepath.Join(e.Root, "work")
			if err := os.MkdirAll(filepath.Join(work, "results"), 0o700); err != nil {
				t.Fatal(err)
			}
			in := e.In(work)
			args := []string{"add", "-p", test.name, "--job-name", "generate"}
			args = append(args, test.flags...)
			args = append(args, "--require-written", test.pattern, "--", "sh", "-c",
				`printf '%s\n' "$`+test.variable+`" > "results/$`+test.variable+`.csv"`)
			in.MustRotari(args...)
			run := in.RotariRun("run", "-p", test.name, "--local-concurrency", "1")
			if run.Code != 0 {
				t.Fatalf("%s required output declarations failed: %s", test.name, run)
			}
			var shown struct {
				Summary struct {
					Results []struct {
						ExitCode               int      `json:"exit_code"`
						RequiredWrittenMissing []string `json:"required_written_missing"`
					} `json:"results"`
				} `json:"summary"`
			}
			output := e.MustRotari("show", "-p", test.name, "--json").Stdout
			if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Summary.Results) != 2 {
				t.Fatalf("%s output results: %v\n%s", test.name, err, output)
			}
			for _, result := range shown.Summary.Results {
				if result.ExitCode != 0 || len(result.RequiredWrittenMissing) != 0 {
					t.Fatalf("%s member did not match its expanded required path: %+v", test.name, result)
				}
			}
		})
	}
}

func TestDeclaredOutputCollisionsWarnAtAddAndRunPreview(t *testing.T) {
	covers(t, "RUN-34")
	covers(t, "CLI-41")
	e := support.NewEnv(t)
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(filepath.Join(work, "results"), 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	in.MustRotari("add", "-p", "p", "--job-name", "first", "--expect-written", "results/*.csv", "--", "true")
	added := in.Rotari("add", "-p", "p", "--job-name", "second", "--require-written", "results/result.csv", "--", "true")
	if added.Code != 0 || !strings.Contains(added.Stderr, "may name the same output") {
		t.Fatalf("add did not warn about colliding declarations: %s", added)
	}
	preview := in.Rotari("run", "-p", "p", "--dry-run", "--json")
	if preview.Code != 0 {
		t.Fatalf("run preview failed: %s", preview)
	}
	var result struct {
		Warnings []string `json:"warnings"`
	}
	if err := json.Unmarshal([]byte(preview.Stdout), &result); err != nil || len(result.Warnings) == 0 ||
		!strings.Contains(strings.Join(result.Warnings, "\n"), "may name the same output") {
		t.Fatalf("run preview warnings = %q, err=%v; output=%s", result.Warnings, err, preview.Stdout)
	}
	check := in.Rotari("check", "--project-name", "p", "--json")
	if check.Code != 0 || !strings.Contains(check.Stdout, "may name the same output") {
		t.Fatalf("check did not report queued output collisions: %s", check)
	}
	started := in.Rotari("run", "-p", "p", "--async", "--json")
	var start struct {
		RunID    string   `json:"run_id"`
		Warnings []string `json:"warnings"`
	}
	if started.Code != 0 || json.Unmarshal([]byte(started.Stdout), &start) != nil || start.RunID == "" ||
		!strings.Contains(strings.Join(start.Warnings, "\n"), "may name the same output") {
		t.Fatalf("async run start omitted declared-output collision warnings: %s", started)
	}
	in.Rotari("wait", "-r", start.RunID)
}

func TestDeclaredOutputCollisionsWarnOnWorkflowImport(t *testing.T) {
	covers(t, "CLI-41")
	e := support.NewEnv(t)
	work := filepath.Join(e.Root, "work")
	if err := os.MkdirAll(filepath.Join(work, "results"), 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(e.Root, "workflow.yaml")
	content := `version: 1
jobs:
  - name: first
    command: ["true"]
    expect_written: ["results/*.csv"]
  - name: second
    command: ["true"]
    require_written: ["results/result.csv"]
`
	if err := os.WriteFile(manifest, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	imported := in.Rotari("import", manifest, "--project-name", "p", "--overwrite", "--json")
	if imported.Code != 0 || !strings.Contains(imported.Stderr, "may name the same output") ||
		!strings.Contains(imported.Stdout, `"warnings"`) {
		t.Fatalf("workflow import did not report declared-output collisions: %s", imported)
	}
}

// TestOutputPatternVariablesAreRefusedOrExpandedBeforeAcceptance checks that
// a run expands output patterns from the documented variables only, and
// refuses what it cannot check before it accepts the run: a variable outside
// the documented set, such as $PWD, and $ROTARI_JOB_DIR anywhere but at the
// start of a pattern are refused. A variable that expands a pattern to the
// working directory needs no --watch-dir, and a pattern under
// $ROTARI_JOB_DIR is checked in the attempt's job directory.
func TestOutputPatternVariablesAreRefusedOrExpandedBeforeAcceptance(t *testing.T) {
	covers(t, "RUN-33")
	e := support.NewEnv(t)

	e.MustRotari("add", "-p", "dot", "--env", "OUT=.", "--require-written", "$OUT/x.txt", "--", "sh", "-c", "echo > x.txt")
	if r := e.RotariRun("run", "-p", "dot"); r.Code != 0 {
		t.Fatalf("a pattern a variable expands to the working directory was not checked without --watch-dir: %s", r)
	}

	e.MustRotari("add", "-p", "inner", "--require-written", "out/$ROTARI_JOB_DIR/x.txt", "--", "true")
	if r := e.Rotari("run", "-p", "inner"); r.Code == 0 || !strings.Contains(r.Stderr, "other than at its start") || runCount(t, e, "inner") != 0 {
		t.Fatalf("$ROTARI_JOB_DIR inside a pattern was not refused before acceptance (%d runs): %s", runCount(t, e, "inner"), r)
	}

	e.MustRotari("add", "-p", "pwd", "--require-written", "$PWD/x.txt", "--", "true")
	if r := e.Rotari("run", "-p", "pwd"); r.Code == 0 || !strings.Contains(r.Stderr, "$PWD") || runCount(t, e, "pwd") != 0 {
		t.Fatalf("an undocumented variable was not refused before acceptance (%d runs): %s", runCount(t, e, "pwd"), r)
	}

	e.MustRotari("add", "-p", "jobdir", "--require-written", "$ROTARI_JOB_DIR/made.txt", "--", "sh", "-c", `echo > "$ROTARI_JOB_DIR/made.txt"`)
	if r := e.RotariRun("run", "-p", "jobdir"); r.Code != 0 {
		t.Fatalf("a pattern under $ROTARI_JOB_DIR was not checked in the job directory: %s", r)
	}
	e.MustRotari("add", "-p", "jobdir-missing", "--require-written", "$ROTARI_JOB_DIR/made.txt", "--", "true")
	if r := e.RotariRun("run", "-p", "jobdir-missing"); r.Code == 0 || !strings.Contains(r.Stdout+r.Stderr, "made.txt") {
		t.Fatalf("a missing file under $ROTARI_JOB_DIR did not fail the job: %s", r)
	}
}

// TestDeclaredOutputsInAWorkingDirectoryWithGlobCharacters checks that a
// job's working directory is joined to its output patterns literally: a
// directory named with a glob character neither breaks the run's checks nor
// matches other files.
func TestDeclaredOutputsInAWorkingDirectoryWithGlobCharacters(t *testing.T) {
	covers(t, "RUN-33", "RUN-34")
	e := support.NewEnv(t)
	work := filepath.Join(e.Root, "w[x")
	if err := os.MkdirAll(filepath.Join(work, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	in := e.In(work)
	in.MustRotari("add", "-p", "p", "--job-name", "writer", "--require-written", "out/x.txt", "--", "sh", "-c", "echo > out/x.txt")
	if r := in.RotariRun("run", "-p", "p", "--watch-dir", "out"); r.Code != 0 {
		t.Fatalf("a run in a working directory named with a glob character failed: %s", r)
	}
}

// TestSmokeVerdictExpandsOutputPatternVariables checks that a smoke trial
// judges a job's output declaration as the run checked it, with its
// variables expanded.
func TestSmokeVerdictExpandsOutputPatternVariables(t *testing.T) {
	covers(t, "RUN-33")
	e := support.NewEnv(t)
	if err := os.MkdirAll(filepath.Join(e.Root, "results"), 0o700); err != nil {
		t.Fatal(err)
	}
	job := support.AddedJobID(t, e.MustRotari("add", "-p", "p", "--job-name", "writer", "--env", "OUT=results", "--require-written", "$OUT/x.txt", "--", "sh", "-c", "echo > results/x.txt"))
	r := e.RotariRun("run", "-p", "p", "--smoke")
	if r.Code != 0 || !strings.Contains(r.Stdout+r.Stderr, "PASS "+job+" (writer)") {
		t.Fatalf("the smoke trial did not pass a job whose output pattern uses a variable: %s", r)
	}
}
