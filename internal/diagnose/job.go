package diagnose

import (
	"regexp"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

type Job struct {
	JobID    string
	ExitCode *int
	Error    string
	Log      string
	Slurm    *model.SlurmEvidence
}

func DiagnoseDefault(job Job) []model.RuleDiagnosis {
	if job.Slurm != nil && job.Slurm.Memory != nil && job.Slurm.Memory.IsOutOfMemory() {
		evidence := job.Slurm.Memory.Summary()
		if evidence == "" {
			evidence = "sacct reported OUT_OF_MEMORY"
		}
		return []model.RuleDiagnosis{{
			Name: "Slurm memory limit exceeded", Evidence: evidence,
			Suggestion: "Request more Slurm memory with the appropriate scheduler option or reduce memory use; inspect sacct for the job state and peak memory.",
			Kinds:      oomKind,
		}}
	}
	rules := DefaultRules()
	diagnoses := Diagnose(job.Error, job.Log, rules)
	// A cancel explains its own exit code, so the code says nothing more.
	if len(diagnoses) == 0 && job.ExitCode != nil && !model.IsCancelledError(job.Error) {
		return DiagnoseExitCode(*job.ExitCode, rules)
	}
	return diagnoses
}

// omittedLogMarker starts a log that TailLog shortened.
const omittedLogMarker = "[earlier log output omitted]"

func TailLog(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return omittedLogMarker + "\n" + value[len(value)-limit:]
}

// streamHeader is the line that introduces each stream of a job that keeps
// stdout and stderr separately, in the log read for diagnosis.
var streamHeader = regexp.MustCompile(`^--- (stdout|stderr) ---$`)

// LastOutputLine returns the last nonblank line of log, without ANSI
// escapes, surrounding whitespace, or text a carriage return overwrote. It
// skips the lines TailLog and the stream headers add, which are not output.
func LastOutputLine(log string) string {
	lines := strings.Split(log, "\n")
	for index := len(lines) - 1; index >= 0; index-- {
		line := ansiEscapeSequence.ReplaceAllString(lines[index], "")
		segments := strings.Split(line, "\r")
		line = ""
		for segment := len(segments) - 1; segment >= 0 && line == ""; segment-- {
			line = strings.TrimSpace(segments[segment])
		}
		if line == "" || line == omittedLogMarker || streamHeader.MatchString(line) {
			continue
		}
		return line
	}
	return ""
}
