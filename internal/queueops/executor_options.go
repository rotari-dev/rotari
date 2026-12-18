package queueops

import (
	"fmt"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
)

// parseExecutorOptionSettings checks the values of --set-executor-option
// and returns each as its one --NAME=VALUE word. Each value is split by
// shell quoting rules, as --executor-option values are.
func parseExecutorOptionSettings(values []string) ([]string, error) {
	settings := make([]string, 0, len(values))
	given := make(map[string]bool, len(values))
	for _, value := range values {
		words, err := executor.ExpandShellOptions([]string{value})
		if err != nil {
			return nil, fmt.Errorf("invalid --set-executor-option: %w", err)
		}
		name, ok := "", len(words) == 1
		if ok {
			name, ok = settingName(words[0])
		}
		if !ok {
			return nil, fmt.Errorf("invalid --set-executor-option %q: give one option as --NAME=VALUE, such as --mem=56G; to replace the whole list, use --executor-option", value)
		}
		if given[name] {
			return nil, fmt.Errorf("--set-executor-option gives %s more than once", name)
		}
		given[name] = true
		settings = append(settings, words[0])
	}
	return settings, nil
}

// settingName returns the --NAME of a --NAME=VALUE word.
func settingName(word string) (string, bool) {
	name, _, found := strings.Cut(word, "=")
	if !found || !strings.HasPrefix(name, "--") || len(name) == len("--") {
		return "", false
	}
	for index, r := range name[len("--"):] {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || index > 0 && (r == '-' || r == '_')) {
			return "", false
		}
	}
	return name, true
}

// settingOptions returns settings as executor options, each one word.
func settingOptions(settings []string) []string {
	options := make([]string, 0, len(settings))
	for _, setting := range settings {
		options = append(options, executor.JoinShellWords([]string{setting}))
	}
	return options
}

// setExecutorOptions sets each --NAME=VALUE word of settings in a job's own
// executor options: every word that gives --NAME a value with "=" is
// replaced in place, and an option no word gives is appended. A word
// giving --NAME without "=" is an error, since the next word may be its
// value or another option; so are options that do not split by shell
// quoting rules.
func setExecutorOptions(jobID string, options, settings []string) ([]string, error) {
	if len(options) == 0 {
		return nil, fmt.Errorf("job %s has no executor options of its own; it takes the run's, from run or retry --executor-option or [run] executor-option, and --set-executor-option changes only a job's own options. Give the job its whole list with change --executor-option, or pass the option to retry --executor-option for every job without options of its own", jobID)
	}
	result := append([]string(nil), options...)
	for _, setting := range settings {
		name, _ := settingName(setting)
		found := false
		for index, option := range result {
			words, err := executor.ExpandShellOptions([]string{option})
			if err != nil {
				return nil, fmt.Errorf("job %s: %w", jobID, err)
			}
			changed := false
			for wordIndex, word := range words {
				if word == name {
					return nil, fmt.Errorf("job %s has executor option %q, which gives %s without \"=\"; --set-executor-option cannot tell its value apart. Replace the whole list with --executor-option", jobID, option, name)
				}
				if strings.HasPrefix(word, name+"=") {
					words[wordIndex] = setting
					changed = true
				}
			}
			if changed {
				result[index] = executor.JoinShellWords(words)
				found = true
			}
		}
		if !found {
			result = append(result, executor.JoinShellWords([]string{setting}))
		}
	}
	return result, nil
}
