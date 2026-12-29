package webui

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/rotari-dev/rotari/internal/autocontinue"
)

// webClusters is what GET /api/clusters answers: the clusters on which this
// server continues interrupted runs and what its checks found.
type webClusters struct {
	// Enabled reports that rotari web runs with --allow-exec; without it
	// the clusters are kept but none is checked.
	Enabled bool `json:"enabled"`
	// CanEdit reports that this page may save the clusters.
	CanEdit bool `json:"can_edit"`
	autocontinue.Overview
	// SchedulerProblem is why the last pass checked nothing.
	SchedulerProblem string `json:"scheduler_problem,omitempty"`
}

// webSaveClusters is the body of POST /api/clusters: the whole list, saved
// only while the file is still at Revision ("" for a file not made yet), and
// over its own comments only with DropComments.
type webSaveClusters struct {
	Revision     string              `json:"revision"`
	Clusters     []autocontinue.Spec `json:"clusters"`
	DropComments bool                `json:"drop_comments"`
}

// handleClusters serves /api/clusters.
func (s site) handleClusters(allowControl bool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		if s.Clusters == nil {
			http.NotFound(writer, request)
			return
		}
		switch request.Method {
		case http.MethodGet:
		case http.MethodPost:
			if !allowControl {
				forbiddenReadOnly(writer)
				return
			}
			decoder := json.NewDecoder(request.Body)
			decoder.DisallowUnknownFields()
			var body webSaveClusters
			if err := decoder.Decode(&body); err != nil {
				writeWebError(writer, err)
				return
			}
			if body.Clusters == nil {
				writeWebError(writer, errors.New("clusters is required; send [] to remove every cluster"))
				return
			}
			err := autocontinue.SaveSpecs(s.Clusters.Path(), body.Revision, body.Clusters, body.DropComments)
			switch {
			case errors.Is(err, autocontinue.ErrChanged):
				http.Error(writer, err.Error()+"; reload the page to see the file as it is now", http.StatusConflict)
				return
			case errors.Is(err, autocontinue.ErrOwnComments):
				writer.Header().Set("X-Rotari-Clusters", "own-comments")
				http.Error(writer, err.Error()+"; save again to drop them", http.StatusConflict)
				return
			case err != nil:
				writeWebError(writer, err)
				return
			}
			if s.Scheduler != nil {
				// A new cluster is checked now, so that a wrong host shows.
				go s.Scheduler.Pass()
			}
		default:
			methodNotAllowed(writer)
			return
		}
		answer := webClusters{Enabled: s.Scheduler != nil, CanEdit: allowControl, Overview: s.Clusters.Inspect(time.Now())}
		if s.Scheduler != nil {
			answer.SchedulerProblem = s.Scheduler.Problem(autocontinue.KindName, s.Clusters.Path())
		}
		writeWebJSON(writer, answer)
	}
}
