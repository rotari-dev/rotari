package main

import (
	"errors"
	"flag"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/limits"
	"github.com/rotari-dev/rotari/internal/model"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/supervisor"
)

// tagConcurrencyOption is the run option of the run's tag limits, which
// [concurrency.run] sets as its tag table.
const tagConcurrencyOption = "tag-concurrency"

// runLimitKey returns the [concurrency.run] key that command's option name
// is another form of: K for K-concurrency of run and retry, such as local
// for local-concurrency or total for total-concurrency. The tag table is
// read by cliTagLimits.
func runLimitKey(command, name string) (string, bool) {
	if command != "run" && command != "retry" {
		return "", false
	}
	key, ok := strings.CutSuffix(name, "-concurrency")
	if !ok || key != limits.TotalKey && key != limits.BatchKey && !slices.Contains(limits.ExecutorKinds, key) {
		return "", false
	}
	return key, true
}

// runLimitIn returns the value of key in values' [concurrency.run] table.
func runLimitIn(values map[string]any, key string) (any, bool) {
	section, _ := values[limits.Section].(map[string]any)
	run, _ := section[model.LimitLevelRun].(map[string]any)
	value, ok := run[key]
	return value, ok && value != nil
}

// tagLimitsFlag is --tag-concurrency: the run's limit for each tag key,
// each value KEY=N or several of them separated by commas. A later value
// of a key replaces an earlier one, so the environment and the command line
// change the config key by key.
type tagLimitsFlag struct {
	limits map[string]int
	// sources says where each key's limit came from, as
	// server.Request.ConcurrencySources names it.
	sources map[string]string
	// source is where the values Set receives now come from.
	source string
}

func (flag *tagLimitsFlag) String() string {
	if flag == nil {
		return ""
	}
	items := make([]string, 0, len(flag.limits))
	for _, key := range slices.Sorted(maps.Keys(flag.limits)) {
		items = append(items, fmt.Sprintf("%s=%d", key, flag.limits[key]))
	}
	return strings.Join(items, ",")
}

func (flag *tagLimitsFlag) Set(value string) error {
	for item := range strings.SplitSeq(value, ",") {
		key, text, ok := strings.Cut(strings.TrimSpace(item), "=")
		if !ok {
			return fmt.Errorf("%q is not KEY=N, such as idea=10", item)
		}
		if err := flag.set(key, text); err != nil {
			return err
		}
	}
	return nil
}

func (flag *tagLimitsFlag) set(key string, value any) error {
	if !model.ValidTagKey(key) {
		return fmt.Errorf("invalid tag key %q: want at most 64 letters, digits, '_', '-', or '.'", key)
	}
	limit, err := configuredValue{raw: value, set: true}.integer(key)
	if err != nil || limit < 1 {
		return fmt.Errorf("the limit of tag %s must be a positive integer, got %v", key, value)
	}
	if flag.limits == nil {
		flag.limits, flag.sources = make(map[string]int), make(map[string]string)
	}
	flag.limits[key], flag.sources[key] = limit, flag.source
	return nil
}

// cliTagLimits registers --tag-concurrency on fs, with its config and
// environment values; see tagLimitsFrom.
func cliTagLimits(fs *flag.FlagSet) *tagLimitsFlag {
	layers := cliConfigLayers
	if len(layers) == 0 && cliConfig != nil {
		layers = []config.Loaded{{Values: cliConfig}}
	}
	target, problems := tagLimitsFrom(layers, cliConfigCommand)
	for _, problem := range problems {
		addConfiguredProblem(fs, problem)
	}
	target.source = "cli"
	spec := cliCommandFlag(fs.Name(), tagConcurrencyOption)
	fs.Var(target, spec.Name, cliFlagDescriptionFor(fs.Name(), spec))
	return target
}

// tagLimitsFrom returns the tag limits command reads from layers, lowest
// scope first, and the environment, and the problems it found with them.
// As for other options, a value in the command's section, or in
// [concurrency.run], wins over one at the top level; within each, the
// nearest file wins, key by key, and the environment wins over the config.
func tagLimitsFrom(layers []config.Loaded, command string) (*tagLimitsFlag, []error) {
	target := &tagLimitsFlag{}
	var problems []error
	read := func(layer config.Loaded, inSection bool) {
		from, scope := "config", "config"
		if len(layer.Sources) > 0 {
			from = fmt.Sprintf("%s config %s", layer.Sources[0].Scope, layer.Sources[0].Path)
			scope = layer.Sources[0].Scope
		}
		target.source = scope
		values := layer.Values
		if inSection {
			if table, ok := runLimitIn(values, limits.TagKey); ok {
				tags, isTable := table.(map[string]any)
				if !isTable {
					problems = append(problems, configuredValue{raw: table, from: from, set: true}.invalid("[concurrency.run] tag", fmt.Errorf("want a table of tag keys and limits, such as tag.idea = 10")))
				}
				for _, key := range slices.Sorted(maps.Keys(tags)) {
					if tags[key] == nil {
						continue
					}
					if err := target.set(key, tags[key]); err != nil {
						problems = append(problems, fmt.Errorf("invalid [concurrency.run] tag in %s: %v", from, err))
					}
				}
			}
			values, _ = values[command].(map[string]any)
		}
		value, ok := values[tagConcurrencyOption]
		if !ok || value == nil {
			return
		}
		configured := configuredValue{raw: value, from: from, set: true}
		texts, err := configured.scalarTexts(tagConcurrencyOption)
		if err != nil {
			problems = append(problems, err)
		}
		for _, text := range texts {
			if err := target.Set(text); err != nil {
				problems = append(problems, configuredValue{raw: text, from: from, set: true}.invalid(tagConcurrencyOption, err))
			}
		}
	}
	for _, inSection := range []bool{false, true} {
		for _, layer := range layers {
			read(layer, inSection)
		}
	}
	if value := configuredFromEnvironment(envRunTagConc); value.set {
		target.source = "environment"
		if err := target.Set(value.raw.(string)); err != nil {
			problems = append(problems, value.invalid(tagConcurrencyOption, err))
		}
	}
	return target, problems
}

// addTagLimitSources records where each of tags' limits came from.
func addTagLimitSources(sources map[string]string, tags *tagLimitsFlag) {
	for key, source := range tags.sources {
		sources[supervisor.TagConcurrencySource(key)] = source
	}
}

// validateTotalConcurrency rejects a negative run total limit; 0, like
// unset, is no limit.
func validateTotalConcurrency(fs *flag.FlagSet, total int) error {
	if total >= 0 {
		return nil
	}
	if cliOptionSet(fs, "total-concurrency") {
		return fmt.Errorf("--total-concurrency must not be negative (0 means no limit), got %d", total)
	}
	if value := configuredFromEnvironment(envRunTotalConc); value.set {
		return value.invalid("total-concurrency", errNegativeConcurrency)
	}
	if value := configuredFromConfig("total-concurrency"); value.set {
		return value.invalid("total-concurrency", errNegativeConcurrency)
	}
	return nil
}

var errNegativeConcurrency = errors.New("must not be negative (0 means no limit)")

// configuredRunLimits returns the concurrency limits command (run or retry)
// reads from layers, the config files it reads, lowest scope first, and
// from the environment, as it would without options on its command line:
// the request fields a run is started with, and where each came from.
// Starting a run without the CLI, as the MCP agent profile does, uses it so
// that the run honors the same settings.
func configuredRunLimits(layers []config.Loaded, command string) (serverinternal.Request, error) {
	var request serverinternal.Request
	sources := make(map[string]string)
	limit := func(option string) (int, error) {
		value := configuredFromEnvironment(cliCommandEnvironmentVariable(command, option))
		source := "environment"
		if !value.set {
			setting := configSettingIn(layers, command, option)
			if !setting.found {
				return 0, nil
			}
			value = configuredValue{raw: setting.value, from: setting.where(), set: true}
			source = setting.source.Scope
		}
		n, err := value.integer(option)
		if err != nil {
			return 0, err
		}
		if n < 0 {
			return 0, value.invalid(option, errNegativeConcurrency)
		}
		sources[option] = source
		return n, nil
	}
	var err error
	if request.LocalConcurrency, err = limit("local-concurrency"); err != nil {
		return request, err
	}
	if request.BatchMaxActive, err = limit("batch-concurrency"); err != nil {
		return request, err
	}
	if request.TotalConcurrency, err = limit("total-concurrency"); err != nil {
		return request, err
	}
	for _, name := range executor.RunSettingNames {
		n, err := limit(name + "-concurrency")
		if err != nil {
			return request, err
		}
		if n > 0 {
			if request.ExecutorSettings == nil {
				request.ExecutorSettings = make(executor.RunSettingsMap)
			}
			request.ExecutorSettings[name] = executor.RunSettings{Concurrency: n}
		}
	}
	tags, problems := tagLimitsFrom(layers, command)
	if len(problems) > 0 {
		return request, problems[0]
	}
	request.TagConcurrency = tags.limits
	addTagLimitSources(sources, tags)
	if len(sources) > 0 {
		request.ConcurrencySources = sources
	}
	return request, nil
}
