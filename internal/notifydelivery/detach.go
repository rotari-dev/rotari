package notifydelivery

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/state"
)

// DetachedCommand is the internal command that delivers one event found by
// a reader, apart from it: `rotari __notify --basedir B --project-name P
// --run-id R --masterdir M`, with the event as JSON on stdin.
const DetachedCommand = "__notify"

// maxDetachedEvent bounds the event a detached delivery reads.
const maxDetachedEvent = 1 << 20

// StartDetached starts executable's DetachedCommand for event of paths'
// project, in a session of its own, and returns without waiting for it: a
// reader that finds an interrupted or unresponsive run never waits for the
// run's notification command. The child's own failures go to the run's
// notify-command.log (Warn). The child reads the notification bells of
// masterDir.
func StartDetached(executable, masterDir string, paths state.ProjectPaths, event notification.Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	// The event goes through an unlinked file, not a pipe, so no write ever
	// waits for the child to read.
	input, err := os.CreateTemp("", "rotari-notify-*.json")
	if err != nil {
		return fmt.Errorf("prepare detached notification: %w", err)
	}
	defer input.Close()
	os.Remove(input.Name())
	if _, err := input.Write(data); err != nil {
		return fmt.Errorf("prepare detached notification: %w", err)
	}
	if _, err := input.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("prepare detached notification: %w", err)
	}
	command := exec.Command(executable, DetachedCommand, "--basedir", paths.BaseDir, "--project-name", paths.ProjectName, "--run-id", event.RunID, "--masterdir", masterDir)
	command.Stdin = input
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := command.Start(); err != nil {
		return fmt.Errorf("start detached notification: %w", err)
	}
	// Reap it whenever it ends, so a long-lived reader keeps no zombie.
	go command.Wait() //nolint:errcheck // its outcome is in notify-command.log
	return nil
}

// RunDetached is DetachedCommand: it delivers the event on stdin to the
// command channel of the settings the run started with, waiting for the
// program up to its timeout. It never sends the Webhook, which only a
// stopping coordinator sends. Problems go to the run's notify-command.log.
func RunDetached(args []string, stdin io.Reader) int {
	flags := flag.NewFlagSet(DetachedCommand, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	baseDir := flags.String("basedir", "", "")
	projectName := flags.String("project-name", "", "")
	runID := flags.String("run-id", "", "")
	masterDir := flags.String("masterdir", "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *baseDir == "" || !state.IsValidPathElement(*projectName) || !state.IsValidPathElement(*runID) {
		fmt.Fprintln(os.Stderr, "usage: rotari __notify --basedir DIR --project-name NAME --run-id ID [--masterdir DIR] < event.json")
		return 2
	}
	paths, err := state.ResolveProjectPaths(*baseDir, *projectName)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	runDir, err := state.SafeJoin(paths.RunsDir, *runID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	data, err := io.ReadAll(io.LimitReader(stdin, maxDetachedEvent+1))
	var event notification.Event
	if err == nil && len(data) > maxDetachedEvent {
		err = errors.New("event too large")
	}
	if err == nil {
		err = json.Unmarshal(data, &event)
	}
	if err == nil && event.RunID != *runID {
		err = fmt.Errorf("event is for run %q", event.RunID)
	}
	if err != nil {
		Warn(runDir, nil, "detached notification not delivered: cannot read its event: %v", err)
		return 1
	}
	if err := DeliverCommand(context.Background(), *masterDir, paths, event); err != nil {
		Warn(runDir, nil, "%s notification: %v", event.Kind, err)
		return 1
	}
	return 0
}

// DeliverCommand delivers one run event to the command channel of the
// settings the run started with, when the channel selects it and no bell in
// masterDir (the resolved one when empty) is off for the project.
func DeliverCommand(ctx context.Context, masterDir string, paths state.ProjectPaths, event notification.Event) error {
	settings, err := LoadRunSettings(paths, event.RunID)
	if err != nil {
		return err
	}
	event.Notify = state.RunNotify(store(), paths.BaseDir, paths.ProjectName, event.RunID)
	batch := notification.NewBatch([]notification.Event{event}, settings.Command.ChannelSettings, time.Now())
	if len(settings.Command.Argv) == 0 || batch.Empty() {
		return nil
	}
	off, bellErr := muted(masterDir, paths.BaseDir, paths.ProjectName)
	if off {
		return nil
	}
	run, err := LoadCommandRun(paths, event.RunID, paths.BaseDir, settings.Webhook.WebURL)
	if err != nil {
		return errors.Join(bellErr, err)
	}
	return errors.Join(bellErr, RunCommand(ctx, settings.Command, run, batch))
}
