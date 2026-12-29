package webui

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/rotari-dev/rotari/internal/probehosts"
)

// webProbeHosts is what GET /api/probe-hosts answers: whether this server
// submits scheduled host probes, whether this page may edit them, and each
// registered state directory's probe-hosts.toml with its schedules' status.
type webProbeHosts struct {
	// Enabled reports that rotari web runs with --allow-exec; without
	// it the schedules are kept but no round is submitted.
	Enabled bool `json:"enabled"`
	// LookedAt is when this server last looked for due rounds, zero before
	// it has or when it does not.
	LookedAt time.Time `json:"looked_at,omitzero"`
	// CanEdit reports that this page may save the schedules.
	CanEdit  bool                   `json:"can_edit"`
	BaseDirs []webProbeHostsBaseDir `json:"basedirs"`
}

// webProbeHostsBaseDir is one state directory's schedules.
type webProbeHostsBaseDir struct {
	BaseDir webBaseDir `json:"basedir"`
	probehosts.Overview
	// SchedulerProblem is why the scheduler's last pass over this state
	// directory submitted nothing, such as an unreadable file.
	SchedulerProblem string `json:"scheduler_problem,omitempty"`
}

// webSaveProbeHosts is the body of POST /api/probe-hosts: a state
// directory's whole schedule list, saved only while its file is still at
// Revision ("" for a file not made yet), and over its own comments only
// with DropComments.
type webSaveProbeHosts struct {
	BaseDir      string            `json:"basedir"`
	Revision     string            `json:"revision"`
	Schedules    []probehosts.Spec `json:"schedules"`
	DropComments bool              `json:"drop_comments"`
}

// handleProbeHosts serves /api/probe-hosts.
func (s site) handleProbeHosts(allowControl bool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		switch request.Method {
		case http.MethodGet:
			writeWebJSON(writer, s.probeHosts(allowControl, time.Now()))
		case http.MethodPost:
			if !allowControl {
				forbiddenReadOnly(writer)
				return
			}
			decoder := json.NewDecoder(request.Body)
			decoder.DisallowUnknownFields()
			var body webSaveProbeHosts
			if err := decoder.Decode(&body); err != nil {
				writeWebError(writer, err)
				return
			}
			if body.BaseDir == "" {
				writeWebError(writer, errors.New("basedir is required"))
				return
			}
			if body.Schedules == nil {
				writeWebError(writer, errors.New("schedules is required; send [] to remove every schedule"))
				return
			}
			baseDirs, err := s.usageBaseDirs(body.BaseDir)
			if err != nil {
				writeWebError(writer, err)
				return
			}
			err = probehosts.SaveSpecs(baseDirs[0], body.Revision, body.Schedules, body.DropComments)
			switch {
			case errors.Is(err, probehosts.ErrChanged):
				http.Error(writer, err.Error()+"; reload the page to see the file as it is now", http.StatusConflict)
				return
			case errors.Is(err, probehosts.ErrOwnComments):
				writer.Header().Set("X-Rotari-Probe-Hosts", "own-comments")
				http.Error(writer, err.Error()+"; save again to drop them", http.StatusConflict)
				return
			case err != nil:
				writeWebError(writer, err)
				return
			}
			if s.Scheduler != nil {
				// A schedule saved as due is submitted now rather than at the
				// next minute's pass.
				go s.Scheduler.Pass()
			}
			writeWebJSON(writer, s.probeHosts(allowControl, time.Now()))
		default:
			methodNotAllowed(writer)
		}
	}
}

// probeHosts gathers every registered state directory's schedules at now.
func (s site) probeHosts(allowControl bool, now time.Time) webProbeHosts {
	answer := webProbeHosts{Enabled: s.Scheduler != nil, CanEdit: allowControl, BaseDirs: []webProbeHostsBaseDir{}}
	if s.Scheduler != nil {
		answer.LookedAt = s.Scheduler.LookedAt()
	}
	for _, entry := range s.basedirEntries() {
		if entry.Missing {
			continue
		}
		listed := webProbeHostsBaseDir{BaseDir: entry, Overview: probehosts.Inspect(entry.Path, now)}
		if s.Scheduler != nil {
			listed.SchedulerProblem = s.Scheduler.Problem(probehosts.KindName, entry.Path)
		}
		answer.BaseDirs = append(answer.BaseDirs, listed)
	}
	return answer
}
