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

	"github.com/rotari-dev/rotari/internal/portlistener"
	"github.com/rotari-dev/rotari/internal/terminal"
)

// terminalPortsPath lists the ports opened from the panel. Under it, find says
// which printed addresses are ports to open, open opens one, and remove
// forgets one.
const terminalPortsPath = terminalPrefix + "ports"

// portsNeedLocalhost is why a page at another name than localhost opens no
// port: pPORT.localhost would lead to the browser's own machine.
const portsNeedLocalhost = "Ports open only when rotari web is opened as localhost, on its own host or through ssh -L."

// terminalPortAddresses is how many addresses one find may ask about.
const terminalPortAddresses = 16

// terminalPort is a port of this host. State is running, stopped, or
// unavailable, looked up for this answer. Program names what listens now, or
// for a port that is not running, what did when it was opened.
type terminalPort struct {
	Port    int                `json:"port"`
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
	Ports       []terminalPort `json:"ports"`
	Unavailable string         `json:"unavailable,omitempty"`
}

// terminalPortRequest opens or removes Port, or opens Address, one printed in
// a shell, whose path is then opened too.
type terminalPortRequest struct {
	Port    int    `json:"port,omitempty"`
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
		http.Error(writer, "could not read the opened ports: "+err.Error(), http.StatusInternalServerError)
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
		listed := terminalPort{Port: port.Port, State: status.State, Program: port.Program}
		if status.State == portlistener.Running {
			listed.Program = portProgram(status)
		}
		response.Ports[index] = listed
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

// openPort keeps a port in the list and answers with the address that opens
// it, once.
func (s site) openPort(writer http.ResponseWriter, request *http.Request, asked terminalPortRequest) {
	if !isDirectLoopbackRequest(request) {
		http.Error(writer, portsNeedLocalhost, http.StatusForbidden)
		return
	}
	port, path := asked.Port, "/"
	if asked.Address != "" {
		var ok bool
		if port, path, ok = localAddress(asked.Address); !ok || asked.Port != 0 {
			http.Error(writer, "address must be an http address of this host, given without port", http.StatusBadRequest)
			return
		}
	}
	if port < 1 || port > 65535 {
		http.Error(writer, "port must be a number from 1 to 65535", http.StatusBadRequest)
		return
	}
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
	if err := s.Ports.store.Add(port, program); err != nil {
		http.Error(writer, "could not keep the port in the list: "+err.Error(), http.StatusInternalServerError)
		return
	}
	writeTerminalJSON(writer, http.StatusOK, struct {
		URL     string `json:"url"`
		Port    int    `json:"port"`
		Program string `json:"program,omitempty"`
	}{s.Ports.ticket(request, port, path), port, program})
}

// removePort forgets a port and ends what this server relays of it.
func (s site) removePort(writer http.ResponseWriter, asked terminalPortRequest) {
	if asked.Port < 1 || asked.Address != "" {
		http.Error(writer, "remove names a port", http.StatusBadRequest)
		return
	}
	if err := s.Ports.store.Remove(asked.Port); err != nil {
		http.Error(writer, "could not remove the port: "+err.Error(), http.StatusInternalServerError)
		return
	}
	s.Ports.endSessions(asked.Port)
	writer.WriteHeader(http.StatusNoContent)
}
