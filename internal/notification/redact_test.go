package notification

import (
	"strings"
	"testing"
	"time"
)

// A redacted copy keeps every setting but the command's argv and the
// Webhook URL, and is recognized as one; a file that does not parse is not
// shown at all.
func TestRedactKeepsSettingsButNotSecrets(t *testing.T) {
	data := []byte("[webhook]\nurl = \"https://hooks.example.test/secret-token\"\nrun_success = false\n[command]\nargv = [\"notify\", \"--token\", \"s3cret\"]\ntimeout = \"2m\"\n")
	redacted, err := Redact(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"secret-token", "s3cret", "--token", "notify\""} {
		if strings.Contains(string(redacted), secret) {
			t.Fatalf("redacted copy keeps %q:\n%s", secret, redacted)
		}
	}
	settings, err := Parse(redacted)
	if err != nil {
		t.Fatal(err)
	}
	if !IsRedacted(settings) || settings.Webhook.RunSuccess || settings.Command.Timeout != 2*time.Minute {
		t.Fatalf("redacted settings = %+v", settings)
	}
	original, err := Parse(data)
	if err != nil || IsRedacted(original) {
		t.Fatalf("original counts as redacted: %v", err)
	}
	if _, err := Redact([]byte("[command\n")); err == nil {
		t.Fatal("an unparsable file was redacted")
	}
}

// A command's timeout is at most MaxCommandTimeout, and its argv holds no
// NUL, which no program can receive.
func TestCommandSettingsLimits(t *testing.T) {
	for _, test := range []struct {
		file, want string
	}{
		{"[command]\nargv = [\"true\"]\ntimeout = \"11m\"\n", "at most 10m0s"},
		{"[command]\nargv = [\"true\", \"a\\u0000b\"]\n", "NUL"},
	} {
		if _, err := Parse([]byte(test.file)); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("Parse(%q) = %v, want %q", test.file, err, test.want)
		}
	}
	if settings, err := Parse([]byte("[command]\nargv = [\"true\"]\ntimeout = \"10m\"\n")); err != nil || settings.Command.Timeout != MaxCommandTimeout {
		t.Fatalf("a timeout of exactly 10m: %+v, %v", settings.Command, err)
	}
}

// A Web save keeps the file's argv unless it asks to replace it, removes the
// section when the new argv is empty, and refuses section settings without a
// program.
func TestApplyCommandSave(t *testing.T) {
	current := Defaults().Command
	current.Argv = []string{"notify"}
	channel := current.ChannelSettings
	channel.JobFailure = true
	kept, err := ApplyCommandSave(current, CommandSave{Settings: &channel, Timeout: "1m"})
	if err != nil || len(kept.Argv) != 1 || kept.Argv[0] != "notify" || !kept.JobFailure || kept.Timeout != time.Minute {
		t.Fatalf("kept = %+v, %v", kept, err)
	}
	replaced, err := ApplyCommandSave(current, CommandSave{ChangeArgv: true, Argv: []string{"other"}})
	if err != nil || replaced.Argv[0] != "other" {
		t.Fatalf("replaced = %+v, %v", replaced, err)
	}
	removed, err := ApplyCommandSave(current, CommandSave{ChangeArgv: true})
	if err != nil || len(removed.Argv) != 0 {
		t.Fatalf("removed = %+v, %v", removed, err)
	}
	if _, err := ApplyCommandSave(current, CommandSave{Settings: &channel, Timeout: "1m", ChangeArgv: true}); err == nil {
		t.Fatal("section settings without a program were accepted")
	}
	if _, err := ApplyCommandSave(current, CommandSave{Settings: &channel, Timeout: "soon"}); err == nil {
		t.Fatal("an unparsable timeout was accepted")
	}
}
