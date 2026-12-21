package model

import (
	"errors"
	"fmt"
	"strings"
)

// ValidateWatchDirs checks the directories a run watches for the files its
// jobs write. Each is a path, absolute or relative to a job's working
// directory; the wrapper passes them one per line, so a newline, like NUL,
// cannot be part of one.
func ValidateWatchDirs(dirs []string) error {
	for _, dir := range dirs {
		if strings.TrimSpace(dir) == "" {
			return errors.New("a watched directory must not be empty")
		}
		if strings.ContainsAny(dir, "\n\r\x00") {
			return fmt.Errorf("watched directory %q must not contain a newline or NUL", dir)
		}
	}
	return nil
}

// Kinds of WrittenOverlap.
const (
	// WrittenOverwrote: the other attempt had ended before this one
	// started, so this attempt overwrote files it had written.
	WrittenOverwrote = "overwrote"
	// WrittenConcurrent: the two attempts ran at the same time, so their
	// listings cannot tell which of them wrote the files.
	WrittenConcurrent = "written_while_both_ran"
)

// WrittenOverlapLimit bounds the overlaps one JobResult lists;
// JobResult.WrittenOverlapsOmitted counts the rest.
const WrittenOverlapLimit = 10

// WrittenOverlapPathLimit bounds the paths one WrittenOverlap names;
// PathCount counts them all.
const WrittenOverlapPathLimit = 20

// WrittenOverlap is another job's attempt, in the same basedir, that wrote
// files in the watched directories that this attempt also wrote. Paths are
// absolute, as the job's host listed them.
type WrittenOverlap struct {
	Kind       string   `json:"kind"`
	Project    string   `json:"project"`
	RunID      string   `json:"run_id"`
	JobID      string   `json:"job_id"`
	JobName    string   `json:"job_name,omitempty"`
	AttemptID  string   `json:"attempt_id"`
	FinishedAt string   `json:"finished_at,omitempty"`
	Paths      []string `json:"paths"`
	PathCount  int      `json:"path_count"`
}
