package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/runwatch"
	"github.com/rotari-dev/rotari/internal/state"
)

const coordinatorStopTimeout = 10 * time.Second

func noticeCoordinatorStop(runner projectrun.Runner, paths state.ProjectPaths, runID string, signal os.Signal) error {
	stoppedBy := "signal " + signal.String()
	switch signal {
	case syscall.SIGTERM:
		stoppedBy = "signal SIGTERM"
	case os.Interrupt:
		stoppedBy = "signal SIGINT"
	}
	// Leave one second for CommandContext to kill and reap the notification
	// process group before the coordinator's hard ten-second deadline.
	ctx, cancel := context.WithTimeout(context.Background(), coordinatorStopTimeout-time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		summary, active, err := runner.RecordCoordinatorStop(ctx, paths, runID, stoppedBy)
		if err != nil || !active {
			done <- err
			return
		}
		log, err := notificationlog.Default()
		if err == nil {
			_, err = runwatch.RecordInterrupted(ctx, log, paths, summary, time.Now(), func(paths state.ProjectPaths, event notification.Event) error {
				return deliverInterrupted(ctx, paths, event, true)
			})
		}
		done <- err
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(coordinatorStopTimeout):
		return fmt.Errorf("coordinator stop record or notification exceeded %s", coordinatorStopTimeout)
	}
}

func deliverInterrupted(ctx context.Context, paths state.ProjectPaths, event notification.Event, webhook bool) error {
	settings, err := loadRunNotificationSettings(paths, event.RunID)
	if err != nil {
		return err
	}
	events := []notification.Event{event}
	var pending sync.WaitGroup
	problems := make(chan error, 2)
	send := func(deliver func() error) {
		pending.Add(1)
		go func() {
			defer pending.Done()
			if err := deliver(); err != nil {
				problems <- err
			}
		}()
	}
	if batch := notification.NewBatch(events, settings.Command.ChannelSettings, time.Now()); len(settings.Command.Argv) > 0 && !batch.Empty() {
		run, err := loadNotifyCommandRun(paths, event.RunID, paths.BaseDir, settings.Webhook.WebURL)
		if err != nil {
			problems <- err
		} else {
			send(func() error { return runNotificationCommandContext(ctx, settings.Command, run, batch) })
		}
	}
	if webhook {
		channel := runWebhookSettings(settings)
		if batch := notification.NewBatch(events, channel.ChannelSettings, time.Now()); channel.URL != "" && !batch.Empty() {
			send(func() error { return sendWebhookBatchContext(ctx, channel, paths.BaseDir, batch) })
		}
	}
	pending.Wait()
	close(problems)
	var errs []error
	for err := range problems {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func notifyObservedInterruption(paths state.ProjectPaths, event notification.Event) error {
	return deliverInterrupted(context.Background(), paths, event, false)
}

func reportInterruptedProject(paths state.ProjectPaths) {
	log, err := notificationlog.Default()
	if err == nil {
		_, err = runwatch.ReportInterrupted(log, paths, time.Now(), notifyObservedInterruption)
	}
	if err != nil {
		printWarningf("cannot report interrupted runs in project %q: %v", paths.ProjectName, err)
	}
}
