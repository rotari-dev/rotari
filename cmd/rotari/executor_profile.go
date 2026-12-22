package main

import (
	"errors"
	"flag"
	"fmt"

	"github.com/rotari-dev/rotari/internal/executorprofile"
	"github.com/rotari-dev/rotari/internal/model"
)

// executorProfile returns the profile name of this invocation's config
// files, after checking every profile they define.
func executorProfile(name string) (executorprofile.Profile, error) {
	profiles, err := executorprofile.Load(cliConfigLayers, executorRegistry.Names())
	if err != nil {
		return executorprofile.Profile{}, err
	}
	return profiles.Lookup(name)
}

// optionLevel ranks where an option's value came from, so that values of
// two options can be compared as the command line, environment, and config
// order them.
type optionLevel int

const (
	optionUnset optionLevel = iota
	optionFromConfig
	optionFromEnvironment
	optionFromCommandLine
)

func addOptionLevel(fs *flag.FlagSet, name, envName string) optionLevel {
	switch {
	case cliOptionSet(fs, name):
		return optionFromCommandLine
	case configuredFromEnvironment(envName).set:
		return optionFromEnvironment
	case configuredFromConfig(name).set:
		return optionFromConfig
	}
	return optionUnset
}

// addExecutor returns the executor and executor options add records. A
// profile applies when it is given at least as directly as an executor:
// --profile, then ROTARI_ADD_PROFILE, ROTARI_EXECUTOR, a configured profile,
// and a configured executor. It replaces the configured executor options;
// options from ROTARI_EXECUTOR_OPTIONS and then commandLineOptions follow
// its own. Otherwise executor and options are used as their flags resolved
// them. A profile and an executor both on the command line are an error.
// The profile applied, if any, is returned for its requirements
// (probeRequirements).
func addExecutor(fs *flag.FlagSet, profileName, executor string, options, commandLineOptions []string) (string, []string, executorprofile.Profile, error) {
	if profileName == "" {
		return executor, options, executorprofile.Profile{}, nil
	}
	if cliOptionSet(fs, "profile") && cliOptionSet(fs, "executor") {
		return "", nil, executorprofile.Profile{}, errors.New("--profile cannot be combined with --executor: the profile sets the executor")
	}
	profileLevel := addOptionLevel(fs, "profile", envAddProfile)
	if profileLevel < addOptionLevel(fs, "executor", envExecutor) {
		return executor, options, executorprofile.Profile{}, nil
	}
	profile, err := executorProfile(profileName)
	if err != nil {
		switch profileLevel {
		case optionFromEnvironment:
			err = fmt.Errorf("%w (profile from %s)", err, envAddProfile)
		case optionFromConfig:
			err = fmt.Errorf("%w (profile from %s)", err, configuredFromConfig("profile").from)
		}
		return "", nil, executorprofile.Profile{}, err
	}
	resolved := profile.ExecutorOptions
	if value := configuredFromEnvironment(cliCommandEnvironmentVariable(fs.Name(), "executor-option")); value.set {
		resolved = append(resolved, value.raw.(string))
	}
	return profile.Executor, append(resolved, commandLineOptions...), profile, nil
}

// probeRequirements returns the requirements of add --require-gpus and
// --require-free a job records with profile: the given count in place of
// the profile's, and the profile's DIR=SIZE entries followed by the given
// ones, each given entry replacing the profile's for the same DIR. Both are
// already valid (model.ValidateProbeRequirements).
func probeRequirements(profile executorprofile.Profile, gpus *int, free []string) (*int, []string) {
	if gpus == nil {
		gpus = profile.RequireGPUs
	}
	given := map[string]bool{}
	for _, entry := range free {
		if requirement, err := model.ParseFreeRequirement(entry); err == nil {
			given[requirement.Dir] = true
		}
	}
	var merged []string
	for _, entry := range profile.RequireFree {
		if requirement, err := model.ParseFreeRequirement(entry); err == nil && !given[requirement.Dir] {
			merged = append(merged, entry)
		}
	}
	return model.CloneGPUs(gpus), append(merged, free...)
}

// probeCountOption returns the count of a --require-gpus option, nil when
// it was not given.
func probeCountOption(fs *flag.FlagSet, name string, value *int) (*int, error) {
	if !cliOptionSet(fs, name) {
		return nil, nil
	}
	if err := model.ValidateProbeRequirements(value, nil); err != nil {
		return nil, fmt.Errorf("invalid --%s: %w", name, err)
	}
	count := *value
	return &count, nil
}
