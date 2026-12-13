package notification

import (
	"strings"
	"testing"
	"time"
)

func TestTemplateCarriesACommentedCommandAndParses(t *testing.T) {
	template := string(Template())
	if !strings.Contains(template, "\n# [command]\n# argv = [") {
		t.Fatalf("template lacks the commented command section:\n%s", template)
	}
	settings, err := Parse(Template())
	if err != nil || len(settings.Command.Argv) != 0 {
		t.Fatalf("Parse(Template()) = %+v, %v; want no command", settings.Command, err)
	}
}

func TestCommandSettingsRoundTrip(t *testing.T) {
	settings := Defaults()
	settings.Command.Argv = []string{"sh", "-c", "echo \"a\\b\"\a\n", "é"}
	settings.Command.Timeout = 90 * time.Second
	settings.Command.JobFailure = true
	data, err := Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse(Marshal()) = %v:\n%s", err, data)
	}
	if strings.Join(parsed.Command.Argv, "|") != strings.Join(settings.Command.Argv, "|") || parsed.Command.Timeout != settings.Command.Timeout || !parsed.Command.JobFailure || !parsed.Command.RunSuccess {
		t.Fatalf("round trip = %+v, want %+v", parsed.Command, settings.Command)
	}
}

func TestCommandSettingsRejectMistakes(t *testing.T) {
	for _, test := range []struct{ toml, want string }{
		{"[command]\nrun_success = false\n", "command argv must name the program"},
		{"[command]\nargv = []\n", "command argv must name the program"},
		{"[command]\nargv = [\"\"]\n", "must start with the program"},
		{"[command]\nargv = [\"x\"]\ntimeout = \"0s\"\n", "timeout must be positive"},
		{"[command]\nargv = [\"x\"]\ntimeout = \"soon\"\n", "command timeout"},
		{"[command]\nargv = [\"x\"]\nfields = [\"nope\"]\n", "unknown command field"},
		{"[command]\nargv = [\"x\"]\nshell = true\n", "unknown notification setting"},
	} {
		if _, err := Parse([]byte(test.toml)); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("Parse(%q) error = %v, want %q", test.toml, err, test.want)
		}
	}
}
