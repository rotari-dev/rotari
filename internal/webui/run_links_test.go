package webui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/logaddress"
)

// TestRunLinksInPage checks the run page's Links, a log opened at a line, and that the
// page finds the same addresses in a static export's logs as the server does in others.
func TestRunLinksInPage(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	live, static := filepath.Join(dir, "live.html"), filepath.Join(dir, "static.html")
	if err := os.WriteFile(live, []byte(composeWebPage(livePage{nonce: "n"}, nil, false, "")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(static, []byte("<script>window.__ROTARI_STATIC_STATE__ = {}</script>"+composeWebHTML(nil, false, "")), 0o600); err != nil {
		t.Fatal(err)
	}
	type parity struct {
		Line string   `json:"line"`
		Want []string `json:"want"`
		// Contexts are what the line says around each.
		Contexts []string `json:"contexts"`
	}
	var lines []parity
	for _, line := range []string{
		"see https://wandb.ai/a/b/runs/c.", "(http://a.example/x_(y)) and 'http://b.example/'",
		"\x1b[32mhttps://a.example/?b=c&d\x1b[0m", "HTTPS://A.Example/", "http:// http://a.example:99999/ http://%",
		"[http://a.example/x], \"https://b.example/y\"!", "http://a.example/[1] <https://b.example/>",
		" 10%\r at https://a.example/\tnow \r 30%", "\x1b]8;;https://a.example/\x1b\\docs\x1b]8;;\x1b\\",
		strings.Repeat("𝛼", 150) + " https://a.example/ " + strings.Repeat("あ", 90), "(https://a.example/).",
		"https://a.example/あ、 https://b.example/%zz", "https://user@a.example/ https://a.example/#x",
	} {
		item := parity{Line: line, Want: []string{}, Contexts: []string{}}
		for _, address := range logaddress.Find(line) {
			item.Want = append(item.Want, address.Text)
			item.Contexts = append(item.Contexts, logaddress.Context(line, address.Text))
		}
		lines = append(lines, item)
	}
	cases, err := json.Marshal(lines)
	if err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const numbered = (from, to) => Array.from({ length: to - from + 1 }, (_, index) => 'n' + (from + index)).join('\n');
const load = (file, logs) => {
  const p = { asked: [], answers: [], parts: {}, now: 1e12 };
  const dom = new JSDOM(fs.readFileSync(file, 'utf8'), { runScripts: 'dangerously', url: 'http://127.0.0.1/project/p/run/r', virtualConsole: new VirtualConsole(), beforeParse(window) {
    window.fetch = async (url) => {
      const address = new URL(url, 'http://127.0.0.1');
      if (address.pathname === '/api/run-links') {
        p.asked.push(address.search);
        const answer = p.answers.shift();
        if (typeof answer === 'string') return { ok: false, status: 400, text: async () => answer };
        return { ok: true, status: 200, json: async () => answer };
      }
      if (address.pathname === '/api/log') {
        p.asked.push(address.search);
        const part = p.parts[address.searchParams.get('line') ? 'line' : address.searchParams.get('before')] || { text: '' };
        return { ok: true, status: 200, text: async () => part.text, headers: { get: (name) => part.headers?.[name] ?? null } };
      }
      return new Promise(() => {});
    };
    window.setInterval = (callback) => { if (callback.name === 'refreshRunLinks') p.tick = callback; return 1; };
    window.Date.now = () => p.now;
    Object.defineProperty(window.document, 'hidden', { value: false });
    window.HTMLDialogElement.prototype.showModal = function () { this.open = true; };
    window.HTMLDialogElement.prototype.close = function () { this.open = false; };
    window.Element.prototype.scrollIntoView = function () { p.scrolled = this.textContent; };
    if (logs) window.__ROTARI_STATIC_LOGS__ = logs;
  } });
  p.window = dom.window;
  p.app = dom.window.document.getElementById('app');
  p.show = (run) => {
    p.window.__queue = { project_name: 'p', runs: [run] };
    p.window.eval('state = { ...state, projects: [__queue] }');
    p.app.replaceChildren(p.window.runLinksSection(p.window.__queue, run, run.run_id));
    return p.app.querySelector('section.run-links');
  };
  p.rows = () => [...p.app.querySelectorAll('.run-links-list tbody tr')].map((row) => [...row.cells].map((cell) => cell.textContent.trim()));
  p.note = () => p.app.querySelector('.run-links .graphic-note').textContent;
  return p;
};
const run = { run_id: 'r', jobs: [{ id: 'a', name: 'train', execution_status: 'success' }, { id: 'b', execution_status: 'running', log_mode: 'separate' }, { id: 'c-2', name: 'sweep', execution_status: 'failed', array_task_id: 2 }] };
const site = { job_id: 'a', attempt_id: 'att', stream: 'stdout', line: 1234, jobs: 3, context: 'see … <i>', address: 'https://docs.example/<b>', kind: 'web' };
const port = { job_id: 'b', stream: 'stderr', line: 2, jobs: 1, address: 'http://127.0.0.1:8888/', host: '', kind: 'port', at: 'web' };
const ended = { job_id: 'c-2', stream: 'stdout', line: 1, jobs: 2, address: 'http://localhost:1/', kind: 'closed', reason: 'The job has ended.' };
(async () => {
  const [live, still, cases] = process.argv.slice(1);
  // Nothing shows until there is a link, and a search cut short goes on by itself.
  let p = load(live);
  p.answers = [{ links: [], complete: false }, { links: [port, site, ended], more: 4, unread: 1, problem: 'denied', complete: true }];
  let section = p.show(run);
  assert.equal(section.hidden, true);
  await wait(20);
  assert.deepEqual(p.asked, ['?project_name=p&run_id=r', '?project_name=p&run_id=r']);
  assert.equal(section.hidden, false);
  assert.deepEqual(p.rows(), [
    ['runningb', '2 stderr', 'http://127.0.0.1:8888/', '', 'Port 8888 on web'],
    ['successtrainand 2 more jobs', (1234).toLocaleString(p.window.eval('uiLocale')), 'https://docs.example/<b>', 'see … <i>', 'docs.example'],
    ['failedsweep[2]and 1 more job', '1', 'http://localhost:1/', '', 'The job has ended.'],
  ]);
  assert.equal(p.note(), '3 links · 4 more not shown · 1 log could not be read: denied');
  const link = p.app.querySelector('a.log-address');
  assert.deepEqual([link.target, link.rel], ['_blank', 'noopener noreferrer']);
  const opened = [];
  p.window.openLogAddress = async (wanted) => { opened.push(wanted); return true; };
  p.app.querySelector('.log-address-port').click();
  assert.deepEqual(JSON.parse(JSON.stringify(opened)), [{ project_name: 'p', run_id: 'r', job_id: 'b', attempt_id: '', address: port.address, host: '' }]);
  const host = { ...port, kind: 'host', at: 'gpu-03' };
  const opens = (link) => p.window.runLinkOpens(link, { url: new p.window.URL(link.address) });
  assert.equal(opens({ ...host, connect: true }), 'Port 8888 on gpu-03');
  assert.equal(opens(host), 'Port 8888 on gpu-03, with a command to copy');
  // A finished run drawn again asks nothing and keeps its links.
  p.asked = [];
  p.show(run);
  await wait(10);
  assert.deepEqual(p.asked, []);
  assert.equal(p.rows().length, 3);

  // A running one is asked again every ten seconds, and once more when it has ended.
  p = load(live);
  p.answers = [{ links: [], complete: true }, { links: [site], complete: true }, { links: [port, site], complete: true }];
  const going = { ...run, running: true };
  p.show(going);
  await wait(10);
  p.now += 9000;
  p.tick();
  p.show(going);
  await wait(10);
  assert.equal(p.asked.length, 1);
  p.now += 1000;
  p.tick();
  await wait(10);
  assert.deepEqual([p.asked.length, p.rows().length], [2, 1]);
  p.show(run);
  await wait(10);
  assert.deepEqual([p.asked.length, p.rows().length], [3, 2]);
  p.now += 60000;
  p.tick();
  await wait(10);
  assert.equal(p.asked.length, 3);
  p.asked = [];

  // The line opens the log there. Scrolling up loads what is before it, the line stays
  // marked, and the button goes to the end.
  const output = () => p.window.document.getElementById('modal-log');
  const marked = () => [...output().querySelectorAll('.log-line-shown')].map((item) => item.textContent);
  p.parts = { line: { text: numbered(301, 500), headers: { 'X-Rotari-Log-Line': '50', 'X-Rotari-Log-Before': '500' } }, 700: { text: numbered(101, 300) }, 0: { text: numbered(801, 1000) } };
  p.app.querySelectorAll('tbody tr')[1].cells[1].querySelector('button').click();
  await wait(20);
  assert.equal(p.asked[0], '?project_name=p&run_id=r&job_id=a&stream=stdout&tail=200&line=1234&attempt_id=att');
  assert.deepEqual(marked(), ['n351']);
  assert.equal(p.scrolled, 'n351');
  const latest = () => output().querySelector('.log-latest');
  assert.equal(latest().textContent, '500 more lines follow. Show the latest output');
  output().scrollTop = 0;
  await output().onscroll();
  assert.deepEqual(marked(), ['n351']);
  assert.ok(output().textContent.startsWith(numbered(101, 500)), 'lines were lost or joined');
  latest().click();
  await wait(20);
  assert.equal(output().textContent, numbered(801, 1000));
  assert.equal(latest(), null);
  // So does one opened at its end.
  p.parts[200] = { text: numbered(601, 800) };
  output().scrollTop = 0;
  await output().onscroll();
  assert.equal(output().textContent, numbered(601, 1000));

  // A failure is said.
  p = load(live);
  p.answers = ['refused\n'];
  section = p.show(run);
  await wait(20);
  assert.equal(section.hidden, false);
  assert.equal(p.note(), 'Links could not be found: refused');

  // A static export searches the logs it holds, and asks nothing.
  p = load(still, {
    'p/r/a/stdout/': 'x\nhttps://docs.example/ http://127.0.0.1:8888/\nhttps://docs.example/',
    'p/r/b/stdout/': 'https://docs.example/', 'p/r/b/stderr/': '\nhttps://b.example/',
  });
  p.show(run);
  assert.deepEqual(p.rows(), [['successtrainand 1 more job', '2', 'https://docs.example/', '… http://127.0.0.1:8888/', 'docs.example'], ['runningb', '2 stderr', 'https://b.example/', '', 'b.example']]);
  p.parts[0] = { text: numbered(1, 300) };
  await p.window.showLog('p', 'r', 'a', '', 'stdout', 'merge');
  output().scrollTop = 0;
  await output().onscroll();
  assert.equal(output().textContent, numbered(1, 300), 'the whole log was added again');
  assert.deepEqual(p.asked.filter((item) => !item.includes('job_id')), []);

  // Of the addresses the page opens itself, it finds those that the server does.
  for (const { line, want, contexts } of JSON.parse(cases)) {
    assert.deepEqual([...p.window.logAddresses(line)].map((item) => item.text), want, JSON.stringify(line));
    assert.deepEqual(want.map((address) => p.window.logAddressContext(line, address)), contexts, JSON.stringify(line));
  }
  process.exit(0);
})().catch((error) => { console.error(error.stack); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, live, static, string(cases)).CombinedOutput(); err != nil {
		t.Fatalf("page check failed: %v\n%s", err, output)
	}
}
