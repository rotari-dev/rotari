package webui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/tableview"
)

// TestTerminalFollowsArtifactLinks checks that the previews and the Table
// viewer follow a symbolic link out of the allowed roots only for a request
// that could use the terminal: with the terminal on and over a connection it
// accepts. Which paths a request may name stays the same.
func TestTerminalFollowsArtifactLinks(t *testing.T) {
	f := newArtifactFixture(t)
	withTerminal := Options{BaseDir: f.baseDir, Store: testStore()}
	_, keeper := terminalServerWith(t, "/bin/sh", withTerminal)
	withTerminal.Terminal = keeper
	withoutTerminal := Options{BaseDir: f.baseDir, Store: testStore()}

	get := func(options Options, loopback bool, route, name string, extra url.Values) *httptest.ResponseRecorder {
		t.Helper()
		query := url.Values{"project_name": {"default"}, "run_id": {f.runID}, "job_id": {"job-1"}, "entry": {fmt.Sprint(f.entries[name])}}
		for key, values := range extra {
			query[key] = values
		}
		request := httptest.NewRequest(http.MethodGet, route+"?"+query.Encode(), nil)
		if loopback {
			request.RemoteAddr, request.Host = "127.0.0.1:40000", "127.0.0.1:8787"
		}
		recorder := httptest.NewRecorder()
		Handler(options).ServeHTTP(recorder, request)
		return recorder
	}
	requests := []struct {
		name, route, entry string
		extra              url.Values
		body               string
	}{
		{"text through a file link", "/api/artifact-text", "link.csv", nil, "secret"},
		{"file through a file link", "/api/artifact-file", "link.csv", nil, "secret"},
		{"directory through a directory link", "/api/artifact-directory", "many", url.Values{"child": {"escape"}}, "secret.txt"},
		{"child through a directory link", "/api/artifact-text", "many", url.Values{"child": {"escape/secret.txt"}}, "secret"},
		{"viewer on a file link", "/tableview/api/rows", "link.csv", url.Values{"sep": {","}}, "secret"},
		{"viewer through a directory link", "/tableview/api/rows", "many", url.Values{"child": {"escape"}, "pattern": {"*"}}, "secret.txt"},
	}
	for _, request := range requests {
		followed := get(withTerminal, true, request.route, request.entry, request.extra)
		if followed.Code != http.StatusOK || !strings.Contains(followed.Body.String(), request.body) {
			t.Errorf("%s, with the terminal = %d %s", request.name, followed.Code, followed.Body)
		}
		for name, refused := range map[string]*httptest.ResponseRecorder{
			"with the terminal over a connection it refuses": get(withTerminal, false, request.route, request.entry, request.extra),
			"without the terminal":                           get(withoutTerminal, true, request.route, request.entry, request.extra),
		} {
			if refused.Code != http.StatusForbidden {
				t.Errorf("%s, %s = %d %s", request.name, name, refused.Code, refused.Body)
			}
		}
	}
	// A path no root contains is still refused, link or not.
	if outside := get(withTerminal, true, "/api/artifact-text", "secret.txt", nil); outside.Code != http.StatusForbidden {
		t.Errorf("a path outside the roots, with the terminal = %d %s", outside.Code, outside.Body)
	}
	if escaped := get(withTerminal, true, "/api/artifact-text", "many", url.Values{"child": {"../link.csv"}}); escaped.Code != http.StatusBadRequest {
		t.Errorf("a child leaving its directory, with the terminal = %d %s", escaped.Code, escaped.Body)
	}
}

// TestTableViewFollowLinks checks the tableview package's half: a target
// with FollowLinks opens through a symlink out of its root, and one without
// does not, while a path outside every root is refused either way.
func TestTableViewFollowLinks(t *testing.T) {
	f := newArtifactFixture(t)
	for _, follow := range []bool{false, true} {
		target := tableview.Target{Path: f.work + "/link.csv", Roots: []string{f.work}, FollowLinks: follow}
		if _, err := target.Stat(); (err == nil) != follow {
			t.Errorf("FollowLinks %v, a link out of the root: %v", follow, err)
		}
		outside := tableview.Target{Path: f.outside + "/secret.txt", Roots: []string{f.work}, FollowLinks: follow}
		if _, err := outside.Stat(); err == nil {
			t.Errorf("FollowLinks %v, a path outside the roots was opened", follow)
		}
	}
}
