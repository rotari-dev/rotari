package portlistener

import (
	"bufio"
	"bytes"
	"fmt"
	"net"
	"slices"
	"strconv"
	"strings"
)

// parseLsof reads `lsof -F pn` output, used on macOS: a "pPID" line starts each
// process and "nADDRESS:PORT" lines name its sockets.
func parseLsof(output []byte, ports []int, groupOf func(pid int) (int, error)) ([]Listener, error) {
	var listeners []Listener
	pid, pgid := 0, 0
	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			continue
		}
		switch line[0] {
		case 'p':
			var err error
			if pid, err = strconv.Atoi(line[1:]); err != nil {
				return nil, fmt.Errorf("invalid lsof process line %q", line)
			}
			if pgid, err = groupOf(pid); err != nil {
				// The process exited; its sockets are gone with it.
				pgid = 0
			}
		case 'n':
			host, portText, err := net.SplitHostPort(line[1:])
			if err != nil {
				continue
			}
			port, err := strconv.Atoi(portText)
			if err != nil || !slices.Contains(ports, port) {
				continue
			}
			ip := net.IPv4zero
			if host != "*" {
				if ip = net.ParseIP(host); ip == nil {
					return nil, fmt.Errorf("invalid lsof address line %q", line)
				}
			}
			if acceptsLoopback(ip) {
				listeners = append(listeners, Listener{Port: port, IP: ip, Own: true, PID: pid, PGID: pgid})
			}
		}
	}
	return listeners, scanner.Err()
}

// parseNetstat reads macOS's `netstat -an -p tcp`: the sockets that listen on
// ports, with nothing said of whose they are. An address is written
// ADDRESS.PORT, * for a wildcard, and tcp4, tcp6, or tcp46 before it says of
// which kind.
func parseNetstat(output []byte, ports []int) []Listener {
	var listeners []Listener
	for _, line := range strings.Split(string(output), "\n") {
		// Proto Recv-Q Send-Q Local-Address Foreign-Address (state)
		fields := strings.Fields(line)
		if len(fields) < 6 || !strings.HasPrefix(fields[0], "tcp") || fields[5] != "LISTEN" {
			continue
		}
		dot := strings.LastIndexByte(fields[3], '.')
		if dot < 0 {
			continue
		}
		port, err := strconv.Atoi(fields[3][dot+1:])
		if err != nil || !slices.Contains(ports, port) {
			continue
		}
		var ip net.IP
		switch host := fields[3][:dot]; {
		case host != "*":
			ip = net.ParseIP(host)
		case fields[0] == "tcp4":
			ip = net.IPv4zero
		default:
			ip = net.IPv6unspecified
		}
		if ip != nil && acceptsLoopback(ip) {
			listeners = append(listeners, Listener{Port: port, IP: ip})
		}
	}
	return listeners
}

// addForeign is own with the sockets of all that own does not hold. lsof
// writes every wildcard as *, so own's wildcard stands for one of either
// kind.
func addForeign(own, all []Listener) []Listener {
	listeners := slices.Clone(own)
	for _, socket := range all {
		if !slices.ContainsFunc(own, func(mine Listener) bool {
			return mine.Port == socket.Port && (mine.IP.Equal(socket.IP) || mine.IP.IsUnspecified() && socket.IP.IsUnspecified())
		}) {
			listeners = append(listeners, socket)
		}
	}
	return listeners
}
