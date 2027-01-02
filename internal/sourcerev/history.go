package sourcerev

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// Commit is a commit as its repository describes it.
type Commit struct {
	ID string
	// ChangeID is jj's change ID, empty for git.
	ChangeID string
	// Title is the first line of the description, which may be empty.
	Title   string
	Parents []string
	// Hidden reports a jj commit that was rewritten or abandoned since.
	Hidden bool
}

// History is the part of a repository's history that connects some commits.
type History struct {
	// Commits are the commits asked for, those between them down to where
	// their histories meet, and, for a jj commit that was rewritten, the
	// visible commits of its change. Parents that are not listed are
	// outside the part.
	Commits []Commit
	// Missing are the commits asked for that the repository does not have.
	Missing []string
	// Cut reports that the limit left out commits between those asked for.
	Cut bool
}

var commitIDPattern = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

// ReadHistory reads the history that connects ids in the repository at root,
// at most limit commits besides ids themselves. It changes nothing in the
// repository: a jj working copy is not snapshotted, and git takes no
// optional lock and fetches nothing. ids come from records that others may
// have written, so anything that is not a full commit ID is an error rather
// than an argument to a command.
func ReadHistory(ctx context.Context, root, vcs string, ids []string, limit int) (History, error) {
	reader, err := openHistory(ctx, root, vcs, ids)
	if err != nil {
		return History{}, err
	}
	history, err := readHistory(reader, ids, limit)
	if errors.Is(err, context.DeadlineExceeded) {
		return History{}, fmt.Errorf("reading the %s history took too long", vcs)
	}
	return history, err
}

// openHistory checks what comes from a record before any command gets it, and
// that root itself is a repository.
func openHistory(ctx context.Context, root, vcs string, ids []string) (historyReader, error) {
	for _, id := range ids {
		if !commitIDPattern.MatchString(id) {
			return nil, fmt.Errorf("invalid commit ID %q", id)
		}
	}
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("repository path %q is not absolute", root)
	}
	marker, reader := ".git", historyReader(gitHistory{ctx, root})
	switch vcs {
	case "git":
	case "jj":
		marker, reader = ".jj", jjHistory{ctx, root}
	default:
		return nil, fmt.Errorf("unknown version control system %q", vcs)
	}
	// Without this, git would answer for a repository above root.
	if _, err := os.Stat(filepath.Join(root, marker)); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("no %s repository at %s", vcs, root)
		}
		return nil, err
	}
	return reader, nil
}

type historyReader interface {
	// existing returns those of ids that the repository has.
	existing(ids []string) ([]string, error)
	// current returns the visible commits of the changes of commits.
	current(changeIDs []string) ([]string, error)
	// base returns a common ancestor of ids, or "" when they have none.
	base(ids []string) (string, error)
	// between returns at most limit commits, children before parents, that
	// descend from one of bases and lead to one of ids.
	between(bases, ids []string, limit int) ([]Commit, error)
	// commits returns ids themselves.
	commits(ids []string) ([]Commit, error)
	// remotes lists the repository's remotes, in any order.
	remotes() ([]remote, error)
	// published returns those of ids that a branch of the remote contains,
	// each with the commit to show for it.
	published(remote string, ids []string) (map[string]string, error)
	// detail returns commit id without its files.
	detail(id string) (CommitDetail, error)
	// diff writes what commit changed in git's format.
	diff(commit Commit, out io.Writer) error
}

func readHistory(reader historyReader, ids []string, limit int) (History, error) {
	var history History
	if len(ids) == 0 {
		return history, nil
	}
	found, err := reader.existing(ids)
	if err != nil {
		return History{}, err
	}
	known := map[string]bool{}
	for _, id := range found {
		known[id] = true
	}
	for _, id := range ids {
		if !known[id] {
			history.Missing = append(history.Missing, id)
		}
	}
	if len(found) == 0 {
		return history, nil
	}
	if history.Commits, history.Cut, err = connect(reader, found, limit); err != nil {
		return History{}, err
	}
	// Where a commit was rewritten, what it became says where its change is
	// now, and has the description it got since.
	changes, asked := []string{}, map[string]bool{}
	for _, commit := range history.Commits {
		if commit.Hidden && !asked[commit.ChangeID] {
			asked[commit.ChangeID] = true
			changes = append(changes, commit.ChangeID)
		}
	}
	if len(changes) == 0 {
		return history, nil
	}
	current, err := reader.current(changes)
	if err != nil {
		return History{}, err
	}
	added := false
	for _, id := range current {
		if !known[id] {
			known[id], added = true, true
			found = append(found, id)
		}
	}
	if added {
		history.Commits, history.Cut, err = connect(reader, found, limit)
	}
	return history, err
}

func connect(reader historyReader, ids []string, limit int) ([]Commit, bool, error) {
	bases, err := commonBases(reader, ids)
	if err != nil {
		return nil, false, err
	}
	commits, err := reader.between(bases, ids, limit+1)
	if err != nil {
		return nil, false, err
	}
	cut := len(commits) > limit
	if cut {
		commits = commits[:limit]
	}
	listed := map[string]bool{}
	for _, commit := range commits {
		listed[commit.ID] = true
	}
	var rest []string
	for _, id := range append(append([]string{}, ids...), bases...) {
		if !listed[id] {
			listed[id] = true
			rest = append(rest, id)
		}
	}
	if len(rest) > 0 {
		more, err := reader.commits(rest)
		if err != nil {
			return nil, false, err
		}
		commits = append(commits, more...)
	}
	return commits, cut, nil
}

// commonBases returns one common ancestor of ids, or, when some have
// unrelated histories, one for each group that has one.
func commonBases(reader historyReader, ids []string) ([]string, error) {
	base, err := reader.base(ids)
	if err != nil || base != "" {
		return []string{base}, err
	}
	var bases []string
next:
	for _, id := range ids {
		for index := range bases {
			shared, err := reader.base([]string{bases[index], id})
			if err != nil {
				return nil, err
			}
			if shared != "" {
				bases[index] = shared
				continue next
			}
		}
		bases = append(bases, id)
	}
	return bases, nil
}

// parseCommits reads lines of commit ID, change ID, "1" for a hidden commit,
// parents separated by spaces, and title, separated by tabs.
func parseCommits(output string) ([]Commit, error) {
	var commits []Commit
	for _, line := range strings.Split(output, "\n") {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\t", 5)
		if len(fields) != 5 || !commitIDPattern.MatchString(fields[0]) {
			return nil, fmt.Errorf("unexpected log line %q", line)
		}
		commits = append(commits, Commit{
			ID: fields[0], ChangeID: fields[1], Hidden: fields[2] == "1",
			Parents: strings.Fields(fields[3]), Title: strings.TrimSpace(fields[4]),
		})
	}
	return commits, nil
}

type gitHistory struct {
	ctx  context.Context
	root string
}

// run runs git with what the repository's configuration could start turned
// off: a file system monitor, and the program that checks signatures. A
// partial clone is not completed over the network.
func (git gitHistory) run(args ...string) (string, error) {
	var output strings.Builder
	if err := git.stream(&output, args...); err != nil {
		return "", err
	}
	return output.String(), nil
}

func (git gitHistory) stream(out io.Writer, args ...string) error {
	return streamCommand(git.ctx, git.root, []string{"GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0"}, out, "git", append([]string{
		"--no-optional-locks", "--no-pager", "-C", git.root,
		"-c", "core.fsmonitor=false", "-c", "log.showSignature=false", "-c", "i18n.logOutputEncoding=UTF-8",
	}, args...)...)
}

func (git gitHistory) log(args ...string) ([]Commit, error) {
	output, err := git.run(append([]string{"log", "--no-color", "--no-patch", "--format=%H%x09%x09%x09%P%x09%s"}, args...)...)
	if err != nil {
		return nil, err
	}
	return parseCommits(output)
}

func (git gitHistory) existing(ids []string) ([]string, error) {
	output, err := git.run(append([]string{"rev-list", "--no-walk=unsorted", "--ignore-missing"}, ids...)...)
	return strings.Fields(output), err
}

func (gitHistory) current([]string) ([]string, error) { return nil, nil }

func (git gitHistory) base(ids []string) (string, error) {
	output, err := git.run(append([]string{"merge-base", "--octopus"}, ids...)...)
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", nil
	}
	return strings.TrimSpace(output), err
}

func (git gitHistory) between(bases, ids []string, limit int) ([]Commit, error) {
	args := append([]string{"--topo-order", "--ancestry-path", fmt.Sprintf("--max-count=%d", limit)}, ids...)
	for _, base := range bases {
		args = append(args, "^"+base)
	}
	return git.log(args...)
}

func (git gitHistory) commits(ids []string) ([]Commit, error) {
	return git.log(append([]string{"--no-walk=sorted"}, ids...)...)
}

type jjHistory struct {
	ctx  context.Context
	root string
}

func (jj jjHistory) command(args ...string) (string, error) {
	var output strings.Builder
	if err := jj.stream(&output, args...); err != nil {
		return "", err
	}
	return output.String(), nil
}

func (jj jjHistory) stream(out io.Writer, args ...string) error {
	return streamCommand(jj.ctx, jj.root, nil, out, "jj", append([]string{
		"--repository", jj.root, "--ignore-working-copy", "--no-pager", "--color", "never",
	}, args...)...)
}

func (jj jjHistory) run(revset, template string, args ...string) (string, error) {
	return jj.command(append([]string{"log", "--no-graph", "-r", revset, "-T", template}, args...)...)
}

func (jj jjHistory) log(revset string, args ...string) ([]Commit, error) {
	output, err := jj.run(revset, `commit_id ++ "\t" ++ change_id ++ "\t" ++ if(hidden, "1", "0") ++ "\t" ++ parents.map(|p| p.commit_id()).join(" ") ++ "\t" ++ description.first_line() ++ "\n"`, args...)
	if err != nil {
		return nil, err
	}
	return parseCommits(output)
}

func (jj jjHistory) ids(revset string) ([]string, error) {
	output, err := jj.run(revset, `commit_id ++ "\n"`)
	return strings.Fields(output), err
}

func (jj jjHistory) existing(ids []string) ([]string, error) {
	return jj.ids("present(" + strings.Join(ids, ") | present(") + ")")
}

func (jj jjHistory) current(changeIDs []string) ([]string, error) {
	return jj.ids("(change_id(" + strings.Join(changeIDs, ") | change_id(") + ")) ~ root()")
}

// base leaves out jj's root commit, which every history shares.
func (jj jjHistory) base(ids []string) (string, error) {
	bases, err := jj.ids("fork_point(" + strings.Join(ids, " | ") + ") ~ root()")
	if err != nil || len(bases) == 0 {
		return "", err
	}
	return bases[0], nil
}

func (jj jjHistory) between(bases, ids []string, limit int) ([]Commit, error) {
	return jj.log("("+strings.Join(bases, " | ")+")::("+strings.Join(ids, " | ")+")", "--limit", fmt.Sprint(limit))
}

func (jj jjHistory) commits(ids []string) ([]Commit, error) {
	return jj.log(strings.Join(ids, " | "))
}
