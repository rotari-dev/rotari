package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

type editedText struct {
	Text    string `json:"text"`
	Hash    string `json:"hash"`
	Newline string `json:"newline"`
	BOM     bool   `json:"bom"`
}

// editSource pins dir for the Table viewer as the Explorer does, and returns the query
// that names it.
func editSource(t *testing.T, e *support.Env, base, dir string) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{"path": dir})
	if err != nil {
		t.Fatal(err)
	}
	issued := api(e, http.MethodPost, base+"/api/tableview-sources", string(body))
	var source struct{ Source string }
	if err := json.Unmarshal([]byte(issued.Body), &source); err != nil || source.Source == "" {
		t.Fatalf("source: (%d, %s) %v", issued.Status, issued.Body, err)
	}
	return "source=" + url.QueryEscape(source.Source)
}

func saveBody(t *testing.T, text, hash string) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{"text": text, "hash": hash})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// The Table viewer saves a text file over the contents that were read, keeping what was
// not edited, and refuses what it could not keep.
func TestTableViewerEditsAFile(t *testing.T) {
	covers(t, "WEB-117")
	e := terminalEnv(t)
	base := e.StartWeb("--allow-terminal")
	dir := filepath.Join(e.Root, "edited here")
	state := filepath.Join(e.Root, "other", "projects", "p")
	for _, sub := range []string{dir, state} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o754); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	script := filepath.Join(dir, "run.sh")
	write(script, "\ufeffecho 1\r\necho 2\r\n")
	write(filepath.Join(dir, "mixed.txt"), "a\r\nb\n")
	write(filepath.Join(dir, "binary.bin"), "a\x00b")
	write(filepath.Join(dir, "saved_environment.json"), "{}")
	write(filepath.Join(state, "queue.json"), "{}")
	target := filepath.Join(e.Root, "target.py")
	write(target, "lr = 1\n")
	if err := os.Symlink(target, filepath.Join(dir, "link.py")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(state, "queue.json"), filepath.Join(dir, "queue-link.json")); err != nil {
		t.Fatal(err)
	}
	source := editSource(t, e, base, dir)
	address := func(ref string) string {
		return base + "/tableview/api/edit?" + source + "&ref=" + url.QueryEscape(ref)
	}
	open := func(ref string) editedText {
		t.Helper()
		answer := api(e, http.MethodGet, address(ref), "")
		var text editedText
		if err := json.Unmarshal([]byte(answer.Body), &text); answer.Status != http.StatusOK || err != nil {
			t.Fatalf("%s: (%d, %s) %v", ref, answer.Status, answer.Body, err)
		}
		return text
	}

	text := open("run.sh")
	if text.Text != "echo 1\necho 2\n" || text.Newline != "crlf" || !text.BOM {
		t.Errorf("read %+v", text)
	}
	saved := api(e, http.MethodPut, address("run.sh"), saveBody(t, "echo 1\necho 3\n", text.Hash))
	if saved.Status != http.StatusOK {
		t.Fatalf("save: (%d, %s)", saved.Status, saved.Body)
	}
	if got := read(script); got != "\ufeffecho 1\r\necho 3\r\n" {
		t.Errorf("saved %q", got)
	}
	if info, err := os.Stat(script); err != nil || info.Mode().Perm() != 0o754 {
		t.Errorf("mode %v, %v", info.Mode(), err)
	}
	// The contents read first are no longer the file's.
	if again := api(e, http.MethodPut, address("run.sh"), saveBody(t, "lost\n", text.Hash)); again.Status != http.StatusConflict {
		t.Errorf("a save over other contents: (%d, %s), want 409", again.Status, again.Body)
	}
	if got := read(script); got != "\ufeffecho 1\r\necho 3\r\n" {
		t.Errorf("a refused save left %q", got)
	}

	// A link's target is what changes.
	linked := open("link.py")
	if saved := api(e, http.MethodPut, address("link.py"), saveBody(t, "lr = 2\n", linked.Hash)); saved.Status != http.StatusOK {
		t.Errorf("save through a link: (%d, %s)", saved.Status, saved.Body)
	}
	if info, err := os.Lstat(filepath.Join(dir, "link.py")); err != nil || info.Mode()&os.ModeSymlink == 0 || read(target) != "lr = 2\n" {
		t.Errorf("the link is %v, %v, and its target %q", info.Mode(), err, read(target))
	}

	for ref, want := range map[string]struct {
		status int
		text   string
	}{
		"mixed.txt":              {http.StatusUnprocessableEntity, "line endings"},
		"binary.bin":             {http.StatusUnprocessableEntity, "not UTF-8"},
		"queue-link.json":        {http.StatusUnprocessableEntity, "project's directory"},
		"saved_environment.json": {http.StatusForbidden, "environment"},
		"gone.txt":               {http.StatusNotFound, "no longer exists"},
	} {
		for method, body := range map[string]string{http.MethodGet: "", http.MethodPut: saveBody(t, "x", "0")} {
			if answer := api(e, method, address(ref), body); answer.Status != want.status || !strings.Contains(answer.Body, want.text) {
				t.Errorf("%s %s: (%d, %s), want %d saying %q", method, ref, answer.Status, answer.Body, want.status, want.text)
			}
		}
	}

	current := open("run.sh")
	good := saveBody(t, "echo 4\n", current.Hash)
	for name, test := range map[string]struct {
		headers map[string]string
		body    string
		status  int
	}{
		"another site":       {map[string]string{"X-Rotari-Token": launchToken, "Origin": "http://evil.example", "Content-Type": "application/json"}, good, http.StatusForbidden},
		"not JSON":           {map[string]string{"X-Rotari-Token": launchToken, "Content-Type": "text/plain"}, good, http.StatusUnsupportedMediaType},
		"no token":           {map[string]string{"X-Rotari-Token": "wrong", "Content-Type": "application/json"}, good, http.StatusUnauthorized},
		"a plain HTTP proxy": {map[string]string{"X-Rotari-Token": launchToken, "X-Forwarded-For": "192.0.2.1", "Content-Type": "application/json"}, good, http.StatusForbidden},
		"no text":            {map[string]string{"X-Rotari-Token": launchToken, "Content-Type": "application/json"}, `{"hash":"` + current.Hash + `"}`, http.StatusBadRequest},
		"an unknown field":   {map[string]string{"X-Rotari-Token": launchToken, "Content-Type": "application/json"}, `{"text":"","hash":"x","force":true}`, http.StatusBadRequest},
	} {
		if answer := e.HTTPDo(http.MethodPut, address("run.sh"), test.headers, test.body); answer.Status != test.status {
			t.Errorf("%s: (%d, %s), want %d", name, answer.Status, answer.Body, test.status)
		}
	}
	if got := read(script); got != "\ufeffecho 1\r\necho 3\r\n" {
		t.Errorf("refused saves left %q", got)
	}
}

// Without the terminal nothing is edited: not with job control, and not by rotari
// tableview.
func TestTableViewerEditsOnlyWithTheTerminal(t *testing.T) {
	covers(t, "WEB-117")
	e := support.NewEnv(t)
	e.CreateFinishedRun()
	note := filepath.Join(e.Root, "note.md")
	if err := os.WriteFile(note, []byte("kept\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, base := range map[string]string{
		"rotari web":       e.StartWeb("--allow-terminal=false") + "/tableview/",
		"rotari tableview": strings.TrimSuffix(e.StartTableView(note), "/") + "/",
	} {
		if answer := e.HTTPGet(base + "api/edit?ref=note.md&base=file"); answer.Status != http.StatusForbidden || !strings.Contains(answer.Body, "--allow-terminal") {
			t.Errorf("%s: read (%d, %s), want 403 naming --allow-terminal", name, answer.Status, answer.Body)
		}
		headers := map[string]string{"Content-Type": "application/json", "Origin": strings.TrimSuffix(strings.TrimSuffix(base, "/tableview/"), "/")}
		if token := support.WebTokenFor(base); token != "" {
			headers["X-Rotari-Token"] = token
		}
		if answer := e.HTTPDo(http.MethodPut, base+"api/edit?ref=note.md&base=file", headers, saveBody(t, "x", "0")); answer.Status != http.StatusForbidden {
			t.Errorf("%s: save (%d, %s), want 403", name, answer.Status, answer.Body)
		}
	}
	if page := e.HTTPGet(strings.TrimSuffix(e.StartTableView(note), "/") + "/"); strings.Contains(page.Body, "data-editing") {
		t.Error("rotari tableview's page offers editing")
	}
}

const tableViewEditBrowserCheck = `
import { readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, source, dir, shots } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
const check = (what, ok) => { if (!ok) failures.push(what); };
const file = (name) => readFileSync(dir + '/' + name, 'utf8');
const script = 'window.seen = []; window.asked = []; window.answer = true;' +
  'document.addEventListener("securitypolicyviolation", (event) => seen.push("policy: " + event.violatedDirective + " " + event.blockedURI));' +
  'window.addEventListener("error", (event) => seen.push("error: " + event.message));' +
  'window.confirm = (question) => { asked.push(question); return answer; };';
await withPage(cdp, base + '/_auth/login?next=/activity', {
  width: 1280, height: 900, settleMs: 200,
  beforeNavigate: (page) => page.send('Page.addScriptToEvaluateOnNewDocument', { source: script }),
}, async (page) => {
  const until = async (what, expression) => {
    for (const deadline = Date.now() + 15000; Date.now() < deadline; await sleep(50)) {
      try { if (await page.evaluate(expression)) return; } catch {}
    }
    throw new Error('timed out waiting for ' + what + '; the page shows: ' + await page.evaluate('document.querySelector("#tv-panes")?.innerText + JSON.stringify(seen)').catch(() => '(not available)'));
  };
  const press = async (key, modifiers = 0, code = key) => {
    const text = key === 'Enter' ? '\r' : key.length === 1 && !modifiers ? key : undefined;
    const event = { key, code, modifiers, windowsVirtualKeyCode: key === 'Enter' ? 13 : key === 'Escape' ? 27 : key === 'ArrowDown' ? 40 : key.toUpperCase().charCodeAt(0) };
    await page.send('Input.dispatchKeyEvent', { type: 'keyDown', text, ...event });
    await page.send('Input.dispatchKeyEvent', { type: 'keyUp', ...event });
  };
  const type = (text) => page.send('Input.insertText', { text });
  const command = process.platform === 'darwin' ? 4 : 2;
  const button = (label, within = '#tv-panes') => '[...document.querySelectorAll(' + JSON.stringify(within + ' button') + ')].find((item) => item.textContent === ' + JSON.stringify(label) + ')';
  const click = (label, within) => page.evaluate(button(label, within) + '.click()');
  const shoot = async (name) => {
    if (!shots) return;
    const { data } = await page.send('Page.captureScreenshot', { format: 'png' });
    writeFileSync(shots + '/' + name + '.png', Buffer.from(data, 'base64'));
  };
  const status = 'document.querySelector(".tv-editor-status").textContent';
  const open = async (child) => {
    await page.send('Page.navigate', { url: base + '/tableview/?' + source + (child ? '&child=' + child : '') });
    await until('the page of ' + (child || 'the directory'), 'location.pathname === "/tableview/" && ' + (child ? button('Edit') + ' !== undefined' : 'document.querySelectorAll("#tv-table tbody tr").length > 1'));
  };
  const endOfFile = () => page.evaluate('(() => { const view = [...tabViews.values()].find((item) => item.editor && item.root.isConnected).editor.view; view.focus(); view.dispatch({ selection: { anchor: view.state.doc.length } }); })()');

  await until('sign-in', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + JSON.stringify(token) + '; document.querySelector("form").submit()');
  await until('the page', 'location.pathname === "/activity"');

  await open('train.py');
  check('the editor was loaded before it was asked for', await page.evaluate('window.CodeMirrorBundle === undefined'));
  await click('Edit');
  await until('the editor', 'document.querySelector(".cm-content") !== null && document.querySelector(".cm-content").textContent.includes("train")');
  check('the source is not highlighted', await page.evaluate('[...document.querySelectorAll(".cm-line span")].some((item) => item.textContent === "def" && getComputedStyle(item).fontWeight === "600")'));
  await endOfFile();
  await type('rate = "学習率"');
  await until('the unsaved mark', 'document.querySelector(".tv-tab-unsaved") !== null');
  await shoot('edit');
  await press('s', command, 'KeyS');
  await until('the save', status + '.startsWith("Saved")');
  check('saved ' + JSON.stringify(file('train.py')), file('train.py').endsWith('rate = "学習率"'));
  check('a saved tab stays marked', await page.evaluate('document.querySelector(".tv-tab-unsaved") === null'));

  // Another program writes the file.
  writeFileSync(dir + '/train.py', 'other = 1\n');
  await type('!');
  await press('s', command, 'KeyS');
  await until('the conflict', 'document.querySelector(".tv-editor-notice")?.hidden === false');
  check('a conflict overwrote the file', file('train.py') === 'other = 1\n');
  await click('Show changes', '.tv-editor-notice');
  await until('the differences', 'document.querySelector(".cm-deletedChunk")?.textContent.includes("other = 1")');
  await shoot('conflict');
  await click('Overwrite', '.tv-editor-notice');
  await until('the overwrite', status + '.startsWith("Saved")');
  check('overwrote with ' + JSON.stringify(file('train.py')), file('train.py').endsWith('学習率"!'));
  await until('no differences', 'document.querySelector(".cm-deletedChunk") === null');
  await click('Show changes', '.tv-editor > .tv-tab-title');

  // Reload takes the other program's text.
  writeFileSync(dir + '/train.py', 'other = 2\n');
  await endOfFile();
  await type('?');
  await press('s', command, 'KeyS');
  await until('the second conflict', 'document.querySelector(".tv-editor-notice")?.hidden === false');
  await click('Reload', '.tv-editor-notice');
  await until('the reload', 'document.querySelector(".cm-content").textContent.includes("other = 2")');
  check('a reload is unsaved', await page.evaluate('document.querySelector(".tv-tab-unsaved") === null'));

  await click('Find', '.tv-editor > .tv-tab-title');
  await until('the search panel', 'document.querySelector(".cm-search input") !== null');
  await press('Escape');

  // Vim keys: a line added, :w, and :q.
  await click('Vim', '.tv-editor > .tv-tab-title');
  await until('Vim', 'document.querySelector(".cm-vimMode") !== null');
  for (const key of ['g', 'g', 'O']) await press(key);
  for (const key of 'first = 0') await press(key);
  // Escape leaves insert mode even with a completion open.
  for (const key of ' fir') await press(key);
  await until('a completion', 'document.querySelector(".cm-tooltip-autocomplete") !== null');
  await shoot('completion');
  await press('Escape');
  for (const key of [':', 'w', 'Enter']) { await press(key); await sleep(50); }
  await until(':w', status + '.startsWith("Saved")');
  check(':w saved ' + JSON.stringify(file('train.py')), file('train.py') === 'first = 0 fir\nother = 2\n');
  await shoot('vim');
  for (const key of [':', 'q', 'Enter']) { await press(key); await sleep(50); }
  await until(':q', 'document.querySelector(".tv-editor") === null && document.querySelector(".tv-text").textContent.includes("first = 0")');
  check('the Vim choice was not kept', await page.evaluate('localStorage.getItem("rotari-edit-vim") === "on"'));
  await page.evaluate('localStorage.setItem("rotari-edit-vim", "off")');
  check('asked without a reason: ' + await page.evaluate('JSON.stringify(asked)'), await page.evaluate('asked.length === 1'));

  // A table's own file, edited as text, is read again once saved.
  await page.send('Page.navigate', { url: base + '/tableview/?' + source + '&child=scores.csv' });
  await until('the table', button('Edit as text', '#tv-toolbar') + ' !== undefined');
  await click('Edit as text', '#tv-toolbar');
  await until('the table as text', 'document.querySelector(".cm-content")?.textContent.includes("alpha,1")');
  await endOfFile();
  await type('beta,2\n');
  await press('s', command, 'KeyS');
  await until('the new row', '[...document.querySelectorAll("#tv-table tbody tr")].some((row) => row.textContent.includes("beta"))');

  // Unsaved text stays when the table moves to another row, and closing its tab asks.
  await open('');
  await page.evaluate('openRowFile(rows.rows.find((row) => row.cells[0].startsWith("a.")), 0)');
  await until('the first file', button('Edit') + ' !== undefined');
  await click('Edit');
  await until('its editor', 'document.querySelector(".cm-content") !== null');
  await endOfFile();
  await type('unsaved');
  await page.evaluate('document.activeElement.blur(); moveRow(1)');
  await until('the next file beside it', 'document.querySelectorAll(".tv-tab").length === 2 && document.querySelector(".tv-tab-current").textContent.includes("b.")');
  check('the unsaved tab lost its mark', await page.evaluate('document.querySelector(".tv-tab-unsaved")?.textContent.includes("a.") === true'));
  await page.evaluate('answer = false; asked.length = 0; document.querySelector(".tv-tab-unsaved .tv-tab-close").click()');
  check('closing an unsaved tab', await page.evaluate('asked.length === 1 && document.querySelectorAll(".tv-tab").length === 2'));
  await page.evaluate('answer = true; document.querySelector(".tv-tab-unsaved .tv-tab-close").click()');
  check('closing after agreeing', await page.evaluate('document.querySelectorAll(".tv-tab").length === 1'));
  check('an unsaved file changed', file('a.txt') === 'a\n');

  // What cannot be edited says why and stays on show.
  await page.send('Page.navigate', { url: base + '/tableview/?' + source + '&child=mixed.txt' });
  await until('its table', button('Edit as text', '#tv-toolbar') + ' !== undefined');
  await click('Edit as text', '#tv-toolbar');
  await until('the reason', 'document.querySelector("#tv-panes").textContent.includes("mixes line endings")');
  const seen = await page.evaluate('seen');
  check('the page reported ' + JSON.stringify(seen), seen.length === 0);
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestTableViewerEditorInBrowser drives the editor in a real browser: it loads on demand
// under the page's policy, saves, settles a conflict, takes Vim keys, and never drops
// unsaved text without asking.
func TestTableViewerEditorInBrowser(t *testing.T) {
	covers(t, "WEB-117")
	chrome, node, helper := browserCheckTools(t)
	e := terminalEnv(t)
	base := e.StartWeb("--allow-terminal")
	dir := filepath.Join(e.Root, "edited")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"train.py": "def train():\n    return 1\n", "scores.csv": "name,score\nalpha,1\n",
		"a.txt": "a\n", "b.txt": "b\n", "mixed.txt": "a\r\nb\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	input, err := json.Marshal(map[string]string{"chrome": chrome, "base": base, "token": launchToken, "source": editSource(t, e, base, dir), "dir": dir, "shots": os.Getenv("ROTARI_TEST_SHOTS")})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", tableViewEditBrowserCheck, helper, path).CombinedOutput()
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
