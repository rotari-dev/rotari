package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"

	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/state"
)

// inboxLimit is how many entries the inbox shows.
const inboxLimit = 50

// inboxEntry is one recorded notification batch rendered for the inbox.
type inboxEntry struct {
	notificationlog.Cursor
	// BaseDir is the ID of the basedir whose run recorded the entry.
	BaseDir string `json:"basedir"`
	Title   string `json:"title"`
	Body    string `json:"body"`
	// URL opens the entry's run when the project's browser fields select
	// "link".
	URL string `json:"url,omitempty"`
}

// inboxCursors carries inbox cursors keyed by basedir ID, the form pages use.
type inboxCursors struct {
	BaseDirs map[string]notificationlog.Cursors `json:"basedirs"`
}

type inboxResponse struct {
	Entries []inboxEntry `json:"entries"`
	inboxCursors
	// Problems describes records that could not be read.
	Problems []string `json:"problems,omitempty"`
	// Muted are the bells that are off, and CanSwitch whether this server
	// switches them.
	Muted     mutedBells `json:"muted"`
	CanSwitch bool       `json:"can_switch"`
}

// mutedBells are the bells of the listed basedirs that are off, by basedir
// ID, in a fixed order.
type mutedBells struct {
	BaseDirs []string            `json:"basedirs"`
	Projects map[string][]string `json:"projects"`
}

// webSwitchBells switches the bells it names; others stay as they are.
type webSwitchBells struct {
	Bells []struct {
		BaseDir string `json:"basedir"`
		// Project is empty for the basedir's own bell.
		Project string `json:"project"`
		Off     *bool  `json:"off"`
	} `json:"bells"`
}

func (s site) mutedBells(muted notificationlog.Muted) mutedBells {
	bells := mutedBells{BaseDirs: []string{}, Projects: map[string][]string{}}
	for _, entry := range s.basedirEntries() {
		if muted.Mutes(entry.Path, "") {
			bells.BaseDirs = append(bells.BaseDirs, entry.ID)
		}
		if projects := muted.Projects[entry.Path]; len(projects) > 0 {
			bells.Projects[entry.ID] = projects
		}
	}
	return bells
}

// inboxBasedirs maps the basedir IDs a page names to their paths; an unknown
// ID is an error.
func (s site) inboxBasedirs(ids []string) (map[string]string, error) {
	known := map[string]string{}
	for _, entry := range s.basedirEntries() {
		known[entry.ID] = entry.Path
	}
	paths := make(map[string]string, len(ids))
	for _, id := range ids {
		path, ok := known[id]
		if !ok {
			return nil, fmt.Errorf("unknown basedir %q", id)
		}
		paths[id] = path
	}
	return paths, nil
}

// handleNotifications serves the recorded notifications of the listed
// basedirs whose bells are on, newest first, each after its basedir's cleared
// cursor and rendered with its project's current browser settings, with the
// basedirs' cursors and the bells that are off.
func (s site) handleNotifications(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		methodNotAllowed(writer)
		return
	}
	if s.NotificationLog == nil {
		http.Error(writer, "this server keeps no notification history", http.StatusNotFound)
		return
	}
	muted, err := s.NotificationLog.Muted()
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	inbox, err := s.NotificationLog.State()
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	records, problems, err := s.NotificationLog.Records()
	if err != nil {
		http.Error(writer, "read notification history: "+err.Error(), http.StatusInternalServerError)
		return
	}
	response := inboxResponse{Entries: []inboxEntry{}, inboxCursors: inboxCursors{BaseDirs: map[string]notificationlog.Cursors{}}, Problems: problems, Muted: s.mutedBells(muted), CanSwitch: s.AllowControl}
	for _, entry := range s.basedirEntries() {
		response.BaseDirs[entry.ID] = inbox.For(entry.Path)
	}
	shown := make([]notificationlog.Record, 0, len(records))
	for _, record := range muted.Unmuted(records) {
		if _, ok := response.BaseDirs[s.mountedID(record.BaseDir)]; ok && record.Cursor().After(inbox.For(record.BaseDir).Cleared) {
			shown = append(shown, record)
		}
	}
	for _, rendered := range notificationlog.Entries(shown, inboxLimit) {
		id := s.mountedID(rendered.BaseDir)
		entry := inboxEntry{Cursor: rendered.Cursor, BaseDir: id, Title: rendered.Title, Body: rendered.Body}
		if rendered.Link {
			entry.URL = notification.WebBaseDirRoutePrefix + id + "/project/" + url.PathEscape(rendered.Project) + "/run/" + url.PathEscape(rendered.RunID)
			if rendered.JobID != "" {
				entry.URL += "?job_id=" + url.QueryEscape(rendered.JobID)
			}
		}
		response.Entries = append(response.Entries, entry)
	}
	writeWebJSON(writer, response)
}

// handleNotificationState advances the shared read and cleared cursors of
// the basedirs the request names and answers their cursors.
func (s site) handleNotificationState(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		methodNotAllowed(writer)
		return
	}
	if !s.AllowControl {
		forbiddenReadOnly(writer)
		return
	}
	if s.NotificationLog == nil {
		http.Error(writer, "this server keeps no notification history", http.StatusNotFound)
		return
	}
	var advance inboxCursors
	if err := json.NewDecoder(request.Body).Decode(&advance); err != nil {
		writeWebError(writer, err)
		return
	}
	ids := make([]string, 0, len(advance.BaseDirs))
	for id, cursors := range advance.BaseDirs {
		if !cursors.Valid() {
			writeWebError(writer, fmt.Errorf("invalid inbox cursor for basedir %q", id))
			return
		}
		ids = append(ids, id)
	}
	paths, err := s.inboxBasedirs(ids)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	changes := make(map[string]notificationlog.Cursors, len(paths))
	for id, path := range paths {
		changes[path] = advance.BaseDirs[id]
	}
	inbox, err := s.NotificationLog.Advance(changes)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	response := inboxCursors{BaseDirs: map[string]notificationlog.Cursors{}}
	for id, path := range paths {
		response.BaseDirs[id] = inbox.For(path)
	}
	writeWebJSON(writer, response)
}

// handleNotificationBells switches the bells the request names and answers
// those that are then off.
func (s site) handleNotificationBells(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		methodNotAllowed(writer)
		return
	}
	if !s.AllowControl {
		forbiddenReadOnly(writer)
		return
	}
	if s.NotificationLog == nil {
		http.Error(writer, "this server keeps no notification history", http.StatusNotFound)
		return
	}
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var body webSwitchBells
	if err := decoder.Decode(&body); err != nil {
		writeWebError(writer, err)
		return
	}
	ids := make([]string, 0, len(body.Bells))
	for _, bell := range body.Bells {
		if bell.Off == nil {
			writeWebError(writer, errors.New("off is required for every bell"))
			return
		}
		if bell.Project != "" && !state.IsValidPathElement(bell.Project) {
			writeWebError(writer, fmt.Errorf("invalid project name %q", bell.Project))
			return
		}
		ids = append(ids, bell.BaseDir)
	}
	paths, err := s.inboxBasedirs(ids)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	bells := make([]notificationlog.Bell, 0, len(body.Bells))
	for _, bell := range body.Bells {
		bells = append(bells, notificationlog.Bell{BaseDir: paths[bell.BaseDir], Project: bell.Project, Off: *bell.Off})
	}
	muted, err := s.NotificationLog.SetBells(bells)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	writeWebJSON(writer, map[string]mutedBells{"muted": s.mutedBells(muted)})
}
