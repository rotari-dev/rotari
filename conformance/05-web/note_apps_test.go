package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// noteAppCommand runs this test binary as a service that answers at /.
func noteAppCommand() []string {
	return []string{"env", launchServiceRole + "=1", launchServiceAtRoot + "=1", os.Args[0]}
}

func newNoteApp(t *testing.T, e *support.Env, title string, command ...string) (note pageNoteChange, dir string) {
	t.Helper()
	dir = filepath.Join(e.Root, "app")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	args := append([]string{"notes", "add", "--page", "project/p1", "--app", dir, "--title", title, "--json", "what it shows", "--"}, command...)
	return decodeNote(t, "notes add --app", e.MustRotari(args...).Stdout), dir
}

type noteApp struct {
	Revision  int           `json:"revision"`
	Command   string        `json:"command"`
	Directory string        `json:"directory"`
	Reason    string        `json:"reason"`
	Launch    *launchRecord `json:"launch"`
}

func readNoteApp(t *testing.T, e *support.Env, base, id string) noteApp {
	t.Helper()
	var app noteApp
	result := api(e, http.MethodGet, base+"/api/note-app?page="+url.QueryEscape("project/p1")+"&id="+id, "")
	if err := json.Unmarshal([]byte(result.Body), &app); err != nil || result.Status != http.StatusOK {
		t.Fatalf("/api/note-app = (%d, %s)", result.Status, result.Body)
	}
	return app
}

// TestNoteAppStartsWhatItsNoteNames registers an app from the command line and
// checks that the Web API starts that command and no other: only of the
// revision that was shown, and only while no other user can write its files.
func TestNoteAppStartsWhatItsNoteNames(t *testing.T) {
	covers(t, "WEB-116")
	e := support.NewEnv(t)
	e.Setenv("ROTARI_WEB_AUTH_TOKEN", launchToken)
	note, dir := newNoteApp(t, e, "Explorer", noteAppCommand()...)
	id := note.Note.ID
	if shown := e.MustRotari("notes", "show", id).Stdout; !strings.Contains(shown, "App: env ") || !strings.Contains(shown, dir) {
		t.Errorf("notes show:\n%s", shown)
	}
	for _, args := range [][]string{
		{"--app", dir, "text"}, {"--app", dir, "text", "--"}, {"--app", "", "--", "x"},
		{"--app", dir, "--url", "https://example.com", "--", "x"}, {"--app", filepath.Join(dir, "none"), "--", "x"},
	} {
		if result := e.Rotari(append([]string{"notes", "add"}, args...)...); result.Code == 0 {
			t.Errorf("notes add %q succeeded: %s", args, result.Stdout)
		}
	}

	off := e.StartWeb("--allow-exec=false")
	if app := readNoteApp(t, e, off, id); !strings.Contains(app.Reason, "disabled") || !strings.Contains(app.Command, os.Args[0]) {
		t.Errorf("without --allow-exec: %+v", app)
	}
	start := func(base string, revision int, extra string) support.HTTPResult {
		return api(e, http.MethodPost, base+"/api/note-app", fmt.Sprintf(`{"page":"project/p1","id":%q,"revision":%d%s}`, id, revision, extra))
	}
	if result := start(off, 1, ""); result.Status != http.StatusForbidden {
		t.Errorf("start without --allow-exec = (%d, %s)", result.Status, result.Body)
	}

	base, _, _ := startWebProcess(t, e, "--allow-exec")
	// The Web API neither makes an app nor changes one.
	for method, body := range map[string]string{
		http.MethodPost: `{"page":"project/p1","text":"x","app":{"directory":"/","command":["id"]}}`,
		http.MethodPut:  fmt.Sprintf(`{"page":"project/p1","id":%q,"app":{"directory":"/","command":["id"]}}`, id),
	} {
		if result := api(e, method, base+"/api/notes", body); result.Status != http.StatusBadRequest || !strings.Contains(result.Body, "app") {
			t.Errorf("%s of an app = (%d, %s)", method, result.Status, result.Body)
		}
	}
	if result := start(base, 1, `,"command":["id"]`); result.Status != http.StatusBadRequest {
		t.Errorf("start with a command = (%d, %s)", result.Status, result.Body)
	}
	if result := api(e, http.MethodPut, base+"/api/notes", fmt.Sprintf(`{"page":"project/p1","id":%q,"text":"edited"}`, id)); result.Status != http.StatusOK {
		t.Fatalf("edit = (%d, %s)", result.Status, result.Body)
	}
	if result := start(base, 1, ""); result.Status != http.StatusConflict {
		t.Errorf("start of an old revision = (%d, %s)", result.Status, result.Body)
	}
	if err := os.Chmod(dir, 0o770); err != nil {
		t.Fatal(err)
	}
	if app := readNoteApp(t, e, base, id); !strings.Contains(app.Reason, "writable by group") {
		t.Errorf("in a directory of the group: %+v", app)
	}
	if result := start(base, 2, ""); result.Status != http.StatusUnprocessableEntity {
		t.Errorf("start in a directory of the group = (%d, %s)", result.Status, result.Body)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if launches := listLaunches(t, e, base); len(launches) != 0 {
		t.Fatalf("refused starts ran %+v", launches)
	}

	app := readNoteApp(t, e, base, id)
	if app.Reason != "" || app.Revision != 2 || app.Launch != nil {
		t.Fatalf("app = %+v", app)
	}
	launch := decodeLaunch(t, start(base, 2, ""))
	if launch = waitLaunch(t, e, base, launch.ID, func(launch launchRecord) bool { return launch.State != "starting" }); launch.State != "running" || launch.Name != "Explorer" {
		t.Fatalf("launch = %+v", launch)
	}
	if again := decodeLaunch(t, start(base, 2, "")); !again.Reused || again.ID != launch.ID {
		t.Errorf("a second start = %+v", again)
	}
	if running := readNoteApp(t, e, base, id); running.Launch == nil || running.Launch.ID != launch.ID {
		t.Errorf("while it runs: %+v", running)
	}
	if page := api(e, http.MethodGet, base+launch.BasePath+"/one?a=b", ""); page.Status != http.StatusOK || !strings.HasPrefix(page.Body, "path=/one query=a=b") {
		t.Errorf("page of the app = (%d, %s)", page.Status, page.Body)
	}
	// Another command under the same title is another launch.
	e.MustRotari(append([]string{"notes", "update", id, "--app", dir, "--", "env", "OTHER=1"}, noteAppCommand()[1:]...)...)
	if changed := readNoteApp(t, e, base, id); changed.Launch != nil || changed.Revision != 3 {
		t.Errorf("after the command changed: %+v", changed)
	}
	if other := decodeLaunch(t, start(base, 3, "")); other.Reused || other.ID == launch.ID {
		t.Errorf("start of the new command = %+v", other)
	}
}

const noteAppBrowserCheck = `
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, works, fails } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
const address = (id) => '/note/?page=project%2Fp1&id=' + id;
await withPage(cdp, base + '/_auth/login?token=' + token + '&next=' + encodeURIComponent(address(works)), { width: 1000, height: 700, settleMs: 200 }, async (page) => {
  const until = async (what, expression) => {
    let last;
    for (const deadline = Date.now() + 20000; Date.now() < deadline; await sleep(50)) {
      try { last = await page.evaluate(expression); if (last) return last; } catch {}
    }
    throw new Error('timed out waiting for ' + what + ': ' + await page.evaluate('location.href + " " + document.body.innerText'));
  };
  const button = (label) => '[...document.querySelectorAll("button")].find((item) => item.textContent === "' + label + '")';
  await until('the start button', button('Start app') + ' !== undefined');
  if (!(await page.evaluate('document.querySelector(".note-app pre").textContent')).includes('ROTARI_CONFORMANCE_LAUNCH_SERVICE_AT_ROOT=1')) failures.push('the command is not shown');
  const before = await page.evaluate('fetch("/api/launches").then((answer) => answer.json()).then((answer) => answer.launches.length)');
  if (before !== 0) failures.push('opening the note started ' + before);
  await page.evaluate(button('Start app') + '.click()');
  await until('the app', 'document.querySelector("#note-main iframe")?.contentDocument?.body?.innerText.startsWith("path=/ ")');
  await page.evaluate('location.reload()');
  await until('the running app after a reload', 'document.querySelector("#note-main iframe")?.contentDocument?.body?.innerText.startsWith("path=/ ")');
  await page.evaluate(button('Stop app') + '.click()');
  await until('the end', 'document.body.innerText.includes("The app was stopped.") && ' + button('Start app') + ' !== undefined');
  await page.evaluate('location.href = ' + JSON.stringify(address(fails)));
  await until('the other start button', 'document.title.startsWith("Broken") && ' + button('Start app') + ' !== undefined');
  await page.evaluate(button('Start app') + '.click()');
  await until('what it printed', 'document.querySelector(".note-app-log")?.textContent.includes("no such module")');
  await page.evaluate('location.href = "/project/p1"');
  await until('the Notes button', '/2/.test(document.getElementById("notes-button")?.textContent)');
  await page.evaluate('document.getElementById("notes-button").click()');
  await until('the links to the apps', 'document.querySelectorAll("#notes-list .note-document").length === 2');
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestNoteAppInBrowser opens a note with an app, starts it with its button,
// sees it in the page, and stops it; an app that fails shows what it printed.
func TestNoteAppInBrowser(t *testing.T) {
	covers(t, "WEB-116")
	chrome, node, helper := browserCheckTools(t)
	e := support.NewEnv(t)
	e.CreateFinishedRun()
	works, _ := newNoteApp(t, e, "Explorer", noteAppCommand()...)
	fails, _ := newNoteApp(t, e, "Broken", "sh", "-c", "echo no such module; exit 3")
	live := e.StartWeb("--allow-exec")
	input, err := json.Marshal(map[string]any{"chrome": chrome, "base": live, "token": support.WebTokenFor(live), "works": works.Note.ID, "fails": fails.Note.ID})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", noteAppBrowserCheck, helper, path).CombinedOutput()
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
