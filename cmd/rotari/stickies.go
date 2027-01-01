package main

import (
	"fmt"
	"strings"

	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/stickies"
)

// stickyNotes is `rotari stickies`: short notes pinned to Web UI pages. A
// sticky has no place of its own on an attempt, so one put there is on the
// run's page.
var stickyNotes = pageNotes[stickies.Page]{
	command: "stickies", noun: "sticky note", nouns: "sticky notes",
	pages: stickies.Pages,
	page: func(baseDir, page, _ string) ([]stickies.Page, error) {
		notes, err := stickies.Load(baseDir, page)
		if err != nil || len(notes) == 0 {
			return nil, err
		}
		return []stickies.Page{{Page: page, Notes: notes}}, nil
	},
	search: stickies.Search, latestFirst: stickies.LatestFirst, pagesWith: stickies.PagesWith,
	print: printStickyPages,
}

func cmdStickies(args []string) int {
	return stickyNotes.run(args, map[string]func([]string) int{
		"show": cmdStickiesShow, "add": cmdStickiesAdd, "update": cmdStickiesUpdate, "append": cmdStickiesAppend, "remove": cmdStickiesRemove,
	})
}

func printStickyPages(pages []stickies.Page) {
	for index, entry := range pages {
		printPageHeading(index, entry.Page)
		for _, note := range entry.Notes {
			fmt.Printf("[%s] %s  %s  %s\n", note.Color, formatNoteTime(note.UpdatedAt), note.ID, indentedNoteText(note.Text))
		}
	}
}

func cmdStickiesShow(args []string) int {
	return stickyNotes.changeNote(stickyNotes.flags(), args, "show [options] ID", 0, 0, func(target notePage, id, _ string) (pageNoteJSON, string, error) {
		note, err := stickies.Find(target.baseDir, target.page, id)
		return pageNoteJSON{Note: note}, fmt.Sprintf("%s\n[%s] %s  %s\n\n%s", cyan("=== "+target.page+" ==="), note.Color, formatNoteTime(note.UpdatedAt), note.ID, strings.TrimSpace(note.Text)), err
	})
}

// cmdStickiesAdd puts a sticky note on a Web UI page, as `+ New sticky` in the
// Web UI does, without replacing the notes already there.
func cmdStickiesAdd(args []string) int {
	flags := stickyNotes.flags()
	projectName := cliString(flags.FlagSet, "project-name", "")
	notify := cliBool(flags.FlagSet, "notify", false)
	if err := cliParse(flags.FlagSet, args); err != nil {
		return 1
	}
	if flags.NArg() == 0 {
		printError("usage: rotari stickies add [options] TEXT")
		return 1
	}
	target, err := flags.resolvePage(*projectName)
	if err != nil {
		printError(err)
		return 1
	}
	if *notify && *projectName != "" && !state.IsValidPathElement(*projectName) {
		printErrorf("invalid project name %q", *projectName)
		return 1
	}
	note, err := stickies.Add(target.baseDir, target.page, strings.Join(flags.Args(), " "))
	if err != nil {
		printError(err)
		return 1
	}
	if *notify {
		log, err := notificationlog.Default()
		if err == nil {
			err = log.AppendStickyMessage(target.baseDir, *projectName, target.page, note.Text)
		}
		if err != nil {
			printErrorf("sticky note %s was added on page %s, but its inbox notification failed: %v", note.ID, target.page, err)
			return 1
		}
	}
	if *flags.json {
		return printIndentedJSON(pageNoteJSON{BaseDir: target.baseDir, Page: target.page, Note: note, Notified: notify})
	}
	if *notify {
		fmt.Printf("Put sticky note %s on page %s and added an inbox notification.\n", note.ID, target.page)
		return 0
	}
	fmt.Printf("Put sticky note %s on page %s.\n", note.ID, target.page)
	return 0
}

func cmdStickiesUpdate(args []string) int {
	return stickyNotes.changeNote(stickyNotes.flags(), args, "update [options] ID TEXT", 1, -1, func(target notePage, id, text string) (pageNoteJSON, string, error) {
		note, err := stickies.Update(target.baseDir, target.page, id, text)
		return pageNoteJSON{Note: note}, fmt.Sprintf("Updated sticky note %s on page %s.", id, target.page), err
	})
}

func cmdStickiesAppend(args []string) int {
	return stickyNotes.changeNote(stickyNotes.flags(), args, "append [options] ID TEXT", 1, -1, func(target notePage, id, text string) (pageNoteJSON, string, error) {
		note, err := stickies.Append(target.baseDir, target.page, id, text)
		return pageNoteJSON{Note: note}, fmt.Sprintf("Appended to sticky note %s on page %s.", id, target.page), err
	})
}

func cmdStickiesRemove(args []string) int {
	return stickyNotes.changeNote(stickyNotes.flags(), args, "remove [options] ID", 0, 0, func(target notePage, id, _ string) (pageNoteJSON, string, error) {
		note, err := stickies.Remove(target.baseDir, target.page, id)
		return pageNoteJSON{Note: note}, fmt.Sprintf("Removed sticky note %s from page %s.", id, target.page), err
	})
}
