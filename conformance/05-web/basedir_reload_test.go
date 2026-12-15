package web

import (
	"encoding/base64"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

var masterDirLink = regexp.MustCompile(`href="(/_masterdir/[^/]+/)"`)

func followMasterDirLink(t *testing.T, address string, headers http.Header) string {
	t.Helper()
	request, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	if headers != nil {
		request.Header = headers.Clone()
	}
	support.AuthorizeWebRequest(request)
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	mount := strings.TrimSuffix(response.Request.URL.Path, "/")
	if response.StatusCode != 200 || !strings.HasPrefix(mount, "/_basedir/") {
		t.Fatalf("switch = %s at %s", response.Status, mount)
	}
	return mount
}

func TestWebSwitchesMasterDirs(t *testing.T) {
	covers(t, "WEB-82")
	e, other := support.NewEnv(t), support.NewEnv(t)
	e.MustRotari("add", "-p", "alpha", "--", "true")
	run := other.CreateFinishedRun()
	base := e.StartWeb("--add-masterdir", other.Master, "--add-masterdir", other.Master)
	var target string
	for _, path := range []string{"/", "/jobs/"} {
		page := e.HTTPGet(base + path)
		links := masterDirLink.FindAllStringSubmatch(page.Body, -1)
		if page.Status != 200 || len(links) != 1 || !strings.Contains(page.Body, `aria-current="true"><bdi>`+e.Master) || !strings.Contains(page.Body, `<bdi>`+other.Master+`</bdi>`) {
			t.Fatalf("%s: Settings does not show the current registry and one alternative", path)
		}
		target = links[0][1]
	}
	mount := followMasterDirLink(t, base+target, nil)
	id := strings.TrimPrefix(mount, "/_basedir/")
	for _, path := range []string{"/", "/jobs/"} {
		page := e.HTTPGet(base + mount + path)
		if !strings.Contains(page.Body, `aria-current="true"><bdi>`+other.Master) || !strings.Contains(page.Body, `href="/"><bdi>`+e.Master) {
			t.Fatalf("%s: Settings cannot switch back", path)
		}
	}
	if got := e.HTTPGet(base + mount + "/api/state"); got.Status != 200 || !strings.Contains(got.Body, run.Project) || strings.Contains(got.Body, `"alpha"`) {
		t.Fatalf("other state = %+v", got)
	}
	inbox := getInbox(t, e, base+mount, id)
	if len(inbox.Entries) != 1 || inbox.Entries[0].URL != mount+"/project/"+run.Project+"/run/"+run.RunID {
		t.Fatalf("other inbox = %+v", inbox)
	}
	added := filepath.Join(other.Root, "new-base")
	if got := e.HTTPPostJSON(base+mount+"/api/create-basedir", map[string]string{"path": added}); got.Status != 200 {
		t.Fatalf("create basedir = %+v", got)
	}
	for url, want := range map[string]bool{base: false, base + mount: true, other.StartWeb(): true} {
		got := e.HTTPGet(url + "/api/basedirs")
		if got.Status != 200 || strings.Contains(got.Body, added) != want || strings.Contains(got.Body, other.Base) != want || strings.Contains(got.Body, e.Base) == want {
			t.Errorf("%s registered basedirs = %+v", url, got)
		}
	}
	for _, path := range []string{"/_masterdir/unknown/", "/_basedir/" + id + "x/api/state", "/_basedir/" + base64.RawURLEncoding.EncodeToString([]byte(other.Base)) + "/api/state"} {
		if got := e.HTTPGet(base + path); got.Status != 404 {
			t.Errorf("unlisted mount %s: HTTP %d", path, got.Status)
		}
	}
}

func TestTerminalStartsInSelectedMasterDir(t *testing.T) {
	covers(t, "WEB-82")
	e, other := terminalEnv(t), support.NewEnv(t)
	other.MustRotari("add", "-p", "beta", "--", "true")
	base := e.StartWeb("--allow-terminal", "--add-masterdir", other.Master)
	token := http.Header{"X-Rotari-Token": {launchToken}}
	status, body := terminalShellsRequest(t, http.MethodGet, base+"/", token)
	link := masterDirLink.FindSubmatch(body)
	if status != 200 || link == nil {
		t.Fatalf("Settings has no alternative masterdir: HTTP %d", status)
	}
	mount := followMasterDirLink(t, base+string(link[1]), token)
	query := "?rows=24&cols=80&basedir=" + strings.TrimPrefix(mount, "/_basedir/") + "&project=beta"
	status, body = terminalShellsRequest(t, http.MethodPost, base+mount+"/_terminal/shells"+query, token)
	if status != http.StatusCreated || !strings.Contains(string(body), mount+"/project/beta") {
		t.Fatalf("starting shell: HTTP %d: %s", status, body)
	}
	page := openTerminalPage(t, base)
	page.typeLine(`echo "where-$ROTARI_MASTERDIR:$ROTARI_BASEDIR:$ROTARI_PROJECT_NAME"`)
	page.await("where-" + other.Master + ":" + other.Base + ":beta")
}

// A basedir registered after rotari web started is listed by /api/basedirs
// (the Refresh button) and by a page load, and its mount is served, without
// restarting the server.
func TestWebListsBasedirsRegisteredAfterStart(t *testing.T) {
	covers(t, "WEB-12")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "alpha", "--", "true")
	base := e.StartWeb()
	added := filepath.Join(e.Root, "added-state")
	id := base64.RawURLEncoding.EncodeToString([]byte(filepath.Clean(added)))
	if response := e.HTTPGet(base + "/api/basedirs"); response.Status != 200 || strings.Contains(response.Body, id) {
		t.Fatalf("/api/basedirs before registering: status %d: %s", response.Status, response.Body)
	}

	e.MustRotari("add", "-b", added, "-p", "beta", "--", "true")
	if response := e.HTTPGet(base + "/api/basedirs"); response.Status != 200 || !strings.Contains(response.Body, id) {
		t.Errorf("/api/basedirs after registering: status %d, want the new basedir listed: %s", response.Status, response.Body)
	}
	if response := e.HTTPGet(base + "/"); response.Status != 200 || !strings.Contains(response.Body, id) {
		t.Errorf("page load after registering: status %d, want the new basedir in its sidebar data", response.Status)
	}
	if response := e.HTTPGet(base + "/_basedir/" + id + "/api/state"); response.Status != 200 || !strings.Contains(response.Body, `"beta"`) {
		t.Errorf("new basedir mount: status %d, want its projects: %s", response.Status, response.Body)
	}
}
