package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The Activity page opens on the latest day with runs when today has none,
// and says so; it groups that day's lanes by basedir, one per project, marks
// each project with its project icon, links each bar to its run page,
// lists where each project ran, and reports a missing basedir. The legend
// names the selected day's projects and folds the month's others behind a
// button; legend, lane, and Where you worked names link to the project.
func TestActivityPage(t *testing.T) {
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
// Runs two days ago, local time, so today has none.
const day = new Date(); day.setHours(0, 0, 0, 0); day.setDate(day.getDate() - 2);
const at = hours => new Date(day.getTime() + hours * 3600000).toISOString();
const run = (basedir, project, id, start, end, lifecycle, extra = {}) => ({
  basedir_id: basedir, project_name: project, run_id: id, lifecycle, exit_code: lifecycle === 'failed' ? 1 : 0,
  started_at: at(start), ends_at: at(end), finished_at: at(end), note_count: 0, ...extra,
});
const activity = {
  now: new Date().toISOString(),
  latest_started_at: at(15),
  basedirs: [
    { id: 'A', path: '/work/asr/.rotari-state', parent: 'asr', name: '.rotari-state', current: true },
    { id: 'B', path: '/work/tts/.rotari-state', parent: 'tts', name: '.rotari-state' },
    { id: 'C', path: '/gone/.rotari-state', parent: 'gone', name: '.rotari-state', missing: true },
  ],
  runs: [
    run('A', 'train', 'r1', 9, 11, 'finished', { run_name: 'baseline', cwd: '/src/asr', sources: ['git 0123456789ab (clean) in /src/asr'] }),
    run('A', 'train', 'r2', 13, 14, 'failed', { run_name: 'lr-3e-4', cwd: '/src/asr-wt/agent', started_by: { interface: 'mcp', actor: 'claude-code' } }),
    run('A', 'eval', 'r3', 15, 16, 'finished'),
    run('B', 'default', 'r4', 10, 12, 'finished', { first_note: 'beam 8', note_count: 1 }),
  ],
};
// A project that ran the day before in the same month, but not on the
// selected day, folds away in the legend.
const earlierInMonth = day.getDate() > 1;
if (earlierInMonth) activity.runs.push(run('B', 'older', 'r5', -14, -13, 'finished'));
const state = { base_dir: '/work/asr/.rotari-state', projects: [] };
const requests = [];
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/activity/',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async (url) => {
      if (url === '/api/state') return { ok: true, json: async () => state };
      if (String(url).startsWith('/api/activity?')) { requests.push(String(url)); return { ok: true, json: async () => activity }; }
      throw new Error('unexpected fetch: ' + url);
    };
  },
});
setTimeout(() => {
  try {
    const document = dom.window.document;
    const page = document.querySelector('#app .activity-page');
    assert(page, 'the Activity page is not drawn');
    assert(/from=.*&to=/.test(requests[0]), requests.join());
    // Today has no runs; the latest start leads straight to its month.
    assert(requests.length <= 2, 'the page searched month by month: ' + requests.length + ' requests');
    assert(document.querySelector('.sidebar-activity-link').classList.contains('active'));
    // Today has no runs: the latest day with runs is selected, and said so.
    assert(page.querySelector('.activity-day .activity-notice').textContent.includes('the latest day with runs'));
    const selected = page.querySelector('.activity-cell.selected');
    assert.equal(Number(selected.dataset.day), day.getTime());
    assert(selected.querySelector('.activity-count').textContent.startsWith('4'));
    assert(selected.querySelector('.activity-mark-bad').textContent === '✕1');
    // Lanes: basedir A (newest end first: eval, train), then B.
    const headers = [...page.querySelectorAll('.activity-basedir')].map(h => h.textContent);
    assert(headers[0].includes('asr') && headers[0].includes('2 projects · 3 runs'), headers.join(' | '));
    assert(headers[1].includes('tts') && headers[1].includes('1 project · 1 run'));
    assert.deepEqual([...page.querySelectorAll('.activity-lane-label')].map(l => l.textContent), ['eval', 'train', 'default']);
    const bars = [...page.querySelectorAll('.activity-bar')];
    assert.equal(bars.length, 4);
    const failed = bars.find(bar => bar.dataset.run === 'A/train/r2');
    assert(failed.classList.contains('tone-bad'));
    assert.equal(failed.getAttribute('href'), '/_basedir/A/project/train/run/r2');
    assert.equal(bars.find(bar => bar.dataset.run === 'B/default/r4').getAttribute('href'), '/_basedir/B/project/default/run/r4');
    // Each project is marked by its own project icon, as on every page: in
    // the day's cell (busiest first), the month's legend, and its lane.
    const iconOf = (basedir, project) => {
      const template = document.createElement('template');
      template.innerHTML = dom.window.idIconHTML('project', basedir, project);
      return template.content.firstChild.outerHTML;
    };
    const trainIcon = iconOf('/work/asr/.rotari-state', 'train');
    const evalIcon = iconOf('/work/asr/.rotari-state', 'eval');
    const defaultIcon = iconOf('/work/tts/.rotari-state', 'default');
    const icons = root => [...root.querySelectorAll('svg.id-icon-project')].map(icon => icon.outerHTML);
    assert.deepEqual(icons(selected.querySelector('.activity-dots')), [trainIcon, defaultIcon, evalIcon]);
    const legendItems = () => [...page.querySelectorAll('.activity-legend-item')];
    assert.deepEqual(
      legendItems().map(item => [item.textContent, item.title, item.getAttribute('href'), ...icons(item)]),
      [
        ['train', '/work/asr/.rotari-state / train', '/_basedir/A/project/train', trainIcon],
        ['default', '/work/tts/.rotari-state / default', '/_basedir/B/project/default', defaultIcon],
        ['eval', '/work/asr/.rotari-state / eval', '/_basedir/A/project/eval', evalIcon],
      ],
    );
    assert.equal(page.querySelector('.activity-legend-day').textContent, dom.window.activityDate(day));
    const legendToggle = () => page.querySelector('.activity-legend-toggle');
    if (earlierInMonth) {
      assert.equal(legendToggle().textContent, '+1 other project this month');
      assert.equal(legendToggle().getAttribute('aria-expanded'), 'false');
      legendToggle().click();
      assert.deepEqual(legendItems().map(item => item.textContent), ['train', 'default', 'eval', 'older']);
      assert.equal(legendItems()[3].getAttribute('href'), '/_basedir/B/project/older');
      assert.equal(legendToggle().getAttribute('aria-expanded'), 'true');
      legendToggle().click();
      assert.equal(legendItems().length, 3);
    } else {
      assert.equal(legendToggle(), null);
    }
    const laneIcon = name => icons([...page.querySelectorAll('.activity-lane-label')].find(l => l.textContent === name));
    assert.deepEqual(laneIcon('train'), [trainIcon]);
    assert.deepEqual(laneIcon('default'), [defaultIcon]);
    assert.deepEqual(
      [...page.querySelectorAll('.activity-lane-label')].map(l => l.getAttribute('href')),
      ['/_basedir/A/project/eval', '/_basedir/A/project/train', '/_basedir/B/project/default'],
    );
    // Where you worked: train's last run, both working directories.
    const train = [...page.querySelectorAll('.activity-project-table tbody tr')].find(row => row.textContent.includes('train'));
    assert(train.textContent.includes('lr-3e-4') && train.textContent.includes('/src/asr') && train.textContent.includes('/src/asr-wt/agent'));
    assert.equal(train.querySelector('.activity-project-name').getAttribute('href'), '/_basedir/A/project/train');
    // The missing basedir is reported.
    assert(page.querySelector('.activity-problems').textContent.includes('no longer exists'));
    // Hovering a bar shows its note.
    dom.window.document.querySelector('[data-run="B/default/r4"]').dispatchEvent(new dom.window.MouseEvent('pointerover', { bubbles: true }));
    assert(page.querySelector('.activity-card').textContent.includes('beam 8'));
    // The actor filter narrows runs without changing a project's mark; an
    // agent's run is marked.
    assert(failed.querySelector('.activity-actor-mark'), 'the agent run is not marked');
    const select = page.querySelector('.activity-actor-select');
    assert.deepEqual([...select.options].map(o => o.textContent), ['all runs', 'claude-code', 'unlabelled']);
    select.value = 'claude-code';
    select.dispatchEvent(new dom.window.Event('change'));
    assert.deepEqual([...page.querySelectorAll('.activity-bar')].map(bar => bar.textContent), ['◆lr-3e-4']);
    assert.deepEqual(laneIcon('train'), [trainIcon], 'filtering changed a project\'s mark');
    select.value = '-';
    select.dispatchEvent(new dom.window.Event('change'));
    assert.equal(page.querySelectorAll('.activity-bar').length, 3);
    if (errors.length) throw new Error(errors.join('\\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
}, 300);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("activity page check failed: %v\n%s", err, output)
	}
}

// The Activity page shows the turning rotari mark until its first month is
// drawn; a later month's request marks the toolbar and the page busy until it
// answers, and a failed one ends the wait with its error.
func TestActivityPageShowsLoading(t *testing.T) {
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
const today = new Date(); today.setHours(10, 0, 0, 0);
const activity = {
  now: new Date().toISOString(),
  latest_started_at: today.toISOString(),
  basedirs: [{ id: 'A', path: '/work/.rotari-state', parent: 'work', name: '.rotari-state', current: true }],
  runs: [{ basedir_id: 'A', project_name: 'train', run_id: 'r1', lifecycle: 'finished', exit_code: 0,
    started_at: today.toISOString(), ends_at: new Date(today.getTime() + 3600000).toISOString(),
    finished_at: new Date(today.getTime() + 3600000).toISOString(), note_count: 0 }],
};
const waiting = [];
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/activity/',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = (url) => {
      if (url === '/api/state') return Promise.resolve({ ok: true, json: async () => ({ base_dir: '/work/.rotari-state', projects: [] }) });
      if (String(url).startsWith('/api/activity?')) return new Promise(resolve => waiting.push(resolve));
      throw new Error('unexpected fetch: ' + url);
    };
  },
});
const tick = () => new Promise(resolve => setTimeout(resolve, 50));
const answer = response => waiting.shift()(response);
const ok = { ok: true, json: async () => activity };
(async () => {
  try {
    await tick();
    const document = dom.window.document;
    const page = document.querySelector('#app .activity-page');
    assert(page, 'the Activity page is not drawn');
    assert.equal(waiting.length, 1);
    // First load: the mark, and no empty panels.
    const loading = page.querySelector('.activity-loading');
    assert(loading, 'no loading mark before the first month');
    assert.equal(loading.getAttribute('role'), 'status');
    assert(loading.querySelector('.page-loading-mark .brand-icon'), 'the loading mark has no rotari icon');
    assert(page.classList.contains('activity-pending'));
    assert.equal(page.getAttribute('aria-busy'), 'true');
    answer(ok);
    await tick();
    assert.equal(page.querySelector('.activity-loading'), null, 'the loading mark stayed after the month was drawn');
    assert(!page.classList.contains('activity-pending'));
    assert.equal(page.getAttribute('aria-busy'), 'false');
    assert(page.querySelectorAll('.activity-bar').length > 0, 'the month is not drawn');
    const status = page.querySelector('.activity-status');
    assert(status.hidden, 'the toolbar says loading after the month was drawn');
    // A later month: the toolbar says so and the page is busy; the drawn
    // month stays until the answer.
    page.querySelector('.activity-prev-month').click();
    await tick();
    assert.equal(waiting.length, 1);
    assert(!status.hidden, 'the toolbar does not say loading');
    assert(page.classList.contains('activity-busy'));
    assert.equal(page.getAttribute('aria-busy'), 'true');
    answer({ ok: true, json: async () => ({ ...activity, runs: [] }) });
    await tick();
    assert(status.hidden);
    assert(!page.classList.contains('activity-busy'));
    assert.equal(page.getAttribute('aria-busy'), 'false');
    // A failed request ends the wait and says why.
    page.querySelector('.activity-prev-month').click();
    await tick();
    assert(!status.hidden);
    answer({ ok: false, text: async () => 'activity is unavailable' });
    await tick();
    assert(status.hidden, 'the toolbar still says loading after a failed request');
    assert.equal(page.getAttribute('aria-busy'), 'false');
    assert(page.querySelector('.activity-problems').textContent.includes('activity is unavailable'));
    if (errors.length) throw new Error(errors.join('\\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
})();
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("activity loading check failed: %v\n%s", err, output)
	}
}

// Moving to another month selects a day of it, as opening its address does,
// so the day panel never reports a day outside the loaded runs as empty. A
// day that cannot be loaded says why and leaves the page as it was, and an
// answer that a newer request overtook is not drawn.
func TestActivityPageMovesBetweenMonths(t *testing.T) {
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
const run = (id, year, month, day) => {
  const start = new Date(year, month - 1, day, 10);
  const end = new Date(+start + 3600000).toISOString();
  return { basedir_id: 'A', project_name: 'train', run_id: id, lifecycle: 'finished', exit_code: 0,
    started_at: start.toISOString(), ends_at: end, finished_at: end, note_count: 0 };
};
const runs = [run('june', 2026, 6, 1), run('may', 2026, 5, 12), run('april', 2026, 4, 20)];
const waiting = [];
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', (error) => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously', url: 'http://127.0.0.1/activity/?day=2026-06-01', virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = (url) => {
      if (url === '/api/state') return Promise.resolve({ ok: true, json: async () => ({ base_dir: '/work', projects: [] }) });
      if (!String(url).startsWith('/api/activity?')) throw new Error('unexpected fetch: ' + url);
      const query = new URLSearchParams(String(url).split('?')[1]);
      const from = new Date(query.get('from')), to = new Date(query.get('to'));
      const data = { now: new Date().toISOString(), basedirs: [{ id: 'A', path: '/work', name: 'work', current: true }],
        runs: runs.filter((item) => new Date(item.ends_at) > from && new Date(item.started_at) < to) };
      return new Promise((resolve) => waiting.push({ ok: () => resolve({ ok: true, json: async () => data }), fail: () => resolve({ ok: false, text: async () => 'activity is unavailable' }) }));
    };
  },
});
process.on('unhandledRejection', (error) => { console.error('unhandled', error); process.exit(1); });
const { document } = dom.window;
const tick = () => new Promise((resolve) => setTimeout(resolve, 40));
const click = async (selector) => { document.querySelector(selector).click(); await tick(); };
const heading = () => document.querySelector('.activity-day h2').textContent;
const title = () => document.querySelector('.activity-month-title').textContent;
const day = () => document.querySelector('.activity-day').textContent;
const problems = () => document.querySelector('.activity-problems').textContent;
(async () => {
  await tick(); waiting.shift().ok(); await tick();
  assert.match(heading(), /June 1, 2026/);

  await click('.activity-prev-month'); waiting.shift().ok(); await tick();
  assert.match(title(), /May 2026/);
  assert.match(heading(), /May 12, 2026/);
  assert.doesNotMatch(day(), /No runs on this day/);

  // May's first calendar cell is a day of April, which fails to load.
  await click('.activity-cell');
  assert.equal(waiting.length, 1, 'a day of April did not ask for April');
  waiting.shift().fail(); await tick();
  assert.match(problems(), /activity is unavailable/);
  assert.match(title(), /May 2026/);
  assert.match(heading(), /May 12, 2026/);
  assert.doesNotMatch(day(), /No runs on this day/);

  // Two steps back: the first answer comes last and is not drawn.
  document.querySelector('.activity-next-month').click();
  document.querySelector('.activity-prev-month').click();
  document.querySelector('.activity-prev-month').click();
  await tick();
  const [june, april] = [waiting.shift(), waiting.pop()];
  waiting.length = 0;
  april.ok(); await tick();
  assert.match(title(), /April 2026/);
  assert.match(heading(), /April 20, 2026/);
  june.ok(); await tick();
  assert.match(title(), /April 2026/);
  assert.match(heading(), /April 20, 2026/);
  assert.equal(document.querySelector('.activity-page').getAttribute('aria-busy'), 'false');
  assert.equal(problems(), '');
  if (errors.length) throw new Error(errors.join('\n'));
  process.exit(0);
})().catch((error) => { console.error(error); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("moving between months: %v\n%s", err, output)
	}
}
