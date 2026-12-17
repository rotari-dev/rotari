package main

import (
	"errors"
	"flag"
	"fmt"

	"github.com/rotari-dev/rotari/internal/executorprofile"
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
func addExecutor(fs *flag.FlagSet, profileName, executor string, options, commandLineOptions []string) (string, []string, error) {
	if profileName == "" {
		return executor, options, nil
	}
	if cliOptionSet(fs, "profile") && cliOptionSet(fs, "executor") {
		return "", nil, errors.New("--profile cannot be combined with --executor: the profile sets the executor")
	}
	profileLevel := addOptionLevel(fs, "profile", envAddProfile)
	if profileLevel < addOptionLevel(fs, "executor", envExecutor) {
		return executor, options, nil
	}
	profile, err := executorProfile(profileName)
	if err != nil {
		switch profileLevel {
		case optionFromEnvironment:
			err = fmt.Errorf("%w (profile from %s)", err, envAddProfile)
		case optionFromConfig:
			err = fmt.Errorf("%w (profile from %s)", err, configuredFromConfig("profile").from)
		}
		return "", nil, err
	}
	resolved := profile.ExecutorOptions
	if value := configuredFromEnvironment(cliCommandEnvironmentVariable(fs.Name(), "executor-option")); value.set {
		resolved = append(resolved, value.raw.(string))
	}
	return profile.Executor, append(resolved, commandLineOptions...), nil
}
