package lifecycle

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// runPrintedChanges runs the rotari change commands output names for keeping
// resubmit options, which must name jobID rather than a placeholder, and
// checks that they give the queued job option.
func runPrintedChanges(t *testing.T, e *support.Env, project, output, jobID, option string) {
	t.Helper()
	ran := 0
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "rotari change ") {
			continue
		}
		if !strings.Contains(line, "--job-id "+jobID+" ") {
			t.Fatalf("the change command does not name job %s: %s", jobID, line)
		}
		e.MustRotari(strings.Fields(line)[1:]...)
		ran++
	}
	if ran == 0 {
		t.Fatalf("no rotari change command in:\n%s", output)
	}
	queue, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "queue.json"))
	if err != nil || !strings.Contains(string(queue), option) {
		t.Fatalf("the printed change did not give the queue %s: %s, %v", option, queue, err)
	}
}

// resubmitStatuses reads the status of each job of project's latest run
// from `show --json`, by job ID.
func resubmitStatuses(t *testing.T, e *support.Env, project string) (string, map[string]string) {
	t.Helper()
	var shown struct {
		RunID string `json:"run_id"`
		Jobs  []struct {
			Job struct {
				ID string `json:"id"`
			} `json:"job"`
			Status string `json:"status"`
		} `json:"jobs"`
	}
	r := e.Rotari("show", "-p", project, "--run-id", e.LastRunID(project), "--json")
	if err := json.Unmarshal([]byte(r.Stdout), &shown); err != nil {
		return "", nil
	}
	statuses := map[string]string{}
	for _, job := range shown.Jobs {
		statuses[job.Job.ID] = job.Status
	}
	return shown.RunID, statuses
}

// waitForStatuses waits until each job of want has its status in project's
// latest run, and returns the run's ID. For a final status it also waits for
// the run to have finalized the job's latest attempt (support.Env.Finalized).
func waitForStatuses(t *testing.T, e *support.Env, project string, want map[string]string) string {
	t.Helper()
	var runID string
	support.WaitUntil(t, 60*time.Second, func() (bool, string) {
		var statuses map[string]string
		runID, statuses = resubmitStatuses(t, e, project)
		for id, status := range want {
			if !strings.HasPrefix(statuses[id], status) {
				return false, fmt.Sprintf("statuses = %v, want %v", statuses, want)
			}
		}
		if runID == "" {
			return false, "no run yet"
		}
		for id, status := range want {
			if status != "failed" && status != "success" && status != "blocked" {
				continue
			}
			if ok, why := e.Finalized(project, runID, id); !ok {
				return false, why
			}
		}
		return true, ""
	})
	return runID
}

// resubmitRecords reads the run's resubmits.jsonl.
func resubmitRecords(t *testing.T, e *support.Env, project, runID string) []map[string]any {
	t.Helper()
	file, err := os.Open(filepath.Join(e.Base, "projects", project, "runs", runID, "resubmits.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var records []map[string]any
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		var record map[string]any
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			t.Fatalf("resubmits.jsonl line %q: %v", scanner.Text(), err)
		}
		records = append(records, record)
	}
	return records
}

// TestResubmitStopsAndRerunsARunningJob resubmits a running job from the
// CLI and the Web API: without --cancel it is skipped and keeps running;
// with it, the job is stopped and runs again in the same run, without a
// --retry, its stopped attempt reads as resubmitted rather than cancelled,
// its dependent runs after it, and the run succeeds (CAN-10, CAN-11). Each
// request is recorded in resubmits.jsonl with its source (CAN-14).
func TestResubmitStopsAndRerunsARunningJob(t *testing.T) {
	covers(t, "CAN-10", "CAN-11", "CAN-14", "CAN-15")
	for _, web := range []bool{false, true} {
		t.Run(fmt.Sprintf("web=%t", web), func(t *testing.T) {
			e := support.NewEnv(t)
			const project = "stuck"
			mark := filepath.Join(e.Root, "second-attempt")
			config := filepath.Join(e.Root, ".rotari.toml")
			if err := os.WriteFile(config, []byte("[environment]\nmode = 'NONE'\nset = { SETTING = 'initial' }\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			flaky := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "flaky", "--",
				"sh", "-c", fmt.Sprintf("if [ -f %q ]; then test \"$SETTING\" = initial; exit $?; fi; touch %q; exec sleep 300", mark, mark)))
			next := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "next", "--depends-on", "flaky", "--", "true"))
			e.MustRotari("run", "-p", project, "--quiet", "--async")
			t.Cleanup(func() { _ = e.Rotari("cancel", "-p", project, "--wait") })
			runID := waitForStatuses(t, e, project, map[string]string{flaky: "running"})
			if err := os.WriteFile(config, []byte("[environment]\nmode = 'ALL'\n"), 0o600); err != nil {
				t.Fatal(err)
			}

			if !web {
				preview := e.MustRotari("resubmit", "-p", project, "--dry-run", "--cancel", "--filter-state", "running")
				if !strings.Contains(preview.Stdout, flaky+": stopping, then resubmitting") || !strings.Contains(preview.Stdout, "executor=local") {
					t.Fatalf("preview of a stop without --yes: %s", preview)
				}
				skipped := e.Rotari("resubmit", "-p", project, flaky)
				if skipped.Code == 0 || !strings.Contains(skipped.Stdout+skipped.Stderr, "add --cancel") {
					t.Fatalf("resubmit of a running job without --cancel: %s", skipped)
				}
				if _, statuses := resubmitStatuses(t, e, project); !strings.HasPrefix(statuses[flaky], "running") {
					t.Fatalf("a skipped resubmit changed the job: %v", statuses)
				}
				e.MustRotari("resubmit", "-p", project, "--cancel", flaky)
			} else {
				got := e.HTTPPostJSON(e.StartWeb()+"/api/resubmit", map[string]any{
					"project_name": project, "run_id": runID, "job_ids": []string{flaky}, "cancel": true,
				})
				var answer struct {
					Targets []struct {
						JobID  string `json:"job_id"`
						Action string `json:"action"`
					} `json:"targets"`
				}
				if got.Status != 200 || json.Unmarshal([]byte(got.Body), &answer) != nil || len(answer.Targets) != 1 || answer.Targets[0].Action != "stopping" {
					t.Fatalf("/api/resubmit: status %d: %s", got.Status, got.Body)
				}
			}
			if r := e.Rotari("wait", "-p", project, "--timeout", "60s"); r.Code != 0 {
				t.Fatalf("the run did not succeed after the resubmit: %s", r)
			}
			_, statuses := resubmitStatuses(t, e, project)
			if !strings.HasPrefix(statuses[flaky], "success") || !strings.HasPrefix(statuses[next], "success") {
				t.Fatalf("statuses after the resubmit = %v", statuses)
			}
			shown := e.MustRotari("show", "-p", project, "--run-id", runID, "--job-id", flaky).Stdout
			if !strings.Contains(shown, "resubmitted") || strings.Contains(shown, "cancelled") {
				t.Fatalf("the stopped attempt does not read as resubmitted:\n%s", shown)
			}
			attempts, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", runID, flaky, "attempts", "*"))
			if err != nil || len(attempts) != 2 {
				t.Fatalf("attempts = %v, %v; want 2", attempts, err)
			}
			records := resubmitRecords(t, e, project, runID)
			source := map[bool]string{false: "cli", true: "web"}[web]
			found := false
			for _, record := range records {
				if record["source"] == source && record["cancel"] == true {
					found = true
				}
			}
			if !found {
				t.Fatalf("no %s request with cancel in resubmits.jsonl: %v", source, records)
			}
		})
	}
}

// TestResubmitUnblocksTheDependentsOfAFailedJob resubmits a failed job
// while the run is still active: its blocked dependent runs once it
// succeeds, and the run succeeds. A succeeded job and a blocked one are
// skipped with their reasons, and a request that resubmits nothing exits
// 1 (CAN-10, CAN-11).
func TestResubmitUnblocksTheDependentsOfAFailedJob(t *testing.T) {
	covers(t, "CAN-10", "CAN-11")
	e := support.NewEnv(t)
	const project = "blocked"
	mark, done := filepath.Join(e.Root, "second-attempt"), filepath.Join(e.Root, "done")
	add := func(name string, args ...string) string {
		return support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", name}, args...)...))
	}
	release := filepath.Join(e.Root, "release")
	fails := add("fails", "--", "sh", "-c", fmt.Sprintf("if [ -f %q ]; then while [ ! -f %q ]; do sleep 0.1; done; exit 0; fi; touch %q; exit 3", mark, release, mark))
	next := add("next", "--depends-on", "fails", "--", "true")
	ok := add("ok", "--", "true")
	add("hold", "--", "sh", "-c", fmt.Sprintf("while [ ! -f %q ]; do sleep 0.1; done", done))
	e.MustRotari("run", "-p", project, "--quiet", "--async")
	t.Cleanup(func() {
		_ = os.WriteFile(release, nil, 0o600)
		_ = os.WriteFile(done, nil, 0o600)
		_ = e.Rotari("cancel", "-p", project, "--wait")
	})
	runID := waitForStatuses(t, e, project, map[string]string{fails: "failed", next: "blocked", ok: "success"})

	if r := e.Rotari("resubmit", "-p", project, ok); r.Code == 0 || !strings.Contains(r.Stdout+r.Stderr, "it succeeded") {
		t.Fatalf("resubmit of a succeeded job: %s", r)
	}
	if r := e.Rotari("resubmit", "-p", project, next); r.Code == 0 || !strings.Contains(r.Stdout+r.Stderr, "blocked by a failed dependency") {
		t.Fatalf("resubmit of a blocked job: %s", r)
	}
	e.MustRotari("resubmit", "-p", project, fails)
	// The dependent waits for the new attempt, so it is no longer blocked.
	waitForStatuses(t, e, project, map[string]string{fails: "running", next: "pending"})
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	waitForStatuses(t, e, project, map[string]string{fails: "success", next: "success"})
	if err := os.WriteFile(done, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := e.Rotari("wait", "-p", project, "--timeout", "60s"); r.Code != 0 {
		t.Fatalf("the run did not succeed after the resubmit: %s", r)
	}
	if _, statuses := resubmitStatuses(t, e, project); !strings.HasPrefix(statuses[next], "success") {
		t.Fatalf("statuses = %v", statuses)
	}
	if records := resubmitRecords(t, e, project, runID); len(records) < 3 {
		t.Fatalf("resubmits.jsonl has %d records, want one per request: %v", len(records), records)
	}
}

// fakeSlurm puts sbatch, squeue, and sacct on PATH that record each
// submission's arguments under dir and report the first job as failed and
// later ones as completed, without running anything.
func fakeSlurm(t *testing.T, dir string) string {
	t.Helper()
	return writeFakeSlurm(t, dir, "#!/bin/sh\n", `#!/bin/sh
case "$*" in
*100001*) echo 'FAILED|3:0' ;;
*) echo 'COMPLETED|0:0' ;;
esac
`)
}

// writeFakeSlurm puts sbatch, which records each submission's arguments
// under dir as sbatch-N and prints 100000+N, and the given squeue and sacct
// on PATH.
func writeFakeSlurm(t *testing.T, dir, squeue, sacct string) string {
	t.Helper()
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	scripts := map[string]string{
		"sbatch": fmt.Sprintf(`#!/bin/sh
n=$(ls %[1]q | grep -c '^sbatch-' || true)
n=$((n + 1))
printf '%%s\n' "$@" > %[1]q/sbatch-$n
echo $((100000 + n))
`, dir),
		"squeue": squeue,
		"sacct":  sacct,
	}
	for name, script := range scripts {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return bin
}

func TestResubmitPreviewAndRetryOptions(t *testing.T) {
	covers(t, "CAN-15", "RUN-47")
	dir := t.TempDir()
	bin := writeFakeSlurm(t, dir, "#!/bin/sh\n", `#!/bin/sh
case "$*" in
*100001*|*100002*) echo 'FAILED|3:0' ;;
*) echo 'COMPLETED|0:0' ;;
esac
`)
	e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "preview"
	gpu := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "train", "-e", "slurm", "--executor-option=--partition=gpu", "--", "true"))
	done := filepath.Join(e.Root, "done")
	hold := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--", "sh", "-c", fmt.Sprintf("while [ ! -f %q ]; do sleep 0.1; done", done)))
	e.MustRotari("run", "-p", project, "--quiet", "--async")
	t.Cleanup(func() {
		_ = os.WriteFile(done, nil, 0o600)
		_ = e.Rotari("cancel", "-p", project, "--wait")
	})
	runID := waitForStatuses(t, e, project, map[string]string{gpu: "failed", hold: "running"})
	runDir := filepath.Join(e.Base, "projects", project, "runs", runID)
	const exclude = "--exclude=ks600"
	t.Run("preview", func(t *testing.T) {
		r := e.Rotari("resubmit", "-p", project, "-r", runID, "--dry-run", "--cancel", "--executor-option="+exclude, gpu, hold)
		if r.Code != 0 {
			t.Fatal(r)
		}
		for _, want := range []string{"dry run", runID, gpu + ": resubmitted", "train", "executor=slurm", "--partition=gpu " + exclude, hold + ": skipped: the local executor"} {
			if !strings.Contains(r.Stdout, want) {
				t.Fatalf("preview lacks %q: %s", want, r)
			}
		}
		for _, name := range []string{"resubmits.jsonl", "resubmit-options.json"} {
			if _, err := os.Stat(filepath.Join(runDir, name)); !os.IsNotExist(err) {
				t.Fatalf("dry run left %s: %v", name, err)
			}
		}
		if got := slurmSubmissions(t, dir); len(got) != 1 {
			t.Fatalf("preview submitted work: %q", got)
		}
	})
	r := e.MustRotari("resubmit", "-p", project, "--executor-option="+exclude, gpu)
	if err := os.WriteFile(done, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if wait := e.Rotari("wait", "-p", project, "--timeout", "60s"); wait.Code == 0 {
		t.Fatalf("expected the second attempt to fail: %s", wait)
	}
	plain := e.MustRotari("retry", "-p", project, "-r", runID, "--dry-run")
	for _, output := range []string{plain.Stdout + plain.Stderr, r.Stdout} {
		if !strings.Contains(output, "--use-resubmit-options") || !strings.Contains(output, gpu) {
			t.Errorf("missing warning about losing %s on retry:\n%s", exclude, output)
		}
	}
	preview := e.MustRotari("retry", "-p", project, "--use-resubmit-options", "--dry-run")
	if !strings.Contains(preview.Stdout, exclude) {
		t.Fatalf("retry preview dropped the exclusion: %s", preview)
	}
	var plan struct {
		Revision string `json:"revision"`
		Execute  []struct {
			ID      string   `json:"job_id"`
			Options []string `json:"resubmit_executor_options"`
		} `json:"execute"`
	}
	jsonPlan := e.MustRotari("retry", "-p", project, "-r", runID, "--use-resubmit-options", "--dry-run", "--json")
	if err := json.Unmarshal([]byte(jsonPlan.Stdout), &plan); err != nil || plan.Revision == "" || len(plan.Execute) != 1 || plan.Execute[0].ID != gpu || !slices.Equal(plan.Execute[0].Options, []string{exclude}) {
		t.Fatalf("unexpected retry plan: %s, %v", jsonPlan, err)
	}
	e.MustRotari("retry", "-p", project, "-r", runID, "--use-resubmit-options", "--if-revision", plan.Revision, "--quiet")
	submissions := slurmSubmissions(t, dir)
	if len(submissions) != 3 || !slices.Contains(submissions[2], "--partition=gpu") || !slices.Contains(submissions[2], exclude) {
		t.Fatalf("retry lost the job's options or its exclusion: %q", submissions)
	}
	without := e.MustRotari("retry", "-p", project, "-r", runID, "--quiet")
	submissions = slurmSubmissions(t, dir)
	if !strings.Contains(without.Stdout+without.Stderr, "--use-resubmit-options") || len(submissions) != 4 || slices.Contains(submissions[3], exclude) {
		t.Fatalf("default retry should warn but not reuse the exclusion: %s, %q", without, submissions)
	}
}

// TestResubmitOptionsApplyToLaterAttemptsInTheRun resubmits a failed Slurm
// job with an executor option: its next submission carries the job's own
// options and the added one, `show` and `show --json` list it, and the
// queue keeps only the job's own. A local job is skipped when options are
// given, since its executor takes none (CAN-12).
func TestResubmitOptionsApplyToLaterAttemptsInTheRun(t *testing.T) {
	covers(t, "CAN-12", "CAN-14")
	dir := t.TempDir()
	bin := fakeSlurm(t, dir)
	e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "options"
	done := filepath.Join(e.Root, "done")
	gpu := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "gpu", "-e", "slurm", "--executor-option=--partition=gpu", "--", "true"))
	hold := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "hold", "--", "sh", "-c", fmt.Sprintf("while [ ! -f %q ]; do sleep 0.1; done", done)))
	e.MustRotari("run", "-p", project, "--quiet", "--async")
	t.Cleanup(func() {
		_ = os.WriteFile(done, nil, 0o600)
		_ = e.Rotari("cancel", "-p", project, "--wait")
	})
	runID := waitForStatuses(t, e, project, map[string]string{gpu: "failed", hold: "running"})

	if r := e.Rotari("resubmit", "-p", project, "--cancel", "--executor-option=--mem=8G", hold); r.Code == 0 || !strings.Contains(r.Stdout+r.Stderr, "local executor takes no executor options") {
		t.Fatalf("resubmit of a local job with options: %s", r)
	}
	r := e.MustRotari("resubmit", "-p", project, "--executor-option=--exclude=node12", gpu)
	keep := r.Stdout + r.Stderr
	waitForStatuses(t, e, project, map[string]string{gpu: "success"})
	second, err := os.ReadFile(filepath.Join(dir, "sbatch-2"))
	if err != nil {
		t.Fatalf("the resubmitted job was not submitted again: %v", err)
	}
	if args := string(second); !strings.Contains(args, "--partition=gpu") || !strings.Contains(args, "--exclude=node12") {
		t.Fatalf("second submission lacks the job's or the added option:\n%s", args)
	}
	if first, err := os.ReadFile(filepath.Join(dir, "sbatch-1")); err != nil || strings.Contains(string(first), "--exclude=node12") {
		t.Fatalf("first submission = %q, %v", first, err)
	}
	if shown := e.MustRotari("show", "-p", project, "--run-id", runID, "--job-id", gpu).Stdout; !strings.Contains(shown, "Resubmit options: --exclude=node12") {
		t.Fatalf("show lacks the resubmit options:\n%s", shown)
	}
	var shownJSON struct {
		Jobs []struct {
			Job struct {
				ID              string   `json:"id"`
				ExecutorOptions []string `json:"executor_options"`
			} `json:"job"`
			ResubmitExecutorOptions []string `json:"resubmit_executor_options"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--run-id", runID, "--json").Stdout), &shownJSON); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, job := range shownJSON.Jobs {
		if job.Job.ID == gpu {
			found = strings.Join(job.ResubmitExecutorOptions, " ") == "--exclude=node12" && strings.Join(job.Job.ExecutorOptions, " ") == "--partition=gpu"
		}
	}
	if !found {
		t.Fatalf("show --json does not list the job's and the added options apart: %+v", shownJSON.Jobs)
	}
	// The run's copy of the queue keeps the job's definition; `retry`
	// starts from it.
	if snapshot, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "runs", runID, "commands.json")); err != nil || strings.Contains(string(snapshot), "node12") || !strings.Contains(string(snapshot), "--partition=gpu") {
		t.Fatalf("the run's job definitions should keep only the job's own options: %s, %v", snapshot, err)
	}
	if err := os.WriteFile(done, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := e.Rotari("wait", "-p", project, "--timeout", "60s"); r.Code != 0 {
		t.Fatalf("the run did not succeed: %s", r)
	}
	options := false
	for _, record := range resubmitRecords(t, e, project, runID) {
		if fmt.Sprint(record["executor_options"]) == "[--exclude=node12]" {
			options = true
		}
	}
	if !options {
		t.Fatal("resubmits.jsonl lacks the request's executor options")
	}
	// The run consumed the queue; the printed command restores it and keeps
	// the options for the next run.
	runPrintedChanges(t, e, project, keep, gpu, "--exclude=node12")
	if queue, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "queue.json")); err != nil || !strings.Contains(string(queue), "--partition=gpu") {
		t.Fatalf("the suggested change dropped the job's partition: %s, %v", queue, err)
	}
}

// TestResubmitNeedsTheActiveRun asks to resubmit a job of a finished run
// from the CLI and the Web API: both fail, naming rotari retry, and
// rotari change for the options, and no run starts (CAN-13).
func TestResubmitNeedsTheActiveRun(t *testing.T) {
	covers(t, "CAN-13")
	e := support.NewEnv(t)
	const project = "finished"
	failed := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "failed", "--", "sh", "-c", "exit 3"))
	if r := e.RotariRun("run", "-p", project, "--quiet"); r.Code == 0 {
		t.Fatalf("run with a failing job succeeded: %s", r)
	}
	runs := func() []string {
		dirs, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", "*"))
		if err != nil {
			t.Fatal(err)
		}
		return dirs
	}
	before := len(runs())
	r := e.Rotari("resubmit", "-p", project, "--executor-option=--exclude=node12", failed)
	if r.Code == 0 || !strings.Contains(r.Stderr, "rotari retry") {
		t.Fatalf("resubmit after the run: %s", r)
	}
	runID, _ := resubmitStatuses(t, e, project)
	defer runPrintedChanges(t, e, project, r.Stderr, failed, "--exclude=node12")
	got := e.HTTPPostJSON(e.StartWeb()+"/api/resubmit", map[string]any{"project_name": project, "run_id": runID, "job_ids": []string{failed}})
	if got.Status == 200 || !strings.Contains(got.Body, "rotari retry") {
		t.Fatalf("/api/resubmit after the run: status %d: %s", got.Status, got.Body)
	}
	if after := len(runs()); after != before {
		t.Fatalf("a resubmit started a run: %d runs, want %d", after, before)
	}
}

// slurmSubmissions reads the arguments of each sbatch call writeFakeSlurm
// recorded under dir, in order.
func slurmSubmissions(t *testing.T, dir string) [][]string {
	t.Helper()
	var submissions [][]string
	for n := 1; ; n++ {
		data, err := os.ReadFile(filepath.Join(dir, fmt.Sprintf("sbatch-%d", n)))
		if os.IsNotExist(err) {
			return submissions
		} else if err != nil {
			t.Fatal(err)
		}
		submissions = append(submissions, strings.Split(strings.TrimSpace(string(data)), "\n"))
	}
}

// submits reports whether args, the arguments of an sbatch call, submit
// jobID, whose state directory holds the output files they name.
func submits(args []string, jobID string) bool {
	for _, arg := range args {
		if strings.HasPrefix(arg, "--output=") && strings.Contains(arg, string(filepath.Separator)+jobID+string(filepath.Separator)) {
			return true
		}
	}
	return false
}

// TestResubmitGivesOptionsToJobsNotSubmittedYet holds a Slurm job pending
// while, with one Slurm job at a time, another waits for a slot and a third
// for its dependency. Changing the run's jobs' options edits the queue and
// names the resubmit command for the active run (RUN-41); that command
// updates the two jobs not submitted yet in place, without stopping them or
// adding an attempt, so their only submissions carry the new option after
// their own, and skips the pending job, naming --cancel and scontrol update
// (RUN-40). /api/resubmit reports such a job as updated too (WEB-86).
func TestResubmitGivesOptionsToJobsNotSubmittedYet(t *testing.T) {
	covers(t, "RUN-40", "RUN-41", "WEB-86", "CAN-15")
	dir := t.TempDir()
	release := filepath.Join(dir, "release")
	bin := writeFakeSlurm(t, dir, fmt.Sprintf("#!/bin/sh\n[ -f %q ] || echo 'PENDING|Resources'\n", release), "#!/bin/sh\necho 'COMPLETED|0:0'\n")
	e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "pending"
	add := func(name string, args ...string) string {
		args = append([]string{"add", "-p", project, "--job-name", name, "-e", "slurm"}, args...)
		return support.AddedJobID(t, e.MustRotari(append(args, "--", "true")...))
	}
	first := add("first", "--executor-option=--partition=short")
	second := add("second", "--executor-option=--partition=short")
	after := add("after", "--depends-on", "first")
	e.MustRotari("run", "-p", project, "--quiet", "--async", "--batch-concurrency", "1", "--slurm-options=--partition=default")
	t.Cleanup(func() {
		_ = os.WriteFile(release, nil, 0o600)
		_ = e.Rotari("cancel", "-p", project, "--wait")
	})
	var held string
	support.WaitUntil(t, 60*time.Second, func() (bool, string) {
		submissions := slurmSubmissions(t, dir)
		if len(submissions) == 0 {
			return false, "no job was submitted"
		}
		for _, id := range []string{first, second} {
			if submits(submissions[0], id) {
				held = id
			}
		}
		recorded, _ := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", "*", held, "attempts", "*", "job.json"))
		return held != "" && len(recorded) == 1, "the first submission is not recorded yet"
	})
	queued := first
	if held == first {
		queued = second
	}
	runID := e.LastRunID(project)

	preview := e.MustRotari("resubmit", "-p", project, "--dry-run", "--executor-option=--partition=long", first, second, after)
	for _, want := range []string{queued + ": updated", after + ": updated", held + ": skipped", "scontrol update JobId=100001"} {
		if !strings.Contains(preview.Stdout, want) {
			t.Fatalf("preview lacks %q: %s", want, preview)
		}
	}
	changed := e.MustRotari("change", "-p", project, "--run-id", runID, "--all", "--executor-option=--partition=long")
	var resubmit string
	for _, line := range strings.Split(changed.Stderr, "\n") {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "rotari resubmit ") {
			resubmit = line
		}
	}
	if want := "--run-id " + runID + " --executor-option=--partition=long " + first + " " + second + " " + after; !strings.HasSuffix(resubmit, want) {
		t.Fatalf("change does not name the resubmit command ending %q:\n%s", want, changed)
	}
	if queue, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "queue.json")); err != nil || strings.Contains(string(queue), "--partition=short") || !strings.Contains(string(queue), "--partition=long") {
		t.Fatalf("change did not edit the queue: %s, %v", queue, err)
	}

	r := e.MustRotari(strings.Fields(resubmit)[1:]...)
	for _, want := range []string{
		queued + ": updated: not submitted yet",
		after + ": updated: not submitted yet",
		held + ": skipped: it has been submitted to its executor; add --cancel",
		"scontrol update JobId=100001",
	} {
		if !strings.Contains(r.Stdout, want) {
			t.Fatalf("resubmit output lacks %q:\n%s", want, r)
		}
	}
	url := e.StartWeb() + "/api/resubmit"
	dry := e.HTTPPostJSON(url+"-preview", map[string]any{"project_name": project, "run_id": runID, "job_ids": []string{after}, "executor_options": []string{"--mem=4G"}})
	if dry.Status != 200 || !strings.Contains(dry.Body, `"executor_options":["--partition=default","--partition=long","--mem=4G"]`) {
		t.Fatalf("preview lacks the original, prior and new options: %s", dry.Body)
	}
	got := e.HTTPPostJSON(url, map[string]any{"project_name": project, "run_id": runID, "job_ids": []string{after}, "executor_options": []string{"--mem=8G"}})
	var answer struct {
		Targets []struct {
			JobID  string `json:"job_id"`
			Action string `json:"action"`
		} `json:"targets"`
	}
	if err := json.Unmarshal([]byte(got.Body), &answer); err != nil || got.Status != 200 || len(answer.Targets) != 1 || answer.Targets[0].JobID != after || answer.Targets[0].Action != "updated" {
		t.Fatalf("/api/resubmit of a job not submitted yet: status %d: %s", got.Status, got.Body)
	}

	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if r := e.Rotari("wait", "-p", project, "--timeout", "60s"); r.Code != 0 {
		t.Fatalf("the run did not succeed: %s", r)
	}
	submissions := slurmSubmissions(t, dir)
	if len(submissions) != 3 {
		t.Fatalf("%d submissions, want one per job:\n%q", len(submissions), submissions)
	}
	if slices.Contains(submissions[0], "--partition=long") {
		t.Fatalf("the pending job's submission took the new option: %q", submissions[0])
	}
	for _, id := range []string{queued, after} {
		index := slices.IndexFunc(submissions, func(args []string) bool { return submits(args, id) })
		if index < 1 {
			t.Fatalf("no later submission of %s: %q", id, submissions)
		}
		args := submissions[index]
		if slices.Contains(args, "--mem=4G") {
			t.Fatalf("preview options reached a submission: %q", args)
		}
		base := "--partition=short"
		if id == after {
			base = "--partition=default"
		}
		original, long := slices.Index(args, base), slices.Index(args, "--partition=long")
		if original < 0 || long < original {
			t.Fatalf("submission of %s does not give the new option after its own: %q", id, args)
		}
		if mem := slices.Contains(args, "--mem=8G"); mem != (id == after) {
			t.Fatalf("submission of %s: --mem=8G given = %v: %q", id, mem, args)
		}
	}
}

// TestResubmittedJobWaitsUnfinished resubmits a failed job while another
// holds the only slot: until its next attempt starts it reads as pending,
// not as the failure being replaced, a cancel by name reaches it, and
// otherwise it runs once the slot is free, its first attempt still failed.
func TestResubmittedJobWaitsUnfinished(t *testing.T) {
	covers(t, "CAN-10", "CAN-4")
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprintf("cancel=%t", cancel), func(t *testing.T) {
			e := support.NewEnv(t)
			const project = "waits"
			mark, release := filepath.Join(e.Root, "mark"), filepath.Join(e.Root, "release")
			flaky := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "flaky", "--",
				"sh", "-c", fmt.Sprintf("[ -f %q ] && exit 0; touch %q; exit 3", mark, mark)))
			hold := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "hold", "--",
				"sh", "-c", fmt.Sprintf("while [ ! -f %q ]; do sleep 0.1; done", release)))
			e.MustRotari("run", "-p", project, "--quiet", "--async", "--local-concurrency", "1")
			t.Cleanup(func() {
				_ = os.WriteFile(release, nil, 0o600)
				_ = e.Rotari("cancel", "-p", project, "--wait")
			})
			runID := waitForStatuses(t, e, project, map[string]string{flaky: "failed", hold: "running"})
			e.MustRotari("resubmit", "-p", project, flaky)
			if _, statuses := resubmitStatuses(t, e, project); !strings.HasPrefix(statuses[flaky], "pending") {
				t.Fatalf("statuses while the resubmitted job waits = %v, want it pending", statuses)
			}
			if waited := e.Rotari("wait", "-p", project, "-j", flaky, "--timeout", "1s"); waited.Code == 0 || strings.Contains(waited.Stdout+waited.Stderr, "exit 3") {
				t.Fatalf("wait for the resubmitted job took its replaced result: %s", waited)
			}
			want := "success"
			if cancel {
				want = "cancelled"
				if got := e.Rotari("cancel", "-p", project, "--yes", "--job-name", "flaky"); got.Code != 0 || !strings.Contains(got.Stdout, "Jobs: 1\n") {
					t.Fatalf("cancel by name of the waiting job: %s", got)
				}
				waitForStatuses(t, e, project, map[string]string{flaky: want, hold: "running"})
			}
			if err := os.WriteFile(release, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			_ = e.Rotari("wait", "-p", project, "--run-id", runID, "--quiet")
			if _, statuses := resubmitStatuses(t, e, project); !strings.HasPrefix(statuses[flaky], want) {
				t.Fatalf("statuses at the end = %v, want %s", statuses, want)
			}
			attempts, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", runID, flaky, "attempts", "*"))
			if count := map[bool]int{false: 2, true: 1}[cancel]; err != nil || len(attempts) != count {
				t.Fatalf("attempts = %v, %v; want %d", attempts, err, count)
			}
			if shown := e.MustRotari("show", "-p", project, "-r", runID, "-j", flaky).Stdout; !cancel && !strings.Contains(shown, "failed (exit 3") {
				t.Fatalf("the replaced attempt no longer reads as failed:\n%s", shown)
			}
		})
	}
}
