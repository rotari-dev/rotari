package web

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

const terminalWheelBrowserCheck = `
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
await withPage(cdp, base + '/_auth/login?next=/activity', { width: 1280, height: 900, settleMs: 200 }, async (page) => {
  const rows = '[...document.querySelectorAll(".xterm-rows > div")].map((row) => row.textContent.trimEnd())';
  const until = async (what, expression) => {
    for (const deadline = Date.now() + 30000; Date.now() < deadline; await sleep(100)) {
      try { if (await page.evaluate(expression)) return; } catch {}
    }
    throw new Error('timed out waiting for ' + what + '; the terminal shows: ' + await page.evaluate('JSON.stringify(' + rows + ')').catch(() => '(not available)'));
  };
  const typeLine = async (line) => {
    await page.evaluate('document.querySelector(".xterm-helper-textarea").focus()');
    await page.send('Input.insertText', { text: line });
    const enter = { key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, nativeVirtualKeyCode: 13, text: '\r', unmodifiedText: '\r' };
    await page.send('Input.dispatchKeyEvent', { type: 'keyDown', ...enter });
    await page.send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13 });
  };
  const barButton = (text) => '[...document.querySelectorAll(".terminal-bar button")].find((item) => item.textContent === ' + JSON.stringify(text) + ' || item.getAttribute("aria-label") === ' + JSON.stringify(text) + ')';
  const term = 'document.querySelector(".terminal-pane").terminalPane.term';
  const top = term + '.buffer.active.viewportY';
  const bottom = term + '.buffer.active.baseY';
  // wheel turns the mouse wheel by deltaY pixels over the middle of what selector finds,
  // as a viewer does, and gives the page time to scroll if it is going to.
  const wheel = async (selector, deltaY) => {
    const point = await page.evaluate('(() => { const box = document.querySelector(' + JSON.stringify(selector) + ').getBoundingClientRect(); return { x: Math.round(box.left + box.width / 2), y: Math.round(box.top + box.height / 2) }; })()');
    await page.send('Input.dispatchMouseEvent', { type: 'mouseWheel', deltaX: 0, deltaY, ...point });
    await sleep(600);
  };
  // pageStays says when the page behind the panel has moved, and puts it back.
  const pageAt = 2000;
  const pageStays = async (what) => {
    const now = await page.evaluate('scrollY');
    if (now !== pageAt) {
      failures.push(what + ' scrolled the page from ' + pageAt + ' to ' + now);
      await page.evaluate('scrollTo(0, ' + pageAt + ')');
    }
  };

  await until('sign-in', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + JSON.stringify(token) + '; document.querySelector("form").submit()');
  await until('the page', 'location.pathname === "/activity" && document.getElementById("terminal-button") !== null');
  await page.evaluate('document.getElementById("terminal-button").click()');
  await until('the shell', 'document.querySelector(".terminal-status")?.hidden === true && document.querySelector(".xterm-helper-textarea") !== null');
  await typeLine('seq 1001 1200');
  await until('the output', rows + '.includes("1200")');
  await until('the block to end', 'document.querySelector(".terminal-pane").terminalPane.blocks.some((block) => block.ended && block.command() === "seq 1001 1200")');
  // A page long enough to scroll either way behind the panel.
  await page.evaluate('document.body.append(Object.assign(document.createElement("div"), { style: "height: 8000px" })); scrollTo(0, ' + pageAt + ')');
  await until('the page to scroll', 'scrollY === ' + pageAt);

  // At the bottom, a wheel down has nothing to scroll in the terminal.
  await until('the view at the bottom', top + ' === ' + bottom);
  await wheel('.terminal-pane .xterm-screen', 400);
  await pageStays('a wheel down at the bottom of the terminal');

  // Within the output, the terminal scrolls.
  await wheel('.terminal-pane .xterm-screen', -300);
  await until('the terminal to scroll up', top + ' < ' + bottom);
  await pageStays('a wheel up within the terminal');

  // Over the line that keeps the command in sight, the terminal under it scrolls.
  await until('the sticky line', 'document.querySelector(".terminal-sticky")?.hidden === false');
  const before = await page.evaluate(top);
  await wheel('.terminal-sticky', -100);
  if (await page.evaluate(top + ' >= ' + before)) failures.push('a wheel over the sticky line did not scroll the terminal');
  await pageStays('a wheel up over the sticky line');

  // So do a command's buttons over its output, once its prompt is above the view.
  // Wheel distances vary by platform: the previous wheel may already have
  // brought the prompt back into view, where floating buttons do not appear.
  const outputStart = await page.evaluate('document.querySelector(".terminal-pane").terminalPane.blocks.find((item) => item.ended && item.command() === "seq 1001 1200").output.marker.line');
  await page.evaluate(term + '.scrollToLine(' + (outputStart + 70) + ')');
  await until('the middle of the command output', top + ' === ' + (outputStart + 70));
  const hover = await page.evaluate('(() => { const box = document.querySelector(".terminal-pane .xterm-screen").getBoundingClientRect(); return { x: Math.round(box.left + box.width / 2), y: Math.round(box.top + box.height / 2) }; })()');
  await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...hover });
  await until('the floating buttons', 'document.querySelector(".terminal-block-float")?.hidden === false');
  const under = await page.evaluate(top);
  await wheel('.terminal-block-float', -100);
  if (await page.evaluate(top + ' >= ' + under)) failures.push('a wheel over the floating buttons did not scroll the terminal');
  await pageStays('a wheel up over the floating buttons');

  // At the top, a wheel up has nothing to scroll in the terminal.
  await wheel('.terminal-pane .xterm-screen', -100000);
  await until('the view at the top', top + ' === 0');
  await wheel('.terminal-pane .xterm-screen', -400);
  await pageStays('a wheel up at the top of the terminal');

  // The Explorer's tree at its end.
  await page.evaluate('document.querySelector(".terminal-explorer")?.hidden === false || ' + barButton('Explorer') + '.click()');
  await until('the Explorer to list the files', 'document.querySelectorAll(".terminal-explorer-tree .terminal-explorer-row").length > 100 && document.querySelector(".terminal-explorer-tree").clientHeight > 0');
  await page.evaluate('(() => { const tree = document.querySelector(".terminal-explorer-tree"); tree.scrollTop = tree.scrollHeight; })()');
  await until('the Explorer at its end', '(() => { const tree = document.querySelector(".terminal-explorer-tree"); return tree.scrollHeight > tree.clientHeight && tree.scrollTop + tree.clientHeight >= tree.scrollHeight - 1; })()');
  await wheel('.terminal-explorer-tree', 400);
  await pageStays('a wheel down at the end of the Explorer');
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestTerminalWheelStaysInThePanelInBrowser checks in a real browser that the mouse wheel
// over the terminal panel never scrolls the page behind it: not past either end of a pane's
// output, not over the pane's own sticky line or floating buttons, which scroll the pane
// instead, and not past the end of the Explorer.
func TestTerminalWheelStaysInThePanelInBrowser(t *testing.T) {
	covers(t, "WEB-74")
	chrome, node, helper := browserCheckTools(t)
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash here")
	}
	base := support.NewEnv(t)
	// Enough entries in the shell's directory for the Explorer to scroll.
	for i := range 150 {
		if err := os.WriteFile(filepath.Join(base.Root, fmt.Sprintf("wheel-%03d.txt", i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e := base.WithVar("ROTARI_WEB_AUTH_TOKEN", launchToken).WithVar("SHELL", bash).WithVar("HOME", base.Root)
	live := e.StartWeb("--allow-terminal")
	input, err := json.Marshal(map[string]string{"chrome": chrome, "base": live, "token": launchToken})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", terminalWheelBrowserCheck, helper, path).CombinedOutput()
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
