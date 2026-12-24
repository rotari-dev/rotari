package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"time"

	"github.com/rotari-dev/rotari/internal/hostreport"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/state"
)

// hostsParameters are the query parameters /api/hosts accepts: the options
// of `rotari host-report`, and refresh.
var hostsParameters = map[string]bool{"since": true, "basedir": true, "project": true, "refresh": true}

// hostsRequest is a parsed /api/hosts query.
type hostsRequest struct {
	window  time.Duration
	basedir string
	project string
	// refresh reads the runs again instead of answering a report gathered
	// within usageCacheTTL.
	refresh bool
}

// parseHostsRequest reads an /api/hosts query. An unknown or repeated
// parameter is refused rather than ignored.
func parseHostsRequest(query url.Values) (hostsRequest, error) {
	names := make([]string, 0, len(query))
	for name := range query {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if !hostsParameters[name] {
			return hostsRequest{}, fmt.Errorf("unknown parameter %q", name)
		}
		if len(query[name]) > 1 {
			return hostsRequest{}, fmt.Errorf("%s is given more than once", name)
		}
	}
	since := hostreport.DefaultSinceText
	if query.Has("since") {
		since = query.Get("since")
	}
	window, err := joblist.ParseSince(since)
	if since == "" || err != nil {
		return hostsRequest{}, fmt.Errorf("invalid since duration %q", since)
	}
	parsed := hostsRequest{window: window, basedir: query.Get("basedir"), project: query.Get("project")}
	if query.Has("refresh") {
		if parsed.refresh, err = strconv.ParseBool(query.Get("refresh")); err != nil {
			return hostsRequest{}, fmt.Errorf("refresh must be true or false, not %q", query.Get("refresh"))
		}
	}
	if query.Has("basedir") && parsed.basedir == "" {
		return hostsRequest{}, fmt.Errorf("basedir must not be empty")
	}
	if query.Has("project") && parsed.project == "" {
		return hostsRequest{}, fmt.Errorf("project must not be empty")
	}
	if parsed.project != "" && !state.IsValidPathElement(parsed.project) {
		return hostsRequest{}, fmt.Errorf("invalid project name %q", parsed.project)
	}
	return parsed, nil
}

// handleHosts serves /api/hosts: what `rotari host-report --json` prints
// for the same options over every registered basedir, or the one basedir
// names. A project no basedir has is refused, as the CLI refuses it; when
// no basedir could be read, the answer is an error, not an empty report.
// A report for the same options gathered within usageCacheTTL is answered
// again, its until telling when it was gathered, unless refresh is set;
// requests while one is gathered wait for it.
func (s site) handleHosts(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		methodNotAllowed(writer)
		return
	}
	parsed, err := parseHostsRequest(request.URL.Query())
	if err != nil {
		writeWebError(writer, err)
		return
	}
	baseDirs, err := s.usageBaseDirs(parsed.basedir)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	if parsed.project != "" {
		found := false
		for _, baseDir := range baseDirs {
			found = found || resolve.ProjectExists(baseDir, parsed.project)
		}
		if !found {
			writeWebError(writer, fmt.Errorf("project %q does not exist in the selected state directories", parsed.project))
			return
		}
	}
	key, err := json.Marshal([]any{"hosts", parsed.window.String(), parsed.project, baseDirs})
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	value, _, err := s.usageCache.load(string(key), parsed.refresh, func(now time.Time) (any, error) {
		return hostreport.Gather(s.Store, baseDirs, parsed.project, parsed.window, now)
	})
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	writeWebJSON(writer, value.(hostreport.Output))
}
