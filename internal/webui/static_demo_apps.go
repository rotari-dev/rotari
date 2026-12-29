package webui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// staticDemoAppDirectory holds the recorded apps of a static demo.
const staticDemoAppDirectory = "apps"

// staticDemoApp is an app a demo opens on an artifact, where a live server would
// launch it, as the file of --static-demo-apps gives it: Directory is a copy of the
// app that works from a static file server (scripts/demo_tensorboard.py records
// TensorBoard's), and Artifact the file or directory a job lists.
type staticDemoApp struct {
	Name      string `json:"name"`
	Artifact  string `json:"artifact"`
	Directory string `json:"directory"`

	artifact os.FileInfo
	// listed is set when an exported attempt lists the artifact.
	listed bool
}

// staticArtifactApp is a recorded app in the export, by its path from the root.
type staticArtifactApp struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func staticDemoAppPath(index int) string {
	return fmt.Sprintf("%s/%d", staticDemoAppDirectory, index)
}

// readStaticDemoApps reads the apps of --static-demo-apps; path "" has none.
func readStaticDemoApps(path string) ([]*staticDemoApp, error) {
	if path == "" {
		return nil, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("static demo apps: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var apps []*staticDemoApp
	if err := decoder.Decode(&apps); err != nil {
		return nil, fmt.Errorf("static demo apps %s: %w", path, err)
	}
	for index, app := range apps {
		if app == nil || strings.TrimSpace(app.Name) == "" {
			return nil, fmt.Errorf("static demo apps %s: app %d has no name", path, index+1)
		}
		if app.artifact, err = os.Stat(app.Artifact); err != nil {
			return nil, fmt.Errorf("static demo app %q: %w", app.Name, err)
		}
		if _, err := os.Stat(filepath.Join(app.Directory, "index.html")); err != nil {
			return nil, fmt.Errorf("static demo app %q: %w", app.Name, err)
		}
	}
	return apps, nil
}

// checkStaticDemoApps fails for an app whose artifact no exported attempt lists,
// which the demo would have no button for.
func checkStaticDemoApps(apps []*staticDemoApp) error {
	for _, app := range apps {
		if !app.listed {
			return fmt.Errorf("static demo app %q: no exported job lists %s", app.Name, app.Artifact)
		}
	}
	return nil
}
