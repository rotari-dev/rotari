package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRunEnvironmentRequiresModeEvenWithFlag(t *testing.T) {
	mode := "ALL"
	for _, text := range []string{
		"[environment]", "[environment]\npass=['HOME']", "[environment]\nmode='other'",
		"[environment]\nmode='NONE'\npass='HOME'", "[environment]\nmode='NONE'\npass=['1BAD']",
		"[environment]\nmode='ALL'\nset={X=123}", "[environment]\nmode='ALL'\nset={'BAD-NAME'='v'}",
		"[environment]\nmode='ALL'\nunknown=true",
	} {
		values, err := Parse("config.toml", []byte(text))
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := RunEnvironment(Loaded{Values: values}, nil, false, &mode); err == nil || !strings.Contains(err.Error(), "environment") {
			t.Errorf("config %q with --env ALL: %v", text, err)
		}
	}
}

func TestLayerMerge(t *testing.T) {
	lower := map[string]any{"flag": true, "zero": 9, "text": "old", "array": []any{"a", "b"}, "run": map[string]any{"retry": 2, "executor": "local"}}
	higher := map[string]any{"flag": false, "zero": 0, "text": "", "array": []any{}, "run": map[string]any{"retry": nil, "executor": "slurm"}}
	got := Merge(lower, higher)
	want := map[string]any{"flag": false, "zero": 0, "text": "", "array": []any{}, "run": map[string]any{"retry": 2, "executor": "slurm"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("merge = %#v", got)
	}
	got["run"].(map[string]any)["retry"] = 3
	if lower["run"].(map[string]any)["retry"] != 2 {
		t.Fatal("merge mutated input")
	}
	data, err := Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	values, err := Parse("config.toml", data)
	if err != nil || values["flag"] != false || values["text"] != "" {
		t.Fatalf("roundtrip = %v, %v", values, err)
	}
}

func TestWorkspaceDiscoveryOnlyCWD(t *testing.T) {
	parent := t.TempDir()
	writeConfig(t, parent, WorkspaceFile, "basedir = 'state'\n")
	child := filepath.Join(parent, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadScope("workspace", child)
	if err != nil || len(loaded.Sources) != 0 {
		t.Fatalf("child = %v, %v", loaded, err)
	}
	loaded, err = LoadScope("workspace", parent)
	if err != nil || loaded.Values["basedir"] != "state" {
		t.Fatalf("parent = %v, %v", loaded, err)
	}
}

func TestLayerScopesAndRestrictions(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	home, _ := HomeDir()
	cwd, base := t.TempDir(), t.TempDir()
	writeConfig(t, home, "config.json", `{"run":{"retry":2,"output":["a","b"]},"quiet":true}`)
	writeConfig(t, cwd, WorkspaceFile, "quiet = false\n[run]\noutput = ['c']\n")
	writeConfig(t, base, "config.yaml", "project-name: demo\nrun:\n  executor: local\n")
	project := filepath.Join(base, "projects", "demo")
	writeConfig(t, project, "config.toml", "[run]\nretry = 0\n")
	loaded, err := Load(cwd, base, "demo")
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Sources) != 4 || loaded.Values["quiet"] != false {
		t.Fatalf("loaded = %#v", loaded)
	}
	run := loaded.Values["run"].(map[string]any)
	if intValue(run, "retry") != 0 || run["executor"] != "local" || !reflect.DeepEqual(run["output"], []any{"c"}) {
		t.Fatalf("run = %#v", run)
	}
	for _, scope := range []string{"basedir", "project"} {
		for _, content := range []string{"basedir = 'x'", "[run]\nbasedir = 'x'", "project-name = 'x'", "[show]\nproject-name = 'x'"} {
			if scope == "basedir" && strings.Contains(content, "project-name") {
				continue
			}
			values, err := Parse("config.toml", []byte(content))
			if err != nil {
				t.Fatal(err)
			}
			if err := Validate(scope, "/selected/config.toml", values); err == nil || !strings.Contains(err.Error(), "/selected/config.toml") {
				t.Fatalf("%s %s: %v", scope, content, err)
			}
		}
	}
	writeConfig(t, project, "config.toml", "[broken")
	if _, err := Load(cwd, base, "demo"); err == nil {
		t.Fatal("malformed layer accepted")
	}
	writeConfig(t, base, "config.json", "{}")
	if _, err := LoadScope("basedir", base); err == nil {
		t.Fatal("duplicate formats accepted")
	}
}

// TestLoadScopeRecordsWhetherAFileIsPrivate checks that LoadScope says
// whether another user could change the file it read, and why, and reads
// the file either way.
func TestLoadScopeRecordsWhetherAFileIsPrivate(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := CheckPrivate(root); err == nil || !strings.Contains(err.Error(), "not a regular file") {
		t.Skipf("the test directory's ancestors are not private: %v", err)
	}
	for _, test := range []struct {
		name          string
		dirMode, mode os.FileMode
		want          string
	}{
		{name: "private", dirMode: 0o700, mode: 0o600},
		{name: "readable", dirMode: 0o755, mode: 0o644},
		{name: "group-writable-dir", dirMode: 0o775, mode: 0o600, want: "group-writable-dir is writable by group or others"},
		{name: "group-writable-file", dirMode: 0o700, mode: 0o620, want: "config.toml is writable by group or others"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := filepath.Join(root, test.name)
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, "config.toml")
			if err := os.WriteFile(path, []byte("host = '127.0.0.2'\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, test.mode); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(dir, test.dirMode); err != nil {
				t.Fatal(err)
			}
			loaded, err := LoadScope("global", dir)
			if err != nil {
				t.Fatal(err)
			}
			if loaded.Values["host"] != "127.0.0.2" {
				t.Errorf("values %v, want the file's host", loaded.Values)
			}
			if test.want == "" {
				if !loaded.Private || loaded.NotPrivate != nil {
					t.Errorf("Private %v, NotPrivate %v; want private", loaded.Private, loaded.NotPrivate)
				}
				return
			}
			if loaded.Private || loaded.NotPrivate == nil || !strings.Contains(loaded.NotPrivate.Error(), test.want) {
				t.Errorf("Private %v, NotPrivate %v; want %q", loaded.Private, loaded.NotPrivate, test.want)
			}
		})
	}
}

// A config file removed while it is looked for and read is no config file,
// not one that cannot be read, which would refuse jobs under a usage budget.
func TestLoadScopeWhileItsFileIsRemoved(t *testing.T) {
	for scope, name := range map[string]string{"project": "config.toml", "workspace": WorkspaceFile} {
		dir := t.TempDir()
		path := filepath.Join(dir, name)
		for round := range 1000 {
			if err := os.WriteFile(path, []byte("[run]\nlocal-concurrency = 1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			removed := make(chan error)
			go func() {
				time.Sleep(time.Duration(round%100) * time.Microsecond)
				removed <- os.Remove(path)
			}()
			var err error
			for range 10 {
				if _, loadErr := LoadScope(scope, dir); loadErr != nil {
					err = loadErr
				}
			}
			if removeErr := <-removed; removeErr != nil {
				t.Fatal(removeErr)
			}
			if err != nil {
				t.Fatalf("round %d: %v", round, err)
			}
		}
	}
}
