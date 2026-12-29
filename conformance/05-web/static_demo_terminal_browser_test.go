package web

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

const staticDemoTerminalBrowserCheck = `
const fs = await import('node:fs');
const { launchChrome, sleep, withPage } = await import(process.argv[1]);
const input = JSON.parse(fs.readFileSync(process.argv[2]));
const { cdp, close } = await launchChrome(input.chrome);
let failure = '';
await withPage(cdp, input.base, { width: 1400, height: 900, settleMs: 200 }, async (page) => {
  const until = async (what, expression) => {
    for (let i = 0; i < 200; i++) {
      if (await page.evaluate(expression).catch(() => false)) return;
      await sleep(100);
    }
    throw new Error('timed out waiting for ' + what + ': ' + (await page.evaluate('document.getElementById("terminal-panel")?.innerText')));
  };
  const shows = (text) => '[...document.querySelectorAll(".terminal-pane .xterm-rows")].some((rows) => rows.textContent.includes(' + JSON.stringify(text) + '))';
  const says = (text) => '[...document.querySelectorAll(".terminal-pane-status")].some((box) => !box.hidden && box.textContent.includes(' + JSON.stringify(text) + '))';
  const click = (selector) => page.evaluate('document.querySelector(' + JSON.stringify(selector) + ').click()');
  await until('the count', 'document.getElementById("terminal-button")?.textContent === "Terminal (2)"');
  await click('#terminal-button');
  await until('the first shell', shows('140'));
  await click('#terminal-panel [aria-label="Split right"]');
  await until('both shells', shows('140') + ' && ' + shows('second-shell'));
  await click('#terminal-panel [aria-label="Split right"]');
  await until('the split refusal', says('no other shell'));
  await page.send('Input.insertText', { text: 'x' });
  await until('the typing refusal', says('nothing can be run'));
  await page.evaluate('[...document.querySelectorAll(".terminal-tab [role=tab]")][0].click()');
  await click('#terminal-panel [aria-label="Commands"]');
  const fold = '[...document.querySelectorAll(".terminal-commands button")].find((button) => button.textContent === "Fold")';
  await until('Commands to offer the fold', 'Boolean(' + fold + ')');
  await page.evaluate(fold + '.click()');
  await until('the fold', shows('lines folded'));
  // The panel stays open on the next page, one written by the server.
  await page.send('Page.navigate', { url: input.base + 'jobs/' });
  await until('the shells on Recent jobs', 'location.pathname.endsWith("/jobs/") && ' + shows('second-shell'));
}).catch((error) => { failure = error.stack || String(error); });
await close();
console.log(JSON.stringify({ failure }));
process.exit(0);
`

// TestStaticDemoTerminalInBrowser opens the terminal of a demo served below a path, as
// GitHub Pages serves the published one: its recorded shells show, split, and fold, and
// typing says that nothing runs.
func TestStaticDemoTerminalInBrowser(t *testing.T) {
	chrome, node, helper := browserCheckTools(t)
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash here")
	}
	e := support.NewEnv(t)
	e.CreateFinishedRun()
	spec, err := json.Marshal(map[string]any{
		"shell": bash,
		"env":   map[string]string{"HOME": e.Root, "PATH": os.Getenv("PATH"), "PS1": "$ "},
		"shells": []map[string]any{
			{"name": "first", "dir": e.Root, "commands": []string{"seq 101 140"}},
			{"name": "second", "dir": e.Root, "commands": []string{"echo second-shell"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	specPath := filepath.Join(t.TempDir(), "terminal.json")
	if err := os.WriteFile(specPath, spec, 0o600); err != nil {
		t.Fatal(err)
	}
	site := filepath.Join(t.TempDir(), "site")
	e.MustRotari("web", "--static-dir", site, "--static-demo", "--static-demo-terminal", specPath)
	server := httptest.NewServer(http.StripPrefix("/demo/", http.FileServer(http.Dir(site))))
	defer server.Close()
	input, err := json.Marshal(map[string]string{"chrome": chrome, "base": server.URL + "/demo/"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", staticDemoTerminalBrowserCheck, helper, path).CombinedOutput()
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
