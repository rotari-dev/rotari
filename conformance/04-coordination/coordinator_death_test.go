package coordination

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestSchedulerAllocationWarnsBeforeRun(t *testing.T) {
	covers(t, "RUN-26")
	for _, test := range []struct {
		name string
		env  map[string]string
		want string
	}{
		{"Slurm", map[string]string{"SLURM_JOB_ID": "812345", "SLURM_JOB_END_TIME": "1797185400"}, "Slurm job 812345"},
		{"PBS", map[string]string{"PBS_JOBID": "812345.server"}, "PBS job 812345.server"},
		{"LSF", map[string]string{"LSB_JOBID": "812345"}, "LSF job 812345"},
		{"SGE", map[string]string{"JOB_ID": "812345", "SGE_ROOT": "/scheduler"}, "SGE job 812345"},
		{"HTCondor", map[string]string{"_CONDOR_JOB_AD": "/scratch/.job.ad", "_CONDOR_SLOT": "slot1_2"}, "HTCondor job in slot1_2"},
		{"unrelated JOB_ID", map[string]string{"JOB_ID": "812345"}, ""},
		{"outside allocation", nil, ""},
	} {
		for _, async := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/async=%t", test.name, async), func(t *testing.T) {
				e := support.NewEnv(t)
				for _, name := range []string{"SLURM_JOB_ID", "SLURM_JOB_END_TIME", "PBS_JOBID", "LSB_JOBID", "JOB_ID", "SGE_ROOT", "_CONDOR_JOB_AD", "_CONDOR_SLOT"} {
					e.Setenv(name, "")
				}
				for key, value := range test.env {
					e.Setenv(key, value)
				}
				e.MustRotari("add", "-p", "p", "--", "sh", "-c", "exit 0")
				args := []string{"run", "-p", "p", "--quiet", "--json"}
				if async {
					args = append(args, "--async")
				}
				result := e.MustRotari(args...)
				var reply struct {
					RunID    string   `json:"run_id"`
					Warnings []string `json:"warnings"`
				}
				if err := json.Unmarshal([]byte(result.Stdout), &reply); err != nil {
					t.Fatal(err)
				}
				if async {
					e.MustRotari("wait", "-r", reply.RunID)
				}
				if test.want == "" {
					if len(reply.Warnings) != 0 || strings.Contains(result.Stderr, "coordinator starts inside") {
						t.Fatalf("unexpected allocation warning: %s", result)
					}
					return
				}
				if len(reply.Warnings) != 1 || !strings.Contains(reply.Warnings[0], test.want) ||
					!strings.Contains(reply.Warnings[0], "unsubmitted jobs") ||
					strings.Count(result.Stderr, reply.Warnings[0]) != 1 {
					t.Fatalf("expected one matching stderr/JSON allocation warning for %s: %s", test.want, result)
				}
				if test.name == "Slurm" && !strings.Contains(reply.Warnings[0], "ends ") {
					t.Fatalf("Slurm warning omits the allocation end: %s", result)
				}
				if test.name == "Slurm" && async {
					warning := reply.Warnings[0]
					e.MustRotari("add", "-p", "p", "--", "true")
					args[0] = "retry"
					result = e.MustRotari(args...)
					if err := json.Unmarshal([]byte(result.Stdout), &reply); err != nil {
						t.Fatal(err)
					}
					if len(reply.Warnings) != 1 || reply.Warnings[0] != warning || strings.Count(result.Stderr, warning) != 1 {
						t.Fatalf("retry did not warn as run did: %s", result)
					}
					e.MustRotari("wait", "-r", reply.RunID)
				}
			})
		}
	}
}

func TestSchedulerAllocationWarnsBeforeWebStartup(t *testing.T) {
	covers(t, "RUN-26")
	e := support.NewEnv(t)
	e.Setenv("PBS_JOBID", "812345.server")
	// Job control requires a token; this one is sent with the request below.
	e.Setenv("ROTARI_WEB_AUTH_TOKEN", support.WebToken)
	result := e.MustRotari("web", "--detach", "--port", "0")
	t.Cleanup(func() { e.MustRotari("web", "--shutdown", "--yes") })
	if strings.Count(result.Stderr, "coordinator starts inside PBS job 812345.server") != 1 {
		t.Fatalf("Web startup did not warn once: %s", result)
	}
	baseURL := ""
	for _, field := range strings.Fields(result.Stdout) {
		if strings.HasPrefix(field, "http://") {
			baseURL = field
			break
		}
	}
	if baseURL == "" {
		t.Fatalf("detached Web server did not report its address: %s", result)
	}
	if reply := e.HTTPDo("GET", baseURL+"/api/state", map[string]string{"X-Rotari-Token": support.WebToken}, ""); reply.Status != 200 {
		t.Fatalf("Web did not start inside the allocation: %+v", reply)
	}
	if repeat := e.MustRotari("web", "--detach", "--port", "0"); strings.Contains(repeat.Stderr, "coordinator starts inside") {
		t.Fatalf("reusing an existing Web server warned about a new allocation: %s", repeat)
	}
}

func TestCoordinatorSIGTERMExplainsInterruptedRun(t *testing.T) {
	covers(t, "DUR-13", "NOT-4", "NOT-8", "CLI-51")
	e, runID, runDir := interruptedNoticeFixture(t)
	stopNoticeCoordinator(t, runDir, syscall.SIGTERM)

	var context struct {
		Coordinator struct {
			Stop *struct {
				StoppedBy string `json:"stopped_by"`
				At        string `json:"at"`
				Host      string `json:"host"`
				Scheduler struct {
					Name  string `json:"name"`
					JobID string `json:"job_id"`
				} `json:"scheduler"`
			} `json:"stop"`
		} `json:"coordinator"`
	}
	readNoticeJSON(t, filepath.Join(runDir, "context.json"), &context)
	stop := context.Coordinator.Stop
	if stop == nil || stop.StoppedBy != "signal SIGTERM" || stop.At == "" || stop.Host == "" ||
		stop.Scheduler.Name != "Slurm" || stop.Scheduler.JobID != "812345" {
		t.Fatalf("missing coordinator stop evidence: %+v", stop)
	}
	assertInterruptedCommand(t, e, runDir)
	for _, args := range [][]string{
		{"show", "-r", runID},
		{"lineage", "-p", "p", runID},
		{"runs", "--basedir", e.Base, "p"},
		{"info", "-p", "p"},
	} {
		result := e.MustRotari(args...)
		wants := []string{"SIGTERM", "Slurm job 812345", "rotari continue", "--run-id " + runID + " --dry-run", "rotari unlock", "rotari run", "--assume-stopped", "cannot override live work"}
		if args[0] == "runs" {
			wants = append(wants, "execution counts not assessed")
		} else {
			wants = append(wants, "2 jobs never submitted", "1 running")
		}
		for _, want := range wants {
			if !strings.Contains(result.Stdout, want) {
				t.Errorf("%v omits %q:\n%s", args, want, result.Stdout)
			}
		}
	}
	var shown struct {
		Lifecycle    string `json:"lifecycle"`
		Interruption struct {
			NeverSubmitted int    `json:"never_submitted"`
			Running        int    `json:"running"`
			Unknown        int    `json:"unknown"`
			Message        string `json:"message"`
			Recovery       string `json:"recovery"`
		} `json:"interruption"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-r", runID, "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	if shown.Lifecycle != "interrupted" || shown.Interruption.NeverSubmitted != 2 || shown.Interruption.Running != 1 ||
		!strings.Contains(shown.Interruption.Message, "SIGTERM") || !strings.Contains(shown.Interruption.Recovery, "--unfinished") ||
		!strings.Contains(shown.Interruption.Recovery, "rotari continue") {
		t.Fatalf("incorrect interrupted projection: %+v", shown)
	}
	var listed []struct {
		Interruption json.RawMessage `json:"interruption"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("runs", "--basedir", e.Base, "p", "--json").Stdout), &listed); err != nil || len(listed) != 1 {
		t.Fatalf("runs JSON = %+v, %v", listed, err)
	}
	if !strings.Contains(string(listed[0].Interruption), "execution counts not assessed") {
		t.Fatalf("runs JSON does not explain unassessed counts: %s", listed[0].Interruption)
	}
	var lineage struct {
		Interruption json.RawMessage `json:"interruption"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("lineage", "-p", "p", runID, "--json").Stdout), &lineage); err != nil {
		t.Fatalf("lineage JSON = %+v, %v", lineage, err)
	}
	var info struct {
		Runs []struct {
			Interruption json.RawMessage `json:"interruption"`
		} `json:"active_runs"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("info", "-p", "p", "--json").Stdout), &info); err != nil || len(info.Runs) != 1 {
		t.Fatalf("info JSON = %+v, %v", info, err)
	}
	baseURL := e.StartWeb("--allow-control")
	web := e.HTTPGet(baseURL + "/api/run?project_name=p&run_id=" + runID)
	if web.Status != 200 || !strings.Contains(web.Body, `"interruption"`) || !strings.Contains(web.Body, "SIGTERM") {
		t.Fatalf("Web run omits interruption: %+v", web)
	}
	var webRun struct {
		Interruption json.RawMessage `json:"interruption"`
	}
	if err := json.Unmarshal([]byte(web.Body), &webRun); err != nil {
		t.Fatal(err)
	}
	for _, data := range []json.RawMessage{info.Runs[0].Interruption, lineage.Interruption, webRun.Interruption} {
		details := shown.Interruption
		details.NeverSubmitted = -1
		if err := json.Unmarshal(data, &details); err != nil || details != shown.Interruption {
			t.Fatalf("interfaces disagree about interruption: %s; want %+v, %v", data, shown.Interruption, err)
		}
	}
	assertInterruptedCommand(t, e, runDir)
	if err := os.WriteFile(filepath.Join(e.Root, "release-job"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		reply := e.Rotari("unlock", "p", "--run-id", runID, "--assume-stopped")
		return reply.Code == 0, reply.String()
	})
	e.MustRotari("run", "-p", "p", "--run-id", runID, "--unfinished", "--quiet")
	assertInterruptedCommand(t, e, runDir)
}

func TestInterruptedListingsDoNotProbeExecutions(t *testing.T) {
	covers(t, "CLI-40", "DUR-13", "NOT-4")
	e := support.NewEnv(t)
	projectDir := filepath.Join(e.Base, "projects", "p")
	runDir := filepath.Join(projectDir, "runs", "old-run")
	started := time.Now().UTC().Add(-30 * 24 * time.Hour)
	files := map[string]string{
		filepath.Join(projectDir, "meta.json"): fmt.Sprintf(
			`{"phase":"concurrent","last_run_id":"old-run","runs":{"old-run":{"phase":"running","started_at":%q}}}`, started.Format(time.RFC3339)),
		filepath.Join(runDir, "commands.json"):       `{"commands":[{"id":"job","executor":"slurm","command":["true"]}]}`,
		filepath.Join(runDir, "job", "command.json"): `{"id":"job","executor":"slurm","command":["true"]}`,
		filepath.Join(runDir, "job", "job.json"):     `{"executor":"slurm","slurm_job_id":"12345"}`,
		filepath.Join(runDir, "context.json"): fmt.Sprintf(
			`{"coordinator":{"stop":{"stopped_by":"signal SIGTERM","at":%q,"host":"worker"}}}`, started.Add(time.Minute).Format(time.RFC3339)),
	}
	for path, data := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	probes := filepath.Join(e.Root, "scheduler-probes")
	bin := filepath.Join(e.Root, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"squeue", "sacct"} {
		body := fmt.Sprintf("#!/bin/sh\nprintf 'probe\\n' >> %q\nprintf '12345|RUNNING\\n'\n", probes)
		if err := os.WriteFile(filepath.Join(bin, command), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	e.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	reply := e.MustRotari("runs", "--basedir", e.Base, "--json")
	if calls, err := os.ReadFile(probes); err == nil {
		t.Fatalf("run listing or its notification observer queried the scheduler: %s", calls)
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var rows []struct {
		Lifecycle    string                     `json:"lifecycle"`
		Interruption map[string]json.RawMessage `json:"interruption"`
	}
	if err := json.Unmarshal([]byte(reply.Stdout), &rows); err != nil || len(rows) != 1 || rows[0].Lifecycle != "interrupted" {
		t.Fatalf("old interruption was lost: %s (%v)", reply, err)
	}
	for _, name := range []string{"never_submitted", "running", "unknown"} {
		if _, ok := rows[0].Interruption[name]; ok {
			t.Fatalf("unassessed count %s was presented as known: %s", name, reply)
		}
	}
	for _, want := range []string{"SIGTERM", "not assessed", "rotari unlock"} {
		if !strings.Contains(reply.Stdout, want) {
			t.Fatalf("notice omits %q: %s", want, reply)
		}
	}
	baseURL := e.StartWeb()
	activity := "/api/activity?from=" + started.Add(-time.Hour).Format(time.RFC3339) + "&to=" + started.Add(time.Hour).Format(time.RFC3339)
	for _, endpoint := range []string{"/api/project?project_name=p", activity} {
		response := e.HTTPGet(baseURL + endpoint)
		if response.Status != 200 || !strings.Contains(response.Body, `"old-run"`) || !strings.Contains(response.Body, `"interrupted"`) {
			t.Fatalf("%s lost the interrupted run: %+v", endpoint, response)
		}
	}
	if calls, err := os.ReadFile(probes); err == nil {
		t.Fatalf("Web listing or its notification observer queried the scheduler: %s", calls)
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	e.MustRotari("info", "-p", "p", "--json")
	if calls, err := os.ReadFile(probes); err != nil || len(calls) == 0 {
		t.Fatalf("detailed info stopped assessing executions: %s, %v", calls, err)
	}
}

// Every command a person or agent runs checks the master directory's
// coordinator list (NOT-4), observational ones too; whichever finds the
// killed coordinator first delivers its notice once, apart from itself, and
// later checkers, rotari web included, do not deliver it again.
func TestReaderReportsKilledCoordinatorOnce(t *testing.T) {
	covers(t, "NOT-4", "NOT-8", "NOT-9")
	for _, first := range []string{"show", "runs", "info", "wait", "run", "jobs", "check", "projects", "lineage", "status", "add"} {
		t.Run(first, func(t *testing.T) {
			e, runID, runDir := interruptedNoticeFixture(t)
			stopNoticeCoordinator(t, runDir, syscall.SIGKILL)
			// A later file does not change the command the run started with.
			if err := os.WriteFile(filepath.Join(e.Base, "notifications.toml"), []byte("[command]\nargv = [\"false\"]\nrun_failure = false\nrun_success = false\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			expireCoordinatorCheck(t, e)
			switch first {
			case "show":
				e.MustRotari("show", "-r", runID)
			case "runs":
				e.MustRotari("runs", "--basedir", e.Base, "p")
			case "info":
				e.MustRotari("info", "-p", "p")
			case "wait":
				reply := e.Rotari("wait", "-r", runID)
				if reply.Code == 0 || !strings.Contains(reply.Stderr, "interrupted") {
					t.Fatalf("wait did not report interruption: %s", reply)
				}
			case "run":
				e.MustRotari("add", "-p", "q", "--", "true")
				e.MustRotari("run", "-p", "q", "--quiet")
			case "jobs":
				e.MustRotari("jobs", "--basedir", e.Base, "p")
			case "check":
				e.Rotari("check", "p")
			case "projects":
				e.MustRotari("projects", "--basedir", e.Base)
			case "lineage":
				e.MustRotari("lineage", "-p", "p", runID)
			case "status":
				e.MustRotari("status", "--json")
			case "add":
				e.MustRotari("add", "-p", "q", "--", "true")
			}
			waitInterruptedCommand(t, e, runDir)
			for _, args := range [][]string{{"show", "-r", runID}, {"runs", "--basedir", e.Base, "p"}, {"info", "-p", "p"}} {
				expireCoordinatorCheck(t, e)
				e.MustRotari(args...)
			}
			e.StartWeb()
			time.Sleep(time.Second)
			assertInterruptedCommand(t, e, runDir)
		})
	}
}

func TestCoordinatorNotificationHasTenSecondDeadline(t *testing.T) {
	covers(t, "DUR-13", "NOT-8")
	e, runID, runDir := interruptedNoticeFixture(t, "; sleep 60")
	start := time.Now()
	pid := signalNoticeCoordinator(t, runDir, syscall.SIGTERM)
	support.WaitUntil(t, 5*time.Second, func() (bool, string) {
		_, err := os.Stat(filepath.Join(e.Root, "notice-calls"))
		return err == nil, "the notification command did not start"
	})
	if err := os.WriteFile(filepath.Join(e.Root, "release-job"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	support.WaitUntil(t, 10*time.Second, func() (bool, string) {
		_, alive, err := support.ProcessArgs(pid)
		return err == nil && !alive, fmt.Sprintf("coordinator still alive: %v", err)
	})
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Fatalf("coordinator exceeded its ten-second shutdown budget: %s", elapsed)
	}
	support.WaitProcessGone(t, pid, 10*time.Second)
	log, err := os.ReadFile(filepath.Join(runDir, "notify-command.log"))
	if err != nil || !strings.Contains(string(log), "coordinator shutdown deadline") {
		t.Fatalf("notification timeout was not recorded: %s, %v", log, err)
	}
	var queue struct {
		Commands []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"commands"`
	}
	readNoticeJSON(t, filepath.Join(runDir, "commands.json"), &queue)
	for _, job := range queue.Commands {
		if strings.HasPrefix(job.Name, "pending") {
			if _, err := os.Stat(filepath.Join(runDir, job.ID)); !os.IsNotExist(err) {
				t.Fatalf("queued job %s was dispatched during shutdown: %v", job.Name, err)
			}
		}
	}
	e.MustRotari("show", "-r", runID)
	assertInterruptedCommand(t, e, runDir)
}

func interruptedNoticeFixture(t *testing.T, commandTail ...string) (*support.Env, string, string) {
	t.Helper()
	e := support.NewEnv(t)
	t.Cleanup(func() { support.KillStrays(t, e.Root) })
	e.Setenv("SLURM_JOB_ID", "812345")
	e.Setenv("ROTARI_EXIT_CODE", "99")
	e.Setenv("RELEASE_JOB", filepath.Join(e.Root, "release-job"))
	e.MustRotari("add", "-p", "p", "--job-name", "held", "--", "sh", "-c", `while [ ! -f "$RELEASE_JOB" ]; do sleep 0.1; done`)
	e.MustRotari("add", "-p", "p", "--job-name", "pending1", "--", "true")
	e.MustRotari("add", "-p", "p", "--job-name", "pending2", "--", "true")
	command := `cat > notice.json; printf '%s\n' "$ROTARI_EVENT" >> notice-calls; printf '%s\n' "$ROTARI_EVENT:$ROTARI_RUN_STATUS:${ROTARI_EXIT_CODE-unset}" > notice-environment` + strings.Join(commandTail, "")
	settings := fmt.Sprintf("[command]\nargv = [\"sh\", \"-c\", %q]\nrun_success = false\ntimeout = \"1m\"\n", command)
	if err := os.WriteFile(filepath.Join(e.Base, "notifications.toml"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("run", "-p", "p", "--async", "--quiet", "--local-concurrency", "1")
	runID := e.LastRunID("p")
	runDir := filepath.Join(e.Base, "projects", "p", "runs", runID)
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		out := e.MustRotari("jobs", "--basedir", e.Base, "p", "--format", "%s").Stdout
		return strings.Contains(out, "running"), out
	})
	return e, runID, runDir
}

func stopNoticeCoordinator(t *testing.T, runDir string, signal syscall.Signal) {
	t.Helper()
	pid := signalNoticeCoordinator(t, runDir, signal)
	support.WaitProcessGone(t, pid, 15*time.Second)
}

func signalNoticeCoordinator(t *testing.T, runDir string, signal syscall.Signal) int {
	t.Helper()
	var context struct {
		Coordinator struct {
			PID int `json:"pid"`
		} `json:"coordinator"`
	}
	readNoticeJSON(t, filepath.Join(runDir, "context.json"), &context)
	if context.Coordinator.PID <= 1 {
		t.Fatal("fixture has no coordinator PID")
	}
	if err := syscall.Kill(context.Coordinator.PID, signal); err != nil {
		t.Fatal(err)
	}
	return context.Coordinator.PID
}

func assertInterruptedCommand(t *testing.T, e *support.Env, runDir string) {
	t.Helper()
	calls, err := os.ReadFile(filepath.Join(e.Root, "notice-calls"))
	if err != nil || string(calls) != "run.interrupted\n" {
		t.Fatalf("expected exactly one interrupted command: %q (%v), run %s", calls, err, runDir)
	}
	environment, err := os.ReadFile(filepath.Join(e.Root, "notice-environment"))
	if err != nil || string(environment) != "run.interrupted:interrupted:unset\n" {
		t.Fatalf("interruption inherited an exit code or the wrong event: %q, %v", environment, err)
	}
	var payload struct {
		Events []struct {
			Interruption struct {
				Recovery string `json:"recovery"`
			} `json:"interruption"`
		} `json:"events"`
	}
	readNoticeJSON(t, filepath.Join(e.Root, "notice.json"), &payload)
	if len(payload.Events) != 1 || !strings.Contains(payload.Events[0].Interruption.Recovery, "--unfinished") {
		t.Fatalf("command payload omits the recovery hint: %+v", payload)
	}
	records, err := os.ReadFile(filepath.Join(e.Master, "notifications", filepath.Base(runDir)+".jsonl"))
	if err != nil || strings.Count(string(records), `"event":"run.interrupted"`) != 1 {
		t.Fatalf("expected exactly one interrupted event: %s (%v)", records, err)
	}
}

// expireCoordinatorCheck removes this host's coordinator check stamp, so
// the next command checks the coordinator list instead of skipping it for
// runwatch.Interval.
func expireCoordinatorCheck(t *testing.T, e *support.Env) {
	t.Helper()
	stamps, err := filepath.Glob(filepath.Join(e.Master, "coordinators", "check-*"))
	if err != nil {
		t.Fatal(err)
	}
	for _, stamp := range stamps {
		if err := os.Remove(stamp); err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
}

// waitInterruptedCommand waits for the detached notification command that
// a checker started, then checks that it ran once.
func waitInterruptedCommand(t *testing.T, e *support.Env, runDir string) {
	t.Helper()
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		data, err := os.ReadFile(filepath.Join(e.Root, "notice-environment"))
		return err == nil && strings.HasSuffix(string(data), "\n"), fmt.Sprintf("the interrupted notification command did not run: %v", err)
	})
	assertInterruptedCommand(t, e, runDir)
}

func readNoticeJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, value); err != nil {
		t.Fatal(err)
	}
}
