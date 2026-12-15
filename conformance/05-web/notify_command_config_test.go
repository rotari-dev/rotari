package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestWebSetsButNeverRevealsTheNotificationCommand: the Web API says whether
// a command channel is set and shows its other settings, never its
// arguments. A save keeps the file's arguments unless it asks to replace
// them; a command set this way runs when a later run ends; and replacing
// them with none removes the section.
func TestWebSetsButNeverRevealsTheNotificationCommand(t *testing.T) {
	covers(t, "NOT-8")
	e := support.NewEnv(t)
	if err := os.MkdirAll(e.Base, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(e.Base, "notifications.toml")
	if err := os.WriteFile(path, []byte("[command]\nargv = [\"notify\", \"--token\", \"hunter2\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	record := filepath.Join(t.TempDir(), "calls.txt")
	base := e.StartWeb()
	get := func() map[string]any {
		t.Helper()
		loaded := e.HTTPGet(base + "/api/notification-config")
		if loaded.Status != 200 || strings.Contains(loaded.Body, "hunter2") || strings.Contains(loaded.Body, record) {
			t.Fatalf("GET notification-config = %d %s", loaded.Status, loaded.Body)
		}
		var payload map[string]any
		if err := json.Unmarshal([]byte(loaded.Body), &payload); err != nil {
			t.Fatal(err)
		}
		return payload
	}
	save := func(request map[string]any) {
		t.Helper()
		if saved := e.HTTPPostJSON(base+"/api/save-notification-config", request); saved.Status != 200 {
			t.Fatalf("save = %d %s", saved.Status, saved.Body)
		}
	}

	payload := get()
	command, _ := payload["command"].(map[string]any)
	if payload["command_set"] != true || command["timeout"] != "5m0s" || command["argv"] != nil {
		t.Fatalf("GET command_set = %v, command = %v", payload["command_set"], command)
	}
	settings := payload["settings"].(map[string]any)
	settings["command"] = map[string]any{"argv": []string{"touch", "owned"}, "Argv": []string{"touch", "owned"}}
	save(map[string]any{"settings": settings})
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), `argv = ["notify", "--token", "hunter2"]`) || strings.Contains(string(data), "owned") {
		t.Fatalf("notifications.toml after a save that did not ask to replace the command = %q, %v", data, err)
	}

	command["timeout"] = "1m"
	save(map[string]any{"settings": settings, "command": command, "change_command_argv": true, "command_argv": []string{"sh", "-c", "echo call >> '" + record + "'"}})
	if payload := get(); payload["command_set"] != true || payload["command"].(map[string]any)["timeout"] != "1m0s" {
		t.Fatalf("GET after setting the command = %v", payload)
	}
	e.MustRotari("add", "-p", "p1", "--job-name", "ok", "--", "true")
	if run := e.RotariRun("run", "-p", "p1", "--quiet"); run.Code != 0 {
		t.Fatalf("run = %s", run)
	}
	if calls, err := os.ReadFile(record); err != nil || strings.Count(string(calls), "call") != 1 {
		t.Fatalf("the command set through the Web API ran %q, %v; want one call", calls, err)
	}

	save(map[string]any{"settings": settings, "change_command_argv": true, "command_argv": []string{}})
	if payload := get(); payload["command_set"] != false {
		t.Fatalf("command_set after removing the command = %v", payload["command_set"])
	}
}
