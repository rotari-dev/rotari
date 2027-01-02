package webui

import (
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"html"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/diagnose"
	"github.com/rotari-dev/rotari/internal/joblist"
)

//go:embed assets/web_template.html
var webTemplateHTML string

//go:embed assets/web_app_core.js
var webAppCoreJS string

//go:embed assets/web_app_actions.js
var webAppActionsJS string

//go:embed assets/web_app_logs.js
var webAppLogsJS string

//go:embed assets/vendor/highlight.min.js
var highlightJS string

//go:embed assets/vendor/highlightjs-license.txt
var highlightLicense string

//go:embed assets/web_app_markdown.js
var webAppMarkdownJS string

//go:embed assets/web_app_highlight.js
var webAppHighlightJS string

//go:embed assets/web_app_highlight.css
var webAppHighlightCSS string

//go:embed assets/web_app_previews.js
var webAppPreviewsJS string

//go:embed assets/web_app_artifacts.js
var webAppArtifactsJS string

//go:embed assets/web_app_launches.js
var webAppLaunchesJS string

//go:embed assets/web_app_tables.js
var webAppTablesJS string

//go:embed assets/web_app_charts.js
var webAppChartsJS string

//go:embed assets/web_app_matrix.js
var webAppMatrixJS string

//go:embed assets/web_app_graph.js
var webAppGraphJS string

//go:embed assets/web_app_source_graph.js
var webAppSourceGraphJS string

//go:embed assets/web_app_commit_links.js
var webAppCommitLinksJS string

//go:embed assets/web_app_commit_view.js
var webAppCommitViewJS string

//go:embed assets/web_app_run_links.js
var webAppRunLinksJS string

//go:embed assets/web_app_notifications.js
var webAppNotificationsJS string

//go:embed assets/web_app_search.js
var webAppSearchJS string

//go:embed assets/web_app_activity.js
var webAppActivityJS string

//go:embed assets/web_app_usage.js
var webAppUsageJS string

//go:embed assets/web_app_hosts.js
var webAppHostsJS string

//go:embed assets/web_app_probe_hosts.js
var webAppProbeHostsJS string

//go:embed assets/web_app_scheduled_queues.js
var webAppScheduledQueuesJS string

//go:embed assets/web_app_clusters.js
var webAppClustersJS string

//go:embed assets/web_app_tooltips.js
var webAppTooltipsJS string

//go:embed assets/web_app_scheduled.js
var webAppScheduledJS string

//go:embed assets/web_app_home.js
var webAppHomeJS string

//go:embed assets/web_app_notes.js
var webAppNotesJS string

//go:embed assets/web_app_stickies.js
var webAppStickiesJS string

//go:embed assets/web_app_id_icon.js
var webAppIDIconJS string

//go:embed assets/web_app_recent_views.js
var webAppRecentViewsJS string

//go:embed assets/web_app_bootstrap.js
var webAppBootstrapJS string

//go:embed assets/web_static_bootstrap.js
var webStaticBootstrapJS string

//go:embed assets/web_static_terminal.js
var webStaticTerminalJS string

//go:embed assets/jobs_template.html
var jobsTemplateHTML string

//go:embed assets/web_info_styles.css
var webInfoStylesCSS string

//go:embed assets/web_shell.js
var webShellJS string

//go:embed assets/jobs_page_controls.js
var jobsPageControlsJS string

//go:embed assets/web_tokens.css
var webTokensCSS string

//go:embed assets/web_styles.css
var webStylesCSS string

//go:embed assets/web_shell.css
var webShellCSS string

type webBaseDir struct {
	ID      string `json:"id"`
	Path    string `json:"path"`
	Current bool   `json:"current"`
	// Parent and Name label the basedir in the sidebar and breadcrumbs: its
	// parent directory tells it apart from other basedirs, which usually
	// share a name such as .rotari-state.
	Parent string `json:"parent"`
	Name   string `json:"name"`
	// Missing is set for a registered basedir whose directory is gone.
	Missing bool `json:"missing,omitempty"`
}

// newWebBaseDir describes a registered basedir, with its label.
func newWebBaseDir(id, path string, current bool) webBaseDir {
	name := filepath.Base(path)
	parent := filepath.Base(filepath.Dir(path))
	if parent == string(filepath.Separator) || parent == "." || parent == name {
		parent = ""
	}
	return webBaseDir{ID: id, Path: path, Current: current, Parent: parent, Name: name}
}

// basedirLabelHTML is a basedir's label: its identicon, then its parent
// directory in bold and its own name. The JS sidebar builds the same markup
// from Path, Parent, and Name.
func basedirLabelHTML(entry webBaseDir) string {
	name := html.EscapeString(entry.Name)
	key := basedirIconKey(entry)
	label := idIconHTML("basedir", key) + `<span class="basedir-name">` + name + `</span>`
	if entry.Parent != "" {
		label = idIconHTML("basedir", key) + `<span class="basedir-parent">` + html.EscapeString(entry.Parent) + `</span><span class="basedir-name">/` + name + `</span>`
	}
	if entry.Missing {
		label += basedirMissingHTML
	}
	return label
}

// basedirMissingHTML marks a registered basedir whose directory is gone. The
// Web UI's script writes the same mark (basedirLabelHTML in web_app_core.js).
const basedirMissingHTML = ` <span class="basedir-missing" title="This basedir does not exist; rotari gc removes it from the registry">missing</span>`

// basedirBellHTML is the switch that notifies about runs in one basedir. It
// is a checkbox drawn as a bell. Every bell stays hidden until the page has
// read which are off (paintNotificationBells in web_shell.js), so a static
// export shows none.
func basedirBellHTML(entry webBaseDir) string {
	return `<label class="basedir-bell" hidden><input class="basedir-notification-toggle" type="checkbox" data-basedir-id="` +
		html.EscapeString(entry.ID) + `" aria-label="Notify about runs in this basedir" data-change-action="toggleNotificationBell" />` + bellIconSVG + `</label>`
}

// projectBellHTML is the switch that notifies about runs in one project, as
// projectBellHTML in web_app_core.js draws it.
func projectBellHTML(basedirID, project string) string {
	return `<label class="basedir-bell project-bell" hidden><input class="project-notification-toggle" type="checkbox" data-basedir-id="` +
		html.EscapeString(basedirID) + `" data-project-name="` + html.EscapeString(project) + `" aria-label="Notify about runs in project ` + html.EscapeString(project) + `" data-change-action="toggleNotificationBell" />` + bellIconSVG + `</label>`
}

// allBasedirsBellHTML is the switch beside the Registered basedirs heading
// that turns every basedir bell on or off at once. It stays hidden until the
// page's script finds more than one basedir bell.
func allBasedirsBellHTML() string {
	return `<label class="basedir-bell basedir-bell-all" hidden><input class="basedir-notification-all" type="checkbox" aria-label="Notify about runs in all basedirs" data-change-action="toggleAllNotificationBells" />` + bellIconSVG + `</label>`
}

const bellIconSVG = `<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 16V11a6 6 0 1 1 12 0v5l1.5 2h-15z"></path><path d="M10 20a2 2 0 0 0 4 0"></path><path class="bell-off" d="M4 3l16 18"></path></svg>`

func composeWebHTML(executors []string, notifications bool, bootstrap string, basedirLists ...[]webBaseDir) string {
	return composeWebPage(livePage{}, executors, notifications, bootstrap, basedirLists...)
}

// livePage is what only a page from the live server has. Its zero value is a
// static export's: no response headers to carry a policy, and nothing to connect to.
type livePage struct {
	masterMenu string
	// nonce is the one the page's scripts run under.
	nonce string
	// terminal offers the terminal panel.
	terminal bool
	// about is which rotari serves the page, at the foot of its Settings menu.
	about About
	// stoppable offers Stop server in the Settings menu.
	stoppable bool
	// updateCheck offers Check for updates in the About section.
	updateCheck bool
	// editor offers Open in EDITOR.
	editor *editorConnection
	// viewTabs offers opening viewers and apps in tabs of /_views/.
	viewTabs bool
	// logout offers Sign out, when the server requires a sign-in.
	logout bool
	// createBaseDir offers the sidebar's + to create a basedir.
	createBaseDir bool
	// demo marks a static demo export (rotari web --static-demo) with the
	// banner at the top of the page.
	demo bool
	// demoTerminal offers a demo's recorded shells (static_demo_terminal.go), without Ports.
	demoTerminal bool
}

// staticDemoBanner is the strip across the top of every page of a static
// demo export, which says the page shows recorded sample data and cannot
// change jobs; "" on any other page.
func staticDemoBanner(demo bool) string {
	if !demo {
		return ""
	}
	return `<div class="static-demo-banner" role="note"><strong>Static demo</strong><span>Sample data recorded when this page was built. Nothing here runs or changes jobs.</span></div>`
}

// createBaseDirControl is the sidebar's +, by the Registered basedirs
// heading, which opens the dialog that creates a basedir.
func (page livePage) createBaseDirControl() string {
	if !page.createBaseDir {
		return ""
	}
	return `<button type="button" class="basedir-create" title="Create a basedir" aria-label="Create a basedir" data-action="openCreateBasedirDialog">+</button>`
}

// logoutControl is the top bar's Sign out.
func (page livePage) logoutControl() string {
	if !page.logout {
		return ""
	}
	return `<form method="post" action="/_auth/logout"><button type="submit">Sign out</button></form>`
}

// notesMenuHTML is the top bar's Notes button and the dialog it opens, which
// web_app_notes.js brings to life; the button is hidden until then.
const notesMenuHTML = `<button id="notes-button" type="button" aria-haspopup="dialog" hidden>Notes</button><dialog id="notes-dialog" class="notes-dialog" aria-labelledby="notes-heading"><div class="notes-head"><strong id="notes-heading">Notes</strong><span id="notes-page" class="notes-page"></span><button id="notes-add" type="button">+ New note</button><button id="notes-close" type="button">Close</button></div><p id="notes-problem" class="notes-problem" role="alert" hidden></p><div id="notes-list" class="notes-list"></div><details id="notes-others" class="notes-others"><summary>Notes on other pages</summary><input id="notes-search" type="search" placeholder="Search notes" aria-label="Search notes" autocomplete="off"><div id="notes-others-list"></div></details></dialog>`

// stickiesMenuHTML is the top bar's Stickies menu, which web_app_stickies.js
// brings to life; it is hidden until then, so a page without the script shows
// nothing.
const stickiesMenuHTML = `<div class="stickies-menu" id="stickies-menu" hidden><button id="stickies-button" type="button" aria-haspopup="true" aria-expanded="false">Stickies</button><div id="stickies-panel" class="stickies-panel" hidden><div class="stickies-actions"><button id="stickies-add" type="button">+ New sticky</button><button id="stickies-toggle" type="button"></button></div><input id="stickies-search" class="stickies-search" type="search" placeholder="Search notes" aria-label="Search sticky notes" autocomplete="off"><div id="stickies-list" class="stickies-list"></div></div></div>`

// stopServerControl is the Settings menu's Stop server, which web_shell.js asks about
// and sends to POST /_server/shutdown.
func (page livePage) stopServerControl() string {
	if !page.stoppable {
		return ""
	}
	return `<div class="settings-stop"><button id="stop-server-button" type="button">Stop server</button><span id="stop-server-status" class="settings-stop-status" role="status"></span></div>`
}

// aboutSection says, at the foot of the Settings menu, which rotari serves the page: its
// version, a link to its release notes for a release build, what it was installed from
// unless it is a local build, and its binary's path with a
// button to copy it, which web_shell.js gives a button to send it beside, then Check for
// updates on a live server that offers it. A page with nothing to say has nothing there.
func (page livePage) aboutSection() string {
	if page.about.Version == "" {
		return ""
	}
	var builder strings.Builder
	builder.WriteString(`<div class="settings-about"><div class="settings-about-version">`)
	builder.WriteString(html.EscapeString(page.about.Version))
	builder.WriteString(`</div>`)
	if page.about.ReleaseNotesURL != "" {
		builder.WriteString(`<div class="settings-about-notes"><a href="`)
		builder.WriteString(html.EscapeString(page.about.ReleaseNotesURL))
		builder.WriteString(`" target="_blank" rel="noopener noreferrer">Release notes</a></div>`)
	}
	if page.about.InstallSource != "" {
		builder.WriteString(`<div class="settings-about-source">Installed from: `)
		builder.WriteString(html.EscapeString(page.about.InstallSource))
		builder.WriteString(`</div>`)
	}
	builder.WriteString(`<div class="settings-about-path">`)
	if page.about.Executable != "" {
		builder.WriteString(`<code title="`)
		builder.WriteString(html.EscapeString(page.about.Executable))
		builder.WriteString(`"><bdi>`)
		builder.WriteString(html.EscapeString(page.about.Executable))
		builder.WriteString(`</bdi></code>`)
		writeJobsCopyButton(&builder, page.about.Executable, "path of this rotari")
	} else {
		builder.WriteString(`<span class="settings-about-unknown">Its path is not known: `)
		builder.WriteString(html.EscapeString(page.about.ExecutableError))
		builder.WriteString(`</span>`)
	}
	builder.WriteString(`</div>`)
	if page.updateCheck {
		builder.WriteString(updateCheckHTML)
	}
	builder.WriteString(`</div>`)
	return builder.String()
}

// updateCheckHTML is the About section's Check for updates, which web_shell.js sends to
// GET /_server/update-check, saying the answer beside it.
const updateCheckHTML = `<div class="settings-update"><button id="update-check-button" type="button">Check for updates</button><span id="update-check-status" class="settings-update-status" role="status"></span></div>`

// terminalControl is the top bar's Terminal button, whose presence tells
// web_shell.js the terminal is available, and Ports, which comes with it.
func (page livePage) terminalControl() string {
	const terminalButton = `<button id="terminal-button" type="button" aria-pressed="false" data-action="toggleTerminalPanel">Terminal</button>`
	if page.demoTerminal {
		return terminalButton
	}
	if !page.terminal {
		return ""
	}
	return terminalButton + `<button id="ports-button" type="button" aria-haspopup="dialog" data-action="showPorts">Ports</button>`
}

// recentViewsHTML is the live sidebar's Recently viewed section, which
// web_app_recent_views.js fills and shows once it has a page to list.
const recentViewsHTML = `<div id="sidebar-recent" role="group" aria-label="Recently viewed" hidden><div class="sidebar-section-heading">Recently viewed</div><div class="sidebar-recent-list"></div><button class="sidebar-recent-more" type="button"></button></div>`

// composeWebPage is the application page.
func composeWebPage(page livePage, executors []string, notifications bool, bootstrap string, basedirLists ...[]webBaseDir) string {
	executorJSON, _ := json.Marshal(executors)
	diagnosisGuidanceJSON, _ := json.Marshal(struct {
		NoMatchNext     string `json:"noMatchNext"`
		UnavailableNext string `json:"unavailableNext"`
		OutdatedNote    string `json:"outdatedNote"`
	}{diagnose.NoMatchNext, diagnose.UnavailableNext, diagnose.OutdatedNote})
	basedirs := []webBaseDir{}
	if len(basedirLists) > 0 {
		basedirs = basedirLists[0]
	}
	basedirJSON, _ := json.Marshal(basedirs)
	webAppJS := strings.Join([]string{
		"const diagnosisGuidance = " + string(diagnosisGuidanceJSON) + ";",
		webAppIDIconJS, webAppCoreJS, webAppActionsJS, webAppLogsJS, highlightJS, webAppHighlightJS, webAppPreviewsJS, webAppMarkdownJS, webAppArtifactsJS, webAppLaunchesJS, webAppTablesJS, webAppChartsJS, webAppMatrixJS, webAppGraphJS, webAppSourceGraphJS, webAppCommitLinksJS, webAppCommitViewJS, webAppRunLinksJS, webAppNotificationsJS, webAppSearchJS, webAppActivityJS, webAppUsageJS, webAppHostsJS, webAppProbeHostsJS, webAppClustersJS, webAppScheduledQueuesJS, webAppScheduledJS, webAppHomeJS, webAppStickiesJS, webAppNotesJS, webAppRecentViewsJS, webAppTooltipsJS, webAppBootstrapJS,
	}, "\n")
	// The scripts go in first, since they hold placeholders of their own. A
	// Replacer does not search what it inserts, so a value that contains the
	// text of a placeholder stays as written.
	template := strings.NewReplacer("__ROTARI_SHELL_SCRIPT__", pageFrameJS(), "__ROTARI_WEB_APP__", webAppJS).Replace(webTemplateHTML)
	return strings.NewReplacer(
		scriptNonceSlot, scriptNonceAttribute(page.nonce),
		"__ROTARI_TERMINAL_CONTROL__", page.terminalControl(),
		"__ROTARI_ABOUT__", page.aboutSection(),
		"__ROTARI_MASTERDIRS__", page.masterMenu,
		"__ROTARI_EDITOR__", page.viewsControl()+page.editorControl(),
		"__ROTARI_STOP_SERVER__", page.stopServerControl(),
		"__ROTARI_BASEDIRS__", string(basedirJSON),
		"__ROTARI_CREATE_BASEDIR__", page.createBaseDirControl(),
		"__ROTARI_ALL_BASEDIRS_BELL__", allBasedirsBellHTML(),
		"__ROTARI_EXECUTORS__", string(executorJSON),
		"__ROTARI_STATUS_TONES__", statusTonesJSON(),
		"__ROTARI_BRAND_ICON__", brandIcon(),
		"__ROTARI_NOTIFICATION_ICON__", faviconDataURL(webFaviconDarkSVG),
		"__ROTARI_NOTIFICATION_DEFAULT__", strconv.FormatBool(notifications),
		"__ROTARI_STATIC_BOOTSTRAP__", bootstrap,
		"__ROTARI_STICKIES_MENU__", notesMenuHTML+stickiesMenuHTML,
		"__ROTARI_RECENT_VIEWS__", recentViewsHTML,
		"__ROTARI_DEMO_BANNER__", staticDemoBanner(page.demo),
	).Replace(template)
}

func composeStaticBootstrap(state, logs, reports, configTargets, configs, wordClouds, artifacts, artifactData, activity string) string {
	launchers, _ := json.Marshal(staticLaunchAvailability())
	return strings.NewReplacer(
		"__ROTARI_STATIC_STATE_DATA__", state,
		"__ROTARI_STATIC_LOGS_DATA__", logs,
		"__ROTARI_STATIC_REPORTS_DATA__", reports,
		"__ROTARI_STATIC_CONFIG_TARGETS_DATA__", configTargets,
		"__ROTARI_STATIC_CONFIGS_DATA__", configs,
		"__ROTARI_STATIC_WORD_CLOUDS_DATA__", wordClouds,
		"__ROTARI_STATIC_ARTIFACTS_DATA__", artifacts,
		"__ROTARI_STATIC_ARTIFACT_CONTENTS_DATA__", artifactData,
		"__ROTARI_STATIC_ACTIVITY_DATA__", activity,
		"__ROTARI_STATIC_LAUNCHERS_DATA__", string(launchers),
	).Replace(webStaticBootstrapJS)
}

// composeInfoHTML fills template in one pass, with the page's own placeholders
// and values as further pairs, so a value keeps the text of any placeholder.
func composeInfoHTML(template, homePath, content string, values ...string) string {
	styles := fontFaceCSS(homePath+"fonts/") + "\n" + webTokensCSS + "\n" + webInfoStylesCSS + "\n" + webShellCSS
	searchPath := strings.TrimRight(homePath, "/") + "/search/"
	activityPath := strings.TrimRight(homePath, "/") + "/activity/"
	usagePath := strings.TrimRight(homePath, "/") + "/usage/"
	hostsPath := strings.TrimRight(homePath, "/") + "/hosts/"
	scheduledPath := strings.TrimRight(homePath, "/") + "/scheduled/"
	return strings.NewReplacer(append([]string{
		"__ROTARI_FAVICON_LINKS__", faviconLinks(),
		"__ROTARI_SHELL_SCRIPT__", pageFrameJS(),
		"__ROTARI_INFO_STYLES__", styles,
		"__ROTARI_BRAND_ICON__", brandIcon(),
		"__ROTARI_SEARCH_PATH__", html.EscapeString(searchPath),
		"__ROTARI_ACTIVITY_PATH__", html.EscapeString(activityPath),
		"__ROTARI_USAGE_PATH__", html.EscapeString(usagePath),
		"__ROTARI_HOSTS_PATH__", html.EscapeString(hostsPath),
		"__ROTARI_SCHEDULED_PATH__", html.EscapeString(scheduledPath),
		"__ROTARI_CONTENT__", content,
	}, values...)...).Replace(template)
}

// jobsHTML renders the Recent jobs page of rows for selection (newJobsView);
// the zero selection is the default window.
func jobsHTML(homePath string, projects []string, rows []joblist.Row, selection jobsSelection, canFilter, notifications bool, basedirLists ...[]webBaseDir) string {
	return jobsPage(livePage{}, newJobsView(homePath, projects, rows, selection, canFilter, notifications, basedirLists...))
}

// newJobsView is the Recent jobs page of rows with every state group shown.
// A homePath below a state directory's mount chooses that one.
func newJobsView(homePath string, projects []string, rows []joblist.Row, selection jobsSelection, canFilter, notifications bool, basedirLists ...[]webBaseDir) jobsView {
	view := jobsView{homePath: homePath, projects: projects, rows: rows, selection: selection, live: canFilter, notifications: notifications}
	if len(basedirLists) > 0 {
		view.basedirs = basedirLists[0]
	}
	if strings.HasPrefix(homePath, basedirRoutePrefix) {
		view.filter.BaseDirID = strings.Split(strings.TrimPrefix(homePath, basedirRoutePrefix), "/")[0]
	}
	return view
}

// jobsPage is the Recent jobs page: the jobs of every registered state
// directory or one, chosen by state group, in a window or a range dragged
// on the bar of their runs. The live page's script draws the window
// presets and range bar into .jobs-range, with the runs from the Activity
// API behind the bar.
func jobsPage(page livePage, view jobsView) string {
	homePath := view.homePath
	var builder strings.Builder
	if view.live {
		writeJobsFilters(&builder, view)
		window := ""
		for _, preset := range jobsWindows {
			if view.selection.From.IsZero() && (preset.Window == view.selection.Window || view.selection.Window == 0 && preset.Window == joblist.DefaultSince) {
				window = preset.Text
			}
		}
		builder.WriteString(`<div class="jobs-range" data-activity-url="`)
		builder.WriteString(html.EscapeString(homePath + "api/activity"))
		builder.WriteString(`" data-basedir-id="`)
		builder.WriteString(html.EscapeString(view.filter.BaseDirID))
		builder.WriteString(`" data-window="`)
		builder.WriteString(window)
		if !view.selection.From.IsZero() {
			builder.WriteString(`" data-from="`)
			builder.WriteString(view.selection.From.UTC().Format(time.RFC3339))
			builder.WriteString(`" data-to="`)
			builder.WriteString(view.selection.To.UTC().Format(time.RFC3339))
		}
		builder.WriteString(`"></div>`)
	}
	if view.rowsURL != "" {
		builder.WriteString(`<div class="jobs-rows" aria-busy="true" data-jobs-rows-url="`)
		builder.WriteString(html.EscapeString(view.rowsURL))
		builder.WriteString(`"><div class="page-loading" role="status"><span class="page-loading-mark" aria-hidden="true">`)
		builder.WriteString(brandIcon())
		builder.WriteString(`</span><span class="page-loading-text">Loading jobs…</span></div></div>`)
	} else {
		builder.WriteString(`<div class="jobs-rows">`)
		writeJobsRows(&builder, view)
		builder.WriteString(`</div>`)
	}
	// The live server's root is Home, so its basedirs' All projects pages
	// are below their mounts; a static export keeps them at its root, and a
	// static demo's root is Home too, with All projects at projects/.
	overview, brandPath, homeLink := "", homePath, ""
	if view.live {
		overview, brandPath = strings.TrimPrefix(overviewRoute, "/"), "/"
		homeLink = `<a class="sidebar-link sidebar-home-link basedir-switch" href="/">Home</a>`
	} else if view.demo {
		overview = strings.TrimPrefix(overviewRoute, "/")
		homeLink = `<a class="sidebar-link sidebar-home-link basedir-switch" href="` + html.EscapeString(homePath) + `">Home</a>`
	}
	iconBasedir := ""
	if len(view.rows) > 0 {
		iconBasedir = view.jobsIconKey(view.rows[0].BaseDir)
	}
	var sidebar strings.Builder
	if len(view.basedirs) > 0 {
		writeJobsBasedirSidebar(&sidebar, view, overview)
	} else {
		writeJobsSidebarProjects(&sidebar, homePath, overview, iconBasedir, view.projects)
	}
	scrollKey := currentBasedirScrollID(view.basedirs)
	notificationControl := `<button id="notify-toggle" type="button" data-action="toggleJobsNotifications">Notification off</button>`
	var toolbar, stickiesMenu, recentViews, controlsScript string
	if view.live {
		toolbar = `<button id="launches-button" type="button" hidden>Launches</button><button id="refresh-button" type="button" data-action="reloadPage">Refresh</button>`
		stickiesMenu = notesMenuHTML + stickiesMenuHTML
		recentViews = recentViewsHTML
		// composeInfoHTML does not search the script it inserts, so the
		// script's own placeholder is filled first.
		controlsScript = strings.NewReplacer("__ROTARI_BASEDIRS__", jobsBasedirsJSON(view.basedirs)).Replace(jobsPageControlsJS) + "\n" + webAppMarkdownJS + "\n" + webAppStickiesJS + "\n" + webAppNotesJS + "\n" + webAppIDIconJS + "\n" + webAppRecentViewsJS
	}
	var crumbs strings.Builder
	if !view.live {
		for _, entry := range view.basedirs {
			if entry.Current {
				writeBasedirCrumb(&crumbs, homePath+overview, entry)
				crumbs.WriteString(`<span class="crumb-sep">/</span>`)
			}
		}
	}
	crumbs.WriteString(`<span class="crumb-here">Recent jobs</span>`)
	values := []string{
		scriptNonceSlot, scriptNonceAttribute(page.nonce),
		"__ROTARI_TERMINAL_CONTROL__", page.terminalControl(),
		"__ROTARI_ABOUT__", page.aboutSection(),
		"__ROTARI_MASTERDIRS__", page.masterMenu,
		"__ROTARI_EDITOR__", page.viewsControl() + page.editorControl(),
		"__ROTARI_STOP_SERVER__", page.stopServerControl(),
		"__ROTARI_JOBS_PROJECTS__", sidebar.String(),
		"__ROTARI_BRAND_PATH__", html.EscapeString(brandPath),
		"__ROTARI_HOME_LINK__", homeLink,
		"__ROTARI_JOBS_PATH__", html.EscapeString(strings.TrimRight(homePath, "/") + "/jobs/"),
		"__ROTARI_ALL_BASEDIRS_BELL__", allBasedirsBellHTML(),
		"__ROTARI_BASEDIR_SCROLL_KEY__", scrollKey,
		"__ROTARI_JOBS_CRUMBS__", crumbs.String(),
		"__ROTARI_JOBS_SCOPE__", html.EscapeString(jobsScopeText(view.selection)),
		"__ROTARI_JOBS_NOTIFICATION_CONTROL__", notificationControl,
		"__ROTARI_JOBS_TOOLBAR__", toolbar,
		"__ROTARI_AUTH_LOGOUT__", page.logoutControl(),
		"__ROTARI_STICKIES_MENU__", stickiesMenu,
		"__ROTARI_RECENT_VIEWS__", recentViews,
		"__ROTARI_JOBS_CONTROLS_SCRIPT__", controlsScript,
		"__ROTARI_JOBS_LIVE__", strconv.FormatBool(view.live),
		"__ROTARI_JOBS_USAGE__", strconv.FormatBool(view.live || view.demo),
		"__ROTARI_JOBS_SEARCH__", strconv.FormatBool(view.live || view.demoSearch),
		"__ROTARI_DEMO_BANNER__", staticDemoBanner(view.demo),
		"__ROTARI_NOTIFICATION_DEFAULT__", strconv.FormatBool(view.notifications),
		"__ROTARI_NOTIFICATION_ICON__", faviconDataURL(webFaviconDarkSVG),
	}
	return composeInfoHTML(jobsTemplateHTML, homePath, builder.String(), values...)
}

// writeJobsRows writes what the Recent jobs page lists: what could not be
// read, then the jobs' tables or why there are none. The live page asks for
// it after the page itself; a static export has it in the page.
func writeJobsRows(builder *strings.Builder, view jobsView) {
	writeJobsProblems(builder, view.problems)
	if len(view.rows) == 0 {
		builder.WriteString(`<p class="meta">`)
		builder.WriteString(html.EscapeString(jobsEmptyText(view.filter)))
		builder.WriteString(`</p>`)
		return
	}
	writeJobsTables(builder, view)
}

func currentBasedirScrollID(basedirs []webBaseDir) string {
	for _, entry := range basedirs {
		if entry.Current {
			return entry.ID
		}
	}
	return ""
}

// writeJobsBasedirSidebar lists the registered state directories, the one
// the page lists expanded; on a static export, its own.
func writeJobsBasedirSidebar(builder *strings.Builder, view jobsView, overview string) {
	for _, entry := range view.basedirs {
		expanded := entry.ID == view.filter.BaseDirID || !view.live && entry.Current
		basePath := view.homePath
		if view.live {
			basePath = jobsBasedirHomePath(entry)
		}
		// The projects a caller passes are the expanded entry's; the others
		// are read.
		projects := view.projects
		if projects == nil || !expanded {
			projects = jobsBasedirProjects(entry)
		}
		writeJobsBasedirEntry(builder, basePath, overview, projects, entry, expanded)
	}
}

func writeJobsBasedirEntry(builder *strings.Builder, basePath, overview string, projectNames []string, entry webBaseDir, expanded bool) {
	builder.WriteString(`<div class="sidebar-project basedir-entry`)
	if expanded {
		builder.WriteString(` expanded`)
	}
	builder.WriteString(`" data-basedir-id="`)
	builder.WriteString(html.EscapeString(entry.ID))
	builder.WriteString(`"><div class="sidebar-project-row basedir-row"><button type="button" class="sidebar-toggle" aria-expanded="`)
	builder.WriteString(strconv.FormatBool(expanded))
	builder.WriteString(`" aria-label="Toggle projects" data-action="toggleJobsSidebar"></button><a class="sidebar-project-link basedir-path" title="`)
	builder.WriteString(html.EscapeString(entry.Path))
	builder.WriteString(`" href="`)
	builder.WriteString(html.EscapeString(basePath + overview))
	builder.WriteString(`">`)
	builder.WriteString(basedirLabelHTML(entry))
	builder.WriteString(`</a>`)
	builder.WriteString(basedirBellHTML(entry))
	builder.WriteString(`</div><div class="sidebar-projects basedir-contents project-list"`)
	if !expanded {
		builder.WriteString(` hidden`)
	}
	builder.WriteString(`>`)
	for _, project := range projectNames {
		writeJobsBasedirProject(builder, basePath, entry, project)
	}
	builder.WriteString(`</div></div>`)
}

// writeBasedirCrumb writes the breadcrumb that names a page's basedir, with
// a button that copies its full path.
func writeBasedirCrumb(builder *strings.Builder, homePath string, entry webBaseDir) {
	builder.WriteString(`<a class="crumb-basedir" href="`)
	builder.WriteString(html.EscapeString(homePath))
	builder.WriteString(`" title="`)
	builder.WriteString(html.EscapeString(entry.Path))
	builder.WriteString(`">`)
	builder.WriteString(basedirLabelHTML(entry))
	builder.WriteString(`</a>`)
	writeJobsCopyButton(builder, entry.Path, "state directory path")
}

// jobsBasedirHomePath is where a registered state directory's pages start
// on the live server.
func jobsBasedirHomePath(entry webBaseDir) string {
	if entry.Current {
		return "/"
	}
	return basedirRoutePrefix + entry.ID + "/"
}

func jobsBasedirProjects(entry webBaseDir) []string {
	projects, err := joblist.Projects(entry.Path, "")
	if err != nil {
		return nil
	}
	return projects
}

func writeJobsBasedirProject(builder *strings.Builder, basePath string, entry webBaseDir, project string) {
	builder.WriteString(`<div class="sidebar-project-row"><span class="sidebar-toggle-placeholder" aria-hidden="true"></span><a class="sidebar-project-link" href="`)
	builder.WriteString(html.EscapeString(basePath))
	builder.WriteString(`project/`)
	builder.WriteString(url.PathEscape(project))
	builder.WriteString(`">`)
	builder.WriteString(idIconHTML("project", basedirIconKey(entry), project))
	builder.WriteString(html.EscapeString(project))
	builder.WriteString(`</a>`)
	builder.WriteString(projectBellHTML(entry.ID, project))
	builder.WriteString(`</div>`)
}

func writeJobsSidebarProjects(builder *strings.Builder, homePath, overview, iconBasedir string, projects []string) {
	builder.WriteString(`<div class="sidebar-project expanded" id="sidebar-root"><div class="sidebar-project-row"><button type="button" class="sidebar-toggle" aria-expanded="true" aria-label="Toggle all projects" data-action="toggleJobsSidebar"></button><a class="sidebar-project-link" href="`)
	builder.WriteString(html.EscapeString(homePath + overview))
	builder.WriteString(`">All projects</a></div><div class="sidebar-projects" id="sidebar-projects">`)
	for _, project := range projects {
		builder.WriteString(`<div class="sidebar-project-row"><span class="sidebar-toggle-placeholder" aria-hidden="true"></span><a class="sidebar-project-link" href="`)
		builder.WriteString(html.EscapeString(homePath))
		builder.WriteString(`project/`)
		builder.WriteString(url.PathEscape(project))
		builder.WriteString(`">`)
		builder.WriteString(idIconHTML("project", iconBasedir, project))
		builder.WriteString(html.EscapeString(project))
		builder.WriteString(`</a></div>`)
	}
	builder.WriteString(`</div></div>`)
}

// idTailHTML shows a long ID by its end, which tells attempts apart, with a
// leading ellipsis (.id-tail in web_shell.css); the text and title keep the
// whole ID. web_app_core.js writes the same markup.
func idTailHTML(id string) string {
	escaped := html.EscapeString(id)
	return `<span class="id-tail" title="` + escaped + `"><bdi>` + escaped + `</bdi></span>`
}

func writeJobsCopyButton(builder *strings.Builder, value, label string) {
	builder.WriteString(`<button class="jobs-copy" type="button" title="Copy `)
	builder.WriteString(html.EscapeString(label))
	builder.WriteString(`" aria-label="Copy `)
	builder.WriteString(html.EscapeString(label))
	builder.WriteString(`" data-copy-value="`)
	builder.WriteString(html.EscapeString(value))
	builder.WriteString(`" data-action="copyJobsValue"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 9H5a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1h9a1 1 0 0 0 1-1v-4"></path><rect x="9" y="4" width="11" height="11" rx="1"></rect></svg></button>`)
}

//go:embed assets/favicon-dark.svg
var webFaviconDarkSVG []byte

//go:embed assets/favicon-light.svg
var webFaviconLightSVG []byte

func faviconDataURL(svg []byte) string {
	return "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svg)
}

func faviconLinks() string {
	return `<link rel="icon" type="image/svg+xml" media="(prefers-color-scheme: dark)" href="` + faviconDataURL(webFaviconDarkSVG) + `"><link rel="icon" type="image/svg+xml" media="(prefers-color-scheme: light)" href="` + faviconDataURL(webFaviconLightSVG) + `">`
}

// brandIcon renders the favicon artwork inline; the web UI always uses the dark theme, so only that variant is needed.
// brandIcon embeds both favicons; web_tokens.css shows the one that matches
// the page's theme.
func brandIcon() string {
	return `<img class="brand-icon" alt="" src="` + faviconDataURL(webFaviconLightSVG) + `" data-theme-icon="light">` +
		`<img class="brand-icon" alt="" src="` + faviconDataURL(webFaviconDarkSVG) + `" data-theme-icon="dark">`
}
