package basedirregistry

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"unicode"

	"github.com/rotari-dev/rotari/internal/state"
)

// Created says what Create did with a basedir.
type Created struct {
	// BaseDir is the basedir's absolute, clean path.
	BaseDir string
	// Made is set when Create made the basedir's directories; it is unset
	// for a basedir that was already there.
	Made bool
	// Registered is set when Create added the basedir to the registry; it
	// is unset for one that was registered already.
	Registered bool
}

// Message says what Create did, for a person.
func (created Created) Message() string {
	switch {
	case created.Made:
		return "Created basedir " + created.BaseDir
	case created.Registered:
		return "Registered existing basedir " + created.BaseDir
	default:
		return "Basedir " + created.BaseDir + " already exists and is registered"
	}
}

// Create makes an empty basedir at baseDir, an absolute path, and registers
// it: the directory, with its parents, and its projects directory, but no
// project. A missing or empty directory is made into a basedir. A directory
// that has a projects directory, or is registered already, is an existing
// basedir: Create registers it if it was not and changes nothing else. Any
// other directory, and anything that is not a directory, is an error, so
// that a home directory or a source tree is not made a basedir by a slip.
//
// It is the one way rotari creates a basedir without a project: rotari
// basedirs create, rotari init, and the Web UI all use it.
func (registry Registry) Create(baseDir string) (Created, error) {
	if baseDir == "" {
		return Created{}, errors.New("basedir path is empty")
	}
	for _, r := range baseDir {
		if unicode.IsControl(r) {
			return Created{}, fmt.Errorf("basedir path %s contains a control character", strconv.Quote(baseDir))
		}
	}
	if !filepath.IsAbs(baseDir) {
		return Created{}, fmt.Errorf("basedir path %q is not absolute", baseDir)
	}
	baseDir = filepath.Clean(baseDir)
	result := Created{BaseDir: baseDir}
	registered, err := registry.isRegistered(baseDir)
	if err != nil {
		return result, err
	}
	projectsDir := filepath.Join(baseDir, "projects")
	info, err := os.Stat(baseDir)
	switch {
	case errors.Is(err, os.ErrNotExist):
		result.Made = true
	case err != nil:
		return result, fmt.Errorf("cannot read %s: %w", baseDir, err)
	case !info.IsDir():
		return result, fmt.Errorf("%s exists and is not a directory", baseDir)
	default:
		isBaseDir, err := hasProjectsDir(projectsDir)
		if err != nil {
			return result, err
		}
		if !isBaseDir && !registered {
			entries, err := os.ReadDir(baseDir)
			if err != nil {
				return result, fmt.Errorf("cannot read %s: %w", baseDir, err)
			}
			if len(entries) > 0 {
				return result, fmt.Errorf("%s is not empty and is not a basedir (it has no projects directory); choose a new or empty directory", baseDir)
			}
			result.Made = true
		}
	}
	if result.Made {
		if err := os.MkdirAll(projectsDir, state.DirectoryMode()); err != nil {
			return result, fmt.Errorf("cannot create basedir %s: %w", baseDir, err)
		}
	}
	if !registered {
		if err := registry.Register(baseDir); err != nil {
			if result.Made {
				return result, fmt.Errorf("created %s but could not register it: %w", baseDir, err)
			}
			return result, fmt.Errorf("cannot register %s: %w", baseDir, err)
		}
		result.Registered = true
	}
	return result, nil
}

// isRegistered says whether baseDir, absolute and clean, has a record.
func (registry Registry) isRegistered(baseDir string) (bool, error) {
	var existing record
	err := state.NewStore(state.DirectoryMode(), state.FileMode()).ReadJSON(recordPath(registry.dir, baseDir), &existing)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("cannot read the basedir registry: %w", err)
	}
	if existing.BaseDir != baseDir {
		return false, fmt.Errorf("basedir registry hash collision for %q", baseDir)
	}
	return true, nil
}

func hasProjectsDir(projectsDir string) (bool, error) {
	info, err := os.Stat(projectsDir)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("cannot read %s: %w", projectsDir, err)
	}
	if !info.IsDir() {
		return false, fmt.Errorf("%s is not a directory", projectsDir)
	}
	return true, nil
}
