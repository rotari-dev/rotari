package notes

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// Limits of one document. Larger data stays an artifact that a note links to.
const (
	MaxDocumentFiles = 2000
	MaxDocumentBytes = 50 << 20
)

// documentEntries are the files a directory is entered at, the first it has.
var documentEntries = []string{"index.html", "index.htm", "index.md"}

// Source is a file or a directory to copy into a note.
type Source struct {
	entry string
	files []sourceFile
	// leftOut counts the hidden files and directories that are not copied.
	leftOut int
}

type sourceFile struct {
	// path is relative to the document, with slashes.
	path string
	size int64
	open func() (io.ReadCloser, error)
}

// File is a file of a document given by its content.
type File struct {
	Path string
	Text string
}

// ReadSource finds what the file or directory at name holds and checks it
// against the limits. A directory is entered at index.html or index.md; its
// hidden files are left out, and a symbolic link or a special file in it is
// an error, since what it stands for would not be in the note.
func ReadSource(name string) (*Source, error) {
	info, err := os.Stat(name)
	if err != nil {
		return nil, err
	}
	if info.Mode().IsRegular() {
		source := &Source{entry: filepath.Base(name), files: []sourceFile{{
			path: filepath.Base(name), size: info.Size(), open: func() (io.ReadCloser, error) { return os.Open(name) },
		}}}
		return source, source.check()
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is neither a file nor a directory", name)
	}
	source := &Source{}
	var total int64
	// The trailing separator walks into name when it is a symbolic link.
	top := filepath.Clean(name) + string(filepath.Separator)
	err = filepath.WalkDir(top, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(top, file)
		if err != nil || relative == "." {
			return err
		}
		if strings.HasPrefix(entry.Name(), ".") {
			source.leftOut++
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("%s is a symbolic link or a special file; a note copies only regular files", file)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		source.files = append(source.files, sourceFile{
			path: filepath.ToSlash(relative), size: info.Size(), open: func() (io.ReadCloser, error) { return os.Open(file) },
		})
		total += info.Size()
		return checkLimits(len(source.files), total)
	})
	if err != nil {
		return nil, err
	}
	if source.entry = entryOf(source.files); source.entry == "" {
		return nil, fmt.Errorf("%s has no index.html or index.md to open first", name)
	}
	return source, source.check()
}

// SourceOf makes a document of files given by their content: one file, or
// several with an index.html or index.md.
func SourceOf(files []File) (*Source, error) {
	if len(files) == 0 {
		return nil, errors.New("a document needs a file")
	}
	source := &Source{}
	for _, file := range files {
		if !fs.ValidPath(file.Path) || file.Path == "." || strings.Contains(file.Path, `\`) {
			return nil, fmt.Errorf("document file %q must be a relative path with / between its parts", file.Path)
		}
		for _, part := range strings.Split(file.Path, "/") {
			if strings.HasPrefix(part, ".") {
				return nil, fmt.Errorf("document file %q is hidden, and a note leaves hidden files out", file.Path)
			}
		}
		source.files = append(source.files, sourceFile{
			path: file.Path, size: int64(len(file.Text)),
			open: func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(file.Text)), nil },
		})
	}
	if source.entry = entryOf(source.files); source.entry == "" {
		if len(files) > 1 {
			return nil, errors.New("a document of several files needs an index.html or index.md to open first")
		}
		source.entry = files[0].Path
	}
	return source, source.check()
}

func entryOf(files []sourceFile) string {
	for _, entry := range documentEntries {
		if slices.ContainsFunc(files, func(file sourceFile) bool { return file.path == entry }) {
			return entry
		}
	}
	return ""
}

func checkLimits(files int, bytes int64) error {
	if files > MaxDocumentFiles {
		return fmt.Errorf("a note's document may have at most %d files", MaxDocumentFiles)
	}
	if bytes > MaxDocumentBytes {
		return fmt.Errorf("a note's document may have at most %s; keep large data as an artifact and link to it", model.FormatNoteBytes(MaxDocumentBytes))
	}
	return nil
}

// check orders the files and checks the limits and that no path is there
// twice or is also a directory of another.
func (source *Source) check() error {
	slices.SortFunc(source.files, func(a, b sourceFile) int { return strings.Compare(a.path, b.path) })
	var total int64
	seen := map[string]bool{}
	for _, file := range source.files {
		if seen[file.path] {
			return fmt.Errorf("document file %q is given twice", file.path)
		}
		seen[file.path] = true
		total += file.size
	}
	for _, file := range source.files {
		for dir := path.Dir(file.path); dir != "."; dir = path.Dir(dir) {
			if seen[dir] {
				return fmt.Errorf("document file %q is also the directory of %q", dir, file.path)
			}
		}
	}
	return checkLimits(len(source.files), total)
}

// keep copies the document beside the notes at where and returns what the
// note records of it. The name of the copy comes from the bytes copied, so a
// document that is already there is kept once.
func (where place) keep(source *Source) (model.NoteDocument, error) {
	failed := func(err error) (model.NoteDocument, error) {
		return model.NoteDocument{}, fmt.Errorf("failed to copy the document: %w", err)
	}
	parent := filepath.Join(where.dir, state.NoteDocumentsDirName)
	if err := os.MkdirAll(parent, state.DirectoryMode()); err != nil {
		return failed(err)
	}
	copied, err := os.MkdirTemp(parent, ".copying-")
	if err != nil {
		return failed(err)
	}
	defer os.RemoveAll(copied)
	if err := os.Chmod(copied, state.DirectoryMode()); err != nil {
		return failed(err)
	}
	document := model.NoteDocument{Entry: source.entry, Files: len(source.files)}
	tree := sha256.New()
	for _, file := range source.files {
		size, sum, err := copyFile(file, filepath.Join(copied, filepath.FromSlash(file.path)), MaxDocumentBytes-document.Bytes)
		if err != nil {
			return failed(err)
		}
		document.Bytes += size
		if err := checkLimits(document.Files, document.Bytes); err != nil {
			return failed(err)
		}
		fmt.Fprintf(tree, "%d %s %x\n", len(file.path), file.path, sum)
	}
	document.Digest = hex.EncodeToString(tree.Sum(nil)[:16])
	kept := filepath.Join(parent, document.Digest)
	if err := os.Rename(copied, kept); err != nil {
		if info, statErr := os.Lstat(kept); statErr != nil || !info.IsDir() {
			return failed(err)
		}
	}
	return document, nil
}

// copyFile copies at most one byte more than limit, which is enough to see
// that a file grew past it.
func copyFile(file sourceFile, to string, limit int64) (int64, []byte, error) {
	from, err := file.open()
	if err != nil {
		return 0, nil, err
	}
	defer from.Close()
	if err := os.MkdirAll(filepath.Dir(to), state.DirectoryMode()); err != nil {
		return 0, nil, err
	}
	output, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, state.FileMode())
	if err != nil {
		return 0, nil, err
	}
	sum := sha256.New()
	size, err := io.Copy(io.MultiWriter(output, sum), io.LimitReader(from, limit+1))
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	return size, sum.Sum(nil), err
}

var digestForm = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Document is a note's document as it is kept.
type Document struct {
	model.NoteDocument
	// home is the directory of the notes file, which files are opened under.
	home string
}

// DocumentFile is one file of a document.
type DocumentFile struct {
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

// OpenDocument finds the document that revision of a note had, or with 0
// that it has now.
func OpenDocument(baseDir, page, id string, revision int) (Document, error) {
	note, revisions, err := Show(baseDir, page, id)
	if err != nil {
		return Document{}, err
	}
	document := note.Document
	if revision != 0 {
		if revision < 1 || revision > len(revisions) {
			return Document{}, fmt.Errorf("note %s has revisions 1 to %d, not %d", id, len(revisions), revision)
		}
		document = revisions[revision-1].Document
	}
	if document.Digest == "" {
		return Document{}, fmt.Errorf("note %s has no document", id)
	}
	// The notes file may be one that somebody else can write.
	if !digestForm.MatchString(document.Digest) {
		return Document{}, fmt.Errorf("note %s names its document %q, which is not a digest", id, document.Digest)
	}
	where, err := locate(baseDir, page)
	if err != nil {
		return Document{}, err
	}
	return Document{NoteDocument: document, home: where.dir}, nil
}

// Dir is the directory the document's files are in.
func (document Document) Dir() string {
	return filepath.Join(document.home, state.NoteDocumentsDirName, document.Digest)
}

// root opens the document's directory. It is found from home, so a symbolic
// link put in its place that leaves home is refused.
func (document Document) root() (*os.Root, error) {
	home, err := os.OpenRoot(document.home)
	if err != nil {
		return nil, err
	}
	defer home.Close()
	return home.OpenRoot(filepath.Join(state.NoteDocumentsDirName, document.Digest))
}

// Open opens a file of the document by its slash-separated path. A path that
// leaves the document is an error.
func (document Document) Open(name string) (*os.File, error) {
	if !fs.ValidPath(name) {
		return nil, fmt.Errorf("document file %q: %w", name, fs.ErrNotExist)
	}
	root, err := document.root()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	return root.Open(filepath.FromSlash(name))
}

// List returns the document's files, ordered by path.
func (document Document) List() ([]DocumentFile, error) {
	root, err := document.root()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	files := []DocumentFile{}
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		// With Go 1.25.0, entry.Info fails in a Root opened from another Root.
		info, err := root.Lstat(filepath.FromSlash(name))
		if err != nil {
			return err
		}
		files = append(files, DocumentFile{Path: name, Bytes: info.Size()})
		return nil
	})
	slices.SortFunc(files, func(a, b DocumentFile) int { return strings.Compare(a.Path, b.Path) })
	return files, err
}
