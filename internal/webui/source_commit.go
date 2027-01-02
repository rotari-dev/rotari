package webui

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/sourcerev"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

// sourceCommitTime is how long reading one commit may take.
const sourceCommitTime = 20 * time.Second

// errNotProjectCommit refuses a commit that the project has nothing to do
// with: its repository may hold what nobody meant to show here.
var errNotProjectCommit = errors.New("no run of this project recorded this commit, and its Source history does not list it")

// serveSourceCommit answers what a commit of a project changed. The request
// names no repository: it is the one where the commit was recorded.
func (s site) serveSourceCommit(baseDir string, writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	paths, err := stateinternal.ResolveProjectPaths(baseDir, query.Get("project_name"))
	if err != nil {
		writeWebError(writer, err)
		return
	}
	id := query.Get("commit")
	repositories, err := s.commitRepositories(paths, id, query.Get("attempt_id"))
	if errors.Is(err, errNotProjectCommit) {
		http.Error(writer, err.Error(), http.StatusNotFound)
		return
	}
	if err != nil {
		writeWebError(writer, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sourceCommitTime)
	defer cancel()
	// Clones of one repository can have recorded the same commit, and one of
	// them may be gone.
	var failed error
	for _, repository := range repositories {
		detail, err := sourcerev.ReadCommit(ctx, repository.Root, repository.VCS, id)
		if err != nil {
			if failed == nil {
				failed = fmt.Errorf("%s: %w", repository.Root, err)
			}
			continue
		}
		commit := webprojection.NewSourceCommit(repository.Root, repository.VCS, detail)
		addSourcePages(ctx, &commit.SourceLinks, repository.Root, repository.VCS, []string{id})
		writeWebJSON(writer, commit)
		return
	}
	status := http.StatusInternalServerError
	if errors.Is(failed, sourcerev.ErrNoCommit) {
		status = http.StatusNotFound
	}
	http.Error(writer, failed.Error(), status)
}

// commitRepositories returns where commit id was recorded: by the attempt,
// when one is named, or by the project's runs, or else the repository whose
// Source history lists it.
func (s site) commitRepositories(paths stateinternal.ProjectPaths, id, attemptID string) ([]model.SourceRevision, error) {
	if id == "" {
		return nil, errors.New("commit is required")
	}
	var found []model.SourceRevision
	add := func(revision *model.SourceRevision) {
		if revision != nil && revision.Error == "" && revision.CommitID == id {
			found = append(found, model.SourceRevision{Root: revision.Root, VCS: revision.VCS})
		}
	}
	if attemptID != "" {
		payload, err := stateinternal.DecodeAttemptID(attemptID)
		if err != nil {
			return nil, err
		}
		runDir, err := stateinternal.SafeJoin(paths.RunsDir, payload.RunID)
		if err != nil {
			return nil, err
		}
		attemptDir, err := stateinternal.SpecificAttemptJobDir(runDir, payload.JobID, attemptID)
		if err != nil {
			return nil, err
		}
		source, _, err := stateinternal.LoadAttemptSource(attemptDir)
		if err != nil {
			return nil, err
		}
		add(source.Revision)
		add(source.RunRevision)
	}
	graph, recorded, err := recordedSources(paths)
	if err != nil {
		return nil, err
	}
	for _, sources := range recorded {
		for index := range sources {
			if before := len(found); before == 0 || found[before-1].Root != sources[index].Revision.Root {
				add(&sources[index].Revision)
			}
		}
	}
	if len(found) > 0 {
		return found, nil
	}
	graph, err = recordedAnswer(s.sourceGraphs, paths.ProjectDir, graph, recorded, readLinkedSourceGraph)
	if err != nil {
		return nil, err
	}
	for _, repository := range graph.Repositories {
		if slices.ContainsFunc(repository.Rows, func(row webprojection.SourceRow) bool { return row.CommitID == id }) {
			return []model.SourceRevision{{Root: repository.Root, VCS: repository.VCS}}, nil
		}
	}
	return nil, errNotProjectCommit
}
