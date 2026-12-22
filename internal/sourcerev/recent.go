package sourcerev

import (
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

// RecentWindow is how long Recent reuses a repository's read. Reading takes
// tens of milliseconds (a jj snapshot of a few thousand files, or git's
// HEAD and status), so reading for every task of a large array would hold
// its submission for minutes; the window lets the tasks submitted together
// share one read.
const RecentWindow = time.Second

// Recent reads revisions as Read does, for a run that reads one as each
// attempt is submitted. Each repository is read by one caller at a time,
// and a read is reused by a later caller when it started at most window
// before that call and after the latest Invalidate, so an attempt never
// takes a revision read before a job it depends on ended. An edit made by
// anything else within the window may be recorded with a later attempt.
// A failed read is kept with its error, like any other, so the record says
// the code is unknown. The zero value is not usable; use NewRecent.
type Recent struct {
	window time.Duration
	now    func() time.Time
	read   func(root, vcs string) model.SourceRevision

	mu          sync.Mutex
	invalidated time.Time
	roots       map[string]*recentRoot
}

type recentRoot struct {
	mu       sync.Mutex
	read     bool
	started  time.Time
	revision model.SourceRevision
}

// NewRecent returns a Recent that reuses reads for window.
func NewRecent(window time.Duration) *Recent {
	return &Recent{window: window, now: time.Now, read: readRoot, roots: map[string]*recentRoot{}}
}

// Read returns the revision of the repository containing dir and when its
// read started, and false when dir is in no repository.
func (recent *Recent) Read(dir string) (model.SourceRevision, time.Time, bool) {
	called := recent.now()
	root, vcs, ok := findRoot(dir)
	if !ok {
		return model.SourceRevision{}, time.Time{}, false
	}
	recent.mu.Lock()
	entry := recent.roots[root]
	if entry == nil {
		entry = &recentRoot{}
		recent.roots[root] = entry
	}
	invalidated := recent.invalidated
	recent.mu.Unlock()

	entry.mu.Lock()
	defer entry.mu.Unlock()
	if entry.read && entry.revision.VCS == vcs && entry.started.After(invalidated) && !entry.started.Before(called.Add(-recent.window)) {
		return entry.revision, entry.started, true
	}
	entry.started = recent.now()
	entry.revision = recent.read(root, vcs)
	entry.read = true
	return entry.revision, entry.started, true
}

// ReadAll is the package's ReadAll through recent, so attempts submitted
// right after it reuse its reads.
func (recent *Recent) ReadAll(dirs []string) model.RunSources {
	return readAll(dirs, func(dir string) (model.SourceRevision, bool) {
		revision, _, ok := recent.Read(dir)
		return revision, ok
	})
}

// Invalidate makes later calls read again, as an attempt that ended may
// have changed the code.
func (recent *Recent) Invalidate() {
	recent.mu.Lock()
	defer recent.mu.Unlock()
	recent.invalidated = recent.now()
}
