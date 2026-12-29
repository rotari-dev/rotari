package web

import (
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

const tooltipsBrowserCheck = `
import { readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, run, token, picture } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
await withPage(cdp, base + '/_auth/login?next=' + encodeURIComponent(run), { width: 1280, height: 900, settleMs: 200 }, async (page) => {
  const until = async (what, expression) => {
    for (const deadline = Date.now() + 20000; Date.now() < deadline; await sleep(50)) {
      try { if (await page.evaluate(expression)) return true; } catch {}
    }
    throw new Error('timed out waiting for ' + what + '; the tooltip: ' + await page.evaluate('document.getElementById("tooltip")?.textContent').catch(() => '(none)'));
  };
  const find = (selector) => 'document.querySelector(' + JSON.stringify(selector) + ')';
  const point = async (selector) => {
    const at = await page.evaluate('(() => { ' + find(selector) + '.scrollIntoView({ block: "center" }); const box = ' + find(selector) + '.getBoundingClientRect(); return { x: box.left + box.width / 2, y: box.top + box.height / 2 }; })()');
    await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', ...at });
  };
  const open = 'document.getElementById("tooltip").matches(":popover-open")';
  const says = (text) => open + ' && document.getElementById("tooltip").textContent.includes(' + JSON.stringify(text) + ')';
  const inView = '(() => { const box = document.getElementById("tooltip").getBoundingClientRect(); return box.width > 0 && box.left >= 0 && box.top >= 0 && box.right <= innerWidth && box.bottom <= innerHeight; })()';
  const shoot = async (name) => {
    if (picture) writeFileSync(picture + name + '.png', Buffer.from((await page.send('Page.captureScreenshot')).data, 'base64'));
  };
  await until('sign-in', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + JSON.stringify(token) + '; document.querySelector("form").submit()');
  await until('the run page', find('.delete-run') + ' !== null');

  for (const [name, selector, text] of [
    ['sidebar', '.sidebar-hosts-link', 'Find faulty nodes'],
    ['settings', '#settings-button', 'Theme'],
    ['disabled', '.cancel-selected-jobs:disabled', 'No checked job is unfinished'],
    ['status', '#page-title .status-pill', 'ended without success'],
    ['column', 'th[data-sort="attempt"]', 'Which try'],
  ]) {
    await point(selector);
    await until('the tooltip of ' + selector, says(text));
    if (!await page.evaluate(inView)) failures.push(name + ': the tooltip is not all in view');
    await shoot(name);
  }
  // The page draws itself again under a pointer that rests.
  await point('.delete-run');
  await until('the tooltip of Delete run', says("this run's records"));
  await page.evaluate('render()');
  await sleep(600);
  if (!await page.evaluate(says("this run's records"))) failures.push('drawing the page again hid the tooltip');
  await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await until('Escape to hide it', '!' + open);

  // The keyboard.
  await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 700, y: 890 });
  await page.evaluate(find('#refresh-button') + '.focus()');
  await page.send('Input.dispatchKeyEvent', { type: 'keyDown', key: 'Tab', code: 'Tab', windowsVirtualKeyCode: 9 });
  await until('the tooltip of the focused Settings', says('Theme'));

  // Off, the browser has the titles.
  await page.evaluate(find('#settings-button') + '.click()');
  const box = await page.evaluate('(() => { const box = document.getElementById("tooltips-choice").getBoundingClientRect(); return { width: box.width, height: box.height }; })()');
  if (box.width > 20 || box.height > 20) failures.push('the check box in Settings is ' + box.width + ' by ' + box.height);
  await shoot('choice');
  await page.evaluate('document.getElementById("tooltips-choice").click(); ' + find('#settings-button') + '.click()');
  await point('.delete-run');
  await sleep(1200);
  if (await page.evaluate(open)) failures.push('a tooltip was shown while off');
  if (!await page.evaluate(find('.delete-run') + '.title')) failures.push('the title is gone while off');
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestTooltipsExplainInBrowser checks in a real browser, where disabled buttons, focus, and
// placement count, that the application page explains what the pointer or focus is on.
func TestTooltipsExplainInBrowser(t *testing.T) {
	covers(t, "WEB-104")
	chrome, node, helper := browserCheckTools(t)
	e := support.NewEnv(t)
	run := e.CreateFinishedRun()
	live := e.StartWeb()
	input, err := json.Marshal(map[string]any{
		"chrome": chrome, "base": live, "token": support.WebTokenFor(live),
		"run":     "/project/" + url.PathEscape(run.Project) + "/run/" + url.PathEscape(run.RunID),
		"picture": os.Getenv("ROTARI_TEST_TOOLTIPS_PICTURE"),
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", tooltipsBrowserCheck, helper, path).CombinedOutput()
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
