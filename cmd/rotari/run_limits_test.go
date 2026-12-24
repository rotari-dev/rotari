package main

import (
	"flag"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/budget"
	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/limits"
)

// useRunConfig makes layers, lowest scope first, the config files of an
// invocation of command.
func useRunConfig(t *testing.T, command string, layers ...config.Loaded) {
	t.Helper()
	useConfigLayers(t, layers...)
	cliConfigCommand = command
}

func runLimitTable(values map[string]any) map[string]any {
	return map[string]any{"concurrency": map[string]any{"run": values}}
}

func TestRunLimitFormsFollowTheNearestFile(t *testing.T) {
	for _, test := range []struct {
		name             string
		global, nearer   map[string]any
		slurm            int
		slurmFrom, total string
	}{
		{"[concurrency.run] nearer", map[string]any{"run": map[string]any{"slurm-concurrency": 4}}, runLimitTable(map[string]any{"slurm": 2}), 2, "workspace", ""},
		{"[run] nearer", runLimitTable(map[string]any{"slurm": 2, "total": 6}), map[string]any{"run": map[string]any{"slurm-concurrency": 4}}, 4, "workspace", "global"},
		{"top level", map[string]any{"slurm-concurrency": 4}, runLimitTable(map[string]any{"total": 6}), 4, "global", "workspace"},
	} {
		t.Run(test.name, func(t *testing.T) {
			useRunConfig(t, "run", configLayer("global", test.global), configLayer("workspace", test.nearer))
			fs := flag.NewFlagSet("run", flag.ContinueOnError)
			slurm := cliInt(fs, "slurm-concurrency", 0)
			cliInt(fs, "total-concurrency", 0)
			if err := fs.Parse(nil); err != nil {
				t.Fatal(err)
			}
			sources := concurrencySources(fs)
			if *slurm != test.slurm || sources["slurm-concurrency"] != test.slurmFrom || sources["total-concurrency"] != test.total {
				t.Fatalf("slurm = %d, sources = %v; want %d from %s, total from %q", *slurm, sources, test.slurm, test.slurmFrom, test.total)
			}
		})
	}
	// Another command's options are not run limits.
	useRunConfig(t, "add", configLayer("global", runLimitTable(map[string]any{"local": 2})))
	if value, ok := configValue("local-concurrency"); ok {
		t.Fatalf("add reads local-concurrency %v from [concurrency.run]", value)
	}
}

func TestTagConcurrencyMergesKeyByKey(t *testing.T) {
	useRunConfig(t, "retry",
		configLayer("global", map[string]any{"tag-concurrency": []any{"idea=3", "user=2"}, "retry": map[string]any{"tag-concurrency": "stage=1"}}),
		configLayer("workspace", runLimitTable(map[string]any{"tag": map[string]any{"idea": 5}})),
	)
	t.Setenv(envRunTagConc, "user=1")
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	tags := cliTagLimits(fs)
	if err := fs.Parse([]string{"--tag-concurrency", "extra=4,stage=2"}); err != nil {
		t.Fatal(err)
	}
	if err := takeConfiguredProblems(fs); err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"idea": 5, "user": 1, "stage": 2, "extra": 4}
	wantSources := map[string]string{"idea": "workspace", "user": "environment", "stage": "cli", "extra": "cli"}
	if !reflect.DeepEqual(tags.limits, want) || !reflect.DeepEqual(tags.sources, wantSources) {
		t.Fatalf("tag limits = %v from %v; want %v from %v", tags.limits, tags.sources, want, wantSources)
	}
	for _, bad := range []string{"idea", "idea=0", "idea=x", "a/b=1"} {
		if err := (&tagLimitsFlag{}).Set(bad); err == nil {
			t.Errorf("--tag-concurrency %s was accepted", bad)
		}
	}
	useRunConfig(t, "run", configLayer("workspace", runLimitTable(map[string]any{"tag": map[string]any{"idea": 0}})))
	t.Setenv(envRunTagConc, "")
	fs = flag.NewFlagSet("run", flag.ContinueOnError)
	cliTagLimits(fs)
	if err := takeConfiguredProblems(fs); err == nil || !strings.Contains(err.Error(), "workspace config /workspace/config.toml") {
		t.Fatalf("problem = %v, want one naming the file", err)
	}
}

func TestTotalConcurrencyMustNotBeNegative(t *testing.T) {
	useRunConfig(t, "run", configLayer("workspace", runLimitTable(map[string]any{"total": -1})))
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	total := cliInt(fs, "total-concurrency", 0)
	if err := fs.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if err := validateTotalConcurrency(fs, *total); err == nil || !strings.Contains(err.Error(), "workspace config /workspace/config.toml") {
		t.Fatalf("error = %v, want one naming the file", err)
	}
	useRunConfig(t, "run")
	fs = flag.NewFlagSet("run", flag.ContinueOnError)
	total = cliInt(fs, "total-concurrency", 0)
	if err := fs.Parse([]string{"--total-concurrency", "-1"}); err != nil {
		t.Fatal(err)
	}
	if err := validateTotalConcurrency(fs, *total); err == nil || !strings.Contains(err.Error(), "--total-concurrency") {
		t.Fatalf("error = %v", err)
	}
	for _, args := range [][]string{nil, {"--total-concurrency", "0"}} {
		fs = flag.NewFlagSet("run", flag.ContinueOnError)
		total = cliInt(fs, "total-concurrency", 0)
		if err := fs.Parse(args); err != nil || validateTotalConcurrency(fs, *total) != nil {
			t.Fatalf("no total limit (%v) is an error", args)
		}
	}
}

// TestConfigTemplateOffersTheLevelsOfItsScope checks that the commented
// [concurrency] example of each scope's template, uncommented, is a valid
// config of that scope and offers only the levels it may set.
func TestConfigTemplateOffersTheLevelsOfItsScope(t *testing.T) {
	for scope, want := range map[string][]string{
		"global":    {"global", "basedir", "project", "run"},
		"basedir":   {"basedir", "project", "run"},
		"project":   {"project", "run"},
		"workspace": {"run"},
	} {
		for _, format := range []string{"toml", "yaml"} {
			lines := limitsTemplateComment(format, []string{scope})
			for index, line := range lines {
				if strings.HasPrefix(line, "[concurrency.") || line == "concurrency:" {
					lines = lines[index:]
					break
				}
			}
			path := "/shared/config." + format
			values, err := config.Parse(path, []byte(strings.Join(lines, "\n")))
			if err != nil {
				t.Fatalf("%s %s template: %v", scope, format, err)
			}
			tables, err := limits.CheckFile(scope, path, values)
			if err != nil {
				t.Fatalf("%s %s template: %v", scope, format, err)
			}
			var levels []string
			for _, level := range limits.AllLevels {
				if _, ok := tables[level]; ok {
					levels = append(levels, level)
				}
			}
			if !reflect.DeepEqual(levels, want) {
				t.Errorf("%s %s template sets %v, want %v", scope, format, levels, want)
			}
		}
	}
}

// TestConfigTemplateOffersABudgetOfItsScope checks the same for the
// commented [budget] example, which offers one level.
func TestConfigTemplateOffersABudgetOfItsScope(t *testing.T) {
	for scope, want := range map[string]string{"global": "global", "basedir": "basedir", "project": "project", "workspace": "run"} {
		for _, format := range []string{"toml", "yaml"} {
			lines := budgetTemplateComment(format, []string{scope})
			start := slices.IndexFunc(lines, func(line string) bool { return strings.HasPrefix(line, "[budget.") || line == "budget:" })
			if start < 0 {
				t.Fatalf("%s %s template has no example: %q", scope, format, lines)
			}
			path := "/shared/config." + format
			values, err := config.Parse(path, []byte(strings.Join(lines[start:], "\n")))
			if err != nil {
				t.Fatalf("%s %s template: %v", scope, format, err)
			}
			tables, err := budget.CheckFile(scope, path, values)
			if err != nil {
				t.Fatalf("%s %s template: %v", scope, format, err)
			}
			if len(tables) != 1 || len(tables[want].Limits) != 3 {
				t.Errorf("%s %s template sets %+v, want three bounds of %s", scope, format, tables, want)
			}
		}
	}
}

func TestConfiguredRunLimitsReadWhatTheCommandWould(t *testing.T) {
	layers := []config.Loaded{
		configLayer("global", map[string]any{"local-concurrency": 2, "tag-concurrency": "idea=3", "concurrency": map[string]any{"run": map[string]any{"total": 6}}}),
		configLayer("project", map[string]any{
			"run": map[string]any{
				"slurm-concurrency": 4, "slurm-options": "--partition=gpu",
				"slurm-submit-interval": "5s", "slurm-submit-retry-limit": 3,
				"retry": 2, "executor": "slurm", "executor-option": "--account=lab",
				"watch-dir": ".", "expect-written": "*.csv", "partial-array": false,
			},
			"retry": map[string]any{"local-concurrency": 1},
		}),
	}
	useRunConfig(t, "run", layers...)
	cli := flag.NewFlagSet("run", flag.ContinueOnError)
	fromCLI := cliDefaults().runOptions(cli)()
	if err := takeConfiguredProblems(cli); err != nil {
		t.Fatal(err)
	}
	agent := flag.NewFlagSet("run", flag.ContinueOnError)
	fromAgent, err := optionDefaults{layers: layers, command: "run"}.agentRunOptions(agent)
	if err != nil {
		t.Fatal(err)
	}
	slurm := fromAgent.ExecutorSettings["slurm"]
	if !reflect.DeepEqual(fromCLI, fromAgent) || fromAgent.PartialArray || fromAgent.Retry != 2 ||
		slurm.SubmitInterval.String() != "5s" || !reflect.DeepEqual(slurm.Options, []string{"--partition=gpu"}) {
		t.Fatalf("CLI %+v, agent %+v", fromCLI, fromAgent)
	}
	t.Setenv(envRunBatchConc, "5")
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	run := cliDefaults().runOptions(fs)()
	if err := takeConfiguredProblems(fs); err != nil {
		t.Fatal(err)
	}
	wantSources := map[string]string{"local-concurrency": "global", "batch-concurrency": "environment", "total-concurrency": "global", "slurm-concurrency": "project", "tag-concurrency:idea": "global"}
	if run.LocalConcurrency != 2 || run.BatchMaxActive != 5 || run.TotalConcurrency != 6 || run.ExecutorSettings["slurm"].Concurrency != 4 ||
		!reflect.DeepEqual(run.TagConcurrency, map[string]int{"idea": 3}) || !reflect.DeepEqual(run.ConcurrencySources, wantSources) {
		t.Fatalf("run limits = %+v", run)
	}
	// retry reads its own section, not run's.
	fs = flag.NewFlagSet("run", flag.ContinueOnError)
	retry := optionDefaults{layers: layers, command: "retry"}.runOptions(fs)()
	if err := takeConfiguredProblems(fs); err != nil {
		t.Fatal(err)
	}
	if retry.LocalConcurrency != 1 || retry.ExecutorSettings["slurm"].Concurrency != 0 || retry.BatchMaxActive != 0 {
		t.Fatalf("retry limits = %+v", retry)
	}
	for _, bad := range []map[string]any{{"local-concurrency": -1}, {"total-concurrency": -1}, {"tag-concurrency": "idea=0"}} {
		fs := flag.NewFlagSet("run", flag.ContinueOnError)
		d := optionDefaults{layers: []config.Loaded{configLayer("workspace", bad)}, command: "run"}
		if _, err := d.agentRunOptions(fs); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
}
