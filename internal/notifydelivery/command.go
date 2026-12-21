package notifydelivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// CommandLogName is the file in a run's directory that a notification
// command's output and outcome are appended to.
const CommandLogName = "notify-command.log"

// CommandRun is what a run's notification command needs besides its
// settings: where to run and log, the base URL for links, and the run's
// absolute basedir and project name.
type CommandRun struct {
	RunDir      string
	WorkDir     string
	WebURL      string
	BaseDir     string
	ProjectName string
}

// RunCommand runs the command channel's program once for batch, in the
// directory the run was started in, with the batch as JSON on stdin. It
// waits for the program, killing its process group after the timeout or
// when ctx ends, and appends its output and outcome to notify-command.log.
// Its error says why it failed; it never changes the run's result.
func RunCommand(parent context.Context, settings notification.CommandSettings, run CommandRun, batch notification.Batch) error {
	logFile, err := openCommandLog(filepath.Join(run.RunDir, CommandLogName))
	if err != nil {
		return fmt.Errorf("not run: cannot open its log: %w", err)
	}
	defer logFile.Close()
	fail := func(format string, args ...any) error {
		message := fmt.Sprintf(format, args...)
		fmt.Fprintf(logFile, "%s %s\n", time.Now().Format(time.RFC3339), message)
		return loggedError{fmt.Errorf("%s; see %s", message, logFile.Name())}
	}
	data, err := json.Marshal(notification.NewPayload(batch, settings.Fields, run.WebURL, run.BaseDir))
	if err != nil {
		return fail("not run: cannot encode its events: %v", err)
	}
	timeout := min(settings.Timeout, notification.MaxCommandTimeout)
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	command := exec.CommandContext(ctx, settings.Argv[0], settings.Argv[1:]...)
	command.Dir = run.WorkDir
	command.Env = append(slices.DeleteFunc(os.Environ(), func(value string) bool {
		name, _, _ := strings.Cut(value, "=")
		return slices.Contains(withheldVariables, name) || slices.Contains(JobVariables, name)
	}), commandEnvironment(run, batch)...)
	command.Stdin = bytes.NewReader(data)
	output := &boundedWriter{writer: logFile, remaining: maxCommandOutput}
	command.Stdout, command.Stderr = output, output
	// A shell's children hold the log open; end them with it.
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	command.Cancel = func() error { return syscall.Kill(-command.Process.Pid, syscall.SIGKILL) }
	command.WaitDelay = 5 * time.Second
	// The arguments may hold secrets, and the log is as readable as the
	// run directory: name the program only.
	fmt.Fprintf(logFile, "%s run %s (%d arguments) for %s\n", time.Now().Format(time.RFC3339), strconv.Quote(filepath.Base(settings.Argv[0])), len(settings.Argv)-1, batchDescription(batch))
	err = command.Run()
	switch {
	case parent.Err() != nil:
		return fail("killed at coordinator shutdown deadline: %v", parent.Err())
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return fail("killed after its timeout of %s", timeout)
	case err != nil:
		return fail("failed: %v", err)
	default:
		fmt.Fprintf(logFile, "%s exited 0\n", time.Now().Format(time.RFC3339))
	}
	return nil
}

// commandEnvironment describes batch in variables, so a shell one-liner
// need not parse the JSON: the run's event when the batch has one, otherwise
// that of its jobs. ROTARI_BASEDIR and ROTARI_PROJECT_NAME name the run's
// state, replacing any the coordinator inherited, so a rotari command the
// program runs reads that run.
func commandEnvironment(run CommandRun, batch notification.Batch) []string {
	environment := []string{"ROTARI_BASEDIR=" + run.BaseDir, "ROTARI_PROJECT_NAME=" + run.ProjectName, "ROTARI_PROJECT=" + batch.Project, "ROTARI_RUN_ID=" + batch.RunID}
	kind := notification.JobFinished
	for _, event := range batch.Events {
		if notification.IsRunKind(event.Kind) {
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

// withheldVariables are not passed to a notification command: the run's
// outcome, which the command gets for its own batch, and the secrets of a
// process that may start it, such as rotari web's token.
var withheldVariables = []string{"ROTARI_RUN_STATUS", "ROTARI_EXIT_CODE", "ROTARI_WEB_AUTH_TOKEN", WebhookURLVariable}

// JobVariables describe the rotari job a process runs in, as a job's
// environment gives them: not defaults a user sets for rotari commands, but
// the job's own identity, directories, and resources. A run started inside
// a job leaves its coordinator holding that job's, which do not describe the
// run a notification is about; a rotari command the notification command
// runs, or a label it writes, would act on that job. They are not passed on.
var JobVariables = []string{
	"ROTARI_JOB_ID", "ROTARI_ATTEMPT_ID", "ROTARI_JOB_NAME",
	"ROTARI_BIN", "ROTARI_RUN_DIR", "ROTARI_JOB_DIR", "ROTARI_CWD", "ROTARI_LABEL_FILE",
	"ROTARI_WATCHED_DIRS", "ROTARI_OUTPUT_SEARCHES",
	"ROTARI_GPU_COUNT", "ROTARI_ASSUMED_GPU_COUNT", "ROTARI_CPU_COUNT", "ROTARI_ASSUMED_CPU_COUNT",
	"ROTARI_ARRAY_TASK_ID", "ROTARI_ARRAY_FIRST", "ROTARI_ARRAY_LAST", "ROTARI_ARRAY_SIZE",
}

const (
	// maxCommandLog is the size past which notify-command.log is moved to
	// notify-command.log.1, replacing an older one, before the next write.
	maxCommandLog = 1 << 20
	// maxCommandOutput bounds what one run of a command adds to the log.
	maxCommandOutput = 256 << 10
)

// openCommandLog opens a run's notify-command.log for appending, keeping it
// and its one older generation bounded.
func openCommandLog(path string) (*os.File, error) {
	if info, err := os.Stat(path); err == nil && info.Size() > maxCommandLog {
		if err := os.Rename(path, path+".1"); err != nil && !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
	}
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, state.FileMode())
}

// boundedWriter writes up to remaining bytes, then notes once that the rest
// was dropped. A command's stdout and stderr share one, so exec calls it
// from one goroutine at a time.
type boundedWriter struct {
	writer    io.Writer
	remaining int
	truncated bool
}

func (bounded *boundedWriter) Write(data []byte) (int, error) {
	if len(data) <= bounded.remaining {
		bounded.remaining -= len(data)
		return bounded.writer.Write(data)
	}
	if bounded.remaining > 0 {
		if _, err := bounded.writer.Write(data[:bounded.remaining]); err != nil {
			return 0, err
		}
		bounded.remaining = 0
	}
	if !bounded.truncated {
		bounded.truncated = true
		fmt.Fprintf(bounded.writer, "\n[output truncated after %d KiB]\n", maxCommandOutput>>10)
	}
	return len(data), nil
}
