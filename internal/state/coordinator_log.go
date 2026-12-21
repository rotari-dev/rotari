package state

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// CoordinatorLogFileName is the file in a run's directory that holds its
// coordinator's own standard output and standard error from the run's
// acceptance on: job submission lines, warnings printed there, and the Go
// runtime's report when the coordinator crashes.
const CoordinatorLogFileName = "coordinator.log"

// coordinatorLogHeader starts the section of each coordinator of the run: a
// continued run appends a section of its own.
const coordinatorLogHeader = "=== rotari coordinator "

// coordinatorCrashWindow bounds how much of the log's end CoordinatorCrash
// reads; a crash report longer than this is not found.
const coordinatorCrashWindow = 4 << 20

// coordinatorCrashLimit bounds the crash headline, in bytes.
const coordinatorCrashLimit = 1024

func coordinatorLogPath(runDir string) (string, error) {
	if err := ValidateStatePath(runDir); err != nil {
		return "", err
	}
	return SafeJoin(runDir, CoordinatorLogFileName)
}

// OpenCoordinatorLog opens runDir's coordinator log for appending, creating
// it with the state file mode, and starts a section for the coordinator
// described by who, such as its PID, host, and version.
func OpenCoordinatorLog(runDir, who string, now time.Time) (*os.File, error) {
	path, err := coordinatorLogPath(runDir)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, FileMode())
	if err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(file, "%sstarted %s: %s ===\n", coordinatorLogHeader, now.Format(time.RFC3339), who); err != nil {
		_ = file.Close()
		return nil, err
	}
	return file, nil
}

// CoordinatorCrash returns the first line of the Go runtime's crash report in
// the latest coordinator section of runDir's log, with the signal line that
// follows it, if any: for example "panic: ..." or "fatal error: fault [signal
// SIGBUS: bus error ...]". It returns "" when the run has no log or the
// section has no crash report.
func CoordinatorCrash(runDir string) (string, error) {
	path, err := coordinatorLogPath(runDir)
	if err != nil {
		return "", err
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", CoordinatorLogFileName)
	}
	offset := max(info.Size()-coordinatorCrashWindow, 0)
	data, err := io.ReadAll(io.NewSectionReader(file, offset, info.Size()-offset))
	if err != nil {
		return "", err
	}
	if offset > 0 {
		// Drop the partial first line.
		if newline := bytes.IndexByte(data, '\n'); newline >= 0 {
			data = data[newline+1:]
		} else {
			data = nil
		}
	}
	return coordinatorCrash(string(data)), nil
}

func coordinatorCrash(log string) string {
	if strings.HasPrefix(log, coordinatorLogHeader) {
		log = "\n" + log
	}
	if header := strings.LastIndex(log, "\n"+coordinatorLogHeader); header >= 0 {
		log = log[header+1:]
	}
	lines := strings.Split(log, "\n")
	// The log also holds job lines, whose commands are not quoted: a line of
	// a multi-line script can look like a headline. A crash ends the
	// coordinator, so its report is the last one, and it is shaped as the
	// runtime writes it.
	for index := len(lines) - 1; index >= 0; index-- {
		if !crashStart(lines[index]) {
			continue
		}
		if headline, ok := crashReport(lines[index:]); ok {
			return cleanCrashHeadline(headline)
		}
	}
	return ""
}

// crashReport returns the headline of the report that lines start with, if
// they are shaped as the Go runtime writes one: the headline, its panic
// value's indented continuation lines, a "[signal ...]" line and, for a
// fatal signal, a "PC=" line; then either the end of the log, with
// GOTRACEBACK=none, or a blank line and a goroutine header or "runtime
// stack:".
func crashReport(lines []string) (string, bool) {
	headline := lines[0]
	rest := lines[1:]
	for len(rest) > 0 && strings.HasPrefix(rest[0], "\t") {
		rest = rest[1:]
	}
	if len(rest) > 0 && strings.HasPrefix(rest[0], "[signal ") {
		headline += " " + rest[0]
		rest = rest[1:]
	}
	if len(rest) > 0 && strings.HasPrefix(rest[0], "PC=") {
		rest = rest[1:]
	}
	if !slices.ContainsFunc(rest, func(line string) bool { return line != "" }) {
		return headline, true
	}
	if len(rest) > 1 && rest[0] == "" && (rest[1] == "runtime stack:" || goroutineHeader(rest[1])) {
		return headline, true
	}
	return "", false
}

// goroutineHeader reports whether line starts a goroutine's traceback, such
// as "goroutine 1 [running]:" or "goroutine 0 gp=0x1 m=0 mp=0x2 [idle]:".
func goroutineHeader(line string) bool {
	rest, found := strings.CutPrefix(line, "goroutine ")
	if !found {
		return false
	}
	number, rest, found := strings.Cut(rest, " ")
	if !found || number == "" || strings.Trim(number, "0123456789") != "" {
		return false
	}
	return (strings.HasPrefix(rest, "[") || strings.Contains(rest, " [")) && strings.HasSuffix(rest, "]:")
}

// crashStart reports whether line starts a Go runtime crash report: an
// unrecovered panic, a fatal error, or a fatal signal Go does not turn into
// a panic, such as SIGABRT or SIGQUIT.
func crashStart(line string) bool {
	if strings.HasPrefix(line, "panic: ") || strings.HasPrefix(line, "fatal error: ") {
		return true
	}
	name, _, found := strings.Cut(line, ": ")
	if !found || len(name) <= len("SIG") || !strings.HasPrefix(name, "SIG") {
		return false
	}
	for _, r := range name[len("SIG"):] {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func cleanCrashHeadline(headline string) string {
	headline = strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' {
			return ' '
		}
		return r
	}, headline)
	headline = cleanWarning(headline)
	if len(headline) <= coordinatorCrashLimit {
		return headline
	}
	cut := coordinatorCrashLimit
	for cut > 0 && !utf8.RuneStart(headline[cut]) {
		cut--
	}
	return headline[:cut] + "…"
}
