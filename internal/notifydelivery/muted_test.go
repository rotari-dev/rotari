package notifydelivery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/state"
)

// An off bell, of the project or its basedir, stops the Webhook and the
// command on every path that delivers, even for a run started with --notify
// always. The inbox record is still written. An unreadable bell file stops
// nothing.
func TestBellsStopEveryDelivery(t *testing.T) {
	for _, test := range []struct {
		name  string
		bell  notificationlog.Bell
		file  string
		quiet bool
	}{
		{name: "on"},
		{name: "project off", bell: notificationlog.Bell{Project: "p", Off: true}, quiet: true},
		{name: "basedir off", bell: notificationlog.Bell{Off: true}, quiet: true},
		{name: "another project off", bell: notificationlog.Bell{Project: "other", Off: true}},
		{name: "unreadable", file: "{"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv(WebhookURLVariable, "")
			// Only the given master directory's bells count.
			t.Setenv("ROTARI_MASTERDIR", t.TempDir())
			var posts atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
				posts.Add(1)
				writer.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()
			baseDir, workDir, masterDir := t.TempDir(), t.TempDir(), t.TempDir()
			paths, err := state.ResolveProjectPaths(baseDir, "p")
			if err != nil {
				t.Fatal(err)
			}
			runDir := filepath.Join(paths.RunsDir, "run-1")
			if err := state.SaveContext(store(), runDir, model.RunContext{CWD: workDir, Notify: model.NotifyAlways, ConfigSnapshotFiles: []string{notification.FileName}}); err != nil {
				t.Fatal(err)
			}
			config := "[command]\nargv = [\"sh\", \"-c\", \"cat >/dev/null; echo ran >> ran\"]\n[webhook]\nurl = \"" + server.URL + "\"\n"
			if err := os.WriteFile(filepath.Join(runDir, notification.PrivateSnapshotName), []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := state.WriteJSON(filepath.Join(runDir, "summary.json"), model.RunSummary{RunID: "run-1", Status: "failed", ExitCode: 1}); err != nil {
				t.Fatal(err)
			}
			log := notificationlog.Open(masterDir)
			// The run's coordinator is already collecting events when the
			// bell is switched.
			manager := NewManager(masterDir, nil)
			manager.JobFinished(paths, "run-1", "", model.JobSpec{ID: "bad"}, model.JobResult{ID: "bad", ExitCode: 1})
			if test.file != "" {
				path := filepath.Join(masterDir, "notifications", "muted.json")
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(test.file), 0o600); err != nil {
					t.Fatal(err)
				}
			} else if test.bell.Off {
				test.bell.BaseDir = baseDir
				if _, err := log.SetBells([]notificationlog.Bell{test.bell}); err != nil {
					t.Fatal(err)
				}
			}
			check := func(path string, wantPosts int32) {
				t.Helper()
				data, _ := os.ReadFile(filepath.Join(workDir, "ran"))
				_ = os.Remove(filepath.Join(workDir, "ran"))
				wantRuns := 1
				if test.quiet {
					wantPosts, wantRuns = 0, 0
				}
				if runs := strings.Count(string(data), "ran"); runs != wantRuns || posts.Swap(0) != wantPosts {
					t.Errorf("%s: command ran %d times, want %d; or the Webhook differs from %d posts", path, runs, wantRuns, wantPosts)
				}
			}
			manager.RunFinished(paths, "run-1", 1)
			check("finished", 1)
			if records, _, err := log.Records(); err != nil || len(records) != 1 {
				t.Errorf("records = %+v, %v", records, err)
			}
			event := notification.NewInterruptedRunEvent("p", model.RunSummary{RunID: "run-1"}, time.Now())
			problem := func(path string, err error) {
				t.Helper()
				if (err != nil) != (test.file != "") {
					t.Errorf("%s: err = %v", path, err)
				}
			}
			problem("interrupted", DeliverInterrupted(context.Background(), masterDir, paths, event, true))
			check("interrupted", 1)
			problem("detached", DeliverCommand(context.Background(), masterDir, paths, event))
			check("detached", 0)
			warned, _ := os.ReadFile(filepath.Join(runDir, CommandLogName))
			if strings.Contains(string(warned), "notification bells") != (test.file != "") {
				t.Errorf("%s = %q", CommandLogName, warned)
			}
		})
	}
}
