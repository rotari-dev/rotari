package state

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/rotari-dev/rotari/internal/model"
)

func ContextPath(runDir string) string {
	return filepath.Join(runDir, "context.json")
}

func LoadContext(store Store, runDir string) (model.RunContext, error) {
	var context model.RunContext
	if err := store.ReadJSON(ContextPath(runDir), &context); err != nil {
		return model.RunContext{}, err
	}
	return context, nil
}

func SaveContext(store Store, runDir string, context model.RunContext) error {
	return store.WriteJSON(ContextPath(runDir), context)
}

// RunNotify is the Notify of the context runID of a project recorded, "" when
// it cannot be read: a notification too many is better than one lost.
func RunNotify(store Store, baseDir, projectName, runID string) string {
	paths, err := ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		return ""
	}
	runDir, err := SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return ""
	}
	context, err := LoadContext(store, runDir)
	if err != nil {
		return ""
	}
	return context.Notify
}

// LoadRecordedContext is LoadContext, the zero context when the run in
// runDir recorded none.
func LoadRecordedContext(store Store, runDir string) (model.RunContext, error) {
	context, err := LoadContext(store, runDir)
	if errors.Is(err, os.ErrNotExist) {
		return model.RunContext{}, nil
	}
	return context, err
}
