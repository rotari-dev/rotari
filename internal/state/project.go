package state

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const ProjectNameEnv = "ROTARI_PROJECT_NAME"

// DefaultProjectName is the project used when none is given and the base
// directory does not have exactly one.
const DefaultProjectName = "default"

// SmokeProjectSuffix ends the name of the project smoke runs of project P
// run in: P.smoke.
const SmokeProjectSuffix = ".smoke"

// ProjectNameGiven reports whether a project was chosen explicitly, by
// cliProjectName or ROTARI_PROJECT_NAME, rather than inferred from the base
// directory.
func ProjectNameGiven(cliProjectName string) bool {
	return cliProjectName != "" || os.Getenv(ProjectNameEnv) != ""
}

func ResolveProjectName(baseDir, cliProjectName string) (string, error) {
	if cliProjectName != "" {
		if !IsValidPathElement(cliProjectName) {
			return "", fmt.Errorf("invalid project name %q", cliProjectName)
		}
		return cliProjectName, nil
	}
	if value := os.Getenv(ProjectNameEnv); value != "" {
		if !IsValidPathElement(value) {
			return "", fmt.Errorf("invalid project name %q", value)
		}
		return value, nil
	}
	projectsDir := filepath.Join(baseDir, "projects")
	entries, err := os.ReadDir(projectsDir)
	if err == nil {
		available := make([]string, 0)
		for _, entry := range entries {
			if entry.IsDir() {
				available = append(available, entry.Name())
			}
		}
		if candidates := WithoutSmokeProjects(available); len(candidates) == 1 {
			return candidates[0], nil
		}
		if len(available) > 1 {
			sort.Strings(available)
			list := make([]string, 0, len(available))
			for _, project := range available {
				list = append(list, "  - "+project)
			}
			return "", fmt.Errorf("multiple projects exist in state directory %q; please specify one with --project-name or ROTARI_PROJECT_NAME:\n%s", baseDir, joinLines(list))
		}
	}
	return DefaultProjectName, nil
}

// WithoutSmokeProjects drops each P.smoke whose project P is also among
// names, so a project's smoke runs do not make it one of several projects.
func WithoutSmokeProjects(names []string) []string {
	present := make(map[string]bool, len(names))
	for _, name := range names {
		present[name] = true
	}
	kept := make([]string, 0, len(names))
	for _, name := range names {
		if source, ok := SmokeProjectSource(name); ok && present[source] {
			continue
		}
		kept = append(kept, name)
	}
	return kept
}

// SmokeProjectSource returns P for name P.smoke, the project whose smoke
// runs name holds, and whether name is such a name.
func SmokeProjectSource(name string) (string, bool) {
	source, ok := strings.CutSuffix(name, SmokeProjectSuffix)
	return source, ok && source != ""
}

func joinLines(lines []string) string {
	result := ""
	for index, line := range lines {
		if index > 0 {
			result += "\n"
		}
		result += line
	}
	return result
}
