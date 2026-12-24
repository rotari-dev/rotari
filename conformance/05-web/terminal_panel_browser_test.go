package web

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

const terminalPanelBrowserCheck = `
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, runID } = JSON.parse(readFileSync(input, 'utf8'));

const prepare = ` + "`" + `
  window.__violations = [];
  document.addEventListener('securitypolicyviolation', (event) => {
    window.__violations.push(event.violatedDirective + ' ' + event.blockedURI + ' ' + event.sourceFile + ':' + event.lineNumber);
  });
  if (location.pathname === '/jobs/' && sessionStorage.getItem('rotari-test-hold-lists') === '1') {
    sessionStorage.removeItem('rotari-test-hold-lists');
    const originalFetch = window.fetch;
    const held = window.__terminalRace = { here: null, lists: [] };
    window.fetch = (...args) => {
      const answer = originalFetch.apply(window, args);
      const hold = (receive) => new Promise((resolve, reject) => receive(() => answer.then(resolve, reject)));
      if (String(args[0]).startsWith('/_terminal/here?')) return hold((release) => { held.here = release; });
      if (args[0] === '/_terminal/shells' && (!args[1]?.method || args[1].method === 'GET')) return hold((release) => held.lists.push(release));
      return answer;
    };
  }
` + "`" + `;

const { cdp, close } = await launchChrome(chrome);
const violations = new Set();
let failure = '';
await withPage(cdp, base + '/_auth/login?next=/', { width: 1280, height: 900, settleMs: 300, beforeNavigate: (page) => page.send('Page.addScriptToEvaluateOnNewDocument', { source: prepare }) }, async (page) => {
  // An expression can fail while a page is loading, so it is retried.
  const until = async (what, expression) => {
    for (const deadline = Date.now() + 30000; Date.now() < deadline; await sleep(100)) {
      try {
        if (await page.evaluate(expression)) return;
      } catch {}
    }
    const screen = await page.evaluate('document.querySelector(".xterm-rows")?.textContent || ""').catch(() => '');
    throw new Error('timed out waiting for ' + what + '; the terminal shows: ' + screen);
  };
  const collect = async () => {
    (await page.evaluate('window.__violations')).forEach((item) => violations.add(item));
  };
  const typeLine = async (line, pane = 0) => {
    await page.evaluate('document.querySelectorAll(".xterm-helper-textarea")[' + pane + '].focus()');
    await page.send('Input.insertText', { text: line });
    const enter = { key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13, text: '\r', unmodifiedText: '\r' };
    await page.send('Input.dispatchKeyEvent', { type: 'keyDown', ...enter });
    await page.send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13 });
  };
  const barButton = (text) => '[...document.querySelectorAll(".terminal-bar button")].find((item) => item.textContent === ' + JSON.stringify(text) + ' || item.getAttribute("aria-label") === ' + JSON.stringify(text) + ')';
  const screenHas = (text) => 'document.querySelector(".xterm-rows")?.textContent.includes(' + JSON.stringify(text) + ')';
  // The output differs from the typed line, so the echo cannot satisfy this.
  await until('the sign-in form', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + JSON.stringify(token) + '; document.querySelector("form").submit()');
  await until('the application page', 'document.getElementById("terminal-button") !== null');
  if (await page.evaluate('typeof window.Terminal !== "undefined"')) throw new Error('xterm.js loaded before the panel opened');
  await page.evaluate('document.getElementById("terminal-button").click()');
  await until('the terminal', 'document.querySelector(".xterm-helper-textarea") !== null && document.querySelector(".xterm-rows") !== null');
  if (await page.evaluate('typeof window.WebLinksAddon?.WebLinksAddon !== "function"')) throw new Error('the links addon did not load');
  await sleep(300);
  await typeLine('VALUE=kept; echo "one-$((1+1))"');
  await until('the first output', screenHas('one-2'));
  await collect();

  // Following a link keeps the shell and shows its output again.
  await page.evaluate('location.href = "/jobs/"');
  await until('the Recent jobs page', 'location.pathname === "/jobs/" && document.getElementById("terminal-panel") !== null');
  await until('the replayed output', screenHas('one-2'));
  await until('the terminal on the next page', 'document.querySelector(".xterm-helper-textarea") !== null');
  await sleep(300);
  await typeLine('echo "value-$VALUE"');
  await until('the kept shell', screenHas('value-kept'));
  await collect();

  // A second tab is another shell, and the first comes back as it was. The status
  // clears once the shell has shown something, so typing cannot come too soon.
  const settled = 'document.querySelector(".terminal-status")?.hidden === true';
  await page.evaluate('document.querySelector(".terminal-add").click()');
  await until('a second tab', 'document.querySelectorAll(".terminal-tab [role=tab]")[1]?.getAttribute("aria-selected") === "true"');
  await until('the Terminal button to count two', 'document.getElementById("terminal-button").textContent === "Terminal (2)"');
  await until('the second shell', settled);
  await typeLine('echo "second-[$VALUE]"');
  await until('the second shell to run a command', screenHas('second-[]'));
  await page.evaluate('document.querySelectorAll(".terminal-tab [role=tab]")[0].click()');
  await until('the first tab', 'document.querySelectorAll(".terminal-tab [role=tab]")[0]?.getAttribute("aria-selected") === "true"');
  // A tab not shown is outlined too, so that it reads as a tab, and the shown one's outline differs.
  const outlines = await page.evaluate('JSON.stringify([...document.querySelectorAll(".terminal-tab")].slice(0, 2).map((tab) => { const style = getComputedStyle(tab); return { style: style.borderTopStyle, width: style.borderTopWidth, colour: style.borderTopColor }; }))');
  const [shownOutline, hiddenOutline] = JSON.parse(outlines);
  if (hiddenOutline.style !== 'solid' || hiddenOutline.width === '0px' || /, 0\)$|transparent/.test(hiddenOutline.colour) || hiddenOutline.colour === shownOutline.colour) throw new Error('a tab not shown has no outline of its own: ' + outlines);
  await until('the first shell replayed', screenHas('value-kept'));
  await until('the first shell', settled);
  await typeLine('echo "again-$VALUE"');
  await until('the first shell to keep its state', screenHas('again-kept'));
  await collect();

  // A tab is marked while a command runs in its shell, and only then.
  const runningTabs = 'JSON.stringify([...document.querySelectorAll(".terminal-tab")].map((tab) => tab.classList.contains("terminal-tab-running")))';
  await typeLine('cat');
  await until('the first tab to be marked as running', runningTabs + ' === "[true,false]"');
  if (await page.evaluate('getComputedStyle(document.querySelector(".terminal-tab-running"), "::before").width') === 'auto') throw new Error('the running mark is not drawn');
  await until('the tab to name the program', 'document.querySelector(".terminal-tab-running .terminal-tab-program")?.textContent === "cat"');
  const offCentre = await page.evaluate('(() => { const middle = (element) => { const box = element.getBoundingClientRect(); return box.top + box.height / 2; }; const tab = document.querySelector(".terminal-tab-running"); return Math.abs(middle(tab) - middle(tab.querySelector(".terminal-tab-program"))); })()');
  if (offCentre > 2) throw new Error('the program is ' + offCentre + ' pixels off the middle of its tab');
  await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'c', code: 'KeyC', modifiers: 2, windowsVirtualKeyCode: 67, nativeVirtualKeyCode: 67 });
  await page.send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'c', code: 'KeyC', modifiers: 2, windowsVirtualKeyCode: 67 });
  await until('the mark to go with the command', runningTabs + ' === "[false,false]"');

  // Output of more lines than xterm.js keeps by default comes back whole: the
  // replay holds all of it, and so must the scrollback it is written into.
  await typeLine('i=0; while [ $i -lt 3000 ]; do i=$((i+1)); echo "line-$i."; done; echo "printed-$((i))"');
  await until('the long output', screenHas('printed-3000'));
  await page.evaluate('document.querySelectorAll(".terminal-tab [role=tab]")[1].click()');
  await until('the second tab again', screenHas('second-[]'));
  await page.evaluate('document.querySelectorAll(".terminal-tab [role=tab]")[0].click()');
  await until('the long output replayed', screenHas('printed-3000'));
  // The end of a replay holds the bottom for a moment against scrolls that are not the
  // viewer's, and this one may end after the screen shows its last line; so scroll as the
  // viewer does, a wheel first, until the top is in view.
  await until('the first line of the long output in the scrollback', '(() => { document.querySelector(".terminal-viewport").dispatchEvent(new WheelEvent("wheel", { bubbles: true })); document.querySelector(".terminal-pane")?.terminalPane?.term?.scrollToTop(); return ' + screenHas('line-1.') + '; })()');

  // Recent directories offers where the shell has been; choosing one types cd, which
  // Enter then runs.
  await typeLine('mkdir -p "$HOME/dir one" "$HOME/dir two" && cd "$HOME/dir one" && echo "one-$((2+2))"');
  await until('the first cd', screenHas('one-4'));
  await typeLine('cd "$HOME/dir two" && echo "two-$((2+2))"');
  await until('the second cd', screenHas('two-4'));
  await sleep(600);
  await page.evaluate('[...document.querySelectorAll(".terminal-bar button")].find((item) => item.getAttribute("aria-label") === "Recent directories").click()');
  const dirRows = '[...document.querySelectorAll(".terminal-dirs-row .terminal-dirs-path")].map((item) => item.textContent)';
  await until('the recent directories', dirRows + '[0]?.endsWith("/dir two") && ' + dirRows + '[1]?.endsWith("/dir one")');
  // The panel asks the server whether anything runs at the prompt before it types cd, so
  // cd is typed only once it says so; typing before that would run first.
  await page.evaluate('document.querySelector(".terminal-send-note")?.replaceChildren(); document.querySelectorAll(".terminal-dirs-row")[1].click()');
  await until('cd typed', 'document.querySelector(".terminal-dirs") === null && (document.querySelector(".terminal-send-note")?.textContent || "").startsWith("Sent")');
  await typeLine(' && echo "at-$(basename "$(pwd -P)" | tr " " _)"');
  await until('the chosen directory', screenHas('at-dir_one'));

  // A project's page has tabs of its own, and starts none by itself. The state directory's
  // own shells, started on All projects above, follow them (WEB-56), the pane keeping the one
  // it showed, so the project's shell is started with its +.
  await page.evaluate('location.href = "/project/p1"');
  await until('the project page', 'location.pathname === "/project/p1" && document.querySelectorAll(".terminal-shared-tabs .terminal-tab").length === 2 && document.querySelector(".terminal-pane")?.terminalPane?.shown && document.querySelector(".terminal-status")?.hidden');
  if (await page.evaluate('document.querySelectorAll(".terminal-tabs .terminal-tab").length !== 0')) throw new Error('another page\'s tabs showed on the project page');
  await page.evaluate('document.querySelector(".terminal-add").click()');
  await until('the project\'s shell', 'document.querySelectorAll(".terminal-tabs .terminal-tab").length === 1 && document.querySelector(".terminal-tabs .terminal-tab [aria-selected=true]") !== null && document.querySelectorAll(".terminal-groups option").length === 2');
  await until('the project\'s shell to settle', settled);
  await collect();

  // A command from the page is typed and waits for Enter.
  const problem = await page.evaluate('window.sendToTerminal(\'echo "sent-$((1+1))"\').then((value) => value || "")', { awaitPromise: true });
  if (problem) throw new Error('sending a command: ' + problem);
  await until('the sent command on screen', screenHas('sent-$((1+1))'));
  await sleep(300);
  if (await page.evaluate(screenHas('sent-2'))) throw new Error('a sent command ran without Enter');
  await typeLine('');
  await until('the sent command to run', screenHas('sent-2'));
  await collect();

  // A run ID the shell prints is a link to its run page, and the shell stays.
  await typeLine('echo "' + runID.slice(0, 9) + '""' + runID.slice(9) + '"');
  const runRow = '[...document.querySelectorAll(".xterm-rows > div")].find((row) => row.textContent.trim() === ' + JSON.stringify(runID) + ')';
  await until('the printed run ID', runRow + ' !== undefined');
  const point = await page.evaluate('(() => { const box = ' + runRow + '.getBoundingClientRect(); return { x: box.left + 20, y: box.top + box.height / 2 }; })()');
  await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...point });
  await until('the run link', 'document.querySelector(".terminal-viewport")?.title.startsWith("Open this run of p1")');
  await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', ...point, button: 'left', clickCount: 1 });
  await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', ...point, button: 'left', clickCount: 1 });
  await until('the run page', 'location.pathname === "/project/p1/run/' + runID + '"');
  await until('the shell on the run page', screenHas(runID) + ' && document.querySelectorAll(".terminal-tabs .terminal-tab").length === 1');
  await page.evaluate('location.href = "/project/p1"');
  await until('the project page again', 'location.pathname === "/project/p1" && document.querySelectorAll(".terminal-tabs .terminal-tab").length === 1');
  await until('the project\'s shell to settle again', settled);
  await collect();

  // Blocks: a prompt that marks its commands (OSC 133 A, B, and D with the exit code; sh has
  // no hook before a command, so c prints C) gets a mark per command in the gutter, red for a
  // failure, green for success, and failures on the scroll bar.
  const markPrompt = "ESC=$(printf '\\033'); BEL=$(printf '\\007'); PS1=\"${ESC}]133;D;\\$?${BEL}${ESC}]133;A${BEL}\\$ ${ESC}]133;B${BEL}\"; " +
    "c() { printf '\\033]133;C\\007'; \"$@\"; }; long() { i=0; while [ $i -lt 60 ]; do i=$((i+1)); echo \"row-$i\"; done; }; echo \"marked-$((6+6))\"";
  await typeLine(markPrompt);
  await until('the marking prompt', screenHas('marked-12'));
  await sleep(300);
  const markTitles = '[...document.querySelectorAll(".terminal-block-mark")].map((mark) => mark.title)';
  const markTitled = (start) => markTitles + '.some((title) => title.startsWith(' + JSON.stringify(start) + '))';
  // One command at a time, so that none is echoed before its prompt.
  await typeLine('c false');
  await until('a mark for false', markTitled('c false\nExit 1 after'));
  await typeLine('c long');
  await until('a mark for the long output', markTitled('c long\nExit 0 after'));
  await typeLine('c true');
  await until('a mark for true', markTitled('c true\nExit 0 after'));
  const markFacts = JSON.parse(await page.evaluate('JSON.stringify([...document.querySelectorAll(".terminal-block-mark")].filter((mark) => !mark.hidden).map((mark) => {' +
    'const box = mark.getBoundingClientRect();' +
    'const screen = mark.closest(".xterm-screen").getBoundingClientRect();' +
    'return { title: mark.title, state: mark.dataset.state, colour: getComputedStyle(mark).backgroundColor, shown: mark.offsetParent !== null,' +
    ' outside: box.right <= screen.left, hit: document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2) === mark };' +
    '}))'));
  const factOf = (start) => markFacts.find((fact) => fact.title.startsWith(start));
  const failedMark = factOf('c false\n');
  const okMark = factOf('c true\n');
  if (failedMark?.state !== 'failed' || okMark?.state !== 'ok' || failedMark.colour === okMark.colour || [failedMark.colour, okMark.colour].includes('rgba(0, 0, 0, 0)')) throw new Error('the marks are not red and green: ' + JSON.stringify(markFacts));
  // The mark is in the gutter, left of the text, and takes the pointer there.
  if (!okMark.shown || !okMark.outside || !okMark.hit) throw new Error('the mark for true is not in the gutter, or not under the pointer: ' + JSON.stringify(markFacts));
  if (!(await page.evaluate('document.querySelector(".terminal-viewport-blocks .xterm-decoration-overview-ruler") !== null'))) throw new Error('no scroll bar marks for the failure');
  // Commands lists them newest first; choosing one scrolls to its prompt.
  const commandRows = '[...document.querySelectorAll(".terminal-commands .terminal-dirs-row .terminal-dirs-path")].map((item) => item.textContent)';
  await page.evaluate(barButton('Commands') + '.click()');
  await until('the commands listed', 'JSON.stringify(' + commandRows + '.slice(0, 3)) === ' + JSON.stringify(JSON.stringify(['c true', 'c long', 'c false'])));
  // xterm moves its scrollbar after the buffer, and a scroll event still to come would undo a
  // later scroll; so this waits for the scrollbar to stand where the buffer does, then a moment
  // for that event. A scrollTop read before choosing may not have caught up with the bottom yet.
  await page.evaluate('[...document.querySelectorAll(".terminal-commands .terminal-dirs-row")].find((row) => row.querySelector(".terminal-dirs-path").textContent === "c false").click()');
  const topRow = 'document.querySelector(".xterm-rows > div")?.textContent.trim()';
  const scrollbarSettled = '(() => { const term = document.querySelector(".terminal-pane").terminalPane.term; const viewport = term.element.querySelector(".xterm-viewport"); const buffer = term.buffer.active; const row = viewport.scrollHeight / buffer.length; return buffer.viewportY < buffer.baseY && Math.abs(viewport.scrollTop - buffer.viewportY * row) < row; })()';
  await until('false at the top and its scrollbar to settle', topRow + ' === "$ c false" && ' + scrollbarSettled).catch(async (error) => {
    throw new Error(error.message + '; the top row is ' + JSON.stringify(await page.evaluate(topRow)) + ', the scrollbar at ' + await page.evaluate('(() => { const term = document.querySelector(".terminal-pane").terminalPane.term; const viewport = term.element.querySelector(".xterm-viewport"); return JSON.stringify({ scrollTop: viewport.scrollTop, scrollHeight: viewport.scrollHeight, viewportY: term.buffer.active.viewportY, baseY: term.buffer.active.baseY, length: term.buffer.active.length }); })()'));
  });
  await sleep(250);
  // The chosen command's scroll is held against late scroll events (holdScroll) until the
  // viewer scrolls, so the wheel, as a viewer's, ends the hold before going to the bottom.
  await page.evaluate('document.querySelector(".terminal-viewport").dispatchEvent(new WheelEvent("wheel", { bubbles: true })); document.querySelector(".terminal-pane")?.terminalPane?.term?.scrollToBottom()');
  // A mark's menu types its command again, without Enter.
  const trueMark = '[...document.querySelectorAll(".terminal-block-mark")].find((item) => item.title.startsWith("c true\\n"))';
  const markUnderPointer = '(() => { const mark = ' + trueMark + '; if (!mark || mark.hidden) return false; const box = mark.getBoundingClientRect(); return box.width > 0 && box.height > 0 && document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2) === mark; })()';
  await until('the mark for true to be under the pointer', markUnderPointer);
  const okPoint = await page.evaluate('(() => { const box = ' + trueMark + '.getBoundingClientRect(); return { x: box.left + box.width / 2, y: box.top + box.height / 2 }; })()');
  await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', ...okPoint, button: 'left', clickCount: 1 });
  await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', ...okPoint, button: 'left', clickCount: 1 });
  const menuLabels = '[...document.querySelectorAll(".terminal-tab-menu button")].map((item) => item.textContent).join()';
  await until('the mark\'s menu', menuLabels + ' === "Copy command,Copy output,Select output,Type command again,Open transcript from here"');
  // A note left from another send would say the same.
  await page.evaluate('document.querySelector(".terminal-send-note")?.replaceChildren(); [...document.querySelectorAll(".terminal-tab-menu button")].find((item) => item.textContent === "Type command again").click()');
  await until('the command typed again', 'document.querySelector(".terminal-send-note")?.textContent === "Sent. Nothing runs until you press Enter in the terminal."');
  await typeLine(' && echo "again-$((5+5))"');
  await until('the command typed again to run', screenHas('again-10'));
  // The replay brings the blocks back, without times.
  await page.evaluate('location.href = "/project/p1"');
  await until('the blocks replayed', markTitles + '.includes("c true\\nExit 0") && document.querySelector(".terminal-viewport-blocks") !== null');
  await until('the project\'s shell to settle after the blocks', settled);
  // Pointing at a command's line shows Copy output at its right end, outside the text.
  const longRow = '[...document.querySelectorAll(".xterm-rows > div")].find((row) => row.textContent.trim() === "$ c long")';
  // Connected is not replayed: wait for the replay's last output before scrolling
  // into it, or a scroll on a loaded host can stop at the end written so far.
  await until('the replay written to its end', screenHas('again-10'));
  await page.evaluate(barButton('Commands') + '.click()');
  await until('the long command listed', commandRows + '.includes("c long")');
  await page.evaluate('[...document.querySelectorAll(".terminal-commands .terminal-dirs-row")].find((row) => row.querySelector(".terminal-dirs-path").textContent === "c long").click()');
  // On failure, say where the prompt is and where the view stopped, to tell a
  // short buffer from a wrong line.
  const scrollFacts = 'JSON.stringify((() => { const term = document.querySelector(".terminal-pane")?.terminalPane?.term; if (!term) return null; const buffer = term.buffer.active; let prompt = -1; for (let i = 0; i < buffer.length; i++) { if (buffer.getLine(i)?.translateToString(true).trim() === "$ c long") prompt = i; } return { length: buffer.length, viewportY: buffer.viewportY, baseY: buffer.baseY, rows: term.rows, prompt }; })())';
  await until('the long command at the top', topRow + ' === "$ c long"').catch(async (error) => {
    throw new Error(error.message + '; the view: ' + await page.evaluate(scrollFacts));
  });
  await until('the long command on screen', longRow + ' !== undefined');
  const longPoint = await page.evaluate('(() => { const box = ' + longRow + '.getBoundingClientRect(); return { x: box.left + 40, y: box.top + box.height / 2 }; })()');
  await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...longPoint });
  const shownCopy = '[...document.querySelectorAll(".terminal-block-copy")].find((button) => !button.hidden && button.offsetParent !== null)';
  await until('Copy output on the line pointed at', shownCopy + ' !== undefined');
  const copyFacts = JSON.parse(await page.evaluate('JSON.stringify((() => { const button = ' + shownCopy + '.getBoundingClientRect(); const row = ' + longRow + '.getBoundingClientRect(); const screen = document.querySelector(".xterm-screen").getBoundingClientRect(); return { top: button.top - row.top, right: screen.right - button.right, width: button.width, x: button.left + button.width / 2, y: button.top + button.height / 2, hit: document.elementFromPoint(button.left + button.width / 2, button.top + button.height / 2)?.className }; })())'));
  if (Math.abs(copyFacts.top) > 2 || copyFacts.right < 0 || copyFacts.right > 20 || copyFacts.width < 20 || copyFacts.hit !== 'terminal-block-copy') throw new Error('Copy output is not at the right of the line pointed at: ' + JSON.stringify(copyFacts));
  // A click copies, or says why it could not, which a headless browser may.
  await page.evaluate('document.querySelector(".terminal-send-note")?.replaceChildren()');
  await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: copyFacts.x, y: copyFacts.y });
  await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: copyFacts.x, y: copyFacts.y, button: 'left', clickCount: 1 });
  await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: copyFacts.x, y: copyFacts.y, button: 'left', clickCount: 1 });
  await until('the copy to be said', '/^(Copied the output|Copy failed)/.test(document.querySelector(".terminal-send-note")?.textContent || "")');

  // Click to move: in bash, whose line editor sh lacks, with a prompt marking where the line
  // starts, a click in the typed line puts the cursor there.
  await typeLine("bash --norc --noprofile -i");
  await sleep(500);
  await typeLine("PS1=$(printf '\\[\\033]133;A\\007\\]>> \\[\\033]133;B\\007\\]'); echo \"bash-$((3+4))\"");
  await until('bash with a marking prompt', screenHas('bash-7'));
  await sleep(300);
  await page.evaluate('document.querySelectorAll(".xterm-helper-textarea")[0].focus()');
  await page.send('Input.insertText', { text: 'echo $((40+2))x' });
  const typedRow = '[...document.querySelectorAll(".xterm-rows > div")].find((row) => row.textContent.trim() === ">> echo $((40+2))x")';
  await until('the typed line', typedRow + ' !== undefined');
  // The cell of "$", after ">> echo ": the eighth.
  const linePoint = await page.evaluate('(() => { const row = ' + typedRow + '.getBoundingClientRect(); const screen = document.querySelector(".xterm-screen").getBoundingClientRect(); const cols = document.querySelector(".terminal-pane").terminalPane.term.cols; const cell = screen.width / cols; return { x: screen.left + cell * 8.5, y: row.top + row.height / 2 }; })()');
  await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...linePoint });
  await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', ...linePoint, button: 'left', clickCount: 1 });
  await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', ...linePoint, button: 'left', clickCount: 1 });
  await sleep(300);
  await page.evaluate('document.querySelectorAll(".xterm-helper-textarea")[0].focus()');
  await typeLine('X');
  await until('X typed where the line was clicked', screenHas('X42x')).catch(async (error) => {
    throw new Error(error.message + '; the rows end ' + JSON.stringify(await page.evaluate('[...document.querySelectorAll(".xterm-rows > div")].map((row) => row.textContent.trim()).filter(Boolean).slice(-4)')));
  });
  // Cut from the right-click menu: a selected part of the typed line is copied and taken out
  // of what runs. A copy the browser refuses cuts nothing, and the line runs whole.
  try {
    const { targetInfo } = await page.send('Target.getTargetInfo');
    await cdp.send('Browser.grantPermissions', { origin: base, browserContextId: targetInfo.browserContextId, permissions: ['clipboardReadWrite', 'clipboardSanitizedWrite'] });
  } catch {}
  await page.evaluate('document.querySelectorAll(".xterm-helper-textarea")[0].focus()');
  await page.send('Input.insertText', { text: 'echo A$((2*3))DROPZ' });
  const cutRow = '[...document.querySelectorAll(".xterm-rows > div")].find((row) => row.textContent.trim() === ">> echo A$((2*3))DROPZ")';
  await until('the line to cut from', cutRow + ' !== undefined');
  // "DROP" is cells 17 to 20, after ">> echo A$((2*3))".
  const selected = await page.evaluate('(() => { const term = document.querySelector(".terminal-pane").terminalPane.term; const buffer = term.buffer.active; term.select(17, buffer.baseY + buffer.cursorY, 4); return term.getSelection(); })()');
  if (selected !== 'DROP') throw new Error('selected ' + JSON.stringify(selected) + ', not DROP');
  // On the selection itself: on macOS a right click elsewhere selects the word under it first
  // (xterm.js's rightClickSelectsWord), as the Mac's own text does.
  const cutPoint = await page.evaluate('(() => { const box = ' + cutRow + '.getBoundingClientRect(); const screen = document.querySelector(".xterm-screen").getBoundingClientRect(); const cell = screen.width / document.querySelector(".terminal-pane").terminalPane.term.cols; return { x: screen.left + cell * 18.5, y: box.top + box.height / 2 }; })()');
  await page.evaluate('document.querySelector(".terminal-send-note")?.replaceChildren()');
  await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...cutPoint });
  await page.send('Input.dispatchMouseEvent', { type: 'mousePressed', ...cutPoint, button: 'right', clickCount: 1 });
  await page.send('Input.dispatchMouseEvent', { type: 'mouseReleased', ...cutPoint, button: 'right', clickCount: 1 });
  const terminalMenu = '[...document.querySelectorAll(".terminal-tab-menu button")].map((item) => item.textContent + (item.disabled ? "-" : "+")).join()';
  await until('the right-click menu with Cut', terminalMenu + '.startsWith("Cut+,Copy+,Paste+,Select all+")').catch(async (error) => {
    throw new Error(error.message + '; the menu is ' + JSON.stringify(await page.evaluate(terminalMenu)));
  });
  await page.evaluate('[...document.querySelectorAll(".terminal-tab-menu button")].find((item) => item.textContent === "Cut").click()');
  await until('the cut to be said', '/^(Cut the selection|Copy failed)/.test(document.querySelector(".terminal-send-note")?.textContent || "")');
  const cutSaid = await page.evaluate('document.querySelector(".terminal-send-note").textContent');
  await sleep(300);
  await typeLine('');
  if (cutSaid === 'Cut the selection') await until('the line run without what was cut', screenHas('A6Z'));
  else await until('the line run whole after a refused copy', screenHas('A6DROPZ'));
  await typeLine('exit');
  await sleep(500);
  await collect();
  await collect();

  // A dialog fits above the panel, whatever its usual height.
  const fits = await page.evaluate('(() => {' +
    'window.showPath("/p");' +
    'const dialog = document.querySelector(".output-panel");' +
    'dialog.classList.remove("compact");' +
    'const box = dialog.getBoundingClientRect();' +
    'const terminal = document.getElementById("terminal-panel").getBoundingClientRect();' +
    'window.closeOutputModal();' +
    'return box.top >= 0 && box.bottom <= terminal.top;' +
    '})()');
  if (!fits) throw new Error('a dialog does not fit above the panel');
  await collect();

  // The panel lies flat along the bottom of the window, not as a card like the page's sections.
  const flat = await page.evaluate('(() => {' +
    'const panel = document.getElementById("terminal-panel");' +
    'const style = getComputedStyle(panel);' +
    'return { bottom: panel.getBoundingClientRect().bottom, innerHeight, padding: style.padding, radius: style.borderRadius };' +
    '})()');
  if (flat.bottom !== flat.innerHeight || flat.padding !== '0px' || flat.radius !== '0px') throw new Error('the panel is not flat along the bottom: ' + JSON.stringify(flat));

  // Maximized, the panel takes the whole window, over the top bar, and gives it back.
  const covers = '(() => {' +
    'const box = document.getElementById("terminal-panel").getBoundingClientRect();' +
    'const top = document.elementFromPoint(innerWidth / 2, 2);' +
    'return box.top === 0 && box.bottom === innerHeight && top.closest("#terminal-panel") !== null;' +
    '})()';
  if (await page.evaluate(covers)) throw new Error('the panel covered the page before it was maximized');
  await page.evaluate('[...document.querySelectorAll(".terminal-bar button")].find((item) => item.getAttribute("aria-label") === "Maximize").click()');
  // Says what it found, since nothing but CI runs this.
  const measured = 'JSON.stringify((() => {' +
    'const box = document.getElementById("terminal-panel").getBoundingClientRect();' +
    'const top = document.elementFromPoint(innerWidth / 2, 2);' +
    'return { classes: document.documentElement.className, panelTop: box.top, panelBottom: box.bottom, innerHeight, atTop: top && (top.id || top.className || top.tagName) };' +
    '})())';
  await until('the panel to cover the window', covers).catch(async (error) => {
    throw new Error(error.message + '; measured ' + (await page.evaluate(measured)));
  });
  await page.evaluate('[...document.querySelectorAll(".terminal-bar button")].find((item) => item.getAttribute("aria-label") === "Restore").click()');
  await until('the panel to give the window back', '!' + covers);
  await collect();

  // The Settings menu's copy and send buttons beside the path of this rotari show their pictures.
  // Check for updates, below them, is text and is not counted.
  await page.evaluate('document.getElementById("settings-button").click()');
  const aboutIcons = JSON.parse(await page.evaluate('JSON.stringify([...document.querySelectorAll(".settings-about-path button")].map((button) => { const icon = button.querySelector("svg").getBoundingClientRect(); return [button.getAttribute("aria-label"), Math.round(icon.width), Math.round(icon.height)]; }))'));
  if (aboutIcons.length !== 2 || aboutIcons.some(([, width, height]) => width < 10 || height < 10)) throw new Error('the Settings menu\'s path buttons show no picture: ' + JSON.stringify(aboutIcons));
  await page.evaluate('document.getElementById("settings-button").click()');

  // Split shows two shells side by side, each typed into and sized on its own.
  const paneHas = (index, text) => 'document.querySelectorAll(".terminal-pane")[' + index + ']?.querySelector(".xterm-rows")?.textContent.includes(' + JSON.stringify(text) + ')';
  const bothSettled = '[...document.querySelectorAll(".terminal-status")].every((item) => item.hidden)';
  // The splits are pictures with no frame, in the middle of their buttons and of the bar.
  const icons = await page.evaluate('JSON.stringify(["Split right", "Split down"].map((label) => {' +
    'const button = document.querySelector(".terminal-bar button[aria-label=\\"" + label + "\\"]");' +
    'const box = button.getBoundingClientRect();' +
    'const icon = button.querySelector("svg").getBoundingClientRect();' +
    'const bar = document.querySelector(".terminal-bar").getBoundingClientRect();' +
    'const style = getComputedStyle(button);' +
    'return { border: style.borderTopWidth, off: Math.abs(box.top + box.height / 2 - icon.top - icon.height / 2), offBar: Math.abs(bar.top + bar.height / 2 - icon.top - icon.height / 2), hit: document.elementFromPoint(icon.left + icon.width / 2, icon.top + icon.height / 2) === button, title: button.title };' +
    '}))');
  for (const icon of JSON.parse(icons)) {
    if (icon.border !== '0px' || icon.off > 1 || icon.offBar > 2) throw new Error('a split icon is framed or off center: ' + icons);
    // The pointer over the picture is over the button, whose title says what it does.
    if (!icon.hit || !icon.title) throw new Error('a split icon\'s picture hides its button\'s title: ' + icons);
  }
  await page.evaluate(barButton('Split right') + '.click()');
  // It shows a shell in no pane: here one of the state directory's own, shown beside the
  // project's tabs (WEB-56).
  await until('a second pane', 'document.querySelectorAll(".xterm-helper-textarea").length === 2 && [...document.querySelectorAll(".terminal-pane")].every((pane) => pane.terminalPane?.shown)');
  await until('both panes to settle', bothSettled);
  await typeLine('echo "left-$((1+1))"', 0);
  await until('the first pane to run a command', paneHas(0, 'left-2'));
  await typeLine('echo "right-$((2+2))"', 1);
  await until('the second pane to run a command', paneHas(1, 'right-4'));
  if (await page.evaluate(paneHas(0, 'right-4'))) throw new Error('the second pane\'s output reached the first');
  // Measured, since the layout is what this is for. Says what it found, as nothing but CI runs this.
  const layout = 'JSON.stringify((() => {' +
    'const box = document.querySelector(".terminal-panes").getBoundingClientRect();' +
    'const [first, second] = [...document.querySelectorAll(".terminal-pane")].map((pane) => pane.getBoundingClientRect());' +
    'const [left, right] = [...document.querySelectorAll(".terminal-pane .xterm-screen")].map((item) => item.getBoundingClientRect().width);' +
    'return { box: [box.left, box.right, box.width], first: [first.left, first.right, first.width], second: [second.left, second.right, second.width], left, right };' +
    '})())';
  const sides = 'document.querySelectorAll(".terminal-pane .xterm-screen").length === 2 && (() => {' +
    'const box = document.querySelector(".terminal-panes").getBoundingClientRect();' +
    'const [first, second] = [...document.querySelectorAll(".terminal-pane")].map((pane) => pane.getBoundingClientRect());' +
    'const [left, right] = [...document.querySelectorAll(".terminal-pane .xterm-screen")].map((item) => item.getBoundingClientRect().width);' +
    'return Math.abs(first.left - box.left) <= 1 && Math.abs(second.right - box.right) <= 1 && first.right <= second.left + 1 && second.left - first.right <= 8 &&' +
    ' Math.abs(first.width - second.width) <= 2 &&' +
    ' left <= first.width && right <= second.width && left > first.width - 60 && right > second.width - 60;' +
    '})()';
  await until('the panes to share the panel', sides).catch(async (error) => {
    throw new Error(error.message + '; measured ' + (await page.evaluate(layout)));
  });
  // The handle moves the share, and each terminal fits it.
  const narrower = await page.evaluate('document.querySelectorAll(".terminal-pane .xterm-screen")[0].getBoundingClientRect().width');
  await page.evaluate('for (let press = 0; press < 3; press++) document.querySelector(".terminal-split-handle").dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true }))');
  await until('the first terminal to take its larger share', 'document.querySelectorAll(".terminal-pane .xterm-screen")[0].getBoundingClientRect().width > ' + (narrower + 60));
  await collect();

  // Following a link finds both, each with its own shell.
  await page.evaluate('location.href = "/project/p1"');
  await until('both panes on the next page', 'document.querySelectorAll(".xterm-helper-textarea").length === 2');
  await until('the first pane replayed', paneHas(0, 'left-2'));
  await until('the second pane replayed', paneHas(1, 'right-4'));
  await until('both panes to settle again', bothSettled);
  await collect();

  // A row under the right-hand pane, then a column beside it: four panes, as columns of rows.
  // The Explorer, open by default, closes first: beside it, half of the narrower column is
  // under the smallest pane, and the split would be refused for want of room.
  const paneCount = (count) => 'document.querySelectorAll(".xterm-helper-textarea").length === ' + count;
  await page.evaluate(barButton('Explorer') + '.click()');
  await until('the Explorer to close', 'document.querySelector(".terminal-explorer")?.hidden === true && ' + barButton('Explorer') + '.getAttribute("aria-pressed") === "false"');
  await page.evaluate('document.querySelectorAll(".xterm-helper-textarea")[1].focus()');
  await page.evaluate(barButton('Split down') + '.click()');
  await until('a third pane', paneCount(3));
  await until('three panes to settle', bothSettled);
  await page.evaluate(barButton('Split right') + '.click()');
  await until('a fourth pane', paneCount(4));
  await until('four panes to settle', bothSettled);
  await typeLine('echo "third-$((3+3))"', 2);
  await until('the third pane to run a command', paneHas(2, 'third-6'));
  await typeLine('echo "fourth-$((4+4))"', 3);
  await until('the fourth pane to run a command', paneHas(3, 'fourth-8'));
  const fourBoxes = 'JSON.stringify((() => {' +
    'const box = document.querySelector(".terminal-panes").getBoundingClientRect();' +
    'return { box: [box.left, box.top, box.width, box.height], panes: [...document.querySelectorAll(".terminal-pane")].map((pane) => {' +
    'const item = pane.getBoundingClientRect();' +
    'const screen = pane.querySelector(".xterm-screen").getBoundingClientRect();' +
    'return { left: item.left, top: item.top, right: item.right, bottom: item.bottom, screen: [screen.width, screen.height] };' +
    '}) };' +
    '})())';
  const checkFour = async () => {
    const { box, panes } = JSON.parse(await page.evaluate(fourBoxes));
    const area = panes.reduce((sum, item) => sum + (item.right - item.left) * (item.bottom - item.top), 0);
    // Handles take the rest, so most of the room is in the panes.
    if (area > box[2] * box[3] + 1 || area < box[2] * box[3] * 0.9) throw new Error('four panes take the wrong room: ' + JSON.stringify({ box, panes }));
    panes.forEach((one, i) => panes.slice(i + 1).forEach((other) => {
      const apart = one.right <= other.left + 1 || other.right <= one.left + 1 || one.bottom <= other.top + 1 || other.bottom <= one.top + 1;
      if (!apart) throw new Error('panes overlap: ' + JSON.stringify({ box, panes }));
    }));
    for (const item of panes) {
      if (item.screen[0] > item.right - item.left || item.screen[1] > item.bottom - item.top || item.screen[0] < (item.right - item.left) - 60) throw new Error('a terminal does not fit its pane: ' + JSON.stringify({ box, panes }));
    }
  };
  await sleep(300);
  await checkFour();
  await collect();

  // Following a link finds all four.
  await page.evaluate('location.href = "/project/p1"');
  await until('four panes on the next page', paneCount(4));
  await until('the fourth pane replayed', paneHas(3, 'fourth-8'));
  await until('the third pane replayed', paneHas(2, 'third-6'));
  await until('four panes to settle again', bothSettled);
  await sleep(300);
  await checkFour();
  await collect();

  // Closing panes leaves their shells, with their tabs.
  const tabCount = await page.evaluate('document.querySelectorAll(".terminal-tab").length');
  for (const left of [3, 2, 1]) {
    await page.evaluate(barButton('Close pane') + '.click()');
    await until(left + ' panes', 'document.querySelectorAll(".terminal-pane").length === ' + left + ' && ' + paneCount(left));
  }
  if (await page.evaluate('document.querySelectorAll(".terminal-tab").length !== ' + tabCount)) throw new Error('closing a pane ended its shell');
  await collect();

  // Down either side, the panel has the window's height, and the page, its top bar, and a dialog lie clear of it.
  const choosePlace = (label) => page.evaluate(barButton('Panel position') + '.click(); [...document.querySelectorAll(".terminal-tab-menu button")].find((item) => item.textContent === ' + JSON.stringify(label) + ').click()');
  const sideFacts = 'JSON.stringify((() => {' +
    'const panel = document.getElementById("terminal-panel").getBoundingClientRect();' +
    'const content = document.querySelector(".content").getBoundingClientRect();' +
    'const topbar = document.querySelector(".content > .topbar").getBoundingClientRect();' +
    'const sidebar = document.querySelector(".sidebar").getBoundingClientRect();' +
    'const screen = document.querySelector(".terminal-pane .xterm-screen").getBoundingClientRect();' +
    'const pane = document.querySelector(".terminal-pane").getBoundingClientRect();' +
    'window.showPath("/p");' +
    'const dialog = document.querySelector(".output-panel").getBoundingClientRect();' +
    'window.closeOutputModal();' +
    'return { panel: [panel.left, panel.top, panel.right, panel.bottom], content: [content.left, content.right], topbar: [topbar.left, topbar.right], sidebar: [sidebar.left, sidebar.right], dialog: [dialog.left, dialog.right], screen: screen.width, pane: pane.width, innerWidth, innerHeight };' +
    '})())';
  const checkSide = async (where, deadline = Date.now() + 10000) => {
    const facts = JSON.parse(await page.evaluate(sideFacts));
    const { panel, content, topbar, sidebar, dialog, screen, pane } = facts;
    const fail = (what) => { throw new Error('at the ' + where + ', ' + what + ': ' + JSON.stringify(facts)); };
    if (panel[1] !== 0 || panel[3] !== facts.innerHeight) fail('the panel does not have the window\'s height');
    if (Math.abs(panel[2] - panel[0] - 480) > 1) fail('the panel is not its usual width');
    if (where === 'right') {
      if (panel[2] !== facts.innerWidth) fail('the panel is not at the edge');
      if (content[1] > panel[0] + 1 || topbar[1] > panel[0] + 1 || dialog[1] > panel[0] + 1) fail('the page is under the panel');
    } else {
      if (panel[0] !== 0) fail('the panel is not at the edge');
      if (sidebar[0] < panel[2] - 1 || content[0] < panel[2] - 1 || topbar[0] < panel[2] - 1 || dialog[0] < panel[2] - 1) fail('the page is under the panel');
    }
    // A slow page draws the terminal's new width some frames after the panel's.
    if (screen <= pane && screen >= pane - 60) return;
    if (Date.now() > deadline) fail('the terminal does not fit its pane');
    await sleep(100);
    await checkSide(where, deadline);
  };
  for (const [label, where] of [['Right', 'right'], ['Left', 'left']]) {
    await choosePlace(label);
    await until('the panel at the ' + where, 'document.documentElement.dataset.terminalPlace === ' + JSON.stringify(where));
    await sleep(300);
    await checkSide(where);
    await collect();
  }
  // As wide as it goes, in a window as narrow as allows a side, nothing in the top bar runs under the panel.
  const topbarClear = 'JSON.stringify((() => {' +
    'const panel = document.getElementById("terminal-panel").getBoundingClientRect();' +
    'const items = [...document.querySelectorAll(".content > .topbar button, .content > .topbar .crumbs")].filter((item) => item.getClientRects().length).map((item) => item.getBoundingClientRect());' +
    'return { panel: [panel.left, panel.right], furthest: Math.max(...items.map((item) => item.right)), nearest: Math.min(...items.map((item) => item.left)), scroll: document.documentElement.scrollWidth, innerWidth };' +
    '})())';
  const growPanel = 'for (let press = 0; press < 80; press++) document.querySelector(".terminal-resizer").dispatchEvent(new KeyboardEvent("keydown", { key: document.documentElement.dataset.terminalPlace === "right" ? "ArrowLeft" : "ArrowRight", bubbles: true }))';
  for (const [label, where] of [['Right', 'right'], ['Left', 'left']]) {
    for (const width of [1280, 1000]) {
      await page.send('Emulation.setDeviceMetricsOverride', { width, height: 900, deviceScaleFactor: 1, mobile: false });
      await choosePlace(label);
      await until('the panel at the ' + where + ' in ' + width, 'document.documentElement.dataset.terminalPlace === ' + JSON.stringify(where) + ' && innerWidth === ' + width);
      await page.evaluate(growPanel);
      await sleep(200);
      const facts = JSON.parse(await page.evaluate(topbarClear));
      const clear = where === 'right' ? facts.furthest <= facts.panel[0] + 1 : facts.nearest >= facts.panel[1] - 1;
      if (!clear || facts.scroll > facts.innerWidth + 1) throw new Error('at the ' + where + ' in ' + width + ', the top bar runs under the panel or the page scrolls sideways: ' + JSON.stringify(facts));
    }
  }
  await page.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  await page.evaluate('localStorage.removeItem("rotari-terminal-width"); document.documentElement.style.removeProperty("--terminal-saved-width")');
  await choosePlace('Left');
  await until('the panel at the left again', 'document.documentElement.dataset.terminalPlace === "left"');

  // It stays there with the next page, and keeps the shell.
  await page.evaluate('location.href = "/project/p1"');
  await until('the next page with the panel at the left', 'document.documentElement.dataset.terminalPlace === "left" && document.querySelector(".xterm-helper-textarea") !== null');
  await until('the shell at the left to settle', bothSettled);
  await sleep(300);
  await checkSide('left');
  // A narrow window has it at the bottom, and a wider one gives it back.
  await page.send('Emulation.setDeviceMetricsOverride', { width: 900, height: 900, deviceScaleFactor: 1, mobile: false });
  await until('the panel at the bottom of a narrow window', 'document.documentElement.dataset.terminalPlace === undefined && document.getElementById("terminal-panel").getBoundingClientRect().top > 0');
  await page.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  await until('the panel back at the left', 'document.documentElement.dataset.terminalPlace === "left"');
  await choosePlace('Bottom');
  await until('the panel at the bottom', 'document.documentElement.dataset.terminalPlace === undefined');
  // Its height stays where it is put, though the sidebar's follows it and is watched.
  const panelHeight = 'document.getElementById("terminal-panel").getBoundingClientRect().height';
  const heightBefore = await page.evaluate(panelHeight);
  await page.evaluate('document.querySelector(".terminal-resizer").dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowUp", bubbles: true }))');
  await sleep(300);
  const heightAfter = await page.evaluate(panelHeight);
  if (Math.abs(heightAfter - heightBefore - 24) > 1) throw new Error('the panel did not keep its height: ' + heightBefore + ' then ' + heightAfter);
  await collect();

  // In a window of its own, the panel takes the page's shell, what the page sends reaches it
  // there, and closing the window puts the panel back on the same shell.
  await page.evaluate('window.__popups = []; const opening = window.open; window.open = (...args) => { const opened = opening.apply(window, args); window.__popups.push(opened); return opened; }; true');
  await page.evaluate(barButton('Panel position') + '.click()');
  // A browser opens a window only from a click.
  await page.send('Runtime.evaluate', { expression: '[...document.querySelectorAll(".terminal-tab-menu button")].find((item) => item.textContent === "Window").click()', userGesture: true });
  await until('the panel to leave the page', '!document.documentElement.classList.contains("terminal-open") && window.__popups.length === 1 && !window.__popups[0].closed');
  const inPopup = (expression) => '(() => { const doc = window.__popups[0].document; return ' + expression + '; })()';
  await until('the terminal in its window', inPopup('doc.documentElement.hasAttribute("data-terminal-window") && doc.querySelector(".xterm-rows") !== null && doc.querySelector(".terminal-pane-status").hidden'));
  if (await page.evaluate(inPopup('doc.querySelector(".terminal-resizer") !== null'))) throw new Error('the window has a resizer');
  const popupProblem = await page.evaluate('window.sendToTerminal("echo popped-$((2+3))").then((value) => value || "")');
  if (popupProblem) throw new Error('sending to the window: ' + popupProblem);
  await until('the sent line in the window', inPopup('doc.querySelector(".xterm-rows").textContent.includes("popped-$((2+3))")'));
  if (await page.evaluate('[...document.querySelectorAll(".terminal-pane-status")].some((status) => /Another tab/.test(status.textContent))')) throw new Error('the page said another tab took its shell');
  await page.evaluate('window.__popups[0].close(); true');
  await until('the panel back in the page', 'document.documentElement.classList.contains("terminal-open") && !document.getElementById("terminal-panel").hidden');
  // The pane can still be scrolled up from the command-block checks above.
  await until('the same shell in the page', '(() => { document.querySelector(".terminal-pane")?.terminalPane?.term?.scrollToBottom(); return ' + screenHas('popped-$((2+3))') + '; })()');
  await collect();

  // A narrow bar wraps: nothing in it is drawn over anything else or past its edge.
  const barFaults = 'JSON.stringify((() => { const bar = document.querySelector(".terminal-bar"); const edge = bar.getBoundingClientRect().right; const items = [...bar.querySelectorAll(":scope button:not(.terminal-tab button), select, .terminal-title, .terminal-own-label, .terminal-tab-divider, .terminal-tabs, .terminal-shared-tabs")].map((item) => ({ name: item.getAttribute("aria-label") || item.className || item.textContent, box: item.getBoundingClientRect() })).filter(({ box }) => box.width > 0); const faults = items.filter(({ box }) => box.right > edge + 1).map(({ name }) => name + " is past the edge"); items.forEach((a, index) => items.slice(index + 1).forEach((b) => { if (Math.min(a.box.right, b.box.right) - Math.max(a.box.left, b.box.left) > 1 && Math.min(a.box.bottom, b.box.bottom) - Math.max(a.box.top, b.box.top) > 1) faults.push(a.name + " overlaps " + b.name); })); const tabs = document.querySelector(".terminal-tabs"); if (tabs.childElementCount && tabs.clientWidth < 20) faults.push("the tabs are " + tabs.clientWidth + " wide"); return faults; })())';
  for (const width of [1000, 800, 600, 420]) {
    await page.send('Emulation.setDeviceMetricsOverride', { width, height: 900, deviceScaleFactor: 1, mobile: false });
    await sleep(300);
    const faults = JSON.parse(await page.evaluate(barFaults));
    if (faults.length) throw new Error('the bar at ' + width + ' pixels wide: ' + faults.join('; '));
  }
  await page.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  await sleep(300);

  // All shells shows a card for each shell in the page's dialog, as a log is, saying where
  // it is now, and choosing one closes it.
  // The send above typed its line without Enter; run it first, so that cd starts a line of its own.
  await typeLine('');
  await typeLine('cd / && echo "rooted-$((3+4))"');
  await until('the shell to move', screenHas('rooted-7'));
  await page.evaluate(barButton('All shells') + '.click()');
  const cardDirs = '[...document.querySelectorAll(".terminal-overview-card .terminal-overview-dir")].map((item) => item.textContent)';
  await until('the cards to say where their shells are', cardDirs + '.length > 0 && ' + cardDirs + '.every((text) => text !== "\u2026")');
  const dirs = JSON.parse(await page.evaluate('JSON.stringify(' + cardDirs + ')'));
  if (!dirs.includes('/') || dirs.some((text) => text.startsWith('started in'))) throw new Error('the cards say ' + JSON.stringify(dirs));
  // Over the page and inside the window, with the panel's room left to it, as a log is.
  const placed = JSON.parse(await page.evaluate('JSON.stringify((() => { const box = document.querySelector(".terminal-overview").getBoundingClientRect(); const panel = document.getElementById("terminal-panel").getBoundingClientRect(); return { box: [box.left, box.top, box.right, box.bottom], panelTop: panel.top, width: innerWidth, height: innerHeight, top: document.elementFromPoint((box.left + box.right) / 2, box.top + 8)?.closest(".terminal-overview") !== null }; })())'));
  if (!placed.top || placed.box[0] < 0 || placed.box[1] < 0 || placed.box[2] > placed.width || placed.box[3] > placed.panelTop + 1) throw new Error('the overview is not over the page above the panel: ' + JSON.stringify(placed));
  await page.evaluate('document.querySelector(".terminal-overview-current").click()');
  await until('the overview to close on a choice', 'document.querySelector(".terminal-overview") === null');
  await collect();
  // On the Recent jobs page, whose styles are not the application page's, it is a dialog
  // over the page too, not a block under the jobs. Open it while the initial place is
  // still loading, and return its list before the newer startup list.
  await page.evaluate('sessionStorage.setItem("rotari-test-hold-lists", "1"); location.href = "/jobs/"');
  await until('the panel on Recent jobs', 'location.pathname === "/jobs/" && document.querySelector(".terminal-bar") !== null && document.querySelector(".xterm-rows") !== null && typeof window.__terminalRace?.here === "function"');
  await page.evaluate(barButton('All shells') + '.click()');
  await until('the overview list request', 'window.__terminalRace.lists.length === 1');
  await page.evaluate('window.__terminalRace.here()');
  await until('the newer startup list request', 'window.__terminalRace.lists.length === 2');
  await page.evaluate('window.__terminalRace.lists[0]()');
  await sleep(200);
  if (!(await page.evaluate('document.querySelector(".terminal-overview-body")?.textContent.includes("Listing the shells")'))) throw new Error('an older list decided the overview before the startup list answered');
  await page.evaluate('window.__terminalRace.lists[1]()');
  await until('the overview on Recent jobs', 'document.querySelector(".terminal-overview-card") !== null');
  const jobsDialog = JSON.parse(await page.evaluate('JSON.stringify((() => { const dialog = document.querySelector(".terminal-overview-modal"); const box = document.querySelector(".terminal-overview").getBoundingClientRect(); return { position: getComputedStyle(dialog).position, top: box.top, bottom: box.bottom, height: innerHeight }; })())'));
  if (jobsDialog.position !== 'fixed' || jobsDialog.top < 0 || jobsDialog.bottom > jobsDialog.height) throw new Error('the overview on Recent jobs is not a dialog in view: ' + JSON.stringify(jobsDialog));
  await page.evaluate('document.activeElement.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }))');
  await until('the overview to close on Recent jobs', 'document.querySelector(".terminal-overview") === null');
  await collect();
}).catch((error) => { failure = error.stack || String(error); });
await close();
console.log(JSON.stringify({ failure, violations: [...violations] }));
process.exit(0);
`

// TestTerminalPanelInBrowser uses the real xterm.js in Chrome, signed in as a browser
// is: opening the panel, typing, following a link with the shell still there, a run ID
// it prints followed to its run page, blocks from a prompt that marks its commands, a click
// moving the cursor in a typed line, Cut from the right-click menu, a second tab, and up to
// four panes.
func TestTerminalPanelInBrowser(t *testing.T) {
	covers(t, "WEB-33", "WEB-48", "WEB-50", "WEB-51")
	chrome := browserForTests(t)
	node, err := exec.LookPath("node")
	if err != nil || exec.Command(node, "-e", `if (typeof WebSocket !== "function") process.exit(1)`).Run() != nil {
		if os.Getenv("ROTARI_REQUIRE_BROWSER_TESTS") != "" {
			t.Fatal("the browser check needs Node 22 or later")
		}
		t.Skip("the browser check needs Node 22 or later")
	}
	helper, err := filepath.Abs(filepath.Join("..", "..", "scripts", "web-browser.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	base := support.NewEnv(t)
	run := base.CreateFinishedRun()
	e := base.WithVar("ROTARI_WEB_AUTH_TOKEN", launchToken).WithVar("SHELL", "/bin/sh").WithVar("HOME", base.Root)
	live := e.StartWeb("--allow-terminal")
	input, err := json.Marshal(map[string]string{"chrome": chrome, "base": live, "token": launchToken, "runID": run.RunID})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", terminalPanelBrowserCheck, helper, path).CombinedOutput()
	if err != nil {
		t.Fatalf("browser check: %v\n%s", err, output)
	}
	var result struct {
		Failure    string   `json:"failure"`
		Violations []string `json:"violations"`
	}
	if err := json.Unmarshal(output, &result); err != nil {
		t.Fatalf("browser check output: %v\n%s", err, output)
	}
	if result.Failure != "" {
		t.Error(result.Failure)
	}
	for _, violation := range result.Violations {
		t.Errorf("policy violation: %s", violation)
	}
}
