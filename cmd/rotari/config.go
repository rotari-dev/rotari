package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/limits"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/resolve"
	"github.com/rotari-dev/rotari/internal/state"
	"gopkg.in/yaml.v3"
)

var cliConfig map[string]any
var cliConfigCommand string
var cliConfigPath string
var cliFileConfig config.Loaded
var cliLocationExplicit map[string]bool
var cliLocationDefaults map[string]string
var cliIgnoreImplicitLocationDefaults map[string]bool

// cliConfigLayers are the config files read for this invocation, one per
// file, lowest scope first, so that a value can be traced to its file.
var cliConfigLayers []config.Loaded

// cliLocatedBaseDir is the state directory found to hold the named project;
// it replaces implicit basedir defaults for --basedir.
var cliLocatedBaseDir string

// crossBaseDirCommands only read state, so without --basedir they look for a
// project or selector beyond the resolved state directory (SEL-13). Commands
// that run or change jobs stay in the resolved state directory.
var crossBaseDirCommands = map[string]bool{
	"check": true, "export": true, "info": true, "lineage": true, "show": true, "wait": true,
}

func init() {
	// Config warnings use the CLI's error style.
	config.Warnf = printErrorf
}

func loadCLIConfig(args []string) error {
	if cliConfigCommand == "__complete" {
		command, locationArgs, err := completionConfigInvocation(args)
		if err != nil {
			return err
		}
		if command != "" {
			cliConfigCommand = command
			args = locationArgs
		}
	}
	cliConfig = nil
	cliConfigPath = ""
	cliLocationDefaults = nil
	cliLocatedBaseDir = ""
	cliGivenBaseDir = givenBaseDir{}
	cliResolvedBaseDir = ""
	cliFileConfig = config.Loaded{Values: map[string]any{}}
	cliConfigLayers = nil
	baseDir, projectName := configLocationArgs(args)
	cliBaseDirGiven := baseDir != ""
	baseDirFrom := ""
	if cliBaseDirGiven {
		baseDirFrom = "--basedir"
	}
	invocationOptions, positional := configInvocationOptions(args)
	aggregate := aggregateCommandInvocation(cliConfigCommand, invocationOptions, positional)
	cliIgnoreImplicitLocationDefaults = ignoredImplicitLocationDefaults(cliConfigCommand, aggregate)
	_, help := invocationOptions["help"]
	if _, short := invocationOptions["h"]; short {
		help = true
	}
	// Help reports ordinary option provenance; it does not execute a listing.
	if help {
		cliIgnoreImplicitLocationDefaults = nil
	}
	if len(positional) > 0 && (cliConfigCommand == "check" || cliConfigCommand == "reset" || cliConfigCommand == "unlock" || jobHistoryListing(cliConfigCommand) || cliConfigCommand == "status" || projectRunListing(cliConfigCommand)) && projectName == "" {
		projectName = positional[0]
	}
	cliLocationExplicit = map[string]bool{
		"basedir":      baseDir != "" || !cliIgnoreImplicitLocationDefaults["basedir"] && os.Getenv(envBaseDir) != "",
		"project-name": projectName != "" || !cliIgnoreImplicitLocationDefaults["project-name"] && os.Getenv(envProjectName) != "",
	}
	if path, specified := configFileArg(args); specified {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return err
		}
		// Checked before reading, as config.LoadScope does.
		notPrivate := config.CheckPrivate(absolute)
		values, err := config.LoadPath(path)
		if err != nil {
			return err
		}
		cliConfig = values
		cliConfigPath = absolute
		cliFileConfig = config.Loaded{Values: config.Merge(nil, values), Sources: []config.Source{{Scope: "explicit", Path: cliConfigPath}},
			Private: notPrivate == nil, NotPrivate: notPrivate}
		cliConfigLayers = []config.Loaded{cliFileConfig}
		if err := rememberConfigLocations(); err != nil {
			return err
		}
		if baseDirFrom == "" && !cliIgnoreImplicitLocationDefaults["basedir"] {
			if baseDir, baseDirFrom = os.Getenv(envBaseDir), envBaseDir; baseDir == "" {
				if baseDir, err = configLocation("basedir"); err != nil {
					return err
				}
				baseDirFrom = configuredFromConfig("basedir").from
			}
		}
		if cliResolvedBaseDir, _, err = state.ResolveBaseDir(baseDir); err != nil {
			return err
		}
		return rememberGivenBaseDir(baseDir, baseDirFrom)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	home, err := config.HomeDir()
	if err != nil {
		return err
	}
	for _, item := range []struct{ scope, dir string }{{"global", home}, {"workspace", cwd}} {
		layer, err := config.LoadScope(item.scope, item.dir)
		if err != nil {
			return err
		}
		addCLIConfigLayer(layer)
	}
	cliConfig = config.Merge(nil, cliFileConfig.Values)
	// Registry-wide listings have no single basedir or project config scope.
	// Global/workspace defaults (e.g. masterdir) still apply.
	if cliConfigCommand == "basedirs" || cliConfigCommand == "projects" && baseDir == "" || projectRunListing(cliConfigCommand) && baseDir == "" {
		for _, source := range cliFileConfig.Sources {
			cliConfigPath = source.Path
		}
		return rememberConfigLocations()
	}
	if baseDir == "" {
		if !cliIgnoreImplicitLocationDefaults["basedir"] {
			baseDir, baseDirFrom = os.Getenv(envBaseDir), envBaseDir
		}
	}
	explicitProject := projectName
	if projectName == "" {
		if !cliIgnoreImplicitLocationDefaults["project-name"] {
			projectName = os.Getenv(envProjectName)
		}
	}
	runLocated := false
	if runID := configRunIDArg(args); runID != "" {
		location, found, err := resolveRunLocation(runID)
		if err != nil {
			return err
		}
		if found {
			runLocated = true
			if baseDir == "" {
				baseDir = location.BaseDir
			}
			if projectName == "" {
				projectName = location.ProjectName
			}
		}
	}
	if baseDir == "" {
		if !cliIgnoreImplicitLocationDefaults["basedir"] {
			if baseDir, err = configLocation("basedir"); err != nil {
				return err
			}
			baseDirFrom = configuredFromConfig("basedir").from
		}
	}
	var resolvedBaseDir string
	if cliIgnoreImplicitLocationDefaults["basedir"] && baseDir == "" {
		resolvedBaseDir, err = state.ResolveBaseDirDefault()
	} else {
		resolvedBaseDir, _, err = state.ResolveBaseDir(baseDir)
	}
	if err != nil {
		return err
	}
	cliResolvedBaseDir = resolvedBaseDir
	if baseDir != "" && baseDirFrom != "" {
		cliGivenBaseDir = givenBaseDir{path: resolvedBaseDir, from: baseDirFrom}
	}
	_, projectFlagGiven := invocationOptions["project-name"]
	if !projectFlagGiven && len(positional) > 0 && (cliConfigCommand == "show" || cliConfigCommand == "export" || cliConfigCommand == "wait") {
		candidate := positional[0]
		if candidate != "latest" && state.IsValidPathElement(candidate) && !resolve.IsRunID(candidate) {
			// An error is left to the command, which looks the project up the same way.
			if _, found, err := resolve.ProjectBaseDir(resolve.Scope{BaseDir: baseDir, Pinned: cliBaseDirGiven}, candidate); err == nil && found {
				projectName, explicitProject = candidate, candidate
				cliLocationExplicit["project-name"] = true
			}
		}
	}
	if !cliBaseDirGiven && !runLocated && !help && explicitProject != "" && crossBaseDirCommands[cliConfigCommand] {
		found, ok, err := resolve.ProjectBaseDir(resolve.Scope{BaseDir: baseDir}, explicitProject)
		if err != nil {
			return err
		}
		if ok {
			resolvedBaseDir, cliLocatedBaseDir = found, found
		}
	}
	skipAggregateBaseLayer := aggregate && cliConfigCommand == "show" && len(invocationOptions["basedir"]) == 0 || jobHistoryListing(cliConfigCommand) && !cliLocationExplicit["basedir"]
	if !skipAggregateBaseLayer {
		layer, err := config.LoadScope("basedir", resolvedBaseDir)
		if err != nil {
			return err
		}
		addCLIConfigLayer(layer)
	}
	cliConfig = config.Merge(nil, cliFileConfig.Values)
	if projectName == "" && !cliIgnoreImplicitLocationDefaults["project-name"] {
		if projectName, err = configLocation("project-name"); err != nil {
			return err
		}
	}
	if cliIgnoreImplicitLocationDefaults["project-name"] && projectName == "" && cliConfigCommand == "lineage" {
		projects, listErr := resolve.ExistingProjectNames(resolvedBaseDir)
		if listErr != nil {
			return listErr
		}
		if len(projects) == 1 {
			projectName = projects[0]
		}
	} else if !aggregate && !cliIgnoreImplicitLocationDefaults["project-name"] {
		if projectName, err = configProjectName(resolvedBaseDir, projectName); err != nil {
			return err
		}
	}
	skipProjectConfig := cliConfigCommand == "projects" || (projectRunListing(cliConfigCommand) || jobHistoryListing(cliConfigCommand)) && !cliLocationExplicit["basedir"]
	if projectName != "" && !skipProjectConfig {
		if aggregate && jobHistoryListing(cliConfigCommand) && len(positional) == 0 && len(invocationOptions["project-name"]) == 0 {
			projectName = ""
		} else {
			projectDir, err := state.SafeJoin(filepath.Join(resolvedBaseDir, "projects"), projectName)
			if err != nil {
				return err
			}
			layer, err := config.LoadScope("project", projectDir)
			if err != nil {
				return err
			}
			addCLIConfigLayer(layer)
		}
	}
	cliConfig = config.Merge(nil, cliFileConfig.Values)
	// Runtime location facts are separate from the file-only snapshot.
	if configString("basedir", "") != "" {
		setConfigLocation("basedir", resolvedBaseDir)
	}
	if configString("project-name", "") != "" {
		setConfigLocation("project-name", projectName)
	}
	for _, source := range cliFileConfig.Sources {
		cliConfigPath = source.Path
	}
	return rememberConfigLocations()
}

// addCLIConfigLayer merges a discovered config file into this invocation's
// values and keeps it in cliConfigLayers.
func addCLIConfigLayer(layer config.Loaded) {
	cliFileConfig.Add(layer)
	if len(layer.Sources) > 0 {
		cliConfigLayers = append(cliConfigLayers, layer)
	}
}

// projectRunListing reports whether command lists runs or what they
// recorded across the registered state directories, optionally narrowed to
// one project given as PROJECT or --project-name: runs and notifications.
func projectRunListing(command string) bool {
	return command == "runs" || command == "notifications"
}

// jobHistoryListing reports whether command reads job attempts across the
// registered state directories, optionally narrowed to one project given as
// PROJECT or --project-name: jobs, usage, and host-report.
func jobHistoryListing(command string) bool {
	return command == "jobs" || command == "usage" || command == "host-report"
}

func aggregateCommandInvocation(command string, options map[string][]string, positional []string) bool {
	for arg := range options {
		if arg == "help" || arg == "h" {
			return false
		}
	}
	switch command {
	case "basedirs", "projects", "runs", "notifications":
		return true
	case "jobs", "usage", "host-report":
		return true
	case "lineage", "status":
		return len(positional) == 0 && len(options["run-id"]) == 0 && len(options["project-name"]) == 0
	case "wait":
		return len(positional) == 0 && len(options["run-id"]) == 0 && len(options["project-name"]) == 0
	case "config":
		return len(options["list"]) > 0
	default:
		return false
	}
}

func ignoredImplicitLocationDefaults(command string, aggregate bool) map[string]bool {
	ignored := map[string]bool{}
	// These list scopes never use implicit locations, even when a project
	// filter makes aggregateCommandInvocation return false.
	if command == "basedirs" || command == "projects" || projectRunListing(command) {
		ignored["basedir"] = true
		ignored["project-name"] = true
		return ignored
	}
	if !aggregate {
		return ignored
	}
	switch command {
	case "jobs", "usage", "host-report":
		ignored["basedir"] = true
		ignored["project-name"] = true
	case "lineage", "status", "config", "wait":
		ignored["project-name"] = true
	}
	return ignored
}

func rememberConfigLocations() error {
	cliLocationDefaults = make(map[string]string)
	for _, key := range []string{"basedir", "project-name"} {
		if !cliLocationExplicit[key] {
			value, err := configLocation(key)
			if err != nil {
				return err
			}
			cliLocationDefaults[key] = value
		}
	}
	return nil
}

// givenBaseDir is the basedir an invocation named, on the command line, in
// ROTARI_BASEDIR, or in config, and where; it is empty for the implicit
// default and for a basedir found from a run or project.
type givenBaseDir struct {
	path, from string
}

var cliGivenBaseDir givenBaseDir

func rememberGivenBaseDir(value, from string) error {
	if value == "" {
		return nil
	}
	path, _, err := state.ResolveBaseDir(value)
	if err != nil {
		return err
	}
	cliGivenBaseDir = givenBaseDir{path: path, from: from}
	return nil
}

// warnMissingGivenBaseDir says, for a command that only reads state, that the
// basedir it was given does not exist, so a mistyped path does not read as an
// empty basedir without a word (RES-28). It is not an error: a basedir named
// in ROTARI_BASEDIR or by rotari init exists only after its first run.
func warnMissingGivenBaseDir(command string, args []string) {
	if !readOnlyCommands[command] || cliGivenBaseDir.path == "" || commandHelpRequested(command, args) {
		return
	}
	if err := state.RequireBaseDir(cliGivenBaseDir.path); err != nil {
		printWarningf("WARNING: %v (from %s); nothing has run there yet", err, cliGivenBaseDir.from)
	}
}

// readOnlyCommands only read state, so they say when the basedir given to
// them does not exist. wait is left out: without a selector it is silent,
// like a shell's wait (RES-16).
var readOnlyCommands = map[string]bool{
	"check": true, "show": true, "export": true, "jobs": true, "host-report": true, "runs": true, "notifications": true,
	"projects": true, "lineage": true, "status": true,
}

// configLocation returns the config value of basedir or project-name, read
// before any option is defined. A list or table is an error, not a path.
func configLocation(name string) (string, error) {
	value := configuredFromConfig(name)
	if !value.set {
		return "", nil
	}
	return value.scalarText(name)
}

func setConfigLocation(name, value string) {
	cliConfig[name] = value
	if section, ok := cliConfig[cliConfigCommand].(map[string]any); ok {
		delete(section, name)
	}
}

func configFileArg(args []string) (string, bool) {
	options, _ := configInvocationOptions(args)
	values, specified := options["config"]
	if len(values) == 0 {
		return "", false
	}
	return values[len(values)-1], specified
}

func configProjectName(baseDir, requested string) (string, error) {
	if requested != "" {
		if !state.IsValidPathElement(requested) {
			return "", fmt.Errorf("invalid project name %q", requested)
		}
		return requested, nil
	}
	if value := os.Getenv(envProjectName); value != "" {
		if !state.IsValidPathElement(value) {
			return "", fmt.Errorf("invalid project name %q", value)
		}
		return value, nil
	}
	// Without a single project to choose, the config is the basedir's alone.
	projects, err := state.ProjectNames(baseDir)
	if err != nil {
		return "", nil
	}
	if len(projects) == 1 {
		return projects[0], nil
	}
	return "", nil
}

func configRunIDArg(args []string) string {
	if cliConfigCommand == "add" || cliConfigCommand == "config" || cliConfigCommand == "init" || cliConfigCommand == "basedirs" || cliConfigCommand == "projects" || projectRunListing(cliConfigCommand) {
		return ""
	}
	options, positional := configInvocationOptions(args)
	if values := options["run-id"]; len(values) > 0 {
		return values[0]
	}
	selectors := append(append([]string(nil), positional...), options["job-id"]...)
	for _, value := range selectors {
		if strings.HasPrefix(value, "att_") {
			if payload, err := state.DecodeAttemptID(value); err == nil {
				return payload.RunID
			}
		}
		if resolve.IsRunID(value) {
			return value
		}
	}
	return ""
}

func mergeConfig(destination, source map[string]any) {
	for key, value := range config.Merge(destination, source) {
		destination[key] = value
	}
}

func configLocationArgs(args []string) (baseDir, projectName string) {
	options, _ := configInvocationOptions(args)
	if values := options["basedir"]; len(values) > 0 {
		baseDir = values[len(values)-1]
	}
	if values := options["project-name"]; len(values) > 0 {
		projectName = values[len(values)-1]
	}
	return baseDir, projectName
}

// Read option shapes from the same metadata as parsing/help. Option values
// that happen to look like run IDs are not location selectors, and add/change
// job arguments must never be interpreted as rotari options.
func configInvocationOptions(args []string) (map[string][]string, []string) {
	options := make(map[string][]string)
	var positional []string
	for index := 0; index < len(args); index++ {
		arg := args[index]
		if arg == "--" {
			if cliConfigCommand != "add" && cliConfigCommand != "change" {
				positional = append(positional, args[index+1:]...)
			}
			break
		}
		if !strings.HasPrefix(arg, "-") {
			if cliConfigCommand == "add" || cliConfigCommand == "change" {
				break
			}
			positional = append(positional, arg)
			continue
		}
		name, value, hasValue := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		name = cliCanonicalFlagName(name)
		spec := cliCommandFlag(cliConfigCommand, name)
		takesValue := spec.ValueName != "" || name == "config" || name == "basedir" || name == "project-name" || name == "run-id" || name == "job-id"
		if !hasValue && takesValue && index+1 < len(args) {
			index++
			value = args[index]
		}
		options[name] = append(options[name], value)
	}
	return options, positional
}

func configValue(name string) (any, bool) {
	if cliConfigCommand != "" {
		section, _ := cliConfig[cliConfigCommand].(map[string]any)
		value, inSection := section[name]
		inSection = inSection && value != nil
		if key, alias := runLimitKey(cliConfigCommand, name); alias {
			if limit, ok := runLimitIn(cliConfig, key); ok {
				if !inSection {
					return limit, true
				}
				// [concurrency.run] is another form of the command's
				// section; the nearer of their files wins.
				if setting := configSettingIn(cliConfigLayers, cliConfigCommand, name); setting.found {
					return setting.value, true
				}
			}
		}
		if inSection {
			return value, true
		}
	}
	value, ok := cliConfig[name]
	if ok && isConfigCommandSection(name, value) {
		// A top-level table named after a command, such as [retry] or
		// [wait] in the generated template, is that command's section, not
		// a value of the option of the same name.
		return nil, false
	}
	return value, ok && value != nil
}

// isConfigCommandSection reports whether a top-level config value is a
// command's section rather than an option value.
func isConfigCommandSection(name string, value any) bool {
	if _, table := value.(map[string]any); !table {
		return false
	}
	for _, command := range cliCommandSpecs {
		if command.Name == name {
			return true
		}
	}
	return false
}

func configString(name, defaultValue string) string {
	value, ok := configValue(name)
	if !ok || value == nil {
		return defaultValue
	}
	if parsed, ok := value.(string); ok {
		return parsed
	}
	return fmt.Sprint(value)
}

func configOptionNames() []string {
	names := make(map[string]bool)
	for _, command := range cliCommandSpecs {
		if command.Name == "config" {
			continue
		}
		for _, flagSpec := range command.Flags {
			if !flagSpec.CommandLineOnly {
				names[flagSpec.Name] = true
			}
		}
	}
	result := make([]string, 0, len(names))
	for name := range names {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}

func configSections() (map[string][]string, []string) {
	common := []string{"basedir", "project-name", "quiet"}
	commonSet := map[string]bool{"basedir": true, "project-name": true}
	sections := make(map[string][]string)
	for _, command := range cliCommandSpecs {
		if command.Name == "config" {
			continue
		}
		for _, flagSpec := range command.Flags {
			if commonSet[flagSpec.Name] || flagSpec.CommandLineOnly {
				continue
			}
			sections[command.Name] = append(sections[command.Name], flagSpec.Name)
		}
		sort.Strings(sections[command.Name])
	}
	return sections, common
}

func configTemplate(format string, scopes ...string) ([]byte, error) {
	return configTemplateWithDefaults(format, nil, scopes...)
}

// limitsTemplateComment is the commented [concurrency.LEVEL] example of a
// config template for scopes: the levels a file of that scope may set.
func limitsTemplateComment(format string, scopes []string) []string {
	scope := "global"
	if len(scopes) > 0 {
		scope = scopes[0]
	}
	type example struct{ level, key, value, note string }
	examples := []example{
		{"global", "total", "50", "running jobs of every basedir that uses this masterdir"},
		{"global", "slurm", "40", "of them on Slurm"},
		{"basedir", "total", "20", "running jobs of each basedir"},
		{"project", "tag.idea", "10", "running jobs of each project per value of tag idea"},
		{"run", "total", "8", "running jobs of one run, as --total-concurrency"},
	}
	// A file may set its own level and those below it.
	first, ok := map[string]int{"global": 0, "basedir": 2, "project": 3}[scope]
	if !ok {
		first = len(examples) - 1
	}
	switch scope {
	case "basedir":
		examples[2].note = "running jobs of this basedir"
	case "project":
		examples[3].note = "running jobs of this project per value of tag idea"
	}
	lines := []string{
		"Concurrency limits, one table per level; each level's limits apply",
		"together. Keys: total, an executor kind (local, ssh, slurm, pbs, lsf,",
		"sge, condor), batch (each non-local kind without its own key), and tag.KEY (per",
		"value of tag KEY). [concurrency.run] K is the run option K-concurrency;",
		"set each in one form. A run reads them when it starts. Uncomment to",
		"set; see docs/CONFIGURATION.md.",
	}
	level := ""
	for _, item := range examples[first:] {
		if format == "yaml" {
			if level == "" {
				lines = append(lines, "concurrency:")
			}
			if item.level != level {
				lines = append(lines, "  "+item.level+":")
			}
			key, value := item.key, item.value
			if tag, ok := strings.CutPrefix(key, "tag."); ok {
				lines = append(lines, "    tag:")
				key = "  " + tag
			}
			lines = append(lines, fmt.Sprintf("    %-12s # %s", key+": "+value, item.note))
		} else {
			if item.level != level {
				lines = append(lines, "[concurrency."+item.level+"]")
			}
			lines = append(lines, fmt.Sprintf("%-14s # %s", item.key+" = "+item.value, item.note))
		}
		level = item.level
	}
	return lines
}

// budgetTemplateComment is the commented [budget.LEVEL] example of a config
// template for scopes: the level of that scope, or the run's.
func budgetTemplateComment(format string, scopes []string) []string {
	level := "global"
	if len(scopes) > 0 {
		level = scopes[0]
	}
	if !slices.Contains(limits.Levels, level) {
		level = "run"
	}
	lines := []string{
		"Usage budgets, one table per level as above: gpu_hours, cpu_hours,",
		"wall_hours, attempts; in all, per window, or per value of a tag. Jobs",
		"past one fail without starting. See docs/CONFIGURATION.md.",
	}
	if format == "yaml" {
		return append(lines, "budget:", "  "+level+":", "    gpu_hours: 500", "    per:", "      7d: {gpu_hours: 50}", "    tag:", "      idea: {gpu_hours: 200}")
	}
	return append(lines, "[budget."+level+"]", "gpu_hours = 500", "[budget."+level+`.per."7d"]`, "gpu_hours = 50", "[budget."+level+".tag.idea]", "gpu_hours = 200")
}

func configTemplateWithDefaults(format string, defaults map[string]any, scopes ...string) ([]byte, error) {
	sections, common := configSections()
	limitsComment := append(append(limitsTemplateComment(format, scopes), ""), budgetTemplateComment(format, scopes)...)
	if len(scopes) > 0 {
		filtered := common[:0]
		for _, key := range common {
			if (scopes[0] == "basedir" || scopes[0] == "project") && key == "basedir" || scopes[0] == "project" && key == "project-name" {
				continue
			}
			filtered = append(filtered, key)
		}
		common = filtered
		// A local config cannot set these; rotari web ignores them there.
		if scopes[0] != "global" && scopes[0] != "explicit" {
			kept := sections["web"][:0:0]
			for _, name := range sections["web"] {
				if !isWebTrustedOption(name) {
					kept = append(kept, name)
				}
			}
			sections["web"] = kept
		}
	}
	switch format {
	case "yaml":
		root := yaml.Node{Kind: yaml.MappingNode}
		for _, name := range common {
			root.Content = append(root.Content,
				&yaml.Node{Kind: yaml.ScalarNode, Value: name, HeadComment: configOptionDescription("", name)},
				&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"},
			)
		}
		sectionNames := make([]string, 0, len(sections))
		for name := range sections {
			sectionNames = append(sectionNames, name)
		}
		sort.Strings(sectionNames)
		for _, sectionName := range sectionNames {
			mapping := &yaml.Node{Kind: yaml.MappingNode, HeadComment: "Options for " + sectionName + ""}
			for _, name := range sections[sectionName] {
				mapping.Content = append(mapping.Content,
					&yaml.Node{Kind: yaml.ScalarNode, Value: name, HeadComment: configOptionDescription(sectionName, name)},
					&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null"},
				)
			}
			root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: sectionName}, mapping)
		}
		root.FootComment = strings.Join(append(profileTemplateComment("profile: large-gpu under add"),
			"profiles:",
			"  large-gpu:",
			"    executor: slurm",
			`    executor-option: ["--partition=p1,p2", "--exclude=gpu12"]`), "\n")
		if limitsComment != nil {
			root.FootComment += "\n\n" + strings.Join(limitsComment, "\n")
		}
		root.FootComment += "\n\nJob environment (mode required: ALL or NONE)\nenvironment:\n  mode: NONE\n  pass: [HOME, LANG]\n  set: {DATA: /work/data}"
		return yaml.Marshal(&root)
	case "json":
		values := make(map[string]any, len(sections)+len(common))
		values["environment"] = nil
		for _, name := range common {
			values[name] = nil
		}
		for sectionName, names := range sections {
			section := make(map[string]any, len(names))
			for _, name := range names {
				section[name] = nil
			}
			values[sectionName] = section
		}
		return json.MarshalIndent(values, "", "  ")
	case "toml":
		var output strings.Builder
		for _, name := range common {
			fmt.Fprintf(&output, "# %s\n", configOptionDescription("", name))
			if value, ok := defaults[name]; ok {
				data, err := config.Marshal(map[string]any{name: value})
				if err != nil {
					return nil, err
				}
				output.Write(data)
			} else {
				fmt.Fprintf(&output, "# %s = \"\"\n", name)
			}
		}
		sectionNames := make([]string, 0, len(sections))
		for name := range sections {
			sectionNames = append(sectionNames, name)
		}
		sort.Strings(sectionNames)
		for _, sectionName := range sectionNames {
			fmt.Fprintf(&output, "\n[%s]\n", sectionName)
			for _, name := range sections[sectionName] {
				fmt.Fprintf(&output, "# %s\n# %s = \"\"\n", configOptionDescription(sectionName, name), name)
			}
		}
		output.WriteString("\n")
		for _, line := range append(profileTemplateComment(`profile = "large-gpu" in [add]`),
			"[profiles.large-gpu]",
			`executor = "slurm"`,
			`executor-option = ["--partition=p1,p2", "--exclude=gpu12"]`) {
			fmt.Fprintf(&output, "# %s\n", line)
		}
		if limitsComment != nil {
			output.WriteString("\n")
			for _, line := range limitsComment {
				fmt.Fprintf(&output, "# %s\n", line)
			}
		}
		output.WriteString(`
# Job environment (mode required: ALL or NONE)
# [environment]
# mode = "NONE"
# pass = ["HOME", "LANG"]
# set = { DATA = "/work/data" }
`)
		return []byte(output.String()), nil
	default:
		return nil, fmt.Errorf("unsupported config format %q (want yaml, toml, or json)", format)
	}
}

// profileTemplateComment introduces the executor profile example of the
// config templates, given how the format sets add's profile; profiles are
// tables of their own, not options.
func profileTemplateComment(addSetting string) []string {
	return []string{
		"Executor profiles: rotari add --profile large-gpu, or " + addSetting + ",",
		"gives new jobs this executor and these executor options, and",
		"rotari change --profile large-gpu gives them to queued jobs. A profile sets",
		"only executor and executor-option.",
	}
}

// configOptionDescription describes option name as defined by command; pass
// an empty command for top-level options shared by several commands.
func configOptionDescription(command, name string) string {
	spec := cliCommandFlag(command, name)
	description := cliFlagDescriptionFor(command, spec)
	if len(spec.Values) > 0 {
		description += " (values: " + strings.Join(spec.Values, ", ") + ")"
	}
	return description
}

func configFormatFromOutput(output string) string {
	switch filepath.Ext(output) {
	case ".yaml", ".yml":
		return "yaml"
	case ".toml":
		return "toml"
	case ".json":
		return "json"
	default:
		return "toml"
	}
}

// cmdConfig writes, reads, validates, and explains Rotari configuration files.
func cmdConfig(args []string) int {
	oldCommand := cliConfigCommand
	cliConfigCommand = "config"
	defer func() { cliConfigCommand = oldCommand }()
	if err := loadConfigCommandDefaults(args); err != nil {
		printErrorf("failed to load location defaults: %v", err)
		return 1
	}
	fs := flag.NewFlagSet("config", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	projectName := cliString(fs, "project-name", "")
	list := cliBool(fs, "list", false)
	notifications := cliBool(fs, "notifications", false)
	launchers := cliBool(fs, "launchers", false)
	probeHosts := cliBool(fs, "probe-hosts", false)
	format := cliString(fs, "format", "")
	output := cliString(fs, "output", "")
	if err := cliParse(fs, args); err != nil || len(fs.Args()) != 0 {
		printError("usage: " + cliUsage("config"))
		return 1
	}
	_ = basedir
	_ = projectName
	selectedFormat := *format
	if selectedFormat == "" {
		selectedFormat = configFormatFromOutput(*output)
	}
	if *probeHosts {
		return writeProbeHostsTemplate(fs, *list, *notifications, *launchers, *format, *output, *basedir)
	}
	if *launchers {
		return writeLauncherTemplate(fs, *list, *notifications, *format, *output)
	}
	if *notifications {
		if *list {
			printError("--notifications cannot be combined with --list")
			return 1
		}
		if *format != "" && *format != "toml" {
			printError("notification configuration only supports TOML")
			return 1
		}
		if *output != "" && *output != "-" && filepath.Ext(*output) != ".toml" {
			printError("notification configuration output must use the .toml extension")
			return 1
		}
		selectedFormat = "toml"
	}
	if *list {
		if *format != "" || *output != "" {
			printError("--list cannot be combined with --format or --output")
			return 1
		}
		projectFilter := ""
		if cliOptionSet(fs, "project-name") {
			projectFilter = *projectName
		}
		if projectFilter != "" && !state.IsValidPathElement(projectFilter) {
			printErrorf("invalid project name %q", projectFilter)
			return 1
		}
		resolvedBaseDir, _, err := state.ResolveBaseDir(*basedir)
		if err != nil {
			printErrorf("failed to resolve basedir: %v", err)
			return 1
		}
		common, projects := config.ListPaths(resolvedBaseDir, projectFilter, notification.FileName)
		common = withLauncherFile(common)
		if len(common) > 0 {
			fmt.Println("Common:")
			for _, path := range common {
				fmt.Printf("  %s\n", path)
			}
		}
		if len(projects) > 0 {
			fmt.Println("Projects:")
			projectNames := make([]string, 0, len(projects))
			for projectName := range projects {
				projectNames = append(projectNames, projectName)
			}
			sort.Strings(projectNames)
			for _, projectName := range projectNames {
				fmt.Printf("  %s:\n", projectName)
				for _, path := range projects[projectName] {
					fmt.Printf("    %s\n", path)
				}
			}
		}
		return 0
	}
	resolvedBaseDir, _, err := state.ResolveBaseDir(*basedir)
	if err != nil {
		printErrorf("failed to resolve basedir: %v", err)
		return 1
	}
	if *output == "" {
		var selectedOutput string
		var ok bool
		if *notifications {
			selectedOutput, ok = chooseConfigOutputNamed(os.Stdin, os.Stderr, resolvedBaseDir, *projectName, "toml", notification.FileName)
		} else {
			selectedOutput, ok = chooseConfigOutput(os.Stdin, os.Stderr, resolvedBaseDir, *projectName, selectedFormat)
		}
		if !ok {
			return 1
		}
		*output = selectedOutput
	}
	data, err := configTemplate(selectedFormat, configOutputScope(*output, resolvedBaseDir))
	if *notifications {
		data = notification.Template()
		err = nil
	}
	if err != nil {
		printError(err.Error())
		return 1
	}
	if *output == "-" {
		_, _ = os.Stdout.Write(data)
		return 0
	}
	if _, err := os.Stat(*output); err == nil {
		printErrorf("refusing to overwrite existing config file %s", *output)
		return 1
	} else if !errors.Is(err, os.ErrNotExist) {
		printErrorf("failed to inspect config file %s: %v", *output, err)
		return 1
	}
	if err := os.MkdirAll(filepath.Dir(*output), state.DirectoryMode()); err != nil {
		printErrorf("failed to create config directory for %s: %v", *output, err)
		return 1
	}
	if err := os.WriteFile(*output, data, state.FileMode()); err != nil {
		printErrorf("failed to write config file %s: %v", *output, err)
		return 1
	}
	return 0
}

// Config inventory may list duplicate formats. Do not choose one of them as
// a defaults file, and do not let stale defaults from another command leak in.
func loadConfigCommandDefaults(args []string) error {
	cliConfig = map[string]any{}
	cliIgnoreImplicitLocationDefaults = nil
	inventory := false
	for _, arg := range args {
		if arg == "--list" || arg == "--list=true" {
			inventory = true
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	home, err := config.HomeDir()
	if err != nil {
		return err
	}
	for _, item := range []struct{ scope, dir string }{{"global", home}, {"workspace", cwd}} {
		if item.scope != "workspace" && len(config.FilePaths(item.dir)) > 1 {
			continue
		}
		layer, err := config.LoadScope(item.scope, item.dir)
		if err != nil {
			if inventory {
				continue
			}
			return err
		}
		cliConfig = config.Merge(cliConfig, layer.Values)
	}
	if inventory {
		cliIgnoreImplicitLocationDefaults = ignoredImplicitLocationDefaults("config", true)
		// Config inventory is an aggregate view. Its target base/project are
		// selected explicitly by cmdConfig, not by location defaults.
		return nil
	}
	base, _ := configLocationArgs(args)
	if base == "" {
		base = os.Getenv(envBaseDir)
	}
	if base == "" {
		base = configString("basedir", "")
	}
	resolved, _, err := state.ResolveBaseDir(base)
	if err != nil {
		return err
	}
	if len(config.FilePaths(resolved)) == 1 {
		layer, err := config.LoadScope("basedir", resolved)
		if err != nil {
			if !inventory {
				return err
			}
		} else {
			cliConfig = config.Merge(cliConfig, layer.Values)
		}
	}
	return nil
}

func configOutputScope(output, baseDir string) string {
	if filepath.Base(output) == config.WorkspaceFile {
		return "workspace"
	}
	absolute, err := filepath.Abs(output)
	if err != nil {
		return "global"
	}
	if filepath.Dir(absolute) == baseDir {
		return "basedir"
	}
	if filepath.Dir(filepath.Dir(absolute)) == filepath.Join(baseDir, "projects") {
		return "project"
	}
	return "global"
}

func chooseConfigOutput(reader io.Reader, writer io.Writer, baseDir, projectName, format string) (string, bool) {
	return chooseConfigOutputNamed(reader, writer, baseDir, projectName, format, "config."+format)
}

func chooseConfigOutputNamed(reader io.Reader, writer io.Writer, baseDir, projectName, format, fileName string) (string, bool) {
	configHome, err := config.HomeDir()
	if err != nil {
		printErrorf("failed to resolve config home: %v", err)
		return "", false
	}
	type candidate struct {
		label string
		path  string
	}
	candidates := []candidate{
		{label: "global", path: filepath.Join(configHome, fileName)},
		{label: "basedir", path: filepath.Join(baseDir, fileName)},
	}
	if fileName != notification.FileName && format == "toml" {
		if cwd, err := os.Getwd(); err == nil {
			candidates = append(candidates, candidate{label: "workspace", path: filepath.Join(cwd, config.WorkspaceFile)})
		}
	}
	if projectName != "" {
		if projectDir, err := state.SafeJoin(filepath.Join(baseDir, "projects"), projectName); err == nil {
			candidates = append(candidates, candidate{label: "project " + projectName, path: filepath.Join(projectDir, fileName)})
		}
	} else if names, err := state.ProjectNames(baseDir); err == nil {
		for _, name := range names {
			candidates = append(candidates, candidate{label: "project " + name, path: filepath.Join(baseDir, "projects", name, fileName)})
		}
	}
	fmt.Fprintln(writer, "Config resolution priority (highest to lowest):")
	if fileName == notification.FileName {
		fmt.Fprintln(writer, "  first existing notification file: project > basedir > global (no merge)")
	} else {
		fmt.Fprintln(writer, "  CLI option > environment variable > project > basedir > workspace > global > built-in default")
	}
	fmt.Fprintln(writer, "Choose a config file location to create:")
	for index, item := range candidates {
		fmt.Fprintf(writer, "  %d) %-16s %s\n", index+1, item.label, item.path)
	}
	stdoutChoice := len(candidates) + 1
	customChoice := stdoutChoice + 1
	fmt.Fprintf(writer, "  %d) stdout\n", stdoutChoice)
	fmt.Fprintf(writer, "  %d) other path\n", customChoice)
	fmt.Fprintf(writer, "Select [1-%d]: ", customChoice)
	input := bufio.NewReader(reader)
	line, err := input.ReadString('\n')
	if err != nil && len(line) == 0 {
		printError("failed to read config location")
		return "", false
	}
	choice := strings.TrimSpace(line)
	selected, err := strconv.Atoi(choice)
	if err != nil || selected < 1 || selected > customChoice {
		printErrorf("invalid config location %q", choice)
		return "", false
	}
	if selected <= len(candidates) {
		return candidates[selected-1].path, true
	}
	if selected == stdoutChoice {
		return "-", true
	}
	fmt.Fprint(writer, "Enter config file path: ")
	customPath, err := input.ReadString('\n')
	if err != nil && len(customPath) == 0 {
		printError("failed to read config file path")
		return "", false
	}
	customPath = strings.TrimSpace(customPath)
	if customPath == "" || customPath == "-" {
		printError("config file path must not be empty or stdout")
		return "", false
	}
	return customPath, true
}
