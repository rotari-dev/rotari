package written

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/pathglob"
	"github.com/rotari-dev/rotari/internal/state"
)

// DeclaredOutput is one job's output pattern in its working-directory scope.
type DeclaredOutput struct {
	Project          string
	JobID            string
	JobName          string
	Fingerprint      string
	Pattern          string
	WorkingDirectory string
}

// DeclaredCollisions warns when declarations can name the same output, or an
// absolute declaration matches a path another job recently wrote.
func DeclaredCollisions(declarations []DeclaredOutput, indexDir string, now time.Time, changedIDs ...string) ([]string, error) {
	type normalizedDeclaration struct {
		DeclaredOutput
		pattern string
		base    string
	}
	normalized := make([]normalizedDeclaration, 0, len(declarations))
	for _, declaration := range declarations {
		if declaration.Pattern == "" || strings.Contains(declaration.Pattern, "$") {
			continue
		}
		pattern := path.Clean(filepath.ToSlash(declaration.Pattern))
		base := "<run-cwd>"
		if filepath.IsAbs(declaration.Pattern) {
			base, pattern = "", path.Clean(filepath.ToSlash(declaration.Pattern))
		} else if declaration.WorkingDirectory != "" {
			if filepath.IsAbs(declaration.WorkingDirectory) {
				// The directory is a path, not a pattern: a glob character
				// in it matches only itself.
				base = ""
				pattern = joinLiteral(declaration.WorkingDirectory, declaration.Pattern)
			} else {
				base = filepath.Clean(declaration.WorkingDirectory)
			}
		}
		normalized = append(normalized, normalizedDeclaration{DeclaredOutput: declaration, pattern: pattern, base: base})
	}
	if len(normalized) == 0 {
		return nil, nil
	}
	var warnings []string
	seen := make(map[string]bool)
	selected := make(map[string]bool, len(changedIDs))
	for _, id := range changedIDs {
		selected[id] = true
	}
	add := func(key, warning string) {
		if !seen[key] {
			seen[key] = true
			warnings = append(warnings, warning)
		}
	}
	for left := range normalized {
		for right := left + 1; right < len(normalized); right++ {
			a, b := normalized[left], normalized[right]
			if a.Project == b.Project && a.JobID == b.JobID || a.base != b.base ||
				len(selected) > 0 && !selected[a.JobID] && !selected[b.JobID] {
				continue
			}
			kind := declarationOverlap(a.pattern, b.pattern)
			if kind == "" {
				continue
			}
			add(a.Project+"\x00"+a.JobID+"\x00"+b.Project+"\x00"+b.JobID+"\x00"+a.pattern+"\x00"+b.pattern,
				fmt.Sprintf("warning: jobs %s and %s declare outputs that %s: %q and %q",
					declaredOutputLabel(a.DeclaredOutput), declaredOutputLabel(b.DeclaredOutput), kind, a.Pattern, b.Pattern))
		}
	}
	index, err := readDeclaredOutputIndex(indexDir, now)
	if err != nil {
		return nil, err
	}
	for _, declaration := range normalized {
		if declaration.base != "" || !path.IsAbs(declaration.pattern) ||
			len(selected) > 0 && !selected[declaration.JobID] {
			continue
		}
		patterns, err := pathglob.Expand(strings.TrimPrefix(declaration.pattern, "/"))
		if err != nil {
			return nil, fmt.Errorf("expand output pattern %q: %w", declaration.Pattern, err)
		}
		for _, attempt := range index {
			if attempt.Project == declaration.Project && attempt.JobID == declaration.JobID ||
				declaration.Fingerprint != "" && attempt.Fingerprint == declaration.Fingerprint {
				continue
			}
			for _, writtenPath := range attempt.Paths {
				cleaned := strings.TrimPrefix(path.Clean(filepath.ToSlash(writtenPath)), "/")
				matched := false
				for _, expanded := range patterns {
					if pathglob.Match(expanded, cleaned) {
						matched = true
						break
					}
				}
				if !matched {
					continue
				}
				label := attempt.JobName
				if label == "" {
					label = attempt.JobID
				}
				key := declaration.JobID + "\x00" + attempt.Project + "\x00" + attempt.JobID + "\x00" + cleaned
				add(key, fmt.Sprintf("warning: job %s output %q matches %s job %s, which wrote it in run %s at %s",
					declaredOutputLabel(declaration.DeclaredOutput), declaration.Pattern, attempt.Project, label, attempt.RunID,
					attempt.FinishedAt.UTC().Format(time.RFC3339)))
				break
			}
		}
	}
	return warnings, nil
}

// MatchesOutput reports whether a job declares a given absolute output.
func (declared Declared) MatchesOutput(workingDirectory, output string) bool {
	for _, pattern := range declared.Patterns() {
		if !filepath.IsAbs(pattern) {
			pattern = joinLiteral(workingDirectory, pattern)
		}
		if declarationOverlap(path.Clean(pattern), pathglob.QuoteMeta(output)) != "" {
			return true
		}
	}
	return false
}

func declarationOverlap(left, right string) string {
	leftGlob, rightGlob := pathglob.HasMeta(left), pathglob.HasMeta(right)
	switch {
	case !leftGlob && !rightGlob && pathglob.Unescape(left) == pathglob.Unescape(right):
		return "name the same output"
	case leftGlob && rightGlob && left == right:
		return "may write the same files"
	case !leftGlob && rightGlob && matchesPattern(right, pathglob.Unescape(left)):
		return "may name the same output"
	case leftGlob && !rightGlob && matchesPattern(left, pathglob.Unescape(right)):
		return "may name the same output"
	default:
		return ""
	}
}

func matchesPattern(pattern, name string) bool {
	expanded, err := pathglob.Expand(strings.TrimPrefix(pattern, "/"))
	if err != nil {
		return false
	}
	name = strings.TrimPrefix(name, "/")
	for _, candidate := range expanded {
		if pathglob.Match(candidate, name) {
			return true
		}
	}
	return false
}

func declaredOutputLabel(declaration DeclaredOutput) string {
	if declaration.JobName != "" {
		return fmt.Sprintf("job %q (%s)", declaration.JobName, declaration.JobID)
	}
	return "job " + declaration.JobID
}

func readDeclaredOutputIndex(dir string, now time.Time) ([]Attempt, error) {
	if dir == "" {
		return nil, nil
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	release, err := state.AcquireStateLock(filepath.Join(dir, lockFileName))
	if err != nil {
		return nil, fmt.Errorf("lock the written-files index: %w", err)
	}
	defer release()
	attempts, _, err := readIndex(filepath.Join(dir, indexFileName), now)
	if err != nil {
		return nil, fmt.Errorf("read the written-files index: %w", err)
	}
	return attempts, nil
}
