package main

import (
	"io"
	"os"
	"strings"
	"testing"
)

func TestPrintVersionWritesVersionToStdout(t *testing.T) {
	oldStdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	printVersion()
	os.Stdout = oldStdout
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), "rotari "+version) {
		t.Fatalf("printVersion output = %q, want it to contain %q", output, "rotari "+version)
	}
}

// A release build prints its release notes' page on a second line; a dev build prints
// one line.
func TestPrintVersionLinksAReleaseBuildsNotes(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	for _, tc := range []struct{ version, want string }{
		{"v0.1.37", "rotari v0.1.37\nRelease notes: https://github.com/rotari-dev/rotari/releases/tag/v0.1.37\n"},
		{"dev", ""},
	} {
		version = tc.version
		if tc.want == "" {
			tc.want = versionString() + "\n"
		}
		if got := capturePrintVersion(t); got != tc.want {
			t.Errorf("version %s: printVersion printed %q, want %q", tc.version, got, tc.want)
		}
	}
}

func capturePrintVersion(t *testing.T) string {
	t.Helper()
	oldStdout := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writer
	printVersion()
	os.Stdout = oldStdout
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(output)
}
