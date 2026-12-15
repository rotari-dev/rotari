package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"strings"
)

// agentGuideIntro holds the hand-written workflow rules. The command index
// that follows it is generated from cliCommandSpecs so it cannot drift from
// the CLI; each command's options are in its --help (writeCommandHelp).
//
//go:embed assets/agent_guide.md
var agentGuideIntro string

//go:embed assets/guide/short-jobs.md
var guideShortJobs string

// guideTopic is a workflow that `rotari guide TOPIC` prints on its own,
// because most agents do not need it.
type guideTopic struct {
	Name    string
	Summary string
	Text    string
}

// guideTopics are listed, in this order, in the guide.
var guideTopics = []guideTopic{
	{Name: "short-jobs", Summary: "when you reach the cluster only through short jobs, such as from a sandbox that submits Slurm jobs; start runs through a resident `rotari mcp --listen`", Text: guideShortJobs},
}

// cmdGuide prints the usage guide for coding agents, or one topic of it, as
// Markdown.
func cmdGuide(args []string) int {
	fs := flag.NewFlagSet("guide", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	fs.Usage = func() { fmt.Fprintln(os.Stderr, "usage: "+cliUsage("guide")) }
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	switch len(fs.Args()) {
	case 0:
		fmt.Print(agentGuide())
		return 0
	case 1:
		name := fs.Arg(0)
		for _, topic := range guideTopics {
			if topic.Name == name {
				fmt.Print(topic.Text)
				return 0
			}
		}
		names := make([]string, 0, len(guideTopics))
		for _, topic := range guideTopics {
			names = append(names, topic.Name)
		}
		printErrorf("unknown guide topic %q; topics: %s", name, strings.Join(names, ", "))
		return 1
	default:
		printError("usage: " + cliUsage("guide"))
		return 1
	}
}

func agentGuide() string {
	var builder strings.Builder
	builder.WriteString(strings.TrimRight(agentGuideIntro, "\n"))
	builder.WriteString("\n\n## Topics\n\n")
	builder.WriteString("Run `rotari guide TOPIC` when one applies:\n\n")
	for _, topic := range guideTopics {
		fmt.Fprintf(&builder, "- `%s`: %s\n", topic.Name, topic.Summary)
	}
	builder.WriteString("\n## Common options\n\n")
	builder.WriteString("Most commands accept these:\n\n")
	for _, flagSpec := range commonCLIFlags() {
		builder.WriteString("- " + agentGuideFlag(flagSpec) + "\n")
	}
	builder.WriteString("\n## Commands\n\n")
	builder.WriteString("Run `rotari COMMAND --help` for a command's usage and every option, with its default.\n\n")
	for _, command := range cliCommandSpecs {
		fmt.Fprintf(&builder, "- `%s`: %s\n", command.Name, command.Description)
	}
	return builder.String()
}

func agentGuideFlag(spec cliFlagSpec) string {
	name := "`--" + spec.Name
	if spec.ValueName != "" {
		name += " " + spec.ValueName
	}
	name += "`"
	if short := cliShortFlagNames[spec.Name]; short != "" {
		name += " (`-" + short + "`)"
	}
	return name + ": " + cliFlagDescription(spec)
}

func upperFirst(text string) string {
	if text == "" {
		return text
	}
	return strings.ToUpper(text[:1]) + text[1:]
}
