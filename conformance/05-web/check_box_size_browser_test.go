package web

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

const checkBoxSizeBrowserCheck = `
import { readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, picture } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
await withPage(cdp, base + '/_auth/login?next=/scheduled/', { width: 1280, height: 900, settleMs: 200 }, async (page) => {
  const until = async (what, expression) => {
    for (const deadline = Date.now() + 20000; Date.now() < deadline; await sleep(50)) {
      try { if (await page.evaluate(expression)) return; } catch {}
    }
    throw new Error('timed out waiting for ' + what);
  };
  // Those the page shows, and one of each kind that no rule of its own names.
  const large = '(() => { const label = document.createElement("label"); label.innerHTML = "<input type=checkbox id=plain-check><input type=radio id=plain-radio>"; (document.getElementById("app") || document.querySelector("main")).append(label); const found = [...document.querySelectorAll("input[type=checkbox], input[type=radio]")].map((item) => ({ name: item.id || item.name || item.className, width: item.offsetWidth, height: item.offsetHeight })).filter((item) => item.width > 20 || item.height > 20); label.remove(); return found; })()';
  const check = async (where) => {
    for (const item of await page.evaluate(large)) failures.push(where + ': ' + item.name + ' is ' + item.width + ' by ' + item.height);
  };
  await until('sign-in', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + JSON.stringify(token) + '; document.querySelector("form").submit()');
  await until('Add node probe', 'document.querySelector(".probe-hosts-add") !== null');
  await page.evaluate('document.querySelector(".probe-hosts-add").click(); document.getElementById("settings-button").click()');
  await until('the form', 'document.getElementById("probe-hosts-require_cuda_init") !== null');
  await check('Scheduled');
  await page.evaluate('document.getElementById("settings-button").click(); document.getElementById("probe-hosts-require_cuda_init").scrollIntoView({ block: "center" })');
  if (picture) writeFileSync(picture + 'probe-form.png', Buffer.from((await page.send('Page.captureScreenshot')).data, 'base64'));
  await page.evaluate('location.href = "/jobs/"');
  await until('Recent jobs', 'location.pathname === "/jobs/" && document.readyState === "complete"');
  await check('Recent jobs');
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestCheckBoxesAreNotTextFieldsInBrowser checks that the size the pages give text fields
// does not reach check boxes and radio buttons, which it has made huge in one new form
// after another.
func TestCheckBoxesAreNotTextFieldsInBrowser(t *testing.T) {
	chrome, node, helper := browserCheckTools(t)
	e := support.NewEnv(t)
	e.CreateFinishedRun()
	live := e.StartWeb()
	input, err := json.Marshal(map[string]any{
		"chrome": chrome, "base": live, "token": support.WebTokenFor(live), "picture": os.Getenv("ROTARI_TEST_CHECK_BOX_PICTURE"),
	})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", checkBoxSizeBrowserCheck, helper, path).CombinedOutput()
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
