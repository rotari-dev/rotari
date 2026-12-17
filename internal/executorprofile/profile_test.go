package executorprofile

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/config"
)

var testExecutors = []string{"local", "slurm", "pbs"}

func layer(scope, path string, values map[string]any) config.Loaded {
	return config.Loaded{Values: values, Sources: []config.Source{{Scope: scope, Path: path}}}
}

func profiles(tables map[string]any) map[string]any {
	return map[string]any{Section: tables}
}

func TestLoadMergesScopesKeyByKey(t *testing.T) {
	set, err := Load([]config.Loaded{
		layer("global", "g.toml", profiles(map[string]any{
			"large-gpu": map[string]any{"executor": "slurm", "executor-option": []any{"--partition=a,b", "--exclude=gpu12"}},
			"cpu":       map[string]any{"executor": "pbs", "executor-option": "-q 'short queue'"},
			"gone":      map[string]any{"executor": "local"},
		})),
		layer("workspace", "w.toml", map[string]any{"add": map[string]any{"executor": "local"}}),
		layer("project", "p.yaml", profiles(map[string]any{
			"large-gpu": map[string]any{"executor-option": []any{"--partition=c"}},
			"cpu":       map[string]any{"executor": "local", "executor-option": nil},
			"gone":      nil,
		})),
	}, testExecutors)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Profile{
		"large-gpu": {Name: "large-gpu", Executor: "slurm", ExecutorOptions: []string{"--partition=c"}},
		"cpu":       {Name: "cpu", Executor: "local", ExecutorOptions: []string{"-q 'short queue'"}},
		"gone":      {Name: "gone", Executor: "local"},
	}
	if names := set.Names(); !reflect.DeepEqual(names, []string{"cpu", "gone", "large-gpu"}) {
		t.Fatalf("Names() = %q", names)
	}
	for name, profile := range want {
		got, err := set.Lookup(name)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, profile) {
			t.Errorf("Lookup(%q) = %#v, want %#v", name, got, profile)
		}
	}
	got, _ := set.Lookup("large-gpu")
	got.ExecutorOptions[0] = "changed"
	if again, _ := set.Lookup("large-gpu"); again.ExecutorOptions[0] != "--partition=c" {
		t.Fatalf("Lookup shares its options with the caller: %q", again.ExecutorOptions)
	}
}

func TestLoadRejectsInvalidProfilesNamingTheFile(t *testing.T) {
	for _, test := range []struct {
		name   string
		layers []config.Loaded
		want   []string
	}{
		{"unknown key", []config.Loaded{layer("global", "g.toml", profiles(map[string]any{
			"ok":  map[string]any{"executor": "local"},
			"bad": map[string]any{"executor": "slurm", "partition": "gpu"},
		}))}, []string{"[profiles.bad] in global config g.toml", `unknown key "partition"`}},
		{"invalid executor", []config.Loaded{layer("project", "p.toml", profiles(map[string]any{
			"bad": map[string]any{"executor": "slrum"},
		}))}, []string{"[profiles.bad] in project config p.toml", `invalid executor "slrum": choose from local, slurm, pbs`}},
		{"executor not a string", []config.Loaded{layer("project", "p.toml", profiles(map[string]any{
			"bad": map[string]any{"executor": int64(1)},
		}))}, []string{"[profiles.bad] in project config p.toml", "invalid executor 1"}},
		{"option not a string", []config.Loaded{layer("basedir", "b.toml", profiles(map[string]any{
			"bad": map[string]any{"executor": "slurm", "executor-option": []any{"--x", int64(2)}},
		}))}, []string{"[profiles.bad] in basedir config b.toml", "invalid executor-option", "a list of strings"}},
		{"bad quoting", []config.Loaded{layer("global", "g.toml", profiles(map[string]any{
			"bad": map[string]any{"executor": "slurm", "executor-option": "--x='open"},
		}))}, []string{"[profiles.bad] in global config g.toml", "invalid executor option"}},
		{"invalid name", []config.Loaded{layer("global", "g.toml", profiles(map[string]any{
			"a/b": map[string]any{"executor": "slurm"},
		}))}, []string{"[profiles.a/b] in global config g.toml", `invalid profile name "a/b"`}},
		{"not a table", []config.Loaded{layer("global", "g.toml", profiles(map[string]any{
			"bad": "slurm",
		}))}, []string{"[profiles.bad] in global config g.toml must be a table"}},
		{"profiles not a table", []config.Loaded{layer("global", "g.toml", map[string]any{Section: "gpu"})},
			[]string{"profiles in global config g.toml must be a table"}},
		{"no executor after merge", []config.Loaded{
			layer("global", "g.toml", profiles(map[string]any{"bad": map[string]any{"executor-option": "--x"}})),
			layer("project", "p.toml", profiles(map[string]any{"bad": map[string]any{"executor": nil}})),
		}, []string{`profile "bad" sets no executor`, "global config g.toml, project config p.toml"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Load(test.layers, testExecutors)
			if err == nil {
				t.Fatal("Load succeeded")
			}
			for _, want := range test.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestLookupReportsUnknownProfiles(t *testing.T) {
	empty, err := Load(nil, testExecutors)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := empty.Lookup("large-gpu"); err == nil || !strings.Contains(err.Error(), "no profiles are defined") || !strings.Contains(err.Error(), "[profiles.large-gpu]") {
		t.Fatalf("Lookup without profiles = %v", err)
	}
	set, err := Load([]config.Loaded{layer("global", "g.toml", profiles(map[string]any{
		"b": map[string]any{"executor": "local"},
		"a": map[string]any{"executor": "local"},
	}))}, testExecutors)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := set.Lookup("c"); err == nil || !strings.Contains(err.Error(), `unknown profile "c"; defined profiles: a, b`) {
		t.Fatalf("Lookup(c) = %v", err)
	}
	for _, name := range []string{"", "a\\b", strings.Repeat("x", 65)} {
		if _, err := set.Lookup(name); err == nil {
			t.Errorf("Lookup(%q) succeeded", name)
		}
	}
}
