package main

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/config"
)

// webTrustedOptions let other people reach this host, so rotari web reads
// them only from the command line, the environment, and trusted configs: the
// global config and a file named with --config, when no other user can
// change them. terminal-job-ports is one because it lets the Web UI connect to
// other hosts. A config in the working directory, the basedir, or a project
// can be written by someone else, or arrive with a cloned repository; its
// values for them are ignored, with a warning, as are those of a global or
// --config file another user could change.
var webTrustedOptions = []string{"allow-exec", "allow-terminal", "allowed-host", "terminal-job-ports"}

// webExposedOptions are read like webTrustedOptions by a live server that
// accepts job control, the terminal, or launchers, and from every config
// otherwise.
var webExposedOptions = []string{"auth-token", "host"}

// webAcceptsControl reports whether rotari web with these options serves a
// live server that changes state on request: job control, launchers, or the
// terminal. Its host and token are then webExposedOptions read the trusted
// way, since whoever chooses the token chooses who controls it.
func webAcceptsControl(allowControl bool, staticDir string, allowExec, allowTerminal bool) bool {
	return allowControl && staticDir == "" || allowExec || allowTerminal
}

// trustedConfigScope reports whether a config file of scope may set
// webTrustedOptions, if no other user can change it.
func trustedConfigScope(scope string) bool {
	return scope == "global" || scope == "explicit"
}

// trustedConfigLayer reports whether layer may set webTrustedOptions: a
// file of a trusted scope that no other user can change.
func trustedConfigLayer(layer config.Loaded) bool {
	return len(layer.Sources) > 0 && trustedConfigScope(layer.Sources[0].Scope) && layer.Private
}

// configSetting is a value found in one config file.
type configSetting struct {
	value  any
	source config.Source
	found  bool
	// trusted says that the file may set webTrustedOptions; notPrivate is
	// why another user could change it.
	trusted    bool
	notPrivate error
}

// configSettingFrom is value as found in layer.
func configSettingFrom(layer config.Loaded, value any) configSetting {
	return configSetting{value: value, source: layer.Sources[0], found: true, trusted: trustedConfigLayer(layer), notPrivate: layer.NotPrivate}
}

func (setting configSetting) where() string {
	return fmt.Sprintf("%s config %s", setting.source.Scope, setting.source.Path)
}

// configSettingIn returns the value configValue would give for command's
// option name had only layers been read, and the file it is in: the
// command's section of any layer first, then the top level, the highest
// scope winning in each. A run limit's [concurrency.run] key counts as the
// command's section.
func configSettingIn(layers []config.Loaded, command, name string) configSetting {
	key, alias := runLimitKey(command, name)
	for _, inSection := range []bool{true, false} {
		for index := len(layers) - 1; index >= 0; index-- {
			values := layers[index].Values
			if inSection && alias && len(layers[index].Sources) > 0 {
				if value, ok := runLimitIn(values, key); ok {
					return configSettingFrom(layers[index], value)
				}
			}
			if inSection {
				section, ok := values[command].(map[string]any)
				if !ok {
					continue
				}
				values = section
			}
			if value, ok := values[name]; ok && value != nil && len(layers[index].Sources) > 0 && (inSection || !isConfigCommandSection(name, value)) {
				return configSettingFrom(layers[index], value)
			}
		}
	}
	return configSetting{}
}

// webConfigSetting returns the config value of a rotari web option. With
// trustedOnly it reads only trusted configs, and also returns the local
// config's value it left out, if that value would otherwise have applied.
func webConfigSetting(name string, trustedOnly bool) (setting, ignored configSetting) {
	all := configSettingIn(cliConfigLayers, "web", name)
	if !trustedOnly || !all.found || all.trusted {
		return all, configSetting{}
	}
	var trusted []config.Loaded
	for _, layer := range cliConfigLayers {
		if trustedConfigLayer(layer) {
			trusted = append(trusted, layer)
		}
	}
	return configSettingIn(trusted, "web", name), all
}

// webOptionConfigured reports whether the environment or a config that may
// set it supplies a rotari web option, for --static-dir's check (WEB-3).
func webOptionConfigured(name string) bool {
	if isWebTrustedOption(name) {
		_, configured := webEnvironmentOrConfig(name, true)
		if configured.set && (name == "allow-exec" || name == "allow-terminal" || name == "terminal-job-ports") {
			// Turned off, as a static export is anyway, it does not conflict.
			on, err := configured.boolean(name)
			return on || err != nil
		}
		return configured.set
	}
	if envName := cliCommandEnvironmentVariable("web", name); envName != "" {
		if _, ok := os.LookupEnv(envName); ok {
			return true
		}
	}
	_, ok := configValue(name)
	return ok
}

func isWebTrustedOption(name string) bool {
	for _, trusted := range webTrustedOptions {
		if name == trusted {
			return true
		}
	}
	return false
}

// webEnvironmentOrConfig returns the environment's value of a rotari web
// option, or else the config's, and a local config's value left out under
// trustedOnly. An empty variable counts as unset.
func webEnvironmentOrConfig(name string, trustedOnly bool) (ignored configSetting, value configuredValue) {
	envName := cliCommandEnvironmentVariable("web", name)
	if raw, ok := os.LookupEnv(envName); ok && raw != "" {
		return configSetting{}, configuredValue{raw: raw, from: envName, set: true}
	}
	setting, ignored := webConfigSetting(name, trustedOnly)
	if !setting.found {
		return ignored, configuredValue{}
	}
	return ignored, configuredValue{raw: setting.value, from: setting.where(), set: true}
}

// webConfigured holds the defaults of the terminal and launch options from the
// environment and config, before the command line.
type webConfigured struct {
	allowExec, allowTerminal bool
	allowedHosts             []string
	idleLimit                time.Duration
	shellLimit, groupLimit   int
	replaySize, shell        string
	integration, jobPorts    bool
	// from says where each option not left at its built-in default came from.
	from map[string]string
	// ignored are local config values left out of webTrustedOptions.
	ignored map[string]configSetting
}

// readWebConfigured reads the terminal and launch options of rotari web from
// the environment and config. A value that does not parse is a problem of fs
// naming where it came from, even where the environment or the command line
// replaces it.
func readWebConfigured(fs *flag.FlagSet) webConfigured {
	configured := webConfigured{
		idleLimit: webTerminalIdleLimit, shellLimit: webTerminalShellLimit, groupLimit: webTerminalGroupLimit,
		replaySize: webTerminalRingSize, integration: true, jobPorts: true, from: map[string]string{}, ignored: map[string]configSetting{},
	}
	read := func(name string, apply func(configuredValue) error) {
		setting, ignored := webConfigSetting(name, isWebTrustedOption(name))
		if ignored.found && localTurnsOff(name, ignored) {
			// Turning the terminal or launching off only narrows the server,
			// so a local config may (WEB-36).
			setting, ignored = ignored, configSetting{}
		}
		environment := configuredFromEnvironment(cliCommandEnvironmentVariable("web", name))
		if ignored.found && !environment.set {
			configured.ignored[name] = ignored
		}
		values := []configuredValue{environment}
		if setting.found {
			values = []configuredValue{{raw: setting.value, from: setting.where(), set: true}, environment}
		}
		for _, value := range values {
			if !value.set {
				continue
			}
			if err := apply(value); err != nil {
				addConfiguredProblem(fs, err)
				continue
			}
			configured.from[name] = value.from
		}
	}
	read("allow-exec", func(value configuredValue) (err error) {
		configured.allowExec, err = value.boolean("allow-exec")
		return err
	})
	read("allow-terminal", func(value configuredValue) (err error) {
		configured.allowTerminal, err = value.boolean("allow-terminal")
		return err
	})
	read("allowed-host", func(value configuredValue) error {
		hosts, err := value.texts("allowed-host")
		if err != nil {
			return err
		}
		for _, host := range hosts {
			if !validAllowedHost(host) {
				return value.invalid("allowed-host", fmt.Errorf("%q must be a host name or IP address without a port", host))
			}
		}
		configured.allowedHosts = hosts
		return nil
	})
	read("terminal-idle-timeout", func(value configuredValue) (err error) {
		configured.idleLimit, err = value.duration("terminal-idle-timeout")
		return err
	})
	read("terminal-max-shells", func(value configuredValue) (err error) {
		configured.shellLimit, err = value.integer("terminal-max-shells")
		return err
	})
	read("terminal-max-shells-per-project", func(value configuredValue) (err error) {
		configured.groupLimit, err = value.integer("terminal-max-shells-per-project")
		return err
	})
	read("terminal-replay-size", func(value configuredValue) (err error) {
		configured.replaySize, err = value.text("terminal-replay-size")
		return err
	})
	read("terminal-shell", func(value configuredValue) (err error) {
		configured.shell, err = value.text("terminal-shell")
		return err
	})
	read("terminal-shell-integration", func(value configuredValue) (err error) {
		configured.integration, err = value.boolean("terminal-shell-integration")
		return err
	})
	read("terminal-job-ports", func(value configuredValue) (err error) {
		configured.jobPorts, err = value.boolean("terminal-job-ports")
		return err
	})
	return configured
}

// webFlagUsage is the help text of a rotari web option.
func webFlagUsage(name string) string {
	return cliFlagDescriptionFor("web", cliCommandFlag("web", name))
}

// warnIgnoredWebConfig says that a local config's value of a rotari web
// option was left out, unless the command line replaced it anyway.
func warnIgnoredWebConfig(fs *flag.FlagSet, name string, ignored configSetting, exposed bool) {
	if !ignored.found || cliOptionSet(fs, name) {
		return
	}
	setting := name
	if name != "auth-token" {
		setting += " = " + configValueText(ignored.value)
	}
	when := ""
	if exposed {
		when = "with job control on, "
	}
	where := ignored.where()
	if ignored.notPrivate != nil && trustedConfigScope(ignored.source.Scope) {
		where += fmt.Sprintf(", which another user could change (%v)", ignored.notPrivate)
	}
	printWarningf("WARNING: ignoring %s in %s; %srotari web reads it only from the command line, %s, the global config, or --config FILE, when no other user can change them",
		setting, where, when, cliCommandEnvironmentVariable("web", name))
}

// trustedWebExposedValue returns host or auth-token for a server that
// webAcceptsControl: the command line's or environment's value as
// parsed, or else a trusted config's, or else builtin. A local config's value
// is ignored with a warning.
func trustedWebExposedValue(fs *flag.FlagSet, name, parsed, builtin string) string {
	if cliOptionSet(fs, name) {
		return parsed
	}
	if _, ok := os.LookupEnv(cliCommandEnvironmentVariable("web", name)); ok {
		return parsed
	}
	setting, ignored := webConfigSetting(name, true)
	warnIgnoredWebConfig(fs, name, ignored, true)
	if !setting.found {
		return builtin
	}
	if text, ok := setting.value.(string); ok {
		return text
	}
	return fmt.Sprint(setting.value)
}

// webDefaultOnSince is the release from which allow-exec and allow-terminal
// are on by default, as job control is.
const webDefaultOnSince = "v0.1.37"

// onUnlessSet is the default of the boolean option name: value when the
// environment or a config sets it, and otherwise on.
func (configured webConfigured) onUnlessSet(name string, value bool) bool {
	if _, set := configured.from[name]; set {
		return value
	}
	return true
}

// applyWebDefaultOn settles the options, by name, that onUnlessSet turned on
// by default and nothing set: they stay on where applicable, a live server
// with job control, and are turned off elsewhere, where they cannot apply. It
// returns the names left on by default, in order.
func applyWebDefaultOn(fs *flag.FlagSet, configured webConfigured, applicable bool, options map[string]*bool) []string {
	var defaulted []string
	for _, name := range []string{"allow-exec", "allow-terminal"} {
		value, ok := options[name]
		if !ok || cliOptionSet(fs, name) {
			continue
		}
		if _, set := configured.from[name]; set {
			continue
		}
		if applicable {
			defaulted = append(defaulted, name)
		} else {
			*value = false
		}
	}
	return defaulted
}

// webDefaultOffHint tells how to turn option name off when it is on only by
// default, for an error that keeps the server from starting.
func webDefaultOffHint(flags webCommandFlags, name string) string {
	if !slices.Contains(flags.defaultedOn, name) {
		return ""
	}
	return fmt.Sprintf(" (--%s is on by default since rotari %s; pass --%s=false to start without it)", name, webDefaultOnSince, name)
}

// printWebDefaultOnNote says that the options on only by default became so in
// webDefaultOnSince, and how to turn them off, and ends with a blank line.
func printWebDefaultOnNote(flags webCommandFlags) {
	if len(flags.defaultedOn) == 0 {
		return
	}
	what := map[string]string{"allow-exec": "command launching (--allow-exec)", "allow-terminal": "the Web terminal (--allow-terminal)"}
	var on, off []string
	for _, name := range flags.defaultedOn {
		on = append(on, what[name])
		off = append(off, "--"+name+"=false")
	}
	verb, pronoun := "is", "it"
	if len(on) > 1 {
		verb, pronoun = "are", "them"
	}
	fmt.Fprintf(os.Stderr, "Note: since rotari %s, %s %s on by default.\nTo turn %s off, pass %s, or set %s false in the environment or the global config.\n\n",
		webDefaultOnSince, strings.Join(on, " and "), verb, pronoun, strings.Join(off, " "), pronoun)
}

// webNoAuthHint says how to serve flags' server without a token: read-only,
// with --allow-control=false, which turns off the options on only by
// default, and the explicitly enabled ones turned off as well.
func webNoAuthHint(flags webCommandFlags) string {
	off := []string{"--allow-control=false"}
	for _, option := range []struct {
		name string
		on   bool
	}{{"allow-exec", flags.allowExec}, {"allow-terminal", flags.allowTerminal}} {
		if option.on && !slices.Contains(flags.defaultedOn, option.name) {
			off = append(off, "--"+option.name+"=false")
		}
	}
	hint := "To serve without authentication, read-only, pass " + strings.Join(off, " ")
	if len(flags.defaultedOn) > 0 {
		var names []string
		for _, name := range flags.defaultedOn {
			names = append(names, "--"+name)
		}
		hint += ", which turns off " + strings.Join(names, " and ") + ", on by default, too"
	}
	return hint + "."
}

// localTurnsOff reports whether setting, from a config webTrustedOptions
// leave out, turns allow-exec, allow-terminal, or terminal-job-ports off, which
// any config may.
func localTurnsOff(name string, setting configSetting) bool {
	if name != "allow-exec" && name != "allow-terminal" && name != "terminal-job-ports" {
		return false
	}
	on, err := (configuredValue{raw: setting.value, from: setting.where(), set: true}).boolean(name)
	return err == nil && !on
}
