package written

import (
	"errors"
	"fmt"
	"os"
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

// DeclaredDirectory returns the literal directory prefix that can be watched
// without expanding any glob component.
func DeclaredDirectory(pattern string) string {
	magic := strings.IndexAny(pattern, "*?[{")
	literal := pattern
	if magic >= 0 {
		literal = pattern[:magic]
	}
	return filepath.Clean(filepath.Dir(literal))
}

// WatchCovers reports whether a watched directory contains the declared
// prefix, comparing absolute and working-directory-relative paths separately.
func WatchCovers(watchDir, declaredDir string) bool {
	if filepath.IsAbs(watchDir) != filepath.IsAbs(declaredDir) {
		return false
	}
	relative, err := filepath.Rel(filepath.Clean(watchDir), filepath.Clean(declaredDir))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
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
	relativePaths := listed
	aliasesChecked := false
	var aliasErr error
	for _, pattern := range patterns {
		expanded, expandErr := expandExpected(pattern)
		if expandErr != nil {
			return slices.Clone(patterns), expandErr
		}
		absolute := strings.HasPrefix(pattern, "/")
		paths := listed
		if !absolute {
			paths = relativePaths
		}
		matched := matchesExpected(absolute, expanded, paths, bases)
		if !matched && !absolute && !aliasesChecked && workingDir != "" && len(listed) > 0 {
			base, aliases, resolveErr := expectedPathAliases(workingDir, listed)
			if base != "" && !slices.Contains(bases, base) {
				bases = append(bases, base)
			}
			relativePaths = append(relativePaths, aliases...)
			aliasErr = resolveErr
			aliasesChecked = true
			matched = matchesExpected(false, expanded, relativePaths, bases)
		}
		if !matched {
			missing = append(missing, pattern)
			if !absolute && aliasErr != nil {
				err = errors.Join(err, aliasErr)
				aliasErr = nil
			}
		}
	}
	return missing, err
}

func expectedPathAliases(workingDir string, listed []string) (string, []string, error) {
	work, err := resolveExpectedDirectory(workingDir)
	if err != nil {
		return "", nil, fmt.Errorf("cannot inspect working directory %q: %w", workingDir, err)
	}
	directories := map[string]string{filepath.Clean(workingDir): work}
	var aliases []string
	var inspectionErr error
	for _, path := range listed {
		parent := filepath.Dir(path)
		resolved, checked := directories[parent]
		if !checked {
			var resolveErr error
			resolved, resolveErr = resolveExpectedDirectory(parent)
			directories[parent] = resolved
			if resolveErr != nil {
				inspectionErr = errors.Join(inspectionErr, fmt.Errorf("cannot inspect recorded path %q: %w", parent, resolveErr))
			}
		}
		if resolved != "" {
			canonical := filepath.Join(resolved, filepath.Base(path))
			if canonical != path {
				aliases = append(aliases, canonical)
			}
		}
	}
	return work, aliases, inspectionErr
}

// Only existing directory prefixes are resolved: recorded files and their child
// directories may already be gone, but their saved names still count as writes.
func resolveExpectedDirectory(dir string) (string, error) {
	dir = filepath.Clean(dir)
	for prefix := dir; ; prefix = filepath.Dir(prefix) {
		resolved, err := filepath.EvalSymlinks(prefix)
		if err == nil {
			suffix, relErr := filepath.Rel(prefix, dir)
			if relErr != nil {
				return "", relErr
			}
			return filepath.Join(resolved, suffix), nil
		}
		if !os.IsNotExist(err) || filepath.Dir(prefix) == prefix {
			return "", err
		}
	}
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
