package notes

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/state"
)

func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func readSource(t *testing.T, path string) *Source {
	t.Helper()
	source, err := ReadSource(path)
	if err != nil {
		t.Fatal(err)
	}
	return source
}

func documentText(t *testing.T, document Document, name string) string {
	t.Helper()
	file, err := document.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestDocumentIsACopyAndRevisionsKeepTheirs(t *testing.T) {
	base := t.TempDir()
	from := writeTree(t, map[string]string{"index.md": "one", "img/a.svg": "<svg/>", ".git/config": "secret", ".env": "secret"})
	note, err := Add(base, "/", Draft{Document: readSource(t, from)}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if note.Document.Entry != "index.md" || note.Document.Files != 2 || note.Text != "" {
		t.Fatalf("added %+v", note)
	}
	if same, err := Update(base, "/", note.ID, Change{Document: readSource(t, from)}, time.Now()); err != nil || same.Revision != 1 {
		t.Errorf("the same document made revision %d, %v", same.Revision, err)
	}
	if err := os.WriteFile(filepath.Join(from, "index.md"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	if changed, err := Update(base, "/", note.ID, Change{Document: readSource(t, from)}, time.Now()); err != nil || changed.Revision != 2 {
		t.Fatalf("update = %+v, %v", changed, err)
	}
	if err := os.RemoveAll(from); err != nil {
		t.Fatal(err)
	}
	for revision, want := range map[int]string{0: "two", 1: "one", 2: "two"} {
		document, err := OpenDocument(base, "/", note.ID, revision)
		if err != nil {
			t.Fatal(err)
		}
		if got := documentText(t, document, "index.md"); got != want {
			t.Errorf("revision %d = %q, want %q", revision, got, want)
		}
		files, err := document.List()
		if err != nil || len(files) != 2 || files[0].Path != "img/a.svg" {
			t.Errorf("files = %+v, %v", files, err)
		}
		for _, outside := range []string{"../" + state.NotesFileName, "/etc/passwd", "img/../../x", "none"} {
			if _, err := document.Open(outside); err == nil {
				t.Errorf("opened %s", outside)
			}
		}
	}
	// A link takes the document's place, and then text must stand for both.
	link := "https://example.com/run"
	linked, err := Update(base, "/", note.ID, Change{URL: &link}, time.Now())
	if err != nil || linked.URL != link || linked.Document.Digest != "" {
		t.Fatalf("link = %+v, %v", linked, err)
	}
	if _, err := OpenDocument(base, "/", note.ID, 0); err == nil {
		t.Error("a linked note opened a document")
	}
	entries, err := os.ReadDir(filepath.Join(base, state.NoteDocumentsDirName))
	if err != nil || len(entries) != 2 {
		t.Errorf("kept %v, %v; want the two documents and no leftovers", entries, err)
	}
}

func TestReadSourceRefuses(t *testing.T) {
	linked := writeTree(t, map[string]string{"index.html": "x"})
	if err := os.Symlink("/etc/passwd", filepath.Join(linked, "p")); err != nil {
		t.Fatal(err)
	}
	large := writeTree(t, map[string]string{"index.html": "x", "data.bin": ""})
	if err := os.Truncate(filepath.Join(large, "data.bin"), MaxDocumentBytes); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		linked: "symbolic link", large: "at most 50.0 MiB",
		writeTree(t, map[string]string{"page.html": "x"}): "no index.html or index.md",
		filepath.Join(linked, "none"):                     "no such file",
	} {
		if _, err := ReadSource(path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ReadSource(%s) = %v, want %q", path, err, want)
		}
	}
	for _, files := range [][]File{
		nil, {{Path: "../a.md"}}, {{Path: "/a.md"}}, {{Path: `a\b.md`}}, {{Path: ".env"}}, {{Path: "a.md"}, {Path: "b.md"}},
		{{Path: "index.md"}, {Path: "index.md"}}, {{Path: "index.md"}, {Path: "index.md/a"}},
	} {
		if _, err := SourceOf(files); err == nil {
			t.Errorf("SourceOf(%+v) succeeded", files)
		}
	}
}

// A document's directory swapped for a link to elsewhere, by whoever else can
// write the basedir, opens nothing.
func TestDocumentDoesNotLeaveItsBasedir(t *testing.T) {
	base := t.TempDir()
	note, err := Add(base, "/", Draft{Document: readSource(t, writeTree(t, map[string]string{"index.md": "x"}))}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	document, err := OpenDocument(base, "/", note.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(document.Dir()); err != nil {
		t.Fatal(err)
	}
	if _, err := document.Open("index.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing document = %v", err)
	}
	if err := os.Symlink(writeTree(t, map[string]string{"index.md": "secret"}), document.Dir()); err != nil {
		t.Fatal(err)
	}
	if _, err := document.Open("index.md"); err == nil {
		t.Error("followed a link out of the basedir")
	}
}

func TestSourceWarnings(t *testing.T) {
	source := readSource(t, writeTree(t, map[string]string{
		"index.html": `<link rel="stylesheet" href="s.css"><link rel="preconnect" href="https://a.example"><script src="https://cdn.example/p.js"></script>` +
			`<script>"<img src='made.png'>"</script><a href="https://b.example/">b</a><a href="sub/">s</a><a href="/top">t</a><img src='gone.png'><img src="data:,x">`,
		"s.css": "", "sub/index.html": `<a href="../index.html#x">up</a>`,
		"two.md": "![a](https://c.example/a.png) [b](https://c.example) ![c](none.svg) [d](sub) `[e](no.md)`\n```\n[f](no.md)\n```\n",
		".x":     "", "404.html": `<a href="/">home</a>`,
	}))
	got, err := source.Warnings()
	want := []string{
		"left out 1 hidden files or directories",
		"index.html loads https://cdn.example/p.js, but a note loads nothing from the network; copy it into the document",
		"index.html names /top from the top of the site, which a note is not; use a relative path",
		"index.html names gone.png, which is not in the note",
		"two.md loads https://c.example/a.png, but a note loads nothing from the network; copy it into the document",
		"two.md names none.svg, which is not in the note",
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("warnings = %q, %v\nwant %q", got, err, want)
	}
}

func TestNoteLinkMustBeAWebAddress(t *testing.T) {
	base := t.TempDir()
	for _, bad := range []string{"javascript:alert(1)", "file:///etc/passwd", "example.com", "https://", "https://u:p@example.com/", "https://a b/"} {
		if _, err := Add(base, "/", Draft{URL: bad}, time.Now()); err == nil {
			t.Errorf("linked %q", bad)
		}
	}
	source := readSource(t, writeTree(t, map[string]string{"index.md": "x"}))
	if _, err := Add(base, "/", Draft{URL: "https://example.com", Document: source}, time.Now()); err == nil {
		t.Error("a note took both a document and a link")
	}
	if _, err := os.Stat(filepath.Join(base, state.NotesFileName)); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a refused note was saved: %v", err)
	}
}
