package main

import (
	"bytes"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

func TestAgentGuideIndexesEveryCommand(t *testing.T) {
	guide := agentGuide()
	for _, command := range cliCommandSpecs {
		if !strings.Contains(guide, "\n- `"+command.Name+"`: "+command.Description+"\n") {
			t.Fatalf("guide does not index command %q", command.Name)
		}
	}
	if !strings.Contains(guide, "rotari COMMAND --help") {
		t.Fatal("guide does not point to the commands' help for their options")
	}
}

// TestCommandHelpCoversEveryOptionAndExitsZero asks every command for its
// help, which the guide points to: it exits 0, names the command the user
// typed, and describes every option of the command's spec.
func TestCommandHelpCoversEveryOptionAndExitsZero(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, command := range cliCommandSpecs {
		t.Run(command.Name, func(t *testing.T) {
			var output bytes.Buffer
			code := captureShowStdout(t, &output, func() int { return run([]string{command.Name, "--help"}) })
			help := output.String()
			if code != 0 || !strings.Contains(help, "usage: rotari "+command.Name) {
				t.Fatalf("%s --help exit %d:\n%s", command.Name, code, help)
			}
			for _, flagSpec := range command.Flags {
				// An option heads its entry, or follows another name in a
				// per-executor entry.
				named := regexp.MustCompile(`(?m)^  (--[a-z-]+, )*--` + regexp.QuoteMeta(flagSpec.Name) + `[ ,\n]`)
				if !named.MatchString(help) {
					t.Errorf("%s --help does not describe --%s:\n%s", command.Name, flagSpec.Name, help)
				}
			}
		})
	}
	var output bytes.Buffer
	captureShowStdout(t, &output, func() int { return run([]string{"retry", "--help"}) })
	if !strings.HasPrefix(output.String(), "rotari retry: ") {
		t.Fatalf("retry --help is not titled by retry:\n%s", output.String())
	}
}

// TestCommandHelpStatesEachNoteOnce checks that run --help lists the
// per-executor options once per kind, not once per executor, and states an
// option's default and choices once.
func TestCommandHelpStatesEachNoteOnce(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var output bytes.Buffer
	captureShowStdout(t, &output, func() int { return run([]string{"run", "--help"}) })
	help := output.String()
	for _, want := range []string{
		"\n  --ssh-concurrency, --slurm-concurrency, --pbs-concurrency, --lsf-concurrency, --sge-concurrency, --condor-concurrency N\n      executor concurrency (env: ROTARI_RUN_<EXECUTOR>_CONCURRENCY)\n",
		"\n  --slurm-submit-interval, --pbs-submit-interval, --lsf-submit-interval, --sge-submit-interval, --condor-submit-interval DURATION\n      minimum submission interval (env: ROTARI_RUN_<EXECUTOR>_SUBMIT_INTERVAL) (default 0s)\n",
		"\n  --local-concurrency N\n",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("run --help lacks %q:\n%s", want, help)
		}
	}
	for _, line := range strings.Split(help, "\n") {
		if strings.Count(line, "(default ") > 1 || strings.Count(line, "(choices: ")+strings.Count(line, "valid values") > 1 {
			t.Errorf("run --help repeats a note: %q", line)
		}
	}
}

func TestAgentGuideRecommendsAsyncRunWithWait(t *testing.T) {
	guide := agentGuide()
	for _, want := range []string{"rotari run --async", "rotari wait", "import --dry-run", "rotari check", "wait --until-failure", "rotari lineage RUN_ID", "rotari show -j ATTEMPT_ID --report"} {
		if !strings.Contains(guide, want) {
			t.Fatalf("guide does not mention %q", want)
		}
	}
}

func TestAgentGuideUsesJSONForHandoffsAndProtectsUnknownRuns(t *testing.T) {
	guide := agentGuide()
	for _, want := range []string{
		"`schema_version` is `1`",
		"`add --json`",
		"`run --async --json`",
		"`wait RUN_ID --json`",
		"`failures[].example.attempt_id`",
		"`rotari status --json`",
		"rotari retry -p sweep --async --if-revision REVISION --json",
		"`3` means a retryable submission failure",
		"`4` means",
		"the outcome is unknown.",
		"do not automatically resubmit",
		"taking revision from the versioned JSON preview",
	} {
		if !strings.Contains(guide, want) {
			t.Errorf("guide does not include %q", want)
		}
	}
	// How to verify an unknown outcome is in the failures topic; the core
	// keeps the rule not to resubmit (TestAgentGuideCoreKeepsSafetyRules).
	for _, want := range []string{
		"do not automatically resubmit.",
		"A null\n`slurm_job_id` alone does not prove",
		"verify it with `squeue`/`sacct`",
		"ask\nthem to verify before resubmitting.",
		"taking revision from the versioned JSON preview",
	} {
		if !strings.Contains(guideFailures, want) {
			t.Errorf("failures topic does not include %q", want)
		}
	}
	for _, obsolete := range []string{
		"`--json` is for programs such as the Python",
		"take RUN_ID from the wait output",
		"taking REVISION from the preview's last line",
		"Take `RUN_ID` from the `Run:` line",
		"taking ATTEMPT_ID from the cause's \"show:\" line",
		"`show -j ATTEMPT_ID` lines that\n  `lineage` prints",
	} {
		if strings.Contains(guide, obsolete) {
			t.Errorf("guide still recommends obsolete handoff %q", obsolete)
		}
	}
}

func TestAgentGuideAsksBeforeWorkspaceInit(t *testing.T) {
	for _, want := range []string{"ask the user whether to run `rotari init`", "rotari config --list", "./.rotari-state", ".gitignore", "never its parents", "do not run `init`"} {
		if !strings.Contains(guideSetup, want) {
			t.Fatalf("setup topic does not mention %q", want)
		}
	}
}

// TestAgentGuideCoreKeepsSafetyRules checks that each rule whose omission
// causes harm is in the guide's core, in a bullet that names the topic
// explaining it, so an agent that never opens the topic still follows it.
func TestAgentGuideCoreKeepsSafetyRules(t *testing.T) {
	guide := agentGuide()
	_, core, _ := strings.Cut(guide, "\n## Rules\n")
	core, _, _ = strings.Cut(core, "\n## Typical loop\n")
	bullets := strings.Split(core, "\n- ")
	for _, rule := range []struct{ phrase, topic string }{
		{"Ask the user before running `rotari init`", "setup"},
		{"do not automatically resubmit", "failures"},
		{"Do not add a `[command]` section", "notifications"},
		{"Do not run\n  `rotari continue`, `rotari unlock`, or resubmit its jobs on that notice\n  alone", "notifications"},
		{"do not start runs inside one", "short-jobs"},
		{"distinct paths", "experiment-design"},
	} {
		found := false
		for _, bullet := range bullets {
			if strings.Contains(bullet, rule.phrase) {
				found = true
				if !strings.Contains(bullet, "`rotari guide "+rule.topic+"`") {
					t.Errorf("core rule %q does not name `rotari guide %s`", rule.phrase, rule.topic)
				}
			}
		}
		if !found {
			t.Errorf("guide core does not keep the rule %q", rule.phrase)
		}
	}
}

func TestCmdGuidePrintsGuideAndTopics(t *testing.T) {
	var output bytes.Buffer
	if code := captureShowStdout(t, &output, func() int { return run([]string{"guide"}) }); code != 0 {
		t.Fatalf("guide exit code = %d, want 0", code)
	}
	if output.String() != agentGuide() {
		t.Fatalf("guide output differs from agentGuide()")
	}
	guide := output.String()
	topicsAt, rulesAt := strings.Index(guide, "\n## Topics\n"), strings.Index(guide, "\n## Rules\n")
	if topicsAt < 0 || rulesAt < 0 || topicsAt > rulesAt {
		t.Errorf("guide does not list its topics before its rules (Topics at %d, Rules at %d)", topicsAt, rulesAt)
	}
	for _, topic := range guideTopics {
		if !strings.Contains(guide, "\n- `"+topic.Name+"`: "+topic.Summary+"\n") {
			t.Errorf("guide does not list topic %q", topic.Name)
		}
		output.Reset()
		if code := captureShowStdout(t, &output, func() int { return run([]string{"guide", topic.Name}) }); code != 0 {
			t.Fatalf("guide %s exit code = %d, want 0", topic.Name, code)
		}
		if output.String() != topic.Text || !strings.HasPrefix(topic.Text, "# rotari guide "+topic.Name+":") {
			t.Errorf("guide %s printed:\n%s", topic.Name, output.String())
		}
	}
	for _, args := range [][]string{{"guide", "no-such-topic"}, {"guide", "short-jobs", "extra"}} {
		output.Reset()
		if code := captureShowStdout(t, &output, func() int { return run(args) }); code != 1 || output.Len() != 0 {
			t.Fatalf("%q exit code = %d, want 1 with nothing on stdout:\n%s", args, code, output.String())
		}
	}
}

// TestGuideReportingUsesOptionsNotesHas checks the options and subcommands of
// each rotari notes and stickies command in the reporting topic, which names
// every form a note's results can take.
func TestGuideReportingUsesOptionsNotesHas(t *testing.T) {
	commands := regexp.MustCompile("rotari (notes|stickies) ([a-z]+)([^`\n]*)").FindAllStringSubmatch(guideReporting, -1)
	if len(commands) < 8 {
		t.Fatalf("the topic has %d notes and stickies commands: %q", len(commands), commands)
	}
	for _, match := range commands {
		command, _ := mcpCLICommand(match[1])
		if !slices.Contains(command.Subcommands, match[2]) {
			t.Errorf("%q names no subcommand of %s", match[0], match[1])
		}
		options, _, _ := strings.Cut(match[3], " -- ")
		for _, option := range regexp.MustCompile("--([a-z-]+)").FindAllStringSubmatch(options, -1) {
			if _, ok := command.Options[option[1]]; !ok {
				t.Errorf("%q has the unknown option --%s", match[0], option[1])
			}
		}
	}
	for _, want := range []string{"--from results/", "--app explorer/ -- ", "--url URL", "ROTARI_LAUNCHER_PORT", "`warnings`"} {
		if !strings.Contains(guideReporting, want) {
			t.Errorf("the topic does not mention %q", want)
		}
	}
}

func TestGuideShortJobsTopicExplainsTheListenerWorkflow(t *testing.T) {
	text := guideShortJobs
	for _, want := range []string{
		"rotari mcp --listen",
		"rotari mcp --call TOOL --arguments JSON",
		"rotari mcp --list-tools",
		"rotari mcp --connect",
		"--endpoint ssh:HOST:SOCKET",
		"`env`",
		"\"executor\": \"slurm\"",
		"`slurm_concurrency`",
		"\"failed_logs\": true",
		"check `status` before\n  repeating the call",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("short-jobs topic does not mention %q", want)
		}
	}
	if !strings.Contains(agentGuide(), "rotari guide short-jobs") {
		t.Error("guide rules do not point agents in short jobs to the topic")
	}
}

func TestTopLevelUsagePointsAgentsToGuide(t *testing.T) {
	for _, args := range [][]string{nil, {"--help"}, {"-h"}, {"help"}} {
		wantCode := 0
		if len(args) == 0 {
			wantCode = 1
		}
		var output bytes.Buffer
		code := captureShowStdout(t, &output, func() int { return run(args) })
		if code != wantCode {
			t.Fatalf("run(%q) exit code = %d, want %d", args, code, wantCode)
		}
		if !strings.Contains(output.String(), "run `rotari guide` first") || !strings.Contains(output.String(), "Commands:") {
			t.Fatalf("run(%q) usage does not point to the guide:\n%s", args, output.String())
		}
	}
}

// TestTopLevelUsageIndexesCommandsWithoutOptions checks that top-level help
// is a one-line index of every command and leaves each command's options to
// its own --help: agents read it first, and the full synopsis of every
// command cost them several times the guide.
func TestTopLevelUsageIndexesCommandsWithoutOptions(t *testing.T) {
	var output bytes.Buffer
	if code := captureShowStdout(t, &output, func() int { return run([]string{"--help"}) }); code != 0 {
		t.Fatalf("run(--help) exit code = %d", code)
	}
	text := output.String()
	for _, command := range cliCommandSpecs {
		pattern := regexp.MustCompile(`(?m)^  ` + regexp.QuoteMeta(command.Name) + ` +` + regexp.QuoteMeta(command.Description) + `$`)
		if got := len(pattern.FindAllString(text, -1)); got != 1 {
			t.Errorf("help indexes command %q %d times, want once:\n%s", command.Name, got, text)
		}
	}
	if strings.Contains(text, "--config FILE") {
		t.Errorf("help lists command options:\n%s", text)
	}
}

// TestRetryDocumentsEveryOptionRunTakes compares the specs of run and retry:
// retry parses run's options, so its help, schema, and completion must list
// each of them.
func TestRetryDocumentsEveryOptionRunTakes(t *testing.T) {
	flags := func(name string) []string {
		for _, command := range cliCommandSpecs {
			if command.Name == name {
				names := make([]string, 0, len(command.Flags))
				for _, flagSpec := range command.Flags {
					names = append(names, flagSpec.Name)
				}
				sort.Strings(names)
				return names
			}
		}
		t.Fatalf("no spec for %s", name)
		return nil
	}
	if run, retry := flags("run"), flags("retry"); strings.Join(run, " ") != strings.Join(retry, " ") {
		t.Fatalf("retry documents\n  %v\nrun documents\n  %v", retry, run)
	}
}

// TestGuideShowsOnlyOptionsTheirCommandsTake reads every rotari command line
// that the guide and its topics show, in code spans and code blocks, and
// checks that each option it passes is listed by that command's --help, so
// an agent can trust the options the guide names.
func TestGuideShowsOnlyOptionsTheirCommandsTake(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	helpOptions := map[string]map[string]bool{}
	optionsOf := func(command string) map[string]bool {
		if options, ok := helpOptions[command]; ok {
			return options
		}
		var output bytes.Buffer
		captureShowStdout(t, &output, func() int { return run([]string{command, "--help"}) })
		options := helpOptionsTakingValues(output.String())
		helpOptions[command] = options
		return options
	}
	texts := map[string]string{"rotari guide": agentGuide()}
	for _, topic := range guideTopics {
		texts["rotari guide "+topic.Name] = topic.Text
	}
	checked := map[string]bool{}
	for source, text := range texts {
		for _, words := range guideCommandWords(text) {
			command := words[0]
			if !isCLICommand(command) {
				if regexp.MustCompile(`^[a-z][a-z-]*$`).MatchString(command) {
					t.Errorf("%s shows `rotari %s`, which is not a command", source, strings.Join(words, " "))
				}
				continue
			}
			options := optionsOf(command)
			for index := 1; index < len(words); index++ {
				word := words[index]
				if word == "--" || strings.ContainsAny(word[:1], ">|;&#") {
					break
				}
				if !strings.HasPrefix(word, "-") || word == "-" {
					// The job's command starts at add's or change's first
					// argument, and its words are not rotari options.
					if command == "add" || command == "change" {
						break
					}
					continue
				}
				name, _, hasValue := strings.Cut(strings.TrimLeft(word, "-"), "=")
				name = strings.TrimRight(name, `'".,)`)
				if name == "help" || name == "h" {
					continue
				}
				takesValue, known := options[name]
				if !known {
					t.Errorf("%s shows `rotari %s`, but `rotari %s --help` lists no %s", source, strings.Join(words, " "), command, word)
					continue
				}
				checked[command+" "+word] = true
				if takesValue && !hasValue {
					index++
				}
			}
		}
	}
	if !checked["unlock --dry-run"] || !checked["retry --if-revision"] {
		t.Fatalf("the test found too few command lines in the guide: %v", checked)
	}
}

// guideCommandWords returns, for each rotari command line in a code span or
// code block of text, the words after `rotari`. A code span that starts
// with a command name, such as `wait --until-failure`, counts too.
func guideCommandWords(text string) [][]string {
	var lines []string
	fence := regexp.MustCompile("(?s)```[^\n]*\n(.*?)```")
	for _, block := range fence.FindAllStringSubmatch(text, -1) {
		lines = append(lines, strings.Split(strings.ReplaceAll(block[1], "\\\n", " "), "\n")...)
	}
	var spans []string
	for _, span := range regexp.MustCompile("`([^`]+)`").FindAllStringSubmatch(fence.ReplaceAllString(text, ""), -1) {
		spans = append(spans, span[1])
	}
	var commands [][]string
	for _, line := range append(lines, spans...) {
		words := strings.Fields(line)
		start := -1
		for index, word := range words {
			if word == "rotari" || strings.HasSuffix(word, "'rotari") {
				start = index + 1
				break
			}
		}
		switch {
		case start >= 0 && start < len(words):
			commands = append(commands, words[start:])
		case start < 0 && len(words) > 1 && isCLICommand(words[0]) && strings.HasPrefix(words[1], "-"):
			commands = append(commands, words)
		}
	}
	return commands
}

// helpOptionsTakingValues reads the option headings of a command's --help,
// such as "  --basedir DIR, -b", and returns each long and short option name
// with whether it takes a value.
func helpOptionsTakingValues(help string) map[string]bool {
	options := map[string]bool{}
	for _, heading := range regexp.MustCompile(`(?m)^  (-.*)$`).FindAllStringSubmatch(help, -1) {
		names := strings.Split(heading[1], ", ")
		takesValue := false
		for _, name := range names {
			if strings.Contains(name, " ") {
				takesValue = true
			}
		}
		for _, name := range names {
			options[strings.TrimLeft(strings.Fields(name)[0], "-")] = takesValue
		}
	}
	return options
}

func isCLICommand(name string) bool {
	for _, command := range cliCommandSpecs {
		if command.Name == name {
			return true
		}
	}
	return false
}
