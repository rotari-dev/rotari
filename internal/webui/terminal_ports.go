package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/openedports"
	"github.com/rotari-dev/rotari/internal/portlistener"
	"github.com/rotari-dev/rotari/internal/terminal"
)

// terminalPortsPath lists the ports opened or added here. Under it, find says
// which printed addresses are ports to open, open opens one, add and edit put
// one in the list and change what the user set for it, and remove forgets one.
const terminalPortsPath = terminalPrefix + "ports"

// portsNeedLocalhost is why a page at another name than localhost opens no
// port: pPORT.localhost would lead to the browser's own machine.
const portsNeedLocalhost = "Ports open only when rotari web is opened as localhost, on its own host or through ssh -L."

const portNumberProblem = "port must be a number from 1 to 65535"

// terminalPortAddresses is how many addresses one find may ask about.
const terminalPortAddresses = 16

// terminalPortNameLimit is how many characters a port's name may have.
const terminalPortNameLimit = 100

// terminalPort is a port of this host. Name and Path are what the user set.
// State is running, stopped, or unavailable, looked up for this answer. Program
// names what listens now, or for a port that is not running, what did when it
// was opened.
type terminalPort struct {
	Port    int                `json:"port"`
	Name    string             `json:"name,omitempty"`
	Path    string             `json:"path,omitempty"`
	State   portlistener.State `json:"state"`
	Program string             `json:"program,omitempty"`
	// Address is the printed address a find asked about, and PID tells one
	// start of its program from the next.
	Address string `json:"address,omitempty"`
	PID     int    `json:"pid,omitempty"`
}

// terminalPortsResponse is the list. Unavailable says why this page can open
// none.
type terminalPortsResponse struct {
	Ports       []terminalPort    `json:"ports"`
	JobPorts    []terminalJobPort `json:"job_ports,omitempty"`
	Unavailable string            `json:"unavailable,omitempty"`
}

// terminalJobPort is a port of a job on another host, opened from its log. State
// is connected, or ended once the job has.
type terminalJobPort struct {
	ID          string `json:"id"`
	Port        int    `json:"port"`
	Host        string `json:"host"`
	Path        string `json:"path,omitempty"`
	State       string `json:"state"`
	ProjectName string `json:"project_name"`
	RunID       string `json:"run_id"`
	JobID       string `json:"job_id"`
	Job         string `json:"job"`
}

// terminalPortSettings is a port to add, or to edit, with all that the user
// sets for it.
type terminalPortSettings struct {
	Port int    `json:"port"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// terminalPortRequest opens or removes Port, a job's one with ID, or opens
// Address, one printed in a shell, whose path is then opened too.
type terminalPortRequest struct {
	Port    int    `json:"port,omitempty"`
	ID      string `json:"id,omitempty"`
	Address string `json:"address,omitempty"`
}

type terminalPortFindRequest struct {
	Addresses []string `json:"addresses"`
}

func (s site) serveTerminalPorts(writer http.ResponseWriter, request *http.Request, action string) {
	writer.Header().Set("Cache-Control", "no-store")
	if s.Ports == nil {
		http.NotFound(writer, request)
		return
	}
	if action == "" {
		if request.Method != http.MethodGet {
			writer.Header().Set("Allow", http.MethodGet)
			http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.listPorts(writer, request)
		return
	}
	if request.Method != http.MethodPost {
		writer.Header().Set("Allow", http.MethodPost)
		http.Error(writer, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	// A form from another site cannot send JSON without a preflight, which is never granted.
	if mediaType, _, _ := mime.ParseMediaType(request.Header.Get(headerContentType)); mediaType != "application/json" {
		http.Error(writer, "a port is asked for with a JSON body", http.StatusUnsupportedMediaType)
		return
	}
	switch action {
	case "/find":
		var asked terminalPortFindRequest
		if decodeTerminalPort(writer, request, &asked) {
			s.findPorts(writer, request, asked)
		}
	case "/open":
		var asked terminalPortRequest
		if decodeTerminalPort(writer, request, &asked) {
			s.openPort(writer, request, asked)
		}
	case "/add", "/edit":
		var asked terminalPortSettings
		if decodeTerminalPort(writer, request, &asked) {
			s.setPort(writer, request, asked, action == "/add")
		}
	case "/remove":
		var asked terminalPortRequest
		if decodeTerminalPort(writer, request, &asked) {
			s.removePort(writer, asked)
		}
	default:
		http.NotFound(writer, request)
	}
}

func decodeTerminalPort(writer http.ResponseWriter, request *http.Request, value any) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, terminalPortAddresses*(terminalLinkLimit+16)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		http.Error(writer, "invalid request: "+err.Error(), http.StatusBadRequest)
		return false
	}
	return true
}

func (s site) listPorts(writer http.ResponseWriter, request *http.Request) {
	kept, err := s.Ports.store.List()
	if err != nil {
		http.Error(writer, "could not read the list of ports: "+err.Error(), http.StatusInternalServerError)
		return
	}
	numbers := make([]int, len(kept))
	for index, port := range kept {
		numbers[index] = port.Port
	}
	statuses, err := portsHere(numbers...)
	if err != nil {
		http.Error(writer, err.Error(), http.StatusInternalServerError)
		return
	}
	response := terminalPortsResponse{Ports: make([]terminalPort, len(kept))}
	if !isDirectLoopbackRequest(request) {
		response.Unavailable = portsNeedLocalhost
	}
	for index, port := range kept {
		status := statuses[port.Port]
		listed := terminalPort{Port: port.Port, Name: port.Name, Path: port.Path, State: status.State, Program: port.Program}
		if status.State == portlistener.Running {
			listed.Program = portProgram(status)
		}
		response.Ports[index] = listed
	}
	for _, port := range s.Ports.jobPorts() {
		listed := terminalJobPort{ID: port.target.job, Port: port.target.port, Host: port.node.Host, Path: port.path, State: "connected",
			ProjectName: port.project, RunID: port.run, JobID: port.job, Job: port.title}
		if port.ctx.Err() != nil {
			listed.State = "ended"
		}
		response.JobPorts = append(response.JobPorts, listed)
	}
	writeTerminalJSON(writer, http.StatusOK, response)
}

// portProgram names what listens on a running port, or is "" when it cannot
// be told, as of a program that ended meanwhile.
func portProgram(status portlistener.Status) string {
	if status.PID == 0 {
		return ""
	}
	label, err := terminal.ProgramLabel(status.PID)
	if err != nil {
		return ""
	}
	return label
}

// findPorts answers with those of the addresses, as shells print them, that
// are this host's and that a program of this user answers now.
func (s site) findPorts(writer http.ResponseWriter, request *http.Request, asked terminalPortFindRequest) {
	if len(asked.Addresses) > terminalPortAddresses {
		http.Error(writer, fmt.Sprintf("more than %d addresses", terminalPortAddresses), http.StatusBadRequest)
		return
	}
	found := []terminalPort{}
	if isDirectLoopbackRequest(request) {
		var numbers []int
		for _, address := range asked.Addresses {
			if port, _, ok := localAddress(address); ok && port != servingPort(request) {
				found = append(found, terminalPort{Port: port, Address: address})
				numbers = append(numbers, port)
			}
		}
		statuses, err := portsHere(numbers...)
		if err != nil {
			http.Error(writer, err.Error(), http.StatusInternalServerError)
			return
		}
		running := found[:0]
		for _, port := range found {
			if status := statuses[port.Port]; status.State == portlistener.Running {
				port.State, port.PID, port.Program = status.State, status.PID, portProgram(status)
				running = append(running, port)
			}
		}
		found = running
	}
	writeTerminalJSON(writer, http.StatusOK, terminalPortsResponse{Ports: found})
}

// localAddress reads an http address of this host, as a program prints where
// it listens: its port, and the path to open.
func localAddress(address string) (port int, path string, ok bool) {
	if len(address) > terminalLinkLimit {
		return 0, "", false
	}
	parsed, err := url.Parse(address)
	if err != nil || !strings.EqualFold(parsed.Scheme, "http") || !isThisHost(parsed.Hostname()) {
		return 0, "", false
	}
	port = 80
	if text := parsed.Port(); text != "" {
		if port, err = strconv.Atoi(text); err != nil || port < 1 || port > 65535 {
			return 0, "", false
		}
	}
	parsed.Scheme, parsed.Host, parsed.User = "", "", nil
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return port, portPath(parsed.String()), true
}

// isThisHost says whether a printed host is this one: a loopback or wildcard
// address, this host's name, or one of its addresses.
func isThisHost(host string) bool {
	if host == "" {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		// A host name that cannot be read leaves only localhost.
		local, _ := terminalLocalHost(host)
		return local
	}
	if ip.IsLoopback() || ip.IsUnspecified() {
		return true
	}
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, address := range addresses {
		if network, ok := address.(*net.IPNet); ok && network.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// setPort adds a port to the list, running or not, or edits one there.
func (s site) setPort(writer http.ResponseWriter, request *http.Request, asked terminalPortSettings, add bool) {
	if asked.Port < 1 || asked.Port > 65535 {
		http.Error(writer, portNumberProblem, http.StatusBadRequest)
		return
	}
	asked.Name = strings.TrimSpace(asked.Name)
	if utf8.RuneCountInString(asked.Name) > terminalPortNameLimit || strings.ContainsFunc(asked.Name, unicode.IsControl) {
		http.Error(writer, fmt.Sprintf("name must be at most %d characters, without control characters", terminalPortNameLimit), http.StatusBadRequest)
		return
	}
	path, ok := keptPortPath(asked.Path)
	if !ok {
		http.Error(writer, "path must be one on the port, starting with a single /, such as /lab", http.StatusBadRequest)
		return
	}
	if add && asked.Port == servingPort(request) {
		http.Error(writer, ownPortRefusal(asked.Port).Error(), http.StatusConflict)
		return
	}
	var err error
	if add {
		err = s.Ports.store.Add(openedports.Port{Port: asked.Port, Name: asked.Name, Path: path})
	} else {
		err = s.Ports.store.Edit(asked.Port, asked.Name, path)
	}
	if err != nil {
		portListProblem(writer, asked.Port, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}

// keptPortPath is a path as the list keeps it, "" for the root. It takes only
// what portPath would open as written.
func keptPortPath(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" || value == "/" {
		return "", true
	}
	if len(value) > terminalLinkLimit {
		return "", false
	}
	path := portPath(value)
	return path, path != "/"
}

// portListProblem answers why the list was not changed.
func portListProblem(writer http.ResponseWriter, port int, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, openedports.ErrNotListed):
		code = http.StatusNotFound
	case errors.Is(err, openedports.ErrListed), errors.Is(err, openedports.ErrFull):
		code = http.StatusConflict
	}
	http.Error(writer, fmt.Sprintf("port %d: %v", port, err), code)
}

// openPort keeps a port in the list and answers with the address that opens
// it, once, and the one for a tab of the Web UI: at the path in asked.Address, or at the one the user set.
func (s site) openPort(writer http.ResponseWriter, request *http.Request, asked terminalPortRequest) {
	if !isDirectLoopbackRequest(request) {
		http.Error(writer, portsNeedLocalhost, http.StatusForbidden)
		return
	}
	if asked.ID != "" {
		if asked.Address != "" {
			http.Error(writer, "address is given without id", http.StatusBadRequest)
			return
		}
		port, err := s.Ports.openJobPort(portTarget{port: asked.Port, job: asked.ID})
		if err != nil {
			http.Error(writer, err.Error(), http.StatusConflict)
			return
		}
		s.answerJobPort(writer, request, port, portPath(port.path))
		return
	}
	port, path := asked.Port, ""
	if asked.Address != "" {
		var ok bool
		if port, path, ok = localAddress(asked.Address); !ok || asked.Port != 0 {
			http.Error(writer, "address must be an http address of this host, given without port", http.StatusBadRequest)
			return
		}
	}
	if port < 1 || port > 65535 {
		http.Error(writer, portNumberProblem, http.StatusBadRequest)
		return
	}
	s.openHere(writer, request, port, path)
}

// openedPort is the answer that opens a port: once at URL, or in a tab of the
// Web UI at Tab. ID is set for a job's.
type openedPort struct {
	URL     string `json:"url"`
	Tab     string `json:"tab"`
	Port    int    `json:"port"`
	ID      string `json:"id,omitempty"`
	Name    string `json:"name,omitempty"`
	Program string `json:"program,omitempty"`
}

// openHere opens a port of this host at path, or for "" at the one the user set.
func (s site) openHere(writer http.ResponseWriter, request *http.Request, port int, path string) {
	if port == servingPort(request) {
		http.Error(writer, ownPortRefusal(port).Error(), http.StatusConflict)
		return
	}
	status, err := portStatus(port)
	if err != nil {
		code := http.StatusInternalServerError
		if errors.As(err, new(portRefusal)) {
			code = http.StatusConflict
		}
		http.Error(writer, err.Error(), code)
		return
	}
	program := portProgram(status)
	if err := s.Ports.store.Opened(port, program); err != nil {
		portListProblem(writer, port, err)
		return
	}
	kept, err := s.Ports.store.List()
	if err != nil {
		portListProblem(writer, port, err)
		return
	}
	name := ""
	for _, listed := range kept {
		if listed.Port != port {
			continue
		}
		name = listed.Name
		if path == "" {
			path = portPath(listed.Path)
		}
	}
	target := portTarget{port: port}
	writeTerminalJSON(writer, http.StatusOK, openedPort{URL: s.Ports.ticket(request, target, path), Tab: portTabAddress(target, path), Port: port, Name: name, Program: program})
}

// removePort forgets a port and ends what this server relays of it.
func (s site) removePort(writer http.ResponseWriter, asked terminalPortRequest) {
	if asked.Port < 1 || asked.Address != "" {
		http.Error(writer, "remove names a port", http.StatusBadRequest)
		return
	}
	if asked.ID != "" {
		if !s.Ports.removeJobPort(portTarget{port: asked.Port, job: asked.ID}) {
			http.Error(writer, fmt.Sprintf("port %d of that job is not in the list", asked.Port), http.StatusNotFound)
			return
		}
		writer.WriteHeader(http.StatusNoContent)
		return
	}
	if err := s.Ports.store.Remove(asked.Port); err != nil {
		http.Error(writer, "could not remove the port: "+err.Error(), http.StatusInternalServerError)
		return
	}
	s.Ports.endSessions(portTarget{port: asked.Port})
	writer.WriteHeader(http.StatusNoContent)
}
