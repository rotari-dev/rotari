package queueops

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// DeclaredOutputCollisionWarnings compares changed jobs with explicitly
// scoped declarations in other recently changed projects of the same basedir.
func DeclaredOutputCollisionWarnings(baseDir, projectName string, queue model.Queue, changedIDs []string, now time.Time) []string {
	target, err := written.DeclarationsFromQueue(queue, projectName)
	if err != nil {
		return []string{fmt.Sprintf("warning: could not compare declared outputs with other projects: %v", err)}
	}
	changed := make(map[string]bool, len(changedIDs))
	for _, id := range changedIDs {
		changed[id] = true
	}
	filtered := target[:0]
	for _, declaration := range target {
		if !changed[declaration.JobID] {
			continue
		}
		if !filepath.IsAbs(declaration.Pattern) && !filepath.IsAbs(declaration.WorkingDirectory) {
			continue
		}
		filtered = append(filtered, declaration)
	}
	target = filtered
	if len(target) == 0 {
		return nil
	}
	names, err := state.ProjectNamesOrNone(baseDir)
	if err != nil {
		return []string{fmt.Sprintf("warning: could not list projects to compare declared outputs: %v", err)}
	}
	type candidate struct {
		name, queueFile string
		changed         time.Time
	}
	var candidates []candidate
	var warnings []string
	for _, name := range names {
		if name == projectName {
			continue
		}
		paths, err := state.ResolveProjectPaths(baseDir, name)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("warning: could not resolve project %q while comparing declared outputs: %v", name, err))
			continue
		}
		info, err := os.Stat(paths.QueueFile)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("warning: could not inspect project %q while comparing declared outputs: %v", name, err))
			continue
		}
		if now.Sub(info.ModTime()) > envDriftWindow {
			continue
		}
		candidates = append(candidates, candidate{name: name, queueFile: paths.QueueFile, changed: info.ModTime()})
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].changed.After(candidates[j].changed) })
	for _, candidate := range candidates {
		other, err := state.ReadQueueFile(candidate.queueFile)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("warning: could not compare declared outputs with project %q: %v", candidate.name, err))
			continue
		}
		declarations, err := written.DeclarationsFromQueue(other, candidate.name)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("warning: could not compare declared outputs with project %q: %v", candidate.name, err))
			continue
		}
		scoped := declarations[:0]
		for _, declaration := range declarations {
			if filepath.IsAbs(declaration.WorkingDirectory) || filepath.IsAbs(declaration.Pattern) {
				scoped = append(scoped, declaration)
			}
		}
		all := append(append([]written.DeclaredOutput(nil), target...), scoped...)
		collisions, err := written.DeclaredCollisions(all, "", now)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("warning: could not compare declared outputs with project %q: %v", candidate.name, err))
			continue
		}
		warnings = append(warnings, collisions...)
	}
	return warnings
}
