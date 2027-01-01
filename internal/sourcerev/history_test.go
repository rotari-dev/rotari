package sourcerev

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func gitCommit(t *testing.T, root, title string) string {
	t.Helper()
	run(t, root, "git", "commit", "-q", "--allow-empty", "-m", title)
	return run(t, root, "git", "rev-parse", "HEAD")
}

func titles(history History) []string {
	var found []string
	for _, commit := range history.Commits {
		found = append(found, commit.Title)
	}
	return found
}

// TestReadGitHistory reads the part of a history that connects commits: down
// to where they meet, not what came before or other branches, with a merge's
// both parents, and says which commits are gone.
func TestReadGitHistory(t *testing.T) {
	root := gitRepo(t)
	gitCommit(t, root, "before")
	fork := gitCommit(t, root, "fork")
	run(t, root, "git", "checkout", "-q", "-b", "side")
	side := gitCommit(t, root, "side")
	run(t, root, "git", "checkout", "-q", "-b", "other", fork)
	gitCommit(t, root, "other")
	run(t, root, "git", "checkout", "-q", "-b", "trunk", fork)
	gitCommit(t, root, "between")
	tip := gitCommit(t, root, "tip\nwith\ttab")
	gone := strings.Repeat("0a", 20)
	index, err := os.ReadFile(filepath.Join(root, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	// Configuration of the repository that would start a program.
	marker := filepath.Join(t.TempDir(), "ran")
	script := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	run(t, root, "git", "config", "core.fsmonitor", script)
	run(t, root, "git", "config", "log.showSignature", "true")
	run(t, root, "git", "config", "gpg.program", script)

	history, err := ReadHistory(context.Background(), root, "git", []string{tip, gone, side}, 100)
	if err != nil {
		t.Fatal(err)
	}
	byTitle := map[string]Commit{}
	for _, commit := range history.Commits {
		byTitle[commit.Title] = commit
	}
	if len(history.Commits) != 4 || byTitle["side"].ID != side || byTitle["tip with\ttab"].ID != tip || byTitle["between"].Parents[0] != fork || byTitle["fork"].ID != fork || history.Cut {
		t.Fatalf("history = %+v", history)
	}
	if !reflect.DeepEqual(history.Missing, []string{gone}) {
		t.Fatalf("missing = %v", history.Missing)
	}
	if after, _ := os.ReadFile(filepath.Join(root, ".git", "index")); string(after) != string(index) {
		t.Error("reading the history wrote the index")
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("reading the history ran a program that the repository names")
	}

	run(t, root, "git", "-c", "core.fsmonitor=false", "merge", "-q", "--no-ff", "-m", "merge", "side")
	merge := run(t, root, "git", "rev-parse", "HEAD")
	history, err = ReadHistory(context.Background(), root, "git", []string{merge, fork}, 100)
	if err != nil || len(history.Commits) != 5 || len(history.Commits[0].Parents) != 2 {
		t.Fatalf("history with a merge = %+v, %v", history, err)
	}
	history, err = ReadHistory(context.Background(), root, "git", []string{merge, fork}, 1)
	if err != nil || !history.Cut || !reflect.DeepEqual(titles(history), []string{"merge", "fork"}) {
		t.Fatalf("history over its limit = %+v, %v; want the two asked for", history, err)
	}
}

// Histories without a common commit are read side by side.
func TestReadHistoryOfUnrelatedCommits(t *testing.T) {
	root := gitRepo(t)
	first := run(t, root, "git", "rev-parse", "HEAD")
	second := gitCommit(t, root, "second")
	run(t, root, "git", "checkout", "-q", "--orphan", "apart")
	apart := gitCommit(t, root, "apart")
	check := func(vcs string) {
		t.Helper()
		history, err := ReadHistory(context.Background(), root, vcs, []string{apart, second, first}, 100)
		if err != nil || len(history.Commits) != 3 {
			t.Fatalf("%s history = %+v, %v; want the three commits", vcs, history, err)
		}
	}
	check("git")
	needJJ(t)
	run(t, root, "jj", "git", "init", "--colocate")
	check("jj")
}

func TestReadHistoryRefuses(t *testing.T) {
	root := gitRepo(t)
	head := run(t, root, "git", "rev-parse", "HEAD")
	ended, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	for name, test := range map[string]struct {
		ctx           context.Context
		root, vcs, id string
		want          string
	}{
		"an option for an ID":    {context.Background(), root, "git", "--output=/tmp/x", "invalid commit ID"},
		"a short ID":             {context.Background(), root, "git", head[:12], "invalid commit ID"},
		"a relative root":        {context.Background(), ".", "git", head, "not absolute"},
		"another system":         {context.Background(), root, "hg", head, "unknown version control"},
		"a directory inside it":  {context.Background(), filepath.Join(root, "src"), "git", head, "no git repository"},
		"a directory not there":  {context.Background(), filepath.Join(root, "gone"), "jj", head, "no jj repository"},
		"a deadline that passed": {ended, root, "git", head, "took too long"},
	} {
		if _, err := ReadHistory(test.ctx, test.root, test.vcs, []string{test.id}, 10); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s: error %v, want %q", name, err, test.want)
		}
	}
}

func needJJ(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("jj"); err != nil {
		if os.Getenv("ROTARI_REQUIRE_JJ_TESTS") != "" {
			t.Fatal("jj is not installed, and ROTARI_REQUIRE_JJ_TESTS is set")
		}
		t.Skip("jj is not installed")
	}
}

// TestReadJJHistory records a working copy, edits and describes it, and
// builds on it. The recorded commit is hidden then, and comes with the
// visible commit of its change. Nothing is snapshotted.
func TestReadJJHistory(t *testing.T) {
	needJJ(t)
	root := memoryTempDir(t)
	run(t, root, "jj", "git", "init")
	record := func(content string) (string, string) {
		t.Helper()
		write(t, filepath.Join(root, "job.sh"), content)
		revision, ok := Read(root)
		if !ok || revision.Error != "" {
			t.Fatalf("Read = %+v", revision)
		}
		return revision.CommitID, revision.ChangeID
	}
	early, change := record("one\n")
	run(t, root, "jj", "describe", "-m", "described\n\nlater")
	run(t, root, "jj", "new", "-m", "next")
	next, _ := record("two\n")
	write(t, filepath.Join(root, "job.sh"), "not snapshotted\n")
	operation := func() string {
		return run(t, root, "jj", "--ignore-working-copy", "op", "log", "--no-graph", "-n", "1", "-T", "id")
	}
	before := operation()
	history, err := ReadHistory(context.Background(), root, "jj", []string{next, early, strings.Repeat("ab", 20)}, 100)
	if err != nil {
		t.Fatal(err)
	}
	if after := operation(); after != before {
		t.Errorf("reading the history added a jj operation: %s, then %s", before, after)
	}
	got := map[string]Commit{}
	for _, commit := range history.Commits {
		got[fmt.Sprintf("%s hidden=%v", commit.Title, commit.Hidden)] = commit
	}
	if len(history.Commits) != 3 || len(history.Missing) != 1 ||
		got[" hidden=true"].ID != early || got[" hidden=true"].ChangeID != change ||
		got["described hidden=false"].ChangeID != change || got["next hidden=false"].Parents[0] != got["described hidden=false"].ID {
		t.Fatalf("history = %+v", history)
	}

	run(t, root, "jj", "abandon", "--ignore-working-copy", change)
	history, err = ReadHistory(context.Background(), root, "jj", []string{early}, 100)
	if err != nil || len(history.Commits) != 1 || !history.Commits[0].Hidden {
		t.Fatalf("history of an abandoned change = %+v, %v", history, err)
	}
}
