package webui

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/rotari-dev/rotari/internal/stickies"
)

// webBasedirStickies is one registered basedir with the pages that have
// sticky notes in it, as GET /api/stickies?all_basedirs=1 lists them. Error
// says why its notes could not be read; it then has no pages.
type webBasedirStickies struct {
	webBaseDir
	Pages []stickies.Page `json:"pages"`
	Error string          `json:"error,omitempty"`
}

// serveAllBasedirStickies answers GET /api/stickies?all_basedirs=1 with the
// notes of every registered basedir, whichever basedir the request is
// mounted on, so the Web UI can count and list them and mark the sidebar
// links into every basedir. q narrows them as it does for one basedir. A
// basedir whose notes cannot be read is listed with its error rather than
// left out.
func (s site) serveAllBasedirStickies(writer http.ResponseWriter, query url.Values) {
	if query.Has("page") {
		writeWebError(writer, errors.New("all_basedirs cannot be combined with page"))
		return
	}
	if query.Has("q") {
		// An empty search is refused once, not reported for each basedir.
		if _, err := stickies.Search(nil, query.Get("q")); err != nil {
			writeWebError(writer, err)
			return
		}
	}
	entries := s.basedirEntries()
	basedirs := make([]webBasedirStickies, 0, len(entries))
	for _, entry := range entries {
		item := webBasedirStickies{webBaseDir: entry, Pages: []stickies.Page{}}
		pages, err := stickies.Pages(entry.Path)
		if err == nil && query.Has("q") {
			pages, err = stickies.Search(pages, query.Get("q"))
		}
		if err != nil {
			item.Error = err.Error()
		} else {
			item.Pages = pages
		}
		basedirs = append(basedirs, item)
	}
	writeWebJSON(writer, map[string][]webBasedirStickies{"basedirs": basedirs})
}
