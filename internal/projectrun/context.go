package projectrun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/state"
)

// LoadSampleInterval is how often a running run appends a load sample.
const LoadSampleInterval = 10 * time.Second

// WriteContext records where and how a run starts: working directory, host,
// the launching process, load, and snapshots of the loaded command and
// notification configs.
func (runner Runner) WriteContext(paths state.ProjectPaths, start Start) error {
	runDir, err := state.SafeJoin(paths.RunsDir, start.RunID)
	if err != nil {
		return err
	}
	hostname, err := os.Hostname()
	if err != nil {
		return fmt.Errorf("identify coordinator host: %w", err)
	}
	context := model.RunContext{
		CWD: start.CWD, Hostname: hostname, LaunchOrigin: start.LaunchOrigin, StartedBy: start.StartedBy, StartedLoad: readLoadAverage(), Notify: start.Notify,
		Concurrency: start.Concurrency, Environment: start.Environment,
		Coordinator: &model.RunCoordinator{
			Host: hostname, PID: os.Getpid(), Generation: runner.Generation, PIDNamespace: state.PIDNamespace(),
			ProcessStart: state.ProcessStart(os.Getpid()), RecordedAt: runner.timestampNano(),
			Binary:    runner.Binary,
			Scheduler: model.DetectSchedulerJob(os.Getenv),
			Listed:    runner.ListsCoordinator && runner.RegisterRun != nil,
		},
	}
	configPath, snapshot := start.ConfigPath, start.FileConfig
	if snapshot != nil {
		snapshotDir := filepath.Join(runDir, "configs")
		if err := os.MkdirAll(snapshotDir, state.DirectoryMode()); err != nil {
			return err
		}
		path := filepath.Join(snapshotDir, "config.toml")
		if err := os.WriteFile(path, []byte(snapshot.Content), state.FileMode()); err != nil {
			return err
		}
		context.ConfigSources = append([]model.ConfigSource(nil), snapshot.Sources...)
		for _, source := range snapshot.Sources {
			context.ConfigPaths = append(context.ConfigPaths, source.Path)
		}
		context.ConfigSnapshotFiles = []string{"config.toml"}
		context.ConfigSnapshotPaths = []string{path}
		// Only the separate notification file may be loaded here. Ordinary
		// sources have already been captured; do not reread any of them.
		configPath = ""
	}
	var additionalPaths []string
	if runner.ConfigPaths != nil {
		additionalPaths = runner.ConfigPaths(paths, configPath)
	}
	if snapshot != nil {
		additionalPaths = notificationPaths(additionalPaths)
	}
	context.ConfigPaths = append(context.ConfigPaths, additionalPaths...)
	if len(additionalPaths) > 0 {
		files, snapshotPaths, err := snapshotRunConfigs(runDir, additionalPaths)
		if err != nil {
			return err
		}
		context.ConfigSnapshotFiles = append(context.ConfigSnapshotFiles, files...)
		context.ConfigSnapshotPaths = append(context.ConfigSnapshotPaths, snapshotPaths...)
	}
	if context.StartedLoad != nil {
		if err := runner.appendLoadSample(runDir, *context.StartedLoad); err != nil {
			return err
		}
	}
	return state.SaveContext(runner.Store, runDir, context)
}

func notificationPaths(paths []string) []string {
	var notifications []string
	for _, path := range paths {
		if filepath.Base(path) == "notifications.toml" {
			notifications = append(notifications, path)
		}
	}
	return notifications
}

// FinishContext adds the load at the end of a run to its context.
func (runner Runner) FinishContext(paths state.ProjectPaths, runID string) error {
	release, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		return err
	}
	defer release()
	if err := runner.requireOwnership(paths, runID); err != nil {
		return err
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return err
	}
	context := model.RunContext{}
	if loaded, err := state.LoadContext(runner.Store, runDir); err == nil {
		context = loaded
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load run context: %w", err)
	}
	context.FinishedLoad = readLoadAverage()
	if context.FinishedLoad != nil {
		if err := runner.appendLoadSample(runDir, *context.FinishedLoad); err != nil {
			return err
		}
	}
	return state.SaveContext(runner.Store, runDir, context)
}

// RecordCoordinatorStop preserves the received signal before notification
// delivery. It changes neither the lifecycle nor either recovery assessment.
func (runner Runner) RecordCoordinatorStop(ctx context.Context, paths state.ProjectPaths, runID, stoppedBy string) (model.RunSummary, bool, error) {
	release, err := state.AcquireStateLockContext(ctx, paths.StateLockFile)
	if err != nil {
		return model.RunSummary{}, false, err
	}
	defer release()
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return model.RunSummary{}, false, err
	}
	if phase := meta.RunPhase(runID); phase != "running" && phase != "cancelling" {
		return model.RunSummary{}, false, nil
	}
	if err := runner.runLockOwnershipError(paths, runID); err != nil {
		runner.markSuperseded(runID, err)
		return model.RunSummary{}, false, fmt.Errorf("%w: %v", ErrCoordinatorStopped, err)
	}
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return model.RunSummary{}, false, err
	}
	record, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		return model.RunSummary{}, false, err
	}
	coordinator := record.Coordinator
	if coordinator == nil || coordinator.PID != os.Getpid() || coordinator.Generation != runner.Generation || coordinator.ProcessStart != state.ProcessStart(os.Getpid()) {
		return model.RunSummary{}, false, fmt.Errorf("run %s does not belong to this coordinator", runID)
	}
	if coordinator.Stop == nil {
		coordinator.Stop = &model.CoordinatorStop{StoppedBy: stoppedBy, At: runner.timestampNano(), Host: coordinator.Host, Scheduler: coordinator.Scheduler}
		if err := state.SaveContext(runner.Store, runDir, record); err != nil {
			return model.RunSummary{}, false, err
		}
	}
	lifecycle := meta.Runs[runID]
	return model.RunSummary{RunID: runID, RunName: lifecycle.RunName, StartedAt: lifecycle.StartedAt}, true, nil
}

func (runner Runner) finishCoordinator(paths state.ProjectPaths, runID string) error {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return err
	}
	context, err := state.LoadContext(runner.Store, runDir)
	if err != nil {
		return fmt.Errorf("load coordinator context: %w", err)
	}
	if context.Coordinator == nil {
		return nil
	}
	context.Coordinator.ManagementFinishedAt = runner.timestampNano()
	if err := state.SaveContext(runner.Store, runDir, context); err != nil {
		return fmt.Errorf("save coordinator completion: %w", err)
	}
	return nil
}

func snapshotRunConfigs(runDir string, configPaths []string) ([]string, []string, error) {
	snapshotDir, err := state.SafeJoin(runDir, "configs")
	if err != nil {
		return nil, nil, err
	}
	if err := os.MkdirAll(snapshotDir, state.DirectoryMode()); err != nil {
		return nil, nil, err
	}
	files := make([]string, 0, len(configPaths))
	snapshotPaths := make([]string, 0, len(configPaths))
	for _, configPath := range configPaths {
		data, err := os.ReadFile(configPath)
		if err != nil {
			return nil, nil, err
		}
		fileName := filepath.Base(configPath)
		if fileName != "notifications.toml" {
			fileName = "config" + filepath.Ext(configPath)
		}
		snapshotPath, err := state.SafeJoin(snapshotDir, fileName)
		if err != nil {
			return nil, nil, err
		}
		if fileName == notification.FileName {
			// Delivery reads the whole file from a copy only its owner can
			// read; the snapshot others can read leaves out the command's
			// argv and the Webhook URL, which may hold secrets.
			if err := writePrivateFile(filepath.Join(runDir, notification.PrivateSnapshotName), data); err != nil {
				return nil, nil, fmt.Errorf("save the run's notification settings: %w", err)
			}
			if data, err = notification.Redact(data); err != nil {
				return nil, nil, fmt.Errorf("redact %s: %w", configPath, err)
			}
		}
		if err := os.WriteFile(snapshotPath, data, state.FileMode()); err != nil {
			return nil, nil, err
		}
		files = append(files, fileName)
		snapshotPaths = append(snapshotPaths, snapshotPath)
	}
	return files, snapshotPaths, nil
}

// writePrivateFile writes data to path, readable only by its owner,
// whatever the state directory's mode.
func writePrivateFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// startLoadSampling appends a load sample every LoadSampleInterval until the
// returned function is called.
func (runner Runner) startLoadSampling(paths state.ProjectPaths, runID string) func() {
	stop := make(chan struct{})
	done := make(chan struct{})
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	go func() {
		defer close(done)
		ticker := time.NewTicker(LoadSampleInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if load := readLoadAverage(); load != nil && err == nil && requireRunDir(runDir) == nil {
					_ = runner.appendLoadSample(runDir, *load)
				}
			case <-stop:
				return
			}
		}
	}()
	return func() {
		close(stop)
		<-done
	}
}

func (runner Runner) appendLoadSample(runDir string, load model.LoadAverage) error {
	return state.AppendLoadSample(filepath.Join(runDir, state.LoadSamplesFileName), model.LoadSample{At: runner.timestampNano(), LoadAverage: load})
}
