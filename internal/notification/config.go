package notification

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/state"
)

const FileName = "notifications.toml"

// PrivateSnapshotName is the file in a run's directory that keeps the whole
// notifications.toml the run started with, readable only by its owner; the
// run's config snapshot keeps it redacted (Redact).
const PrivateSnapshotName = "notifications.private.toml"

// fieldOrder lists every field from most to least useful at a glance: what
// happened to which job first, then run context and details, and opaque IDs
// last. Defaults follow it, and the Web UI editor offers fields in this order.
var fieldOrder = []string{
	"project", "job_name", "job_status", "exit_code", "error", "written_overlaps", "missing_written",
	"diagnosis_name", "command", "started_at", "finished_at", "duration",
	"run_name", "run_status", "success_count", "failure_count", "total_count",
	"diagnosis_suggestion", "diagnosis_evidence", "diagnosis_status",
	"diagnosis_rules", "diagnosis_outdated", "stage", "tags", "array_task_id",
	"executor", "hosts", "working_directory",
	"run_id", "job_id", "attempt_id", "link",
}

var fields = func() map[string]bool {
	known := make(map[string]bool, len(fieldOrder))
	for _, name := range fieldOrder {
		known[name] = true
	}
	return known
}()

// AvailableFields returns every field in its default display order.
func AvailableFields() []string {
	return slices.Clone(fieldOrder)
}

type ChannelSettings struct {
	JobFailure bool     `json:"job_failure"`
	JobSuccess bool     `json:"job_success"`
	RunFailure bool     `json:"run_failure"`
	RunSuccess bool     `json:"run_success"`
	Fields     []string `json:"fields"`
	MaxJobs    int      `json:"max_jobs"`
}

type WebhookSettings struct {
	ChannelSettings
	URL    string `json:"url,omitempty"`
	WebURL string `json:"web_url,omitempty"`
	Format string `json:"format"`
}

// TerminalSettings say which commands run in the Web terminal's shells raise a desktop
// notification when they end out of sight: by how they ended and how long they ran.
type TerminalSettings struct {
	CommandFailure bool `json:"command_failure"`
	CommandSuccess bool `json:"command_success"`
	MinSeconds     int  `json:"min_seconds"`
}

// Notifies says whether a command that ended with exit (nil for none) after took is one
// to notify: a failure is a status other than 0, or none.
func (settings TerminalSettings) Notifies(exit *int, took time.Duration) bool {
	if took < time.Duration(settings.MinSeconds)*time.Second {
		return false
	}
	if exit != nil && *exit == 0 {
		return settings.CommandSuccess
	}
	return settings.CommandFailure
}

// CommandSettings name a local program that a run's coordinator runs with
// each batch of events the channel includes, the batch as JSON on stdin. No
// Argv means no command channel. Timeout bounds one run of the program.
type CommandSettings struct {
	ChannelSettings
	Argv    []string
	Timeout time.Duration
}

// DefaultCommandTimeout bounds a notification command when its timeout is
// not set.
const DefaultCommandTimeout = 5 * time.Minute

type Settings struct {
	Webhook  WebhookSettings  `json:"webhook"`
	Browser  ChannelSettings  `json:"browser"`
	Terminal TerminalSettings `json:"terminal"`
	// Command has no JSON form: the Web API carries its events, fields, and
	// timeout on their own and takes a new argv only when asked to replace
	// it, so its arguments, which may hold secrets, stay on the server.
	Command CommandSettings `json:"-"`
}

type Loaded struct {
	Settings Settings
	Path     string
}

type rawChannel struct {
	JobFailure *bool    `toml:"job_failure"`
	JobSuccess *bool    `toml:"job_success"`
	RunFailure *bool    `toml:"run_failure"`
	RunSuccess *bool    `toml:"run_success"`
	Fields     []string `toml:"fields"`
	MaxJobs    *int     `toml:"max_jobs"`
}

type rawWebhook struct {
	rawChannel
	URL    *string `toml:"url"`
	WebURL *string `toml:"web_url"`
	Format *string `toml:"format"`
}

type rawTerminal struct {
	CommandFailure *bool `toml:"command_failure"`
	CommandSuccess *bool `toml:"command_success"`
	MinSeconds     *int  `toml:"min_seconds"`
}

type rawCommand struct {
	rawChannel
	Argv    []string `toml:"argv"`
	Timeout *string  `toml:"timeout"`
}

type rawSettings struct {
	Webhook  rawWebhook  `toml:"webhook"`
	Browser  rawChannel  `toml:"browser"`
	Terminal rawTerminal `toml:"terminal"`
	Command  rawCommand  `toml:"command"`
}

func Defaults() Settings {
	return Settings{
		Webhook: WebhookSettings{
			ChannelSettings: ChannelSettings{
				JobFailure: true, RunFailure: true, RunSuccess: true, MaxJobs: 20,
				Fields: []string{"project", "job_name", "job_status", "exit_code", "written_overlaps", "missing_written", "diagnosis_name", "command", "started_at", "run_name", "run_status", "success_count", "failure_count", "run_id", "attempt_id", "link"},
			},
			Format: "json",
		},
		Browser: ChannelSettings{
			JobFailure: true, RunFailure: true, RunSuccess: true, MaxJobs: 10,
			Fields: []string{"project", "job_name", "job_status", "exit_code", "written_overlaps", "missing_written", "diagnosis_name", "command", "started_at", "run_name", "run_status", "run_id", "attempt_id", "link"},
		},
		Terminal: TerminalSettings{CommandFailure: true, CommandSuccess: true, MinSeconds: 30},
		Command: CommandSettings{
			ChannelSettings: ChannelSettings{
				RunFailure: true, RunSuccess: true, MaxJobs: 20,
				Fields: []string{"project", "job_name", "job_status", "exit_code", "written_overlaps", "missing_written", "diagnosis_name", "command", "started_at", "finished_at", "duration", "run_name", "run_status", "success_count", "failure_count", "total_count", "run_id", "job_id", "attempt_id", "link"},
			},
			Timeout: DefaultCommandTimeout,
		},
	}
}

func Parse(data []byte) (Settings, error) {
	var raw rawSettings
	metadata, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&raw)
	if err != nil {
		return Settings{}, err
	}
	if undecoded := metadata.Undecoded(); len(undecoded) > 0 {
		return Settings{}, fmt.Errorf("unknown notification setting %q", undecoded[0].String())
	}
	settings := Defaults()
	applyChannel(&settings.Webhook.ChannelSettings, raw.Webhook.rawChannel)
	applyChannel(&settings.Browser, raw.Browser)
	if raw.Webhook.URL != nil {
		settings.Webhook.URL = *raw.Webhook.URL
	}
	if raw.Webhook.WebURL != nil {
		settings.Webhook.WebURL = *raw.Webhook.WebURL
	}
	if raw.Webhook.Format != nil {
		settings.Webhook.Format = *raw.Webhook.Format
	}
	if raw.Terminal.CommandFailure != nil {
		settings.Terminal.CommandFailure = *raw.Terminal.CommandFailure
	}
	if raw.Terminal.CommandSuccess != nil {
		settings.Terminal.CommandSuccess = *raw.Terminal.CommandSuccess
	}
	if raw.Terminal.MinSeconds != nil {
		settings.Terminal.MinSeconds = *raw.Terminal.MinSeconds
	}
	if metadata.IsDefined("command") {
		// A [command] table without argv would silently run nothing.
		if len(raw.Command.Argv) == 0 {
			return Settings{}, errors.New("command argv must name the program to run")
		}
		applyChannel(&settings.Command.ChannelSettings, raw.Command.rawChannel)
		settings.Command.Argv = raw.Command.Argv
		if raw.Command.Timeout != nil {
			timeout, err := time.ParseDuration(*raw.Command.Timeout)
			if err != nil {
				return Settings{}, fmt.Errorf("command timeout: %w", err)
			}
			settings.Command.Timeout = timeout
		}
	}
	if err := validate(settings); err != nil {
		return Settings{}, err
	}
	return settings, nil
}

// Load reads the first notifications.toml of the project, the basedir, and the global
// config directory. With no basedir, as for a Web terminal shell of no project, only the
// global one.
func Load(baseDir, projectName string) (Loaded, error) {
	paths := make([]string, 0, 3)
	if baseDir == "" {
		projectName = ""
	}
	if projectName != "" {
		projectDir, err := state.SafeJoin(filepath.Join(baseDir, "projects"), projectName)
		if err != nil {
			return Loaded{}, err
		}
		paths = append(paths, filepath.Join(projectDir, FileName))
	}
	if baseDir != "" {
		paths = append(paths, filepath.Join(baseDir, FileName))
	}
	configHome, err := config.HomeDir()
	if err != nil {
		return Loaded{}, err
	}
	paths = append(paths, filepath.Join(configHome, FileName))
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return Loaded{}, err
		}
		settings, err := Parse(data)
		if err != nil {
			return Loaded{}, fmt.Errorf("parse %s: %w", path, err)
		}
		return Loaded{Settings: settings, Path: path}, nil
	}
	return Loaded{Settings: Defaults()}, nil
}

func applyChannel(settings *ChannelSettings, raw rawChannel) {
	if raw.JobFailure != nil {
		settings.JobFailure = *raw.JobFailure
	}
	if raw.JobSuccess != nil {
		settings.JobSuccess = *raw.JobSuccess
	}
	if raw.RunFailure != nil {
		settings.RunFailure = *raw.RunFailure
	}
	if raw.RunSuccess != nil {
		settings.RunSuccess = *raw.RunSuccess
	}
	if raw.Fields != nil {
		settings.Fields = raw.Fields
	}
	if raw.MaxJobs != nil {
		settings.MaxJobs = *raw.MaxJobs
	}
}

func validate(settings Settings) error {
	if settings.Webhook.Format != "json" && settings.Webhook.Format != "slack" && settings.Webhook.Format != "teams" && settings.Webhook.Format != "discord" {
		return fmt.Errorf("invalid webhook format %q", settings.Webhook.Format)
	}
	if settings.Webhook.WebURL != "" {
		parsed, err := url.Parse(settings.Webhook.WebURL)
		if err != nil || !parsed.IsAbs() || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return fmt.Errorf("webhook web_url must be an absolute HTTP or HTTPS URL without credentials, query, or fragment")
		}
	}
	if settings.Terminal.MinSeconds < 0 {
		return fmt.Errorf("terminal min_seconds must not be negative")
	}
	for name, channel := range map[string]ChannelSettings{"webhook": settings.Webhook.ChannelSettings, "browser": settings.Browser} {
		if err := validateChannel(name, channel); err != nil {
			return err
		}
	}
	if len(settings.Command.Argv) > 0 {
		if settings.Command.Argv[0] == "" {
			return errors.New("command argv must start with the program to run")
		}
		for _, arg := range settings.Command.Argv {
			if strings.ContainsRune(arg, 0) {
				return errors.New("command argv must not contain NUL characters")
			}
		}
		if settings.Command.Timeout <= 0 {
			return errors.New("command timeout must be positive")
		}
		if settings.Command.Timeout > MaxCommandTimeout {
			return fmt.Errorf("command timeout must be at most %s", MaxCommandTimeout)
		}
		if err := validateChannel("command", settings.Command.ChannelSettings); err != nil {
			return err
		}
	}
	return nil
}

func validateChannel(name string, channel ChannelSettings) error {
	if channel.MaxJobs < 1 {
		return fmt.Errorf("%s max_jobs must be positive", name)
	}
	seen := make(map[string]bool)
	for _, field := range channel.Fields {
		if !fields[field] {
			return fmt.Errorf("unknown %s field %q", name, field)
		}
		if seen[field] {
			return fmt.Errorf("duplicate %s field %q", name, field)
		}
		seen[field] = true
	}
	return nil
}

func Validate(settings Settings) error {
	return validate(settings)
}

func Marshal(settings Settings) ([]byte, error) {
	if err := validate(settings); err != nil {
		return nil, err
	}
	var output strings.Builder
	writeChannel := func(channel ChannelSettings) {
		fmt.Fprintf(&output, "job_failure = %t\njob_success = %t\nrun_failure = %t\nrun_success = %t\n", channel.JobFailure, channel.JobSuccess, channel.RunFailure, channel.RunSuccess)
		output.WriteString("fields = [")
		for index, field := range channel.Fields {
			if index > 0 {
				output.WriteString(", ")
			}
			output.WriteString(strconv.Quote(field))
		}
		fmt.Fprintf(&output, "]\nmax_jobs = %d\n", channel.MaxJobs)
	}
	output.WriteString("[webhook]\nurl = ")
	output.WriteString(strconv.Quote(settings.Webhook.URL))
	output.WriteString("\nformat = ")
	output.WriteString(strconv.Quote(settings.Webhook.Format))
	output.WriteString("\nweb_url = ")
	output.WriteString(strconv.Quote(settings.Webhook.WebURL))
	output.WriteByte('\n')
	writeChannel(settings.Webhook.ChannelSettings)
	output.WriteString("\n[browser]\n")
	writeChannel(settings.Browser)
	fmt.Fprintf(&output, "\n[terminal]\ncommand_failure = %t\ncommand_success = %t\nmin_seconds = %d\n", settings.Terminal.CommandFailure, settings.Terminal.CommandSuccess, settings.Terminal.MinSeconds)
	if len(settings.Command.Argv) == 0 {
		output.WriteString(commandTemplate)
		return []byte(output.String()), nil
	}
	output.WriteString("\n[command]\nargv = [")
	for index, arg := range settings.Command.Argv {
		if index > 0 {
			output.WriteString(", ")
		}
		output.WriteString(tomlString(arg))
	}
	fmt.Fprintf(&output, "]\ntimeout = %s\n", tomlString(settings.Command.Timeout.String()))
	writeChannel(settings.Command.ChannelSettings)
	return []byte(output.String()), nil
}

// commandTemplate is the [command] section written when none is set: a
// commented example, since a command runs a program for every run.
const commandTemplate = `
# A local program the run's coordinator runs when a run ends, on its host,
# in the directory run was started in. It reads the events as JSON on stdin;
# ROTARI_EVENT, ROTARI_PROJECT, ROTARI_RUN_ID, ROTARI_RUN_STATUS, and
# ROTARI_EXIT_CODE are set. Its output goes to notify-command.log in the
# run's directory. The Web UI's Notification config can also set it.
# [command]
# argv = ["sh", "-c", "echo \"$ROTARI_RUN_ID $ROTARI_RUN_STATUS\" >> ~/rotari-ended.txt"]
# timeout = "5m"
# job_failure = false
# job_success = false
# run_failure = true
# run_success = true
`

// tomlString quotes text as a TOML basic string. strconv.Quote is not
// enough: TOML has no \a, \v, or \x escapes.
func tomlString(text string) string {
	var builder strings.Builder
	builder.WriteByte('"')
	for _, r := range text {
		switch {
		case r == '"' || r == '\\':
			builder.WriteByte('\\')
			builder.WriteRune(r)
		case r < 0x20 || r == 0x7f:
			fmt.Fprintf(&builder, "\\u%04X", r)
		default:
			builder.WriteRune(r)
		}
	}
	builder.WriteByte('"')
	return builder.String()
}

func Template() []byte {
	data, _ := Marshal(Defaults())
	return data
}

// MaxCommandTimeout bounds a notification command's timeout: a reader that
// finds a stopped run starts the command apart from itself, and nothing may
// keep it running for longer.
const MaxCommandTimeout = 10 * time.Minute

// RedactedValue replaces the secrets of a notifications.toml in what others
// can read: the command's argv and the Webhook URL.
const RedactedValue = "<redacted>"

// Redact returns data, a notifications.toml, with the command's argv and the
// Webhook URL replaced by RedactedValue, in the canonical form Marshal
// writes. Its other settings stay readable. A file that does not parse is an
// error: its content is not shown, since it may hold secrets.
func Redact(data []byte) ([]byte, error) {
	settings, err := Parse(data)
	if err != nil {
		return nil, err
	}
	return Marshal(Redacted(settings))
}

// Redacted returns settings without their secrets (Redact).
func Redacted(settings Settings) Settings {
	if settings.Webhook.URL != "" {
		settings.Webhook.URL = RedactedValue
	}
	if len(settings.Command.Argv) > 0 {
		settings.Command.Argv = []string{RedactedValue}
	}
	return settings
}

// IsRedacted reports whether settings are a redacted copy, which cannot run
// a command or send a Webhook.
func IsRedacted(settings Settings) bool {
	return settings.Webhook.URL == RedactedValue || slices.Equal(settings.Command.Argv, []string{RedactedValue})
}

// CommandSave is a change to the [command] section that the Web UI asks
// for: it never carries the current argv, which is never sent to a browser.
type CommandSave struct {
	// Settings, when set, replace the section's events, fields, and timeout
	// (a Go duration); without them a save keeps the file's.
	Settings *ChannelSettings
	Timeout  string
	// Argv replaces the program the section runs when ChangeArgv is set;
	// an empty one removes the section.
	Argv       []string
	ChangeArgv bool
}

// ApplyCommandSave returns the [command] section that saving change over
// current, the file's section, leaves: the file's argv unless change
// replaces it, and an error for section settings without a program, which
// would be dropped.
func ApplyCommandSave(current CommandSettings, change CommandSave) (CommandSettings, error) {
	command := current
	if change.Settings != nil {
		timeout, err := time.ParseDuration(change.Timeout)
		if err != nil {
			return CommandSettings{}, fmt.Errorf("command timeout: %w", err)
		}
		command.ChannelSettings = *change.Settings
		command.Timeout = timeout
	}
	if change.ChangeArgv {
		command.Argv = change.Argv
	}
	if change.Settings != nil && len(command.Argv) == 0 {
		// A file without argv keeps no [command] settings: refuse rather than drop them.
		return CommandSettings{}, fmt.Errorf("command settings need a command to run: set command_argv")
	}
	return command, nil
}
