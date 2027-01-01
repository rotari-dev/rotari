package fileops

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveEditKeepsWhatWasNotEdited(t *testing.T) {
	for name, test := range map[string]struct{ before, shown, edited, after string }{
		"LF":              {"a\nb\n", "a\nb\n", "a\nc\n", "a\nc\n"},
		"CRLF":            {"a\r\nb\r\n", "a\nb\n", "a\nc\nd\n", "a\r\nc\r\nd\r\n"},
		"BOM":             {"\ufeffa\r\nb", "a\nb", "a\nbb", "\ufeffa\r\nbb"},
		"no last newline": {"a", "a", "ab", "ab"},
		"empty":           {"", "", "x\n", "x\n"},
		"Japanese":        {"学習率\n", "学習率\n", "学習率 0.1\n", "学習率 0.1\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "file")
			write(t, path, test.before, 0o750)
			text, err := ReadEdit(path)
			if err != nil || text.Text != test.shown {
				t.Fatalf("read %q, %v; want %q", text.Text, err, test.shown)
			}
			hash, err := SaveEdit(path, test.edited, text.Hash)
			if err != nil {
				t.Fatal(err)
			}
			if got := read(t, path); got != test.after {
				t.Errorf("saved %q, want %q", got, test.after)
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0o750 {
				t.Errorf("mode %v, %v; want 0750", info.Mode(), err)
			}
			if again, err := ReadEdit(path); err != nil || again.Hash != hash {
				t.Errorf("the hash answered does not name what was saved: %v", err)
			}
			if left := leftIn(t, dir); len(left) != 1 {
				t.Errorf("left in the directory: %v", left)
			}
		})
	}
}

// A program that has the file open, such as a shell running the script, keeps reading
// what it opened.
func TestSaveEditLeavesAnOpenFileAlone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "job.sh")
	write(t, path, "old\n", 0o755)
	open, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer open.Close()
	text, err := ReadEdit(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SaveEdit(path, "new\n", text.Hash); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 16)
	if n, _ := open.Read(buffer); string(buffer[:n]) != "old\n" {
		t.Errorf("the open file reads %q", buffer[:n])
	}
}

func TestSaveEditRefusesAChangedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "file")
	write(t, path, "one\n", 0o644)
	text, err := ReadEdit(path)
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, "two\n", 0o644)
	if _, err := SaveEdit(path, "mine\n", text.Hash); !errors.Is(err, ErrChanged) {
		t.Errorf("error %v, want ErrChanged", err)
	}
	if got := read(t, path); got != "two\n" {
		t.Errorf("the file is %q", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := SaveEdit(path, "mine\n", text.Hash); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("error for a deleted file: %v", err)
	}
	if left := leftIn(t, dir); len(left) != 0 {
		t.Errorf("left in the directory: %v", left)
	}
}

func TestEditRefusesWhatItCannotKeep(t *testing.T) {
	dir := t.TempDir()
	for name, test := range map[string]struct {
		make func(path string)
		want string
	}{
		"mixed line endings":   {func(path string) { write(t, path, "a\r\nb\n", 0o644) }, "mixes line endings"},
		"lone carriage return": {func(path string) { write(t, path, "a\rb", 0o644) }, "mixes line endings"},
		"NUL":                  {func(path string) { write(t, path, "a\x00b", 0o644) }, "not UTF-8"},
		"not UTF-8":            {func(path string) { write(t, path, "caf\xe9", 0o644) }, "not UTF-8"},
		"too large":            {func(path string) { write(t, path, strings.Repeat("a", MaxEditBytes+1), 0o644) }, "larger than 2 MiB"},
		"read-only": {func(path string) {
			if os.Geteuid() == 0 {
				t.Skip("root may write a read-only file")
			}
			write(t, path, "a", 0o444)
		}, "not writable"},
		"hard link": {func(path string) {
			write(t, path, "a", 0o644)
			if err := os.Link(path, path+".other"); err != nil {
				t.Fatal(err)
			}
		}, "hard links"},
		"directory": {func(path string) {
			if err := os.Mkdir(path, 0o755); err != nil {
				t.Fatal(err)
			}
		}, "not a regular file"},
		"symbolic link": {func(path string) {
			write(t, path+".target", "a", 0o644)
			if err := os.Symlink(path+".target", path); err != nil {
				t.Fatal(err)
			}
		}, "not a regular file"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(dir, name)
			test.make(path)
			if _, err := ReadEdit(path); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error %v, want %q", err, test.want)
			}
		})
	}
	path := filepath.Join(dir, "good")
	write(t, path, "a", 0o644)
	text, err := ReadEdit(path)
	if err != nil {
		t.Fatal(err)
	}
	for name, bad := range map[string]string{"NUL": "\x00", "carriage return": "a\r\n", "not UTF-8": "\xff", "too large": strings.Repeat("a", MaxEditBytes+1)} {
		if _, err := SaveEdit(path, bad, text.Hash); !errors.Is(err, ErrNotEditable) {
			t.Errorf("saving %s: %v", name, err)
		}
	}
	if got := read(t, path); got != "a" {
		t.Errorf("a refused save wrote %q", got)
	}
}
