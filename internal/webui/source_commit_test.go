package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A commit's ID opens what the commit changed, escaped, with its website or
// the question about it, what the record lacks, and what was left out. An
// error is said in the dialog.
func TestWebCommitViewInPage(t *testing.T) {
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
const id = '1'.repeat(40), change = 'x'.repeat(32), other = 'a'.repeat(40);
const job = { id: 'j', command: ['true'], attempt_id: 'att&1', attempts: [{ id: 'att&1', source: { differs: true, revision: { root: '/w', vcs: 'git', commit_id: '2'.repeat(40) } }, source_label: 'git ' + '2'.repeat(12) + ' (clean) in /w' }] };
const project = { project_name: 'demo', _loaded: true, runs: [{ run_id: 'run-1', lifecycle: 'finished', exit_code: 0, client_status: {}, started_at: '2027-01-01', jobs: [job], sources: [{ root: '/w', vcs: 'git', commit_id: id, dirty: true }], source_labels: [] }], run_order: [], queue: { commands: [] } };
const state = { base_dir: '/state', projects: [project] };
const page = { host: 'git.example.org', repository: 'https://git.example.org/a/b', commit_id: other };
const long = Array(1600).fill('+long');
const commit = { root: '/w', vcs: 'jj', commit_id: id, change_id: change, hidden: true, message: '<b>Tune</b>\n\nwhy <i>', author: '<A>', time: '2027-01-01T00:00:00Z', parents: 2, pages: { [id]: page }, other_files: 3, files: [
  { path: '<b>.py', from: 'old.py', notes: ['rename from old.py', 'new mode 100755'], added: 1, removed: 1, lines: ['@@ -1 +1 @@', '-<img src=x>', '+new', ' kept'], cut_lines: 7 },
  { path: 'bin', binary: true, added: 0, removed: 0 },
  { path: 'long', added: 1600, removed: 0, lines: long },
] };
let failing = false;
const asked = [], errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously', url: 'http://127.0.0.1/project/demo', virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.HTMLDialogElement.prototype.showModal = function () { this.open = true; };
    window.HTMLDialogElement.prototype.close = function () { this.open = false; this.dispatchEvent(new window.Event('close')); };
    window.fetch = async url => {
      if (String(url).startsWith('/api/source-commit')) {
        asked.push(String(url));
        return failing ? { ok: false, status: 404, text: async () => 'gone <b>' } : { ok: true, json: async () => commit };
      }
      if (String(url).startsWith('/api/source-links')) return { ok: true, json: async () => ({}) };
      return { ok: true, json: async () => state, text: async () => '{}' };
    };
  },
});
const settle = () => new Promise(resolve => setTimeout(resolve, 50));
setTimeout(async () => {
  try {
    const { window } = dom, { document } = window;
    await settle();
    const dialog = () => document.querySelector('dialog.commit-view');
    document.querySelector('.project-runs .commit-open').click();
    assert(dialog().open && dialog().textContent.includes('Reading the commit'));
    await settle();
    assert.deepEqual(asked, ['/api/source-commit?project_name=demo&commit=' + id]);
    const text = dialog().textContent;
    assert.equal(dialog().querySelector('h2').textContent, '<b>Tune</b>');
    assert.equal(dialog().querySelector('.commit-message').textContent, 'why <i>');
    for (const part of [id, change, '<A>', 'uncommitted changes', 'rewritten or abandoned', 'parents merged', '6 files changed', 'old.py → <b>.py', 'new mode 100755', '7 more lines', '3 more files', 'binary'])
      assert(text.includes(part), part);
    assert(!text.includes('rename from') && !dialog().querySelector('img'));
    assert.equal(dialog().querySelector('.removed').textContent, '-<img src=x>\n');
    assert.equal(dialog().querySelector('.added').textContent, '+new\n');

    // A long file is drawn when it is opened.
    const last = [...dialog().querySelectorAll('.commit-file')].pop();
    assert(!last.open && !last.querySelector('.commit-lines'));
    last.open = true;
    await settle();
    assert.equal(last.querySelectorAll('.added').length, 1600);

    // The website is asked about here too, and then linked.
    assert(!dialog().querySelector('.commit-site-line'));
    dialog().querySelector('[data-commit-form="gitlab"]').click();
    assert.equal(dialog().querySelector('.commit-site-line a').href, page.repository + '/-/commit/' + other);
    assert(dialog().querySelector('.commit-site-line').textContent.includes('Its code may differ'));
    dialog().querySelector('.commit-view-close').click();
    assert.equal(dialog(), null);

    failing = true;
    window.history.pushState({}, '', '/project/demo/run/run-1');
    window.render();
    document.querySelector('.attempt-source .commit-open').click();
    await settle();
    assert.equal(asked[1], '/api/source-commit?project_name=demo&commit=' + '2'.repeat(40) + '&attempt_id=att%261');
    assert(dialog().textContent.includes('could not be read: gone <b>'));
    if (errors.length) throw new Error(errors.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
}, 100);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("commit view check failed: %v\n%s", err, output)
	}
}
