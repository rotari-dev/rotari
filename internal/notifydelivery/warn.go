package notifydelivery

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/state"
)

// loggedError is an error RunCommand has already written to the run's
// notify-command.log.
type loggedError struct{ error }

// Warn records a delivery warning of the run in runDir where its owner
// looks: appended to the run's notify-command.log, and passed to also when it
// is set (a reader's stderr, or a coordinator's server.log). It is the one
// place delivery warnings go, so the run's journal can take them over. An
// error that RunCommand already logged is not written twice.
func Warn(runDir string, also func(string, ...any), format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	if also != nil {
		also("WARNING: %s", message)
	}
	for _, arg := range args {
		if err, ok := arg.(error); ok && errors.As(err, new(loggedError)) {
			return
		}
	}
	if runDir == "" {
		return
	}
	if _, err := os.Stat(runDir); err != nil {
		return // a run directory removed meanwhile is not made again
	}
	file, err := openCommandLog(filepath.Join(runDir, CommandLogName))
	if err != nil {
		if also != nil {
			also("WARNING: cannot record the warning in %s: %v", CommandLogName, err)
		}
		return
	}
	defer file.Close()
	fmt.Fprintf(file, "%s WARNING: %s\n", time.Now().Format(time.RFC3339), strings.TrimSpace(message))
	// The run's journal is where show, wait, the Web run page, and bug-report
	// list a run's warnings. A run without one (its journal was disabled, or
	// an older rotari started it) keeps the warning in notify-command.log only.
	if err := state.AppendRunDirWarning(runDir, message); err != nil && !errors.Is(err, os.ErrNotExist) && also != nil {
		also("WARNING: cannot record the warning in the run's journal: %v", err)
	}
}
