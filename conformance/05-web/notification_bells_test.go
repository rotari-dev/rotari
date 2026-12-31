package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func switchBell(e *support.Env, base, basedirID, project string, off bool) int {
	bell := map[string]any{"basedir": basedirID, "off": off}
	if project != "" {
		bell["project"] = project
	}
	return e.HTTPPostJSON(base+"/api/notifications/bells", map[string]any{"bells": []any{bell}}).Status
}

// An off bell of a project, or of its basedir, stops the inbox, `rotari
// notifications`, and the notification command, for runs with --notify always
// too and with no server running. The runs still record, so turning the bell
// on shows them. The bells outlive the server, need control, and are forgotten
// with a deleted project.
func TestNotificationBellsStopEveryChannel(t *testing.T) {
	covers(t, "NOT-13", "WEB-106")
	e := support.NewEnv(t)
	if err := os.MkdirAll(e.Base, 0o700); err != nil {
		t.Fatal(err)
	}
	seen := filepath.Join(e.Root, "seen")
	settings := "[command]\nargv = [\"sh\", \"-c\", \"cat >/dev/null; echo ran >> '" + seen + "'\"]\n"
	if err := os.WriteFile(filepath.Join(e.Base, "notifications.toml"), []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	base := e.StartWeb()
	id := currentBasedirID(t, e, base)
	readOnly := e.StartWeb("--allow-control=false")
	if status := switchBell(e, readOnly, id, "", true); status != 403 {
		t.Fatalf("read-only switch = %d", status)
	}
	run := func(project string) (told bool) {
		t.Helper()
		_ = os.Remove(seen)
		e.MustRotari("add", "-p", project, "--", "true")
		e.MustRotari("run", "-p", project, "--quiet", "--notify", "always")
		_, err := os.Stat(seen)
		return err == nil
	}
	// check compares both what the inbox and the command line list with want,
	// projects newest first.
	check := func(when string, want ...string) {
		t.Helper()
		var inbox, listed []string
		for _, entry := range getInbox(t, e, readOnly).Entries {
			inbox = append(inbox, strings.Split(strings.TrimPrefix(entry.URL, "/_basedir/"+id+"/project/"), "/")[0])
		}
		result := e.MustRotari("notifications", "--json")
		var entries []struct {
			Project string `json:"project"`
		}
		if err := json.Unmarshal([]byte(result.Stdout), &entries); err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			listed = append([]string{entry.Project}, listed...)
		}
		if strings.Join(inbox, " ") != strings.Join(want, " ") || strings.Join(listed, " ") != strings.Join(want, " ") {
			t.Errorf("%s: inbox %v, rotari notifications %v, want %v", when, inbox, listed, want)
		}
		if leftOut := strings.Contains(result.Stderr, "bell is off"); leftOut != (when != "one run") {
			t.Errorf("%s: stderr = %q", when, result.Stderr)
		}
	}

	if !run("loud") {
		t.Error("the command did not run with every bell on")
	}
	check("one run", "loud")
	if status := switchBell(e, base, id, "quiet", true); status != 200 {
		t.Fatalf("switch = %d", status)
	}
	if run("quiet") || !run("other") {
		t.Error("the command does not follow the project's bell")
	}
	check("project off", "other", "loud")
	if status := switchBell(e, base, id, "", true); status != 200 {
		t.Fatalf("switch = %d", status)
	}
	if run("other") {
		t.Error("the command ran with its basedir's bell off")
	}
	check("basedir off")

	restarted := e.StartWeb()
	check("after a restart")
	if status := switchBell(e, restarted, id, "", false); status != 200 {
		t.Fatalf("switch = %d", status)
	}
	check("basedir on again", "other", "other", "loud")
}

// The inbox's 50 entries are counted after the bells, so a busy project that
// is off does not push out the others.
func TestNotificationBellsApplyBeforeTheInboxLimit(t *testing.T) {
	covers(t, "WEB-106")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "loud", "--", "true")
	e.MustRotari("run", "-p", "loud", "--quiet")
	directory := filepath.Join(e.Master, "notifications")
	path := filepath.Join(directory, e.LastRunID("loud")+".jsonl")
	line, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// Sixty newer records of a project "busy", made from the real one.
	for index := range 60 {
		var record map[string]any
		if err := json.Unmarshal(line, &record); err != nil {
			t.Fatal(err)
		}
		runID := "busy-" + string(rune('a'+index/26)) + string(rune('a'+index%26))
		created := record["created_at"].(string)
		record["created_at"] = strings.Replace(created, created[20:29], "999999999", 1)
		record["id"], record["run_id"], record["project"] = runID+"-1", runID, "busy"
		for _, event := range record["events"].([]any) {
			event.(map[string]any)["run_id"], event.(map[string]any)["project"] = runID, "busy"
		}
		data, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, runID+".jsonl"), append(data, '\n'), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	base := e.StartWeb()
	id := currentBasedirID(t, e, base)
	if entries := getInbox(t, e, base).Entries; len(entries) != 50 {
		t.Fatalf("entries with every bell on = %d, want 50", len(entries))
	}
	if status := switchBell(e, base, id, "busy", true); status != 200 {
		t.Fatalf("switch = %d", status)
	}
	if entries := getInbox(t, e, base).Entries; len(entries) != 1 || !strings.Contains(entries[0].URL, "/project/loud/") {
		t.Fatalf("entries with the busy project off = %+v", entries)
	}
}

// Deleting a project turns its bell back on, so a new one of its name
// notifies, whether the command line or the Web UI deletes it.
func TestDeletingAProjectForgetsItsBell(t *testing.T) {
	covers(t, "NOT-13")
	e := support.NewEnv(t)
	base := e.StartWeb()
	id := currentBasedirID(t, e, base)
	for _, way := range []string{"cli", "web"} {
		e.MustRotari("add", "-p", way, "--", "true")
		if status := switchBell(e, base, id, way, true); status != 200 {
			t.Fatalf("switch = %d", status)
		}
		if way == "cli" {
			e.MustRotari("delete", "-p", way, "--project")
		} else if response := e.HTTPPostJSON(base+"/api/delete-project", map[string]any{"project_name": way}); response.Status != 200 {
			t.Fatalf("delete = %d %s", response.Status, response.Body)
		}
		if muted, err := os.ReadFile(filepath.Join(e.Master, "notifications", "muted.json")); err != nil || strings.Contains(string(muted), `"`+way+`"`) {
			t.Errorf("%s: bells after the deletion = %s, %v", way, muted, err)
		}
	}
}
