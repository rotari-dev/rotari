package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notes"
)

// webPageNotes is the notes of one page, as GET /api/notes?page= answers.
type webPageNotes struct {
	Page  string       `json:"page"`
	Notes []model.Note `json:"notes"`
}

// webPageNote is one note, as GET /api/notes?page=&id= answers with its
// revisions, and a change without them.
type webPageNote struct {
	Page      string               `json:"page"`
	Note      model.Note           `json:"note"`
	Revisions []model.NoteRevision `json:"revisions,omitempty"`
}

// webChangeNote is the body of a change: POST adds a note, PUT replaces what
// it gives of the note with ID, and DELETE removes that note.
type webChangeNote struct {
	Page      string  `json:"page"`
	ID        string  `json:"id"`
	AttemptID string  `json:"attempt_id"`
	Title     *string `json:"title"`
	Text      *string `json:"text"`
}

// handleNotes serves /api/notes. A page's notes are read from one file, and
// every page's, without page, from one of each run, so the Web UI asks for
// those only when the user does.
func (s site) handleNotes(baseDir string, allowControl bool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if request.Method == http.MethodGet {
			answer, err := readNotes(baseDir, request.URL.Query())
			if err != nil {
				writeWebError(writer, err)
				return
			}
			writeWebJSON(writer, answer)
			return
		}
		act, ok := noteChanges[request.Method]
		if !ok {
			writer.Header().Set("Allow", "GET, POST, PUT, DELETE")
			http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var change webChangeNote
		decoder := json.NewDecoder(request.Body)
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&change); err != nil {
			if field, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
				err = fmt.Errorf("unknown field %s: this API changes a note's title and text; a document, a link, or an app is put in a note from the command line, Python, or MCP", field)
			}
			writeWebError(writer, err)
			return
		}
		note, err := act(baseDir, change)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, webPageNote{Page: change.Page, Note: note})
	}
}

func readNotes(baseDir string, query url.Values) (any, error) {
	page := query.Get("page")
	switch {
	case query.Has("id"):
		if query.Has("q") {
			return nil, fmt.Errorf("q cannot be combined with id")
		}
		note, revisions, err := notes.Show(baseDir, page, query.Get("id"))
		return webPageNote{Page: page, Note: note, Revisions: revisions}, err
	case query.Has("page"):
		loaded, err := notes.Load(baseDir, page)
		if err == nil && query.Has("q") {
			var found []notes.Page
			found, err = notes.Search([]notes.Page{{Page: page, Notes: loaded}}, query.Get("q"))
			loaded = []model.Note{}
			if len(found) > 0 {
				loaded = found[0].Notes
			}
		}
		return webPageNotes{Page: page, Notes: loaded}, err
	default:
		pages, err := notes.Pages(baseDir)
		if err == nil && query.Has("q") {
			pages, err = notes.Search(pages, query.Get("q"))
		}
		return map[string][]notes.Page{"pages": notes.LatestFirst(pages)}, err
	}
}

var noteChanges = map[string]func(baseDir string, change webChangeNote) (model.Note, error){
	http.MethodPost: func(baseDir string, change webChangeNote) (model.Note, error) {
		if change.ID != "" {
			return model.Note{}, fmt.Errorf("a new note gets its id from the server; use PUT to change note %s", change.ID)
		}
		draft := notes.Draft{AttemptID: change.AttemptID}
		if change.Title != nil {
			draft.Title = *change.Title
		}
		if change.Text != nil {
			draft.Text = *change.Text
		}
		return notes.Add(baseDir, change.Page, draft, time.Now())
	},
	http.MethodPut: func(baseDir string, change webChangeNote) (model.Note, error) {
		return notes.Update(baseDir, change.Page, change.ID, notes.Change{Title: change.Title, Text: change.Text}, time.Now())
	},
	http.MethodDelete: func(baseDir string, change webChangeNote) (model.Note, error) {
		return notes.Remove(baseDir, change.Page, change.ID, time.Now())
	},
}
