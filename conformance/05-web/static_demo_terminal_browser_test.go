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
  // The Explorer lists what was recorded, and opens a file.
  const row = (name) => '[...document.querySelectorAll(".terminal-explorer-row")].find((row) => row.querySelector(".terminal-explorer-name")?.textContent === ' + JSON.stringify(name) + ')';
  const opened = (part) => 'window.openedPages.some((url) => url.includes(' + JSON.stringify(part) + '))';
  await page.evaluate('window.openedPages = []; window.openViewTab = (url) => { window.openedPages.push(url); return true; }; 0');
  await until('the folder', 'Boolean(' + row('notes') + ')');
  await page.evaluate(row('notes') + '.click()');
  await until('the file', 'Boolean(' + row('todo.py') + ')');
  await page.evaluate(row('todo.py') + '.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }))');
  await until('the file to open', opened('/demo/terminal/files/'));
  const file = await page.evaluate('window.openedPages[0]');
  await page.evaluate(row('notes') + '.click()');
  await until('the folder to close', '!' + row('todo.py'));
  // Links in the output lead to the Explorer and to the demo's own pages.
  const follow = async (text, done) => {
    const at = await page.evaluate('(() => { const walker = [...document.querySelectorAll(".terminal-pane .xterm-rows > div")].filter((line) => line.textContent.startsWith(' + JSON.stringify(text) + ')).pop(); const box = walker.getBoundingClientRect(); return { x: box.left + 30, y: box.top + box.height / 2 }; })()');
    for (let i = 0; i < 50; i++) {
      await page.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: at.x + (i % 2), y: at.y });
      await sleep(100);
      if (!(await page.evaluate('Boolean(document.querySelector(".terminal-pane .xterm-cursor-pointer"))'))) continue;
      for (const type of ['mousePressed', 'mouseReleased']) await page.send('Input.dispatchMouseEvent', { type, x: at.x, y: at.y, button: 'left', clickCount: 1 });
      break;
    }
    await until(text + ' to lead somewhere', done);
  };
  await follow('./notes', 'Boolean(' + row('todo.py') + ') && !' + row('notes'));
  await follow(input.run, 'location.pathname.endsWith("/run/" + ' + JSON.stringify(input.run) + ' + "/") && location.pathname.startsWith("/demo/project/")');
  await page.send('Page.navigate', { url: file });
  await until('the file in the Table viewer', 'document.querySelector("h1")?.textContent.includes("todo.py") && document.body.innerText.includes("buy milk")');
  // The panel stays open on the next page, one written by the server.
  await page.send('Page.navigate', { url: input.base + 'jobs/' });
  await until('the shells on Recent jobs', 'location.pathname.endsWith("/jobs/") && ' + shows('second-shell'));
  await click('#terminal-button');
  await page.send('Page.navigate', { url: input.base });
  await until('the closed panel', 'location.pathname === "/demo/" && document.getElementById("terminal-button")?.textContent === "Terminal (2)" && !document.documentElement.classList.contains("terminal-open")');
}).catch((error) => { failure = error.stack || String(error); });
await close();
console.log(JSON.stringify({ failure }));
process.exit(0);
`

// TestStaticDemoTerminalInBrowser opens the terminal of a demo served below a path, as
// GitHub Pages serves the published one: its recorded shells show from the start, split, and fold, its
// Explorer and the links in its output open what was recorded, and typing says that
// nothing runs.
func TestStaticDemoTerminalInBrowser(t *testing.T) {
	chrome, node, helper := browserCheckTools(t)
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash here")
	}
	e := support.NewEnv(t)
	run := e.CreateFinishedRun().RunID
	if err := os.MkdirAll(filepath.Join(e.Root, "work", "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.Root, "work", "notes", "todo.py"), []byte("# buy milk\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	spec, err := json.Marshal(map[string]any{
		"shell": bash,
		"env":   map[string]string{"HOME": e.Root, "PATH": os.Getenv("PATH"), "PS1": "$ "},
		"shells": []map[string]any{
			{"name": "first", "dir": filepath.Join(e.Root, "work"), "commands": []string{"seq 101 140"}},
			{"name": "second", "dir": filepath.Join(e.Root, "work"), "commands": []string{"echo second-shell", "echo ./notes", "echo " + run}},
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
	input, err := json.Marshal(map[string]string{"chrome": chrome, "base": server.URL + "/demo/", "run": run})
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
