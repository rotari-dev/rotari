package main

import (
	"context"
	"fmt"
	"os"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/notifydelivery"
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
		masterDir, err := state.ResolveMasterDir("")
		if err == nil {
			_, err = runwatch.StopInterrupted(ctx, runwatch.OpenList(masterDir), notificationlog.Open(masterDir), paths, summary, time.Now(),
				func(paths state.ProjectPaths, event notification.Event) error {
					return notifydelivery.DeliverInterrupted(ctx, masterDir, paths, event, true)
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

// notifyObservedInterruption returns what delivers an interruption a reader
// found to the run's saved command, apart from the reader, which does not
// wait for it. Readers never send the Webhook. masterDir holds the
// notification bells.
func notifyObservedInterruption(masterDir string) func(state.ProjectPaths, notification.Event) error {
	return func(paths state.ProjectPaths, event notification.Event) error {
		return startNotify(masterDir, paths, event)
	}
}

// reportInterruptedProject is a reader's pass over paths' project for runs
// that a coordinator started before coordinators listed themselves; listed
// runs are left to the coordinator list's checkers.
func reportInterruptedProject(paths state.ProjectPaths) {
	masterDir, err := state.ResolveMasterDir("")
	if err == nil {
		_, err = runwatch.ReportInterrupted(notificationlog.Open(masterDir), paths, time.Now(), notifyObservedInterruption(masterDir))
	}
	if err != nil {
		printWarningf("cannot report interrupted runs in project %q: %v", paths.ProjectName, err)
	}
}
