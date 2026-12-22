package conformance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNotFoundIDsNameWhatTheyMatch checks SEL-14: --run-id and --job-id
// take only IDs, and a value they do not find fails with an error that
// names the value, where it was looked for, and what it matches instead.
func TestNotFoundIDsNameWhatTheyMatch(t *testing.T) {
	covers(t, "SEL-14")
	e := newEnv(t).in(t).without("ROTARI_BASEDIR")
	base := filepath.Join(e.root, "base")
	rotari := func(args ...string) result {
		return e.rotari(append(args[:1:1], append([]string{"-b", base, "-p", "p"}, args[1:]...)...)...)
	}
	mustRotari := func(args ...string) result {
		t.Helper()
		r := rotari(args...)
		if r.code != 0 {
			t.Fatalf("unexpected failure: %s", r)
		}
		return r
	}
	lastRun := func() string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(base, "projects", "p", "meta.json"))
		if err != nil {
			t.Fatal(err)
		}
		var meta struct {
			LastRunID string `json:"last_run_id"`
		}
		if err := json.Unmarshal(data, &meta); err != nil || meta.LastRunID == "" {
			t.Fatalf("meta.json = %s, %v; want its last run", data, err)
		}
		return meta.LastRunID
	}
	agg := addedJobID(t, mustRotari("add", "--job-name", "agg", "--", "true"))
	mustRotari("run", "--run-name", "first", "--quiet")
	first := lastRun()
	mustRotari("add", "--job-name", "b", "--", "true")
	mustRotari("run", "--run-name", "again", "--quiet")
	againOlder := lastRun()
	mustRotari("add", "--job-name", "c", "--", "true")
	mustRotari("run", "--run-name", "again", "--quiet")
	againNewer := lastRun()
	mustRotari("add", "--job-name", "q", "--", "true")

	runName := `run "first" not found in project "p"; "first" is the name of run ` + first + `: use --run-id ` + first + ` (MCP run_id)`
	olderID := `job ID "` + agg + `" not found in queues or latest runs; job "` + agg + `" is in run ` + first + `: use --run-id ` + first + ` (MCP run_id)`
	queuedName := `"q" is a job name, and --job-id takes only job IDs: select it with --job-name (MCP job_name)`
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"show", "--run-id", "first"}, runName},
		{[]string{"retry", "--run-id", "first", "--dry-run"}, runName},
		{[]string{"wait", "--run-id", "first"}, runName},
		{[]string{"show", "--run-id", "again"}, `"again" is the name of runs ` + againNewer + `, ` + againOlder + ` (newest first): pass one to --run-id (MCP run_id)`},
		{[]string{"show", "--job-id", agg}, olderID},
		{[]string{"retry", "--job-id", agg, "--dry-run"}, olderID},
		{[]string{"retry", "--job-id", "agg", "--dry-run"}, `job ID "agg" not found in queues or latest runs; "agg" is a job name, and --job-id takes only job IDs: a job of that name is in run ` + first + `: use --run-id ` + first + ` with --job-name (MCP run_id and job_name)`},
		{[]string{"retry", "--job-id", "nope", "--dry-run"}, `job ID "nope" not found in queues or latest runs`},
		{[]string{"change", "--job-id", "q", "--timeout", "5m", "--dry-run"}, `job ID "q" not found in the queue of project "p"; ` + queuedName},
		{[]string{"remove", "--job-id", "q"}, `job ID "q" not found in the queue of project "p"; ` + queuedName},
		{[]string{"change", "--run-id", first, "--job-id", "agg", "--timeout", "5m", "--dry-run"}, `job ID "agg" not found in run ` + first + ` (restored as the queue of project "p"); "agg" is a job name`},
		{[]string{"copy", "--run-id", first, "--job-id", "agg", "--append", "--dry-run"}, `job ID "agg" not found in run ` + first + `; "agg" is a job name`},
		{[]string{"retry", "--run-id", first, "--job-id", "agg", "--dry-run"}, `job ID "agg" not found in run ` + first + `; "agg" is a job name`},
		{[]string{"run", "--run-id", first, "--job-id", "agg", "--dry-run"}, `job ID "agg" not found in run ` + first + `; "agg" is a job name`},
	} {
		r := rotari(tc.args...)
		if r.code == 0 || !strings.Contains(r.stderr, tc.want) {
			t.Errorf("%s\nwant an error containing %q", r, tc.want)
		}
	}
	// What the errors point to works.
	mustRotari("show", "--run-id", first)
	mustRotari("retry", "--run-id", first, "--job-name", "agg", "--dry-run")
	mustRotari("change", "--job-name", "q", "--timeout", "5m", "--dry-run")
}
