package webui

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/internal/jobstatus"
)

func TestAddressesBelongToAHost(t *testing.T) {
	t.Parallel()
	own := thisHost()
	node := addressJob{place: jobstatus.Place{Hosts: []string{"gpu-03.cluster", "gpu-04.cluster"}, SlurmNode: "gpu-03"}}
	here := addressJob{place: jobstatus.Place{Hosts: []string{own}}}
	ssh := addressJob{place: jobstatus.Place{Hosts: []string{"localhost"}, SSH: true, SSHOptions: []string{"-p", "2222"}}}
	for _, test := range []struct {
		name          string
		job           addressJob
		address, host string
		want          addressPlace
		node          bool
	}{
		{"loopback", node, "http://127.0.0.1:8888/lab?token=a#b", "", addressPlace{kind: addressHost, port: 8888, path: "/lab?token=a#b", host: "gpu-03", http: true}, true},
		{"every address", node, "http://0.0.0.0:8000", "", addressPlace{kind: addressHost, port: 8000, path: "/", host: "gpu-03", http: true}, true},
		{"IPv6 loopback", node, "http://[::1]:8000/", "", addressPlace{kind: addressHost, port: 8000, path: "/", host: "gpu-03", http: true}, true},
		{"the job's host", node, "http://gpu-03.cluster:8888/", "", addressPlace{kind: addressHost, port: 8888, path: "/", host: "gpu-03", http: true}, true},
		{"another host of the job", node, "http://gpu-04:8888/", "", addressPlace{kind: addressHost, port: 8888, path: "/", host: "gpu-04", http: true}, true},
		{"https", node, "https://localhost/", "", addressPlace{kind: addressHost, port: 443, path: "/", host: "gpu-03"}, true},
		{"elsewhere", node, "http://gpu-05:8888/", "", addressPlace{kind: addressWeb, port: 8888, http: true}, false},
		{"a longer domain", node, "http://gpu-03.elsewhere:8888/", "", addressPlace{kind: addressWeb, port: 8888, http: true}, false},
		{"a host named beside", node, "http://127.0.0.1:4040", "login01", addressPlace{kind: addressHost, port: 4040, path: "/", host: "login01", http: true}, false},
		{"this host named beside", node, "http://127.0.0.1:4040", own, addressPlace{kind: addressHost, port: 4040, path: "/", host: own, here: true, http: true}, false},
		{"on this host", here, "http://127.0.0.1:4040", "", addressPlace{kind: addressHost, port: 4040, path: "/", host: own, here: true, http: true}, true},
		// Its options may lead anywhere, also from localhost.
		{"over ssh", ssh, "http://127.0.0.1:4040", "", addressPlace{kind: addressHost, port: 4040, path: "/", host: "localhost", http: true}, true},
		{"no host recorded", addressJob{}, "http://127.0.0.1:4040", "", addressPlace{kind: addressHost, port: 4040, path: "/", http: true}, false},
	} {
		got, err := test.job.locate(printedAddress{Address: test.address, Host: test.host})
		hasNode := got.node != nil
		if hasNode && got.node.Host != test.want.host {
			t.Errorf("%s: ssh goes to %q, want %q", test.name, got.node.Host, test.want.host)
		}
		got.node = nil
		if err != nil || got != test.want || hasNode != test.node {
			t.Errorf("%s = %+v (node %v), %v; want %+v", test.name, got, hasNode, err, test.want)
		}
	}
	for _, address := range []string{"ftp://127.0.0.1/", "http://", "http://127.0.0.1:99999/", "javascript:alert(1)", "%"} {
		if got, err := node.locate(printedAddress{Address: address}); err == nil {
			t.Errorf("%q = %+v, want an error", address, got)
		}
	}
}

func TestForwardCommandRunsOnTheUsersComputer(t *testing.T) {
	t.Parallel()
	own := thisHost()
	for _, test := range []struct {
		place addressPlace
		want  string
	}{
		{addressPlace{port: 8888, host: "gpu-03"}, "ssh -J " + own + " -L 8888:127.0.0.1:8888 gpu-03"},
		{addressPlace{port: 8888, host: own, here: true}, "ssh -L 8888:127.0.0.1:8888 " + own},
		{addressPlace{port: 80, host: "a;b"}, "ssh -J " + own + " -L 80:127.0.0.1:80 'a;b'"},
		{addressPlace{port: 80, host: "-oProxyCommand=x"}, ""},
	} {
		if got := test.place.forwardCommand(); got != test.want {
			t.Errorf("%+v = %q, want %q", test.place, got, test.want)
		}
	}
}

func TestJobPortNames(t *testing.T) {
	t.Parallel()
	id := jobPortID("/b", "p", "/b/projects/p/runs/r/j/attempts/a", "gpu-03")
	if id == jobPortID("/b", "p", "/b/projects/p/runs/r/j/attempts/b", "gpu-03") || id == jobPortID("/b", "p", "/b/projects/p/runs/r/j/attempts/a", "gpu-04") {
		t.Error("two jobs' ports share a name")
	}
	target := portTarget{port: 8888, job: id}
	for _, test := range []struct {
		host string
		want portTarget
		ok   bool
	}{
		{target.label() + portHostSuffix + ":8787", target, true},
		{"p8888.localhost", portTarget{port: 8888}, true},
		{"p8888-.localhost", portTarget{}, false},
		{"p8888-" + id + "0.localhost", portTarget{}, false},
		{"p8888-ZZ.localhost", portTarget{}, false},
	} {
		if got, ok := relayedPort(test.host); ok != test.ok || ok && got != test.want {
			t.Errorf("%s = %+v, %v; want %+v, %v", test.host, got, ok, test.want, test.ok)
		}
	}
}

// Addresses in the log dialog are links with or without an editor: a web page in the
// browser, a port as the server says it opens, and in a static export only the former.
func TestLogAddressesInPage(t *testing.T) {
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
	script := `
const fs = require('fs');
const assert = require('node:assert/strict');
const { JSDOM, VirtualConsole } = require('jsdom');
const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
const load = (file) => {
  const state = { text: '', asked: [], answers: {}, status: 200, observers: [] };
  const dom = new JSDOM(fs.readFileSync(file, 'utf8'), { runScripts: 'dangerously', url: 'http://127.0.0.1/project/p/run/r', virtualConsole: new VirtualConsole(), beforeParse(window) {
    window.fetch = async (url, options) => {
      if (url.startsWith('/api/log?')) return { ok: true, status: 200, text: async () => url.endsWith('before=0') ? state.text : '' };
      if (url === '/api/log-addresses') {
        const body = JSON.parse(options.body);
        state.asked.push(body);
        if (state.status !== 200) return { ok: false, status: state.status, text: async () => 'refused\n' };
        return { ok: true, status: 200, json: async () => ({ addresses: body.addresses.map((item) => ({ ...item, ...(state.answers[item.address] || { kind: 'web' }) })) }) };
      }
      return new Promise(() => {});
    };
    window.setInterval = () => 1;
    window.HTMLDialogElement.prototype.showModal = function () { this.open = true; };
    window.HTMLDialogElement.prototype.close = function () { this.open = false; this.dispatchEvent(new window.Event('close')); };
    window.IntersectionObserver = class {
      constructor(callback) { this.callback = callback; this.targets = new Set(); state.observers.push(this); }
      observe(target) { this.targets.add(target); }
      unobserve(target) { this.targets.delete(target); }
      disconnect() { this.targets.clear(); }
    };
  } });
  state.window = dom.window;
  state.output = () => dom.window.document.getElementById('modal-log');
  state.links = () => [...state.output().querySelectorAll('.log-address')];
  state.showAll = async () => {
    const observer = state.observers.at(-1);
    observer?.callback([...observer.targets].map((target) => ({ target, isIntersecting: true })), observer);
    await wait(10);
  };
  return state;
};
const web = 'View run at https://wandb.ai/me/p/runs/abc123?a=1&b=<b>2</b> now.';
const lines = [
  web,
  'See (https://example.com/a_(b)), then [http://example.com/x]. "https://q.example/y"!',
  'http://127.0.0.1:8888/lab?token=s3cret',
  "rotari: Spark's page: http://127.0.0.1:4040 on login01",
  "Spark's page: http://127.0.0.1:4041 on login02",
  'http://elsewhere:9000/ and http://localhost:7000.',
  '<img src=x onerror=alert(1)> no link: http:// https://',
];
(async () => {
  let p = load(process.argv[1]);
  p.text = lines.join('\n');
  await p.window.showLog('p', 'r', 'j', 'att', 'stdout', 'merge');
  // Those of the web are links at once, the others once the server has answered.
  const texts = () => p.links().map((link) => link.textContent);
  const plain = ['https://wandb.ai/me/p/runs/abc123?a=1&b=', 'https://example.com/a_(b)', 'http://example.com/x', 'https://q.example/y'];
  assert.deepEqual(texts(), plain);
  assert.deepEqual(p.links().map((link) => [link.tagName, link.target, link.rel]), plain.map(() => ['A', '_blank', 'noopener noreferrer']));
  assert.equal(p.links()[0].href, plain[0]);
  assert.equal(p.output().textContent, p.text, 'links changed the text');
  assert.equal(p.output().querySelector('img, b'), null, 'a log became markup');
  assert.deepEqual(p.asked, []);
  p.answers = {
    'http://127.0.0.1:8888/lab?token=s3cret': { kind: 'host', at: 'gpu-03', connect: true, command: 'ssh -J web -L 8888:127.0.0.1:8888 gpu-03' },
    'http://127.0.0.1:4040': { kind: 'host', at: 'login01', command: 'ssh -J web -L 4040:127.0.0.1:4040 login01', reason: 'only recorded hosts' },
    'http://127.0.0.1:4041': { kind: 'closed', reason: 'The job has ended.' },
    'http://localhost:7000': { kind: 'port', at: 'web' },
  };
  await p.showAll();
  assert.deepEqual(p.asked, [{ project_name: 'p', run_id: 'r', job_id: 'j', attempt_id: 'att', addresses: [
    { address: 'http://127.0.0.1:8888/lab?token=s3cret', host: '' }, { address: 'http://127.0.0.1:4040', host: 'login01' },
    { address: 'http://127.0.0.1:4041', host: '' }, { address: 'http://elsewhere:9000/', host: '' }, { address: 'http://localhost:7000', host: '' },
  ] }]);
  assert.deepEqual(texts().slice(4), ['http://127.0.0.1:8888/lab?token=s3cret', 'http://127.0.0.1:4040', 'http://127.0.0.1:4041', 'http://elsewhere:9000/', 'http://localhost:7000']);
  assert.equal(p.output().textContent, p.text);
  assert.equal(p.links()[6].title, 'The job has ended.');
  // A port of this host opens at once; another host's shows how, and Open connects.
  const opened = [];
  let result = false;
  p.window.openLogAddress = async (wanted, event, say) => { opened.push(wanted); if (!result && say) say('Could not open it: Access denied'); return result; };
  p.links()[8].click();
  assert.deepEqual(JSON.parse(JSON.stringify(opened)), [{ project_name: 'p', run_id: 'r', job_id: 'j', attempt_id: 'att', address: 'http://localhost:7000', host: '' }]);
  const dialog = () => p.window.document.getElementById('log-address-dialog');
  const button = (text) => [...dialog().querySelectorAll('button')].find((item) => item.textContent === text);
  p.links()[4].dispatchEvent(new p.window.KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
  await wait(10);
  assert.equal(dialog().querySelector('strong').textContent, 'Port 8888 on gpu-03');
  assert.equal(dialog().querySelector('code').textContent, 'ssh -J web -L 8888:127.0.0.1:8888 gpu-03');
  assert.equal(dialog().querySelector('a').href, 'http://127.0.0.1:8888/lab?token=s3cret');
  button('Open').click();
  await wait(10);
  assert.equal(opened.length, 2);
  assert.equal(dialog().querySelector('[role=alert]').textContent, 'Could not open it: Access denied');
  assert.equal(button('Open').disabled, false);
  result = true;
  button('Open').click();
  await wait(10);
  assert.equal(dialog(), null, 'the dialog stayed after opening');
  // What is so now replaces what was known.
  p.links()[4].click();
  p.answers['http://127.0.0.1:8888/lab?token=s3cret'] = { kind: 'closed', at: 'gpu-03', reason: 'The job has ended.' };
  p.links()[4].click();
  await wait(10);
  assert.match(dialog().textContent, /The job has ended\./);
  assert.equal(button('Open'), undefined);
  dialog().close();
  // One that only the log names is not offered a connection.
  p.links()[5].click();
  await wait(10);
  assert.equal(button('Open'), undefined);
  assert.match(dialog().textContent, /only recorded hosts/);
  dialog().close();
  // A refusal is said once and leaves the text.
  p.status = 403;
  p.text = 'http://localhost:1\nhttp://localhost:2';
  await p.window.showLog('p', 'r', 'j2', '', 'stdout', 'merge');
  await p.showAll();
  assert.equal(p.links().length, 0);
  assert.equal(p.output().textContent, p.text);
  assert.match(p.window.document.querySelector('.editor-note').textContent, /not links: refused/);

  // A static export has only what the browser opens itself, and asks nothing.
  p = load(process.argv[2]);
  p.text = lines.join('\n');
  await p.window.showLog('p', 'r', 'j', '', 'stdout', 'merge');
  await p.showAll();
  assert.deepEqual(p.links().map((link) => link.textContent), [...plain, 'http://elsewhere:9000/']);
  assert.equal(p.output().textContent, p.text);
  assert.deepEqual(p.asked, []);
  process.exit(0);
})().catch((error) => { console.error(error.stack); process.exit(1); });
`
	if output, err := exec.Command("node", "-e", script, live, static).CombinedOutput(); err != nil {
		t.Fatalf("page check failed: %v\n%s", err, output)
	}
}
