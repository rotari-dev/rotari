package state

import (
	"os"
	"path/filepath"
)

// InProjectState reports whether path, absolute and without symbolic links, is in a
// project's directory under some basedir, whose files rotari writes under its own locks:
// BASEDIR/projects/NAME with a queue or metadata file in it.
func InProjectState(path string) bool {
	for dir := filepath.Dir(path); filepath.Dir(dir) != dir; dir = filepath.Dir(dir) {
		if isProjectDir(dir) {
			return true
		}
	}
	return false
}

// HoldsProjectState reports whether path, as for InProjectState, is a project's directory,
// the projects directory of a basedir, or a basedir with projects: what cannot be moved or
// removed without taking a project's state along. It looks no deeper than that.
func HoldsProjectState(path string) bool {
	if isProjectDir(path) {
		return true
	}
	for _, projects := range []string{path, filepath.Join(path, "projects")} {
		if filepath.Base(projects) != "projects" {
			continue
		}
		entries, err := os.ReadDir(projects)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if isProjectDir(filepath.Join(projects, entry.Name())) {
				return true
			}
		}
	}
	return false
}

func isProjectDir(dir string) bool {
	if filepath.Base(filepath.Dir(dir)) != "projects" {
		return false
	}
	for _, name := range []string{"meta.json", "queue.json"} {
		if info, err := os.Lstat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}
