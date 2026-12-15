package jobstatus

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// LabelLimit caps a label's length in bytes, its ellipsis included.
const LabelLimit = 200

// labelReadLimit bounds how much of a label file is read: its first line
// is all that is kept, and it is cut to LabelLimit anyway.
const labelReadLimit = 4096

// ReadLabel returns the label the job wrote for the attempt in attemptDir
// to model.AttemptLabelFileName, sanitized by SanitizeLabel. A missing file,
// or an empty attemptDir, is no label; one that exists but cannot be read
// is an error naming it.
func ReadLabel(attemptDir string) (string, error) {
	if attemptDir == "" {
		return "", nil
	}
	path, err := state.ValidatedStateFile(attemptDir, model.AttemptLabelFileName)
	if err != nil {
		return "", err
	}
	// A FIFO must not wait for a writer before we can check the open file's type.
	// codeql[go/path-injection]: path is a validated attempt file with a fixed name.
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOCTTY, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("label %s: %w", path, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", fmt.Errorf("label %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("label %s: not a regular file (mode %s)", path, info.Mode())
	}
	data, err := io.ReadAll(io.LimitReader(file, labelReadLimit))
	if err != nil {
		return "", fmt.Errorf("label %s: %w", path, err)
	}
	return SanitizeLabel(data), nil
}

// SanitizeLabel makes text a job wrote into a label that every view can
// show as it is: the first line only, with ANSI escape sequences and other
// control characters removed, invalid UTF-8 replaced, surrounding spaces
// trimmed, and the result cut at a character boundary to LabelLimit bytes,
// ending in an ellipsis when cut.
func SanitizeLabel(data []byte) string {
	if index := bytes.IndexAny(data, "\r\n"); index >= 0 {
		data = data[:index]
	}
	return sanitize(string(data), LabelLimit)
}

// SanitizeText makes text from outside rotari, such as an error that quotes
// a file or a scheduler, one line every view can show: line breaks and tabs
// become spaces, runs of spaces one, ANSI escape sequences and other control
// characters are removed, invalid UTF-8 is replaced, and the result is cut
// at a character boundary to limit bytes, ending in an ellipsis when cut.
func SanitizeText(text string, limit int) string {
	return sanitize(strings.Join(strings.Fields(strings.ToValidUTF8(text, "\uFFFD")), " "), limit)
}

func sanitize(text string, limit int) string {
	text = strings.ToValidUTF8(text, "\uFFFD")
	var builder strings.Builder
	for index := 0; index < len(text); {
		r, size := utf8.DecodeRuneInString(text[index:])
		if r == 0x1b || r == 0x9b {
			index += escapeLength(text[index:])
			continue
		}
		index += size
		if r == '\t' {
			builder.WriteByte(' ')
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			continue
		}
		builder.WriteRune(r)
	}
	label := strings.TrimSpace(builder.String())
	if len(label) <= limit {
		return label
	}
	const ellipsis = "\u2026"
	cut := limit - len(ellipsis)
	for cut > 0 && !utf8.RuneStart(label[cut]) {
		cut--
	}
	return strings.TrimRight(label[:cut], " ") + ellipsis
}

// escapeLength returns the length of the escape sequence text starts with:
// a CSI sequence (ESC [ or the C1 CSI, parameters, then a final byte), an
// OSC, DCS, or other string sequence ended by BEL or ST, or an escape and
// one following character.
func escapeLength(text string) int {
	start := 1
	if text[0] == 0x1b {
		if len(text) < 2 {
			return 1
		}
		switch text[1] {
		case '[':
			start = 2
		case ']', 'P', 'X', '^', '_':
			for index := 2; index < len(text); index++ {
				if text[index] == 0x07 {
					return index + 1
				}
				if text[index] == 0x1b && index+1 < len(text) && text[index+1] == '\\' {
					return index + 2
				}
			}
			return len(text)
		default:
			_, size := utf8.DecodeRuneInString(text[1:])
			return 1 + size
		}
	} else {
		// The C1 CSI is two bytes in UTF-8.
		start = 2
	}
	for index := start; index < len(text); index++ {
		if text[index] >= 0x40 && text[index] <= 0x7e {
			return index + 1
		}
	}
	return len(text)
}

// ShownLabel returns the label of the attempt a view shows for a job: the
// attempt that produced a carried job's result, found by following its
// origin from runsDir, and otherwise jobDir, the job's latest attempt.
func ShownLabel(runsDir, jobDir string, origin *model.JobOrigin, carried bool) (string, error) {
	if carried && origin != nil {
		dir, err := ResultAttemptDir(runsDir, *origin)
		if err != nil {
			return "", err
		}
		return ReadLabel(dir)
	}
	return ReadLabel(jobDir)
}
