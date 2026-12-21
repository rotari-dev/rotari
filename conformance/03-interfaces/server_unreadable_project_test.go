package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestServerCommandsActOnOtherProjectsWhenOneCannotBeRead: a project whose
// supervisors directory cannot be read is named as an error, while info
// still reports, server status still lists, and server shutdown still stops,
// the other projects' supervisors; all exit non-zero.
func TestServerCommandsActOnOtherProjectsWhenOneCannotBeRead(t *testing.T) {
	covers(t, "CLI-57")
	if os.Geteuid() == 0 {
		t.Skip("root reads a directory without permissions")
	}
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "broken", "--", "true")
	supervisors := filepath.Join(e.Base, "projects", "broken", "supervisors")
	if err := os.MkdirAll(supervisors, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(supervisors, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(supervisors, 0o700) })
	e.StartRun("live", 1, false)

	info := e.Rotari("info")
	if info.Code == 0 || !strings.Contains(info.Stdout, "live") || !strings.Contains(info.Stderr, `"broken"`) {
		t.Fatalf("info = %s, want live reported, broken named, and a failure", info)
	}
	infoJSON := e.Rotari("info", "--json")
	var report struct {
		Supervisors []struct {
			Project string `json:"project"`
		} `json:"running_supervisors"`
		Unreadable []struct {
			Project string `json:"project"`
			Error   string `json:"error"`
		} `json:"unreadable_projects"`
	}
	if err := json.Unmarshal([]byte(infoJSON.Stdout), &report); err != nil || infoJSON.Code == 0 {
		t.Fatalf("info --json = %s, %v; want a report and a failure", infoJSON, err)
	}
	if len(report.Supervisors) != 1 || report.Supervisors[0].Project != "live" || len(report.Unreadable) != 1 || report.Unreadable[0].Project != "broken" || report.Unreadable[0].Error == "" {
		t.Fatalf("info --json = %s; want live's supervisor and broken as unreadable", infoJSON.Stdout)
	}

	status := e.Rotari("server", "status")
	if status.Code == 0 || !strings.Contains(status.Stdout, "project=live") || !strings.Contains(status.Stderr, `"broken"`) {
		t.Fatalf("server status = %s, want live listed, broken named, and a failure", status)
	}
	shutdown := e.Rotari("server", "shutdown")
	if shutdown.Code == 0 || !strings.Contains(shutdown.Stdout, "server stopped (project live)") || !strings.Contains(shutdown.Stderr, `"broken"`) {
		t.Fatalf("server shutdown = %s, want live stopped, broken named, and a failure", shutdown)
	}
	if after := e.Rotari("server", "status"); strings.Contains(after.Stdout, "project=live") {
		t.Fatalf("live is still running after shutdown: %s", after)
	}
}
