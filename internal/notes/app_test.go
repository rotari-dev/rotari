package notes

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/pagekey"
	"github.com/rotari-dev/rotari/internal/state"
)

func appDirectory(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.py"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestAppReplacesWhatANoteHolds puts an app in a note that has a link, edits
// its text, and takes the app away again, and reads each revision.
func TestAppReplacesWhatANoteHolds(t *testing.T) {
	baseDir, dir := t.TempDir(), appDirectory(t)
	note, err := Add(baseDir, pagekey.Root, Draft{URL: "https://example.com/"}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	app := model.NoteApp{Directory: dir, Command: []string{"python3", "app.py"}}
	text, link := "what it shows", "https://example.com/2"
	for _, change := range []Change{{App: &app}, {App: &app}, {Text: &text}, {URL: &link}} {
		if _, err := Update(baseDir, pagekey.Root, note.ID, change, testNow); err != nil {
			t.Fatal(err)
		}
	}
	now, revisions, err := Show(baseDir, pagekey.Root, note.ID)
	if err != nil || len(revisions) != 4 || !now.App.IsZero() || now.URL != link || now.Text != text {
		t.Fatalf("note = %+v, revisions %+v, %v", now, revisions, err)
	}
	if !revisions[1].App.Equal(app) || revisions[1].URL != "" || !revisions[2].App.Equal(app) || revisions[2].Text != text {
		t.Errorf("revisions = %+v", revisions)
	}
}

func TestAddRefusesApps(t *testing.T) {
	dir := appDirectory(t)
	for name, test := range map[string]struct {
		draft Draft
		want  string
	}{
		"no directory":    {Draft{App: &model.NoteApp{Command: []string{"x"}}}, "needs the directory"},
		"gone":            {Draft{App: &model.NoteApp{Directory: filepath.Join(dir, "none"), Command: []string{"x"}}}, "no such file"},
		"a file":          {Draft{App: &model.NoteApp{Directory: filepath.Join(dir, "app.py"), Command: []string{"x"}}}, "not a directory"},
		"no command":      {Draft{App: &model.NoteApp{Directory: dir}}, "needs the command"},
		"reordered text":  {Draft{App: &model.NoteApp{Directory: dir, Command: []string{"x", "a\u202eb"}}}, "visible text"},
		"terminal escape": {Draft{App: &model.NoteApp{Directory: dir, Command: []string{"x\x1b[2K"}}}, "visible text"},
		"too long":        {Draft{App: &model.NoteApp{Directory: dir, Command: []string{"x", strings.Repeat("a", maxAppCommandBytes)}}}, "at most"},
		"and a link":      {Draft{App: &model.NoteApp{Directory: dir, Command: []string{"x"}}, URL: "https://example.com"}, "only one of"},
	} {
		t.Run(name, func(t *testing.T) {
			baseDir := t.TempDir()
			if _, err := Add(baseDir, pagekey.Root, test.draft, testNow); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("Add = %v, want %q", err, test.want)
			}
			if _, err := os.Stat(filepath.Join(baseDir, state.NotesFileName)); !os.IsNotExist(err) {
				t.Errorf("a refused app left a notes file: %v", err)
			}
		})
	}
}

// TestStartableAppChecksWhoCanWrite opens one file or directory at a time to
// other users and expects each to stop the app.
func TestStartableAppChecksWhoCanWrite(t *testing.T) {
	baseDir, dir := appDirectory(t), appDirectory(t)
	app := model.NoteApp{Directory: dir, Command: []string{"python3", "app.py", "--flag"}}
	note, err := Add(baseDir, pagekey.Root, Draft{App: &app}, testNow)
	if err != nil {
		t.Fatal(err)
	}
	notesFile := filepath.Join(baseDir, state.NotesFileName)
	if err := os.Chmod(notesFile, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := StartableApp(baseDir, pagekey.Root, note.ID); err != nil || !got.App.Equal(app) {
		t.Skipf("the test directory's ancestors are not trusted: %+v, %v", got, err)
	}
	if warnings := AppWarnings(baseDir, note); len(warnings) != 0 {
		t.Errorf("warnings = %q", warnings)
	}
	for path, private := range map[string]os.FileMode{notesFile: 0o600, baseDir: 0o700, dir: 0o700, filepath.Join(dir, "app.py"): 0o600} {
		if err := os.Chmod(path, private|0o020); err != nil {
			t.Fatal(err)
		}
		if _, err := StartableApp(baseDir, pagekey.Root, note.ID); err == nil || !strings.Contains(err.Error(), "writable by group") {
			t.Errorf("with %s writable by its group: %v", path, err)
		}
		if warnings := AppWarnings(baseDir, note); len(warnings) != 1 || !strings.Contains(warnings[0], "will not start") {
			t.Errorf("warnings = %q", warnings)
		}
		if err := os.Chmod(path, private); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAppWarningsNameUnexpandedVariables(t *testing.T) {
	baseDir, dir := appDirectory(t), appDirectory(t)
	for first, want := range map[string]int{"serve": 1, "/bin/sh": 0} {
		note, err := Add(baseDir, pagekey.Root, Draft{App: &model.NoteApp{Directory: dir, Command: []string{first, "$ROTARI_LAUNCHER_PORT"}}}, testNow)
		if err != nil {
			t.Fatal(err)
		}
		count := 0
		for _, warning := range AppWarnings(baseDir, note) {
			if strings.Contains(warning, "as written") {
				count++
			}
		}
		if count != want {
			t.Errorf("%s: %d warnings, want %d", first, count, want)
		}
	}
}
