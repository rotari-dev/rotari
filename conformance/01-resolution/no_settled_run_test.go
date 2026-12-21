package resolution

import (
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestNoSettledRunNamesTheOpenRun checks RES-15 for a project whose runs
// are all active or interrupted: a command that falls back to the newest
// settled run refuses, naming the open run and how to wait for or recover
// it, rather than saying the project has no previous run.
func TestNoSettledRunNamesTheOpenRun(t *testing.T) {
	covers(t, "RES-15")
	e := support.NewEnv(t)
	commands := func(project string) map[string][]string {
		return map[string][]string{
			"retry":              {"retry", "-p", project, "--quiet"},
			"retry --dry-run":    {"retry", "-p", project, "--dry-run"},
			"retry --to-project": {"retry", "-p", project, "--to-project", project + "-copy", "--quiet"},
			"copy":               {"copy", "-p", project, "--to-project", project + "-copy"},
		}
	}
	check := func(t *testing.T, project, runID string, want ...string) {
		t.Helper()
		for name, args := range commands(project) {
			r := e.Rotari(args...)
			if r.Code == 0 || strings.Contains(r.Stderr, "no previous run") || !strings.Contains(r.Stderr, runID) {
				t.Errorf("%s = %s; want a refusal naming run %s", name, r, runID)
				continue
			}
			for _, text := range want {
				if !strings.Contains(r.Stderr, text) {
					t.Errorf("%s does not say %q: %s", name, text, r.Stderr)
				}
			}
		}
	}

	t.Run("interrupted", func(t *testing.T) {
		jobID := e.OrphanRun("broken", "sleep 3; exit 7")
		t.Cleanup(func() { e.JobExitStatus("broken", jobID) })
		runID := e.LastRunID("broken")
		check(t, "broken", runID, "interrupted", "rotari unlock")
		// A job added since needs the newest settled run for its result too.
		e.MustRotari("add", "-p", "broken", "--", "true")
		if r := e.Rotari("retry", "-p", "broken", "--dry-run"); r.Code == 0 || strings.Contains(r.Stderr, "no previous run") || !strings.Contains(r.Stderr, "rotari unlock") {
			t.Errorf("retry with a queued job = %s; want a refusal naming the interrupted run", r)
		}
	})
	t.Run("active", func(t *testing.T) {
		run := e.StartRun("active", 1, true)
		check(t, "active", run.RunID, "still running", "rotari wait")
	})
	t.Run("none", func(t *testing.T) {
		e.MustRotari("add", "-p", "fresh", "--", "true")
		if r := e.Rotari("retry", "-p", "fresh", "--quiet"); r.Code == 0 || !strings.Contains(r.Stderr, "no previous run") {
			t.Errorf("retry of a project without runs = %s; want it to say there is no previous run", r)
		}
	})
}
