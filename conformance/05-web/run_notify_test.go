package web

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// run --notify decides whether how a run ended is notified, against what the
// settings select, for the inbox and the notification command alike.
func TestRunNotifyOverridesTheSettings(t *testing.T) {
	covers(t, "NOT-12")
	e := support.NewEnv(t)
	seen := filepath.Join(e.Root, "seen")
	settings := func(selected string) {
		text := "[browser]\nrun_success = " + selected + "\nrun_failure = " + selected + "\njob_failure = " + selected + "\n" +
			"[command]\nargv = [\"sh\", \"-c\", \"cat >/dev/null; echo ran >> '" + seen + "'\"]\nrun_success = " + selected + "\nrun_failure = " + selected + "\n"
		if err := os.WriteFile(filepath.Join(e.Base, "notifications.toml"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(e.Base, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		project, selected, notify string
		told                      bool
	}{
		{"plain-on", "true", "", true},
		{"plain-off", "false", "", false},
		{"never", "true", "never", false},
		{"always", "false", "always", true},
	} {
		settings(test.selected)
		_ = os.Remove(seen)
		e.MustRotari("add", "-p", test.project, "--", "true")
		args := []string{"run", "-p", test.project, "--quiet"}
		if test.notify != "" {
			args = append(args, "--notify", test.notify)
		}
		e.MustRotari(args...)
		if told := strings.Contains(e.MustRotari("notifications", "-p", test.project).Stdout, "run succeeded"); told != test.told {
			t.Errorf("%s: in the inbox = %v, want %v", test.project, told, test.told)
		}
		if _, err := os.Stat(seen); (err == nil) != test.told {
			t.Errorf("%s: the command ran = %v, want %v", test.project, err == nil, test.told)
		}
	}
	e.MustRotari("add", "-p", "bad", "--", "true")
	if refused := e.Rotari("run", "-p", "bad", "--notify", "sometimes"); refused.Code == 0 || !strings.Contains(refused.Stderr, "sometimes") {
		t.Errorf("an unknown --notify = %s", refused)
	}
}
