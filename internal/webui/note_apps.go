package webui

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/user"

	"github.com/rotari-dev/rotari/internal/launcher"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notes"
	"github.com/rotari-dev/rotari/internal/pagekey"
)

// An app is the one thing the Web server runs that launchers.toml does not
// name, so the Web API can start the app a note holds but never say what it is:
// /api/notes takes no app, and a start names only a note and the revision whose
// command the person was shown.

// noteAppTokenHeader carries the launch's token to the app on every request
// that the proxy forwards, so an app can refuse other users of the host who
// reach its port.
const noteAppTokenHeader = "X-Rotari-Launcher-Token"

// webNoteApp is what GET /api/note-app answers: what a start would run, and
// whether it can.
type webNoteApp struct {
	Revision int `json:"revision"`
	// Command is the line that Shell runs in Directory as User on Host.
	Command   string `json:"command"`
	Shell     string `json:"shell"`
	Directory string `json:"directory"`
	User      string `json:"user"`
	Host      string `json:"host"`
	// Reason says why the app cannot be started, and Hint what to do about it.
	Reason string `json:"reason,omitempty"`
	Hint   string `json:"hint,omitempty"`
	// Launch is the app while it is starting or running.
	Launch *launcher.Launch `json:"launch,omitempty"`
}

// webNoteAppStart is the body of POST /api/note-app.
type webNoteAppStart struct {
	Page     string `json:"page"`
	ID       string `json:"id"`
	Revision int    `json:"revision"`
}

// noteAppStart is what the launcher starts for the app of a note. The app
// serves at / and the proxy removes the launch's path, so that an app needs to
// know nothing of rotari but its port.
func noteAppStart(baseDir string, note model.Note) launcher.StartRequest {
	name := note.Title
	if name == "" {
		name = "App of note " + note.ID
	}
	labels := map[string]string{"basedir": baseDir, "page": note.Page, "note": note.ID}
	if project, run, ok := pagekey.Run(note.Page); ok {
		labels["project"], labels["run"] = project, run
	}
	return launcher.StartRequest{
		Command: launcher.Command{
			Name: name, Command: model.ShellJoin(note.App.Command), Targets: []launcher.TargetKind{launcher.TargetDirectory},
			Mode: launcher.ModeService, CWD: launcher.CWDTarget, StripPrefix: true,
			ReadyPath: launcher.DefaultReadyPath, ReadyTimeout: launcher.DefaultReadyTimeout, StopGrace: launcher.DefaultStopGrace,
			ProxyHeaders: map[string]string{noteAppTokenHeader: "$" + launcher.EnvToken},
		},
		Target: note.App.Directory, Kind: launcher.TargetDirectory, Labels: labels,
	}
}

// startableNoteApp resolves the app of a note into what a start runs, or says
// why it will not.
func (s site) startableNoteApp(page, id string) (model.Note, launcher.StartRequest, error) {
	note, err := notes.StartableApp(s.BaseDir, page, id)
	if err != nil {
		return model.Note{}, launcher.StartRequest{}, err
	}
	start := noteAppStart(s.BaseDir, note)
	if reason := start.Command.Unavailable(); reason != "" {
		return model.Note{}, launcher.StartRequest{}, fmt.Errorf("the app's command cannot run: %s", reason)
	}
	return note, start, nil
}

func (s site) serveNoteApp(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		s.showNoteApp(writer, request)
	case http.MethodPost:
		s.startNoteApp(writer, request)
	default:
		methodNotAllowed(writer)
	}
}

func (s site) showNoteApp(writer http.ResponseWriter, request *http.Request) {
	page, id := request.URL.Query().Get("page"), request.URL.Query().Get("id")
	note, _, err := notes.Show(s.BaseDir, page, id)
	if err == nil && note.App.IsZero() {
		err = fmt.Errorf("note %s has no app", id)
	}
	if err != nil {
		writeLaunchError(writer, http.StatusBadRequest, webLaunchError{Error: err.Error()})
		return
	}
	shown := webNoteApp{Revision: note.Revision, Command: model.ShellJoin(note.App.Command), Shell: launcher.Shell, Directory: note.App.Directory}
	shown.Host, _ = os.Hostname()
	if current, err := user.Current(); err == nil {
		shown.User = current.Username
	}
	switch {
	case !s.AllowControl:
		shown.Reason = "This server is read-only, and starting an app requires job control."
		shown.Hint = "Restart with `rotari web --allow-exec`, without --allow-control=false."
	case s.Launches == nil:
		shown.Reason, shown.Hint = "Starting apps is disabled on this server.", "Restart with `rotari web --allow-exec`."
	default:
		startable, start, err := s.startableNoteApp(page, id)
		if err != nil {
			shown.Reason = err.Error()
			break
		}
		// What is shown is what was checked, and what a start runs.
		shown.Revision, shown.Command, shown.Directory = startable.Revision, start.Command.Command, start.Target
		if launch, ok := s.Launches.Manager.Live(start); ok {
			shown.Launch = &launch
		}
	}
	writeWebJSON(writer, shown)
}

func (s site) startNoteApp(writer http.ResponseWriter, request *http.Request) {
	if s.launchesUnavailable(writer) {
		return
	}
	var wanted webNoteAppStart
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 64<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&wanted); err != nil {
		writeLaunchError(writer, http.StatusBadRequest, webLaunchError{Error: fmt.Sprintf("a start names only a note's page, id, and revision: %v", err)})
		return
	}
	note, start, err := s.startableNoteApp(wanted.Page, wanted.ID)
	if err != nil {
		writeLaunchError(writer, http.StatusUnprocessableEntity, webLaunchError{Error: err.Error()})
		return
	}
	if wanted.Revision != note.Revision {
		writeLaunchError(writer, http.StatusConflict, webLaunchError{
			Error: fmt.Sprintf("the note is at revision %d, not %d", note.Revision, wanted.Revision), Hint: "Reload the page to see what it runs now."})
		return
	}
	s.launch(writer, start)
}
