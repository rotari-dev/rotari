package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
)

// A run page draws the run's dependencies as one node per job, array, or
// matrix, and pointing at a cell lights the matching jobs and what a failure
// blocked.
func TestWebRunViewDrawsDependencyGraph(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	t.Setenv("ROTARI_MASTERDIR", t.TempDir())
	baseDir := t.TempDir()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, "default")
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--job-name", "prepare", "--", "true"},
		{"--job-name", "train", "--depends-on", "prepare", "--matrix", "LR=a,b", "--matrix", "SEED=1,2", "--", "/bin/sh", "-c", `[ "$LR$SEED" != b1 ]`},
		{"--job-name", "eval", "--depends-on-task", "train", "--matrix", "LR=a,b", "--matrix", "SEED=1,2", "--", "/bin/sh", "-c", "true"},
		{"--job-name", "report", "--depends-on", "eval", "--", "/bin/sh", "-c", ": report"},
		{"--job-name", "cleanup", "--depends-on-finished", "train", "--", "/bin/sh", "-c", ": cleanup"},
		{"--job-name", "many", "--depends-on", "prepare", "--array", "1-201", "--", "/bin/sh", "-c", ": many"},
		{"--job-name", "alone", "--", "/bin/sh", "-c", ": alone"},
	} {
		if code := cmdAdd(append([]string{"--basedir", baseDir, "--project-name", "default", "--quiet"}, args...)); code != 0 {
			t.Fatalf("cmdAdd(%v) exit = %d", args, code)
		}
	}
	executeMixedRun(paths, "run-1", "", 16, 1, 0, "", nil, "", nil, "", true, nil, nil)
	if err := writeJSON(paths.QueueFile, model.Queue{}); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	statePath, htmlPath := filepath.Join(dir, "state.json"), filepath.Join(dir, "index.html")
	if err := os.WriteFile(statePath, webTestRunState(t, baseDir, "default", "run-1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(htmlPath, []byte(webGet(t, baseDir, "/")), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('assert');
const { JSDOM, VirtualConsole } = require('jsdom');
const state = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/project/default/run/run-1',
  virtualConsole,
  beforeParse(window) {
    window.fetch = async input => {
      const path = new URL(input, window.location.href).pathname;
      if (path.endsWith('/api/project')) return {ok: true, json: async () => state.projects[0]};
      if (path.endsWith('/api/run')) return {ok: true, json: async () => state.projects[0].runs[0]};
      return {ok: true, json: async () => state, text: async () => ''};
    };
    window.setInterval = () => 1;
  },
});
setTimeout(() => {
  const { document } = dom.window;
  assert.deepStrictEqual(errors, []);
  const section = document.querySelector('.job-graph');
  assert(section && !section.classList.contains('collapsed'), 'the graph is missing or closed');
  assert(section.textContent.includes('1 job without dependencies not shown'));
  const node = name => Array.from(section.querySelectorAll('.graph-node')).find(item => item.querySelector('.graph-name').textContent === name);
  const tones = name => Array.from(node(name).querySelectorAll('.graph-cell')).map(cell => cell.className.match(/tone-(\w+)/)[1]);
  assert.strictEqual(node('alone'), undefined);
  assert.deepStrictEqual(tones('train'), ['ok', 'ok', 'bad', 'ok']);
  assert.deepStrictEqual(tones('eval'), ['ok', 'ok', 'warn', 'ok']);
  assert.deepStrictEqual(tones('many'), ['ok'], 'an array of 201 tasks is a bar');
  assert.strictEqual(node('eval').querySelector('.graph-detail').textContent, 'LR × SEED · 3/4');
  const left = name => parseFloat(node(name).style.left);
  assert(left('prepare') < left('train') && left('train') < left('eval') && left('eval') < left('report'));
  assert.strictEqual(left('cleanup'), left('eval'));
  const edges = Array.from(section.querySelectorAll('.graph-canvas .graph-edge'));
  assert.strictEqual(edges.length, 5);
  assert.strictEqual(edges.filter(edge => edge.classList.contains('partial')).length, 1);
  assert.strictEqual(edges.filter(edge => edge.classList.contains('finished')).length, 1);

  const lit = () => Array.from(section.querySelectorAll('.lit:not(.graph-edge)')).map(item => item.title || item.querySelector('.graph-name').textContent);
  const [good, , failed] = node('train').querySelectorAll('.graph-cell');
  const point = (element, type) => element.dispatchEvent(new dom.window.Event(type));
  point(failed, 'pointerenter');
  const counterpart = node('eval').querySelectorAll('.graph-cell')[2];
  assert(counterpart.title.endsWith(': blocked'), counterpart.title);
  assert.deepStrictEqual(lit().sort(), ['prepare', failed.title, counterpart.title, 'report', 'cleanup'].sort(), 'a failure lights what it blocked');
  point(failed, 'pointerleave');
  assert.deepStrictEqual(lit(), []);
  point(good, 'pointerenter');
  assert.strictEqual(lit().length, 4, 'a success lights only its neighbours: ' + lit());
  assert(!lit().includes('report'));
  // The highlight and the action box survive the page's re-render.
  failed.click();
  dom.window.eval('render()');
  assert.strictEqual(document.querySelectorAll('.job-graph .lit:not(.graph-edge)').length, 4);
  const box = document.getElementById('matrix-actions');
  assert(box && box.textContent.includes('failed'), 'the action box is missing');
  assert(box.querySelectorAll('.matrix-actions-buttons button').length > 1);
  assert.deepStrictEqual(errors, []);

  // A job that waits for a dependency is not drawn as running.
  assert.strictEqual(dom.window.eval('matrixJobState({execution_status: "pending"}, true)'), 'pending');
  assert.strictEqual(dom.window.eval('matrixJobState({execution_status: "running (recorded)"}, true)'), 'running');
  // A folded cycle, a dependency inside a node, and a long chain still get columns.
  const levels = (count, edges) => dom.window.eval('graphLevels')({nodes: Array(count).fill({}), edges: edges.map(([from, to]) => ({from, to}))});
  assert.strictEqual(new Set(levels(2, [[0, 1], [1, 0], [1, 1]])).size, 2);
  const chain = levels(20000, Array.from({length: 19999}, (_, index) => [index + 1, index]));
  assert.strictEqual(chain[0], 19999);
  process.exit(0);
}, 100);
`
	if output, err := exec.Command("node", "-e", script, htmlPath, statePath).CombinedOutput(); err != nil {
		t.Fatalf("web dependency graph check failed: %v\n%s", err, output)
	}
}
