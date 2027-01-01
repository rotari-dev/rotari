package notes

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/trustedfile"
)

// maxAppCommandBytes is the most bytes an app's command may have. A person
// reads all of it before starting the app.
const maxAppCommandBytes = 4000

// newApp checks an app that is put in a note and makes its directory absolute.
func newApp(app model.NoteApp) (model.NoteApp, error) {
	if app.Directory == "" {
		return model.NoteApp{}, errors.New("an app needs the directory it runs in")
	}
	directory, err := filepath.Abs(app.Directory)
	if err != nil {
		return model.NoteApp{}, err
	}
	info, err := os.Stat(directory)
	if err != nil {
		return model.NoteApp{}, fmt.Errorf("the app's directory: %w", err)
	}
	if !info.IsDir() {
		return model.NoteApp{}, fmt.Errorf("the app's directory: %s is not a directory", directory)
	}
	app = model.NoteApp{Directory: directory, Command: slices.Clone(app.Command)}
	return app, checkApp(app)
}

// checkApp refuses an app that a person could not read before starting it: a
// character that is not seen, or that changes the order of those around it,
// would make the command look like another.
func checkApp(app model.NoteApp) error {
	if !filepath.IsAbs(app.Directory) {
		return fmt.Errorf("the app's directory %q is not absolute", app.Directory)
	}
	if len(app.Command) == 0 || strings.TrimSpace(app.Command[0]) == "" {
		return errors.New("an app needs the command that serves it")
	}
	size := 0
	for _, word := range append([]string{app.Directory}, app.Command...) {
		size += len(word) + 1
		if !utf8.ValidString(word) || strings.ContainsFunc(word, unseen) {
			return fmt.Errorf("an app's directory and command must be visible text, unlike %q", word)
		}
	}
	if size > maxAppCommandBytes {
		return fmt.Errorf("an app's directory and command may have at most %d bytes; put a longer one in a script", maxAppCommandBytes)
	}
	return nil
}

func unseen(r rune) bool {
	return r != '\n' && r != '\t' && (unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp) || unicode.IsSpace(r) && r != ' ')
}

// StartableApp returns the note with id on a page when its app may be started:
// no other OS user can have written the note, the app's directory, or a file in
// that directory that the command names (internal/trustedfile). What else the
// app reads, and programs elsewhere, are not checked. The app's directory is
// returned without symbolic links.
func StartableApp(baseDir, page, id string) (model.Note, error) {
	where, err := locate(baseDir, page)
	if err != nil {
		return model.Note{}, err
	}
	directory, err := filepath.Abs(where.dir)
	if err != nil {
		return model.Note{}, err
	}
	file, err := trustedfile.Open(filepath.Join(directory, state.NotesFileName))
	if err != nil {
		return model.Note{}, fmt.Errorf("another user could have written this note: %w", err)
	}
	file.Close()
	note, _, err := Show(baseDir, page, id)
	if err != nil {
		return model.Note{}, err
	}
	if note.App.IsZero() {
		return model.Note{}, fmt.Errorf("note %s has no app", id)
	}
	if err := checkApp(note.App); err != nil {
		return model.Note{}, err
	}
	if note.App.Directory, err = trustedfile.Directory(note.App.Directory); err != nil {
		return model.Note{}, fmt.Errorf("the app's directory: %w", err)
	}
	for _, word := range note.App.Command {
		if err := checkAppFile(note.App.Directory, word); err != nil {
			return model.Note{}, fmt.Errorf("the app's command: %w", err)
		}
	}
	return note, nil
}

// checkAppFile checks the file of the app's directory that a word of its
// command names, if it names one.
func checkAppFile(directory, word string) error {
	path := word
	if !filepath.IsAbs(path) {
		path = filepath.Join(directory, word)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		// Most words name no file.
		return nil
	}
	if relative, err := filepath.Rel(directory, resolved); err != nil || relative == "." || !filepath.IsLocal(relative) {
		return nil
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return err
	}
	if info.IsDir() {
		_, err = trustedfile.Directory(resolved)
		return err
	}
	if !info.Mode().IsRegular() {
		return nil
	}
	file, err := trustedfile.Open(resolved)
	if err != nil {
		return err
	}
	return file.Close()
}

// AppWarnings says what will keep the Web UI from starting the app of a note,
// or the app from working.
func AppWarnings(baseDir string, note model.Note) []string {
	var warnings []string
	if _, err := StartableApp(baseDir, note.Page, note.ID); err != nil {
		warnings = append(warnings, "the Web UI will not start this app: "+err.Error())
	}
	shells := []string{"sh", "bash", "zsh", "dash", "ksh", "fish"}
	if !slices.Contains(shells, filepath.Base(note.App.Command[0])) {
		for _, word := range note.App.Command {
			if strings.Contains(word, "$") {
				warnings = append(warnings, fmt.Sprintf("the app gets %q as written; to have a shell fill in variables, give sh -c 'COMMAND'", word))
			}
		}
	}
	return warnings
}
