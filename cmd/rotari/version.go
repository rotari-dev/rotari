package main

import (
	"fmt"
	"runtime/debug"

	"github.com/rotari-dev/rotari/internal/updatecheck"
)

var version = "dev"

// printVersion prints versionString, then for a release build the page of its release
// notes; the first line is the same either way.
func printVersion() {
	fmt.Println(versionString())
	if url, ok := updatecheck.ReleaseNotesURL(version); ok {
		fmt.Println("Release notes: " + url)
	}
}

// versionString reports the release version, or for local "dev" builds
// (no ldflags override), appends the embedded VCS commit so dev builds
// remain clearly distinguishable from tagged releases.
func versionString() string {
	if version != "dev" {
		return "rotari " + version
	}
	if suffix := devBuildSuffix(); suffix != "" {
		return "rotari " + version + " " + suffix
	}
	return "rotari " + version
}

func devBuildSuffix() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	var revision string
	var modified bool
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value == "true"
		}
	}
	if revision == "" {
		return ""
	}
	if len(revision) > 12 {
		revision = revision[:12]
	}
	if modified {
		revision += "-dirty"
	}
	return "(" + revision + ")"
}
