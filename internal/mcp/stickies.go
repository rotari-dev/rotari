package mcp

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/report"
	"github.com/rotari-dev/rotari/internal/stickies"
)

type StickiesListInput struct {
	BaseDirRef string `json:"basedir_ref,omitempty" jsonschema:"list only this state directory's notes (basedir_ref from rotari_list_projects); without it, every registered state directory's"`
	Page       string `json:"page,omitempty" jsonschema:"list only this Web UI page's notes, such as /, project/NAME, or project/NAME/run/RUN_ID"`
	Search     string `json:"search,omitempty" jsonschema:"list only notes whose text contains every word, ignoring case"`
}

type StickiesListOutput struct {
	BaseDirs []StickyBaseDir `json:"basedirs"`
	// Unreadable lists state directories whose notes could not be read.
	Unreadable []UnreadableBaseDir `json:"unreadable,omitempty"`
}

type StickyBaseDir struct {
	BaseDirRef  string       `json:"basedir_ref"`
	BaseDirName string       `json:"basedir_name"`
	Pages       []StickyPage `json:"pages"`
}

type StickyPage struct {
	Page  string       `json:"page"`
	Notes []StickyNote `json:"notes"`
}

// StickyNote is a note as the agent sees it: its text, with paths and
// hostnames redacted, and when it was made and last changed.
type StickyNote struct {
	ID        string `json:"id"`
	Text      string `json:"text"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type StickiesAddInput struct {
	BaseDirRef string `json:"basedir_ref" jsonschema:"basedir_ref of the state directory, from rotari_list_projects"`
	Project    string `json:"project,omitempty" jsonschema:"put the note on this project's page, project/NAME, when page is not given"`
	Page       string `json:"page,omitempty" jsonschema:"the Web UI page to put the note on, such as /, project/NAME, or project/NAME/run/RUN_ID; without it and project, /"`
	Notify     bool   `json:"notify,omitempty" jsonschema:"also put the note in the Web inbox and rotari notifications as an unread message"`
	Text       string `json:"text" jsonschema:"the note, kept as given (newlines too); at most 4000 characters"`
}

type StickiesAppendInput struct {
	BaseDirRef string `json:"basedir_ref" jsonschema:"basedir_ref of the state directory, from rotari_list_projects"`
	ID         string `json:"id" jsonschema:"the note's ID, from rotari_stickies_add or rotari_stickies_list"`
	Page       string `json:"page,omitempty" jsonschema:"look for the note only on this page; needed when the ID is on more than one page"`
	Text       string `json:"text" jsonschema:"text to add on a new line; the note may hold at most 4000 characters"`
}

// StickyChangeOutput is the note as saved and where it is.
type StickyChangeOutput struct {
	BaseDirRef string     `json:"basedir_ref"`
	Page       string     `json:"page"`
	Note       StickyNote `json:"note"`
	Notified   bool       `json:"notified,omitempty"`
}

func stickyNoteShown(note stickies.Note) StickyNote {
	return StickyNote{ID: note.ID, Text: report.RedactPatterns(note.Text), CreatedAt: note.CreatedAt, UpdatedAt: note.UpdatedAt}
}

// listStickies lists the notes of one registered state directory, or of
// every one, as rotari stickies list does, most recently updated first.
func listStickies(masterDir string, input StickiesListInput) (StickiesListOutput, error) {
	if input.Search != "" {
		if _, err := stickies.Search(nil, input.Search); err != nil {
			return StickiesListOutput{}, fmt.Errorf("search: %w", err)
		}
	}
	var baseDirs []string
	if input.BaseDirRef != "" {
		baseDir, err := basedirregistry.Find(masterDir, input.BaseDirRef)
		if err != nil {
			return StickiesListOutput{}, err
		}
		baseDirs = []string{baseDir}
	} else {
		discovered, _, err := basedirregistry.Discover(masterDir)
		if err != nil {
			return StickiesListOutput{}, err
		}
		baseDirs = discovered
	}
	output := StickiesListOutput{BaseDirs: []StickyBaseDir{}}
	for _, baseDir := range baseDirs {
		pages, err := stickies.Pages(baseDir)
		if err == nil && input.Page != "" {
			kept := pages[:0]
			for _, page := range pages {
				if page.Page == input.Page {
					kept = append(kept, page)
				}
			}
			pages = kept
		}
		if err == nil && input.Search != "" {
			pages, err = stickies.Search(pages, input.Search)
		}
		if err != nil {
			output.Unreadable = append(output.Unreadable, UnreadableBaseDir{
				BaseDirRef: basedirregistry.Ref(baseDir), BaseDirName: filepath.Base(baseDir),
				Error: hideBaseDir(err.Error(), baseDir),
			})
			continue
		}
		listed := StickyBaseDir{BaseDirRef: basedirregistry.Ref(baseDir), BaseDirName: filepath.Base(baseDir), Pages: []StickyPage{}}
		for _, page := range stickies.LatestFirst(pages) {
			shown := StickyPage{Page: page.Page, Notes: make([]StickyNote, 0, len(page.Notes))}
			for _, note := range page.Notes {
				shown.Notes = append(shown.Notes, stickyNoteShown(note))
			}
			listed.Pages = append(listed.Pages, shown)
		}
		output.BaseDirs = append(output.BaseDirs, listed)
	}
	return output, nil
}

// addSticky puts a note on a page of a registered state directory, as
// rotari stickies add does.
func addSticky(masterDir string, input StickiesAddInput) (StickyChangeOutput, error) {
	if strings.TrimSpace(input.Text) == "" {
		return StickyChangeOutput{}, errors.New("text must not be empty")
	}
	baseDir, err := basedirregistry.Find(masterDir, input.BaseDirRef)
	if err != nil {
		return StickyChangeOutput{}, err
	}
	page := input.Page
	if page == "" {
		if page, err = stickies.PageOf(input.Project); err != nil {
			return StickyChangeOutput{}, err
		}
	} else if input.Project != "" {
		if _, err := stickies.PageOf(input.Project); err != nil {
			return StickyChangeOutput{}, err
		}
	}
	note, err := stickies.Add(baseDir, page, input.Text)
	if err != nil {
		return StickyChangeOutput{}, errors.New(hideBaseDir(err.Error(), baseDir))
	}
	output := StickyChangeOutput{BaseDirRef: input.BaseDirRef, Page: page, Note: stickyNoteShown(note)}
	if input.Notify {
		log, err := notificationlog.Default()
		if err == nil {
			err = log.AppendStickyMessage(baseDir, input.Project, page, note.Text)
		}
		if err != nil {
			return output, fmt.Errorf("sticky note %s was added on page %s, but its inbox notification failed: %s", note.ID, page, hideBaseDir(err.Error(), baseDir))
		}
		output.Notified = true
	}
	return output, nil
}

// appendSticky adds text on a new line to a note found by its ID, on the
// page given or on whichever page holds it, as rotari stickies append does.
func appendSticky(masterDir string, input StickiesAppendInput) (StickyChangeOutput, error) {
	if input.ID == "" {
		return StickyChangeOutput{}, errors.New("id is required; rotari_stickies_list shows the notes and their IDs")
	}
	if strings.TrimSpace(input.Text) == "" {
		return StickyChangeOutput{}, errors.New("text must not be empty")
	}
	baseDir, err := basedirregistry.Find(masterDir, input.BaseDirRef)
	if err != nil {
		return StickyChangeOutput{}, err
	}
	page := input.Page
	if page == "" {
		pages, err := stickies.PagesWith(baseDir, input.ID)
		if err != nil {
			return StickyChangeOutput{}, errors.New(hideBaseDir(err.Error(), baseDir))
		}
		switch len(pages) {
		case 0:
			return StickyChangeOutput{}, fmt.Errorf("no sticky note %s in this state directory; rotari_stickies_list shows the notes and their IDs", input.ID)
		case 1:
			page = pages[0]
		default:
			return StickyChangeOutput{}, fmt.Errorf("sticky note %s is on more than one page (%s); choose one with page", input.ID, strings.Join(pages, ", "))
		}
	}
	note, err := stickies.Append(baseDir, page, input.ID, input.Text)
	if err != nil {
		return StickyChangeOutput{}, errors.New(hideBaseDir(err.Error(), baseDir))
	}
	return StickyChangeOutput{BaseDirRef: input.BaseDirRef, Page: page, Note: stickyNoteShown(note)}, nil
}
