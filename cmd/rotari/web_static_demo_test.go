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
	for _, args := range [][]string{{}, {"--" + staticDemoFlag}, {"--static-artifact-contents"}} {
		code, stderr = captureStderr(t, func() int {
			_, code := parseWebFlags(append([]string{"--static-dir", t.TempDir(), "--" + staticDemoAppsFlag, "apps.json"}, args...))
			return code
		})
		if code == 0 || !strings.Contains(stderr, "--static-demo-apps requires --static-demo and --static-artifact-contents") {
			t.Errorf("web --static-demo-apps with %v = %d %q", args, code, stderr)
		}
	}
	flags, code = parseWebFlags([]string{"--static-dir", t.TempDir(), "--" + staticDemoFlag, "--static-artifact-contents", "--" + staticDemoAppsFlag, "apps.json"})
	if code != 0 || flags.staticDemoApps != "apps.json" {
		t.Errorf("web --static-demo-apps FILE = %d, staticDemoApps %q", code, flags.staticDemoApps)
	}
	code, stderr = captureStderr(t, func() int {
		_, code := parseWebFlags([]string{"--static-dir", t.TempDir(), "--" + staticDemoTerminalFlag, "terminal.json"})
		return code
	})
	if code == 0 || !strings.Contains(stderr, "--static-demo-terminal requires --static-demo") {
		t.Errorf("web --static-demo-terminal without --static-demo = %d %q", code, stderr)
	}
	flags, code = parseWebFlags([]string{"--static-dir", t.TempDir(), "--" + staticDemoFlag, "--" + staticDemoTerminalFlag, "terminal.json"})
	if code != 0 || flags.staticDemoTerminal != "terminal.json" {
		t.Errorf("web --static-demo --static-demo-terminal FILE = %d, staticDemoTerminal %q", code, flags.staticDemoTerminal)
	}
	for _, command := range cliCommandSpecs {
		for _, flag := range command.Flags {
			if flag.Name == staticDemoFlag || flag.Name == staticDemoSearchesFlag || flag.Name == staticDemoAppsFlag || flag.Name == staticDemoTerminalFlag {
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
