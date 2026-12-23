package main

import (
	"strings"
	"testing"
)

// --static-demo, which only the published demo's generator uses, needs
// --static-dir, and --static-demo-searches needs --static-demo; both are left
// out of help, the schema, completion, config, and
// the environment, which all come from cliCommandSpecs.
func TestWebStaticDemoFlag(t *testing.T) {
	code, stderr := captureStderr(t, func() int {
		_, code := parseWebFlags([]string{"--" + staticDemoFlag})
		return code
	})
	if code == 0 || !strings.Contains(stderr, "--static-demo requires --static-dir") {
		t.Errorf("web --static-demo = %d %q, want it to require --static-dir", code, stderr)
	}
	flags, code := parseWebFlags([]string{"--static-dir", t.TempDir(), "--" + staticDemoFlag})
	if code != 0 || !flags.staticDemo {
		t.Errorf("web --static-dir DIR --static-demo = %d, staticDemo %v", code, flags.staticDemo)
	}
	if flags, _ := parseWebFlags([]string{"--static-dir", t.TempDir()}); flags.staticDemo {
		t.Error("a plain static export is a demo")
	}
	code, stderr = captureStderr(t, func() int {
		_, code := parseWebFlags([]string{"--static-dir", t.TempDir(), "--" + staticDemoSearchesFlag, "searches.json"})
		return code
	})
	if code == 0 || !strings.Contains(stderr, "--static-demo-searches requires --static-demo") {
		t.Errorf("web --static-demo-searches without --static-demo = %d %q", code, stderr)
	}
	flags, code = parseWebFlags([]string{"--static-dir", t.TempDir(), "--" + staticDemoFlag, "--" + staticDemoSearchesFlag, "searches.json"})
	if code != 0 || flags.staticDemoSearches != "searches.json" {
		t.Errorf("web --static-demo --static-demo-searches FILE = %d, staticDemoSearches %q", code, flags.staticDemoSearches)
	}
	for _, command := range cliCommandSpecs {
		for _, flag := range command.Flags {
			if flag.Name == staticDemoFlag || flag.Name == staticDemoSearchesFlag {
				t.Errorf("rotari %s lists --%s in its CLI metadata", command.Name, flag.Name)
			}
		}
	}
	var help strings.Builder
	writeCommandHelp(&help, "web", nil)
	if strings.Contains(help.String(), staticDemoFlag) {
		t.Errorf("rotari web --help mentions --%s", staticDemoFlag)
	}
}
