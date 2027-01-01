package webui

import (
	"context"
	"os"
	"time"

	"github.com/rotari-dev/rotari/internal/autocontinue"
	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/jobcontrol"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/queueops"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/terminal"
	"github.com/rotari-dev/rotari/internal/updatecheck"
	"github.com/rotari-dev/rotari/internal/web"
)

// Options configures the Web UI for one base directory.
type Options struct {
	BaseDir string
	// MasterDir names the registry these callbacks and the inbox belong to.
	MasterDir string
	// WorkspaceDir is captured at server startup, never a viewed job's cwd.
	WorkspaceDir string
	// RootBaseDir is the Web process's original state directory and anchors
	// the unprefixed routes while the browser switches to other basedirs.
	RootBaseDir string
	// BaseDirs are previously registered state directories available to switch
	// to from the sidebar. BaseDir is always included.
	BaseDirs []string
	// ReloadBaseDirs, when set, rereads BaseDirs on each page load and on
	// /api/basedirs (the Refresh button); other requests reuse the last list.
	ReloadBaseDirs func() ([]string, error)
	// CreateBaseDir creates an empty basedir and registers it where
	// ReloadBaseDirs reads, for POST /api/create-basedir; nil where basedirs
	// cannot be created, such as a static export.
	CreateBaseDir func(path string) (basedirregistry.Created, error)
	// AllowControl enables the endpoints that edit queues, configs, and runs.
	AllowControl bool
	// AuthEnabled adds the sign-out control to the main Web page.
	AuthEnabled bool
	// Notifications is the default of the desktop notification toggle.
	Notifications bool
	// ArtifactRoots are directories, besides each job's working directory,
	// whose recorded artifact candidates the live server may serve.
	ArtifactRoots []string
	// StaticDemo makes a static export also record the read-only live
	// server's answers for Home, Usage, Scheduled, duration estimates, stickies, the
	// inbox, and StaticDemoSearches (static_demo.go). Only the published
	// demo sets it.
	StaticDemo bool
	// StaticDemoSearches is a JSON file of example History searches a demo
	// records and offers (staticDemoSearch); empty records none.
	StaticDemoSearches string
	// StaticDemoApps is a JSON file of recorded apps a demo opens where a live
	// server launches them (staticDemoApp); empty has none.
	StaticDemoApps string
	// StaticDemoTerminal is a JSON file of the shells a demo runs and records for its
	// terminal (staticDemoTerminal); empty has no terminal.
	StaticDemoTerminal string
	// StaticArtifactContents makes a static export copy the contents of
	// previewable artifact candidates, so previews work without a server.
	StaticArtifactContents bool
	// StaticArtifactsCopied, when set, is told how many files and bytes a
	// static export copied for StaticArtifactContents.
	StaticArtifactsCopied func(files int, bytes int64)
	// NotificationLog holds the notifications runs recorded, which the live
	// inbox shows; nil for a static export.
	NotificationLog *notificationlog.Log
	// Launches is set when rotari web runs with --allow-exec.
	Launches *LaunchOptions
	// Terminal is set when rotari web runs with --allow-terminal.
	Terminal *terminal.Keeper
	// Ports opens ports from the terminal panel; set with Terminal. Its Handler
	// goes around the server's.
	Ports *PortRelay
	// NoteFiles holds the tickets that open notes' documents; the live server
	// makes its own when nil.
	NoteFiles *NoteFiles
	// Scheduler is set when rotari web runs with --allow-exec: it does the
	// periodic work, the scheduled queues and host probes of the listed state directories
	// and the checks of Clusters.
	Scheduler *periodic.Scheduler
	// Clusters are the clusters whose interrupted runs the scheduler
	// continues; the Scheduled page shows and edits them. Nil for a plain static
	// export.
	Clusters *autocontinue.Kind
	// RotariPath finds the rotari binary that probe jobs run, for POST
	// /api/probe-hosts/round.
	RotariPath func() (string, error)
	// Shutdown stops the live server as SIGTERM does; POST /_server/shutdown and the
	// Settings menu's Stop server call it when job control is on. Nil for a static
	// export, which has neither.
	Shutdown func()
	// UpdateCheck compares this rotari with the latest release when the Settings menu's
	// Check for updates asks, through GET /_server/update-check. Nil for a static
	// export, which offers neither.
	UpdateCheck func(context.Context) (updatecheck.Result, error)
	// About says which rotari serves the pages, in their Settings menu; empty for a
	// static export and when nothing says.
	About About
	// LauncherFile is where launchers.toml is read from. Explanations of why
	// launching is unavailable name it even when Launches is nil.
	LauncherFile string

	Store      state.Store
	Editor     queueops.Editor
	Controller jobcontrol.Controller
	// ContinueRun starts a replacement supervisor for an interrupted run.
	ContinueRun func(state.ProjectPaths, serverinternal.Request) (serverinternal.Response, error)
	// Executors lists the executor names the UI offers.
	Executors []string
	// Environments are included in the Web state projection.
	Environments []web.EnvironmentDefinition
	// ConfigTemplate returns the TOML config template that "generate config"
	// writes.
	ConfigTemplate         func() ([]byte, error)
	ConfigTemplateForScope func(string) ([]byte, error)
}

// site serves one Options.
// About is which rotari serves the pages: its version, as the first line of rotari
// version says it, the page of its release notes for a release build (empty
// otherwise), what it was installed from as rotari version names it (empty for a
// local build), and the path of its binary, or why that is not known.
type About struct {
	Version         string
	ReleaseNotesURL string
	InstallSource   string
	Executable      string
	ExecutableError string
}

type site struct {
	Options
	masters      map[string]site
	masterPrefix string
	masterMenu   string
	// registered is shared by every basedir mount of one registry.
	registered *registeredBaseDirs
	// shellTableViews holds the Table viewer sources issued for terminal
	// shells' directories; nil for a static export.
	shellTableViews *shellTableViews
	// usageCache keeps /api/usage scans and duration histories for a
	// minute; nil for a static export.
	usageCache *usageCache
	// runLinks keeps what was read of runs' logs for /api/run-links; nil for a
	// static export, whose page searches its own copies.
	runLinks *runLinksCache
	// sourceGraphs keeps the last answers of /api/source-graph.
	sourceGraphs *sourceCache[web.SourceGraph]
	// sourceLinks keeps those of /api/source-links.
	sourceLinks *sourceCache[web.SourceLinks]
	// startedAt is when the live server started, which /api/server answers.
	startedAt time.Time
}

func (s site) environments() []web.EnvironmentDefinition {
	return append([]web.EnvironmentDefinition(nil), s.Environments...)
}

func newSite(options Options) site {
	if options.WorkspaceDir == "" {
		options.WorkspaceDir, _ = os.Getwd()
	}
	if options.NoteFiles == nil {
		options.NoteFiles = NewNoteFiles()
	}
	registered := &registeredBaseDirs{dirs: options.BaseDirs, reload: options.ReloadBaseDirs}
	return site{Options: options, registered: registered, shellTableViews: newShellTableViews(), usageCache: newUsageCache(), runLinks: newRunLinksCache(), sourceGraphs: newSourceCache[web.SourceGraph](), sourceLinks: newSourceCache[web.SourceLinks](), startedAt: time.Now()}
}

// GenerateStatic writes a read-only static export of the Web UI to
// outputDir, replacing what is there.
func GenerateStatic(outputDir string, options Options) error {
	if options.WorkspaceDir == "" {
		options.WorkspaceDir, _ = os.Getwd()
	}
	options.AuthEnabled = false
	return site{Options: options}.generateStaticWeb(outputDir)
}
