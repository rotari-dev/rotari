package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

// The project page's Source history reads nothing until it is opened, draws
// the rows with their runs, and says what could not be read.
func TestWebSourceGraphInPage(t *testing.T) {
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
const id = c => c.repeat(40);
const run = (n, lifecycle = 'finished') => ({ run_id: 'run-' + n, run_name: n === 1 ? '<i>one</i>' : '', lifecycle, exit_code: 0, client_status: {}, started_at: '2027-01-01', sources: [{ root: '/w', vcs: 'jj', commit_id: id(String(n)) }] });
const project = { project_name: 'demo', _loaded: true, runs: [run(1), run(2, 'failed'), run(3)], run_order: ['run-3', 'run-2', 'run-1'], queue: { commands: [] } };
const state = { base_dir: '/state', projects: [project] };
const graph = { repositories: [
  { root: '/w', vcs: 'jj', lanes: 2, rows: [
    { commit_id: id('a'), change_id: 'x'.repeat(32), title: '<b>Tune</b>', lane: 0, versions: [
      { commit_id: id('a'), runs: [{ run_id: 'run-3' }] },
      { commit_id: id('1'), earlier: true, runs: [{ run_id: 'run-1', dirty: true, untracked: 2 }] } ] },
    { commit_id: id('b'), change_id: 'y'.repeat(32), lane: 1, hidden: true, versions: [{ commit_id: id('b'), runs: [{ run_id: 'run-2' }] }] },
    { folded: 12, lane: 0 },
    { commit_id: id('c'), change_id: 'w'.repeat(32), title: 'Base', lane: 0, continues: true },
  ], edges: [{ from: 0, to: 2, lane: 0 }, { from: 1, to: 3, lane: 1 }, { from: 2, to: 3, lane: 0 }] },
  { root: '/gone', vcs: 'git', error: 'no git repository at /gone', unplaced: [{ commit_id: id('d'), runs: [{ run_id: 'run-2' }] }] },
], unrecorded: 2 };
let asked = [], failing = false;
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously', url: 'http://127.0.0.1/project/demo', virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async url => {
      if (String(url).startsWith('/api/source-graph')) {
        asked.push(url);
        return failing ? { ok: false, status: 500, text: async () => 'broken' } : { ok: true, json: async () => graph };
      }
      return { ok: true, json: async () => state, text: async () => '{}' };
    };
  },
});
const settle = () => new Promise(resolve => setTimeout(resolve, 50));
setTimeout(async () => {
  try {
    const document = dom.window.document;
    const section = () => document.querySelector('#app section.source-graph');
    const toggle = () => section().querySelector('.graphic-toggle');
    assert(section().classList.contains('collapsed'));
    assert.equal(section().previousElementSibling.className, 'project-runs-section');
    assert.deepEqual(asked, []);
    toggle().click();
    await settle();
    assert.deepEqual(asked, ['/api/source-graph?project_name=demo']);

    const rows = [...section().querySelectorAll('.source-row')];
    assert.equal(rows.length, 4);
    assert(rows[0].textContent.includes('<b>Tune</b>') && !rows[0].querySelector('.source-title b'));
    const links = [...rows[0].querySelectorAll('a.source-run')];
    assert.deepEqual(links.map(a => a.getAttribute('href')), ['/project/demo/run/run-3', '/project/demo/run/run-1']);
    assert(links[1].textContent.includes('<i>one</i>') && links[1].textContent.includes('uncommitted changes'));
    assert(links[1].title.includes('2 untracked paths'));
    assert(rows[0].textContent.includes('earlier version 111111111111'));
    assert(rows[1].textContent.includes('(no description)') && rows[1].textContent.includes('abandoned'));
    assert(rows[1].querySelector('.tone-bad'));
    assert(rows[2].textContent.includes('12 commits without runs'));
    assert(rows[3].querySelector('.continues'));
    // Row 1 has its own lane and the one that passes it; row 2's turn brings lane 1 to lane 0.
    assert.equal(rows[1].querySelectorAll('.source-gutter svg path').length, 1);
    assert.equal(rows[2].querySelector('.source-gutter path').getAttribute('d').match(/M/g).length, 2);
    assert(rows[2].querySelector('path').getAttribute('d').includes('M24 0C24 7 8 7 8 14'));
    const text = section().textContent;
    assert(text.includes('The history could not be read: no git repository at /gone'));
    assert(text.includes('dddddddddddd') && text.includes('2 runs recorded no source.'));

    // Drawing the page again keeps the graph and asks nothing.
    dom.window.render();
    await settle();
    assert.equal(asked.length, 1);
    assert.equal(section().querySelectorAll('.source-row').length, 4);
    assert(!section().classList.contains('collapsed'));
    // A new run asks again, and a failure is said above what was known.
    failing = true;
    const shown = dom.window.eval('state.projects[0]');
    shown.runs.push(run(4));
    dom.window.render();
    await settle();
    assert.equal(asked.length, 2);
    assert(section().textContent.includes('could not be loaded: broken'));
    assert.equal(section().querySelectorAll('.source-row').length, 4);
    // So does opening it again.
    failing = false;
    toggle().click();
    toggle().click();
    await settle();
    assert.equal(asked.length, 3);
    assert(!section().textContent.includes('broken'));

    // A project without records has no section.
    for (const item of shown.runs) delete item.sources;
    dom.window.render();
    assert.equal(section(), null);
    if (errors.length) throw new Error(errors.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
}, 100);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("source history check failed: %v\n%s", err, output)
	}
}

// Of more commits than are placed, the latest runs' are, with every run on
// them.
func TestLatestCommitsKeepsTheLatest(t *testing.T) {
	var sources []webprojection.RecordedSource
	add := func(commit string) {
		sources = append(sources, webprojection.RecordedSource{RunID: "r", Revision: model.SourceRevision{CommitID: commit}})
	}
	for index := range sourceGraphRecorded + 3 {
		add(strings.Repeat("x", index+1))
	}
	add("x")
	placed, commits, older := latestCommits(sources)
	if len(commits) != sourceGraphRecorded || older != 3 || len(placed) != sourceGraphRecorded+1 || commits[0] != "x" {
		t.Fatalf("%d commits, %d older, %d placed", len(commits), older, len(placed))
	}
}
