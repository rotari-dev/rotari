package web

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

const noteTabsBrowserCheck = `
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, run, id } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
const runPath = '/project/p1/run/' + run;
await withPage(cdp, base + '/_auth/login?token=' + token + '&next=' + encodeURIComponent(runPath), { width: 1000, height: 700, settleMs: 200 }, async (page) => {
  const until = async (what, expression) => {
    for (const deadline = Date.now() + 20000; Date.now() < deadline; await sleep(50)) {
      try { if (await page.evaluate(expression)) return; } catch {}
    }
    throw new Error('timed out waiting for ' + what + ': ' + await page.evaluate('location.href + " " + document.body.innerText + " " + [...document.querySelectorAll("iframe")].map((frame) => frame.contentWindow.location.href + " " + frame.contentDocument.title)'));
  };
  const click = (expression) => page.send('Runtime.evaluate', { expression: expression + '.click()', userGesture: true });
  const frame = (index) => 'document.querySelectorAll("iframe")[' + index + '].contentWindow';
  const inNote = (id) => frame(1) + '.document.getElementById("' + id + '")';
  const tab = (index) => 'document.querySelectorAll(".views-tab [role=tab]")[' + index + ']';
  const shows = (index, title) => tab(index) + '.getAttribute("aria-selected") === "true" && document.querySelectorAll(".views-tab").length === 2 && ' + tab(1) + '.textContent === ' + JSON.stringify(title + ' · p1 / ' + run);

  await until('the Notes button', '/[1-9]/.test(document.getElementById("notes-button")?.textContent)');
  await click('document.getElementById("notes-button")');
  await until('the link', 'document.querySelector("#notes-list .note-document")');
  await click('document.querySelector("#notes-list .note-document")');
  await until('the note in a tab beside the run page', 'location.pathname === "/_views/" && ' + shows(1, 'LR sweep') + ' && ' + frame(0) + '.location.pathname === ' + JSON.stringify(runPath));
  await until('its document', inNote('note-main') + '.querySelector("h1")?.textContent === "First"');
  await until('the run page to load', 'typeof ' + frame(0) + '.openViewTab === "function" && ' + frame(0) + '.document.readyState === "complete"');

  // The link back shows the run page that is there, and brings it back when it is not.
  await page.evaluate(frame(0) + '.kept = 1');
  await click(inNote('note-back'));
  await until('the run page', shows(0, 'LR sweep'));
  await sleep(300);
  if (await page.evaluate(frame(0) + '.kept') !== 1) failures.push('the link back loaded the run page again');
  await page.evaluate(frame(0) + '.location.assign("/jobs/")');
  await until('Recent jobs', frame(0) + '.location.pathname === "/jobs/" && ' + frame(0) + '.document.readyState === "complete"');
  await click(tab(1));
  await click(inNote('note-back'));
  await until('the run page again', shows(0, 'LR sweep') + ' && ' + frame(0) + '.location.pathname === ' + JSON.stringify(runPath));

  // A note that did not change says nothing; one that did says so and waits to be asked.
  await click(tab(1));
  await sleep(300);
  if (!(await page.evaluate(inNote('note-newer') + '.hidden'))) failures.push('a note that did not change says it did');
  await click(tab(0));
  const status = await page.evaluate('fetch("/api/notes", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ page: ' + JSON.stringify('project/p1/run/' + run) + ', id: ' + JSON.stringify(id) + ', title: "LR sweep, 2", text: "more" }) }).then((answer) => answer.status)');
  if (status !== 200) failures.push('the change of the note answered ' + status);
  await page.evaluate(frame(1) + '.kept = 1');
  await click(tab(1));
  await until('the notice', '!' + inNote('note-newer') + '.hidden && ' + frame(1) + '.kept === 1');
  await click(inNote('note-newer-show'));
  await until('the note as it is now', shows(1, 'LR sweep, 2') + ' && ' + frame(1) + '.document.title === ' + JSON.stringify('LR sweep, 2 · p1 / ' + run + ' · rotari') + ' && ' + inNote('note-newer') + '.hidden && ' + inNote('note-title') + '.textContent === "LR sweep, 2"');
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestNoteOpensInTabInBrowser opens a note's document from the run page it is
// on: in a tab, whose link back shows the run page in the first tab, and which
// says when the note changed while it was open.
func TestNoteOpensInTabInBrowser(t *testing.T) {
	covers(t, "WEB-98", "WEB-115")
	chrome, node, helper := browserCheckTools(t)
	e := support.NewEnv(t)
	run := e.CreateFinishedRun().RunID
	document := writeNoteDocument(t, e, "results", map[string]string{"index.md": "# First\n"})
	note := decodeNote(t, "notes add", e.MustRotari("notes", "add", "--page", run, "--title", "LR sweep", "--from", document, "--json").Stdout)
	live := e.StartWeb()
	input, err := json.Marshal(map[string]any{"chrome": chrome, "base": live, "token": support.WebTokenFor(live), "run": run, "id": note.Note.ID})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", noteTabsBrowserCheck, helper, path).CombinedOutput()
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
