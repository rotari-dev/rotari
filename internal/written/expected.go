package written

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/pathglob"
	"github.com/rotari-dev/rotari/internal/state"
)

// ValidateExpected checks patterns before execution. Watching is required
// because existing files are not evidence that an attempt wrote them.
func ValidateExpected(patterns []string, watching bool) error {
	for _, pattern := range patterns {
		if _, err := expandExpected(pattern); err != nil {
			return err
		}
	}
	if len(patterns) > 0 && !watching {
		return errors.New("expected-written checks require --watch-dir to record the files each job wrote")
	}
	return nil
}

// CheckExpected matches only recorded writes, relative to the job's working
// directory or absolute. An incomplete listing returns its matches and an error.
func CheckExpected(attemptDir, workingDir string, patterns []string) ([]string, error) {
	if len(patterns) == 0 {
		return nil, nil
	}
	if err := ValidateExpected(patterns, true); err != nil {
		return slices.Clone(patterns), err
	}
	if attemptDir == "" {
		return slices.Clone(patterns), errors.New("the job has no attempt whose written files could be read")
	}
	listed, limitReached, ok, err := ReadListing(filepath.Join(attemptDir, state.WrittenFileName))
	switch {
	case err != nil:
		return slices.Clone(patterns), fmt.Errorf("cannot read the files the job wrote: %w", err)
	case !ok:
		return slices.Clone(patterns), errors.New("the job left no list of the files it wrote")
	case limitReached:
		err = fmt.Errorf("the job wrote more than %d files; only the first %d were checked", state.WrittenLimit, state.WrittenLimit)
	}
	var bases []string
	if workingDir != "" {
		bases = append(bases, filepath.Clean(workingDir))
		if resolved, resolveErr := filepath.EvalSymlinks(workingDir); resolveErr == nil && resolved != bases[0] {
			bases = append(bases, resolved)
		}
	}
	var missing []string
	for _, pattern := range patterns {
		expanded, expandErr := expandExpected(pattern)
		if expandErr != nil {
			return slices.Clone(patterns), expandErr
		}
		if !matchesExpected(strings.HasPrefix(pattern, "/"), expanded, listed, bases) {
			missing = append(missing, pattern)
		}
	}
	return missing, err
}

func expandExpected(pattern string) ([]string, error) {
	return pathglob.Expand(strings.TrimPrefix(pattern, "/"))
}

func matchesExpected(absolute bool, expanded, listed, bases []string) bool {
	for _, path := range listed {
		var names []string
		if absolute {
			names = []string{strings.TrimPrefix(filepath.ToSlash(path), "/")}
		} else {
			for _, base := range bases {
				if relative, err := filepath.Rel(base, path); err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
					names = append(names, filepath.ToSlash(relative))
				}
			}
		}
		for _, name := range names {
			for _, candidate := range expanded {
				if pathglob.Match(candidate, name) {
					return true
				}
			}
		}
	}
	return false
}
