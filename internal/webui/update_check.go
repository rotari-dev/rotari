package webui

import (
	"context"
	"net/http"
	"time"
)

// serverUpdateCheckPath answers the Settings menu's Check for updates. It belongs to
// the server, not to a basedir, so it is not under a basedir's mount.
const serverUpdateCheckPath = "/_server/update-check"

// updateCheckWait bounds how long one request waits for the check, a little over the
// checker's own fetch timeout.
const updateCheckWait = 15 * time.Second

// updateCheckFailure is the JSON body of a failed check.
type updateCheckFailure struct {
	Error string `json:"error"`
}

// serveUpdateCheck asks for the latest release only when the page asks, on a GET: it
// answers the comparison, or 502 with why the latest release is not known. It changes
// nothing, so a read-only server answers too.
func (s site) serveUpdateCheck(writer http.ResponseWriter, request *http.Request) {
	if s.UpdateCheck == nil {
		http.NotFound(writer, request)
		return
	}
	if request.Method != http.MethodGet {
		writer.Header().Set("Allow", http.MethodGet)
		methodNotAllowed(writer)
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), updateCheckWait)
	defer cancel()
	result, err := s.UpdateCheck(ctx)
	writer.Header().Set("Cache-Control", "no-store")
	if err != nil {
		writeWebJSONStatus(writer, http.StatusBadGateway, updateCheckFailure{Error: err.Error()})
		return
	}
	writeWebJSON(writer, result)
}
