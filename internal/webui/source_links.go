package webui

import (
	"context"
	"net/http"

	"github.com/rotari-dev/rotari/internal/sourcerev"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

// serveSourceLinks answers where the commits that a project's runs recorded
// can be seen on the websites of their repositories' remotes.
func (s site) serveSourceLinks(baseDir string, writer http.ResponseWriter, request *http.Request) {
	serveRecordedSources(s.sourceLinks, baseDir, writer, request, func(_ webprojection.SourceGraph, recorded [][]webprojection.RecordedSource) webprojection.SourceLinks {
		ctx, cancel := context.WithTimeout(context.Background(), sourceGraphTime)
		defer cancel()
		var links webprojection.SourceLinks
		for _, sources := range recorded {
			var commits commitSet
			for _, source := range sources {
				if source.Revision.Error == "" {
					commits.add(source.Revision.CommitID)
				}
			}
			addSourcePages(ctx, &links, sources[0].Revision.Root, sources[0].Revision.VCS, commits.ids)
		}
		return links
	})
}

// addSourceGraphPages adds the pages of the commits that graph lists. A
// repository whose history could not be read has said why already.
func addSourceGraphPages(graph *webprojection.SourceGraph) {
	ctx, cancel := context.WithTimeout(context.Background(), sourceGraphTime)
	defer cancel()
	for _, repository := range graph.Repositories {
		if repository.Error != "" {
			continue
		}
		var commits commitSet
		for _, row := range repository.Rows {
			commits.add(row.CommitID)
			for _, version := range row.Versions {
				commits.add(version.CommitID)
			}
		}
		addSourcePages(ctx, &graph.SourceLinks, repository.Root, repository.VCS, commits.ids)
	}
}

func addSourcePages(ctx context.Context, links *webprojection.SourceLinks, root, vcs string, commits []string) {
	if len(commits) == 0 {
		return
	}
	pages, err := sourcerev.ReadPublished(ctx, root, vcs, commits)
	links.Add(root, pages, err)
}

// commitSet is distinct commit IDs in the order they were added.
type commitSet struct {
	ids   []string
	known map[string]bool
}

func (set *commitSet) add(id string) {
	if id == "" || set.known[id] {
		return
	}
	if set.known == nil {
		set.known = map[string]bool{}
	}
	set.known[id] = true
	set.ids = append(set.ids, id)
}
