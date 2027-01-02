package webui

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/runview"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

func TestWebConcurrentRunProjections(t *testing.T) {
	const activeA = "20260101-000000-11111111"
	const activeB = "20260201-000000-22222222"
	const interruptedID = "20260301-000000-33333333"
	const historyOld = "20261201-000000-44444444"
	const historyNew = "20261202-000000-55555555"
	paths, err := state.ResolveProjectPaths(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	write := func(path string, value any) {
		t.Helper()
		if err := state.WriteJSON(path, value); err != nil {
			t.Fatal(err)
		}
	}
	meta := model.Meta{Phase: model.ConcurrentProjectPhase, LastRunID: historyNew, Runs: map[string]model.RunLifecycle{
		activeA:       {Phase: "running", RunName: "first", StartedAt: "2026-01-01T00:00:00Z"},
		activeB:       {Phase: "running", RunName: "second", StartedAt: "2026-02-01T00:00:00Z"},
		interruptedID: {Phase: "running", RunName: "unresolved", StartedAt: "2026-03-01T00:00:00Z"},
	}}
	write(paths.MetaFile, meta)
	write(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "next", Command: []string{"true"}}}})
	for id, lifecycle := range meta.Runs {
		runDir := filepath.Join(paths.RunsDir, id)
		write(filepath.Join(runDir, "commands.json"), model.Queue{Commands: []model.QueuedCommand{{ID: "shared", Name: id, Command: []string{"true"}}}})
		if err := state.SaveContext(state.NewStore(0o755, 0o644), runDir, model.RunContext{CWD: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
		if id == interruptedID {
			continue
		}
		lockPath, err := state.RunLockPath(paths, id)
		if err != nil {
			t.Fatal(err)
		}
		write(lockPath, model.LockInfo{RunID: id, PID: os.Getpid(), RunName: lifecycle.RunName, StartedAt: lifecycle.StartedAt})
		dir, err := state.SupervisorDir(paths, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		release, err := serverinternal.Acquire(dir, 0o644)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(release)
	}
	for _, id := range []string{historyOld, historyNew} {
		write(filepath.Join(paths.RunsDir, id, "commands.json"), model.Queue{})
		write(filepath.Join(paths.RunsDir, id, "summary.json"), model.RunSummary{
			RunID: id, Status: "finished", StartedAt: "2026-12-01T00:00:00Z",
		})
	}
	handler := Handler(testOptions(paths.BaseDir, false))
	response := serveWebGet(t, handler, "/api/state")
	var index webprojection.State
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &index) != nil || len(index.Queues) != 1 {
		t.Fatalf("index = %d: %s", response.Code, response.Body.String())
	}
	projection := index.Queues[0]
	if len(projection.ActiveRuns) != 2 || len(projection.InterruptedRuns) != 1 || len(projection.Servers) != 2 ||
		projection.RunningRunID != "" || projection.RunnerPID != 0 || projection.Server.PID != 0 || len(projection.Runs) != 5 {
		t.Fatalf("concurrent index = %+v", projection)
	}
	for _, run := range projection.Runs {
		if lifecycle, open := meta.Runs[run.RunID]; open {
			if run.RunName != lifecycle.RunName || run.StartedAt != model.FormatDisplayTimestamp(lifecycle.StartedAt) {
				t.Fatalf("borrowed sibling metadata: %+v", run)
			}
			if run.RunID == interruptedID {
				if run.Lifecycle != "interrupted" || run.Running {
					t.Fatalf("interrupted run = %+v", run)
				}
			} else if !run.Running || len(run.Jobs) != 1 || run.Jobs[0].Name != run.RunID {
				t.Fatalf("active run missing its details: %+v", run)
			}
		} else if run.Jobs != nil || run.Running {
			t.Fatalf("history unnecessarily loaded or marked active: %+v", run)
		}
	}
	response = serveWebGet(t, handler, "/api/project?project_name=demo")
	var overview webprojection.QueueState
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &overview) != nil ||
		len(overview.ActiveRuns) != 2 || len(overview.Queue.Commands) != 1 || overview.Queue.Commands[0].ID != "next" {
		t.Fatalf("project overview = %d: %s", response.Code, response.Body.String())
	}
	response = serveWebGet(t, handler, "/api/run?project_name=demo&run_id="+activeB)
	var exact webprojection.Run
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &exact) != nil ||
		exact.RunID != activeB || !exact.Running || exact.RunName != "second" {
		t.Fatalf("exact run = %d: %s", response.Code, response.Body.String())
	}
	full, err := siteFor(paths.BaseDir).loadWebState(paths.BaseDir)
	if err != nil || len(full.Queues) != 1 || len(full.Queues[0].ActiveRuns) != 2 || len(full.Queues[0].Runs) != 5 {
		t.Fatalf("static projection = %+v, %v", full, err)
	}
	records, err := historySearchLoader{site: siteFor(paths.BaseDir)}.project(webBaseDir{ID: "fixture", Path: paths.BaseDir}, "demo", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, record := range records {
		lifecycle, open := meta.Runs[record.RunID]
		if !open {
			continue
		}
		status := "running"
		if record.RunID == interruptedID {
			status = "interrupted"
		}
		if record.RunStatus != status || record.RunName != lifecycle.RunName || record.RunStarted != lifecycle.StartedAt {
			t.Fatalf("history search borrowed sibling state: %+v", record)
		}
	}
	before := projection.Revision
	delete(meta.Runs, activeA)
	write(paths.MetaFile, meta)
	lockPath, err := state.RunLockPath(paths, activeA)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(lockPath); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(paths.RunsDir, activeA, "summary.json"), model.RunSummary{RunID: activeA, Status: "finished"})
	after, err := siteFor(paths.BaseDir).loadWebIndexProject(paths.BaseDir, "demo")
	if err != nil || len(after.ActiveRuns) != 1 || after.RunningRunID != activeB || after.Revision == before {
		t.Fatalf("sibling completion projection = %+v, %v", after, err)
	}
}

func TestWebRunDetachedClientLabels(t *testing.T) {
	for _, test := range []struct {
		name, mode, reason, label string
	}{
		{"async", model.RunClientModeAsync, model.RunClientReasonAsync, "detached (async)"},
		{"ctrl-d", model.RunClientModeSync, model.RunClientReasonCtrlD, "detached (Ctrl-D)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			const runID = "20261009-120000-12345678"
			paths := writeWebDetachedRun(t, runID, test.mode, test.reason)
			handler := Handler(testOptions(paths.BaseDir, false))
			for _, endpoint := range []string{"/api/state", "/api/project?project_name=demo", "/api/run?project_name=demo&run_id=" + runID} {
				response := serveWebGet(t, handler, endpoint)
				if response.Code != http.StatusOK {
					t.Fatalf("GET %s = %d: %s", endpoint, response.Code, response.Body.String())
				}
				if body := response.Body.String(); !strings.Contains(body, `"client_label":"`+test.label+`"`) {
					t.Fatalf("GET %s = %s; want client_label %q", endpoint, body, test.label)
				}
			}
		})
	}
}

func writeWebDetachedRun(t *testing.T, runID, mode, reason string) state.ProjectPaths {
	t.Helper()
	paths, err := state.ResolveProjectPaths(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	for path, value := range map[string]any{
		paths.QueueFile: model.Queue{},
		paths.MetaFile:  model.Meta{Phase: "running", LastRunID: runID},
		paths.LockFile:  model.LockInfo{PID: os.Getpid(), RunID: runID, Host: host},
		filepath.Join(paths.RunsDir, runID, "commands.json"):               model.Queue{},
		filepath.Join(paths.RunsDir, runID, state.RunClientStatusFileName): model.RunClientStatus{Mode: mode, State: model.RunClientDetached, Reason: reason},
	} {
		if err := state.WriteJSON(path, value); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func TestWebRunStatusRuntime(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(htmlPath, []byte(testSite().webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
let detail = null;
const requests = [];
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async url => {
      if (url === '/api/state') return {ok: true, json: async () => ({base_dir: '/state', projects: []})};
      requests.push(url);
      assert.equal(url, '/api/run?project_name=default&run_id=run-1');
      return {ok: detail !== null, json: async () => detail};
    };
  },
});
setTimeout(async () => {
  try {
    const window = dom.window;
    if (process.argv[2] === 'concurrent') {
      const project = {
        project_name: 'default', queue: {commands: [{id: 'next'}]},
        active_runs: [{run_id: 'run-1', pid: 11}, {run_id: 'run-2', pid: 22}],
        interrupted_runs: [{run_id: 'unresolved'}],
        servers: [{instance_id: 'run-1', pid: 11, pid_file_exists: true}, {instance_id: 'run-2', pid: 22, pid_file_exists: true}],
        runs: [
          {run_id: 'run-1', lifecycle: 'running', running: true},
          {run_id: 'run-2', lifecycle: 'running', running: true},
          {run_id: 'unresolved', lifecycle: 'interrupted', running: false},
        ],
      };
      window.renderOverview([project]);
      const summary = window.document.getElementById('summary').textContent;
      assert(summary.includes('2 running') && summary.includes('1 interrupted'), summary);
      assert(window.document.querySelector('.delete-project-row').disabled);
      const runtime = window.projectRuntimeHTML(project);
      for (const text of ['run-1', 'run-2', 'unresolved', 'PID 11', 'PID 22', 'may still be running'])
        assert(runtime.includes(text), runtime);
      window.eval('runDetailCache.set("default/run-1", {run_id: "run-1", lifecycle: "finished", running: false, jobs: []})');
      detail = {run_id: 'run-1', lifecycle: 'running', running: true, jobs: [{id: 'current'}]};
      requests.length = 0;
      await window.refreshSelectedRun({projects: [project]}, 'default', 'run-1', new Set());
      assert.equal(requests.length, 1, 'a concurrent active run stopped polling');
      window.eval('projectStateCache.set("default", {active_runs: [], interrupted_runs: [], servers: []})');
      const merged = window.mergeWebIndex({projects: [project]}).projects[0];
      assert.equal(merged.active_runs.length, 2);
      assert.equal(merged.interrupted_runs.length, 1);
      assert.equal(merged.servers.length, 2);
    } else if (process.argv[2] === 'queue') {
      const runs = [
        {run_id: 'interrupted', status: 'running', lifecycle: 'interrupted', running: false, client_status: {state: 'detached', reason: 'disconnect'}},
        {run_id: 'incomplete', status: 'running', lifecycle: 'incomplete', running: false},
        {run_id: 'active', status: 'running', lifecycle: 'running', running: true, client_status: {state: 'attached'}},
        {run_id: 'finished', status: 'failed', lifecycle: 'finished', finished_at: 'done', exit_code: 7, client_label: 'server <label>', client_status: {state: 'completed', mode: 'sync'}},
        {run_id: 'legacy', status: 'failed', finished_at: 'done', exit_code: 3},
        {run_id: 'async', lifecycle: 'running', client_status: {state: 'detached', mode: 'async', reason: 'async'}},
        {run_id: 'ctrl-d', lifecycle: 'running', client_status: {state: 'detached', mode: 'sync', reason: 'ctrl-d'}},
        {run_id: 'server-async', lifecycle: 'running', client_label: 'detached (async)', client_status: {state: 'attached'}},
      ];
      runs[0].interruption = {
        message: 'coordinator stopped by signal SIGTERM <img src=x onerror=alert(1)>; 2 jobs never submitted, 1 running, 0 unknown',
        recovery: process.argv[3],
      };
      window.renderQueue({project_name: 'default', queue: {commands: []}, runs});
      const rows = [...window.document.querySelectorAll('#app tbody tr')];
      assert.equal(rows.length, runs.length);
      // Cells by column name, so the test does not depend on column order.
      const columns = [...window.document.querySelectorAll('#app thead th')].map(th => th.dataset.sort);
      const cell = (row, key) => row.children[columns.indexOf(key)];
      const states = ['interrupted', 'incomplete', 'running', 'finished', 'failed', 'running', 'running', 'running'];
      const tones = ['warn', 'off', 'run', 'ok', 'bad', 'run', 'run', 'run'];
      rows.forEach((row, index) => {
        const pill = cell(row, 'status').querySelector('span');
        assert.equal(pill.textContent, states[index] + (runs[index].running ? ' ...' : ''));
        assert(pill.classList.contains('status-pill') && pill.classList.contains('tone-' + tones[index]));
        if (index < 2) assert(!pill.classList.contains('tone-run'));
      });
      assert.equal(cell(rows[0], 'client').textContent, 'detached (disconnect)');
      assert.equal(cell(rows[1], 'client').textContent, 'unknown');
      assert.equal(cell(rows[2], 'client').textContent, 'attached');
      assert.equal(cell(rows[3], 'client').textContent, 'server <label>');
      assert.equal(cell(rows[3], 'exit').textContent, '7');
      assert.equal(cell(rows[4], 'exit').textContent, '3');
      assert.equal(cell(rows[5], 'client').textContent, 'detached (async)');
      assert.equal(cell(rows[6], 'client').textContent, 'detached (Ctrl-D)');
      assert.equal(cell(rows[7], 'client').textContent, 'detached (async)');
      const interruption = cell(rows[0], 'status').querySelector('.run-interruption');
      assert(interruption.textContent.includes(runs[0].interruption.message));
      assert.equal(interruption.querySelector('pre').textContent, runs[0].interruption.recovery);
      assert(interruption.textContent.includes('rotari continue --run-id interrupted --dry-run'));
      assert(interruption.textContent.includes('rotari run --unfinished'));
      assert.equal(interruption.querySelector('img'), null, 'interruption evidence became HTML');
      assert(window.document.getElementById('summary').textContent.includes('1 running'));
      window.renderRun({project_name: 'default', queue: {commands: []}, runs: [{...runs[0], jobs: []}]}, 'interrupted');
      assert(window.document.getElementById('summary').textContent.includes(runs[0].interruption.message));
      assert(window.document.getElementById('summary').textContent.includes(runs[0].interruption.recovery));
      assert.equal(window.document.querySelector('.run-interruption img'), null);
      window.renderRun({project_name: 'default', queue: {commands: []}, runs: [{...runs[3], jobs: []}]}, 'finished');
      const summary = window.document.getElementById('summary').textContent;
      assert(summary.includes('Status: failed'), 'summary outcome was lost');
      assert(summary.includes('Lifecycle: finished'));
      assert(summary.includes('Client: server <label>'));
      for (const [index, label] of [[5, 'detached (async)'], [6, 'detached (Ctrl-D)'], [7, 'detached (async)']]) {
        window.renderRun({project_name: 'default', queue: {commands: []}, runs: [{...runs[index], jobs: []}]}, runs[index].run_id);
        assert(window.document.getElementById('summary').textContent.includes('Client: ' + label));
      }
    } else {
      const index = {projects: [{project_name: 'default', runs: []}]};
      const active = new Set();
      for (const lifecycle of ['interrupted', 'incomplete']) {
        window.eval('runDetailCache.clear()');
        requests.length = 0;
        for (let version = 1; version <= 3; version++) {
          detail = {run_id: 'run-1', status: 'running', lifecycle, running: false, jobs: [{id: 'job-' + version}]};
          await window.refreshSelectedRun(index, 'default', 'run-1', active);
          assert.equal(requests.length, version, lifecycle + ' stopped polling');
          assert.equal(window.mergeWebIndex(index).projects[0].runs[0].jobs[0].id, 'job-' + version);
        }
        detail = null;
        await window.refreshSelectedRun(index, 'default', 'run-1', active);
        assert.equal(requests.length, 4, 'transient failure was not requested');
        assert.equal(window.mergeWebIndex(index).projects[0].runs[0].jobs[0].id, 'job-3', 'transient failure discarded cached details');
        detail = {run_id: 'run-1', status: 'finished', lifecycle: 'finished', running: false, jobs: [{id: 'final'}]};
        await window.refreshSelectedRun(index, 'default', 'run-1', active);
        assert.equal(requests.length, 5, 'did not recover after transient failure');
        assert.equal(window.mergeWebIndex(index).projects[0].runs[0].jobs[0].id, 'final');
        await window.refreshSelectedRun(index, 'default', 'run-1', active);
        assert.equal(requests.length, 5, 'finalized run was fetched again');
      }
      for (const status of ['finished', 'failed']) {
        window.eval('runDetailCache.clear()');
        requests.length = 0;
        detail = {run_id: 'run-1', status, running: false, jobs: []};
        await window.refreshSelectedRun(index, 'default', 'run-1', active);
        await window.refreshSelectedRun(index, 'default', 'run-1', active);
        assert.equal(requests.length, 1, 'legacy finalized run was fetched again');
      }
    }
    assert.deepEqual(errors, []);
  } catch (error) {
    console.error(error.stack || String(error));
    process.exitCode = 1;
  } finally {
    dom.window.close();
  }
}, 0);
`
	for _, name := range []string{"queue", "cache", "concurrent"} {
		t.Run(name, func(t *testing.T) {
			if output, err := exec.Command("node", "-e", script, htmlPath, name, runview.InterruptionRecovery("interrupted", "")).CombinedOutput(); err != nil {
				t.Fatalf("run status runtime check failed: %v\n%s", err, output)
			}
		})
	}
}
