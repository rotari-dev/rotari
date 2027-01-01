package webui

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/tableview"
)

// The Table viewer edits a text file it shows where the terminal is offered, on a
// connection the terminal accepts: someone who could write the file from a shell. GET
// /tableview/api/edit reads the file ref and base name, as /api/text does, and PUT saves
// it over the contents that were read. What may be written, and what stays, is
// internal/fileops's.

//go:embed assets/table_view_editor.js
var tableViewEditorJS string

//go:embed assets/table_view_files.js
var tableViewFilesJS string

//go:embed assets/vendor/codemirror.min.js
var codeMirrorJS string

//go:embed assets/vendor/codemirror-license.txt
var codeMirrorLicense string

// tableViewEditingSlot is an attribute of the page's body, filled when the page may edit.
const tableViewEditingSlot = " __ROTARI_EDITING__"

// maxTableViewEditBody holds the largest text, each byte of which JSON may escape as six.
const maxTableViewEditBody = 6*fileops.MaxEditBytes + 4096

var errEditingNotOffered = errors.New("editing a file needs the terminal, over HTTPS or a direct connection to localhost; restart with `rotari web --allow-terminal`")

var codeMirrorTag = sync.OnceValue(func() string {
	sum := sha256.Sum256([]byte(codeMirrorJS))
	return `"` + hex.EncodeToString(sum[:16]) + `"`
})

// serveCodeMirror serves the editor's library, which is large enough that a browser should
// ask whether it changed rather than read it again.
func serveCodeMirror(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("ETag", codeMirrorTag())
	http.ServeContent(writer, request, "", time.Time{}, strings.NewReader(codeMirrorJS))
}

// tableViewSave is the body of a save: the whole text, and the hash of the contents it
// replaces.
type tableViewSave struct {
	Text *string `json:"text"`
	Hash string  `json:"hash"`
}

func (view tableView) mayEdit(request *http.Request) bool {
	return view.editable != nil && view.editable(request)
}

func (view tableView) serveEdit(writer http.ResponseWriter, request *http.Request) {
	noStore(writer)
	if !view.mayEdit(request) {
		http.Error(writer, errEditingNotOffered.Error(), http.StatusForbidden)
		return
	}
	source, err := view.resolve(request)
	if err != nil {
		writeArtifactError(writer, err)
		return
	}
	query := request.URL.Query()
	path, err := tableViewEditPath(source, query.Get("base"), query.Get("ref"))
	if err != nil {
		writeTableViewEditError(writer, err)
		return
	}
	if request.Method == http.MethodGet {
		text, err := fileops.ReadEdit(path)
		if err != nil {
			writeTableViewEditError(writer, err)
			return
		}
		writeWebJSON(writer, text)
		return
	}
	// WithControlGuard asks this only of /api/ and /_server/.
	if mediaType, _, err := mime.ParseMediaType(request.Header.Get(headerContentType)); err != nil || mediaType != "application/json" {
		http.Error(writer, "a save must be JSON (Content-Type: application/json)", http.StatusUnsupportedMediaType)
		return
	}
	var save tableViewSave
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, maxTableViewEditBody))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&save); err != nil {
		http.Error(writer, "invalid save: "+err.Error(), http.StatusBadRequest)
		return
	}
	if save.Text == nil || save.Hash == "" {
		http.Error(writer, "a save needs text and hash", http.StatusBadRequest)
		return
	}
	hash, err := fileops.SaveEdit(path, *save.Text, save.Hash)
	if err != nil {
		writeTableViewEditError(writer, err)
		return
	}
	// The file's size and time have changed.
	tableview.ForgetListings()
	writeWebJSON(writer, map[string]string{"hash": hash})
}

// tableViewEditPath is the file ref names, with symbolic links followed, so that a save
// replaces what a link leads to and not the link. mayEdit is for someone who may follow
// links out of the roots (followsLinks).
func tableViewEditPath(source tableViewSource, base, ref string) (string, error) {
	named, err := source.target.ResolvePath(source.directory, base, ref)
	if err != nil {
		return "", err
	}
	path, err := filepath.EvalSymlinks(named)
	if err != nil {
		return "", err
	}
	if state.IsSavedEnvironmentFile(named) || state.IsSavedEnvironmentFile(path) {
		return "", fmt.Errorf("%w: %s holds the values of a run's environment", errNotServed, ref)
	}
	if state.InProjectState(path) {
		return "", fmt.Errorf("%w: %s is in a project's directory, whose files rotari writes", fileops.ErrNotEditable, ref)
	}
	return path, nil
}

func writeTableViewEditError(writer http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, fileops.ErrChanged):
		http.Error(writer, err.Error(), http.StatusConflict)
	case errors.Is(err, fs.ErrNotExist):
		http.Error(writer, "the file no longer exists", http.StatusNotFound)
	case errors.Is(err, fileops.ErrNotEditable), errors.Is(err, fileops.ErrNotRegular):
		http.Error(writer, err.Error(), http.StatusUnprocessableEntity)
	default:
		writeArtifactError(writer, err)
	}
}
