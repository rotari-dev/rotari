package sourcerev

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func run(t *testing.T, dir, name string, args ...string) string {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid", "JJ_USER=t", "JJ_EMAIL=t@example.invalid")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, output)
	}
	return strings.TrimSpace(string(output))
}

// memoryTempDir returns a directory on /dev/shm when it is writable,
// removed when the test ends, and t.TempDir otherwise. jj syncs its
// operation log to disk on every snapshot, which takes seconds on a host
// busy with synchronous writes, so jj repositories made by tests live in
// memory.
func memoryTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/dev/shm", "rotari-test-")
	if err != nil {
		return t.TempDir()
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func resolvedTestPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func gitRepo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	run(t, root, "git", "init", "-q")
	write(t, filepath.Join(root, "src", "train.py"), "print(1)\n")
	run(t, root, "git", "add", "-A")
	run(t, root, "git", "commit", "-qm", "first")
	return root
}

// TestReadGit reads HEAD from a subdirectory, reports tracked changes as
// dirty, and counts untracked paths apart from them: an untracked directory
// as one path, ignored files not at all, and a staged rename as one change,
// even where status.showUntrackedFiles hides untracked files.
func TestReadGit(t *testing.T) {
	root := gitRepo(t)
	head := run(t, root, "git", "rev-parse", "HEAD")
	revision, ok := Read(filepath.Join(root, "src"))
	if !ok || revision.Root != root || revision.VCS != "git" || revision.CommitID != head || revision.Dirty || revision.Untracked != 0 || revision.Error != "" {
		t.Fatalf("clean Read = %+v, %v; want git HEAD %s at %s", revision, ok, head, root)
	}
	run(t, root, "git", "config", "status.showUntrackedFiles", "no")
	write(t, filepath.Join(root, ".git", "info", "exclude"), "*.log\n")
	write(t, filepath.Join(root, "notes.txt"), "untracked\n")
	write(t, filepath.Join(root, "scripts", "a.py"), "print(1)\n")
	write(t, filepath.Join(root, "scripts", "b.py"), "print(2)\n")
	write(t, filepath.Join(root, "train.log"), "ignored\n")
	if revision, _ := Read(root); revision.Dirty || revision.Untracked != 2 {
		t.Fatalf("untracked Read = %+v; want 2 untracked paths, not dirty", revision)
	}
	write(t, filepath.Join(root, "src", "train.py"), "print(2)\n")
	if revision, _ := Read(root); !revision.Dirty || revision.Untracked != 2 || revision.CommitID != head {
		t.Fatalf("edited Read = %+v, want dirty with 2 untracked paths at %s", revision, head)
	}
	run(t, root, "git", "commit", "-qam", "edit")
	head = run(t, root, "git", "rev-parse", "HEAD")
	run(t, root, "git", "mv", "src/train.py", "src/fit.py")
	if revision, _ := Read(root); !revision.Dirty || revision.Untracked != 2 || revision.CommitID != head {
		t.Fatalf("renamed Read = %+v, want dirty with 2 untracked paths at %s", revision, head)
	}
}

// TestParseGitStatusSkipsTheRenameSource reads a rename's second field as
// the path it came from, not as an entry of its own.
func TestParseGitStatusSkipsTheRenameSource(t *testing.T) {
	got := parseGitStatus("R  src/fit.py\x00src/train.py\x00 M a.py\x00?? out/\x00")
	want := []gitStatusEntry{{"R ", "src/fit.py"}, {" M", "a.py"}, {"??", "out/"}}
	if !slices.Equal(got, want) {
		t.Fatalf("parseGitStatus() = %q, want %q", got, want)
	}
}

// TestReadReportsAFailedRead records why a revision is unknown, here a
// repository with no commit yet.
func TestReadReportsAFailedRead(t *testing.T) {
	root := t.TempDir()
	run(t, root, "git", "init", "-q")
	revision, ok := Read(root)
	if !ok || revision.Error == "" || revision.CommitID != "" {
		t.Fatalf("Read of a repository without commits = %+v, %v; want an error", revision, ok)
	}
}

func TestReadOutsideARepository(t *testing.T) {
	if revision, ok := Read(t.TempDir()); ok {
		t.Fatalf("Read outside a repository = %+v, want none", revision)
	}
}

// TestReadJJ checks that a jj repository, colocated with git or not, is read
// as jj, and that an edit is snapshotted into a new commit ID with the same
// change ID.
func TestReadJJ(t *testing.T) {
	if _, err := exec.LookPath("jj"); err != nil {
		if os.Getenv("ROTARI_REQUIRE_JJ_TESTS") != "" {
			t.Fatal("jj is not installed, and ROTARI_REQUIRE_JJ_TESTS is set")
		}
		t.Skip("jj is not installed")
	}
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "none.toml"))
	for _, colocate := range []bool{false, true} {
		root := memoryTempDir(t)
		args := []string{"git", "init"}
		if colocate {
			args = append(args, "--colocate")
		}
		run(t, root, "jj", args...)
		write(t, filepath.Join(root, "train.py"), "print(1)\n")
		first, ok := Read(root)
		if !ok || first.VCS != "jj" || first.CommitID == "" || first.ChangeID == "" || first.Error != "" {
			t.Fatalf("colocate=%v: Read = %+v, %v; want a jj revision", colocate, first, ok)
		}
		write(t, filepath.Join(root, "train.py"), "print(2)\n")
		second, _ := Read(root)
		if second.CommitID == first.CommitID || second.ChangeID != first.ChangeID {
			t.Fatalf("colocate=%v: after an edit Read = %+v, before %+v; want a new commit ID in the same change", colocate, second, first)
		}
	}
}

// TestReadAllReadsEachRepositoryOnce gives two directories of one repository
// and one outside any; the result has the repository once.
func TestReadAllReadsEachRepositoryOnce(t *testing.T) {
	root := gitRepo(t)
	outside := t.TempDir()
	sources := ReadAll([]string{filepath.Join(root, "src"), outside, root, outside})
	if len(sources.Sources) != 1 || sources.Sources[0].Root != root {
		t.Fatalf("ReadAll = %+v, want only %s", sources, root)
	}
	if source, ok := sources.SourceFor(filepath.Join(root, "src")); !ok || source.Root != root {
		t.Fatalf("SourceFor(src) = %+v, %v", source, ok)
	}
	if _, ok := sources.SourceFor(root + "-other"); ok {
		t.Fatal("SourceFor matched a sibling directory sharing the root's prefix")
	}
}

// TestCheckFilesGit reports each file HEAD does not hold, by state, and
// nothing for a committed file, a symbolic link to one, a missing file, a
// directory, or a file outside any repository. A name with glob characters
// is matched literally, a file in an ignored directory one by one, and a
// repository git cannot read reports its file as unknown.
func TestCheckFilesGit(t *testing.T) {
	root := gitRepo(t)
	resolvedRoot := resolvedTestPath(t, root)
	write(t, filepath.Join(root, ".gitignore"), "out/\n*.log\n")
	write(t, filepath.Join(root, "tracked.sh"), "exit 0\n")
	run(t, root, "git", "add", "-A")
	run(t, root, "git", "commit", "-qm", "ignore")
	write(t, filepath.Join(root, "tracked.sh"), "exit 1\n")
	write(t, filepath.Join(root, "staged.py"), "print(1)\n")
	run(t, root, "git", "add", "staged.py")
	write(t, filepath.Join(root, "out", "run.py"), "print(1)\n")
	write(t, filepath.Join(root, "scripts", "new.py"), "print(1)\n")
	write(t, filepath.Join(root, "odd [1]*.py"), "print(1)\n")
	write(t, filepath.Join(root, "odd 1x.py"), "print(1)\n")
	write(t, filepath.Join(root, "train.log"), "log\n")
	if err := os.Symlink(filepath.Join(root, "src", "train.py"), filepath.Join(root, "link.py")); err != nil {
		t.Fatal(err)
	}
	run(t, root, "git", "add", "link.py")
	run(t, root, "git", "commit", "-qm", "link", "--", "link.py")
	broken := t.TempDir()
	write(t, filepath.Join(broken, ".git"), "not a gitdir\n")
	write(t, filepath.Join(broken, "job.sh"), "exit 0\n")
	resolvedBroken := resolvedTestPath(t, broken)
	outside := filepath.Join(t.TempDir(), "free.py")
	write(t, outside, "print(1)\n")

	file := func(name string) string { return filepath.Join(root, name) }
	got := CheckFiles([]string{
		file("src/train.py"), file("tracked.sh"), file("staged.py"), file("out/run.py"), file("scripts/new.py"),
		file("odd [1]*.py"), file("train.log"), file("link.py"), file("missing.py"), file("scripts"),
		outside, file("./tracked.sh"), filepath.Join(broken, "job.sh"),
	})
	var states []string
	for _, state := range got {
		name, _ := filepath.Rel(root, state.Path)
		if state.Root == resolvedBroken {
			name = "broken/job.sh"
		} else if state.Root != resolvedRoot || state.VCS != "git" {
			t.Fatalf("%s: root %s %s, want git %s", state.Path, state.VCS, state.Root, resolvedRoot)
		}
		if (state.State == FileUnknown) != (state.Error != "") {
			t.Fatalf("%s: state %s with error %q", state.Path, state.State, state.Error)
		}
		states = append(states, name+" "+state.State)
	}
	want := []string{
		"tracked.sh modified", "staged.py modified", "out/run.py ignored", "scripts/new.py untracked",
		"odd [1]*.py untracked", "train.log ignored", "broken/job.sh unknown",
	}
	if !slices.Equal(states, want) {
		t.Fatalf("CheckFiles() = %q, want %q", states, want)
	}
}

func TestCheckFilesGitKeepsInputPathThroughSymlink(t *testing.T) {
	root := gitRepo(t)
	write(t, filepath.Join(root, "new.sh"), "exit 0\n")
	alias := filepath.Join(t.TempDir(), "repo")
	if err := os.Symlink(root, alias); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(alias, "new.sh")
	got := CheckFiles([]string{input})
	if len(got) != 1 || got[0].Path != input || got[0].Root != resolvedTestPath(t, root) || got[0].State != FileUntracked {
		t.Fatalf("CheckFiles(%q) = %+v, want the input path and resolved git root %q", input, got, root)
	}
}

// TestCheckFilesJJ reports a file the snapshot leaves out because jj
// ignores it, but not a new file the snapshot takes.
func TestCheckFilesJJ(t *testing.T) {
	if _, err := exec.LookPath("jj"); err != nil {
		if os.Getenv("ROTARI_REQUIRE_JJ_TESTS") != "" {
			t.Fatal("jj is not installed, and ROTARI_REQUIRE_JJ_TESTS is set")
		}
		t.Skip("jj is not installed")
	}
	t.Setenv("JJ_CONFIG", filepath.Join(t.TempDir(), "none.toml"))
	root := memoryTempDir(t)
	resolvedRoot := resolvedTestPath(t, root)
	run(t, root, "jj", "git", "init")
	write(t, filepath.Join(root, ".gitignore"), "out/\n")
	write(t, filepath.Join(root, "scripts", "new.py"), "print(1)\n")
	write(t, filepath.Join(root, "out", "run.py"), "print(1)\n")
	got := CheckFiles([]string{filepath.Join(root, "scripts", "new.py"), filepath.Join(root, "out", "run.py")})
	want := []FileState{{Path: filepath.Join(root, "out", "run.py"), Root: resolvedRoot, VCS: "jj", State: FileUntracked}}
	if !slices.Equal(got, want) {
		t.Fatalf("CheckFiles() = %+v, want %+v", got, want)
	}
}

// TestReadGitLeavesTheIndexAlone reads a repository whose index is stale, as
// after a file is written again with the same content. git status would
// refresh the index and hold its lock meanwhile, and a git command of a job
// or the user running then fails.
func TestReadGitLeavesTheIndexAlone(t *testing.T) {
	root := gitRepo(t)
	index := filepath.Join(root, ".git", "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	tracked := strings.Fields(run(t, root, "git", "ls-files"))
	for _, path := range tracked {
		if err := os.Chtimes(filepath.Join(root, path), past, past); err != nil {
			t.Fatal(err)
		}
	}
	revision, ok := Read(root)
	if !ok || revision.Error != "" || revision.CommitID == "" || len(tracked) == 0 {
		t.Fatalf("Read = %+v, %v with %d tracked files", revision, ok, len(tracked))
	}
	after, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(before, after) {
		t.Fatal("reading the revision rewrote the repository's index")
	}
}

// TestCommandDoesNotWaitForALeftoverChild runs a command that exits while a
// process it started, such as a git file system monitor, still holds its
// output, and one that hangs together with a child until its timeout.
func TestCommandDoesNotWaitForALeftoverChild(t *testing.T) {
	bin := t.TempDir()
	pidFile := filepath.Join(bin, "pid")
	write(t, filepath.Join(bin, "leaves"), "#!/bin/sh\nsleep 30 &\necho $! > '"+pidFile+"'\necho answer\n")
	write(t, filepath.Join(bin, "hangs"), "#!/bin/sh\nsleep 30 &\necho $! > '"+pidFile+"'\nwait\n")
	for _, name := range []string{"leaves", "hangs"} {
		if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	childPID := func() int {
		data, err := os.ReadFile(pidFile)
		if err != nil {
			t.Fatal(err)
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
		if err != nil {
			t.Fatal(err)
		}
		return pid
	}

	started := time.Now()
	output, err := commandWithin(20*time.Second, bin, filepath.Join(bin, "leaves"))
	if err != nil || output != "answer\n" {
		t.Fatalf("a command that left a child = %q, %v", output, err)
	}
	if took := time.Since(started); took > 15*time.Second {
		t.Fatalf("a command that left a child took %s", took)
	}
	_ = syscall.Kill(childPID(), syscall.SIGKILL)

	started = time.Now()
	if _, err := commandWithin(2*time.Second, bin, filepath.Join(bin, "hangs")); err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("a hanging command: error = %v, want a timeout", err)
	}
	if took := time.Since(started); took > 15*time.Second {
		t.Fatalf("a hanging command took %s", took)
	}
	child := childPID()
	for deadline := time.Now().Add(10 * time.Second); processRuns(child); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(child, syscall.SIGKILL)
			t.Fatal("the hanging command's child outlived its timeout")
		}
	}
}

// processRuns reports whether pid is a process that has not ended; one that
// ended may stay a zombie where nothing reaps orphans, as in a container.
func processRuns(pid int) bool {
	output, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	state := strings.TrimSpace(string(output))
	return err == nil && state != "" && !strings.HasPrefix(state, "Z")
}
