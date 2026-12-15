package notifydelivery

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/state"
)

// The command gets the run's facts but not the secrets of the process that
// starts it, and its log names the program without its arguments and stays
// bounded.
func TestRunCommandWithholdsSecretsAndBoundsItsLog(t *testing.T) {
	t.Setenv("ROTARI_WEB_AUTH_TOKEN", "web-token")
	t.Setenv(WebhookURLVariable, "https://hooks.example.test/hook-token")
	t.Setenv("ROTARI_EXIT_CODE", "99")
	runDir, workDir := t.TempDir(), t.TempDir()
	settings := notification.Defaults().Command
	settings.Argv = []string{"sh", "-c", `env > env.txt; head -c 400000 /dev/zero | tr '\0' x`, "argument-secret"}
	event := notification.NewInterruptedRunEvent("demo", model.RunSummary{RunID: "run-1"}, time.Now())
	batch := notification.NewBatch([]notification.Event{event}, settings.ChannelSettings, time.Now())
	if err := RunCommand(context.Background(), settings, CommandRun{RunDir: runDir, WorkDir: workDir}, batch); err != nil {
		t.Fatal(err)
	}
	environment, err := os.ReadFile(filepath.Join(workDir, "env.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, withheld := range []string{"web-token", "hook-token", "ROTARI_EXIT_CODE="} {
		if strings.Contains(string(environment), withheld) {
			t.Errorf("the command's environment holds %q", withheld)
		}
	}
	if !strings.Contains(string(environment), "ROTARI_EVENT=run.interrupted") {
		t.Errorf("the command's environment lacks its event:\n%s", environment)
	}
	log, err := os.ReadFile(filepath.Join(runDir, CommandLogName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(log), "argument-secret") || strings.Contains(string(log), "env > env.txt") || !strings.Contains(string(log), `run "sh" (3 arguments)`) {
		t.Errorf("the log does not name only the program:\n%.300s", log)
	}
	if len(log) > maxCommandOutput+4096 || !strings.Contains(string(log), "[output truncated after 256 KiB]") {
		t.Errorf("the log keeps %d bytes of output", len(log))
	}
	// A log past its bound moves aside before the next write.
	if err := os.WriteFile(filepath.Join(runDir, CommandLogName), make([]byte, maxCommandLog+1), 0o600); err != nil {
		t.Fatal(err)
	}
	settings.Argv = []string{"true"}
	if err := RunCommand(context.Background(), settings, CommandRun{RunDir: runDir, WorkDir: workDir}, batch); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(runDir, CommandLogName)); err != nil || info.Size() > 4096 {
		t.Fatalf("the log was not started again: %v, %v", info, err)
	}
	if info, err := os.Stat(filepath.Join(runDir, CommandLogName+".1")); err != nil || info.Size() != maxCommandLog+1 {
		t.Fatalf("the older log was not kept once: %v, %v", info, err)
	}
}

// Delivery reads the run's private copy of its settings; a redacted
// snapshot without it is an error, never a silent default.
func TestLoadRunSettingsReadsThePrivateCopy(t *testing.T) {
	paths := testWebhookPaths(t)
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if err := state.SaveContext(store(), runDir, model.RunContext{ConfigSnapshotFiles: []string{notification.FileName}}); err != nil {
		t.Fatal(err)
	}
	whole := []byte("[command]\nargv = [\"notify\", \"secret\"]\n")
	redacted, err := notification.Redact(whole)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(runDir, "configs"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(runDir, "configs", notification.FileName), redacted, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRunSettings(paths, "run-1"); err == nil || !strings.Contains(err.Error(), notification.PrivateSnapshotName) {
		t.Fatalf("a redacted snapshot alone loaded: %v", err)
	}
	if err := os.WriteFile(filepath.Join(runDir, notification.PrivateSnapshotName), whole, 0o600); err != nil {
		t.Fatal(err)
	}
	settings, err := LoadRunSettings(paths, "run-1")
	if err != nil || len(settings.Command.Argv) != 2 || settings.Command.Argv[1] != "secret" {
		t.Fatalf("settings = %+v, %v", settings.Command, err)
	}
}
