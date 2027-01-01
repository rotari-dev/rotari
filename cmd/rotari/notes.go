package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notes"
)

// writtenNotes is `rotari notes`: Markdown notes on Web UI pages, on a run,
// or on one job attempt of it.
var writtenNotes = pageNotes[notes.Page]{
	command: "notes", noun: "note", nouns: "notes",
	pages: notes.Pages,
	page: func(baseDir, page, attemptID string) ([]notes.Page, error) {
		loaded, err := notes.Load(baseDir, page)
		if err != nil {
			return nil, err
		}
		kept := []model.Note{}
		for _, note := range loaded {
			if attemptID == "" || note.AttemptID == attemptID {
				kept = append(kept, note)
			}
		}
		if len(kept) == 0 {
			return nil, nil
		}
		return []notes.Page{{Page: page, Notes: kept}}, nil
	},
	search: notes.Search, latestFirst: notes.LatestFirst, pagesWith: notes.PagesWith,
	print: printNotePages,
}

func cmdNotes(args []string) int {
	return writtenNotes.run(args, map[string]func([]string) int{
		"show": cmdNotesShow, "add": cmdNotesAdd, "update": cmdNotesUpdate, "append": cmdNotesAppend, "remove": cmdNotesRemove,
	})
}

func printNotePages(pages []notes.Page) {
	for index, entry := range pages {
		printPageHeading(index, entry.Page)
		for _, note := range entry.Notes {
			fmt.Printf("%s  %s\n", noteHeading(note), indentedNoteText(note.FullText()))
		}
	}
}

// noteHeading is when a note last changed, its ID, and its attempt.
func noteHeading(note model.Note) string {
	heading := formatNoteTime(note.UpdatedAt) + "  " + note.ID
	if note.AttemptID != "" {
		heading += "  (attempt " + note.AttemptID + ")"
	}
	return heading
}

// noteSubject says where a note is, in the message of a change.
func noteSubject(note model.Note) string {
	if note.AttemptID != "" {
		return fmt.Sprintf("attempt %s (job %s) on page %s", note.AttemptID, note.JobID, note.Page)
	}
	return "page " + note.Page
}

func cmdNotesShow(args []string) int {
	flags := writtenNotes.flags()
	revision := cliInt(flags.FlagSet, "revision", 0)
	return writtenNotes.changeNote(flags, args, "show [options] ID", 0, 0, func(target notePage, id, _ string) (pageNoteJSON, string, error) {
		note, revisions, err := notes.Show(target.baseDir, target.page, id)
		if err != nil {
			return pageNoteJSON{}, "", err
		}
		shown := note
		if cliOptionSet(flags.FlagSet, "revision") {
			if *revision < 1 || *revision > len(revisions) {
				return pageNoteJSON{}, "", fmt.Errorf("note %s has revisions 1 to %d, not %d", id, len(revisions), *revision)
			}
			chosen := revisions[*revision-1]
			shown.Title, shown.Text, shown.UpdatedAt, shown.Revision = chosen.Title, chosen.Text, chosen.At, chosen.Revision
		}
		message := fmt.Sprintf("%s\n%s", cyan("=== "+note.Page+" ==="), noteHeading(shown))
		if len(revisions) > 1 {
			message += fmt.Sprintf("  (revision %d of %d)", shown.Revision, len(revisions))
		}
		if shown.Title != "" {
			message += "\n\n" + shown.Title
		}
		return pageNoteJSON{Note: shown, Revisions: revisions}, message + "\n\n" + shown.Text, nil
	})
}

func cmdNotesAdd(args []string) int {
	flags := writtenNotes.flags()
	projectName := cliString(flags.FlagSet, "project-name", "")
	title := cliString(flags.FlagSet, "title", "")
	if err := cliParse(flags.FlagSet, args); err != nil {
		return 1
	}
	if flags.NArg() == 0 {
		printError("usage: rotari notes add [options] TEXT")
		return 1
	}
	target, err := flags.resolvePage(*projectName)
	if err != nil {
		printError(err)
		return 1
	}
	note, err := notes.Add(target.baseDir, target.page, notes.Draft{
		AttemptID: target.attemptID, Title: *title, Text: strings.Join(flags.Args(), " "),
	}, time.Now())
	if err != nil {
		printError(err)
		return 1
	}
	if *flags.json {
		return printIndentedJSON(pageNoteJSON{BaseDir: target.baseDir, Page: target.page, Note: note})
	}
	fmt.Printf("Added note %s to %s.\n", note.ID, noteSubject(note))
	return 0
}

func cmdNotesUpdate(args []string) int {
	flags := writtenNotes.flags()
	title := cliString(flags.FlagSet, "title", "")
	return writtenNotes.changeNote(flags, args, "update [--title TITLE] [options] ID [TEXT]", 0, -1, func(target notePage, id, text string) (pageNoteJSON, string, error) {
		var change notes.Change
		if cliOptionSet(flags.FlagSet, "title") {
			change.Title = title
		}
		if flags.NArg() > 1 {
			change.Text = &text
		}
		note, err := notes.Update(target.baseDir, target.page, id, change, time.Now())
		return pageNoteJSON{Note: note}, fmt.Sprintf("Updated note %s on %s (revision %d).", id, noteSubject(note), note.Revision), err
	})
}

func cmdNotesAppend(args []string) int {
	return writtenNotes.changeNote(writtenNotes.flags(), args, "append [options] ID TEXT", 1, -1, func(target notePage, id, text string) (pageNoteJSON, string, error) {
		note, err := notes.Append(target.baseDir, target.page, id, text, time.Now())
		return pageNoteJSON{Note: note}, fmt.Sprintf("Appended to note %s on %s (revision %d).", id, noteSubject(note), note.Revision), err
	})
}

func cmdNotesRemove(args []string) int {
	return writtenNotes.changeNote(writtenNotes.flags(), args, "remove [options] ID", 0, 0, func(target notePage, id, _ string) (pageNoteJSON, string, error) {
		note, err := notes.Remove(target.baseDir, target.page, id, time.Now())
		return pageNoteJSON{Note: note}, fmt.Sprintf("Removed note %s from %s.", id, noteSubject(note)), err
	})
}
