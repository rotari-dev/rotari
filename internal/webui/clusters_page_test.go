package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The Scheduled page lists the clusters with what their checks found, marks
// the sidebar when one needs a look, keeps what is typed in the open form
// while the page refreshes, and saves the whole list on each change.
func TestScheduledClustersSection(t *testing.T) {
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
const listing = { enabled: true, can_edit: true, path: '/c/clusters.toml', revision: 'rev1', clusters: [
  { name: 'gpu', enabled: true, host: 'login1', rotari: 'rotari', interval: '5m', last_round_at: '2026-12-29T03:00:00Z', next_round_at: '2026-12-29T03:05:00Z',
    report: { host: 'login1', runs: [
      { project: 'p', run_id: 'r1', status: 'continued' },
      { project: 'p', run_id: 'r2', status: 'refused', code: 'environment_changed', reason: 'environment <b>differs</b>', command: 'rotari continue --run-id r2 --dry-run' },
      { project: 'p', run_id: 'r3', status: 'refused', code: 'coordinator_unknown', reason: 'supervisor elsewhere', supervisor_host: 'login2', command: 'x' } ] },
    continued: [{ at: '2026-12-29T03:00:00Z', project: 'p', run_id: 'r1' }] },
  { name: 'cpu', enabled: true, host: 'login3', rotari: 'rotari', interval: '5m', last_tried_at: '2026-12-29T03:00:00Z', error: 'could not check: ssh failed', next_round_at: '2026-12-29T03:10:00Z' },
  { name: 'idle', enabled: true, host: 'login4', rotari: 'rotari', interval: '5m', last_round_at: '2026-12-29T03:00:00Z', report: { host: 'login4', runs: [] }, next_round_at: '2026-12-29T03:05:00Z' },
] };
const posts = [], alerts = [], confirms = [], errors = [];
let refusal = null;
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously', url: 'http://127.0.0.1/scheduled/', virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.confirm = message => { confirms.push(message); return true; };
    window.alert = message => alerts.push(message);
    window.fetch = async (url, init) => {
      if (url === '/api/state') return { ok: true, json: async () => ({ base_dir: '/b', projects: [] }) };
      if (url === '/api/schedules') return { ok: true, json: async () => ({ enabled: true, can_edit: true, basedirs: [] }) };
      if (url === '/api/probe-hosts') return { ok: true, json: async () => ({ enabled: true, can_edit: true, basedirs: [] }) };
      if (url === '/api/clusters' && !init) return { ok: true, json: async () => listing };
      if (url === '/api/clusters') {
        posts.push(JSON.parse(init.body));
        if (refusal) return refusal;
        return { ok: true, json: async () => ({ ...listing, clusters: posts.at(-1).clusters.map(spec => ({ enabled: true, ...(spec.at ? {} : { interval: '5m' }), ...spec })) }) };
      }
      throw new Error('unexpected fetch: ' + url);
    };
  },
});
const settle = () => new Promise(resolve => setTimeout(resolve, 50));
(async () => {
  await settle();
  const window = dom.window, document = window.document;
  const panel = document.querySelector('.scheduled-page');
  const rows = () => [...panel.querySelectorAll('tbody tr')];
  const state = row => row.children[6].textContent;
  assert.equal(rows().length, 3);
  assert(panel.querySelector('.clusters .scheduled-about').textContent.includes('Keeps a run going when the cluster ends rotari.'));
  assert(state(rows()[0]).includes('left alone p r2: environment <b>differs</b> rotari continue --run-id r2 --dry-run'), state(rows()[0]));
  assert(state(rows()[0]).includes('Add login2 as another cluster'), state(rows()[0]));
  assert(state(rows()[0]).includes('continued p r1'), state(rows()[0]));
  assert(state(rows()[1]).includes('could not check: ssh failed'));
  assert.equal(state(rows()[2]), 'no interrupted runs');
  assert.equal(document.querySelector('.sidebar-scheduled-link').title, '2 problems to look at');

  // An open form survives a refresh, and a refused save.
  panel.querySelector('.clusters-add').click();
  let form = panel.querySelector('form');
  assert(form.textContent.includes('--save-env'));
  form.elements.name.value = 'new';
  document.querySelector('.scheduled-refresh').click();
  await settle();
  assert.equal(panel.querySelector('form').elements.name.value, 'new');
  form.elements.host.value = ' me@login5 ';
  const submit = () => form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
  refusal = { ok: false, status: 400, headers: { get: () => null }, text: async () => 'invalid host' };
  submit();
  await settle();
  assert.deepEqual(alerts, ['invalid host']);
  assert(panel.querySelector('form'));
  refusal = null;
  submit();
  await settle();
  assert.equal(posts.at(-1).revision, 'rev1');
  assert.deepEqual(posts.at(-1).clusters.map(spec => spec.name), ['gpu', 'cpu', 'idle', 'new']);
  assert.deepEqual(posts.at(-1).clusters[3], { name: 'new', host: 'me@login5' });
  assert.equal(posts.at(-1).clusters[0].report, undefined, 'a save sends what a check recorded');
  assert.equal(panel.querySelector('form'), null);
  assert(panel.textContent.includes('Cluster new saved.'));

  // An edit keeps the cluster's place and whether it is on.
  rows()[1].querySelector('.probe-hosts-toggle').click();
  await settle();
  assert.equal(posts.at(-1).clusters[1].enabled, false);
  rows()[1].querySelector('.clusters-edit').click();
  form = panel.querySelector('form');
  assert.equal(form.elements.host.value, 'login3');
  form.elements.interval.value = '1h';
  submit();
  await settle();
  assert.deepEqual(posts.at(-1).clusters[1], { enabled: false, name: 'cpu', host: 'login3', rotari: 'rotari', interval: '1h' });
  // A cluster can be checked at a time of day instead.
  rows()[1].querySelector('.clusters-edit').click();
  form = panel.querySelector('form');
  form.elements.when.value = 'at';
  form.elements.when.dispatchEvent(new window.Event('change', { bubbles: true }));
  assert.deepEqual([form.elements.interval.hidden, form.elements.at.hidden, form.elements.notify], [true, false, undefined]);
  submit();
  await settle();
  assert.equal(alerts.pop(), 'Choose the time of day.');
  form.elements.at.value = '03:30';
  submit();
  await settle();
  assert.deepEqual(posts.at(-1).clusters[1], { enabled: false, name: 'cpu', host: 'login3', rotari: 'rotari', at: '03:30' });
  assert.equal(rows()[1].children[3].textContent, 'daily at 03:30');
  rows()[0].querySelector('.clusters-delete').click();
  await settle();
  assert.equal(confirms.length, 1);
  assert.deepEqual(posts.at(-1).clusters.map(spec => spec.name), ['cpu', 'idle', 'new']);
  assert.deepEqual(errors, []);
  process.exit(0);
})().catch(error => { console.error(error); process.exit(1); });
`
	if out, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
