package main

import (
	"bytes"
	"regexp"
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
		"\n  --ssh-concurrency, --slurm-concurrency, --pbs-concurrency, --lsf-concurrency, --sge-concurrency N\n      executor concurrency (env: ROTARI_RUN_<EXECUTOR>_CONCURRENCY)\n",
		"\n  --slurm-submit-interval, --pbs-submit-interval, --lsf-submit-interval, --sge-submit-interval DURATION\n      minimum submission interval (env: ROTARI_RUN_<EXECUTOR>_SUBMIT_INTERVAL) (default 0s)\n",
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
		{"Do not run\n  `rotari unlock` or resubmit its jobs on that notice alone", "notifications"},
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
