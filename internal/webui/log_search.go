package webui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"

	stateinternal "github.com/rotari-dev/rotari/internal/state"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

// logSearchChunk is how much of a log is held at once. A log may be large and
// have no line ends, as a progress bar's.
const logSearchChunk = 64 << 10

// searchJobLog reports whether a log that the page shows for a job of runID
// holds word. A job without a log does not; one that cannot be read is an
// error.
func searchJobLog(ctx context.Context, runsDir, runID string, job webprojection.Job, word string, ignoreCase bool) (bool, error) {
	attemptID := shownLogAttempt(job)
	previous := ""
	for _, stream := range []string{stateinternal.StdoutFileName, stateinternal.StderrFileName} {
		path, err := webLogPath(runsDir, runID, job.ID, attemptID, stream)
		if err != nil {
			return false, err
		}
		// A merged log is both streams'.
		if path == previous {
			continue
		}
		previous = path
		found, err := searchLogFile(ctx, path, word, ignoreCase)
		if err != nil || found {
			return found, err
		}
	}
	return false, nil
}

func searchLogFile(ctx context.Context, path, word string, ignoreCase bool) (bool, error) {
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer file.Close()
	return searchLog(ctx, file, word, ignoreCase)
}

func searchLog(ctx context.Context, reader io.Reader, word string, ignoreCase bool) (bool, error) {
	want := []byte(word)
	if ignoreCase {
		want = bytes.ToLower(want)
	}
	// What each chunk repeats of the one before, so that a word across their
	// border is found: a character takes at most four bytes, whichever its case.
	overlap := 4 * (len(want) + 1)
	buffer := make([]byte, overlap+logSearchChunk)
	kept := 0
	for {
		if err := ctx.Err(); err != nil {
			return false, err
		}
		read, err := io.ReadFull(reader, buffer[kept:])
		text := buffer[:kept+read]
		searched := text
		if ignoreCase {
			searched = bytes.ToLower(text)
		}
		if bytes.Contains(searched, want) {
			return true, nil
		}
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		kept = copy(buffer, text[len(text)-overlap:])
	}
}
