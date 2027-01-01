package mcp

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// CLIOption is one option of a rotari command, as the CLI defines it.
type CLIOption struct {
	// TakesValue is false for a boolean option.
	TakesValue bool
	// Repeated options may be given more than once.
	Repeated bool
}

// CLICommand is a rotari command's definition: its options and whether it
// takes positional arguments. The CLI's own definitions supply it (see
// Options.CLICommand), so the CLI-shaped tools pass only options the
// command has.
type CLICommand struct {
	Options    map[string]CLIOption
	Positional bool
	// Subcommands are the command's subcommands, such as stickies' list,
	// add, and append; empty for a command without them.
	Subcommands []string
}

// cliArguments builds one rotari command's argv for a CLI-shaped tool. Every
// option value is rendered as --name=value and every positional value
// follows "--", so a value that starts with "-" is never read as an option.
// An option the command does not define, or one used with the wrong shape,
// makes Build fail rather than pass something the CLI would read otherwise.
type cliArguments struct {
	command    string
	definition CLICommand
	subcommand string
	options    []string
	// leading are the positional values that Build places before "--".
	leading    []string
	positional []string
	err        error
}

func newCLIArguments(lookup func(string) (CLICommand, bool), command string) *cliArguments {
	arguments := &cliArguments{command: command}
	if lookup == nil {
		arguments.err = fmt.Errorf("this MCP server has no definition of rotari %s", command)
		return arguments
	}
	definition, ok := lookup(command)
	if !ok {
		arguments.err = fmt.Errorf("rotari has no command %q", command)
		return arguments
	}
	arguments.definition = definition
	return arguments
}

func (arguments *cliArguments) option(name string, takesValue, repeated bool) bool {
	if arguments.err != nil {
		return false
	}
	option, ok := arguments.definition.Options[name]
	switch {
	case !ok:
		arguments.err = fmt.Errorf("rotari %s has no option --%s", arguments.command, name)
	case option.TakesValue != takesValue && takesValue:
		arguments.err = fmt.Errorf("rotari %s option --%s takes no value", arguments.command, name)
	case option.TakesValue != takesValue:
		arguments.err = fmt.Errorf("rotari %s option --%s needs a value", arguments.command, name)
	case repeated && !option.Repeated:
		arguments.err = fmt.Errorf("rotari %s option --%s cannot be repeated", arguments.command, name)
	}
	return arguments.err == nil
}

// Value adds --name=value, or nothing when value is empty.
func (arguments *cliArguments) Value(name, value string) {
	if value == "" || !arguments.option(name, true, false) {
		return
	}
	arguments.options = append(arguments.options, "--"+name+"="+value)
}

// Given adds --name=value when value is given, even if it is empty.
func (arguments *cliArguments) Given(name string, value *string) {
	if value == nil || !arguments.option(name, true, false) {
		return
	}
	arguments.options = append(arguments.options, "--"+name+"="+*value)
}

// Values adds --name=value for each value.
func (arguments *cliArguments) Values(name string, values []string) {
	if len(values) == 0 {
		return
	}
	if len(values) > 1 && !arguments.option(name, true, true) {
		return
	}
	for _, value := range values {
		if !arguments.option(name, true, false) {
			return
		}
		arguments.options = append(arguments.options, "--"+name+"="+value)
	}
}

// Number adds --name=value, or nothing when value is 0.
func (arguments *cliArguments) Number(name string, value int) {
	if value == 0 {
		return
	}
	arguments.Value(name, strconv.Itoa(value))
}

// Flag adds the boolean option --name when set.
func (arguments *cliArguments) Flag(name string, set bool) {
	if !set || !arguments.option(name, false, false) {
		return
	}
	arguments.options = append(arguments.options, "--"+name)
}

// Subcommand sets the subcommand, which Build places first. Only a tool's
// own code names it, never a client's input; it must be one the command
// defines.
func (arguments *cliArguments) Subcommand(name string) {
	if arguments.err != nil {
		return
	}
	if !slices.Contains(arguments.definition.Subcommands, name) {
		arguments.err = fmt.Errorf("rotari %s has no subcommand %q", arguments.command, name)
		return
	}
	arguments.subcommand = name
}

// Positional adds positional values, which Build places after "--".
func (arguments *cliArguments) Positional(values ...string) {
	if len(values) == 0 || arguments.err != nil {
		return
	}
	if !arguments.definition.Positional {
		arguments.err = fmt.Errorf("rotari %s takes no positional arguments", arguments.command)
		return
	}
	arguments.positional = append(arguments.positional, values...)
}

// Command adds the words of a command, which Build places after "--", and the
// positional values that go before it. None of those is taken for an option: one
// that starts with "-" gets a space first, which a note's text is trimmed of.
func (arguments *cliArguments) Command(leading, command []string) {
	for _, value := range leading {
		if strings.HasPrefix(value, "-") {
			value = " " + value
		}
		arguments.leading = append(arguments.leading, value)
	}
	arguments.Positional(command...)
}

// Build returns the subcommand, if any, then the options, then "--" and the
// positional values, if any.
func (arguments *cliArguments) Build() ([]string, error) {
	if arguments.err != nil {
		return nil, arguments.err
	}
	if arguments.subcommand == "" && len(arguments.definition.Subcommands) > 0 {
		return nil, fmt.Errorf("rotari %s needs a subcommand", arguments.command)
	}
	var args []string
	if arguments.subcommand != "" {
		args = append(args, arguments.subcommand)
	}
	args = append(args, arguments.options...)
	args = append(args, arguments.leading...)
	if len(arguments.positional) > 0 {
		args = append(args, "--")
		args = append(args, arguments.positional...)
	}
	return args, nil
}

// Has reports whether the built options include the boolean option name.
func (arguments *cliArguments) Has(name string) bool {
	for _, option := range arguments.options {
		if option == "--"+name {
			return true
		}
	}
	return false
}
