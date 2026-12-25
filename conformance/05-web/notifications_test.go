package web

import (
	"encoding/json"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

type inboxCursor struct {
	CreatedAt string `json:"created_at"`
	ID        string `json:"id"`
}

type inboxResponse struct {
	Entries []struct {
		inboxCursor
		Title string `json:"title"`
		Body  string `json:"body"`
		URL   string `json:"url"`
	} `json:"entries"`
	BaseDirs map[string]inboxCursors `json:"basedirs"`
}

type inboxCursors struct {
	Read    inboxCursor `json:"read"`
	Cleared inboxCursor `json:"cleared"`
}

func readThrough(id string, cursor inboxCursor) map[string]any {
	return map[string]any{"basedirs": map[string]inboxCursors{id: {Read: cursor}}}
}

func currentBasedirID(t *testing.T, e *support.Env, base string) string {
	t.Helper()
	var listed struct {
		Basedirs []struct {
			ID      string `json:"id"`
			Current bool   `json:"current"`
		} `json:"basedirs"`
	}
	if err := json.Unmarshal([]byte(e.HTTPGet(base+"/api/basedirs").Body), &listed); err != nil {
		t.Fatal(err)
	}
	for _, entry := range listed.Basedirs {
		if entry.Current {
			return entry.ID
		}
	}
	t.Fatal("no current basedir listed")
	return ""
}

func getInbox(t *testing.T, e *support.Env, base, basedirID string) inboxResponse {
	t.Helper()
	response := e.HTTPGet(base + "/api/notifications?basedirs=" + basedirID)
	var inbox inboxResponse
	if response.Status != 200 {
		t.Fatalf("GET /api/notifications = %d: %s", response.Status, response.Body)
	}
	if err := json.Unmarshal([]byte(response.Body), &inbox); err != nil {
		t.Fatal(err)
	}
	return inbox
}

// A run records its notifications whether or not a Web page is open, so the
// inbox of a server started afterwards shows them. The read and cleared
// cursors outlive the server, only a server with control may move them, and
// records expire after 10 days.
func TestWebInboxShowsNotificationsRecordedWhileClosed(t *testing.T) {
	covers(t, "NOT-2", "WEB-21")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	base := e.StartWeb()
	id := currentBasedirID(t, e, base)
	inbox := getInbox(t, e, base, id)
	if len(inbox.Entries) != 1 {
		t.Fatalf("entries = %+v", inbox.Entries)
	}
	entry := inbox.Entries[0]
	if entry.Title != "rotari: run failed (1 job failed)" || !strings.Contains(entry.Body, "job name: bad") ||
		entry.URL != "/_basedir/"+id+"/project/"+run.Project+"/run/"+run.RunID {
		t.Fatalf("entry = %+v", entry)
	}
	if inbox.BaseDirs[id] != (inboxCursors{}) {
		t.Fatalf("history is already read: %+v", inbox.BaseDirs)
	}

	readOnly := e.StartWeb("--allow-control=false")
	if response := e.HTTPPostJSON(readOnly+"/api/notifications/state", readThrough(id, entry.inboxCursor)); response.Status != 403 {
		t.Fatalf("read-only POST = %d: %s", response.Status, response.Body)
	}
	if response := e.HTTPPostJSON(base+"/api/notifications/state", readThrough(id, entry.inboxCursor)); response.Status != 200 {
		t.Fatalf("POST = %d: %s", response.Status, response.Body)
	}
	if restarted := getInbox(t, e, e.StartWeb(), id); restarted.BaseDirs[id].Read != entry.inboxCursor || len(restarted.Entries) != 1 {
		t.Fatalf("read state after a restart = %+v", restarted)
	}

	old := time.Now().Add(-11 * 24 * time.Hour)
	if err := os.Chtimes(filepath.Join(e.Master, "notifications", run.RunID+".jsonl"), old, old); err != nil {
		t.Fatal(err)
	}
	if expired := getInbox(t, e, base, id); len(expired.Entries) != 0 {
		t.Fatalf("an 11-day-old record is listed: %+v", expired.Entries)
	}
}

// An entry about one job links to that job's row in its run page, for an array
// to the task's own row; an entry about several jobs links to the run page.
func TestWebInboxLinksASingleJobToItsRow(t *testing.T) {
	covers(t, "WEB-21")
	e := support.NewEnv(t)
	const failSecondTask = `test "$ROTARI_ARRAY_TASK_ID" = 1`
	for _, test := range []struct {
		project string
		jobs    [][]string
	}{
		{"plain", [][]string{{"--", "true"}, {"--", "false"}}},
		{"array", [][]string{{"--array", "1-2", "--", "sh", "-c", failSecondTask}}},
		{"several", [][]string{{"--", "false"}, {"--", "false"}}},
	} {
		for _, job := range test.jobs {
			e.MustRotari(append([]string{"add", "-p", test.project}, job...)...)
		}
		if result := e.Rotari("run", "-p", test.project, "--quiet"); result.Code == 0 {
			t.Fatalf("%s: run succeeded: %s", test.project, result)
		}
	}
	// Browser settings apply when the inbox is read, so after the runs too.
	if err := os.WriteFile(filepath.Join(e.Base, "notifications.toml"), []byte("[browser]\nrun_failure = false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := e.StartWeb()
	id := currentBasedirID(t, e, base)
	links := map[string]string{}
	for _, entry := range getInbox(t, e, base, id).Entries {
		links[strings.Split(strings.TrimPrefix(entry.URL, "/_basedir/"+id+"/project/"), "/")[0]] = entry.URL
	}
	for project, failures := range map[string]int{"plain": 1, "array": 1, "several": 2} {
		runID := e.LastRunID(project)
		var page struct {
			Jobs []struct {
				ID     string `json:"id"`
				Result struct {
					ExitCode int `json:"exit_code"`
				} `json:"result"`
			} `json:"jobs"`
		}
		if err := json.Unmarshal([]byte(e.HTTPGet(base+"/api/run?project_name="+project+"&run_id="+url.QueryEscape(runID)).Body), &page); err != nil {
			t.Fatal(err)
		}
		var failed []string
		for _, job := range page.Jobs {
			if job.Result.ExitCode != 0 {
				failed = append(failed, job.ID)
			}
		}
		if len(failed) != failures {
			t.Fatalf("%s: failed rows = %v, want %d", project, failed, failures)
		}
		want := "/_basedir/" + id + "/project/" + project + "/run/" + runID
		if failures == 1 {
			want += "?job_id=" + url.QueryEscape(failed[0])
		}
		if links[project] != want {
			t.Errorf("%s: link = %q, want %q", project, links[project], want)
		}
	}
}

// Both live pages show recorded history in the inbox, unread and without the
// desktop API, and opening the inbox marks it read on the server.
func TestWebNotificationInboxWithoutDesktopPermission(t *testing.T) {
	covers(t, "WEB-21")
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	script := `
const {JSDOM, VirtualConsole} = require('jsdom');
const fs = require('fs');
const base = process.argv[2];
const token = process.argv[4];
const errors = [];
const console = new VirtualConsole();
console.on('jsdomError', error => errors.push(String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  url: 'http://example.test/', runScripts: 'dangerously', virtualConsole: console,
  beforeParse(w) {
    w.Notification = undefined;
    w.isSecureContext = false;
    w.setInterval = () => 1;
    w.fetch = (url, init) => String(url).startsWith('/api/notifications')
      ? fetch(base + url, { ...init, headers: { ...(init?.headers || {}), 'X-Rotari-Token': token } })
      : Promise.reject(Error('offline'));
  },
});
// until waits for the page's requests to the real server, however slow.
const until = async (check, what) => {
  for (const deadline = Date.now() + 15000; Date.now() < deadline; ) {
    if (await check()) return;
    await new Promise(resolve => setTimeout(resolve, 50));
  }
  throw Error(what);
};
(async () => {
  try {
    const w = dom.window, d = w.document;
    const button = () => d.querySelector('.notification-inbox > button');
    await until(() => button()?.textContent === 'Inbox (1)', 'recorded history is not unread: ' + button()?.textContent);
    button().click();
    const panel = d.getElementById('notification-inbox-panel');
    if (panel.hidden || button().textContent !== 'Inbox (0)' || !panel.querySelector('a'))
      throw Error('inbox not readable');
    await until(async () => {
      const shared = await (await fetch(base + '/api/notifications?basedirs=' + process.argv[3], { headers: { 'X-Rotari-Token': token } })).json();
      return !!shared.basedirs[process.argv[3]].read.id;
    }, 'opening the inbox did not mark it read on the server');
    if (errors.length) throw Error(errors.join('\n'));
    w.close();
  } catch (error) { process.stderr.write(String(error)); process.exit(1); }
})();
`
	for _, route := range []string{"/", "/jobs/"} {
		t.Run(route, func(t *testing.T) {
			e := support.NewEnv(t)
			e.CreateFinishedRun()
			// JSDOM has no ResizeObserver, which the terminal panel needs.
			base := e.StartWeb("--allow-terminal=false")
			response := e.HTTPGet(base + route)
			if response.Status != 200 {
				t.Fatalf("page status = %d: %s", response.Status, response.Body)
			}
			path := filepath.Join(t.TempDir(), "index.html")
			if err := os.WriteFile(path, []byte(response.Body), 0o600); err != nil {
				t.Fatal(err)
			}
			if output, err := exec.Command("node", "-e", script, path, base, currentBasedirID(t, e, base), support.WebTokenFor(base)).CombinedOutput(); err != nil {
				t.Fatalf("inbox: %v\n%s", err, output)
			}
		})
	}
}

// rotari web finds a run whose coordinator was killed and records it once as
// interrupted, whether or not a page is open; the inbox and
// `rotari notifications` show it, and another server does not record it again.
func TestWebRecordsInterruptedRunsOnce(t *testing.T) {
	covers(t, "NOT-4")
	e := support.NewEnv(t)
	e.OrphanRun("p", "sleep 2; exit 7")
	base := e.StartWeb()
	id := currentBasedirID(t, e, base)
	var inbox inboxResponse
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		inbox = getInbox(t, e, base, id)
		for _, entry := range inbox.Entries {
			if entry.Title == "rotari: run interrupted" {
				return true, ""
			}
		}
		return false, "no interrupted run in the inbox"
	})
	entry := inbox.Entries[0]
	if entry.Title != "rotari: run interrupted" || !strings.Contains(entry.Body, "run status: interrupted") || !strings.Contains(entry.URL, "/project/p/run/") {
		t.Fatalf("entry = %+v", entry)
	}
	listed := e.MustRotari("notifications", "--json").Stdout
	if strings.Count(listed, `"rotari: run interrupted"`) != 1 {
		t.Fatalf("notifications --json:\n%s", listed)
	}
	// Another server's first pass finds the same run and records nothing.
	other := e.StartWeb()
	time.Sleep(time.Second)
	if again := getInbox(t, e, other, id); len(again.Entries) != len(inbox.Entries) {
		t.Fatalf("entries after another server = %+v, want %+v", again.Entries, inbox.Entries)
	}
}

// rotari web on a basedir that has no projects yet has no interrupted run to
// look for, so its passes warn about nothing and create no project.
func TestWebOnFreshBasedirDoesNotWarnAboutInterruptedRuns(t *testing.T) {
	covers(t, "NOT-4")
	e := support.NewEnv(t)
	var stderr strings.Builder
	cmd := e.Command("web", "--port", "0")
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	listening := make(chan bool, 1)
	go func() {
		buffer := make([]byte, 4096)
		var output strings.Builder
		for {
			n, err := stdout.Read(buffer)
			output.Write(buffer[:n])
			if strings.Contains(output.String(), "listening at http://") {
				listening <- true
				_, _ = io.Copy(io.Discard, stdout)
				return
			}
			if err != nil {
				listening <- false
				return
			}
		}
	}()
	select {
	case ok := <-listening:
		if !ok {
			t.Fatal("rotari web exited before listening")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("rotari web did not report its address")
	}
	// The first pass starts before the server listens; give it time to end.
	time.Sleep(time.Second)
	_ = cmd.Process.Kill()
	_ = cmd.Wait()
	if strings.Contains(stderr.String(), "cannot record interrupted or unresponsive runs") {
		t.Fatalf("stderr:\n%s", stderr.String())
	}
	if _, err := os.Stat(filepath.Join(e.Base, "projects")); !os.IsNotExist(err) {
		t.Fatalf("rotari web created %s/projects: %v", e.Base, err)
	}
}

// startRemoteRun starts a run whose coordinator writes a heartbeat naming
// itself as its lock does, then makes the lock name another host and stops
// the coordinator, so its heartbeat stops and nothing here can see that it is
// gone. It returns the run's ID.
func startRemoteRun(t *testing.T, e *support.Env) string {
	t.Helper()
	jobID := support.AddedJobID(t, e.MustRotari("add", "-p", "p", "--", "sleep", "30"))
	client := e.Command("run", "-p", "p", "--quiet")
	if err := client.Start(); err != nil {
		t.Fatal(err)
	}
	// The client waits for the run to end, which a lock naming another host
	// never seems to do from here.
	t.Cleanup(func() { _ = client.Process.Kill(); _ = client.Wait() })
	// The coordinator is killed below, so nothing else stops the job: its
	// wrapper and sleep would outlive the test and hold its directory open.
	t.Cleanup(func() { support.KillStrays(t, e.Root) })
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		return support.JobProcesses(t, e.Root, jobID) == 1, "the job did not start"
	})
	lockPath := filepath.Join(e.Base, "projects", "p", "run-locks", e.LastRunID("p"))
	var lock map[string]any
	data, err := os.ReadFile(lockPath)
	if err != nil || json.Unmarshal(data, &lock) != nil {
		t.Fatalf("running.lock: %s, %v", data, err)
	}
	runID, _ := lock["run_id"].(string)
	var beat struct {
		Seq  uint64 `json:"seq"`
		At   string `json:"at"`
		Host string `json:"host"`
		PID  int    `json:"pid"`
	}
	data, err = os.ReadFile(filepath.Join(e.Base, "projects", "p", "runs", runID, "heartbeat.json"))
	if err != nil || json.Unmarshal(data, &beat) != nil {
		t.Fatalf("heartbeat.json: %s, %v", data, err)
	}
	if beat.Seq < 1 || beat.At == "" || beat.Host != lock["host"] || float64(beat.PID) != lock["pid"] {
		t.Fatalf("heartbeat %+v does not name the lock's coordinator %v", beat, lock)
	}
	lock["host"] = "elsewhere.invalid"
	data, err = json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Kill(beat.PID, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	return runID
}

// A run's coordinator writes a heartbeat naming itself as its lock does. A
// run whose lock names another host cannot be checked from here: rotari web
// does not call it interrupted, and does not call it unresponsive while its
// heartbeat has stopped for less than five minutes. The five-minute report
// itself is covered with an injected clock by runwatch's
// TestWatcherReportsARemoteRunWhoseHeartbeatStopped.
func TestWebWaitsForAStoppedRemoteHeartbeat(t *testing.T) {
	covers(t, "NOT-6")
	e := support.NewEnv(t)
	startRemoteRun(t, e)
	base := e.StartWeb()
	id := currentBasedirID(t, e, base)
	// The first pass starts before the server listens; give it time to end.
	time.Sleep(2 * time.Second)
	for _, entry := range getInbox(t, e, base, id).Entries {
		if strings.Contains(entry.Title, "interrupted") || strings.Contains(entry.Title, "unresponsive") {
			t.Fatalf("remote run reported at once: %+v", entry)
		}
	}
	// A heartbeat that stopped only seconds ago is not marked anywhere.
	if out := e.MustRotari("show", "-p", "p").Stdout; strings.Contains(out, "no heartbeat") {
		t.Fatalf("show marks a recent heartbeat:\n%s", out)
	}
}

// A running run whose lock names another host and whose heartbeat's own time
// is more than six minutes old (five, plus a minute for clock skew) is
// marked, with its lifecycle still running, by show, runs, their JSON, and the
// Web project and run APIs.
func TestStaleRemoteHeartbeatIsShownBesideRunning(t *testing.T) {
	covers(t, "NOT-7")
	e := support.NewEnv(t)
	runID := startRemoteRun(t, e)
	old := time.Now().Add(-10 * time.Minute).UTC().Format(time.RFC3339Nano)
	beat := `{"seq":9,"at":"` + old + `","host":"login2.invalid","pid":1}`
	if err := os.WriteFile(filepath.Join(e.Base, "projects", "p", "runs", runID, "heartbeat.json"), []byte(beat), 0o644); err != nil {
		t.Fatal(err)
	}
	const warning = "no heartbeat from login2.invalid for 10m"
	if out := e.MustRotari("show", "-p", "p").Stdout; !strings.Contains(out, "running ("+warning+")") {
		t.Fatalf("show does not mark the run:\n%s", out)
	}
	if out := e.MustRotari("runs").Stdout; !strings.Contains(out, "running ("+warning+")") {
		t.Fatalf("runs does not mark the run:\n%s", out)
	}
	type marked struct {
		Lifecycle        string `json:"lifecycle"`
		HeartbeatWarning string `json:"heartbeat_warning"`
	}
	check := func(name, body string, value marked) {
		t.Helper()
		if value.Lifecycle != "running" || value.HeartbeatWarning != warning {
			t.Fatalf("%s = %+v, want lifecycle running and %q:\n%s", name, value, warning, body)
		}
	}
	var shown marked
	out := e.MustRotari("show", "-p", "p", "--run-id", runID, "--json").Stdout
	if err := json.Unmarshal([]byte(out), &shown); err != nil {
		t.Fatal(err)
	}
	check("show --json", out, shown)
	var runs []struct {
		marked
		RunID string `json:"run_id"`
	}
	out = e.MustRotari("runs", "--json").Stdout
	if err := json.Unmarshal([]byte(out), &runs); err != nil || len(runs) != 1 || runs[0].RunID != runID {
		t.Fatalf("runs --json: %v\n%s", err, out)
	}
	check("runs --json", out, runs[0].marked)

	base := e.StartWeb()
	response := e.HTTPGet(base + "/api/run?project_name=p&run_id=" + runID)
	var run marked
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &run) != nil {
		t.Fatalf("GET /api/run = %d: %s", response.Status, response.Body)
	}
	check("/api/run", response.Body, run)
	response = e.HTTPGet(base + "/api/project?project_name=p")
	var project struct {
		Runs []struct {
			marked
			RunID string `json:"run_id"`
		} `json:"runs"`
	}
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &project) != nil || len(project.Runs) != 1 {
		t.Fatalf("GET /api/project = %d: %s", response.Status, response.Body)
	}
	check("/api/project", response.Body, project.Runs[0].marked)
}
