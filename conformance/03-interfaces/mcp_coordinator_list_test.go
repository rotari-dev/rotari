package interfaces

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// An MCP server, over stdio or listening, checks the coordinator list on its
// own timer: a coordinator it started that is killed is reported once, with
// no CLI command run after the kill.
func TestMCPServersReportKilledCoordinators(t *testing.T) {
	covers(t, "NOT-9", "NOT-4")
	for _, mode := range []string{"stdio", "listen"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			e := support.NewEnv(t)
			if mode == "listen" {
				e.UseShortMaster()
			}
			t.Cleanup(func() { support.KillStrays(t, e.Root) })
			command := `cat > notice.json; printf '%s\n' "$ROTARI_EVENT" >> notice-calls`
			settings := fmt.Sprintf("[command]\nargv = [\"sh\", \"-c\", %q]\nrun_success = false\n", command)
			e.MustRotari("add", "-p", "demo", "--", "sleep", "120")
			if err := os.WriteFile(filepath.Join(e.Base, "notifications.toml"), []byte(settings), 0o600); err != nil {
				t.Fatal(err)
			}
			var runID string
			switch mode {
			case "stdio":
				session := startMCP(t, e)
				target := map[string]any{"basedir_ref": baseDirRef(t, session, "demo"), "project": "demo"}
				var preview struct {
					Revision string `json:"revision"`
				}
				if message := session.call("rotari_preview_run", target, &preview); message != "" {
					t.Fatal(message)
				}
				target["if_revision"] = preview.Revision
				var started struct {
					RunID string `json:"run_id"`
				}
				if message := session.call("rotari_start_run", target, &started); message != "" {
					t.Fatal(message)
				}
				runID = started.RunID
			case "listen":
				listener, _ := startMCPListener(t, e)
				t.Cleanup(func() { stopMCPListener(listener) })
				arguments, err := json.Marshal(map[string]any{"basedir": e.Base, "project": "demo"})
				if err != nil {
					t.Fatal(err)
				}
				result := e.MustRotari("mcp", "--call", "run", "--arguments", string(arguments), "--json")
				var started struct {
					RunID string `json:"run_id"`
				}
				if err := json.Unmarshal([]byte(result.Stdout), &started); err != nil || started.RunID == "" {
					t.Fatalf("mcp --call run: %s (%v)", result, err)
				}
				runID = started.RunID
			}
			runDir := filepath.Join(e.Base, "projects", "demo", "runs", runID)
			entryPath := filepath.Join(e.Master, "coordinators", runID+".json")
			var entry struct {
				PID int `json:"pid"`
			}
			support.WaitUntil(t, 15*time.Second, func() (bool, string) {
				data, err := os.ReadFile(entryPath)
				if err != nil {
					return false, fmt.Sprintf("coordinator not listed: %v", err)
				}
				return json.Unmarshal(data, &entry) == nil && entry.PID > 1, string(data)
			})
			support.WaitUntil(t, 15*time.Second, func() (bool, string) {
				data, err := os.ReadFile(filepath.Join(runDir, "context.json"))
				return err == nil && strings.Contains(string(data), `"listed": true`), string(data)
			})
			if err := syscall.Kill(entry.PID, syscall.SIGKILL); err != nil {
				t.Fatal(err)
			}
			// The server's next check, within 30 seconds, finds it.
			support.WaitUntil(t, 45*time.Second, func() (bool, string) {
				data, err := os.ReadFile(filepath.Join(e.Root, "notice-calls"))
				return err == nil && string(data) == "run.interrupted\n", fmt.Sprintf("%q, %v", data, err)
			})
			if _, err := os.Stat(entryPath); !os.IsNotExist(err) {
				t.Fatalf("the reported run stays listed: %v", err)
			}
			time.Sleep(time.Second)
			if data, err := os.ReadFile(filepath.Join(e.Root, "notice-calls")); err != nil || string(data) != "run.interrupted\n" {
				t.Fatalf("delivered more than once: %q, %v", data, err)
			}
		})
	}
}
