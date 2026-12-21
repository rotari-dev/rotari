package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	webprojection "github.com/rotari-dev/rotari/internal/web"
)

// A static demo (rotari web --static-dir DIR --static-demo, which the
// published demo uses and the CLI does not list) is a static export that also
// shows pages the live server computes: Home, Usage, duration estimates,
// stickies, and the inbox. The export asks the read-only live handler for a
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

// recordStaticDemo asks a read-only live handler for each of the demo's
// requests and keeps its answer under the request's key. Every request must
// be answered with success: a failure means the demo would show an error on
// a page it claims to show, so it fails the export.
func (s site) recordStaticDemo(state webprojection.State) (map[string]staticRecording, error) {
	options := s.Options
	options.AllowControl = false
	options.AuthEnabled = false
	options.StaticDemo = false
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
	for _, target := range staticDemoRequests(basedirID, state) {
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
	return recordings, nil
}

// writeStaticRecordings writes the recordings at the export root as a script
// that sets window.__ROTARI_STATIC_RECORDED__.
func writeStaticRecordings(outputDir string, recordings map[string]staticRecording) error {
	data, err := json.Marshal(recordings)
	if err != nil {
		return err
	}
	// json.Marshal escapes <, >, &, U+2028, and U+2029, so no string in it
	// can end the script.
	script := "window.__ROTARI_STATIC_RECORDED__ = " + string(data) + ";\n"
	return os.WriteFile(filepath.Join(outputDir, staticRecordingsFile), []byte(script), 0o644)
}

// staticRecordingsScript is the tag that loads the recordings from a page in
// directory, or "" when the export has none.
func staticRecordingsScript(outputDir, directory string, recorded bool) (string, error) {
	if !recorded {
		return "", nil
	}
	toRoot, err := filepath.Rel(directory, outputDir)
	if err != nil {
		return "", err
	}
	return `<script src="` + filepath.ToSlash(filepath.Join(toRoot, staticRecordingsFile)) + `"></script>`, nil
}
