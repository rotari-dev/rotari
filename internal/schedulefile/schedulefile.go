// Package schedulefile holds what the TOML files of periodic work share, which
// a person writes by hand and the Web UI saves: their durations, the revision
// a save names, and the comments a save would drop.
package schedulefile

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
	"time"
)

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
