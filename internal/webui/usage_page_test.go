package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The Usage page groups by the first tag key when the URL names none and
// writes that choice to the URL; it draws one bar and one table row per
// group from the report, keeps unknown resource counts off the hours chart, links each
// attempt to its run, reports a missing basedir, keeps its choices in the
// URL, shows identicons in its selects' lists, and shows the CLI command. A
// static export has no Usage page.
func TestUsagePage(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	current := t.TempDir()
	other := t.TempDir()
	missing := filepath.Join(t.TempDir(), "gone")
	site := siteFor(current)
	site.BaseDirs = []string{other, missing}
	htmlPath := filepath.Join(t.TempDir(), "index.html")
	if err := os.WriteFile(htmlPath, []byte(site.webHTML()), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const [, html, currentPath, currentID, otherPath, otherID] = process.argv;
const attempt = (basedir, project, run, job, outcome, extra = {}) => ({
  basedir, project, run_id: run, run_name: '', job_id: job, job_name: job, attempt_id: '0',
  started_at: '2026-12-14T08:00:00Z', finished_at: '2026-12-14T09:00:00Z', wall_seconds: 3600,
  cpus: 4, cpus_source: 'detected', cpu_hours: 4,
  gpus: 2, gpus_source: 'detected', gpu_hours: 2, outcome, ...extra,
});
const group = (by, fields) => ({
  by, projects: 1, runs: 1, jobs: 1, attempts: 1, failed: 0, wall_seconds: 3600, gpu_hours: 2,
  succeeded_wall_seconds: 3600, failed_wall_seconds: 0, other_wall_seconds: 0,
  cpu_hours: 2, succeeded_cpu_hours: 2, failed_cpu_hours: 0, other_cpu_hours: 0,
  cpu_unknown_jobs: 0, cpu_unknown_wall_seconds: 0,
  succeeded_gpu_hours: 2, failed_gpu_hours: 0, other_gpu_hours: 0, gpu_unknown_jobs: 0,
  gpu_unknown_wall_seconds: 0, running: false, ...fields,
});
const report = (by, params) => {
  if (by[0] === 'run-id' || by[0] === 'job-id') {
    const value = by[0] === 'run-id' ? 'r1' : 'train';
    const record = attempt(currentPath, 'asr', 'r1', 'train', 'success', { run_name: 'experiment', job_name: 'trainer' });
    const fields = { attempt_list: [record] };
    return {
      by, since: params.has('run') && !params.has('since') ? 'whole run' : params.get('since') || '30d',
      computed_at: '2026-12-14T09:30:00Z', tag_keys: ['exp'], estimate: false,
      groups: [group({ [by[0]]: value }, fields)],
      total: group({}, { projects: 1, runs: 1, jobs: 1, attempts: 1, wall_seconds: 3600, cpu_hours: 2, gpu_hours: 2 }),
    };
  }
  const groups = by[0] === 'exp' ? [
    group({ exp: 'lr', ...(by[1] ? { project: 'asr' } : {}) }, { attempts: 2, failed: 1, jobs: 2, wall_seconds: 7200, succeeded_wall_seconds: 3600, failed_wall_seconds: 3600, cpu_hours: 3, succeeded_cpu_hours: 2, failed_cpu_hours: 1, gpu_hours: 3, failed_gpu_hours: 1, attempt_list: [
      attempt(currentPath, 'asr', 'r1', 'train', 'success'),
      attempt(otherPath, 'asr', 'r 2', 'train', 'failed', { gpus: 1, gpu_hours: 1 }),
    ] }),
    group({ exp: 'beam', ...(by[1] ? { project: 'tts' } : {}) }, { cpu_hours: null, cpu_unknown_jobs: 1, cpu_unknown_wall_seconds: 7200, succeeded_cpu_hours: 0, gpu_hours: 0, succeeded_gpu_hours: 0, gpu_unknown_jobs: 1, gpu_unknown_wall_seconds: 7200, wall_seconds: 7200, succeeded_wall_seconds: 7200, attempt_list: [
      attempt(otherPath, 'tts', 'r3', 'decode', 'success', { cpus: null, cpus_source: '', cpu_hours: null, gpus: null, gpus_source: '', gpu_hours: null, wall_seconds: 7200 }),
    ] }),
  ] : [group({ project: 'asr' }, { attempt_list: [] })];
  return {
    by, since: params.has('run') && !params.has('since') ? 'whole run' : params.get('since') || '30d',
    ...(params.has('run') ? { run_id: params.get('run') } : {}),
    computed_at: '2026-12-14T09:30:00Z', tag_keys: ['exp'], estimate: false, groups,
    total: group({}, { projects: 2, runs: 3, jobs: 3, attempts: 3, failed: 1, wall_seconds: 10800, succeeded_wall_seconds: 7200, failed_wall_seconds: 3600, cpu_hours: 3, succeeded_cpu_hours: 2, failed_cpu_hours: 1, cpu_unknown_jobs: 1, cpu_unknown_wall_seconds: 7200, gpu_hours: 3, failed_gpu_hours: 1, gpu_unknown_jobs: 1, gpu_unknown_wall_seconds: 7200 }),
  };
};
const state = { base_dir: currentPath, projects: [] };
const requests = [];
const errors = [];
const load = (url, beforeParse) => {
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
  return new JSDOM(fs.readFileSync(html, 'utf8'), {
    runScripts: 'dangerously', url, virtualConsole,
    beforeParse(window) {
      window.setInterval = () => 1;
      window.fetch = async (url) => {
        if (url === '/api/state') return { ok: true, json: async () => state };
        if (String(url).startsWith('/api/projects?basedir_id=')) {
          const id = new URLSearchParams(String(url).split('?')[1]).get('basedir_id');
          return {
            ok: true,
            json: async () => ({ projects: id === currentID ? ['asr'] : ['asr', 'tts'] }),
          };
        }
        if (String(url).includes('/api/project?project_name=asr'))
          return {
            ok: true,
            json: async () => ({ runs: [{ run_id: 'r 2', run_name: 'experiment', started_at: '2026-12-14' }] }),
          };
        if (String(url).startsWith('/api/project?project_name='))
          return { ok: true, json: async () => ({ runs: [] }) };
        if (String(url).startsWith('/api/usage?')) {
          requests.push(String(url));
          const params = new URLSearchParams(String(url).split('?')[1]);
          if (params.get('since') === 'soon') return { ok: false, statusText: 'Bad Request', text: async () => 'invalid since duration "soon"\n' };
          return { ok: true, json: async () => report(params.getAll('by'), params) };
        }
        throw new Error('unexpected fetch: ' + url);
      };
      if (beforeParse) beforeParse(window);
    },
  });
};
const settle = () => new Promise(resolve => setTimeout(resolve, 100));
(async () => {
  const dom = load('http://127.0.0.1/usage/');
  await settle();
  const window = dom.window, document = window.document;
  const page = document.querySelector('#app .usage-page');
  assert(page, 'the Usage page is not drawn');
  assert(document.querySelector('.sidebar-usage-link').classList.contains('active'));
  // No grouping in the URL: by project first, then by the first tag key.
  const query = url => new URLSearchParams(url.split('?')[1]);
  assert.deepEqual(requests.map(url => query(url).getAll('by')), [['project'], ['exp']]);
  assert(requests.every(url => query(url).get('attempts') === 'true' && !query(url).has('refresh')), requests.join());
  assert.equal(window.location.search, '?by=exp');
  assert.equal(page.querySelector('.usage-by-first').value, 'exp');
  assert.equal(page.querySelector('.usage-computed').textContent, 'Computed ' + window.formatClock('2026-12-14T09:30:00Z') + ' from 3 runs in 2 projects, attempts started within 30d.');
  // Wall time is the default chart; both groups have two hours.
  assert.equal(page.querySelector('.usage-chart-title').textContent, 'Wall time by exp');
  assert.deepEqual(
    [...page.querySelector('.usage-project').options].map(option => option.value),
    ['', 'asr', 'tts'],
    'Project is a dropdown populated across state directories',
  );
  assert.equal(page.querySelector('.usage-project option[value="asr"]').textContent, 'asr (2 state directories)');
  const rows = [...page.querySelectorAll('.usage-row')];
  assert.deepEqual(rows.map(row => row.querySelector('.usage-label').textContent), ['lr', 'beam']);
  const width = (row, tone) => Number(row.querySelector('.usage-segment-' + tone)?.getAttribute('width') || 0);
  assert.deepEqual([width(rows[0], 'ok'), width(rows[0], 'bad')], [500, 500]);
  assert.deepEqual([width(rows[1], 'ok'), width(rows[1], 'unknown')], [1000, 0]);
  // The table: one row per group, then the total.
  const groups = [...page.querySelectorAll('.usage-groups tbody tr.usage-group')];
  assert.deepEqual(groups.map(row => [...row.cells].map(cell => cell.textContent)), [
    ['lr', '2', '2', '1', '2h00m', '3.0', '0 jobs', '3.0', '0 jobs'],
    ['beam', '1', '1', '0', '2h00m', '-', '1 job', '0.0', '1 job'],
  ]);
  assert.deepEqual([...page.querySelector('.usage-total').cells].map(cell => cell.textContent), ['total', '3', '3', '1', '3h00m', '3.0', '1 job', '3.0', '1 job']);
  // Expanding a group lists its attempts, linked to their runs.
  groups[0].querySelector('.usage-expand').click();
  const links = [...page.querySelectorAll('.usage-attempts .usage-attempt-link')].map(link => link.getAttribute('href'));
  assert.deepEqual(links, ['/project/asr/run/r1?job_id=train', '/_basedir/' + otherID + '/project/asr/run/r%202?job_id=train']);
  assert.equal(requests.length, 2, 'expanding a group asked the server again');
  // The missing basedir is named.
  assert(page.querySelector('.usage-problems').textContent.includes('no longer exists'));
  assert(page.querySelector('.usage-command').textContent.includes("rotari usage --by 'exp'"));
  // Each control writes the URL and asks again.
  const second = page.querySelector('.usage-by-second');
  second.value = 'project';
  second.dispatchEvent(new window.Event('change'));
  await settle();
  assert.equal(window.location.search, '?by=exp&by=project');
  assert.deepEqual(query(requests.at(-1)).getAll('by'), ['exp', 'project']);
  assert.deepEqual([...page.querySelectorAll('.usage-groups thead th')].slice(0, 2).map(th => th.textContent), ['exp', 'project']);
  // Project icons are keyed by basedir: asr's attempts come from two, so its
  // group has none; tts's come from one.
  const iconOf = (...parts) => {
    const template = document.createElement('template');
    template.innerHTML = window.idIconHTML(...parts);
    return template.content.firstChild.outerHTML;
  };
  assert.deepEqual(
    [...page.querySelectorAll('.usage-row .usage-label')].map(label => label.querySelector('svg.id-icon-project')?.outerHTML ?? null),
    [null, iconOf('project', otherPath, 'tts')],
  );
  // The project select opens a list that shows each option's identicon:
  // tts's, and a blank in its place for All projects and asr. It follows
  // the options while it is open; the keys move in it, Enter or a click
  // chooses as the browser's list does, and Escape or a press elsewhere
  // closes it.
  const projectSelect = page.querySelector('.usage-project');
  const press = target => target.dispatchEvent(new window.MouseEvent('mousedown', { bubbles: true, cancelable: true, button: 0 }));
  const key = name => projectSelect.dispatchEvent(new window.KeyboardEvent('keydown', { key: name, bubbles: true, cancelable: true }));
  const list = () => document.querySelector('.id-icon-list');
  const items = () => [...list().querySelectorAll('[role="option"]')];
  press(projectSelect);
  assert.equal(document.activeElement, projectSelect);
  assert.deepEqual(items().map(item => item.textContent), ['All projects', 'asr (2 state directories)', 'tts']);
  assert.deepEqual(
    items().map(item => item.querySelector('svg.id-icon')?.outerHTML ?? (item.querySelector('.id-icon-list-blank') ? 'blank' : null)),
    ['blank', 'blank', iconOf('project', otherPath, 'tts')],
  );
  assert.deepEqual(items().map(item => item.getAttribute('aria-selected')), ['true', 'false', 'false']);
  assert.equal(projectSelect.getAttribute('aria-activedescendant'), items()[0].id);
  projectSelect.add(new window.Option('later', 'later'));
  await settle();
  assert.equal(items().at(-1).textContent, 'later');
  projectSelect.lastElementChild.remove();
  await settle();
  assert.equal(items().length, 3);
  key('t');
  assert(items()[2].classList.contains('active'));
  key('Escape');
  assert.equal(list(), null);
  assert.equal(projectSelect.value, '');
  const asked = requests.length;
  key('ArrowDown');
  key('End');
  key('ArrowUp');
  key('Enter');
  assert.equal(list(), null);
  await settle();
  assert.equal(projectSelect.value, 'asr');
  assert.equal(query(window.location.search).get('project'), 'asr');
  assert.equal(requests.length, asked + 1);
  press(projectSelect);
  items()[0].click();
  assert.equal(list(), null);
  await settle();
  assert.equal(query(window.location.search).has('project'), false);
  press(projectSelect);
  press(page);
  assert.equal(list(), null);
  const since = page.querySelector('.usage-since');
  since.value = '7d';
  since.dispatchEvent(new window.Event('change'));
  await settle();
  const basedir = page.querySelector('.usage-basedir');
  // The missing basedir is not offered.
  const offered = [...basedir.options].map(option => option.value);
  assert.equal(offered[0], '');
  assert.deepEqual(offered.slice(1).sort(), [currentID, otherID].sort());
  basedir.value = otherID;
  basedir.dispatchEvent(new window.Event('change'));
  await settle();
  const project = page.querySelector('.usage-project');
  project.value = 'asr';
  project.dispatchEvent(new window.Event('change'));
  await settle();
  const runSelect = page.querySelector('.usage-run');
  assert.equal(page.querySelector('.usage-run-label').hidden, false);
  assert.deepEqual([...runSelect.options].map(option => option.value), ['', 'r 2']);
  const success = page.querySelector('.usage-success');
  success.checked = true;
  success.dispatchEvent(new window.Event('change'));
  await settle();
  assert.equal(window.location.search, '?by=exp&by=project&since=7d&basedir=' + otherID + '&project=asr&success=true');
  assert.equal(requests.at(-1), '/api/usage?by=exp&by=project&since=7d&basedir=' + otherID + '&project=asr&success=true&attempts=true');
  assert(page.querySelector('.usage-command').textContent.includes("rotari usage --by 'exp' --by 'project' --since '7d' -b '" + otherPath + "' --success --project-name 'asr'"), page.querySelector('.usage-command').textContent);
  const metric = page.querySelector('.usage-metric');
  metric.value = 'cpu';
  metric.dispatchEvent(new window.Event('change'));
  await settle();
  assert.equal(window.location.search, '?by=exp&by=project&since=7d&basedir=' + otherID + '&project=asr&success=true&metric=cpu');
  assert(!new URLSearchParams(requests.at(-1).split('?')[1]).has('metric'), 'chart metric was sent to the report API');
  assert.equal(page.querySelector('.usage-chart-title').textContent, 'CPU core-hours by exp and project');
  assert.deepEqual([width(page.querySelectorAll('.usage-row')[0], 'ok'), width(page.querySelectorAll('.usage-row')[0], 'bad')], [666.67, 333.33]);
  assert.equal(page.querySelectorAll('.usage-segment-unknown').length, 0, 'unknown wall time was mixed into CPU core-hours');
  assert(page.querySelectorAll('.usage-row')[1].querySelector('.usage-value').textContent.includes('2h00m wall omitted'));
  // Refresh asks the server to read the attempts again.
  page.querySelector('.usage-refresh').click();
  await settle();
  assert.equal(query(requests.at(-1)).get('refresh'), 'true');
  // A custom window the server rejects is shown, not dropped.
  since.value = 'custom';
  since.dispatchEvent(new window.Event('change'));
  const custom = page.querySelector('.usage-since-custom');
  assert(!custom.hidden);
  custom.value = 'soon';
  custom.dispatchEvent(new window.Event('change'));
  await settle();
  assert.equal(query(window.location.search).get('since'), 'soon');
  assert.equal(page.querySelector('.usage-error').textContent, 'invalid since duration "soon"');
  assert(page.querySelector('.usage-chart-panel').hidden);
  page.querySelector('.usage-run').value = 'r 2';
  page.querySelector('.usage-run').dispatchEvent(new window.Event('change'));
  await settle();
  assert.equal(query(window.location.search).get('run'), 'r 2');
  assert.equal(query(window.location.search).has('since'), false);
  assert.equal(query(requests.at(-1)).get('run'), 'r 2');
  assert.equal(query(requests.at(-1)).has('since'), false);

  const firstGroup = page.querySelector('.usage-by-first');
  const secondGroup = page.querySelector('.usage-by-second');
  secondGroup.value = '';
  secondGroup.dispatchEvent(new window.Event('change'));
  await settle();
  firstGroup.value = 'run-id';
  firstGroup.dispatchEvent(new window.Event('change'));
  await settle();
  assert.equal(page.querySelector('.usage-group-link').textContent, 'experiment (r1)');
  assert.equal(page.querySelector('.usage-group-link').getAttribute('href'), '/project/asr/run/r1');
  firstGroup.value = 'job-id';
  firstGroup.dispatchEvent(new window.Event('change'));
  await settle();
  assert.equal(page.querySelector('.usage-group-link').textContent, 'trainer (train)');
  assert.equal(page.querySelector('.usage-group-link').getAttribute('href'), '/project/asr/run/r1?job_id=train');

  const projectPicker = page.querySelector('.usage-project');
  projectPicker.value = 'tts';
  projectPicker.dispatchEvent(new window.Event('change'));
  await settle();
  basedir.value = currentID;
  basedir.dispatchEvent(new window.Event('change'));
  await settle();
  assert.equal(page.querySelector('.usage-project').value, '');
  assert(page.querySelector('.usage-problems').textContent.includes('Project tts is not in the selected state directory; reset to All projects.'));

  // A static export has no Usage page and no link to it.
  const before = requests.length;
  const exported = load('http://127.0.0.1/usage/', window => { window.rewriteStaticLinks = () => {}; });
  await settle();
  assert(exported.window.document.querySelector('#app .usage-page').textContent.includes('Usage needs the rotari web server'));
  assert(exported.window.document.querySelector('.sidebar-usage-link').hidden);
  assert.equal(requests.length, before, 'a static export asked for usage');
  if (errors.length) throw new Error(errors.join('\n'));
  process.exit(0);
})().catch(error => { console.error(error.stack || String(error)); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, htmlPath, current, basedirID(current), other, basedirID(other)).CombinedOutput(); err != nil {
		t.Fatalf("usage page check failed: %v\n%s", err, output)
	}
}

// A project's queue shows each queued job's estimated duration once
// /api/queue-estimates answers, the median range of an array's tasks, and
// the total; a run that finishes asks for the estimates again with
// refresh, and the answer is written in place.
func TestQueueEstimates(t *testing.T) {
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
const job = (id, extra) => ({ id, name: id, command: ['python', id + '.py'], executor: 'local', ...extra });
const project = {
  project_name: 'demo', _loaded: true, runs: [],
  queue: { commands: [job('prep'), job('sweep', { array: { first: 1, last: 2 } }), job('eval')] },
};
const state = { base_dir: '/state', projects: [project] };
const estimate = (median, extra = {}) => ({ median_seconds: median, min_seconds: median - 30, max_seconds: median + 30, samples: 3, match_level: 'fingerprint', ...extra });
let answer = {
  computed_at: '2026-12-14T09:00:00Z',
  jobs: [
    { job_id: 'prep', estimate: estimate(330) },
    { job_id: 'sweep[1]', array_group: 'sweep', estimate: estimate(60) },
    { job_id: 'sweep[2]', array_group: 'sweep', estimate: estimate(3720) },
    { job_id: 'eval', estimate: null },
  ],
  total_estimate: null,
};
const requests = [];
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/project/demo',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async (url) => {
      if (url === '/api/state') return { ok: true, json: async () => state };
      if (String(url).startsWith('/api/queue-estimates?')) {
        requests.push(String(url));
        const body = answer;
        return { ok: true, json: async () => body };
      }
      throw new Error('unexpected fetch: ' + url);
    };
  },
});
const settle = () => new Promise(resolve => setTimeout(resolve, 100));
(async () => {
  await settle();
  const window = dom.window, document = window.document;
  const cell = id => document.querySelector('.web-queue-commands .queue-estimate[data-job-id="' + id + '"]');
  const total = () => document.querySelector('.web-queue-commands .queue-estimate-total').textContent;
  assert.deepEqual(requests, ['/api/queue-estimates?project_name=demo']);
  assert.equal(cell('prep').textContent, '5m30s5m00s–6m00s3 samples, fingerprint');
  assert.equal(cell('sweep').textContent, '1m00s–1h02mmedian per task, 2 tasks');
  assert.equal(cell('eval').textContent, 'no history');
  assert(total().startsWith('No total estimate: a queued job has no successful history.'), total());
  assert(total().includes('a run skips jobs whose result it can carry'), total());
  // Another state with the same queue and runs does not ask again.
  state.projects = [{ ...project, queue: { commands: [...project.queue.commands] } }];
  await window.refresh();
  await settle();
  assert.equal(requests.length, 1, requests.join());
  // A run that finished asks again, reading the history afresh.
  answer = { ...answer, jobs: answer.jobs.map(item => item.job_id === 'eval' ? { ...item, estimate: estimate(90) } : item), total_estimate: { seconds: 3720, method: 'longest-job', concurrency: 0 } };
  state.projects = [{ ...project, runs: [{ run_id: 'r1', finished_at: '2026-12-14T09:05:00Z', jobs: [] }] }];
  await window.refresh();
  await settle();
  assert.deepEqual(requests.at(-1), '/api/queue-estimates?project_name=demo&refresh=true');
  assert.equal(cell('eval').textContent, '1m30s1m00s–2m00s3 samples, fingerprint');
  assert(total().startsWith('If every queued job runs at once: about 1h02m (the longest job).'), total());
  if (errors.length) throw new Error(errors.join('\n'));
  process.exit(0);
})().catch(error => { console.error(error.stack || String(error)); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("queue estimate check failed: %v\n%s", err, output)
	}
}
