package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The Scheduled page lists each state
// directory's node probes in one table with their newest round linked, says when the server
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
  runScripts: 'dangerously', url: 'http://127.0.0.1/scheduled/', virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.confirm = message => { confirms.push(message); return confirmAnswer; };
    window.alert = message => alerts.push(message);
    window.fetch = async (url, init) => {
      if (url === '/api/state') return { ok: true, json: async () => ({ base_dir: currentPath, projects: [] }) };
      if (url === '/api/schedules') return { ok: true, json: async () => ({ enabled: listing.enabled, can_edit: true, basedirs: [] }) };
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
  const scrolls = [];
  window.HTMLElement.prototype.scrollIntoView = function () { scrolls.push(this.className); };
  const panel = document.querySelector('.scheduled-page');
  assert(panel, 'no list of scheduled tasks');
  assert.equal(document.getElementById('page-title').textContent, 'Scheduled');
  assert(document.querySelector('.sidebar-scheduled-link').classList.contains('active'));
  // Each kind of task says what it is for.
  const about = section => document.querySelector('.scheduled-page ' + section + ' .scheduled-about').textContent;
  assert(about('.probe-hosts').includes('Finds a broken node before your jobs do.'));
  assert.equal(document.querySelector('.scheduled-page .probe-hosts .scheduled-about a').getAttribute('href'), '/hosts/');
  assert(panel.querySelector('.scheduled-off').textContent.includes('--allow-exec=false'));
  assert.equal(panel.querySelector('.scheduled-off').hidden, false);
  // A server that runs no task marks none as failing and says no time.
  assert(!document.querySelector('.sidebar-scheduled-link').classList.contains('scheduled-failing'));
  assert.equal(document.querySelector('.scheduled-looked').textContent, '');
  const rows = [...panel.querySelectorAll('tbody tr')];
  assert.deepEqual(rows.map(row => row.dataset.basedir), [currentID, currentID]);
  const cells = row => [...row.cells].map(cell => cell.textContent);
  assert.deepEqual(cells(rows[0]).slice(0, 2), ['On', 'Node probe: nightlypartition gpu']);
  assert.equal(cells(rows[0])[3], 'every 6h');
  assert.equal(cells(rows[0])[4], window.formatDateTime('2026-12-23T03:00:00Z') + ' r 1');
  assert.equal(rows[0].querySelector('a[href*="/run/"]').getAttribute('href'), '/project/probe-hosts/run/r%201');
  assert.equal(cells(rows[0])[5], window.formatDateTime('2026-12-23T09:00:00Z'));
  assert(cells(rows[0])[6].includes('sinfo: not found'), cells(rows[0])[6]);
  assert.deepEqual([0, 1, 3, 4, 5, 6].map(index => cells(rows[1])[index]), ['Off', 'Node probe: weeklyn1, n2', 'every 7d', '-', '-', '-']);
  assert.equal(rows[0].querySelector('.probe-hosts-toggle').getAttribute('aria-checked'), 'true');
  assert.equal(rows[1].querySelector('.probe-hosts-toggle').getAttribute('aria-checked'), 'false');
  assert(rows[1].classList.contains('probe-hosts-disabled'));

  // Once the server runs them, the page says when it last looked, and the
  // sidebar marks the schedule that is on and failed.
  listing = { ...listing, enabled: true, looked_at: '2026-12-23T08:59:00Z' };
  document.querySelector('.scheduled-refresh').click();
  await settle();
  assert(document.querySelector('.scheduled-looked').textContent.includes(window.formatDateTime('2026-12-23T08:59:00Z')));
  assert.equal(panel.querySelector('.scheduled-off').hidden, true);
  assert(document.querySelector('.sidebar-scheduled-link').classList.contains('scheduled-failing'));
  assert.equal(document.querySelector('.sidebar-scheduled-link').title, '1 problem to look at');

  // Turning a schedule off saves the whole list with it off; the file's own
  // comments are dropped only after the user agrees.
  panel.querySelector('.probe-hosts-toggle').click();
  await settle();
  assert.equal(posts.length, 2);
  assert.equal(confirms.length, 1);
  assert(confirms[0].includes('holds comments of its own'), confirms[0]);
  assert.deepEqual(posts.map(post => post.drop_comments), [false, true]);
  assert.equal(posts[1].revision, 'rev1');
  assert.equal(posts[1].basedir, currentID);
  assert.deepEqual(posts[1].schedules.map(spec => [spec.name, spec.enabled]), [['nightly', false], ['weekly', false]]);
  assert.equal(posts[1].schedules[0].run_id, undefined, 'a save sends what the scheduler recorded');
  assert(panel.querySelector('.scheduled-message').textContent.includes('Schedule nightly turned off.'));
  conflict = false;

  // One Add node probe button opens a form whose state directory is picked
  // from those listed; a new schedule takes what the form gives and leaves
  // the rest to defaults.
  assert.equal(panel.querySelectorAll('.probe-hosts-add').length, 1);
  panel.querySelector('.probe-hosts-add').click();
  let form = panel.querySelector('.probe-hosts-form');
  assert.deepEqual([...form.elements.basedir.options].map(option => option.value), [currentID, otherID]);
  assert.equal(form.elements.basedir.value, currentID);
  assert.equal(form.elements.basedir.disabled, false);
  assert(form.elements.basedir.closest('.id-icon-select').classList.contains('has-id-icon'), 'the state directory choice shows no icon');
  assert.deepEqual([...form.elements.basedir.options].map(option => Boolean(option.dataset.idIcon)), [true, true]);
  assert.deepEqual([...form.elements.executor.options].map(option => option.value), ['slurm', 'pbs', 'lsf', 'sge', 'condor', 'ssh', 'local']);
  // The fields follow the executor: a partition for Slurm, a queue for the
  // other schedulers, hosts but no pending limit for ssh, neither for local.
  const shownRows = () => [...form.querySelectorAll('.probe-hosts-row[data-executors]')].filter(row => !row.hidden).map(row => row.querySelector('[id^="probe-hosts-"]')?.id || row.querySelector('label').htmlFor);
  assert.deepEqual(shownRows(), ['probe-hosts-partition', 'probe-hosts-hosts', 'probe-hosts-exclude_hosts', 'probe-hosts-pending_limit', 'probe-hosts-executor_options']);
  for (const [executor, rows] of [
    ['pbs', ['probe-hosts-queue', 'probe-hosts-hosts', 'probe-hosts-exclude_hosts', 'probe-hosts-pending_limit', 'probe-hosts-executor_options']],
    ['ssh', ['probe-hosts-hosts', 'probe-hosts-exclude_hosts', 'probe-hosts-executor_options']],
    ['local', ['probe-hosts-local_host']],
    ['slurm', ['probe-hosts-partition', 'probe-hosts-hosts', 'probe-hosts-exclude_hosts', 'probe-hosts-pending_limit', 'probe-hosts-executor_options']],
  ]) {
    form.elements.executor.value = executor;
    form.elements.executor.dispatchEvent(new window.Event('change', { bubbles: true }));
    assert.deepEqual(shownRows(), rows, executor);
  }
  const hint = name => form.elements[name].closest('.probe-hosts-control').querySelector('.probe-hosts-hint').textContent;
  assert(hint('name').includes('any name you choose'), hint('name'));
  assert(hint('require_gpus').includes('e.g. 1'), hint('require_gpus'));
  assert(hint('require_cuda').includes('e.g. 12.4'), hint('require_cuda'));
  assert(hint('partition').includes('e.g. gpu,cpu'), hint('partition'));
  form.elements.name.value = 'quick';
  form.elements.hosts.value = 'n3\n\n n4 ';
  form.elements.exclude_hosts.value = 'n4';
  form.elements.require_cuda_init.checked = true;
  form.elements.require_readable.value = '/shared a\n';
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
  assert.deepEqual(posts[2].schedules[2], { name: 'quick', enabled: true, executor: 'slurm', hosts: ['n3', 'n4'], exclude_hosts: ['n4'], require_cuda_init: true, require_readable: ['/shared a'], concurrency: 1 });
  assert.equal(posts[2].basedir, currentID);
  assert.equal(panel.querySelectorAll('tbody tr')[2].querySelector('.meta').textContent, 'n3, n4 except n4');
  assert.equal(panel.querySelector('.probe-hosts-form'), null);
  // Closing the form scrolls back to the table's top.
  assert.deepEqual(scrolls, ['probe-hosts-form', 'scheduled-list']);

  // Editing keeps the schedule's place; cancelled deletion saves nothing.
  panel.querySelectorAll('.probe-hosts-edit')[1].click();
  form = panel.querySelector('.probe-hosts-form');
  assert.equal(form.elements.basedir.disabled, true);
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

  // A queue schedule saves its queue, not a hidden partition.
  panel.querySelector('.probe-hosts-add').click();
  form = panel.querySelector('.probe-hosts-form');
  form.elements.name.value = 'pbs-gpu';
  form.elements.partition.value = 'left-over';
  form.elements.executor.value = 'pbs';
  form.elements.executor.dispatchEvent(new window.Event('change', { bubbles: true }));
  form.elements.queue.value = 'gpu';
  form.elements.pending_limit.value = '20m';
  form.dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true }));
  await settle();
  assert.deepEqual(posts[5].schedules[2], { name: 'pbs-gpu', enabled: true, executor: 'pbs', queue: 'gpu', pending_limit: '20m' });
  assert.equal(panel.querySelectorAll('tbody tr')[2].querySelector('.meta').textContent, 'queue gpu');

  // Cancel closes the form and scrolls back too.
  const scrolled = scrolls.length;
  panel.querySelector('.probe-hosts-add').click();
  panel.querySelector('.probe-hosts-cancel').click();
  assert.equal(panel.querySelector('.probe-hosts-form'), null);
  assert.equal(scrolls.length, scrolled + 2);

  // With no task left, the list says so and marks nothing.
  listing = { ...listing, basedirs: listing.basedirs.map(listed => ({ ...listed, schedules: [] })) };
  document.querySelector('.scheduled-refresh').click();
  await settle();
  assert.equal(panel.querySelector('.table-wrap').hidden, true);
  assert.equal(panel.querySelector('.scheduled-none').hidden, false);
  assert(!document.querySelector('.sidebar-scheduled-link').classList.contains('scheduled-failing'));
  if (errors.length) throw new Error(errors.join('\n'));
  process.exit(0);
})().catch(error => { console.error(error.stack || String(error)); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, htmlPath, current, basedirID(current), other, basedirID(other)).CombinedOutput(); err != nil {
		t.Fatalf("scheduled probes check failed: %v\n%s", err, output)
	}
}

// An open schedule form keeps what is typed while
// another schedule is saved, the page is refreshed, or a save fails, which the
// page says; it is saved over a change made meanwhile only once confirmed.
func TestScheduledProbesFormKeepsWhatIsTyped(t *testing.T) {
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
  runScripts: 'dangerously', url: 'http://127.0.0.1/scheduled/', virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.confirm = message => { confirms.push(message); return confirmAnswer; };
    window.alert = message => alerts.push(message);
    window.fetch = async (url, init) => {
      if (url === '/api/state') return { ok: true, json: async () => ({ base_dir: currentPath, projects: [] }) };
      if (url === '/api/schedules') return { ok: true, json: async () => ({ enabled: listing.enabled, can_edit: true, basedirs: [] }) };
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
  const scrolls = [];
  window.HTMLElement.prototype.scrollIntoView = function () { scrolls.push(this.className); };
  const panel = document.querySelector('.scheduled-page');
  assert(panel, 'no list of scheduled tasks');
  conflict = false;
  const serve = window.fetch;
  const form = () => panel.querySelector('.probe-hosts-form');
  const add = name => { panel.querySelector('.probe-hosts-add').click(); form().elements.name.value = name; };
  const edit = index => panel.querySelectorAll('.probe-hosts-edit')[index].click();
  const cancel = () => panel.querySelector('.probe-hosts-cancel').click();
  const submit = async () => { form().dispatchEvent(new window.Event('submit', { bubbles: true, cancelable: true })); await settle(); };
  const toggle = async index => { panel.querySelectorAll('.probe-hosts-toggle')[index].click(); await settle(); };

  // Saving another schedule and Refresh keep what is
  // typed, down to the fields the executor shows; cancelling drops it.
  add('typed');
  form().elements.executor.value = 'pbs';
  form().elements.basedir.value = otherID;
  form().elements.enabled.checked = false;
  const kept = step => {
    assert(form(), step + ' closed the form');
    assert.deepEqual([form().elements.name.value, form().elements.executor.value, form().elements.basedir.value, form().elements.enabled.checked, form().elements.queue.closest('.probe-hosts-row').hidden],
      ['typed', 'pbs', otherID, false, false], step);
  };
  await toggle(1);
  assert.equal(posts.length, 1);
  assert.equal(panel.querySelector('.scheduled-message').textContent, 'Schedule weekly turned on.');
  kept('saving another schedule');
  document.querySelector('.scheduled-refresh').click();
  await settle();
  kept('Refresh');
  cancel();
  panel.querySelector('.probe-hosts-add').click();
  assert.equal(form().elements.name.value, '');
  cancel();

  // A save that cannot reach the server says so, takes away the last save's
  // message, and keeps the form.
  add('typed');
  window.fetch = async (url, init) => { if (init?.method === 'POST') throw new TypeError('Failed to fetch'); return serve(url, init); };
  await submit();
  assert.equal(alerts.length, 1);
  assert(alerts[0].includes('Failed to fetch'), alerts[0]);
  assert.equal(panel.querySelector('.scheduled-message').textContent, '');
  assert.equal(form().elements.name.value, 'typed');

  // A file changed since is read again, so the kept form can be saved.
  // When reading it again fails too, the page says that instead.
  window.fetch = async (url, init) => {
    if (init?.method === 'POST') return { ok: false, status: 409, headers: { get: () => null }, text: async () => 'changed' };
    if (url === '/api/probe-hosts') throw new TypeError('Failed to fetch');
    return serve(url, init);
  };
  await submit();
  assert(alerts[1].includes('nothing was saved. Reading it again failed: Failed to fetch'), alerts[1]);
  assert.equal(form().elements.name.value, 'typed');
  alerts.pop();
  let changed = true;
  window.fetch = async (url, init) => {
    if (init?.method !== 'POST' || !changed) return serve(url, init);
    changed = false;
    listing = JSON.parse(JSON.stringify(listing));
    listing.basedirs[0].revision = 'theirs';
    listing.basedirs[0].schedules[0].interval = '3h';
    return { ok: false, status: 409, headers: { get: () => null }, text: async () => 'changed' };
  };
  await submit();
  assert.equal(alerts.length, 2);
  assert(alerts[1].includes('nothing was saved'), alerts[1]);
  assert.equal(panel.querySelectorAll('tbody tr')[0].cells[3].textContent, 'every 3h');
  await submit();
  assert.equal(posts.length, 2);
  assert.equal(posts[1].revision, 'theirs');
  assert.deepEqual(posts[1].schedules.map(spec => [spec.name, spec.interval]), [['nightly', '3h'], ['weekly', '7d'], ['typed', undefined]]);
  assert.equal(form(), null);

  // An edited schedule that changed, moved, or went meanwhile is saved in
  // its own place, and only once the user agrees.
  const asks = async (answer, text) => {
    confirms.length = 0;
    confirmAnswer = answer;
    await submit();
    assert.equal(confirms.length, 1);
    assert(confirms[0].includes(text), confirms[0]);
    confirmAnswer = true;
  };
  edit(1);
  form().elements.interval.value = '2d';
  panel.querySelectorAll('.probe-hosts-delete')[0].click();
  await settle();
  await toggle(0);
  posts.length = 0;
  await asks(false, 'Schedule weekly changed');
  assert.equal(posts.length, 0);
  await asks(true, 'Schedule weekly changed');
  assert.deepEqual(posts[0].schedules.map(spec => [spec.name, spec.interval]), [['weekly', '2d'], ['typed', undefined]]);
  edit(1);
  listing = JSON.parse(JSON.stringify(listing));
  listing.basedirs[0].schedules.splice(1, 1);
  document.querySelector('.scheduled-refresh').click();
  await settle();
  await asks(true, 'Schedule typed is no longer in the file');
  assert.deepEqual(posts[1].schedules.map(spec => spec.name), ['weekly', 'typed']);

  // Deleting the schedule being edited closes its form.
  edit(0);
  panel.querySelectorAll('.probe-hosts-delete')[0].click();
  await settle();
  assert.equal(form(), null);
  if (errors.length) throw new Error(errors.join('\n'));
  process.exit(0);
})().catch(error => { console.error(error.stack || String(error)); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, htmlPath, current, basedirID(current), other, basedirID(other)).CombinedOutput(); err != nil {
		t.Fatalf("scheduled probes form check failed: %v\n%s", err, output)
	}
}
