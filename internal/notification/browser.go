package notification

import (
	"fmt"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// browserBodyLimit bounds a browser notification's body, in characters.
const browserBodyLimit = 1000

// Recordable returns event with only the job and result facts that the
// shared field vocabulary reads, so a kept record carries no environment,
// executor options, or other job settings.
func (event Event) Recordable() Event {
	if event.Job != nil {
		job := *event.Job
		event.Job = &model.JobSpec{ID: job.ID, AttemptID: job.AttemptID, Command: job.Command, WorkingDirectory: job.WorkingDirectory,
			Executor: job.Executor, Name: job.Name, Stage: job.Stage, Tags: job.Tags, ArrayTaskID: job.ArrayTaskID}
	}
	if event.Result != nil {
		result := *event.Result
		event.Result = &model.JobResult{ID: result.ID, AttemptID: result.AttemptID, ExitCode: result.ExitCode, Error: result.Error,
			Command: result.Command, Hosts: result.Hosts, Diagnoses: result.Diagnoses, DiagnosisStatus: result.DiagnosisStatus,
			DiagnosisRules: result.DiagnosisRules, WrittenOverlaps: result.WrittenOverlaps, WrittenOverlapsOmitted: result.WrittenOverlapsOmitted,
			WrittenError: result.WrittenError, MissingWritten: result.MissingWritten,
			RequiredWrittenMissing: result.RequiredWrittenMissing}
	}
	return event
}

// BrowserMessage is one browser notification: an inbox entry and, for a page
// that sees it arrive, a desktop notification.
type BrowserMessage struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	// Link reports whether the message opens its run, which the "link" field
	// selects.
	Link bool `json:"link"`
	// JobID is the job the link opens within the run: the only job of a
	// message about one job. It is empty for several jobs or a run event.
	JobID string `json:"job_id,omitempty"`
}

// NewBrowserMessage renders one run's events with browser settings. Selected
// job failures, then job successes, each up to settings.MaxJobs, and a run
// event become sections of "field name: value" lines in settings.Fields
// order. It reports false when settings select none of the events.
func NewBrowserMessage(events []Event, settings ChannelSettings) (BrowserMessage, bool) {
	var failed, succeeded []Event
	var run *Event
	for index, event := range events {
		if !settings.Includes(event) {
			continue
		}
		switch {
		case IsRunKind(event.Kind):
			run = &events[index]
		case event.JobStatus == model.StatusSuccess:
			if len(succeeded) < settings.MaxJobs {
				succeeded = append(succeeded, event)
			}
		default:
			if len(failed) < settings.MaxJobs {
				failed = append(failed, event)
			}
		}
	}
	jobs := func(count int, outcome string) string {
		if count == 1 {
			return "1 job " + outcome
		}
		return fmt.Sprintf("%d jobs %s", count, outcome)
	}
	var title string
	switch {
	case run != nil:
		outcome := "succeeded"
		if run.Kind == RunContinued {
			outcome = "continued"
		} else if run.Kind == RunInterrupted {
			outcome = "interrupted"
		} else if run.Kind == RunUnresponsive {
			outcome = "unresponsive"
		} else if run.Kind == RunResponsive {
			outcome = "responsive again"
		} else if run.ExitCode != 0 {
			outcome = "failed"
		}
		title = "rotari: run " + outcome
		if len(failed) > 0 {
			title += " (" + jobs(len(failed), "failed") + ")"
		}
	case len(failed) > 0:
		title = "rotari: " + jobs(len(failed), "failed")
	case len(succeeded) > 0:
		title = "rotari: " + jobs(len(succeeded), "succeeded")
	default:
		return BrowserMessage{}, false
	}
	jobEvents := append(append([]Event(nil), failed...), succeeded...)
	jobID := ""
	if run == nil && len(jobEvents) == 1 && jobEvents[0].Job != nil {
		jobID = jobEvents[0].Job.ID
	}
	sections := make([]string, 0, len(jobEvents)+1)
	for _, event := range jobEvents {
		if lines := browserLines(event, settings.Fields); len(lines) > 0 {
			sections = append(sections, strings.Join(lines, "\n"))
		}
	}
	if run != nil {
		lines := browserLines(*run, settings.Fields)
		if run.Interruption != nil {
			lines = append(lines, run.Interruption.Message, run.Interruption.Recovery)
		}
		switch {
		case run.Message != "":
			// Whatever fields are chosen, say what was seen and that it
			// proves nothing.
			lines = append(lines, run.Message)
		case run.Kind == RunUnresponsive:
			// Recorded before events carried their message.
			lines = append(lines, UnresponsiveExplanation(*run))
		}
		if len(lines) > 0 {
			sections = append(sections, strings.Join(lines, "\n"))
		}
	}
	body := []rune(strings.Join(sections, "\n\n"))
	if len(body) > browserBodyLimit {
		body = append(body[:browserBodyLimit-3], []rune("...")...)
	}
	link := false
	for _, name := range settings.Fields {
		link = link || name == "link"
	}
	return BrowserMessage{Title: title, Body: string(body), Link: link, JobID: jobID}, true
}

// NewStickyMessage renders a sticky note that was explicitly sent to the inbox.
func NewStickyMessage(page, text string) BrowserMessage {
	body := "Page: " + page + "\n\n" + text
	runes := []rune(body)
	if len(runes) > browserBodyLimit {
		runes = append(runes[:browserBodyLimit-3], []rune("...")...)
	}
	return BrowserMessage{Title: "rotari: new sticky note", Body: string(runes)}
}

// browserLines writes event's selected fields as "field name: value" lines.
// A run's status is its outcome, as in the title, and a command is one line
// of space-separated arguments.
func browserLines(event Event, fields []string) []string {
	lines := make([]string, 0, len(fields))
	for _, name := range fields {
		if name == "link" {
			continue
		}
		label := strings.ReplaceAll(name, "_", " ") + ": "
		if name == "run_status" && event.Kind == RunFinished {
			status := "success"
			if event.ExitCode != 0 {
				status = "failed"
			}
			lines = append(lines, label+status)
			continue
		}
		for _, field := range eventFields(event, name, event.Successes, event.Failures, "", "") {
			value := FormatValue(field.Value)
			if command, ok := field.Value.([]string); ok && name == "command" {
				value = strings.Join(command, " ")
			}
			lines = append(lines, label+value)
		}
	}
	return lines
}

// UnresponsiveExplanation says what a run.unresponsive event saw: which host
// stopped writing the heartbeat and for how long, and that the run may still
// be running, so it must be checked before it is unlocked.
func UnresponsiveExplanation(event Event) string {
	host := event.Host
	if host == "" {
		host = "an unknown host"
	}
	silent := fmt.Sprintf("%ds", event.SilentSeconds)
	if event.SilentSeconds >= 60 {
		silent = fmt.Sprintf("%dm", event.SilentSeconds/60)
	}
	return fmt.Sprintf("No heartbeat from %s for %s. The run may have stopped, or its host may be unreachable or suspended; check on %s before running rotari unlock.", host, silent, host)
}

// UnresponsiveCheckExplanation is UnresponsiveExplanation for a run whose
// coordinator's process ID, and allocation when it ran in one, are known: it
// says that the coordinator's death is not established, how to check, and
// not to unlock or resubmit on this notice alone.
func UnresponsiveCheckExplanation(event Event, pid int, scheduler *model.SchedulerJob) string {
	host := event.Host
	if host == "" {
		host = "its host"
	}
	silent := fmt.Sprintf("%ds", event.SilentSeconds)
	if event.SilentSeconds >= 60 {
		silent = fmt.Sprintf("%dm", event.SilentSeconds/60)
	}
	checks := []string{}
	if pid > 0 {
		checks = append(checks, fmt.Sprintf("ssh %s ps -p %d", host, pid))
	}
	if command := schedulerCheck(scheduler); command != "" {
		checks = append(checks, command)
	}
	check := "check on " + host
	if len(checks) > 0 {
		check = "check with " + strings.Join(checks, " and ")
	}
	return fmt.Sprintf("No heartbeat from %s for %s. The coordinator's death is not established: it may still be running, or its host may be unreachable or suspended, or the shared file system stalled. Before acting, %s. Do not run rotari unlock or resubmit its jobs on this notice alone.", host, silent, check)
}

// ResponsiveExplanation says that an unresponsive run's heartbeat moved
// again.
func ResponsiveExplanation(event Event) string {
	host := event.Host
	if host == "" {
		host = "its host"
	}
	return fmt.Sprintf("The run's coordinator on %s writes its heartbeat again; the run is still active.", host)
}

// schedulerCheck is the command that shows the allocation a coordinator ran
// in, or "" when it ran in none rotari recognizes.
func schedulerCheck(scheduler *model.SchedulerJob) string {
	// The ID comes from the coordinator's environment; quote nothing odd
	// into a command for someone to paste.
	if scheduler == nil || scheduler.JobID == "" || strings.Trim(scheduler.JobID, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-[]") != "" || len(scheduler.JobID) > 64 {
		return ""
	}
	switch scheduler.Name {
	case "Slurm":
		return "squeue -j " + scheduler.JobID
	case "PBS":
		return "qstat " + scheduler.JobID
	case "LSF":
		return "bjobs " + scheduler.JobID
	case "SGE":
		return "qstat -j " + scheduler.JobID
	}
	return ""
}
