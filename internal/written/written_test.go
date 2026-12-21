package written

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

var base = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

func TestCheckExpectedUsesOnlyRecordedWrites(t *testing.T) {
	root := t.TempDir()
	parent := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, parent); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(parent, "work")
	if err := os.MkdirAll(filepath.Join(work, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	physicalWork, err := filepath.EvalSymlinks(work)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "out", "stale.csv"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "work")
	if err := os.Symlink(work, link); err != nil {
		t.Fatal(err)
	}
	outLink := filepath.Join(t.TempDir(), "outputs")
	if err := os.Symlink(filepath.Join(work, "out"), outLink); err != nil {
		t.Fatal(err)
	}
	brokenLink := filepath.Join(t.TempDir(), "loop")
	if err := os.Symlink("loop", brokenLink); err != nil {
		t.Fatal(err)
	}
	brokenListing := filepath.Join(brokenLink, "data.csv") + "\n"
	patterns := []string{"out/**/*.{csv,tsv}", filepath.Join(work, "model.json"), "out/stale.csv"}
	listed := filepath.Join(work, "out", "nested", "data.csv") + "\n" + filepath.Join(work, "model.json") + "\n"
	for _, test := range []struct {
		name, workingDir, listing, note string
		patterns, missing               []string
		noAttempt, noListing, broken    bool
	}{
		{name: "patterns", workingDir: work, listing: listed, patterns: patterns, missing: patterns[2:]},
		{name: "symlink working directory", workingDir: link, listing: listed, patterns: patterns[:2]},
		{name: "physical working directory with aliased writes", workingDir: physicalWork, listing: listed, patterns: patterns[:2]},
		{name: "watched subdirectory alias", workingDir: work, listing: filepath.Join(outLink, "nested", "data.csv") + "\n", patterns: patterns[:1]},
		{name: "unreadable alias prefix", workingDir: work, listing: brokenListing,
			patterns: patterns[:1], missing: patterns[:1], note: "cannot inspect recorded path"},
		{name: "matched alias needs no unrelated paths", workingDir: physicalWork, listing: listed + brokenListing, patterns: patterns[:2]},
		{name: "unreadable working directory", workingDir: filepath.Join(work, "out", "stale.csv", "child"),
			listing: listed, patterns: patterns[:1], missing: patterns[:1], note: "cannot inspect working directory"},
		{name: "no attempt", noAttempt: true, patterns: patterns, missing: patterns, note: "no attempt"},
		{name: "missing listing", noListing: true, patterns: patterns, missing: patterns, note: "no list"},
		{name: "unreadable listing", broken: true, patterns: patterns, missing: patterns, note: "cannot read"},
		{name: "truncated listing", workingDir: work, listing: strings.Repeat(filepath.Join(work, "model.json")+"\n", state.WrittenLimit+1),
			patterns: patterns, missing: []string{patterns[0], patterns[2]}, note: "only the first"},
	} {
		t.Run(test.name, func(t *testing.T) {
			attemptDir := t.TempDir()
			switch {
			case test.noAttempt:
				attemptDir = ""
			case test.noListing:
			case test.broken:
				if err := os.Mkdir(filepath.Join(attemptDir, state.WrittenFileName), 0o700); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.WriteFile(filepath.Join(attemptDir, state.WrittenFileName), []byte(test.listing), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			missing, err := CheckExpected(attemptDir, test.workingDir, test.patterns)
			if !reflect.DeepEqual(missing, test.missing) {
				t.Fatalf("missing = %q, want %q", missing, test.missing)
			}
			if test.note == "" && err != nil || test.note != "" && (err == nil || !strings.Contains(err.Error(), test.note)) {
				t.Fatalf("error = %v, want %q", err, test.note)
			}
		})
	}
}

func attempt(id, fingerprint string, start, end int, paths ...string) Attempt {
	return Attempt{Project: "p", RunID: "r-" + id, JobID: "j-" + id, JobName: id, AttemptID: "att-" + id, Fingerprint: fingerprint,
		StartedAt: base.Add(time.Duration(start) * time.Minute), FinishedAt: base.Add(time.Duration(end) * time.Minute), Paths: paths}
}

func TestOverlapsTellOverwritesFromConcurrentWrites(t *testing.T) {
	earlier := []Attempt{
		attempt("e72", "f72", 0, 10, "/r/summary_e72.json", "/r/rows_e72.json"),
		attempt("e73", "f73", 25, 40, "/r/summary_e72.json"),
		attempt("same", "f115", 0, 5, "/r/summary_e72.json"),
		attempt("other", "fo", 0, 5, "/r/unrelated.json"),
	}
	mine := attempt("e115", "f115", 20, 30, "/r/rows_e72.json", "/r/summary_e72.json")
	got, _ := Overlaps(earlier, mine)
	if len(got) != 2 {
		t.Fatalf("overlaps = %+v, want e73 (concurrent) and e72 (overwritten)", got)
	}
	if got[0].JobName != "e73" || got[0].Kind != model.WrittenConcurrent || got[0].PathCount != 1 {
		t.Errorf("first = %+v, want e73 written while both ran", got[0])
	}
	if got[1].JobName != "e72" || got[1].Kind != model.WrittenOverwrote || got[1].PathCount != 2 || got[1].Project != "p" || got[1].RunID != "r-e72" {
		t.Errorf("second = %+v, want e72 overwritten, 2 files", got[1])
	}
	if text := Describe(got[1]); !strings.Contains(text, "overwrote 2 files written by job e72") || !strings.Contains(text, "rotari show -p p -j att-e72") {
		t.Errorf("Describe = %q", text)
	}
}

func TestOverlapsSkipAnAttemptThatStartedAfterThisOneEnded(t *testing.T) {
	later := attempt("later", "fl", 40, 50, "/r/a")
	if got, _ := Overlaps([]Attempt{later}, attempt("me", "fm", 0, 10, "/r/a")); len(got) != 0 {
		t.Fatalf("overlaps = %+v, want none: the later attempt reports this one", got)
	}
}

func TestOverlapsBoundThePathsNamed(t *testing.T) {
	var paths []string
	for index := range model.WrittenOverlapPathLimit + 5 {
		paths = append(paths, fmt.Sprintf("/r/%03d", index))
	}
	got, _ := Overlaps([]Attempt{attempt("a", "fa", 0, 1, paths...)}, attempt("b", "fb", 2, 3, paths...))
	if len(got) != 1 || len(got[0].Paths) != model.WrittenOverlapPathLimit || got[0].PathCount != len(paths) {
		t.Fatalf("overlaps = %+v", got)
	}
	if text := Describe(got[0]); !strings.Contains(text, fmt.Sprintf("and %d more", len(paths)-3)) {
		t.Errorf("Describe = %q, want the rest counted", text)
	}
}

func TestOverlapsBoundTheAttemptsListed(t *testing.T) {
	var earlier []Attempt
	for index := range model.WrittenOverlapLimit + 5 {
		earlier = append(earlier, attempt(fmt.Sprintf("e%02d", index), fmt.Sprintf("f%02d", index), index, index+1, "/r/x"))
	}
	got, omitted := Overlaps(earlier, attempt("me", "fm", 100, 101, "/r/x"))
	if len(got) != model.WrittenOverlapLimit || omitted != 5 {
		t.Fatalf("overlaps = %d listed, %d omitted; want %d and 5", len(got), omitted, model.WrittenOverlapLimit)
	}
	// The newest are kept.
	if newest := fmt.Sprintf("e%02d", model.WrittenOverlapLimit+4); got[0].JobName != newest || got[len(got)-1].JobName != "e05" {
		t.Errorf("listed %s..%s, want %s..e05", got[0].JobName, got[len(got)-1].JobName, newest)
	}
	if text := DescribeOmitted(omitted); text != "and 5 more jobs' attempts wrote files this attempt wrote" {
		t.Errorf("DescribeOmitted = %q", text)
	}
	if text := DescribeOmitted(1); text != "and 1 more job's attempt wrote files this attempt wrote" {
		t.Errorf("DescribeOmitted(1) = %q", text)
	}
}

func TestRecordComparesAcrossCallsAndDropsOldAttempts(t *testing.T) {
	dir := filepath.Join(t.TempDir(), state.WrittenIndexDirName)
	old := attempt("old", "fo", 0, 1, "/r/x")
	if _, _, err := Record(dir, old, base); err != nil {
		t.Fatal(err)
	}
	first := attempt("first", "f1", 2, 3, "/r/x")
	got, _, err := Record(dir, first, base.Add(time.Hour))
	if err != nil || len(got) != 1 || got[0].JobName != "old" {
		t.Fatalf("Record = %+v, %v; want the old attempt", got, err)
	}
	// Past the retention, the old attempt is dropped from the index.
	later := base.Add(Retention + 2*time.Minute)
	second := attempt("second", "f2", 60*24*31, 60*24*31+1, "/r/x")
	second.StartedAt, second.FinishedAt = later, later.Add(time.Minute)
	got, _, err = Record(dir, second, later.Add(time.Minute))
	if err != nil || len(got) != 1 || got[0].JobName != "first" {
		t.Fatalf("Record = %+v, %v; want only the first attempt", got, err)
	}
	data, err := os.ReadFile(filepath.Join(dir, indexFileName))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"att-old"`) || strings.Count(string(data), "\n") != 2 {
		t.Errorf("index after retention:\n%s", data)
	}
}

func TestRecordReportsACorruptIndex(t *testing.T) {
	dir := filepath.Join(t.TempDir(), state.WrittenIndexDirName)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, indexFileName), []byte("not json\n{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Record(dir, attempt("a", "f", 0, 1, "/r/x"), base); err == nil || !strings.Contains(err.Error(), "line 1") {
		t.Fatalf("Record error = %v, want the bad line named", err)
	}
}

func TestReadListingNotesTheLimit(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, state.WrittenFileName)
	if _, _, ok, err := ReadListing(path); ok || err != nil {
		t.Fatalf("missing listing: ok=%v err=%v", ok, err)
	}
	var lines strings.Builder
	for index := range state.WrittenLimit + 1 {
		fmt.Fprintf(&lines, "/r/%d\n", index)
	}
	if err := os.WriteFile(path, []byte(lines.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	paths, limitReached, ok, err := ReadListing(path)
	if err != nil || !ok || !limitReached || len(paths) != state.WrittenLimit {
		t.Fatalf("ReadListing = %d paths, limit %v, ok %v, err %v", len(paths), limitReached, ok, err)
	}
}
