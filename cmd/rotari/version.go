package main

import (
	"fmt"
	"runtime/debug"
	"strings"

	"github.com/rotari-dev/rotari/internal/updatecheck"
)

// develVersion is version when no build stamped one.
const develVersion = "dev"

var version = develVersion

// installSource names the distribution this binary was built for, one of the keys of
// installSourceLabels, stamped with -X main.installSource; empty when none was. It says
// what the build was meant for, not where the file is now: a copied binary keeps it.
var installSource string

const goInstallSource = "go-install"

// installSourceLabels is how rotari version names each installSource.
var installSourceLabels = map[string]string{
	"release":       "release binary",
	"pip":           "Python package (pip)",
	"homebrew":      "Homebrew",
	"docker":        "container image",
	goInstallSource: "go install",
}

// init takes the version of a go install MODULE@VERSION build, which no linker flag
// stamps, from its module version.
func init() {
	if version != develVersion || installSource != "" {
		return
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return
	}
	if moduleVersion := goInstallVersion(info); moduleVersion != "" {
		version, installSource = moduleVersion, goInstallSource
	}
}

// goInstallVersion is the module version of a binary go install MODULE@VERSION built,
// or "" for any other build. A build in a checkout records the commit (vcs.revision),
// and, since Go 1.24, a version derived from it; without the commit its version is
// "(devel)".
func goInstallVersion(info *debug.BuildInfo) string {
	if info.Main.Version == "" || info.Main.Version == "(devel)" {
		return ""
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return ""
		}
	}
	return info.Main.Version
}

func cmdVersion(args []string) int {
	if len(args) != 0 {
		printError("usage: " + cliUsage("version"))
		return 1
	}
	printVersion()
	return 0
}

// printVersion prints versionString, then for a release build the page of its release
// notes, or for a dev build its module version, then what the binary was installed from;
// the first line is the same either way.
func printVersion() {
	fmt.Println(versionString())
	if url, ok := updatecheck.ReleaseNotesURL(version); ok {
		fmt.Println("Release notes: " + url)
	}
	if module := devModuleVersion(); module != "" {
		fmt.Println("Module version: " + module)
	}
	if label := installSourceLabel(); label != "" {
		fmt.Println("Installed from: " + label)
	}
}

// installSourceLabel names installSource, "unknown" for a versioned build that has none
// or one this rotari does not know, and "" for a local dev build.
func installSourceLabel() string {
	if label, ok := installSourceLabels[installSource]; ok {
		return label
	}
	if version == develVersion && installSource == "" {
		return ""
	}
	return "unknown"
}

// versionString reports the release version, or for local "dev" builds
// (no ldflags override), appends the embedded VCS commit so dev builds
// remain clearly distinguishable from tagged releases.
func versionString() string {
	if version != develVersion {
		return "rotari " + version
	}
	if suffix := devBuildSuffix(); suffix != "" {
		return "rotari " + version + " " + suffix
	}
	return "rotari " + version
}

// devModuleVersion is the version that Go derived for a dev build from its checkout's
// tags and commit, which tells how old the build is, or "" for a build with a version of
// its own or one that saw no tag, as outside a Git checkout or in a shallow one, for
// which Go counts from v0.0.0. At a tag it is the release's, so it is not the
// build's version: the code can differ, and nobody released the binary.
func devModuleVersion() string {
	if version != develVersion {
		return ""
	}
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "(devel)" || strings.HasPrefix(info.Main.Version, "v0.0.0-") {
		return ""
	}
	return info.Main.Version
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
