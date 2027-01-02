package webui

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/logaddress"
	stateinternal "github.com/rotari-dev/rotari/internal/state"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

// The addresses in the logs of a run's jobs, for the run page's Links.

const (
	// runLinksLimit is how many links an answer has at most.
	runLinksLimit = 200
	// runLinksTime is how long a request searches. One that it cuts short says so,
	// and the next goes on from there.
	runLinksTime = 1500 * time.Millisecond
	// runLinksKept is how many runs' readings are kept, the last used ones.
	runLinksKept = 32
)

// runLinksCache keeps how far the logs of the last used runs have been read, by
// the run's directory. It is shared by a server's basedir mounts.
type runLinksCache struct {
	mu   sync.Mutex
	runs map[string]*runLogReadings
}

func newRunLinksCache() *runLinksCache {
	return &runLinksCache{runs: map[string]*runLogReadings{}}
}

// runLogReadings are the readings of one run's logs, by path.
type runLogReadings struct {
	// used is guarded by the cache's mutex.
	used time.Time

	mu   sync.Mutex
	logs map[string]*logReading
	// round counts the passes over all logs, so that one cut short goes on.
	round int
}

type logReading struct {
	reader *logaddress.Reader
	round  int
	// whole is set once the log was read to its end after its job had ended.
	whole   bool
	problem error
}

func (cache *runLinksCache) of(runDir string) *runLogReadings {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	readings := cache.runs[runDir]
	if readings == nil {
		if len(cache.runs) >= runLinksKept {
			oldest := ""
			for dir, other := range cache.runs {
				if oldest == "" || other.used.Before(cache.runs[oldest].used) {
					oldest = dir
				}
			}
			delete(cache.runs, oldest)
		}
		readings = &runLogReadings{logs: map[string]*logReading{}}
		cache.runs[runDir] = readings
	}
	readings.used = time.Now()
	return readings
}

// runLink is an address in a run's logs. One that is not of a job's host is given
// once, where the first job has it, with how many jobs have it.
type runLink struct {
	JobID string `json:"job_id"`
	// AttemptID is what /api/log takes, "" for the one it finds itself.
	AttemptID string `json:"attempt_id,omitempty"`
	Stream    string `json:"stream"`
	Line      int    `json:"line"`
	Jobs      int    `json:"jobs"`
	// Context is what the line says around the address, "" for nothing.
	Context string `json:"context,omitempty"`
	logAddress
	ofHost bool
}

type runLinks struct {
	Links []runLink `json:"links"`
	// More is how many links are left out.
	More int `json:"more,omitempty"`
	// Complete is false while logs remain to be read: ask again.
	Complete bool `json:"complete"`
	// Unread is how many logs could not be read, and Problem why the first one.
	Unread  int    `json:"unread,omitempty"`
	Problem string `json:"problem,omitempty"`
}

// jobLog is one log of a job, and job what its addresses are asked about with.
type jobLog struct {
	job       webprojection.Job
	attemptID string
	stream    string
	path      string
}

// shownLogAttempt is the attempt_id that webLogPath takes for the log a page
// shows for job. It is "" for a carried job, whose log is found from its run,
// which follows every carry.
func shownLogAttempt(job webprojection.Job) string {
	if job.Origin != nil && job.AttemptID == job.Origin.AttemptID {
		return ""
	}
	return job.AttemptID
}

// logsOfRun are the logs of the run's jobs that have one, in the jobs' order.
func logsOfRun(runsDir, runID string, jobs []webprojection.Job) []jobLog {
	var logs []jobLog
	for _, job := range jobs {
		attemptID := shownLogAttempt(job)
		if attemptID == "" && job.Origin == nil && job.Result == nil {
			// It has not started.
			continue
		}
		previous := ""
		for _, stream := range []string{stateinternal.StdoutFileName, stateinternal.StderrFileName} {
			path, err := webLogPath(runsDir, runID, job.ID, attemptID, stream)
			// A merged log is both streams'. A job that never ran has none.
			if err != nil || path == previous {
				continue
			}
			previous = path
			logs = append(logs, jobLog{job: job, attemptID: attemptID, stream: stream, path: path})
		}
	}
	return logs
}

// read reads on in logs until the time given, and says whether all were read.
func (readings *runLogReadings) read(logs []jobLog, until time.Time) bool {
	for _, log := range logs {
		reading := readings.logs[log.path]
		if reading == nil {
			reading = &logReading{reader: logaddress.NewReader(log.path), round: readings.round - 1}
			readings.logs[log.path] = reading
		}
		if reading.whole || reading.round == readings.round {
			continue
		}
		ended := log.job.Result != nil
		done, err := reading.reader.Read(until, ended)
		reading.problem = err
		if err == nil && !done {
			return false
		}
		reading.round = readings.round
		reading.whole = err == nil && ended
		if time.Now().After(until) {
			return false
		}
	}
	readings.round++
	return true
}

// collect lists what was found in logs.
func (readings *runLogReadings) collect(logs []jobLog) (links []runLink, sources []jobLog, answer runLinks) {
	shared := map[string]int{}
	counted := map[string]string{}
	for _, log := range logs {
		reading := readings.logs[log.path]
		if reading == nil {
			continue
		}
		if reading.problem != nil {
			if answer.Unread == 0 {
				answer.Problem = reading.problem.Error()
			}
			answer.Unread++
		}
		found, more := reading.reader.Found()
		answer.More += more
		for _, address := range found {
			if !address.OfHost {
				if at, ok := shared[address.Text]; ok {
					if counted[address.Text] != log.job.ID {
						counted[address.Text] = log.job.ID
						if at >= 0 {
							links[at].Jobs++
						}
					}
					continue
				}
				counted[address.Text] = log.job.ID
			}
			if len(links) == runLinksLimit {
				answer.More++
				shared[address.Text] = -1
				continue
			}
			if !address.OfHost {
				shared[address.Text] = len(links)
			}
			links = append(links, runLink{
				JobID: log.job.ID, AttemptID: log.attemptID, Stream: log.stream, Line: address.Line, Jobs: 1, Context: address.Context,
				logAddress: logAddress{printedAddress: printedAddress{Address: address.Text, Host: address.Host}, Kind: addressWeb}, ofHost: address.OfHost,
			})
			sources = append(sources, log)
		}
	}
	return links, sources, answer
}

// runLinkRank puts what opens before what does not, and a job's own pages before
// other sites.
var runLinkRank = map[string]int{addressPort: 0, addressHost: 1, addressWeb: 2, addressClosed: 3}

// serveRunLinks answers GET with the addresses in the logs of a run's jobs, and
// how each opens, as /api/log-addresses says of one job's.
func (s site) serveRunLinks(baseDir string, writer http.ResponseWriter, request *http.Request) {
	projectName, runID := request.URL.Query().Get("project_name"), request.URL.Query().Get("run_id")
	if !stateinternal.IsValidPathElement(projectName) || !stateinternal.IsValidPathElement(runID) {
		writeWebError(writer, fmt.Errorf("project_name and run_id are required"))
		return
	}
	paths, err := stateinternal.ResolveProjectPaths(baseDir, projectName)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	runDir, err := stateinternal.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	if _, err := os.Stat(runDir); err != nil {
		writeWebError(writer, fmt.Errorf("run %s cannot be read: %w", runID, err))
		return
	}
	jobs, err := webprojection.LoadRunJobs(s.Store, runDir, "")
	if err != nil {
		writeWebError(writer, err)
		return
	}
	logs := logsOfRun(paths.RunsDir, runID, jobs)
	readings := s.runLinks.of(filepath.Clean(runDir))
	readings.mu.Lock()
	complete := readings.read(logs, time.Now().Add(runLinksTime))
	links, sources, answer := readings.collect(logs)
	readings.mu.Unlock()
	answer.Complete = complete
	for index := range links {
		link := &links[index]
		if !link.ofHost {
			continue
		}
		if link.logAddress, err = s.describeRunLink(request, baseDir, projectName, runID, sources[index], link.printedAddress); err != nil {
			writeWebError(writer, err)
			return
		}
	}
	slices.SortStableFunc(links, func(a, b runLink) int { return runLinkRank[a.Kind] - runLinkRank[b.Kind] })
	if answer.Links = links; links == nil {
		answer.Links = []runLink{}
	}
	noStore(writer)
	writeWebJSON(writer, answer)
}

// describeRunLink says how an address in log opens.
func (s site) describeRunLink(request *http.Request, baseDir, projectName, runID string, log jobLog, printed printedAddress) (logAddress, error) {
	job := addressJob{
		baseDir: baseDir, dir: filepath.Dir(log.path),
		asked: logJobRequest{ProjectName: projectName, RunID: runID, JobID: log.job.ID, AttemptID: log.attemptID},
	}
	var err error
	if job.place, err = jobstatus.AttemptPlace(s.Store, job.dir); err != nil {
		return logAddress{}, err
	}
	place, err := job.locate(printed)
	if err != nil {
		return logAddress{}, err
	}
	return s.describeAddress(request, job, printed, place)
}
