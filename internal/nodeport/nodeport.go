// Package nodeport reaches a TCP port of another host's loopback through the
// user's own ssh, after asking that host whose port it is. Nothing of rotari
// runs there, and nothing listens on this host. It knows nothing of jobs or
// HTTP.
package nodeport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/portlistener"
)

// Node is a host as ssh reaches it.
type Node struct {
	// Host is ssh's destination, and Options what goes before it.
	Host    string
	Options []string
}

const (
	// lookupLimit is how long a node may take to say who listens.
	lookupLimit = 30 * time.Second
	// tableLimit is more than any node's tables hold; an answer cut off there
	// lacks its end, and is refused.
	tableLimit = 64 << 20
	saidLimit  = 4096
	// drainLimit is how long to wait for an ssh that has ended, whose output a
	// connection that the user's config shares may hold open.
	drainLimit = 2 * time.Second
)

// Marks around the answer's parts: a login shell's startup files may print, and
// an answer without its end is not whole.
const (
	markUser = "rotari-port-user"
	markTCP  = "rotari-port-tcp"
	markTCP6 = "rotari-port-tcp6"
	markEnd  = "rotari-port-end"
)

// lookupCommand prints this user's number and the listening sockets, which any
// user may read. It is in single quotes, which every login shell reads alike.
const lookupCommand = `sh -c 'echo ` + markUser + ` && id -u && echo ` + markTCP + ` && cat /proc/net/tcp && echo ` + markTCP6 +
	` && if [ -e /proc/net/tcp6 ]; then cat /proc/net/tcp6; fi && echo ` + markEnd + `'`

// command is ssh to node, never asking anything, as nobody would see it. What
// arguments say comes before the node's own options, since ssh keeps the first.
func (node Node) command(ctx context.Context, logLevel string, arguments ...string) (*exec.Cmd, error) {
	if node.Host == "" || strings.HasPrefix(node.Host, "-") || strings.ContainsRune(node.Host, 0) {
		return nil, fmt.Errorf("%q is no host for ssh", node.Host)
	}
	arguments = append([]string{"-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=20", "-o", "LogLevel=" + logLevel,
		// A connection the config shares is used, but none is left behind.
		"-o", "ControlMaster=no"}, arguments...)
	arguments = append(append(arguments, node.Options...), "--", node.Host)
	// The user's own ssh is found on PATH, as their shell would find it.
	command := exec.CommandContext(ctx, "ssh", arguments...) // NOSONAR: ssh comes from the user's PATH by design.
	command.WaitDelay = drainLimit
	return command, nil
}

// Lookup asks node what port is there. An answer that cannot be read whole is
// an error, and so is an ssh that is refused, with what it said.
func (node Node) Lookup(ctx context.Context, port int) (portlistener.Status, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupLimit)
	defer cancel()
	command, err := node.command(ctx, "ERROR")
	if err != nil {
		return portlistener.Status{}, err
	}
	command.Args = append(command.Args, lookupCommand)
	answer, said := &limitedBuffer{limit: tableLimit}, &limitedBuffer{limit: saidLimit}
	command.Stdout, command.Stderr = answer, said
	runErr := command.Run()
	if status, err := readLookup(answer.String(), port); err == nil {
		return status, nil
	} else if runErr == nil {
		return portlistener.Status{}, fmt.Errorf("cannot tell who listens on %s: %w", node.Host, err)
	}
	if ctx.Err() != nil {
		return portlistener.Status{}, fmt.Errorf("%s did not answer ssh within %s", node.Host, lookupLimit)
	}
	var exit *exec.ExitError
	if errors.As(runErr, &exit) && exit.ExitCode() != 255 {
		return portlistener.Status{}, fmt.Errorf("cannot tell who listens on %s, which needs Linux: %s", node.Host, said.because(runErr))
	}
	return portlistener.Status{}, fmt.Errorf("ssh to %s failed: %s", node.Host, said.because(runErr))
}

// readLookup judges what lookupCommand printed.
func readLookup(answer string, port int) (portlistener.Status, error) {
	_, rest, ok := strings.Cut("\n"+answer, "\n"+markUser+"\n")
	user, rest, okUser := strings.Cut(rest, "\n"+markTCP+"\n")
	tcp, rest, okTCP := strings.Cut(rest, "\n"+markTCP6+"\n")
	tcp6, _, okEnd := strings.Cut("\n"+rest, "\n"+markEnd+"\n")
	if !ok || !okUser || !okTCP || !okEnd {
		return portlistener.Status{}, errors.New("its answer is not whole")
	}
	number, err := strconv.Atoi(user)
	if err != nil {
		return portlistener.Status{}, fmt.Errorf("its answer has no user: %q", user)
	}
	return portlistener.StatusFromProc(tcp, strings.TrimPrefix(tcp6, "\n"), number, port)
}

// Dial connects to port at address, a loopback one of node, over the input and
// output of an ssh of its own, which ends with the connection or with ctx. That
// node refused shows only in the first read or write.
func (node Node) Dial(ctx context.Context, address string, port int) (net.Conn, error) {
	target := net.JoinHostPort(address, strconv.Itoa(port))
	ctx, end := context.WithCancel(ctx)
	// Why the node's sshd did not connect, such as that it forwards nothing, is
	// said only at INFO.
	command, err := node.command(ctx, "INFO", "-W", target)
	if err != nil {
		end()
		return nil, err
	}
	theirInput, input, err := os.Pipe()
	if err != nil {
		end()
		return nil, err
	}
	output, theirOutput, err := os.Pipe()
	if err != nil {
		end()
		_ = theirInput.Close()
		_ = input.Close()
		return nil, err
	}
	connection := &sshConn{input: input, output: output, end: end, ended: make(chan struct{}), said: &limitedBuffer{limit: saidLimit}, target: nodeAddress(node.Host + " " + target)}
	command.Stdin, command.Stdout, command.Stderr = theirInput, theirOutput, connection.said
	err = command.Start()
	_ = theirInput.Close()
	_ = theirOutput.Close()
	if err != nil {
		end()
		_ = input.Close()
		_ = output.Close()
		return nil, fmt.Errorf("start ssh: %w", err)
	}
	go func() {
		if err := command.Wait(); err != nil {
			connection.problem = fmt.Errorf("ssh to %s ended: %s", node.Host, connection.said.because(err))
		}
		close(connection.ended)
	}()
	return connection, nil
}

// nodeAddress names a connection's far end.
type nodeAddress string

func (nodeAddress) Network() string        { return "ssh" }
func (address nodeAddress) String() string { return string(address) }

// sshConn is a connection through one ssh.
type sshConn struct {
	input, output *os.File
	end           context.CancelFunc
	closing       sync.Once
	// ended is closed once ssh has ended, after problem says why, nil when it
	// ended well.
	ended   chan struct{}
	problem error
	said    *limitedBuffer
	target  nodeAddress
}

func (connection *sshConn) Read(data []byte) (int, error) {
	count, err := connection.output.Read(data)
	if count == 0 && errors.Is(err, io.EOF) {
		err = connection.because(err)
	}
	return count, err
}

func (connection *sshConn) Write(data []byte) (int, error) {
	count, err := connection.input.Write(data)
	if err != nil && !errors.Is(err, os.ErrClosed) && !errors.Is(err, os.ErrDeadlineExceeded) {
		err = connection.because(err)
	}
	return count, err
}

// because is what ssh said when it ended, or err when it ended well or goes on.
func (connection *sshConn) because(err error) error {
	select {
	case <-connection.ended:
		if connection.problem != nil {
			return connection.problem
		}
	case <-time.After(2 * drainLimit):
	}
	return err
}

func (connection *sshConn) Close() error {
	connection.closing.Do(func() {
		_ = connection.input.Close()
		_ = connection.output.Close()
		connection.end()
	})
	return nil
}

func (connection *sshConn) LocalAddr() net.Addr  { return nodeAddress("ssh") }
func (connection *sshConn) RemoteAddr() net.Addr { return connection.target }

func (connection *sshConn) SetDeadline(limit time.Time) error {
	return errors.Join(connection.SetReadDeadline(limit), connection.SetWriteDeadline(limit))
}

func (connection *sshConn) SetReadDeadline(limit time.Time) error {
	return connection.output.SetReadDeadline(limit)
}

func (connection *sshConn) SetWriteDeadline(limit time.Time) error {
	return connection.input.SetWriteDeadline(limit)
}

// limitedBuffer keeps the first limit bytes written to it.
type limitedBuffer struct {
	mu    sync.Mutex
	kept  bytes.Buffer
	limit int
}

func (buffer *limitedBuffer) Write(data []byte) (int, error) {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	if room := buffer.limit - buffer.kept.Len(); room > 0 {
		buffer.kept.Write(data[:min(len(data), room)])
	}
	return len(data), nil
}

func (buffer *limitedBuffer) String() string {
	buffer.mu.Lock()
	defer buffer.mu.Unlock()
	return buffer.kept.String()
}

// because is what was written, or err when that was nothing.
func (buffer *limitedBuffer) because(err error) string {
	if said := strings.TrimSpace(buffer.String()); said != "" {
		return said
	}
	return err.Error()
}
