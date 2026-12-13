package web

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestWebNeitherRevealsNorSetsTheNotificationCommand: the Web API says only
// whether a command channel is set, never its arguments, and a save, even
// one naming a command, keeps the file's command as it is.
func TestWebNeitherRevealsNorSetsTheNotificationCommand(t *testing.T) {
	covers(t, "NOT-8")
	e := support.NewEnv(t)
	if err := os.MkdirAll(e.Base, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(e.Base, "notifications.toml")
	if err := os.WriteFile(path, []byte("[command]\nargv = [\"notify\", \"--token\", \"hunter2\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	base := e.StartWeb()
	loaded := e.HTTPGet(base + "/api/notification-config")
	if loaded.Status != 200 || strings.Contains(loaded.Body, "hunter2") || !strings.Contains(loaded.Body, `"command_set":true`) {
		t.Fatalf("GET notification-config = %d %s", loaded.Status, loaded.Body)
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(loaded.Body), &payload); err != nil {
		t.Fatal(err)
	}
	settings := payload["settings"].(map[string]any)
	settings["command"] = map[string]any{"argv": []string{"touch", "owned"}, "Argv": []string{"touch", "owned"}}
	if saved := e.HTTPPostJSON(base+"/api/save-notification-config", map[string]any{"settings": settings}); saved.Status != 200 {
		t.Fatalf("save = %d %s", saved.Status, saved.Body)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), `argv = ["notify", "--token", "hunter2"]`) || strings.Contains(string(data), "owned") {
		t.Fatalf("notifications.toml after a Web save = %q, %v; want the file's own command", data, err)
	}
}
