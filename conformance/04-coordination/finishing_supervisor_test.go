package coordination

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestNewRunDoesNotWaitForAFinishingSupervisor(t *testing.T) {
	covers(t, "COORD-7")
	e := support.NewEnv(t)
	e.MustRotari("add", "-p", "back", "--", "sh", "-c", "exit 3")
	e.RotariRun("run", "-p", "back", "--quiet")
	for _, command := range []string{"run", "retry"} {
		if command == "run" {
			// It fails, so the retry after it has a job to rerun.
			e.MustRotari("add", "-p", "back", "--", "false")
		}
		dir := filepath.Join(e.Base, "projects", "back", "supervisors", "finishing")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		lockPath := filepath.Join(dir, "server.lock")
		lease, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer lease.Close()
		if err := syscall.Flock(int(lease.Fd()), syscall.LOCK_EX); err != nil {
			t.Fatal(err)
		}
		e.RotariRun(command, "-p", "back", "--quiet")
		if _, err := os.Stat(lockPath); err != nil {
			t.Fatalf("new run removed another supervisor's lease: %v", err)
		}
		if err := lease.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
