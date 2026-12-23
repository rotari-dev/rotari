package webui

import (
	"net/http/httptest"
	"os/exec"
	"testing"
	"time"
)

// Until the server and the basedirs first load, Home shows the turning rotari
// mark the other pages show, not its panels; once they load, the panels show
// without it.
func TestHomeShowsLoadingMarkUntilFirstLoad(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	baseDir := t.TempDir()
	started := time.Now().Add(-time.Hour)
	writeActivityRun(t, baseDir, "train", "run-1", "", started, started.Add(time.Minute))
	server := httptest.NewServer(Handler(testOptions(baseDir, true)))
	defer server.Close()
	script := `
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const base = process.argv[1];
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
(async () => {
  const html = await (await fetch(base + '/')).text();
  let release;
  const held = new Promise((resolve) => { release = resolve; });
  const errors = [];
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', (error) => errors.push(error.stack || String(error)));
  const dom = new JSDOM(html, {
    runScripts: 'dangerously', url: base + '/', virtualConsole,
    beforeParse(window) {
      // Home's basedirs wait until released.
      window.fetch = async (input, init) => {
        const url = new URL(String(input), base);
        if (url.pathname === '/api/activity') await held;
        return fetch(url, init);
      };
      window.setInterval = () => 1;
    },
  });
  const document = dom.window.document;
  const page = () => document.querySelector('.home-page');
  const until = async (check, what) => {
    for (let tries = 0; tries < 300 && !check(); tries++) await wait(30);
    assert.ok(check(), what());
  };
  await until(() => page(), () => 'no Home page: ' + document.getElementById('app').innerHTML.slice(0, 300));
  await wait(300);
  const loading = page().querySelector('.page-loading.home-loading');
  assert.equal(loading?.getAttribute('role'), 'status');
  assert.equal(loading.textContent.trim(), 'Loading Home…');
  assert.ok(loading.querySelector('.page-loading-mark .brand-icon'));
  assert.ok(page().classList.contains('home-pending'));
  assert.equal(page().getAttribute('aria-busy'), 'true');
  assert.doesNotMatch(page().textContent, /Loading…/);

  release();
  await until(() => !page().querySelector('.home-loading'), () => 'still loading: ' + page().outerHTML.slice(0, 300));
  assert.ok(!page().classList.contains('home-pending'));
  assert.equal(page().getAttribute('aria-busy'), 'false');
  await until(() => page().querySelector('.home-basedirs-table'), () => 'no basedirs: ' + page().textContent);
  assert.match(page().querySelector('.home-server').textContent, /PID/);
  assert.deepEqual(errors, []);
  dom.window.close();
  process.exit(0);
})().catch((error) => { console.error(error); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, server.URL).CombinedOutput(); err != nil {
		t.Fatalf("Home loading in a browser: %v\n%s", err, output)
	}
}
