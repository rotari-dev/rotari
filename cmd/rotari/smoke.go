package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/state"
)

// smokeFlags are run's --smoke flags.
type smokeFlags struct {
	enabled, thenRun *bool
	env              stringSliceFlag
	executorOptions  stringSliceFlag
	timeout          *string
}

// smokeOnlyFlags take effect only with --smoke.
var smokeOnlyFlags = []string{"then-run", "smoke-env", "smoke-executor-option", "smoke-timeout"}

func cliSmokeFlags(fs *flag.FlagSet) *smokeFlags {
	flags := &smokeFlags{enabled: cliBool(fs, "smoke", false), thenRun: cliBool(fs, "then-run", false)}
	cliValue(fs, &flags.env, "smoke-env")
	cliValue(fs, &flags.executorOptions, "smoke-executor-option")
	flags.timeout = cliString(fs, "smoke-timeout", "")
	return flags
}

// settings returns the [smoke] config section with the flags' overrides,
// checked for a run that watches directories when watching is set. Without
// --smoke, a smoke-only flag is an error.
func (flags *smokeFlags) settings(fs *flag.FlagSet, watching bool) (smoke.Settings, error) {
	if !*flags.enabled {
		for _, name := range smokeOnlyFlags {
			if cliOptionSet(fs, name) {
				return smoke.Settings{}, fmt.Errorf("--%s needs --smoke", name)
			}
		}
		return smoke.Settings{}, nil
	}
	settings, err := smoke.LoadConfig(cliConfigLayers, cliConfig[smoke.ConfigSection])
	if err != nil {
		return smoke.Settings{}, err
	}
	settings = settings.Apply(smoke.Overrides{Env: flags.env, ExecutorOptions: flags.executorOptions, Timeout: *flags.timeout})
	return settings, settings.Validate(watching)
}

// smokePreview is what a dry run of a smoke run adds to its plan: the trial
// that would run first.
type smokePreview struct {
	Project  string         `json:"project"`
	Settings smoke.Settings `json:"settings"`
	ThenRun  bool           `json:"then_run"`
	// Try are the IDs of the jobs the trial would run.
	Try []string `json:"try"`
}

// planSmokeTrial plans request's real run in sourcePaths' project and its
// trial, as the smoke run's supervisor will.
func planSmokeTrial(sourcePaths state.ProjectPaths, request projectrun.PlanRequest, ifRevision string, settings smoke.Settings) (smoke.Trial, error) {
	return smoke.Plan(projectRunner(), sourcePaths, request, ifRevision, settings)
}

// createRunProject creates the project directory a supervisor needs before it
// starts, for a run into a project that may not exist yet: a smoke project or
// a --to-project destination. A synchronous start would also create it when
// it reserves its attachment, but an --async start reserves none.
func createRunProject(paths state.ProjectPaths) error {
	if err := os.MkdirAll(paths.ProjectDir, state.DirectoryMode()); err != nil {
		return fmt.Errorf("failed to create project %q: %w", paths.ProjectName, err)
	}
	return nil
}

// readSmokeRecord reads the smoke record of paths' run runID, nil for a run
// that is no smoke run.
func readSmokeRecord(paths state.ProjectPaths, runID string) (*smoke.Record, error) {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		return nil, err
	}
	record, err := smoke.ReadRecord(runDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read the smoke record of run %s: %w", runID, err)
	}
	return record, nil
}

// smokeFailed reports whether a finished smoke run fails its command: a job
// failed or was not judged, or the real run it was to start did not start.
func smokeFailed(record *smoke.Record) bool {
	return record != nil && (!record.Passed || record.ThenRunError != "")
}

// smokeSourcePaths returns the paths of the project record tried, in the
// basedir of paths.
func smokeSourcePaths(paths state.ProjectPaths, record *smoke.Record) (state.ProjectPaths, error) {
	if record.SourceProject == "" {
		return state.ProjectPaths{}, errors.New("the smoke record names no project")
	}
	return state.ResolveProjectPaths(paths.BaseDir, record.SourceProject)
}

// formatSmokeResult describes a finished smoke run's verdicts for `run` and
// `wait`: each job's result and log, why a failed job failed, and the real
// run --then-run started.
func formatSmokeResult(paths state.ProjectPaths, record *smoke.Record) string {
	var out bytes.Buffer
	title := green("=== Smoke run passed ===")
	if !record.Passed {
		title = red("=== Smoke run failed ===")
	}
	fmt.Fprintf(&out, "\n%s\n  %s %s\n", title, cyan("Smoke run of:"), record.SourceProject)
	if record.Error != "" {
		fmt.Fprintf(&out, "  %s %s\n", red("Error:"), record.Error)
	} else if !record.Finished {
		fmt.Fprintf(&out, "  %s the run ended before its jobs were judged\n", red("Error:"))
	}
	for _, job := range record.Jobs {
		verdict := green("PASS")
		if !job.Passed {
			verdict = red("FAIL")
		}
		fmt.Fprintf(&out, "  %s %s", verdict, job.ID)
		if job.Name != "" {
			fmt.Fprintf(&out, " (%s)", job.Name)
		}
		fmt.Fprintf(&out, " %s", job.Status)
		if job.ExitCode != nil {
			fmt.Fprintf(&out, ", exit %d", *job.ExitCode)
		}
		fmt.Fprintln(&out)
		for _, log := range job.Logs {
			fmt.Fprintf(&out, "    log: %s\n", log)
		}
		if job.Cause != "" {
			fmt.Fprintf(&out, "    cause: %s\n", job.Cause)
		}
		if job.Evidence != "" {
			fmt.Fprintf(&out, "    e.g. %s\n", truncateText(job.Evidence, failureEvidenceLimit))
		}
		if job.Suggestion != "" {
			fmt.Fprintf(&out, "    fix: %s\n", job.Suggestion)
		}
		if len(job.MissingWritten) > 0 {
			fmt.Fprintf(&out, "    wrote nothing matching: %s\n", strings.Join(job.MissingWritten, ", "))
		}
		if job.WrittenNote != "" {
			fmt.Fprintf(&out, "    written files: %s\n", job.WrittenNote)
		}
	}
	switch {
	case record.ThenRunID != "":
		fmt.Fprintf(&out, "  %s %s started in project %s\n", cyan("Real run:"), record.ThenRunID, record.SourceProject)
		if source, err := smokeSourcePaths(paths, record); err == nil {
			fmt.Fprintf(&out, "%s\n  rotari wait %s--run-id %s\n", cyan("Wait for it:"), runHintLocation(source), executor.ShellQuote(record.ThenRunID))
		}
	case record.ThenRunError != "":
		fmt.Fprintf(&out, "  %s not started: %s\n", red("Real run:"), record.ThenRunError)
	case record.ThenRun && record.Finished:
		fmt.Fprintf(&out, "  %s not started, as not every job passed\n", red("Real run:"))
	}
	return out.String()
}
