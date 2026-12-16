package written

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/state"
)

func TestOutputSearchesBoundEachPatternsWalk(t *testing.T) {
	for _, test := range []struct {
		pattern string
		want    string
	}{
		{"summary.csv", "work\n.\n1\n1\n./summary.csv\n*"},
		{"results/run-1/summary.json", "work\nresults/run-1\n1\n1\n./summary.json\n*"},
		{"results/*/x.csv", "work\nresults\n2\n2\n./*/x.csv\n*"},
		{"results/[^a]*.csv", "work\nresults\n1\n1\n./[!a]*.csv\n*"},
		{`out\*dir/x.csv`, "work\nout*dir\n1\n1\n./x.csv\n*"},
		{"deep/**/y.txt", "work\ndeep\n1\n4096\n*\ny.txt"},
		{"deep/a*/**/y.txt", "work\ndeep\n2\n4096\n./a*/*\ny.txt"},
		{"deep/**", "work\ndeep\n1\n4096\n*\n*"},
		{"/abs/out/*.csv", "root\nabs/out\n1\n1\n./*.csv\n*"},
		{"$ROTARI_JOB_DIR/made.txt", "job\n.\n1\n1\n./made.txt\n*"},
		{"${ROTARI_JOB_DIR}/logs/*.log", "job\nlogs\n1\n1\n./*.log\n*"},
	} {
		got, err := OutputSearches(Declared{Required: []string{test.pattern}})
		if err != nil || got != "0\n"+test.want {
			t.Errorf("OutputSearches(%q) = %q, %v; want %q", test.pattern, got, err, "0\n"+test.want)
		}
	}

	got, err := OutputSearches(Declared{Expected: []string{"a.txt"}, Required: []string{"r/{x,y}.csv"}})
	want := "0\nwork\n.\n1\n1\n./a.txt\n*\n" + "1\nwork\nr\n1\n1\n./x.csv\n*\n" + "1\nwork\nr\n1\n1\n./y.csv\n*"
	if err != nil || got != want {
		t.Errorf("searches of expected then required patterns = %q, %v; want %q", got, err, want)
	}

	for _, pattern := range []string{"out/$ROTARI_JOB_DIR/x", "$ROTARI_JOB_DIR"} {
		if _, err := OutputSearches(Declared{Required: []string{pattern}}); err == nil {
			t.Errorf("OutputSearches(%q) succeeded; want an error", pattern)
		}
	}
}

func writeSearchListing(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, state.DeclaredWrittenFileName), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCheckSearchedJudgesTheFilesFoundForEachPattern(t *testing.T) {
	work := t.TempDir()
	attempt := writeSearchListing(t, ">0\n"+filepath.Join(work, "summary.csv")+"\n>1\n>2\n"+filepath.Join(work, "deep", "b", "y.txt")+"\n")
	missing, err := CheckSearched(attempt, work, []string{"summary.csv", "other.csv", "deep/**/y.txt"})
	if err != nil || strings.Join(missing, ",") != "other.csv" {
		t.Fatalf("missing %q, %v; want other.csv", missing, err)
	}

	// A search cut at the limit is an error only for a pattern it left
	// without a match.
	var listing strings.Builder
	listing.WriteString(">0\n")
	for index := 0; index <= state.WrittenLimit; index++ {
		listing.WriteString(filepath.Join(work, "out", "f"+strings.Repeat("x", index%3)+".tmp") + "\n")
	}
	listing.WriteString(">1\n")
	for index := 0; index <= state.WrittenLimit; index++ {
		listing.WriteString(filepath.Join(work, "many", "f.txt") + "\n")
	}
	attempt = writeSearchListing(t, listing.String())
	missing, err = CheckSearched(attempt, work, []string{"out/*.csv", "many/*.txt"})
	if strings.Join(missing, ",") != "out/*.csv" || err == nil || !strings.Contains(err.Error(), "more than 10000 files match out/*.csv") ||
		strings.Contains(err.Error(), "many") {
		t.Fatalf("cut searches: missing %q, %v", missing, err)
	}

	// Without a search listing, as from a wrapper that predates searches,
	// the watched-directory listing is read.
	old := t.TempDir()
	if err := os.WriteFile(filepath.Join(old, state.WrittenFileName), []byte(filepath.Join(work, "summary.csv")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if missing, err := CheckSearched(old, work, []string{"summary.csv", "other.csv"}); err != nil || strings.Join(missing, ",") != "other.csv" {
		t.Fatalf("fallback to the watched listing: missing %q, %v", missing, err)
	}
	if missing, err := CheckSearched(t.TempDir(), work, []string{"summary.csv"}); err == nil || len(missing) != 1 {
		t.Fatalf("no listing at all: missing %q, %v; want an error", missing, err)
	}

	for _, bad := range []string{"/x/path-before-header\n", ">x\n"} {
		if _, err := CheckSearched(writeSearchListing(t, bad), work, []string{"summary.csv"}); err == nil {
			t.Errorf("listing %q was read without an error", bad)
		}
	}
}

// TestJudgeReadsSearchesAndJudgeWatchedTheListing checks that declarations
// are judged from the search listing, which a cut watched listing does not
// affect, and run-level patterns from the watched listing.
func TestJudgeReadsSearchesAndJudgeWatchedTheListing(t *testing.T) {
	work := t.TempDir()
	attempt := writeSearchListing(t, ">0\n"+filepath.Join(work, "out", "target.txt")+"\n")
	var watched strings.Builder
	for index := 0; index <= state.WrittenLimit; index++ {
		watched.WriteString(filepath.Join(work, "out", "f.tmp") + "\n")
	}
	if err := os.WriteFile(filepath.Join(attempt, state.WrittenFileName), []byte(watched.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	required := []string{"out/target.txt"}
	if check := Judge(attempt, work, nil, required, Declared{Required: required}); len(check.MissingRequired) != 0 || check.Error != "" {
		t.Fatalf("declared output judged from a cut watched listing: %+v", check)
	}
	if check := JudgeWatched(attempt, work, required); check.Error == "" || len(check.MissingExpected) != 1 {
		t.Fatalf("run-level pattern did not read the cut watched listing: %+v", check)
	}
}
