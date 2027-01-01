package webui

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/notes"
	"github.com/rotari-dev/rotari/internal/tableview"
)

// A note's document opens at /note/, which shows its Markdown itself and its
// HTML in a sandboxed frame. The scripts of such HTML run with an origin of
// their own, so they can neither read the Web UI nor call its API; the browser
// then sends the sign-in cookie with none of the requests the frame makes for
// its images, styles, and scripts. So the files have addresses that hold a
// ticket, which a signed-in page gets and which opens that document only.

// noteFilesPrefix, a ticket, and a file's path in the document make the file's
// address. It is the same under every basedir's mount.
const noteFilesPrefix = "/_note_files/"

const noteTicketLifetime = 12 * time.Hour

//go:embed assets/note_page.html
var notePageHTML string

//go:embed assets/note_page.js
var notePageJS string

//go:embed assets/note_page.css
var notePageCSS string

//go:embed assets/note_frame.js
var noteFrameJS string

// NoteFiles holds the tickets that open documents, in memory only.
type NoteFiles struct {
	mu      sync.Mutex
	tickets map[string]noteTicket
}

type noteTicket struct {
	document notes.Document
	expires  time.Time
}

// NewNoteFiles returns an empty set of tickets.
func NewNoteFiles() *NoteFiles { return &NoteFiles{tickets: map[string]noteTicket{}} }

// ticket returns the address that the document's files are under. A document
// keeps its ticket for half of the ticket's life, so reloading a page does not
// add to them.
func (files *NoteFiles) ticket(document notes.Document, now time.Time) string {
	files.mu.Lock()
	defer files.mu.Unlock()
	for id, held := range files.tickets {
		if !now.Before(held.expires) {
			delete(files.tickets, id)
		} else if held.document == document && now.Add(noteTicketLifetime/2).Before(held.expires) {
			return noteFilesPrefix + id + "/"
		}
	}
	id := rand.Text()
	files.tickets[id] = noteTicket{document: document, expires: now.Add(noteTicketLifetime)}
	return noteFilesPrefix + id + "/"
}

// SignOut ends every ticket.
func (files *NoteFiles) SignOut() {
	files.mu.Lock()
	defer files.mu.Unlock()
	clear(files.tickets)
}

// find returns the document whose ticket a path holds, and the file it names.
func (files *NoteFiles) find(requestPath string) (notes.Document, string, bool) {
	rest, ok := strings.CutPrefix(requestPath, noteFilesPrefix)
	if !ok {
		return notes.Document{}, "", false
	}
	id, name, slash := strings.Cut(rest, "/")
	files.mu.Lock()
	defer files.mu.Unlock()
	held, ok := files.tickets[id]
	return held.document, name, ok && slash && time.Now().Before(held.expires)
}

// admits reports a request that its ticket lets through without a sign-in.
func (files *NoteFiles) admits(request *http.Request) bool {
	if files == nil || request.Method != http.MethodGet && request.Method != http.MethodHead {
		return false
	}
	_, _, ok := files.find(request.URL.Path)
	return ok
}

const (
	// noteFilePolicy runs the scripts of a document apart from every other
	// origin and lets it load and send nothing but to the address it came from,
	// where it holds no sign-in.
	noteFilePolicy = "sandbox allow-scripts allow-forms allow-downloads; default-src 'self' data: blob: 'unsafe-inline' 'unsafe-eval'; " +
		"form-action 'self'; base-uri 'self'; frame-ancestors 'self'; object-src 'none'"
	// notePDFPolicy leaves out the sandbox, in which browsers show no PDF. A
	// PDF cannot reach the page that shows it.
	notePDFPolicy = "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'self'"
)

// noteContentTypes are the types of files that documents are made of beside
// tableview.MediaTypes. They do not depend on the host's own list.
var noteContentTypes = map[string]string{
	".html": "text/html; charset=utf-8", ".htm": "text/html; charset=utf-8",
	".css": "text/css; charset=utf-8",
	".js":  "text/javascript; charset=utf-8", ".mjs": "text/javascript; charset=utf-8",
	".json": "application/json", ".map": "application/json", ".ipynb": "application/json",
	".xml": "text/xml; charset=utf-8",
	".md":  "text/plain; charset=utf-8", ".markdown": "text/plain; charset=utf-8", ".txt": "text/plain; charset=utf-8",
	".csv": "text/plain; charset=utf-8", ".tsv": "text/plain; charset=utf-8",
	".webp": "image/webp", ".avif": "image/avif", ".ico": "image/x-icon",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
	".wasm": "application/wasm",
}

func noteContentType(name string) string {
	extension := strings.ToLower(path.Ext(name))
	if contentType, ok := noteContentTypes[extension]; ok {
		return contentType
	}
	if contentType, ok := tableview.MediaTypes[extension]; ok {
		return contentType
	}
	return "application/octet-stream"
}

// serveNoteFile answers a file of a document to whoever has its ticket.
func (s site) serveNoteFile(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		methodNotAllowed(writer)
		return
	}
	header := writer.Header()
	header.Set("Cache-Control", "no-store")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Content-Security-Policy", noteFilePolicy)
	// The address is the permission to read the file, so no other site may
	// learn it from a link.
	header.Set("Referrer-Policy", "no-referrer")
	// A frame with its own origin asks for fonts, modules, and data as another
	// site would.
	header.Set("Access-Control-Allow-Origin", "*")
	document, name, ok := s.NoteFiles.find(request.URL.Path)
	if !ok {
		http.Error(writer, "this address of a note's file is no longer valid; reload the note", http.StatusNotFound)
		return
	}
	if name == "" || strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	file, err := document.Open(name)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(writer, name+" is not in this note", http.StatusNotFound)
			return
		}
		writeArtifactError(writer, err)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		writeWebError(writer, err)
		return
	}
	if info.IsDir() {
		// Relative links of the page resolve from the directory only with a
		// slash at its end.
		http.Redirect(writer, request, (&url.URL{Path: path.Base(name) + "/"}).EscapedPath(), http.StatusFound)
		return
	}
	contentType := noteContentType(name)
	if contentType == "application/pdf" {
		header.Set("Content-Security-Policy", notePDFPolicy)
	}
	header.Set(headerContentType, contentType)
	if request.URL.Query().Get("download") == "1" {
		header.Set("Content-Disposition", "attachment; filename="+strconv.Quote(path.Base(name)))
	} else if strings.HasPrefix(contentType, "text/html") {
		page, err := io.ReadAll(io.LimitReader(file, notes.MaxDocumentBytes))
		if err != nil {
			writeWebError(writer, err)
			return
		}
		http.ServeContent(writer, request, "", info.ModTime(), bytes.NewReader(withNoteFrameScript(page)))
		return
	}
	http.ServeContent(writer, request, "", info.ModTime(), file)
}

// withNoteFrameScript puts note_frame.js before every other script of a page:
// at the start of its head, or where the page starts after its doctype.
func withNoteFrameScript(page []byte) []byte {
	start := bytes.ToLower(page[:min(len(page), 64<<10)])
	at := 0
	for _, tag := range []string{"<head", "<html", "<!doctype"} {
		found := bytes.Index(start, []byte(tag))
		if found < 0 || found+len(tag) >= len(start) || !bytes.ContainsAny(start[found+len(tag):found+len(tag)+1], "> \t\r\n") {
			continue
		}
		if end := bytes.IndexByte(start[found:], '>'); end >= 0 {
			at = found + end + 1
			break
		}
	}
	script := "<script>" + noteFrameJS + "</script>"
	return append(append(append(make([]byte, 0, len(page)+len(script)), page[:at]...), script...), page[at:]...)
}

// webNoteDocument is what GET /api/note-document answers: a document, its
// files, and the address they are under, which Files' paths complete.
type webNoteDocument struct {
	Entry string               `json:"entry"`
	Bytes int64                `json:"bytes"`
	Files []notes.DocumentFile `json:"files"`
	Base  string               `json:"base"`
}

// serveNoteDocument opens the document of the note that page and id name, or
// the one that its revision had.
func (s site) serveNoteDocument(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		methodNotAllowed(writer)
		return
	}
	query := request.URL.Query()
	revision := 0
	if query.Has("revision") {
		var err error
		if revision, err = strconv.Atoi(query.Get("revision")); err != nil || revision < 1 {
			writeWebError(writer, errors.New("revision must be a positive integer"))
			return
		}
	}
	document, err := notes.OpenDocument(s.BaseDir, query.Get("page"), query.Get("id"), revision)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	files, err := document.List()
	if err != nil {
		writeWebError(writer, err)
		return
	}
	writeWebJSON(writer, webNoteDocument{Entry: document.Entry, Bytes: document.Bytes, Files: files, Base: s.NoteFiles.ticket(document, time.Now())})
}

// notePageAssets are the page's own files, served beside it.
func notePageAssets() map[string]string {
	return map[string]string{
		"note_page.js": notePageJS, "note_page.css": notePageCSS,
		"highlight.min.js": highlightJS, "web_app_highlight.js": webAppHighlightJS,
		"web_app_markdown.js": webAppMarkdownJS, "web_app_previews.js": webAppPreviewsJS,
	}
}

func (s site) registerNotePageRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/note-document", s.serveNoteDocument)
	mux.HandleFunc("/api/note-app", s.serveNoteApp)
	mux.HandleFunc("GET /note/{$}", func(writer http.ResponseWriter, _ *http.Request) {
		nonce := setPagePolicy(writer)
		writer.Header().Set(headerContentType, "text/html; charset=utf-8")
		_, _ = io.WriteString(writer, strings.NewReplacer(
			scriptNonceSlot, scriptNonceAttribute(nonce), "__ROTARI_FAVICON_LINKS__", faviconLinks(),
		).Replace(notePageHTML))
	})
	for name, content := range notePageAssets() {
		mux.HandleFunc("GET /note/"+name, func(writer http.ResponseWriter, _ *http.Request) {
			writer.Header().Set(headerContentType, noteContentType(name))
			_, _ = io.WriteString(writer, content)
		})
	}
}
