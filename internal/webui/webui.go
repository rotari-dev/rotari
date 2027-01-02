package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/rotari-dev/rotari/internal/budget"
	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/jobcontrol"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/limits"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	projectinternal "github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/queueedit"
	"github.com/rotari-dev/rotari/internal/queueops"
	"github.com/rotari-dev/rotari/internal/report"
	"github.com/rotari-dev/rotari/internal/runview"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/stickies"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

const (
	// DefaultPort is the port the Web UI listens on unless told otherwise.
	DefaultPort        = 8787
	webConfigFileName  = "config.toml"
	authBearerPrefix   = "Bearer "
	headerContentType  = "Content-Type"
	basedirRoutePrefix = notification.WebBaseDirRoutePrefix
	// overviewRoute is a basedir's All projects page on the live server,
	// whose root is Home; a basedir mount's own root shows it too.
	overviewRoute = "/projects/"
)

type webGenerateConfigRequest struct {
	QueueName string `json:"project_name"`
	Location  string `json:"location"`
}

type webConfigTarget struct {
	Location string `json:"location"`
	Path     string `json:"path"`
}

type webSaveConfigRequest struct {
	QueueName string `json:"project_name"`
	Content   string `json:"content"`
	Scope     string `json:"scope"`
	Path      string `json:"path"`
}

// webStickies is the sticky notes of one page, as /api/stickies reads and
// replaces them.
type webStickies struct {
	Page  string          `json:"page"`
	Notes []stickies.Note `json:"notes"`
}

// webSaveStickies is a POST /api/stickies body. With Seen, the IDs of the
// notes the browser has seen on the page, the server keeps the notes it has
// not seen instead of dropping them.
type webSaveStickies struct {
	webStickies
	Seen *[]string `json:"seen"`
}

type webSaveNotificationConfigRequest struct {
	QueueName        string                `json:"project_name"`
	Settings         notification.Settings `json:"settings"`
	WebhookURL       string                `json:"webhook_url"`
	ChangeWebhookURL bool                  `json:"change_webhook_url"`
	// Command, when sent, replaces the [command] section's events, fields,
	// and timeout; without it a save keeps the file's.
	Command *webNotificationCommand `json:"command,omitempty"`
	// CommandArgv replaces the program the section runs when
	// ChangeCommandArgv is set; an empty one removes the section.
	CommandArgv       []string `json:"command_argv,omitempty"`
	ChangeCommandArgv bool     `json:"change_command_argv"`
}

// webNotificationCommand is the [command] section as the Web API carries
// it: everything but argv, whose arguments may hold secrets and are never
// sent to a browser. Timeout is a Go duration such as "5m0s".
type webNotificationCommand struct {
	notification.ChannelSettings
	Timeout string `json:"timeout"`
}

type webCopyRequest struct {
	QueueName string   `json:"project_name"`
	RunID     string   `json:"run_id"`
	ToProject string   `json:"to_project,omitempty"`
	JobID     string   `json:"job_id,omitempty"`
	JobIDs    []string `json:"job_ids,omitempty"`
	Selection string   `json:"selection"`
	Append    bool     `json:"append"`
	Overwrite bool     `json:"overwrite"`
}

type webChangeRequest struct {
	QueueName             string   `json:"project_name"`
	JobID                 string   `json:"job_id"`
	SetJobName            string   `json:"set_job_name,omitempty"`
	Command               []string `json:"command,omitempty"`
	Executor              string   `json:"executor,omitempty"`
	ExecutorOptions       []string `json:"executor_options,omitempty"`
	ClearExecutorOptions  bool     `json:"clear_executor_options"`
	SetExecutorOptions    []string `json:"set_executor_options,omitempty"`
	WorkingDirectory      string   `json:"working_directory,omitempty"`
	ClearWorkingDirectory bool     `json:"clear_working_directory"`
	Environment           []string `json:"environment,omitempty"`
	ClearEnvironment      bool     `json:"clear_environment"`
	SetEnvironment        []string `json:"set_environment,omitempty"`
	DependsOn             []string `json:"depends_on,omitempty"`
	ClearDependsOn        bool     `json:"clear_depends_on"`
	// DependsOnFinished and ClearDependsOnFinished mirror change
	// --depends-on-finished and --clear-depends-on-finished.
	DependsOnFinished      []string `json:"depends_on_finished,omitempty"`
	ClearDependsOnFinished bool     `json:"clear_depends_on_finished"`
	// DependsOnTask, DependsOnTaskFinished, and their Clear fields mirror
	// change --depends-on-task and --depends-on-task-finished.
	DependsOnTask              []string `json:"depends_on_task,omitempty"`
	ClearDependsOnTask         bool     `json:"clear_depends_on_task"`
	DependsOnTaskFinished      []string `json:"depends_on_task_finished,omitempty"`
	ClearDependsOnTaskFinished bool     `json:"clear_depends_on_task_finished"`
	// Artifacts and ClearArtifacts mirror change --artifact and
	// --clear-artifacts.
	Artifacts           []string `json:"artifacts,omitempty"`
	ClearArtifacts      bool     `json:"clear_artifacts"`
	ExpectWritten       []string `json:"expect_written,omitempty"`
	RequireWritten      []string `json:"require_written,omitempty"`
	ClearExpectWritten  bool     `json:"clear_expect_written"`
	ClearRequireWritten bool     `json:"clear_require_written"`
	// RequireReadable and ClearRequireReadable mirror change
	// --require-readable and --clear-require-readable.
	RequireReadable      []string `json:"require_readable,omitempty"`
	ClearRequireReadable bool     `json:"clear_require_readable"`
	// RequireGPUs, RequireFree, and their Clear fields mirror change
	// --require-gpus, --require-free, and their --clear options.
	RequireGPUs      *int     `json:"require_gpus,omitempty"`
	ClearRequireGPUs bool     `json:"clear_require_gpus"`
	RequireFree      []string `json:"require_free,omitempty"`
	ClearRequireFree bool     `json:"clear_require_free"`
}

type webRemoveRequest struct {
	QueueName string `json:"project_name"`
	JobID     string `json:"job_id"`
}

type webCancelRequest struct {
	QueueName string   `json:"project_name"`
	RunID     string   `json:"run_id"`
	JobID     string   `json:"job_id"`
	JobIDs    []string `json:"job_ids,omitempty"`
}

type webJobControlRequest struct {
	QueueName string   `json:"project_name"`
	RunID     string   `json:"run_id"`
	JobID     string   `json:"job_id"`
	JobIDs    []string `json:"job_ids,omitempty"`
}

type webResubmitRequest struct {
	jobcontrol.ResubmitOptions
	QueueName string   `json:"project_name"`
	RunID     string   `json:"run_id"`
	JobIDs    []string `json:"job_ids"`
}

// webExecutorOptionLimit caps one executor option a Web request may add.
const webExecutorOptionLimit = 1024

// checkWebExecutorOptions refuses executor options with control characters
// or an excessive length, which no scheduler option needs.
func checkWebExecutorOptions(options []string) error {
	for _, option := range options {
		if len(option) > webExecutorOptionLimit {
			return fmt.Errorf("executor option is longer than %d bytes", webExecutorOptionLimit)
		}
		if strings.ContainsFunc(option, func(r rune) bool { return r < 0x20 || r == 0x7f || r >= 0x80 && r < 0xa0 }) {
			return fmt.Errorf("executor option %q has a control character", option)
		}
	}
	return nil
}

type webCancelRunRequest struct {
	QueueName string `json:"project_name"`
	RunID     string `json:"run_id"`
}

type staticReportVariants struct {
	Redacted   string `json:"redacted"`
	Unredacted string `json:"unredacted,omitempty"`
}

type webClearRequest struct {
	QueueName string `json:"project_name"`
	RunID     string `json:"run_id"`
}

type webDeleteProjectRequest struct {
	QueueName string `json:"project_name"`
}

// IsLoopbackHost reports whether host only accepts local connections.
func IsLoopbackHost(host string) bool {
	if host == "" || host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Listen listens on host and port. With fallback, a busy port is followed by
// the next free one.
func Listen(host string, port int, fallback bool) (net.Listener, error) {
	for candidate := port; ; candidate++ {
		listener, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(candidate)))
		if err == nil {
			return listener, nil
		}
		if !fallback || port == 0 || candidate == 65535 {
			return nil, err
		}
	}
}

func webJobIDs(single string, multiple []string) ([]string, error) {
	if single != "" && len(multiple) > 0 {
		return nil, fmt.Errorf("job_id and job_ids cannot both be provided")
	}
	if single != "" {
		multiple = []string{single}
	}
	if len(multiple) == 0 {
		return nil, fmt.Errorf("job_id or job_ids are required")
	}
	for _, jobID := range multiple {
		if !stateinternal.IsValidPathElement(jobID) {
			return nil, fmt.Errorf("invalid job_id %q", jobID)
		}
	}
	return multiple, nil
}

func (s site) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/_masterdir/{id}/{tail...}", func(writer http.ResponseWriter, request *http.Request) {
		scope, ok := s.masters[request.PathValue("id")]
		if !ok {
			http.NotFound(writer, request)
			return
		}
		scope.openMasterDir(writer, request)
	})
	mux.HandleFunc(basedirRoutePrefix, func(writer http.ResponseWriter, request *http.Request) {
		value := strings.TrimPrefix(request.URL.Path, basedirRoutePrefix)
		id, remainder, _ := strings.Cut(value, "/")
		child := s
		// A dot never occurs in a plain base64url basedir ID.
		if prefix, _, scoped := strings.Cut(id, "."); scoped {
			var found bool
			child, found = s.masters[prefix]
			if !found {
				http.NotFound(writer, request)
				return
			}
		}
		baseDir, ok := child.basedirPath(id)
		if !ok && child.reloadBaseDirs() == nil {
			// A page opened directly at a newly registered basedir.
			baseDir, ok = child.basedirPath(id)
		}
		if !ok {
			http.NotFound(writer, request)
			return
		}
		// baseDir is looked up from child.basedirEntries(), a server-side allow-list
		// read from the basedir registry; id is used only as a lookup key,
		// never as a path or URL, so this does not forward attacker-controlled
		// destinations.
		child.BaseDir = baseDir // NOSONAR
		clone := request.Clone(request.Context())
		urlCopy := *request.URL
		urlCopy.Path = "/" + remainder
		if remainder == "" {
			urlCopy.Path = "/"
		}
		urlCopy.RawPath = ""
		// clone is dispatched in-process to child.baseHandler(), not sent as an
		// outbound request, so this is not an SSRF sink.
		clone.URL = &urlCopy // NOSONAR
		if child.masterPrefix != "" && strings.HasPrefix(urlCopy.Path, terminalPrefix) {
			child.serveTerminal(writer, clone)
			return
		}
		child.baseHandler().ServeHTTP(writer, clone)
	})
	mux.HandleFunc(launchProxyPrefix, s.serveLaunchProxy)
	mux.HandleFunc(noteFilesPrefix, s.serveNoteFile)
	mux.HandleFunc(terminalPrefix, s.serveTerminal)
	mux.HandleFunc(viewTabsPrefix, s.serveViewTabs)
	mux.HandleFunc(serverShutdownPath, s.serveShutdown)
	mux.HandleFunc(serverUpdateCheckPath, s.serveUpdateCheck)
	mux.Handle("/", s.baseHandler())
	return mux
}

// registeredBaseDirs is the server's registered basedir list. Page loads and
// /api/basedirs reload it; the 2-second polls reuse it.
type registeredBaseDirs struct {
	mu     sync.Mutex
	dirs   []string
	reload func() ([]string, error)
}

func (r *registeredBaseDirs) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.dirs...)
}

// reloadBaseDirs rereads the registered basedirs; on failure the previous
// list stays.
func (s site) reloadBaseDirs() error {
	if s.registered == nil || s.registered.reload == nil {
		return nil
	}
	dirs, err := s.registered.reload()
	if err != nil {
		return err
	}
	s.registered.mu.Lock()
	s.registered.dirs = dirs
	s.registered.mu.Unlock()
	return nil
}

func (s site) basedirPath(id string) (string, bool) {
	for _, entry := range s.basedirEntries() {
		if entry.ID == id {
			return entry.Path, true
		}
	}
	return "", false
}

func (s site) basedirEntries() []webBaseDir {
	byPath := make(map[string]bool)
	candidates := append([]string(nil), s.BaseDirs...)
	if s.registered != nil {
		candidates = s.registered.list()
	}
	candidates = append(candidates, s.RootBaseDir, s.BaseDir)
	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		absolute, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		byPath[filepath.Clean(absolute)] = true
	}
	paths := make([]string, 0, len(byPath))
	for path := range byPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	entries := make([]webBaseDir, 0, len(paths))
	rootBaseDir := s.RootBaseDir
	if rootBaseDir == "" {
		rootBaseDir = s.BaseDir
	}
	currentDir, currentErr := filepath.Abs(rootBaseDir)
	currentDir = filepath.Clean(currentDir)
	for _, path := range paths {
		entry := newWebBaseDir(s.mountedID(path), path, s.masterPrefix == "" && currentErr == nil && path == currentDir)
		// The server's own basedir may not exist before its first run.
		entry.Missing = !entry.Current && stateinternal.RequireBaseDir(path) != nil
		entries = append(entries, entry)
	}
	return entries
}

// projectNames lists a basedir's projects for the Web UI. The server's own
// basedir may not exist before its first run and then has its default
// project, as on the command line; any other basedir that does not exist is
// an error naming it, and the sidebar marks it missing.
func (s site) projectNames(baseDir string) ([]string, error) {
	projects, err := joblist.Projects(baseDir, "")
	if errors.Is(err, stateinternal.ErrBaseDirMissing) && s.isRootBaseDir(baseDir) {
		return []string{stateinternal.DefaultProjectName}, nil
	}
	return projects, err
}

func (s site) isRootBaseDir(baseDir string) bool {
	if s.masterPrefix != "" {
		return false
	}
	root := s.RootBaseDir
	if root == "" {
		root = s.BaseDir
	}
	rootPath, rootErr := filepath.Abs(root)
	path, err := filepath.Abs(baseDir)
	return rootErr == nil && err == nil && filepath.Clean(rootPath) == filepath.Clean(path)
}

func basedirID(path string) string {
	return notification.WebBaseDirID(path)
}

func (s site) currentBasePrefix() string {
	baseDir, err := filepath.Abs(s.BaseDir)
	if err != nil {
		return ""
	}
	baseDir = filepath.Clean(baseDir)
	for _, entry := range s.basedirEntries() {
		if entry.Path == baseDir {
			if entry.Current {
				return ""
			}
			return basedirRoutePrefix + entry.ID
		}
	}
	return ""
}

func (s site) currentBaseID() string {
	baseDir, err := filepath.Abs(s.BaseDir)
	if err != nil {
		return ""
	}
	baseDir = filepath.Clean(baseDir)
	for _, entry := range s.basedirEntries() {
		if entry.Path == baseDir {
			return entry.ID
		}
	}
	return ""
}

func (s site) livePage(writer http.ResponseWriter) livePage {
	return livePage{
		nonce: setPagePolicy(writer), terminal: s.Terminal != nil, about: s.About,
		stoppable: s.AllowControl && s.Shutdown != nil, updateCheck: s.UpdateCheck != nil,
		editor: currentEditorConnection(), logout: s.AuthEnabled, masterMenu: s.masterMenu,
		createBaseDir: s.AllowControl && s.CreateBaseDir != nil, viewTabs: true,
	}
}

func (s site) baseHandler() http.Handler {
	baseDir, allowControl := s.BaseDir, s.AllowControl
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(writer http.ResponseWriter, request *http.Request) {
		_ = s.reloadBaseDirs()
		writer.Header().Set(headerContentType, "text/html; charset=utf-8")
		_, _ = writer.Write([]byte(s.webPage(s.livePage(writer), "")))
	})
	// Without this, "/" would answer an unknown API path with the page.
	mux.HandleFunc("/api/", func(writer http.ResponseWriter, request *http.Request) {
		http.Error(writer, "unknown API route", http.StatusNotFound)
	})
	mux.HandleFunc("/fonts/", serveWebFont)
	mux.HandleFunc("/web_fonts.css", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(fontFaceCSS("/fonts/")))
	})
	mux.HandleFunc("/web_tokens.css", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(webTokensCSS))
	})
	mux.HandleFunc("/web_styles.css", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(webStylesCSS))
	})
	mux.HandleFunc("/web_app_highlight.css", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(webAppHighlightCSS))
	})
	mux.HandleFunc("/highlightjs-license.txt", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = writer.Write([]byte(highlightLicense))
	})
	mux.HandleFunc("/web_shell.css", func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(webShellCSS))
	})
	mux.HandleFunc("/jobs/", s.serveRecentJobs)
	mux.HandleFunc("/jobs", func(writer http.ResponseWriter, request *http.Request) {
		http.Redirect(writer, request, s.currentBasePrefix()+"/jobs/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("/api/basedirs", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		if err := s.reloadBaseDirs(); err != nil {
			http.Error(writer, "failed to list registered base directories: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeWebJSON(writer, map[string][]webBaseDir{"basedirs": s.basedirEntries()})
	})
	mux.HandleFunc("/api/state", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		state, err := s.loadWebIndex(baseDir)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, state)
	})
	mux.HandleFunc("/api/project", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		project, err := s.loadWebProjectOverview(baseDir, request.URL.Query().Get("project_name"))
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, project)
	})
	mux.HandleFunc("/api/run", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		run, err := s.loadWebRunDetail(baseDir, request.URL.Query().Get("project_name"), request.URL.Query().Get("run_id"))
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, run)
	})
	mux.HandleFunc("/api/activity", s.handleActivity)
	mux.HandleFunc("/api/server", s.handleServerInfo)
	mux.HandleFunc("/api/usage", s.handleUsage)
	mux.HandleFunc("/api/hosts", s.handleHosts)
	mux.HandleFunc("/api/probe-hosts", s.handleProbeHosts(allowControl))
	mux.HandleFunc("/api/probe-hosts/round", s.handleProbeRound)
	mux.HandleFunc("/api/schedules", s.handleSchedules(allowControl))
	mux.HandleFunc("/api/clusters", s.handleClusters(allowControl))
	mux.HandleFunc("/api/queue-estimates", s.handleQueueEstimates)
	mux.HandleFunc("/api/history-search", s.handleHistorySearch)
	mux.HandleFunc("/api/history-search-options", s.handleHistorySearchOptions)
	mux.HandleFunc("/api/history-search-diagnoses", s.handleHistorySearchDiagnoses)
	mux.HandleFunc("/api/notes", s.handleNotes(baseDir, allowControl))
	s.registerNotePageRoutes(mux)
	mux.HandleFunc("/api/stickies", func(writer http.ResponseWriter, request *http.Request) {
		switch request.Method {
		case http.MethodGet:
			query := request.URL.Query()
			if query.Has("all_basedirs") {
				all, err := strconv.ParseBool(query.Get("all_basedirs"))
				if err != nil {
					writeWebError(writer, fmt.Errorf("all_basedirs must be true or false, not %q", query.Get("all_basedirs")))
					return
				}
				if all {
					s.serveAllBasedirStickies(writer, query)
					return
				}
			}
			if !query.Has("page") {
				pages, err := stickies.Pages(baseDir)
				if err == nil && query.Has("q") {
					pages, err = stickies.Search(pages, query.Get("q"))
				}
				if err != nil {
					writeWebError(writer, err)
					return
				}
				writeWebJSON(writer, map[string][]stickies.Page{"pages": pages})
				return
			}
			notes, err := stickies.Load(baseDir, query.Get("page"))
			if err == nil && query.Has("q") {
				var found []stickies.Page
				found, err = stickies.Search([]stickies.Page{{Page: query.Get("page"), Notes: notes}}, query.Get("q"))
				notes = []stickies.Note{}
				if len(found) > 0 {
					notes = found[0].Notes
				}
			}
			if err != nil {
				writeWebError(writer, err)
				return
			}
			writeWebJSON(writer, webStickies{Page: query.Get("page"), Notes: notes})
		case http.MethodPost:
			if !allowControl {
				forbiddenReadOnly(writer)
				return
			}
			var save webSaveStickies
			if err := json.NewDecoder(request.Body).Decode(&save); err != nil {
				writeWebError(writer, err)
				return
			}
			var saved []stickies.Note
			var err error
			if save.Seen != nil {
				saved, err = stickies.SaveSeen(baseDir, save.Page, save.Notes, *save.Seen)
			} else {
				saved, err = stickies.Save(baseDir, save.Page, save.Notes)
			}
			if err != nil {
				writeWebError(writer, err)
				return
			}
			if saved == nil {
				saved = []stickies.Note{}
			}
			writeWebJSON(writer, webStickies{Page: save.Page, Notes: saved})
		default:
			methodNotAllowed(writer)
		}
	})
	mux.HandleFunc("/api/notifications", s.handleNotifications)
	mux.HandleFunc("/api/notifications/state", s.handleNotificationState)
	mux.HandleFunc("/api/notifications/bells", s.handleNotificationBells)
	mux.HandleFunc("/api/notification-config", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		projectName := request.URL.Query().Get("project_name")
		loaded, targets, err := loadWebNotificationConfig(baseDir, projectName)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		urlSet := loaded.Settings.Webhook.URL != ""
		loaded.Settings.Webhook.URL = ""
		// Only whether a command is set, not its argv: its arguments may hold secrets.
		commandSet := len(loaded.Settings.Command.Argv) > 0
		command := webNotificationCommand{ChannelSettings: loaded.Settings.Command.ChannelSettings, Timeout: loaded.Settings.Command.Timeout.String()}
		writeWebJSON(writer, map[string]any{"settings": loaded.Settings, "path": loaded.Path, "url_set": urlSet, "command_set": commandSet, "command": command, "targets": targets, "fields": notification.AvailableFields()})
	})
	mux.HandleFunc("/api/generate-notification-config", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var generate webGenerateConfigRequest
		if err := json.NewDecoder(request.Body).Decode(&generate); err != nil {
			writeWebError(writer, err)
			return
		}
		path, err := generateWebNotificationConfig(baseDir, generate.QueueName, generate.Location)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": "notification config generated", "path": path})
	})
	mux.HandleFunc("/api/save-notification-config", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		// A client that knows no section, as one from before terminal notifications, keeps
		// its defaults rather than zero values.
		save := webSaveNotificationConfigRequest{Settings: notification.Defaults()}
		if err := json.NewDecoder(request.Body).Decode(&save); err != nil {
			writeWebError(writer, err)
			return
		}
		path, err := saveWebNotificationConfig(baseDir, save)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": "notification config saved and reloaded", "path": path})
	})
	mux.HandleFunc("/api/projects", func(writer http.ResponseWriter, request *http.Request) {
		s.handleWebProjects(writer, request, baseDir)
	})
	mux.HandleFunc("/api/config", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		files, err := s.loadWebConfigFiles(baseDir, request.URL.Query().Get("project_name"), request.URL.Query().Get("run_id"))
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]any{"configs": files})
	})
	mux.HandleFunc("/api/save-config", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var save webSaveConfigRequest
		if err := json.NewDecoder(request.Body).Decode(&save); err != nil {
			writeWebError(writer, err)
			return
		}
		path, err := s.saveSelectedConfig(baseDir, save)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": "config saved", "path": path})
	})
	mux.HandleFunc("/api/generate-config", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var generate webGenerateConfigRequest
		if err := json.NewDecoder(request.Body).Decode(&generate); err != nil {
			writeWebError(writer, err)
			return
		}
		path, err := s.generateWebConfig(baseDir, generate.QueueName, generate.Location)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": "config generated", "path": path})
	})
	mux.HandleFunc("/api/config-targets", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		targets, err := webConfigTargets(baseDir, request.URL.Query().Get("project_name"), s.WorkspaceDir)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]any{"targets": targets})
	})
	mux.HandleFunc("/api/report", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		projectName := request.URL.Query().Get("project_name")
		runID := request.URL.Query().Get("run_id")
		jobID := request.URL.Query().Get("job_id")
		jobIDs := request.URL.Query()["job_ids"]
		if !stateinternal.IsValidPathElement(projectName) || !stateinternal.IsValidPathElement(runID) {
			writeWebError(writer, fmt.Errorf("project_name and run_id are required; job_id must be valid when supplied"))
			return
		}
		if jobID != "" && len(jobIDs) > 0 {
			writeWebError(writer, fmt.Errorf("job_id and job_ids cannot be combined"))
			return
		}
		if jobID != "" {
			jobIDs = []string{jobID}
		}
		for _, jobID := range jobIDs {
			if !stateinternal.IsValidPathElement(jobID) {
				writeWebError(writer, fmt.Errorf("project_name and run_id are required; job_id must be valid when supplied"))
				return
			}
		}
		paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		redact := request.URL.Query().Get("redact") != "false"
		if request.URL.Query().Get("job_ids") != "" {
			report, err := report.BuildForJobs(s.Store, paths, runID, jobIDs, redact)
			if err != nil {
				writeWebError(writer, err)
				return
			}
			writer.Header().Set(headerContentType, "text/markdown; charset=utf-8")
			_, _ = writer.Write([]byte(report))
			return
		}
		singleJobID := ""
		if request.URL.Query().Get("job_id") != "" {
			singleJobID = jobIDs[0]
		}
		report, err := report.Build(s.Store, paths, runID, singleJobID, false, "", redact)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writer.Header().Set(headerContentType, "text/markdown; charset=utf-8")
		_, _ = writer.Write([]byte(report))
	})
	mux.HandleFunc("/api/artifacts", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		query := request.URL.Query()
		projectName, runID, jobID, attemptID := query.Get("project_name"), query.Get("run_id"), query.Get("job_id"), query.Get("attempt_id")
		listing, err := webArtifacts(s.Store, baseDir, projectName, runID, jobID, attemptID)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, s.webArtifactListingOf(listing, baseDir, projectName, runID))
	})
	mux.HandleFunc("/api/log-links", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		s.serveLogLinks(baseDir, writer, request)
	})
	mux.HandleFunc("/api/run-links", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		s.serveRunLinks(baseDir, writer, request)
	})
	mux.HandleFunc("/api/source-graph", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		s.serveSourceGraph(baseDir, writer, request)
	})
	mux.HandleFunc("/api/source-links", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		s.serveSourceLinks(baseDir, writer, request)
	})
	mux.HandleFunc("/api/source-commit", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		s.serveSourceCommit(baseDir, writer, request)
	})
	for path, serve := range map[string]func(string, http.ResponseWriter, *http.Request){
		"/api/log-addresses": s.serveLogAddresses, "/api/log-addresses/open": s.serveLogAddressOpen,
	} {
		mux.HandleFunc(path, func(writer http.ResponseWriter, request *http.Request) {
			if request.Method != http.MethodPost {
				methodNotAllowed(writer)
				return
			}
			serve(baseDir, writer, request)
		})
	}
	s.registerLaunchRoutes(mux, baseDir)
	mux.Handle("/tableview/", http.StripPrefix("/tableview", tableView{
		resolve:     func(request *http.Request) (tableViewSource, error) { return s.tableViewSourceOf(baseDir, request) },
		stylesheets: []string{"/web_fonts.css", "/web_tokens.css", "/web_app_highlight.css"},
		// Whoever may follow links out of the roots could write the files from a shell.
		editable: s.followsLinks,
		baseDirs: func() []string {
			var dirs []string
			for _, entry := range s.basedirEntries() {
				dirs = append(dirs, entry.Path)
			}
			return dirs
		},
	}.handler()))
	s.registerShellTableViewRoutes(mux)
	s.registerLauncherConfigRoutes(mux)
	for path, serve := range map[string]func(string, http.ResponseWriter, *http.Request){
		"/api/artifact-file": s.serveArtifactFile, "/api/artifact-text": s.serveArtifactText, "/api/artifact-directory": s.serveArtifactDirectory,
		"/api/artifact-array": s.serveArtifactArray,
		"/api/editor-target":  s.serveEditorTarget,
	} {
		mux.HandleFunc(path, func(writer http.ResponseWriter, request *http.Request) {
			if request.Method != http.MethodGet && request.Method != http.MethodHead {
				methodNotAllowed(writer)
				return
			}
			serve(baseDir, writer, request)
		})
	}
	mux.HandleFunc("/api/log", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		queueName := request.URL.Query().Get("project_name")
		runID, jobID := request.URL.Query().Get("run_id"), request.URL.Query().Get("job_id")
		stream := request.URL.Query().Get("stream")
		if stream == "" {
			stream = stateinternal.StdoutFileName
		}
		if !stateinternal.IsValidPathElement(queueName) || !stateinternal.IsValidPathElement(runID) || !stateinternal.IsValidPathElement(jobID) {
			writeWebError(writer, fmt.Errorf("project_name, run_id and job_id are required"))
			return
		}
		if stream != stateinternal.StdoutFileName && stream != stateinternal.StderrFileName {
			writeWebError(writer, fmt.Errorf("stream must be stdout or stderr"))
			return
		}
		projectDir, err := stateinternal.SafeJoin(filepath.Join(baseDir, "projects"), queueName)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		path, err := webLogPath(filepath.Join(projectDir, "runs"), runID, jobID, request.URL.Query().Get("attempt_id"), stream)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		// codeql[go/path-injection]: path is restricted by webLogPath to a validated stream file.
		data, err := os.ReadFile(path) // NOSONAR: path is restricted by validatedStateFile to stdout or stderr.
		if err != nil {
			writeWebError(writer, err)
			return
		}
		lines := strings.Split(string(data), "\n")
		if request.URL.Query().Get("tail") != "" {
			count, parseErr := strconv.Atoi(request.URL.Query().Get("tail"))
			if parseErr != nil || count < 1 {
				writeWebError(writer, fmt.Errorf("tail must be a positive integer"))
				return
			}
			before := 0
			if value := request.URL.Query().Get("before"); value != "" {
				before, parseErr = strconv.Atoi(value)
				if parseErr != nil || before < 0 {
					writeWebError(writer, fmt.Errorf("before must be a non-negative integer"))
					return
				}
			}
			end := len(lines) - before
			if value := request.URL.Query().Get("line"); value != "" {
				line, lineErr := strconv.Atoi(value)
				if lineErr != nil || line < 1 || request.URL.Query().Get("before") != "" {
					writeWebError(writer, fmt.Errorf("line must be a positive integer, without before"))
					return
				}
				if line > len(lines) {
					writeWebError(writer, fmt.Errorf("the log has %d lines, not %d", len(lines), line))
					return
				}
				// Some of what comes before it, and as much as fits of what follows.
				end = max(min(line-1-count/4, len(lines)-count), 0) + count
				end = min(end, len(lines))
				writer.Header().Set(logBeforeHeader, strconv.Itoa(len(lines)-end))
				writer.Header().Set(logLineHeader, strconv.Itoa(line-1-max(end-count, 0)))
			}
			if end < 0 {
				end = 0
			}
			start := end - count
			if start < 0 {
				start = 0
			}
			if start < end {
				lines = lines[start:end]
			} else {
				lines = nil
			}
			data = []byte(strings.Join(lines, "\n"))
		}
		writer.Header().Set(headerContentType, "text/plain; charset=utf-8")
		_, _ = writer.Write(data)
	})
	mux.HandleFunc("/api/output-word-cloud", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			methodNotAllowed(writer)
			return
		}
		projectName := request.URL.Query().Get("project_name")
		runID := request.URL.Query().Get("run_id")
		if !stateinternal.IsValidPathElement(projectName) || !stateinternal.IsValidPathElement(runID) {
			writeWebError(writer, fmt.Errorf("project_name and run_id are required"))
			return
		}
		paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		runDir, err := stateinternal.SafeJoin(paths.RunsDir, runID)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		summaryPath, err := stateinternal.ValidatedStateFile(runDir, "summary.json")
		if err != nil {
			writeWebError(writer, err)
			return
		}
		if _, err := stateinternal.LoadRunSummary(summaryPath); err != nil {
			writeWebError(writer, err)
			return
		}
		jobs, err := webprojection.LoadRunJobs(s.Store, runDir, "")
		if err != nil {
			writeWebError(writer, err)
			return
		}
		cloud, err := loadOutputWordCloud(runDir, paths.RunsDir, runID, jobs, request.URL.Query().Get("refresh") == "1")
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, cloud)
	})
	mux.HandleFunc("/api/copy", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var copyRequest webCopyRequest
		if err := json.NewDecoder(request.Body).Decode(&copyRequest); err != nil {
			writeWebError(writer, err)
			return
		}
		if !stateinternal.IsValidPathElement(copyRequest.QueueName) || !stateinternal.IsValidPathElement(copyRequest.RunID) || (copyRequest.JobID != "" && !stateinternal.IsValidPathElement(copyRequest.JobID)) {
			writeWebError(writer, fmt.Errorf("project_name and run_id are required"))
			return
		}
		destination := copyRequest.QueueName
		if copyRequest.ToProject != "" {
			if !stateinternal.IsValidPathElement(copyRequest.ToProject) {
				writeWebError(writer, fmt.Errorf("invalid to_project %q", copyRequest.ToProject))
				return
			}
			destination = copyRequest.ToProject
		}
		if copyRequest.JobID != "" {
			copyRequest.JobIDs = append(copyRequest.JobIDs, copyRequest.JobID)
		}
		for _, jobID := range copyRequest.JobIDs {
			if !stateinternal.IsValidPathElement(jobID) {
				writeWebError(writer, fmt.Errorf("job_ids must contain valid job IDs"))
				return
			}
		}
		if copyRequest.JobID != "" {
			if copyRequest.Selection != "" && copyRequest.Selection != "job-id" {
				writeWebError(writer, fmt.Errorf("job_id cannot be combined with selection %q", copyRequest.Selection))
				return
			}
			copyRequest.Selection = "job-id"
			copyRequest.Append = true
		}
		if copyRequest.Append && copyRequest.Overwrite {
			writeWebError(writer, fmt.Errorf("append and overwrite cannot be used together"))
			return
		}
		if copyRequest.Selection == "" {
			copyRequest.Selection = "failed"
		}
		if copyRequest.Selection != "all" && copyRequest.Selection != "failed" && copyRequest.Selection != "unfinished" && copyRequest.Selection != "success" && copyRequest.Selection != "job-id" {
			writeWebError(writer, fmt.Errorf("unsupported copy selection %q", copyRequest.Selection))
			return
		}
		message, err := s.Editor.CopyTo(baseDir, copyRequest.QueueName, copyRequest.RunID, destination, queueedit.CopyRequest{Selection: copyRequest.Selection, JobIDs: copyRequest.JobIDs, Append: copyRequest.Append, Overwrite: copyRequest.Overwrite})
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": message})
	})
	mux.HandleFunc("/api/change", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var change webChangeRequest
		if err := json.NewDecoder(request.Body).Decode(&change); err != nil {
			writeWebError(writer, err)
			return
		}
		if !stateinternal.IsValidPathElement(change.QueueName) || !stateinternal.IsValidPathElement(change.JobID) || len(change.Command) == 0 && len(change.SetEnvironment) == 0 && len(change.SetExecutorOptions) == 0 {
			writeWebError(writer, fmt.Errorf("project_name, job_id, and a queue change are required"))
			return
		}
		editor := s.Editor
		var warnings []string
		editor.Warn = func(warning string) { warnings = append(warnings, warning) }
		message, err := editor.Change(baseDir, change.QueueName, "", model.CommandSelector{IDs: []string{change.JobID}}, queueops.Mutation{
			Executor: change.Executor, ExecutorOptions: change.ExecutorOptions, ClearExecutorOptions: change.ClearExecutorOptions, SetExecutorOptions: change.SetExecutorOptions,
			Environment: change.Environment, ClearEnvironment: change.ClearEnvironment, SetEnvironment: change.SetEnvironment,
			WorkingDirectory: change.WorkingDirectory, ClearWorkingDirectory: change.ClearWorkingDirectory, SetJobName: change.SetJobName,
			DependsOn: change.DependsOn, ClearDependsOn: change.ClearDependsOn,
			DependsOnFinished: change.DependsOnFinished, ClearDependsOnFinished: change.ClearDependsOnFinished,
			DependsOnTask: change.DependsOnTask, ClearDependsOnTask: change.ClearDependsOnTask,
			DependsOnTaskFinished: change.DependsOnTaskFinished, ClearDependsOnTaskFinished: change.ClearDependsOnTaskFinished,
			Artifacts: change.Artifacts, ClearArtifacts: change.ClearArtifacts,
			ExpectWritten: change.ExpectWritten, ClearExpectWritten: change.ClearExpectWritten,
			RequireWritten: change.RequireWritten, ClearRequireWritten: change.ClearRequireWritten,
			RequireReadable: change.RequireReadable, ClearRequireReadable: change.ClearRequireReadable,
			RequireGPUs: change.RequireGPUs, ClearRequireGPUs: change.ClearRequireGPUs,
			RequireFree: change.RequireFree, ClearRequireFree: change.ClearRequireFree, Command: change.Command,
		})
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]any{"message": message, "warnings": warnings})
	})
	mux.HandleFunc("/api/remove", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var remove webRemoveRequest
		if err := json.NewDecoder(request.Body).Decode(&remove); err != nil {
			writeWebError(writer, err)
			return
		}
		if !stateinternal.IsValidPathElement(remove.QueueName) || !stateinternal.IsValidPathElement(remove.JobID) {
			writeWebError(writer, fmt.Errorf("project_name and job_id are required"))
			return
		}
		message, err := s.Editor.Remove(baseDir, remove.QueueName, "", model.CommandSelector{IDs: []string{remove.JobID}})
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": message})
	})
	mux.HandleFunc("/api/clear-run", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var clearRequest webClearRequest
		if err := json.NewDecoder(request.Body).Decode(&clearRequest); err != nil {
			writeWebError(writer, err)
			return
		}
		if !stateinternal.IsValidPathElement(clearRequest.QueueName) || !stateinternal.IsValidPathElement(clearRequest.RunID) {
			writeWebError(writer, fmt.Errorf("project_name and run_id are required"))
			return
		}
		if err := s.Editor.DeleteRun(baseDir, clearRequest.QueueName, clearRequest.RunID); err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": "run history deleted"})
	})
	mux.HandleFunc("/api/create-basedir", s.handleCreateBaseDir(allowControl))
	mux.HandleFunc("/api/delete-project", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var deleteRequest webDeleteProjectRequest
		if err := json.NewDecoder(request.Body).Decode(&deleteRequest); err != nil {
			writeWebError(writer, err)
			return
		}
		if !stateinternal.IsValidPathElement(deleteRequest.QueueName) {
			writeWebError(writer, fmt.Errorf("project_name is required"))
			return
		}
		editor := s.Editor
		var warnings []string
		editor.Warn = func(warning string) { warnings = append(warnings, warning) }
		message, err := editor.DeleteProject(baseDir, deleteRequest.QueueName)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]any{"message": message, "warnings": warnings})
	})
	mux.HandleFunc("/api/cancel-job", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var cancel webCancelRequest
		if err := json.NewDecoder(request.Body).Decode(&cancel); err != nil {
			writeWebError(writer, err)
			return
		}
		jobIDs, err := webJobIDs(cancel.JobID, cancel.JobIDs)
		if err != nil || !stateinternal.IsValidPathElement(cancel.QueueName) || !stateinternal.IsValidPathElement(cancel.RunID) {
			if err == nil {
				err = fmt.Errorf("project_name and run_id are required")
			}
			writeWebError(writer, err)
			return
		}
		message, err := s.Controller.Cancel(baseDir, cancel.QueueName, cancel.RunID, jobIDs, false, jobcontrol.CancelFromWeb)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": message})
	})
	resubmitJobs := func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var resubmit webResubmitRequest
		if err := json.NewDecoder(request.Body).Decode(&resubmit); err != nil {
			writeWebError(writer, err)
			return
		}
		jobIDs, err := webJobIDs("", resubmit.JobIDs)
		if err == nil && (!stateinternal.IsValidPathElement(resubmit.QueueName) || !stateinternal.IsValidPathElement(resubmit.RunID)) {
			err = fmt.Errorf("project_name and run_id are required")
		}
		if err == nil {
			err = checkWebExecutorOptions(resubmit.ExecutorOptions)
		}
		if err != nil {
			writeWebError(writer, err)
			return
		}
		resubmit.DryRun = resubmit.DryRun || request.URL.Path == "/api/resubmit-preview"
		message, targets, err := s.Controller.Resubmit(baseDir, resubmit.QueueName, resubmit.RunID, jobIDs, resubmit.ResubmitOptions, jobcontrol.CancelFromWeb)
		if err != nil {
			writeWebJSONStatus(writer, http.StatusBadRequest, map[string]any{"error": err.Error(), "message": message, "targets": targets})
			return
		}
		writeWebJSON(writer, map[string]any{"message": message, "targets": targets})
	}
	mux.HandleFunc("/api/resubmit", resubmitJobs)
	// A server predating previews would ignore dry_run on /api/resubmit.
	mux.HandleFunc("/api/resubmit-preview", resubmitJobs)
	mux.HandleFunc("/api/suspend-job", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var control webJobControlRequest
		if err := json.NewDecoder(request.Body).Decode(&control); err != nil {
			writeWebError(writer, err)
			return
		}
		jobIDs, err := webJobIDs(control.JobID, control.JobIDs)
		if err != nil || !stateinternal.IsValidPathElement(control.QueueName) || !stateinternal.IsValidPathElement(control.RunID) {
			if err == nil {
				err = fmt.Errorf("project_name and run_id are required")
			}
			writeWebError(writer, err)
			return
		}
		message, err := s.Controller.Control(baseDir, control.QueueName, control.RunID, jobIDs, "suspend")
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": message})
	})
	mux.HandleFunc("/api/resume-job", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var control webJobControlRequest
		if err := json.NewDecoder(request.Body).Decode(&control); err != nil {
			writeWebError(writer, err)
			return
		}
		jobIDs, err := webJobIDs(control.JobID, control.JobIDs)
		if err != nil || !stateinternal.IsValidPathElement(control.QueueName) || !stateinternal.IsValidPathElement(control.RunID) {
			if err == nil {
				err = fmt.Errorf("project_name and run_id are required")
			}
			writeWebError(writer, err)
			return
		}
		message, err := s.Controller.Control(baseDir, control.QueueName, control.RunID, jobIDs, "resume")
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": message})
	})
	mux.HandleFunc("/api/unlock", s.handleUnlock(baseDir))
	mux.HandleFunc("/api/continue", s.handleContinue(baseDir))
	mux.HandleFunc("/api/cancel-run", func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodPost {
			methodNotAllowed(writer)
			return
		}
		if !allowControl {
			forbiddenReadOnly(writer)
			return
		}
		var cancel webCancelRunRequest
		if err := json.NewDecoder(request.Body).Decode(&cancel); err != nil {
			writeWebError(writer, err)
			return
		}
		if !stateinternal.IsValidPathElement(cancel.QueueName) || !stateinternal.IsValidPathElement(cancel.RunID) {
			writeWebError(writer, fmt.Errorf("project_name and run_id are required"))
			return
		}
		message, err := s.Controller.Cancel(baseDir, cancel.QueueName, cancel.RunID, nil, false, jobcontrol.CancelFromWeb)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, map[string]string{"message": message})
	})
	return mux
}

func (s site) handleWebProjects(writer http.ResponseWriter, request *http.Request, defaultBaseDir string) {
	if request.Method != http.MethodGet {
		methodNotAllowed(writer)
		return
	}
	targetBaseDir := defaultBaseDir
	if id := request.URL.Query().Get("basedir_id"); id != "" {
		found := false
		for _, entry := range s.basedirEntries() {
			if entry.ID == id {
				targetBaseDir = entry.Path
				found = true
				break
			}
		}
		if !found {
			http.NotFound(writer, request)
			return
		}
	}
	projects, err := s.projectNames(targetBaseDir)
	if errors.Is(err, stateinternal.ErrBaseDirMissing) {
		http.Error(writer, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		writeWebError(writer, err)
		return
	}
	writeWebJSON(writer, map[string][]string{"projects": projects})
}

func (s site) loadWebConfigFiles(baseDir, projectName, runID string) ([]webprojection.ConfigFile, error) {
	if projectName == "" {
		if runID != "" {
			return nil, fmt.Errorf("project_name is required with run_id")
		}
	} else {
		if !stateinternal.IsValidPathElement(projectName) {
			return nil, fmt.Errorf("invalid project_name %q", projectName)
		}
		if runID != "" {
			if !stateinternal.IsValidPathElement(runID) {
				return nil, fmt.Errorf("invalid run_id %q", runID)
			}
			return s.loadRunConfigFiles(baseDir, projectName, runID)
		}
	}
	loaded, err := config.Load(s.WorkspaceDir, baseDir, projectName)
	if err != nil {
		return nil, err
	}
	files := make([]webprojection.ConfigFile, 0, len(loaded.Sources))
	for _, source := range loaded.Sources {
		path := source.Path
		// codeql[go/path-injection]: paths contain only resolved config files or validated run context entries.
		data, err := os.ReadFile(path) // NOSONAR: paths contain only the resolved global/project config files or validated run context entries.
		if err != nil {
			return nil, err
		}
		files = append(files, webprojection.ConfigFile{Scope: source.Scope, Path: path, Content: string(data)})
	}
	return files, nil
}

func (s site) saveSelectedConfig(baseDir string, request webSaveConfigRequest) (string, error) {
	files, err := s.loadWebConfigFiles(baseDir, request.QueueName, "")
	if err != nil {
		return "", err
	}
	var selected *webprojection.ConfigFile
	for i := range files {
		file := &files[i]
		if request.Path == file.Path && request.Scope == file.Scope || request.Path == "" && request.Scope == "" && len(files) == 1 {
			selected = file
		}
	}
	if selected == nil {
		return "", fmt.Errorf("select an existing allowed config source by scope and path")
	}
	values, err := config.Parse(selected.Path, []byte(request.Content))
	if err != nil {
		return "", fmt.Errorf("invalid %s config: %w", strings.TrimPrefix(filepath.Ext(selected.Path), "."), err)
	}
	if err := config.Validate(selected.Scope, selected.Path, values); err != nil {
		return "", err
	}
	if _, err := limits.CheckFile(selected.Scope, selected.Path, values); err != nil {
		return "", err
	}
	if _, err := budget.CheckFile(selected.Scope, selected.Path, values); err != nil {
		return "", err
	}
	if err := keepsWebAuthToken(*selected, values); err != nil {
		return "", err
	}
	if err := atomicWriteNotificationConfig(selected.Path, []byte(request.Content)); err != nil {
		return "", err
	}
	return selected.Path, nil
}

// keepsWebAuthToken refuses a save that adds, changes, or removes auth-token,
// at the top level or in [web]. Anyone who can save config here could
// otherwise choose the token of the next rotari web, including one with the
// terminal or launchers on, which always require a token (WEB-36).
func keepsWebAuthToken(file webprojection.ConfigFile, values map[string]any) error {
	// A current file that does not parse sets no token, so a save that
	// repairs it may not add one.
	current, err := config.Parse(file.Path, []byte(file.Content))
	if err != nil {
		current = nil
	}
	if !reflect.DeepEqual(webAuthTokens(current), webAuthTokens(values)) {
		return fmt.Errorf("auth-token cannot be changed from the Web UI; edit %s directly", file.Path)
	}
	return nil
}

func webAuthTokens(values map[string]any) [2]any {
	var tokens [2]any
	tokens[0] = values["auth-token"]
	if section, ok := values["web"].(map[string]any); ok {
		tokens[1] = section["auth-token"]
	}
	return tokens
}

func (s site) configSources(baseDir, projectName string) []model.ConfigSource {
	loaded, err := config.Load(s.WorkspaceDir, baseDir, projectName)
	if err != nil {
		return nil
	}
	return loaded.Sources
}

func (s site) configPath(baseDir, projectName string) string {
	sources := s.configSources(baseDir, projectName)
	if len(sources) == 0 {
		return ""
	}
	return sources[len(sources)-1].Path
}

func (s site) loadRunConfigFiles(baseDir, projectName, runID string) ([]webprojection.ConfigFile, error) {
	paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		return nil, err
	}
	runDir, err := stateinternal.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return nil, err
	}
	context, err := stateinternal.LoadContext(s.Store, runDir)
	if err != nil {
		return nil, err
	}
	if len(context.ConfigSnapshotFiles) == 0 {
		return loadLegacyRunConfigFiles(baseDir, projectName, context.ConfigPaths)
	}
	snapshotDir, err := stateinternal.SafeJoin(runDir, "configs")
	if err != nil {
		return nil, err
	}
	files := make([]webprojection.ConfigFile, 0, len(context.ConfigSnapshotFiles))
	for _, fileName := range context.ConfigSnapshotFiles {
		snapshotPath, err := stateinternal.SafeJoin(snapshotDir, fileName)
		if err != nil {
			return nil, err
		}
		// codeql[go/path-injection]: snapshotPath is safely joined below the validated run directory.
		data, err := os.ReadFile(snapshotPath) // NOSONAR: snapshotPath is safely joined below the validated run directory.
		if err != nil {
			return nil, err
		}
		if fileName == notification.FileName {
			// The command's argv and the Webhook URL may hold secrets. Runs
			// started before snapshots were redacted kept them whole.
			data = redactedNotificationSnapshot(data)
		} else {
			data = redactedEnvironmentSnapshot(fileName, data)
		}
		files = append(files, webprojection.ConfigFile{Path: snapshotPath, Content: string(data)})
	}
	return files, nil
}

func redactedEnvironmentSnapshot(name string, data []byte) []byte {
	values, err := config.Parse(name, data)
	if err != nil {
		return []byte("# This config snapshot does not parse; its content is not shown.\n")
	}
	env, _ := values["environment"].(map[string]any)
	if env["set"] == nil {
		return data
	}
	if assignments, ok := env["set"].(map[string]any); ok {
		for name := range assignments {
			assignments[name] = "[redacted]"
		}
	} else {
		env["set"] = "[redacted]"
	}
	var redacted []byte
	switch filepath.Ext(name) {
	case ".yaml":
		redacted, err = yaml.Marshal(values)
	case ".json":
		redacted, err = json.MarshalIndent(values, "", "  ")
	default:
		redacted, err = config.Marshal(values)
	}
	if err != nil {
		return []byte("# Cannot redact this config snapshot; its content is not shown.\n")
	}
	return redacted
}

// redactedNotificationSnapshot is a run's notifications.toml snapshot
// without the command's argv and the Webhook URL; one that does not parse is
// not shown at all.
func redactedNotificationSnapshot(data []byte) []byte {
	redacted, err := notification.Redact(data)
	if err != nil {
		return []byte("# This notifications.toml snapshot does not parse; its content is not shown, since it may hold secrets.\n")
	}
	return redacted
}

func webConfigTargets(baseDir, projectName string, workspaceDirs ...string) ([]webConfigTarget, error) {
	configHome, err := config.HomeDir()
	if err != nil {
		return nil, err
	}
	targets := []webConfigTarget{
		{Location: "global", Path: filepath.Join(configHome, webConfigFileName)},
		{Location: "basedir", Path: filepath.Join(baseDir, webConfigFileName)},
	}
	if len(workspaceDirs) > 0 && workspaceDirs[0] != "" {
		targets = append(targets, webConfigTarget{Location: "workspace", Path: filepath.Join(workspaceDirs[0], config.WorkspaceFile)})
	}
	if projectName == "" {
		return targets, nil
	}
	if !stateinternal.IsValidPathElement(projectName) {
		return nil, fmt.Errorf("invalid project_name %q", projectName)
	}
	paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		return nil, err
	}
	return append(targets, webConfigTarget{Location: "project", Path: filepath.Join(paths.ProjectDir, webConfigFileName)}), nil
}

func webNotificationConfigTargets(baseDir, projectName string) ([]webConfigTarget, error) {
	configHome, err := config.HomeDir()
	if err != nil {
		return nil, err
	}
	targets := []webConfigTarget{
		{Location: "global", Path: filepath.Join(configHome, notification.FileName)},
		{Location: "basedir", Path: filepath.Join(baseDir, notification.FileName)},
	}
	if projectName == "" {
		return targets, nil
	}
	if !stateinternal.IsValidPathElement(projectName) {
		return nil, fmt.Errorf("invalid project_name %q", projectName)
	}
	paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		return nil, err
	}
	return append(targets, webConfigTarget{Location: "project", Path: filepath.Join(paths.ProjectDir, notification.FileName)}), nil
}

func loadWebNotificationConfig(baseDir, projectName string) (notification.Loaded, []webConfigTarget, error) {
	if projectName != "" && !stateinternal.IsValidPathElement(projectName) {
		return notification.Loaded{}, nil, fmt.Errorf("invalid project_name %q", projectName)
	}
	loaded, err := notification.Load(baseDir, projectName)
	if err != nil {
		return notification.Loaded{}, nil, err
	}
	targets, err := webNotificationConfigTargets(baseDir, projectName)
	return loaded, targets, err
}

func generateWebNotificationConfig(baseDir, projectName, location string) (string, error) {
	targets, err := webNotificationConfigTargets(baseDir, projectName)
	if err != nil {
		return "", err
	}
	for _, target := range targets {
		if target.Location != location {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target.Path), stateinternal.DirectoryMode()); err != nil {
			return "", err
		}
		if err := atomicWriteNotificationConfig(target.Path, notification.Template()); err != nil {
			return "", err
		}
		return target.Path, nil
	}
	return "", fmt.Errorf("invalid notification config location %q", location)
}

func saveWebNotificationConfig(baseDir string, request webSaveNotificationConfigRequest) (string, error) {
	loaded, err := notification.Load(baseDir, request.QueueName)
	if err != nil {
		return "", err
	}
	if loaded.Path == "" {
		return "", fmt.Errorf("no notifications.toml exists to edit")
	}
	if request.ChangeWebhookURL {
		request.Settings.Webhook.URL = request.WebhookURL
	} else {
		request.Settings.Webhook.URL = loaded.Settings.Webhook.URL
	}
	change := notification.CommandSave{Argv: request.CommandArgv, ChangeArgv: request.ChangeCommandArgv}
	if request.Command != nil {
		change.Settings, change.Timeout = &request.Command.ChannelSettings, request.Command.Timeout
	}
	command, err := notification.ApplyCommandSave(loaded.Settings.Command, change)
	if err != nil {
		return "", err
	}
	request.Settings.Command = command
	data, err := notification.Marshal(request.Settings)
	if err != nil {
		return "", err
	}
	if err := atomicWriteNotificationConfig(loaded.Path, data); err != nil {
		return "", err
	}
	return loaded.Path, nil
}

func atomicWriteNotificationConfig(path string, data []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".notifications-*.toml")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(stateinternal.FileMode()); err != nil {
		temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

func (s site) generateWebConfig(baseDir, projectName, location string) (string, error) {
	targets, err := webConfigTargets(baseDir, projectName, s.WorkspaceDir)
	if err != nil {
		return "", err
	}
	var target string
	for _, candidate := range targets {
		if candidate.Location == location {
			target = candidate.Path
			break
		}
	}
	if target == "" {
		return "", fmt.Errorf("invalid config location %q", location)
	}
	directory := filepath.Dir(target)
	existing := config.FilePaths(directory)
	if location == "workspace" {
		existing = nil
	}
	if len(existing) > 1 {
		return "", fmt.Errorf("multiple config files found in %s: %s", directory, strings.Join(existing, ", "))
	}
	if len(existing) == 1 && filepath.Clean(existing[0]) != filepath.Clean(target) {
		return "", fmt.Errorf("config file %s already exists; remove it before generating config.toml", existing[0])
	}
	data, err := s.ConfigTemplate()
	if s.ConfigTemplateForScope != nil {
		data, err = s.ConfigTemplateForScope(location)
	}
	if err != nil {
		return "", err
	}
	// codeql[go/path-injection]: directory is the resolved config directory.
	if err := os.MkdirAll(directory, stateinternal.DirectoryMode()); err != nil {
		return "", err
	}
	// codeql[go/path-injection]: target is the resolved config file path.
	if err := os.WriteFile(target, data, stateinternal.FileMode()); err != nil {
		return "", err
	}
	return target, nil
}

func loadLegacyRunConfigFiles(baseDir, projectName string, configPaths []string) ([]webprojection.ConfigFile, error) {
	allowed := make(map[string]bool)
	for _, path := range config.PathsForRun(baseDir, projectName) {
		allowed[filepath.Clean(path)] = true
	}
	allowedPaths := make([]string, 0, len(configPaths))
	for _, path := range configPaths {
		cleanPath := filepath.Clean(path)
		if allowed[cleanPath] {
			allowedPaths = append(allowedPaths, cleanPath)
		}
	}
	if len(allowedPaths) == 0 {
		return nil, nil
	}
	path := allowedPaths[len(allowedPaths)-1]
	data, err := os.ReadFile(path) // NOSONAR: path is one of the current allowed config locations.
	if err != nil {
		return nil, err
	}
	return []webprojection.ConfigFile{{Path: path, Content: string(redactedEnvironmentSnapshot(path, data))}}, nil
}

// loadWebIndex returns lightweight project/run metadata plus details for active runs.
// Project queues and completed run details are fetched separately when needed.
// The page polls it: the active runs' details update an open run page, and the
// two latest summaries update a project expanded in the sidebar, whose own
// data is not polled, also when a new run starts as the previous one ends.
func (s site) loadWebIndex(baseDir string) (webprojection.State, error) {
	state := webprojection.State{BaseDir: baseDir, ConfigPath: s.configPath(baseDir, ""), ConfigSources: s.configSources(baseDir, ""), Environments: s.environments(), UpdatedAt: time.Now().UTC().Format(time.RFC3339)}
	for index := range state.Environments {
		_, state.Environments[index].Set = os.LookupEnv(state.Environments[index].Name)
	}
	// A missing basedir is marked in the sidebar (basedirEntries); its page is
	// empty, as is the server's own basedir before its first run.
	names, err := stateinternal.ProjectNamesOrNone(baseDir)
	if err != nil {
		return webprojection.State{}, err
	}
	for _, name := range names {
		project, projectErr := s.loadWebIndexProject(baseDir, name)
		if projectErr != nil {
			return webprojection.State{}, projectErr
		}
		state.Queues = append(state.Queues, project)
	}
	sort.Slice(state.Queues, func(i, j int) bool { return state.Queues[i].QueueName < state.Queues[j].QueueName })
	state.UpdatedAt = model.FormatDisplayTimestamp(state.UpdatedAt)
	return state, nil
}

func (s site) loadWebIndexProject(baseDir, projectName string) (webprojection.QueueState, error) {
	paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		return webprojection.QueueState{}, err
	}
	inspection, err := projectinternal.Inspect(paths)
	if err != nil {
		return webprojection.QueueState{}, err
	}
	project := webprojection.QueueState{QueueName: projectName, Queue: model.Queue{}, Runs: []webprojection.Run{}, ConfigPath: s.configPath(baseDir, projectName), ConfigSources: s.configSources(baseDir, projectName)}
	project.SetRunInspection(inspection)
	if err := setWebProjectServers(&project, paths); err != nil {
		return webprojection.QueueState{}, err
	}
	ids, err := webRunIDs(paths)
	if err != nil {
		return webprojection.QueueState{}, err
	}
	project.RunCount = len(ids)
	project.RunOrder = ids
	project.Revision = webProjectRevision(paths)
	selected := make(map[string]bool)
	for _, runID := range ids[:min(2, len(ids))] {
		selected[runID] = true
	}
	for _, current := range inspection.OpenRuns() {
		selected[current.RunID] = true
	}
	for _, runID := range ids {
		current, known := inspection.Run(runID)
		if !selected[runID] || known && current.State == projectinternal.Running {
			continue
		}
		run, loadErr := s.loadWebRunSummary(paths, runID, inspection)
		if loadErr != nil {
			return webprojection.QueueState{}, loadErr
		}
		project.Runs = append(project.Runs, run)
	}
	for _, active := range project.ActiveRuns {
		run, loadErr := s.loadWebRunDetailWithInspection(paths, active.RunID, inspection)
		if loadErr != nil {
			return webprojection.QueueState{}, loadErr
		}
		project.Runs = append(project.Runs, run)
	}
	rank := make(map[string]int, len(ids))
	for index, runID := range ids {
		rank[runID] = index
	}
	sort.SliceStable(project.Runs, func(i, j int) bool { return rank[project.Runs[i].RunID] < rank[project.Runs[j].RunID] })
	webprojection.FormatQueueDisplayTimes(&project)
	return project, nil
}

// loadWebState builds the full projection for static export.
func (s site) loadWebState(baseDir string) (webprojection.State, error) {
	state := webprojection.State{BaseDir: baseDir, ConfigPath: s.configPath(baseDir, ""), ConfigSources: s.configSources(baseDir, ""), Environments: s.environments(), UpdatedAt: time.Now().UTC().Format(time.RFC3339)}
	for index := range state.Environments {
		// Only expose whether the variable is set, never its value: it may hold secrets (API keys, tokens).
		_, state.Environments[index].Set = os.LookupEnv(state.Environments[index].Name)
	}
	queueNames, err := stateinternal.ProjectNamesOrNone(baseDir)
	if err != nil {
		return webprojection.State{}, err
	}
	for _, queueName := range queueNames {
		paths, err := stateinternal.ResolveProjectPaths(baseDir, queueName)
		if err != nil {
			return webprojection.State{}, err
		}
		queueState, err := s.loadWebQueueState(paths)
		if err != nil {
			return webprojection.State{}, err
		}
		queueState.ConfigPath = s.configPath(baseDir, queueName)
		queueState.ConfigSources = s.configSources(baseDir, queueName)
		state.Queues = append(state.Queues, queueState)
	}
	state.UpdatedAt = model.FormatDisplayTimestamp(state.UpdatedAt)
	return state, nil
}

func (s site) loadWebProjectOverview(baseDir, projectName string) (webprojection.QueueState, error) {
	paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		return webprojection.QueueState{}, err
	}
	queue, err := stateinternal.LoadQueue(paths.QueueFile)
	if err != nil {
		return webprojection.QueueState{}, err
	}
	inspection, err := projectinternal.Inspect(paths)
	if err != nil {
		return webprojection.QueueState{}, err
	}
	project := webprojection.QueueState{QueueName: projectName, ConfigPath: s.configPath(baseDir, projectName), ConfigSources: s.configSources(baseDir, projectName), Queue: queue, Runs: []webprojection.Run{}}
	project.SetRunInspection(inspection)
	if err := setWebProjectServers(&project, paths); err != nil {
		return webprojection.QueueState{}, err
	}
	ids, err := webRunIDs(paths)
	if err != nil {
		return webprojection.QueueState{}, err
	}
	project.RunCount = len(ids)
	project.RunOrder = ids
	project.Revision = webProjectRevision(paths)
	for _, runID := range ids {
		run, loadErr := s.loadWebRunSummary(paths, runID, inspection)
		if loadErr != nil {
			return webprojection.QueueState{}, loadErr
		}
		project.Runs = append(project.Runs, run)
	}
	formatWebQueueDisplayTimes(&project)
	return project, nil
}

func (s site) loadWebRunSummary(paths stateinternal.ProjectPaths, runID string, inspection projectinternal.Inspection) (webprojection.Run, error) {
	running := projectinternal.PhaseFrom(inspection, runID, false) == projectinternal.RunPhaseRunning
	summary, err := stateinternal.LoadRunSummary(filepath.Join(paths.RunsDir, runID, "summary.json"))
	if errors.Is(err, stateinternal.ErrNewerStateVersion) {
		return webprojection.Run{RunSummary: model.RunSummary{RunID: runID, Status: "unreadable"}, Unreadable: err.Error(), Running: running}, nil
	}
	hasSummary := err == nil
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return webprojection.Run{}, fmt.Errorf("read run %s summary: %w", runID, err)
		}
		summary = webprojection.UnfinishedSummary(inspection, runID)
	}
	if summary.RunID == "" {
		summary.RunID = runID
	}
	phase := projectinternal.PhaseFrom(inspection, runID, hasSummary)
	lifecycle := runview.LifecycleLabel(phase, summary)
	summary.Error = runview.RunError(summary)
	clientStatus, clientErr := runview.ClientStatusIn(paths, runID, phase)
	if clientErr != nil {
		clientStatus = model.RunClientStatus{State: "unknown"}
	}
	heartbeatWarning := ""
	if lifecycle == "running" {
		heartbeatWarning = runview.HeartbeatWarning(paths, runID, time.Now())
	}
	var interruption *model.RunInterruption
	if lifecycle == "interrupted" {
		if interruption, err = runview.LoadInterruptionNotice(paths, runID); err != nil {
			return webprojection.Run{}, err
		}
	}
	var released *runview.ReleasedRun
	releasedLabel := ""
	if lifecycle == "incomplete" {
		if released, err = runview.LoadReleased(paths, runID); err != nil {
			return webprojection.Run{}, err
		}
		releasedLabel = released.Label()
	}
	run := webprojection.Run{RunSummary: summary, Lifecycle: lifecycle, HeartbeatWarning: heartbeatWarning, Interruption: interruption, Released: released, ReleasedLabel: releasedLabel, ClientStatus: clientStatus, ClientLabel: runview.ClientStatusLabel(clientStatus), Running: running}
	run.SetSources(loadRunSources(paths, runID))
	return run, nil
}

func loadRunSources(paths stateinternal.ProjectPaths, runID string) (model.RunSources, error) {
	sources, _, err := stateinternal.LoadRunSources(filepath.Join(paths.RunsDir, runID))
	return sources, err
}

func (s site) loadWebRunDetail(baseDir, projectName, runID string) (webprojection.Run, error) {
	paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		return webprojection.Run{}, err
	}
	inspection, err := projectinternal.Inspect(paths)
	if err != nil {
		return webprojection.Run{}, err
	}
	run, err := s.loadWebRunDetailWithInspection(paths, runID, inspection)
	if err != nil {
		return webprojection.Run{}, err
	}
	runDir, err := stateinternal.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return webprojection.Run{}, err
	}
	warnings, err := runview.RunWarnings(runDir)
	if err != nil {
		return webprojection.Run{}, fmt.Errorf("read the warnings of run %s: %w", runID, err)
	}
	if warnings.Count > 0 {
		run.Warnings = &warnings
	}
	projection := webprojection.QueueState{Runs: []webprojection.Run{run}}
	webprojection.FormatQueueDisplayTimes(&projection)
	return projection.Runs[0], nil
}

func (s site) loadWebRunDetailWithInspection(paths stateinternal.ProjectPaths, runID string, inspection projectinternal.Inspection) (webprojection.Run, error) {
	if _, err := stateinternal.SafeJoin(paths.RunsDir, runID); err != nil {
		return webprojection.Run{}, err
	}
	loaded, err := webprojection.LoadQueueState(webprojection.QueueLoader{
		ProjectName: paths.ProjectName,
		Paths:       paths,
		Queue:       func() (model.Queue, error) { return model.Queue{}, nil },
		Inspection:  inspection,
		Runs:        func() ([]string, error) { return []string{runID}, nil },
		Summary: func(id string) (model.RunSummary, error) {
			return stateinternal.LoadRunSummary(filepath.Join(paths.RunsDir, id, "summary.json"))
		},
		Jobs: func(id string, _ model.RunSummary) ([]webprojection.Job, error) {
			return webprojection.LoadRunJobs(s.Store, filepath.Join(paths.RunsDir, id), "")
		},
		Context: func(id string) (model.RunContext, error) {
			return stateinternal.LoadContext(s.Store, filepath.Join(paths.RunsDir, id))
		},
		Sources: func(id string) (model.RunSources, bool, error) {
			return stateinternal.LoadRunSources(filepath.Join(paths.RunsDir, id))
		},
		Notes: func(id string) ([]model.Note, error) {
			return stateinternal.LoadRunNotes(filepath.Join(paths.RunsDir, id))
		},
		Samples: func(id string) []model.LoadSample {
			return stateinternal.ReadLoadSamples(loadSamplesPath(paths, id))
		},
		Smoke: func(id string) (*webprojection.SmokeRun, error) {
			return loadWebSmokeRun(filepath.Join(paths.RunsDir, id))
		},
	})
	if err != nil {
		return webprojection.Run{}, err
	}
	if len(loaded.Runs) == 0 {
		return webprojection.Run{}, fmt.Errorf("run %q not found", runID)
	}
	return loaded.Runs[0], nil
}

func webProjectRevision(paths stateinternal.ProjectPaths) string {
	revision := func(path string) string {
		info, err := os.Stat(path)
		if err != nil {
			return "-"
		}
		return fmt.Sprintf("%d:%d", info.ModTime().UnixNano(), info.Size())
	}
	return revision(paths.QueueFile) + "/" + revision(paths.MetaFile) + "/" + revision(paths.RunsDir) + "/" + revision(paths.LockFile) + "/" + revision(paths.SupervisorsDir)
}

// webRunIDs lists a project's runs newest first, in the shared run order
// (state.RunsNewestFirst).
func webRunIDs(paths stateinternal.ProjectPaths) ([]string, error) {
	return stateinternal.RunsNewestFirst(paths)
}

func loadWebServerState(projectDir string) webprojection.ServerState {
	state := webprojection.ServerState{}
	data, err := os.ReadFile(serverinternal.PIDPath(projectDir))
	if err != nil {
		return state
	}
	state.PIDFileExists = true
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err == nil && pid > 0 {
		state.PID = pid
	}
	return state
}

func setWebProjectServers(project *webprojection.QueueState, paths stateinternal.ProjectPaths) error {
	instances, err := serverinternal.ProjectInstances(paths)
	if err != nil {
		return err
	}
	project.Servers = []webprojection.ServerState{}
	for _, instance := range instances {
		dir, err := stateinternal.SupervisorDir(paths, instance.ID)
		if err != nil {
			return err
		}
		server := loadWebServerState(dir)
		server.InstanceID = instance.ID
		project.Servers = append(project.Servers, server)
	}
	switch len(project.Servers) {
	case 0:
		project.Server = loadWebServerState(paths.ProjectDir)
	case 1:
		project.Server = project.Servers[0]
	default:
		project.Server = webprojection.ServerState{}
	}
	return nil
}

func (s site) generateStaticWeb(outputDir string) error {
	baseDir := s.BaseDir
	state, err := s.loadWebState(baseDir)
	if err != nil {
		return err
	}
	logs := map[string]string{}
	artifacts := map[string]webArtifactListing{}
	var contents *staticArtifactCollector
	if s.StaticArtifactContents {
		contents = newStaticArtifactCollector(s, baseDir)
		apps, err := readStaticDemoApps(s.StaticDemoApps)
		if err != nil {
			return err
		}
		contents.apps = apps
	}
	reports := map[string]staticReportVariants{}
	wordClouds := map[string]outputWordCloud{}
	configTargets := map[string][]webConfigTarget{}
	configs := map[string][]webprojection.ConfigFile{}
	allTargets, err := webConfigTargets(baseDir, "", s.WorkspaceDir)
	if err != nil {
		return err
	}
	configTargets[""] = allTargets
	redactCurrent := func(files []webprojection.ConfigFile) []webprojection.ConfigFile {
		// Static exports also include the current sources, read-only.
		for i, file := range files {
			files[i].Content = string(redactedEnvironmentSnapshot(file.Path, []byte(file.Content)))
		}
		return files
	}
	if files, configErr := s.loadWebConfigFiles(baseDir, "", ""); configErr == nil {
		configs[staticConfigKey("", "")] = redactCurrent(files)
	}
	for index, queue := range state.Queues {
		targets, targetErr := webConfigTargets(baseDir, queue.QueueName, s.WorkspaceDir)
		if targetErr != nil {
			return targetErr
		}
		configTargets[queue.QueueName] = targets
		if files, configErr := s.loadWebConfigFiles(baseDir, queue.QueueName, ""); configErr == nil {
			configs[staticConfigKey(queue.QueueName, "")] = redactCurrent(files)
		}
		paths, pathErr := stateinternal.ResolveProjectPaths(baseDir, queue.QueueName)
		if pathErr != nil {
			continue
		}
		if state.Queues[index].SourceGraph, err = s.staticSourceGraph(paths); err != nil {
			return err
		}
		for _, run := range queue.Runs {
			if cloud, cloudErr := buildOutputWordCloud(paths.RunsDir, run.RunID, run.Jobs); cloudErr == nil {
				wordClouds[staticWordCloudKey(queue.QueueName, run.RunID)] = cloud
			}
			if files, configErr := s.loadWebConfigFiles(baseDir, queue.QueueName, run.RunID); configErr == nil {
				configs[staticConfigKey(queue.QueueName, run.RunID)] = files
			}
			if redacted, reportErr := report.Build(s.Store, paths, run.RunID, "", false, "", true); reportErr == nil {
				variants := staticReportVariants{Redacted: redacted}
				if unredacted, unredactedErr := report.Build(s.Store, paths, run.RunID, "", false, "", false); unredactedErr == nil {
					variants.Unredacted = unredacted
				}
				reports[staticReportKey(queue.QueueName, run.RunID, "")] = variants
			}
			for _, job := range run.Jobs {
				for _, stream := range []string{stateinternal.StdoutFileName, stateinternal.StderrFileName} {
					path, pathErr := webLogPath(paths.RunsDir, run.RunID, job.ID, "", stream)
					if pathErr == nil {
						if data, readErr := os.ReadFile(path); readErr == nil {
							logs[staticLogKey(queue.QueueName, run.RunID, job.ID, stream, "")] = string(data)
						}
					}
					if job.AttemptID != "" {
						attemptPath, attemptErr := webLogPath(paths.RunsDir, run.RunID, job.ID, job.AttemptID, stream)
						if attemptErr == nil {
							if attemptData, attemptReadErr := os.ReadFile(attemptPath); attemptReadErr == nil {
								logs[staticLogKey(queue.QueueName, run.RunID, job.ID, stream, job.AttemptID)] = string(attemptData)
							}
						}
					}
					for _, attempt := range job.Attempts {
						attemptPath, attemptErr := webLogPath(paths.RunsDir, run.RunID, job.ID, attempt.ID, stream)
						if attemptErr != nil {
							continue
						}
						if attemptData, attemptReadErr := os.ReadFile(attemptPath); attemptReadErr == nil {
							logs[staticLogKey(queue.QueueName, run.RunID, job.ID, stream, attempt.ID)] = string(attemptData)
						}
					}
				}
				for _, attemptID := range staticArtifactAttempts(job) {
					if listing, listErr := webArtifacts(s.Store, baseDir, queue.QueueName, run.RunID, job.ID, attemptID); listErr == nil {
						entry := webArtifactListing{ArtifactListing: listing}
						if contents != nil {
							contents.collect(queue.QueueName, run.RunID, job.ID, attemptID, &entry)
						}
						artifacts[staticArtifactsKey(queue.QueueName, run.RunID, job.ID, attemptID)] = entry
					}
				}
				if redacted, reportErr := report.Build(s.Store, paths, run.RunID, job.ID, false, "", true); reportErr == nil {
					variants := staticReportVariants{Redacted: redacted}
					if unredacted, unredactedErr := report.Build(s.Store, paths, run.RunID, job.ID, false, "", false); unredactedErr == nil {
						variants.Unredacted = unredacted
					}
					reports[staticReportKey(queue.QueueName, run.RunID, job.ID)] = variants
				}
			}
		}
	}
	stateJSON, err := json.Marshal(state)
	if err != nil {
		return err
	}
	logsJSON, err := json.Marshal(logs)
	if err != nil {
		return err
	}
	reportsJSON, err := json.Marshal(reports)
	if err != nil {
		return err
	}
	configTargetsJSON, err := json.Marshal(configTargets)
	if err != nil {
		return err
	}
	configsJSON, err := json.Marshal(configs)
	if err != nil {
		return err
	}
	wordCloudsJSON, err := json.Marshal(wordClouds)
	if err != nil {
		return err
	}
	artifactsJSON, err := json.Marshal(artifacts)
	if err != nil {
		return err
	}
	artifactData := staticArtifactData{}
	if contents != nil {
		artifactData = contents.data
	}
	artifactDataJSON, err := json.Marshal(artifactData)
	if err != nil {
		return err
	}
	var staticBaseDirs []webBaseDir
	for _, entry := range s.basedirEntries() {
		if entry.Current {
			staticBaseDirs = []webBaseDir{entry}
			break
		}
	}
	activityJSON, err := json.Marshal(staticActivity(staticBaseDirs, time.Now()))
	if err != nil {
		return err
	}
	var escapedState, escapedLogs, escapedReports, escapedConfigTargets, escapedConfigs, escapedWordClouds, escapedArtifacts, escapedArtifactData, escapedActivity bytes.Buffer
	json.HTMLEscape(&escapedState, stateJSON)
	json.HTMLEscape(&escapedLogs, logsJSON)
	json.HTMLEscape(&escapedReports, reportsJSON)
	json.HTMLEscape(&escapedConfigTargets, configTargetsJSON)
	json.HTMLEscape(&escapedConfigs, configsJSON)
	json.HTMLEscape(&escapedWordClouds, wordCloudsJSON)
	json.HTMLEscape(&escapedArtifacts, artifactsJSON)
	json.HTMLEscape(&escapedArtifactData, artifactDataJSON)
	json.HTMLEscape(&escapedActivity, activityJSON)
	bootstrap := "<script>\n" + composeStaticBootstrap(escapedState.String(), escapedLogs.String(), escapedReports.String(), escapedConfigTargets.String(), escapedConfigs.String(), escapedWordClouds.String(), escapedArtifacts.String(), escapedArtifactData.String(), escapedActivity.String()) + "\n</script>"
	baseTemplate := s.webPage(livePage{demo: s.StaticDemo, demoTerminal: s.StaticDemoTerminal != "", viewTabs: s.StaticDemo}, bootstrap)
	template := strings.Replace(baseTemplate, `href="/web_fonts.css"`, `href="web_fonts.css"`, 1)
	template = strings.Replace(template, `href="/web_tokens.css"`, `href="web_tokens.css"`, 1)
	template = strings.Replace(template, `href="/web_styles.css"`, `href="web_styles.css"`, 1)
	template = strings.Replace(template, `href="/web_app_highlight.css"`, `href="web_app_highlight.css"`, 1)
	template = strings.Replace(template, `href="/web_shell.css"`, `href="web_shell.css"`, 1)
	if template == baseTemplate {
		return errors.New("web HTML static stylesheet marker not found")
	}
	bootstrapAt := strings.Index(template, bootstrap)
	if bootstrap != "" && bootstrapAt < 0 {
		return errors.New("web HTML static bootstrap marker not found")
	}
	var recordings *staticDemoRecordings
	if s.StaticDemo {
		// Recorded before the old export is removed, so a failure leaves it.
		if recordings, err = s.recordStaticDemo(state); err != nil {
			return err
		}
	}
	var shells *staticTerminalRecording
	if s.StaticDemoTerminal != "" {
		if shells, err = s.recordStaticTerminal(state); err != nil {
			return err
		}
	}
	if contents != nil {
		if err := checkStaticDemoApps(contents.apps); err != nil {
			return err
		}
	}
	// writePage writes the page of directory, which knows its way to
	// the root and in a demo loads the recordings, before the bootstrap that
	// uses both.
	writePage := func(directory string) error {
		scripts, err := staticPageScripts(outputDir, directory, recordings != nil)
		if err != nil {
			return err
		}
		page := template[:bootstrapAt] + scripts + template[bootstrapAt:]
		if shells != nil {
			toRoot, err := filepath.Rel(directory, outputDir)
			if err != nil {
				return err
			}
			page = withStaticTerminal(page, filepath.ToSlash(toRoot))
		}
		if err := writeStaticWebPage(filepath.Join(directory, "index.html"), page); err != nil {
			return err
		}
		return writeStaticStylesheet(outputDir, directory)
	}
	if err := os.RemoveAll(outputDir); err != nil {
		return err
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return err
	}
	if err := writeStaticFonts(outputDir); err != nil {
		return err
	}
	if shells != nil {
		if err := writeStaticTerminal(outputDir, shells); err != nil {
			return err
		}
	}
	// A demo's root is Home, as the live server's is, with All projects at
	// projects/; a plain export opens on All projects.
	topPages := []string{"", "search", "activity"}
	if recordings != nil {
		if err := writeStaticRecordings(outputDir, recordings); err != nil {
			return err
		}
		if err := writeStaticViewTabs(outputDir); err != nil {
			return err
		}
		topPages = append(topPages, "projects", "usage", "hosts", "scheduled")
	}
	for _, name := range topPages {
		if err := writePage(filepath.Join(outputDir, name)); err != nil {
			return err
		}
	}
	projects, err := s.projectNames(baseDir)
	if err != nil {
		return err
	}
	now := time.Now()
	selection, err := resolveJobsDefault(jobsSelection{Default: true}, []string{baseDir}, now)
	if err != nil {
		return err
	}
	jobs, unreadable, err := joblist.CollectFinishedIn(s.Store, baseDir, projects, now, selection.Spans)
	if err != nil {
		return err
	}
	joblist.Sort(jobs)
	jobsView := newJobsView("../", projects, jobs, selection, false, s.Notifications, staticBaseDirs)
	jobsView.problems = jobsProblemTexts(unreadable)
	jobsView.demo = recordings != nil
	jobsView.demoSearch = recordings != nil && len(recordings.searches) > 0
	jobsHTML := jobsPage(livePage{demoTerminal: shells != nil, viewTabs: s.StaticDemo}, jobsView)
	if shells != nil {
		jobsHTML = withStaticTerminal(jobsHTML, "..")
	}
	if err := writeStaticWebPage(filepath.Join(outputDir, "jobs", "index.html"), jobsHTML); err != nil {
		return err
	}
	if err := writeStaticStylesheet(outputDir, filepath.Join(outputDir, "jobs")); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(outputDir, ".nojekyll"), nil, 0o644); err != nil {
		return err
	}
	if contents != nil {
		files, written, err := contents.write(outputDir)
		if err != nil {
			return err
		}
		if s.StaticArtifactsCopied != nil {
			s.StaticArtifactsCopied(files, written)
		}
	}
	for _, queue := range state.Queues {
		queuePath := filepath.Join(outputDir, "project", url.PathEscape(queue.QueueName))
		if err := writePage(queuePath); err != nil {
			return err
		}
		for _, run := range queue.Runs {
			if err := writePage(filepath.Join(queuePath, "run", url.PathEscape(run.RunID))); err != nil {
				return err
			}
		}
	}
	return nil
}

// Headers of /api/log?line=: how many lines follow those answered, and the index
// of the line among them.
const (
	logBeforeHeader = "X-Rotari-Log-Before"
	logLineHeader   = "X-Rotari-Log-Line"
)

func staticLogKey(queueName, runID, jobID, stream, attemptID string) string {
	return queueName + "/" + runID + "/" + jobID + "/" + stream + "/" + attemptID
}

func staticConfigKey(projectName, runID string) string {
	return projectName + "/" + runID
}

func webLogPath(runsDir, runID, jobID, attemptID, stream string) (string, error) {
	if stream != stateinternal.StdoutFileName && stream != stateinternal.StderrFileName {
		return "", fmt.Errorf("stream must be stdout or stderr")
	}
	if attemptID != "" {
		runDir, err := stateinternal.SafeJoin(runsDir, runID)
		if err != nil {
			return "", err
		}
		payload, decodeErr := stateinternal.DecodeAttemptID(attemptID)
		if decodeErr != nil || payload.RunID != runID || payload.JobID != jobID {
			return "", fmt.Errorf("attempt_id must identify this run and job")
		}
		jobDir, err := stateinternal.SpecificAttemptJobDir(runDir, jobID, attemptID)
		if err != nil {
			return "", err
		}
		return validatedLogPath(jobDir, stream)
	}
	jobDir, err := jobstatus.LogAttemptDir(runsDir, runID, jobID)
	if err != nil {
		return "", err
	}
	return validatedLogPath(jobDir, stream)
}

func validatedLogPath(jobDir, stream string) (string, error) {
	merged, err := stateinternal.ValidatedStateFile(jobDir, "output")
	if err != nil {
		return "", err
	}
	if _, statErr := os.Stat(merged); statErr == nil {
		return merged, nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", statErr
	}
	return stateinternal.ValidatedStateFile(jobDir, stream)
}

func staticReportKey(projectName, runID, jobID string) string {
	return projectName + "/" + runID + "/" + jobID
}

func staticWordCloudKey(projectName, runID string) string {
	return projectName + "/" + runID
}

func writeStaticWebPage(path, contents string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(contents), 0o644)
}

// writeStaticStylesheet writes the stylesheets beside a static page. Its
// web_fonts.css loads the fonts that writeStaticFonts put at the export root.
func writeStaticStylesheet(outputDir, directory string) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	toRoot, err := filepath.Rel(directory, outputDir)
	if err != nil {
		return err
	}
	fontPrefix := filepath.ToSlash(filepath.Join(toRoot, "fonts")) + "/"
	if err := os.WriteFile(filepath.Join(directory, "web_fonts.css"), []byte(fontFaceCSS(fontPrefix)), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(directory, "web_tokens.css"), []byte(webTokensCSS), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(directory, "web_styles.css"), []byte(webStylesCSS), 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(directory, "web_app_highlight.css"), []byte(webAppHighlightCSS), 0o644); err != nil {
		return err
	}
	if directory == outputDir {
		if err := os.WriteFile(filepath.Join(directory, "highlightjs-license.txt"), []byte(highlightLicense), 0o644); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(directory, "web_shell.css"), []byte(webShellCSS), 0o644)
}

func (s site) loadWebQueueState(paths stateinternal.ProjectPaths) (webprojection.QueueState, error) {
	inspection, err := projectinternal.Inspect(paths)
	if err != nil {
		return webprojection.QueueState{}, err
	}
	state, err := webprojection.LoadQueueState(webprojection.QueueLoader{
		ProjectName: paths.ProjectName,
		Paths:       paths,
		Queue:       func() (model.Queue, error) { return stateinternal.LoadQueue(paths.QueueFile) },
		Inspection:  inspection,
		Runs:        func() ([]string, error) { return webRunIDs(paths) },
		Summary: func(runID string) (model.RunSummary, error) {
			return stateinternal.LoadRunSummary(filepath.Join(paths.RunsDir, runID, "summary.json"))
		},
		Jobs: func(runID string, _ model.RunSummary) ([]webprojection.Job, error) {
			return webprojection.LoadRunJobs(s.Store, filepath.Join(paths.RunsDir, runID), "")
		},
		Context: func(runID string) (model.RunContext, error) {
			return stateinternal.LoadContext(s.Store, filepath.Join(paths.RunsDir, runID))
		},
		Sources: func(runID string) (model.RunSources, bool, error) {
			return stateinternal.LoadRunSources(filepath.Join(paths.RunsDir, runID))
		},
		Notes: func(runID string) ([]model.Note, error) {
			return stateinternal.LoadRunNotes(filepath.Join(paths.RunsDir, runID))
		},
		Samples: func(runID string) []model.LoadSample {
			return stateinternal.ReadLoadSamples(loadSamplesPath(paths, runID))
		},
		Smoke: func(runID string) (*webprojection.SmokeRun, error) {
			return loadWebSmokeRun(filepath.Join(paths.RunsDir, runID))
		},
	})
	if err != nil {
		return webprojection.QueueState{}, err
	}
	if err := setWebProjectServers(&state, paths); err != nil {
		return webprojection.QueueState{}, err
	}
	formatWebQueueDisplayTimes(&state)
	return state, nil
}

func formatWebQueueDisplayTimes(state *webprojection.QueueState) {
	webprojection.FormatQueueDisplayTimes(state)
}

func writeWebJSON(writer http.ResponseWriter, value any) {
	writer.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(writer).Encode(value)
}

// writeWebJSONStatus writes value as JSON with status.
func writeWebJSONStatus(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

func writeWebError(writer http.ResponseWriter, err error) {
	http.Error(writer, err.Error(), http.StatusBadRequest)
}

func (s site) webHTML() string {
	return s.webPage(livePage{}, "")
}

func (s site) webPage(page livePage, bootstrap string) string {
	basedirs := s.basedirEntries()
	if bootstrap != "" {
		for _, entry := range basedirs {
			if entry.Current {
				basedirs = []webBaseDir{entry}
				break
			}
		}
	}
	html := composeWebPage(page, s.Executors, s.Notifications, bootstrap, basedirs)
	logout := ""
	if s.AuthEnabled {
		logout = `<form method="post" action="/_auth/logout"><button type="submit">Sign out</button></form>`
	}
	return strings.Replace(html, "__ROTARI_AUTH_LOGOUT__", logout, 1)
}

func methodNotAllowed(writer http.ResponseWriter) {
	writer.WriteHeader(http.StatusMethodNotAllowed)
}

func forbiddenReadOnly(writer http.ResponseWriter) {
	http.Error(writer, "the web UI is read-only; restart with --allow-control to enable job control", http.StatusForbidden)
}

func loadSamplesPath(paths stateinternal.ProjectPaths, runID string) string {
	runDir, err := stateinternal.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return ""
	}
	return filepath.Join(runDir, stateinternal.LoadSamplesFileName)
}

func yesNo(value bool) string {
	if value {
		return "yes"
	}
	return "-"
}
