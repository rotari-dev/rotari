// Package schedulefile holds what the TOML files of periodic work share, which
// a person writes by hand and the Web UI saves: their durations, the revision
// a save names, and the comments a save would drop.
package schedulefile

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/periodic"
)

// When reads when a task has a round as its file writes it: an interval of at
// least shortest, or at, a time of day, and not both; the interval fallback
// with neither.
func When(interval, at string, fallback, shortest time.Duration) (periodic.When, error) {
	when := periodic.When{Every: fallback, At: at}
	if at != "" {
		if interval != "" {
			return when, fmt.Errorf("give interval or at, not both")
		}
		when.Every = 0
		return when, periodic.ParseAt(at)
	}
	if interval != "" {
		every, err := ParseDuration(interval)
		if err != nil {
			return when, fmt.Errorf("invalid interval %q: want a duration such as 30m, 6h, or 1d", interval)
		}
		when.Every = every
	}
	if when.Every < shortest {
		return when, fmt.Errorf("invalid interval %s: want at least %s", FormatDuration(when.Every), FormatDuration(shortest))
	}
	return when, nil
}

// Interval writes when's interval as a file takes it, "" for a time of day.
func Interval(when periodic.When) string {
	if when.At != "" {
		return ""
	}
	return FormatDuration(when.Every)
}

// ValidateNotify checks a task's notify: "" leaves its runs to the
// notification settings.
func ValidateNotify(notify string) error {
	switch notify {
	case "", model.NotifyAlways, model.NotifyNever:
		return nil
	}
	return fmt.Errorf("invalid notify %q: want %s or %s, or leave it out to do as the notification settings say", notify, model.NotifyAlways, model.NotifyNever)
}

// ParseDuration reads a duration as the file writes it: Go's units, or a
// whole number of days such as 1d.
func ParseDuration(text string) (time.Duration, error) {
	if days, ok := strings.CutSuffix(text, "d"); ok {
		count, err := strconv.Atoi(days)
		if err != nil || count < 1 || count > 365 {
			return 0, fmt.Errorf("invalid duration %q", text)
		}
		return time.Duration(count) * 24 * time.Hour, nil
	}
	parsed, err := time.ParseDuration(text)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("invalid duration %q", text)
	}
	return parsed, nil
}

// FormatDuration writes a duration as the file takes it: 6h, 90m, 1d.
func FormatDuration(value time.Duration) string {
	switch {
	case value > 0 && value%(24*time.Hour) == 0:
		return strconv.Itoa(int(value/(24*time.Hour))) + "d"
	case value > 0 && value%time.Hour == 0:
		return strconv.Itoa(int(value/time.Hour)) + "h"
	case value > 0 && value%time.Minute == 0:
		return strconv.Itoa(int(value/time.Minute)) + "m"
	}
	return value.String()
}

// Revision is the content hash a save of data must name.
func Revision(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// OwnComments reports whether data holds a comment that none of written,
// what rotari itself writes, holds: one a person added, which a save would
// drop.
func OwnComments(data []byte, written ...[]byte) bool {
	known := map[string]bool{}
	for _, text := range written {
		for _, line := range strings.Split(string(text), "\n") {
			if comment := commentOf(line); comment != "" {
				known[comment] = true
			}
		}
	}
	for _, line := range strings.Split(string(data), "\n") {
		if comment := commentOf(line); comment != "" && !known[comment] {
			return true
		}
	}
	return false
}

// commentOf is a line's comment, trimmed, when the line is only a comment,
// or what follows a value's # outside a string; "" otherwise.
func commentOf(line string) string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "#") {
		if text := strings.TrimSpace(strings.TrimLeft(trimmed, "#")); text != "" {
			return trimmed
		}
		return ""
	}
	inString := byte(0)
	for index := 0; index < len(trimmed); index++ {
		switch char := trimmed[index]; {
		case inString != 0 && char == '\\' && inString == '"':
			index++
		case inString != 0 && char == inString:
			inString = 0
		case inString == 0 && (char == '"' || char == '\''):
			inString = char
		case inString == 0 && char == '#':
			return strings.TrimSpace(trimmed[index:])
		}
	}
	return ""
}

// Read reads the file at path, up to limit bytes, refusing one that another OS
// user could have written: it must be a regular file, not a link, owned by
// the current user and not writable by group or others, since its rounds are
// submitted as that user. A missing file returns an error satisfying
// errors.Is(err, os.ErrNotExist).
func Read(path string, limit int64) ([]byte, error) {
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return nil, fmt.Errorf("%s is a symbolic link; rotari reads only a regular file there", path)
		}
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && int(stat.Uid) != os.Getuid() {
		return nil, fmt.Errorf("%s is owned by another user (uid %d); its schedules would submit jobs as you", path, stat.Uid)
	}
	if info.Mode().Perm()&0o022 != 0 {
		return nil, fmt.Errorf("%s can be written by other users (mode %04o); chmod go-w it", path, info.Mode().Perm())
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, limit)
	}
	return data, nil
}
