package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/stickies"
)

// cmdStickies lists the sticky notes on Web UI pages (`list`), puts one on a
// page (`add`), or adds a line to one (`append`).
func cmdStickies(args []string) int {
	if len(args) == 0 {
		printError("usage: " + cliUsage("stickies"))
		return 1
	}
	if isHelpArgument(args[0]) {
		printSubcommandHelp("stickies")
		return 1
	}
	switch args[0] {
	case "list":
		return cmdStickiesList(args[1:])
	case "add":
		return cmdStickiesAdd(args[1:])
	case "append":
		return cmdStickiesAppend(args[1:])
	default:
		return printUnknownSubcommand("stickies", args[0])
	}
}

// cmdStickiesList lists the sticky notes users put on Web UI pages, read from
// the basedir the Web UI keeps them in, or with --all-basedirs from every
// known basedir. It never changes them.
func cmdStickiesList(args []string) int {
	// The FlagSet is named after the command, so the flags and their
	// environment variables are the command's.
	fs := flag.NewFlagSet("stickies", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	page := cliString(fs, "page", "")
	search := cliString(fs, "search", "")
	allBaseDirs := cliBool(fs, "all-basedirs", false)
	jsonOutput := cliBool(fs, "json", false)
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	if fs.NArg() != 0 {
		printError("usage: rotari stickies list [options]")
		return 1
	}
	if cliOptionSet(fs, "page") && *page == "" {
		printError("--page must not be empty; the home page is /")
		return 1
	}
	if cliOptionSet(fs, "search") {
		if _, err := stickies.Search(nil, *search); err != nil {
			printError("--search: " + err.Error())
			return 1
		}
	}
	// filter keeps the pages and notes the options ask for and orders them as
	// listed: most recently updated first.
	filter := func(pages []stickies.Page) ([]stickies.Page, error) {
		if cliOptionSet(fs, "page") {
			filtered := pages[:0]
			for _, entry := range pages {
				if entry.Page == *page {
					filtered = append(filtered, entry)
				}
			}
			pages = filtered
		}
		if cliOptionSet(fs, "search") {
			found, err := stickies.Search(pages, *search)
			if err != nil {
				return nil, err
			}
			pages = found
		}
		return stickies.LatestFirst(pages), nil
	}
	if *allBaseDirs {
		if cliOptionSet(fs, "basedir") {
			printError("--all-basedirs cannot be combined with --basedir")
			return 1
		}
		return listStickiesOfAllBaseDirs(filter, *jsonOutput)
	}
	baseDir, _, err := state.ResolveBaseDir(*basedir)
	if err != nil {
		printError(err)
		return 1
	}
	pages, err := stickies.Pages(baseDir)
	if err == nil {
		pages, err = filter(pages)
	}
	if err != nil {
		printError(err)
		return 1
	}
	if *jsonOutput {
		encoded, err := json.MarshalIndent(map[string]any{"basedir": baseDir, "pages": pages}, "", "  ")
		if err != nil {
			printError(err)
			return 1
		}
		fmt.Println(string(encoded))
		return 0
	}
	if len(pages) == 0 {
		fmt.Println("No sticky notes found.")
		return 0
	}
	printStickyPages(pages)
	return 0
}

// stickyBaseDirJSON is one basedir in `rotari stickies list --all-basedirs
// --json`; Error says why its notes could not be read.
type stickyBaseDirJSON struct {
	BaseDir string          `json:"basedir"`
	Pages   []stickies.Page `json:"pages"`
	Error   string          `json:"error,omitempty"`
}

// listStickiesOfAllBaseDirs lists the notes of every known basedir, as the
// Web UI's Stickies menu does: the registered ones and the default one.
// Registered basedirs that are gone are warned about and left out; one whose
// notes cannot be read is reported, the others are still listed, and the
// command fails.
func listStickiesOfAllBaseDirs(filter func([]stickies.Page) ([]stickies.Page, error), jsonOutput bool) int {
	baseDirs, missing, err := jobsBaseDirs("", configString("masterdir", ""))
	if err != nil {
		printError(err)
		return 1
	}
	warnMissingBaseDirs(missing)
	listed := make([]stickyBaseDirJSON, 0, len(baseDirs))
	failed := false
	for _, baseDir := range baseDirs {
		entry := stickyBaseDirJSON{BaseDir: baseDir, Pages: []stickies.Page{}}
		pages, err := stickies.Pages(baseDir)
		if err == nil {
			pages, err = filter(pages)
		}
		if err != nil {
			printErrorf("cannot read the sticky notes of %s: %v", baseDir, err)
			entry.Error = err.Error()
			failed = true
		} else if len(pages) > 0 {
			entry.Pages = pages
		}
		listed = append(listed, entry)
	}
	exitCode := 0
	if failed {
		exitCode = 1
	}
	if jsonOutput {
		encoded, err := json.MarshalIndent(map[string]any{"basedirs": listed}, "", "  ")
		if err != nil {
			printError(err)
			return 1
		}
		fmt.Println(string(encoded))
		return exitCode
	}
	printed := false
	for _, entry := range listed {
		if len(entry.Pages) == 0 {
			continue
		}
		if printed {
			fmt.Println()
		}
		printed = true
		fmt.Printf("%s\n", cyan("### "+entry.BaseDir))
		printStickyPages(entry.Pages)
	}
	if !printed {
		fmt.Println("No sticky notes found.")
	}
	return exitCode
}

func printStickyPages(pages []stickies.Page) {
	for index, entry := range pages {
		if index > 0 {
			fmt.Println()
		}
		fmt.Printf("%s\n", cyan("=== "+entry.Page+" ==="))
		for _, note := range entry.Notes {
			text := strings.TrimSpace(note.Text)
			if text == "" {
				text = "(empty)"
			}
			fmt.Printf("[%s] %s  %s  %s\n", note.Color, formatStickyTime(note.UpdatedAt), note.ID, strings.ReplaceAll(text, "\n", "\n      "))
		}
	}
}

func formatStickyTime(value string) string {
	updated, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "-"
	}
	return updated.Local().Format("2006-01-02 15:04")
}

// cmdStickiesAdd puts a sticky note on a Web UI page, as `+ New sticky` in the
// Web UI does, without replacing the notes already there.
func cmdStickiesAdd(args []string) int {
	fs := flag.NewFlagSet("stickies", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	projectName := cliString(fs, "project-name", "")
	page := cliString(fs, "page", "")
	notify := cliBool(fs, "notify", false)
	jsonOutput := cliBool(fs, "json", false)
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	if fs.NArg() == 0 {
		printError("usage: rotari stickies add [options] TEXT")
		return 1
	}
	if !cliOptionSet(fs, "page") {
		// Only a project name the user gave (-p, ROTARI_PROJECT_NAME, or a
		// config) picks the page; a basedir's only project is not guessed.
		switch {
		case *projectName == "":
			*page = "/"
		case !state.IsValidPathElement(*projectName):
			printErrorf("invalid project name %q", *projectName)
			return 1
		default:
			*page = "project/" + *projectName
		}
	} else if *page == "" {
		printError("--page must not be empty; the home page is /")
		return 1
	}
	baseDir, _, err := state.ResolveBaseDir(*basedir)
	if err != nil {
		printError(err)
		return 1
	}
	if *notify && *projectName != "" && !state.IsValidPathElement(*projectName) {
		printErrorf("invalid project name %q", *projectName)
		return 1
	}
	note, err := stickies.Add(baseDir, *page, strings.Join(fs.Args(), " "))
	if err != nil {
		printError(err)
		return 1
	}
	if *notify {
		log, err := notificationlog.Default()
		if err != nil {
			printErrorf("sticky note %s was added on page %s, but its inbox notification failed: %v", note.ID, *page, err)
			return 1
		}
		if err := log.AppendStickyMessage(baseDir, *projectName, *page, note.Text); err != nil {
			printErrorf("sticky note %s was added on page %s, but its inbox notification failed: %v", note.ID, *page, err)
			return 1
		}
	}
	if *jsonOutput {
		return printStickyJSON(stickyChangeJSON{BaseDir: baseDir, Page: *page, Note: note, Notified: notify})
	}
	if *notify {
		fmt.Printf("Put sticky note %s on page %s and added an inbox notification.\n", note.ID, *page)
		return 0
	}
	fmt.Printf("Put sticky note %s on page %s.\n", note.ID, *page)
	return 0
}

// stickyChangeJSON is the output of `rotari stickies add --json` and
// `rotari stickies append --json`: the note as saved and where it is.
// Notified is set only by add, when --notify also added the inbox entry.
type stickyChangeJSON struct {
	BaseDir  string        `json:"basedir"`
	Page     string        `json:"page"`
	Note     stickies.Note `json:"note"`
	Notified *bool         `json:"notified,omitempty"`
}

func printStickyJSON(output stickyChangeJSON) int {
	encoded, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		printError(err)
		return 1
	}
	fmt.Println(string(encoded))
	return 0
}

// cmdStickiesAppend adds TEXT on a new line to the sticky note with ID, found
// on whichever page of the basedir holds it, or on --page.
func cmdStickiesAppend(args []string) int {
	fs := flag.NewFlagSet("stickies", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	page := cliString(fs, "page", "")
	jsonOutput := cliBool(fs, "json", false)
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	if fs.NArg() < 2 {
		printError("usage: rotari stickies append [options] ID TEXT")
		return 1
	}
	if cliOptionSet(fs, "page") && *page == "" {
		printError("--page must not be empty; the home page is /")
		return 1
	}
	baseDir, _, err := state.ResolveBaseDir(*basedir)
	if err != nil {
		printError(err)
		return 1
	}
	id := fs.Arg(0)
	if !cliOptionSet(fs, "page") {
		pages, err := stickies.PagesWith(baseDir, id)
		if err != nil {
			printError(err)
			return 1
		}
		switch len(pages) {
		case 0:
			printErrorf("no sticky note %s in %s; 'rotari stickies list' shows the notes and their IDs", id, baseDir)
			return 1
		case 1:
			*page = pages[0]
		default:
			printErrorf("sticky note %s is on more than one page (%s); choose one with --page", id, strings.Join(pages, ", "))
			return 1
		}
	}
	note, err := stickies.Append(baseDir, *page, id, strings.Join(fs.Args()[1:], " "))
	if err != nil {
		printError(err)
		return 1
	}
	if *jsonOutput {
		return printStickyJSON(stickyChangeJSON{BaseDir: baseDir, Page: *page, Note: note})
	}
	fmt.Printf("Appended to sticky note %s on page %s.\n", id, *page)
	return 0
}
