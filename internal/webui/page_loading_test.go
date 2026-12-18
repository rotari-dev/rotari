package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Until /api/state first answers, a page names no page of its own: no
// "All projects" title on a run's address, only a loading indicator. A first
// answer that is an error titles the page as such, with the server's text.
func TestWebPageShowsLoadingUntilFirstState(t *testing.T) {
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
const html = fs.readFileSync(process.argv[1], 'utf8');
function open(stateResponse) {
  const errors = [];
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
  const dom = new JSDOM(html, {
    runScripts: 'dangerously',
    url: 'http://127.0.0.1/project/demo/run/run-1',
    virtualConsole,
    beforeParse(window) {
      window.setInterval = () => 1;
      window.fetch = url => String(url).endsWith('/api/state') ? stateResponse() : new Promise(() => {});
    },
  });
  return { dom, errors };
}
const pending = open(() => new Promise(() => {}));
const failing = open(async () => ({ ok: false, text: async () => 'state is unreadable' }));
setTimeout(() => {
  try {
    for (const { errors } of [pending, failing]) assert.deepEqual(errors, []);
    let document = pending.dom.window.document;
    const title = document.getElementById('page-title');
    assert.equal(title.textContent.trim(), 'Loading');
    assert.ok(title.firstElementChild.classList.contains('visually-hidden'));
    assert.equal(document.getElementById('crumbs').textContent.trim(), '');
    const loading = document.querySelector('#app > .page-loading');
    assert.equal(loading?.getAttribute('role'), 'status');
    assert.equal(loading.textContent.trim(), 'Loading…');
    assert.ok(loading.querySelector('.page-loading-mark .brand-icon'));
    assert.equal(document.getElementById('summary').textContent, '');

    document = failing.dom.window.document;
    assert.equal(document.getElementById('page-title').textContent, 'Could not load rotari state');
    assert.equal(document.getElementById('app').textContent, 'state is unreadable');
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
}, 100);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("node page loading test failed: %v\n%s", err, output)
	}
}
