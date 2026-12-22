package launcher

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/rotari-dev/rotari/internal/trustedfile"
)

// trustedDir returns a directory whose ancestors pass the checks, so each
// test controls the only insecure element.
func trustedDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	probe := filepath.Join(dir, "probe")
	writeFile(t, probe, 0o600)
	file, err := trustedfile.Open(probe)
	if err != nil {
		t.Skipf("the test directory's ancestors are not trusted: %v", err)
	}
	file.Close()
	return dir
}

func writeFile(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte("[launcher]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}
