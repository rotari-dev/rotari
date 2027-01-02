// Package sourcerev reads the version-control revision of the directory a
// job runs from, so a run can record which code it executed. It supports
// jj and git; a jj repository colocated with git is read as jj, because
// git's HEAD there is the working-copy commit's parent.
package sourcerev

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

// Timeout bounds each version-control command.
const Timeout = 30 * time.Second

// Read returns the revision of the repository containing dir, and false when
// dir is in no jj or git repository. Reading a jj repository snapshots its
// working copy, which records one jj operation, so the commit ID covers the
// files as they are now. A failure to read the revision is reported in the
// result's Error rather than dropped, so the record says the code is unknown.
func Read(dir string) (model.SourceRevision, bool) {
	root, vcs, ok := findRoot(dir)
	if !ok {
		return model.SourceRevision{}, false
	}
	return readRoot(root, vcs), true
}

func readRoot(root, vcs string) model.SourceRevision {
	revision := model.SourceRevision{Root: root, VCS: vcs}
	var err error
	switch vcs {
	case "jj":
		err = readJJ(&revision)
	default:
		err = readGit(&revision)
	}
	if err != nil {
		revision = model.SourceRevision{Root: root, VCS: vcs, Error: err.Error()}
	}
	return revision
}

// findRoot walks up from dir to the nearest directory holding .jj or .git.
// A directory holding both is jj's.
func findRoot(dir string) (string, string, bool) {
	dir = filepath.Clean(dir)
	for {
		if info, err := os.Stat(filepath.Join(dir, ".jj")); err == nil && info.IsDir() {
			return dir, "jj", true
		}
		// .git is a file in a git worktree or submodule.
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir, "git", true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", false
		}
		dir = parent
	}
}

func readJJ(revision *model.SourceRevision) error {
	output, err := command(revision.Root, "jj", "--repository", revision.Root, "--no-pager", "--color", "never",
		"log", "--no-graph", "-r", "@", "-T", `commit_id ++ " " ++ change_id ++ "\n"`)
	if err != nil {
		return err
	}
	fields := strings.Fields(output)
	if len(fields) != 2 {
		return fmt.Errorf("unexpected jj output %q", output)
	}
	revision.CommitID, revision.ChangeID = fields[0], fields[1]
	return nil
}

func readGit(revision *model.SourceRevision) error {
	head, err := command(revision.Root, "git", "-C", revision.Root, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return err
	}
	// Untracked files are listed in git's normal mode, whatever
	// status.showUntrackedFiles says, an untracked directory as one path;
	// listing every file in it could take a large data tree past Timeout
	// and lose the whole record. Without --no-optional-locks, status would
	// refresh the index and hold its lock meanwhile, and a git command that
	// a job or the user runs then would fail.
	status, err := command(revision.Root, "git", "--no-optional-locks", "-C", revision.Root, "status", "--porcelain=v1", "-z", "--untracked-files=normal")
	if err != nil {
		return err
	}
	revision.CommitID = strings.TrimSpace(head)
	for _, entry := range parseGitStatus(status) {
		if entry.code == "??" {
			revision.Untracked++
		} else {
			revision.Dirty = true
		}
	}
	return nil
}

// gitStatusEntry is one path of `git status --porcelain=v1 -z`: its
// two-letter code, such as " M", "A ", "??", or "!!", and the path relative
// to the repository root, ending in "/" for a directory git lists whole.
type gitStatusEntry struct {
	code string
	path string
}

func parseGitStatus(output string) []gitStatusEntry {
	var entries []gitStatusEntry
	fields := strings.Split(output, "\x00")
	for index := 0; index < len(fields); index++ {
		field := fields[index]
		if len(field) < 4 {
			continue
		}
		entry := gitStatusEntry{code: field[:2], path: field[3:]}
		entries = append(entries, entry)
		// A rename or copy is followed by the path it came from.
		if strings.ContainsAny(entry.code, "RC") {
			index++
		}
	}
	return entries
}

func command(dir, name string, args ...string) (string, error) {
	return commandWithin(Timeout, dir, name, args...)
}

// leftoverWait is how long a command that ended may keep its output open
// through a process it left behind.
const leftoverWait = time.Second

// commandWithin runs a command that ends within timeout, or kills it with
// the processes it started. A process the command left running when it
// ended, such as git's file system monitor, is not waited for.
func commandWithin(timeout time.Duration, dir, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	output, err := runCommand(ctx, dir, nil, name, args...)
	if errors.Is(err, context.DeadlineExceeded) {
		return "", fmt.Errorf("%s timed out after %s", name, timeout)
	}
	return output, err
}

// commandError is a command that failed, described by the first line it
// wrote to standard error.
type commandError struct {
	text string
	err  error
}

func (failure *commandError) Error() string { return failure.text }
func (failure *commandError) Unwrap() error { return failure.err }

// runCommand runs a command until ctx ends, which kills it with the
// processes it started and gives ctx's error. environment is added to the
// process's own.
func runCommand(ctx context.Context, dir string, environment []string, name string, args ...string) (string, error) {
	var stdout bytes.Buffer
	if err := streamCommand(ctx, dir, environment, &stdout, name, args...); err != nil {
		return "", err
	}
	return stdout.String(), nil
}

// streamCommand is runCommand for output that is not to be held whole.
func streamCommand(ctx context.Context, dir string, environment []string, stdout io.Writer, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	if len(environment) > 0 {
		cmd.Env = append(os.Environ(), environment...)
	}
	var stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = leftoverWait
	err := cmd.Run()
	if ctx.Err() != nil && err != nil {
		return ctx.Err()
	}
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		message := strings.TrimSpace(stderr.String())
		if message == "" {
			message = err.Error()
		}
		if line, _, found := strings.Cut(message, "\n"); found {
			message = line
		}
		return &commandError{text: name + ": " + message, err: err}
	}
	return nil
}

// ReadAll reads the repositories containing dirs, once per repository, in
// the order their first directory appears.
func ReadAll(dirs []string) model.RunSources {
	return readAll(dirs, Read)
}

func readAll(dirs []string, read func(string) (model.SourceRevision, bool)) model.RunSources {
	sources := model.RunSources{Sources: []model.SourceRevision{}}
	seen := make(map[string]bool)
	for _, dir := range dirs {
		if _, ok := sources.SourceFor(dir); ok {
			continue
		}
		if seen[dir] {
			continue
		}
		seen[dir] = true
		if revision, ok := read(dir); ok {
			sources.Sources = append(sources.Sources, revision)
		}
	}
	return sources
}

// File states CheckFiles reports.
const (
	// FileUntracked is a file git neither tracks nor ignores, or one a jj
	// snapshot leaves out, because jj ignores it or does not track new files.
	FileUntracked = "untracked"
	// FileIgnored is a file git ignores.
	FileIgnored = "ignored"
	// FileModified is a file git tracks with changes, staged or not, that
	// HEAD does not hold.
	FileModified = "modified"
	// FileUnknown is a file whose repository could not be checked.
	FileUnknown = "unknown"
)

// FileState is a file whose content the revision Read records for its
// repository does not hold.
type FileState struct {
	// Path is the file as given, cleaned.
	Path  string
	Root  string
	VCS   string
	State string
	// Error says why a FileUnknown file's repository could not be checked.
	Error string
}

// CheckFiles reports which of files the revision Read would record now does
// not hold: in git, files that are untracked, ignored, or modified; in jj,
// files the working-copy snapshot leaves out, which it takes first as Read
// does. A jj commit holds the modified files it snapshots, so they are not
// reported. A file that does not exist, is not a regular file, or is in no
// repository is not reported, and a symbolic link is checked where it
// points. A repository that cannot be checked reports each of its files as
// FileUnknown with the error rather than as held. Files are reported once,
// grouped by repository in the order of each repository's first file.
func CheckFiles(files []string) []FileState {
	type repository struct {
		root, vcs string
		paths     []string
		relative  []string
	}
	var repositories []*repository
	byRoot := map[string]*repository{}
	seen := map[string]bool{}
	for _, file := range files {
		file = filepath.Clean(file)
		if seen[file] {
			continue
		}
		seen[file] = true
		target, err := filepath.EvalSymlinks(file)
		if err != nil {
			continue
		}
		if info, err := os.Stat(target); err != nil || !info.Mode().IsRegular() {
			continue
		}
		root, vcs, ok := findRoot(filepath.Dir(target))
		if !ok {
			continue
		}
		relative, err := filepath.Rel(root, target)
		if err != nil {
			continue
		}
		repo := byRoot[root]
		if repo == nil {
			repo = &repository{root: root, vcs: vcs}
			byRoot[root] = repo
			repositories = append(repositories, repo)
		}
		repo.paths = append(repo.paths, file)
		repo.relative = append(repo.relative, filepath.ToSlash(relative))
	}
	var states []FileState
	for _, repo := range repositories {
		var found map[string]string
		var err error
		if repo.vcs == "jj" {
			found, err = checkJJ(repo.root, repo.relative)
		} else {
			found, err = checkGit(repo.root, repo.relative)
		}
		for index, file := range repo.paths {
			state := FileState{Path: file, Root: repo.root, VCS: repo.vcs}
			if err != nil {
				state.State, state.Error = FileUnknown, err.Error()
			} else if state.State = found[repo.relative[index]]; state.State == "" {
				continue
			}
			states = append(states, state)
		}
	}
	return states
}

// checkGit returns the state of each of the slash-separated paths, relative
// to root, that HEAD does not hold. Ignored files are listed one by one,
// even in an ignored directory, and optional locks are not taken, so the
// check does not write the index.
func checkGit(root string, relative []string) (map[string]string, error) {
	args := []string{"--no-optional-locks", "-C", root, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored=traditional", "--"}
	for _, path := range relative {
		args = append(args, ":(literal)"+path)
	}
	output, err := command(root, "git", args...)
	if err != nil {
		return nil, err
	}
	entries := parseGitStatus(output)
	states := map[string]string{}
	for _, path := range relative {
		for _, entry := range entries {
			if entry.path != path && !(strings.HasSuffix(entry.path, "/") && strings.HasPrefix(path, entry.path)) {
				continue
			}
			switch entry.code {
			case "??":
				states[path] = FileUntracked
			case "!!":
				states[path] = FileIgnored
			default:
				states[path] = FileModified
			}
			break
		}
	}
	return states, nil
}

// checkJJ snapshots the working copy, as Read does, and returns the paths,
// relative to root, that its commit leaves out.
func checkJJ(root string, relative []string) (map[string]string, error) {
	output, err := command(root, "jj", "--repository", root, "--no-pager", "--color", "never",
		"file", "list", "-r", "@", "-T", `path ++ "\n"`)
	if err != nil {
		return nil, err
	}
	tracked := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		tracked[filepath.ToSlash(line)] = true
	}
	states := map[string]string{}
	for _, path := range relative {
		if !tracked[path] {
			states[path] = FileUntracked
		}
	}
	return states, nil
}
