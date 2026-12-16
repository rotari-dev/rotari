package written

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/pathglob"
)

// The variables, besides a job's own --env and matrix variables, that its
// output declarations may name: the task ID of an array task and the
// attempt's job directory, the ROTARI_JOB_DIR its command sees.
const (
	ArrayTaskVariable = model.EnvArrayTaskID
	JobDirVariable    = model.EnvJobDir
)

// Declared is one job's output declarations after expansion, in declared
// order: Expected warn when missing, Required fail the job.
type Declared struct {
	Expected []string
	Required []string
}

// Patterns returns the expected then the required patterns.
func (declared Declared) Patterns() []string {
	return append(append([]string(nil), declared.Expected...), declared.Required...)
}

// Empty reports whether the job declares no output.
func (declared Declared) Empty() bool {
	return len(declared.Expected)+len(declared.Required) == 0
}

// declarationVariable is a plain $NAME or ${NAME} in a declared pattern.
var declarationVariable = regexp.MustCompile(`\$(\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))`)

// ExpandDeclarations expands job's declared output patterns with exactly the
// variables `add --help` documents: the job's --env and matrix variables
// (job.Environment as queued, before a run adds its own), ArrayTaskVariable
// for an array task, and JobDirVariable as jobDir, joined literally (its
// glob characters escaped). jobDir is the attempt's directory when judging
// an attempt; before an attempt exists, a caller that needs a directory
// (watches, collisions) passes the job's directory in the run, which holds
// every attempt's. An empty jobDir, as before the run exists, leaves
// JobDirVariable unexpanded. A reference to
// any other variable, such as PWD or one the job would only inherit, is an
// error, so a run refuses it before it is accepted rather than looking for
// the reference literally.
func ExpandDeclarations(job model.JobSpec, jobDir string) (Declared, error) {
	if len(job.ExpectWritten)+len(job.RequireWritten) == 0 {
		return Declared{}, nil
	}
	variables := make(map[string]string)
	for _, entry := range job.Environment {
		if name, value, ok := strings.Cut(entry, "="); ok {
			variables[name] = value
		}
	}
	if job.ArrayTaskID != nil {
		variables[ArrayTaskVariable] = strconv.Itoa(*job.ArrayTaskID)
	}
	expand := func(patterns []string) ([]string, error) {
		if len(patterns) == 0 {
			return nil, nil
		}
		expanded := make([]string, len(patterns))
		for index, pattern := range patterns {
			var unknown string
			expanded[index] = declarationVariable.ReplaceAllStringFunc(pattern, func(reference string) string {
				match := declarationVariable.FindStringSubmatch(reference)
				name := match[2] + match[3]
				if value, ok := variables[name]; ok {
					return value
				}
				if name == JobDirVariable {
					if jobDir == "" {
						return reference
					}
					return pathglob.QuoteMeta(jobDir)
				}
				if unknown == "" {
					unknown = name
				}
				return reference
			})
			if unknown != "" {
				return nil, fmt.Errorf("job %s output pattern %q uses $%s, which is not one of the job's --env or matrix variables, $%s, or $%s", job.ID, pattern, unknown, ArrayTaskVariable, JobDirVariable)
			}
			if expanded[index] != pattern {
				// A value such as "." or "out/" leaves "./" or "//" in the
				// pattern, which the files a job wrote, listed cleaned,
				// would never match.
				expanded[index] = path.Clean(expanded[index])
			}
		}
		return expanded, nil
	}
	expected, err := expand(job.ExpectWritten)
	if err != nil {
		return Declared{}, err
	}
	required, err := expand(job.RequireWritten)
	if err != nil {
		return Declared{}, err
	}
	return Declared{Expected: expected, Required: required}, nil
}

// WatchDirectories returns the directories declared's patterns need
// watched, each the literal directory before the pattern's first glob
// character, absolute or relative to the job's working directory, and the
// patterns with no such directory, which need a covering run --watch-dir.
// A pattern whose directory still names a variable is in neither.
func (declared Declared) WatchDirectories() (directories, undirected []string) {
	seen := make(map[string]bool)
	for _, pattern := range declared.Patterns() {
		directory := DeclaredDirectory(pattern)
		switch {
		case directory == ".":
			undirected = append(undirected, pattern)
		case strings.Contains(directory, "$"):
		case !seen[directory]:
			seen[directory] = true
			directories = append(directories, directory)
		}
	}
	return directories, undirected
}

// joinLiteral joins a relative pattern to a working directory, which it
// escapes so that the directory matches only itself.
func joinLiteral(directory, pattern string) string {
	return pathglob.QuoteMeta(filepath.ToSlash(filepath.Clean(directory))) + "/" + path.Clean(filepath.ToSlash(pattern))
}

// Judge checks the files the wrapper of an attempt in attemptDir found for
// its output searches (CheckSearched) against its expanded declarations and
// returns the verdict a run records for it (model.OutputCheck), naming each
// missing pattern as declared: expected and required are the patterns as
// declared, in the order declared holds their expansions. A listing that
// cannot be read or is incomplete is the verdict's Error, and then every
// required pattern counts as missing. The run's after-attempt check and
// smoke verdicts read this one judgement.
func Judge(attemptDir, workingDirectory string, expected, required []string, declared Declared) model.OutputCheck {
	missing, checkErr := CheckSearched(attemptDir, workingDirectory, declared.Patterns())
	return judge(missing, checkErr, expected, required, declared)
}

// JudgeWatched checks the run-level --expect-written patterns against the
// attempt's watched-directory listing (CheckExpected), which those patterns
// are not searched for, and returns the verdict as Judge does.
func JudgeWatched(attemptDir, workingDirectory string, expected []string) model.OutputCheck {
	missing, checkErr := CheckExpected(attemptDir, workingDirectory, expected)
	return judge(missing, checkErr, expected, nil, Declared{Expected: expected})
}

func judge(missing []string, checkErr error, expected, required []string, declared Declared) model.OutputCheck {
	missingCounts := make(map[string]int, len(missing))
	for _, pattern := range missing {
		missingCounts[pattern]++
	}
	var check model.OutputCheck
	for index, pattern := range declared.Expected {
		if missingCounts[pattern] > 0 {
			check.MissingExpected = append(check.MissingExpected, expected[index])
			missingCounts[pattern]--
		}
	}
	for index, pattern := range declared.Required {
		if missingCounts[pattern] > 0 {
			check.MissingRequired = append(check.MissingRequired, required[index])
			missingCounts[pattern]--
		}
	}
	if checkErr != nil {
		check.Error = checkErr.Error()
		if len(required) > 0 {
			check.MissingRequired = append([]string(nil), required...)
		}
	}
	return check
}
