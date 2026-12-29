package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The Hosts page lays out /api/hosts in its order: the counts, causes,
// possible node issue with the run linked and the Slurm option to copy (or
// when a job succeeded there since), and the probe facts. Its choices are
// its URL's, the host filter keeps the rows named, and the page shows the
// CLI command. A run page's node lines and a job's hosts link to it. A
// plain static export has no Hosts page; a demo export shows the report it
// recorded, without scheduled probes.
func TestHostsPage(t *testing.T) {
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
const newest = { at: '2026-12-22T10:00:00Z', base_dir: otherPath, project_name: 'asr', run_id: 'r 2',
  job_id: 'j 1', job_name: 'train <x>', attempt_id: 'a9', kind: 'executor', cause: 'Slurm job failed', elapsed_seconds: 12, node_issue: true,
  node_at_finish: { load: { one: 182.44, five: 90, fifteen: 10 }, cpus: 32, memory_available_bytes: 3 * 2 ** 30, memory_total_bytes: 251 * 2 ** 30 } };
const report = params => ({
  since: '2026-12-16T09:00:00Z', until: '2026-12-23T09:00:00Z', runs: 3,
  hosts: [
    { host: 'gpu12', hostnames: ['gpu12.cluster.example'], attempts: 5, failed: 4, quick_failed: 3, succeeded: 1, running: 0,
      causes: [{ kind: 'executor', cause: 'Slurm job failed', count: 4, last: newest }],
      recent_failures: [newest, { at: '2026-12-21T10:00:00Z', base_dir: currentPath, project_name: 'tts', run_id: 'r1',
        job_id: 'j2', attempt_id: 'a2', kind: 'executor', cause: 'Slurm job failed', elapsed_seconds: 30 }],
      failure_marks: [{ at: '2026-12-22T10:00:00Z', node_issue: true }, { at: '2026-12-22T10:00:30Z', node_issue: true },
        { at: '2026-12-21T10:00:00Z' }, { at: '2026-12-17T09:00:00Z' }],
      success_marks: ['2026-12-22T12:00:00Z'],
      last_seen: '2026-12-22T10:00:00Z', last_failed: '2026-12-22T10:00:00Z', last_succeeded: '2026-12-20T10:00:00Z',
      flags: [{ base_dir: otherPath, project_name: 'asr', run_id: 'r 2', quick_failed: 3, suggestion: 'resubmit with --exclude=gpu12', gpu_fault: { job_id: 'j1', evidence: '<b>GPU is lost' } }],
      exclude_option: '--exclude=gpu12',
      probe: { attempts: 2, fewer_gpus_than_allocated: 1, latest: { probed_at: '2026-12-22T09:59:00Z', attempt_id: 'a1',
        driver_version: '550.1', driver_cuda_version: '12.4', memory_total_bytes: 1073741824,
        local_disks: [{ path: '/tmp', fs_type: 'ext4', free_bytes: 2147483648 }] },
        checked: { probed_at: '2026-12-22T09:59:00Z', attempt_id: 'a1', met: false, requirements: [
          { kind: 'gpus', want: '1', have: '1 usable', met: true },
          { kind: 'writable', path: '/data/<x>', have: 'write timed out', met: false }] } } },
    { host: 'gpu07', attempts: 2, failed: 1, quick_failed: 1, succeeded: 1, running: 0,
      causes: [{ kind: 'executor', cause: 'Slurm job failed', count: 1 }],
      last_seen: '2026-12-22T11:00:00Z', last_succeeded: '2026-12-22T11:00:00Z',
      flags: [{ base_dir: currentPath, project_name: 'tts', run_id: 'r1', quick_failed: 1, suggestion: 'resubmit with --exclude=gpu07' }],
      exclude_option: '--exclude=gpu07', succeeded_after_flag: true },
    { host: 'cpu01', attempts: 1, failed: 0, quick_failed: 0, succeeded: 0, running: 1, last_seen: '2026-12-23T09:00:00Z' },
  ],
  problems: params.get('project') === 'asr' ? ['project asr run r9: unreadable'] : [],
});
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
        if (url === '/api/probe-hosts' && window.rewriteStaticLinks) throw new Error('a static page asked for scheduled probes');
        if (url === '/api/probe-hosts') return { ok: true, json: async () => ({ enabled: false, can_edit: false, basedirs: [] }) };
        if (String(url).startsWith('/api/hosts')) {
          requests.push(String(url));
          const params = new URLSearchParams(String(url).split('?')[1] || '');
          if (params.get('since') === 'soon') return { ok: false, statusText: 'Bad Request', text: async () => 'invalid since duration "soon"\n' };
          return { ok: true, json: async () => report(params) };
        }
        throw new Error('unexpected fetch: ' + url);
      };
      if (beforeParse) beforeParse(window);
    },
  });
};
const settle = () => new Promise(resolve => setTimeout(resolve, 100));
(async () => {
  const dom = load('http://127.0.0.1/hosts/');
  await settle();
  const window = dom.window, document = window.document;
  const page = document.querySelector('#app .hosts-page');
  assert(page, 'the Hosts page is not drawn');
  assert.equal(document.getElementById('page-title').textContent, 'Host report');
  assert.equal(document.querySelector('.sidebar-hosts-link').textContent.trim(), 'Host report');
  assert(document.querySelector('.sidebar-hosts-link').classList.contains('active'));
  assert.equal(page.querySelector('.hosts-scheduled a').getAttribute('href'), '/scheduled/');
  assert.deepEqual(requests, ['/api/hosts']);
  assert(page.textContent.includes("What jobs saw on each host when they ran there, not the host's current state."));
  assert.equal(page.querySelector('.hosts-computed').textContent,
    '3 hosts in 3 runs, attempts from ' + window.formatDateTime('2026-12-16T09:00:00Z') + ' to ' + window.formatDateTime('2026-12-23T09:00:00Z') + ', read at ' + window.formatClock('2026-12-23T09:00:00Z') + '.');
  // The timeline has a lane for each host with failure marks: red where
  // the run flagged the host, amber otherwise, failures at the same spot
  // sharing one mark, placed on the window from since to until; successes
  // are green, drawn first so failures cover them.
  const lanes = [...page.querySelectorAll('.hosts-timeline-host')];
  assert.deepEqual(lanes.map(lane => lane.dataset.host), ['gpu12']);
  const marks = [...page.querySelectorAll('.hosts-timeline-lane .hosts-mark')];
  assert.deepEqual(marks.map(mark => mark.className), ['hosts-mark hosts-mark-ok', 'hosts-mark hosts-mark-other', 'hosts-mark hosts-mark-other', 'hosts-mark hosts-mark-node']);
  assert(marks[0].title.startsWith('1 success, '), marks[0].title);
  marks.shift();
  const node = marks[2];
  assert(node.title.startsWith('2 failures, possible node issue, '), node.title);
  const position = time => (Date.parse(time) - Date.parse('2026-12-16T09:00:00Z')) / (7 * 24 * 3600e3) * 100;
  assert(Math.abs(parseFloat(node.style.left) - position('2026-12-22T10:00:00Z')) < 0.2, node.style.left);
  assert(Math.abs(parseFloat(marks[0].style.left) - position('2026-12-21T10:00:00Z')) < 0.2 || Math.abs(parseFloat(marks[1].style.left) - position('2026-12-21T10:00:00Z')) < 0.2);
  assert(page.querySelectorAll('.hosts-timeline-axis .hosts-timeline-tick').length >= 6, 'a 7-day window is labeled by day');
  assert(page.querySelector('.hosts-timeline-legend').textContent.includes('possible node issue'));
  assert(page.querySelector('.hosts-timeline-legend').textContent.includes('succeeded'));
  assert.equal(page.querySelector('.hosts-timeline h2').textContent, 'Jobs over time');
  // One row per host, in the report's order; only a host still flagged is
  // marked.
  const rows = [...page.querySelectorAll('.hosts-hosts tbody tr')];
  assert.deepEqual(rows.map(row => row.dataset.host), ['gpu12', 'gpu07', 'cpu01']);
  assert.deepEqual(rows.map(row => row.classList.contains('hosts-flagged')), [true, false, false]);
  const cells = row => [...row.cells].map(cell => cell.textContent);
  const lastFailed = window.formatDateTime('2026-12-22T10:00:00Z');
  assert.deepEqual(cells(rows[0]).slice(0, 6), ['gpu12 gpu12.cluster.example possible node issue', '5', '43 within 60slast ' + lastFailed, '1', '0', 'Slurm job failed ×4 last ' + lastFailed]);
  // A cause's newest failure links to its job in its state directory.
  assert.equal(rows[0].querySelector('.hosts-cause a').getAttribute('href'), '/_basedir/' + otherID + '/project/asr/run/r%202?job_id=j%201');
  // A host's failures are a click away, newest first, each linked to its
  // job; a host without failures has no toggle.
  assert.equal(rows[2].querySelector('.usage-expand'), null);
  const toggle = rows[0].querySelector('.usage-expand');
  assert.equal(toggle.getAttribute('aria-expanded'), 'false');
  toggle.click();
  const failureRows = [...page.querySelectorAll('.hosts-failures tbody tr')];
  assert.equal(failureRows.length, 2);
  // With several state directories, each failure names its own.
  const first = cells(failureRows[0]);
  assert.deepEqual([first[0], ...first.slice(2)], [lastFailed, 'r 2', 'train <x>', 'Slurm job failedload 182.4 (32 CPUs), memory 3.0 of 251.0 GiB available', '12s']);
  // How busy the host was is under the cause, only where it was recorded.
  assert.deepEqual(failureRows.map(row => row.querySelectorAll('.node-load').length), [1, 0]);
  assert(first[1].endsWith(' / asr') && first[1] !== ' / asr', first[1]);
  assert.equal(failureRows[0].querySelector('a').getAttribute('href'), '/_basedir/' + otherID + '/project/asr/run/r%202?job_id=j%201');
  assert.equal(failureRows[1].querySelector('a').getAttribute('href'), '/project/tts/run/r1?job_id=j2');
  // A failure whose run flagged the host is marked as one.
  assert.deepEqual(failureRows.map(row => row.classList.contains('hosts-failure-node')), [true, false]);
  assert(page.querySelector('.hosts-failures-row').textContent.includes('The newest 2 of 4 failures.'));
  assert.equal(page.querySelector('.hosts-hosts .usage-expand').getAttribute('aria-expanded'), 'true');
  page.querySelector('.hosts-hosts .usage-expand').click();
  assert.equal(page.querySelector('.hosts-failures'), null);
  // A host's name on the timeline lists its failures in the table.
  lanes[0].click();
  assert.equal(page.querySelectorAll('.hosts-failures tbody tr').length, 2);
  page.querySelector('.hosts-hosts .usage-expand').click();
  // Refresh asks the server to read the runs again.
  page.querySelector('.hosts-refresh').click();
  await settle();
  assert.deepEqual(requests, ['/api/hosts', '/api/hosts?refresh=true']);
  requests.length = 1;
  // The flagging run is linked in its state directory; the option can be
  // copied; a host where a job succeeded since gets no option.
  const run = rows[0].querySelector('.hosts-flag-run a');
  assert.equal(run.getAttribute('href'), '/_basedir/' + otherID + '/project/asr/run/r%202');
  assert.equal(rows[0].querySelector('.gpu-fault').textContent, 'GPU fault in the log of job j1: <b>GPU is lost');
  assert.equal(rows[0].querySelector('.hosts-exclude code').textContent, '--exclude=gpu12');
  assert(rows[0].querySelector('.hosts-exclude .copy-button, .hosts-exclude button'), 'no copy button for the option');
  assert.equal(rows[1].querySelector('.hosts-exclude'), null);
  assert(cells(rows[1])[6].includes('a job succeeded here since, last ' + window.formatDateTime('2026-12-22T11:00:00Z')), cells(rows[1])[6]);
  assert.equal(rows[1].querySelector('.hosts-flag-run a').getAttribute('href'), '/project/tts/run/r1');
  // A probe that passed without checking what failed leaves the option there;
  // one that met it does not.
  const probedFlag = succeeded_after_flag => window.hostsFlagHTML({ flags: [{ base_dir: currentPath, project_name: 'tts', run_id: 'r1' }],
    exclude_option: '--exclude=gpu07', probe_passed_after_flag: '2026-12-22T11:00:00Z', succeeded_after_flag });
  assert(probedFlag(false).includes('did not check all they failed on') && probedFlag(false).includes('--exclude=gpu07'), probedFlag(false));
  assert(probedFlag(true).includes('a probe has since met what the jobs failed on') && !probedFlag(true).includes('--exclude'), probedFlag(true));
  // Probe facts of the node.
  const probe = cells(rows[0])[7];
  assert.equal(rows[0].querySelector('.hosts-unmet').textContent, 'not met ' + window.formatDateTime('2026-12-22T09:59:00Z') + ': writable /data/<x>: write timed out');
  assert(probe.includes('met ' + window.formatDateTime('2026-12-22T09:59:00Z') + ': gpus >= 1'), probe);
  assert(probe.startsWith('2 attempts, newest ' + window.formatDateTime('2026-12-22T09:59:00Z')), probe);
  for (const fact of ['driver 550.1 (CUDA 12.4)', 'memory 1.0 GiB', '/tmp 2.0 GiB free', 'fewer GPUs usable than allocated in 1 attempt'])
    assert(probe.includes(fact), probe + ' lacks ' + fact);
  assert.equal(cells(rows[2])[7], '-');
  assert.equal(page.querySelector('.hosts-command').textContent.includes('rotari host-report'), true);

  // A host's own name, such as a Slurm node's fully qualified name, keeps
  // its row too.
  const filterOwn = page.querySelector('.hosts-filter');
  filterOwn.value = 'gpu12.cluster.example';
  filterOwn.dispatchEvent(new window.Event('change'));
  await settle();
  assert.deepEqual([...page.querySelectorAll('.hosts-hosts tbody tr.hosts-row')].map(row => row.dataset.host), ['gpu12']);
  assert.equal(page.querySelector('.hosts-missing'), null);
  // The host filter keeps the rows named, in the URL, without asking again.
  const filter = page.querySelector('.hosts-filter');
  filter.value = 'gpu07, nosuch';
  filter.dispatchEvent(new window.Event('change'));
  await settle();
  assert.equal(window.location.search, '?host=gpu07%2Cnosuch');
  assert.equal(requests.length, 1);
  assert.deepEqual([...page.querySelectorAll('.hosts-hosts tbody tr')].map(row => row.dataset.host), ['gpu07']);
  assert(page.querySelector('.hosts-missing').textContent.includes('nosuch'));
  // Window, state directory, and project ask again with the API's options.
  const since = page.querySelector('.hosts-since');
  since.value = '30d';
  since.dispatchEvent(new window.Event('change'));
  await settle();
  const basedir = page.querySelector('.hosts-basedir');
  basedir.value = otherID;
  basedir.dispatchEvent(new window.Event('change'));
  await settle();
  const project = page.querySelector('.hosts-project');
  project.value = 'asr';
  project.dispatchEvent(new window.Event('change'));
  await settle();
  const query = new URLSearchParams(requests.at(-1).split('?')[1]);
  assert.deepEqual([...query.entries()], [['since', '30d'], ['basedir', otherID], ['project', 'asr']]);
  assert(page.querySelector('.hosts-problems').textContent.includes('Left out project asr run r9: unreadable'));
  assert.equal(page.querySelector('.hosts-command').textContent.includes("rotari host-report --since '30d' -b '" + otherPath + "' --project-name 'asr'"), true, page.querySelector('.hosts-command').textContent);
  // An error is shown, not an empty table.
  window.history.replaceState(null, '', '/hosts/?since=soon');
  await window.hostsLoad();
  assert(page.querySelector('.hosts-error').textContent.includes('invalid since duration "soon"'));
  assert.equal(page.querySelector('.hosts-hosts'), null);

  // A run page's node lines and a job's hosts link to the Hosts page.
  assert.equal(window.hostLinkHTML('gpu 1'), '<a class="link host-link basedir-switch" href="/hosts/?host=gpu%201" title="How jobs ended on gpu 1 across runs">gpu 1</a>');

  // A static export has no Hosts page and no link to it.
  const before = requests.length;
  const exported = load('http://127.0.0.1/hosts/', window => { window.rewriteStaticLinks = () => {}; });
  await settle();
  assert(exported.window.document.querySelector('#app .hosts-page').textContent.includes('Host report needs the rotari web server'));
  assert(exported.window.document.querySelector('.sidebar-hosts-link').hidden);
  assert.equal(exported.window.hostLinkHTML('gpu12'), 'gpu12');
  assert.equal(requests.length, before, 'a static export asked for hosts');
  // A demo export shows the report it recorded, with the sidebar link, but
  // no scheduled probes, which only a live server runs.
  const demoRequests = requests.length;
  const demo = load('http://127.0.0.1/hosts/', window => { window.rewriteStaticLinks = () => {}; window.staticDemo = () => true; });
  await settle();
  const demoPage = demo.window.document.querySelector('#app .hosts-page');
  assert.deepEqual([...demoPage.querySelectorAll('.hosts-hosts tbody tr')].map(row => row.dataset.host), ['gpu12', 'gpu07', 'cpu01']);
  assert(!demo.window.document.querySelector('.sidebar-hosts-link').hidden);
  assert.equal(demoPage.querySelector('.probe-hosts'), null);
  assert.equal(requests.length, demoRequests + 1);
  if (errors.length) throw new Error(errors.join('\n'));
  process.exit(0);
})().catch(error => { console.error(error.stack || String(error)); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, htmlPath, current, basedirID(current), other, basedirID(other)).CombinedOutput(); err != nil {
		t.Fatalf("hosts page check failed: %v\n%s", err, output)
	}
}
