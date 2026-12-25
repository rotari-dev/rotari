package lifecycle

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestWholeRunCancelFinishesRun(t *testing.T) {
	covers(t, "CAN-1", "CAN-2")
	for _, test := range []struct {
		name  string
		async bool
		web   bool
	}{
		{"sync run, CLI", false, false}, {"sync run, Web", false, true},
		{"async run, CLI", true, false}, {"async run, Web", true, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			run := e.StartRun("live", 2, test.async)
			if test.web {
				got := e.HTTPPostJSON(e.StartWeb()+"/api/cancel-run", map[string]any{"project_name": run.Project, "run_id": run.RunID})
				if got.Status != 200 {
					t.Fatalf("cancel-run: status %d: %s", got.Status, got.Body)
				}
			} else {
				e.MustRotari("cancel", "-p", run.Project)
			}
			support.WaitUntil(t, 30*time.Second, func() (bool, string) {
				alive := support.JobProcesses(t, e.Root, "")
				return alive == 0, fmt.Sprintf("%d job processes still running", alive)
			})
			support.WaitUntil(t, 30*time.Second, func() (bool, string) {
				check := e.Rotari("check", run.Project).Stdout
				return projectFinished(check), "check: " + check
			})
			results := runResults(t, e, run)
			if len(results) != len(run.Jobs) {
				t.Errorf("summary records %d results, want %d", len(results), len(run.Jobs))
			}
			e.MustRotari("add", "-p", run.Project, "--", "true")
		})
	}
}

func TestCancelWaitReturnsAfterRunFinishes(t *testing.T) {
	covers(t, "CAN-3")
	for _, async := range []bool{false, true} {
		t.Run(fmt.Sprintf("async=%t", async), func(t *testing.T) {
			e := support.NewEnv(t)
			run := e.StartRun("live", 1, async)
			if r := e.Rotari("cancel", "-p", run.Project, "--wait"); r.Code != 0 {
				t.Fatalf("cancel --wait failed: %s", r)
			}
			if check := e.Rotari("check", run.Project).Stdout; !projectFinished(check) {
				t.Errorf("run not finished: %s", check)
			}
		})
	}
}

func TestCancelJobStopsOnlyThatJob(t *testing.T) {
	covers(t, "CAN-4")
	for _, web := range []bool{false, true} {
		t.Run(fmt.Sprintf("web=%t", web), func(t *testing.T) {
			e := support.NewEnv(t)
			run := e.StartRun("live", 2, false, "--retry", "1")
			cancelled, other := run.Jobs[0], run.Jobs[1]
			if web {
				got := e.HTTPPostJSON(e.StartWeb()+"/api/cancel-job", map[string]any{"project_name": run.Project, "run_id": run.RunID, "job_id": cancelled})
				if got.Status != 200 {
					t.Fatalf("cancel-job: status %d: %s", got.Status, got.Body)
				}
			} else {
				e.MustRotari("cancel", "-p", run.Project, cancelled)
			}
			support.WaitUntil(t, 30*time.Second, func() (bool, string) {
				return support.JobProcesses(t, e.Root, cancelled) == 0, "cancelled job is still running"
			})
			time.Sleep(2 * time.Second)
			if alive := support.JobProcesses(t, e.Root, other); alive == 0 {
				t.Errorf("job %s stopped too; only %s was cancelled", other, cancelled)
			}
			if attempts := jobAttempts(t, e, run); attempts != 1 {
				t.Errorf("cancelled job has %d attempts, want 1", attempts)
			}
		})
	}
}

func TestCancelJobDuringRetryDelayPreventsRetry(t *testing.T) {
	covers(t, "CAN-4", "CAN-9")
	for _, jobRetry := range []bool{false, true} {
		for _, web := range []bool{false, true} {
			t.Run(fmt.Sprintf("job-retry=%t/web=%t", jobRetry, web), func(t *testing.T) {
				e := support.NewEnv(t)
				project := "cancel-retry"
				marker := filepath.Join(e.Root, "attempts")
				add := []string{"add", "-p", project, "--job-name", "flaky"}
				if jobRetry {
					add = append(add, "--retry", "1")
				}
				add = append(add, "--retry-delay", "5s", "--", "sh", "-c",
					fmt.Sprintf("printf x >> %q; exit 1", marker))
				job := support.AddedJobID(t, e.MustRotari(add...))
				run := []string{"run", "-p", project, "--async", "--quiet"}
				if !jobRetry {
					run = append(run, "--retry", "1")
				}
				e.MustRotari(run...)
				runID := e.LastRunID(project)
				attemptsDir := filepath.Join(e.Base, "projects", project, "runs", runID, job, "attempts")
				support.WaitUntil(t, 15*time.Second, func() (bool, string) {
					dirs, err := filepath.Glob(filepath.Join(attemptsDir, "*", "finished_at"))
					if err != nil {
						return false, err.Error()
					}
					return len(dirs) == 1, fmt.Sprintf("finished attempts = %d, want the first failed attempt", len(dirs))
				})

				if web {
					got := e.HTTPPostJSON(e.StartWeb()+"/api/cancel-job", map[string]any{
						"project_name": project, "run_id": runID, "job_id": job,
					})
					if got.Status != 200 {
						t.Fatalf("cancel-job during retry delay: status %d: %s", got.Status, got.Body)
					}
				} else if got := e.Rotari("cancel", "-p", project, job, "--wait"); got.Code != 0 {
					t.Fatalf("cancel during retry delay = %s", got)
				}

				cancelData, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "runs", runID, "cancels.jsonl"))
				if err != nil {
					t.Fatal(err)
				}
				var cancelRecord struct {
					Targets []struct {
						JobID              string `json:"job_id"`
						LatestAttemptID    string `json:"latest_attempt_id"`
						LatestAttemptState string `json:"latest_attempt_state"`
						Action             string `json:"action"`
					} `json:"targets"`
				}
				lines := strings.Split(strings.TrimSpace(string(cancelData)), "\n")
				if len(lines) != 1 || json.Unmarshal([]byte(lines[0]), &cancelRecord) != nil {
					t.Fatalf("cancels.jsonl = %s, want one parseable record", cancelData)
				}
				attemptDirs, err := filepath.Glob(filepath.Join(attemptsDir, "*"))
				if err != nil {
					t.Fatal(err)
				}
				if len(cancelRecord.Targets) != 1 || cancelRecord.Targets[0].JobID != job ||
					cancelRecord.Targets[0].LatestAttemptID != filepath.Base(attemptDirs[0]) ||
					cancelRecord.Targets[0].LatestAttemptState != "finished" ||
					cancelRecord.Targets[0].Action != "marker" {
					t.Fatalf("cancel target = %+v, want the finished attempt's job marked, without asking its executor", cancelRecord.Targets)
				}

				support.WaitUntil(t, 15*time.Second, func() (bool, string) {
					_, err := os.Stat(filepath.Join(e.Base, "projects", project, "runs", runID, "summary.json"))
					return err == nil, fmt.Sprintf("run summary not written: %v", err)
				})
				dirs, err := filepath.Glob(filepath.Join(attemptsDir, "*"))
				if err != nil {
					t.Fatal(err)
				}
				if len(dirs) != 1 {
					t.Errorf("cancelled job has %d attempts, want only the failed attempt", len(dirs))
				}
				shown := e.MustRotari("show", "-p", project, "--run-id", runID).Stdout
				if !jobRowHas(shown, job, "cancelled") {
					t.Errorf("job was not recorded as cancelled:\n%s", shown)
				}
			})
		}
	}
}

func projectFinished(check string) bool {
	return strings.Contains(check, "lock=none") && !strings.Contains(check, "state=interrupted") && !strings.Contains(check, "state=running") &&
		!strings.Contains(check, "active_runs=") && !strings.Contains(check, "interrupted_runs=")
}

func runResults(t *testing.T, e *support.Env, run support.ActiveRun) []json.RawMessage {
	t.Helper()
	var shown struct {
		Summary *struct {
			Results []json.RawMessage `json:"results"`
		} `json:"summary"`
	}
	r := e.MustRotari("show", "-p", run.Project, "--run-id", run.RunID, "--json")
	if err := json.Unmarshal([]byte(r.Stdout), &shown); err != nil || shown.Summary == nil {
		t.Fatalf("run %s has no summary: %s", run.RunID, r)
	}
	return shown.Summary.Results
}

func jobAttempts(t *testing.T, e *support.Env, run support.ActiveRun) int {
	t.Helper()
	return strings.Count(e.MustRotari("jobs", "--basedir", e.Base, run.Project, "--format", "%a").Stdout, "-"+run.Jobs[0]+"-")
}

func TestCancelledJobsReadAsCancelled(t *testing.T) {
	covers(t, "CAN-5")
	for _, test := range []struct {
		name string
		// jobFirst cancels the first job alone before the whole run.
		jobFirst bool
	}{{"whole run", false}, {"one job, then the run", true}} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			run := e.StartRun("live", 2, true)
			if test.jobFirst {
				e.MustRotari("cancel", "-p", run.Project, run.Jobs[0])
				support.WaitUntil(t, 30*time.Second, func() (bool, string) {
					return support.JobProcesses(t, e.Root, run.Jobs[0]) == 0, "cancelled job is still running"
				})
			}
			e.MustRotari("cancel", "-p", run.Project, "--wait")

			var summary struct {
				Diagnoses []struct {
					Name string `json:"name"`
				} `json:"diagnoses"`
				Failures []struct {
					Kind string `json:"kind"`
					Jobs []struct {
						ID string `json:"id"`
					} `json:"jobs"`
				} `json:"failures"`
			}
			if err := json.Unmarshal([]byte(e.MustRotari("lineage", "-p", run.Project, "--json", run.RunID).Stdout), &summary); err != nil {
				t.Fatal(err)
			}
			var cancelled []string
			for _, group := range summary.Failures {
				if group.Kind != "cancelled" {
					t.Errorf("failure group %+v, want every stopped job cancelled", group)
				}
				for _, job := range group.Jobs {
					cancelled = append(cancelled, job.ID)
				}
			}
			// Rules did not analyze a cancelled job, so the diagnosis summary
			// does not count it, and the text never prints no_match.
			if len(summary.Diagnoses) != 0 {
				t.Errorf("diagnoses = %+v, want none for cancelled jobs", summary.Diagnoses)
			}
			if text := e.MustRotari("lineage", "-p", run.Project, run.RunID).Stdout; strings.Contains(text, "no_match") {
				t.Errorf("lineage text prints no_match:\n%s", text)
			}
			sort.Strings(cancelled)
			want := append([]string(nil), run.Jobs...)
			sort.Strings(want)
			if strings.Join(cancelled, ",") != strings.Join(want, ",") {
				t.Fatalf("cancelled jobs = %v, want %v", cancelled, want)
			}
			table := e.MustRotari("show", "-p", run.Project, "--run-id", run.RunID, "--filter-failure-kind", "cancelled").Stdout
			for _, job := range run.Jobs {
				if !strings.Contains(table, job) {
					t.Errorf("--filter-failure-kind cancelled does not list %s:\n%s", job, table)
				}
			}
		})
	}
}

// TestCancelledPendingJobNeverStarts cancels a job that waits for another,
// then the job it waits for, and checks that the waiting job never ran and
// records a cancelled result.
func TestCancelledPendingJobNeverStarts(t *testing.T) {
	covers(t, "CAN-6")
	e := support.NewEnv(t)
	marker := filepath.Join(e.Root, "after-ran")
	slow := support.AddedJobID(t, e.MustRotari("add", "-p", "pending", "--job-name", "slow", "--", "sleep", "30"))
	after := support.AddedJobID(t, e.MustRotari("add", "-p", "pending", "--job-name", "after", "--depends-on-finished", "slow", "--", "touch", marker))
	e.MustRotari("run", "-p", "pending", "--async", "--quiet")
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, slow) == 1, "the slow job did not start"
	})
	e.MustRotari("cancel", "-p", "pending", after)
	e.MustRotari("cancel", "-p", "pending", slow)
	e.Rotari("wait", "-p", "pending", "--timeout", "30s")
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the cancelled pending job ran")
	}
	var shown struct {
		Summary struct {
			Results []struct {
				ID    string `json:"id"`
				Error string `json:"error"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "pending", "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	for _, result := range shown.Summary.Results {
		if result.ID == after && !strings.Contains(result.Error, "cancelled") {
			t.Fatalf("the cancelled pending job's result: %+v", result)
		}
	}
}

// TestCancelledQueuedJobEndsWhileItsLaneIsFull checks CAN-6 for a job queued
// behind a full concurrency limit: the cancel is recorded within seconds,
// while the job holding the only slot still runs, not once a slot frees.
func TestCancelledQueuedJobEndsWhileItsLaneIsFull(t *testing.T) {
	covers(t, "CAN-6")
	e := support.NewEnv(t)
	const project = "full-lane"
	long := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "long", "--", "sleep", "300"))
	queued := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "queued", "--", "sleep", "300"))
	e.MustRotari("run", "-p", project, "--async", "--quiet", "--local-concurrency", "1")
	t.Cleanup(func() { _ = e.Rotari("cancel", "-p", project, "--wait") })
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, long) == 1, "the long job did not start"
	})
	e.MustRotari("cancel", "-p", project, queued)
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		out := e.Rotari("show", "-p", project).Stdout
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, queued+" ") && strings.Contains(line, " cancelled ") {
				return true, out
			}
		}
		return false, out
	})
	if support.JobProcesses(t, e.Root, long) != 1 {
		t.Fatal("the long job stopped; the queued job's cancel must not wait for its slot")
	}
	if support.JobProcesses(t, e.Root, queued) != 0 {
		t.Fatal("the cancelled queued job started")
	}
}

// TestAsyncStartHintsWork starts a run with --async and runs the commands
// its message suggests, as printed: the message ends its last line, its
// cancel command names the run and cancels it, and its wait command waits
// for that run.
func TestAsyncStartHintsWork(t *testing.T) {
	covers(t, "CAN-7", "DUR-8")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "hints", "--", "sleep", "30")
	started := e.MustRotari("run", "-p", "hints", "--async").Stdout
	if !strings.HasSuffix(started, "\n") {
		t.Fatalf("the start message does not end its last line: %q", started)
	}
	hint := func(prefix string) []string {
		for _, line := range strings.Split(started, "\n") {
			if fields := strings.Fields(line); len(fields) > 1 && fields[0] == "rotari" && fields[1] == prefix {
				for index := range fields {
					fields[index] = strings.Trim(fields[index], "'")
				}
				return fields[1:]
			}
		}
		t.Fatalf("the start message suggests no rotari %s:\n%s", prefix, started)
		return nil
	}
	cancel, wait := hint("cancel"), hint("wait")
	runID := e.LastRunID("hints")
	assertAsyncDetachedClientLabels(t, e, runID)
	var runStatus struct {
		Lifecycle string `json:"lifecycle"`
		Client    struct {
			Mode  string `json:"mode"`
			State string `json:"state"`
		} `json:"client_status"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", "hints", "--run-id", runID, "--json").Stdout), &runStatus); err != nil {
		t.Fatal(err)
	}
	if runStatus.Lifecycle != "running" || runStatus.Client.Mode != "async" || runStatus.Client.State != "detached" {
		t.Fatalf("async run lifecycle/client = %q/%+v", runStatus.Lifecycle, runStatus.Client)
	}
	if cancel[len(cancel)-1] != runID {
		t.Fatalf("the cancel hint %v does not name run %s", cancel, runID)
	}
	e.MustRotari(cancel...)
	if result := e.Rotari(wait...); !strings.Contains(result.Stdout+result.Stderr, runID) {
		t.Fatalf("the wait hint %v did not wait for run %s: %s", wait, runID, result)
	}
	if check := e.Rotari("check", "hints").Stdout; !projectFinished(check) {
		t.Fatalf("the run did not finish after the hinted cancel and wait: %s", check)
	}
}

func assertAsyncDetachedClientLabels(t *testing.T, e *support.Env, runID string) {
	t.Helper()
	for _, args := range [][]string{
		{"runs", "--project-name", "hints"},
		{"show", "-p", "hints", "--run-id", runID},
	} {
		if out := e.MustRotari(args...).Stdout; !strings.Contains(out, "detached (async)") {
			t.Errorf("%v does not distinguish an async detached run:\n%s", args, out)
		}
	}
	web := e.StartWeb()
	for _, endpoint := range []string{"/api/run?project_name=hints&run_id=" + runID, "/api/project?project_name=hints"} {
		body := e.HTTPGet(web + endpoint).Body
		if !strings.Contains(body, `"client_label":"detached (async)"`) {
			t.Errorf("%s omitted the shared async detached label:\n%s", endpoint, body)
		}
	}
}

// TestWholeRunCancelRecordsCancelledRun checks that a whole-run cancel, from
// the CLI or the Web UI, records the run as cancelled with exit code 1, which
// every view shows, while a run whose jobs were cancelled one by one stays
// failed.
func TestWholeRunCancelRecordsCancelledRun(t *testing.T) {
	covers(t, "CAN-8")
	for _, test := range []struct {
		name   string
		cancel func(e *support.Env, run support.ActiveRun)
		want   string
	}{
		{"whole run, CLI", func(e *support.Env, run support.ActiveRun) { e.MustRotari("cancel", "-p", run.Project) }, "cancelled"},
		{"whole run, Web", func(e *support.Env, run support.ActiveRun) {
			got := e.HTTPPostJSON(e.StartWeb()+"/api/cancel-run", map[string]any{"project_name": run.Project, "run_id": run.RunID})
			if got.Status != 200 {
				t.Fatalf("cancel-run: status %d: %s", got.Status, got.Body)
			}
		}, "cancelled"},
		{"each job", func(e *support.Env, run support.ActiveRun) {
			for _, job := range run.Jobs {
				e.MustRotari("cancel", "-p", run.Project, job)
			}
		}, "failed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			run := e.StartRun("live", 2, true)
			test.cancel(e, run)
			waited := e.Rotari("wait", "-p", run.Project, "--timeout", "30s")
			title := "=== Run " + test.want + " ==="
			if waited.Code != 1 || !strings.Contains(waited.Stdout, title) {
				t.Fatalf("wait = exit %d, want 1 and %q: %s", waited.Code, title, waited)
			}
			var shown struct {
				Lifecycle string `json:"lifecycle"`
				Summary   *struct {
					Status   string `json:"status"`
					ExitCode int    `json:"exit_code"`
				} `json:"summary"`
			}
			if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", run.Project, "--run-id", run.RunID, "--json").Stdout), &shown); err != nil || shown.Summary == nil {
				t.Fatalf("show --json: %v", err)
			}
			if shown.Summary.Status != test.want || shown.Summary.ExitCode != 1 || shown.Lifecycle != test.want {
				t.Errorf("show --json status %q exit %d lifecycle %q, want %s and exit 1", shown.Summary.Status, shown.Summary.ExitCode, shown.Lifecycle, test.want)
			}
			var runs []struct {
				RunID     string `json:"run_id"`
				Lifecycle string `json:"lifecycle"`
			}
			if err := json.Unmarshal([]byte(e.MustRotari("runs", "--basedir", e.Base, run.Project, "--json").Stdout), &runs); err != nil || len(runs) != 1 || runs[0].Lifecycle != test.want {
				t.Errorf("runs --json = %+v, %v; want lifecycle %s", runs, err, test.want)
			}
		})
	}
}

// TestCancelJobWaitReturnsOnceTheJobStopped checks that cancel --wait with a
// job selection returns once each selected job has stopped, not when the
// run finishes, and at once for a job that has not started.
func TestCancelJobWaitReturnsOnceTheJobStopped(t *testing.T) {
	covers(t, "CAN-3")
	e := support.NewEnv(t)
	project := "slow-stop"
	marker := "slow-stop-command"
	slow := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "slow", "--",
		"sh", "-c", ": "+filepath.Join(e.Root, marker, "command")+"; trap 'sleep 2; exit 143' TERM; while true; do sleep 0.1; done"))
	hold := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "hold", "--", "sleep", "300"))
	e.MustRotari("add", "-p", project, "--job-name", "waiting", "--depends-on", "hold", "--", "true")
	e.MustRotari("run", "-p", project, "--async", "--quiet")
	t.Cleanup(func() { _ = e.Rotari("cancel", "-p", project, "--wait") })
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, slow) > 0 && support.JobProcesses(t, e.Root, hold) > 0, "jobs did not start"
	})
	var run struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--run-id", e.LastRunID(project), "--json").Stdout), &run); err != nil || run.RunID == "" {
		t.Fatalf("show --json has no run ID: %v", err)
	}

	started := time.Now()
	r := e.Rotari("cancel", "-p", project, slow, "--wait")
	if r.Code != 0 || !strings.Contains(r.Stdout, "Cancellation complete") {
		t.Fatalf("cancel JOB --wait = %s", r)
	}
	if elapsed := time.Since(started); elapsed < 1500*time.Millisecond {
		t.Errorf("cancel --wait returned after %s, before the job could stop", elapsed)
	}
	if alive := support.JobProcesses(t, e.Root, marker) + support.JobProcesses(t, e.Root, slow); alive != 0 {
		t.Errorf("cancel --wait returned while %d process(es) of the job still ran", alive)
	}
	if shown := e.MustRotari("show", "-p", project, "--run-id", run.RunID).Stdout; !jobRowHas(shown, slow, "cancelled") {
		t.Errorf("slow job is not recorded as cancelled once cancel --wait returned:\n%s", shown)
	}
	if support.JobProcesses(t, e.Root, hold) == 0 {
		t.Errorf("cancelling one job stopped the rest of the run")
	}

	started = time.Now()
	if r := e.Rotari("cancel", "-p", project, "--job-name", "waiting", "--wait", "--yes"); r.Code != 0 {
		t.Fatalf("cancel --job-name waiting --wait = %s", r)
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Errorf("cancel --wait of a pending job waited %s for its dependency", elapsed)
	}
}

func jobRowHas(table, jobID, label string) bool {
	for _, line := range strings.Split(table, "\n") {
		if strings.HasPrefix(line, jobID+" ") && strings.Contains(line, " "+label+" ") {
			return true
		}
	}
	return false
}

// TestCancelledJobsStopBeforeTheyAreRecorded checks that a job a cancel
// stops is recorded cancelled only after its command has exited, so a
// whole-run cancel --wait returns with no process of it left even when the
// command cleans up on SIGTERM.
func TestCancelledJobsStopBeforeTheyAreRecorded(t *testing.T) {
	covers(t, "CAN-1")
	e := support.NewEnv(t)
	project := "cleanup"
	// The command names a path under the test root and a marker, so
	// JobProcesses counts the command itself, not only its wrapper.
	marker := "cleanup-command"
	slow := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "slow", "--",
		"sh", "-c", ": "+filepath.Join(e.Root, marker, "command")+"; trap 'sleep 2; exit 143' TERM; while true; do sleep 0.1; done"))
	e.MustRotari("run", "-p", project, "--async", "--quiet")
	t.Cleanup(func() { _ = e.Rotari("cancel", "-p", project, "--wait") })
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, marker) > 0, "slow job did not start"
	})
	if r := e.Rotari("cancel", "-p", project, "--wait"); r.Code != 0 {
		t.Fatalf("cancel --wait = %s", r)
	}
	if alive := support.JobProcesses(t, e.Root, marker) + support.JobProcesses(t, e.Root, slow); alive != 0 {
		t.Errorf("cancel --wait returned while %d process(es) of the cancelled job still ran", alive)
	}
	if shown := e.MustRotari("show", "-p", project).Stdout; !jobRowHas(shown, slow, "cancelled") {
		t.Errorf("the job is not recorded cancelled:\n%s", shown)
	}
}

// TestCancelSelectsAJobWaitingOutItsRetryDelay checks that a job whose
// failed attempt waits out its retry delay is unfinished and pending for a
// cancel selection, as the run will run it again: selecting it by name or by
// --filter-state pending cancels it, and the run does not retry it. The run
// takes the cancel within seconds, not when the ten-minute delay ends, as it
// does a whole-run cancel.
func TestCancelSelectsAJobWaitingOutItsRetryDelay(t *testing.T) {
	covers(t, "CAN-1", "CAN-4")
	for name, selection := range map[string][]string{
		"job name":      {"--job-name", "flaky"},
		"pending state": {"--filter-state", "pending"},
		"whole run":     nil,
	} {
		t.Run(name, func(t *testing.T) {
			e := support.NewEnv(t)
			project := "cancel-retry-selection"
			job := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "flaky",
				"--retry", "1", "--retry-delay", "10m", "--", "sh", "-c", "exit 3"))
			e.MustRotari("run", "-p", project, "--async", "--quiet")
			runID := e.LastRunID(project)
			attemptsDir := filepath.Join(e.Base, "projects", project, "runs", runID, job, "attempts")
			support.WaitUntil(t, 30*time.Second, func() (bool, string) {
				done, err := filepath.Glob(filepath.Join(attemptsDir, "*", "finished_at"))
				if err != nil {
					return false, err.Error()
				}
				return len(done) == 1, fmt.Sprintf("finished attempts = %d, want the first failed attempt", len(done))
			})

			if got := e.Rotari(append([]string{"cancel", "-p", project, "--yes"}, selection...)...); got.Code != 0 || (selection != nil && !strings.Contains(got.Stdout, "Jobs: 1\n")) {
				t.Fatalf("cancel %v during the retry delay = %s, want it to cancel %s", selection, got, job)
			}
			support.WaitUntil(t, 30*time.Second, func() (bool, string) {
				_, err := os.Stat(filepath.Join(e.Base, "projects", project, "runs", runID, "summary.json"))
				return err == nil, fmt.Sprintf("run summary not written: %v", err)
			})
			attempts, err := filepath.Glob(filepath.Join(attemptsDir, "*"))
			if err != nil {
				t.Fatal(err)
			}
			if len(attempts) != 1 {
				t.Errorf("attempts = %v, want only the first: the cancel should have stopped the retry", attempts)
			}
			if shown := e.MustRotari("show", "-p", project, "-r", runID, "-j", job).Stdout; !strings.Contains(shown, "Execution state: cancelled") {
				t.Errorf("show -j does not report the job as cancelled:\n%s", shown)
			}
		})
	}
}

// TestWholeRunCancelPassesAJobTheSchedulerForgot cancels a run in which a
// Slurm job waits out its retry delay after a failed attempt the scheduler no
// longer knows, so scancel would fail: the cancel succeeds, and the local
// jobs beside it stop.
func TestWholeRunCancelPassesAJobTheSchedulerForgot(t *testing.T) {
	covers(t, "CAN-1")
	dir := t.TempDir()
	bin := writeFakeSlurm(t, dir, "#!/bin/sh\n", "#!/bin/sh\necho 'FAILED|3:0'\n")
	if err := os.WriteFile(filepath.Join(bin, "scancel"), []byte("#!/bin/sh\necho \"scancel: error: Kill job error on job id $1: Invalid job id specified\" >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	e := support.NewEnv(t).WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	const project = "cancel-forgotten"
	flaky := support.AddedJobID(t, e.MustRotari("add", "-p", project, "-e", "slurm", "--job-name", "flaky",
		"--retry", "1", "--retry-delay", "10m", "--", "sh", "-c", "exit 3"))
	var long []string
	for range 4 {
		long = append(long, support.AddedJobID(t, e.MustRotari("add", "-p", project, "-e", "local", "--", "sleep", "300")))
	}
	e.MustRotari("run", "-p", project, "--async", "--quiet")
	t.Cleanup(func() { _ = e.Rotari(append([]string{"cancel", "-p", project, "--yes"}, long...)...) })
	runDir := filepath.Join(e.Base, "projects", project, "runs", e.LastRunID(project))
	support.WaitUntil(t, 60*time.Second, func() (bool, string) {
		found, err := filepath.Glob(filepath.Join(runDir, flaky, "attempts", "*", "status.json"))
		if err != nil || len(found) != 1 {
			return false, fmt.Sprintf("the Slurm job's first attempt has not ended: %v, %v", found, err)
		}
		if status, err := os.ReadFile(found[0]); err != nil || !strings.Contains(string(status), `"failed"`) {
			return false, fmt.Sprintf("the Slurm job's first attempt has not failed: %s, %v", status, err)
		}
		for _, id := range long {
			if support.JobProcesses(t, e.Base, id) == 0 {
				return false, "local job " + id + " is not running"
			}
		}
		return true, ""
	})
	if got := e.Rotari("cancel", "-p", project, "--yes"); got.Code != 0 {
		t.Fatalf("cancel during the retry delay: %s", got)
	}
	support.WaitUntil(t, 60*time.Second, func() (bool, string) {
		_, err := os.Stat(filepath.Join(runDir, "summary.json"))
		return err == nil, fmt.Sprintf("run summary not written: %v", err)
	})
	for _, id := range long {
		if count := support.JobProcesses(t, e.Base, id); count != 0 {
			t.Errorf("local job %s still has %d processes", id, count)
		}
	}
	if attempts, err := filepath.Glob(filepath.Join(runDir, flaky, "attempts", "*")); err != nil || len(attempts) != 1 {
		t.Errorf("attempts of the Slurm job = %v, %v; want no retry", attempts, err)
	}
}
