package web

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

const homePageCheck = `
const { JSDOM, VirtualConsole } = require('jsdom');
const fs = require('fs');
const [path, base, token, route, want] = process.argv.slice(1);
const errors = [];
const virtualConsole = new VirtualConsole();
virtualConsole.on('jsdomError', (error) => errors.push(String(error)));
const dom = new JSDOM(fs.readFileSync(path, 'utf8'), {
  url: base + route, runScripts: 'dangerously', virtualConsole,
  beforeParse(window) {
    window.Notification = undefined;
    window.fetch = (url, init = {}) => fetch(new URL(String(url), base), {
      ...init,
      headers: { ...init.headers, 'X-Rotari-Token': token },
    });
  },
});
const until = async (check, what) => {
  for (const deadline = Date.now() + 15000; Date.now() < deadline; ) {
    if (await check()) return;
    await new Promise((resolve) => setTimeout(resolve, 50));
  }
  throw Error(what());
};
(async () => {
  const d = dom.window.document;
  try {
    const brand = d.querySelector('.sidebar-brand');
    const home = d.querySelector('.sidebar-home-link');
    if (brand?.getAttribute('href') !== '/' || home?.getAttribute('href') !== '/' || home.hidden)
      throw Error('brand and Home link: ' + brand?.outerHTML + ' ' + home?.outerHTML);
    if (want === 'home') {
      const rows = () => [...d.querySelectorAll('.home-basedirs-table tbody tr')];
      await until(() => rows().length === 2, () => 'Home rows: ' + d.getElementById('app').textContent);
      const cells = Object.fromEntries(rows().map((row) => [
        row.querySelector('.home-path').textContent.trim(),
        [...row.cells].slice(1, 5).map((cell) => cell.textContent.trim()).join(','),
      ]));
      const [here, other] = JSON.parse(process.argv[7]);
      // Projects, Running, Runs (7 days), Failed (7 days).
      if (cells[here] !== '2,0,2,1' || cells[other] !== '1,0,1,0')
        throw Error('Home cells: ' + JSON.stringify(cells));
      const links = rows().map((row) => row.querySelector('a').getAttribute('href'));
      if (!links.includes('/projects/') || !links.includes('/_basedir/' + process.argv[6] + '/projects/'))
        throw Error('Home basedir links: ' + links);
      if (d.title !== 'Home · rotari' || !home.classList.contains('active'))
        throw Error('Home title or link: ' + d.title + ' ' + home.className);
      const server = () => d.querySelector('.home-server-panel .home-server')?.textContent || '';
      await until(() => server().includes(process.argv[8]) && /PID:\s*[1-9]/.test(server()) &&
        /Installed from:\s*Python package \(pip\)/.test(server()),
        () => 'This server: ' + server());
    } else {
      await until(() => d.getElementById('app').textContent.includes(want),
        () => route + ': ' + d.getElementById('app').textContent.slice(0, 400));
      if (d.querySelector('.home-page') || home.classList.contains('active'))
        throw Error(route + ' rendered Home');
    }
    if (errors.length) throw Error(errors.join('\n'));
  } catch (error) {
    process.stderr.write(String(error));
    process.exitCode = 1;
  } finally {
    dom.window.close();
  }
})();
`

// The live server's root is Home, listing every registered basedir with its
// projects and recent runs; a basedir's All projects is at /projects/, and
// /_basedir/ID/ still opens it. The server is a build stamped for pip, which Home,
// /api/server, and the Settings menus name.
func TestWebHomeListsRegisteredBasedirs(t *testing.T) {
	covers(t, "WEB-37", "WEB-89", "WEB-90")
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	stamped := filepath.Join(t.TempDir(), "rotari")
	if err := support.BuildDistributedRotari(stamped, "v0.1.33", "pip"); err != nil {
		t.Fatal(err)
	}
	e := support.NewEnv(t)
	e.UseBinary(stamped)
	other := filepath.Join(e.Root, "other-state")
	e.MustRotari("add", "-p", "alpha", "--", "true")
	e.MustRotari("run", "-p", "alpha", "--quiet")
	e.MustRotari("add", "-p", "broken", "--", "false")
	if r := e.Rotari("run", "-p", "broken", "--quiet"); r.Code == 0 {
		t.Fatalf("a failing run exited 0: %+v", r)
	}
	e.MustRotari("add", "-b", other, "-p", "beta", "--", "true")
	e.MustRotari("run", "-b", other, "-p", "beta", "--quiet")
	// JSDOM has no ResizeObserver, which the terminal panel needs.
	base := e.StartWeb("--allow-terminal=false")
	for path, want := range map[string]string{
		"/":           `<div class="settings-about-source">Installed from: Python package (pip)</div>`,
		"/jobs/":      `<div class="settings-about-source">Installed from: Python package (pip)</div>`,
		"/api/server": `"install_source":"Python package (pip)"`,
	} {
		if got := e.HTTPGet(base + path); got.Status != 200 || !strings.Contains(strings.ReplaceAll(got.Body, `": "`, `":"`), want) {
			t.Errorf("%s: status %d, want an install source %s", path, got.Status, want)
		}
	}
	var listed struct {
		Basedirs []struct {
			ID      string `json:"id"`
			Current bool   `json:"current"`
		} `json:"basedirs"`
	}
	if err := json.Unmarshal([]byte(e.HTTPGet(base+"/api/basedirs").Body), &listed); err != nil {
		t.Fatal(err)
	}
	otherID := ""
	for _, entry := range listed.Basedirs {
		if !entry.Current {
			otherID = entry.ID
		}
	}
	if otherID == "" {
		t.Fatal("the other basedir is not listed")
	}
	here, err := filepath.Abs(e.Base)
	if err != nil {
		t.Fatal(err)
	}
	paths := `["` + here + `","` + other + `"]`
	for _, test := range []struct{ route, want string }{
		{"/", "home"},
		{"/projects/", "alpha"},
		{"/_basedir/" + otherID + "/", "beta"},
		{"/_basedir/" + otherID + "/projects/", "beta"},
	} {
		t.Run(test.route, func(t *testing.T) {
			response := e.HTTPGet(base + test.route)
			if response.Status != 200 {
				t.Fatalf("GET %s = %d: %s", test.route, response.Status, response.Body)
			}
			path := filepath.Join(t.TempDir(), "index.html")
			if err := os.WriteFile(path, []byte(response.Body), 0o600); err != nil {
				t.Fatal(err)
			}
			output, err := exec.Command("node", "-e", homePageCheck, path, base, support.WebTokenFor(base), test.route, test.want, otherID, paths, e.Master).CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v\n%s", test.route, err, output)
			}
		})
	}
}

// GET /api/server says which rotari answers: the version rotari version
// prints, its binary, its masterdir, and the host, process ID, and start time
// of the server; it takes no other method.
func TestWebServerInfoSaysWhichServerAnswers(t *testing.T) {
	covers(t, "WEB-90")
	e := support.NewEnv(t)
	version, _, _ := strings.Cut(e.MustRotari("version").Stdout, "\n")
	before := time.Now().Add(-time.Second)
	base := e.StartWeb()
	response := e.HTTPGet(base + "/api/server")
	if response.Status != 200 {
		t.Fatalf("GET /api/server = %d: %s", response.Status, response.Body)
	}
	var info struct {
		Version    string    `json:"version"`
		Executable string    `json:"executable"`
		MasterDir  string    `json:"masterdir"`
		Host       string    `json:"host"`
		PID        int       `json:"pid"`
		StartedAt  time.Time `json:"started_at"`
	}
	if err := json.Unmarshal([]byte(response.Body), &info); err != nil {
		t.Fatalf("%v: %s", err, response.Body)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != version || info.Executable != e.Command("version").Path || info.MasterDir != e.Master || info.Host != host {
		t.Errorf("GET /api/server = %+v, want version %q, binary %q, masterdir %q, host %q", info, version, e.Command("version").Path, e.Master, host)
	}
	if info.PID <= 0 || info.PID == os.Getpid() {
		t.Errorf("pid = %d, want the server's", info.PID)
	}
	if info.StartedAt.Before(before) || info.StartedAt.After(time.Now()) {
		t.Errorf("started_at = %s, want between %s and now", info.StartedAt, before)
	}
	if got := e.HTTPDo(http.MethodPost, base+"/api/server", nil, "{}"); got.Status != http.StatusMethodNotAllowed {
		t.Errorf("POST /api/server = %d, want 405: %s", got.Status, got.Body)
	}
}
