package state

import (
	"os"
	"path/filepath"
)

// InProjectState reports whether path, absolute and without symbolic links, is in a
// project's directory under some basedir, whose files rotari writes under its own locks:
// BASEDIR/projects/NAME with a queue or metadata file in it.
func InProjectState(path string) bool {
	for dir := filepath.Dir(path); ; dir = filepath.Dir(dir) {
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		if filepath.Base(parent) != "projects" {
			continue
		}
		for _, name := range []string{"meta.json", "queue.json"} {
			if info, err := os.Lstat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() {
				return true
			}
		}
	}
}
