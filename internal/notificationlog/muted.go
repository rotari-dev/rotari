package notificationlog

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"

	"github.com/rotari-dev/rotari/internal/state"
)

const (
	mutedSchemaVersion = 1
	mutedFileName      = "muted.json"
	mutedLockFileName  = "muted.lock"
)

// Muted holds the notification bells that are off. A basedir or project it
// does not name has its bell on.
type Muted struct {
	SchemaVersion int `json:"schema_version"`
	// BaseDirs are the absolute basedirs whose bell is off, sorted.
	BaseDirs []string `json:"basedirs,omitempty"`
	// Projects maps an absolute basedir to its projects whose own bell is
	// off, sorted.
	Projects map[string][]string `json:"projects,omitempty"`
}

// Bell is one basedir's bell, or one project's when Project is set.
type Bell struct {
	BaseDir string
	Project string
	Off     bool
}

// Mutes reports whether notifications of project under the absolute baseDir
// are off: by the project's bell or by its basedir's. It decides for the
// inbox, desktop notifications, the Webhook, and the notification command
// alike. An empty project, as of a message on a page of no project, has only
// the basedir's bell.
func (muted Muted) Mutes(baseDir, project string) bool {
	baseDir = filepath.Clean(baseDir)
	return slices.Contains(muted.BaseDirs, baseDir) || project != "" && slices.Contains(muted.Projects[baseDir], project)
}

// Unmuted returns the records whose bells are on, in their order.
func (muted Muted) Unmuted(records []Record) []Record {
	kept := make([]Record, 0, len(records))
	for _, record := range records {
		if !muted.Mutes(record.BaseDir, record.Project) {
			kept = append(kept, record)
		}
	}
	return kept
}

// Muted returns the bells that are off.
func (log Log) Muted() (Muted, error) {
	var muted Muted
	err := state.NewStore(state.DirectoryMode(), state.FileMode()).ReadJSON(filepath.Join(log.dir, mutedFileName), &muted)
	if errors.Is(err, os.ErrNotExist) {
		return Muted{SchemaVersion: mutedSchemaVersion}, nil
	}
	if err != nil {
		return Muted{}, fmt.Errorf("read notification bells: %w", err)
	}
	if muted.SchemaVersion != mutedSchemaVersion {
		return Muted{}, fmt.Errorf("read notification bells: unsupported schema version %d", muted.SchemaVersion)
	}
	return muted, nil
}

// SetBells switches the given bells and leaves the others, so that pages
// switching different bells do not undo each other. It returns the bells
// that are then off.
func (log Log) SetBells(bells []Bell) (Muted, error) {
	for _, bell := range bells {
		if !filepath.IsAbs(bell.BaseDir) {
			return Muted{}, fmt.Errorf("notification basedir %q is not absolute", bell.BaseDir)
		}
		if bell.Project != "" && !state.IsValidPathElement(bell.Project) {
			return Muted{}, fmt.Errorf("invalid notification project %q", bell.Project)
		}
	}
	if err := os.MkdirAll(log.dir, state.DirectoryMode()); err != nil {
		return Muted{}, err
	}
	release, err := state.AcquireStateLock(filepath.Join(log.dir, mutedLockFileName))
	if err != nil {
		return Muted{}, fmt.Errorf("lock notification bells: %w", err)
	}
	defer release()
	muted, err := log.Muted()
	if err != nil {
		return Muted{}, err
	}
	projects := maps.Clone(muted.Projects)
	if projects == nil {
		projects = map[string][]string{}
	}
	for _, bell := range bells {
		baseDir := filepath.Clean(bell.BaseDir)
		if bell.Project == "" {
			muted.BaseDirs = switched(muted.BaseDirs, baseDir, bell.Off)
			continue
		}
		projects[baseDir] = switched(projects[baseDir], bell.Project, bell.Off)
		if len(projects[baseDir]) == 0 {
			delete(projects, baseDir)
		}
	}
	muted.Projects = projects
	if err := state.WriteJSON(filepath.Join(log.dir, mutedFileName), muted); err != nil {
		return Muted{}, fmt.Errorf("write notification bells: %w", err)
	}
	return muted, nil
}

// ForgetProject turns a deleted project's bell back on, so that a new project
// of its name is not silent. It writes nothing when the bell is on already.
func (log Log) ForgetProject(baseDir, project string) error {
	baseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return err
	}
	muted, err := log.Muted()
	if err != nil {
		return err
	}
	if !slices.Contains(muted.Projects[baseDir], project) {
		return nil
	}
	_, err = log.SetBells([]Bell{{BaseDir: baseDir, Project: project}})
	return err
}

// switched returns names, sorted, with name in it when off and without it
// otherwise.
func switched(names []string, name string, off bool) []string {
	next := slices.DeleteFunc(slices.Clone(names), func(other string) bool { return other == name })
	if off {
		next = append(next, name)
	}
	slices.Sort(next)
	return next
}
