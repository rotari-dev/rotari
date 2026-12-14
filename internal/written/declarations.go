package written

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/artifact"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/pathglob"
	"github.com/rotari-dev/rotari/internal/state"
)

// ValidateDeclaredPatterns checks per-job output patterns for valid syntax,
// non-empty values, and duplicates after path cleaning.
func ValidateDeclaredPatterns(patterns []string) error {
	seen := make(map[string]bool, len(patterns))
	for _, pattern := range patterns {
		if strings.TrimSpace(pattern) == "" || strings.ContainsAny(pattern, "\x00\n") {
			return fmt.Errorf("invalid written pattern %q", pattern)
		}
		if _, err := pathglob.Expand(strings.TrimPrefix(pattern, "/")); err != nil {
			return fmt.Errorf("invalid written pattern %q: %w", pattern, err)
		}
		cleaned := path.Clean(pattern)
		if seen[cleaned] {
			return fmt.Errorf("written pattern %q is declared twice", pattern)
		}
		seen[cleaned] = true
	}
	return nil
}

// DeclarationsFromQueue expands each job's declared patterns using its
// explicit environment and returns them with queue fingerprint metadata.
func DeclarationsFromQueue(queue model.Queue, project string) ([]DeclaredOutput, error) {
	fingerprints, err := model.QueueFingerprintJobs(queue)
	if err != nil {
		return nil, err
	}
	fingerprintByID := make(map[string]string, len(fingerprints))
	for _, job := range fingerprints {
		fingerprintByID[job.ID] = job.Fingerprint
	}
	return DeclarationsFromJobs(model.QueueToJobs(queue.Commands), project, fingerprintByID), nil
}

// DeclarationsFromJobs expands each job's declared patterns using its
// prepared environment and returns them with fingerprint metadata.
func DeclarationsFromJobs(jobs []model.JobSpec, project string, fingerprints map[string]string) []DeclaredOutput {
	var declarations []DeclaredOutput
	for _, job := range jobs {
		variables := make(map[string]string)
		for _, entry := range job.Environment {
			name, value, ok := strings.Cut(entry, "=")
			if ok {
				variables[name] = value
			}
		}
		if job.ArrayTaskID != nil {
			variables["ROTARI_ARRAY_TASK_ID"] = fmt.Sprint(*job.ArrayTaskID)
		}
		for _, pattern := range append(append([]string(nil), job.ExpectWritten...), job.RequireWritten...) {
			declarations = append(declarations, DeclaredOutput{
				Project: project, JobID: job.ID, JobName: job.Name, Fingerprint: fingerprints[job.ID],
				Pattern: artifact.ExpandDeclaredPaths([]string{pattern}, variables)[0], WorkingDirectory: job.WorkingDirectory,
			})
		}
	}
	return declarations
}

// QueueDeclaredCollisions checks a queue against itself and its basedir's
// recent written-files index.
func QueueDeclaredCollisions(queue model.Queue, project, basedir string, now time.Time, changedIDs ...string) ([]string, error) {
	declarations, err := DeclarationsFromQueue(queue, project)
	if err != nil {
		return nil, err
	}
	return DeclaredCollisions(declarations, filepath.Join(basedir, state.WrittenIndexDirName), now, changedIDs...)
}
