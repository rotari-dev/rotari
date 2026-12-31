package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobstatus"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/nodeport"
)

// Web addresses in a job's log. One that names no host, such as
// http://127.0.0.1:8888, belongs to the host the job ran on, and the page is
// told how to open it from there.

// printedAddress is an address in a log, and Host the host named after it,
// where a cluster of the Python client says that its page is.
type printedAddress struct {
	Address string `json:"address"`
	Host    string `json:"host,omitempty"`
}

// logJobRequest names the job's attempt whose log is shown, as /api/log does.
type logJobRequest struct {
	ProjectName string `json:"project_name"`
	RunID       string `json:"run_id"`
	JobID       string `json:"job_id"`
	AttemptID   string `json:"attempt_id"`
}

type logAddressesRequest struct {
	logJobRequest
	Addresses []printedAddress `json:"addresses"`
}

type logAddressOpenRequest struct {
	logJobRequest
	printedAddress
}

// What an address is to the page that shows it.
const (
	// addressWeb is one that the browser opens itself.
	addressWeb = "web"
	// addressPort is a port of this server's host that opens through it.
	addressPort = "port"
	// addressHost is a port of Host, which the browser does not reach by itself.
	addressHost = "host"
	// addressClosed is one that opens nothing now, for Reason.
	addressClosed = "closed"
)

// logAddress says how a printed address opens. For addressHost, Connect says
// that POST /api/log-addresses/open does it, or Reason why not, and Command
// forwards the port to the user's own computer.
type logAddress struct {
	printedAddress
	Kind    string `json:"kind"`
	At      string `json:"at,omitempty"`
	Connect bool   `json:"connect,omitempty"`
	Command string `json:"command,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// addressJob is the attempt whose log holds the addresses.
type addressJob struct {
	baseDir string
	asked   logJobRequest
	spec    model.JobSpec
	dir     string
	place   jobstatus.Place
}

// addressPlace is what an address names: a port at a path of a host.
type addressPlace struct {
	kind string
	port int
	path string
	// host is where the port is, "" where it is not recorded, and here says that
	// it is this server's.
	host string
	here bool
	// node is how ssh reaches host; nil for a host that only the log names.
	node *nodeport.Node
	http bool
}

func (s site) addressJobOf(baseDir string, asked logJobRequest) (addressJob, error) {
	runsDir, origin, spec, err := webRunJob(baseDir, asked.ProjectName, asked.RunID, asked.JobID, asked.AttemptID)
	if err != nil {
		return addressJob{}, err
	}
	job := addressJob{baseDir: baseDir, asked: asked, spec: spec}
	if asked.AttemptID == "" {
		job.dir, err = jobstatus.LogAttemptDir(runsDir, asked.RunID, asked.JobID)
	} else {
		job.dir, err = jobstatus.ResultAttemptDir(runsDir, origin)
	}
	if err != nil {
		return addressJob{}, err
	}
	job.place, err = jobstatus.AttemptPlace(s.Store, job.dir)
	return job, err
}

// locate says which host an address is on. A loopback one is on the job's, or
// on the one named after it.
func (job addressJob) locate(printed printedAddress) (addressPlace, error) {
	if len(printed.Address) > linkCandidateLimit || len(printed.Host) > linkCandidateLimit {
		return addressPlace{}, fmt.Errorf("an address is longer than %d bytes", linkCandidateLimit)
	}
	parsed, err := url.Parse(printed.Address)
	if err != nil || parsed.Hostname() == "" || !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		return addressPlace{}, fmt.Errorf("%q is no http or https address", printed.Address)
	}
	place := addressPlace{kind: addressHost, port: 80, http: strings.EqualFold(parsed.Scheme, "http")}
	if !place.http {
		place.port = 443
	}
	if text := parsed.Port(); text != "" {
		if place.port, err = strconv.Atoi(text); err != nil || place.port < 1 || place.port > 65535 {
			return addressPlace{}, errors.New(portNumberProblem)
		}
	}
	name := parsed.Hostname()
	ip := net.ParseIP(name)
	loopback := strings.EqualFold(name, "localhost") || ip != nil && (ip.IsLoopback() || ip.IsUnspecified())
	switch {
	case loopback && printed.Host != "":
		place.host = printed.Host
		// A name that cannot be compared is another host's.
		place.here, _ = terminalLocalHost(printed.Host)
	case loopback || job.isOn(name):
		place.host = job.place.Host()
		if !loopback && !job.place.SSH && !strings.EqualFold(name, job.place.SlurmNode) && !sameHost(name, job.place.Hosts[0]) {
			// Another of the job's hosts.
			place.host = name
		}
		if place.host != "" {
			place.node = &nodeport.Node{Host: place.host, Options: job.place.SSHOptions}
			if !job.place.SSH {
				place.here, _ = terminalLocalHost(place.host)
			}
		}
	case isThisHost(name):
		place.host, place.here = thisHost(), true
	default:
		place.kind = addressWeb
		return place, nil
	}
	parsed.Scheme, parsed.Host, parsed.User = "", "", nil
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	place.path = portPath(parsed.String())
	return place, nil
}

// isOn says whether name is one of the job's hosts.
func (job addressJob) isOn(name string) bool {
	if job.place.SlurmNode != "" && strings.EqualFold(name, job.place.SlurmNode) {
		return true
	}
	for _, host := range job.place.Hosts {
		if sameHost(name, host) {
			return true
		}
	}
	return false
}

// sameHost compares host names, one of which may lack the domain. Addresses
// are not names.
func sameHost(a, b string) bool {
	if strings.EqualFold(a, b) {
		return true
	}
	if net.ParseIP(a) != nil || net.ParseIP(b) != nil {
		return false
	}
	shortA, domainA, _ := strings.Cut(a, ".")
	shortB, domainB, _ := strings.Cut(b, ".")
	return strings.EqualFold(shortA, shortB) && (domainA == "" || domainB == "")
}

var plainShellWord = regexp.MustCompile(`^[A-Za-z0-9._@:%+-]+$`)

// forwardCommand, run on the user's own computer, brings place's port there.
// It is not one for this server's host, where ssh -L would open the port to
// every user.
func (place addressPlace) forwardCommand() string {
	if place.host == "" || strings.HasPrefix(place.host, "-") {
		return ""
	}
	word := func(text string) string {
		if plainShellWord.MatchString(text) {
			return text
		}
		return executor.ShellQuote(text)
	}
	command := "ssh "
	if !place.here {
		command += "-J " + word(thisHost()) + " "
	}
	return command + fmt.Sprintf("-L %d:127.0.0.1:%d ", place.port, place.port) + word(place.host)
}

// describeAddress says how place opens for the page that sent request.
func (s site) describeAddress(request *http.Request, job addressJob, printed printedAddress, place addressPlace) (logAddress, error) {
	answer := logAddress{printedAddress: printed, Kind: place.kind, At: place.host}
	if place.kind == addressWeb {
		return answer, nil
	}
	closed := func(reason string) (logAddress, error) {
		answer.Kind, answer.Command, answer.Reason = addressClosed, "", reason
		return answer, nil
	}
	if place.host == "" {
		return closed("The host of this job is not recorded, so where this address is cannot be told.")
	}
	if !place.here || printed.Host != "" {
		if !job.place.Running {
			return closed("The job has ended.")
		}
	}
	answer.Command = place.forwardCommand()
	if err := s.refusesPorts(request); err != nil {
		answer.Reason = err.Error()
		return answer, nil
	}
	if !place.http {
		answer.Reason = "Only http addresses open through rotari web."
		return answer, nil
	}
	if place.here {
		if place.port == servingPort(request) {
			return closed(ownPortRefusal(place.port).Error())
		}
		if _, err := portStatus(place.port); err != nil {
			if errors.As(err, new(portRefusal)) {
				return closed(err.Error())
			}
			return answer, err
		}
		answer.Kind, answer.Command = addressPort, ""
		return answer, nil
	}
	if err := s.refusesNode(job, place); err != nil {
		answer.Reason = err.Error()
		return answer, nil
	}
	answer.Connect = true
	return answer, nil
}

// refusesPorts is why the page that sent request opens no port at all.
func (s site) refusesPorts(request *http.Request) error {
	switch {
	case s.Ports == nil:
		return portRefusal{http.StatusForbidden, "rotari web opens ports only with --allow-terminal."}
	case !isDirectLoopbackRequest(request):
		return portRefusal{http.StatusForbidden, portsNeedLocalhost}
	}
	return nil
}

// refusesNode is why rotari does not connect to place, on another host.
func (s site) refusesNode(job addressJob, place addressPlace) error {
	if !s.Ports.overSSH {
		return portRefusal{http.StatusForbidden, "Connecting to jobs on other hosts is turned off (--terminal-job-ports=false)."}
	}
	if place.node == nil {
		return portRefusal{http.StatusForbidden, "rotari connects only to the hosts it recorded for its jobs, not to one that a log names."}
	}
	// The record says where, and with which options, ssh goes.
	if trusted, reason := artifactRecordsTrust(job.baseDir, job.asked.ProjectName, job.asked.RunID); !trusted {
		return portRefusal{http.StatusForbidden, "The records of this job could be changed by another user, so rotari does not connect to where they say it runs: " + reason}
	}
	return nil
}

func decodeLogAddresses(writer http.ResponseWriter, request *http.Request, asked any) bool {
	if mediaType, _, _ := mime.ParseMediaType(request.Header.Get(headerContentType)); mediaType != "application/json" {
		http.Error(writer, "addresses are asked about with a JSON body", http.StatusUnsupportedMediaType)
		return false
	}
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 2*(linkCandidateLimit+64)*(linkCandidatesLimit+4)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(asked); err != nil {
		writeWebError(writer, fmt.Errorf("invalid request: %w", err))
		return false
	}
	return true
}

// serveLogAddresses answers POST with how the addresses in a job's log open.
func (s site) serveLogAddresses(baseDir string, writer http.ResponseWriter, request *http.Request) {
	var asked logAddressesRequest
	if !decodeLogAddresses(writer, request, &asked) {
		return
	}
	if len(asked.Addresses) > linkCandidatesLimit {
		writeWebError(writer, fmt.Errorf("at most %d addresses at once", linkCandidatesLimit))
		return
	}
	job, err := s.addressJobOf(baseDir, asked.logJobRequest)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	answers := make([]logAddress, 0, len(asked.Addresses))
	for _, printed := range asked.Addresses {
		place, err := job.locate(printed)
		if err != nil {
			writeWebError(writer, err)
			return
		}
		answer, err := s.describeAddress(request, job, printed, place)
		if err != nil {
			http.Error(writer, err.Error(), http.StatusInternalServerError)
			return
		}
		answers = append(answers, answer)
	}
	noStore(writer)
	writeWebJSON(writer, struct {
		Addresses []logAddress `json:"addresses"`
	}{answers})
}

// serveLogAddressOpen answers POST with the address that opens one in a job's
// log, as POST /_terminal/ports/open does, after connecting to the job's host
// when that is another one.
func (s site) serveLogAddressOpen(baseDir string, writer http.ResponseWriter, request *http.Request) {
	var asked logAddressOpenRequest
	if !decodeLogAddresses(writer, request, &asked) {
		return
	}
	noStore(writer)
	refuse := func(err error) {
		var refusal portRefusal
		if errors.As(err, &refusal) {
			http.Error(writer, refusal.message, refusal.status)
			return
		}
		writeWebError(writer, err)
	}
	if err := s.refusesPorts(request); err != nil {
		refuse(err)
		return
	}
	job, err := s.addressJobOf(baseDir, asked.logJobRequest)
	if err != nil {
		refuse(err)
		return
	}
	place, err := job.locate(asked.printedAddress)
	if err != nil {
		refuse(err)
		return
	}
	answer, err := s.describeAddress(request, job, asked.printedAddress, place)
	switch {
	case err != nil:
		http.Error(writer, err.Error(), http.StatusInternalServerError)
	case answer.Kind == addressPort:
		s.openHere(writer, request, place.port, place.path)
	case answer.Kind == addressWeb:
		refuse(portRefusal{http.StatusBadRequest, "this address needs no port of rotari web"})
	case !answer.Connect:
		refuse(portRefusal{http.StatusConflict, answer.Reason})
	default:
		port := s.jobPortOf(job, place)
		if err := s.Ports.connectJobPort(port); err != nil {
			refuse(err)
			return
		}
		s.answerJobPort(writer, request, port, place.path)
	}
}

func (s site) jobPortOf(job addressJob, place addressPlace) *jobPort {
	title := job.spec.Name
	if title == "" {
		title = job.asked.JobID
	}
	path, _, _ := strings.Cut(place.path, "#")
	path, _, _ = strings.Cut(path, "?")
	return &jobPort{
		target: portTarget{port: place.port, job: jobPortID(job.baseDir, job.asked.ProjectName, job.dir, place.host)},
		node:   *place.node, path: path,
		project: job.asked.ProjectName, run: job.asked.RunID, job: job.asked.JobID, title: title,
		running: func() bool {
			now, err := jobstatus.AttemptPlace(s.Store, job.dir)
			return err == nil && now.Running
		},
	}
}

// answerJobPort answers with the addresses that open path of port, as openHere
// does for one of this host.
func (s site) answerJobPort(writer http.ResponseWriter, request *http.Request, port *jobPort, path string) {
	writeTerminalJSON(writer, http.StatusOK, openedPort{
		URL: s.Ports.ticket(request, port.target, path), Tab: portTabAddress(port.target, path),
		Port: port.target.port, ID: port.target.job, Name: fmt.Sprintf("%s :%d", port.title, port.target.port),
	})
}
