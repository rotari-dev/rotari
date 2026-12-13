package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/diagnose"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/state"
)

const webhookBatchWindow = 10 * time.Second

// pendingNotificationBatch is one run's events waiting for the batch window.
// settingsErr is why the run's webhook settings could not be loaded; the
// batch is still recorded for the inbox.
type pendingNotificationBatch struct {
	baseDir     string
	settings    notification.WebhookSettings
	command     notification.CommandSettings
	commandRun  notifyCommandRun
	settingsErr error
	// commandErr is why the command channel cannot run; the webhook and
	// inbox are unaffected.
	commandErr error
	events     []notification.Event
	timer      *time.Timer
}

// runNotificationManager batches a run's notification events and delivers
// each batch to the inbox record and, when configured, the webhook.
type runNotificationManager struct {
	mu      sync.Mutex
	pending map[string]*pendingNotificationBatch
	after   func(time.Duration, func()) *time.Timer
	now     func() time.Time
	send    func(notification.WebhookSettings, string, notification.Batch)
	command func(notification.CommandSettings, notifyCommandRun, notification.Batch)
	record  func(baseDir string, events []notification.Event) error
}

// newRunNotificationManager records batches under masterDir, or under the
// resolved master directory when masterDir is empty.
func newRunNotificationManager(masterDir string) *runNotificationManager {
	manager := &runNotificationManager{
		pending: make(map[string]*pendingNotificationBatch),
		after:   time.AfterFunc,
		now:     time.Now,
	}
	manager.send = sendWebhookBatch
	manager.command = runNotificationCommand
	manager.record = func(baseDir string, events []notification.Event) error {
		log := notificationlog.Open(masterDir)
		if masterDir == "" {
			var err error
			if log, err = notificationlog.Default(); err != nil {
				return err
			}
		}
		return log.Append(baseDir, events)
	}
	return manager
}

var runNotifications = newRunNotificationManager("")

func (manager *runNotificationManager) JobFinished(paths state.ProjectPaths, runID, runName string, job model.JobSpec, result model.JobResult) {
	event := notification.NewJobEvent(paths.ProjectName, runID, runName, job, result, manager.now())
	event.SetDiagnosisOutdated(diagnose.Outdated(result))
	if runDir, err := state.SafeJoin(paths.RunsDir, runID); err == nil {
		event.SetTimestamps(state.ReadJobTimestamp(runDir, job.ID, "submitted_at"), state.ReadJobTimestamp(runDir, job.ID, "finished_at"))
	}
	manager.add(paths, runID, event, false)
}

func (manager *runNotificationManager) RunFinished(paths state.ProjectPaths, runID string, _ int) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		printErrorf("WARNING: cannot prepare run notification: %v", err)
		return
	}
	summary, err := state.LoadRunSummary(filepath.Join(runDir, "summary.json"))
	if err != nil {
		printErrorf("WARNING: cannot load run summary for notifications: %v", err)
		return
	}
	manager.add(paths, runID, notification.NewRunEvent(paths.ProjectName, summary, manager.now()), true)
}

func (manager *runNotificationManager) add(paths state.ProjectPaths, runID string, event notification.Event, flush bool) {
	key := paths.BaseDir + "\x00" + paths.ProjectName + "\x00" + runID
	manager.mu.Lock()
	pending := manager.pending[key]
	if pending == nil {
		baseDir, err := filepath.Abs(paths.BaseDir)
		if err != nil {
			manager.mu.Unlock()
			printErrorf("WARNING: cannot resolve basedir for notifications: %v", err)
			return
		}
		pending = &pendingNotificationBatch{baseDir: baseDir}
		var settings notification.Settings
		settings, pending.settingsErr = loadRunNotificationSettings(paths, runID)
		if pending.settingsErr != nil {
			printErrorf("WARNING: cannot load webhook settings: %v", pending.settingsErr)
		} else {
			pending.settings = runWebhookSettings(settings)
			pending.command = settings.Command
			if len(pending.command.Argv) > 0 {
				pending.commandRun, pending.commandErr = loadNotifyCommandRun(paths, runID, baseDir, settings.Webhook.WebURL)
				if pending.commandErr != nil {
					printErrorf("WARNING: notification command not run: %v", pending.commandErr)
				}
			}
		}
		manager.pending[key] = pending
		pending.timer = manager.after(webhookBatchWindow, func() { manager.flush(key) })
	}
	pending.events = append(pending.events, event)
	if !flush {
		manager.mu.Unlock()
		return
	}
	if pending.timer != nil {
		pending.timer.Stop()
	}
	delete(manager.pending, key)
	manager.mu.Unlock()
	manager.deliver(pending)
}

func (manager *runNotificationManager) flush(key string) {
	manager.mu.Lock()
	pending := manager.pending[key]
	delete(manager.pending, key)
	manager.mu.Unlock()
	if pending != nil {
		manager.deliver(pending)
	}
}

func (manager *runNotificationManager) deliver(pending *pendingNotificationBatch) {
	if err := manager.record(pending.baseDir, pending.events); err != nil {
		printErrorf("WARNING: cannot record notification for the Web inbox: %v", err)
	}
	if pending.settingsErr != nil {
		return
	}
	batch := notification.NewBatch(pending.events, pending.settings.ChannelSettings, manager.now())
	if pending.settings.URL != "" && !batch.Empty() {
		manager.send(pending.settings, pending.baseDir, batch)
	}
	if len(pending.command.Argv) > 0 && pending.commandErr == nil {
		if batch := notification.NewBatch(pending.events, pending.command.ChannelSettings, manager.now()); !batch.Empty() {
			manager.command(pending.command, pending.commandRun, batch)
		}
	}
}

// loadNotifyCommandRun finds where a run's notification command runs: the
// directory the run was started in, as its context records it.
func loadNotifyCommandRun(paths state.ProjectPaths, runID, baseDir, webURL string) (notifyCommandRun, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return notifyCommandRun{}, err
	}
	context, err := state.LoadContext(jsonStore(), runDir)
	if err != nil {
		return notifyCommandRun{}, fmt.Errorf("cannot read the run's context for its directory: %w", err)
	}
	return notifyCommandRun{runDir: runDir, workDir: context.CWD, webURL: webURL, baseDir: baseDir}, nil
}

func loadRunWebhookSettings(paths state.ProjectPaths, runID string) (notification.WebhookSettings, error) {
	loaded, err := loadRunNotificationSettings(paths, runID)
	if err != nil {
		return notification.WebhookSettings{}, err
	}
	return runWebhookSettings(loaded), nil
}

// runWebhookSettings applies the webhook URL environment override.
func runWebhookSettings(loaded notification.Settings) notification.WebhookSettings {
	settings := loaded.Webhook
	if value := strings.TrimSpace(os.Getenv(envWebhookURL)); value != "" {
		settings.URL = value
	}
	settings.URL = strings.TrimSpace(settings.URL)
	return settings
}

func loadRunNotificationSettings(paths state.ProjectPaths, runID string) (notification.Settings, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return notification.Settings{}, err
	}
	context, err := state.LoadContext(jsonStore(), runDir)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return notification.Settings{}, fmt.Errorf("read run notification context: %w", err)
	}
	if err == nil {
		for _, fileName := range context.ConfigSnapshotFiles {
			if fileName != notification.FileName {
				continue
			}
			data, err := os.ReadFile(filepath.Join(runDir, "configs", fileName))
			if err != nil {
				return notification.Settings{}, err
			}
			return notification.Parse(data)
		}
		// No snapshot means the run started without a notification file.
		// A file added later must not authorize a command for that old run.
		return notification.Defaults(), nil
	}
	loaded, err := notification.Load(paths.BaseDir, paths.ProjectName)
	return loaded.Settings, err
}

func sendWebhookBatch(settings notification.WebhookSettings, baseDir string, batch notification.Batch) {
	if err := sendWebhookBatchContext(context.Background(), settings, baseDir, batch); err != nil {
		printErrorf("WARNING: %v", err)
	}
}

func sendWebhookBatchContext(ctx context.Context, settings notification.WebhookSettings, baseDir string, batch notification.Batch) error {
	parsed, err := url.Parse(settings.URL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return fmt.Errorf("invalid %s URL", envWebhookURL)
	}
	payload := notification.NewPayload(batch, settings.Fields, settings.WebURL, baseDir)
	encoder, ok := webhookEncoders[normalizeWebhookFormat(settings.Format)]
	if !ok {
		return fmt.Errorf("unsupported webhook format %q", settings.Format)
	}
	encodedPayload, err := encoder.Encode(payload)
	if err != nil {
		return fmt.Errorf("cannot prepare webhook notification: %w", err)
	}
	data, err := json.Marshal(encodedPayload)
	if err != nil {
		return fmt.Errorf("cannot encode webhook notification: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, settings.URL, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("cannot create webhook notification: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		return fmt.Errorf("webhook notification failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("webhook notification returned HTTP %d", response.StatusCode)
	}
	return nil
}
