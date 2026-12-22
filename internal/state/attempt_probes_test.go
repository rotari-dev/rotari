package state

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newAttemptDir(t *testing.T, mode os.FileMode) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "attempt")
	if err := os.Mkdir(dir, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "command.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestAttemptProbesAreSavedInOrderAndReadBack(t *testing.T) {
	dir := newAttemptDir(t, 0o700)
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	// Taken later but written first: reading orders by the time taken.
	if _, err := WriteAttemptProbe(dir, base.Add(time.Second), 7, []byte(`{"n":2}`)); err != nil {
		t.Fatal(err)
	}
	path, err := WriteAttemptProbe(dir, base, 7, []byte(`{"n":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("report mode = %v (%v), want 0600 in a private attempt", info.Mode().Perm(), err)
	}
	files, err := ReadAttemptProbes(dir)
	if err != nil || len(files) != 2 || string(files[0].Data) != `{"n":1}` || string(files[1].Data) != `{"n":2}` {
		t.Fatalf("ReadAttemptProbes = %+v, %v, want both in the order taken", files, err)
	}
	if !strings.HasPrefix(files[0].Name, "20261222T100000.000000000Z-7") {
		t.Errorf("name = %q", files[0].Name)
	}
}

func TestAttemptWithoutProbesReadsNone(t *testing.T) {
	files, err := ReadAttemptProbes(newAttemptDir(t, 0o755))
	if err != nil || files != nil {
		t.Errorf("ReadAttemptProbes = %v, %v, want none", files, err)
	}
}

func TestAttemptProbeWritesAreRefusedOutsideAttemptsAndPastTheLimits(t *testing.T) {
	notAttempt := t.TempDir()
	if _, err := WriteAttemptProbe(notAttempt, time.Now(), 1, []byte("{}")); err == nil || !strings.Contains(err.Error(), "not an attempt directory") {
		t.Errorf("write outside an attempt = %v, want refused", err)
	}
	if _, err := WriteAttemptProbe(filepath.Join(notAttempt, "missing"), time.Now(), 1, []byte("{}")); err == nil {
		t.Error("write into a missing directory succeeded")
	}
	dir := newAttemptDir(t, 0o755)
	if _, err := WriteAttemptProbe(dir, time.Now(), 1, make([]byte, MaxAttemptProbeBytes+1)); err == nil {
		t.Error("an oversized report was saved")
	}
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	for index := range MaxAttemptProbes {
		if _, err := WriteAttemptProbe(dir, base.Add(time.Duration(index)*time.Second), 1, []byte("{}")); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := WriteAttemptProbe(dir, base.Add(time.Hour), 1, []byte("{}")); err == nil || !strings.Contains(err.Error(), "already holds") {
		t.Errorf("write past the limit = %v, want refused", err)
	}
}

func TestAttemptProbeReaderBoundsWhatItReads(t *testing.T) {
	dir := newAttemptDir(t, 0o755)
	probes := filepath.Join(dir, AttemptProbesDirName)
	if err := os.MkdirAll(probes, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(name string, size int) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(probes, name), make([]byte, size), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.json", MaxAttemptProbeBytes+1)
	write(".rotari-tmp-1", 1)
	write("notes.txt", 1)
	for index := range MaxAttemptProbes + 2 {
		write(fmt.Sprintf("b%02d.json", index), 2)
	}
	files, err := ReadAttemptProbes(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != MaxAttemptProbes+1 {
		t.Fatalf("read %d entries, want %d and one for the rest", len(files), MaxAttemptProbes+1)
	}
	if files[0].Name != "a.json" || files[0].Err == nil || !strings.Contains(files[0].Err.Error(), "larger than") {
		t.Errorf("oversized file = %+v, want an error", files[0])
	}
	if last := files[MaxAttemptProbes]; last.Err == nil || !strings.Contains(last.Err.Error(), "3 more probe files") {
		t.Errorf("last entry = %+v, want the count of unread files", last)
	}
}
