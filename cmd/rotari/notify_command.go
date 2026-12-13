package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/state"
)

// notifyCommandLogName is the file in a run's directory that a notification
// command's output and outcome are appended to.
const notifyCommandLogName = "notify-command.log"

// notifyCommandRun is what a run's notification command needs besides its
// settings: where to run and log, and the base URL for links.
type notifyCommandRun struct {
	runDir  string
	workDir string
	webURL  string
	baseDir string
}

// runNotificationCommand runs the command channel's program once for batch,
// in the directory the run was started in, with the batch as JSON on stdin.
// It waits for the program, killing its process group after the timeout, and
// appends its output and outcome to notify-command.log. A failure is
// reported as a warning; it never changes the run's result.
func runNotificationCommand(settings notification.CommandSettings, run notifyCommandRun, batch notification.Batch) {
	if err := runNotificationCommandContext(context.Background(), settings, run, batch); err != nil {
		printErrorf("WARNING: notification command %v", err)
	}
}

func runNotificationCommandContext(parent context.Context, settings notification.CommandSettings, run notifyCommandRun, batch notification.Batch) error {
	logFile, err := os.OpenFile(filepath.Join(run.runDir, notifyCommandLogName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, state.FileMode())
	if err != nil {
		return fmt.Errorf("not run: cannot open its log: %w", err)
	}
	defer logFile.Close()
	fail := func(format string, args ...any) error {
		message := fmt.Sprintf(format, args...)
		fmt.Fprintf(logFile, "%s %s\n", time.Now().Format(time.RFC3339), message)
		return fmt.Errorf("%s; see %s", message, logFile.Name())
	}
	data, err := json.Marshal(notification.NewPayload(batch, settings.Fields, run.webURL, run.baseDir))
	if err != nil {
		return fail("not run: cannot encode its events: %v", err)
	}
	ctx, cancel := context.WithTimeout(parent, settings.Timeout)
	defer cancel()
	command := exec.CommandContext(ctx, settings.Argv[0], settings.Argv[1:]...)
	command.Dir = run.workDir
	command.Env = append(slices.DeleteFunc(os.Environ(), func(value string) bool {
		return strings.HasPrefix(value, "ROTARI_RUN_STATUS=") || strings.HasPrefix(value, "ROTARI_EXIT_CODE=")
	}), notifyCommandEnvironment(batch)...)
	command.Stdin = bytes.NewReader(data)
	command.Stdout, command.Stderr = logFile, logFile
	// A shell's children hold the log open; end them with it.
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = 5 * time.Second
	fmt.Fprintf(logFile, "%s run %s for %s\n", time.Now().Format(time.RFC3339), quoteArgv(settings.Argv), batchDescription(batch))
	err = command.Run()
	switch {
	case parent.Err() != nil:
		return fail("killed at coordinator shutdown deadline: %v", parent.Err())
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fail("killed after its timeout of %s", settings.Timeout)
	case err != nil:
		return fail("failed: %v", err)
	default:
		fmt.Fprintf(logFile, "%s exited 0\n", time.Now().Format(time.RFC3339))
	}
	return nil
}

// notifyCommandEnvironment describes batch in variables, so a shell one-liner
// need not parse the JSON: the run's event when the batch has one, otherwise
// that of its jobs.
func notifyCommandEnvironment(batch notification.Batch) []string {
	environment := []string{"ROTARI_PROJECT=" + batch.Project, "ROTARI_RUN_ID=" + batch.RunID}
	kind := notification.JobFinished
	for _, event := range batch.Events {
		if event.Kind == notification.RunFinished || event.Kind == notification.RunInterrupted {
			kind = event.Kind
			environment = append(environment, "ROTARI_RUN_STATUS="+event.RunStatus)
			if event.Kind == notification.RunFinished {
				environment = append(environment, "ROTARI_EXIT_CODE="+strconv.Itoa(event.ExitCode))
			}
		}
	}
	return append(environment, "ROTARI_EVENT="+string(kind))
}

func batchDescription(batch notification.Batch) string {
	kinds := make([]string, 0, len(batch.Events))
	for _, event := range batch.Events {
		kinds = append(kinds, string(event.Kind))
	}
	return fmt.Sprintf("run %s (%s)", batch.RunID, strings.Join(kinds, ", "))
}

func quoteArgv(argv []string) string {
	quoted := make([]string, len(argv))
	for index, arg := range argv {
		quoted[index] = strconv.Quote(arg)
	}
	return "[" + strings.Join(quoted, " ") + "]"
}
