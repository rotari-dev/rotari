package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The Runs table of a project page names the code of each run, lights the
// runs of the same code, and sorts one change's runs together.
func TestWebRunsTableShowsSources(t *testing.T) {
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
const jj = (change, commit) => ({ root: '/w', vcs: 'jj', change_id: change, commit_id: commit });
const run = (n, extra) => ({ run_id: 'run-' + n, lifecycle: 'finished', exit_code: 0, client_status: {}, started_at: '2027-01-01T00:00:0' + n + 'Z', ...extra });
const runs = [
  run(1, { sources: [jj('zzzzzzzzzzzzzzzz', 'aaaaaaaaaaaaaaaa')], source_labels: ['label one'], source_key: 'A' }),
  run(2, { sources: [{ root: '/w', vcs: 'git', commit_id: '123456789012345', dirty: true, untracked: 1 }], source_labels: ['<b>two</b>'] }),
  run(3, { sources: [jj('zzzzzzzzzzzzzzzz', 'bbbbbbbbbbbbbbbb')], source_labels: ['label three'], source_key: 'B' }),
  run(4, { sources: [jj('zzzzzzzzzzzzzzzz', 'aaaaaaaaaaaaaaaa'), { root: '/x', vcs: 'git', error: 'gone' }], source_labels: ['label four', 'other'], source_key: 'A' }),
  run(5, {}),
  run(6, { source_error: 'failed to read <sources>' }),
  run(7, { sources: [{ root: '/w', vcs: 'git', error: 'git: failed' }], source_labels: ['git unknown (git: failed) in /w'] }),
];
const project = { project_name: 'demo', _loaded: true, runs, run_order: runs.map(r => r.run_id).reverse(), queue: { commands: [] } };
const state = { base_dir: '/state', projects: [project] };
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously', url: 'http://127.0.0.1/project/demo', virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async () => ({ ok: true, json: async () => state, text: async () => '{}' });
  },
});
setTimeout(() => {
  try {
    const window = dom.window, document = window.document;
    const table = document.querySelector('.project-runs');
    const row = n => [...table.querySelectorAll('tbody tr')].find(tr => tr.querySelector('.run-id').textContent.includes('run-' + n));
    const cell = n => row(n).querySelector('.source-cell');
    const title = n => cell(n).title || cell(n).dataset.tooltipTitle;
    assert.equal(cell(1).textContent, 'zzzzzzzzzzzzaaaaaaaaaaaa');
    assert.equal(cell(2).textContent, '123456789012uncommitted changes · 1 untracked path');
    assert(cell(4).textContent.endsWith('aaaaaaaaaaaa · +1 repository'));
    assert.equal(cell(5).textContent, '-');
    assert.equal(cell(6).textContent, 'unreadable');
    assert.equal(title(6), 'failed to read <sources>');
    assert.equal(cell(7).textContent, 'unknown');
    assert(title(1).includes('label one') && title(1).includes('Same code as 1 other run.'), title(1));
    assert(title(2).includes('<b>two</b>') && title(2).includes('does not show'), title(2));
    assert(title(3).includes('No other run'), title(3));

    const lit = () => [1, 2, 3, 4, 5, 6, 7].filter(n => row(n).classList.contains('same-source'));
    const over = n => cell(n).dispatchEvent(new window.MouseEvent('mouseover', { bubbles: true }));
    over(1);
    assert.deepEqual(lit(), [1, 4]);
    over(2);
    assert.deepEqual(lit(), [], 'runs without a key are not the same code');
    cell(4).dispatchEvent(new window.FocusEvent('focusin', { bubbles: true }));
    assert.deepEqual(lit(), [1, 4]);
    table.dispatchEvent(new window.MouseEvent('mouseleave'));
    assert.deepEqual(lit(), []);

    table.querySelector('th[data-sort="source"]').click();
    const order = [...table.querySelectorAll('tbody tr')].map(tr => Number(tr.querySelector('.run-id').textContent.match(/run-(\d)/)[1]));
    const place = n => order.indexOf(n);
    assert.equal(Math.abs(place(1) - place(4)), 1, 'order ' + order);
    assert.equal(Math.max(place(1), place(3), place(4)) - Math.min(place(1), place(3), place(4)), 2, 'order ' + order);
    assert.deepEqual(order.slice(-2).sort(), [5, 6]);
    if (errors.length) throw new Error(errors.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
}, 100);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("runs table check failed: %v\n%s", err, output)
	}
}
