package web

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestWebConfigSaveChecksConcurrencyLevels checks that the Web UI refuses to
// save a [concurrency] table that run would reject, naming the file, and
// saves a valid one.
func TestWebConfigSaveChecksConcurrencyLevels(t *testing.T) {
	covers(t, "RES-39")
	e := support.NewEnv(t)
	path := filepath.Join(e.Base, "projects", "p", "config.toml")
	original := "[run]\nretry = 1\n"
	writeConfig(t, path, original)
	base := e.StartWeb()
	save := func(content string) support.HTTPResult {
		return e.HTTPPostJSON(base+"/api/save-config", map[string]any{"project_name": "p", "scope": "project", "path": path, "content": content})
	}
	for _, test := range []struct {
		content string
		want    string
	}{
		{"[concurrency.global]\ntotal = 50\n", "project config " + path + ": [concurrency.global] belongs in the global config"},
		{"[concurrency.project]\ntotal = -1\n", "project config " + path + ": concurrency.project.total must be a positive integer"},
		{"[concurrency.run]\ntotal = 1\n\n[run]\ntotal-concurrency = 2\n", "[concurrency.run] total and [run] total-concurrency both set the run's total limit"},
	} {
		if got := save(test.content); got.Status != http.StatusBadRequest || !strings.Contains(got.Body, test.want) {
			t.Errorf("save %q: status %d, body %q; want 400 with %q", test.content, got.Status, got.Body, test.want)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != original {
			t.Fatalf("project config after a refused save = %q, err = %v", data, err)
		}
	}
	changed := "[concurrency.project]\ntag.idea = 10\n"
	if got := save(changed); got.Status != http.StatusOK {
		t.Fatalf("save of a project level: status %d, body %q", got.Status, got.Body)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != changed {
		t.Fatalf("project config = %q, err = %v", data, err)
	}
}
