package main

import (
	"errors"
	"flag"
	"fmt"
	"slices"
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

// noteAttachmentFlags are the options that give a note a document, a link, or
// an app.
type noteAttachmentFlags struct {
	flags          *flag.FlagSet
	from, url, app *string
	// command is what follows -- on a command line with --app.
	command []string
}

// noteAttachment is what those options name; at most one field is set beside
// warnings, which say what of a document will not show.
type noteAttachment struct {
	document *notes.Source
	url      *string
	app      *model.NoteApp
	warnings []string
}

// newNoteAttachmentFlags defines the options and takes the app's command off
// args, whose rest is then parsed as any command line.
func newNoteAttachmentFlags(flags *flag.FlagSet, args []string) (noteAttachmentFlags, []string) {
	options := noteAttachmentFlags{flags: flags, from: cliString(flags, "from", ""), url: cliString(flags, "url", ""), app: cliString(flags, "app", "")}
	end := slices.Index(args, "--")
	if end < 0 || !slices.ContainsFunc(args[:end], func(arg string) bool {
		name, _, isOption, _ := cliArgumentOption(arg)
		return isOption && name == "app"
	}) {
		return options, args
	}
	options.command = args[end+1:]
	return options, args[:end]
}

// given reports whether any of the options is.
func (options noteAttachmentFlags) given() bool {
	return cliOptionSet(options.flags, "from") || cliOptionSet(options.flags, "url") || cliOptionSet(options.flags, "app")
}

func (options noteAttachmentFlags) read() (noteAttachment, error) {
	named := ""
	for _, option := range []struct {
		name  string
		value string
	}{{"from", *options.from}, {"url", *options.url}, {"app", *options.app}} {
		if !cliOptionSet(options.flags, option.name) {
			continue
		}
		if named != "" {
			return noteAttachment{}, fmt.Errorf("--%s cannot be combined with --%s", named, option.name)
		}
		if option.value == "" {
			return noteAttachment{}, fmt.Errorf("--%s must not be empty", option.name)
		}
		named = option.name
	}
	switch named {
	case "url":
		return noteAttachment{url: options.url}, nil
	case "app":
		if len(options.command) == 0 {
			return noteAttachment{}, errors.New("--app needs the command that serves the app, after --")
		}
		return noteAttachment{app: &model.NoteApp{Directory: *options.app, Command: options.command}}, nil
	case "from":
		source, err := notes.ReadSource(*options.from)
		if err != nil {
			return noteAttachment{}, fmt.Errorf("--from: %w", err)
		}
		warnings, err := source.Warnings()
		if err != nil {
			return noteAttachment{}, fmt.Errorf("--from: %w", err)
		}
		return noteAttachment{document: source, warnings: warnings}, nil
	}
	return noteAttachment{}, nil
}

// savedNoteWarnings prints what is wrong with what a saved note was given, and
// returns it.
func (attachment noteAttachment) savedNoteWarnings(baseDir string, note model.Note) []string {
	warnings := attachment.warnings
	if attachment.app != nil {
		warnings = notes.AppWarnings(baseDir, note)
	}
	printNoteWarnings(warnings)
	return warnings
}

func printNoteWarnings(warnings []string) {
	for _, warning := range warnings {
		printWarningf("warning: %s", warning)
	}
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
			shown.Document, shown.URL, shown.App = chosen.Document, chosen.URL, chosen.App
		}
		message := fmt.Sprintf("%s\n%s", cyan("=== "+note.Page+" ==="), noteHeading(shown))
		if len(revisions) > 1 {
			message += fmt.Sprintf("  (revision %d of %d)", shown.Revision, len(revisions))
		}
		output := pageNoteJSON{Note: shown, Revisions: revisions}
		parts := []string{message, shown.Title, shown.Text, shown.URL, shown.App.String()}
		if shown.Document.Digest != "" {
			document, err := notes.OpenDocument(target.baseDir, target.page, id, shown.Revision)
			if err != nil {
				return pageNoteJSON{}, "", err
			}
			output.Directory = document.Dir()
			parts = append(parts, shown.Document.String()+"\nDirectory: "+output.Directory)
		}
		parts = slices.DeleteFunc(parts, func(part string) bool { return part == "" })
		return output, strings.Join(parts, "\n\n"), nil
	})
}

func cmdNotesAdd(args []string) int {
	flags := writtenNotes.flags()
	projectName := cliString(flags.FlagSet, "project-name", "")
	title := cliString(flags.FlagSet, "title", "")
	options, args := newNoteAttachmentFlags(flags.FlagSet, args)
	if err := cliParse(flags.FlagSet, args); err != nil {
		return 1
	}
	if flags.NArg() == 0 && !options.given() {
		printError("usage: rotari notes add [options] TEXT, or with --from PATH or --url URL, [TEXT], or --app DIR [TEXT] -- COMMAND [ARG...]")
		return 1
	}
	target, err := flags.resolvePage(*projectName)
	if err != nil {
		printError(err)
		return 1
	}
	draft := notes.Draft{AttemptID: target.attemptID, Title: *title, Text: strings.Join(flags.Args(), " ")}
	attachment, err := options.read()
	if err != nil {
		printError(err)
		return 1
	}
	draft.Document, draft.App = attachment.document, attachment.app
	if attachment.url != nil {
		draft.URL = *attachment.url
	}
	note, err := notes.Add(target.baseDir, target.page, draft, time.Now())
	if err != nil {
		printError(err)
		return 1
	}
	warnings := attachment.savedNoteWarnings(target.baseDir, note)
	if *flags.json {
		return printIndentedJSON(pageNoteJSON{BaseDir: target.baseDir, Page: target.page, Note: note, Warnings: warnings})
	}
	fmt.Printf("Added note %s to %s.\n", note.ID, noteSubject(note))
	return 0
}

func cmdNotesUpdate(args []string) int {
	flags := writtenNotes.flags()
	title := cliString(flags.FlagSet, "title", "")
	options, args := newNoteAttachmentFlags(flags.FlagSet, args)
	return writtenNotes.changeNote(flags, args, "update [--title TITLE] [--from PATH | --url URL | --app DIR] [options] ID [TEXT] [-- COMMAND]", 0, -1, func(target notePage, id, text string) (pageNoteJSON, string, error) {
		var change notes.Change
		if cliOptionSet(flags.FlagSet, "title") {
			change.Title = title
		}
		if flags.NArg() > 1 {
			change.Text = &text
		}
		attachment, err := options.read()
		if err != nil {
			return pageNoteJSON{}, "", err
		}
		change.Document, change.URL, change.App = attachment.document, attachment.url, attachment.app
		note, err := notes.Update(target.baseDir, target.page, id, change, time.Now())
		var warnings []string
		if err == nil {
			warnings = attachment.savedNoteWarnings(target.baseDir, note)
		}
		return pageNoteJSON{Note: note, Warnings: warnings}, fmt.Sprintf("Updated note %s on %s (revision %d).", id, noteSubject(note), note.Revision), err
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
