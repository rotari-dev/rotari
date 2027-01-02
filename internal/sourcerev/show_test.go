package sourcerev

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func readDetail(t *testing.T, root, vcs, id string) CommitDetail {
	t.Helper()
	detail, err := ReadCommit(context.Background(), root, vcs, id)
	if err != nil {
		t.Fatal(err)
	}
	return detail
}

// summary describes each file by path: where it came from, whether it is
// binary, its counts, and its notes.
func summary(detail CommitDetail) map[string]string {
	files := map[string]string{}
	for _, file := range detail.Files {
		files[file.Path] = fmt.Sprintf("%s %v +%d -%d %s", file.From, file.Binary, file.Added, file.Removed, strings.Join(file.Notes, ","))
	}
	return files
}

// changeFiles makes, in two steps, the kinds of change a diff has a form of
// its own for.
func changeFiles(t *testing.T, root string, step int) {
	t.Helper()
	if step == 1 {
		write(t, filepath.Join(root, "sp ace é \"q"), "one\ntwo\nthree\nfour\n")
		write(t, filepath.Join(root, "empty b"), "")
		write(t, filepath.Join(root, "bin"), "x\x00y")
		write(t, filepath.Join(root, "text"), "-- old\nkept\n")
		return
	}
	if err := os.Rename(filepath.Join(root, "sp ace é \"q"), filepath.Join(root, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(root, "empty b"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "bin")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(root, "text"), "++ new\nkept\n")
}

func checkChangedFiles(t *testing.T, first, second CommitDetail) {
	t.Helper()
	got := summary(first)
	delete(got, "src/train.py")
	if want := map[string]string{
		"sp ace é \"q": " false +4 -0 new file mode 100644", "empty b": " false +0 -0 new file mode 100644",
		"bin": " true +0 -0 new file mode 100644", "text": " false +2 -0 new file mode 100644",
	}; !reflect.DeepEqual(got, want) {
		t.Errorf("first commit = %v\nwant %v", got, want)
	}
	if got, want := summary(second), map[string]string{
		"moved":   "sp ace é \"q false +0 -0 rename from sp ace é \"q",
		"empty b": " false +0 -0 old mode 100644,new mode 100755",
		"bin":     " true +0 -0 deleted file mode 100644", "text": " false +1 -1 ",
	}; !reflect.DeepEqual(got, want) {
		// git quotes the path in the note as it does in the header.
		want["moved"] = `sp ace é "q false +0 -0 rename from "sp ace é \"q"`
		if !reflect.DeepEqual(got, want) {
			t.Errorf("second commit = %v\nwant %v", got, want)
		}
	}
	for _, file := range second.Files {
		if file.Path == "text" && !reflect.DeepEqual(file.Lines[1:], []string{"--- old", "+++ new", " kept"}) {
			t.Errorf("lines = %q", file.Lines)
		}
	}
}

func TestReadGitCommit(t *testing.T) {
	root := t.TempDir()
	run(t, root, "git", "init", "-q")
	changeFiles(t, root, 1)
	run(t, root, "git", "add", "-A")
	run(t, root, "git", "commit", "-qm", "first\n\nwhy <it> changed")
	first := run(t, root, "git", "rev-parse", "HEAD")
	changeFiles(t, root, 2)
	run(t, root, "git", "add", "-A")
	run(t, root, "git", "commit", "-qm", "second")
	second := run(t, root, "git", "rev-parse", "HEAD")

	// Programs and settings of the user's that change what a diff says.
	marker := filepath.Join(t.TempDir(), "ran")
	script := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch "+marker+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, setting := range [][2]string{
		{"diff.external", script}, {"diff.own.command", script}, {"diff.own.textconv", script}, {"core.fsmonitor", script},
		{"color.ui", "always"}, {"diff.noprefix", "true"}, {"diff.renames", "false"},
	} {
		run(t, root, "git", "config", setting[0], setting[1])
	}
	write(t, filepath.Join(root, ".git", "info", "attributes"), "* diff=own\n")

	detail := readDetail(t, root, "git", first)
	checkChangedFiles(t, detail, readDetail(t, root, "git", second))
	if detail.Title != "first" || detail.Message != "first\n\nwhy <it> changed" || detail.Author != "t" || !strings.Contains(detail.Time, "T") || len(detail.Parents) != 0 {
		t.Errorf("detail = %+v", detail)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("reading a commit ran a program that the repository names")
	}

	run(t, root, "git", "-c", "core.fsmonitor=false", "checkout", "-q", "-b", "side", first)
	write(t, filepath.Join(root, "side"), "1\n")
	run(t, root, "git", "-c", "core.fsmonitor=false", "add", "side")
	gitCommit(t, root, "side")
	run(t, root, "git", "-c", "core.fsmonitor=false", "merge", "-q", "-m", "merge", second)
	merge := readDetail(t, root, "git", run(t, root, "git", "rev-parse", "HEAD"))
	if files := summary(merge); len(merge.Parents) != 2 || len(files) != 4 || files["side"] != "" {
		t.Errorf("merge = %v, want what it brought to its first parent", files)
	}

	if _, err := ReadCommit(context.Background(), root, "git", strings.Repeat("0a", 20)); !errors.Is(err, ErrNoCommit) {
		t.Errorf("a commit that is not there: %v", err)
	}
	if _, err := ReadCommit(context.Background(), root, "git", "HEAD"); err == nil {
		t.Error("a name was taken for a commit ID")
	}
}

// The version of a jj change that ran is read after it was rewritten.
func TestReadJJCommit(t *testing.T) {
	needJJ(t)
	root := memoryTempDir(t)
	run(t, root, "jj", "git", "init")
	changeFiles(t, root, 1)
	id := func() string { return run(t, root, "jj", "log", "--no-graph", "-r", "@", "-T", "commit_id") }
	recorded := id()
	run(t, root, "jj", "commit", "-m", "first")
	changeFiles(t, root, 2)
	second := id()
	write(t, filepath.Join(root, "later"), "1\n")
	first := readDetail(t, root, "jj", recorded)
	checkChangedFiles(t, first, readDetail(t, root, "jj", second))
	if !first.Hidden || first.Message != "" || first.ChangeID == "" || first.Author != "t" {
		t.Errorf("recorded version = %+v", first.Commit)
	}
}

func TestDiffReaderLimits(t *testing.T) {
	var diff diffReader
	for index := range commitFileLimit + 2 {
		fmt.Fprintf(&diff, "diff --git a/f%d b/f%d\n@@ -0,0 +1,1 @@\n", index, index)
		switch index {
		case 0:
			fmt.Fprint(&diff, "+"+strings.Repeat("é", 20000)+"\n")
		case 1:
			fmt.Fprint(&diff, strings.Repeat("+x\n", commitFileLineLimit+5))
		default:
			fmt.Fprint(&diff, strings.Repeat("-x\n", 20))
		}
	}
	files, other := diff.finish()
	if len(files) != commitFileLimit || other != 2 {
		t.Fatalf("%d files and %d others", len(files), other)
	}
	if line := files[0].Lines[1]; !strings.HasSuffix(line, "é…") || len(line) > commitLineBytes+3 {
		t.Errorf("long line ends in %q with %d bytes", line[len(line)-8:], len(line))
	}
	if files[1].Added != commitFileLineLimit+5 || len(files[1].Lines) != commitFileLineLimit || files[1].CutLines != 6 {
		t.Errorf("long file: %d added, %d lines, %d cut", files[1].Added, len(files[1].Lines), files[1].CutLines)
	}
	kept := 0
	for _, file := range files {
		kept += len(file.Lines)
	}
	if last := files[commitFileLimit-1]; kept != commitLineLimit || last.Removed != 20 || last.CutLines != 21 {
		t.Errorf("%d lines kept, last file %+v", kept, last)
	}
}
