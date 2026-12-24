package jobstatus

import (
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// Timestamps returns a job's submitted and finished times. A carried result
// uses timestamps from its origin; a job executed in this run uses only its
// own latest attempt's, read from jobDir as state.LatestAttempt returns it.
func Timestamps(runDir, jobDir string, origin *model.JobOrigin, carried bool) (submittedAt, finishedAt string) {
	if !carried || origin == nil {
		return state.ResolveAttemptTimestamp(jobDir, "submitted_at"), state.ResolveAttemptTimestamp(jobDir, "finished_at")
	}
	return resolveOriginTimestamps(origin.SubmittedAt, origin.FinishedAt, origin, func(runID, sourceJobID string) (string, string) {
		sourceRunDir, err := state.SafeJoin(filepath.Dir(runDir), runID)
		if err != nil {
			return "", ""
		}
		return state.ReadJobTimestamp(sourceRunDir, sourceJobID, "submitted_at"), state.ReadJobTimestamp(sourceRunDir, sourceJobID, "finished_at")
	})
}

// StartedAt returns when the attempt Timestamps reads started running: the
// started_at its wrapper recorded in status.json, or "" when it recorded
// none. attempt is the job's latest attempt in runDir, already read; a
// carried result reads the attempt that produced it instead, as FilterJob
// does.
func StartedAt(runDir string, attempt Attempt, origin *model.JobOrigin, carried bool) string {
	if !carried || origin == nil {
		if !attempt.HasWrapper {
			return ""
		}
		return attempt.Wrapper.StartedAt
	}
	dir, err := ResultAttemptDir(filepath.Dir(runDir), *origin)
	if err != nil || dir == "" {
		return ""
	}
	return state.ResolveAttemptTimestamp(dir, "started_at")
}

// RunStart returns the time an attempt's run time is measured from: started,
// the start its wrapper recorded, or submitted when it recorded none, as for
// an attempt not started yet or one recorded before the finished status kept
// the start. Time spent waiting after submission, such as for a scheduler or
// an array's concurrency limit, is not run time. Every view of a job's
// elapsed time, `show`, `jobs`, and the Web UI, starts it here.
func RunStart(started, submitted string) string {
	if started != "" {
		return started
	}
	return submitted
}

// RunTime is how long a job has run and, while it runs, how long ago it last
// wrote output.
type RunTime struct {
	// Elapsed runs from the start (RunStart) to the finish, or to now while
	// the job runs. It is negative when either end is unknown.
	Elapsed time.Duration
	// Running is true for a submitted job that has not finished.
	Running bool
	// Quiet is, for a running job, how long ago it last wrote output. It is
	// negative when the job has written none, or is not running.
	Quiet time.Duration
}

// MeasureRunTime measures the attempt in jobDir, of the run in runDir, from
// its start (RunStart) and finish times; a zero time is unknown. Every view
// of a job's run time, `show` and `jobs` alike, measures through it. The last
// output is a file's modification time, so it is corrected for a file server
// whose clock is off (state.FileClockOffset).
func MeasureRunTime(runDir, jobDir string, start, finished time.Time, done bool, now time.Time) RunTime {
	elapsed := Elapsed(start, finished, done, now)
	if elapsed < 0 || done {
		return RunTime{Elapsed: elapsed, Quiet: -1}
	}
	runTime := RunTime{Elapsed: elapsed, Running: true, Quiet: -1}
	if lastOutput, ok := LastOutputAt(jobDir); ok {
		runTime.Quiet = max(now.Sub(lastOutput.Add(state.FileClockOffset(runDir))), 0)
	}
	return runTime
}

// Elapsed is how long a job has run: from its start (RunStart) to its
// finish, or to now while it runs. It is negative when either end is
// unknown (a zero time).
func Elapsed(start, finished time.Time, done bool, now time.Time) time.Duration {
	if start.IsZero() || (done && finished.IsZero()) {
		return -1
	}
	if done {
		return finished.Sub(start)
	}
	return now.Sub(start)
}

// Execution returns the hosts attempt ran on and how long it ran, as
// MeasureRunTime measures it: from the start its wrapper recorded in
// status.json to finishedAt, or to now while the attempt has not finished.
// A finished Slurm attempt whose wrapper recorded no host or start uses
// Slurm's single allocated node and elapsed time, which also leave out time
// waiting in the queue. ok is false when the hosts or the run time are
// unknown.
//
// A host is named as the scheduler knows it: an attempt whose wrapper ran
// on one Slurm node is on that node's Slurm name (SLURMD_NODENAME), not the
// hostname, which can be a fully qualified name, so that an attempt with
// a wrapper record and one with only Slurm's accounting count on the same
// host, under the name --exclude, --nodelist, and sinfo use. Hostname gives
// the host's own name.
func Execution(attempt Attempt, finishedAt string, now time.Time) (hosts []string, elapsed time.Duration, ok bool) {
	if attempt.HasWrapper && len(attempt.Wrapper.Hosts) > 0 && attempt.Wrapper.StartedAt != "" {
		if finishedAt == "" {
			finishedAt = attempt.Wrapper.FinishedAt
		}
		start, startErr := parseRecordedTime(attempt.Wrapper.StartedAt)
		finished, finishedErr := parseRecordedTime(finishedAt)
		if startErr == nil && finishedErr == nil {
			if elapsed := Elapsed(start, finished, attempt.Finished(), now); elapsed >= 0 {
				if node := slurmNode(attempt); node != "" {
					return []string{node}, elapsed, true
				}
				return slices.Clone(attempt.Wrapper.Hosts), elapsed, true
			}
		}
	}
	if slurm := attempt.Slurm; attempt.Finished() && slurm != nil && slurm.ElapsedSeconds != nil && *slurm.ElapsedSeconds >= 0 {
		if node := slurm.SingleNode(); node != "" {
			return []string{node}, time.Duration(*slurm.ElapsedSeconds) * time.Second, true
		}
	}
	return nil, -1, false
}

// slurmNode is the Slurm name of the single node attempt's wrapper ran on,
// "" when it ran elsewhere or on several hosts: SLURMD_NODENAME as the
// wrapper recorded it, else, for a wrapper that recorded none (one older
// than that record), the single node of Slurm's accounting of the attempt.
func slurmNode(attempt Attempt) string {
	if !attempt.HasWrapper || len(attempt.Wrapper.Hosts) != 1 {
		return ""
	}
	if node := (model.SlurmAllocation{NodeList: attempt.Wrapper.SlurmNode}).SingleNode(); node != "" {
		return node
	}
	if attempt.Slurm != nil {
		return attempt.Slurm.SingleNode()
	}
	return ""
}

// Hostname is the host's own name for the single host attempt's wrapper ran
// on, when Execution names that host otherwise (its Slurm name); "" when
// the two are the same or there is no such host.
func Hostname(attempt Attempt) string {
	node := slurmNode(attempt)
	if node == "" || attempt.Wrapper.Hosts[0] == node {
		return ""
	}
	return attempt.Wrapper.Hosts[0]
}

// LastOutputAt returns when the attempt in jobDir last wrote to its output
// logs, the latest modification time of its merged or separate stdout and
// stderr files, and false when it has written none. A running job whose last
// output is long past may be stuck. Logs an executor keeps on another host
// are not seen.
func LastOutputAt(jobDir string) (time.Time, bool) {
	var latest time.Time
	for _, name := range []string{"output", state.StdoutFileName, state.StderrFileName} {
		path, err := state.ValidatedStateFile(jobDir, name)
		if err != nil {
			continue
		}
		// codeql[go/path-injection]: path is returned by ValidatedStateFile for a fixed state file.
		info, err := os.Stat(path)
		if err != nil || info.Size() == 0 {
			continue
		}
		if info.ModTime().After(latest) {
			latest = info.ModTime()
		}
	}
	return latest, !latest.IsZero()
}

type originTimestampSource func(runID, jobID string) (submittedAt, finishedAt string)

func resolveOriginTimestamps(submittedAt, finishedAt string, origin *model.JobOrigin, source originTimestampSource) (string, string) {
	if origin == nil || (submittedAt != "" && finishedAt != "") {
		return submittedAt, finishedAt
	}
	if submittedAt == "" {
		submittedAt = origin.SubmittedAt
	}
	if finishedAt == "" {
		finishedAt = origin.FinishedAt
	}
	if submittedAt == "" || finishedAt == "" {
		sourceSubmitted, sourceFinished := source(origin.RunID, origin.JobID)
		if submittedAt == "" {
			submittedAt = sourceSubmitted
		}
		if finishedAt == "" {
			finishedAt = sourceFinished
		}
	}
	return submittedAt, finishedAt
}
