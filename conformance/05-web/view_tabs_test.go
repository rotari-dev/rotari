package web

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestViewTabsPage checks what the server gives for the page of tabs. What it does in a
// browser is TestViewTabsInBrowser.
func TestViewTabsPage(t *testing.T) {
	covers(t, "WEB-98")
	e := support.NewEnv(t)
	e.Setenv("ROTARI_WEB_AUTH_TOKEN", launchToken)
	e.CreateFinishedRun()
	live := e.StartWeb()
	page := api(e, http.MethodGet, live+"/_views/", "")
	if page.Status != http.StatusOK || !strings.Contains(page.Body, `role="tablist"`) {
		t.Fatalf("page = (%d, %s)", page.Status, page.Body)
	}
	for path, status := range map[string]int{"view_tabs.js": http.StatusOK, "view_tabs.css": http.StatusOK, "other": http.StatusNotFound} {
		if answer := api(e, http.MethodGet, live+"/_views/"+path, ""); answer.Status != status {
			t.Errorf("%s: status %d, want %d", path, answer.Status, status)
		}
	}
	for _, path := range []string{"/", "/jobs/", "/projects/"} {
		if body := api(e, http.MethodGet, live+path, "").Body; !strings.Contains(body, `id="views-choice"`) {
			t.Errorf("%s does not offer the choice in Settings", path)
		}
	}
	// A static export has no server to hold the tabs.
	export := filepath.Join(e.Root, "export")
	e.MustRotari("web", "--static-dir", export)
	index, err := os.ReadFile(filepath.Join(export, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(index), `id="views-choice"`) {
		t.Error("a static export offers tabs")
	}
}

const viewTabsBrowserCheck = `
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, runID, jobID, launch } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
let failure = '';
const runPath = '/project/launch/run/' + runID;
try {
await withPage(cdp, base + '/_auth/login?next=' + encodeURIComponent(runPath), { width: 1280, height: 900, settleMs: 200 }, async (page) => {
  const until = async (what, expression, target = page) => {
    for (const deadline = Date.now() + 30000; Date.now() < deadline; await sleep(100)) {
      try { if (await target.evaluate(expression)) return; } catch {}
    }
    const state = await target.evaluate('JSON.stringify({ address: location.href, tabs: [...document.querySelectorAll(".views-tab")].map((tab) => tab.textContent + (tab.className.includes("selected") ? "*" : "")), frames: [...document.querySelectorAll("iframe")].map((frame) => frame.src), note: document.getElementById("views-note")?.textContent, menu: document.getElementById("views-menu")?.innerText, menuHidden: document.getElementById("views-menu")?.hidden, stored: sessionStorage.getItem("rotari-views") })').catch((error) => String(error));
    throw new Error('timed out waiting for ' + what + ': ' + state);
  };
  const check = async (what, expression) => { if (!(await page.evaluate(expression))) throw new Error(what); };
  const click = (expression) => page.send('Runtime.evaluate', { expression: expression + '.click()', userGesture: true });
  const tabs = (labels, selected) => '(() => { const tabs = [...document.querySelectorAll(".views-tab [role=tab]")]; return JSON.stringify(tabs.map((tab) => tab.textContent).slice(1)) === ' + JSON.stringify(JSON.stringify(labels)) + ' && tabs.findIndex((tab) => tab.getAttribute("aria-selected") === "true") === ' + selected + '; })()';
  const inner = 'document.querySelector("iframe").contentWindow';
  const tab = (index) => 'document.querySelectorAll(".views-tab [role=tab]")[' + index + ']';
  const windows = async () => (await cdp.send('Target.getTargets')).targetInfos.filter((item) => item.type === 'page');
  const table = 'a.launch-viewer[data-view="Table viewer"][href*="entry="]:not([href*="entry=wd"])';

  await until('sign-in', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + JSON.stringify(token) + '; document.querySelector("form").submit()');
  await until('the run page', 'typeof window.showArtifacts === "function" && document.querySelector("#settings-actions .config-button")');

  // A viewer's link takes the page into the page of tabs, with the viewer beside it.
  await page.evaluate('window.showArtifacts("launch", ' + JSON.stringify(runID) + ', ' + JSON.stringify(jobID) + ', "")');
  await until('the viewer link', 'document.querySelector(' + JSON.stringify(table) + ')');
  await click('document.querySelector(' + JSON.stringify(table) + ')');
  await until('the page of tabs', 'location.pathname === "/_views/" && ' + tabs(['data/n.txt'], 1));
  await until('the table', 'document.querySelectorAll("iframe")[1].contentDocument.querySelector("#tv-table tbody tr")');
  await until('the run page in its tab', inner + '.location.pathname === ' + JSON.stringify(runPath));
  await until('the page in the address', 'new URLSearchParams(location.hash.slice(1)).get("page") === ' + JSON.stringify(runPath) + ' && !location.hash.includes("open=")');

  // An app opens in another tab, with its state, and again goes to the tab it has.
  const app = '(() => { const link = ' + inner + '.document.createElement("a"); link.href = ' + JSON.stringify(launch + '/') + '; link.dataset.view = "Viewer"; link.target = "_blank"; link.rel = "noopener"; ' + inner + '.document.body.append(link); return link; })()';
  await click(tab(0));
  // The page may not have its title yet; the app's card says where it came from all the same.
  await until('the title of the run page', inner + '.document.title.includes(' + JSON.stringify(runID) + ')');
  await page.send('Runtime.evaluate', { expression: '(() => { const page = ' + inner + '.document; const title = page.title; page.title = "rotari"; ' + app + '.click(); page.title = title; })()', userGesture: true });
  await until('the app', tabs(['data/n.txt', 'Viewer · data'], 2) + ' && document.querySelectorAll("iframe")[2].contentDocument.body.textContent.startsWith("path=")');
  await until('its state', 'document.querySelectorAll(".views-tab")[2].querySelector(".views-state").dataset.state === "running" && !document.getElementById("views-stop").hidden');

  // Resting the pointer on a tab shows its page, small and not loaded again, and where
  // and when it was opened.
  const pointAt = async (expression) => {
    const [x, y] = JSON.parse(await page.evaluate('(() => { const box = ' + expression + '.getBoundingClientRect(); return JSON.stringify([box.x + box.width / 2, box.y + box.height / 2]); })()'));
    await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y });
  };
  const fact = (name) => '[...document.querySelectorAll("#views-card dt")].find((item) => item.textContent === "' + name + '")?.nextSibling.textContent';
  const cardOf = (name) => '!document.getElementById("views-card").hidden && document.querySelector("#views-card h2").textContent === ' + JSON.stringify(name);
  const noCard = 'document.getElementById("views-card").hidden && !document.querySelector("iframe.pictured") && [...document.querySelectorAll("iframe")].every((frame) => !frame.style.transform)';
  const from = await page.evaluate(tab(0) + '.textContent');
  await page.evaluate('document.querySelectorAll("iframe")[1].contentWindow.pictured = 1');
  await pointAt(tab(1));
  await until('the card of the table', cardOf('data/n.txt') + ' && ' + fact('From') + ' === ' + JSON.stringify(from) + ' && /^\\d\\d:\\d\\d \\(/.test(' + fact('Opened') + ') && Boolean(' + fact('Last shown') + ')');
  await check('the picture is not the tab\'s page in the card', '(() => { const frame = document.querySelectorAll("iframe")[1]; const box = frame.getBoundingClientRect(); const shot = document.querySelector(".views-shot").getBoundingClientRect(); return getComputedStyle(frame).visibility === "visible" && frame.contentWindow.pictured === 1 && box.width > 100 && box.width < 330 && ["x", "y", "width", "height"].every((side) => Math.abs(box[side] - shot[side]) < 1); })()');
  await pointAt(tab(2));
  await until('the card of the shown app, without a picture', cardOf('Viewer · data') + ' && document.getElementById("views-card").textContent.includes("App, running") && ' + fact('From') + ' === ' + JSON.stringify(from) + ' && !document.querySelector(".views-shot, iframe.pictured")');
  await pointAt('document.getElementById("views-area")');
  await until('no card', noCard);
  // A key reaches this page only while the focus is not inside a tab's page.
  await page.evaluate(tab(2) + '.focus()');
  await pointAt(tab(1));
  await until('the card again', cardOf('data/n.txt'));
  await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await until('Escape to hide the card', noCard);
  await pointAt('document.getElementById("views-area")');

  // The rotari page moves on its own; what is in the other tabs stays loaded.
  await page.evaluate('document.querySelectorAll("iframe")[1].contentWindow.kept = 1; document.querySelectorAll("iframe")[2].contentWindow.kept = 1');
  await click(tab(0));
  await page.evaluate(inner + '.location.assign("/jobs/")');
  await until('Recent jobs', inner + '.location.pathname === "/jobs/" && ' + inner + '.document.readyState === "complete" && location.hash.includes("jobs")');
  await check('a tab was reloaded', '[...document.querySelectorAll("iframe")].slice(1).every((frame) => frame.contentWindow.kept === 1)');
  await pointAt(tab(0));
  await until('the page it moved from', cardOf('rotari Recent jobs') + ' && ' + fact('From') + ' === ' + JSON.stringify(from));
  await pointAt('document.getElementById("views-area")');
  await until('no card of the page', noCard);
  await click(app);
  await until('the same app tab', tabs(['data/n.txt', 'Viewer · data'], 2));
  await page.evaluate('history.back()');
  await until('the page before', inner + '.location.pathname === ' + JSON.stringify(runPath));

  // The terminal's own window keeps the page it came from when the tabs reload.
  await click(tab(0));
  await until('the terminal button', inner + '.document.getElementById("terminal-button")');
  await click(inner + '.document.getElementById("terminal-button")');
  await until('the terminal', inner + '.document.querySelector(".terminal-pane")?.terminalPane?.shown && ' + inner + '.document.querySelector(".terminal-status")?.hidden');
  await click('[...' + inner + '.document.querySelectorAll(".terminal-bar button")].find((item) => item.getAttribute("aria-label") === "Panel position")');
  await click('[...' + inner + '.document.querySelectorAll(".terminal-tab-menu button")].find((item) => item.textContent === "Window")');
  let target;
  for (const deadline = Date.now() + 30000; Date.now() < deadline && !target; await sleep(100))
    target = (await windows()).find((item) => item.url.includes('/_terminal/window/'));
  if (!target) throw new Error('the terminal window did not open');
  const { sessionId } = await cdp.send('Target.attachToTarget', { targetId: target.targetId, flatten: true });
  const win = { evaluate: async (expression) => (await cdp.send('Runtime.evaluate', { expression, returnByValue: true, userGesture: true }, sessionId)).result.value };
  await until('the window to know its page', 'window.opener.rotariViews && window.openerPage() === window.opener.frames[0]', win);

  // A reload brings the tabs back, and loads one only when it is shown.
  await click(tab(1));
  await page.send('Page.reload');
  await until('the tabs again', 'document.readyState === "complete" && ' + tabs(['data/n.txt', 'Viewer · data'], 1) + ' && document.querySelectorAll("iframe").length === 2');
  await until('the table again', 'document.querySelectorAll("iframe")[1].contentDocument.querySelector("#tv-table tbody tr")');
  await pointAt(tab(2));
  await until('the card of a tab not loaded', cardOf('Viewer · data') + ' && document.getElementById("views-card").textContent.includes("Loads when you show it.") && ' + fact('From') + ' === ' + JSON.stringify(from) + ' && document.querySelectorAll("iframe").length === 2');
  await pointAt('document.getElementById("views-area")');
  await until('no card after the reload', noCard);
  await sleep(2500);
  if (!(await windows()).some((item) => item.targetId === target.targetId)) throw new Error('reloading the tabs closed the terminal window');
  await win.evaluate('[...document.querySelectorAll(".terminal-bar button")].find((item) => item.getAttribute("aria-label") === "Panel position").click()');
  await win.evaluate('[...document.querySelectorAll(".terminal-tab-menu button")].find((item) => item.textContent === "Back to page").click()');
  await until('the panel back in the page', inner + '.document.documentElement.classList.contains("terminal-open")');

  // A page with unsaved work can keep its tab; closing does not stop an app.
  const viewer = 'document.querySelectorAll("iframe")[1].contentWindow';
  const [width, height] = JSON.parse(await page.evaluate('JSON.stringify([innerWidth, innerHeight])'));
  for (const type of ['mousePressed', 'mouseReleased'])
    await page.send('Input.dispatchMouseEvent', { type, x: width / 2, y: height - 20, button: 'left', clickCount: 1 });
  await page.evaluate(viewer + '.onbeforeunload = (event) => { event.preventDefault(); return "x"; }');
  const closeTable = '[...document.querySelectorAll(".views-close")][0]';
  for (const accept of [false, true]) {
    const asked = page.waitFor('Page.javascriptDialogOpening');
    const closing = click(closeTable);
    let timer;
    await Promise.race([asked, new Promise((_, reject) => { timer = setTimeout(() => reject(new Error('the page was not asked before closing')), 15000); })]);
    clearTimeout(timer);
    await page.send('Page.handleJavaScriptDialog', { accept });
    await closing;
    if (accept) await until('the closed table', tabs(['Viewer · data'], 1));
    else { await sleep(500); await check('a refused close closed the tab', 'document.querySelectorAll(".views-tab").length === 3'); }
  }
  await until('the app again', 'document.querySelectorAll("iframe")[1].contentDocument.body?.textContent.startsWith("path=")');

  // An app's tab takes the icon its page names, from this server only.
  const picture = (index) => 'document.querySelectorAll(".views-icon")[' + index + '].firstElementChild';
  await check('the first tab lacks the rotari icon', picture(0) + '.src.startsWith("data:image/svg+xml") && ' + picture(0) + '.naturalWidth > 0');
  await check('an app without an icon has none drawn', picture(1) + '.tagName === "svg"');
  await page.evaluate('document.querySelectorAll("iframe")[1].src = ' + JSON.stringify(launch + '/with-icon?icon=https://example.test/icon.svg'));
  await until('the page naming a foreign icon', 'document.querySelectorAll("iframe")[1].contentDocument.querySelector("link")?.href.startsWith("https://example.test/")');
  await sleep(1500);
  await check('a foreign icon was used', picture(1) + '.tagName === "svg"');
  await page.evaluate('document.querySelectorAll("iframe")[1].src = ' + JSON.stringify(launch + '/with-icon?icon=icon.svg'));
  await until('the app icon', picture(1) + '.src === location.origin + ' + JSON.stringify(launch + '/icon.svg') + ' && ' + picture(1) + '.naturalWidth === 16');

  // A page that refuses to be framed is said, not left blank.
  await page.evaluate('document.querySelectorAll("iframe")[1].src = ' + JSON.stringify(launch + '/unframed'));
  await until('the refusal', '!document.getElementById("views-note").hidden && document.getElementById("views-note").textContent.includes("could not be shown")');
  await click('[...document.querySelectorAll(".views-close")][0]');
  await until('no views', tabs([], 0));
  await click('document.getElementById("views-more")');
  await until('the running app in the menu', '[...document.querySelectorAll("#views-menu > div button")].some((item) => item.textContent === "Viewer · data")');
  await click('[...document.querySelectorAll("#views-menu > div button")].find((item) => item.textContent === "Viewer · data")');
  await until('the app from the menu', tabs(['Viewer · data'], 1));

  // Settings can choose browser tabs, and an address elsewhere is never opened.
  await page.evaluate('localStorage.setItem("rotari-open-views", "browser")');
  const before = (await windows()).length;
  await click(tab(0));
  await click(app);
  for (const deadline = Date.now() + 15000; Date.now() < deadline && (await windows()).length === before; ) await sleep(100);
  if ((await windows()).length !== before + 1) throw new Error('the choice of browser tabs was not followed');
  await page.evaluate('localStorage.removeItem("rotari-open-views")');
  for (const address of ['https://example.test/', '//example.test/', 'javascript:alert(1)', '/_views/'])
    await check('opened ' + address, 'window.rotariViews.open({ href: ' + JSON.stringify(address) + ', name: "x" }) === false');

  // An address dropped on the bar opens where it was dropped, one in the menu last. Another
  // server's is refused with the reason, and this page stays.
  await page.evaluate('window.stayedHere = 1');
  const drop = (data, x) => page.evaluate('(() => { const bar = document.querySelector(".views-bar"); const box = bar.getBoundingClientRect(); const data = new DataTransfer(); for (const [type, value] of Object.entries(' + JSON.stringify(data) + ')) data.setData(type, value); const send = (type) => { const event = new DragEvent(type, { bubbles: true, cancelable: true, clientX: ' + x + ', clientY: box.y + 5, dataTransfer: data }); bar.dispatchEvent(event); return event.defaultPrevented; }; const over = send("dragover"); const marked = document.querySelectorAll(".views-drop-before, .views-drop-after").length; const dropped = send("drop"); return JSON.stringify([over, marked, dropped, document.querySelectorAll(".views-drop-before, .views-drop-after").length]); })()');
  const held = (addresses, selected) => 'JSON.stringify(JSON.parse(sessionStorage.getItem("rotari-views")).tabs.map((tab) => tab.address.replace(location.origin, ""))) === ' + JSON.stringify(JSON.stringify(addresses)) + ' && JSON.parse(sessionStorage.getItem("rotari-views")).selected === ' + selected;
  const noteHas = (text) => '!document.getElementById("views-note").hidden && document.getElementById("views-note").textContent.includes(' + JSON.stringify(text) + ')';
  const viewerAddress = launch + '/';
  const took = async (what, data, x) => { const seen = await drop(data, x); if (seen !== '[true,1,true,0]') throw new Error(what + ': ' + seen); };
  await took('a dropped link', { 'text/uri-list': '# a comment\r\n' + base + '/jobs/?view=first\r\n', 'text/plain': 'not this' }, 1);
  await until('the dropped address first', held(['/jobs/?view=first', viewerAddress], 1));
  await took('a dropped text', { 'text/plain': ' ' + base + '/jobs/?view=last\n' }, 1270);
  await until('the dropped address last', held(['/jobs/?view=first', viewerAddress, '/jobs/?view=last'], 3));
  await took('an address with a tab', { 'text/uri-list': base + '/jobs/?view=first' }, 1270);
  await until('the tab it has', held(['/jobs/?view=first', viewerAddress, '/jobs/?view=last'], 1));
  for (const foreign of ['https://example.test/', 'javascript:alert(1)', 'word', base + '/_views/']) {
    await page.evaluate('document.getElementById("views-note").hidden = true');
    await took('a foreign address', { 'text/plain': foreign }, 1270);
    await until('the reason for ' + foreign, noteHas('Only a page of this server'));
  }
  await check('an address elsewhere was opened', held(['/jobs/?view=first', viewerAddress, '/jobs/?view=last'], 1));
  await click('document.getElementById("views-more")');
  await until('the field', 'document.activeElement === document.querySelector("#views-menu input")');
  const give = async (address) => {
    await page.evaluate('document.querySelector("#views-menu input").value = ' + JSON.stringify(address));
    await click('document.querySelector(".views-menu-address button")');
  };
  await give('https://example.test/');
  await until('the reason in the menu', '!document.getElementById("views-menu").hidden && document.getElementById("views-address-problem").textContent.includes("Only a page of this server")');
  await give(base + '/_views/#page=%2Fjobs%2F%3Fview%3Dgiven');
  await until('the page named by an address of the tabs', held(['/jobs/?view=first', viewerAddress, '/jobs/?view=last', '/jobs/?view=given'], 4) + ' && document.getElementById("views-menu").hidden && document.getElementById("views-note").hidden');
  await click('document.getElementById("views-more")');
  await until('the field again', 'document.activeElement === document.querySelector("#views-menu input")');
  await give(base.replace(/\/\/[^:]*/, '//p5173.localhost') + '/a?b=1#c');
  const portAddress = '/_auth/port?' + new URLSearchParams({ next: '/a?b=1#c', port: '5173' });
  await until('the tab of a port', held(['/jobs/?view=first', viewerAddress, '/jobs/?view=last', '/jobs/?view=given', portAddress], 5));
  await check('the page of tabs was left', 'window.stayedHere === 1');
  for (let left = 4; left >= 0; left--) {
    if (left === 1) continue;
    await click('document.querySelectorAll(".views-close")[' + left + ']');
    await until('a given page closed', 'document.querySelectorAll(".views-tab").length === ' + (left > 1 ? left + 1 : 2));
  }
  await click('document.getElementById("views-more")');
  // The table closed before them stays listed, for the menu of closed tabs below.
  await until('the closed tabs', '!document.getElementById("views-menu").hidden && document.querySelectorAll(".views-menu-forget").length === 5');
  for (let left = 4; left >= 1; left--) {
    await click('document.querySelector(".views-menu-forget")');
    await until('a given page removed', 'document.querySelectorAll(".views-menu-forget").length === ' + left);
  }
  await click('document.getElementById("views-more")');

  // A right click gives the actions of that tab, whichever is shown.
  const at = async (expression) => JSON.parse(await page.evaluate('(() => { const box = ' + expression + '.getBoundingClientRect(); return JSON.stringify([box.x + box.width / 2, box.y + box.height / 2]); })()'));
  const tabMenu = async (index, labels) => {
    const [x, y] = await at(tab(index));
    for (const type of ['mousePressed', 'mouseReleased'])
      await page.send('Input.dispatchMouseEvent', { type, x, y, button: 'right', clickCount: 1 });
    await until('the menu of tab ' + index, '!document.getElementById("views-tab-menu").hidden && JSON.stringify([...document.querySelectorAll("#views-tab-menu button")].map((item) => item.textContent)) === ' + JSON.stringify(JSON.stringify(labels)));
  };
  const choose = (label) => click('[...document.querySelectorAll("#views-tab-menu button")].find((item) => item.textContent === ' + JSON.stringify(label) + ')');
  const both = ['Reload', 'Open in a new browser tab'];
  const stops = ['Stop app', 'Stop app and close tab'];
  for (const name of ['a', 'b'])
    await page.evaluate('window.rotariViews.open({ href: "/jobs/?view=' + name + '", name: "' + name + '" })');
  await until('three views', 'document.querySelectorAll(".views-tab").length === 4 && [...document.querySelectorAll("iframe")].every((frame) => frame.contentWindow.location.href !== "about:blank" && frame.contentDocument.readyState === "complete")');
  await tabMenu(0, [...both, 'Close other tabs', 'Close tabs to the right']);
  await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await until('the menu closed', 'document.getElementById("views-tab-menu").hidden && document.activeElement === ' + tab(0));

  // A tab is dragged to another place, which reloads nothing and shows no other tab. The
  // rotari page stays first, and Escape leaves the order as it was.
  const mouse = (type, x, y) => page.send('Input.dispatchMouseEvent', { type, x, y, button: type === 'mouseMoved' ? 'none' : 'left', buttons: type === 'mouseReleased' ? 0 : 1, clickCount: 1 });
  const order = (labels, selected) => tabs(labels, selected) + ' && !document.querySelector(".views-dragged, .views-drop-before, .views-drop-after")';
  const mark = (index, side) => 'document.querySelectorAll(".views-tab")[' + index + '].classList.contains("views-drop-' + side + '") && document.querySelectorAll(".views-drop-before, .views-drop-after").length === 1';
  const names = await page.evaluate('JSON.stringify([...document.querySelectorAll(".views-tab [role=tab]")].slice(1).map((tab) => tab.textContent))').then(JSON.parse);
  const stored = (labels) => 'JSON.stringify(JSON.parse(sessionStorage.getItem("rotari-views")).tabs.map((tab) => tab.name)) === ' + JSON.stringify(JSON.stringify(labels));
  // pull drags a tab by way of its page below the bar, to beyond the left or right half of another.
  const pull = async (index, to, half) => {
    const [x, y] = await at(tab(index));
    const [left, width] = JSON.parse(await page.evaluate('(() => { const box = document.querySelectorAll(".views-tab")[' + to + '].getBoundingClientRect(); return JSON.stringify([box.x, box.width]); })()'));
    const end = left + width * (half === 'left' ? 0.25 : 0.75);
    await mouse('mousePressed', x, y);
    await mouse('mouseMoved', (x + end) / 2, y + 300);
    await mouse('mouseMoved', end, y);
    return [end, y];
  };
  const [app1, second, third] = names;
  await page.evaluate('[...document.querySelectorAll("iframe")].forEach((frame) => { frame.contentWindow.stayed = 1; })');
  let end = await pull(1, 3, 'right');
  await until('the mark after the last tab', mark(3, 'after'));
  await mouse('mouseReleased', ...end);
  await until('the first view last', order([second, third, app1], 2) + ' && ' + stored([second, third, app1]));
  end = await pull(3, 0, 'left');
  await until('the mark after the rotari page', mark(1, 'before'));
  await mouse('mouseReleased', ...end);
  await until('the view back behind the rotari page', order(names, 3));
  end = await pull(1, 2, 'right');
  await page.evaluate('window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }))');
  await mouse('mouseReleased', ...end);
  await sleep(200);
  await check('Escape did not leave the tabs', order(names, 3));
  end = await pull(0, 2, 'right');
  await mouse('mouseReleased', ...end);
  await sleep(200);
  await check('the rotari page moved', order(names, 3));

  // A tab is shown by a click anywhere on it but its ×, and by one whose pointer slips.
  const press = async (x, y, slip = 0) => {
    await mouse('mousePressed', x, y);
    if (slip) await mouse('mouseMoved', x + slip, y);
    await mouse('mouseReleased', x + slip, y);
  };
  const boxOf = async (index) => JSON.parse(await page.evaluate('JSON.stringify(document.querySelectorAll(".views-tab")[' + index + '].getBoundingClientRect())'));
  await press(...await at(tab(1)), 8);
  await until('the tab of a click that slipped', order(names, 1));
  for (const [what, place] of [
    ['before its icon', (box) => [box.left + 4, box.top + box.height / 2]],
    ['above its icon', (box) => [box.left + 17, box.top + 3]],
    ['after its ×', (box) => [box.right - 3, box.top + box.height / 2]],
  ]) {
    await press(...place(await boxOf(2)));
    await until('the tab clicked ' + what, order(names, 2));
    await press(...place(await boxOf(3)));
    await until('the next tab clicked ' + what, order(names, 3));
  }
  // A press released over a tab's page is not seen here. It neither drags the tab when the
  // pointer is back, nor takes the next click.
  const [pressedX, pressedY] = await at(tab(1));
  await mouse('mousePressed', pressedX, pressedY);
  await mouse('mouseMoved', pressedX, pressedY + 300);
  await mouse('mouseReleased', pressedX, pressedY + 300);
  await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: pressedX + 20, y: pressedY, button: 'none', buttons: 0 });
  await sleep(200);
  await check('a tab was dragged with no button held', order(names, 3));
  await press(...await at(tab(0)));
  await until('the rotari page after a press released elsewhere', order(names, 0));
  await click(tab(3));
  await until('the last tab again', order(names, 3));

  await tabMenu(2, [...both, 'Move left', 'Move right', 'Close', 'Close other tabs', 'Close tabs to the right']);
  await choose('Move left');
  await until('the tab moved left', order([second, app1, third], 3));
  await tabMenu(1, [...both, 'Move right', 'Close', 'Close other tabs', 'Close tabs to the right']);
  await choose('Move right');
  await until('the tab moved right', order(names, 3));
  await check('moving a tab reloaded a page', '[...document.querySelectorAll("iframe")].every((frame) => frame.contentWindow.stayed === 1)');
  await pointAt('document.getElementById("views-area")');

  await page.evaluate('document.querySelectorAll("iframe")[2].contentWindow.kept = 1');
  await tabMenu(2, [...both, 'Move left', 'Move right', 'Close', 'Close other tabs', 'Close tabs to the right']);
  await choose('Reload');
  await until('the reloaded tab', 'document.querySelectorAll("iframe")[2].contentWindow.kept === undefined && document.querySelectorAll("iframe")[2].contentDocument.readyState === "complete"');
  await tabMenu(2, [...both, 'Move left', 'Move right', 'Close', 'Close other tabs', 'Close tabs to the right']);
  await choose('Close tabs to the right');
  await until('the right tab closed', 'document.querySelectorAll(".views-tab").length === 3');
  await tabMenu(1, [...both, ...stops, 'Move right', 'Close', 'Close other tabs', 'Close tabs to the right']);
  await choose('Close other tabs');
  await until('the app tab alone', tabs(['Viewer · data'], 1));
  await tabMenu(1, [...both, ...stops, 'Close']);
  await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  // The closed pages are not what the next part looks at.
  await click('document.getElementById("views-more")');
  await until('the closed pages', 'document.querySelectorAll(".views-menu-forget").length === 3');
  for (const left of [2, 1]) {
    await click('document.querySelector(".views-menu-forget")');
    await until('a page removed', 'document.querySelectorAll(".views-menu-forget").length === ' + left);
  }
  await click('document.getElementById("views-more")');

  // A closed app runs on, is listed once, and can be stopped from the menu.
  const menuItems = (labels) => 'JSON.stringify([...document.querySelectorAll("#views-menu > div button")].map((item) => item.textContent)) === ' + JSON.stringify(JSON.stringify(labels)) + ' && !document.getElementById("views-menu").hidden';
  await click('document.querySelector(".views-close")');
  await until('no views again', tabs([], 0));
  await click('document.getElementById("views-more")');
  await until('the closed app listed once, as running', menuItems(['Viewer · data', 'Stop', 'data/n.txt', '×']));
  const headings = (labels) => 'JSON.stringify([...document.querySelectorAll("#views-menu h2")].map((item) => item.textContent)) === ' + JSON.stringify(JSON.stringify(labels));
  await check('the menu parts', headings(['Running apps', 'Reopen a closed tab']));
  const confirming = page.waitFor('Page.javascriptDialogOpening');
  const stopping = click('document.querySelector(".views-menu-stop")');
  await confirming;
  await page.send('Page.handleJavaScriptDialog', { accept: true });
  await stopping;
  await until('the stopped app gone from the menu', menuItems(['data/n.txt', '×']));
  await check('a part with no running app', headings(['Reopen a closed tab']));
  await click('document.querySelector("#views-menu > div button")');
  await until('the table reopened', tabs(['data/n.txt'], 1));
  await click('document.getElementById("views-more")');
  await until('an empty menu', '!document.getElementById("views-menu").hidden && document.querySelector("#views-menu > p")?.textContent === "No running apps or closed tabs."');
  await click('document.getElementById("views-more")');

  // Closed tabs can be removed from the menu, one or all, without closing it.
  await click('document.querySelector(".views-close")');
  await until('the table closed', tabs([], 0));
  for (const name of ['a', 'b'])  {
    await page.evaluate('window.rotariViews.open({ href: "/jobs/?view=' + name + '", name: "' + name + '" })');
    await until('the page ' + name, 'document.querySelectorAll("iframe")[1]?.contentDocument.readyState === "complete" && document.querySelectorAll("iframe")[1].contentWindow.location.pathname === "/jobs/"');
    await click('document.querySelector(".views-close")');
    await until('the page ' + name + ' closed', tabs([], 0));
  }
  const removals = (count) => 'document.querySelectorAll(".views-menu-forget").length === ' + count + ' && !document.getElementById("views-menu").hidden';
  await click('document.getElementById("views-more")');
  await until('three closed tabs', removals(3));
  await click('document.querySelector(".views-menu-forget")');
  await until('one removed', removals(2));
  await click('document.querySelector(".views-menu-clear")');
  await until('all removed', removals(0) + ' && document.querySelector("#views-menu > p")?.textContent === "No running apps or closed tabs."');
  await check('the app still runs', 'fetch("/api/launches").then((answer) => answer.json()).then((answer) => answer.launches.every((launch) => launch.state !== "running"))');
});
} catch (error) {
  failure = error.stack || String(error);
}
await close();
console.log(JSON.stringify({ failure }));
process.exit(0);
`

func TestViewTabsInBrowser(t *testing.T) {
	covers(t, "WEB-98")
	chrome, node, helper := browserCheckTools(t)
	f := newLaunchFixture(t)
	e := f.e
	e.Setenv("ROTARI_CONFORMANCE_BIN", os.Args[0])
	e.Setenv("SHELL", "/bin/sh")
	writeLaunchers(t, e, launcherEntry("Viewer", launchServiceRole+`=1 exec "$ROTARI_CONFORMANCE_BIN"`, `"directory"`, "service"))
	base, _, _ := startWebProcess(t, e, "--allow-exec", "--allow-terminal")
	launch := decodeLaunch(t, api(e, http.MethodPost, base+"/api/launch", f.request("Viewer", "data", "", nil)))
	if ready := waitLaunch(t, e, base, launch.ID, func(launch launchRecord) bool { return launch.State != "starting" }); ready.State != "running" {
		t.Fatalf("service = %+v", ready)
	}
	input, err := json.Marshal(map[string]string{
		"chrome": chrome, "base": base, "token": launchToken, "runID": f.runID, "jobID": f.jobID, "launch": launch.BasePath,
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", viewTabsBrowserCheck, helper, path).CombinedOutput()
	if err != nil {
		t.Fatalf("browser check: %v\n%s", err, output)
	}
	var result struct {
		Failure string `json:"failure"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("browser check output: %v\n%s", err, output)
	}
	if result.Failure != "" {
		t.Error(result.Failure)
	}
}
