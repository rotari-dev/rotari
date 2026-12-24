package main

import (
	"io"
	"os"
	"regexp"
	"runtime/debug"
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
// one line. Neither is stamped with an install source here.
func TestPrintVersionLinksAReleaseBuildsNotes(t *testing.T) {
	old := version
	t.Cleanup(func() { version = old })
	for _, tc := range []struct{ version, want string }{
		{"v0.1.37", "rotari v0.1.37\nRelease notes: https://github.com/rotari-dev/rotari/releases/tag/v0.1.37\nInstalled from: unknown\n"},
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

func TestPrintVersionNamesTheInstallSource(t *testing.T) {
	oldVersion, oldSource := version, installSource
	t.Cleanup(func() { version, installSource = oldVersion, oldSource })
	for _, tc := range []struct{ version, source, want string }{
		{"v0.1.37", "release", "release binary"},
		{"v0.1.37", "pip", "Python package (pip)"},
		{"v0.1.37", "homebrew", "Homebrew"},
		{"v0.1.37", "docker", "container image"},
		{"v0.1.38-0.20261224071638-2015f05782a0", "go-install", "go install"},
		{"v0.1.37", "", "unknown"},
		{"v0.1.37", "other", "unknown"},
		{"dev", "docker", "container image"},
	} {
		version, installSource = tc.version, tc.source
		if got := capturePrintVersion(t); !strings.HasSuffix(got, "\nInstalled from: "+tc.want+"\n") {
			t.Errorf("version %s, source %q: printVersion printed %q, want it to end with %q", tc.version, tc.source, got, tc.want)
		}
	}
}

func TestGoInstallVersion(t *testing.T) {
	commit := []debug.BuildSetting{{Key: "vcs.revision", Value: "2015f05782a0"}}
	for _, tc := range []struct {
		name, module string
		settings     []debug.BuildSetting
		want         string
	}{
		{"go install at a tag", "v0.1.41", nil, "v0.1.41"},
		{"go install at a commit", "v0.1.42-0.20261224071638-2015f05782a0", nil, "v0.1.42-0.20261224071638-2015f05782a0"},
		{"checkout at a tag", "v0.1.41", commit, ""},
		{"checkout without its commit", "(devel)", nil, ""},
		{"no module version", "", nil, ""},
	} {
		info := &debug.BuildInfo{Main: debug.Module{Version: tc.module}, Settings: tc.settings}
		if got := goInstallVersion(info); got != tc.want {
			t.Errorf("%s: goInstallVersion = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// The builds that are distributed stamp sources rotari version can name.
func TestDistributedBuildsStampKnownInstallSources(t *testing.T) {
	stamp := regexp.MustCompile(`main\.installSource=([\w-]+)`)
	for path, want := range map[string]string{
		"../../.github/workflows/release.yml": "release pip",
		"../../Dockerfile":                    "docker",
	} {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var sources []string
		for _, match := range stamp.FindAllStringSubmatch(string(content), -1) {
			sources = append(sources, match[1])
			if installSourceLabels[match[1]] == "" {
				t.Errorf("%s stamps %q, which installSourceLabels does not name", path, match[1])
			}
		}
		if got := strings.Join(sources, " "); got != want {
			t.Errorf("%s stamps %q, want %q", path, got, want)
		}
	}
}
