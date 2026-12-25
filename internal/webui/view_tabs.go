package webui

import (
	_ "embed"
	"net/http"
	"strings"
)

// viewTabsPrefix is the page that holds a rotari page, Table viewers, and launched
// services as tabs. It belongs to the server, not to a basedir.
const viewTabsPrefix = "/_views/"

//go:embed assets/view_tabs.html
var viewTabsHTML string

//go:embed assets/view_tabs.css
var viewTabsCSS string

//go:embed assets/view_tabs.js
var viewTabsJS string

//go:embed assets/web_views.js
var webViewsJS string

func composeViewTabs(nonce string) string {
	return strings.NewReplacer(
		scriptNonceSlot, scriptNonceAttribute(nonce),
		"__ROTARI_ICON_DARK__", faviconDataURL(webFaviconDarkSVG),
		"__ROTARI_ICON_LIGHT__", faviconDataURL(webFaviconLightSVG),
	).Replace(viewTabsHTML)
}

// serveViewTabs serves the page and its two files. What the tabs show is in the page's
// fragment and the browser's storage, which the server does not see.
func serveViewTabs(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		writer.Header().Set("Allow", "GET, HEAD")
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	switch strings.TrimPrefix(request.URL.Path, viewTabsPrefix) {
	case "":
		nonce := setPagePolicy(writer)
		writer.Header().Set(headerContentType, "text/html; charset=utf-8")
		_, _ = writer.Write([]byte(composeViewTabs(nonce)))
	case "view_tabs.css":
		writer.Header().Set(headerContentType, "text/css; charset=utf-8")
		_, _ = writer.Write([]byte(viewTabsCSS))
	case "view_tabs.js":
		writer.Header().Set(headerContentType, "text/javascript; charset=utf-8")
		_, _ = writer.Write([]byte(viewTabsJS))
	default:
		http.NotFound(writer, request)
	}
}

// viewsControl is the Settings menu's choice of where the Table viewer and launched apps
// open. web_views.js opens them in tabs only on a page that has it.
func (page livePage) viewsControl() string {
	if !page.viewTabs {
		return ""
	}
	return `<div class="settings-editor"><label>Open viewers and apps in <select id="views-choice"><option value="tabs">Rotari tabs</option><option value="browser">Browser tabs</option></select></label></div>`
}
