package projectrun

import (
	"fmt"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/sourcerev"
)

// attemptSourceWarningLimit bounds how many revisions of one repository a
// run warns about: a job that writes into a jj working copy changes its
// commit for every later attempt.
const attemptSourceWarningLimit = 10

// attemptSources reads the revision each attempt starts from and compares
// it with the run's record (RUN-15).
type attemptSources struct {
	recent *sourcerev.Recent
	run    model.RunSources

	mu sync.Mutex
	// warned holds, per repository root, the revisions the run has warned
	// about, and limited the roots past attemptSourceWarningLimit.
	warned  map[string]map[string]bool
	limited map[string]bool
}

func newAttemptSources(recent *sourcerev.Recent, run model.RunSources) *attemptSources {
	return &attemptSources{recent: recent, run: run, warned: map[string]map[string]bool{}, limited: map[string]bool{}}
}

// read returns the source of an attempt of job about to be submitted, and
// false when neither the attempt's working directory nor the run's record
// has a repository for it.
func (sources *attemptSources) read(job model.JobSpec) (model.AttemptSource, bool) {
	var runRevision *model.SourceRevision
	if recorded, ok := sources.run.SourceFor(job.WorkingDirectory); ok {
		runRevision = &recorded
	}
	revision, readAt, ok := sources.recent.Read(job.WorkingDirectory)
	if !ok && runRevision == nil {
		return model.AttemptSource{}, false
	}
	var attempt *model.SourceRevision
	at := ""
	if ok {
		attempt = &revision
		at = readAt.UTC().Format(time.RFC3339Nano)
	}
	return model.NewAttemptSource(attempt, runRevision, at), true
}

// warning returns the run warning for an attempt of job that started from
// source, or "" when it started from the run's revision or one the run
// already warned about.
func (sources *attemptSources) warning(job model.JobSpec, source model.AttemptSource) string {
	if !source.Differs {
		return ""
	}
	root, described := source.Root(), model.DescribeSource(source.Revision)
	sources.mu.Lock()
	defer sources.mu.Unlock()
	if sources.limited[root] || sources.warned[root][described] {
		return ""
	}
	if len(sources.warned[root]) == attemptSourceWarningLimit {
		sources.limited[root] = true
		return fmt.Sprintf("job %s attempt %s started from yet another revision of %s; later ones are not warned about, see each attempt's Source in rotari show -j", job.ID, job.AttemptID, root)
	}
	if sources.warned[root] == nil {
		sources.warned[root] = map[string]bool{}
	}
	sources.warned[root][described] = true
	return fmt.Sprintf("job %s attempt %s started from %s, the run recorded %s in %s", job.ID, job.AttemptID, described, model.DescribeSource(source.RunRevision), root)
}
