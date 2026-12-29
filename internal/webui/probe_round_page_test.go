package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Probe now on the Host report page shows the server's plan, submits it once
// confirmed, however often it is clicked and
// though the page is refreshed meanwhile, and links its run; a refusal is
// shown. A run page's button is the same one. The executor beside it starts as
// the target's and is kept, once chosen, through a redraw. A host without a
// probe_target and a static export have none.
func TestProbeNowButton(t *testing.T) {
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
const [, html, currentPath, otherPath, otherID] = process.argv;
const target = { base_dir: otherPath, executor: 'slurm', host: 'gpu12', require_gpus: '2', require_cuda: '12.1', require_cuda_init: true, require_free: ['/a=b=50G'], require_writable: ['/work'], require_readable: ['/shared'], not_checked: ['Python exception', '<b>x'], command: 'x' };
const host = { attempts: 1, failed: 0, quick_failed: 0, succeeded: 1, running: 0 };
const errors = [], posts = [], confirms = [];
let answer = false, refusal = '', localPlan = false;
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const dom = new JSDOM(fs.readFileSync(html, 'utf8'), {
  runScripts: 'dangerously', url: 'http://127.0.0.1/hosts/', virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.confirm = message => { confirms.push(message); return answer; };
    window.fetch = async (url, init) => {
      if (url === '/api/state') return { ok: true, json: async () => ({ base_dir: currentPath, projects: [] }) };
      if (url === '/api/probe-hosts') return { ok: true, json: async () => ({ enabled: false, can_edit: true, basedirs: [] }) };
      if (String(url).startsWith('/api/hosts')) return { ok: true, json: async () => ({ since: '2026-12-16T09:00:00Z', until: '2026-12-23T09:00:00Z', runs: 1, problems: [],
        hosts: [{ ...host, host: 'gpu12', probe_target: target }, { ...host, host: 'ws01' },
          { ...host, host: 'ws02', probe_target: { base_dir: otherPath, executor: 'ssh', host: 'ws02', host_unconfirmed: true } },
          { ...host, host: 'ws03', probe_target: { base_dir: otherPath, executor: '', host: 'ws03', host_unconfirmed: true } }] }) };
      if (url === '/api/probe-hosts/round') {
        const body = JSON.parse(init.body);
        posts.push(body);
        await new Promise(resolve => setTimeout(resolve, 20));
        if (refusal) return { ok: false, statusText: 'Bad Request', text: async () => refusal };
        const plan = { basedir: otherPath, project: 'probe-hosts', executor: 'slurm', pending_limit: '10m0s', checks: { require_gpus: '2', require_cuda: '12.1', require_cuda_init: true, require_free: ['/a=b=50G'], require_writable: ['/work'], require_readable: ['/shared'] },
          jobs: [{ host: 'gpu12', executor_options: ['--nodelist=gpu12'] }] };
        if (localPlan) Object.assign(plan, { executor: 'local', pending_limit: undefined, checks: {}, jobs: [{ host: body.host, executor_options: null }] });
        return { ok: true, json: async () => (body.dry_run ? plan : { ...plan, run_id: 'r 7' }) };
      }
      throw new Error('unexpected fetch: ' + url);
    };
  },
});
const settle = () => new Promise(resolve => setTimeout(resolve, 150));
(async () => {
  await settle();
  const window = dom.window, document = window.document;
  const row = name => [...document.querySelectorAll('.hosts-hosts tr.hosts-row')].find(item => item.dataset.host === name);
  const button = () => row('gpu12').querySelector('.probe-round-button');
  assert.equal(row('ws01').querySelector('.probe-round-button'), null);
  assert.equal(row('gpu12').querySelector('.probe-round .meta').textContent, 'not checked: Python exception, <b>x');
  // Declined: planned only.
  button().click();
  assert(button().disabled, 'the button can be clicked again while the plan is read');
  await settle();
  assert.deepEqual(posts, [{ basedir: otherID, executor: 'slurm', host: 'gpu12', require_gpus: '2', require_cuda: '12.1', require_cuda_init: true, require_free: ['/a=b=50G'], require_writable: ['/work'], require_readable: ['/shared'], dry_run: true }]);
  for (const text of ['Probe gpu12 now?', '2 usable GPUs; CUDA 12.1 or later; CUDA starts; /a=b with 50G free; /work writable; /shared readable', '--nodelist=gpu12', otherPath, '10m0s', 'Not checked, though jobs failed for it: Python exception, <b>x'])
    assert(confirms[0].includes(text), confirms[0] + ' lacks ' + text);
  // Confirmed, clicked twice: one round, its run linked in its state directory.
  posts.length = 0;
  answer = true;
  button().click();
  button().click();
  await settle();
  assert.deepEqual(posts.map(body => body.dry_run), [true, false]);
  assert.equal(row('gpu12').querySelector('.probe-round a').getAttribute('href'), '/_basedir/' + otherID + '/project/probe-hosts/run/r%207');
  assert.equal(button().disabled, false);
  // A page refreshed while the plan is read does not change what is submitted.
  posts.length = 0;
  button().click();
  window.probeRoundHTML({ id: otherID, path: otherPath }, { ...target, require_free: ['/other=900G'] });
  await settle();
  assert.deepEqual(posts.map(body => [body.dry_run, body.require_free]), [[true, ['/a=b=50G']], [false, ['/a=b=50G']]]);
  // Refused: the reason stands under the button, also after a redraw.
  refusal = 'no host to probe: gpu12 (drain)\n';
  button().click();
  await settle();
  window.hostsDraw();
  assert.equal(row('gpu12').querySelector('.probe-round .error').textContent, 'no host to probe: gpu12 (drain)');
  // Another executor can be chosen, and stays chosen when the page is redrawn.
  refusal = '';
  posts.length = confirms.length = 0;
  const select = name => row(name).querySelector('.probe-round-executor');
  assert.deepEqual(['gpu12', 'ws02', 'ws03'].map(name => select(name).value), ['slurm', 'ssh', '']);
  assert.deepEqual([...select('ws02').options].map(option => option.value), ['slurm', 'pbs', 'lsf', 'sge', 'condor', 'ssh', 'local']);
  select('ws03').value = 'local';
  select('ws03').dispatchEvent(new window.Event('change', { bubbles: true }));
  window.hostsDraw();
  assert.equal(select('ws03').value, 'local');
  localPlan = true;
  row('ws03').querySelector('.probe-round-button').click();
  await settle();
  assert.deepEqual(posts.map(body => [body.executor, body.host, body.host_unconfirmed, body.dry_run]), [['local', 'ws03', undefined, true], ['local', 'ws03', undefined, false]]);
  assert(confirms[0].includes('one local job there') && !confirms[0].includes('Options:'), confirms[0]);
  assert.equal(row('ws03').querySelector('.probe-round .error'), null);
  // A static export has no server to submit a probe.
  const entry = { id: otherID, path: otherPath };
  assert(window.probeRoundHTML(entry, target).includes('probe-round-button'));
  window.rewriteStaticLinks = () => {};
  assert.equal(window.probeRoundHTML(entry, target), '');
  if (errors.length) throw new Error(errors.join('\n'));
  process.exit(0);
})().catch(error => { console.error(error.stack || String(error)); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, htmlPath, current, other, basedirID(other)).CombinedOutput(); err != nil {
		t.Fatalf("probe button check failed: %v\n%s", err, output)
	}
}
