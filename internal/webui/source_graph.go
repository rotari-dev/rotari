package webui

import (
	"context"
	"encoding/json"
	"net/http"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/sourcerev"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

const (
	// sourceGraphTime is how long all of a project's repositories may take.
	sourceGraphTime = 30 * time.Second
	// sourceGraphAge is how long an answer is reused, so that several pages
	// share one reading while an edited description still shows soon.
	sourceGraphAge = 10 * time.Second
	// sourceGraphKept is how many projects' answers are kept.
	sourceGraphKept = 32
	// sourceGraphRecorded is how many recorded commits of a repository are
	// placed, the latest ones, and sourceGraphCommits how many others are
	// read between them.
	sourceGraphRecorded = 500
	sourceGraphCommits  = 2000
)

// sourceCache keeps the last answers read from projects' repositories, by
// project directory.
type sourceCache[T any] struct {
	mu       sync.Mutex
	projects map[string]*sourceCacheEntry[T]
}

type sourceCacheEntry[T any] struct {
	// used is guarded by the cache's mutex.
	used time.Time

	// mu is held while the repositories are read, so that requests for one
	// project read them once.
	mu       sync.Mutex
	recorded string
	at       time.Time
	answer   T
}

func newSourceCache[T any]() *sourceCache[T] {
	return &sourceCache[T]{projects: map[string]*sourceCacheEntry[T]{}}
}

func (cache *sourceCache[T]) of(projectDir string) *sourceCacheEntry[T] {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	entry := cache.projects[projectDir]
	if entry == nil {
		if len(cache.projects) >= sourceGraphKept {
			oldest := ""
			for dir, other := range cache.projects {
				if oldest == "" || other.used.Before(cache.projects[oldest].used) {
					oldest = dir
				}
			}
			delete(cache.projects, oldest)
		}
		entry = &sourceCacheEntry[T]{}
		cache.projects[projectDir] = entry
	}
	entry.used = time.Now()
	return entry
}

// answer returns the kept answer for the same records, or else what read
// returns.
func (cache *sourceCache[T]) answer(projectDir, recorded string, read func() T) T {
	entry := cache.of(projectDir)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.recorded != recorded || time.Since(entry.at) > sourceGraphAge {
		entry.answer = read()
		entry.recorded, entry.at = recorded, time.Now()
	}
	return entry.answer
}

// serveRecordedSources answers with what read makes of the records of the
// project that the request names. The request names only the project: the
// repositories and commits are those its runs recorded.
func serveRecordedSources[T any](cache *sourceCache[T], baseDir string, writer http.ResponseWriter, request *http.Request, read func(webprojection.SourceGraph, [][]webprojection.RecordedSource) T) {
	paths, err := stateinternal.ResolveProjectPaths(baseDir, request.URL.Query().Get("project_name"))
	if err != nil {
		writeWebError(writer, err)
		return
	}
	graph, recorded, err := recordedSources(paths)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	answer, err := recordedAnswer(cache, paths.ProjectDir, graph, recorded, read)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	writeWebJSON(writer, answer)
}

func recordedAnswer[T any](cache *sourceCache[T], projectDir string, graph webprojection.SourceGraph, recorded [][]webprojection.RecordedSource, read func(webprojection.SourceGraph, [][]webprojection.RecordedSource) T) (T, error) {
	key, err := json.Marshal([]any{graph, recorded})
	if err != nil {
		var none T
		return none, err
	}
	return cache.answer(projectDir, string(key), func() T { return read(graph, recorded) }), nil
}

// serveSourceGraph answers where a project's runs are in the history of
// their repositories, and the pages of the commits it lists.
func (s site) serveSourceGraph(baseDir string, writer http.ResponseWriter, request *http.Request) {
	serveRecordedSources(s.sourceGraphs, baseDir, writer, request, readLinkedSourceGraph)
}

func readLinkedSourceGraph(graph webprojection.SourceGraph, recorded [][]webprojection.RecordedSource) webprojection.SourceGraph {
	graph = readSourceGraph(graph, recorded)
	addSourceGraphPages(&graph)
	return graph
}

// staticSourceGraph is a project's graph for an export, without the commits'
// titles: an export is made to be passed on, and nothing in the state
// directory holds them. The static demo, whose repository is made up, keeps
// them. It is nil when no run recorded a source.
func (s site) staticSourceGraph(paths stateinternal.ProjectPaths) (*webprojection.SourceGraph, error) {
	graph, recorded, err := recordedSources(paths)
	if err != nil || len(recorded) == 0 {
		return nil, err
	}
	graph = readSourceGraph(graph, recorded)
	if s.StaticDemo {
		return &graph, nil
	}
	graph.TitlesOmitted = true
	for _, repository := range graph.Repositories {
		for index := range repository.Rows {
			repository.Rows[index].Title = ""
		}
	}
	return &graph, nil
}

// recordedSources reads what each run of a project recorded, by repository,
// the one of the latest run first. The graph has the runs without a record.
func recordedSources(paths stateinternal.ProjectPaths) (webprojection.SourceGraph, [][]webprojection.RecordedSource, error) {
	graph := webprojection.SourceGraph{Repositories: []webprojection.SourceRepository{}}
	runIDs, err := webRunIDs(paths)
	if err != nil {
		return graph, nil, err
	}
	var recorded [][]webprojection.RecordedSource
	position := map[[2]string]int{}
	for _, runID := range runIDs {
		sources, err := loadRunSources(paths, runID)
		if err != nil {
			graph.Unreadable = append(graph.Unreadable, webprojection.SourceRunError{RunID: runID, Error: err.Error()})
			continue
		}
		if len(sources.Sources) == 0 {
			graph.Unrecorded++
		}
		for _, revision := range sources.Sources {
			key := [2]string{revision.VCS, revision.Root}
			index, ok := position[key]
			if !ok {
				index = len(recorded)
				position[key] = index
				recorded = append(recorded, nil)
			}
			recorded[index] = append(recorded[index], webprojection.RecordedSource{RunID: runID, Revision: revision})
		}
	}
	return graph, recorded, nil
}

func readSourceGraph(graph webprojection.SourceGraph, recorded [][]webprojection.RecordedSource) webprojection.SourceGraph {
	ctx, cancel := context.WithTimeout(context.Background(), sourceGraphTime)
	defer cancel()
	for _, sources := range recorded {
		placed, commits, older := latestCommits(sources)
		var history sourcerev.History
		var err error
		if len(commits) > 0 {
			revision := sources[0].Revision
			history, err = sourcerev.ReadHistory(ctx, revision.Root, revision.VCS, commits, sourceGraphCommits)
		}
		repository := webprojection.BuildSourceRepository(placed, history)
		if err != nil {
			repository.Error = err.Error()
		}
		repository.Older = older
		graph.Repositories = append(graph.Repositories, repository)
	}
	return graph
}

// latestCommits returns the commits that sources, newest run first, recorded,
// at most sourceGraphRecorded, with the sources on them, and how many
// sources it left out.
func latestCommits(sources []webprojection.RecordedSource) (placed []webprojection.RecordedSource, commits []string, older int) {
	known := map[string]bool{}
	for _, source := range sources {
		if id := source.Revision.CommitID; source.Revision.Error == "" && !known[id] {
			if len(commits) == sourceGraphRecorded {
				older++
				continue
			}
			known[id] = true
			commits = append(commits, id)
		}
		placed = append(placed, source)
	}
	return placed, commits, older
}
