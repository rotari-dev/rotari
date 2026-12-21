package notification

import (
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/written"
)

type Field struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

type PayloadEvent struct {
	Event        EventKind              `json:"event"`
	Fields       []Field                `json:"fields"`
	Interruption *model.RunInterruption `json:"interruption,omitempty"`
	// Message explains an unresponsive or responsive run, whatever fields
	// are selected.
	Message string `json:"message,omitempty"`
}

type Payload struct {
	SchemaVersion int            `json:"schema_version"`
	CreatedAt     string         `json:"created_at"`
	Events        []PayloadEvent `json:"events"`
	OmittedJobs   int            `json:"omitted_jobs,omitempty"`
}

// WebBaseDirRoutePrefix is the Web UI path prefix that serves one basedir as
// WebBaseDirRoutePrefix + WebBaseDirID(baseDir) + "/".
const WebBaseDirRoutePrefix = "/_basedir/"

// WebBaseDirID returns the Web UI route ID of baseDir, an absolute, clean path.
func WebBaseDirID(baseDir string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(baseDir))
}

// NewPayload builds the webhook payload for batch. webURL is the root of the
// rotari web server; links open the run under baseDir's route because one
// notifications.toml can serve runs of any basedir.
func NewPayload(batch Batch, selected []string, webURL, baseDir string) Payload {
	payload := Payload{SchemaVersion: batch.SchemaVersion, CreatedAt: batch.CreatedAt, OmittedJobs: batch.OmittedJobs}
	successes, failures := 0, 0
	for _, event := range batch.Events {
		if event.Kind != JobFinished {
			if event.Kind == RunFinished {
				successes, failures = event.Successes, event.Failures
			}
			continue
		}
		if event.JobStatus == model.StatusSuccess {
			successes++
		} else {
			failures++
		}
	}
	for _, event := range batch.Events {
		fields := make([]Field, 0, len(selected))
		for _, name := range selected {
			fields = append(fields, eventFields(event, name, successes, failures, webURL, baseDir)...)
		}
		payload.Events = append(payload.Events, PayloadEvent{Event: event.Kind, Fields: fields, Interruption: event.Interruption, Message: event.Message})
	}
	return payload
}

func eventFields(event Event, name string, successes, failures int, webURL, baseDir string) []Field {
	add := func(value any, present bool) []Field {
		if !present {
			return nil
		}
		return []Field{{Name: name, Value: value}}
	}
	if name == "exit_code" && event.Kind == RunFinished {
		return add(event.ExitCode, true)
	}
	switch name {
	case "link":
		value := eventLink(webURL, baseDir, event)
		return add(value, value != "")
	case "project":
		return add(event.Project, event.Project != "")
	case "run_id":
		return add(event.RunID, event.RunID != "")
	case "run_name":
		return add(event.RunName, event.RunName != "")
	case "run_status":
		return add(event.RunStatus, event.RunStatus != "")
	case "success_count":
		return add(successes, event.Kind == RunFinished)
	case "failure_count":
		return add(failures, event.Kind == RunFinished)
	case "total_count":
		return add(successes+failures, event.Kind == RunFinished)
	case "started_at":
		return add(event.StartedAt, event.StartedAt != "")
	case "finished_at":
		return add(event.FinishedAt, event.FinishedAt != "")
	case "duration":
		return add(duration(event.StartedAt, event.FinishedAt))
	}
	if event.Job == nil || event.Result == nil {
		return nil
	}
	job, result := *event.Job, *event.Result
	switch name {
	case "job_id":
		return add(job.ID, job.ID != "")
	case "job_name":
		return add(job.Name, job.Name != "")
	case "stage":
		return add(job.Stage, job.Stage != "")
	case "tags":
		// Sorted KEY=VALUE entries, so each channel lists them as it lists
		// hosts.
		return add(model.FormatTags(job.Tags), len(job.Tags) > 0)
	case "array_task_id":
		if job.ArrayTaskID == nil {
			return nil
		}
		return add(*job.ArrayTaskID, true)
	case "attempt_id":
		value := result.AttemptID
		if value == "" {
			value = job.AttemptID
		}
		return add(value, value != "")
	case "job_status":
		return add(event.JobStatus, event.JobStatus != "")
	case "exit_code":
		return add(result.ExitCode, true)
	case "error":
		return add(result.Error, result.Error != "")
	case "missing_written":
		patterns := append(append([]string(nil), result.MissingWritten...), result.RequiredWrittenMissing...)
		return add(patterns, len(patterns) > 0)
	case "written_overlaps":
		// Each other job that wrote files this job wrote (run --watch-dir),
		// one line each, and why they could not be compared.
		lines := make([]string, 0, len(result.WrittenOverlaps)+1)
		for _, overlap := range result.WrittenOverlaps {
			lines = append(lines, written.Describe(overlap))
		}
		if result.WrittenOverlapsOmitted > 0 {
			lines = append(lines, written.DescribeOmitted(result.WrittenOverlapsOmitted))
		}
		if result.WrittenError != "" {
			lines = append(lines, result.WrittenError)
		}
		return add(lines, len(lines) > 0)
	case "executor":
		return add(job.Executor, job.Executor != "")
	case "hosts":
		return add(result.Hosts, len(result.Hosts) > 0)
	case "working_directory":
		return add(job.WorkingDirectory, job.WorkingDirectory != "")
	case "command":
		command := result.Command
		if len(command) == 0 {
			command = job.Command
		}
		return add(command, len(command) > 0)
	case "diagnosis_status":
		return add(result.DiagnosisStatus, result.DiagnosisStatus != "")
	case "diagnosis_rules":
		return add(result.DiagnosisRules, result.DiagnosisRules != "")
	case "diagnosis_outdated":
		return add(event.DiagnosisOutdated, result.DiagnosisStatus != "")
	case "diagnosis_name", "diagnosis_evidence", "diagnosis_suggestion":
		return diagnosisFields(result.Diagnoses, name)
	}
	return nil
}

func eventLink(webURL, baseDir string, event Event) string {
	if webURL == "" || baseDir == "" || event.Project == "" || event.RunID == "" {
		return ""
	}
	base, err := url.Parse(webURL)
	if err != nil {
		return ""
	}
	base.Path = strings.TrimRight(base.Path, "/") + WebBaseDirRoutePrefix + WebBaseDirID(baseDir) +
		"/project/" + event.Project + "/run/" + event.RunID
	if event.Kind == JobFinished && event.Job != nil && event.Job.ID != "" {
		query := base.Query()
		query.Set("job_id", event.Job.ID)
		base.RawQuery = query.Encode()
	}
	return base.String()
}

func diagnosisFields(diagnoses []model.RuleDiagnosis, name string) []Field {
	fields := make([]Field, 0, len(diagnoses))
	for _, diagnosis := range diagnoses {
		value := ""
		switch name {
		case "diagnosis_name":
			value = diagnosis.Name
		case "diagnosis_evidence":
			value = diagnosis.Evidence
		case "diagnosis_suggestion":
			value = diagnosis.Suggestion
		}
		if value != "" {
			fields = append(fields, Field{Name: name, Value: value})
		}
	}
	return fields
}

func duration(startedAt, finishedAt string) (string, bool) {
	started, startErr := time.Parse(time.RFC3339Nano, startedAt)
	finished, finishErr := time.Parse(time.RFC3339Nano, finishedAt)
	if startErr != nil || finishErr != nil || finished.Before(started) {
		return "", false
	}
	return finished.Sub(started).String(), true
}

func FormatValue(value any) string {
	switch typed := value.(type) {
	case []string:
		return strings.Join(typed, ", ")
	default:
		return fmt.Sprint(value)
	}
}
