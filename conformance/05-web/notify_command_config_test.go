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
	covers(t, "NOT-8", "NOT-11")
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
	// The Webhook URL is a secret too; nothing listens on it, so the run's
	// coordinator warns about it where its owner looks.
	const hookURL = "http://127.0.0.1:9/hook-token"
	save(map[string]any{"settings": settings, "command": command, "change_command_argv": true, "command_argv": []string{"sh", "-c", "echo call >> '" + record + "'"},
		"change_webhook_url": true, "webhook_url": hookURL})
	if payload := get(); payload["command_set"] != true || payload["command"].(map[string]any)["timeout"] != "1m0s" {
		t.Fatalf("GET after setting the command = %v", payload)
	}
	if err := os.WriteFile(filepath.Join(e.Base, "config.toml"), []byte("[environment]\nmode = 'ALL'\nset = { DATA = 'private-setting' }\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("add", "-p", "p1", "--job-name", "ok", "--", "true")
	if run := e.RotariRun("run", "-p", "p1", "--quiet"); run.Code != 0 {
		t.Fatalf("run = %s", run)
	}
	if calls, err := os.ReadFile(record); err != nil || strings.Count(string(calls), "call") != 1 {
		t.Fatalf("the command set through the Web API ran %q, %v; want one call", calls, err)
	}

	// Neither the run's config snapshot, through the Web API or a static
	// export, nor its notify-command.log reveals the command's arguments or
	// the Webhook URL; the whole file is kept for its owner alone.
	runID := e.LastRunID("p1")
	runDir := filepath.Join(e.Base, "projects", "p1", "runs", runID)
	secrets := []string{record, "hook-token", "hunter2", "private-setting"}
	reveals := func(text string) string {
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				return secret
			}
		}
		return ""
	}
	configs := e.HTTPGet(base + "/api/config?project_name=p1&run_id=" + runID)
	// JSON escapes "<" and ">", so look for the marker's word.
	if configs.Status != 200 || reveals(configs.Body) != "" || !strings.Contains(configs.Body, "redacted") {
		t.Fatalf("run config snapshot = %d %s", configs.Status, configs.Body)
	}
	log, err := os.ReadFile(filepath.Join(runDir, "notify-command.log"))
	if err != nil || reveals(string(log)) != "" || !strings.Contains(string(log), `run "sh" (2 arguments)`) ||
		!strings.Contains(string(log), "WARNING: webhook notification failed") {
		t.Fatalf("notify-command.log = %q, %v", log, err)
	}
	if info, err := os.Stat(filepath.Join(runDir, "notifications.private.toml")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("private notification settings = %v, %v", info, err)
	}
	static := filepath.Join(e.Root, "static")
	e.MustRotari("web", "--static-dir", static)
	if err := filepath.WalkDir(static, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil && reveals(string(data)) != "" {
			t.Errorf("static export %s reveals %q", path, reveals(string(data)))
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}

	save(map[string]any{"settings": settings, "change_command_argv": true, "command_argv": []string{}})
	if payload := get(); payload["command_set"] != false {
		t.Fatalf("command_set after removing the command = %v", payload["command_set"])
	}
}
