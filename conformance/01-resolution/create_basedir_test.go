package resolution

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// rotari basedirs create PATH makes an empty, registered basedir without a
// project; an existing basedir is only registered, and a directory with
// other contents or a file is refused without being changed.
func TestBasedirsCreate(t *testing.T) {
	covers(t, "RES-34", "RES-8")
	e := support.NewEnv(t)
	created := filepath.Join(e.Root, "lab", "state")
	if out := e.MustRotari("basedirs", "create", "lab/state").Stdout; !strings.Contains(out, "Created basedir "+created) {
		t.Fatalf("create did not say what it made: %s", out)
	}
	if entries, err := os.ReadDir(filepath.Join(created, "projects")); err != nil || len(entries) != 0 {
		t.Fatalf("not an empty basedir: %v %v", entries, err)
	}
	for _, args := range [][]string{{"basedirs"}, {"basedirs", "list"}} {
		if out := e.MustRotari(args...).Stdout; !strings.Contains(out, created) || !strings.Contains(out, "basedir registry") {
			t.Fatalf("%v does not list the created basedir from the basedir registry: %s", args, out)
		}
	}
	projects := e.Rotari("projects", "-b", created)
	if projects.Code != 0 || !strings.Contains(projects.Stdout, "No projects found.") || strings.Contains(projects.Stderr, "does not exist") {
		t.Fatalf("projects of the empty basedir: %s", projects)
	}
	if out := e.MustRotari("basedirs", "create", created).Stdout; !strings.Contains(out, "already exists and is registered") {
		t.Fatalf("creating it again: %s", out)
	}
	e.MustRotari("add", "-b", created, "-p", "demo", "--", "true")
	if !projectCreated(created, "demo") {
		t.Fatal("add did not use the created basedir")
	}

	// A basedir made by hand, with a projects directory, is registered as
	// it is.
	manual := filepath.Join(e.Root, "manual")
	if err := os.MkdirAll(filepath.Join(manual, "projects", "kept"), 0o755); err != nil {
		t.Fatal(err)
	}
	if out := e.MustRotari("basedirs", "create", manual).Stdout; !strings.Contains(out, "Registered existing basedir "+manual) {
		t.Fatalf("an existing basedir: %s", out)
	}
	if _, err := os.Stat(filepath.Join(manual, "projects", "kept")); err != nil {
		t.Fatalf("an existing basedir was changed: %v", err)
	}

	busy := filepath.Join(e.Root, "src")
	writeWorkspaceFixture(t, filepath.Join(busy, "main.go"), "package main\n")
	file := filepath.Join(e.Root, "file")
	writeWorkspaceFixture(t, file, "")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"basedirs", "create", busy}, "is not empty and is not a basedir"},
		{[]string{"basedirs", "create", file}, "is not a directory"},
		{[]string{"basedirs", "create"}, "usage: rotari basedirs"},
		{[]string{"basedirs", "create", "a", "b"}, "usage: rotari basedirs"},
		{[]string{"basedirs", "list", "extra"}, "usage: rotari basedirs"},
		{[]string{"basedirs", "remove"}, "unknown basedirs command: remove"},
	} {
		if result := e.Rotari(tc.args...); result.Code == 0 || !strings.Contains(result.Stderr, tc.want) {
			t.Errorf("%v = %s, want an error containing %q", tc.args, result, tc.want)
		}
	}
	if _, err := os.Stat(filepath.Join(busy, "projects")); !os.IsNotExist(err) {
		t.Fatalf("a refused directory was changed: %v", err)
	}
	if out := e.MustRotari("basedirs").Stdout; strings.Contains(out, busy+"\n") || strings.Contains(out, file+"\n") {
		t.Fatalf("a refused path was registered: %s", out)
	}
}
