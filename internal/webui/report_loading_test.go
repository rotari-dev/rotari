package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Usage and Host report show the turning rotari mark in place of their panels
// while they have no report, the last report dimmed while another loads, and
// neither once a report or an error arrives.
func TestReportPagesShowLoading(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(htmlPath, []byte(siteFor(t.TempDir()).webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const html = fs.readFileSync(process.argv[1], 'utf8');
const [, , name] = process.argv;
const now = '2026-12-23T09:00:00Z';
const group = { by: { project: 'asr' }, runs: 1, projects: 1, jobs: 1, attempts: 1, failed: 0, running: 0,
  wall_seconds: 60, succeeded_wall_seconds: 60, failed_wall_seconds: 0, other_wall_seconds: 0,
  cpu_hours: 0, gpu_hours: 0, attempt_rows: [] };
const pages = {
  usage: { path: '/usage/', api: '/api/usage', text: 'Computing usage…', content: '.usage-groups',
    report: { by: ['project'], since: '30d', computed_at: now, tag_keys: [], groups: [group], total: group } },
  hosts: { path: '/hosts/', api: '/api/hosts', text: 'Reading runs…', content: '.hosts-hosts',
    report: { since: '2026-12-16T09:00:00Z', until: now, runs: 1, problems: [],
      hosts: [{ host: 'gpu12', attempts: 1, failed: 0, quick_failed: 0, succeeded: 1, running: 0, last_seen: now }] } },
};
const settle = () => new Promise((resolve) => setTimeout(resolve, 50));
(async () => {
  const { path, api, text, content, report } = pages[name];
  const errors = [];
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', (error) => errors.push(error.stack || String(error)));
  let answer = null;
  const dom = new JSDOM(html, {
    runScripts: 'dangerously', url: 'http://127.0.0.1' + path, virtualConsole, pretendToBeVisual: true,
    beforeParse(window) {
      window.setInterval = () => 1;
      window.fetch = (input) => {
        const url = String(input);
        if (url.split('?')[0] === api) return new Promise((resolve) => { answer = resolve; });
        if (url === '/api/state') return Promise.resolve({ ok: true, json: async () => ({ projects: [] }) });
        if (url === '/api/probe-hosts') return Promise.resolve({ ok: true, json: async () => ({ enabled: false, can_edit: false, basedirs: [] }) });
        if (url.startsWith('/api/projects')) return Promise.resolve({ ok: true, json: async () => ({ projects: [] }) });
        return Promise.reject(new Error('unexpected fetch: ' + url));
      };
    },
  });
  const { window } = dom, { document } = window;
  // jsdom does not load the page's linked stylesheets.
  const style = document.createElement('style');
  style.textContent = ['web_styles.css', 'web_shell.css'].map((file) => fs.readFileSync('assets/' + file, 'utf8')).join('\n');
  document.head.append(style);
  await settle();
  const page = document.querySelector('.' + name + '-page');
  const loading = page.querySelector('.report-loading');
  const status = page.querySelector('.' + name + '-computed');
  const refresh = page.querySelector('.' + name + '-refresh');
  const shown = (element) => window.getComputedStyle(element).display !== 'none';
  const panels = [...page.querySelectorAll('.report-panel')];
  assert.equal(panels.length, 2);
  const waitsWithMark = () => {
    assert.equal(page.getAttribute('aria-busy'), 'true');
    assert(shown(loading), 'no loading mark');
    assert.equal(loading.textContent.trim(), text);
    assert(loading.querySelector('.page-loading-mark .brand-icon'));
    assert.equal(status.textContent, '');
    assert(panels.every((panel) => !shown(panel)), 'an empty panel shows while waiting');
    assert(shown(page.querySelector('.' + name + '-controls')), 'the options are hidden while waiting');
  };
  const finished = () => {
    assert.equal(page.getAttribute('aria-busy'), 'false');
    assert(!shown(loading), 'the loading mark stayed');
    assert(!page.classList.contains('report-busy'), 'the panels stayed dimmed');
  };
  waitsWithMark();

  answer({ ok: true, json: async () => report });
  await settle();
  finished();
  assert(page.querySelector(content), 'the report is not drawn');

  refresh.click();
  assert.equal(page.getAttribute('aria-busy'), 'true');
  assert(!shown(loading), 'the mark replaced the last report');
  assert(page.classList.contains('report-busy'));
  assert.equal(status.textContent, text);
  assert(page.querySelector(content), 'the last report went away');

  answer({ ok: false, statusText: 'Bad', text: async () => 'could not read' });
  await settle();
  finished();
  assert.equal(page.querySelector('.' + name + '-error').textContent, 'could not read');

  // After an error there is no report to dim.
  refresh.click();
  waitsWithMark();
  assert.deepEqual(errors, []);
  process.exit(0);
})().catch((error) => { console.error(error); process.exit(1); });
`
	for _, name := range []string{"usage", "hosts"} {
		t.Run(name, func(t *testing.T) {
			if output, err := exec.Command("node", "-e", script, htmlPath, name).CombinedOutput(); err != nil {
				t.Fatalf("%s loading: %v\n%s", name, err, output)
			}
		})
	}
}
