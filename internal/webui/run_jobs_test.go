package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A run's jobs table shows each command under its job name, leaves out
// columns that are the same for every job until the Columns menu turns them
// on, starts with Job ID hidden, offers a copy of each host and path value,
// and ends each row with all its actions as buttons, without a menu, with no
// Launch of its own, whether or not launching is available: Artifacts has
// the launch buttons, as the toolbar's Files does for the directory holding
// the basedir. An attempt that started from code other than its run
// recorded is flagged under its name. The toolbar and the run's sections around
// it keep the viewer's choices, and the load section names the host it
// charts.
func TestWebRunJobsTable(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	site := siteFor("/state")
	site.BaseDirs = []string{"/state"}
	if err := os.WriteFile(htmlPath, []byte(site.webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const job = (id, extra) => ({
  id, name: 'decode-' + id, command: ['sh', '-c', 'decode ' + id], executor: 'local', working_directory: '/work/' + id,
  attempt_id: 'att_20261010-205222-3185eff0-' + id + '-0', submitted_at: '2026-10-11 05:52:22 JST',
  finished_at: '2026-10-11 05:55:27 JST', elapsed: '3m 05s', ...extra,
});
const run = {
  run_id: 'run-1', status: 'failed', lifecycle: 'failed', started_at: '2026-10-11 05:52:20 JST',
  usage: { attempts: 3, cpu_hours: 3, gpu_hours: 1, cpu_unknown_attempts: 1, gpu_unknown_attempts: 1 },
  context: { hostname: 'coord1', config_snapshot_paths: ['/state/projects/default/runs/run-1/configs/config.toml'] },
  jobs: [
    job('a', {
      attempt_id: 'att_20261010-205222-3185eff0-a-1',
      attempts: [
        { id: 'att_20261010-205222-3185eff0-a-1', number: 2, cpus: 4, cpus_source: 'assumed', usage: { cpu_hours: 2, gpu_hours: 0.5, running: false },
          source: { change: 'changed', differs: true }, source_label: 'git 222222222222 (clean) in /work; the run recorded git 111111111111 (clean)' },
        { id: 'att_20261010-205222-3185eff0-a-0', number: 1, cpus: 4, cpus_source: 'assumed', usage: { cpu_hours: 1, gpu_hours: 0.5, running: false } },
      ],
      usage: { attempts: 2, cpu_hours: 3, gpu_hours: 1 },
      result: { exit_code: 0, hosts: ['node1'] },
    }),
    job('b', {
      attempts: [{ id: 'att_20261010-205222-3185eff0-b-0', number: 1, usage: { cpu_hours: null, gpu_hours: null, running: false },
        source: { change: 'unchanged' }, source_label: 'git 111111111111 (clean) in /work' }],
      usage: { attempts: 1, cpu_hours: null, gpu_hours: null },
      result: { exit_code: 2, hosts: ['node2'], diagnosis_status: 'matched', diagnoses: [{ name: 'oom', evidence: 'CUDA out of memory', suggestion: 'Reduce batch size' }] },
      elapsed: '5s',
    }),
    job('c', {
      carried: true,
      origin: { run_id: 'old-run', job_id: 'c', attempt_id: 'origin-attempt' },
      carried_usage: { cpu_hours: 0.25, gpu_hours: 0.5, running: false },
      usage: { attempts: 0, cpu_hours: null, gpu_hours: null },
      result: { exit_code: 0 },
      submitted_at: '2026-10-12 00:00:01 JST',
      note_labels: ['n1'],
    }),
    job('d', { finished_at: '', elapsed: '' }),
    job('e', { attempt_id: '', submitted_at: '', finished_at: '', elapsed: '' }),
  ],
};
let launchers = { available: true };
const state = { base_dir: '/state', projects: [{ project_name: 'default', queue: { commands: [] }, runs: [run] }] };
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/project/default/run/run-1',
  virtualConsole,
  beforeParse(window) {
    window.localStorage.setItem('rotari-run-sections', JSON.stringify({ 'job-timeline': false }));
    window.setInterval = () => 1;
    window.fetch = async (url) => {
      if (url === '/api/state') return { ok: true, json: async () => state };
      if (url === '/api/launchers') return { ok: true, json: async () => launchers };
      throw new Error('unexpected fetch: ' + url);
    };
  },
});
setTimeout(async () => {
  try {
    const window = dom.window, document = window.document;
    const table = () => document.querySelector('#app table.run-jobs');
    const headers = () => [...table().querySelectorAll('thead th')];
    const shown = () => headers().filter(th => !th.hidden && th.dataset.sort).map(th => th.dataset.sort);
    const row = id => document.querySelector('tr[data-job-id="' + id + '"]');
    const cell = (id, key) => row(id).children[headers().findIndex(th => th.dataset.sort === key)];

    // Executor is the same for every job; Job ID and Finished start hidden;
    // the rest differ or are always shown.
    assert.deepEqual(shown(), ['name', 'status', 'exit', 'attempt', 'hosts', 'cpus', 'working_directory', 'started', 'duration']);
    assert(cell('a', 'cpu_hours').hidden && cell('a', 'gpu_hours').hidden, 'resource-hour columns should start hidden');
    assert.equal(cell('a', 'cpus').textContent, '4 (assumed)');
    assert.equal(cell('a', 'executor').hidden, true, 'a hidden column keeps its cells, hidden');

    // The command is under the job name.
    assert.equal(cell('a', 'name').querySelector('.job-command').textContent, 'sh -c decode a');
    assert(cell('a', 'name').querySelector('.job-command [title="Copy command"]'), 'the command has no copy button');

    // An attempt that started from code other than the run recorded says
    // so under its name; one that started from the run's code does not.
    assert.equal(cell('a', 'name').querySelector('.attempt-source').textContent, '⚠ source: git 222222222222 (clean) in /work; the run recorded git 111111111111 (clean)');
    assert.equal(cell('b', 'name').querySelector('.attempt-source'), null, 'an unchanged source is flagged');

    // Hosts and the working directory can be copied; a job without hosts
    // has nothing to copy.
    const copy = (id, key) => cell(id, key).querySelector('.identity-copy');
    assert.equal(copy('a', 'hosts').dataset.copyValue, 'node1');
    assert.equal(copy('a', 'working_directory').dataset.copyValue, '/work/a');
    assert.equal(copy('c', 'hosts'), null, 'an empty Hosts cell has a copy button');

    // Attempt IDs are shown by their end, with the full ID kept in the text,
    // title, and copy.
    const attempt = cell('a', 'attempt');
    assert.equal(attempt.querySelector('.id-tail').title, run.jobs[0].attempt_id);
    assert.equal(attempt.querySelector('.id-tail').textContent, run.jobs[0].attempt_id, 'the ID is shortened only by CSS');
    assert.equal(attempt.querySelector('[title="Copy attempt ID"]').dataset.copyValue, run.jobs[0].attempt_id);

    // Times on the run's start date drop the date; Duration sorts by seconds.
    assert.equal(cell('a', 'started').textContent, '05:52:22');
    assert.equal(cell('c', 'started').textContent, '2026-10-12 00:00:01 JST');
    assert.equal(cell('a', 'duration').dataset.sortValue, '185');
    window.sortTable(table(), 'duration', 'job');
    assert.equal(table().querySelector('tbody tr').dataset.jobId, 'b', 'Duration does not sort by seconds');

    // Actions come last, all in the row: Log, Artifacts, Diagnosis only on
    // the failed job, Notes (disabled without notes), Report, and Path.
    const actions = id => row(id).lastElementChild;
    assert(actions('a').classList.contains('actions'));
    const labels = id => [...actions(id).querySelectorAll('.action-buttons > button')].map(b => b.textContent);
    assert.deepEqual(labels('a'), ['Log', 'Artifacts', 'Notes', 'Report', 'Path']);
    assert(actions('a').querySelector('.view-notes').disabled, 'Notes without notes is not disabled');
    assert.deepEqual(labels('b'), ['Log', 'Artifacts', 'Diagnosis', 'Notes', 'Report', 'Path']);
    assert.deepEqual(labels('c'), ['Log', 'Artifacts', 'Notes (1)', 'Report', 'Path']);
    // A running job offers Artifacts for its current attempt; a job that has
    // not started shows it disabled with the reason.
    const actionButton = (id, cls) => actions(id).querySelector('.' + cls);
    assert.equal(actionButton('d', 'view-artifacts').disabled, false);
    assert(actionButton('d', 'view-artifacts').getAttribute('data-args').includes(run.jobs[3].attempt_id), 'Artifacts of a running job is not its attempt');
    assert(actionButton('e', 'view-artifacts').disabled && actionButton('e', 'view-artifacts').title === 'Job has not started yet', 'Artifacts of a pending job is not disabled');
    assert(!actions('a').querySelector('details'), 'a row still has a menu');
    // The toolbar has one Files button for the directory holding the
    // basedir, whose rows have the launch buttons.
    const toolbarFiles = () => [...document.querySelectorAll('#app .run-toolbar .run-files')];
    assert.deepEqual(toolbarFiles().map(b => b.textContent), ['Files']);
    assert(!document.querySelector('#app .run-toolbar .launch-run'), 'toolbar still has a button per command');
    launchers = { available: false };
    await window.loadLauncherAvailability();
    window.render();
    assert.deepEqual(labels('a'), ['Log', 'Artifacts', 'Notes', 'Report', 'Path'], 'actions changed where launching is unavailable');
    assert.deepEqual(toolbarFiles().map(b => b.textContent), ['Files'], 'Files needs no launching');
    launchers = { available: true };
    await window.loadLauncherAvailability();
    window.render();

    // An open menu survives a re-render and closes on a press outside.
    const menu = () => document.querySelector('.run-jobs-bar .columns-menu');
    menu().open = true;
    window.setPopupMenuOpen(menu().dataset.menuKey, true);
    window.render();
    assert(menu().open, 'the Columns menu closed on re-render');
    document.body.dispatchEvent(new window.PointerEvent('pointerdown', { bubbles: true }));
    assert(!menu().open, 'the Columns menu did not close on a press outside');

    // The toolbar: selection buttons above, actions on the checked jobs
    // below, enabled and counted as jobs are checked.
    const button = label => [...document.querySelectorAll('#app .toolbar button')].find(b => b.textContent === label);
    const snapshotButton = button('View config snapshot');
    assert(snapshotButton.closest('.run-toolbar'), 'snapshot action is not in the run action toolbar');
    // Files sits with the run's own actions, right after the gap that
    // separates them from the actions on checked jobs.
    assert.equal(snapshotButton.previousElementSibling, toolbarFiles()[0], 'Files is not beside the config snapshot');
    assert.equal(toolbarFiles()[0].previousElementSibling.className, 'toolbar-gap', 'run actions are not separated from job actions');
    assert.equal(document.querySelectorAll('#app .run-toolbar .toolbar-gap').length, 1, 'the toolbar has more than two groups');
    assert.equal(snapshotButton.nextElementSibling, button('Delete run'));
    window.eval("state.projects[0].runs[0].running = true");
    window.render();
    assert.equal(button('View config snapshot').nextElementSibling, button('Cancel run'));
    actionButton('b', 'diagnosis').click();
    assert.equal(document.getElementById('output-modal').dataset.view, 'diagnosis');
    assert(window.ensureModalOutput().textContent.includes('Evidence: CUDA out of memory'));
    window.closeOutputModal();
    window.eval("state.projects[0].runs[0].running = false");
    window.render();
    assert(!button('View config snapshot').disabled, 'snapshot action needs no job selection');
    const originalShowConfig = window.showConfig;
    let snapshotRequested = false;
    window.showConfig = snapshot => { snapshotRequested = snapshot; };
    button('View config snapshot').click();
    assert.equal(snapshotRequested, true);
    window.showConfig = originalShowConfig;
    window.eval("state.projects[0].runs[0].context.config_snapshot_paths = []");
    window.render();
    assert(button('View config snapshot').disabled, 'missing snapshot must be disabled');
    window.eval("state.projects[0].runs[0].context.config_snapshot_paths = ['/state/projects/default/runs/run-1/configs/config.toml']");
    window.render();
    const count = () => document.querySelector('.run-jobs-bar .selection-count').textContent;
    assert(button('Create queue').disabled && button('Unselect all').disabled && count() === '');
    assert(!button('Delete run').disabled && !button('Cancel run'), 'a finished run can be deleted, not cancelled');
    button('Select failed').click();
    assert.equal(count(), '1 selected');
    assert(row('b').querySelector('.job-selection').checked);
    button('Select all').click();
    assert.equal(count(), '5 selected');
    assert.deepEqual([...table().querySelectorAll('tbody tr')].filter(tr => tr.querySelector('.job-selection').checked).map(tr => tr.dataset.jobId).sort(), ['a', 'b', 'c', 'd', 'e']);
    assert(!button('Create queue').disabled && !button('Append to queue').disabled && !button('Report').disabled);
    button('Unselect all').click();
    assert(button('Create queue').disabled && count() === '');

    // A section closed before stays closed (the job timeline otherwise starts
    // open), the others start closed, and a section opened now is remembered.
    const section = kind => document.querySelector('#app section.run-graphic.' + kind);
    const open = kind => !section(kind).classList.contains('collapsed');
    assert(!open('job-timeline') && !open('run-environment'));
    assert(!section('run-statistics'), 'Run statistics repeats the Jobs card');
    section('run-environment').querySelector('.graphic-toggle').click();
    window.render();
    assert(open('run-environment'), 'the opened section closed on re-render');
    assert.deepEqual(JSON.parse(window.localStorage.getItem('rotari-run-sections')), { 'job-timeline': false, 'run-environment': true });
    // The load section names the supervisor's host, not a job's (node1).
    const loadHeading = () => section('run-environment').querySelector('h2').textContent;
    assert.equal(loadHeading(), 'Load average (coord1)');
    window.eval("delete state.projects[0].runs[0].context.hostname");
    window.render();
    assert.equal(loadHeading(), 'Load average', 'a run without a recorded host names one');

    // The Columns menu turns columns on and off, and remembers the choice.
    // A choice redraws the table, so each lookup finds the current menu.
    const choice = key => document.querySelector('.run-jobs-bar .columns-menu input[data-column="' + key + '"]');
    assert(choice('executor').closest('label').textContent.includes('same for all'));
    choice('finished').checked = true;
    choice('finished').dispatchEvent(new window.Event('change'));
    choice('working_directory').checked = false;
    choice('working_directory').dispatchEvent(new window.Event('change'));
    assert(shown().includes('finished') && !shown().includes('working_directory'), shown().join());
    window.render();
    assert(shown().includes('finished') && !shown().includes('working_directory'), 'the choice was not kept');
    assert.equal(JSON.parse(window.localStorage.getItem('rotari-run-columns')).finished, true);
    assert(cell('a', 'cpu_hours').textContent.includes('2.0'), 'the selected attempt hours are not shown');
    window.selectJobAttempt('default', 'run-1', 'a', 'att_20261010-205222-3185eff0-a-0');
    assert.equal(cell('a', 'attempt').querySelector('.id-tail').title, 'att_20261010-205222-3185eff0-a-0');
    choice('cpu_hours').checked = true;
    choice('cpu_hours').dispatchEvent(new window.Event('change'));
    assert(!cell('a', 'cpu_hours').hidden);
    assert.equal(cell('a', 'cpu_hours').textContent.trim(), '1.0Σ 2 attempts: 3.0');
    assert.equal(cell('a', 'gpu_hours').textContent.trim(), '0.5Σ 2 attempts: 1.0');
    assert(cell('b', 'cpu_hours').textContent.includes('unknown'), 'a missing count was rendered as zero');
    assert(cell('c', 'cpu_hours').textContent.includes('carried from old-run'), 'carried usage has no origin label');
    assert(document.querySelector('#summary').textContent.includes('3.0 CPU core-hours'));
    const usageDetails = document.querySelector('#summary a[href*="/usage/"]');
    assert(usageDetails, 'the run summary has no Usage link');
    const usageURL = new URL(usageDetails.getAttribute('href'), window.location.href);
    assert.equal(usageURL.searchParams.get('run'), 'run-1');
    assert.equal(usageURL.searchParams.get('project'), 'default');
    window.rewriteStaticLinks = () => {};
    window.render();
    assert(document.querySelector('#summary').textContent.includes('3.0 CPU core-hours'));
    assert.equal(document.querySelector('#summary a[href*="/usage/"]'), null, 'the static run page links to the live Usage page');
    if (errors.length) throw new Error(errors.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
}, 100);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("run jobs table check failed: %v\n%s", err, output)
	}
}
