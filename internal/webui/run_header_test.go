package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// A run page opens with the run's name and status, a facts line, the run's
// own notes, the retry command, and four summary cards.
func TestWebRunPageHeader(t *testing.T) {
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
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  runScripts: 'dangerously',
  url: 'http://127.0.0.1/',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async () => ({ ok: true, json: async () => ({ base_dir: '/state', projects: [] }) });
  },
});
setTimeout(() => {
  try {
    const window = dom.window, document = window.document;
    const run = {
      run_id: 'run-1', run_name: 'try1', status: 'failed', lifecycle: 'failed', exit_code: 1,
      started_at: '2026-10-11 05:52:22 JST', finished_at: '2026-10-11 05:52:23 JST', cwd: '/work',
      context: { hostname: 'node7', started_by: { interface: 'cli', actor: 'claude-code' }, load_samples: [{ at: '2026-10-11T05:52:22Z', one: 1.5, five: 2, fifteen: 2.25 }] },
      notes: [
        { at: '2026-10-11T05:52:00Z', text: 'Raise the **beam** to 8 <script>' },
        { at: '2026-10-11T05:53:00Z', job_id: 'j2', text: 'job note' },
      ],
      lineage_summary: {
        run: { run_id: 'run-1', elapsed: '1.2s' },
        counts: { jobs: 3, succeeded: 2, failed: 1 },
        failures: [{ cause: 'exit 2', count: 1 }],
      },
      jobs: [
        { id: 'j1', command: ['true'], result: { exit_code: 0 } },
        { id: 'j2', command: ['true'], result: { exit_code: 0 } },
        { id: 'j3', command: ['false'], result: { exit_code: 2 } },
      ],
    };
    window.renderRun({ project_name: 'default', queue: { commands: [] }, runs: [run] }, 'run-1');
    const title = document.getElementById('page-title');
    assert.equal(title.firstChild.textContent.trim(), 'try1');
    assert(title.querySelector('.status-pill.tone-bad'), 'the title has no status pill');
    const summary = document.getElementById('summary').textContent;
    for (const want of ['Run ID: run-1', 'Status: failed', 'Lifecycle: failed', 'Host: node7', 'Started by: cli · claude-code', 'Working directory: /work', 'Started: 2026-10-11 05:52:22 JST']) {
      assert(summary.includes(want), 'facts lack ' + want + ': ' + summary);
    }
    const notes = [...document.querySelectorAll('#app .run-note')];
    assert.equal(notes.length, 1, 'only the run\'s own note belongs at the top');
    assert(notes[0].querySelector('strong')?.textContent === 'beam', 'the note is not rendered as Markdown');
    assert(!notes[0].querySelector('script'), 'note text is not escaped');
    const cards = Object.fromEntries([...document.querySelectorAll('#app .run-card')].map(card => [
      card.querySelector('.run-card-label').textContent, card.querySelector('.run-card-value').textContent]));
    assert.deepEqual(Object.keys(cards), ['Jobs', 'Failure causes', 'Wall time', 'Load at end']);
    assert.equal(cards['Jobs'], '3 2 succeeded · 1 failed · 0 in progress · 0 pending');
    assert.equal(cards['Failure causes'], '1 exit 2 1');
    assert.equal(cards['Wall time'], '1.2s');
    assert.equal(cards['Load at end'], '1.50 / 2.00 / 2.25');
    const guide = document.querySelector('#app .execution-guide');
    assert(guide && guide.dataset.copyText.includes("rotari retry -r 'run-1'"), 'the retry command is missing');
    assert(guide.querySelector('.command-guide-copy'), 'the retry command has no copy button');
    assert(!document.querySelector('#app .toolbar a'), 'the breadcrumbs replace the Back link');
    // A running run counts its jobs in progress and those waiting to start.
    window.renderRun({ project_name: 'default', queue: { commands: [] }, runs: [{
      run_id: 'run-2', status: 'running', lifecycle: 'running', running: true,
      jobs: [
        { id: 'k1', command: ['true'], result: { exit_code: 0 } },
        { id: 'k2', command: ['true'] },
        { id: 'k3', command: ['true'], scheduler_state: 'pending' },
        { id: 'k4', command: ['true'], result: { exit_code: 1, error: 'blocked by failed dependency' } },
      ],
    }] }, 'run-2');
    const jobsCard = [...document.querySelectorAll('#app .run-card')].find(card => card.querySelector('.run-card-label').textContent === 'Jobs');
    assert.equal(jobsCard.querySelector('.run-card-value').textContent, '4 1 succeeded · 0 failed · 1 in progress · 1 pending · 1 blocked');
    assert(![...document.querySelectorAll('#app .run-card-label')].some(label => label.textContent === 'Waiting'), 'a run without waits has a Waiting card');
    // An active run's waits: a card counts them by kind with each
    // executor's slots, and each waiting job's status says why.
    window.renderRun({ project_name: 'default', queue: { commands: [] }, runs: [{
      run_id: 'run-4', status: 'running', lifecycle: 'running', running: true,
      waits: { by_kind: { scheduler_capacity: 2, scheduler_account_limit: 1 }, executors: { slurm: { occupied: 50, limit: 50 }, local: { occupied: 0, limit: 0 } } },
      jobs: [
        { id: 'w1', command: ['true'], scheduler_state: 'pending', execution_status: 'waiting (recorded)',
          wait_reason: 'Slurm queue: <Resources> (recorded)', wait: { kind: 'scheduler_capacity', scheduler_reason: '<Resources>', observed_at: '2026-12-16T01:02:03Z' } },
        { id: 'w2', command: ['true'], execution_status: 'running (recorded)' },
      ],
    }] }, 'run-4');
    const waitCard = [...document.querySelectorAll('#app .run-card')].find(card => card.querySelector('.run-card-label').textContent === 'Waiting');
    assert(waitCard, 'the active run has no Waiting card');
    assert.equal(waitCard.querySelector('.run-card-value').textContent, '3 2 busy cluster · 1 account limit');
    assert.equal(waitCard.querySelector('.run-card-detail').textContent, 'local 0 slots · slurm 50/50 slots');
    const waits = [...document.querySelectorAll('#app .job-wait')];
    assert.equal(waits.length, 1, 'only the waiting job explains a wait');
    assert.equal(waits[0].textContent, 'Slurm queue: <Resources> (recorded)');
    assert(waits[0].title.includes('Kind: busy cluster') && waits[0].title.includes('Observed '), 'the wait lacks its kind or time: ' + waits[0].title);
    assert(!waits[0].querySelector('*'), 'scheduler text is not escaped');
    // A smoke run is labelled, and its verdicts say why a job failed and
    // whether the real run started.
    const smokeRun = (smoke) => ({ run_id: 'run-3', status: 'failed', lifecycle: 'failed', smoke,
      jobs: [{ id: 'j1', command: ['true'], result: { exit_code: 0 } }] });
    window.renderRun({ project_name: 'default.smoke', queue: { commands: [] }, runs: [smokeRun({
      source_project: 'default', then_run: true, finished: true, passed: false,
      jobs: [
        { id: 'j1', name: 'train', passed: true, status: 'success' },
        { id: 'j2', name: 'eval', passed: false, status: 'success', missing_written: ['results/*.json'], suggestion: 'check <the> path' },
      ],
    })] }, 'run-3');
    assert.equal(document.querySelector('#page-title .smoke-badge')?.textContent, 'smoke');
    const verdict = document.querySelector('#app .smoke-verdict');
    assert(verdict, 'the smoke run has no verdicts');
    const text = verdict.textContent;
    for (const want of ['Smoke run of project default', 'Verdict: failed', 'PASS train j1', 'FAIL eval j2', 'wrote nothing matching: results/*.json', 'fix: check <the> path', 'Real run: not started, as not every job passed']) {
      assert(text.includes(want), 'verdicts lack ' + want + ': ' + text);
    }
    assert(verdict.querySelector('.status-pill.tone-bad'), 'the failed verdict has no failed pill');
    window.renderRun({ project_name: 'default.smoke', queue: { commands: [] }, runs: [smokeRun({
      source_project: 'default', then_run: true, finished: true, passed: true, then_run_id: 'run-9',
      jobs: [{ id: 'j1', name: 'train', passed: true, status: 'success' }],
    })] }, 'run-3');
    const real = document.querySelector('#app .smoke-verdict a');
    assert.equal(real?.getAttribute('href'), '/project/default/run/run-9', 'the real run is not linked');
    // A smoke run whose coordinator stopped before judging is not running.
    for (const [running, want] of [[true, ['not judged yet; the trial is running', 'Real run: starts once every job passed']],
      [false, ['not judged: the run ended before its jobs were judged', 'Real run: not started, as the jobs were not judged']]]) {
      window.renderRun({ project_name: 'default.smoke', queue: { commands: [] }, runs: [{ ...smokeRun({
        source_project: 'default', then_run: true, finished: false, passed: false,
      }), running }] }, 'run-3');
      const unjudged = document.querySelector('#app .smoke-verdict').textContent;
      for (const line of want) {
        assert(unjudged.includes(line), 'running=' + running + ' verdict lacks ' + line + ': ' + unjudged);
      }
    }
    window.renderRun({ project_name: 'default', queue: { commands: [] }, runs: [smokeRun(undefined)] }, 'run-3');
    assert(!document.querySelector('.smoke-badge') && !document.querySelector('.smoke-verdict'), 'a plain run is labelled smoke');
    if (errors.length) throw new Error(errors.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
}, 100);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("run page header check failed: %v\n%s", err, output)
	}
}
