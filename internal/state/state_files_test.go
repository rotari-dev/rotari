package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInProjectState(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"base/projects/p/queue.json", "base/projects/p/runs/r/run.json", "work/projects/mine/train.py", "base/config.toml"} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]bool{
		"base/projects/p/queue.json":      true,
		"base/projects/p/runs/r/run.json": true,
		"work/projects/mine/train.py":     false,
		"base/config.toml":                false,
	} {
		if got := InProjectState(filepath.Join(root, path)); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}

func TestHoldsProjectState(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"base/projects/p/queue.json", "work/projects/mine/train.py", "base/notes/a.txt"} {
		full := filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]bool{
		"base": true, "base/projects": true, "base/projects/p": true,
		"base/notes": false, "base/notes/a.txt": false, "work": false, "work/projects": false, "work/projects/mine": false, "gone": false,
	} {
		if got := HoldsProjectState(filepath.Join(root, path)); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}
