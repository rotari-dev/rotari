package webui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/periodic"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

// A static demo (rotari web --static-dir DIR --static-demo, which the
// published demo uses and the CLI does not list) is a static export that also
// shows pages the live server computes: Home, Usage, Host report, Scheduled, duration estimates,
// stickies, the inbox, and example History searches, and opens the
// exported tables in the Table viewer, in tabs. The export asks the read-only live handler for a
// fixed list of read requests and keeps each answer; the pages' fetch shim
// (web_static_bootstrap.js) answers those requests with them, and a read
// request that was not recorded with an error that says so. A plain static
// export records nothing and keeps showing none of these pages.

// staticRecordingsFile holds the recordings at the export root. Every page
// loads it by a relative path, so the answers are written once, not into each
// page as the rest of the bootstrap is.
const staticRecordingsFile = "static-recorded.js"

// staticRecording is the live server's answer to one recorded request.
type staticRecording struct {
	Status      int    `json:"status"`
	ContentType string `json:"content_type,omitempty"`
	Body        string `json:"body"`
}

// staticRecordingIgnoredParams are query parameters left out of a recording's
// key: the page computes them from the current time (Home's activity window)
// or asks for fresh data, and the recorded answer stands for any value.
var staticRecordingIgnoredParams = map[string]bool{"from": true, "to": true, "refresh": true}

// staticRecordingKey names a GET request by its /api/ path and its sorted
// query without the ignored parameters. staticRecordingKey in
// web_static_bootstrap.js builds the same key from the page's request.
func staticRecordingKey(target string) (string, error) {
	parsed, err := url.Parse(target)
	if err != nil {
		return "", err
	}
	index := strings.Index(parsed.Path, "/api/")
	if index < 0 {
		return "", fmt.Errorf("recorded request %q is not an API request", target)
	}
	query := parsed.Query()
	names := make([]string, 0, len(query))
	for name := range query {
		if !staticRecordingIgnoredParams[name] {
			names = append(names, name)
		}
	}
	// Parameters are sorted by name; a repeated one keeps its values in
	// order, since Usage's first and second grouping are both "by".
	sort.Strings(names)
	var pairs []string
	for _, name := range names {
		for _, value := range query[name] {
			pairs = append(pairs, staticRecordingKeyEscaper.Replace(name)+"="+staticRecordingKeyEscaper.Replace(value))
		}
	}
	return parsed.Path[index:] + "?" + strings.Join(pairs, "&"), nil
}

// staticRecordingKeyEscaper escapes only what would make a key ambiguous, so
// the page's script, which uses the same three replacements, builds the same
// key whatever else a value holds.
var staticRecordingKeyEscaper = strings.NewReplacer("%", "%25", "&", "%26", "=", "%3D")

// staticDemoUsageGroupings are the Usage groupings recorded for every state
// directory and window: the page's default, each tag key alone, and the
// pairs a visitor is most likely to try.
var staticDemoUsageGroupings = [][]string{
	{"project"},
	{"job-name"},
	{"run-id"},
	{"project", "job-name"},
	{"project", "run-id"},
}

// staticDemoHostsWindows are the recorded Host report windows: the default
// (no since) and the page's other choices.
var staticDemoHostsWindows = []string{"", "1d", "30d"}

// staticDemoUsageWindows are the recorded Usage windows: the default (no
// since parameter, 30 days) and the page's other presets.
var staticDemoUsageWindows = []string{"", "7d", "90d"}

// staticDemoRequests lists the read requests a static demo records for the
// exported state directory, with its ID basedirID.
func staticDemoRequests(basedirID string, state webprojection.State) []string {
	requests := []string{
		"/api/server",
		"/api/projects?" + url.Values{"basedir_id": {basedirID}}.Encode(),
		"/api/notifications?" + url.Values{"basedirs": {basedirID}}.Encode(),
		"/api/stickies",
		"/api/stickies?all_basedirs=1",
		"/api/schedules",
		"/api/probe-hosts",
		"/api/clusters",
	}
	usage := func(by []string, values url.Values) string {
		query := url.Values{"attempts": {"true"}}
		for key, value := range values {
			query[key] = value
		}
		query["by"] = by
		return "/api/usage?" + query.Encode()
	}
	// The sidebar's Usage link has no state directory; the project and run
	// pages' links, and the page's own picker, name it.
	for _, basedir := range []string{"", basedirID} {
		for _, since := range staticDemoUsageWindows {
			for _, by := range staticDemoUsageGroupings {
				values := url.Values{}
				if basedir != "" {
					values.Set("basedir", basedir)
				}
				if since != "" {
					values.Set("since", since)
				}
				requests = append(requests, usage(by, values))
			}
		}
	}
	// Host report, from the sidebar (no state directory) or with the page's
	// state directory choice, for each window, and for each project.
	hosts := func(values url.Values) string {
		if len(values) == 0 {
			return "/api/hosts"
		}
		return "/api/hosts?" + values.Encode()
	}
	for _, basedir := range []string{"", basedirID} {
		for _, since := range staticDemoHostsWindows {
			values := url.Values{}
			if basedir != "" {
				values.Set("basedir", basedir)
			}
			if since != "" {
				values.Set("since", since)
			}
			requests = append(requests, hosts(values))
		}
	}
	for _, queue := range state.Queues {
		requests = append(requests, hosts(url.Values{"project": {queue.QueueName}}))
	}
	for _, queue := range state.Queues {
		project := url.Values{"project_name": {queue.QueueName}}.Encode()
		requests = append(requests,
			"/api/project?"+project,
			"/api/queue-estimates?"+project,
		)
		for _, basedir := range []string{"", basedirID} {
			values := url.Values{"project": {queue.QueueName}}
			if basedir != "" {
				values.Set("basedir", basedir)
			}
			for _, by := range staticDemoUsageGroupings[:3] {
				requests = append(requests, usage(by, values))
			}
		}
		for _, run := range queue.Runs {
			values := url.Values{"basedir": {basedirID}, "project": {queue.QueueName}, "run": {run.RunID}}
			for _, by := range staticDemoUsageGroupings[:3] {
				requests = append(requests, usage(by, values))
			}
		}
	}
	return requests
}

// staticDemoSearchPath is the one POST a demo records: a History search, which
// reads.
const staticDemoSearchPath = "/api/history-search"

// staticDemoSearchPageSize is the number of rows a History search page asks
// for (historySearchRequestFromForm in web_app_search.js).
const staticDemoSearchPageSize = 50

// staticDemoSearch is an example History search, as the file of
// --static-demo-searches gives it: what a visitor would choose in the page's
// form. The search range is the exported state directory, narrowed to
// Project when it is set.
type staticDemoSearch struct {
	Label         string                              `json:"label"`
	Project       string                              `json:"project,omitempty"`
	Target        string                              `json:"target"`
	CaseSensitive bool                                `json:"case_sensitive,omitempty"`
	Fuzzy         bool                                `json:"fuzzy,omitempty"`
	Filters       []webprojection.HistorySearchFilter `json:"filters"`
}

// staticDemoSearchBody is the body the History search form sends
// (historySearchRequestFromForm and historySearchExecute in
// web_app_search.js) with every field it always sends present, so its key
// is the key of the form's request.
type staticDemoSearchBody struct {
	Scopes        []webprojection.HistorySearchScope  `json:"scopes"`
	Target        string                              `json:"target"`
	CaseSensitive bool                                `json:"case_sensitive"`
	Fuzzy         bool                                `json:"fuzzy"`
	Filters       []webprojection.HistorySearchFilter `json:"filters"`
	Limit         int                                 `json:"limit"`
	Offset        int                                 `json:"offset"`
}

// staticDemoSearchExample is an example the demo's History search page
// offers: its label and the first page's request, which the page puts in its
// form.
type staticDemoSearchExample struct {
	Label   string               `json:"label"`
	Request staticDemoSearchBody `json:"request"`
}

// staticDemoRecordings are what a demo records: the answers by request key,
// and the History search examples whose answers are among them.
type staticDemoRecordings struct {
	answers  map[string]staticRecording
	searches []staticDemoSearchExample
}

// readStaticDemoSearches reads the example searches of --static-demo-searches
// and checks that the History search form can express each one, since the
// page fills the form with it and searches through the form.
func readStaticDemoSearches(path string) ([]staticDemoSearch, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("static demo searches: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var searches []staticDemoSearch
	if err := decoder.Decode(&searches); err != nil {
		return nil, fmt.Errorf("static demo searches %s: %w", path, err)
	}
	for index, search := range searches {
		if err := search.validate(); err != nil {
			return nil, fmt.Errorf("static demo searches %s: search %d: %w", path, index+1, err)
		}
	}
	return searches, nil
}

func (search staticDemoSearch) validate() error {
	if strings.TrimSpace(search.Label) == "" {
		return fmt.Errorf("label is empty")
	}
	switch search.Target {
	case "project", "run", "job":
	default:
		return fmt.Errorf("target %q is not project, run, or job", search.Target)
	}
	if len(search.Filters) == 0 {
		return fmt.Errorf("no conditions")
	}
	for index, filter := range search.Filters {
		// The form trims each word and sends no join for its first condition.
		if filter.Word == "" || filter.Word != strings.TrimSpace(filter.Word) {
			return fmt.Errorf("condition %d: the word %q is empty or has surrounding space", index+1, filter.Word)
		}
		if index == 0 && filter.Join != "" {
			return fmt.Errorf("condition 1 has a join")
		}
		if index > 0 && filter.Join != "and" && filter.Join != "or" {
			return fmt.Errorf("condition %d: join %q is not and or or", index+1, filter.Join)
		}
	}
	return webprojection.ValidateHistorySearchRequest(webprojection.HistorySearchRequest{
		Target: search.Target, CaseSensitive: search.CaseSensitive, Fuzzy: search.Fuzzy,
		Filters: search.Filters, Limit: staticDemoSearchPageSize,
	})
}

// body is the search's request for the rows from offset in the state
// directory basedirID.
func (search staticDemoSearch) body(basedirID string, offset int) staticDemoSearchBody {
	return staticDemoSearchBody{
		Scopes:        []webprojection.HistorySearchScope{{BaseDirID: basedirID, ProjectName: search.Project}},
		Target:        search.Target,
		CaseSensitive: search.CaseSensitive,
		Fuzzy:         search.Fuzzy,
		Filters:       search.Filters,
		Limit:         staticDemoSearchPageSize,
		Offset:        offset,
	}
}

// staticRecordingBodyKey names a POST by its /api/ path and its JSON body
// with object keys sorted. staticRecordingBodyKey in web_static_bootstrap.js
// builds the same key from the page's request: both write keys in sorted
// order, numbers as they are, and strings with < > & unescaped.
func staticRecordingBodyKey(path string, body []byte) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", fmt.Errorf("recorded request body for %s: %w", path, err)
	}
	var canonical bytes.Buffer
	encoder := json.NewEncoder(&canonical)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", err
	}
	return "POST " + path + " " + strings.TrimSuffix(canonical.String(), "\n"), nil
}

// staticDemoSearchOptions lists the History search form's range choices for
// the state directory and each of its projects, and its diagnosis choices.
func staticDemoSearchOptions(basedirID string, state webprojection.State) []string {
	requests := []string{
		"/api/history-search-diagnoses",
		"/api/history-search-options?" + url.Values{"basedir_id": {basedirID}}.Encode(),
	}
	for _, queue := range state.Queues {
		requests = append(requests, "/api/history-search-options?"+url.Values{"basedir_id": {basedirID}, "project_name": {queue.QueueName}}.Encode())
	}
	return requests
}

// recordStaticDemoSearch records every page of search's answer and returns
// the example the page offers. A search that finds nothing fails: the demo
// would offer an example that shows nothing.
func recordStaticDemoSearch(handler http.Handler, basedirID string, search staticDemoSearch, recordings map[string]staticRecording) (staticDemoSearchExample, error) {
	for offset := 0; ; offset += staticDemoSearchPageSize {
		body, err := json.Marshal(search.body(basedirID, offset))
		if err != nil {
			return staticDemoSearchExample{}, err
		}
		key, err := staticRecordingBodyKey(staticDemoSearchPath, body)
		if err != nil {
			return staticDemoSearchExample{}, err
		}
		request := httptest.NewRequest(http.MethodPost, staticDemoSearchPath, bytes.NewReader(body))
		request.Header.Set(headerContentType, "application/json")
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			return staticDemoSearchExample{}, fmt.Errorf("static demo: the example search %q answered %d: %s", search.Label, response.Code, strings.TrimSpace(response.Body.String()))
		}
		var answer struct {
			Total int `json:"total"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &answer); err != nil {
			return staticDemoSearchExample{}, fmt.Errorf("static demo: the example search %q: %w", search.Label, err)
		}
		if answer.Total == 0 {
			return staticDemoSearchExample{}, fmt.Errorf("static demo: the example search %q finds nothing", search.Label)
		}
		recordings[key] = staticRecording{
			Status:      response.Code,
			ContentType: response.Header().Get(headerContentType),
			Body:        response.Body.String(),
		}
		if offset+staticDemoSearchPageSize >= answer.Total {
			break
		}
	}
	return staticDemoSearchExample{Label: search.Label, Request: search.body(basedirID, 0)}, nil
}

// recordStaticDemo asks a read-only live handler for each of the demo's
// requests and keeps its answer under the request's key. Every request must
// be answered with success: a failure means the demo would show an error on
// a page it claims to show, so it fails the export.
func (s site) recordStaticDemo(state webprojection.State) (*staticDemoRecordings, error) {
	var searches []staticDemoSearch
	if s.StaticDemoSearches != "" {
		var err error
		if searches, err = readStaticDemoSearches(s.StaticDemoSearches); err != nil {
			return nil, err
		}
	}
	options := s.Options
	options.AllowControl = false
	options.AuthEnabled = false
	options.StaticDemo = false
	// The Scheduled page shows its tasks as a server that runs them does; this
	// scheduler has none to run and only says when it looked.
	options.Scheduler = periodic.New()
	options.Scheduler.Pass()
	live := newSite(options)
	live.notificationSession = s.notificationSession
	var basedirID string
	for _, entry := range live.basedirEntries() {
		if entry.Current {
			basedirID = entry.ID
		}
	}
	if basedirID == "" {
		return nil, fmt.Errorf("static demo: the exported state directory %s has no ID", s.BaseDir)
	}
	handler := live.baseHandler()
	recordings := map[string]staticRecording{}
	targets := staticDemoRequests(basedirID, state)
	if len(searches) > 0 {
		targets = append(targets, staticDemoSearchOptions(basedirID, state)...)
	}
	for _, target := range targets {
		key, err := staticRecordingKey(target)
		if err != nil {
			return nil, err
		}
		request := httptest.NewRequest(http.MethodGet, target, nil)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			return nil, fmt.Errorf("static demo: %s answered %d: %s", target, response.Code, strings.TrimSpace(response.Body.String()))
		}
		recordings[key] = staticRecording{
			Status:      response.Code,
			ContentType: response.Header().Get(headerContentType),
			Body:        response.Body.String(),
		}
	}
	recorded := &staticDemoRecordings{answers: recordings}
	for _, search := range searches {
		example, err := recordStaticDemoSearch(handler, basedirID, search, recordings)
		if err != nil {
			return nil, err
		}
		recorded.searches = append(recorded.searches, example)
	}
	return recorded, nil
}

// writeStaticRecordings writes the recordings at the export root as a script
// that sets window.__ROTARI_STATIC_RECORDED__ to the answers and
// window.__ROTARI_STATIC_SEARCH_EXAMPLES__ to the History search examples.
func writeStaticRecordings(outputDir string, recordings *staticDemoRecordings) error {
	answers, err := json.Marshal(recordings.answers)
	if err != nil {
		return err
	}
	searches := recordings.searches
	if searches == nil {
		searches = []staticDemoSearchExample{}
	}
	examples, err := json.Marshal(searches)
	if err != nil {
		return err
	}
	// json.Marshal escapes <, >, &, U+2028, and U+2029, so no string in it
	// can end the script.
	script := "window.__ROTARI_STATIC_RECORDED__ = " + string(answers) + ";\n" +
		"window.__ROTARI_STATIC_SEARCH_EXAMPLES__ = " + string(examples) + ";\n"
	return os.WriteFile(filepath.Join(outputDir, staticRecordingsFile), []byte(script), 0o644)
}

// staticPageScripts are the tags a page in directory has before the bootstrap:
// its way to the export's root, which staticRootPath reads, and, when the
// export recorded any, the recordings.
func staticPageScripts(outputDir, directory string, recorded bool) (string, error) {
	toRoot, err := filepath.Rel(directory, outputDir)
	if err != nil {
		return "", err
	}
	toRoot = filepath.ToSlash(toRoot)
	scripts := `<script>window.__ROTARI_STATIC_ROOT__ = "` + toRoot + `";</script>`
	if recorded {
		scripts += `<script src="` + path.Join(toRoot, staticRecordingsFile) + `"></script>`
	}
	return scripts, nil
}
