package notifydelivery

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestInterruptedDeliveryUsesSavedSettingsAndSelectedChannels(t *testing.T) {
	t.Setenv(WebhookURLVariable, "")
	for _, test := range []struct {
		name                          string
		webhook, enabled, snapshotted bool
	}{
		{"signal", true, true, true},
		{"reader", false, true, true},
		{"run failure disabled", true, false, true},
		{"file configured after run", true, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				requests.Add(1)
				var payload notification.Payload
				if err := json.NewDecoder(request.Body).Decode(&payload); err != nil || len(payload.Events) != 1 ||
					payload.Events[0].Interruption == nil || payload.Events[0].Event != notification.RunInterrupted {
					t.Errorf("webhook omitted interruption: %+v, %v", payload, err)
				}
				writer.WriteHeader(http.StatusNoContent)
			}))
			defer server.Close()
			paths := testWebhookPaths(t)
			runDir := filepath.Join(paths.RunsDir, "run-1")
			workDir := t.TempDir()
			record := model.RunContext{CWD: workDir}
			configPath := filepath.Join(paths.BaseDir, notification.FileName)
			if test.snapshotted {
				record.ConfigSnapshotFiles = []string{notification.FileName}
				configPath = filepath.Join(runDir, "configs", notification.FileName)
			}
			if err := state.SaveContext(store(), runDir, record); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
				t.Fatal(err)
			}
			config := fmt.Sprintf("[command]\nargv = [\"sh\", \"-c\", \"cat > delivered.json\"]\nrun_failure = %t\n[webhook]\nurl = %q\nrun_failure = %t\n",
				test.enabled, server.URL, test.enabled)
			if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			event := notification.NewInterruptedRunEvent(paths.ProjectName, model.RunSummary{RunID: "run-1"}, time.Now())
			event.Interruption = &model.RunInterruption{Message: "signal SIGTERM", Recovery: "check jobs before rotari unlock"}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := DeliverInterrupted(ctx, t.TempDir(), paths, event, test.webhook); err != nil {
				t.Fatal(err)
			}
			deliver := test.enabled && test.snapshotted
			if requests.Load() != 0 && (!deliver || !test.webhook) || deliver && test.webhook && requests.Load() != 1 {
				t.Fatalf("webhook requests = %d", requests.Load())
			}
			data, err := os.ReadFile(filepath.Join(workDir, "delivered.json"))
			if !deliver {
				if !os.IsNotExist(err) {
					t.Fatalf("unselected or newly configured command ran: %s, %v", data, err)
				}
				return
			}
			var payload notification.Payload
			if err != nil {
				t.Fatalf("command did not run in the original working directory: %v", err)
			}
			if err := json.Unmarshal(data, &payload); err != nil || len(payload.Events) != 1 || payload.Events[0].Interruption == nil {
				t.Fatalf("command omitted interruption: %s, %v", data, err)
			}
		})
	}
}
