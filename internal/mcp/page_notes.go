package mcp

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notes"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/pagekey"
	"github.com/rotari-dev/rotari/internal/report"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/stickies"
)

// The agent profile's tools for notes (rotari_notes_*) and sticky notes
// (rotari_stickies_*) take the same inputs and answer in the same shapes, as
// rotari notes and rotari stickies do.

type PageNotesListInput struct {
	BaseDirRef string `json:"basedir_ref,omitempty" jsonschema:"list only this state directory's notes (basedir_ref from rotari_list_projects); without it, every registered state directory's"`
	Page       string `json:"page,omitempty" jsonschema:"list only this Web UI page's notes: /, project/NAME, project/NAME/run/RUN_ID, or a run ID or attempt ID, which needs no basedir_ref"`
	Search     string `json:"search,omitempty" jsonschema:"list only notes whose text contains every word, ignoring case"`
}

type PageNotesListOutput[N any] struct {
	BaseDirs []PageNotesBaseDir[N] `json:"basedirs"`
	// Unreadable lists state directories whose notes could not be read.
	Unreadable []UnreadableBaseDir `json:"unreadable,omitempty"`
}

type PageNotesBaseDir[N any] struct {
	BaseDirRef  string         `json:"basedir_ref"`
	BaseDirName string         `json:"basedir_name"`
	Pages       []PageNotes[N] `json:"pages"`
}

type PageNotes[N any] struct {
	Page  string `json:"page"`
	Notes []N    `json:"notes"`
}

// StickyNote is a sticky note as the agent sees it: its text, with paths and
// hostnames redacted, and when it was made and last changed.
type StickyNote struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// pageTarget is the page a tool's input names.
type pageTarget struct {
	BaseDirRef string `json:"basedir_ref,omitempty" jsonschema:"basedir_ref of the state directory, from rotari_list_projects; not needed when page is a run ID or attempt ID"`
	Page       string `json:"page,omitempty" jsonschema:"the Web UI page: /, project/NAME, project/NAME/run/RUN_ID, or a run ID or attempt ID (att_...)"`
}

type NotesAddInput struct {
	pageTarget
	Project string `json:"project,omitempty" jsonschema:"put the note on this project's page when page is not given; without both, on /"`
	Title   string `json:"title,omitempty" jsonschema:"the note's title, one line"`
	Text    string `json:"text,omitempty" jsonschema:"the note in Markdown, kept as given (newlines too); at most 4000 characters; needed without files and url"`
	noteAttachment
}

// noteAttachment gives a note a document by its content, since this profile
// neither shows nor takes paths of the host, or a link.
type noteAttachment struct {
	Files []NoteFile `json:"files,omitempty" jsonschema:"a document of text files that the Web UI opens as pages: one file, or several with an index.html or index.md. HTML may hold scripts, but loads nothing from the network"`
	URL   string     `json:"url,omitempty" jsonschema:"an http(s) page elsewhere that the note links to; not with files"`
}

// NoteFile is a file of a note's document.
type NoteFile struct {
	Path string `json:"path" jsonschema:"the file's relative path, such as index.html or runs/one.md; pages link to each other by it"`
	Text string `json:"text" jsonschema:"the file's content"`
}

// source returns the document of files, if there are any, and what of it will
// not show.
func (attachment noteAttachment) source() (*notes.Source, []string, error) {
	if len(attachment.Files) == 0 {
		return nil, nil, nil
	}
	if attachment.URL != "" {
		return nil, nil, errors.New("files cannot be combined with url")
	}
	files := make([]notes.File, len(attachment.Files))
	for index, file := range attachment.Files {
		files[index] = notes.File{Path: file.Path, Text: file.Text}
	}
	source, err := notes.SourceOf(files)
	if err != nil {
		return nil, nil, err
	}
	warnings, err := source.Warnings()
	return source, warnings, err
}

type StickiesAddInput struct {
	pageTarget
	Project string `json:"project,omitempty" jsonschema:"put the note on this project's page when page is not given; without both, on /"`
	Notify  bool   `json:"notify,omitempty" jsonschema:"also put the note in the Web inbox and rotari notifications as an unread message"`
	Text    string `json:"text" jsonschema:"the note, kept as given (newlines too); at most 4000 characters"`
}

// noteID is the note a tool changes. Without page it is looked for on every
// page of the state directory.
type noteID struct {
	pageTarget
	ID string `json:"id" jsonschema:"the note's ID, from the list or add tool"`
}

type NotesUpdateInput struct {
	noteID
	Title *string `json:"title,omitempty" jsonschema:"the new title, or empty to remove it; without it the title stays"`
	Text  *string `json:"text,omitempty" jsonschema:"the new text, replacing the old; without it the text stays"`
	noteAttachment
}

type StickiesUpdateInput struct {
	noteID
	Text string `json:"text" jsonschema:"the new text, replacing the old"`
}

type PageNoteAppendInput struct {
	noteID
	Text string `json:"text" jsonschema:"text to add on a new line; the note may hold at most 4000 characters"`
}

type PageNoteRemoveInput struct {
	noteID
}

// PageNoteOutput is the note as saved, or for remove as it was, and where it
// is.
type PageNoteOutput[N any] struct {
	BaseDirRef string `json:"basedir_ref"`
	Page       string `json:"page"`
	Note       N      `json:"note"`
	Notified   bool   `json:"notified,omitempty"`
	// Warnings says what of a note's document will not show.
	Warnings []string `json:"warnings,omitempty"`
}

func stickyNoteShown(note stickies.Note) StickyNote {
	return StickyNote{ID: note.ID, Text: report.RedactPatterns(note.Text), CreatedAt: note.CreatedAt, UpdatedAt: note.UpdatedAt}
}

func noteShown(note model.Note) model.Note { return notesWithoutPaths([]model.Note{note})[0] }

// locatedPage is a page in a registered state directory.
type locatedPage struct {
	baseDir, page, attemptID string
}

func (located locatedPage) hide(err error) error {
	if err == nil {
		return nil
	}
	return errors.New(hideBaseDir(err.Error(), located.baseDir))
}

func runOfAttempt(attemptID string) (string, error) {
	payload, err := state.DecodeAttemptID(attemptID)
	if err != nil {
		return "", errors.New("page must be a page, a run ID, or an attempt ID (att_...)")
	}
	return payload.RunID, nil
}

func hasRunPage(baseDir, page string) bool {
	_, err := notes.Load(baseDir, page)
	return err == nil
}

// locatePage finds the page an input names. A run ID or an attempt ID finds
// its own state directory, which basedir_ref must then match.
func locatePage(masterDir string, target pageTarget, project string) (locatedPage, error) {
	runID, attemptID := target.Page, ""
	if strings.HasPrefix(target.Page, "att_") {
		attemptID = target.Page
		var err error
		if runID, err = runOfAttempt(attemptID); err != nil {
			return locatedPage{}, err
		}
	}
	if attemptID != "" || resolve.IsRunID(runID) {
		location, _, err := registeredRun(masterDir, runID)
		if err != nil {
			return locatedPage{}, err
		}
		if target.BaseDirRef != "" && target.BaseDirRef != basedirregistry.Ref(location.BaseDir) {
			return locatedPage{}, fmt.Errorf("run %s is not in the state directory basedir_ref names", runID)
		}
		return locatedPage{baseDir: location.BaseDir, page: pagekey.OfRun(location.ProjectName, runID), attemptID: attemptID}, nil
	}
	if target.BaseDirRef == "" {
		return locatedPage{}, errors.New("basedir_ref is required unless page is a run ID or attempt ID")
	}
	baseDir, err := basedirregistry.Find(masterDir, target.BaseDirRef)
	if err != nil {
		return locatedPage{}, err
	}
	page := target.Page
	if page == "" {
		if page, err = pagekey.Of(project); err != nil {
			return locatedPage{}, err
		}
	}
	return locatedPage{baseDir: baseDir, page: page}, nil
}

// pageNotesKind is what tells notes and sticky notes apart in these tools.
type pageNotesKind[N any] struct {
	noun, listTool string
	// pages reads every page with notes, or only page when it is not empty,
	// narrowed by search, the last updated first.
	pages     func(located locatedPage, search string) ([]PageNotes[N], error)
	checkText func(search string) error
	pagesWith func(baseDir, id string) ([]string, error)
}

var stickyKind = pageNotesKind[StickyNote]{
	noun: "sticky note", listTool: "rotari_stickies_list",
	pages: func(located locatedPage, search string) ([]PageNotes[StickyNote], error) {
		pages, err := stickies.Pages(located.baseDir)
		if err != nil {
			return nil, err
		}
		if search != "" {
			if pages, err = stickies.Search(pages, search); err != nil {
				return nil, err
			}
		}
		shown := []PageNotes[StickyNote]{}
		for _, entry := range stickies.LatestFirst(pages) {
			if located.page != "" && entry.Page != located.page {
				continue
			}
			page := PageNotes[StickyNote]{Page: entry.Page}
			for _, note := range entry.Notes {
				page.Notes = append(page.Notes, stickyNoteShown(note))
			}
			shown = append(shown, page)
		}
		return shown, nil
	},
	checkText: func(search string) error { _, err := stickies.Search(nil, search); return err },
	pagesWith: stickies.PagesWith,
}

var noteKind = pageNotesKind[model.Note]{
	noun: "note", listTool: "rotari_notes_list",
	pages: func(located locatedPage, search string) ([]PageNotes[model.Note], error) {
		var pages []notes.Page
		var err error
		if located.page != "" {
			var loaded []model.Note
			loaded, err = notes.Load(located.baseDir, located.page)
			pages = []notes.Page{{Page: located.page, Notes: loaded}}
		} else {
			pages, err = notes.Pages(located.baseDir)
		}
		if err == nil && search != "" {
			pages, err = notes.Search(pages, search)
		}
		if err != nil {
			return nil, err
		}
		shown := []PageNotes[model.Note]{}
		for _, entry := range notes.LatestFirst(pages) {
			page := PageNotes[model.Note]{Page: entry.Page}
			for _, note := range entry.Notes {
				if located.attemptID == "" || note.AttemptID == located.attemptID {
					page.Notes = append(page.Notes, noteShown(note))
				}
			}
			if len(page.Notes) > 0 {
				shown = append(shown, page)
			}
		}
		return shown, nil
	},
	checkText: func(search string) error { _, err := notes.Search(nil, search); return err },
	pagesWith: notes.PagesWith,
}

// list lists the notes of the page's state directory when one is named, or
// of every registered one.
func (kind pageNotesKind[N]) list(masterDir string, input PageNotesListInput) (PageNotesListOutput[N], error) {
	output := PageNotesListOutput[N]{BaseDirs: []PageNotesBaseDir[N]{}}
	if input.Search != "" {
		if err := kind.checkText(input.Search); err != nil {
			return output, fmt.Errorf("search: %w", err)
		}
	}
	var located []locatedPage
	if input.BaseDirRef != "" || resolve.IsRunID(input.Page) || strings.HasPrefix(input.Page, "att_") {
		found, err := locatePage(masterDir, pageTarget{BaseDirRef: input.BaseDirRef, Page: input.Page}, "")
		if err != nil {
			return output, err
		}
		if input.Page == "" {
			found.page = ""
		}
		located = append(located, found)
	} else {
		baseDirs, _, err := basedirregistry.Discover(masterDir)
		if err != nil {
			return output, err
		}
		_, _, runPage := pagekey.Run(input.Page)
		for _, baseDir := range baseDirs {
			// A run's page is in one state directory, which is looked for
			// among them; in the others the run does not exist.
			if runPage && !hasRunPage(baseDir, input.Page) {
				continue
			}
			located = append(located, locatedPage{baseDir: baseDir, page: input.Page})
		}
	}
	for _, place := range located {
		pages, err := kind.pages(place, input.Search)
		ref, name := basedirregistry.Ref(place.baseDir), filepath.Base(place.baseDir)
		if err != nil {
			output.Unreadable = append(output.Unreadable, UnreadableBaseDir{BaseDirRef: ref, BaseDirName: name, Error: place.hide(err).Error()})
			continue
		}
		output.BaseDirs = append(output.BaseDirs, PageNotesBaseDir[N]{BaseDirRef: ref, BaseDirName: name, Pages: pages})
	}
	return output, nil
}

// change finds the note an input names and has act change it.
func (kind pageNotesKind[N]) change(masterDir string, input noteID, act func(locatedPage) (N, error)) (PageNoteOutput[N], error) {
	if input.ID == "" {
		return PageNoteOutput[N]{}, fmt.Errorf("id is required; %s shows the notes and their IDs", kind.listTool)
	}
	located, err := locatePage(masterDir, input.pageTarget, "")
	if err != nil {
		return PageNoteOutput[N]{}, err
	}
	if input.Page == "" {
		pages, err := kind.pagesWith(located.baseDir, input.ID)
		if err != nil {
			return PageNoteOutput[N]{}, located.hide(err)
		}
		switch len(pages) {
		case 0:
			return PageNoteOutput[N]{}, fmt.Errorf("no %s %s in this state directory; %s shows the notes and their IDs", kind.noun, input.ID, kind.listTool)
		case 1:
			located.page = pages[0]
		default:
			return PageNoteOutput[N]{}, fmt.Errorf("%s %s is on more than one page (%s); choose one with page", kind.noun, input.ID, strings.Join(pages, ", "))
		}
	}
	note, err := act(located)
	if err != nil {
		return PageNoteOutput[N]{}, located.hide(err)
	}
	return PageNoteOutput[N]{BaseDirRef: basedirregistry.Ref(located.baseDir), Page: located.page, Note: note}, nil
}

func addNote(masterDir string, input NotesAddInput) (PageNoteOutput[model.Note], error) {
	located, err := locatePage(masterDir, input.pageTarget, input.Project)
	if err != nil {
		return PageNoteOutput[model.Note]{}, err
	}
	source, warnings, err := input.source()
	if err != nil {
		return PageNoteOutput[model.Note]{}, err
	}
	note, err := notes.Add(located.baseDir, located.page, notes.Draft{AttemptID: located.attemptID, Title: input.Title, Text: input.Text, Document: source, URL: input.URL}, time.Now())
	if err != nil {
		return PageNoteOutput[model.Note]{}, located.hide(err)
	}
	return PageNoteOutput[model.Note]{BaseDirRef: basedirregistry.Ref(located.baseDir), Page: located.page, Note: noteShown(note), Warnings: warnings}, nil
}

func addSticky(masterDir string, input StickiesAddInput) (PageNoteOutput[StickyNote], error) {
	if input.Project != "" {
		// Checked even beside page, since an inbox message names it.
		if _, err := pagekey.Of(input.Project); err != nil {
			return PageNoteOutput[StickyNote]{}, err
		}
	}
	located, err := locatePage(masterDir, input.pageTarget, input.Project)
	if err != nil {
		return PageNoteOutput[StickyNote]{}, err
	}
	note, err := stickies.Add(located.baseDir, located.page, input.Text)
	if err != nil {
		return PageNoteOutput[StickyNote]{}, located.hide(err)
	}
	output := PageNoteOutput[StickyNote]{BaseDirRef: basedirregistry.Ref(located.baseDir), Page: located.page, Note: stickyNoteShown(note)}
	if input.Notify {
		log, err := notificationlog.Default()
		if err == nil {
			err = log.AppendStickyMessage(located.baseDir, input.Project, located.page, note.Text)
		}
		if err != nil {
			return output, fmt.Errorf("sticky note %s was added on page %s, but its inbox notification failed: %w", note.ID, located.page, located.hide(err))
		}
		output.Notified = true
	}
	return output, nil
}

// addPageNoteTools registers the notes and sticky-note tools.
func addPageNoteTools(server *mcpsdk.Server, masterDir string) {
	readOnly := &mcpsdk.ToolAnnotations{ReadOnlyHint: true}
	additive := &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(false)}
	destructive := &mcpsdk.ToolAnnotations{DestructiveHint: boolPointer(true)}
	tool := func(name, description string, annotations *mcpsdk.ToolAnnotations) *mcpsdk.Tool {
		return &mcpsdk.Tool{Name: name, Description: description, Annotations: annotations}
	}

	addTool(server, masterDir, tool("rotari_notes_list", "List the notes on Web UI pages, runs, and job attempts, as rotari notes list does: every registered state directory's, one's (basedir_ref), or one page's or run's (page), most recently updated first, with their IDs. Paths and hostnames in the text are redacted. Changes nothing.", readOnly),
		func(_ context.Context, input PageNotesListInput) (PageNotesListOutput[model.Note], error) {
			return noteKind.list(masterDir, input)
		})
	addTool(server, masterDir, tool("rotari_notes_add", "Add a note to a Web UI page, a run, or one job attempt, as rotari notes add does: what a result showed, or why a run was made, in Markdown, or pages of results (files) that the user opens in the Web UI. Notes change no result or project revision, so there is no preview; rotari_run_summary and rotari_compare_runs return a run's. Returns the note with its ID. If the outcome is unknown, check rotari_notes_list before calling again, or the note is added twice.", additive),
		func(_ context.Context, input NotesAddInput) (PageNoteOutput[model.Note], error) {
			return addNote(masterDir, input)
		})
	addTool(server, masterDir, tool("rotari_notes_update", "Replace the text, the title, the document (files), or the link of a note, found by its ID, as rotari notes update does. What it said before is kept as an earlier revision. Listed text has paths redacted, so write the text anew rather than sending it back; rotari_notes_append keeps it.", additive),
		func(_ context.Context, input NotesUpdateInput) (PageNoteOutput[model.Note], error) {
			source, warnings, err := input.source()
			if err != nil {
				return PageNoteOutput[model.Note]{}, err
			}
			change := notes.Change{Title: input.Title, Text: input.Text, Document: source}
			if input.URL != "" {
				change.URL = &input.URL
			}
			output, err := noteKind.change(masterDir, input.noteID, func(at locatedPage) (model.Note, error) {
				note, err := notes.Update(at.baseDir, at.page, input.ID, change, time.Now())
				return noteShown(note), err
			})
			output.Warnings = warnings
			return output, err
		})
	addTool(server, masterDir, tool("rotari_notes_append", "Add text on a new line to a note, found by its ID, as rotari notes append does. If the outcome is unknown, check rotari_notes_list before calling again, or the line is added twice.", additive),
		func(_ context.Context, input PageNoteAppendInput) (PageNoteOutput[model.Note], error) {
			return noteKind.change(masterDir, input.noteID, func(at locatedPage) (model.Note, error) {
				note, err := notes.Append(at.baseDir, at.page, input.ID, input.Text, time.Now())
				return noteShown(note), err
			})
		})
	addTool(server, masterDir, tool("rotari_notes_remove", "Take a note off its page, found by its ID, as rotari notes remove does. Returns the note as it was. Remove a note someone else wrote only when asked to.", destructive),
		func(_ context.Context, input PageNoteRemoveInput) (PageNoteOutput[model.Note], error) {
			return noteKind.change(masterDir, input.noteID, func(at locatedPage) (model.Note, error) {
				note, err := notes.Remove(at.baseDir, at.page, input.ID, time.Now())
				return noteShown(note), err
			})
		})

	addTool(server, masterDir, tool("rotari_stickies_list", "List the sticky notes people and agents left on Web UI pages, as rotari stickies list does: every registered state directory's, one's (basedir_ref), or one page's (page), most recently updated first, with their IDs. Paths and hostnames in the text are redacted. Check it for notes left for you. Changes nothing.", readOnly),
		func(_ context.Context, input PageNotesListInput) (PageNotesListOutput[StickyNote], error) {
			return stickyKind.list(masterDir, input)
		})
	addTool(server, masterDir, tool("rotari_stickies_add", "Put a sticky note on a Web UI page for whoever opens it next, as rotari stickies add does: a question, or what to look at first; project puts it on the project's page. With notify, it also appears in the Web inbox. Returns the note with its ID. If the outcome is unknown, check rotari_stickies_list before calling again, or the note is added twice.", additive),
		func(_ context.Context, input StickiesAddInput) (PageNoteOutput[StickyNote], error) {
			return addSticky(masterDir, input)
		})
	addTool(server, masterDir, tool("rotari_stickies_update", "Replace the text of a sticky note, found by its ID, as rotari stickies update does. The old text is not kept, and listed text has paths redacted, so to follow up on a note use rotari_stickies_append.", destructive),
		func(_ context.Context, input StickiesUpdateInput) (PageNoteOutput[StickyNote], error) {
			return stickyKind.change(masterDir, input.noteID, func(at locatedPage) (StickyNote, error) {
				note, err := stickies.Update(at.baseDir, at.page, input.ID, input.Text)
				return stickyNoteShown(note), err
			})
		})
	addTool(server, masterDir, tool("rotari_stickies_append", "Add text on a new line to an existing sticky note, found by its ID, as rotari stickies append does; use it to follow up on a note rather than adding another. Returns the note as saved. If the outcome is unknown, check rotari_stickies_list before calling again, or the line is added twice.", additive),
		func(_ context.Context, input PageNoteAppendInput) (PageNoteOutput[StickyNote], error) {
			return stickyKind.change(masterDir, input.noteID, func(at locatedPage) (StickyNote, error) {
				note, err := stickies.Append(at.baseDir, at.page, input.ID, input.Text)
				return stickyNoteShown(note), err
			})
		})
	addTool(server, masterDir, tool("rotari_stickies_remove", "Delete a sticky note, found by its ID, as rotari stickies remove does. Returns the note as it was. Remove a note someone else wrote only when asked to.", destructive),
		func(_ context.Context, input PageNoteRemoveInput) (PageNoteOutput[StickyNote], error) {
			return stickyKind.change(masterDir, input.noteID, func(at locatedPage) (StickyNote, error) {
				note, err := stickies.Remove(at.baseDir, at.page, input.ID)
				return stickyNoteShown(note), err
			})
		})
}
