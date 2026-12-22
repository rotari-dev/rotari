package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// The run page shows what rotari probe found in each job's shown attempt: a
// Probe column with its verdict, a GPUs cell marked when the probe saw fewer
// GPUs than were allocated, and a Probe button opening every report. A run
// without probe reports has neither the column nor the button.
func TestRunPageShowsProbeReports(t *testing.T) {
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
const report = (usable, met, have) => ({
  schema_version: 1, probed_at: '2026-12-22T05:00:00Z', host: 'gpu12',
  cpus: { usable: 8, quota: null, quota_status: 'none', sources: [] },
  memory: { host_total_bytes: 1073741824, cgroup_limit_bytes: null, cgroup_limit_status: 'none', effective_bytes: 1073741824, sources: [] },
  gpus: { usable, cuda_visible_devices: '0', driver_cuda_version: '12.5', device_files: [], devices: [], sources: [] },
  disks: [{ path: '/scratch', roles: ['require_free'], status: 'ok', fs_type: 'nfs', free_bytes: 1024, total_bytes: 2048, free_inodes: 3, read_only: false, write: { status: 'ok' } }],
  requirements: [
    { kind: 'free', path: '/scratch', want: '1 KiB', have: '1 KiB free', met: true },
    { kind: 'gpus', want: '1', have, met },
  ],
  met,
});
const job = (id, attempt) => ({
  id, name: id, command: ['true'], executor: 'slurm', working_directory: '/work',
  attempt_id: attempt.id, submitted_at: '2026-12-22 14:00:00 JST', finished_at: '2026-12-22 14:00:05 JST',
  elapsed: '5s', result: { exit_code: attempt.failed ? 1 : 0 }, attempts: [attempt],
});
const probedRun = {
  run_id: 'probed', status: 'failed', lifecycle: 'finished', started_at: '2026-12-22 14:00:00 JST',
  jobs: [
    job('bad', { id: 'att-bad', gpus: 1, gpus_source: 'slurm', failed: true, probe_verdict: 'FAIL gpus >= 1: 0 usable', probes: [{ name: 'a.json', report: report(0, false, '0 usable') }] }),
    job('good', { id: 'att-good', gpus: 1, gpus_source: 'slurm', probe_verdict: 'ok', probes: [{ name: 'b.json', report: report(1, true, '1 usable') }] }),
    job('plain', { id: 'att-plain', gpus: 1, gpus_source: 'slurm' }),
  ],
};
const plainRun = { ...probedRun, run_id: 'plain', jobs: [probedRun.jobs[2]] };
const state = { base_dir: '/state', projects: [{ project_name: 'p', queue: { commands: [] }, runs: [probedRun, plainRun] }] };
function page(runID) {
  const errors = [];
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
  const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
    runScripts: 'dangerously', url: 'http://127.0.0.1/project/p/run/' + runID, virtualConsole,
    beforeParse(window) {
      window.setInterval = () => 1;
      window.fetch = async (url) => {
        if (url === '/api/state') return { ok: true, json: async () => state };
        if (url === '/api/launchers') return { ok: true, json: async () => ({ available: false }) };
        return { ok: false, json: async () => null, text: async () => '' };
      };
    },
  });
  return { dom, errors };
}
const probed = page('probed'), plain = page('plain');
setTimeout(() => {
  try {
    const document = probed.dom.window.document;
    const headers = [...document.querySelectorAll('th')].map(th => th.textContent);
    assert(headers.some(text => text.startsWith('Probe')), 'no Probe column in a probed run: ' + headers);
    const row = id => document.querySelector('tr[data-job-id="' + id + '"]');
    const text = id => row(id).textContent;
    assert.match(text('bad'), /✗ gpus >= 1: 0 usable/);
    assert.match(text('bad'), /1 \(slurm\) ⚠ seen 0/);
    assert.match(text('good'), /\bok\b/);
    assert.doesNotMatch(text('good'), /seen/);
    const button = id => row(id).querySelector('button.view-probes');
    assert.equal(button('plain').disabled, true, 'the Probe button of a job without a report is enabled');
    assert.equal(button('bad').disabled, false);
    button('bad').click();
    const modal = document.getElementById('output-modal');
    assert.equal(modal.querySelector('strong').textContent, 'What the job saw');
    const shown = modal.textContent;
    assert(shown.indexOf('FAIL gpus >= 1: 0 usable') < shown.indexOf('ok   free /scratch >= 1 KiB'), 'unmet requirements are not first:\n' + shown);
    assert.match(shown, /driver supports CUDA 12\.5/);
    assert.match(shown, /\/scratch  nfs, 1\.0 KiB free, writable/);

    const plainHeaders = [...plain.dom.window.document.querySelectorAll('th')].map(th => th.textContent);
    assert(!plainHeaders.some(text => text.startsWith('Probe')), 'a run without probes has a Probe column: ' + plainHeaders);
    assert(!plain.dom.window.document.querySelector('button.view-probes'), 'a run without probes has Probe buttons');
    const errors = [...probed.errors, ...plain.errors];
    if (errors.length) throw new Error(errors.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
}, 150);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("probe column check failed: %v\n%s", err, output)
	}
}
