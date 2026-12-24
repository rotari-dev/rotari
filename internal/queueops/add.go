package queueops

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// AddInputError reports an invalid add request, rather than a failure to
// read or write project state.
type AddInputError struct{ error }

func (err AddInputError) Unwrap() error { return err.error }

// Add appends commands to the project queue and returns just those commands
// with their allocated IDs. A non-nil array makes each command an array job.
func (editor Editor) Add(baseDir, projectName string, commands []model.QueuedCommand, array *model.ArraySpec) ([]model.QueuedCommand, error) {
	if projectName == "" || len(commands) == 0 {
		return nil, AddInputError{errors.New("project name and command are required")}
	}
	commands = append([]model.QueuedCommand(nil), commands...)
	for index := range commands {
		if array != nil {
			commands[index].Array = array
		}
		if err := model.ValidateEnvironment(commands[index].Environment); err != nil {
			return nil, AddInputError{fmt.Errorf("invalid environment: %w", err)}
		}
	}
	paths, err := state.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		return nil, err
	}
	var warnings []string
	var drift *envDriftCheck
	var collisionQueue model.Queue
	err = project.CreateQueueGuarded(paths, editor.Guard, func(queue *model.Queue) error {
		taken := takenJobKeys(queue.Commands, commands)
		for index := range commands {
			if commands[index].Executor != "" && !editor.Executors.Known(commands[index].Executor) {
				return AddInputError{fmt.Errorf("unsupported executor: %s", commands[index].Executor)}
			}
			id, err := newUnusedJobID(editor.NewJobID, taken)
			if err != nil {
				return err
			}
			commands[index].ID = id
		}
		if err := model.ValidateReservedNames(commands); err != nil {
			return AddInputError{err}
		}
		combined := append(append([]model.QueuedCommand(nil), queue.Commands...), commands...)
		if err := ValidateJobs(model.Queue{Commands: combined}); err != nil {
			return AddInputError{err}
		}
		// A task dependency on a job already queued must match it now; one on
		// a job added later is checked when that job is added and when the
		// run starts.
		if err := model.ValidateTaskDependencies(combined, true); err != nil {
			return AddInputError{fmt.Errorf("invalid dependencies: %w", err)}
		}
		// Dependencies may refer to jobs added later, so only duplicate names are checked here.
		for _, command := range commands {
			if command.Name != "" {
				for _, existing := range queue.Commands {
					if existing.Name == command.Name {
						return AddInputError{fmt.Errorf("invalid dependencies: duplicate job name: %s", command.Name)}
					}
				}
			}
		}
		if editor.Warn != nil {
			var err error
			warnings, err = duplicateAddWarnings(*queue, commands)
			if err != nil {
				return err
			}
			ids := make([]string, 0, len(commands))
			for _, command := range commands {
				ids = append(ids, command.ID)
			}
			outputWarnings, err := written.QueueDeclaredCollisions(model.Queue{Commands: combined}, projectName, paths.BaseDir, time.Now(), ids...)
			if err != nil {
				return fmt.Errorf("check declared output collisions: %w", err)
			}
			warnings = append(warnings, outputWarnings...)
			warnings = append(warnings, unexpandedVariableWarning(commands)...)
			drift = newEnvDriftCheck(projectName, commands)
			drift.findIn(projectName, queue.Commands)
		}
		queue.Commands = append(queue.Commands, commands...)
		collisionQueue = *queue
		return nil
	})
	if err != nil {
		return nil, err
	}
	if err := editor.registerBaseDir(paths.BaseDir); err != nil {
		return nil, err
	}
	if drift != nil {
		// Other projects are read after this project's lock is released.
		warnings = append(warnings, drift.findInOtherProjects(paths.BaseDir, time.Now())...)
		warnings = append(warnings, drift.warnings()...)
	}
	if editor.Warn != nil {
		ids := make([]string, 0, len(commands))
		for _, command := range commands {
			ids = append(ids, command.ID)
		}
		warnings = append(warnings, DeclaredOutputCollisionWarnings(paths.BaseDir, projectName, collisionQueue, ids, time.Now())...)
	}
	for _, warning := range warnings {
		editor.Warn(warning)
	}
	return commands, nil
}

// DuplicateCommandWarning starts the warning that add gives when a job it
// adds has the same command as another queued job.
const DuplicateCommandWarning = "warning: the same command is queued more than once. Did you accidentally add it twice?"

// duplicateAddWarnings compares execution units using the same fingerprints
// as run matching. Only groups touched by this add are reported, once each,
// in added-unit order. Existing, unrelated duplicates are left alone.
func duplicateAddWarnings(queue model.Queue, commands []model.QueuedCommand) ([]string, error) {
	added, err := model.QueueFingerprintJobs(model.Queue{Commands: commands})
	if err != nil {
		return nil, err
	}
	combined := model.Queue{Commands: append(append([]model.QueuedCommand(nil), queue.Commands...), commands...)}
	jobs, err := model.QueueFingerprintJobs(combined)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string)
	for _, job := range model.QueueToJobs(combined.Commands) {
		names[job.ID] = job.Name
	}
	groups := make(map[string][]string)
	for _, job := range jobs {
		label := fmt.Sprintf("job_id=%s", job.ID)
		if names[job.ID] != "" {
			label += fmt.Sprintf(" job_name=%q", names[job.ID])
		}
		groups[job.Fingerprint] = append(groups[job.Fingerprint], label)
	}
	var warnings []string
	seen := make(map[string]bool)
	for _, job := range added {
		if group := groups[job.Fingerprint]; len(group) > 1 && !seen[job.Fingerprint] {
			warnings = append(warnings, DuplicateCommandWarning+" "+strings.Join(group, "; "))
			seen[job.Fingerprint] = true
		}
	}
	return warnings, nil
}

// takenJobKeys returns the IDs and the job, stage, and matrix names of the
// commands, which a new job ID must not equal: a dependency may name either.
func takenJobKeys(groups ...[]model.QueuedCommand) map[string]bool {
	taken := make(map[string]bool)
	for _, commands := range groups {
		for _, command := range commands {
			for _, key := range []string{command.ID, command.Name, command.Stage} {
				if key != "" {
					taken[key] = true
				}
			}
			if command.Matrix != nil && command.Matrix.BaseName != "" {
				taken[command.Matrix.BaseName] = true
			}
		}
	}
	return taken
}

// newUnusedJobID returns a new job ID that taken does not hold, and adds it.
func newUnusedJobID(newJobID func() string, taken map[string]bool) (string, error) {
	const attempts = 100
	for range attempts {
		id := newJobID()
		if !taken[id] {
			taken[id] = true
			return id, nil
		}
	}
	return "", fmt.Errorf("could not generate a job ID unused in the queue after %d attempts", attempts)
}
