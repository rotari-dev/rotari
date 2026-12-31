package webui

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/nodeport"
	"github.com/rotari-dev/rotari/internal/portlistener"
)

// A port of a running job on another host opens as one of this host does
// (port_relay.go), through the user's own ssh. It is connected to only when
// asked for, only while the job runs, and only if the port is this user's
// there.

const (
	// jobPortCheck is how often a job is looked at whose port is open.
	jobPortCheck = 2 * time.Second
	// jobPortAnswerLife is how long a node's answer on whose the port is holds:
	// a page makes many connections, and each question is one more ssh.
	jobPortAnswerLife = 5 * time.Second
	// jobPortIdle keeps a connection for the next request longer than one of
	// this host, since ssh takes long to start.
	jobPortIdle = 2 * time.Minute
	// jobPortLimit is how many the list has at most.
	jobPortLimit = 50
)

// jobPort is a port of one attempt of a job, on the host it runs on.
type jobPort struct {
	target portTarget
	node   nodeport.Node
	// path is where the list opens it, without a query, which may hold a secret.
	path                     string
	project, run, job, title string
	// running says whether the attempt still runs.
	running func() bool
	added   time.Time
	// ctx ends every connection to the port.
	ctx context.Context
	end context.CancelFunc

	mu      sync.Mutex
	status  portlistener.Status
	problem error
	answers time.Time
}

// jobPortID names one attempt's port on one host, the same each time, so that a
// page finds what it keeps in the browser again, and another job's never does.
func jobPortID(baseDir, project, attemptDir, host string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{baseDir, project, attemptDir, host}, "\x00")))
	return hex.EncodeToString(sum[:8])
}

// lookup asks the node whose the port is, unless it answered just now, and
// refuses one that is not this user's alone.
func (port *jobPort) lookup(again bool) (portlistener.Status, error) {
	port.mu.Lock()
	defer port.mu.Unlock()
	if again || time.Since(port.answers) > jobPortAnswerLife {
		port.status, port.problem = port.node.Lookup(port.ctx, port.target.port)
		if port.problem == nil {
			port.problem = refuseJobPort(port.node.Host, port.target.port, port.status.State)
		} else {
			port.problem = portRefusal{http.StatusBadGateway, port.problem.Error()}
		}
		port.answers = time.Now()
	}
	return port.status, port.problem
}

// refuseJobPort is why a port of host in state is not connected to; nil when it
// is.
func refuseJobPort(host string, port int, state portlistener.State) error {
	switch state {
	case portlistener.Running:
		return nil
	case portlistener.Unavailable:
		return portRefusal{http.StatusForbidden, fmt.Sprintf("Port %d is in use by another user on %s, so rotari does not open it.", port, host)}
	}
	return portRefusal{http.StatusBadGateway, fmt.Sprintf("Nothing is running on port %d of %s that ssh could reach there. A program in a container with a network of its own is not found this way.", port, host)}
}

func jobEndedRefusal(port *jobPort) error {
	return portRefusal{http.StatusGone, fmt.Sprintf("Job %s has ended, and its port %d on %s was closed with it.", port.title, port.target.port, port.node.Host)}
}

// connectJobPort puts port in the list, if its node says that it is this
// user's. One already there stays, and is asked about again.
func (relay *PortRelay) connectJobPort(port *jobPort) error {
	relay.mu.Lock()
	listed := relay.jobs[port.target]
	full := listed == nil && len(relay.jobs) >= jobPortLimit
	relay.mu.Unlock()
	if full && !relay.forgetEndedJobPort() {
		return portRefusal{http.StatusConflict, fmt.Sprintf("%d ports of jobs are open; disconnect one in Ports first.", jobPortLimit)}
	}
	if listed != nil && listed.ctx.Err() == nil {
		_, err := listed.lookup(true)
		return err
	}
	port.ctx, port.end = context.WithCancel(context.Background())
	port.added = time.Now()
	if _, err := port.lookup(true); err != nil {
		port.end()
		return err
	}
	relay.mu.Lock()
	defer relay.mu.Unlock()
	if other := relay.jobs[port.target]; other != nil && other.ctx.Err() == nil {
		// Asked for twice at once.
		port.end()
		return nil
	}
	relay.jobs[port.target] = port
	go relay.watchJobPort(port)
	return nil
}

// watchJobPort closes port when its job ends.
func (relay *PortRelay) watchJobPort(port *jobPort) {
	ticker := time.NewTicker(jobPortCheck)
	defer ticker.Stop()
	for port.running() {
		select {
		case <-port.ctx.Done():
			return
		case <-ticker.C:
		}
	}
	relay.closeJobPort(port)
}

// closeJobPort ends port's connections and sessions and leaves it in the list.
func (relay *PortRelay) closeJobPort(port *jobPort) {
	port.end()
	relay.endSessions(port.target)
	relay.mu.Lock()
	transport := relay.transports[port.target]
	delete(relay.transports, port.target)
	relay.mu.Unlock()
	if transport != nil {
		transport.CloseIdleConnections()
	}
}

// openJobPort is the listed port that target names, while its job runs.
func (relay *PortRelay) openJobPort(target portTarget) (*jobPort, error) {
	relay.mu.Lock()
	port := relay.jobs[target]
	relay.mu.Unlock()
	if port == nil {
		return nil, portRefusal{http.StatusForbidden, fmt.Sprintf("This port %d of a job is not connected. Open it from the job's log.", target.port)}
	}
	if port.ctx.Err() != nil || !port.running() {
		return nil, jobEndedRefusal(port)
	}
	return port, nil
}

// dialJobPort connects to target through an ssh that ends with its job.
func (relay *PortRelay) dialJobPort(target portTarget) (net.Conn, error) {
	port, err := relay.openJobPort(target)
	if err != nil {
		return nil, err
	}
	status, err := port.lookup(false)
	if err != nil {
		return nil, err
	}
	return port.node.Dial(port.ctx, status.Addresses[0], target.port)
}

// removeJobPort disconnects target and forgets it.
func (relay *PortRelay) removeJobPort(target portTarget) bool {
	relay.mu.Lock()
	port := relay.jobs[target]
	delete(relay.jobs, target)
	relay.mu.Unlock()
	if port != nil {
		relay.closeJobPort(port)
	}
	return port != nil
}

func (relay *PortRelay) closeJobPorts() {
	for _, port := range relay.jobPorts() {
		relay.removeJobPort(port.target)
	}
}

// jobPorts are the listed ports of jobs, the first opened first.
func (relay *PortRelay) jobPorts() []*jobPort {
	relay.mu.Lock()
	defer relay.mu.Unlock()
	ports := make([]*jobPort, 0, len(relay.jobs))
	for _, port := range relay.jobs {
		ports = append(ports, port)
	}
	slices.SortFunc(ports, func(a, b *jobPort) int { return a.added.Compare(b.added) })
	return ports
}

// forgetEndedJobPort makes room for one more port, if a job of one has ended.
func (relay *PortRelay) forgetEndedJobPort() bool {
	for _, port := range relay.jobPorts() {
		if port.ctx.Err() != nil {
			return relay.removeJobPort(port.target)
		}
	}
	return false
}
