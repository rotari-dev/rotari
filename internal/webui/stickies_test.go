package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/stickies"
)

func stickiesRequest(handler http.Handler, method, page, body string) *httptest.ResponseRecorder {
	target := "/api/stickies?page=" + url.QueryEscape(page)
	request := httptest.NewRequest(method, target, strings.NewReader(body))
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, request)
	return recorder
}

// Sticky notes are saved per page, read back for that page only, and kept in
// the basedir where the CLI reads them.
func TestStickiesAPIRoundTrip(t *testing.T) {
	baseDir := t.TempDir()
	handler := siteFor(baseDir).handler()
	save := `{"page":"projects/demo","notes":[{"id":"a","text":"look at seed 2","color":"pink","x":10,"y":20}]}`
	if response := stickiesRequest(handler, http.MethodPost, "", save); response.Code != http.StatusOK {
		t.Fatalf("POST status = %d: %s", response.Code, response.Body)
	}
	response := stickiesRequest(handler, http.MethodGet, "projects/demo", "")
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "look at seed 2") {
		t.Fatalf("GET = %d: %s", response.Code, response.Body)
	}
	if other := stickiesRequest(handler, http.MethodGet, "projects/other", ""); strings.Contains(other.Body.String(), "seed 2") {
		t.Fatalf("another page shows the note: %s", other.Body)
	}
	pages, err := stickies.Pages(baseDir)
	if err != nil || len(pages) != 1 || pages[0].Page != "projects/demo" {
		t.Fatalf("Pages() = %#v, %v", pages, err)
	}
}

func TestStickiesAPIRejectsInvalidAndReadOnly(t *testing.T) {
	baseDir := t.TempDir()
	handler := siteFor(baseDir).handler()
	for name, body := range map[string]string{
		"unknown color": `{"page":"p","notes":[{"id":"a","color":"red"}]}`,
		"no page":       `{"notes":[]}`,
		"bad json":      `{`,
	} {
		if response := stickiesRequest(handler, http.MethodPost, "", body); response.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, response.Code)
		}
	}
	if response := stickiesRequest(handler, http.MethodDelete, "p", ""); response.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE status = %d, want 405", response.Code)
	}
	readOnly := site{Options: testOptions(baseDir, false)}.handler()
	save := `{"page":"p","notes":[{"id":"a","color":"yellow"}]}`
	if response := stickiesRequest(readOnly, http.MethodPost, "", save); response.Code != http.StatusForbidden {
		t.Errorf("read-only POST status = %d, want 403", response.Code)
	}
	if response := stickiesRequest(readOnly, http.MethodGet, "p", ""); response.Code != http.StatusOK {
		t.Errorf("read-only GET status = %d, want 200", response.Code)
	}
}

// The live Recent jobs page has the same Sign out, Stickies, and Launches
// controls as the application pages; its static export has none of them,
// since it has no server behind it.
func TestRecentJobsPageHasTheSharedTopBarControls(t *testing.T) {
	live := jobsPage(livePage{logout: true}, newJobsView("/", nil, nil, jobsSelection{}, true, false))
	for _, want := range []string{`action="/_auth/logout"`, `id="stickies-menu"`, `id="launches-button"`, "function showJobsPageLaunches", "function renderStickies"} {
		if !strings.Contains(live, want) {
			t.Errorf("live Recent jobs page lacks %s", want)
		}
	}
	if strings.Contains(live, "__ROTARI_") {
		t.Error("live Recent jobs page has an unreplaced placeholder")
	}
	static := jobsHTML("/", nil, nil, jobsSelection{}, false, false)
	for _, unwanted := range []string{`action="/_auth/logout"`, `id="stickies-menu"`, `id="launches-button"`, "renderStickies"} {
		if strings.Contains(static, unwanted) {
			t.Errorf("static Recent jobs page has %s", unwanted)
		}
	}
	if noAuth := jobsPage(livePage{}, newJobsView("/", nil, nil, jobsSelection{}, true, false)); strings.Contains(noAuth, `action="/_auth/logout"`) {
		t.Error("Sign out is offered without a sign-in")
	}
}

// The application page keeps the sidebar's sticky-note marks through every
// drawing of the sidebar, not only through a render of the page.
func TestApplicationPageMarksStickiesInTheSidebar(t *testing.T) {
	page := testSite().webHTML()
	for _, want := range []string{"function markSidebarStickies", "renderSidebar = function"} {
		if !strings.Contains(page, want) {
			t.Errorf("application page lacks %s", want)
		}
	}
}

// On the Recent jobs page, sidebar links of pages with notes carry a dot, the
// links of their parents a faint one, and the logo none; and the Stickies and
// Settings menus open independently of each other.
func TestRecentJobsPageMarksStickiesAndKeepsSettingsMenuWorking(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "jobs.html")
	page := jobsPage(livePage{}, newJobsView("/", []string{"alpha", "beta"}, nil, jobsSelection{}, true, false))
	if err := os.WriteFile(htmlPath, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const pages = [
  { page: 'project/alpha', notes: [{ id: 'a', text: 'check the seed 2 result carefully today', color: 'pink' }, { id: 'b', text: 'two', color: 'blue' }] },
  { page: 'project/beta/run/r1', notes: [{ id: 'c', text: 'deep', color: 'green' }] },
  { page: '/', notes: [{ id: 'd', text: 'home', color: 'orange' }] },
];
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  url: 'http://localhost/jobs/',
  runScripts: 'dangerously',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async url => {
      url = String(url);
      if (url === '/api/stickies?all_basedirs=1') return { ok: true, json: async () => ({ basedirs: [{ id: 'here', path: '/state/here', current: true, parent: 'state', name: 'here', pages }] }) };
      if (url.startsWith('/api/stickies?page=')) return { ok: true, json: async () => ({ page: 'jobs', notes: [] }) };
      if (url.startsWith('/api/notifications')) return { ok: true, json: async () => ({ entries: [], basedirs: {}, muted: { basedirs: [], projects: {} } }) };
      return { ok: false, json: async () => ({}), text: async () => '' };
    };
  },
});
const fail = message => { console.error(message); process.exit(1); };
setTimeout(() => {
  const document = dom.window.document;
  const link = text => [...document.querySelectorAll('.sidebar a')].find(a => a.textContent.trim().startsWith(text));
  const pin = a => a && a.querySelector('.sticky-pin');
  if (!pin(link('alpha')) || !pin(link('alpha')).classList.contains('sticky-pin-pink')) fail('alpha has no pink dot');
  if (!pin(link('alpha')).title.includes('check the seed 2 result') || !pin(link('alpha')).title.includes('+1 more')) fail('alpha dot title: ' + pin(link('alpha')).title);
  if (!pin(link('beta')) || !pin(link('beta')).classList.contains('sticky-pin-below')) fail('beta has no faint dot for the note below it');
  if (!pin(link('All projects')) || !pin(link('All projects')).classList.contains('sticky-pin-orange')) fail('All projects has no dot');
  if (pin(document.querySelector('.sidebar-brand'))) fail('the logo carries a dot');
  if (document.getElementById('stickies-button').textContent !== 'Stickies (4)') fail('count: ' + document.getElementById('stickies-button').textContent);
  const settings = document.getElementById('settings-panel');
  const stickies = document.getElementById('stickies-panel');
  document.getElementById('settings-button').click();
  if (settings.hidden) fail('Settings does not open beside Stickies');
  document.getElementById('stickies-button').click();
  if (stickies.hidden) fail('Stickies does not open');
  if (!settings.hidden) fail('opening Stickies leaves Settings open');
  document.getElementById('settings-button').click();
  if (settings.hidden) fail('Settings does not open after Stickies');
  if (errors.length) fail(errors.join('\n'));
  process.exit(0);
}, 100);
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("Recent jobs page stickies check failed: %v\n%s", err, output)
	}
}

// A save that says which notes the browser has seen keeps a note put on the
// page since, as by `rotari stickies add`, and answers with it; a save without
// `seen` still replaces the page's notes.
func TestStickiesAPISaveKeepsNotesTheBrowserHasNotSeen(t *testing.T) {
	baseDir := t.TempDir()
	handler := siteFor(baseDir).handler()
	loaded := `{"page":"p","notes":[{"id":"a","text":"mine","color":"pink","x":10,"y":20}]}`
	if response := stickiesRequest(handler, http.MethodPost, "", loaded); response.Code != http.StatusOK {
		t.Fatalf("POST = %d: %s", response.Code, response.Body)
	}
	added, err := stickies.Add(baseDir, "p", "from an agent")
	if err != nil {
		t.Fatal(err)
	}
	moved := `{"page":"p","notes":[{"id":"a","text":"mine","color":"pink","x":90,"y":20}],"seen":["a"]}`
	response := stickiesRequest(handler, http.MethodPost, "", moved)
	if response.Code != http.StatusOK || !strings.Contains(response.Body.String(), added.ID) {
		t.Fatalf("POST with seen = %d: %s", response.Code, response.Body)
	}
	if notes, _ := stickies.Load(baseDir, "p"); len(notes) != 2 || notes[0].X != 90 || notes[1].ID != added.ID {
		t.Fatalf("notes after a save with seen = %#v", notes)
	}
	if response := stickiesRequest(handler, http.MethodPost, "", moved[:len(moved)-len(`,"seen":["a"]}`)]+"}"); response.Code != http.StatusOK {
		t.Fatalf("POST without seen = %d: %s", response.Code, response.Body)
	}
	if notes, _ := stickies.Load(baseDir, "p"); len(notes) != 1 {
		t.Fatalf("a save without seen did not replace the notes: %#v", notes)
	}
}

// The browser sends the IDs of the notes it has seen with every save, shows a
// note the server kept that it had not seen, and counts it as seen, so
// deleting it later removes it.
func TestStickiesBrowserKeepsAndShowsNotesAddedElsewhere(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "jobs.html")
	page := jobsPage(livePage{}, newJobsView("/", nil, nil, jobsSelection{}, true, false))
	if err := os.WriteFile(htmlPath, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const posts = [];
const fromCLI = { id: 'cli', text: 'from rotari stickies add', color: 'pink', x: 320, y: 80, width: 0, height: 0 };
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  url: 'http://localhost/jobs/',
  runScripts: 'dangerously',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async (url, options) => {
      url = String(url);
      if (url === '/api/stickies' && options && options.method === 'POST') {
        const body = JSON.parse(options.body);
        posts.push(body);
        const notes = body.notes.concat(body.seen.includes('cli') ? [] : [fromCLI]);
        const text = JSON.stringify({ page: body.page, notes });
        return { ok: true, text: async () => text, json: async () => JSON.parse(text) };
      }
      if (url === '/api/stickies?all_basedirs=1') return { ok: true, json: async () => ({ basedirs: [] }) };
      if (url.startsWith('/api/stickies?page=')) return { ok: true, json: async () => ({ page: 'jobs', notes: [{ id: 'mine', text: 'mine', color: 'yellow', x: 10, y: 90 }] }) };
      if (url.startsWith('/api/notifications')) return { ok: true, json: async () => ({ entries: [], basedirs: {}, muted: { basedirs: [], projects: {} } }) };
      return { ok: false, json: async () => ({}), text: async () => '' };
    };
  },
});
const fail = message => { console.error(message); process.exit(1); };
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  await wait(100);
  const window = dom.window;
  const document = window.document;
  const ids = () => [...document.querySelectorAll('.sticky-note')].map(note => note.dataset.stickyId);
  if (ids().join() !== 'mine') fail('loaded notes: ' + ids());
  window.addSticky();
  window.flushStickySave();
  await wait(50);
  if (posts.length !== 1 || !posts[0].seen.includes('mine') || posts[0].seen.length !== 2) fail('first save: ' + JSON.stringify(posts));
  if (!ids().includes('cli') || ids().length !== 3) fail('the note added elsewhere is not shown: ' + ids());
  document.querySelector('.sticky-note[data-sticky-id="cli"] .sticky-remove').click();
  window.flushStickySave();
  await wait(50);
  const last = posts.at(-1);
  if (posts.length !== 2 || !last.seen.includes('cli') || last.notes.some(note => note.id === 'cli')) fail('deleting the note does not remove it: ' + JSON.stringify(last));
  if (ids().includes('cli')) fail('the deleted note came back: ' + ids());
  if (errors.length) fail(errors.join('\n'));
  process.exit(0);
})();
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("browser sticky merge check failed: %v\n%s", err, output)
	}
}

// GET /api/stickies?all_basedirs=1 lists the notes of every registered
// basedir, whichever basedir it is mounted on, narrows them with q, and lists
// a basedir whose notes cannot be read with its error instead of leaving it
// out.
func TestStickiesAPIListsEveryBasedir(t *testing.T) {
	root, other, broken := t.TempDir(), t.TempDir(), t.TempDir()
	missing := filepath.Join(t.TempDir(), "gone")
	if _, err := stickies.Add(root, "/", "root note"); err != nil {
		t.Fatal(err)
	}
	if _, err := stickies.Add(other, "project/demo", "other note about seeds"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, "stickies.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	options := testOptions(root, true)
	options.BaseDirs = []string{other, broken, missing}
	handler := site{Options: options}.handler()
	list := func(target string) map[string]webBasedirStickies {
		t.Helper()
		response := serveWebGet(t, handler, target)
		var listed struct {
			Basedirs []webBasedirStickies `json:"basedirs"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &listed) != nil {
			t.Fatalf("GET %s = (%d, %q)", target, response.Code, response.Body.String())
		}
		byPath := map[string]webBasedirStickies{}
		for _, entry := range listed.Basedirs {
			byPath[entry.Path] = entry
		}
		if len(byPath) != 4 {
			t.Fatalf("GET %s lists %d basedirs, want 4: %+v", target, len(byPath), listed.Basedirs)
		}
		return byPath
	}
	notes := func(entry webBasedirStickies) string {
		var texts []string
		for _, page := range entry.Pages {
			for _, note := range page.Notes {
				texts = append(texts, page.Page+": "+note.Text)
			}
		}
		return strings.Join(texts, ", ")
	}
	for _, target := range []string{"/api/stickies?all_basedirs=1", "/_basedir/" + basedirID(other) + "/api/stickies?all_basedirs=true"} {
		got := list(target)
		if entry := got[root]; !entry.Current || notes(entry) != "/: root note" || entry.Error != "" {
			t.Errorf("GET %s: server's basedir = %+v", target, entry)
		}
		if entry := got[other]; entry.Current || notes(entry) != "project/demo: other note about seeds" {
			t.Errorf("GET %s: other basedir = %+v", target, entry)
		}
		if entry := got[broken]; entry.Error == "" || len(entry.Pages) != 0 {
			t.Errorf("GET %s: unreadable basedir = %+v, want its error and no pages", target, entry)
		}
		if entry := got[missing]; !entry.Missing || entry.Error != "" || len(entry.Pages) != 0 {
			t.Errorf("GET %s: missing basedir = %+v, want it missing without notes", target, entry)
		}
	}
	searched := list("/api/stickies?all_basedirs=1&q=SEEDS")
	if notes(searched[root]) != "" || notes(searched[other]) != "project/demo: other note about seeds" || searched[broken].Error == "" {
		t.Errorf("search = %+v", searched)
	}
	for _, target := range []string{"/api/stickies?all_basedirs=1&page=p", "/api/stickies?all_basedirs=1&q=", "/api/stickies?all_basedirs=maybe"} {
		if response := serveWebGet(t, handler, target); response.Code != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", target, response.Code)
		}
	}
	if body := serveWebGet(t, handler, "/api/stickies?all_basedirs=0").Body.String(); !strings.Contains(body, `"pages"`) || strings.Contains(body, `"basedirs"`) || strings.Contains(body, "seeds") {
		t.Errorf("all_basedirs=0 does not list this basedir alone: %s", body)
	}
}

// On a page mounted on another basedir, each sidebar link is marked for the
// notes of the basedir it opens, a collapsed basedir for the notes on its
// home page alone; the Stickies button counts and lists the notes of every
// basedir, says which could not be read, deletes a note in its own basedir,
// and hides a page's notes in its basedir only.
func TestStickiesBrowserCoversEveryBasedir(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	state := t.TempDir()
	here := newWebBaseDir("aaaa", filepath.Join(state, "here"), true)
	there := newWebBaseDir("bbbb", filepath.Join(state, "there"), false)
	locked := newWebBaseDir("cccc", filepath.Join(state, "locked"), false)
	htmlPath := filepath.Join(t.TempDir(), "jobs.html")
	page := jobsPage(livePage{}, newJobsView("/_basedir/bbbb/", []string{"alpha"}, nil, jobsSelection{}, true, false, []webBaseDir{here, locked, there}))
	if err := os.WriteFile(htmlPath, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const note = (id, text, color, created_at) => ({ id, text, color, created_at, x: 10, y: 90, width: 0, height: 0 });
const basedirs = [
  { id: 'aaaa', path: '/state/here', parent: 'state', name: 'here', current: true, pages: [
    { page: '/', notes: [note('home', 'home of here', 'orange', '2026-01-01T00:00:01Z')] },
    { page: 'project/alpha', notes: [note('alpha-here', 'alpha of here', 'pink', '2026-01-01T00:00:02Z')] },
  ] },
  { id: 'cccc', path: '/state/locked', parent: 'state', name: 'locked', current: false, pages: [], error: 'permission denied' },
  { id: 'bbbb', path: '/state/there', parent: 'state', name: 'there', current: false, pages: [
    { page: 'jobs', notes: [note('mine', 'on this page', 'yellow', '2026-01-01T00:00:03Z')] },
    { page: 'project/alpha/run/r1', notes: [note('run', 'run of there', 'green', '2026-01-01T00:00:04Z')] },
  ] },
];
const requests = [];
const posts = [];
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  url: 'http://localhost/_basedir/bbbb/jobs/',
  runScripts: 'dangerously',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.localStorage.setItem('rotari-stickies-hidden', JSON.stringify([['aaaa', 'jobs']]));
    window.fetch = async (url, options) => {
      url = String(url);
      requests.push(url);
      if (options && options.method === 'POST') {
        posts.push({ url, body: JSON.parse(options.body) });
        const text = JSON.stringify({ notes: JSON.parse(options.body).notes });
        return { ok: true, text: async () => text, json: async () => JSON.parse(text) };
      }
      if (url === '/_basedir/bbbb/api/stickies?all_basedirs=1') return { ok: true, json: async () => ({ basedirs }) };
      if (url === '/_basedir/bbbb/api/stickies?page=jobs') return { ok: true, json: async () => ({ page: 'jobs', notes: basedirs[2].pages[0].notes }) };
      if (url === '/_basedir/aaaa/api/stickies?page=project%2Falpha') return { ok: true, json: async () => ({ page: 'project/alpha', notes: basedirs[0].pages[1].notes }) };
      if (url.includes('/api/notifications')) return { ok: true, json: async () => ({ entries: [], basedirs: {}, muted: { basedirs: [], projects: {} } }) };
      return { ok: false, json: async () => ({}), text: async () => '' };
    };
  },
});
const fail = message => { console.error(message); process.exit(1); };
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  await wait(100);
  const window = dom.window;
  const document = window.document;
  const pin = href => {
    const link = [...document.querySelectorAll('.sidebar a')].find(a => a.getAttribute('href') === href);
    if (!link) fail('no sidebar link to ' + href);
    const found = link.querySelector('.sticky-pin');
    return found ? found.className.replace('sticky-pin ', '') : '';
  };
  const marks = {
    '/projects/': 'sticky-pin-orange',
    '/_basedir/cccc/projects/': '',
    '/_basedir/bbbb/projects/': '',
    '/_basedir/bbbb/project/alpha': 'sticky-pin-below',
    '/_basedir/bbbb/jobs/': 'sticky-pin-yellow',
  };
  for (const [href, want] of Object.entries(marks))
    if (pin(href) !== want) fail(href + ' is marked ' + JSON.stringify(pin(href)) + ', want ' + JSON.stringify(want));
  const button = document.getElementById('stickies-button');
  if (button.textContent !== 'Stickies (4+?)') fail('count: ' + button.textContent);
  if (!button.title.includes('could not be read')) fail('count title: ' + button.title);
  if (document.getElementById('sticky-layer').hidden) fail('a page hidden in another basedir hides this one');
  button.click();
  if (!document.documentElement.classList.contains('stickies-menu-open')) fail('opening Stickies did not raise the top bar above notes');
  await wait(50);
  const rows = [...document.querySelectorAll('#stickies-list .stickies-row')].map(row => [row.querySelector('a').getAttribute('href'), row.querySelector('.stickies-item-page').textContent]);
  const wantRows = [
    ['/_basedir/bbbb/project/alpha/run/r1', 'state/there › project/alpha/run/r1'],
    ['/_basedir/bbbb/jobs', 'state/there › jobs'],
    ['/project/alpha', 'state/here › project/alpha'],
    ['/projects/', 'state/here › /'],
  ];
  if (JSON.stringify(rows) !== JSON.stringify(wantRows)) fail('list rows: ' + JSON.stringify(rows));
  const failure = document.querySelector('#stickies-list .stickies-error');
  if (!failure || !failure.textContent.includes('state/locked') || !failure.textContent.includes('permission denied')) fail('unreadable basedir: ' + (failure && failure.textContent));
  document.querySelector('#stickies-list .stickies-row[data-sticky-id="alpha-here"] .stickies-item-remove').click();
  await wait(50);
  if (posts.length !== 1 || posts[0].url !== '/_basedir/aaaa/api/stickies' || posts[0].body.page !== 'project/alpha' || posts[0].body.notes.length !== 0) fail('delete in another basedir: ' + JSON.stringify(posts));
  if (pin('/projects/') !== 'sticky-pin-orange' || button.textContent !== 'Stickies (3+?)') fail('after delete: ' + button.textContent);
  document.getElementById('stickies-toggle').click();
  if (document.documentElement.classList.contains('stickies-menu-open')) fail('closing Stickies left the top bar raised');
  const hidden = JSON.parse(window.localStorage.getItem('rotari-stickies-hidden'));
  if (JSON.stringify(hidden) !== JSON.stringify([['aaaa', 'jobs'], ['bbbb', 'jobs']])) fail('hidden pages: ' + JSON.stringify(hidden));
  if (!document.getElementById('sticky-layer').hidden) fail('Hide on this page does not hide it');
  if (errors.length) fail(errors.join('\n'));
  process.exit(0);
})();
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("browser check across basedirs failed: %v\n%s", err, output)
	}
}

// Each note shows when it was last updated, as the server answers a save, and
// the Stickies list puts the most recently updated note first, comparing
// times rather than their text.
func TestStickiesBrowserShowsAndOrdersByLastUpdate(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "jobs.html")
	page := jobsPage(livePage{}, newJobsView("/", nil, nil, jobsSelection{}, true, false))
	if err := os.WriteFile(htmlPath, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
const loadedAt = '2020-06-15T12:00:00Z';
const savedAt = '2026-12-11T04:00:00Z';
// older was updated at 2020-06-15T15:00Z and newer at 20:00Z, though the text
// of older's time sorts after newer's.
const olderAt = '2020-06-16T00:00:00+09:00';
const newerAt = '2020-06-15T20:00:00Z';
const pages = [{ page: 'jobs', notes: [
  { id: 'older', text: 'older edit', color: 'pink', created_at: '2020-01-01T00:00:00Z', updated_at: olderAt },
  { id: 'newer', text: 'newer edit', color: 'blue', created_at: '2020-01-02T00:00:00Z', updated_at: newerAt },
] }];
const posts = [];
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  url: 'http://localhost/jobs/',
  runScripts: 'dangerously',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async (url, options) => {
      url = String(url);
      if (url === '/api/stickies' && options && options.method === 'POST') {
        const body = JSON.parse(options.body);
        posts.push(body);
        const text = JSON.stringify({ page: body.page, notes: body.notes.map(note => ({ ...note, updated_at: savedAt })) });
        return { ok: true, text: async () => text, json: async () => JSON.parse(text) };
      }
      if (url === '/api/stickies?all_basedirs=1') return { ok: true, json: async () => ({ basedirs: [{ id: 'here', path: '/state/here', current: true, parent: 'state', name: 'here', pages }] }) };
      if (url.startsWith('/api/stickies?page=')) return { ok: true, json: async () => ({ page: 'jobs', notes: [{ id: 'mine', text: 'mine', color: 'yellow', x: 10, y: 90, width: 0, height: 0, created_at: loadedAt, updated_at: loadedAt }] }) };
      if (url.startsWith('/api/notifications')) return { ok: true, json: async () => ({ entries: [], basedirs: {}, muted: { basedirs: [], projects: {} } }) };
      return { ok: false, json: async () => ({}), text: async () => '' };
    };
  },
});
const fail = message => { console.error(message); process.exit(1); };
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  await wait(100);
  const window = dom.window;
  const document = window.document;
  const time = () => document.querySelector('.sticky-note[data-sticky-id="mine"] .sticky-time');
  if (!time() || time().textContent !== window.formatDateTime(loadedAt)) fail('time on the note: ' + (time() && time().textContent));
  if (!time().title.startsWith('Last updated ')) fail('time title: ' + time().title);
  const body = document.querySelector('.sticky-note[data-sticky-id="mine"] textarea');
  body.value = 'mine, edited';
  body.dispatchEvent(new window.Event('input'));
  window.flushStickySave();
  await wait(50);
  if (posts.length !== 1 || posts[0].notes[0].text !== 'mine, edited') fail('save: ' + JSON.stringify(posts));
  if (time().textContent !== window.formatDateTime(savedAt)) fail('time after the save: ' + time().textContent);
  document.getElementById('stickies-button').click();
  await wait(50);
  const rows = [...document.querySelectorAll('#stickies-list .stickies-row')].map(row =>
    row.querySelector('.stickies-item-text').textContent + ' @ ' + row.querySelector('.stickies-item-time').textContent);
  const want = ['newer edit @ ' + window.formatDateTime(newerAt), 'older edit @ ' + window.formatDateTime(olderAt)];
  if (JSON.stringify(rows) !== JSON.stringify(want)) fail('list rows: ' + JSON.stringify(rows) + ', want ' + JSON.stringify(want));
  if (errors.length) fail(errors.join('\n'));
  process.exit(0);
})();
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("browser sticky update time check failed: %v\n%s", err, output)
	}
}

// The browser sends its saves one at a time, each with the update times the
// server answered the one before it with, so they do not undo each other.
// When the server keeps a note's text because the browser read the note
// before `rotari stickies append` changed it, the browser shows the kept
// text, and its regular refresh shows such changes and notes put on the page
// since, unless it has a change of its own still to save.
func TestStickiesBrowserTakesChangesMadeElsewhere(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "jobs.html")
	page := jobsPage(livePage{}, newJobsView("/", nil, nil, jobsSelection{}, true, false))
	if err := os.WriteFile(htmlPath, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
// A server that saves as the seen form of POST /api/stickies does.
let clock = 0;
const stamp = () => '2026-12-11T00:00:' + String(++clock).padStart(2, '0') + '.000Z';
const first = stamp();
let stored = [{ id: 'mine', text: 'mine', color: 'yellow', x: 10, y: 90, width: 0, height: 0, created_at: first, updated_at: first }];
const deleted = new Set();
const copy = () => stored.map(note => ({ ...note }));
const save = body => {
  const current = new Map(stored.map(note => [note.id, note]));
  const known = new Set([...body.seen, ...body.notes.map(note => note.id)]);
  const sentIDs = new Set(body.notes.map(note => note.id));
  for (const id of body.seen) if (!sentIDs.has(id)) deleted.add(id);
  const merged = body.notes.filter(note => !deleted.has(note.id)).map(sent => {
    const note = { ...sent };
    const old = current.get(note.id);
    if (old && note.updated_at && note.updated_at !== old.updated_at) {
      note.text = old.text;
      note.color = old.color;
    }
    if (!old) note.updated_at = note.created_at || stamp();
    else if (old.text !== note.text || old.color !== note.color) note.updated_at = stamp();
    else note.updated_at = old.updated_at;
    return note;
  });
  for (const note of stored) if (!known.has(note.id) && !deleted.has(note.id)) merged.push(note);
  stored = merged;
};
const appendOnServer = (id, text) => {
  const note = stored.find(item => item.id === id);
  note.text += '\n' + text;
  note.updated_at = stamp();
};
const posts = [];
let gate = null;
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  url: 'http://localhost/jobs/',
  runScripts: 'dangerously',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async (url, options) => {
      url = String(url);
      if (url === '/api/stickies' && options && options.method === 'POST') {
        const body = JSON.parse(options.body);
        posts.push(body);
        if (gate) await gate;
        save(body);
        const text = JSON.stringify({ page: body.page, notes: copy() });
        return { ok: true, text: async () => text, json: async () => JSON.parse(text) };
      }
      if (url === '/api/stickies?all_basedirs=1') return { ok: true, json: async () => ({ basedirs: [{ id: 'here', path: '/state/here', current: true, parent: 'state', name: 'here', pages: [{ page: 'jobs', notes: copy() }] }] }) };
      if (url.startsWith('/api/stickies?page=')) return { ok: true, json: async () => ({ page: 'jobs', notes: copy() }) };
      if (url.startsWith('/api/notifications')) return { ok: true, json: async () => ({ entries: [], basedirs: {}, muted: { basedirs: [], projects: {} } }) };
      return { ok: false, json: async () => ({}), text: async () => '' };
    };
  },
});
const fail = message => { console.error(message); process.exit(1); };
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  await wait(100);
  const window = dom.window;
  const document = window.document;
  const card = id => document.querySelector('.sticky-note[data-sticky-id="' + id + '"]');
  const shown = id => card(id) && card(id).querySelector('textarea').value;
  const type = (id, text) => {
    const body = card(id).querySelector('textarea');
    body.value = text;
    body.dispatchEvent(new window.Event('input'));
  };
  if (shown('mine') !== 'mine') fail('loaded note: ' + shown('mine'));

  let release;
  gate = new Promise(resolve => { release = resolve; });
  type('mine', 'mine, 1');
  window.flushStickySave();
  await wait(20);
  type('mine', 'mine, 2');
  window.flushStickySave();
  await wait(20);
  if (posts.length !== 1) fail('a save was sent before the one before it was answered: ' + JSON.stringify(posts));
  gate = null;
  release();
  await wait(50);
  if (posts.length !== 2 || stored[0].text !== 'mine, 2') fail('the second save did not keep its text: ' + JSON.stringify({ posts, stored }));

  appendOnServer('mine', 'from the CLI');
  window.eval('stickyNotes[0].x = 50');
  window.scheduleStickySave();
  window.flushStickySave();
  await wait(50);
  if (stored[0].text !== 'mine, 2\nfrom the CLI' || stored[0].x !== 50) fail('a move undid the appended line: ' + JSON.stringify(stored));
  if (shown('mine') !== stored[0].text) fail('the note does not show the kept text: ' + JSON.stringify(shown('mine')));

  appendOnServer('mine', 'and again');
  stored.push({ id: 'cli', text: 'from rotari stickies add', color: 'pink', x: 320, y: 80, width: 0, height: 0, created_at: stamp(), updated_at: '' });
  stored.at(-1).updated_at = stored.at(-1).created_at;
  const savesBefore = posts.length;
  await window.loadStickyBasedirs();
  if (shown('mine') !== 'mine, 2\nfrom the CLI\nand again') fail('the refresh did not show the appended line: ' + JSON.stringify(shown('mine')));
  if (shown('cli') !== 'from rotari stickies add') fail('the refresh did not show the added note');
  if (posts.length !== savesBefore) fail('the refresh saved: ' + JSON.stringify(posts.slice(savesBefore)));

  type('mine', 'typed');
  appendOnServer('mine', 'once more');
  await window.loadStickyBasedirs();
  if (shown('mine') !== 'typed') fail('the refresh replaced text still to be saved: ' + JSON.stringify(shown('mine')));
  window.flushStickySave();
  await wait(50);
  if (shown('mine') !== stored[0].text) fail('the note and the server disagree: ' + JSON.stringify({ shown: shown('mine'), stored: stored[0].text }));

  // Leaving the page while a save is on its way still saves what was typed after it.
  gate = new Promise(resolve => { release = resolve; });
  type('mine', 'leaving 1');
  window.flushStickySave();
  await wait(20);
  type('mine', 'leaving 2');
  const sentBefore = posts.length;
  window.dispatchEvent(new window.Event('pagehide'));
  await wait(20);
  if (posts.length !== sentBefore + 1) fail('the save waiting when the page went away was not sent');
  gate = null;
  release();
  await wait(50);
  if (stored[0].text !== 'leaving 2') fail('what was typed before leaving was lost: ' + JSON.stringify(stored[0].text));

  // Another browser deletes the note; the next successful stale save confirms that it is gone.
  save({ notes: [], seen: ['mine'] });
  window.eval('stickyNotes[0].x += 1');
  window.scheduleStickySave();
  window.flushStickySave();
  await wait(50);
  if (stored.some(note => note.id === 'mine')) fail('the stale save restored a deleted note');
  if (card('mine')) fail('the browser kept a note after the server confirmed its deletion');

  stored.push({ id: 'external', text: 'added elsewhere', color: 'pink', x: 20, y: 90, width: 0, height: 0, created_at: stamp(), updated_at: stamp() });
  await window.loadStickyBasedirs();
  if (!card('external')) fail('the refresh did not show a new note');
  save({ notes: [], seen: ['external'] });
  await window.loadStickyBasedirs();
  if (card('external')) fail('the refresh kept a note deleted elsewhere');
  if (errors.length) fail(errors.join('\n'));
  process.exit(0);
})();
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("browser sticky change check failed: %v\n%s", err, output)
	}
}

func TestStickiesBrowserRefreshRemovesDeletedNotes(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	htmlPath := filepath.Join(t.TempDir(), "jobs.html")
	page := jobsPage(livePage{}, newJobsView("/", nil, nil, jobsSelection{}, true, false))
	if err := os.WriteFile(htmlPath, []byte(page), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
let stored = [{ id: 'mine', text: 'mine', color: 'yellow', x: 10, y: 90, width: 0, height: 0, created_at: '2026-12-11T00:00:00Z', updated_at: '2026-12-11T00:00:00Z' }];
const copy = () => stored.map(note => ({ ...note }));
const basedirs = () => [{ id: 'here', path: '/state/here', current: true, parent: 'state', name: 'here', pages: stored.length ? [{ page: 'jobs', notes: copy() }] : [] }];
const dom = new JSDOM(fs.readFileSync(process.argv[1], 'utf8'), {
  url: 'http://localhost/jobs/',
  runScripts: 'dangerously',
  virtualConsole,
  beforeParse(window) {
    window.setInterval = () => 1;
    window.fetch = async url => {
      url = String(url);
      if (url === '/api/stickies?all_basedirs=1') return { ok: true, json: async () => ({ basedirs: basedirs() }) };
      if (url.startsWith('/api/stickies?page=')) return { ok: true, json: async () => ({ page: 'jobs', notes: copy() }) };
      if (url.startsWith('/api/notifications')) return { ok: true, json: async () => ({ entries: [], basedirs: {}, muted: { basedirs: [], projects: {} } }) };
      return { ok: false, json: async () => ({}) };
    };
  },
});
const fail = message => { console.error(message); process.exit(1); };
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  await wait(100);
  const window = dom.window;
  const card = () => window.document.querySelector('.sticky-note[data-sticky-id="mine"]');
  if (!card()) fail('the initial note was not shown');
  stored = [];
  await window.loadStickyBasedirs();
  if (card()) fail('the refresh kept a note deleted elsewhere');
  if (errors.length) fail(errors.join('\n'));
  process.exit(0);
})();
`
	if output, err := exec.Command("node", "-e", script, htmlPath).CombinedOutput(); err != nil {
		t.Fatalf("browser sticky deletion refresh check failed: %v\n%s", err, output)
	}
}
