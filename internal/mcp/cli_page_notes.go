package mcp

import (
	"context"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// The CLI profile's tools for notes (notes_*) and sticky notes (stickies_*)
// run rotari notes and rotari stickies with --json, which holds the IDs that
// the tools that change a note need, so their inputs have no format or
// max_lines.

// pageNotesPlace is where a tool's command runs and which page it names.
type pageNotesPlace struct {
	CWD     string `json:"cwd" jsonschema:"absolute working directory on the MCP server host"`
	BaseDir string `json:"basedir,omitempty" jsonschema:"state directory on the MCP server host"`
	Page    string `json:"page,omitempty" jsonschema:"the Web UI page: /, project/NAME, project/NAME/run/RUN_ID, a run ID, or an attempt ID (att_...)"`
}

type pageNotesListToolInput struct {
	pageNotesPlace
	Search      string `json:"search,omitempty" jsonschema:"list only notes whose text contains every word, ignoring case"`
	AllBaseDirs bool   `json:"all_basedirs,omitempty" jsonschema:"list the notes of every known state directory; not with basedir"`
}

type notesAddToolInput struct {
	pageNotesPlace
	Project string   `json:"project,omitempty" jsonschema:"put the note on this project's page when page is not given; without both, on /"`
	Title   string   `json:"title,omitempty" jsonschema:"the note's title, one line"`
	From    string   `json:"from,omitempty" jsonschema:"a file (Markdown, HTML, PDF, an image, a table), or a directory with an index.html or index.md, to copy into the note, as a path on the MCP server host; the Web UI opens it"`
	URL     string   `json:"url,omitempty" jsonschema:"an http(s) page elsewhere that the note links to; not with from"`
	App     string   `json:"app,omitempty" jsonschema:"the directory, on the MCP server host, of an app for the note to hold: command, which serves pages over HTTP, runs there when the user presses Start app in the Web UI; not with from or url"`
	Command []string `json:"command,omitempty" jsonschema:"with app, the program and its arguments, such as sh, -c, and a shell command. It must listen on 127.0.0.1 at the port in ROTARI_LAUNCHER_PORT, serve / there, and link to its pages by relative addresses"`
	Text    string   `json:"text,omitempty" jsonschema:"the note in Markdown, kept as given (newlines too); at most 4000 characters; needed without from, url, and app"`
}

type stickiesAddToolInput struct {
	pageNotesPlace
	Project string `json:"project,omitempty" jsonschema:"put the note on this project's page when page is not given; without both, on /"`
	Notify  bool   `json:"notify,omitempty" jsonschema:"also put the note in the Web inbox and rotari notifications as an unread message"`
	Text    string `json:"text" jsonschema:"the note, kept as given (newlines too); at most 4000 characters"`
}

// pageNoteID is the note a tool changes, looked for on every page of the
// state directory when page is not given.
type pageNoteID struct {
	pageNotesPlace
	ID string `json:"id" jsonschema:"the note's ID, from the add or list tool"`
}

type notesUpdateToolInput struct {
	pageNoteID
	Title   *string  `json:"title,omitempty" jsonschema:"the new title, or empty to remove it; without it the title stays"`
	Text    *string  `json:"text,omitempty" jsonschema:"the new text, replacing the old; without it the text stays"`
	From    string   `json:"from,omitempty" jsonschema:"a file (Markdown, HTML, PDF, an image, a table), or a directory with an index.html or index.md, to copy into the note in place of its document or link, as a path on the MCP server host; the Web UI opens it"`
	URL     string   `json:"url,omitempty" jsonschema:"an http(s) page elsewhere that the note links to; not with from"`
	App     string   `json:"app,omitempty" jsonschema:"the directory, on the MCP server host, of an app for the note to hold in place of what it has: command, which serves pages over HTTP, runs there when the user presses Start app in the Web UI; not with from or url"`
	Command []string `json:"command,omitempty" jsonschema:"with app, the program and its arguments, such as sh, -c, and a shell command. It must listen on 127.0.0.1 at the port in ROTARI_LAUNCHER_PORT, serve / there, and link to its pages by relative addresses"`
}

type pageNoteTextToolInput struct {
	pageNoteID
	Text string `json:"text" jsonschema:"the text; the note may hold at most 4000 characters"`
}

type pageNoteRemoveToolInput struct {
	pageNoteID
}

func isPageNotesCommand(command string) bool { return command == "notes" || command == "stickies" }

// noteAttachmentProblem says what is wrong with the inputs that give a note a
// document, a link, or an app, of which it holds one.
func noteAttachmentProblem(from, url, app string, command []string) string {
	switch {
	case from != "" && url != "":
		return "from cannot be combined with url"
	case app != "" && (from != "" || url != ""):
		return "app cannot be combined with from or url"
	case (app == "") != (len(command) == 0):
		return "app and command go together: the directory, and the command that serves the app"
	}
	return ""
}

// noteWords adds an ID and text, and with an app its command after them.
func noteWords(args *cliArguments, app string, words, command []string) {
	if app == "" {
		args.Positional(words...)
		return
	}
	args.Value("app", app)
	args.Command(words, command)
}

// addPageNoteCLITools registers the tools of both commands.
func addPageNoteCLITools(server *mcpsdk.Server, lookup func(string) (CLICommand, bool), run func(context.Context, cliCommonInput, cliCall) cliCallOutput) {
	call := func(ctx context.Context, command, subcommand string, place pageNotesPlace, build func(*cliArguments)) cliCallOutput {
		args := newCLIArguments(lookup, command)
		args.Subcommand(subcommand)
		args.Value("basedir", place.BaseDir)
		args.Flag("json", true)
		args.Value("page", place.Page)
		build(args)
		common := cliCommonInput{CWD: place.CWD, BaseDir: place.BaseDir, Format: "json"}
		return run(ctx, common, cliCall{command: command, args: args, mutating: subcommand != "list"})
	}
	list := func(command string) func(context.Context, pageNotesListToolInput) cliCallOutput {
		return func(ctx context.Context, input pageNotesListToolInput) cliCallOutput {
			if input.AllBaseDirs && input.BaseDir != "" {
				return cliInputError("all_basedirs cannot be combined with basedir")
			}
			return call(ctx, command, "list", input.pageNotesPlace, func(args *cliArguments) {
				args.Value("search", input.Search)
				args.Flag("all-basedirs", input.AllBaseDirs)
			})
		}
	}
	// change runs a subcommand that takes the note's ID and then text.
	change := func(ctx context.Context, command, subcommand string, note pageNoteID, text ...string) cliCallOutput {
		if note.ID == "" {
			return cliInputError("id is required; " + command + "_list shows the notes and their IDs")
		}
		for _, value := range text {
			if strings.TrimSpace(value) == "" {
				return cliInputError("text must not be empty")
			}
		}
		return call(ctx, command, subcommand, note.pageNotesPlace, func(args *cliArguments) {
			args.Positional(append([]string{note.ID}, text...)...)
		})
	}
	withText := func(command, subcommand string) func(context.Context, pageNoteTextToolInput) cliCallOutput {
		return func(ctx context.Context, input pageNoteTextToolInput) cliCallOutput {
			return change(ctx, command, subcommand, input.pageNoteID, input.Text)
		}
	}
	remove := func(command string) func(context.Context, pageNoteRemoveToolInput) cliCallOutput {
		return func(ctx context.Context, input pageNoteRemoveToolInput) cliCallOutput {
			return change(ctx, command, "remove", input.pageNoteID)
		}
	}

	addCLITool(server, "notes_list", "List the notes on Web UI pages, runs, and job attempts, as rotari notes list does, most recently updated first, with their IDs. Changes nothing.", pageNotesListToolInput{}, list("notes"))
	addCLITool(server, "notes_add", "Add a note to a Web UI page, a run, or one job attempt, as rotari notes add does: what a result showed, or why a run was made, in Markdown, or a page of results or a directory of them (from), which the user opens in the Web UI, or an app that the user starts there (app). The answer's warnings say what of it will not show there, or why it will not start. show and lineage list a run's. Returns the note with its ID. If the outcome is unknown, check notes_list before calling again, or the note is added twice.", notesAddToolInput{}, func(ctx context.Context, input notesAddToolInput) cliCallOutput {
		if problem := noteAttachmentProblem(input.From, input.URL, input.App, input.Command); problem != "" {
			return cliInputError(problem)
		}
		if strings.TrimSpace(input.Text) == "" && input.From == "" && input.URL == "" && input.App == "" {
			return cliInputError("text must not be empty")
		}
		return call(ctx, "notes", "add", input.pageNotesPlace, func(args *cliArguments) {
			args.Value("project-name", input.Project)
			args.Value("title", input.Title)
			args.Value("from", input.From)
			args.Value("url", input.URL)
			var words []string
			if input.Text != "" {
				words = append(words, input.Text)
			}
			noteWords(args, input.App, words, input.Command)
		})
	})
	addCLITool(server, "notes_update", "Replace the text, the title, the document, the link, or the app of a note, found by its ID, as rotari notes update does. What it said before is kept as an earlier revision.", notesUpdateToolInput{}, func(ctx context.Context, input notesUpdateToolInput) cliCallOutput {
		if input.ID == "" {
			return cliInputError("id is required; notes_list shows the notes and their IDs")
		}
		if problem := noteAttachmentProblem(input.From, input.URL, input.App, input.Command); problem != "" {
			return cliInputError(problem)
		}
		if input.Title == nil && input.Text == nil && input.From == "" && input.URL == "" && input.App == "" {
			return cliInputError("give a new title, text, from, url, or app")
		}
		if input.Text != nil && strings.TrimSpace(*input.Text) == "" && input.From == "" && input.URL == "" && input.App == "" {
			return cliInputError("text must not be empty")
		}
		return call(ctx, "notes", "update", input.pageNotesPlace, func(args *cliArguments) {
			args.Given("title", input.Title)
			args.Value("from", input.From)
			args.Value("url", input.URL)
			words := []string{input.ID}
			if input.Text != nil {
				words = append(words, *input.Text)
			}
			noteWords(args, input.App, words, input.Command)
		})
	})
	addCLITool(server, "notes_append", "Add text on a new line to a note, found by its ID, as rotari notes append does. If the outcome is unknown, check notes_list before calling again, or the line is added twice.", pageNoteTextToolInput{}, withText("notes", "append"))
	addCLITool(server, "notes_remove", "Take a note off its page, found by its ID, as rotari notes remove does. Returns the note as it was. Remove a note someone else wrote only when asked to.", pageNoteRemoveToolInput{}, remove("notes"))

	addCLITool(server, "stickies_list", "List the sticky notes people and agents left on Web UI pages, as rotari stickies list does, most recently updated first, with their IDs. Changes nothing.", pageNotesListToolInput{}, list("stickies"))
	addCLITool(server, "stickies_add", "Put a sticky note on a Web UI page for whoever opens it next, as rotari stickies add does: a question, or what to look at first. With notify, it also appears in the Web inbox. Returns the note with its ID. If the outcome is unknown, check stickies_list before calling again, or the note is added twice.", stickiesAddToolInput{}, func(ctx context.Context, input stickiesAddToolInput) cliCallOutput {
		if strings.TrimSpace(input.Text) == "" {
			return cliInputError("text must not be empty")
		}
		return call(ctx, "stickies", "add", input.pageNotesPlace, func(args *cliArguments) {
			args.Value("project-name", input.Project)
			args.Flag("notify", input.Notify)
			args.Positional(input.Text)
		})
	})
	addCLITool(server, "stickies_update", "Replace the text of a sticky note, found by its ID, as rotari stickies update does. The old text is not kept; to follow up on a note, use stickies_append.", pageNoteTextToolInput{}, withText("stickies", "update"))
	addCLITool(server, "stickies_append", "Add text on a new line to an existing sticky note, found by its ID, as rotari stickies append does; use it to follow up on a note rather than adding another. Returns the note as saved. If the outcome is unknown, check stickies_list before calling again, or the line is added twice.", pageNoteTextToolInput{}, withText("stickies", "append"))
	addCLITool(server, "stickies_remove", "Delete a sticky note, found by its ID, as rotari stickies remove does. Returns the note as it was. Remove a note someone else wrote only when asked to.", pageNoteRemoveToolInput{}, remove("stickies"))
}
