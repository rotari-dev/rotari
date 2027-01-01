package sourcerev

import (
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestRemoteWebsite(t *testing.T) {
	for address, want := range map[string]string{
		"https://github.com/o/r.git":                  "github.com https://github.com/o/r",
		"https://user:secret@GitHub.com/o/r/?token=x": "github.com https://github.com/o/r",
		"git@github.com:o/r.git":                      "github.com https://github.com/o/r",
		"github.com:o/r":                              "github.com https://github.com/o/r",
		"ssh://git@ssh.github.com:443/o/r.git":        "github.com https://github.com/o/r",
		"ssh://git@gitlab.example.org:2222/a/b/c":     "gitlab.example.org https://gitlab.example.org/a/b/c",
		"http://git.local:8080/o/r":                   "git.local:8080 http://git.local:8080/o/r",
		"git://host/o/r d":                            "host https://host/o/r%20d",
		"/srv/git/r.git":                              "",
		"./a:b/c":                                     "",
		"file:///srv/git/r.git":                       "",
		"C:/work/r":                                   "",
		"ext::sh -c x/y":                              "",
		"https://github.com/r":                        "",
		"https://github.com/o/../r":                   "",
		`https://a"b/o/r`:                             "",
		"javascript://x/o/r":                          "",
		"":                                            "",
	} {
		host, repository, ok := remoteWebsite(address)
		if got := strings.TrimSpace(host + " " + repository); got != want || ok != (want != "") {
			t.Errorf("%q = %q, %v, want %q", address, got, ok, want)
		}
	}
}

func published(t *testing.T, root, vcs string, ids ...string) map[string]string {
	t.Helper()
	pages, err := ReadPublished(context.Background(), root, vcs, ids)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for id, page := range pages {
		found[id] = ""
		if page != nil {
			found[id] = page.Repository + " " + page.CommitID
		}
	}
	return found
}

// A commit has a page where a remote's branch contains it: origin's first,
// then another's. One on no remote, or not in the repository, has none.
func TestReadPublishedGit(t *testing.T) {
	root := gitRepo(t)
	first := run(t, root, "git", "rev-parse", "HEAD")
	if got := published(t, root, "git", first); len(got) != 0 {
		t.Fatalf("without a remote = %v, want nothing", got)
	}
	run(t, root, "git", "remote", "add", "disk", t.TempDir())
	if got := published(t, root, "git", first); len(got) != 0 {
		t.Fatalf("with a remote on disk = %v, want nothing", got)
	}
	run(t, root, "git", "remote", "add", "origin", "git@github.com:o/r.git")
	run(t, root, "git", "remote", "add", "fork", "https://me:secret@gitlab.com/me/r.git")
	if got := published(t, root, "git", first); !reflect.DeepEqual(got, map[string]string{first: ""}) {
		t.Fatalf("before a push = %v, want no page", got)
	}
	second, third, fourth := gitCommit(t, root, "second"), gitCommit(t, root, "third"), gitCommit(t, root, "fourth")
	run(t, root, "git", "update-ref", "refs/remotes/origin/main", second)
	run(t, root, "git", "update-ref", "refs/remotes/fork/topic", third)
	gone := strings.Repeat("0a", 20)
	want := map[string]string{
		first: "https://github.com/o/r " + first, second: "https://github.com/o/r " + second,
		third: "https://gitlab.com/me/r " + third, fourth: "", gone: "",
	}
	if got := published(t, root, "git", first, second, third, fourth, gone); !reflect.DeepEqual(got, want) {
		t.Fatalf("pages = %v, want %v", got, want)
	}
	if _, err := ReadPublished(context.Background(), root, "git", []string{"--all"}); err == nil {
		t.Error("an argument was taken for a commit")
	}
}

// A jj commit that was rewritten before its change was pushed has the page
// of the version that was.
func TestReadPublishedJJ(t *testing.T) {
	needJJ(t)
	root, bare := memoryTempDir(t), memoryTempDir(t)
	run(t, bare, "git", "init", "-q", "--bare")
	run(t, root, "jj", "git", "init")
	run(t, root, "jj", "git", "remote", "add", "origin", bare)
	id := func(revision string) string {
		return run(t, root, "jj", "log", "--no-graph", "-r", revision, "-T", "commit_id")
	}
	write(t, filepath.Join(root, "a"), "1\n")
	recorded := id("@")
	write(t, filepath.Join(root, "a"), "2\n")
	run(t, root, "jj", "commit", "-m", "tuned")
	pushed := id("@-")
	run(t, root, "jj", "bookmark", "create", "main", "-r", "@-")
	run(t, root, "jj", "git", "push", "--bookmark", "main", "--config", `remotes.origin.auto-track-bookmarks="*"`)
	write(t, filepath.Join(root, "b"), "1\n")
	local := id("@")
	run(t, root, "jj", "git", "remote", "set-url", "origin", "git@github.com:o/r.git")
	want := map[string]string{
		recorded: "https://github.com/o/r " + pushed, pushed: "https://github.com/o/r " + pushed, local: "",
	}
	if got := published(t, root, "jj", recorded, pushed, local); !reflect.DeepEqual(got, want) {
		t.Fatalf("pages = %v, want %v", got, want)
	}
}
