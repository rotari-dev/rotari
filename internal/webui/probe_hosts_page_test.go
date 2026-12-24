package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The Host report page's Scheduled probes section lists each state
// directory's schedules with their newest round linked, says when the server
// does not submit them, and saves the whole list on a toggle, an edit, an
// addition, or a deletion, asking before it drops the file's own comments.
func TestScheduledProbesSection(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	current := t.TempDir()
	other := t.TempDir()
	site := siteFor(current)
	site.BaseDirs = []string{other}
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(htmlPath, []byte(site.webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const [, html, currentPath, currentID, otherPath, otherID] = process.argv;
const nightly = { name: 'nightly', enabled: true, executor: 'slurm', partition: 'gpu', interval: '6h', pending_limit: '10m', concurrency: 2,
  last_round_at: '2026-12-23T03:00:00Z', run_id: 'r 1', next_round_at: '2026-12-23T09:00:00Z',
  last_tried_at: '2026-12-23T03:10:00Z', error: 'sinfo: not found' };
const weekly = { name: 'weekly', enabled: false, executor: 'slurm', hosts: ['n1', 'n2'], interval: '7d', pending_limit: '10m', concurrency: 2 };
let listing = { enabled: false, can_edit: true, basedirs: [
  { basedir: { id: currentID, path: currentPath, current: true, parent: '', name: 'state' }, path: currentPath + '/probe-hosts.toml',
    exists: true, revision: 'rev1', own_comments: true, schedules: [nightly, weekly] },
  { basedir: { id: otherID, path: otherPath, current: false, parent: '', name: 'other' }, path: otherPath + '/probe-hosts.toml',
    exists: false, schedules: [] },
] };
const posts = [];
let conflict = true;
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const confirms = [];
let confirmAnswer = true;
const alerts = [];
const dom = new JSDOM(fs.readFileSync(html, 'utf8'), {
  runScripts: 'dangerously', url: 'http://127.0.0.1/hosts/', virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.confirm = message => { confirms.push(message); return confirmAnswer; };
    window.alert = message => alerts.push(message);
    window.fetch = async (url, init) => {
      if (url === '/api/state') return { ok: true, json: async () => ({ base_dir: currentPath, projects: [] }) };
      if (String(url).startsWith('/api/hosts')) return { ok: true, json: async () => ({ since: '2026-12-16T09:00:00Z', until: '2026-12-23T09:00:00Z', runs: 0, hosts: [], problems: [] }) };
      if (url === '/api/probe-hosts' && !init) return { ok: true, json: async () => listing };
      if (url === '/api/probe-hosts' && init.method === 'POST') {
        const body = JSON.parse(init.body);
        posts.push(body);
        if (conflict && !body.drop_comments)
          return { ok: false, status: 409, headers: { get: name => name === 'X-Rotari-Probe-Hosts' ? 'own-comments' : null }, text: async () => 'comments' };
        listing = JSON.parse(JSON.stringify(listing));
        listing.basedirs[0].schedules = body.schedules.map(spec => ({ enabled: true, ...spec }));
        listing.basedirs[0].own_comments = false;
        listing.basedirs[0].revision = 'rev' + (posts.length + 1);
        return { ok: true, status: 200, headers: { get: () => null }, json: async () => listing };
      }
      throw new Error('unexpected fetch: ' + url);
    };
  },
});
const settle = () => new Promise(resolve => setTimeout(resolve, 100));
(async () => {
  await settle();
  const window = dom.window, document = window.document;
  const panel = document.querySelector('.hosts-page .probe-hosts');
  assert(panel, 'no Scheduled probes section');
  assert(panel.querySelector('.probe-hosts-off').textContent.includes('rotari web --allow-probe-hosts'));
  const blocks = [...panel.querySelectorAll('.probe-hosts-basedir')];
  assert.deepEqual(blocks.map(block => block.dataset.basedir), [currentID, otherID]);
  const rows = [...blocks[0].querySelectorAll('tbody tr')];
  const cells = row => [...row.cells].map(cell => cell.textContent);
  assert.deepEqual(cells(rows[0]).slice(0, 3), ['nightly', 'partition gpu', '6h']);
  assert.equal(cells(rows[0])[3], window.formatDateTime('2026-12-23T03:00:00Z') + ' r 1');
  assert.equal(rows[0].querySelector('a').getAttribute('href'), '/project/probe-hosts/run/r%201');
  assert.equal(cells(rows[0])[4], window.formatDateTime('2026-12-23T09:00:00Z'));
  assert(cells(rows[0])[5].includes('sinfo: not found'), cells(rows[0])[5]);
  assert.deepEqual(cells(rows[1]).slice(0, 6), ['weekly', 'n1, n2', '7d', '-', '-', 'off']);
  assert(rows[1].classList.contains('probe-hosts-disabled'));
  assert(blocks[1].textContent.includes('No schedules (no ' + otherPath + '/probe-hosts.toml).'));

  // Turning a schedule off saves the whole list with it off; the file's own
  // comments are dropped only after the user agrees.
  rows[0].querySelector('.probe-hosts-toggle').click();
  await settle();
  assert.equal(posts.length, 2);
  assert.equal(confirms.length, 1);
  assert(confirms[0].includes('holds comments of its own'), confirms[0]);
  assert.deepEqual(posts.map(post => post.drop_comments), [false, true]);
  assert.equal(posts[1].revision, 'rev1');
  assert.equal(posts[1].basedir, currentID);
  assert.deepEqual(posts[1].schedules.map(spec => [spec.name, spec.enabled]), [['nightly', false], ['weekly', false]]);
  assert.equal(posts[1].schedules[0].run_id, undefined, 'a save sends what the scheduler recorded');
  assert(panel.querySelector('.probe-hosts-message').textContent.includes('Schedule nightly turned off.'));
  conflict = false;

  // A new schedule takes what the form gives and leaves the rest to defaults.
  panel.querySelector('[data-basedir="' + currentID + '"] .probe-hosts-add').click();
  let form = panel.querySelector('.probe-hosts-form');
  form.elements.name.value = 'quick';
  form.elements.hosts.value = 'n3\n\n n4 ';
  form.elements.concurrency.value = 'two';
  form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
  await settle();
  assert.deepEqual(alerts, ['concurrency must be a whole number']);
  assert.equal(posts.length, 2);
  form.elements.concurrency.value = '1';
  form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
  await settle();
  assert.equal(posts.length, 3);
  assert.equal(posts[2].revision, 'rev3');
  assert.deepEqual(posts[2].schedules[2], { name: 'quick', enabled: true, hosts: ['n3', 'n4'], concurrency: 1 });
  assert.equal(panel.querySelector('.probe-hosts-form'), null);

  // Editing keeps the schedule's place; cancelled deletion saves nothing.
  panel.querySelectorAll('.probe-hosts-edit')[1].click();
  form = panel.querySelector('.probe-hosts-form');
  assert.equal(form.elements.name.value, 'weekly');
  assert.equal(form.elements.hosts.value, 'n1\nn2');
  assert.equal(form.elements.enabled.checked, false);
  form.elements.interval.value = '1d';
  form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
  await settle();
  assert.deepEqual(posts[3].schedules.map(spec => spec.name), ['nightly', 'weekly', 'quick']);
  assert.equal(posts[3].schedules[1].interval, '1d');
  assert.equal(posts[3].schedules[1].executor, 'slurm');
  confirmAnswer = false;
  panel.querySelectorAll('.probe-hosts-delete')[0].click();
  await settle();
  assert.equal(posts.length, 4);
  confirmAnswer = true;
  panel.querySelectorAll('.probe-hosts-delete')[0].click();
  await settle();
  assert.deepEqual(posts[4].schedules.map(spec => spec.name), ['weekly', 'quick']);

  // The state directory chosen above keeps only its schedules.
  const basedir = document.querySelector('.hosts-basedir');
  basedir.value = otherID;
  basedir.dispatchEvent(new window.Event('change'));
  await settle();
  assert.deepEqual([...panel.querySelectorAll('.probe-hosts-basedir')].map(block => block.dataset.basedir), [otherID]);
  if (errors.length) throw new Error(errors.join('\n'));
  process.exit(0);
})().catch(error => { console.error(error.stack || String(error)); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, htmlPath, current, basedirID(current), other, basedirID(other)).CombinedOutput(); err != nil {
		t.Fatalf("scheduled probes check failed: %v\n%s", err, output)
	}
}
