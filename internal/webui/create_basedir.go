package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// webCreateBaseDirRequest is the body of POST /api/create-basedir.
type webCreateBaseDirRequest struct {
	Path string `json:"path"`
}

// handleCreateBaseDir serves POST /api/create-basedir, the sidebar's +: it
// creates an empty basedir through Options.CreateBaseDir, the rule rotari
// basedirs create and rotari init use, and answers its sidebar entry.
func (s site) handleCreateBaseDir(allowControl bool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		if s.CreateBaseDir == nil {
			http.Error(writer, "this server cannot create basedirs", http.StatusNotImplemented)
			return
		}
		var body webCreateBaseDirRequest
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			writeWebError(writer, err)
			return
		}
		path, err := webBaseDirPath(body.Path, os.UserHomeDir)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		created, err := s.CreateBaseDir(path)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		var warnings []string
		if err := s.reloadBaseDirs(); err != nil {
			warnings = append(warnings, "the basedir was created, but the sidebar could not reread the registry: "+err.Error())
		}
		entry := newWebBaseDir(s.mountedID(created.BaseDir), created.BaseDir, false)
		for _, listed := range s.basedirEntries() {
			if listed.Path == created.BaseDir {
				entry = listed
			}
		}
		writeWebJSON(writer, map[string]any{
			"basedir":    entry,
			"made":       created.Made,
			"registered": created.Registered,
			"message":    created.Message(),
			"warnings":   warnings,
		})
	}
}

// webBaseDirPath reads a basedir path typed in the browser as a path on the
// server: absolute, or under the server user's home with a leading ~ or ~/.
// A relative path has no clear base there, and ~user is not supported.
func webBaseDirPath(input string, home func() (string, error)) (string, error) {
	if input == "" {
		return "", errors.New("path is required")
	}
	if input == "~" || strings.HasPrefix(input, "~/") {
		dir, err := home()
		if err != nil {
			return "", fmt.Errorf("cannot expand ~: %w", err)
		}
		return filepath.Join(dir, strings.TrimPrefix(input, "~")), nil
	}
	if strings.HasPrefix(input, "~") {
		return "", fmt.Errorf("path %q: only ~ and ~/ are expanded, to the server user's home", input)
	}
	if !filepath.IsAbs(input) {
		return "", fmt.Errorf("path %q is not absolute; give a path on the server, such as /data/state or ~/state", input)
	}
	return input, nil
}
