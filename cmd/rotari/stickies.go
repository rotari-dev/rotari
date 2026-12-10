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

// cmdStickies lists the sticky notes on Web UI pages (`list`) or puts one on a
// page (`add`).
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
	default:
		printErrorf("unknown stickies command: %s", args[0])
		return 1
	}
}

// cmdStickiesList lists the sticky notes users put on Web UI pages, read from
// the basedir the Web UI keeps them in. It never changes them.
func cmdStickiesList(args []string) int {
	// The FlagSet is named after the command, so the flags and their
	// environment variables are the command's.
	fs := flag.NewFlagSet("stickies", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	page := cliString(fs, "page", "")
	search := cliString(fs, "search", "")
	jsonOutput := cliBool(fs, "json", false)
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	if fs.NArg() != 0 {
		printError("usage: rotari stickies list [options]")
		return 1
	}
	baseDir, _, err := state.ResolveBaseDir(*basedir)
	if err != nil {
		printError(err)
		return 1
	}
	pages, err := stickies.Pages(baseDir)
	if err != nil {
		printError(err)
		return 1
	}
	if cliOptionSet(fs, "page") {
		if *page == "" {
			printError("--page must not be empty; the home page is /")
			return 1
		}
		filtered := pages[:0]
		for _, entry := range pages {
			if entry.Page == *page {
				filtered = append(filtered, entry)
			}
		}
		pages = filtered
	}
	if cliOptionSet(fs, "search") {
		pages, err = stickies.Search(pages, *search)
		if err != nil {
			printError("--search: " + err.Error())
			return 1
		}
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
			fmt.Printf("[%s] %s  %s\n", note.Color, formatStickyTime(note.CreatedAt), strings.ReplaceAll(text, "\n", "\n      "))
		}
	}
	return 0
}

func formatStickyTime(value string) string {
	created, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "-"
	}
	return created.Local().Format("2006-01-02 15:04")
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
		fmt.Printf("Put sticky note %s on page %s and added an inbox notification.\n", note.ID, *page)
		return 0
	}
	fmt.Printf("Put sticky note %s on page %s.\n", note.ID, *page)
	return 0
}
