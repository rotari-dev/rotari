package webui

import (
	"context"
	_ "embed"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/tableview"
)

// The Table viewer shows delimited and JSON Lines files as paged tables,
// Markdown and script text or PDF files as documents, an image, audio, or
// video file as one row with the file open, or a directory's files as rows.
// rotari web
// offers it under Launch with for an artifact and serves it under
// /tableview/. The page's own query names the source, for an artifact as a
// content request does; the page passes it through to its API requests and
// adds its own parameters (sep and header for a file, and format for one whose
// name has no registered format; view, pattern, expanded, group,
// suffix_sep, and incomplete for a directory; filters, sort, desc, offset,
// limit, base, and for a cell's media, text, or download, ref). /api/export takes the same
// parameters as /api/rows but for offset, limit, and base, since it writes every
// selected row and no media.

//go:embed assets/table_view.html
var tableViewHTML string

//go:embed assets/table_view.js
var tableViewJS string

//go:embed assets/table_view_panes.js
var tableViewPanesJS string

//go:embed assets/table_view_windows.js
var tableViewWindowsJS string

//go:embed assets/table_view.css
var tableViewCSS string

// tableViewSource is what a viewer request names.
type tableViewSource struct {
	target    tableview.Target
	directory bool
	// name titles the page and trail places it, outermost first.
	name  string
	trail []string
	// download links the file's download, relative to the page; "" offers
	// none.
	download string
}

// tableView serves the viewer for the sources resolve finds.
type tableView struct {
	resolve func(*http.Request) (tableViewSource, error)
	// stylesheets are linked before the viewer's own styles: the fonts and
	// design tokens the rest of the Web UI uses.
	stylesheets []string
	// editable says whether a request may edit files; nil is never.
	editable func(*http.Request) bool
	// baseDirs are the basedirs known, which no change to files may take along.
	baseDirs func() []string
}

func (view tableView) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(writer http.ResponseWriter, request *http.Request) {
		if _, err := view.resolve(request); err != nil {
			writeArtifactError(writer, err)
			return
		}
		nonce := setPagePolicy(writer)
		writer.Header().Set(headerContentType, "text/html; charset=utf-8")
		_, _ = writer.Write([]byte(tableViewPage(view.stylesheets, "", nonce, view.mayEdit(request))))
	})
	mux.HandleFunc("GET /table_view.js", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
		_, _ = writer.Write([]byte(tableViewJS))
	})
	mux.HandleFunc("GET /table_view_panes.js", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
		_, _ = writer.Write([]byte(tableViewPanesJS))
	})
	mux.HandleFunc("GET /table_view_windows.js", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
		_, _ = writer.Write([]byte(tableViewWindowsJS))
	})
	mux.HandleFunc("GET /table_view_editor.js", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
		_, _ = writer.Write([]byte(tableViewEditorJS))
	})
	mux.HandleFunc("GET /table_view_files.js", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
		_, _ = writer.Write([]byte(tableViewFilesJS))
	})
	mux.HandleFunc("GET /codemirror.min.js", serveCodeMirror)
	mux.HandleFunc("GET /codemirror-license.txt", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/plain; charset=utf-8")
		_, _ = writer.Write([]byte(codeMirrorLicense))
	})
	mux.HandleFunc("GET /api/edit", view.serveEdit)
	mux.HandleFunc("PUT /api/edit", view.serveEdit)
	mux.HandleFunc("POST /api/files", view.serveFileChange)
	mux.HandleFunc("GET /web_app_highlight.js", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
		_, _ = writer.Write([]byte(webAppHighlightJS))
	})
	mux.HandleFunc("GET /highlight.min.js", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
		_, _ = writer.Write([]byte(highlightJS))
	})
	mux.HandleFunc("GET /highlightjs-license.txt", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/plain; charset=utf-8")
		_, _ = writer.Write([]byte(highlightLicense))
	})
	mux.HandleFunc("GET /web_app_previews.js", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
		_, _ = writer.Write([]byte(webAppPreviewsJS))
	})
	mux.HandleFunc("GET /web_app_markdown.js", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
		_, _ = writer.Write([]byte(webAppMarkdownJS))
	})
	mux.HandleFunc("GET /web_app_highlight.css", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(webAppHighlightCSS))
	})
	mux.HandleFunc("GET /table_view.css", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(tableViewCSS))
	})
	mux.HandleFunc("GET /api/info", func(writer http.ResponseWriter, request *http.Request) {
		source, err := view.resolve(request)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		info, err := tableViewInfoOf(source)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		noStore(writer)
		writeWebJSON(writer, info)
	})
	mux.HandleFunc("GET /api/rows", func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		source, err := view.resolve(request)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		table, filters, sort, err := openTableViewSelection(source, query)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		page, err := table.Page(tableview.Query{Filters: filters, Sort: sort, Offset: intParam(query, "offset"), Limit: intParam(query, "limit"), Base: query.Get("base")})
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		noStore(writer)
		writeWebJSON(writer, page)
	})
	mux.HandleFunc("GET /api/export", func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		source, err := view.resolve(request)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		for _, name := range []string{"offset", "limit", "base"} {
			if query.Has(name) {
				writeArtifactError(writer, fmt.Errorf("%s does not apply to an export, which writes every selected row and no media", name))
				return
			}
		}
		table, filters, sort, err := openTableViewSelection(source, query)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		export, err := table.PrepareExport(filters, sort)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		noStore(writer)
		writer.Header().Set(headerContentType, "application/octet-stream")
		writer.Header().Set("Content-Disposition", tableViewExportDisposition(source))
		streamTableViewExport(writer, request, export)
	})
	mux.HandleFunc("GET /api/media", func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		source, err := view.resolve(request)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		serveTableViewMedia(writer, request, source, query)
	})
	mux.HandleFunc("GET /api/download", func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		source, err := view.resolve(request)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		serveTableViewDownload(writer, request, source, query.Get("base"), query.Get("ref"))
	})
	mux.HandleFunc("GET /api/text", func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		source, err := view.resolve(request)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		serveTableViewText(writer, source, query)
	})
	mux.HandleFunc("GET /api/describe", func(writer http.ResponseWriter, request *http.Request) {
		query := request.URL.Query()
		source, err := view.resolve(request)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		table, err := openTableView(source, query)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		filters, err := tableview.ParseConditions(query.Get("filters"))
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		description, err := table.Describe(filters)
		if err != nil {
			writeArtifactError(writer, err)
			return
		}
		noStore(writer)
		writeWebJSON(writer, description)
	})
	return mux
}

// tableViewPage is the viewer's page, linking stylesheets before its own
// and running scripts, a static snapshot's, before its own. nonce is as for
// composeWebPage. editing offers Edit on its text files.
func tableViewPage(stylesheets []string, scripts, nonce string, editing bool) string {
	var links strings.Builder
	for _, href := range stylesheets {
		links.WriteString(`<link rel="stylesheet" href="` + html.EscapeString(href) + `" />`)
	}
	editingAttribute := ""
	if editing {
		editingAttribute = ` data-editing="true"`
	}
	return strings.NewReplacer(
		tableViewEditingSlot, editingAttribute,
		scriptNonceSlot, scriptNonceAttribute(nonce),
		"__ROTARI_FAVICON_LINKS__", faviconLinks(),
		"__ROTARI_STYLESHEETS__", links.String(),
		"__ROTARI_STATIC_SCRIPTS__", scripts,
	).Replace(tableViewHTML)
}

// tableViewInfo is the /api/info response: what the page shows before any
// rows.
type tableViewInfo struct {
	Name       string   `json:"name"`
	Trail      []string `json:"trail,omitempty"`
	Kind       string   `json:"kind"`
	Format     string   `json:"format,omitempty"`
	Preview    string   `json:"preview,omitempty"`
	PreviewRef string   `json:"preview_ref,omitempty"`
	Size       int64    `json:"size"`
	Download   string   `json:"download,omitempty"`
	// Separator is the one a file's extension suggests.
	Separator string `json:"separator,omitempty"`
	// Detected, Properties, and Binary are what the contents of a file of an
	// unregistered format say: a media format with its properties, and that the
	// file is not text.
	Detected   string                `json:"detected,omitempty"`
	Properties *tableview.Properties `json:"properties,omitempty"`
	Binary     bool                  `json:"binary,omitempty"`
	Bases      []tableview.Base      `json:"bases"`
	// Static, set only in a static snapshot, says what the page cannot
	// change there.
	Static string `json:"static,omitempty"`
}

func tableViewInfoOf(source tableViewSource) (tableViewInfo, error) {
	info, err := source.target.Stat()
	if err != nil {
		return tableViewInfo{}, err
	}
	view := tableViewInfo{Name: source.name, Trail: source.trail, Kind: "file", Size: info.Size(),
		Download: source.download, Bases: source.target.AllBases(source.directory)}
	if source.directory {
		view.Kind, view.Size = "directory", 0
		return view, nil
	}
	view.PreviewRef = filepath.Base(source.target.Path)
	if preview := tableview.DocumentPreview(source.target.Path); preview != "" {
		view.Preview = preview
	} else if tableview.MediaKind(source.target.Path) == "pdf" {
		view.Preview = "pdf"
	} else if tableview.IsMediaFile(source.target.Path) {
		// A media file is one row, which the page shows with the file open.
		view.Format = "media"
		view.Preview = tableview.MediaKind(source.target.Path)
	} else if strings.EqualFold(filepath.Ext(source.target.Path), ".jsonl") {
		view.Format = "jsonl"
	} else if !tableview.IsRegistered(filepath.Base(source.target.Path)) {
		// The page asks for the format, suggesting what the contents say, instead
		// of guessing one. The preview names the file for a choice that shows it
		// in a pane.
		contents, err := source.target.Detect()
		if err != nil {
			return tableViewInfo{}, err
		}
		view.Detected, view.Properties, view.Binary = contents.Format, contents.Properties, contents.Binary
		view.Format = formatUnregistered
		view.Separator = suggestedSeparator(source.target.Path)
	} else {
		view.Separator = suggestedSeparator(source.target.Path)
	}
	return view, nil
}

// formatUnregistered is the info format of a file whose name does not say how
// to open it.
const formatUnregistered = "unregistered"

// suggestedSeparator is the separator a delimited file's extension implies.
func suggestedSeparator(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".tsv", ".tab":
		return "\t"
	case ".psv":
		return "|"
	case ".scp", ".lst", ".list":
		return " "
	}
	return ","
}

// openTableView reads a source as its query asks: a directory with view,
// pattern, expanded, group, suffix_sep, and incomplete; or a delimited file
// with sep and header. JSON Lines and media files have no extra parameters,
// and documents no rows. A file of an unregistered format also takes format:
// delimited (the default, which sep still has to describe) or jsonl.
// Parameters that do not apply are refused, not ignored.
func openTableView(source tableViewSource, query url.Values) (*tableview.Table, error) {
	directoryParams, fileParams := []string{"view", "pattern", "expanded", "group", "suffix_sep", "incomplete"}, []string{"sep", "header", "format"}
	given, other := fileParams, directoryParams
	if source.directory {
		given, other = directoryParams, fileParams
	}
	for _, name := range other {
		if query.Has(name) {
			return nil, fmt.Errorf("%s does not apply to a %s; it takes %s", name, map[bool]string{true: "directory", false: "file"}[source.directory], strings.Join(given, ", "))
		}
	}
	if source.directory {
		listing := tableview.Listing{Pattern: query.Get("pattern"), Expanded: query["expanded"], View: query.Get("view"), Group: query.Get("group"), SuffixSeparator: query.Get("suffix_sep")}
		switch query.Get("incomplete") {
		case "", "0":
		case "1":
			listing.Incomplete = true
		default:
			return nil, fmt.Errorf("incomplete must be 1 or 0")
		}
		return tableview.OpenDirectory(source.target, listing)
	}
	if preview := tableview.DocumentPreview(source.target.Path); preview != "" {
		if preview == "markdown" {
			return nil, fmt.Errorf("%s is a Markdown document; it has no table rows", source.name)
		}
		return nil, fmt.Errorf("%s is a text document; it has no table rows", source.name)
	}
	if tableview.MediaKind(source.target.Path) == "pdf" {
		return nil, fmt.Errorf("%s is a PDF document; it has no table rows", source.name)
	}
	if tableview.IsMediaFile(source.target.Path) {
		for _, name := range fileParams {
			if query.Has(name) {
				return nil, fmt.Errorf("%s does not apply to an image, audio, or video file", name)
			}
		}
		return tableview.OpenMediaFile(source.target)
	}
	jsonLines := strings.EqualFold(filepath.Ext(source.target.Path), ".jsonl")
	if query.Has("format") {
		if tableview.IsRegistered(filepath.Base(source.target.Path)) {
			return nil, fmt.Errorf("format applies only to a file of an unregistered format; the name of %s says how to open it", source.name)
		}
		switch query.Get("format") {
		case "delimited":
		case "jsonl":
			jsonLines = true
		default:
			return nil, fmt.Errorf("format must be delimited or jsonl")
		}
	}
	if !tableview.IsRegistered(filepath.Base(source.target.Path)) {
		contents, err := source.target.Detect()
		if err != nil {
			return nil, err
		}
		if contents.Binary {
			return nil, fmt.Errorf("%s is a binary file; it has no table rows", source.name)
		}
	}
	if jsonLines {
		if query.Has("sep") {
			return nil, fmt.Errorf("sep does not apply to a JSON Lines file")
		}
		if query.Has("header") {
			return nil, fmt.Errorf("header does not apply to a JSON Lines file")
		}
		return tableview.OpenJSONLines(source.target)
	}
	separator, size := utf8.DecodeRuneInString(query.Get("sep"))
	if size == 0 || size != len(query.Get("sep")) {
		return nil, fmt.Errorf("sep must be one character")
	}
	header := true
	switch query.Get("header") {
	case "", "1":
	case "0":
		header = false
	default:
		return nil, fmt.Errorf("header must be 1 or 0")
	}
	return tableview.OpenFile(source.target, tableview.Format{Separator: separator, Header: header})
}

// serveTableViewMedia streams the image, audio, video, or PDF file a cell
// names, inline and with range requests so media can seek, with the same
// headers as an artifact's content. format names the media format to serve a file
// of an unregistered format as.
func serveTableViewMedia(writer http.ResponseWriter, request *http.Request, source tableViewSource, query url.Values) {
	ref := query.Get("ref")
	path, contentType, err := resolveTableViewMedia(source, query)
	if err != nil {
		writeArtifactError(writer, err)
		return
	}
	file, info, err := openTableViewFile(source, path, ref)
	if err != nil {
		writeArtifactError(writer, err)
		return
	}
	defer file.Close()
	noStore(writer)
	writer.Header().Set(headerContentType, contentType)
	http.ServeContent(writer, request, "", info.ModTime(), file)
}

// resolveTableViewMedia is the path of the media file a request names, and the
// content type its name or, for an unregistered format, the request gives it.
func resolveTableViewMedia(source tableViewSource, query url.Values) (string, string, error) {
	base, ref := query.Get("base"), query.Get("ref")
	if !query.Has("format") {
		path, err := source.target.ResolveMedia(source.directory, base, ref)
		return path, tableview.MediaTypes[strings.ToLower(filepath.Ext(path))], err
	}
	path, err := source.target.ResolvePath(source.directory, base, ref)
	if err != nil {
		return "", "", err
	}
	if tableview.IsRegistered(filepath.Base(path)) {
		return "", "", fmt.Errorf("format applies only to a file of an unregistered format; the name of %s says how to open it", ref)
	}
	contentType, ok := tableview.MediaFormatType(query.Get("format"))
	if !ok {
		return "", "", fmt.Errorf("format must be an image, audio, video, or PDF format, such as png or wav")
	}
	return path, contentType, nil
}

// serveTableViewDownload saves any file a cell names, as /api/text can read one.
func serveTableViewDownload(writer http.ResponseWriter, request *http.Request, source tableViewSource, base, ref string) {
	path, err := source.target.ResolvePath(source.directory, base, ref)
	if err != nil {
		writeArtifactError(writer, err)
		return
	}
	file, info, err := openTableViewFile(source, path, ref)
	if err != nil {
		writeArtifactError(writer, err)
		return
	}
	defer file.Close()
	noStore(writer)
	writer.Header().Set(headerContentType, "application/octet-stream")
	writer.Header().Set("Content-Disposition", attachmentDisposition(filepath.Base(path)))
	http.ServeContent(writer, request, "", info.ModTime(), file)
}

// openTableViewFile opens a resolved path under the source's roots, if it is a
// regular file.
func openTableViewFile(source tableViewSource, path, ref string) (*os.File, os.FileInfo, error) {
	if state.IsSavedEnvironmentFile(path) {
		return nil, nil, fmt.Errorf("%w: %s holds the values of a run's environment", errNotServed, ref)
	}
	file, err := source.target.Open(path)
	if err != nil {
		return nil, nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		file.Close()
		return nil, nil, fmt.Errorf("%s is not a regular file", ref)
	}
	return file, info, nil
}

// serveTableViewText returns one page of any file a cell names as text, as
// an artifact's text is read: ref and base name it as for media, and from
// and offset choose the page. A binary file is refused.
func serveTableViewText(writer http.ResponseWriter, source tableViewSource, query url.Values) {
	path, err := source.target.ResolvePath(source.directory, query.Get("base"), query.Get("ref"))
	if err != nil {
		writeArtifactError(writer, err)
		return
	}
	file, info, err := openTableViewFile(source, path, query.Get("ref"))
	if err != nil {
		writeArtifactError(writer, err)
		return
	}
	defer file.Close()
	page, err := readTextPage(file, info.Size(), query.Get("from"), query.Get("offset"))
	if err != nil {
		writeWebError(writer, err)
		return
	}
	noStore(writer)
	writeWebJSON(writer, page)
}

// tableViewSort reads sort, a column counted from 0, and desc=1.
// openTableViewSelection opens a request's table, with the rows it selects.
func openTableViewSelection(source tableViewSource, query url.Values) (*tableview.Table, []tableview.Condition, *tableview.Sort, error) {
	table, err := openTableView(source, query)
	if err != nil {
		return nil, nil, nil, err
	}
	filters, err := tableview.ParseConditions(query.Get("filters"))
	if err != nil {
		return nil, nil, nil, err
	}
	sort, err := tableViewSort(query)
	if err != nil {
		return nil, nil, nil, err
	}
	return table, filters, sort, nil
}

// tableViewExportDisposition names an export after its source.
func tableViewExportDisposition(source tableViewSource) string {
	name := filepath.Base(source.target.Path)
	if source.directory {
		name += ".export.csv"
	} else {
		extension := filepath.Ext(name)
		name = strings.TrimSuffix(name, extension) + ".export" + extension
	}
	return attachmentDisposition(name)
}

// attachmentDisposition saves a response as name. Names are arbitrary strings, so
// the header encodes them.
func attachmentDisposition(name string) string {
	if value := mime.FormatMediaType("attachment", map[string]string{"filename": name}); value != "" {
		return value
	}
	return "attachment"
}

// tableViewExportStream is what streamTableViewExport writes.
type tableViewExportStream interface {
	Stream(ctx context.Context, writer io.Writer) error
}

// streamTableViewExport writes an export. The status has gone by the time a read
// fails, so it aborts the connection: the browser then reports a failed download
// rather than keeping a short file.
func streamTableViewExport(writer http.ResponseWriter, request *http.Request, export tableViewExportStream) {
	if err := export.Stream(request.Context(), writer); err != nil {
		if request.Context().Err() == nil {
			log.Printf("table viewer export: %v", err)
		}
		panic(http.ErrAbortHandler)
	}
}

func tableViewSort(query url.Values) (*tableview.Sort, error) {
	if query.Get("sort") == "" {
		if query.Get("desc") != "" {
			return nil, fmt.Errorf("desc needs sort")
		}
		return nil, nil
	}
	column, err := strconv.Atoi(query.Get("sort"))
	if err != nil {
		return nil, fmt.Errorf("sort must be a column number")
	}
	switch query.Get("desc") {
	case "", "0":
		return &tableview.Sort{Column: column}, nil
	case "1":
		return &tableview.Sort{Column: column, Descending: true}, nil
	}
	return nil, fmt.Errorf("desc must be 1 or 0")
}

// intParam is an integer query parameter; a malformed one is -1, which
// every caller rejects.
func intParam(query url.Values, name string) int {
	text := query.Get(name)
	if text == "" {
		return 0
	}
	value, err := strconv.Atoi(text)
	if err != nil {
		return -1
	}
	return value
}

// artifactTableView resolves a viewer request for an artifact: the query
// names it as a content request does. Media paths in its cells resolve
// from the basedir by default, or the job's working directory. follow is
// followsLinks for the request.
func (s site) artifactTableView(baseDir string, query url.Values, follow bool) (tableViewSource, error) {
	resolved, err := s.resolveArtifactRequest(baseDir, query, follow)
	if err != nil {
		return tableViewSource{}, err
	}
	target := tableview.Target{Path: filepath.Join(resolved.root, resolved.relative), Roots: resolved.roots, FollowLinks: follow}
	if absolute, err := filepath.Abs(baseDir); err == nil {
		target.Bases = append(target.Bases, tableview.Base{ID: "basedir", Label: "basedir", Path: absolute})
	}
	if filepath.IsAbs(resolved.listing.WorkingDirectory) {
		target.Bases = append(target.Bases, tableview.Base{ID: "wd", Label: "job's working directory", Path: resolved.listing.WorkingDirectory})
	}
	info, err := target.Stat()
	if err != nil {
		return tableViewSource{}, err
	}
	name := resolved.entry.DisplayPath
	if child := query.Get("child"); child != "" {
		name = strings.TrimSuffix(name, "/") + "/" + child
	}
	source := tableViewSource{target: target, directory: info.IsDir(), name: name,
		trail: []string{query.Get("project_name"), query.Get("run_id"), query.Get("job_id")}}
	if !source.directory {
		download := url.Values{"download": {"1"}}
		for _, key := range []string{"project_name", "run_id", "job_id", "attempt_id", "entry", "child"} {
			if value := query.Get(key); value != "" {
				download.Set(key, value)
			}
		}
		source.download = "../api/artifact-file?" + download.Encode()
	}
	return source, nil
}

// TableViewPort is the port rotari tableview listens on unless told
// otherwise, next to the Web UI's.
const TableViewPort = DefaultPort + 1

// TableViewHandler serves the Table viewer for one table, document, or
// directory named on the command line (rotari tableview), with the fonts
// and design tokens its page links. It reads only under that directory, or
// the file's: the only root, and the only base media paths resolve from.
// For a directory, the query's child names a file or directory inside it
// to show instead, as for an artifact.
func TableViewHandler(path string) (http.Handler, error) {
	source, err := commandTableViewSource(path)
	if err != nil {
		return nil, err
	}
	view := tableView{
		resolve: func(request *http.Request) (tableViewSource, error) {
			return source.child(request.URL.Query().Get("child"))
		},
		stylesheets: []string{"/web_fonts.css", "/web_tokens.css", "/web_app_highlight.css"},
	}
	mux := http.NewServeMux()
	mux.Handle("/", view.handler())
	mux.HandleFunc("/fonts/", serveWebFont)
	mux.HandleFunc("/web_fonts.css", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(fontFaceCSS("/fonts/")))
	})
	mux.HandleFunc("/web_tokens.css", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(webTokensCSS))
	})
	mux.HandleFunc("/web_app_highlight.css", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set(headerContentType, "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(webAppHighlightCSS))
	})
	return mux, nil
}

// commandTableViewSource is the source rotari tableview names: path, read
// only under that directory, or the file's.
func commandTableViewSource(path string) (tableViewSource, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return tableViewSource{}, err
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return tableViewSource{}, err
	}
	root := absolute
	if !info.IsDir() {
		root = filepath.Dir(absolute)
	}
	return tableViewSource{target: tableview.Target{Path: absolute, Roots: []string{root}}, directory: info.IsDir(), name: path}, nil
}

// child is the file or directory child names inside a command's directory,
// read under the same root; "" is the source itself.
func (source tableViewSource) child(child string) (tableViewSource, error) {
	if child == "" {
		return source, nil
	}
	if !source.directory {
		return tableViewSource{}, fmt.Errorf("child applies only to a directory; %s is a file", source.name)
	}
	if err := checkChild(child); err != nil {
		return tableViewSource{}, err
	}
	target := tableview.Target{Path: filepath.Join(source.target.Path, child), Roots: source.target.Roots, FollowLinks: source.target.FollowLinks}
	info, err := target.Stat()
	if err != nil {
		return tableViewSource{}, err
	}
	name := strings.TrimSuffix(source.name, "/") + "/" + filepath.ToSlash(child)
	return tableViewSource{target: target, directory: info.IsDir(), name: name}, nil
}
