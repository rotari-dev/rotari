package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// runSchedulesPage runs body in a page of the project exp, whose server has
// the schedule nightly made from its queue.
func runSchedulesPage(t *testing.T, body string) {
	t.Helper()
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	current := t.TempDir()
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(htmlPath, []byte(siteFor(current).webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	script := schedulesPageSetup + body + `
  process.exit(0);
})().catch(error => { console.error(error.stack || String(error)); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, htmlPath, current, basedirID(current)).CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}

const schedulesPageSetup = `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const [, html, currentPath, currentID] = process.argv;
const basedir = { id: currentID, path: currentPath, current: true, parent: '', name: 'state' };
const made = { name: 'nightly', enabled: true, at: '02:00', from: 'exp', directory: '/work', job_count: 3, jobs: [{ name: 'train <b>', command: ['x'] }, { command: ['python', 'eval.py'] }],
  last_round_at: '2026-12-28T02:00:00Z', run_id: 'r1', next_round_at: '2026-12-29T02:00:00Z', skipped: 'still running', skipped_at: '2026-12-29T01:00:00Z' };
const listing = { enabled: true, can_edit: true, can_schedule: true, basedirs: [{ basedir, schedules: [made] }] };
const projects = ['exp', 'nightly', 'other'].map(project_name => ({ project_name, queue: { commands: project_name === 'other' ? [] : [{ id: 'j1', command: ['true'] }] }, runs: [] }));
const muted = { basedirs: [], projects: {} }, switched = [];
const other = { id: 'other', path: '/other', current: false, parent: '', name: 'other' };
let queues;
const posts = [], alerts = [], confirms = [], errors = [];
let refusals = [], confirmAnswer = true;
const load = async (path) => {
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', error => { if (!String(error).includes('navigation')) errors.push(error.stack || String(error)); });
  const dom = new JSDOM(fs.readFileSync(html, 'utf8'), {
    runScripts: 'dangerously', url: 'http://127.0.0.1' + path, virtualConsole,
    beforeParse(window) {
      window.HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', ''); };
      window.HTMLDialogElement.prototype.close = function () { this.removeAttribute('open'); };
      window.setInterval = () => 1;
      window.confirm = message => { confirms.push(message); return confirmAnswer; };
      window.alert = message => alerts.push(message);
      window.fetch = async (url, init) => {
        const answer = value => ({ ok: true, status: 200, headers: { get: () => null }, json: async () => JSON.parse(JSON.stringify(value)), text: async () => JSON.stringify(value) });
        if (url === '/api/schedules' && !init) return answer(listing);
        if (url === '/api/schedules?basedir=' + currentID + '&from=exp') return answer({ ...listing, directory: '/work' });
        if (url === '/api/schedules?queues=1') return answer(queues);
        if (url === '/api/schedules?basedir=other&from=exp') return answer({ ...listing, directory: '/last' });
        if (url === '/api/schedules') {
          posts.push(JSON.parse(init.body));
          const refusal = refusals.shift();
          if (refusal) return { ok: false, status: 409, headers: { get: () => refusal }, text: async () => 'refused' };
          return answer({ ...listing, project: 'exp', warnings: posts.at(-1).action === 'create' ? ['config.toml does not apply'] : undefined });
        }
        if (url === '/api/notifications') return answer({ entries: [], basedirs: {}, muted, can_switch: true });
        if (url === '/api/notifications/bells') {
          switched.push(...JSON.parse(init.body).bells);
          muted.projects = { [currentID]: ['nightly'] };
          return answer({ muted });
        }
        if (url.startsWith('/api/probe-hosts')) return answer({ enabled: true, can_edit: true, basedirs: [] });
        if (url.startsWith('/api/clusters')) return answer({ enabled: true, can_edit: true, clusters: [] });
        if (url.startsWith('/api/state')) return answer({ base_dir: currentPath, projects });
        return answer({});
      };
    },
  });
  await settle();
  return dom.window;
};
const settle = () => new Promise(resolve => setTimeout(resolve, 100));
const submit = async form => { form.dispatchEvent(new form.ownerDocument.defaultView.Event('submit', { bubbles: true, cancelable: true })); await settle(); };
const choose = (field, value) => { field.value = value; field.dispatchEvent(new field.ownerDocument.defaultView.Event('change', { bubbles: true })); };
(async () => {
`

// The Schedule button of a project's queue makes a schedule of it, asking
// before it replaces one, or says why it cannot; the Scheduled page lists
// it beside the other kinds, edits its time and notifications, and puts its
// jobs back in the queue.
func TestSchedulingAQueue(t *testing.T) {
	runSchedulesPage(t, `
  // The queue's button.
  let window = await load('/');
  let document = window.document;
  document.getElementById('app').replaceChildren(window.renderQueueCommands({ project_name: 'exp', queue: { commands: [{ id: 'j1', command: ['true'] }] }, runs: [] }));
  const button = document.querySelector('.schedule-queue');
  const open = async () => { button.click(); await settle(); return document.querySelector('.schedule-queue-dialog'); };
  let dialog = await open();
  let form = dialog.querySelector('form');
  // A schedule made from this queue before fills the form in.
  assert.deepEqual(['name', 'when', 'at'].map(key => form.elements[key].value), ['nightly', 'at', '02:00']);
  assert.equal(form.elements.interval.hidden, true);
  refusals = ['exists'];
  await submit(form);
  assert(confirms.pop().includes('nightly exists already'));
  assert.deepEqual(posts.map(post => post.replace), [undefined, true]);
  assert.deepEqual(posts[0], { basedir: currentID, name: 'nightly', action: 'create', from: 'exp', directory: '/work', at: '02:00' });
  assert(dialog.textContent.includes('Scheduled as nightly.') && dialog.textContent.includes('config.toml does not apply'), dialog.textContent);
  // A queue not scheduled before is suggested where the project last ran.
  const schedules = listing.basedirs[0].schedules;
  listing.basedirs[0].schedules = [];
  form = (await open()).querySelector('form');
  assert.deepEqual([form.elements.name.value, form.elements.directory.value], ['', '/work']);
  listing.basedirs[0].schedules = schedules;
  // A refusal keeps what is typed.
  dialog = await open();
  assert.equal(document.querySelectorAll('.schedule-queue-dialog').length, 1);
  form = dialog.querySelector('form');
  choose(form.elements.when, 'every');
  form.elements.interval.value = '1m';
  refusals = ['x'];
  await submit(form);
  assert.equal(dialog.querySelector('.schedule-queue-error').textContent, 'refused');
  assert.equal(form.elements.interval.value, '1m');
  assert.deepEqual([posts.at(-1).interval, posts.at(-1).at], ['1m', undefined]);
  // Without the terminal, it says what the server needs.
  listing.can_schedule = false;
  dialog = await open();
  assert(dialog.textContent.includes('--allow-terminal'), dialog.textContent);
  assert.equal(dialog.querySelector('form'), null);
  listing.can_schedule = true;

  // The page's row.
  posts.length = 0;
  window = await load('/scheduled/');
  document = window.document;
  const row = () => document.querySelector('.queue-schedules-rows tr');
  const cells = [...row().cells].map(cell => cell.textContent);
  assert.equal(document.querySelector('.scheduled-none').hidden, true);
  assert(cells[1].includes('Queue: nightly') && cells[1].includes('3 jobs of project exp') && cells[1].includes('train <b>') && cells[1].includes('python eval.py') && cells[1].includes('and 1 more'), cells[1]);
  assert.equal(cells[3], 'daily at 02:00');
  assert.equal(row().querySelector('a[href*="/run/"]').getAttribute('href'), '/project/nightly/run/r1');
  assert(cells[6].includes('still running'));
  assert.equal(document.querySelector('.sidebar-scheduled-link').title, '1 problem to look at');
  // The row has the bell of the project its rounds run in.
  const bell = () => row().querySelector('.project-notification-toggle');
  assert(bell().checked && !bell().closest('label').hidden, 'the schedule shows no bell');
  bell().click();
  await settle();
  assert.deepEqual(switched, [{ basedir: currentID, project: 'nightly', off: true }]);
  assert.equal(bell().checked, false);
  // The jobs opened in a row stay open over a refresh.
  row().querySelector('details').open = true;
  document.querySelector('.scheduled-refresh').click();
  await settle();
  assert.equal(row().querySelector('details').open, true);

  row().querySelector('.probe-hosts-toggle').click();
  await settle();
  assert.deepEqual(posts.pop(), { basedir: currentID, name: 'nightly', action: 'change', enabled: false });
  assert.equal(document.querySelector('.scheduled-message').textContent, 'Schedule nightly turned off.');
  row().querySelector('.queue-schedules-edit').click();
  form = document.querySelector('.queue-schedules form');
  choose(form.elements.when, 'every');
  form.elements.interval.value = '6h';
  document.querySelector('.scheduled-refresh').click();
  await settle();
  assert.equal(form.isConnected && form.elements.interval.value, '6h', 'a refresh dropped what was typed');
  refusals = ['own-comments'];
  confirmAnswer = false;
  await submit(form);
  assert.equal(posts.length, 1);
  assert(confirms.pop().includes('comments of its own'));
  assert(form.isConnected, 'a declined save closed the form');
  confirmAnswer = true;
  await submit(form);
  assert.deepEqual(posts.at(-1), { basedir: currentID, name: 'nightly', action: 'change', interval: '6h' });
  assert.equal(document.querySelector('.queue-schedules form'), null);
  // One that runs once says so, and is edited as such; deleting it warns of
  // jobs that have not run.
  made.once = made.pending = true;
  document.querySelector('.scheduled-refresh').click();
  await settle();
  assert.equal(row().cells[3].textContent, 'once at 02:00');
  row().querySelector('.queue-schedules-edit').click();
  form = document.querySelector('.queue-schedules form');
  assert.deepEqual([form.elements.when.value, form.elements.at.hidden, form.elements.interval.hidden], ['once', false, true]);
  form.elements.at.value = '03:00';
  await submit(form);
  assert.deepEqual(posts.at(-1), { basedir: currentID, name: 'nightly', action: 'change', at: '03:00', once: true });
  row().querySelector('.queue-schedules-delete').click();
  await settle();
  assert(confirms.pop().includes('They have not run yet'));
  delete made.once;
  delete made.pending;
  document.querySelector('.scheduled-refresh').click();
  await settle();

  row().querySelector('.queue-schedules-jobs').click();
  await settle();
  assert.equal(posts.at(-1).action, 'edit');
  row().querySelector('.queue-schedules-delete').click();
  await settle();
  assert.equal(posts.at(-1).action, 'delete');
  assert(confirms.pop().includes('The runs in project nightly stay.'));
  // A definition that cannot be read says so and offers no edit of it.
  Object.assign(made, { problem: 'unknown trigger "x"', at: undefined, directory: '' });
  document.querySelector('.scheduled-refresh').click();
  await settle();
  assert.equal(row().cells[3].textContent, '-');
  assert(row().textContent.includes('unknown trigger "x"'));
  assert.equal(row().querySelector('.queue-schedules-edit'), null);
  assert(row().querySelector('.queue-schedules-delete'));
  Object.assign(made, { problem: undefined, at: '02:00', directory: '/work' });
  assert.equal(row().querySelector('.scheduled-task a').getAttribute('href'), '/project/nightly');
  // A page that may not edit offers nothing to press.
  listing.can_edit = listing.can_schedule = false;
  document.querySelector('.scheduled-refresh').click();
  await settle();
  assert.equal(row().querySelector('button'), null);
  assert.deepEqual(alerts, []);
  assert.deepEqual(errors, []);
`)
}

// The Scheduled page schedules a queue too: its dialog picks the state
// directory and the project, and fills itself in for the one picked; an empty
// queue is scheduled without jobs, which the page then says how to add.
func TestSchedulingAQueueFromTheScheduledPage(t *testing.T) {
	runSchedulesPage(t, `
  queues = { ...listing, basedirs: [
    { basedir, schedules: [made], queues: [{ project: 'broken', jobs: 0, problem: 'bad JSON' }, { project: 'exp', jobs: 1, directory: '/now' }, { project: 'idle', jobs: 0, directory: '/idle' }, { project: 'tune', jobs: 2, directory: '/tune' }] },
    { basedir: { ...basedir, id: 'empty', current: false }, schedules: [] },
    { basedir: other, schedules: [], queues: [{ project: 'exp', jobs: 4 }] },
  ] };
  const window = await load('/scheduled/');
  const document = window.document;
  const open = async () => { document.querySelector('.queue-schedules-add').click(); await settle(); return document.querySelector('.schedule-queue-dialog'); };
  let dialog = await open();
  const form = dialog.querySelector('form');
  const values = (...keys) => keys.map(key => form.elements[key].value);
  const labels = key => [...form.elements[key].options].map(option => option.textContent);
  assert.equal(form.elements.basedir.options.length, 2, 'a state directory with no project is offered');
  assert.deepEqual(labels('project'), ['exp (1 job)', 'idle (no jobs)', 'tune (2 jobs)']);
  assert(dialog.textContent.includes('the queue of broken cannot be read: bad JSON'));
  // exp was scheduled before; tune was not.
  assert.deepEqual(values('basedir', 'project', 'name', 'directory', 'when', 'at'), [currentID, 'exp', 'nightly', '/work', 'at', '02:00']);
  choose(form.elements.project, 'tune');
  assert.deepEqual(values('name', 'directory'), ['', '/tune']);
  const empty = form.querySelector('.schedule-queue-empty');
  assert.equal(empty.hidden, true);
  choose(form.elements.project, 'idle');
  assert.equal(empty.hidden, false);
  // The same project name in another state directory is another project, and
  // is suggested where it last ran.
  choose(form.elements.basedir, 'other');
  await settle();
  assert.equal(empty.hidden, true);
  assert.deepEqual(labels('project'), ['exp (4 jobs)']);
  assert.deepEqual(values('project', 'name', 'directory'), ['exp', '', '/last']);
  form.elements.name.value = 'often';
  form.elements.directory.value = '/there';
  choose(form.elements.when, 'every');
  form.elements.interval.value = '6h';
  // A schedule made shows in the page's table.
  listing.basedirs.push({ basedir: other, schedules: [{ ...made, name: 'often', jobs: [], job_count: 0 }] });
  await submit(form);
  assert.deepEqual(posts, [{ basedir: 'other', name: 'often', action: 'create', from: 'exp', directory: '/there', interval: '6h' }]);
  assert(dialog.textContent.includes('Scheduled as often.'), dialog.textContent);
  assert(document.querySelector('.queue-schedules-rows').textContent.includes('often'));
  // One with jobs still to run once is replaced only when told that they go.
  dialog = await open();
  const again = dialog.querySelector('form');
  const after = again.querySelector('.schedule-queue-after');
  assert.equal(after.textContent, 'The queue itself stays as it is.');
  choose(again.elements.when, 'once');
  assert(after.textContent.includes('leave the queue'), after.textContent);
  refusals = ['pending'];
  confirmAnswer = false;
  await submit(again);
  assert(confirms.pop().includes('has not run its jobs yet'));
  assert.equal(posts.at(-1).once, true);
  assert.equal(posts.at(-1).replace, undefined);
  confirmAnswer = true;
  const waiting = [...document.querySelectorAll('.queue-schedules-rows tr')].at(-1);
  assert(waiting.textContent.includes('no jobs yet') && !waiting.querySelector('.queue-schedules-jobs'), waiting.textContent);
  assert(waiting.cells[6].querySelector('a').getAttribute('href').endsWith('/project/exp'));
  // With no project anywhere it says what to do first.
  queues = listing;
  dialog = await open();
  assert(dialog.textContent.includes('There is no project whose queue could be scheduled'), dialog.textContent);
  // A page that may not edit has no button.
  listing.can_edit = false;
  document.querySelector('.scheduled-refresh').click();
  await settle();
  assert.equal(document.querySelector('.queue-schedules-add'), null);
  assert.deepEqual(errors, []);
`)
}

// The page of a schedule's project shows and manages it as the Scheduled page
// does, keeps what is typed over a redraw, and says when the queue holds the
// rounds back; the page of the project it was made from links to it.
func TestProjectPageShowsItsSchedule(t *testing.T) {
	runSchedulesPage(t, `
  let window = await load('/project/nightly');
  let document = window.document;
  const section = () => document.querySelector('.project-schedule');
  const row = () => section().querySelector('tbody tr');
  assert(section(), 'the page has no schedule');
  assert.equal(document.querySelectorAll('.project-schedule').length, 1);
  assert(section().compareDocumentPosition(document.querySelector('.web-queue-commands')) & 4, 'the schedule is not above the queue');
  const cells = [...row().cells].map(cell => cell.textContent);
  assert.equal(cells.length, document.querySelectorAll('.project-schedule th').length);
  assert(cells[1].startsWith('3 jobs of project exp') && cells[1].includes('in /work'), cells[1]);
  assert.equal(cells[2], 'daily at 02:00');
  assert(cells[5].includes('still running'));
  assert(section().querySelector('.project-schedule-held').textContent.includes('holds 1 job.'));
  assert.equal(section().querySelector('.project-schedule-held').hidden, false);
  assert.equal(document.querySelector('.schedule-queue').hidden, true);

  row().querySelector('.probe-hosts-toggle').click();
  await settle();
  assert.deepEqual(posts.pop(), { basedir: currentID, name: 'nightly', action: 'change', enabled: false });
  assert.equal(section().querySelector('.scheduled-message').textContent, 'Schedule nightly turned off.');
  row().querySelector('.queue-schedules-edit').click();
  const form = section().querySelector('form');
  form.elements.at.value = '05:00';
  form.elements.at.focus();
  window.render();
  await settle();
  assert.equal(form.isConnected && form.elements.at.value, '05:00', 'a redraw dropped what was typed');
  assert.equal(document.activeElement, form.elements.at);
  await submit(form);
  assert.deepEqual(posts.pop(), { basedir: currentID, name: 'nightly', action: 'change', at: '05:00' });
  assert.equal(section().querySelector('form'), null);
  const schedules = listing.basedirs[0].schedules;
  listing.basedirs[0].schedules = [];
  row().querySelector('.queue-schedules-delete').click();
  await settle();
  assert.equal(posts.pop().action, 'delete');
  assert.equal(row(), null);
  assert.equal(section().querySelector('.scheduled-message').textContent, 'Schedule nightly deleted.');
  assert.equal(document.querySelector('.schedule-queue').hidden, false);
  listing.basedirs[0].schedules = schedules;

  listing.can_edit = listing.can_schedule = listing.enabled = false;
  document = (await load('/project/nightly')).document;
  assert(section().querySelector('.project-schedule-held').textContent.includes('runs no scheduled tasks'));
  assert.equal(row().querySelector('button'), null);
  document = (await load('/project/exp')).document;
  assert(section(), 'the page has no schedule');
  assert.equal(section().querySelector('.table-wrap').hidden, true);
  assert.equal(section().querySelector('.project-schedule-made a').getAttribute('href'), '/project/nightly');
  assert.equal(document.querySelector('.schedule-queue').hidden, false);
  document = (await load('/project/other')).document;
  assert.equal(section(), null);
  assert.deepEqual(alerts, []);
  assert.deepEqual(errors, []);
`)
}
