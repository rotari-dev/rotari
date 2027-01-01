package main

import (
	_ "embed"
	"flag"
	"fmt"
	"os"
	"strings"
)

// agentGuideIntro holds the guide's hand-written opening paragraph and its
// core: the rules every session needs and the typical loop. agentGuide puts
// the topic index between them. The command index that follows is generated
// from cliCommandSpecs so it cannot drift from the CLI; each command's
// options are in its --help (writeCommandHelp).
//
//go:embed assets/agent_guide.md
var agentGuideIntro string

var (
	//go:embed assets/guide/setup.md
	guideSetup string
	//go:embed assets/guide/waiting.md
	guideWaiting string
	//go:embed assets/guide/failures.md
	guideFailures string
	//go:embed assets/guide/experiment-design.md
	guideExperimentDesign string
	//go:embed assets/guide/reporting.md
	guideReporting string
	//go:embed assets/guide/manifests.md
	guideManifests string
	//go:embed assets/guide/notifications.md
	guideNotifications string
	//go:embed assets/guide/short-jobs.md
	guideShortJobs string
)

// guideTopic is a workflow that `rotari guide TOPIC` prints on its own,
// because most sessions do not reach it. Its Summary starts with the
// situation in which to read it, so an agent can match the index line
// against what it is doing. Rules whose omission causes harm stay in the
// guide's core even when a topic explains them.
type guideTopic struct {
	Name    string
	Summary string
	Text    string
}

// guideTopics are listed, in this order, in the guide's index. Keep the
// index short: an agent reads a topic only if its line makes it open it.
var guideTopics = []guideTopic{
	{Name: "setup", Summary: "before the first `add` in a repository, or when no state directory is chosen; where state goes, `rotari init`, config files, and `[add]` defaults such as the executor", Text: guideSetup},
	{Name: "waiting", Summary: "when you wait on several runs or projects, want a long run's first failure early, or a tool-call timeout cut a wait short", Text: guideWaiting},
	{Name: "failures", Summary: "when a run failed, the CLI exited `3` or `4`, a job is `unknown`, or a job waits in the scheduler; verifying, finding the cause, and rerunning", Text: guideFailures},
	{Name: "experiment-design", Summary: "when you design jobs: a sweep or array, a step several jobs share, variables, and output files", Text: guideExperimentDesign},
	{Name: "reporting", Summary: "when you have read results and leave them for people: notes, pages of results with figures (Markdown, HTML, or an app) that open in the Web UI, and sticky notes", Text: guideReporting},
	{Name: "manifests", Summary: "when you change many jobs at once: export a run, edit it, and import it", Text: guideManifests},
	{Name: "notifications", Summary: "when the user wants something to happen as soon as a run ends, or you see `run.interrupted`, `run.unresponsive`, or `run.responsive`", Text: guideNotifications},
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

// agentGuide returns the guide: the hand-written opening, the topic index,
// the hand-written core, then the generated common options and command
// index. The topic index comes before the core because agent tools often
// truncate long output or read only its head.
func agentGuide() string {
	intro := strings.TrimRight(agentGuideIntro, "\n")
	opening, core, found := strings.Cut(intro, "\n## ")
	if !found {
		panic("agent_guide.md has no section after its opening")
	}
	var builder strings.Builder
	builder.WriteString(strings.TrimRight(opening, "\n"))
	builder.WriteString("\n\n## Topics\n\n")
	builder.WriteString("Run `rotari guide TOPIC` when one applies:\n\n")
	for _, topic := range guideTopics {
		fmt.Fprintf(&builder, "- `%s`: %s\n", topic.Name, topic.Summary)
	}
	builder.WriteString("\n## " + core)
	builder.WriteString("\n\n## Common options\n\n")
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
