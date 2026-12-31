package web

import (
	"html"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestSettingsSayWhichRotariServes checks that the Settings menu of both page kinds
// names the version on rotari version's first line and the binary serving the page.
// The binary is a dev build, so neither links release notes nor names an
// install source; TestWebHomeListsRegisteredBasedirs checks a build that has one.
func TestSettingsSayWhichRotariServes(t *testing.T) {
	covers(t, "WEB-37")
	e := support.NewEnv(t)
	printed := e.MustRotari("version").Stdout
	version, rest, _ := strings.Cut(strings.TrimRight(printed, "\n"), "\n")
	if !strings.HasPrefix(version, "rotari dev") || strings.Contains(rest, "Release notes:") || strings.Contains(rest, "Installed from:") {
		t.Fatalf("rotari version printed %q, want no release notes or install source for a dev build", printed)
	}
	binary := e.Command("version").Path
	web := e.StartWeb()
	for _, path := range []string{"/", "/jobs/"} {
		got := e.HTTPGet(web + path)
		if got.Status != 200 {
			t.Fatalf("%s: status %d", path, got.Status)
		}
		for _, want := range []string{
			`<div class="settings-about-version">` + html.EscapeString(version) + `</div>`,
			`data-copy-value="` + html.EscapeString(binary) + `"`,
		} {
			if !strings.Contains(got.Body, want) {
				t.Errorf("%s: the Settings menu has no %s", path, want)
			}
		}
		if strings.Contains(got.Body, "settings-about-notes") {
			t.Errorf("%s: a dev build links release notes", path)
		}
		if strings.Contains(got.Body, "settings-about-source") {
			t.Errorf("%s: a dev build names an install source", path)
		}
	}
}
