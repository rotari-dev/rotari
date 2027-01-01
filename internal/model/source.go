package model

import (
	"fmt"
	"sort"
	"strings"
)

// SourceRevision is the version-control state of a repository that a run's
// jobs executed from, recorded when the run starts executing.
type SourceRevision struct {
	// Root is the repository's top directory.
	Root string `json:"root"`
	// VCS is "git" or "jj".
	VCS string `json:"vcs"`
	// CommitID identifies the code. For jj it is the working-copy commit,
	// taken after a snapshot, so it includes changes not yet described or
	// committed; for git it is HEAD.
	CommitID string `json:"commit_id,omitempty"`
	// ChangeID is jj's change ID of the working-copy commit, which survives
	// rewrites of the same change.
	ChangeID string `json:"change_id,omitempty"`
	// Dirty reports, for git, tracked changes not committed to HEAD; the
	// code that ran then differs from CommitID.
	Dirty bool `json:"dirty,omitempty"`
	// Untracked counts, for git, the paths that are neither tracked nor
	// ignored, an untracked directory as one path, as `git status` lists
	// them. CommitID does not hold them, so a job may have run one.
	Untracked int `json:"untracked,omitempty"`
	// Error says why the revision could not be read; the other fields beyond
	// Root and VCS are then empty.
	Error string `json:"error,omitempty"`
}

// RunSources lists the repositories a run's executed jobs ran from.
type RunSources struct {
	Sources []SourceRevision `json:"sources"`
}

// SourceFor returns the recorded repository containing dir, the one with the
// longest root when repositories nest.
func (sources RunSources) SourceFor(dir string) (SourceRevision, bool) {
	var found SourceRevision
	ok := false
	for _, source := range sources.Sources {
		if pathWithin(dir, source.Root) && (!ok || len(source.Root) > len(found.Root)) {
			found, ok = source, true
		}
	}
	return found, ok
}

func pathWithin(path, root string) bool {
	if path == root {
		return true
	}
	if root == "" || len(path) <= len(root) || path[:len(root)] != root {
		return false
	}
	return root[len(root)-1] == '/' || path[len(root)] == '/'
}

// shortRevisionLength is how many characters of a commit or change ID views
// print.
const shortRevisionLength = 12

func shortRevision(id string) string {
	if len(id) > shortRevisionLength {
		return id[:shortRevisionLength]
	}
	return id
}

// FormatSourceRevision describes a revision for display, such as
// "git 89281f8c3a1b (clean)", "git 89281f8c3a1b (uncommitted changes)",
// "git 89281f8c3a1b (uncommitted changes, 2 untracked paths)", or
// "jj 1a2b3c4d5e6f (change kxqzmwuotpls)". A git revision always says
// whether the tree was clean, so its absence is never read as unrecorded; a
// jj commit ID already covers the working copy and its untracked files.
func FormatSourceRevision(revision SourceRevision) string {
	if revision.Error != "" {
		return revision.VCS + " unknown (" + revision.Error + ")"
	}
	text := revision.VCS + " " + shortRevision(revision.CommitID)
	if revision.ChangeID != "" {
		text += " (change " + shortRevision(revision.ChangeID) + ")"
	}
	var notes []string
	if revision.Dirty {
		notes = append(notes, "uncommitted changes")
	}
	if revision.Untracked == 1 {
		notes = append(notes, "1 untracked path")
	} else if revision.Untracked > 1 {
		notes = append(notes, fmt.Sprintf("%d untracked paths", revision.Untracked))
	}
	if len(notes) > 0 {
		text += " (" + strings.Join(notes, ", ") + ")"
	} else if revision.VCS == "git" {
		text += " (clean)"
	}
	return text
}

// SourceLabel describes a revision with its repository root, as run views
// print it: "git 89281f8c3a1b (uncommitted changes) in /home/me/project".
func SourceLabel(revision SourceRevision) string {
	return FormatSourceRevision(revision) + " in " + revision.Root
}

// Source comparison outcomes (CompareSourceRevisions).
const (
	SourceUnchanged = "unchanged"
	SourceChanged   = "changed"
	// SourceUnknown means the records cannot tell: a side did not record
	// the repository, a read failed, or a git working tree had uncommitted
	// changes, so the same commit may hold different code.
	SourceUnknown = "unknown"
)

// CompareSourceRevisions says whether the code of one repository changed
// from one record to the other: SourceChanged when the commits differ,
// SourceUnchanged when they are the same clean commit, and SourceUnknown
// otherwise. Untracked paths alone change nothing, as they are mostly
// outputs and data.
func CompareSourceRevisions(from, to *SourceRevision) string {
	if from == nil || to == nil || from.Error != "" || to.Error != "" || from.VCS != to.VCS {
		return SourceUnknown
	}
	if from.CommitID != to.CommitID {
		return SourceChanged
	}
	if from.Dirty || to.Dirty {
		return SourceUnknown
	}
	return SourceUnchanged
}

// CodeKey identifies the code of a run's recorded repositories: two runs
// have the same key only when they recorded the same repositories and
// CompareSourceRevisions calls each of them unchanged. It is empty when the
// records cannot tell, or when there are none.
func (sources RunSources) CodeKey() string {
	parts := make([]string, 0, len(sources.Sources))
	for index := range sources.Sources {
		source := &sources.Sources[index]
		// A revision that is not known to equal itself equals no other.
		if source.CommitID == "" || CompareSourceRevisions(source, source) != SourceUnchanged {
			return ""
		}
		parts = append(parts, fmt.Sprintf("%s %s %q", source.VCS, source.CommitID, source.Root))
	}
	sort.Strings(parts)
	return strings.Join(parts, "\n")
}

// AttemptSource is the revision of the repository an attempt's working
// directory belongs to, read as the attempt was submitted, beside the one
// its run recorded before its first job (RunSources). The run reads each
// repository once and reuses that read for attempts submitted within a
// short window (sourcerev.Recent).
type AttemptSource struct {
	// Revision is the attempt's revision; nil when its working directory
	// was in no repository then.
	Revision *SourceRevision `json:"revision"`
	// RunRevision is the run's record of the same repository; nil when the
	// run recorded none.
	RunRevision *SourceRevision `json:"run_revision,omitempty"`
	// Change compares RunRevision with Revision (CompareSourceRevisions).
	// It and ReadAt are empty when the attempt has no record of its own,
	// as before rotari recorded one, and Revision is then the run's.
	Change string `json:"change,omitempty"`
	// Differs says that the attempt did not start from the code the run
	// recorded, as far as the records tell: Change is not unchanged and the
	// two revisions are described differently. Uncommitted changes in git
	// on the same commit both times cannot be told apart and do not differ.
	Differs bool `json:"differs,omitempty"`
	// ReadAt is when the revision was read, RFC 3339 with nanoseconds.
	ReadAt string `json:"read_at,omitempty"`
}

// NewAttemptSource compares an attempt's revision with its run's record,
// either of which may be nil.
func NewAttemptSource(revision, runRevision *SourceRevision, readAt string) AttemptSource {
	source := AttemptSource{Revision: revision, RunRevision: runRevision, ReadAt: readAt}
	source.Change = CompareSourceRevisions(runRevision, revision)
	source.Differs = source.Change != SourceUnchanged && DescribeSource(revision) != DescribeSource(runRevision)
	return source
}

// DescribeSource is FormatSourceRevision for a revision that may be
// missing, which is "no repository".
func DescribeSource(revision *SourceRevision) string {
	if revision == nil {
		return "no repository"
	}
	return FormatSourceRevision(*revision)
}

// Root is the repository the record is about.
func (source AttemptSource) Root() string {
	if source.Revision != nil {
		return source.Revision.Root
	}
	if source.RunRevision != nil {
		return source.RunRevision.Root
	}
	return ""
}

// Label describes the attempt's source as show -j prints it: the
// revision with its repository, and the run's when it Differs, as in
// "git 89281f8c3a1b (clean) in /home/me/project; the run recorded git
// 1a2b3c4d5e6f (clean)".
func (source AttemptSource) Label() string {
	label := DescribeSource(source.Revision) + " in " + source.Root()
	if source.Differs {
		label += "; the run recorded " + DescribeSource(source.RunRevision)
	}
	return label
}
