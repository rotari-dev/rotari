package web

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const terminalPortsBrowserCheck = `
import { readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, port, picture } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
await withPage(cdp, base + '/_auth/login?next=/activity', { width: 1280, height: 900, settleMs: 200 }, async (page) => {
  const waitFor = async (what, check) => {
    for (const deadline = Date.now() + 30000; Date.now() < deadline; await sleep(100)) {
      try { const got = await check(); if (got) return got; } catch {}
    }
    throw new Error('timed out waiting for ' + what);
  };
  const until = (what, expression) => waitFor(what, () => page.evaluate(expression));
  const shoot = async (name) => {
    if (picture) writeFileSync(picture + name + '.png', Buffer.from((await page.send('Page.captureScreenshot')).data, 'base64'));
  };
  // A real click, which lets a page open a tab.
  const click = async (expression) => {
    const point = await page.evaluate('(() => { const box = ' + expression + '.getBoundingClientRect(); return { x: box.left + box.width / 2, y: box.top + box.height / 2 }; })()');
    for (const type of ['mousePressed', 'mouseReleased'])
      await page.send('Input.dispatchMouseEvent', { type, button: 'left', clickCount: 1, ...point });
  };
  await until('sign-in', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + JSON.stringify(token) + '; document.querySelector("form").submit()');
  await until('the page', 'location.pathname === "/activity" && document.getElementById("terminal-button") !== null');
  // First in browser tabs, as Settings can choose.
  await page.evaluate('localStorage.setItem("rotari-open-views", "browser")');
  await page.evaluate('document.getElementById("terminal-button").click()');
  await until('the shell', 'document.querySelector(".terminal-status")?.hidden === true && document.querySelector(".xterm-helper-textarea") !== null');
  await page.evaluate('document.querySelector(".xterm-helper-textarea").focus()');
  // Split, so that only what is printed holds the address.
  await page.send('Input.insertText', { text: 'printf "Serving on http://%s\\n" "127.0.0.1:' + port + '/hello?x=1#part"' });
  const enter = { key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13, text: '\r', unmodifiedText: '\r' };
  await page.send('Input.dispatchKeyEvent', { type: 'keyDown', ...enter });
  await page.send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13 });
  await until('the offer', 'document.querySelector(".terminal-port-offer")?.hidden === false');
  await shoot('offer');
  await click('[...document.querySelectorAll(".terminal-port-offer button")].find((item) => item.textContent === "Open")');

  const name = 'p' + port + '.localhost:' + new URL(base).port;
  const target = await waitFor('the app in a tab of its own', async () => {
    const { targetInfos } = await cdp.send('Target.getTargets');
    return targetInfos.find((info) => info.type === 'page' && info.url === 'http://' + name + '/hello?x=1#part');
  });
  const { sessionId } = await cdp.send('Target.attachToTarget', { targetId: target.targetId, flatten: true });
  const inApp = async (expression) => {
    const result = await cdp.send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true }, sessionId);
    if (result.exceptionDetails) throw new Error(JSON.stringify(result.exceptionDetails));
    return result.result.value;
  };
  const expect = async (what, expression, want) => {
    const got = await inApp(expression);
    if (got !== want) failures.push(what + ': ' + JSON.stringify(got) + ', want ' + JSON.stringify(want));
  };
  await waitFor('the app to load', () => inApp('document.title === "the app"'));
  await expect('the opener', 'window.opener === null', true);
  await expect('its own request', 'fetch("/echo?own", { method: "POST" }).then((answer) => answer.json()).then((seen) => seen.origin)', 'http://localhost:' + port);
  const socket = (url) => 'new Promise((resolve) => { const socket = new WebSocket(' + JSON.stringify(url) + '); socket.onopen = () => socket.send("hi"); socket.onmessage = (event) => resolve(String(event.data)); socket.onerror = () => resolve("refused"); })';
  await expect('its own WebSocket', socket('ws://' + name + '/ws'), 'echo hi');
  for (const host of ['127.0.0.1', 'localhost']) {
    const web = 'http://' + host + ':' + new URL(base).port;
    await expect('reading the rotari API at ' + host, 'fetch("' + web + '/api/server", { credentials: "include" }).then((answer) => "read " + answer.status, () => "refused")', 'refused');
    await expect('the terminal at ' + host, socket(web.replace('http', 'ws') + '/_terminal/ws?rows=24&cols=80'), 'refused');
  }

  // Without its session, as after a restart, the app's own link opens again by itself:
  // the Web UI's session, which a browser leaves out when another site leads there, is
  // asked for in between.
  for (const { name: cookie } of (await cdp.send('Network.getCookies', { urls: ['http://' + name + '/'] }, sessionId)).cookies)
    if (cookie.startsWith('rotari_port_session') && !cookie.endsWith('_home')) await cdp.send('Network.deleteCookies', { name: cookie, url: 'http://' + name + '/' }, sessionId);
  await inApp('void (location.href = "/hello?again")');
  await waitFor('the app to open again', () => inApp('location.href === "http://' + name + '/hello?again" && document.title === "the app"'));

  // The list has it.
  await click('document.getElementById("ports-button")');
  await until('the list', 'document.querySelector(".ports-row .ports-state")?.textContent === "running" && document.querySelector(".ports-number").textContent === "' + port + '"');
  await shoot('list');

  // Edited there, it has a name and opens at its path.
  await click('[...document.querySelectorAll(".ports-actions button")].find((item) => item.textContent === "Edit")');
  await until('the form', 'document.activeElement?.name === "name"');
  await page.send('Input.insertText', { text: 'my app' });
  await page.evaluate('document.querySelector(".ports-form input[name=path]").focus()');
  await page.send('Input.insertText', { text: '/hello?kept' });
  await shoot('edit');
  await click('document.querySelector(".ports-form button[type=submit]")');
  await until('the name', 'document.querySelector(".ports-name")?.textContent === "my app"');
  await until('the count', 'document.getElementById("ports-button").textContent === "Ports (1)"');
  await click('[...document.querySelectorAll(".ports-actions button")].find((item) => item.textContent === "Open")');
  await waitFor('the app at its path', async () => (await cdp.send('Target.getTargets')).targetInfos.some((info) => info.type === 'page' && info.url === 'http://' + name + '/hello?kept'));

  // In a tab of the Web UI. The page there is of another site: a browser runs it either
  // beside the page around it or as a target of its own.
  const attached = new Map();
  const inFrame = async (path, expression) => {
    const url = 'http://' + name + path;
    const params = { expression, returnByValue: true, awaitPromise: true };
    const frame = ((await page.send('Page.getFrameTree')).frameTree.childFrames ?? []).find((item) => item.frame.url === url)?.frame;
    let result;
    if (frame) {
      const { executionContextId } = await page.send('Page.createIsolatedWorld', { frameId: frame.id });
      result = await page.send('Runtime.evaluate', { ...params, contextId: executionContextId });
    } else {
      const info = (await cdp.send('Target.getTargets')).targetInfos.find((item) => item.type === 'iframe' && item.url === url);
      if (!info) return undefined;
      if (!attached.has(info.targetId)) attached.set(info.targetId, (await cdp.send('Target.attachToTarget', { targetId: info.targetId, flatten: true })).sessionId);
      result = await cdp.send('Runtime.evaluate', params, attached.get(info.targetId));
    }
    if (result.exceptionDetails) throw new Error(JSON.stringify(result.exceptionDetails));
    return result.result.value;
  };
  await page.evaluate('localStorage.removeItem("rotari-open-views")');
  await click('[...document.querySelectorAll(".ports-actions button")].find((item) => item.textContent === "Open")');
  const labels = (want) => 'location.pathname === "/_views/" && JSON.stringify([...document.querySelectorAll(".views-tab [role=tab]")].map((tab) => tab.textContent).slice(1)) === ' + JSON.stringify(JSON.stringify(want)) + ' && document.querySelectorAll(".views-tab")[1].classList.contains("selected")';
  await until('the tab', labels(['my app']));
  await waitFor('the app in the tab', () => inFrame('/hello?kept', 'document.title === "the app"'));
  await shoot('tab');
  // Another path of the port goes to the same tab, also one that refuses frames.
  await page.evaluate('window.rotariViews.open({ href: "/_auth/port?port=' + port + '&next=%2Fguarded", name: "" })');
  await waitFor('a page that refuses frames', () => inFrame('/guarded', 'document.title === "guarded"'));
  await until('one tab', labels(['my app']));
  const seen = await inFrame('/guarded', 'fetch("/echo?own", { method: "POST" }).then((answer) => answer.json())');
  if (seen.cookie !== 'signed=in' || seen.origin !== 'http://localhost:' + port) failures.push('the program saw, from the tab: ' + JSON.stringify(seen));
  if ((await inFrame('/guarded', socket('ws://' + name + '/ws'))) !== 'echo hi') failures.push('no WebSocket in the tab');
  for (const host of ['127.0.0.1', 'localhost'])
    if ((await inFrame('/guarded', 'fetch("http://' + host + ':' + new URL(base).port + '/api/server", { credentials: "include" }).then(() => "read", () => "refused")')) !== 'refused') failures.push('the tab read the rotari API at ' + host);
  if ((await inFrame('/guarded', '(() => { try { return String(parent.location.href); } catch { return "refused"; } })()')) !== 'refused') failures.push('the tab reached the page around it');
  if (await page.evaluate('!document.getElementById("views-note").hidden')) failures.push('the tab says it could not be shown');
  attached.clear();
  await page.send('Page.reload');
  await until('the tab after a reload', 'document.readyState === "complete" && ' + labels(['my app']));
  await waitFor('the app after a reload', () => inFrame('/guarded', 'document.title === "guarded"'));
  await click('document.querySelector(".views-close")');
  await until('the tab closed', 'document.querySelectorAll(".views-tab").length === 1');

  // Signed out, a port's own address asks to sign in and then leads there.
  await page.evaluate('fetch("/_auth/logout", { method: "POST" }).then(() => {})');
  await page.evaluate('void (location.href = "http://' + name + '/hello?signin")');
  await until('the sign-in', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + JSON.stringify(token) + '; document.querySelector("form").submit()');
  await until('the app after signing in', 'location.href === "http://' + name + '/hello?signin" && document.title === "the app"');
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestTerminalPortOpensInBrowser checks in a real browser what only one can say: that a
// printed address offers Open, which opens the program at a name under localhost in a tab
// of its own; that the program's page uses itself, WebSocket included, and neither reads
// rotari's API nor reaches its terminal; and that it opens again by itself once its
// session is gone. Ports in the top bar lists it, and opens it at the path set there,
// in a tab of the Web UI too, where it works as in a browser tab.
func TestTerminalPortOpensInBrowser(t *testing.T) {
	covers(t, "WEB-101", "WEB-102", "WEB-103")
	chrome, node, helper := browserCheckTools(t)
	e := terminalEnv(t)
	_, port := portApp(t)
	live := e.StartWeb("--allow-terminal")
	input, err := json.Marshal(map[string]any{"chrome": chrome, "base": live, "token": launchToken, "port": port, "picture": os.Getenv("ROTARI_TEST_PORTS_PICTURE")})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", terminalPortsBrowserCheck, helper, path).CombinedOutput()
	if err != nil {
		t.Fatalf("browser check: %v\n%s", err, output)
	}
	var result struct {
		Failures []string `json:"failures"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("browser check output: %v\n%s", err, output)
	}
	for _, failure := range result.Failures {
		t.Error(failure)
	}
}
