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

func fileChange(t *testing.T, op, path, to string) string {
	t.Helper()
	change := map[string]string{"op": op, "path": path}
	if to != "" {
		change["to"] = to
	}
	body, err := json.Marshal(change)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// The Table viewer makes, moves, and deletes entries of the directory it shows, never
// replaces one, and leaves rotari's state and everything outside alone.
func TestTableViewerChangesFiles(t *testing.T) {
	covers(t, "WEB-118")
	e := terminalEnv(t)
	e.CreateFinishedRun()
	base := e.StartWeb("--allow-terminal")
	dir := filepath.Join(e.Root, "files here")
	other := filepath.Join(dir, "other state", "projects", "p")
	for _, sub := range []string{filepath.Join(dir, "sub"), other} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(e.Root, "outside.txt")
	for path, content := range map[string]string{
		filepath.Join(dir, "a.txt"):        "a\n",
		filepath.Join(dir, "b.txt"):        "b\n",
		filepath.Join(other, "queue.json"): "{}",
		outside:                            "outside\n",
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link.txt")); err != nil {
		t.Fatal(err)
	}
	source := editSource(t, e, base, dir)
	address := base + "/tableview/api/files?" + source
	change := func(op, path, to string) support.HTTPResult {
		t.Helper()
		return api(e, http.MethodPost, address, fileChange(t, op, path, to))
	}
	listed := func(name string) bool {
		t.Helper()
		answer := api(e, http.MethodGet, base+"/tableview/api/rows?view=files&"+source, "")
		if answer.Status != http.StatusOK {
			t.Fatalf("rows: (%d, %s)", answer.Status, answer.Body)
		}
		return strings.Contains(answer.Body, `"`+name)
	}
	exists := func(path string) bool {
		_, err := os.Lstat(path)
		return err == nil
	}

	// Each change shows in the listing at once.
	listed("a.txt")
	for _, step := range []struct{ op, path, to, there, gone string }{
		{"create", "new.py", "", "new.py", ""},
		{"mkdir", "made", "", "made", ""},
		{"move", "new.py", "renamed.py", "renamed.py", "new.py"},
		{"move", "renamed.py", "made/renamed.py", "made", "renamed.py"},
		{"move", "link.txt", "moved-link.txt", "moved-link.txt", "link.txt"},
		{"delete", "moved-link.txt", "", "", "moved-link.txt"},
		{"delete", "made", "", "", "made"},
	} {
		if answer := change(step.op, step.path, step.to); answer.Status != http.StatusOK {
			t.Fatalf("%s %s %s: (%d, %s)", step.op, step.path, step.to, answer.Status, answer.Body)
		}
		if step.there != "" && !listed(step.there) {
			t.Errorf("after %s %s the listing lacks %s", step.op, step.path, step.there)
		}
		if step.gone != "" && listed(step.gone) {
			t.Errorf("after %s %s the listing still has %s", step.op, step.path, step.gone)
		}
	}
	if !exists(outside) {
		t.Error("deleting a link deleted its target")
	}

	for name, test := range map[string]struct {
		op, path, to string
		status       int
	}{
		"make over a file":        {"create", "a.txt", "", http.StatusConflict},
		"make over a directory":   {"mkdir", "sub", "", http.StatusConflict},
		"move over a file":        {"move", "a.txt", "b.txt", http.StatusConflict},
		"move what is gone":       {"move", "gone", "x", http.StatusNotFound},
		"move to no directory":    {"move", "a.txt", "none/a.txt", http.StatusNotFound},
		"delete what is gone":     {"delete", "gone", "", http.StatusNotFound},
		"outside":                 {"delete", "../outside.txt", "", http.StatusBadRequest},
		"move outside":            {"move", "a.txt", "../a.txt", http.StatusBadRequest},
		"an absolute path":        {"delete", outside, "", http.StatusBadRequest},
		"the directory itself":    {"delete", ".", "", http.StatusBadRequest},
		"no path":                 {"delete", "", "", http.StatusBadRequest},
		"move to nothing":         {"move", "a.txt", "", http.StatusBadRequest},
		"delete with a to":        {"delete", "a.txt", "b", http.StatusBadRequest},
		"an unknown op":           {"copy", "a.txt", "", http.StatusBadRequest},
		"a saved environment":     {"create", "saved_environment.json", "", http.StatusForbidden},
		"make in a project":       {"create", "other state/projects/p/x", "", http.StatusUnprocessableEntity},
		"delete a project's file": {"delete", "other state/projects/p/queue.json", "", http.StatusUnprocessableEntity},
		"delete a project":        {"delete", "other state/projects/p", "", http.StatusUnprocessableEntity},
		"move a state directory":  {"move", "other state", "x", http.StatusUnprocessableEntity},
	} {
		if answer := change(test.op, test.path, test.to); answer.Status != test.status {
			t.Errorf("%s: (%d, %s), want %d", name, answer.Status, answer.Body, test.status)
		}
	}

	// The server's own basedir, and what holds it, by way of its parent directory.
	parent := editSource(t, e, base, filepath.Dir(e.Root))
	if answer := api(e, http.MethodPost, base+"/tableview/api/files?"+parent, fileChange(t, "delete", filepath.Base(e.Root), "")); answer.Status != http.StatusUnprocessableEntity {
		t.Fatalf("deleting what holds the basedir: (%d, %s), want 422", answer.Status, answer.Body)
	}

	body := fileChange(t, "delete", "a.txt", "")
	for name, test := range map[string]struct {
		headers map[string]string
		status  int
	}{
		"another site":       {map[string]string{"X-Rotari-Token": launchToken, "Origin": "http://evil.example", "Content-Type": "application/json"}, http.StatusForbidden},
		"not JSON":           {map[string]string{"X-Rotari-Token": launchToken, "Content-Type": "text/plain"}, http.StatusUnsupportedMediaType},
		"no token":           {map[string]string{"X-Rotari-Token": "wrong", "Content-Type": "application/json"}, http.StatusUnauthorized},
		"a plain HTTP proxy": {map[string]string{"X-Rotari-Token": launchToken, "X-Forwarded-For": "192.0.2.1", "Content-Type": "application/json"}, http.StatusForbidden},
	} {
		if answer := e.HTTPDo(http.MethodPost, address, test.headers, body); answer.Status != test.status {
			t.Errorf("%s: (%d, %s), want %d", name, answer.Status, answer.Body, test.status)
		}
	}
	for _, path := range []string{filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt"), filepath.Join(other, "queue.json"), outside} {
		if !exists(path) {
			t.Errorf("a refused change lost %s", path)
		}
	}
}

// Without the terminal nothing is changed: not with job control, and not by rotari
// tableview.
func TestTableViewerChangesFilesOnlyWithTheTerminal(t *testing.T) {
	covers(t, "WEB-118")
	e := support.NewEnv(t)
	e.CreateFinishedRun()
	dir := filepath.Join(e.Root, "kept")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(dir, "note.md")
	if err := os.WriteFile(note, []byte("kept\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, base := range map[string]string{
		"rotari web":       e.StartWeb("--allow-terminal=false") + "/tableview/",
		"rotari tableview": strings.TrimSuffix(e.StartTableView(dir), "/") + "/",
	} {
		headers := map[string]string{"Content-Type": "application/json", "Origin": strings.TrimSuffix(strings.TrimSuffix(base, "/tableview/"), "/")}
		if token := support.WebTokenFor(base); token != "" {
			headers["X-Rotari-Token"] = token
		}
		if answer := e.HTTPDo(http.MethodPost, base+"api/files", headers, fileChange(t, "delete", "note.md", "")); answer.Status != http.StatusForbidden || !strings.Contains(answer.Body, "--allow-terminal") {
			t.Errorf("%s: (%d, %s), want 403 naming --allow-terminal", name, answer.Status, answer.Body)
		}
	}
	if _, err := os.Stat(note); err != nil {
		t.Error(err)
	}
}

const tableViewFilesBrowserCheck = `
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, source, dir, shots } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
const check = (what, ok) => { if (!ok) failures.push(what); };
const there = (name) => existsSync(dir + '/' + name);
const script = 'window.seen = []; window.asked = []; window.answer = true; window.name_ = null;' +
  'document.addEventListener("securitypolicyviolation", (event) => seen.push("policy: " + event.violatedDirective + " " + event.blockedURI));' +
  'window.addEventListener("error", (event) => seen.push("error: " + event.message));' +
  'window.addEventListener("unhandledrejection", (event) => seen.push("rejection: " + event.reason));' +
  'window.confirm = (question) => { asked.push(question); return answer; };' +
  'window.alert = (message) => { asked.push(message); };' +
  'window.prompt = (question, value) => { asked.push(question + "|" + value); return name_; };';
await withPage(cdp, base + '/_auth/login?next=/activity', {
  width: 1280, height: 900, settleMs: 200,
  beforeNavigate: (page) => page.send('Page.addScriptToEvaluateOnNewDocument', { source: script }),
}, async (page) => {
  const until = async (what, expression) => {
    for (const deadline = Date.now() + 15000; Date.now() < deadline; await sleep(50)) {
      try { if (await page.evaluate(expression)) return; } catch {}
    }
    throw new Error('timed out waiting for ' + what + '; the page shows: ' + await page.evaluate('document.body.innerText + JSON.stringify([seen, asked])').catch(() => '(not available)'));
  };
  const q = JSON.stringify;
  const press = async (key, code = key, keyCode = 0) => {
    const event = { key, code, windowsVirtualKeyCode: keyCode };
    await page.send('Input.dispatchKeyEvent', { type: 'keyDown', ...event });
    await page.send('Input.dispatchKeyEvent', { type: 'keyUp', ...event });
  };
  const button = (label, within) => '[...document.querySelectorAll(' + q(within + ' button') + ')].find((item) => item.textContent === ' + q(label) + ')';
  const click = (label, within) => page.evaluate(button(label, within) + '.click()');
  const answer = (text) => page.evaluate('name_ = ' + q(text) + '; asked.length = 0');
  const asked = () => page.evaluate('asked.join("\\n")');
  const menuOf = (path) => 'document.querySelector(' + q('[aria-label="Rename, move, or delete ' + path + '"]') + ')';
  const choose = async (path, item) => {
    await page.evaluate(menuOf(path) + '.click()');
    await click(item, '#tv-entry-menu');
  };
  const row = (path) => menuOf(path) + ' !== null';
  const shoot = async (name) => {
    if (!shots) return;
    const { data } = await page.send('Page.captureScreenshot', { format: 'png' });
    writeFileSync(shots + '/' + name + '.png', Buffer.from(data, 'base64'));
  };
  const open = async (child, ready) => {
    await page.send('Page.navigate', { url: base + '/tableview/?' + source + (child ? '&child=' + child : '') });
    await until('the page of ' + (child || 'the directory'), 'location.pathname === "/tableview/" && ' + ready);
  };
  const typeAtEnd = async (text) => {
    await page.evaluate('(() => { const view = [...tabViews.values()].find((item) => item.editor && item.root.isConnected).editor.view; view.focus(); view.dispatch({ selection: { anchor: view.state.doc.length } }); })()');
    await page.send('Input.insertText', { text });
  };
  const tabs = '[...document.querySelectorAll(".tv-tab")].map((item) => item.textContent).join("|")';

  await until('sign-in', 'document.querySelector("#password") !== null');
  await page.evaluate('document.querySelector("#password").value = ' + q(token) + '; document.querySelector("form").submit()');
  await until('the page', 'location.pathname === "/activity"');
  await open('', row('a.txt'));

  // A new file opens in the editor.
  await answer('new.py');
  await click('New file', '#tv-toolbar');
  await until('the new file', row('new.py') + ' && document.querySelector(".cm-content") !== null');
  check('the new file is not there', there('new.py'));
  check('the new row is not current', await page.evaluate('currentRow()?.cells[0] === "new.py"'));
  await typeAtEnd('x = 1');

  // Unsaved text holds a rename back.
  await answer('other.py');
  await choose('new.py', 'Rename…');
  await until('the refusal', 'document.body.innerText.includes("Save or drop the changes")');
  check('renamed with unsaved text', there('new.py') && !there('other.py'));
  await page.evaluate('[...tabViews.values()].find((item) => item.editor).editor.save()');
  await until('the save', 'document.querySelector(".tv-editor-status").textContent.startsWith("Saved")');
  await page.evaluate(menuOf('new.py') + '.click()');
  await shoot('menu');
  await click('Rename…', '#tv-entry-menu');
  await until('the renamed row', row('other.py') + ' && !(' + row('new.py') + ')');
  check('asked ' + await asked(), (await asked()).includes('|new.py'));
  check('the refusal stays after a rename', await page.evaluate('document.querySelector("#tv-error").hidden'));
  await until('its tab to follow', tabs + '.includes("other.py") && !' + tabs + '.includes("new.py") && document.querySelector("#tv-panes").textContent.includes("x = 1")');

  // The event of a scroll made just before the menu opens comes after it, and leaves it open;
  // one that moves the row away from the menu closes it.
  const menuAfter = (action) => page.evaluate('(async () => { const main = document.querySelector(".tv-main"); const before = main.scrollTop; ' + action +
    '; await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done))); return [main.scrollTop !== before, document.querySelector("#tv-entry-menu") !== null]; })()');
  const scroll = 'main.scrollTop += main.scrollTop > 0 ? -1 : 1';
  const late = await menuAfter(scroll + '; ' + menuOf('a.txt') + '.click()');
  check('scrolled before the menu, which is open: ' + late, late.join() === 'true,true');
  const moved = await menuAfter(scroll);
  check('scrolled under the menu, which is open: ' + moved, moved.join() === 'true,false');

  // A folder, a move into it, and the folder's own rename with the file open.
  await answer('made');
  await click('New folder', '#tv-toolbar');
  await until('the folder', row('made'));
  await answer('/made/');
  await choose('other.py', 'Move…');
  await until('the move', '!(' + row('other.py') + ')');
  check('not moved', there('made/other.py'));
  await answer('kept');
  await page.evaluate('setCurrentRow(rows.rows.find((row) => row.directory === "made")); document.activeElement.blur()');
  await press('F2', 'F2', 113);
  await until('the renamed folder', row('kept') + ' && !(' + row('made') + ')');
  await until('the tab in it', 'document.querySelector("#tv-panes").textContent.includes("x = 1")');
  check('the tab is of ' + await page.evaluate('JSON.stringify(allPanes()[0].tabs[0].media)'), await page.evaluate('tabEntry(allPanes()[0].tabs[0].media) === "kept/other.py"'));

  // A name in use changes nothing and says so.
  await answer('b.txt');
  await choose('a.txt', 'Rename…');
  await until('the refusal of a name in use', 'document.body.innerText.includes("Cannot rename a.txt")');
  check('a file was replaced', readFileSync(dir + '/b.txt', 'utf8') === 'b\n');

  // Deleting asks; the folder's tab closes with it.
  await page.evaluate('answer = false; asked.length = 0; document.activeElement.blur(); setCurrentRow(rows.rows.find((row) => row.cells[0] === "a.txt"))');
  await press('Delete', 'Delete', 46);
  await until('the question', 'asked.length === 1');
  check('deleted without agreement', there('a.txt'));
  await page.evaluate('answer = true; asked.length = 0');
  await choose('kept', 'Delete…');
  await until('the deletion', '!(' + row('kept') + ')');
  check('asked ' + await asked(), (await asked()).includes('the 1 entry in it'));
  check('the folder is there', !there('kept'));
  check('its tab stays: ' + await page.evaluate(tabs), await page.evaluate(tabs + ' === ""'));

  // A file's own page follows its rename, and goes up once the file is deleted.
  await open('sub/c.md', menuOf('sub/c.md') + ' !== null');
  await answer('kept.md');
  await choose('sub/c.md', 'Rename…');
  await until('the refusal on a file\'s page', 'asked.some((text) => text.startsWith("Cannot rename"))');
  await answer('d.md');
  await choose('sub/c.md', 'Rename…');
  await until('the page of the new name', 'new URLSearchParams(location.search).get("child") === "sub/d.md" && ' + menuOf('sub/d.md') + ' !== null');
  check('not renamed', there('sub/d.md') && !there('sub/c.md'));
  await until('its text', 'document.querySelector("#tv-panes").textContent.includes("heading")');
  await shoot('file');
  await choose('sub/d.md', 'Delete…');
  await until('the directory', 'new URLSearchParams(location.search).get("child") === "sub" && ' + button('New file', '#tv-toolbar') + ' !== undefined');
  check('not deleted', !there('sub/d.md'));

  // In a directory below the source, a new file goes there.
  await answer('deep.txt');
  await click('New file', '#tv-toolbar');
  await until('the editor', 'document.querySelector(".cm-content") !== null');
  check('the file is elsewhere', there('sub/deep.txt'));
  const seen = await page.evaluate('seen');
  check('the page reported ' + q(seen), seen.length === 0);
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestTableViewerFilesInBrowser drives the page's own controls: a new file to edit, renames
// and moves that open tabs follow, and deletions that ask.
func TestTableViewerFilesInBrowser(t *testing.T) {
	covers(t, "WEB-118")
	chrome, node, helper := browserCheckTools(t)
	e := terminalEnv(t)
	base := e.StartWeb("--allow-terminal")
	dir := filepath.Join(e.Root, "files")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"a.txt": "a\n", "b.txt": "b\n", "sub/c.md": "# heading\n", "sub/kept.md": "kept\n"} {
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
	output, err := exec.Command(node, "--input-type=module", "-e", tableViewFilesBrowserCheck, helper, path).CombinedOutput()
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
