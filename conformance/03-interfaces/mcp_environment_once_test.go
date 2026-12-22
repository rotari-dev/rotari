package interfaces

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// An MCP session hears the default-environment warning once for each
// project, while every response still reports the NONE environment; a new
// session, or another project, hears it again (MCP-20).
func TestDefaultEnvironmentWarningOncePerSessionAndProject(t *testing.T) {
	covers(t, "MCP-20")
	const warning = "MCP defaults to NONE"
	for _, profile := range []string{"agent", "cli"} {
		t.Run(profile, func(t *testing.T) {
			e := support.NewEnv(t)
			e.UseShortMaster()
			dir := mcpWorkdir(t, e)
			for _, project := range []string{"env", "other"} {
				e.MustRotari("add", "-p", project, "--", "true")
			}
			open := func() *mcpSession {
				if profile == "agent" {
					return startMCP(t, e)
				}
				session, _ := startMCPWithArgs(t, e, "--tools", "cli")
				return session
			}
			type preview struct {
				Environment struct{ Mode, Source string }
				Summary     string   `json:"environment_summary"`
				Warnings    []string `json:"warnings"`
				Text        string   `json:"text"`
				Result      struct {
					Warnings []string `json:"warnings"`
				} `json:"result"`
			}
			// previewRun previews a run of project in session and reports
			// whether the response gave the warning anywhere.
			previewRun := func(session *mcpSession, project string) (preview, bool) {
				t.Helper()
				var output preview
				var raw json.RawMessage
				var message string
				if profile == "agent" {
					target := map[string]any{"basedir_ref": baseDirRef(t, session, project), "project": project, "cwd": dir}
					message = session.call("rotari_preview_run", target, &raw)
				} else {
					message = session.call("run", map[string]any{"cwd": dir, "basedir": e.Base, "project": project, "dry_run": true}, &raw)
				}
				if message != "" {
					t.Fatalf("%s preview: %s", project, message)
				}
				if err := json.Unmarshal(raw, &output); err != nil {
					t.Fatal(err)
				}
				if output.Environment.Mode != "NONE" || output.Environment.Source != "default" || output.Summary == "" {
					t.Fatalf("%s preview lost its environment: %s", project, raw)
				}
				return output, strings.Contains(string(raw), warning)
			}

			first := open()
			output, warned := previewRun(first, "env")
			if !warned || !containsText(output.Warnings, "once per MCP session") {
				t.Fatalf("first preview warnings = %q", output.Warnings)
			}
			if profile == "cli" && (!strings.Contains(output.Text, warning) || !containsText(output.Result.Warnings, warning)) {
				t.Fatalf("first preview text %q, result warnings %q", output.Text, output.Result.Warnings)
			}
			if _, warned := previewRun(first, "env"); warned {
				t.Fatal("the same session heard the warning again for the same project")
			}
			if _, warned := previewRun(first, "other"); !warned {
				t.Fatal("another project in the session did not hear the warning")
			}
			if _, warned := previewRun(open(), "env"); !warned {
				t.Fatal("a new session did not hear the warning")
			}
		})
	}
}
