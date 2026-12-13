package interfaces

import (
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestCommandGroupsGuideMistypedSubcommands(t *testing.T) {
	covers(t, "CLI-33")
	e := support.NewEnv(t)
	for _, test := range []struct {
		args []string
		want []string
	}{
		{args: []string{"stickies", "--json"}, want: []string{"unknown stickies command: --json", "available commands: list, add, append", "rotari stickies list --json"}},
		{args: []string{"server", "--json"}, want: []string{"unknown server command: --json", "available commands: status, list, shutdown"}},
		// An unknown command is reported before its options are read, so
		// asking it for help, or giving it any option, does not crash.
		{args: []string{"list", "--help"}, want: []string{"unknown subcommand: list", "available subcommands: "}},
		{args: []string{"results", "-h"}, want: []string{"unknown subcommand: results", "available subcommands: "}},
		{args: []string{"sweep", "--json", "x"}, want: []string{"unknown subcommand: sweep", "available subcommands: "}},
		{args: []string{"shw", "--help"}, want: []string{"unknown subcommand: shw; did you mean show?", "usage: rotari show"}},
	} {
		result := e.Rotari(test.args...)
		if strings.Contains(result.Stderr, "panic") {
			t.Errorf("rotari %s panicked:\n%s", strings.Join(test.args, " "), result.Stderr)
		}
		if result.Code != 1 {
			t.Errorf("rotari %s exit = %d, want 1", strings.Join(test.args, " "), result.Code)
		}
		for _, want := range test.want {
			if !strings.Contains(result.Stderr, want) {
				t.Errorf("rotari %s stderr lacks %q:\n%s", strings.Join(test.args, " "), want, result.Stderr)
			}
		}
	}
}
