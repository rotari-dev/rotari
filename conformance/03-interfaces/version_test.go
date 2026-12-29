package interfaces

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestVersionNamesTheInstallSource checks the last line rotari version prints, and the
// line bug-report gives after the version, for a build stamped with the distribution it is for, and for a release build without one.
// TestSettingsSayWhichRotariServes checks that a dev build prints one line.
func TestVersionNamesTheInstallSource(t *testing.T) {
	covers(t, "CLI-66")
	const head = "rotari v0.1.33\nRelease notes: https://github.com/rotari-dev/rotari/releases/tag/v0.1.33\n"
	stamped := filepath.Join(t.TempDir(), "rotari")
	if err := support.BuildDistributedRotari(stamped, "v0.1.33", "pip"); err != nil {
		t.Fatal(err)
	}
	unstamped := filepath.Join(t.TempDir(), "rotari")
	if err := support.BuildReleaseRotari(unstamped, "v0.1.33"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ binary, want string }{
		{stamped, head + "Installed from: Python package (pip)\n"},
		{unstamped, head + "Installed from: unknown\n"},
	} {
		e := support.NewEnv(t)
		e.UseBinary(tc.binary)
		for _, command := range []string{"version", "--version"} {
			if got := e.MustRotari(command).Stdout; got != tc.want {
				t.Errorf("rotari %s printed %q, want %q", command, got, tc.want)
			}
		}
		_, installed, _ := strings.Cut(tc.want, "Installed from: ")
		want := "- Version: rotari v0.1.33\n- Installed from: " + installed
		if got := e.MustRotari("bug-report").Stdout; !strings.Contains(got, want) {
			t.Errorf("rotari bug-report lacks %q:\n%s", want, got)
		}
	}
	if got := support.NewEnv(t).MustRotari("bug-report").Stdout; !strings.Contains(got, "- Version: rotari dev") || strings.Contains(got, "Installed from:") {
		t.Errorf("rotari bug-report of a dev build, want its version and no install source:\n%s", got)
	}
}

// TestVersionRejectsArguments checks that rotari version refuses an argument it does not
// take instead of ignoring it, and still answers --help.
func TestVersionRejectsArguments(t *testing.T) {
	covers(t, "CLI-66")
	e := support.NewEnv(t)
	for _, command := range []string{"version", "--version"} {
		for _, extra := range [][]string{{"--update"}, {"foo"}, {""}, {"--help", "foo"}} {
			args := append([]string{command}, extra...)
			result := e.Rotari(args...)
			if result.Code != 1 || result.Stdout != "" || !strings.Contains(result.Stderr, "usage: rotari version") {
				t.Errorf("rotari %q = exit %d, stdout %q, stderr %q; want exit 1 and the usage on stderr alone", args, result.Code, result.Stdout, result.Stderr)
			}
		}
		if got := e.MustRotari(command, "--help").Stdout; !strings.Contains(got, "usage: rotari version") {
			t.Errorf("rotari %s --help printed %q, want its usage", command, got)
		}
	}
}
