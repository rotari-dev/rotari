package lifecycle

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

type gatedRun struct {
	id, job, gate string
}

func startGatedRun(t *testing.T, e *support.Env, project, name string) gatedRun {
	t.Helper()
	run := gatedRun{gate: filepath.Join(e.Root, name+".release")}
	run.job = support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", name, "--",
		"sh", "-c", `until test -f "$1"; do sleep 0.05; done`, "gate", run.gate))
	e.MustRotari("run", "-p", project, "--async", "--quiet")
	run.id = e.LastRunID(project)
	t.Cleanup(func() {
		releaseGatedRun(t, run)
		e.Rotari("wait", "--run-id", run.id, "--timeout", "15s", "--quiet")
	})
	return run
}

func TestCompetingStartsConsumeTheQueueOnce(t *testing.T) {
	covers(t, "CORE-3", "CORE-5")
	e := support.NewEnv(t)
	run := gatedRun{gate: filepath.Join(e.Root, "release")}
	run.job = support.AddedJobID(t, e.MustRotari("add", "-p", "race", "--", "sh", "-c",
		`until test -f "$1"; do sleep 0.05; done`, "gate", run.gate))
	t.Cleanup(func() {
		releaseGatedRun(t, run)
		e.Rotari("wait", "-p", "race", "--timeout", "15s", "--quiet")
	})
	type outcome struct {
		output []byte
		err    error
	}
	start := make(chan struct{})
	results := make(chan outcome, 4)
	for range 4 {
		command := e.Command("run", "-p", "race", "--async", "--quiet")
		go func() {
			<-start
			output, err := command.CombinedOutput()
			results <- outcome{output, err}
		}()
	}
	close(start)
	succeeded := 0
	for range 4 {
		result := <-results
		if result.err == nil {
			succeeded++
		} else if !strings.Contains(string(result.output), "has no queued commands") {
			t.Errorf("competing start failed for an unexpected reason: %s, %v", result.output, result.err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("%d starts consumed one queue, want 1", succeeded)
	}
	run.id = e.LastRunID("race")
	view := concurrentRunState(t, e, run.id)
	if len(view.Jobs) != 1 || view.Jobs[0].Job.ID != run.job || view.Lifecycle != "running" {
		t.Fatalf("accepted run = %+v", view)
	}
	runs, err := os.ReadDir(filepath.Join(e.Base, "projects", "race", "runs"))
	if err != nil || len(runs) != 1 {
		t.Fatalf("rejected starts left history: %v, %v", runs, err)
	}
}

func TestAsyncRetryWithSameRevisionReturnsAcceptedRun(t *testing.T) {
	covers(t, "RUN-49")
	e := support.NewEnv(t)
	const project = "idempotent-retry"
	marker := filepath.Join(e.Root, "retry-success")
	e.MustRotari("add", "-p", project, "--job-name", "retry", "--", "test", "-f", marker)
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("initial run unexpectedly succeeded: %s", result)
	}
	sourceRunID := e.LastRunID(project)
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	preview := e.MustRotari("retry", "-p", project, "--dry-run", "--json")
	var planned struct {
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal([]byte(preview.Stdout), &planned); err != nil || planned.Revision == "" {
		t.Fatalf("decode retry preview revision: %v\n%s", err, preview.Stdout)
	}

	args := []string{"retry", "-p", project, "--async", "--quiet", "--json", "--if-revision", planned.Revision}
	first := e.MustRotari(args...)
	var firstStart struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(first.Stdout), &firstStart); err != nil {
		t.Fatalf("decode first start: %v\n%s", err, first.Stdout)
	}
	e.MustRotari("wait", "-p", project, "--run-id", firstStart.RunID, "--quiet")
	second := e.Rotari(args...)
	var secondStart struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(second.Stdout), &secondStart); second.Code != 0 || err != nil {
		t.Fatalf("same start request was not idempotent: code=%d err=%v stdout=%s stderr=%s",
			second.Code, err, second.Stdout, second.Stderr)
	}
	if firstStart.RunID == "" || secondStart.RunID != firstStart.RunID {
		t.Fatalf("repeated start IDs = %q and %q, want the same accepted run", firstStart.RunID, secondStart.RunID)
	}

	different := e.Rotari(append(args, "--note", "different request")...)
	if different.Code == 0 || !strings.Contains(different.Stderr, "already accepted") {
		t.Fatalf("same revision with different inputs = %s, want a clear refusal", different)
	}
	runs, err := os.ReadDir(filepath.Join(e.Base, "projects", project, "runs"))
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs after repeated request = %d, %v; want source plus one retry", len(runs), err)
	}
	if firstStart.RunID == sourceRunID {
		t.Fatalf("retry reused source run ID %s", sourceRunID)
	}
}

func TestGuardedStartSurvivesLostSchedulerReply(t *testing.T) {
	covers(t, "RUN-49", "ADOPT-5")
	e := support.NewEnv(t)
	const project = "lost-reply"
	gate := filepath.Join(e.Root, "release")
	submitted := filepath.Join(e.Root, "submitted")
	useFakeSlurm(t, e, gate, submitted)
	// Slurm has accepted the job but the coordinator has no native ID yet.
	writeConfigFile(t, filepath.Join(e.Root, "scheduler-bin", "sbatch"), `#!/bin/sh
: > "`+submitted+`/$$"
for i in $(seq 1 300); do
    test -e "`+gate+`" && break
    sleep 0.1
done
echo $$
`)
	t.Cleanup(func() { releaseGatedRun(t, gatedRun{gate: gate}) })
	e.MustRotari("add", "-p", project, "-e", "slurm", "--", "true")
	var preview struct{ Revision string }
	if err := json.Unmarshal([]byte(e.MustRotari("run", "-p", project, "--dry-run", "--json").Stdout), &preview); err != nil || preview.Revision == "" {
		t.Fatalf("missing start revision: %v", err)
	}
	args := []string{"run", "-p", project, "--async", "--json", "--if-revision", preview.Revision}
	first, second := e.Command(args...), e.Command(args...)
	var out, stderr bytes.Buffer
	first.Stderr, second.Stdout, second.Stderr = &stderr, &out, &out
	if err := first.Start(); err != nil {
		t.Fatal(err)
	}
	// Discard the first acceptance reply. A second client must find the run.
	secondErr := second.Run()
	if err := first.Wait(); err != nil || secondErr != nil {
		t.Fatalf("competing clients: %v %v: %s %s", err, secondErr, stderr.String(), out.String())
	}
	runID := e.LastRunID(project)
	if !strings.Contains(out.String(), runID) {
		t.Fatalf("second client did not find %s: %s", runID, out.String())
	}
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		entries, err := os.ReadDir(submitted)
		return err == nil && len(entries) == 1, "expected one scheduler submission"
	})
	support.KillSupervisors(t, e.Root)
	releaseGatedRun(t, gatedRun{gate: gate})
	support.WaitForInterrupted(t, e, project)
	var recovery struct {
		Allowed bool   `json:"allowed"`
		Refusal string `json:"refusal_code"`
	}
	result := e.MustRotari("continue", "-r", runID, "--dry-run", "--json")
	if err := json.Unmarshal([]byte(result.Stdout), &recovery); err != nil || recovery.Allowed || recovery.Refusal != "execution_uncertain" {
		t.Fatalf("takeover without a native ID: %v %s", err, result)
	}
	if result := e.Rotari("continue", "-r", runID, "--async"); result.Code == 0 {
		t.Fatalf("uncertain takeover succeeded: %s", result)
	}
	if replay := e.MustRotari(args...); !strings.Contains(replay.Stdout, runID) {
		t.Fatalf("interrupted replay did not find %s: %s", runID, replay)
	}
	if entries, err := os.ReadDir(submitted); err != nil || len(entries) != 1 {
		t.Fatalf("scheduler submissions after handoff: %v, %v", entries, err)
	}
}

func TestConcurrentSavedJobsKeepControlRunScoped(t *testing.T) {
	covers(t, "CORE-5", "RES-18", "CAN-10", "CAN-11", "RUN-52")
	for _, test := range []struct {
		name    string
		addArgs []string
		web     bool
	}{
		{name: "plain"},
		{name: "array", addArgs: []string{"--array", "1-2"}},
		{name: "matrix", addArgs: []string{"--matrix", "SEED=1,2"}, web: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			const project = "shared"
			gate := gatedRun{gate: filepath.Join(e.Root, "release")}
			releaseGatedRun(t, gate)
			args := append([]string{"add", "-p", project}, test.addArgs...)
			e.MustRotari(append(args, "--", "sh", "-c", `until test -f "$1"; do sleep 0.05; done`, "gate", gate.gate)...)
			e.MustRotari("run", "-p", project, "--quiet")
			source := e.LastRunID(project)
			if err := os.Remove(gate.gate); err != nil {
				t.Fatal(err)
			}
			var runs []string
			t.Cleanup(func() {
				releaseGatedRun(t, gate)
				for _, id := range runs {
					e.Rotari("wait", "--run-id", id, "--timeout", "15s", "--quiet")
				}
			})
			for range 2 {
				start := e.MustRotari("run", "-p", project, "--run-id", source, "--async", "--quiet", "--local-concurrency", "4")
				runs = append(runs, e.LastRunID(project))
				if len(runs) == 2 && (!strings.Contains(start.Stderr, runs[0]) || !strings.Contains(start.Stderr, source)) {
					t.Fatalf("second start did not warn about rerunning jobs from %s in %s: %s", source, runs[0], start)
				}
			}
			job := concurrentRunState(t, e, runs[0]).Jobs[0].Job.ID
			attempts := func(runID string) int {
				found, err := filepath.Glob(filepath.Join(e.Base, "projects", project, "runs", runID, "*", "attempts", "*"))
				if err != nil {
					t.Fatal(err)
				}
				return len(found)
			}
			want := 1
			if test.name != "plain" {
				want = 2
			}
			support.WaitUntil(t, 10*time.Second, func() (bool, string) {
				return attempts(runs[0]) == want && attempts(runs[1]) == want, "replayed jobs have not started in both runs"
			})
			for _, args := range [][]string{
				{"show", "-p", project, "--job-id", job, "--json"},
				{"cancel", "-p", project, job, "--yes"},
				{"resubmit", "-p", project, job, "--cancel"},
			} {
				result := e.Rotari(args...)
				if result.Code == 0 || !strings.Contains(result.Stderr, runs[0]) || !strings.Contains(result.Stderr, runs[1]) {
					t.Errorf("ambiguous job did not name both runs: %s", result)
				}
			}
			if test.web {
				result := e.HTTPPostJSON(e.StartWeb()+"/api/resubmit", map[string]any{
					"project_name": project, "run_id": runs[0], "job_ids": []string{job}, "cancel": true,
				})
				if result.Status != 200 {
					t.Fatalf("targeted Web resubmit: %d %s", result.Status, result.Body)
				}
			} else if test.name == "plain" {
				e.MustRotari("resubmit", "-r", runs[0], "-j", job, "--cancel")
			} else {
				e.MustRotari("resubmit", runs[0], job, "--cancel")
			}
			support.WaitUntil(t, 10*time.Second, func() (bool, string) {
				return attempts(runs[0]) > want, "targeted run has not resubmitted"
			})
			e.MustRotari("cancel", runs[0], "--yes", "--wait")
			if state := e.RunLifecycle(project, runs[1]); state != "running" || attempts(runs[1]) != want {
				t.Fatalf("control changed its sibling: lifecycle=%s attempts=%d", state, attempts(runs[1]))
			}
			releaseGatedRun(t, gate)
			e.MustRotari("wait", "--run-id", runs[1], "--quiet", "--timeout", "15s")
		})
	}
}

func releaseGatedRun(t *testing.T, run gatedRun) {
	t.Helper()
	if err := os.WriteFile(run.gate, nil, 0o600); err != nil {
		t.Error(err)
	}
}

type concurrentRunView struct {
	RunID     string `json:"run_id"`
	Lifecycle string `json:"lifecycle"`
	Client    struct {
		State string `json:"state"`
	} `json:"client_status"`
	Jobs []struct {
		Job struct {
			ID string `json:"id"`
		} `json:"job"`
	} `json:"jobs"`
}

func concurrentRunState(t *testing.T, e *support.Env, runID string) concurrentRunView {
	t.Helper()
	result := e.MustRotari("show", "--run-id", runID, "--json")
	var view concurrentRunView
	if err := json.Unmarshal([]byte(result.Stdout), &view); err != nil || view.RunID != runID {
		t.Fatalf("exact run view: %s, %v", result, err)
	}
	return view
}

func TestConcurrentProjectRunLifecyclesAndWaitSnapshot(t *testing.T) {
	covers(t, "CORE-3", "CORE-4", "CORE-5", "RES-16", "CLI-12", "CLI-19", "CLI-32")
	for _, test := range []struct {
		name      string
		first     int
		interrupt bool
	}{
		{"older-finishes-first", 0, false},
		{"newer-finishes-first", 1, false},
		{"interrupt-selected-set", 0, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			t.Cleanup(func() { support.KillStrays(t, e.Root) })
			const project = "shared"
			runs := []gatedRun{startGatedRun(t, e, project, "first"), startGatedRun(t, e, project, "second")}
			next := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--", "true"))
			var check struct {
				State           string   `json:"state"`
				Runnable        bool     `json:"runnable"`
				ActiveRuns      []string `json:"active_runs"`
				InterruptedRuns []string `json:"interrupted_runs"`
			}
			result := e.MustRotari("check", project, "--json")
			if err := json.Unmarshal([]byte(result.Stdout), &check); err != nil || !check.Runnable ||
				check.State != "ready" || len(check.ActiveRuns) != 2 || len(check.InterruptedRuns) != 0 {
				t.Fatalf("readiness beside active runs: %s, %v", result, err)
			}
			for _, run := range runs {
				view := concurrentRunState(t, e, run.id)
				if view.Lifecycle != "running" || len(view.Jobs) != 1 || view.Jobs[0].Job.ID != run.job {
					t.Fatalf("a sibling changed run membership: %+v", view)
				}
			}
			var shown struct {
				Runs      []concurrentRunView `json:"runs"`
				NextQueue struct {
					Commands []struct {
						ID string `json:"id"`
					} `json:"commands"`
				} `json:"next_queue"`
			}
			result = e.MustRotari("show", "-p", project, "--json")
			if err := json.Unmarshal([]byte(result.Stdout), &shown); err != nil || len(shown.Runs) != 2 ||
				len(shown.NextQueue.Commands) != 1 || shown.NextQueue.Commands[0].ID != next {
				t.Fatalf("project view omitted runs or next queue: %s, %v", result, err)
			}
			web := e.StartWeb()
			response := e.HTTPGet(web + "/api/project?project_name=" + project)
			var projected struct {
				ActiveRuns []struct {
					RunID string `json:"run_id"`
				} `json:"active_runs"`
				RunningRunID string `json:"running_run_id"`
			}
			if response.Status != 200 || json.Unmarshal([]byte(response.Body), &projected) != nil ||
				len(projected.ActiveRuns) != 2 || projected.RunningRunID != "" {
				t.Fatalf("Web project selected an arbitrary owner: %+v", response)
			}

			wait := e.Command("wait", project, "--json", "--timeout", "20s")
			var stdout, stderr bytes.Buffer
			wait.Stdout, wait.Stderr = &stdout, &stderr
			if err := wait.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- wait.Wait() }()
			waitFinished := false
			t.Cleanup(func() {
				if !waitFinished {
					_ = wait.Process.Kill()
					<-done
				}
			})
			support.WaitUntil(t, 10*time.Second, func() (bool, string) {
				for _, run := range runs {
					if view := concurrentRunState(t, e, run.id); view.Client.State != "attached" {
						return false, fmt.Sprintf("wait has not attached to %s: %+v", run.id, view.Client)
					}
				}
				return true, ""
			})
			later := startGatedRun(t, e, project, "later")
			if test.interrupt {
				if err := wait.Process.Signal(os.Interrupt); err != nil {
					t.Fatal(err)
				}
			} else {
				first, remaining := runs[test.first], runs[1-test.first]
				releaseGatedRun(t, first)
				e.MustRotari("wait", "--run-id", first.id, "--quiet", "--timeout", "10s")
				if view := concurrentRunState(t, e, remaining.id); view.Lifecycle != "running" {
					t.Fatalf("first completion changed its sibling: %+v", view)
				}
				releaseGatedRun(t, remaining)
			}
			select {
			case err := <-done:
				waitFinished = true
				if test.interrupt {
					var exit *exec.ExitError
					if !errors.As(err, &exit) || exit.ExitCode() != 130 {
						t.Fatalf("interrupted wait = %v; stdout %s; stderr %s", err, &stdout, &stderr)
					}
				} else if err != nil {
					t.Fatalf("wait = %v; stdout %s; stderr %s", err, &stdout, &stderr)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("project wait joined a later start")
			}
			if view := concurrentRunState(t, e, later.id); view.Lifecycle != "running" {
				t.Fatalf("wait completion/cancellation affected a later run: %+v", view)
			}
			if test.interrupt {
				for _, run := range runs {
					support.WaitUntil(t, 10*time.Second, func() (bool, string) {
						view := concurrentRunState(t, e, run.id)
						return view.Lifecycle == "cancelled", fmt.Sprintf("selected run was not cancelled: %+v", view)
					})
				}
				return
			}
			var waited []string
			decoder := json.NewDecoder(&stdout)
			for {
				var summary struct {
					RunID string `json:"run_id"`
				}
				if err := decoder.Decode(&summary); err == io.EOF {
					break
				} else if err != nil {
					t.Fatal(err)
				}
				waited = append(waited, summary.RunID)
			}
			slices.Sort(waited)
			want := []string{runs[0].id, runs[1].id}
			slices.Sort(want)
			if !slices.Equal(waited, want) {
				t.Fatalf("project wait returned %q, want %q", waited, want)
			}
			var meta struct {
				LastRunID string `json:"last_run_id"`
			}
			data, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "meta.json"))
			if err != nil || json.Unmarshal(data, &meta) != nil || meta.LastRunID != later.id {
				t.Fatalf("completion replaced latest-started run: %s, %v", data, err)
			}
			exported := e.MustRotari("export", "-p", project)
			if !strings.Contains(exported.Stdout, runs[1].id) || strings.Contains(exported.Stdout, later.id) {
				t.Fatalf("export did not select the newest-started settled run: %s", exported)
			}
			copied := e.MustRotari("copy", "-p", project)
			if !strings.Contains(copied.Stdout, runs[1].id) {
				t.Fatalf("copy did not select the newest-started settled run: %s", copied)
			}
			exported = e.MustRotari("export", "-p", project, "--format", "json")
			var queueManifest struct {
				Source *json.RawMessage  `json:"source"`
				Jobs   []json.RawMessage `json:"jobs"`
			}
			if err := json.Unmarshal([]byte(exported.Stdout), &queueManifest); err != nil ||
				queueManifest.Source != nil || len(queueManifest.Jobs) != 1 {
				t.Fatalf("queue export beside an active run lost queue priority: %s, %v", exported, err)
			}
			e.MustRotari("reset", project)
			e.MustRotari("run", "-p", project, "--success", "--quiet")
			result = e.MustRotari("show", "-p", project, "--run-id", "latest", "--json")
			var repeated concurrentRunView
			if err := json.Unmarshal([]byte(result.Stdout), &repeated); err != nil ||
				len(repeated.Jobs) != 1 || repeated.Jobs[0].Job.ID != runs[1].job {
				t.Fatalf("default source was not the newest-started settled run: %s, %v", result, err)
			}
		})
	}
}

func TestInterruptedRunBesideIndependentWork(t *testing.T) {
	covers(t, "CORE-5", "SAFE-3", "SAFE-4")
	e := support.NewEnv(t)
	t.Cleanup(func() { support.KillStrays(t, e.Root) })
	const project = "shared"
	interrupted := startGatedRun(t, e, project, "interrupted")
	live := startGatedRun(t, e, project, "live")
	projectDir := filepath.Join(e.Base, "projects", project)
	lockPath := filepath.Join(projectDir, "run-locks", interrupted.id)
	data, err := os.ReadFile(lockPath)
	var lock struct {
		PID int `json:"pid"`
	}
	if err != nil || json.Unmarshal(data, &lock) != nil || lock.PID <= 0 {
		t.Fatalf("run ownership: %s, %v", data, err)
	}
	args, alive, err := support.ProcessArgs(lock.PID)
	if err != nil || !alive || !strings.Contains(strings.Join(args, " "), e.Root) {
		t.Fatalf("not the fixture's supervisor: %q, alive=%v, %v", args, alive, err)
	}
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, interrupted.job) > 0, "orphan fixture job has not started"
	})
	coordinator, err := os.FindProcess(lock.PID)
	if err != nil {
		t.Fatal(err)
	}
	if err := coordinator.Kill(); err != nil {
		t.Fatal(err)
	}
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		view := concurrentRunState(t, e, interrupted.id)
		return view.Lifecycle == "interrupted", fmt.Sprintf("run lifecycle = %s", view.Lifecycle)
	})
	for _, options := range [][]string{{"--quiet"}, {"--quiet", "--async"}, {"--json"}, {"--json", "--async"}} {
		e.MustRotari("add", "-p", project, "--", "true")
		args := append([]string{"run", "-p", project}, options...)
		started := e.MustRotari(args...)
		if !strings.Contains(started.Stderr, "rotari continue --project-name 'shared' --run-id "+interrupted.id+" --dry-run") || !strings.Contains(started.Stderr, "may still") {
			t.Fatalf("new run omitted the unresolved-run warning: %s", started)
		}
		if slices.Contains(options, "--json") && !json.Valid([]byte(started.Stdout)) {
			t.Fatalf("startup warning corrupted machine output: %s", started)
		}
		e.MustRotari("wait", "-p", project, "--run-id", e.LastRunID(project), "--quiet", "--timeout", "10s")
	}
	if view := concurrentRunState(t, e, interrupted.id); view.Lifecycle != "interrupted" {
		t.Fatalf("starting unrelated work recovered the interrupted run: %+v", view)
	}
	for _, args := range [][]string{
		{"run", "-p", project, "--run-id", interrupted.id, "--dry-run"},
		{"retry", "-p", project, "--run-id", interrupted.id, "--dry-run"},
		{"copy", "-p", project, "--run-id", interrupted.id},
		{"export", interrupted.id, filepath.Join(e.Root, "unresolved.yaml")},
	} {
		result := e.Rotari(args...)
		if result.Code == 0 || !strings.Contains(result.Stderr, "interrupted") {
			t.Errorf("unsettled source was accepted: %s", result)
		}
	}
	e.MustRotari("add", "-p", project, "--", "true")
	queueBefore, err := os.ReadFile(filepath.Join(projectDir, "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	liveLockPath := filepath.Join(projectDir, "run-locks", live.id)
	liveBefore, err := os.ReadFile(liveLockPath)
	if err != nil {
		t.Fatal(err)
	}
	if result := e.Rotari("unlock", project); result.Code == 0 ||
		!strings.Contains(result.Stderr, interrupted.id) || !strings.Contains(result.Stderr, live.id) {
		t.Fatalf("recovery without a run ID did not list both unsettled candidates: %s", result)
	}
	releaseGatedRun(t, interrupted)
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		result := e.Rotari("show", "--run-id", interrupted.id, "--job-id", interrupted.job, "--json")
		var shown struct {
			Jobs []struct {
				Result *struct {
					ExitCode int `json:"exit_code"`
				} `json:"result"`
			} `json:"jobs"`
		}
		err := json.Unmarshal([]byte(result.Stdout), &shown)
		return result.Code == 0 && err == nil && len(shown.Jobs) == 1 && shown.Jobs[0].Result != nil &&
			shown.Jobs[0].Result.ExitCode == 0, "orphan job has not finished: " + result.String()
	})
	e.MustRotari("unlock", project, "--run-id", interrupted.id)
	e.MustRotari("run", "-p", project, "--run-id", interrupted.id, "--dry-run")
	if after, err := os.ReadFile(filepath.Join(projectDir, "queue.json")); err != nil || !bytes.Equal(after, queueBefore) {
		t.Fatalf("targeted recovery changed the next queue: %s, %v", after, err)
	}
	if after, err := os.ReadFile(liveLockPath); err != nil || !bytes.Equal(after, liveBefore) {
		t.Fatalf("targeted recovery changed sibling ownership: %s, %v", after, err)
	}
	if view := concurrentRunState(t, e, live.id); view.Lifecycle != "running" {
		t.Fatalf("targeted recovery ended its sibling: %+v", view)
	}
}

// TestSiblingRunsLeaveARunPreviewValid previews a run of a project while a
// sibling run is active, lets the sibling end, and starts the previewed run
// with its revision: another run's start or end does not change what the
// preview would run, so the start is accepted, and so is the real run of a
// --smoke --then-run whose trial outlasts a sibling. An edit of the queue
// still invalidates a run preview, and a run still invalidates an edit's
// preview.
func TestSiblingRunsLeaveARunPreviewValid(t *testing.T) {
	covers(t, "CORE-5", "CLI-7")
	e := support.NewEnv(t)
	const project = "siblings"
	sibling := startGatedRun(t, e, project, "sibling")
	support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "next", "--", "true"))
	revision := revisionLine(t, e.MustRotari("run", "-p", project, "--dry-run"))
	releaseGatedRun(t, sibling)
	e.MustRotari("wait", "--run-id", sibling.id, "--timeout", "15s", "--quiet")
	if started := e.RotariRun("run", "-p", project, "--if-revision", revision, "--quiet"); started.Code != 0 {
		t.Fatalf("a run previewed while a sibling ran, started after the sibling ended: %s", started)
	}

	// A queue edit between the preview and the start still refuses it.
	e.MustRotari("add", "-p", project, "--job-name", "edited", "--", "true")
	stale := revisionLine(t, e.MustRotari("run", "-p", project, "--dry-run"))
	e.MustRotari("add", "-p", project, "--job-name", "added", "--", "true")
	if refused := e.Rotari("run", "-p", project, "--if-revision", stale, "--quiet"); refused.Code == 0 || !strings.Contains(refused.Stderr, "changed since the planned revision") {
		t.Fatalf("a run whose queue changed after its preview = %s, want refused", refused)
	}
	e.MustRotari("run", "-p", project, "--quiet")

	// An edit's preview still guards the project's run history.
	last := e.LastRunID(project)
	deletion := revisionLine(t, e.MustRotari("delete", "-p", project, "-r", last, "--dry-run"))
	e.MustRotari("add", "-p", project, "--job-name", "more", "--", "true")
	e.MustRotari("run", "-p", project, "--quiet")
	if refused := e.Rotari("delete", "-p", project, "-r", last, "--if-revision", deletion); refused.Code == 0 || !strings.Contains(refused.Stderr, "project changed since the planned revision") {
		t.Fatalf("delete after another run = %s, want refused", refused)
	}

	// The real run of a smoke run starts although a sibling ended during
	// the trial.
	sibling = startGatedRun(t, e, project, "smoke-sibling")
	trialStarted := filepath.Join(e.Root, "trial.started")
	trialGate := filepath.Join(e.Root, "trial.release")
	e.MustRotari("add", "-p", project, "--job-name", "tried", "--",
		"sh", "-c", `touch "$1"; until test -f "$2"; do sleep 0.05; done`, "trial", trialStarted, trialGate)
	smoke := e.Command("run", "-p", project, "--smoke", "--then-run")
	type outcome struct {
		output []byte
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		output, err := smoke.CombinedOutput()
		done <- outcome{output, err}
	}()
	t.Cleanup(func() {
		_ = os.WriteFile(trialGate, nil, 0o600)
	})
	deadline := time.Now().Add(30 * time.Second)
	for {
		if _, err := os.Stat(trialStarted); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the smoke run's trial job did not start")
		}
		time.Sleep(50 * time.Millisecond)
	}
	releaseGatedRun(t, sibling)
	e.MustRotari("wait", "--run-id", sibling.id, "--timeout", "15s", "--quiet")
	if err := os.WriteFile(trialGate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	result := <-done
	if result.err != nil || !strings.Contains(string(result.output), "Real run: ") || strings.Contains(string(result.output), "not started") {
		t.Fatalf("smoke --then-run beside a sibling that ended: %v\n%s", result.err, result.output)
	}
}

func revisionLine(t *testing.T, result support.Result) string {
	t.Helper()
	for _, line := range strings.Split(result.Stdout, "\n") {
		if revision, ok := strings.CutPrefix(line, "revision="); ok {
			return revision
		}
	}
	t.Fatalf("no revision line: %s", result)
	return ""
}

// TestFreshPreviewOfAnAcceptedPlanIsANewRequest starts a retry of a saved
// run, which leaves the queue alone, with an async guarded start. A fresh
// preview of the same retry then reports another revision, which starts
// another run, while the accepted revision still replays its own run and
// a synchronous start with it is refused.
func TestFreshPreviewOfAnAcceptedPlanIsANewRequest(t *testing.T) {
	covers(t, "RUN-49")
	e := support.NewEnv(t)
	const project = "fresh-preview"
	e.MustRotari("add", "-p", project, "--job-name", "flaky", "--", "false")
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("the source run unexpectedly succeeded: %s", result)
	}
	source := e.LastRunID(project)
	start := func(revision string) string {
		t.Helper()
		var started struct {
			RunID string `json:"run_id"`
		}
		result := e.MustRotari("retry", "-p", project, "-r", source, "--async", "--quiet", "--json", "--if-revision", revision)
		if err := json.Unmarshal([]byte(result.Stdout), &started); err != nil || started.RunID == "" {
			t.Fatalf("decode start: %v\n%s", err, result)
		}
		// The retried job fails again, so wait exits 1.
		e.Rotari("wait", "--run-id", started.RunID, "--timeout", "15s", "--quiet")
		return started.RunID
	}
	accepted := revisionLine(t, e.MustRotari("retry", "-p", project, "-r", source, "--dry-run"))
	first := start(accepted)
	fresh := revisionLine(t, e.MustRotari("retry", "-p", project, "-r", source, "--dry-run"))
	if fresh == accepted {
		t.Fatalf("a fresh preview after the accepted start repeats its revision %s", accepted)
	}
	if second := start(fresh); second == first {
		t.Fatalf("the fresh preview's start replayed run %s", first)
	}
	if replayed := start(accepted); replayed != first {
		t.Fatalf("the accepted revision started %s, want its run %s", replayed, first)
	}
	if again := e.Rotari("retry", "-p", project, "-r", source, "--quiet", "--if-revision", accepted); again.Code == 0 || !strings.Contains(again.Stderr, "already started run "+first) {
		t.Fatalf("a synchronous start with an accepted revision = %s, want refused", again)
	}
	if runs, err := os.ReadDir(filepath.Join(e.Base, "projects", project, "runs")); err != nil || len(runs) != 3 {
		t.Fatalf("runs = %d, %v; want the source and two retries", len(runs), err)
	}
}

// A synchronous start with a previewed revision applies that preview once:
// when it leaves the queue unchanged, as a retry of a saved run does, a
// repeat with the same revision is refused, and a fresh preview names a new
// one.
func TestSynchronousStartAppliesItsPreviewOnce(t *testing.T) {
	covers(t, "CLI-7", "RUN-49")
	e := support.NewEnv(t)
	const project = "sync-preview"
	e.MustRotari("add", "-p", project, "--job-name", "flaky", "--", "false")
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("the source run unexpectedly succeeded: %s", result)
	}
	source := e.LastRunID(project)
	previewed := revisionLine(t, e.MustRotari("retry", "-p", project, "-r", source, "--dry-run"))
	// The retried job fails again, so the retry exits 1.
	if first := e.RotariRun("retry", "-p", project, "-r", source, "--quiet", "--if-revision", previewed); first.Code != 1 {
		t.Fatalf("the guarded retry: %s", first)
	}
	first := e.LastRunID(project)
	if again := e.Rotari("retry", "-p", project, "-r", source, "--quiet", "--if-revision", previewed); again.Code == 0 || !strings.Contains(again.Stderr, "already started run "+first) {
		t.Fatalf("a repeat with the same revision = %s, want refused", again)
	}
	if fresh := revisionLine(t, e.MustRotari("retry", "-p", project, "-r", source, "--dry-run")); fresh == previewed {
		t.Fatalf("a fresh preview after the start repeats its revision %s", previewed)
	}
	if runs, err := os.ReadDir(filepath.Join(e.Base, "projects", project, "runs")); err != nil || len(runs) != 2 {
		t.Fatalf("runs = %d, %v; want the source and one retry", len(runs), err)
	}
}

// startedRunID starts a run with args, which must succeed, and returns the
// run it reports.
func startedRunID(t *testing.T, e *support.Env, args ...string) string {
	t.Helper()
	result := e.Rotari(args...)
	var started struct {
		RunID string `json:"run_id"`
	}
	if err := json.Unmarshal([]byte(result.Stdout), &started); result.Code != 0 || err != nil || started.RunID == "" {
		t.Fatalf("start %v: %v: %s", args, err, result)
	}
	return started.RunID
}

// TestCheckedQueueRevisionStartsOneRunEach retries a saved run at the queue
// revision check reports, which leaves the queue as it is: the next check
// reports another revision, which starts another run, while each used one
// replays its own.
func TestCheckedQueueRevisionStartsOneRunEach(t *testing.T) {
	covers(t, "CLI-7", "RUN-49")
	e := support.NewEnv(t)
	const project = "checked"
	e.MustRotari("add", "-p", project, "--", "false")
	if result := e.RotariRun("run", "-p", project, "--quiet"); result.Code == 0 {
		t.Fatalf("initial run unexpectedly succeeded: %s", result)
	}
	checked := func() string {
		t.Helper()
		var answer struct {
			QueueRevision string `json:"queue_revision"`
		}
		result := e.Rotari("check", project, "--json")
		if err := json.Unmarshal([]byte(result.Stdout), &answer); err != nil || answer.QueueRevision == "" {
			t.Fatalf("check --json: %v: %s", err, result)
		}
		return answer.QueueRevision
	}
	retry := func(revision string) string {
		t.Helper()
		runID := startedRunID(t, e, "retry", "-p", project, "--async", "--quiet", "--json", "--if-revision", revision)
		_ = e.Rotari("wait", "-p", project, "--run-id", runID, "--quiet")
		return runID
	}
	first := checked()
	if checked() != first {
		t.Fatal("two checks of an unchanged project report different revisions")
	}
	firstRun := retry(first)
	second := checked()
	if second == first {
		t.Fatalf("check reports revision %s again after a start took it", first)
	}
	secondRun := retry(second)
	if secondRun == firstRun {
		t.Fatalf("a start with a fresh revision returned run %s", firstRun)
	}
	if again := retry(first); again != firstRun {
		t.Fatalf("repeating the first start returned %s, want %s", again, firstRun)
	}
	if again := retry(second); again != secondRun {
		t.Fatalf("repeating the second start returned %s, want %s", again, secondRun)
	}
	if result := e.Rotari("retry", "-p", project, "--async", "--if-revision", first+"-7"); result.Code == 0 || !strings.Contains(result.Stderr, "project changed") {
		t.Fatalf("a revision check never reported: %s", result)
	}
	if result := e.Rotari("add", "-p", project, "--if-revision", second, "--", "true"); result.Code == 0 || !strings.Contains(result.Stderr, "is a run's revision") {
		t.Fatalf("an edit given a queue revision: %s", result)
	}
}

// TestRepeatedStartIntoAnotherProjectReturnsItsRun repeats guarded async
// starts whose run belongs to another project than the one named, once the
// run has ended: a retry into a new project, and a smoke run that started
// the real run, which used up the queue. Each returns its run. A start at a
// stale revision creates no project.
func TestRepeatedStartIntoAnotherProjectReturnsItsRun(t *testing.T) {
	covers(t, "RUN-49", "RUN-30")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "src", "--", "false")
	if result := e.RotariRun("run", "-p", "src", "--quiet"); result.Code == 0 {
		t.Fatalf("initial run unexpectedly succeeded: %s", result)
	}
	into := []string{"retry", "-p", "src", "--to-project", "dst"}
	revision := revisionLine(t, e.MustRotari(append(into, "--dry-run")...))
	if stale := e.Rotari("retry", "-p", "src", "--to-project", "new", "--async", "--if-revision", "q0000000000000000"); stale.Code == 0 {
		t.Fatalf("a stale start: %s", stale)
	}
	if _, err := os.Stat(filepath.Join(e.Base, "projects", "new")); !os.IsNotExist(err) {
		t.Fatalf("a refused start left its project: %v", err)
	}
	start := append(into, "--async", "--quiet", "--json", "--if-revision", revision)
	first := startedRunID(t, e, start...)
	_ = e.Rotari("wait", "-p", "dst", "--run-id", first, "--quiet")
	if again := startedRunID(t, e, start...); again != first {
		t.Fatalf("repeating the start into dst returned %s, want %s", again, first)
	}
	if result := e.Rotari(append(start, "--note", "other")...); result.Code == 0 || !strings.Contains(result.Stderr, "already accepted with different inputs") {
		t.Fatalf("the same revision with different inputs: %s", result)
	}

	e.MustRotari("add", "-p", "exp", "--", "true")
	smoke := []string{"run", "-p", "exp", "--smoke", "--then-run"}
	revision = revisionLine(t, e.MustRotari(append(smoke, "--dry-run")...))
	start = append(smoke, "--async", "--quiet", "--json", "--if-revision", revision)
	first = startedRunID(t, e, start...)
	support.WaitUntil(t, 60*time.Second, func() (bool, string) {
		found, err := filepath.Glob(filepath.Join(e.Base, "projects", "exp", "runs", "*", "summary.json"))
		return len(found) == 1, fmt.Sprintf("the real run has not ended: %v %v", found, err)
	})
	if again := startedRunID(t, e, start...); again != first {
		t.Fatalf("repeating the smoke start returned %s, want %s", again, first)
	}
	if runCount(t, e, "exp") != 1 || runCount(t, e, "exp.smoke") != 1 || runCount(t, e, "dst") != 1 {
		t.Fatalf("runs: exp %d, exp.smoke %d, dst %d; want one each", runCount(t, e, "exp"), runCount(t, e, "exp.smoke"), runCount(t, e, "dst"))
	}
}
