package coordination

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// A run's coordinator lists itself in the master directory while its run is
// active and leaves the list when the run ends. Once it is killed, several
// commands checking at once, and a checker started later, deliver its
// notice once.
func TestKilledCoordinatorIsReportedOnceAcrossCheckers(t *testing.T) {
	covers(t, "NOT-4", "NOT-9")
	e, runID, runDir := interruptedNoticeFixture(t)
	entryPath := filepath.Join(e.Master, "coordinators", runID+".json")
	var entry struct {
		BaseDir string `json:"basedir"`
		Project string `json:"project"`
		RunID   string `json:"run_id"`
		Host    string `json:"host"`
		PID     int    `json:"pid"`
		Start   string `json:"process_start"`
	}
	readNoticeJSON(t, entryPath, &entry)
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if entry.BaseDir != e.Base || entry.Project != "p" || entry.RunID != runID || entry.Host != host || entry.PID <= 1 || entry.Start == "" {
		t.Fatalf("coordinator entry = %+v", entry)
	}
	stopNoticeCoordinator(t, runDir, syscall.SIGKILL)
	expireCoordinatorCheck(t, e)
	var wait sync.WaitGroup
	for range 4 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			e.Rotari("show", "-r", runID)
		}()
	}
	wait.Wait()
	waitInterruptedCommand(t, e, runDir)
	if _, err := os.Stat(entryPath); !os.IsNotExist(err) {
		t.Fatalf("the reported run stays listed: %v", err)
	}
	expireCoordinatorCheck(t, e)
	e.MustRotari("show", "-r", runID)
	time.Sleep(time.Second)
	assertInterruptedCommand(t, e, runDir)

	// A run that ends normally leaves the list.
	e.MustRotari("add", "-p", "q", "--", "true")
	e.MustRotari("run", "-p", "q", "--quiet")
	if entries, err := filepath.Glob(filepath.Join(e.Master, "coordinators", "*.json")); err != nil || len(entries) != 0 {
		t.Fatalf("finished runs stay listed: %v, %v", entries, err)
	}
}

// A reader that finds a stopped run starts its notification command apart
// from itself and returns without waiting for it.
func TestReaderDoesNotWaitForTheNotificationCommand(t *testing.T) {
	covers(t, "NOT-10")
	e, runID, runDir := interruptedNoticeFixture(t, "; sleep 20")
	stopNoticeCoordinator(t, runDir, syscall.SIGKILL)
	expireCoordinatorCheck(t, e)
	start := time.Now()
	e.MustRotari("show", "-r", runID)
	if elapsed := time.Since(start); elapsed > 5*time.Second {
		t.Fatalf("show waited %s for the notification command", elapsed)
	}
	waitInterruptedCommand(t, e, runDir)
	if elapsed := time.Since(start); elapsed > 15*time.Second {
		t.Fatalf("the notification command took %s to start", elapsed)
	}
}

// Within the check interval a loop of commands costs a stamp's stat and
// delivers nothing; a command inside a rotari job never checks; the first
// command after the interval does.
func TestJobsAndCommandLoopsDoNotCheckTheCoordinatorList(t *testing.T) {
	covers(t, "NOT-9")
	e, runID, runDir := interruptedNoticeFixture(t)
	stopNoticeCoordinator(t, runDir, syscall.SIGKILL)
	stamps, err := filepath.Glob(filepath.Join(e.Master, "coordinators", "check-*"))
	if err != nil || len(stamps) == 0 {
		t.Fatalf("no check stamp after the fixture's commands: %v, %v", stamps, err)
	}
	now := time.Now()
	for _, stamp := range stamps {
		if err := os.Chtimes(stamp, now, now); err != nil {
			t.Fatal(err)
		}
	}
	for range 5 {
		e.MustRotari("add", "-p", "q", "--", "true")
		e.MustRotari("show", "-r", runID)
	}
	// Inside a job: the stamp is gone, yet rotari does not check.
	job := fmt.Sprintf(`rm -f %q/coordinators/check-*; %q show -r %s >/dev/null; %q jobs --basedir %q >/dev/null; touch %q/coordinators/check-inside`,
		e.Master, e.Binary(), runID, e.Binary(), e.Base, e.Master)
	e.MustRotari("add", "-p", "q", "--", "sh", "-c", job)
	e.MustRotari("run", "-p", "q", "--quiet")
	time.Sleep(time.Second)
	if _, err := os.Stat(filepath.Join(e.Root, "notice-calls")); !os.IsNotExist(err) {
		t.Fatalf("a command within the interval or inside a job checked the list: %v", err)
	}
	if _, err := os.Stat(filepath.Join(e.Master, "coordinators", runID+".json")); err != nil {
		t.Fatalf("the killed run left the list unreported: %v", err)
	}
	// The job's rotari wrote no stamp of its own; the first command after the
	// interval checks.
	stamps, err = filepath.Glob(filepath.Join(e.Master, "coordinators", "check-*"))
	if err != nil || len(stamps) != 1 || filepath.Base(stamps[0]) != "check-inside" {
		t.Fatalf("stamps after the job = %v, %v", stamps, err)
	}
	expireCoordinatorCheck(t, e)
	e.MustRotari("add", "-p", "q", "--", "true")
	waitInterruptedCommand(t, e, runDir)
}

// A coordinator on another host cannot be checked: after its heartbeat has
// stayed unchanged for 6 minutes by this host's clock, run.unresponsive is
// delivered once, saying that its death is not established and how to
// check; when the heartbeat moves, run.responsive follows.
func TestOtherHostCoordinatorGoesUnresponsiveThenResponsive(t *testing.T) {
	covers(t, "NOT-6", "NOT-9")
	e := support.NewEnv(t)
	const runID = "20261215-000000-remote01"
	projectDir := filepath.Join(e.Base, "projects", "remote")
	runDir := filepath.Join(projectDir, "runs", runID)
	command := `cat > remote-notice.json; printf '%s\n' "$ROTARI_EVENT:$ROTARI_RUN_STATUS" >> remote-calls`
	files := map[string]string{
		filepath.Join(projectDir, "meta.json"):        fmt.Sprintf(`{"phase":"concurrent","runs":{%q:{"phase":"running","run_name":"far","started_at":"2026-12-15T00:00:00Z"}}}`, runID),
		filepath.Join(projectDir, "run-locks", runID): fmt.Sprintf(`{"pid":4242,"run_id":%q,"host":"elsewhere.invalid"}`, runID),
		filepath.Join(runDir, "heartbeat.json"):       `{"seq":1,"at":"2026-12-15T00:00:00Z","host":"elsewhere.invalid","pid":4242}`,
		filepath.Join(runDir, "context.json"): fmt.Sprintf(`{"cwd":%q,"config_snapshot_files":["notifications.toml"],"coordinator":{"host":"elsewhere.invalid","pid":4242,"listed":true}}`,
			e.Root),
		filepath.Join(runDir, "configs", "notifications.toml"): fmt.Sprintf("[command]\nargv = [\"sh\", \"-c\", %q]\nrun_success = false\n", command),
		filepath.Join(e.Master, "coordinators", runID+".json"): fmt.Sprintf(
			`{"schema_version":1,"basedir":%q,"project":"remote","run_id":%q,"host":"elsewhere.invalid","pid":4242,"scheduler":{"name":"Slurm","job_id":"812345"}}`, e.Base, runID),
	}
	for path, data := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(e.Master, "coordinators", runID+".d"), 0o700); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		expireCoordinatorCheck(t, e)
		result := e.MustRotari("status", "--json")
		if !json.Valid([]byte(result.Stdout)) {
			t.Fatalf("status --json is not JSON: %s", result)
		}
	}
	calls := func() string {
		data, err := os.ReadFile(filepath.Join(e.Root, "remote-calls"))
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(data)
	}
	check()
	seen, err := filepath.Glob(filepath.Join(e.Master, "coordinators", runID+".d", "seen-*.json"))
	if err != nil || len(seen) != 1 {
		t.Fatalf("this host recorded no observation: %v, %v", seen, err)
	}
	check()
	time.Sleep(time.Second)
	if got := calls(); got != "" {
		t.Fatalf("reported before 6 minutes: %q", got)
	}
	// Six minutes pass on this host's clock without a beat.
	past := time.Now().Add(-6*time.Minute - time.Second).UTC().Format(time.RFC3339Nano)
	if err := os.WriteFile(seen[0], []byte(fmt.Sprintf(`{"seq":1,"seen_at":%q}`, past)), 0o600); err != nil {
		t.Fatal(err)
	}
	check()
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		got := calls()
		return got == "run.unresponsive:unresponsive\n", got
	})
	var payload struct {
		Events []struct {
			Event   string `json:"event"`
			Message string `json:"message"`
		} `json:"events"`
	}
	readNoticeJSON(t, filepath.Join(e.Root, "remote-notice.json"), &payload)
	if len(payload.Events) != 1 {
		t.Fatalf("unresponsive payload = %+v", payload)
	}
	for _, want := range []string{"elsewhere.invalid", "not established", "ssh elsewhere.invalid ps -p 4242", "squeue -j 812345", "Do not run rotari unlock"} {
		if !strings.Contains(payload.Events[0].Message, want) {
			t.Errorf("unresponsive message omits %q: %s", want, payload.Events[0].Message)
		}
	}
	check()
	time.Sleep(time.Second)
	if got := calls(); got != "run.unresponsive:unresponsive\n" {
		t.Fatalf("unresponsive delivered again: %q", got)
	}
	if err := os.WriteFile(filepath.Join(runDir, "heartbeat.json"), []byte(`{"seq":2,"at":"2026-12-15T00:07:00Z","host":"elsewhere.invalid","pid":4242}`), 0o600); err != nil {
		t.Fatal(err)
	}
	check()
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		got := calls()
		return got == "run.unresponsive:unresponsive\nrun.responsive:running\n", got
	})
	records, err := os.ReadFile(filepath.Join(e.Master, "notifications", runID+".jsonl"))
	if err != nil || strings.Count(string(records), `"event":"run.unresponsive"`) != 1 || strings.Count(string(records), `"event":"run.responsive"`) != 1 {
		t.Fatalf("inbox records = %s, %v", records, err)
	}
	inbox := e.MustRotari("notifications", "--basedir", e.Base)
	for _, want := range []string{"rotari: run unresponsive", "rotari: run responsive again", "not established"} {
		if !strings.Contains(inbox.Stdout, want) {
			t.Errorf("notifications omit %q:\n%s", want, inbox.Stdout)
		}
	}
}
