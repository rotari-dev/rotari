package sourcerev

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
)

// TestRecentReusesAReadWithinItsWindowUntilInvalidated reads a repository
// for several attempts: calls within the window share one read, a call
// after an attempt ended or past the window reads again, concurrent calls
// read once, and a directory in no repository reads nothing.
func TestRecentReusesAReadWithinItsWindowUntilInvalidated(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(root, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	reads := 0
	recent := NewRecent(time.Second)
	recent.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		clock = clock.Add(time.Millisecond)
		return clock
	}
	advance := func(d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		clock = clock.Add(d)
	}
	recent.read = func(readRoot, vcs string) model.SourceRevision {
		mu.Lock()
		defer mu.Unlock()
		reads++
		return model.SourceRevision{Root: readRoot, VCS: vcs, CommitID: string(rune('a' + reads - 1))}
	}

	first, started, ok := recent.Read(sub)
	if !ok || first.Root != root || first.CommitID != "a" || started.IsZero() || reads != 1 {
		t.Fatalf("first read = %+v at %v, %v after %d reads", first, started, ok, reads)
	}
	if again, _, _ := recent.Read(root); again.CommitID != "a" || reads != 1 {
		t.Fatalf("a read within the window = %+v after %d reads, want the first reused", again, reads)
	}
	recent.Invalidate()
	if after, _, _ := recent.Read(root); after.CommitID != "b" || reads != 2 {
		t.Fatalf("a read after an attempt ended = %+v after %d reads, want a new read", after, reads)
	}
	advance(2 * time.Second)
	if late, _, _ := recent.Read(root); late.CommitID != "c" || reads != 3 {
		t.Fatalf("a read past the window = %+v after %d reads, want a new read", late, reads)
	}

	advance(2 * time.Second)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			recent.Read(root)
		}()
	}
	wg.Wait()
	if reads != 4 {
		t.Fatalf("concurrent calls made %d reads in all, want one more", reads)
	}

	if _, _, ok := recent.Read(t.TempDir()); ok || reads != 4 {
		t.Fatalf("a directory in no repository read %v after %d reads", ok, reads)
	}
	sources := recent.ReadAll([]string{sub, root})
	if len(sources.Sources) != 1 || sources.Sources[0].CommitID != "d" || reads != 4 {
		t.Fatalf("ReadAll = %+v after %d reads, want the recent read", sources, reads)
	}
}

// TestRecentReusesASlowRead reads a repository that takes longer to read
// than the window: attempts submitted one after another, as an array's
// tasks are, share the read instead of each waiting for its own, until as
// long as it took has passed. An attempt that ended while it was being read
// still makes the next call read again.
func TestRecentReusesASlowRead(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC)
	reads := 0
	recent := NewRecent(time.Second)
	recent.now = func() time.Time {
		clock = clock.Add(time.Millisecond)
		return clock
	}
	duringRead := func() {}
	recent.read = func(readRoot, vcs string) model.SourceRevision {
		reads++
		clock = clock.Add(5 * time.Second)
		duringRead()
		return model.SourceRevision{Root: readRoot, VCS: vcs}
	}
	for range 10 {
		recent.Read(root)
		clock = clock.Add(100 * time.Millisecond)
	}
	if reads != 1 {
		t.Fatalf("ten attempts submitted within a second made %d reads, want one", reads)
	}
	clock = clock.Add(5 * time.Second)
	recent.Read(root)
	if reads != 2 {
		t.Fatalf("a call long after the slow read left %d reads, want another", reads)
	}
	clock = clock.Add(time.Minute)
	duringRead = recent.Invalidate
	recent.Read(root)
	recent.Read(root)
	if reads != 4 {
		t.Fatalf("%d reads, want another after an attempt ended during the read", reads)
	}
}
