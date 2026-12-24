package webui

import (
	"net/http"
	"os"
	"time"
)

// serverInfo is GET /api/server: which rotari serves the pages, for which
// masterdir, and on which host and process, as Home shows it.
type serverInfo struct {
	Version         string    `json:"version,omitempty"`
	ReleaseNotesURL string    `json:"release_notes_url,omitempty"`
	InstallSource   string    `json:"install_source,omitempty"`
	Executable      string    `json:"executable,omitempty"`
	ExecutableError string    `json:"executable_error,omitempty"`
	MasterDir       string    `json:"masterdir"`
	Host            string    `json:"host,omitempty"`
	HostError       string    `json:"host_error,omitempty"`
	PID             int       `json:"pid"`
	StartedAt       time.Time `json:"started_at"`
}

func (s site) handleServerInfo(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		methodNotAllowed(writer)
		return
	}
	info := serverInfo{
		Version:         s.About.Version,
		ReleaseNotesURL: s.About.ReleaseNotesURL,
		InstallSource:   s.About.InstallSource,
		Executable:      s.About.Executable,
		ExecutableError: s.About.ExecutableError,
		MasterDir:       s.MasterDir,
		PID:             os.Getpid(),
		StartedAt:       s.startedAt,
	}
	host, err := os.Hostname()
	if err != nil {
		info.HostError = err.Error()
	} else {
		info.Host = host
	}
	writeWebJSON(writer, info)
}
