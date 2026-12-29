// Package portlistener says which processes of this host listen on a TCP port
// that a connection to a loopback address reaches, and whether they are this
// user's, so that a port is trusted by who holds it and not by what a program
// printed. It knows nothing of launches, terminals, or HTTP.
package portlistener

import (
	"net"
	"slices"
)

// Listener is one listening socket that can accept connections to a loopback
// address.
type Listener struct {
	Port int
	// IP is the address the socket is bound to: a loopback or an unspecified
	// one.
	IP net.IP
	// Own is set when the socket is this user's.
	Own bool
	// PID is a process that holds the socket, and PGID its process group. Both
	// are 0 when none of this user's processes holds it, and PGID is -1 when
	// processes of several groups do.
	PID, PGID int
}

// State is what a port of this host is for this user.
type State string

const (
	// Running is a port on which only this user's programs answer.
	Running State = "running"
	// Stopped is a port on which nothing listens.
	Stopped State = "stopped"
	// Unavailable is a port on which another user's program answers.
	Unavailable State = "unavailable"
)

// Status is a port's state, and for a running one the loopback addresses that
// reach it, in the order to try them, and a process that listens.
type Status struct {
	State     State
	Addresses []string
	PID       int
}

// loopbackAddresses are what a relay connects to: IPv4 first, as a program
// told to listen on localhost may take either.
var loopbackAddresses = []string{"127.0.0.1", "::1"}

// Lookup says what each port is now. It fails when listeners cannot be
// inspected on this platform, so callers never skip the check by accident.
func Lookup(ports ...int) (map[int]Status, error) {
	listeners, err := findAll(ports)
	if err != nil {
		return nil, err
	}
	statuses := make(map[int]Status, len(ports))
	for _, port := range ports {
		statuses[port] = statusOf(listeners, port)
	}
	return statuses, nil
}

// statusOf judges each loopback address by itself: another user's program on
// 127.0.0.1 does not keep this user's on ::1 from being reached there. An
// address that any socket of another user could answer is never given.
func statusOf(listeners []Listener, port int) Status {
	status := Status{State: Stopped}
	for _, address := range loopbackAddresses {
		reached, own := false, true
		pid := 0
		for _, listener := range listeners {
			if listener.Port != port || !accepts(listener.IP, address) {
				continue
			}
			reached = true
			own = own && listener.Own
			if pid == 0 {
				pid = listener.PID
			}
		}
		switch {
		case !reached:
		case own:
			status.State = Running
			status.Addresses = append(status.Addresses, address)
			if status.PID == 0 {
				status.PID = pid
			}
		case status.State == Stopped:
			status.State = Unavailable
		}
	}
	return status
}

// Reaches says whether status lets address be connected to.
func (status Status) Reaches(address string) bool {
	return slices.Contains(status.Addresses, address)
}

// accepts reports whether a socket bound to ip may receive connections to
// address, a loopback one. An IPv6 wildcard also takes IPv4 unless it was
// told not to, which cannot be seen, so it counts for both.
func accepts(ip net.IP, address string) bool {
	target := net.ParseIP(address)
	if ip.Equal(target) {
		return true
	}
	if !ip.IsUnspecified() {
		return false
	}
	return ip.To4() == nil || target.To4() != nil
}

// acceptsLoopback reports whether a socket bound to ip receives connections
// to one of loopbackAddresses.
func acceptsLoopback(ip net.IP) bool {
	return slices.ContainsFunc(loopbackAddresses, func(address string) bool { return accepts(ip, address) })
}
