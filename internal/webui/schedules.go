package webui

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/queueschedule"
	"github.com/rotari-dev/rotari/internal/state"
)

// webSchedules is what GET /api/schedules answers: the queues of each
// registered state directory that this server runs on a schedule.
type webSchedules struct {
	// Enabled reports that rotari web runs with --allow-exec; without it the
	// schedules are kept but no round starts.
	Enabled bool `json:"enabled"`
	// CanEdit reports that this page may turn a schedule on or off, change
	// when it runs, and delete it, and CanSchedule that it may also say what
	// runs.
	CanEdit     bool `json:"can_edit"`
	CanSchedule bool `json:"can_schedule"`
	// TasksOn counts the periodic tasks of every kind that this server runs.
	TasksOn  int                   `json:"tasks_on"`
	BaseDirs []webSchedulesBaseDir `json:"basedirs"`
	// Warnings are what the user should know of the change just made, and
	// Project where edit put a schedule's jobs.
	Warnings []string `json:"warnings,omitempty"`
	Project  string   `json:"project,omitempty"`
	// Directory is where the newest run of the project asked about ran.
	Directory string `json:"directory,omitempty"`
}

type webSchedulesBaseDir struct {
	BaseDir webBaseDir `json:"basedir"`
	queueschedule.Overview
	// SchedulerProblem is why the last pass could not decide or start rounds.
	SchedulerProblem string `json:"scheduler_problem,omitempty"`
	// Queues are the queues that could be scheduled, listed only when asked
	// for.
	Queues []webSchedulableQueue `json:"queues,omitempty"`
}

// webSchedulableQueue is the queue of a project, which may be empty.
type webSchedulableQueue struct {
	Project string `json:"project"`
	Jobs    int    `json:"jobs"`
	// Directory is the one directory where the jobs that ran before did, ""
	// when there is none. Where the project last ran is asked for by project.
	Directory string `json:"directory,omitempty"`
	Problem   string `json:"problem,omitempty"`
}

// webChangeSchedule is the body of POST /api/schedules: one change of one
// schedule of a state directory.
type webChangeSchedule struct {
	BaseDir string `json:"basedir"`
	Name    string `json:"name"`
	// Action is "create", from the queue of the project From; "change", of
	// what is given; "delete"; or "edit", which puts the jobs back in the
	// queue they came from.
	Action string `json:"action"`
	From   string `json:"from,omitempty"`
	// Directory is where create's jobs run.
	Directory string `json:"directory,omitempty"`
	// Replace lets create change a schedule that exists.
	Replace      bool `json:"replace,omitempty"`
	DropComments bool `json:"drop_comments,omitempty"`
	queueschedule.Change
}

// schedulesNeedTerminal is why a page may not say what a schedule runs.
const schedulesNeedTerminal = "scheduling a queue runs its commands as you, so it needs rotari web with --allow-terminal"

// handleSchedules serves /api/schedules.
func (s site) handleSchedules(allowControl bool) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		switch request.Method {
		case http.MethodGet:
			answer := s.schedules(allowControl, time.Now())
			if request.URL.Query().Get("queues") != "" {
				for index := range answer.BaseDirs {
					listed := &answer.BaseDirs[index]
					var err error
					if listed.Queues, err = s.schedulableQueues(listed.BaseDir.Path); err != nil {
						writeWebError(writer, err)
						return
					}
				}
			}
			if from := request.URL.Query().Get("from"); from != "" {
				baseDirs, err := s.usageBaseDirs(request.URL.Query().Get("basedir"))
				if err == nil {
					answer.Directory, err = s.lastDirectory(baseDirs[0], from)
				}
				if err != nil {
					writeWebError(writer, err)
					return
				}
			}
			writeWebJSON(writer, answer)
		case http.MethodPost:
			if !allowControl {
				forbiddenReadOnly(writer)
				return
			}
			s.changeSchedule(writer, request)
		default:
			methodNotAllowed(writer)
		}
	}
}

// schedulableQueues lists the queues of baseDir's projects, in the order of
// their names, but for the projects that a schedule or the host probes run in.
func (s site) schedulableQueues(baseDir string) ([]webSchedulableQueue, error) {
	names, err := state.ProjectNamesOrNone(baseDir)
	if err != nil {
		return nil, err
	}
	var queues []webSchedulableQueue
	for _, name := range names {
		paths, err := state.ResolveProjectPaths(baseDir, name)
		if err != nil {
			return nil, err
		}
		if name == model.ProbeHostsProject || queueschedule.Has(paths) {
			continue
		}
		queue, err := state.LoadQueue(paths.QueueFile)
		if err != nil {
			queues = append(queues, webSchedulableQueue{Project: name, Problem: err.Error()})
			continue
		}
		queues = append(queues, webSchedulableQueue{Project: name, Jobs: len(queue.Commands), Directory: queueDirectory(queue)})
	}
	return queues, nil
}

// queueDirectory is the one directory that the queued jobs which ran before
// ran in, "" when there is none or more than one.
func queueDirectory(queue model.Queue) string {
	directory := ""
	for _, job := range queue.Commands {
		if job.Origin == nil || job.Origin.CWD == "" || job.Origin.CWD == directory {
			continue
		}
		if directory != "" {
			return ""
		}
		directory = job.Origin.CWD
	}
	return directory
}

// lastDirectory is where a project's newest run ran, "" when none says.
func (s site) lastDirectory(baseDir, project string) (string, error) {
	paths, err := state.ResolveProjectPaths(baseDir, project)
	if err != nil {
		return "", err
	}
	ids, err := webRunIDs(paths)
	if err != nil || len(ids) == 0 {
		return "", err
	}
	runDir, err := state.SafeJoin(paths.RunsDir, ids[0])
	if err != nil {
		return "", err
	}
	context, err := state.LoadRecordedContext(s.Store, runDir)
	return context.CWD, err
}

func (s site) changeSchedule(writer http.ResponseWriter, request *http.Request) {
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var body webChangeSchedule
	if err := decoder.Decode(&body); err != nil {
		writeWebError(writer, err)
		return
	}
	if body.BaseDir == "" || body.Name == "" {
		writeWebError(writer, errors.New("basedir and name are required"))
		return
	}
	if (body.Action == "create" || body.Action == "edit") && s.Terminal == nil {
		http.Error(writer, schedulesNeedTerminal, http.StatusForbidden)
		return
	}
	baseDirs, err := s.usageBaseDirs(body.BaseDir)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	baseDir := baseDirs[0]
	var warnings []string
	var project string
	switch body.Action {
	case "create":
		spec := queueschedule.Spec{Name: body.Name, From: body.From, Directory: body.Directory, Enabled: body.Enabled, Once: body.Once}
		for _, value := range []struct {
			given *string
			key   *string
		}{{body.Interval, &spec.Interval}, {body.At, &spec.At}} {
			if value.given != nil {
				*value.key = *value.given
			}
		}
		warnings, err = queueschedule.Create(baseDir, spec, body.Replace, body.DropComments)
	case "change":
		err = queueschedule.Update(baseDir, body.Name, body.Change, body.DropComments)
	case "delete":
		err = queueschedule.Delete(baseDir, body.Name)
	case "edit":
		var rotariPath string
		if rotariPath, err = s.RotariPath(); err == nil {
			project, err = queueschedule.ToQueue(baseDir, body.Name, rotariPath)
		}
	default:
		err = errors.New("action must be create, change, delete, or edit")
	}
	switch {
	case errors.Is(err, queueschedule.ErrOwnComments):
		writer.Header().Set("X-Rotari-Schedules", "own-comments")
		http.Error(writer, err.Error()+"; save again to drop them", http.StatusConflict)
		return
	case errors.Is(err, queueschedule.ErrPending):
		writer.Header().Set("X-Rotari-Schedules", "pending")
		http.Error(writer, err.Error(), http.StatusConflict)
		return
	case errors.Is(err, queueschedule.ErrExists):
		writer.Header().Set("X-Rotari-Schedules", "exists")
		http.Error(writer, err.Error(), http.StatusConflict)
		return
	case err != nil:
		writeWebError(writer, err)
		return
	}
	if s.Scheduler != nil {
		// A round that is due starts now rather than at the next pass.
		go s.Scheduler.Pass()
	}
	answer := s.schedules(true, time.Now())
	answer.Warnings, answer.Project = warnings, project
	writeWebJSON(writer, answer)
}

func (s site) schedules(allowControl bool, now time.Time) webSchedules {
	answer := webSchedules{Enabled: s.Scheduler != nil, CanEdit: allowControl, CanSchedule: allowControl && s.Terminal != nil, BaseDirs: []webSchedulesBaseDir{}}
	if s.Scheduler != nil {
		answer.TasksOn = s.Scheduler.On()
	}
	for _, entry := range s.basedirEntries() {
		if entry.Missing {
			continue
		}
		listed := webSchedulesBaseDir{BaseDir: entry, Overview: queueschedule.Inspect(entry.Path, now)}
		if s.Scheduler != nil {
			listed.SchedulerProblem = s.Scheduler.Problem(queueschedule.KindName, entry.Path)
		}
		answer.BaseDirs = append(answer.BaseDirs, listed)
	}
	return answer
}
