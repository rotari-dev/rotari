package webui

import (
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
)

func TestWebBaseDirPath(t *testing.T) {
	home := func() (string, error) { return "/home/someone", nil }
	for _, tc := range []struct{ input, want, err string }{
		{input: "/data/state", want: "/data/state"},
		{input: "~", want: "/home/someone"},
		{input: "~/exp/state", want: "/home/someone/exp/state"},
		{input: "", err: "path is required"},
		{input: "state", err: "is not absolute"},
		{input: "./state", err: "is not absolute"},
		{input: "~other/state", err: "only ~ and ~/ are expanded"},
	} {
		got, err := webBaseDirPath(tc.input, home)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("webBaseDirPath(%q) = %q, %v; want error %q", tc.input, got, err, tc.err)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("webBaseDirPath(%q) = %q, %v; want %q", tc.input, got, err, tc.want)
		}
	}
	if _, err := webBaseDirPath("~/x", func() (string, error) { return "", errors.New("no home") }); err == nil || !strings.Contains(err.Error(), "no home") {
		t.Errorf("an unknown home = %v, want its error", err)
	}
}

// POST /api/create-basedir creates and registers a basedir through
// Options.CreateBaseDir, answers its sidebar entry, and lists it in
// /api/basedirs at once; refused paths are 400 and nothing is created.
func TestWebCreateBaseDirEndpoint(t *testing.T) {
	root := t.TempDir()
	baseDir := filepath.Join(root, "server-state")
	registry := basedirregistry.Open(filepath.Join(root, "master"))
	options := testOptions(baseDir, true)
	options.ReloadBaseDirs = registry.BaseDirs
	options.CreateBaseDir = registry.Create
	handler := Handler(options)

	target := filepath.Join(root, "new", "state")
	answer := serveJSON(t, handler, http.MethodPost, "/api/create-basedir", `{"path":"`+target+`"}`)
	if answer.Code != http.StatusOK {
		t.Fatalf("create = %d: %s", answer.Code, answer.Body)
	}
	created := decodeBody[struct {
		BaseDir    webBaseDir `json:"basedir"`
		Made       bool       `json:"made"`
		Registered bool       `json:"registered"`
		Message    string     `json:"message"`
	}](t, answer)
	if created.BaseDir.Path != target || created.BaseDir.ID != basedirID(target) || !created.Made || !created.Registered || !strings.Contains(created.Message, "Created basedir") {
		t.Fatalf("create answered %+v", created)
	}
	if info, err := os.Stat(filepath.Join(target, "projects")); err != nil || !info.IsDir() {
		t.Fatalf("no projects directory: %v", err)
	}
	listed := serveJSON(t, handler, http.MethodGet, "/api/basedirs", "")
	if !strings.Contains(listed.Body.String(), `"path":"`+target+`"`) {
		t.Fatalf("/api/basedirs does not list the new basedir: %s", listed.Body)
	}
	again := decodeBody[struct {
		Made       bool   `json:"made"`
		Registered bool   `json:"registered"`
		Message    string `json:"message"`
	}](t, serveJSON(t, handler, http.MethodPost, "/api/create-basedir", `{"path":"`+target+`"}`))
	if again.Made || again.Registered || !strings.Contains(again.Message, "already exists") {
		t.Fatalf("creating it again answered %+v", again)
	}

	busy := filepath.Join(root, "src")
	if err := os.MkdirAll(busy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(busy, "main.go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{`{"path":"` + busy + `"}`, `{"path":"relative"}`, `{"path":""}`, `{"path":"/x\u001b[2J"}`, `not json`} {
		if refused := serveJSON(t, handler, http.MethodPost, "/api/create-basedir", body); refused.Code != http.StatusBadRequest {
			t.Errorf("POST %s = %d, want 400: %s", body, refused.Code, refused.Body)
		}
	}
	if _, err := os.Stat(filepath.Join(busy, "projects")); !os.IsNotExist(err) {
		t.Fatalf("a refused directory was changed: %v", err)
	}
	if got := serveJSON(t, handler, http.MethodGet, "/api/create-basedir", ""); got.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d, want 405", got.Code)
	}
	if got := serveJSON(t, Handler(testOptions(baseDir, true)), http.MethodPost, "/api/create-basedir", `{"path":"`+target+`"}`); got.Code != http.StatusNotImplemented {
		t.Errorf("without CreateBaseDir = %d, want 501", got.Code)
	}
}

// The sidebar's + is on a live page with job control only; its dialog posts
// the typed path to /api/create-basedir and opens the new basedir's page, or
// shows the server's refusal and stays open.
func TestWebSidebarCreatesABasedir(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	dir := t.TempDir()
	withControl := filepath.Join(dir, "control.html")
	withoutControl := filepath.Join(dir, "plain.html")
	site := testSite()
	if err := os.WriteFile(withControl, []byte(site.webPage(livePage{createBaseDir: true}, "")), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(withoutControl, []byte(site.webPage(livePage{}, "")), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `
const fs = require('fs');
const { JSDOM, VirtualConsole } = require('jsdom');
const load = (path, requests, errors, answer) => {
  const virtualConsole = new VirtualConsole();
  virtualConsole.on('jsdomError', error => errors.push(error.stack || String(error)));
  return new JSDOM(fs.readFileSync(path, 'utf8'), {
    runScripts: 'dangerously',
    url: 'http://127.0.0.1/projects/',
    virtualConsole,
    beforeParse(window) {
      window.setInterval = () => 1;
      window.alert = message => errors.push('alert: ' + message);
      window.HTMLDialogElement.prototype.showModal = function () { this.setAttribute('open', ''); };
      window.HTMLDialogElement.prototype.close = function () { this.removeAttribute('open'); this.dispatchEvent(new window.Event('close')); };
      window.fetch = async (url, options = {}) => {
        if (url === '/api/state') return { ok: true, json: async () => ({ base_dir: '/state', projects: [] }) };
        requests.push({ url, body: options.body && JSON.parse(options.body) });
        return answer();
      };
    },
  });
};
const wait = ms => new Promise(resolve => setTimeout(resolve, ms));
(async () => {
  const assert = (condition, message) => { if (!condition) throw new Error(message); };
  try {
    const plainErrors = [];
    const plain = load(process.argv[2], [], plainErrors, () => ({}));
    await wait(100);
    assert(!plain.window.document.querySelector('.basedir-create'), 'a page without job control offers +');
    assert(plain.window.document.querySelector('#app').textContent.includes('rotari add -b /state'), 'an empty basedir does not say how to add a project: ' + plain.window.document.querySelector('#app').textContent);

    const requests = [];
    const errors = [];
    let answer = () => ({ ok: false, status: 400, text: async () => '/src is not empty and is not a basedir\n' });
    const dom = load(process.argv[1], requests, errors, () => answer());
    await wait(100);
    const document = dom.window.document;
    const plus = document.querySelector('.basedir-heading .basedir-create');
    assert(plus, 'no + by the Registered basedirs heading');
    plus.click();
    const dialog = document.querySelector('dialog.create-basedir-dialog');
    assert(dialog && dialog.open, 'the + did not open the dialog');
    const input = dialog.querySelector('input');
    input.value = '  /src ';
    dialog.querySelector('form').requestSubmit();
    await wait(20);
    const posted = requests.filter(request => request.url === '/api/create-basedir');
    assert(posted.length === 1 && posted[0].body.path === '/src', 'the dialog did not post the trimmed path: ' + JSON.stringify(requests));
    assert(dialog.open && dialog.querySelector('.create-basedir-error').textContent.includes('not empty'), 'a refusal is not shown in the open dialog');

    answer = () => ({ ok: true, status: 200, text: async () => JSON.stringify({ basedir: { id: 'NEWID', path: '/data/new', current: false }, made: true, registered: true, message: 'Created basedir /data/new', warnings: [] }) });
    input.value = '/data/new';
    dialog.querySelector('form').requestSubmit();
    await wait(20);
    assert(!document.querySelector('dialog.create-basedir-dialog'), 'the dialog stayed after the basedir was created');
    assert(errors.some(error => error.includes('Not implemented: navigation')), 'the page did not move to the new basedir');
    const unexpected = errors.concat(plainErrors).filter(error => !error.includes('Not implemented: navigation'));
    if (unexpected.length) throw new Error(unexpected.join('\n'));
  } catch (error) {
    console.error(error.stack || String(error));
    process.exit(1);
  }
  process.exit(0);
})();
`
	if output, err := exec.Command("node", "-e", script, withControl, withoutControl).CombinedOutput(); err != nil {
		t.Fatalf("sidebar create check failed: %v\n%s", err, output)
	}
}
