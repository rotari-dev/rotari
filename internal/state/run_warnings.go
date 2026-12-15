package state

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/model"
)

// RunWarningPrefix starts the message of every warning event in a run's
// progress journal.
const RunWarningPrefix = "WARNING: "

// runWarningLimit bounds the text of one journaled warning, in bytes.
const runWarningLimit = 4096

// WarningEvent is the progress event that journals message as a warning of
// run runID. The message may quote outside text, such as a webhook's reply
// or an error naming a file, so control characters other than newlines and
// tabs are removed and the text is cut at runWarningLimit bytes.
func WarningEvent(runID, message string) model.ProgressEvent {
	return model.ProgressEvent{Progress: true, Level: model.ProgressLevelWarning, RunID: runID, Message: RunWarningPrefix + cleanWarning(message)}
}

func cleanWarning(message string) string {
	message = strings.TrimSpace(strings.ToValidUTF8(message, "�"))
	message = strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t':
			return r
		case r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0):
			return -1
		}
		return r
	}, message)
	if len(message) <= runWarningLimit {
		return message
	}
	cut := runWarningLimit
	for cut > 0 && !utf8.RuneStart(message[cut]) {
		cut--
	}
	return message[:cut] + "…"
}

// AppendRunWarning journals message as a warning of run runID of paths'
// project, where show, wait, the Web run page, and bug-report find it. It
// only appends to a journal the run's supervisor started: a run without one
// (its journal was disabled, or it is from an older rotari) gets an error,
// which the caller reports where it can, such as server.log.
func AppendRunWarning(paths ProjectPaths, runID, message string) error {
	runDir, err := SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return err
	}
	return AppendRunDirWarning(runDir, message)
}

// AppendRunDirWarning is AppendRunWarning for the run whose directory is
// runDir, as a caller holding only that directory has it. The run ID is the
// directory's name.
func AppendRunDirWarning(runDir, message string) error {
	runID := filepath.Base(runDir)
	path, err := progressPath(runDir)
	if err != nil {
		return err
	}
	data, err := json.Marshal(WarningEvent(runID, message))
	if err != nil {
		return err
	}
	data = append(data, '\n')
	// Without O_CREATE: a missing journal is not created here, as a job
	// directory may be due at its path.
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return fmt.Errorf("journal a warning of run %s: %w", runID, err)
	}
	n, err := file.Write(data)
	closeErr := file.Close()
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return fmt.Errorf("journal a warning of run %s: %w", runID, err)
	}
	return closeErr
}

// RunWarnings are the warnings journaled for one run: how many, and the
// most recent of them, oldest first.
type RunWarnings struct {
	Count  int      `json:"count"`
	Recent []string `json:"recent,omitempty"`
}

// ReadRunWarnings reads the warnings in runDir's progress journal, keeping
// the last limit of them. A run without a journal has none.
func ReadRunWarnings(runDir string, limit int) (RunWarnings, error) {
	path, err := progressPath(runDir)
	if err != nil {
		return RunWarnings{}, err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return RunWarnings{}, nil
	}
	if err != nil {
		return RunWarnings{}, err
	}
	defer file.Close()
	var warnings RunWarnings
	reader := bufio.NewReader(file)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 && line[len(line)-1] == '\n' {
			var event model.ProgressEvent
			if json.Unmarshal(line, &event) == nil && event.Level == model.ProgressLevelWarning {
				warnings.Count++
				if limit > 0 {
					if len(warnings.Recent) == limit {
						warnings.Recent = warnings.Recent[1:]
					}
					warnings.Recent = append(warnings.Recent, strings.TrimPrefix(event.Message, RunWarningPrefix))
				}
			}
		}
		if errors.Is(readErr, io.EOF) {
			return warnings, nil
		}
		if readErr != nil {
			return warnings, readErr
		}
	}
}
