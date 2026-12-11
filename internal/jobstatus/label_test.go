package jobstatus

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestSanitizeLabel(t *testing.T) {
	long := strings.Repeat("ä", 150) // 300 bytes
	for _, test := range []struct {
		name, in, want string
	}{
		{"plain", "session=S03 spk=P09 group=18\n", "session=S03 spk=P09 group=18"},
		{"first line only", "first\nsecond\n", "first"},
		{"carriage return", "loading\rdone", "loading"},
		{"trimmed", "  padded\t ", "padded"},
		{"tab", "a\tb", "a b"},
		{"empty", "", ""},
		{"blank first line", "\nsecond", ""},
		{"ansi colors", "\x1b[1;31mred\x1b[0m text", "red text"},
		{"osc title", "\x1b]0;title\x07after", "after"},
		{"osc with st", "\x1b]8;;https://x\x1b\\link\x1b]8;;\x1b\\", "link"},
		{"c0 and del", "a\x00b\x07c\x7fd", "abcd"},
		{"c1", "a\u0085b\u009b31mc", "abc"},
		{"invalid utf-8", "ok\xff\xfeend", "ok\uFFFDend"},
		{"leading dash kept", "-rf /", "-rf /"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := SanitizeLabel([]byte(test.in)); got != test.want {
				t.Fatalf("SanitizeLabel(%q) = %q, want %q", test.in, got, test.want)
			}
		})
	}
	got := SanitizeLabel([]byte(long))
	if len(got) > LabelLimit || !utf8.ValidString(got) || !strings.HasSuffix(got, "…") || !strings.HasPrefix(long, strings.TrimSuffix(got, "…")) {
		t.Fatalf("long label = %q (%d bytes)", got, len(got))
	}
	if exact := strings.Repeat("x", LabelLimit); SanitizeLabel([]byte(exact)) != exact {
		t.Fatal("a label of exactly the limit was cut")
	}
}

func TestReadLabel(t *testing.T) {
	root := t.TempDir()
	attemptDir := filepath.Join(root, "run", "job", "attempts", "att-1")
	if err := os.MkdirAll(attemptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if label, err := ReadLabel(attemptDir); err != nil || label != "" {
		t.Fatalf("missing label = %q, %v", label, err)
	}
	if label, err := ReadLabel(""); err != nil || label != "" {
		t.Fatalf("no attempt = %q, %v", label, err)
	}
	path := filepath.Join(attemptDir, model.AttemptLabelFileName)
	if err := os.WriteFile(path, []byte("group=18\x1b[0m\nmore"), 0o644); err != nil {
		t.Fatal(err)
	}
	if label, err := ReadLabel(attemptDir); err != nil || label != "group=18" {
		t.Fatalf("label = %q, %v", label, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadLabel(attemptDir); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatalf("unreadable label error = %v, want one naming %s", err, path)
	}
}

func TestReadLabelRejectsFIFOWithoutWriter(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, model.AttemptLabelFileName)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := ReadLabel(dir)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil || !strings.Contains(err.Error(), path) || !strings.Contains(err.Error(), "not a regular file") {
			t.Fatalf("ReadLabel error = %v, want a file type error naming %s", err, path)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ReadLabel waited for a FIFO writer")
	}
}
