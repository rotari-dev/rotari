package webui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/diagnose"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

type historySearchAPIRequest struct {
	webprojection.HistorySearchRequest
	Scopes []webprojection.HistorySearchScope `json:"scopes"`
}

// historySearchAPIResponse adds the basedirs an all-basedirs scope could not
// search, so the results never pass for a complete search.
type historySearchAPIResponse struct {
	webprojection.HistorySearchResponse
	Unsearched []historySearchUnsearched `json:"unsearched,omitempty"`
}

type historySearchUnsearched struct {
	BaseDirID   string `json:"basedir_id"`
	BaseDirPath string `json:"basedir_path"`
	Error       string `json:"error"`
}

type historySearchOptionsResponse struct {
	Projects []string                 `json:"projects,omitempty"`
	Runs     []historySearchRunOption `json:"runs,omitempty"`
}

type historySearchRunOption struct {
	ID     string `json:"id"`
	Name   string `json:"name,omitempty"`
	Status string `json:"status,omitempty"`
}

func (s site) handleHistorySearchOptions(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		methodNotAllowed(writer)
		return
	}
	entry, ok := s.registeredBasedir(request.URL.Query().Get("basedir_id"))
	if !ok {
		writeWebError(writer, fmt.Errorf("invalid basedir_id"))
		return
	}
	projectName := request.URL.Query().Get("project_name")
	if projectName == "" {
		projects, err := historySearchProjects(entry)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		writeWebJSON(writer, historySearchOptionsResponse{Projects: projects})
		return
	}
	projects, err := historySearchProjects(entry)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	if !containsHistorySearchValue(projects, projectName) {
		writeWebError(writer, fmt.Errorf("project_name %q not found", projectName))
		return
	}
	paths, err := stateinternal.ResolveProjectPaths(entry.Path, projectName)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	runIDs, err := webRunIDs(paths)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	runs := make([]historySearchRunOption, 0, len(runIDs))
	for _, runID := range runIDs {
		runDir, err := stateinternal.SafeJoin(paths.RunsDir, runID)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		summary, err := stateinternal.LoadRunSummary(filepath.Join(runDir, "summary.json"))
		if errors.Is(err, stateinternal.ErrNewerStateVersion) {
			runs = append(runs, historySearchRunOption{ID: runID, Status: "unreadable"})
			continue
		}
		if err != nil {
			runs = append(runs, historySearchRunOption{ID: runID, Status: "running"})
			continue
		}
		status := summary.Status
		if status == "" && summary.FinishedAt != "" {
			status = model.RunStatus(summary.ExitCode)
		}
		runs = append(runs, historySearchRunOption{ID: runID, Name: summary.RunName, Status: status})
	}
	writeWebJSON(writer, historySearchOptionsResponse{Runs: runs})
}

func (s site) handleHistorySearchDiagnoses(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		methodNotAllowed(writer)
		return
	}
	names := map[string]bool{"Python exception": true}
	for _, rule := range diagnose.DefaultRules() {
		names[rule.Name] = true
	}
	options := make([]string, 0, len(names))
	for name := range names {
		options = append(options, name)
	}
	sort.Strings(options)
	writeWebJSON(writer, map[string][]string{"diagnoses": options})
}

func containsHistorySearchValue(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func (s site) registeredBasedir(id string) (webBaseDir, bool) {
	for _, entry := range s.basedirEntries() {
		if entry.ID == id {
			return entry, true
		}
	}
	return webBaseDir{}, false
}

func (s site) handleHistorySearch(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		methodNotAllowed(writer)
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	var input historySearchAPIRequest
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeWebError(writer, err)
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeWebError(writer, fmt.Errorf("history search request must contain one JSON value"))
		return
	}
	if err := webprojection.ValidateHistorySearchRequest(input.HistorySearchRequest); err != nil {
		writeWebError(writer, err)
		return
	}
	if len(input.Scopes) == 0 {
		writeWebError(writer, fmt.Errorf("history search requires at least one search range"))
		return
	}
	selectedScopes := make(map[string]bool, len(input.Scopes))
	records := make([]webprojection.HistorySearchRecord, 0)
	var unsearched []historySearchUnsearched
	loader := historySearchLoader{ctx: request.Context(), site: s, request: input.HistorySearchRequest}
	for _, scope := range input.Scopes {
		if scope.AllBasedirs {
			if scope.BaseDirID != "" || scope.ProjectName != "" || scope.RunID != "" {
				writeWebError(writer, fmt.Errorf("all_basedirs cannot be combined with basedir_id, project_name, or run_id"))
				return
			}
			for _, entry := range s.basedirEntries() {
				key := entry.ID + "\x00\x00"
				if selectedScopes[key] {
					continue
				}
				selectedScopes[key] = true
				loaded, err := loader.records(entry, "", "")
				if err != nil {
					unsearched = append(unsearched, historySearchUnsearched{BaseDirID: entry.ID, BaseDirPath: entry.Path, Error: err.Error()})
					continue
				}
				records = append(records, loaded...)
			}
			continue
		}
		entry, ok := s.registeredBasedir(scope.BaseDirID)
		if !ok {
			writeWebError(writer, fmt.Errorf("invalid basedir_id %q", scope.BaseDirID))
			return
		}
		if scope.RunID != "" && scope.ProjectName == "" {
			writeWebError(writer, fmt.Errorf("project_name is required with run_id"))
			return
		}
		key := scope.BaseDirID + "\x00" + scope.ProjectName + "\x00" + scope.RunID
		if selectedScopes[key] {
			continue
		}
		selectedScopes[key] = true
		loaded, err := loader.records(entry, scope.ProjectName, scope.RunID)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		records = append(records, loaded...)
	}
	result, err := webprojection.SearchHistory(records, input.HistorySearchRequest)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	writeWebJSON(writer, historySearchAPIResponse{HistorySearchResponse: result, Unsearched: unsearched})
}

// historySearchProjects lists a registered basedir's projects. A registered
// basedir can outlive its directory, which is a reason it is not searched.
func historySearchProjects(entry webBaseDir) ([]string, error) {
	projects, err := joblist.Projects(entry.Path, "")
	if errors.Is(err, stateinternal.ErrBaseDirMissing) {
		// The path is shown beside the reason.
		return nil, stateinternal.ErrBaseDirMissing
	}
	return projects, err
}

// historySearchLoader reads the records a search looks at. A run's sources and
// notes, and its jobs' logs, are read only for a request with a condition on
// them, so that they cost other searches nothing.
type historySearchLoader struct {
	// ctx ends the reading of logs when nobody waits for the answer.
	ctx     context.Context
	site    site
	request webprojection.HistorySearchRequest
}

var (
	historySearchCommit  = webprojection.HistorySearchField{Target: webprojection.HistorySearchRun, Field: "commit"}
	historySearchRunNote = webprojection.HistorySearchField{Target: webprojection.HistorySearchRun, Field: "note"}
	historySearchJobNote = webprojection.HistorySearchField{Target: webprojection.HistorySearchJob, Field: "note"}
	historySearchLabel   = webprojection.HistorySearchField{Target: webprojection.HistorySearchJob, Field: "label"}
	historySearchJobCWD  = webprojection.HistorySearchField{Target: webprojection.HistorySearchJob, Field: "working_directory"}
	// historySearchContextFields come from the run's context.json.
	historySearchContextFields = []webprojection.HistorySearchField{
		{Target: webprojection.HistorySearchRun, Field: "host"},
		{Target: webprojection.HistorySearchRun, Field: "working_directory"},
		{Target: webprojection.HistorySearchRun, Field: "started_by"},
		historySearchJobCWD,
	}
)

func (loader historySearchLoader) records(entry webBaseDir, projectName, runID string) ([]webprojection.HistorySearchRecord, error) {
	projects, err := historySearchProjects(entry)
	if err != nil {
		return nil, err
	}
	if projectName != "" {
		if !stateinternal.IsValidPathElement(projectName) {
			return nil, fmt.Errorf("invalid project_name %q", projectName)
		}
		if !containsHistorySearchValue(projects, projectName) {
			return nil, fmt.Errorf("project_name %q not found", projectName)
		}
		projects = []string{projectName}
	}
	records := make([]webprojection.HistorySearchRecord, 0)
	for _, projectName := range projects {
		projectRecords, err := loader.project(entry, projectName, runID)
		if err != nil {
			return nil, err
		}
		records = append(records, projectRecords...)
	}
	return records, nil
}

func (loader historySearchLoader) project(entry webBaseDir, projectName, selectedRunID string) ([]webprojection.HistorySearchRecord, error) {
	paths, err := stateinternal.ResolveProjectPaths(entry.Path, projectName)
	if err != nil {
		return nil, err
	}
	runIDs, err := webRunIDs(paths)
	if err != nil {
		return nil, err
	}
	if selectedRunID != "" {
		if _, err := stateinternal.SafeJoin(paths.RunsDir, selectedRunID); err != nil {
			return nil, err
		}
		if !containsHistorySearchValue(runIDs, selectedRunID) {
			return nil, fmt.Errorf("run_id %q not found for project %q", selectedRunID, projectName)
		}
		runIDs = []string{selectedRunID}
	}
	inspection, err := project.Inspect(paths)
	if err != nil {
		return nil, err
	}
	records := make([]webprojection.HistorySearchRecord, 0)
	if len(runIDs) == 0 {
		records = append(records, webprojection.HistorySearchRecord{
			BaseDirID: entry.ID, BaseDirPath: entry.Path, ProjectName: projectName,
		})
	}
	for _, runID := range runIDs {
		runRecords, err := loader.run(entry, projectName, paths.RunsDir, runID, inspection)
		if err != nil {
			return nil, err
		}
		records = append(records, runRecords...)
	}
	return records, nil
}

func (loader historySearchLoader) run(entry webBaseDir, projectName, runsDir, runID string, inspection project.Inspection) ([]webprojection.HistorySearchRecord, error) {
	runDir, err := stateinternal.SafeJoin(runsDir, runID)
	if err != nil {
		return nil, err
	}
	summary, summaryErr := stateinternal.LoadRunSummary(filepath.Join(runDir, "summary.json"))
	if errors.Is(summaryErr, stateinternal.ErrNewerStateVersion) {
		summary = model.RunSummary{RunID: runID, Status: "unreadable"}
	} else if errors.Is(summaryErr, os.ErrNotExist) {
		summary = webprojection.UnfinishedSummary(inspection, runID)
	} else if summaryErr != nil {
		return nil, fmt.Errorf("load summary for project %q run %q: %w", projectName, runID, summaryErr)
	}
	if summary.RunID == "" {
		summary.RunID = runID
	}
	runContext, contextErr := stateinternal.LoadContext(loader.site.Store, runDir)
	if contextErr != nil {
		runContext = model.RunContext{}
	}
	base := historySearchBaseRecord(entry, projectName, summary, runContext)
	base.Unread = make(map[webprojection.HistorySearchField]string)
	if contextErr != nil && !errors.Is(contextErr, os.ErrNotExist) {
		for _, field := range historySearchContextFields {
			base.Unread[field] = fmt.Sprintf("read the run's context: %v", contextErr)
		}
	}
	notes := loader.runFacts(runDir, &base)
	records := []webprojection.HistorySearchRecord{base}
	if errors.Is(summaryErr, stateinternal.ErrNewerStateVersion) {
		return records, nil
	}
	jobs, err := webprojection.LoadRunJobs(loader.site.Store, runDir, "")
	if errors.Is(err, stateinternal.ErrNewerStateVersion) {
		return records, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load jobs for project %q run %q: %w", projectName, runID, err)
	}
	for _, job := range jobs {
		record := historySearchJobRecord(base, job)
		record.JobNotes = historySearchNoteTexts(notes, job.ID)
		record.SearchLog = func(word string, ignoreCase bool) (bool, error) {
			return searchJobLog(loader.ctx, runsDir, runID, job, word, ignoreCase)
		}
		records = append(records, record)
	}
	return records, nil
}

// runFacts adds the run's commits and notes to its record when the request
// has a condition on them, and returns the notes, its jobs' included.
func (loader historySearchLoader) runFacts(runDir string, record *webprojection.HistorySearchRecord) []model.Note {
	if loader.request.Uses(historySearchCommit) {
		recorded, _, err := stateinternal.LoadRunSources(runDir)
		if err != nil {
			record.Unread[historySearchCommit] = err.Error()
		}
		for _, source := range recorded.Sources {
			for _, id := range []string{source.CommitID, source.ChangeID} {
				if id != "" {
					record.RunCommits = append(record.RunCommits, id)
				}
			}
		}
	}
	if !loader.request.Uses(historySearchRunNote) && !loader.request.Uses(historySearchJobNote) {
		return nil
	}
	notes, err := stateinternal.LoadRunNotes(runDir)
	if err != nil {
		record.Unread[historySearchRunNote], record.Unread[historySearchJobNote] = err.Error(), err.Error()
		return nil
	}
	record.RunNotes = historySearchNoteTexts(notes, "")
	return notes
}

// historySearchNoteTexts is what a search finds the notes of a job by, or
// with "" those of the run itself.
func historySearchNoteTexts(notes []model.Note, jobID string) []string {
	var texts []string
	for _, note := range model.RunNotesFor(notes, jobID) {
		texts = append(texts, note.SearchText())
	}
	return texts
}

func historySearchBaseRecord(entry webBaseDir, projectName string, summary model.RunSummary, runContext model.RunContext) webprojection.HistorySearchRecord {
	status := summary.Status
	if status == "" {
		if summary.FinishedAt != "" {
			status = model.RunStatus(summary.ExitCode)
		} else {
			status = "running"
		}
	}
	timestamp := summary.FinishedAt
	if timestamp == "" {
		timestamp = summary.StartedAt
	}
	var exitCode *int
	if summary.FinishedAt != "" || summary.Status == "finished" || summary.Status == "failed" || summary.Status == model.StatusCancelled {
		value := summary.ExitCode
		exitCode = &value
	}
	startedBy := ""
	if runContext.StartedBy != nil {
		startedBy = runContext.StartedBy.Label()
	}
	return webprojection.HistorySearchRecord{
		RunStartedBy: startedBy,
		BaseDirID:    entry.ID, BaseDirPath: entry.Path, ProjectName: projectName,
		RunID: summary.RunID, RunName: summary.RunName, RunStatus: status,
		RunExitCode: exitCode, RunStarted: summary.StartedAt,
		RunFinished: summary.FinishedAt, RunHost: runContext.Hostname,
		RunWorkingDirectory: runContext.CWD, Timestamp: timestamp,
	}
}

func historySearchJobRecord(base webprojection.HistorySearchRecord, job webprojection.Job) webprojection.HistorySearchRecord {
	jobStatus := job.ExecutionStatus
	if jobStatus == "" {
		jobStatus = "unknown"
	}
	var exitCode *int
	if job.Result != nil {
		if code, known := job.Result.KnownExitCode(); known {
			exitCode = &code
		}
	}
	timestamp := job.FinishedAt
	if timestamp == "" {
		timestamp = job.SubmittedAt
	}
	if timestamp == "" {
		timestamp = base.Timestamp
	}
	base.JobID, base.JobName = job.ID, job.Name
	base.JobStatus, base.JobStage = jobStatus, job.Stage
	base.Command, base.Executor, base.AttemptID = strings.Join(job.Command, " "), job.Executor, job.AttemptID
	base.WorkingDirectory = job.WorkingDirectory
	base.Unread = maps.Clone(base.Unread)
	if base.WorkingDirectory == "" {
		base.WorkingDirectory = base.RunWorkingDirectory
	} else {
		delete(base.Unread, historySearchJobCWD)
	}
	base.Tags, base.Label = job.Tags, job.Label
	if job.LabelError != "" {
		if base.Unread == nil {
			base.Unread = make(map[webprojection.HistorySearchField]string)
		}
		base.Unread[historySearchLabel] = job.LabelError
	}
	if job.Matrix != nil {
		base.Matrix = job.Matrix.BaseName
	}
	if job.Result != nil {
		base.Host = strings.Join(jobstatus.ResultHosts(*job.Result), " ")
		if !job.Result.NotStarted {
			base.FailureKinds = model.FailureKinds(*job.Result)
		}
	}
	base.JobExitCode, base.Timestamp = exitCode, timestamp
	if job.Result != nil {
		names := make([]string, 0, len(job.Result.Diagnoses))
		for _, diagnosis := range job.Result.Diagnoses {
			if diagnosis.Name != "" {
				names = append(names, diagnosis.Name)
			}
		}
		base.Diagnosis = strings.Join(names, "\n")
	}
	return base
}
