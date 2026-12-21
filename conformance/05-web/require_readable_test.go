package web

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestWebChangeSetsAndClearsRequiredReadablePaths: /api/change replaces a
// queued job's require_readable paths and clears them as change
// --require-readable and --clear-require-readable do, and refuses an
// invalid path or both at once without changing the job.
func TestWebChangeSetsAndClearsRequiredReadablePaths(t *testing.T) {
	covers(t, "WEB-87")
	e := support.NewEnv(t)
	id := support.AddedJobID(t, e.MustRotari("add", "-p", "p1", "--require-readable", "/shared/old", "--", "true"))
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
	paths := func() []string {
		t.Helper()
		var shown struct {
			Commands struct {
				Commands []struct {
					ID              string   `json:"id"`
					RequireReadable []string `json:"require_readable"`
				} `json:"commands"`
			} `json:"commands"`
		}
		output := e.MustRotari("show", "-p", "p1", "--json").Stdout
		if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Commands.Commands) != 1 || shown.Commands.Commands[0].ID != id {
			t.Fatalf("show --json: %v\n%s", err, output)
		}
		return shown.Commands.Commands[0].RequireReadable
	}

	if got := change(`,"require_readable":["/shared/data","it's $HOME"]`); got.Status != http.StatusOK {
		t.Fatalf("set require_readable = %d %s", got.Status, got.Body)
	}
	want := []string{"/shared/data", "it's $HOME"}
	if got := paths(); !slices.Equal(got, want) {
		t.Fatalf("paths after the change = %q, want %q", got, want)
	}
	for _, refused := range []string{`,"require_readable":[""]`, `,"require_readable":["a\nb"]`, `,"require_readable":["/x"],"clear_require_readable":true`} {
		if got := change(refused); got.Status == http.StatusOK {
			t.Errorf("change with %s = %d %s, want it refused", refused, got.Status, got.Body)
		}
	}
	if got := paths(); !slices.Equal(got, want) {
		t.Fatalf("refused changes left paths %q, want %q", got, want)
	}
	if got := change(`,"clear_require_readable":true`); got.Status != http.StatusOK {
		t.Fatalf("clear require_readable = %d %s", got.Status, got.Body)
	}
	if got := paths(); len(got) != 0 {
		t.Fatalf("paths after clearing = %q", got)
	}
}

func TestWebChangeSetsEnvironmentWithoutReplacingIt(t *testing.T) {
	covers(t, "WEB-88")
	e := support.NewEnv(t)
	id := support.AddedJobID(t, e.MustRotari("add", "-p", "p1",
		"--env", "EXP_ID=E1", "--env", "SEED=7", "--", "true"))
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
	environment := func() []string {
		t.Helper()
		var shown struct {
			Commands struct {
				Commands []struct {
					ID          string   `json:"id"`
					Environment []string `json:"environment"`
				} `json:"commands"`
			} `json:"commands"`
		}
		output := e.MustRotari("show", "-p", "p1", "--json").Stdout
		if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Commands.Commands) != 1 || shown.Commands.Commands[0].ID != id {
			t.Fatalf("show --json: %v\n%s", err, output)
		}
		return shown.Commands.Commands[0].Environment
	}

	if got := change(`,"set_environment":["SEED=42","MODE=eval","TOKEN=a=b"]`); got.Status != http.StatusOK {
		t.Fatalf("set_environment = %d %s", got.Status, got.Body)
	}
	want := []string{"EXP_ID=E1", "SEED=42", "MODE=eval", "TOKEN=a=b"}
	if got := environment(); !slices.Equal(got, want) {
		t.Fatalf("environment after set_environment = %q, want %q", got, want)
	}
	if got := change(`,"set_environment":["MODE=bad"],"clear_environment":true`); got.Status == http.StatusOK {
		t.Errorf("conflicting environment edit = %d %s, want it refused", got.Status, got.Body)
	}
	if got := environment(); !slices.Equal(got, want) {
		t.Fatalf("refused change left environment %q, want %q", got, want)
	}
}

func TestWebChangeSetsOneExecutorOption(t *testing.T) {
	covers(t, "WEB-91")
	e := support.NewEnv(t)
	id := support.AddedJobID(t, e.MustRotari("add", "-p", "p1", "-e", "slurm",
		"--executor-option=--mem=8G", "--executor-option=--exclude=n1", "--", "true"))
	base := e.StartWeb()
	serverURL, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	page := map[string]string{"X-Rotari-Token": support.WebTokenFor(base), "Origin": "http://" + serverURL.Host}
	change := func(fields string) support.HTTPResult {
		t.Helper()
		return e.HTTPDo(http.MethodPost, base+"/api/change", page, `{"project_name":"p1","job_id":"`+id+`"`+fields+`}`)
	}
	options := func() []string {
		t.Helper()
		var shown struct {
			Commands struct {
				Commands []struct {
					ExecutorOptions []string `json:"executor_options"`
				} `json:"commands"`
			} `json:"commands"`
		}
		output := e.MustRotari("show", "-p", "p1", "--json").Stdout
		if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Commands.Commands) != 1 {
			t.Fatalf("show --json: %v\n%s", err, output)
		}
		return shown.Commands.Commands[0].ExecutorOptions
	}

	if got := change(`,"set_executor_options":["--mem=56G","--time=2:00:00"]`); got.Status != http.StatusOK {
		t.Fatalf("set_executor_options = %d %s", got.Status, got.Body)
	}
	want := []string{"--mem=56G", "--exclude=n1", "--time=2:00:00"}
	if got := options(); !slices.Equal(got, want) {
		t.Fatalf("executor options after set_executor_options = %q, want %q", got, want)
	}
	for _, refused := range []string{
		`,"set_executor_options":["--mem=1G"],"executor_options":["--mem=1G"]`,
		`,"set_executor_options":["--mem=1G"],"clear_executor_options":true`,
		`,"set_executor_options":["--mem 1G"]`,
	} {
		if got := change(refused); got.Status == http.StatusOK {
			t.Errorf("change %s = %d %s, want it refused", refused, got.Status, got.Body)
		}
	}
	if got := options(); !slices.Equal(got, want) {
		t.Fatalf("refused changes left executor options %q, want %q", got, want)
	}
}

// TestWebChangeRefusesSettingAndClearingWrittenPatterns: /api/change refuses
// a written pattern list together with clearing it, as change does, and
// leaves the job's patterns unchanged.
func TestWebChangeRefusesSettingAndClearingWrittenPatterns(t *testing.T) {
	covers(t, "WEB-92")
	e := support.NewEnv(t)
	id := support.AddedJobID(t, e.MustRotari("add", "-p", "p1", "--expect-written", "old-expect", "--require-written", "old-require", "--", "true"))
	base := e.StartWeb()
	serverURL, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	page := map[string]string{"X-Rotari-Token": support.WebTokenFor(base), "Origin": "http://" + serverURL.Host}
	for _, refused := range []string{
		`,"expect_written":["new"],"clear_expect_written":true`,
		`,"require_written":["new"],"clear_require_written":true`,
	} {
		got := e.HTTPDo(http.MethodPost, base+"/api/change", page, `{"project_name":"p1","job_id":"`+id+`","command":["true"]`+refused+`}`)
		if got.Status == http.StatusOK {
			t.Errorf("change with %s = %d %s, want it refused", refused, got.Status, got.Body)
		}
	}
	var shown struct {
		Commands struct {
			Commands []struct {
				ExpectWritten  []string `json:"expect_written"`
				RequireWritten []string `json:"require_written"`
			} `json:"commands"`
		} `json:"commands"`
	}
	output := e.MustRotari("show", "-p", "p1", "--json").Stdout
	if err := json.Unmarshal([]byte(output), &shown); err != nil || len(shown.Commands.Commands) != 1 {
		t.Fatalf("show --json: %v\n%s", err, output)
	}
	job := shown.Commands.Commands[0]
	if !slices.Equal(job.ExpectWritten, []string{"old-expect"}) || !slices.Equal(job.RequireWritten, []string{"old-require"}) {
		t.Fatalf("patterns after refused changes = %q, %q; want unchanged", job.ExpectWritten, job.RequireWritten)
	}
}
