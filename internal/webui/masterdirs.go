package webui

import (
	"html"
	"net/http"
	"strings"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
)

// Handler serves the startup registry at the usual URLs. Additional registries
// have their own basedir mounts, so even tabs showing the same basedir can use
// different inboxes and registries without changing process or browser state.
func Handler(options Options, additional ...Options) http.Handler {
	root := newSite(options)
	root.masterMenu = masterMenu(options.MasterDir, options, additional)
	root.masters = make(map[string]site, len(additional))
	for _, other := range additional {
		s := newSite(other)
		s.shellTableViews = root.shellTableViews
		s.NoteFiles = root.NoteFiles
		s.startedAt = root.startedAt
		id := basedirregistry.Ref(other.MasterDir)
		s.masterPrefix = id + "."
		s.masterMenu = masterMenu(other.MasterDir, options, additional)
		root.masters[id] = s
	}
	return root.handler()
}

func masterMenu(current string, root Options, additional []Options) string {
	if current == "" {
		return ""
	}
	var menu strings.Builder
	menu.WriteString(`<nav class="settings-masterdirs" aria-label="Masterdir"><strong>Masterdir</strong>`)
	for _, option := range append([]Options{root}, additional...) {
		path := html.EscapeString(option.MasterDir)
		if option.MasterDir == current {
			menu.WriteString(`<span aria-current="true"><bdi>` + path + `</bdi></span>`)
			continue
		}
		href := "/"
		if option.MasterDir != root.MasterDir {
			href = "/_masterdir/" + basedirregistry.Ref(option.MasterDir) + "/"
		}
		menu.WriteString(`<a class="basedir-switch" href="` + href + `"><bdi>` + path + `</bdi></a>`)
	}
	if len(additional) == 0 {
		menu.WriteString(`<small>Start rotari web with <code>--add-masterdir DIR</code> to switch registries.</small>`)
	}
	menu.WriteString(`</nav>`)
	return menu.String()
}

func (s site) openMasterDir(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	// Webhook links append a plain basedir mount to the chosen Web URL.
	if tail := r.PathValue("tail"); tail != "" {
		if !strings.HasPrefix("/"+tail, basedirRoutePrefix) {
			http.NotFound(w, r)
			return
		}
		target := *r.URL
		target.Path = basedirRoutePrefix + s.masterPrefix + strings.TrimPrefix("/"+tail, basedirRoutePrefix)
		target.RawPath = ""
		http.Redirect(w, r, target.RequestURI(), http.StatusFound)
		return
	}
	if err := s.reloadBaseDirs(); err != nil {
		http.Error(w, "failed to list registered base directories: "+err.Error(), http.StatusInternalServerError)
		return
	}
	for _, entry := range s.basedirEntries() {
		if !entry.Missing {
			http.Redirect(w, r, basedirRoutePrefix+entry.ID+"/", http.StatusFound)
			return
		}
	}
	http.Error(w, "No available basedirs in "+s.MasterDir+". Register one with rotari basedirs create first.", http.StatusNotFound)
}

func (s site) mountedID(path string) string {
	return s.masterPrefix + basedirID(path)
}
