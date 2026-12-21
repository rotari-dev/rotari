package interfaces

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestServerCommandsActOnOtherProjectsWhenOneCannotBeRead: a project whose
// supervisors directory cannot be read is named as an error, while server
// status still lists, and server shutdown still stops, the other projects'
// supervisors; both exit non-zero.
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
