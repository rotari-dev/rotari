package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func writeNoteDocument(t *testing.T, e *support.Env, name string, files map[string]string) string {
	t.Helper()
	dir := filepath.Join(e.Root, name)
	for file, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

type noteDocument struct {
	Entry string `json:"entry"`
	Base  string `json:"base"`
	Files []struct {
		Path string `json:"path"`
	} `json:"files"`
}

// TestNoteDocuments keeps a directory as a note of a run, and checks that the
// files of each revision open with the ticket the Web API gives a signed-in
// reader, and only those, apart from rotari's origin, until the reader signs
// out.
func TestNoteDocuments(t *testing.T) {
	covers(t, "WEB-115")
	e := support.NewEnv(t)
	run := e.CreateFinishedRun().RunID
	dir := writeNoteDocument(t, e, "report", map[string]string{
		"index.html": "<!DOCTYPE html><html><HEAD><title>r</title></HEAD><body>first</body></html>", "sub/index.html": "<p>sub", "data.json": "{}", "a b.pdf": "%PDF-", ".env": "secret",
	})
	added := e.MustRotari("notes", "add", "--page", run, "--from", dir, "--title", "Report", "--json")
	note := decodeNote(t, "notes add --from", added.Stdout)
	if note.Note.Text != "" || !strings.Contains(added.Stdout, "left out 1 hidden") {
		t.Fatalf("added = %s", added.Stdout)
	}
	writeNoteDocument(t, e, "report", map[string]string{"index.html": "second"})
	e.MustRotari("notes", "update", note.Note.ID, "--from", dir)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if shown := e.MustRotari("show", "-r", run, "--no-pager").Stdout; !strings.Contains(shown, "Document: index.html (4 files") {
		t.Errorf("show does not name the document:\n%s", shown)
	}

	base := e.StartWeb("--allow-control=false")
	open := func(query string) noteDocument {
		t.Helper()
		result := e.HTTPGet(base + "/api/note-document?page=" + url.QueryEscape(note.Page) + "&id=" + note.Note.ID + query)
		var document noteDocument
		if err := json.Unmarshal([]byte(result.Body), &document); err != nil || result.Status != http.StatusOK || document.Base == "" {
			t.Fatalf("document%s = %d %s", query, result.Status, result.Body)
		}
		return document
	}
	// Not signed in, as the sandboxed frame's requests are.
	get := func(address string) (*http.Response, string) {
		t.Helper()
		request, err := http.NewRequest(http.MethodGet, base+address, nil)
		if err != nil {
			t.Fatal(err)
		}
		return roundTripNoteFile(t, request)
	}
	now, first := open(""), open("&revision=1")
	if now.Entry != "index.html" || len(now.Files) != 4 || now.Base == first.Base {
		t.Fatalf("documents = %+v, %+v", now, first)
	}
	for _, test := range []struct{ address, want, contentType string }{
		{now.Base, "second", "text/html"}, {now.Base + "index.html", "second", "text/html"},
		{first.Base + "index.html", "first", "text/html"}, {now.Base + "sub/", "<p>sub", "text/html"},
		{now.Base + "data.json", "{}", "application/json"}, {now.Base + "a%20b.pdf", "%PDF-", "application/pdf"},
	} {
		response, body := get(test.address)
		if response.StatusCode != http.StatusOK || !strings.Contains(body, test.want) || !strings.HasPrefix(response.Header.Get("Content-Type"), test.contentType) {
			t.Errorf("%s = %d %q %s", test.address, response.StatusCode, response.Header.Get("Content-Type"), body)
		}
		policy := response.Header.Get("Content-Security-Policy")
		if test.contentType != "application/pdf" && (!strings.HasPrefix(policy, "sandbox ") || strings.Contains(policy, "allow-same-origin") || strings.Contains(policy, "http")) {
			t.Errorf("%s has the policy %q", test.address, policy)
		}
		if response.Header.Get("Referrer-Policy") != "no-referrer" || response.Header.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s has the headers %v", test.address, response.Header)
		}
	}
	if response, _ := get(now.Base + "sub"); response.StatusCode != http.StatusFound || response.Header.Get("Location") != now.Base+"sub/" {
		t.Errorf("a directory = %d %q", response.StatusCode, response.Header.Get("Location"))
	}
	for address, want := range map[string]int{
		now.Base + ".env": http.StatusNotFound, now.Base + "none": http.StatusNotFound,
		now.Base + "..%2f..%2fnotes.jsonl":   http.StatusNotFound,
		"/_note_files/NOTATICKET/index.html": http.StatusUnauthorized, "/api/note-document": http.StatusUnauthorized,
	} {
		if response, body := get(address); response.StatusCode != want || strings.Contains(body, "secret") {
			t.Errorf("%s = %d %s, want %d", address, response.StatusCode, body, want)
		}
	}

	out, err := http.NewRequest(http.MethodPost, base+"/_auth/logout", nil)
	if err != nil {
		t.Fatal(err)
	}
	support.AuthorizeWebRequest(out)
	out.Header.Set("Origin", base)
	if response, body := roundTripNoteFile(t, out); response.StatusCode != http.StatusSeeOther {
		t.Fatalf("sign out = %d %s", response.StatusCode, body)
	}
	if response, _ := get(now.Base + "index.html"); response.StatusCode != http.StatusUnauthorized {
		t.Errorf("after signing out, the ticket gives %d", response.StatusCode)
	}
}

// roundTripNoteFile follows no redirect.
func roundTripNoteFile(t *testing.T, request *http.Request) (*http.Response, string) {
	t.Helper()
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(body)
}

const noteDocumentBrowserCheck = `
import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
const [helper, input] = process.argv.slice(1);
const { launchChrome, withPage, sleep } = await import(pathToFileURL(helper));
const { chrome, base, token, html, markdown } = JSON.parse(readFileSync(input, 'utf8'));
const { cdp, close } = await launchChrome(chrome);
const failures = [];
const address = (id) => '/note/?page=%2F&id=' + id;
await withPage(cdp, base + '/_auth/login?token=' + token + '&next=' + encodeURIComponent(address(html)), { width: 1000, height: 700, settleMs: 200 }, async (page) => {
  const until = async (what, expression) => {
    let last;
    for (const deadline = Date.now() + 20000; Date.now() < deadline; await sleep(50)) {
      try { last = await page.evaluate(expression); if (last) return last; } catch {}
    }
    throw new Error('timed out waiting for ' + what + ': ' + await page.evaluate('location.href + " " + document.body.innerText'));
  };
  const click = async (top) => {
    const y = top + await page.evaluate('document.querySelector("#note-main iframe").getBoundingClientRect().top');
    for (const type of ['mousePressed', 'mouseReleased'])
      await page.send('Input.dispatchMouseEvent', { type, x: 50, y, button: 'left', clickCount: 1 });
  };
  await until('the frame', 'document.querySelector("#note-main iframe") !== null');
  await page.evaluate('addEventListener("message", (event) => { if (event.data.check) window.seen = event.data.check; }); window.open = (url) => { window.opened = url; return null; }; 0');
  const seen = await until('the document', 'window.seen && Object.keys(window.seen).length === 8 && JSON.stringify(window.seen)');
  const want = { origin: 'null', style: 'rgb(1, 2, 3)', image: 10, script: 'ran', data: 'read', storage: 'kept', api: 'blocked', network: 'blocked' };
  for (const [name, value] of Object.entries(want))
    if (JSON.parse(seen)[name] !== value) failures.push(name + ' is ' + JSON.parse(seen)[name] + ', want ' + value);
  await click(60);
  const opened = await until('the outside link', 'window.opened');
  if (opened !== 'https://example.com/outside') failures.push('opened ' + opened);
  await click(20);
  await until('the second page', 'location.hash === "#sub/second.html"');
  await page.evaluate('location.hash = "#table.csv"');
  await until('the table', 'document.querySelectorAll("#note-main td").length === 2');
  await page.evaluate('location.href = ' + JSON.stringify(address(markdown)));
  await until('the picture', 'document.querySelector("#note-main img")?.naturalWidth === 10');
  if (await page.evaluate('document.querySelector("#note-main script") !== null')) failures.push('Markdown made a script');
  await page.evaluate('document.querySelector("#note-main a").click()');
  await until('the next page', 'document.querySelector("#note-main h2")?.id === "詳細" && location.hash.startsWith("#two.md")');
  await page.evaluate('location.href = "/projects/"');
  await until('the Notes button', '/2/.test(document.getElementById("notes-button")?.textContent)');
  await page.evaluate('document.getElementById("notes-button").click()');
  if (await until('the link to the document', 'document.querySelectorAll("#notes-list .note-document").length') !== 2) failures.push('the dialog does not link both documents');
}).catch((error) => { failures.push(error.stack || String(error)); });
await close();
console.log(JSON.stringify({ failures }));
process.exit(0);
`

// TestNoteDocumentInBrowser opens an HTML and a Markdown document in a browser
// signed in with a cookie: the HTML's own files load and its scripts run,
// without reaching rotari's API or the network, and its links open.
func TestNoteDocumentInBrowser(t *testing.T) {
	covers(t, "WEB-115")
	chrome, node, helper := browserCheckTools(t)
	e := support.NewEnv(t)
	const picture = `<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"/>`
	html := writeNoteDocument(t, e, "html", map[string]string{
		"index.html": `<!doctype html><html><head><link rel="stylesheet" href="style.css"><script type="module" src="script.js"></script></head>
<body style="margin:0"><a href="sub/second.html">second</a><a href="https://example.com/outside">outside</a><img id="i" src="i.svg"></body></html>`,
		"style.css": "a { display: block; height: 40px; color: rgb(1, 2, 3) }", "i.svg": picture, "data.json": `{"data":"read"}`, "table.csv": "a,b\n1,2\n",
		"sub/second.html": "second",
		"script.js": `const check = { script: 'ran', origin };
check.style = getComputedStyle(document.querySelector('a')).color;
localStorage.setItem('a', 'kept'); check.storage = localStorage.getItem('a');
addEventListener('load', () => { check.image = document.getElementById('i').naturalWidth; });
fetch('data.json').then((answer) => answer.json()).then((answer) => { check.data = answer.data; });
fetch('/api/state').then(() => { check.api = 'read'; }, () => { check.api = 'blocked'; });
fetch('https://example.com/', { mode: 'no-cors' }).then(() => { check.network = 'sent'; }, () => { check.network = 'blocked'; });
setInterval(() => parent.postMessage({ check }, '*'), 50);`,
	})
	markdown := writeNoteDocument(t, e, "markdown", map[string]string{
		"index.md": "# One\n\n![p](i.svg) <script>1</script> [next](two.md#詳細)\n", "two.md": "# Two\n\n## 詳細\n", "i.svg": picture,
	})
	id := func(dir string) string {
		return decodeNote(t, "notes add --from", e.MustRotari("notes", "add", "--from", dir, "--json").Stdout).Note.ID
	}
	htmlID, markdownID := id(html), id(markdown)
	live := e.StartWeb()
	input, err := json.Marshal(map[string]any{"chrome": chrome, "base": live, "token": support.WebTokenFor(live), "html": htmlID, "markdown": markdownID})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "input.json")
	if err := os.WriteFile(path, input, 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command(node, "--input-type=module", "-e", noteDocumentBrowserCheck, helper, path).CombinedOutput()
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
