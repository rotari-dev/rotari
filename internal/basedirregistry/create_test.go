package basedirregistry

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateMakesAndRegistersAnEmptyBasedir(t *testing.T) {
	root := t.TempDir()
	registry := Open(filepath.Join(root, "master"))
	empty := filepath.Join(root, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(root, "existing")
	if err := os.MkdirAll(filepath.Join(existing, "projects", "demo"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		want       Created
	}{
		{"new with parents", filepath.Join(root, "a", "b", "state") + "/", Created{BaseDir: filepath.Join(root, "a", "b", "state"), Made: true, Registered: true}},
		{"empty directory", empty, Created{BaseDir: empty, Made: true, Registered: true}},
		{"unregistered basedir", existing, Created{BaseDir: existing, Registered: true}},
		{"registered basedir", existing, Created{BaseDir: existing}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := registry.Create(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("Create(%q) = %+v, want %+v", tc.path, got, tc.want)
			}
			if info, err := os.Stat(filepath.Join(tc.want.BaseDir, "projects")); err != nil || !info.IsDir() {
				t.Fatalf("no projects directory: %v", err)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(existing, "projects", "demo")); err != nil {
		t.Fatalf("an existing basedir's project was touched: %v", err)
	}
	listed, err := registry.BaseDirs()
	if err != nil || len(listed) != 3 {
		t.Fatalf("BaseDirs() = %v, %v; want the three created", listed, err)
	}

	// A registered basedir whose directory is gone is made again.
	gone := filepath.Join(root, "a", "b", "state")
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	if got, err := registry.Create(gone); err != nil || got != (Created{BaseDir: gone, Made: true}) {
		t.Fatalf("Create of a gone basedir = %+v, %v", got, err)
	}
}

func TestCreateRefusesWhatIsNotABasedir(t *testing.T) {
	root := t.TempDir()
	registry := Open(filepath.Join(root, "master"))
	busy := filepath.Join(root, "src")
	if err := os.MkdirAll(busy, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(busy, "main.go"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, path, want string }{
		{"empty", "", "empty"},
		{"relative", "state", "not absolute"},
		{"control character", filepath.Join(root, "a\x1b[31m"), "control character"},
		{"non-empty directory", busy, "is not empty and is not a basedir"},
		{"file", file, "is not a directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := registry.Create(tc.path); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Create(%q) error = %v, want %q", tc.path, err, tc.want)
			}
		})
	}
	if _, err := os.Stat(filepath.Join(busy, "projects")); !os.IsNotExist(err) {
		t.Fatalf("a refused directory was changed: %v", err)
	}
	if listed, err := registry.BaseDirs(); err != nil || len(listed) != 0 {
		t.Fatalf("refused paths were registered: %v, %v", listed, err)
	}
}
