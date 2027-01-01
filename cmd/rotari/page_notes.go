package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/pagekey"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/state"
)

// pageNotes is what `rotari notes` and `rotari stickies` share: both keep
// notes on Web UI pages and have the same subcommands, options, and output
// shapes. P is a page with its notes.
type pageNotes[P any] struct {
	command string
	// noun names one note in messages, and nouns several.
	noun, nouns string
	// pages reads every page that has notes, and page one of them, whose
	// notes it narrows to one attempt's when attemptID is not empty.
	pages func(baseDir string) ([]P, error)
	page  func(baseDir, page, attemptID string) ([]P, error)
	// search and latestFirst are the owning package's.
	search      func(pages []P, query string) ([]P, error)
	latestFirst func(pages []P) []P
	pagesWith   func(baseDir, id string) ([]string, error)
	print       func(pages []P)
}

// run dispatches on the subcommand.
func (shared pageNotes[P]) run(args []string, subcommands map[string]func([]string) int) int {
	if len(args) == 0 {
		printError("usage: " + cliUsage(shared.command))
		return 1
	}
	if isHelpArgument(args[0]) {
		printSubcommandHelp(shared.command)
		return 1
	}
	if args[0] == "list" {
		return shared.list(args[1:])
	}
	if subcommand, ok := subcommands[args[0]]; ok {
		return subcommand(args[1:])
	}
	return printUnknownSubcommand(shared.command, args[0])
}

// pageNotesFlags are the options every subcommand but list takes. The FlagSet
// is named after the command, so the options and their environment variables
// are the command's.
type pageNotesFlags struct {
	*flag.FlagSet
	basedir, page *string
	json          *bool
}

func (shared pageNotes[P]) flags() pageNotesFlags {
	fs := flag.NewFlagSet(shared.command, flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	return pageNotesFlags{
		FlagSet: fs, basedir: cliString(fs, "basedir", ""), page: cliString(fs, "page", ""), json: cliBool(fs, "json", false),
	}
}

// notePage is a page named on the command line.
type notePage struct {
	baseDir, page string
	// attemptID is set when the page was named by an attempt, whose run's
	// page it is.
	attemptID string
}

// resolvePage finds the page --page names: a page key, or the run's page for
// a run ID or an attempt ID, in whichever basedir the run is registered.
// Without --page it is the page of project, or the basedir's root page; only
// a project name the user gave (-p, ROTARI_PROJECT_NAME, or a config) picks
// it, and a basedir's only project is not guessed.
func (flags pageNotesFlags) resolvePage(project string) (notePage, error) {
	page := *flags.page
	if cliOptionSet(flags.FlagSet, "page") {
		if page == "" {
			return notePage{}, fmt.Errorf("--page must not be empty; the home page is /")
		}
		if strings.HasPrefix(page, "att_") {
			baseDir, project, runID, _, err := resolveCLIAttempt(page, *flags.basedir, project, "")
			return notePage{baseDir: baseDir, page: pagekey.OfRun(project, runID), attemptID: page}, err
		}
		if resolve.IsRunID(page) {
			baseDir, project, runID, err := resolveCLIExistingRunID(*flags.basedir, project, page)
			return notePage{baseDir: baseDir, page: pagekey.OfRun(project, runID)}, err
		}
	} else {
		var err error
		if page, err = pagekey.Of(project); err != nil {
			return notePage{}, err
		}
	}
	baseDir, _, err := state.ResolveBaseDir(*flags.basedir)
	return notePage{baseDir: baseDir, page: page}, err
}

// findNote finds the page that holds the note with id: --page's, or the one
// page of the basedir that has it.
func (shared pageNotes[P]) findNote(flags pageNotesFlags, id string) (notePage, error) {
	if cliOptionSet(flags.FlagSet, "page") {
		return flags.resolvePage("")
	}
	baseDir, _, err := state.ResolveBaseDir(*flags.basedir)
	if err != nil {
		return notePage{}, err
	}
	pages, err := shared.pagesWith(baseDir, id)
	if err != nil {
		return notePage{}, err
	}
	switch len(pages) {
	case 0:
		return notePage{}, fmt.Errorf("no %s %s in %s; 'rotari %s list' shows the notes and their IDs", shared.noun, id, baseDir, shared.command)
	case 1:
		return notePage{baseDir: baseDir, page: pages[0]}, nil
	default:
		return notePage{}, fmt.Errorf("%s %s is on more than one page (%s); choose one with --page", shared.noun, id, strings.Join(pages, ", "))
	}
}

// pageNotesBaseDirJSON is one basedir in `list --all-basedirs --json`; Error
// says why its notes could not be read.
type pageNotesBaseDirJSON[P any] struct {
	BaseDir string `json:"basedir"`
	Pages   []P    `json:"pages"`
	Error   string `json:"error,omitempty"`
}

// list prints the notes of every page of the basedir, of --page, or with
// --all-basedirs of every known basedir, the last updated first. It changes
// nothing.
func (shared pageNotes[P]) list(args []string) int {
	flags := shared.flags()
	search := cliString(flags.FlagSet, "search", "")
	allBaseDirs := cliBool(flags.FlagSet, "all-basedirs", false)
	if err := cliParse(flags.FlagSet, args); err != nil {
		return 1
	}
	if flags.NArg() != 0 {
		printErrorf("usage: rotari %s list [options]", shared.command)
		return 1
	}
	if cliOptionSet(flags.FlagSet, "search") {
		if _, err := shared.search(nil, *search); err != nil {
			printError("--search: " + err.Error())
			return 1
		}
	}
	paged := cliOptionSet(flags.FlagSet, "page")
	read := func(target notePage) ([]P, error) {
		var pages []P
		var err error
		if paged {
			pages, err = shared.page(target.baseDir, target.page, target.attemptID)
		} else {
			pages, err = shared.pages(target.baseDir)
		}
		if err == nil && cliOptionSet(flags.FlagSet, "search") {
			pages, err = shared.search(pages, *search)
		}
		if err != nil {
			return nil, err
		}
		return append([]P{}, shared.latestFirst(pages)...), nil
	}
	if *allBaseDirs {
		if cliOptionSet(flags.FlagSet, "basedir") {
			printError("--all-basedirs cannot be combined with --basedir")
			return 1
		}
		if paged && (strings.HasPrefix(*flags.page, "att_") || resolve.IsRunID(*flags.page)) {
			printError("--all-basedirs cannot be combined with a run or attempt ID in --page, which names one state directory")
			return 1
		}
		if paged && *flags.page == "" {
			printError("--page must not be empty; the home page is /")
			return 1
		}
		return shared.listAllBaseDirs(func(baseDir string) ([]P, error) {
			return read(notePage{baseDir: baseDir, page: *flags.page})
		}, *flags.json)
	}
	target, err := flags.resolvePage("")
	var pages []P
	if err == nil {
		pages, err = read(target)
	}
	if err != nil {
		printError(err)
		return 1
	}
	if *flags.json {
		return printIndentedJSON(map[string]any{"basedir": target.baseDir, "pages": pages})
	}
	if len(pages) == 0 {
		fmt.Printf("No %s found.\n", shared.nouns)
		return 0
	}
	shared.print(pages)
	return 0
}

// listAllBaseDirs lists the notes of every known basedir, as the Web UI's
// Stickies menu does: the registered ones and the default one. Registered
// basedirs that are gone are warned about and left out; one whose notes
// cannot be read is reported, the others are still listed, and the command
// fails.
func (shared pageNotes[P]) listAllBaseDirs(read func(baseDir string) ([]P, error), jsonOutput bool) int {
	baseDirs, missing, err := jobsBaseDirs("", configString("masterdir", ""))
	if err != nil {
		printError(err)
		return 1
	}
	warnMissingBaseDirs(missing)
	listed := make([]pageNotesBaseDirJSON[P], 0, len(baseDirs))
	exitCode := 0
	for _, baseDir := range baseDirs {
		entry := pageNotesBaseDirJSON[P]{BaseDir: baseDir}
		if entry.Pages, err = read(baseDir); err != nil {
			printErrorf("cannot read the %s of %s: %v", shared.nouns, baseDir, err)
			entry.Pages, entry.Error = []P{}, err.Error()
			exitCode = 1
		}
		listed = append(listed, entry)
	}
	if jsonOutput {
		if code := printIndentedJSON(map[string]any{"basedirs": listed}); code != 0 {
			return code
		}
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
		shared.print(entry.Pages)
	}
	if !printed {
		fmt.Printf("No %s found.\n", shared.nouns)
	}
	return exitCode
}

// pageNoteJSON is what every subcommand but list prints with --json: the note
// as saved, or for remove as it was, and where it is.
type pageNoteJSON struct {
	BaseDir string `json:"basedir"`
	Page    string `json:"page"`
	Note    any    `json:"note"`
	// Revisions is set by notes show.
	Revisions any `json:"revisions,omitempty"`
	// Directory is where the files of the document that notes show prints are.
	Directory string `json:"directory,omitempty"`
	// Warnings is set by notes add and update: what of a
	// document will not show, or why an app will not start.
	Warnings []string `json:"warnings,omitempty"`
	// Notified is set by stickies add: whether --notify added the inbox entry.
	Notified *bool `json:"notified,omitempty"`
}

func printIndentedJSON(value any) int {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		printError(err)
		return 1
	}
	fmt.Println(string(encoded))
	return 0
}

// changeNote is a subcommand that acts on the note whose ID is the first
// argument: it finds the note, has act change or read it with the words after
// the ID as text, and prints the result. minText is how many such words it
// needs, and maxText -1 takes any number.
func (shared pageNotes[P]) changeNote(flags pageNotesFlags, args []string, usage string, minText, maxText int, act func(target notePage, id, text string) (output pageNoteJSON, message string, err error)) int {
	if err := cliParse(flags.FlagSet, args); err != nil {
		return 1
	}
	if words := flags.NArg() - 1; words < minText || maxText >= 0 && words > maxText {
		printErrorf("usage: rotari %s %s", shared.command, usage)
		return 1
	}
	id := flags.Arg(0)
	target, err := shared.findNote(flags, id)
	if err != nil {
		printError(err)
		return 1
	}
	output, message, err := act(target, id, strings.Join(flags.Args()[1:], " "))
	if err != nil {
		printError(err)
		return 1
	}
	if *flags.json {
		output.BaseDir, output.Page = target.baseDir, target.page
		return printIndentedJSON(output)
	}
	fmt.Println(message)
	return 0
}

func printPageHeading(index int, page string) {
	if index > 0 {
		fmt.Println()
	}
	fmt.Printf("%s\n", cyan("=== "+page+" ==="))
}

// indentedNoteText is a note's text for a list, its further lines indented.
func indentedNoteText(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		text = "(empty)"
	}
	return strings.ReplaceAll(text, "\n", "\n      ")
}

func formatNoteTime(value string) string {
	updated, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return "-"
	}
	return updated.Local().Format("2006-01-02 15:04")
}
