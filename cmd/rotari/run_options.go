package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/rotari-dev/rotari/internal/config"
	rotarimcp "github.com/rotari-dev/rotari/internal/mcp"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/state"
)

// runOptions binds the execution options shared by run, retry and the
// agent tools. Only the CLI parses additional arguments before reading them.
func (d optionDefaults) runOptions(fs *flag.FlagSet) func() serverinternal.Request {
	name := d.stringFlag(fs, "run-name", "")
	local := d.intFlag(fs, "local-concurrency", 0)
	batch := d.intFlag(fs, "batch-concurrency", 0)
	total := d.intFlag(fs, "total-concurrency", 0)
	tags := d.tagLimits(fs)
	settings := d.executorRunSettings(fs)
	retry := d.intFlag(fs, "retry", 0)
	partial := d.boolFlag(fs, "partial-array", true)
	executor := d.stringFlag(fs, "executor", "")
	saveEnv := d.boolFlag(fs, "save-env", false)
	var options, watch, expect stringSliceFlag
	d.valueFlag(fs, &options, "executor-option")
	d.valueFlag(fs, &watch, "watch-dir")
	d.valueFlag(fs, &expect, "expect-written")
	return func() serverinternal.Request {
		sources := d.concurrencySources(fs)
		addTagLimitSources(sources, tags)
		return serverinternal.Request{
			RunName: *name, Retry: *retry, PartialArray: *partial,
			LocalConcurrency: *local, BatchMaxActive: *batch, TotalConcurrency: *total,
			TagConcurrency: tags.limits, ConcurrencySources: sources,
			Executor: *executor, ExecutorOptions: options, ExecutorSettings: settings(),
			WatchDirs: watch, ExpectWritten: expect, SaveEnvironment: *saveEnv,
		}
	}
}

func runConfigForMCP(paths state.ProjectPaths, cwd string, input rotarimcp.RunInput) (rotarimcp.RunConfig, error) {
	var result rotarimcp.RunConfig
	layers, err := config.LoadLayers(cwd, paths.BaseDir, paths.ProjectName)
	if err != nil {
		return result, err
	}
	var loaded config.Loaded
	for _, layer := range layers {
		loaded.Add(layer)
	}
	command := "run"
	if input.Retry {
		command = "retry"
	}
	d := optionDefaults{layers: layers, command: command}
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	request, err := d.agentRunOptions(fs)
	if err != nil {
		return result, err
	}
	request.Environment, request.EnvironmentSet, err = config.RunEnvironment(loaded, layers, true, nil)
	if err != nil {
		return result, err
	}
	request.FileConfig, err = loaded.Snapshot()
	if err != nil {
		return result, err
	}
	if input.Smoke {
		settings, err := smoke.LoadConfig(layers, loaded.Values[smoke.ConfigSection])
		if err != nil {
			return result, err
		}
		request.Smoke = &smoke.Request{Project: paths.ProjectName, Settings: settings, ThenRun: input.ThenRun}
	}
	result.Request = request
	result.Options, result.Warnings = d.describeRunOptions(fs, input.Retry)
	return result, nil
}

func (d optionDefaults) agentRunOptions(fs *flag.FlagSet) (serverinternal.Request, error) {
	read := d.runOptions(fs)
	if err := takeConfiguredProblems(fs); err != nil {
		return serverinternal.Request{}, err
	}
	request := read()
	if request.LocalConcurrency < 0 || request.BatchMaxActive < 0 || request.TotalConcurrency < 0 {
		return request, errNegativeConcurrency
	}
	if request.Retry < -1 {
		return request, fmt.Errorf("invalid retry %d: must be at least -1", request.Retry)
	}
	return request, request.ExecutorSettings.Validate()
}

func (d optionDefaults) describeRunOptions(fs *flag.FlagSet, retry bool) (map[string]rotarimcp.RunOption, []string) {
	options := make(map[string]rotarimcp.RunOption)
	var warnings []string
	for _, spec := range runCommandFlags(retry) {
		name := spec.Name
		if spec.CommandLineOnly {
			continue
		}
		setting := configSettingIn(d.layers, d.command, name)
		f := fs.Lookup(name)
		if f == nil {
			if setting.found && name != "basedir" && name != "project-name" {
				warnings = append(warnings, fmt.Sprintf("MCP agent ignores %s from %s config", name, setting.source.Scope))
			}
			continue
		}
		source := "default"
		if setting.found {
			source = setting.source.Scope
		}
		value := f.Value.String()
		if tags, ok := f.Value.(*tagLimitsFlag); ok && len(tags.limits) > 0 {
			for key, limit := range tags.limits {
				options[name+":"+key] = rotarimcp.RunOption{Source: tags.sources[key], Value: fmt.Sprint(limit)}
			}
			continue
		}
		// Dispatch options can contain credentials. Never publish their values.
		if name == "executor-option" || strings.HasSuffix(name, "-options") {
			value = "[redacted]"
			if values, ok := f.Value.(*stringSliceFlag); ok {
				value = fmt.Sprintf("%d option(s)", len(*values))
			}
		}
		options[name] = rotarimcp.RunOption{Source: source, Value: value}
	}
	return options, warnings
}
