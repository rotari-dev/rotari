package sourcerev

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

// What ReadCommit keeps of a diff. The rest is counted.
const (
	commitFileLimit     = 1000
	commitLineLimit     = 10000
	commitFileLineLimit = 2000
	commitLineBytes     = 2000
)

// CommitDetail is a commit with what it changed.
type CommitDetail struct {
	Commit
	// Message is the whole description.
	Message string
	Author  string
	// Time is when the author made it, RFC 3339.
	Time string
	// Conflict reports a jj commit whose files hold conflicts.
	Conflict bool
	// Files are the changed files, at most commitFileLimit, and OtherFiles
	// counts those beyond.
	Files      []CommitFile
	OtherFiles int
}

// CommitFile is one file's change against the commit's parent.
type CommitFile struct {
	Path string
	// From is the path before a rename or a copy.
	From string
	// Notes are what git says besides the lines, such as "new file mode
	// 100644" and "rename from a".
	Notes          []string
	Binary         bool
	Added, Removed int
	// Lines are those of the hunks with their headers, and CutLines counts
	// the lines left out.
	Lines    []string
	CutLines int
}

// ReadCommit reads commit id of the repository at root and what it changed:
// in git against its first parent, in jj against its parents merged. Like
// ReadHistory it changes nothing in the repository, uses no network, and
// starts no program that the repository's configuration or attributes name.
// A commit that the repository does not have is ErrNoCommit.
func ReadCommit(ctx context.Context, root, vcs, id string) (CommitDetail, error) {
	reader, err := openHistory(ctx, root, vcs, []string{id})
	if err != nil {
		return CommitDetail{}, err
	}
	detail, err := readCommit(reader, id)
	if errors.Is(err, context.DeadlineExceeded) {
		return CommitDetail{}, fmt.Errorf("reading the %s commit took too long", vcs)
	}
	return detail, err
}

// ErrNoCommit says that a repository does not have a commit, or no longer.
var ErrNoCommit = errors.New("the repository does not have this commit")

func readCommit(reader historyReader, id string) (CommitDetail, error) {
	found, err := reader.existing([]string{id})
	if err != nil {
		return CommitDetail{}, err
	}
	if len(found) == 0 {
		return CommitDetail{}, ErrNoCommit
	}
	detail, err := reader.detail(id)
	if err != nil {
		return CommitDetail{}, err
	}
	var diff diffReader
	if err := reader.diff(detail.Commit, &diff); err != nil {
		return CommitDetail{}, err
	}
	detail.Files, detail.OtherFiles = diff.finish()
	return detail, nil
}

// parseDetail reads the fields ID, change ID, "1" when hidden, parents,
// author, time, "1" when in conflict, and message, separated by NUL.
func parseDetail(output string) (CommitDetail, error) {
	fields := strings.SplitN(output, "\x00", 8)
	if len(fields) != 8 || !commitIDPattern.MatchString(fields[0]) {
		return CommitDetail{}, fmt.Errorf("unexpected commit description %.100q", output)
	}
	message := strings.TrimSpace(fields[7])
	title, _, _ := strings.Cut(message, "\n")
	return CommitDetail{
		Commit: Commit{ID: fields[0], ChangeID: fields[1], Hidden: fields[2] == "1", Parents: strings.Fields(fields[3]), Title: strings.TrimSpace(title)},
		Author: fields[4], Time: fields[5], Conflict: fields[6] == "1", Message: message,
	}, nil
}

func (git gitHistory) detail(id string) (CommitDetail, error) {
	output, err := git.run("log", "--no-walk", "--no-color", "--no-patch", "--format=%H%x00%x00%x00%P%x00%an%x00%aI%x00%x00%B", id)
	if err != nil {
		return CommitDetail{}, err
	}
	return parseDetail(output)
}

func (git gitHistory) diff(commit Commit, out io.Writer) error {
	args := []string{
		"-c", "core.quotePath=false",
		"diff-tree", "-r", "-p", "-M", "--root", "--no-commit-id", "--no-color", "--no-ext-diff", "--no-textconv",
		"--submodule=short", "--src-prefix=a/", "--dst-prefix=b/",
	}
	if len(commit.Parents) > 0 {
		args = append(args, commit.Parents[0])
	}
	return git.stream(out, append(args, commit.ID, "--")...)
}

func (jj jjHistory) detail(id string) (CommitDetail, error) {
	output, err := jj.run(id, `commit_id ++ "\0" ++ change_id ++ "\0" ++ if(hidden, "1", "") ++ "\0" ++ parents.map(|p| p.commit_id()).join(" ") ++ "\0" ++ author.name() ++ "\0" ++ author.timestamp().format("%Y-%m-%dT%H:%M:%S%:z") ++ "\0" ++ if(conflict, "1", "") ++ "\0" ++ description`)
	if err != nil {
		return CommitDetail{}, err
	}
	return parseDetail(output)
}

func (jj jjHistory) diff(commit Commit, out io.Writer) error {
	return jj.stream(out, "diff", "--git", "-r", commit.ID)
}

// diffReader takes a git-format diff as it is written, and keeps as much of
// it as the limits allow.
type diffReader struct {
	files []CommitFile
	other int
	// line is the line being written, at most diffLineKept bytes of it.
	line []byte
	long bool
	// inHunk says that lines are a file's content, not its header.
	inHunk bool
	skip   bool // the file is beyond the limit
	kept   int
}

// diffLineKept is enough for a header line with two long paths.
const diffLineKept = 16 << 10

func (diff *diffReader) Write(data []byte) (int, error) {
	size := len(data)
	for len(data) > 0 {
		part, rest, ended := bytes.Cut(data, []byte("\n"))
		if room := diffLineKept - len(diff.line); len(part) > room {
			part, diff.long = part[:room], true
		}
		diff.line = append(diff.line, part...)
		if ended {
			diff.take()
		}
		data = rest
	}
	return size, nil
}

func (diff *diffReader) finish() ([]CommitFile, int) {
	if len(diff.line) > 0 {
		diff.take()
	}
	return diff.files, diff.other
}

func (diff *diffReader) take() {
	line, long := string(diff.line), diff.long
	diff.line, diff.long = diff.line[:0], false
	if header, ok := strings.CutPrefix(line, "diff --git "); ok {
		diff.inHunk = false
		if diff.skip = len(diff.files) == commitFileLimit; diff.skip {
			diff.other++
			return
		}
		diff.files = append(diff.files, CommitFile{Path: diffHeaderPath(header)})
		return
	}
	if diff.skip || len(diff.files) == 0 {
		return
	}
	file := &diff.files[len(diff.files)-1]
	if !diff.inHunk && !strings.HasPrefix(line, "@@ ") {
		file.header(line)
		return
	}
	diff.inHunk = true
	switch {
	case strings.HasPrefix(line, "+"):
		file.Added++
	case strings.HasPrefix(line, "-"):
		file.Removed++
	}
	if diff.kept == commitLineLimit || len(file.Lines) == commitFileLineLimit || file.CutLines > 0 {
		file.CutLines++
		return
	}
	if len(line) > commitLineBytes {
		end := commitLineBytes
		for end > 0 && !utf8.RuneStart(line[end]) {
			end--
		}
		line, long = line[:end], true
	}
	if long {
		line += "…"
	}
	diff.kept++
	file.Lines = append(file.Lines, line)
}

// header takes a line between "diff --git" and the first hunk.
func (file *CommitFile) header(line string) {
	word := func(prefix string) (string, bool) {
		rest, ok := strings.CutPrefix(line, prefix)
		return rest, ok
	}
	if path, ok := word("+++ "); ok {
		if path = diffPath(path); path != "/dev/null" {
			file.Path = strings.TrimPrefix(path, "b/")
		}
	} else if path, ok := word("--- "); ok {
		if path = diffPath(path); path != "/dev/null" {
			file.Path = strings.TrimPrefix(path, "a/")
		}
	} else if path, ok := word("rename from "); ok {
		file.From = diffPath(path)
	} else if path, ok := word("copy from "); ok {
		file.From = diffPath(path)
	} else if path, ok := word("rename to "); ok {
		file.Path = diffPath(path)
	} else if path, ok := word("copy to "); ok {
		file.Path = diffPath(path)
	} else if strings.HasPrefix(line, "Binary files ") {
		file.Binary = true
	}
	for _, prefix := range []string{"new file mode", "deleted file mode", "old mode", "new mode", "rename from", "copy from"} {
		if strings.HasPrefix(line, prefix) {
			file.Notes = append(file.Notes, line)
		}
	}
}

// diffPath reads a path, which git quotes as C does when it has special
// characters, and ends with a tab when it has spaces.
func diffPath(text string) string {
	text = strings.TrimSuffix(text, "\t")
	if strings.HasPrefix(text, `"`) {
		if path, err := strconv.Unquote(text); err == nil {
			return path
		}
	}
	return text
}

// diffHeaderPath reads the path of "a/PATH b/PATH", which is all that a file
// without lines, such as an empty or binary one, has. Both are the same,
// unless a later line says what each is.
func diffHeaderPath(header string) string {
	if half := len(header) / 2; len(header)%2 == 1 && header[half] == ' ' {
		first, second := diffPath(header[:half]), diffPath(header[half+1:])
		if path, ok := strings.CutPrefix(first, "a/"); ok && "b/"+path == second {
			return path
		}
	}
	return header
}
