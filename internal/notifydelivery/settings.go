package notifydelivery

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/state"
)

// WebhookURLVariable overrides webhook.url, so the endpoint can stay out of
// the file.
const WebhookURLVariable = "ROTARI_WEBHOOK_URL"

func store() state.Store {
	return state.NewStore(state.DirectoryMode(), state.FileMode())
}

// LoadRunSettings returns the notification settings runID started with: the
// snapshot in its run directory. A run whose context lists no snapshot
// started without a notification file and gets the defaults, so a file added
// later cannot authorize a command for it. Only a run without a context,
// which an older rotari may have left, reads the current file.
func LoadRunSettings(paths state.ProjectPaths, runID string) (notification.Settings, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return notification.Settings{}, err
	}
	context, err := state.LoadContext(store(), runDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return notification.Settings{}, fmt.Errorf("read run notification context: %w", err)
	}
	if err == nil {
		for _, fileName := range context.ConfigSnapshotFiles {
			if fileName != notification.FileName {
				continue
			}
			// The whole file is kept apart from the redacted snapshot; runs
			// started before that have only the snapshot, whole.
			data, err := os.ReadFile(filepath.Join(runDir, notification.PrivateSnapshotName))
			if errors.Is(err, os.ErrNotExist) {
				data, err = os.ReadFile(filepath.Join(runDir, "configs", fileName))
			}
			if err != nil {
				return notification.Settings{}, err
			}
			settings, err := notification.Parse(data)
			if err == nil && notification.IsRedacted(settings) {
				err = fmt.Errorf("the run's notification settings are redacted and its %s is missing", notification.PrivateSnapshotName)
			}
			return settings, err
		}
		return notification.Defaults(), nil
	}
	loaded, err := notification.Load(paths.BaseDir, paths.ProjectName)
	return loaded.Settings, err
}

// WebhookChannel returns settings' Webhook with the WebhookURLVariable
// override of this process applied.
func WebhookChannel(loaded notification.Settings) notification.WebhookSettings {
	settings := loaded.Webhook
	if value := strings.TrimSpace(os.Getenv(WebhookURLVariable)); value != "" {
		settings.URL = value
	}
	settings.URL = strings.TrimSpace(settings.URL)
	return settings
}

// LoadCommandRun finds where a run's notification command runs: the
// directory the run was started in, as its context records it. baseDir is
// made absolute here, since the command runs in another directory.
func LoadCommandRun(paths state.ProjectPaths, runID, baseDir, webURL string) (CommandRun, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return CommandRun{}, err
	}
	baseDir, err = filepath.Abs(baseDir)
	if err != nil {
		return CommandRun{}, fmt.Errorf("cannot resolve basedir: %w", err)
	}
	context, err := state.LoadContext(store(), runDir)
	if err != nil {
		return CommandRun{}, fmt.Errorf("cannot read the run's context for its directory: %w", err)
	}
	return CommandRun{RunDir: runDir, WorkDir: context.CWD, WebURL: webURL, BaseDir: baseDir, ProjectName: paths.ProjectName}, nil
}
