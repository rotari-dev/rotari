package written

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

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

// DeclarationsFromQueue expands each job's declared patterns, as
// ExpandDeclarations does before the run exists, and returns them with
// queue fingerprint metadata.
func DeclarationsFromQueue(queue model.Queue, project string) ([]DeclaredOutput, error) {
	fingerprints, err := model.QueueFingerprintJobs(queue)
	if err != nil {
		return nil, err
	}
	fingerprintByID := make(map[string]string, len(fingerprints))
	for _, job := range fingerprints {
		fingerprintByID[job.ID] = job.Fingerprint
	}
	return DeclarationsFromJobs(model.QueueToJobs(queue.Commands), project, fingerprintByID, nil), nil
}

// DeclarationsFromJobs expands each job's declared patterns with
// ExpandDeclarations and returns them with fingerprint metadata. jobDir
// gives a job's directory in its run, or nil before the run exists. A job
// whose declarations name an unknown variable is left out: a run refuses
// it before acceptance, and a collision warning cannot compare it.
func DeclarationsFromJobs(jobs []model.JobSpec, project string, fingerprints map[string]string, jobDir func(model.JobSpec) string) []DeclaredOutput {
	var declarations []DeclaredOutput
	for _, job := range jobs {
		dir := ""
		if jobDir != nil {
			dir = jobDir(job)
		}
		declared, err := ExpandDeclarations(job, dir)
		if err != nil {
			continue
		}
		for _, pattern := range declared.Patterns() {
			declarations = append(declarations, DeclaredOutput{
				Project: project, JobID: job.ID, JobName: job.Name, Fingerprint: fingerprints[job.ID],
				Pattern: pattern, WorkingDirectory: job.WorkingDirectory,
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
