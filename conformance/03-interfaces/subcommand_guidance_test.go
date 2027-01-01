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
		{args: []string{"notes", "--json"}, want: []string{"unknown notes command: --json", "available commands: list, show, add, update, append, remove", "rotari notes list --json"}},
		{args: []string{"stickies", "--json"}, want: []string{"unknown stickies command: --json", "available commands: list, show, add, update, append, remove", "rotari stickies list --json"}},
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

// An unknown option names the command's options it most likely meant,
// in every command, including add and change, which read only the options
// before the job command, and in a --json error.
func TestUnknownOptionsNameTheOptionMeant(t *testing.T) {
	covers(t, "CLI-52")
	e := support.NewEnv(t)
	for _, test := range []struct {
		args []string
		code int
		want string
	}{
		{args: []string{"status", "--project", "p"}, code: 1, want: "unknown option --project; did you mean --project-name (-p)?"},
		{args: []string{"add", "--project", "p", "echo"}, code: 1, want: "unknown option --project; did you mean --project-name (-p)?"},
		{args: []string{"change", "--project", "p", "--job-name", "a"}, code: 1, want: "unknown option --project; did you mean --project-name (-p)?"},
		{args: []string{"show", "--job", "a"}, code: 1, want: "unknown option --job; did you mean --job-id (-j) or --job-name?"},
		{args: []string{"run", "--exectuor", "local"}, code: 1, want: "unknown option --exectuor; did you mean --executor (-e)?"},
		{args: []string{"retry", "--bogus"}, code: 1, want: "unknown option --bogus\n"},
	} {
		result := e.Rotari(test.args...)
		command := strings.Join(test.args, " ")
		if result.Code != test.code || !strings.Contains(result.Stderr, test.want) {
			t.Errorf("rotari %s = exit %d, stderr:\n%s\nwant exit %d and %q", command, result.Code, result.Stderr, test.code, test.want)
		}
		if help := "Run 'rotari " + test.args[0] + " --help' to list its options."; !strings.Contains(result.Stderr, help) {
			t.Errorf("rotari %s stderr lacks %q:\n%s", command, help, result.Stderr)
		}
	}
	result := e.Rotari("add", "--json", "--project", "p", "echo")
	if result.Code != 2 || !strings.Contains(result.Stdout, `"message":"unknown option --project; did you mean --project-name (-p)?"`) {
		t.Errorf("add --json --project = exit %d, stdout:\n%s", result.Code, result.Stdout)
	}
}
