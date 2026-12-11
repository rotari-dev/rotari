package projectrun

import (
	"slices"

	"github.com/rotari-dev/rotari/internal/artifact"
	"github.com/rotari-dev/rotari/internal/artifactsource"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/sourcerev"
)

// UncommittedFile is a file an executed job runs as code whose content the
// run's source record would not hold.
type UncommittedFile struct {
	Path string `json:"path" jsonschema:"absolute path of the file"`
	Root string `json:"root" jsonschema:"repository the file is in"`
	VCS  string `json:"vcs" jsonschema:"git or jj"`
	// State is a sourcerev file state: untracked, ignored, modified, or
	// unknown.
	State string `json:"state" jsonschema:"untracked, ignored, or modified, which the recorded commit does not hold; or unknown, when the repository could not be checked"`
	Error string `json:"error,omitempty" jsonschema:"why the repository could not be checked"`
	// JobIDs are the executed jobs that run the file, in queue order.
	JobIDs []string `json:"job_ids" jsonschema:"executed jobs that run the file"`
}

// UncommittedCode returns the files the executed jobs of planned run as
// code, as artifact.CodeFiles finds them, that the source record of a run
// started now would not hold (sourcerev.CheckFiles). Each job's working
// directory is resolved on cwd, the working directory a run started now
// would have, as the run resolves it. A run preview reports these files; a
// run does not check them. Checking a jj repository snapshots its working
// copy, as recording the run's source does.
func UncommittedCode(planned PlannedRun, cwd string) []UncommittedFile {
	read := artifactsource.NewCache().Script
	var files []string
	jobIDs := map[string][]string{}
	for _, job := range model.QueueToJobs(planned.Queue.Commands) {
		if !planned.Plan.Execute[job.ID] {
			continue
		}
		code := artifact.CodeFiles(artifact.Job{
			Command: job.Command, Environment: job.Environment,
			WorkingDirectory: resolveWorkingDirectory(cwd, job.WorkingDirectory),
		}, read)
		for _, file := range code {
			if _, ok := jobIDs[file]; !ok {
				files = append(files, file)
			}
			if !slices.Contains(jobIDs[file], job.ID) {
				jobIDs[file] = append(jobIDs[file], job.ID)
			}
		}
	}
	uncommitted := []UncommittedFile{}
	for _, state := range sourcerev.CheckFiles(files) {
		uncommitted = append(uncommitted, UncommittedFile{
			Path: state.Path, Root: state.Root, VCS: state.VCS, State: state.State, Error: state.Error,
			JobIDs: jobIDs[state.Path],
		})
	}
	return uncommitted
}
