package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestWebChangeSetsAndClearsProbeRequirements: /api/change replaces a
// queued job's require_gpus and require_free and clears them as change
// --require-gpus, --require-free, and their --clear options do, and refuses
// an invalid value or a value with its clear without changing the job.
func TestWebChangeSetsAndClearsProbeRequirements(t *testing.T) {
	covers(t, "WEB-94")
	e := support.NewEnv(t)
	id := support.AddedJobID(t, e.MustRotari("add", "-p", "p1", "--require-gpus", "1", "--require-free", "/old=1G", "--", "true"))
	base := e.StartWeb()
	serverURL, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	page := map[string]string{"X-Rotari-Token": support.WebTokenFor(base), "Origin": "http://" + serverURL.Host}
	change := func(fields string) support.HTTPResult {
		t.Helper()
		return e.HTTPDo(http.MethodPost, base+"/api/change", page, `{"project_name":"p1","job_id":"`+id+`","command":["true"]`+fields+`}`)
	}
	requirements := func() (*int, []string) {
		t.Helper()
		var shown struct {
			Commands struct {
				Commands []struct {
					ID          string   `json:"id"`
					RequireGPUs *int     `json:"require_gpus"`
					RequireFree []string `json:"require_free"`
				} `json:"commands"`
			} `json:"commands"`
		}
		output := e.MustRotari("show", "-p", "p1", "--json").Stdout
		if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Commands.Commands) != 1 || shown.Commands.Commands[0].ID != id {
			t.Fatalf("show --json: %v\n%s", err, output)
		}
		return shown.Commands.Commands[0].RequireGPUs, shown.Commands.Commands[0].RequireFree
	}
	check := func(when string, wantGPUs int, wantFree ...string) {
		t.Helper()
		gpus, free := requirements()
		if (wantGPUs < 0) != (gpus == nil) || gpus != nil && *gpus != wantGPUs || !slices.Equal(free, wantFree) {
			t.Fatalf("%s: requirements gpus %v free %q, want %d %q", when, gpus, free, wantGPUs, wantFree)
		}
	}

	if got := change(`,"require_gpus":0,"require_free":["/scratch=50G","tmp=1M"]`); got.Status != http.StatusOK {
		t.Fatalf("set requirements = %d %s", got.Status, got.Body)
	}
	check("after the change", 0, "/scratch=50G", "tmp=1M")
	for _, refused := range []string{
		`,"require_gpus":-1`,
		`,"require_free":["/scratch"]`,
		`,"require_free":["/a=1G","/a=2G"]`,
		`,"require_gpus":2,"clear_require_gpus":true`,
		`,"require_free":["/x=1G"],"clear_require_free":true`,
	} {
		if got := change(refused); got.Status == http.StatusOK {
			t.Errorf("change with %s = %d %s, want it refused", refused, got.Status, got.Body)
		}
	}
	check("after refused changes", 0, "/scratch=50G", "tmp=1M")
	if got := change(`,"clear_require_gpus":true,"clear_require_free":true`); got.Status != http.StatusOK {
		t.Fatalf("clear requirements = %d %s", got.Status, got.Body)
	}
	check("after clearing", -1)
}
