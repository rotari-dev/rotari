package interfaces

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// One project per experiment is a common layout: a run interrupted in one
// project must stay in view while work goes on in another, until it is
// continued, released, or deleted (DUR-14).
func TestInterruptedRunsStayInViewFromOtherProjects(t *testing.T) {
	covers(t, "DUR-14")
	e := support.NewEnv(t)
	e.OrphanRun("stopped", "sleep 1")
	runID := e.LastRunID("stopped")
	e.MustRotari("add", "-p", "other", "--", "true")
	want := []string{
		"WARNING: 1 run in this state directory was interrupted and waits to be continued or released:",
		"project stopped run " + runID + " (",
		"rotari continue --project-name 'stopped' --run-id " + runID + " --dry-run",
	}
	for _, args := range [][]string{
		{"status", "-p", "other"},
		{"runs", "--basedir", e.Base, "-p", "other"},
		{"jobs", "--basedir", e.Base},
		{"show", "-p", "other"},
		{"add", "-p", "other", "--", "true"},
		{"run", "-p", "other", "--quiet"},
		{"lineage", "-p", "other"},
	} {
		result := e.Rotari(args...)
		for _, text := range want {
			if !strings.Contains(result.Stderr, text) {
				t.Errorf("rotari %s: stderr lacks %q:\n%s", strings.Join(args, " "), text, result.Stderr)
			}
		}
		if strings.Contains(result.Stdout, "was interrupted and waits") {
			t.Errorf("rotari %s: the notice reached stdout:\n%s", strings.Join(args, " "), result.Stdout)
		}
	}
	// Across every registered state directory, runs and jobs list the
	// interrupted run in their own output instead.
	for _, args := range [][]string{{"runs"}, {"jobs"}} {
		if result := e.Rotari(args...); !strings.Contains(result.Stdout, runID) && !strings.Contains(result.Stdout, "stopped") {
			t.Errorf("rotari %s does not list the interrupted run:\n%s", args[0], result.Stdout)
		}
	}
	// JSON on stdout stays parseable.
	var status map[string]any
	if err := json.Unmarshal([]byte(e.MustRotari("status", "-p", "other", "--json").Stdout), &status); err != nil {
		t.Fatalf("status --json: %v", err)
	}

	// MCP's CLI tools pass the line on as a warning.
	cli, _ := startMCPWithArgs(t, e, "--tools", "cli")
	var cliStatus struct {
		Warnings []string `json:"warnings"`
	}
	if message := cli.call("status", map[string]any{"cwd": e.Root, "basedir": e.Base, "project": "other"}, &cliStatus); message != "" {
		t.Fatal(message)
	}
	if !containsText(cliStatus.Warnings, "project stopped run "+runID) {
		t.Errorf("MCP status warnings = %q", cliStatus.Warnings)
	}
	// The agent profile's run preview names the tool, not a path.
	e.MustRotari("add", "-p", "other", "--", "true")
	agent := startMCP(t, e)
	var preview struct {
		Warnings []string `json:"warnings"`
	}
	target := map[string]any{"basedir_ref": baseDirRef(t, agent, "other"), "project": "other"}
	if message := agent.call("rotari_preview_run", target, &preview); message != "" {
		t.Fatal(message)
	}
	if !containsText(preview.Warnings, "rotari_preview_continue with project \"stopped\" and run_id "+runID) ||
		containsText(preview.Warnings, e.Base) {
		t.Errorf("MCP preview warnings = %q", preview.Warnings)
	}

	// Releasing the run, once its job has ended, ends the notice.
	support.WaitUntil(t, 15*time.Second, func() (bool, string) {
		result := e.Rotari("unlock", "-p", "stopped", "--run-id", runID)
		return result.Code == 0, result.Stderr
	})
	if result := e.Rotari("status", "-p", "other"); strings.Contains(result.Stderr, "was interrupted") {
		t.Errorf("the notice outlived the release:\n%s", result.Stderr)
	}
}

func containsText(lines []string, text string) bool {
	for _, line := range lines {
		if strings.Contains(line, text) {
			return true
		}
	}
	return false
}
