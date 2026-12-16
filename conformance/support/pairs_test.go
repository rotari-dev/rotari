package support

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A command run after the post-invocation snapshot, such as the revision
// check, re-stamps this host's coordinator check once 30 s have passed. The
// stamp records when the host last checked the list, not project state, so
// restoration must not count it.
func TestPairRestoreIgnoresCoordinatorCheckStamp(t *testing.T) {
	root := t.TempDir()
	stamp := filepath.Join(root, "master", "coordinators", "check-0123456789abcdef")
	project := filepath.Join(root, "base", "projects", "demo", "meta.json")
	for path, data := range map[string]string{stamp: "host\n", project: "{}"} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	initial := SavePairTree(t, root)
	current := SavePairTree(t, root)
	later := time.Now().Add(31 * time.Second)
	if err := os.Chtimes(stamp, later, later); err != nil {
		t.Fatal(err)
	}
	initial.Restore(t, root, current)

	// Project state is still restored exactly.
	if err := os.WriteFile(project, []byte(`{"changed":true}`), 0o644); err != nil {
		t.Fatal(err)
	}
	initial.Restore(t, root, SavePairTree(t, root))
	if data, err := os.ReadFile(project); err != nil || string(data) != "{}" {
		t.Fatalf("project meta = %q, %v", data, err)
	}
}
