package web

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

const logAddressesBrowserCheck = `
import { readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, port, run, job, stop, picture } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
await withPage(cdp, base + '/_auth/login?next=' + encodeURIComponent('/project/p/run/' + run), { width: 1280, height: 900, settleMs: 200 }, async (page) => {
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
  const click = async (expression) => {
    const point = await page.evaluate('(() => { const box = ' + expression + '.getBoundingClientRect(); return { x: box.left + box.width / 2, y: box.top + box.height / 2 }; })()');
    for (const type of ['mousePressed', 'mouseReleased'])
      await page.send('Input.dispatchMouseEvent', { type, button: 'left', clickCount: 1, ...point });
  };
  const button = (within, text) => '[...document.querySelectorAll("' + within + ' button")].find((item) => item.textContent === "' + text + '")';
  const framed = async (path) => {
    const url = 'http://p' + port + '-';
    const frames = ((await page.send('Page.getFrameTree')).frameTree.childFrames ?? []).map((item) => item.frame.url);
    const targets = (await cdp.send('Target.getTargets')).targetInfos.filter((item) => item.type === 'iframe').map((item) => item.url);
    return [...frames, ...targets].find((item) => item.startsWith(url) && item.endsWith(path));
  };
  await until('sign-in', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + JSON.stringify(token) + '; document.querySelector("form").submit()');
  await until('the run', 'typeof showLog === "function" && location.pathname.startsWith("/project/p/run/") && document.getElementById("ports-button") !== null');
  await page.evaluate('void showLog("p", ' + JSON.stringify(run) + ', ' + JSON.stringify(job) + ', "", "stdout", "merge")');
  const printed = '[...document.querySelectorAll("#modal-log .log-address-host")].find((item) => item.textContent.includes("token="))';
  await until('the address', printed + ' !== undefined');
  await until('the address of the web', 'document.querySelector("#modal-log a.log-address")?.href === "https://wandb.ai/me/p/runs/abc"');
  await shoot('log');
  await click(printed);
  await until('how it opens', 'document.querySelector("#log-address-title")?.textContent === "Port ' + port + ' on gpu-03"');
  await shoot('dialog');
  await click(button('#log-address-dialog', 'Open'));
  await until('the tab', 'location.pathname === "/_views/" && document.querySelectorAll(".views-tab")[1]?.textContent.includes("notebook :' + port + '")');
  await waitFor('the page of the job', () => framed('/hello?token=x'));
  await sleep(500);
  await shoot('tab');
  // The list has it while the job runs, and says so when it has ended.
  await page.evaluate('void (location.href = "/activity")');
  await until('the page with Ports', 'location.pathname === "/activity" && document.getElementById("ports-button")?.textContent === "Ports (1)"');
  await click('document.getElementById("ports-button")');
  await until('the list', 'document.querySelector(".ports-job .ports-state")?.textContent === "connected"');
  await shoot('list');
  writeFileSync(stop, '');
  await until('the end', 'document.querySelector(".ports-job .ports-state")?.textContent === "ended"');
  if (await page.evaluate('Boolean(' + button('.ports-job', 'Open') + ')')) failures.push('an ended job\'s port offers Open');
  await click(button('.ports-job', 'Remove'));
  await until('its removal', 'document.querySelector(".ports-job") === null');
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestLogAddressOpensInBrowser follows in a real browser the way from an address in the log
// of a job on another host to its page in a tab of the Web UI, and to its end with the job.
func TestLogAddressOpensInBrowser(t *testing.T) {
	covers(t, "WEB-108", "WEB-109")
	chrome, node, helper := browserCheckTools(t)
	e := terminalEnv(t)
	dir := fakeNodeSSH(t, e)
	_, port := portApp(t)
	nodePort(t, dir, port, 4321)
	job := startAddressJob(t, e, "p", "gpu-03")
	log := fmt.Sprintf("View run at https://wandb.ai/me/p/runs/abc.\nJupyter: http://127.0.0.1:%d/hello?token=x\n", port)
	if err := os.WriteFile(filepath.Join(filepath.Dir(job.status), "output"), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	live := e.StartWeb("--allow-terminal")
	input, err := json.Marshal(map[string]any{"chrome": chrome, "base": live, "token": launchToken, "port": port, "run": job.run, "job": job.job,
		"stop": job.stop, "picture": os.Getenv("ROTARI_TEST_PORTS_PICTURE")})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", logAddressesBrowserCheck, helper, path).CombinedOutput()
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
