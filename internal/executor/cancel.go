package executor

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/state"
)

// ErrCommandTimeout is in the error of a scheduler command that did not end
// in time, as when the scheduler does not answer.
var ErrCommandTimeout = errors.New("timed out")

// RecordCancellation writes the marker that a job's wrapper and its final
// result read as an explicit cancel.
func RecordCancellation(jobDir string) error {
	// codeql[go/path-injection]: jobDir is validated and cancelled is a fixed file name.
	return os.WriteFile(filepath.Join(jobDir, "cancelled"), []byte(nowRFC3339()+"\n"), state.FileMode()) // NOSONAR: jobDir comes from validated job path helpers.
}

func cancellationRecorded(jobDir string) (bool, error) {
	path, err := state.ValidatedStateFile(jobDir, "cancelled")
	if err != nil {
		return false, err
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read cancellation marker: %w", err)
	}
	if !info.Mode().IsRegular() {
		return false, fmt.Errorf("cancellation marker is not a regular file")
	}
	return true, nil
}

// CancelJob cancels the submitted job in jobDir through canceller after
// recording the cancel, since a scheduler may keep no result for a job
// deleted while queued.
func CancelJob(jobDir string, canceller Canceller) error {
	if err := RecordCancellation(jobDir); err != nil {
		return fmt.Errorf("record cancellation: %w", err)
	}
	return canceller.Cancel(jobDir)
}

// cancelNativeJob removes the scheduler job nativeID with command (scancel,
// qdel, or bkill) run through run.
func cancelNativeJob(run func(string, ...string) ([]byte, error), command, nativeID string) error {
	if output, err := run(command, nativeID); err != nil {
		return fmt.Errorf("%s %s: %w", command, nativeID, SchedulerCommandHint(command, output, err))
	}
	return nil
}
