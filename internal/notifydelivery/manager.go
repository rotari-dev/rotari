package notifydelivery

import (
	"context"
	"path/filepath"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/diagnose"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/state"
)

// BatchWindow is how long a run's coordinator collects events after the
// first pending one before it delivers them as one batch.
const BatchWindow = 10 * time.Second

// pendingBatch is one run's events waiting for the batch window.
// settingsErr is why the run's settings could not be loaded; the batch is
// still recorded for the inbox.
type pendingBatch struct {
	runDir      string
	baseDir     string
	notify      string
	settings    notification.WebhookSettings
	command     notification.CommandSettings
	commandRun  CommandRun
	settingsErr error
	// commandErr is why the command channel cannot run; the webhook and
	// inbox are unaffected.
	commandErr error
	events     []notification.Event
	timer      *time.Timer
}

// Manager batches a run coordinator's notification events and delivers each
// batch to the inbox record and, when configured, the Webhook and command.
type Manager struct {
	mu        sync.Mutex
	masterDir string
	pending   map[string]*pendingBatch
	// After starts a batch window; tests replace it.
	After   func(time.Duration, func()) *time.Timer
	now     func() time.Time
	send    func(settings notification.WebhookSettings, runDir, baseDir string, batch notification.Batch)
	command func(notification.CommandSettings, CommandRun, notification.Batch)
	record  func(baseDir string, events []notification.Event) error
	// Warnf also receives delivery warnings, besides the run's notify-command.log.
	Warnf func(string, ...any)
}

// NewManager records batches under masterDir, or under the resolved master
// directory when masterDir is empty. Delivery problems are written to the
// run's notify-command.log and passed to warnf (Warn).
func NewManager(masterDir string, warnf func(string, ...any)) *Manager {
	manager := &Manager{
		masterDir: masterDir,
		pending:   make(map[string]*pendingBatch),
		After:     time.AfterFunc,
		now:       time.Now,
		Warnf:     warnf,
	}
	manager.send = func(settings notification.WebhookSettings, runDir, baseDir string, batch notification.Batch) {
		if err := SendWebhook(context.Background(), settings, baseDir, batch); err != nil {
			Warn(runDir, manager.Warnf, "%v", err)
		}
	}
	manager.command = func(settings notification.CommandSettings, run CommandRun, batch notification.Batch) {
		if err := RunCommand(context.Background(), settings, run, batch); err != nil {
			Warn(run.RunDir, manager.Warnf, "notification command %v", err)
		}
	}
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

// RunContinued records an explicit handover once per generation in the Web
// inbox. It is not a run outcome, so it is not sent to outcome channels.
func (manager *Manager) RunContinued(paths state.ProjectPaths, runID string, generation int, assumedStopped bool) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		Warn("", manager.Warnf, "cannot prepare continuation notification: %v", err)
		return
	}
	baseDir, err := filepath.Abs(paths.BaseDir)
	if err != nil {
		Warn(runDir, manager.Warnf, "cannot resolve basedir for continuation notification: %v", err)
		return
	}
	log := notificationlog.Open(manager.masterDir)
	if manager.masterDir == "" {
		log, err = notificationlog.Default()
		if err != nil {
			Warn(runDir, manager.Warnf, "cannot open notification log for continuation: %v", err)
			return
		}
	}
	event := notification.NewContinuedRunEvent(paths.ProjectName, runID, generation, assumedStopped, manager.now())
	if _, err := log.AppendOnce(baseDir, event); err != nil {
		Warn(runDir, manager.Warnf, "cannot record continuation notification: %v", err)
	}
}

// JobFinished adds a job's final result to its run's pending batch.
func (manager *Manager) JobFinished(paths state.ProjectPaths, runID, runName string, job model.JobSpec, result model.JobResult) {
	event := notification.NewJobEvent(paths.ProjectName, runID, runName, job, result, manager.now())
	event.SetDiagnosisOutdated(diagnose.Outdated(result))
	if runDir, err := state.SafeJoin(paths.RunsDir, runID); err == nil {
		event.SetTimestamps(state.ReadJobTimestamp(runDir, job.ID, "submitted_at"), state.ReadJobTimestamp(runDir, job.ID, "finished_at"))
	}
	manager.add(paths, runID, event, false)
}

// RunFinished adds the run's completion and delivers its batch at once.
func (manager *Manager) RunFinished(paths state.ProjectPaths, runID string, _ int) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		Warn("", manager.Warnf, "cannot prepare run notification: %v", err)
		return
	}
	summary, err := state.LoadRunSummary(filepath.Join(runDir, "summary.json"))
	if err != nil {
		Warn(runDir, manager.Warnf, "cannot load run summary for notifications: %v", err)
		return
	}
	manager.add(paths, runID, notification.NewRunEvent(paths.ProjectName, summary, manager.now()), true)
}

func (manager *Manager) add(paths state.ProjectPaths, runID string, event notification.Event, flush bool) {
	key := paths.BaseDir + "\x00" + paths.ProjectName + "\x00" + runID
	manager.mu.Lock()
	pending := manager.pending[key]
	if pending == nil {
		runDir, _ := state.SafeJoin(paths.RunsDir, runID)
		baseDir, err := filepath.Abs(paths.BaseDir)
		if err != nil {
			manager.mu.Unlock()
			Warn(runDir, manager.Warnf, "cannot resolve basedir for notifications: %v", err)
			return
		}
		pending = &pendingBatch{runDir: runDir, baseDir: baseDir, notify: state.RunNotify(store(), baseDir, paths.ProjectName, runID)}
		var settings notification.Settings
		settings, pending.settingsErr = LoadRunSettings(paths, runID)
		if pending.settingsErr != nil {
			Warn(runDir, manager.Warnf, "cannot load notification settings: %v", pending.settingsErr)
		} else {
			pending.settings = WebhookChannel(settings)
			pending.command = settings.Command
			if len(pending.command.Argv) > 0 {
				pending.commandRun, pending.commandErr = LoadCommandRun(paths, runID, baseDir, settings.Webhook.WebURL)
				if pending.commandErr != nil {
					Warn(runDir, manager.Warnf, "notification command not run: %v", pending.commandErr)
				}
			}
		}
		manager.pending[key] = pending
		pending.timer = manager.After(BatchWindow, func() { manager.flush(key) })
	}
	event.Notify = pending.notify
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

func (manager *Manager) flush(key string) {
	manager.mu.Lock()
	pending := manager.pending[key]
	delete(manager.pending, key)
	manager.mu.Unlock()
	if pending != nil {
		manager.deliver(pending)
	}
}

func (manager *Manager) deliver(pending *pendingBatch) {
	if err := manager.record(pending.baseDir, pending.events); err != nil {
		Warn(pending.runDir, manager.Warnf, "cannot record notification for the Web inbox: %v", err)
	}
	if pending.settingsErr != nil {
		return
	}
	batch := notification.NewBatch(pending.events, pending.settings.ChannelSettings, manager.now())
	if pending.settings.URL != "" && !batch.Empty() {
		manager.send(pending.settings, pending.runDir, pending.baseDir, batch)
	}
	if len(pending.command.Argv) > 0 && pending.commandErr == nil {
		if batch := notification.NewBatch(pending.events, pending.command.ChannelSettings, manager.now()); !batch.Empty() {
			manager.command(pending.command, pending.commandRun, batch)
		}
	}
}
