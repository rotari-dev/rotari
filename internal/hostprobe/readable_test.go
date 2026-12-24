package hostprobe

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A readable requirement follows the rule of a job's own --require-readable:
// a file or directory that can be read, and a directory also searched, under
// a timeout since a hung file system is a likely fault.
func TestRequireReadable(t *testing.T) {
	dir := t.TempDir()
	unsearchable, unreadable := filepath.Join(dir, "unsearchable"), filepath.Join(dir, "unreadable")
	if err := os.Mkdir(unsearchable, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "file"), nil, 0o400); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(unreadable, nil, 0o200); err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	hang := make(chan struct{})
	defer close(hang)
	f.env.ReadCheck = func(path string) error {
		if path == "/hung" {
			<-hang
		}
		return readCheck(path)
	}
	missing := filepath.Join(dir, "missing")
	paths := []string{dir, "file", missing, "/hung"}
	want := []string{
		"readable " + dir + ": readable", "readable file: readable",
		"readable " + missing + ": missing: read " + missing + ": no such file or directory",
		"readable /hung: timed out: no answer within 50ms",
	}
	// Permissions do not stop root.
	if os.Getuid() != 0 {
		paths = append(paths, unsearchable, unreadable)
		want = append(want, "readable "+unsearchable+": not readable: search "+unsearchable+": permission denied", "readable "+unreadable+": not readable: read "+unreadable+": permission denied")
	}
	report := f.probe(Options{WorkingDirectory: dir, Timeout: 50 * time.Millisecond, Requirements: Requirements{Readable: paths}})
	for index, verdict := range report.Requirements {
		if verdict.String() != want[index] || verdict.Met != (index < 2) || verdict.Kind != RequireReadable {
			t.Errorf("verdict = %+v, want %q", verdict, want[index])
		}
	}
	if len(report.Requirements) != len(want) || len(report.Readable) != len(want) || report.Met {
		t.Errorf("report = %+v, want %d paths, not met", report, len(want))
	}
}
