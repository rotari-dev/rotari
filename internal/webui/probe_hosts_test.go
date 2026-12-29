package webui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/probehosts"
)

// /api/probe-hosts lists each registered state directory's schedules and
// saves one state directory's list: only with job control, only over the
// revision read, and over the file's own comments only when asked.
func TestProbeHostsAPI(t *testing.T) {
	baseDir := t.TempDir()
	options := testOptions(baseDir, true)
	handler := Handler(options)
	type listing struct {
		Enabled  bool `json:"enabled"`
		CanEdit  bool `json:"can_edit"`
		BaseDirs []struct {
			BaseDir   webBaseDir          `json:"basedir"`
			Path      string              `json:"path"`
			Exists    bool                `json:"exists"`
			Revision  string              `json:"revision"`
			Problem   string              `json:"problem"`
			Schedules []probehosts.Status `json:"schedules"`
		} `json:"basedirs"`
	}
	get := func() listing {
		t.Helper()
		answer := serveJSON(t, handler, http.MethodGet, "/api/probe-hosts", "")
		if answer.Code != http.StatusOK {
			t.Fatalf("GET = %d: %s", answer.Code, answer.Body)
		}
		return decodeBody[listing](t, answer)
	}
	empty := get()
	if empty.Enabled || !empty.CanEdit || len(empty.BaseDirs) != 1 || empty.BaseDirs[0].Exists || len(empty.BaseDirs[0].Schedules) != 0 {
		t.Fatalf("listing without a file = %+v", empty)
	}
	id := empty.BaseDirs[0].BaseDir.ID
	save := func(revision, schedules string, drop bool) *httptest.ResponseRecorder {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"basedir": id, "revision": revision, "schedules": json.RawMessage(schedules), "drop_comments": drop})
		return serveJSON(t, handler, http.MethodPost, "/api/probe-hosts", string(body))
	}
	if answer := save("", `[{"name":"nightly","partition":"gpu","interval":"1h"}]`, false); answer.Code != http.StatusOK {
		t.Fatalf("create = %d: %s", answer.Code, answer.Body)
	}
	created := get()
	listed := created.BaseDirs[0]
	if !listed.Exists || listed.Revision == "" || len(listed.Schedules) != 1 || listed.Schedules[0].Name != "nightly" || listed.Schedules[0].Interval != "1h" || !*listed.Schedules[0].Enabled {
		t.Fatalf("listing after create = %+v", listed)
	}
	// A save over a revision no longer on disk is refused.
	if answer := save("", `[]`, false); answer.Code != http.StatusConflict {
		t.Fatalf("stale save = %d: %s", answer.Code, answer.Body)
	}
	// Comments of the file's own are dropped only when asked.
	data, err := os.ReadFile(listed.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(listed.Path, append([]byte("# keep the GPU nodes healthy\n"), data...), 0o600); err != nil {
		t.Fatal(err)
	}
	revision := get().BaseDirs[0].Revision
	answer := save(revision, `[{"name":"nightly","partition":"gpu","enabled":false}]`, false)
	if answer.Code != http.StatusConflict || answer.Header().Get("X-Rotari-Probe-Hosts") != "own-comments" {
		t.Fatalf("save over comments = %d %v: %s", answer.Code, answer.Header(), answer.Body)
	}
	if answer := save(revision, `[{"name":"nightly","partition":"gpu","enabled":false}]`, true); answer.Code != http.StatusOK {
		t.Fatalf("save dropping comments = %d: %s", answer.Code, answer.Body)
	}
	if saved := get().BaseDirs[0].Schedules; len(saved) != 1 || *saved[0].Enabled {
		t.Fatalf("schedule after turning off = %+v", saved)
	}
	// An invalid schedule, an unknown field, an unknown basedir, and a
	// missing list are refused.
	revision = get().BaseDirs[0].Revision
	for _, body := range []string{
		`{"basedir":"` + id + `","revision":"` + revision + `","schedules":[{"name":"bad name","partition":"gpu"}]}`,
		`{"basedir":"` + id + `","revision":"` + revision + `","schedules":[],"extra":1}`,
		`{"basedir":"nosuch","revision":"","schedules":[]}`,
		`{"basedir":"` + id + `","revision":"` + revision + `"}`,
	} {
		if answer := serveJSON(t, handler, http.MethodPost, "/api/probe-hosts", body); answer.Code != http.StatusBadRequest {
			t.Errorf("POST %s = %d: %s", body, answer.Code, answer.Body)
		}
	}
	// Without job control the schedules are read, not saved.
	readOnly := Handler(testOptions(baseDir, false))
	if answer := serveJSON(t, readOnly, http.MethodPost, "/api/probe-hosts", `{"basedir":"`+id+`","revision":"`+revision+`","schedules":[]}`); answer.Code != http.StatusForbidden {
		t.Fatalf("read-only save = %d: %s", answer.Code, answer.Body)
	}
	answer = serveJSON(t, readOnly, http.MethodGet, "/api/probe-hosts", "")
	if got := decodeBody[listing](t, answer); got.CanEdit || len(got.BaseDirs[0].Schedules) != 1 {
		t.Fatalf("read-only listing = %+v", got)
	}
	// With --allow-exec the server says it submits them.
	enabled := testOptions(baseDir, true)
	enabled.Scheduler = periodic.New(probehosts.NewKind(func() []string { return nil }, "/bin/false", nil))
	answer = serveJSON(t, Handler(enabled), http.MethodGet, "/api/probe-hosts", "")
	if !strings.Contains(answer.Body.String(), `"enabled":true`) {
		t.Fatalf("listing with the scheduler = %s", answer.Body)
	}
}
