package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// POST /api/create-basedir creates an empty, registered basedir as rotari
// basedirs create does, from an absolute path or one under the server
// user's home; the sidebar offers it as + only with job control, and a
// read-only server refuses it.
func TestWebCreatesABasedir(t *testing.T) {
	covers(t, "WEB-71")
	e := support.NewEnv(t)
	base := e.StartWeb()
	if page := e.HTTPGet(base + "/"); page.Status != 200 || !strings.Contains(page.Body, `class="basedir-create"`) {
		t.Fatalf("the page with job control has no +: %d", page.Status)
	}
	type answer struct {
		BaseDir struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		} `json:"basedir"`
		Made    bool   `json:"made"`
		Message string `json:"message"`
	}
	decode := func(response support.HTTPResult) answer {
		t.Helper()
		var decoded answer
		if response.Status != 200 {
			t.Fatalf("status %d: %s", response.Status, response.Body)
		}
		if err := json.Unmarshal([]byte(response.Body), &decoded); err != nil {
			t.Fatalf("%v: %s", err, response.Body)
		}
		return decoded
	}
	target := filepath.Join(e.Root, "web-made", "state")
	created := decode(e.HTTPPostJSON(base+"/api/create-basedir", map[string]string{"path": target}))
	if created.BaseDir.Path != target || !created.Made || created.BaseDir.ID == "" {
		t.Fatalf("create answered %+v", created)
	}
	if listed := e.HTTPGet(base + "/api/basedirs"); !strings.Contains(listed.Body, target) {
		t.Fatalf("/api/basedirs does not list it: %s", listed.Body)
	}
	if listed := e.MustRotari("basedirs").Stdout; !strings.Contains(listed, target) {
		t.Fatalf("rotari basedirs does not list it: %s", listed)
	}
	if page := e.HTTPGet(base + "/_basedir/" + created.BaseDir.ID + "/"); page.Status != 200 {
		t.Fatalf("the new basedir's page = %d", page.Status)
	}
	home := decode(e.HTTPPostJSON(base+"/api/create-basedir", map[string]string{"path": "~/home-state"}))
	if want := filepath.Join(e.Root, "home", "home-state"); home.BaseDir.Path != want {
		t.Fatalf("~/home-state made %q, want %q", home.BaseDir.Path, want)
	}

	busy := filepath.Join(e.Root, "src")
	if err := os.MkdirAll(busy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(busy, "main.go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{busy, "relative/state", "~other/state"} {
		if response := e.HTTPPostJSON(base+"/api/create-basedir", map[string]string{"path": path}); response.Status != 400 {
			t.Errorf("POST %q = %d, want 400: %s", path, response.Status, response.Body)
		}
	}

	readOnly := e.StartWeb("--allow-control=false")
	if response := e.HTTPPostJSON(readOnly+"/api/create-basedir", map[string]string{"path": filepath.Join(e.Root, "never")}); response.Status != 403 {
		t.Fatalf("read-only POST = %d: %s", response.Status, response.Body)
	}
	if _, err := os.Stat(filepath.Join(e.Root, "never")); !os.IsNotExist(err) {
		t.Fatalf("a read-only server created a basedir: %v", err)
	}
	if page := e.HTTPGet(readOnly + "/"); strings.Contains(page.Body, `class="basedir-create"`) {
		t.Fatal("a read-only page offers +")
	}
}
