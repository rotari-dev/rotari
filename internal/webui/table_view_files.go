package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/tableview"
)

// The Table viewer makes, moves, renames, and deletes the files of a directory it shows,
// where it may edit them (mayEdit). POST /tableview/api/files names them by their path
// inside the source's directory, so nothing outside it is named. internal/fileops holds
// the rules, as for the terminal's Explorer.

// tableViewFileChange is the body: op is create, mkdir, move, or delete, path what it is
// for, and to, for move alone, the whole new path.
type tableViewFileChange struct {
	Op   string `json:"op"`
	Path string `json:"path"`
	To   string `json:"to"`
}

func (view tableView) serveFileChange(writer http.ResponseWriter, request *http.Request) {
	noStore(writer)
	if !view.mayEdit(request) {
		http.Error(writer, errEditingNotOffered.Error(), http.StatusForbidden)
		return
	}
	// WithControlGuard asks this only of /api/ and /_server/.
	if mediaType, _, err := mime.ParseMediaType(request.Header.Get(headerContentType)); err != nil || mediaType != "application/json" {
		http.Error(writer, "a change to files must be JSON (Content-Type: application/json)", http.StatusUnsupportedMediaType)
		return
	}
	var change tableViewFileChange
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&change); err != nil {
		http.Error(writer, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	source, err := view.resolve(request)
	if err != nil {
		writeArtifactError(writer, err)
		return
	}
	if !source.directory {
		http.Error(writer, source.name+" is a file; its directory's page changes files", http.StatusBadRequest)
		return
	}
	if (change.Op == "move") != (change.To != "") {
		http.Error(writer, "to goes with move, and only with it", http.StatusBadRequest)
		return
	}
	if err := view.changeFile(source, change); err != nil {
		writeTableViewFileError(writer, err)
		return
	}
	tableview.ForgetListings()
	writeWebJSON(writer, map[string]bool{"ok": true})
}

func (view tableView) changeFile(source tableViewSource, change tableViewFileChange) error {
	path, err := tableViewEntryPath(source, change.Path)
	if err != nil {
		return err
	}
	switch change.Op {
	case "create":
		return fileops.CreateFile(path)
	case "mkdir":
		return fileops.Mkdir(path)
	case "move":
		if err := view.keepsState(path); err != nil {
			return err
		}
		to, err := tableViewEntryPath(source, change.To)
		if err != nil {
			return err
		}
		return fileops.Move(path, to)
	case "delete":
		if err := view.keepsState(path); err != nil {
			return err
		}
		return fileops.Remove(path)
	}
	return fmt.Errorf("%w: op must be create, mkdir, move, or delete", fileops.ErrBadName)
}

// tableViewEntryPath is the absolute path of an entry of the source's directory, named by
// its path inside it. Symbolic links that lead to the entry are followed, as opening it
// would, but not one that is the entry: a change is then to the link.
func tableViewEntryPath(source tableViewSource, entry string) (string, error) {
	inside := filepath.FromSlash(entry)
	if checkChild(inside) != nil || inside == "." {
		return "", fmt.Errorf("%w: %q is not a path inside the directory", fileops.ErrBadName, entry)
	}
	named := filepath.Join(source.target.Path, inside)
	dir, err := filepath.EvalSymlinks(filepath.Dir(named))
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, filepath.Base(named))
	if state.IsSavedEnvironmentFile(path) {
		return "", fmt.Errorf("%w: %s is the name of a run's saved environment", errNotServed, entry)
	}
	if state.InProjectState(path) {
		return "", fmt.Errorf("%w: %s is in a project's directory, whose files rotari writes", fileops.ErrNotEditable, entry)
	}
	return path, nil
}

// keepsState refuses to move or delete what holds a basedir or a project.
func (view tableView) keepsState(path string) error {
	holds := state.HoldsProjectState(path)
	if view.baseDirs != nil {
		for _, dir := range view.baseDirs() {
			if real, err := filepath.EvalSymlinks(dir); err == nil {
				dir = real
			}
			holds = holds || dir == path || strings.HasPrefix(dir, path+string(filepath.Separator))
		}
	}
	if holds {
		return fmt.Errorf("%w: %s holds rotari's projects, and moving or deleting it would lose their runs", fileops.ErrNotEditable, filepath.Base(path))
	}
	return nil
}

func writeTableViewFileError(writer http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, fileops.ErrBadName):
		http.Error(writer, err.Error(), http.StatusBadRequest)
	case errors.Is(err, errNotServed):
		http.Error(writer, err.Error(), http.StatusForbidden)
	case errors.Is(err, fs.ErrExist), errors.Is(err, fileops.ErrAlreadyThere):
		http.Error(writer, err.Error(), http.StatusConflict)
	case errors.Is(err, fs.ErrNotExist):
		http.Error(writer, err.Error(), http.StatusNotFound)
	default:
		http.Error(writer, err.Error(), http.StatusUnprocessableEntity)
	}
}
