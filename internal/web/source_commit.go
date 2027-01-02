package web

import "github.com/rotari-dev/rotari/internal/sourcerev"

// SourceCommit is a commit that a project's runs ran from, or one between
// them, with what it changed.
type SourceCommit struct {
	Root     string `json:"root"`
	VCS      string `json:"vcs"`
	CommitID string `json:"commit_id"`
	ChangeID string `json:"change_id,omitempty"`
	// Hidden reports a jj commit that was rewritten or abandoned since.
	Hidden   bool   `json:"hidden,omitempty"`
	Conflict bool   `json:"conflict,omitempty"`
	Message  string `json:"message,omitempty"`
	Author   string `json:"author,omitempty"`
	Time     string `json:"time,omitempty"`
	// Parents counts the parents. The files of a merge are against the first
	// one in git, and against all of them merged in jj.
	Parents int                `json:"parents"`
	Files   []SourceCommitFile `json:"files"`
	// OtherFiles counts the files left out.
	OtherFiles int `json:"other_files,omitempty"`
	// SourceLinks has the commit's place on a website.
	SourceLinks
}

// SourceCommitFile is a changed file with the lines of its diff, hunk
// headers included.
type SourceCommitFile struct {
	Path    string   `json:"path"`
	From    string   `json:"from,omitempty"`
	Notes   []string `json:"notes,omitempty"`
	Binary  bool     `json:"binary,omitempty"`
	Added   int      `json:"added"`
	Removed int      `json:"removed"`
	Lines   []string `json:"lines,omitempty"`
	// CutLines counts the lines left out.
	CutLines int `json:"cut_lines,omitempty"`
}

// NewSourceCommit is detail as read from the repository at root.
func NewSourceCommit(root, vcs string, detail sourcerev.CommitDetail) SourceCommit {
	commit := SourceCommit{
		Root: root, VCS: vcs, CommitID: detail.ID, ChangeID: detail.ChangeID, Hidden: detail.Hidden, Conflict: detail.Conflict,
		Message: detail.Message, Author: detail.Author, Time: detail.Time, Parents: len(detail.Parents),
		Files: make([]SourceCommitFile, 0, len(detail.Files)), OtherFiles: detail.OtherFiles,
	}
	for _, file := range detail.Files {
		commit.Files = append(commit.Files, SourceCommitFile(file))
	}
	return commit
}
