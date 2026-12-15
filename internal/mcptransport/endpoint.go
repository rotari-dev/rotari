package mcptransport

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/lease"
)

const (
	defaultDirectoryMode = 0o700
	socketMode           = 0o600
	recordMode           = 0o600
	maxSessions          = 64
)

// ErrAlreadyListening means another process holds the listener lease.
var ErrAlreadyListening = errors.New("an MCP listener already holds the master directory lease")

// ErrSocketPathTooLong means a socket path does not fit in a Unix socket
// address, so the system would refuse it with a bare "invalid argument".
var ErrSocketPathTooLong = errors.New("socket path is too long")

// maxSocketPathBytes is the longest path a Unix socket address holds with its
// terminating NUL: 107 bytes on Linux and 103 on macOS.
var maxSocketPathBytes = len(syscall.RawSockaddrUnix{}.Path) - 1

func checkSocketPathLength(path string) error {
	if len(path) > maxSocketPathBytes {
		return fmt.Errorf("%w: %q is %d bytes; this system allows at most %d", ErrSocketPathTooLong, path, len(path), maxSocketPathBytes)
	}
	return nil
}

// Endpoint describes the listener that clients connect to.
type Endpoint struct {
	InstanceID string    `json:"instance_id"`
	Host       string    `json:"host"`
	PID        int       `json:"pid"`
	Socket     string    `json:"socket"`
	Executable string    `json:"executable"`
	Version    string    `json:"version"`
	StartedAt  time.Time `json:"started_at"`
	Tools      string    `json:"tools"`
}

// Listener owns a Unix-domain MCP listener and its endpoint lease.
type Listener struct {
	listener    *net.UnixListener
	lease       *os.File
	recordPath  string
	endpoint    Endpoint
	socketInfo  os.FileInfo
	connections map[*net.UnixConn]struct{}
	mu          sync.Mutex
	closeOnce   sync.Once
	closeErr    error
}

// Listen creates an owner-only Unix socket and publishes its endpoint record.
// An empty socketPath selects the per-host default under masterDir.
func Listen(masterDir, socketPath, executable, version, tools string) (*Listener, error) {
	mcpDir := filepath.Join(masterDir, "mcp")
	if err := os.MkdirAll(mcpDir, defaultDirectoryMode); err != nil {
		return nil, fmt.Errorf("create MCP state directory: %w", err)
	}
	if err := requirePrivateDirectory(mcpDir); err != nil {
		return nil, err
	}
	leaseFile, err := lease.Hold(filepath.Join(mcpDir, "listener.lease"), recordMode, 0)
	if err != nil {
		if errors.Is(err, lease.ErrHeld) {
			return nil, ErrAlreadyListening
		}
		return nil, err
	}
	fail := func(err error) (*Listener, error) {
		_ = leaseFile.Close()
		return nil, err
	}

	recordPath := filepath.Join(mcpDir, "endpoint.json")
	host, err := os.Hostname()
	if err != nil {
		return fail(fmt.Errorf("detect MCP listener host: %w", err))
	}
	host = strings.SplitN(host, ".", 2)[0]
	explicitSocket := socketPath != ""
	if !explicitSocket {
		socketPath = filepath.Join(mcpDir, host+".sock")
	} else if !filepath.IsAbs(socketPath) {
		return fail(errors.New("MCP socket path must be absolute"))
	}
	socketPath = filepath.Clean(socketPath)
	if err := checkSocketPathLength(socketPath); err != nil {
		return fail(err)
	}
	if explicitSocket {
		if err := requireSocketParent(socketPath); err != nil {
			return fail(err)
		}
	}

	old, err := readEndpoint(recordPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fail(fmt.Errorf("read existing MCP endpoint: %w", err))
	}
	if old != nil {
		if old.Host != host {
			return fail(fmt.Errorf("MCP endpoint belongs to host %q (pid %d); verify it is stopped before replacing it", old.Host, old.PID))
		}
		if err := removeStaleSocket(old.Socket); err != nil {
			return fail(err)
		}
	}
	if socketPath != oldSocket(old) {
		if err := refuseExistingSocket(socketPath); err != nil {
			return fail(err)
		}
	}

	mask := syscall.Umask(0o177)
	unixListener, err := net.ListenUnix("unix", &net.UnixAddr{Name: socketPath, Net: "unix"})
	syscall.Umask(mask)
	if err != nil {
		return fail(fmt.Errorf("listen on MCP socket %q: %w", socketPath, err))
	}
	unixListener.SetUnlinkOnClose(false)
	if err := os.Chmod(socketPath, socketMode); err != nil {
		_ = unixListener.Close()
		return fail(fmt.Errorf("secure MCP socket: %w", err))
	}
	info, err := os.Lstat(socketPath)
	if err != nil {
		_ = unixListener.Close()
		return fail(fmt.Errorf("inspect MCP socket: %w", err))
	}
	if info.Mode()&os.ModeSocket == 0 || info.Mode().Perm() != socketMode {
		_ = unixListener.Close()
		return fail(errors.New("MCP socket did not have the required socket type and mode"))
	}
	executable, err = filepath.Abs(executable)
	if err != nil {
		_ = unixListener.Close()
		return fail(fmt.Errorf("resolve rotari executable: %w", err))
	}
	instanceID, err := newInstanceID()
	if err != nil {
		_ = unixListener.Close()
		_ = os.Remove(socketPath)
		return fail(fmt.Errorf("create MCP listener instance ID: %w", err))
	}
	endpoint := Endpoint{
		InstanceID: instanceID, Host: host, PID: os.Getpid(), Socket: socketPath, Executable: executable,
		Version: version, StartedAt: time.Now().UTC(), Tools: tools,
	}
	if err := writeEndpoint(recordPath, endpoint); err != nil {
		_ = unixListener.Close()
		_ = os.Remove(socketPath)
		return fail(fmt.Errorf("publish MCP endpoint: %w", err))
	}
	return &Listener{
		listener: unixListener, lease: leaseFile,
		recordPath: recordPath, endpoint: endpoint, socketInfo: info,
		connections: make(map[*net.UnixConn]struct{}),
	}, nil
}

func newInstanceID() (string, error) {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(value[:]), nil
}

func oldSocket(endpoint *Endpoint) string {
	if endpoint == nil {
		return ""
	}
	return endpoint.Socket
}

func readEndpoint(path string) (*Endpoint, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var endpoint Endpoint
	if err := json.Unmarshal(data, &endpoint); err != nil {
		return nil, fmt.Errorf("invalid endpoint record: %w", err)
	}
	if endpoint.InstanceID == "" || endpoint.Host == "" || endpoint.PID <= 1 || !filepath.IsAbs(endpoint.Socket) {
		return nil, errors.New("invalid endpoint record fields")
	}
	return &endpoint, nil
}

func writeEndpoint(path string, endpoint Endpoint) error {
	data, err := json.Marshal(endpoint)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".endpoint-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(recordMode); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempPath, path)
}

func requirePrivateDirectory(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("inspect MCP state directory: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("MCP state path must be a directory, not a symlink")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Getuid() {
		return errors.New("MCP state directory must be owned by the current user")
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("MCP state directory %q must have mode 0700", path)
	}
	return nil
}

func requireSocketParent(path string) error {
	parent := filepath.Dir(path)
	info, err := os.Lstat(parent)
	if err != nil {
		return fmt.Errorf("inspect MCP socket parent: %w", err)
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("MCP socket parent must be a directory, not a symlink")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Getuid() {
		return errors.New("MCP socket parent must be owned by the current user")
	}
	if info.Mode().Perm()&0o022 != 0 {
		return errors.New("MCP socket parent must not be writable by group or others")
	}
	return nil
}

func refuseExistingSocket(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect MCP socket path: %w", err)
	}
	return fmt.Errorf("MCP socket path %q already exists; refusing to remove an unrecognized endpoint (%s)", path, info.Mode())
}

func removeStaleSocket(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("existing MCP endpoint has an invalid socket path")
	}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect stale MCP socket: %w", err)
	}
	if info.Mode()&os.ModeSocket == 0 || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("existing MCP endpoint path %q is not a Unix socket; refusing to remove it", path)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || int(stat.Uid) != os.Getuid() {
		return errors.New("stale MCP socket is not owned by the current user")
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove stale MCP socket: %w", err)
	}
	return nil
}

// EndpointPath returns the endpoint record path for a master directory.
func EndpointPath(masterDir string) string {
	return filepath.Join(masterDir, "mcp", "endpoint.json")
}

// Endpoint returns the record this listener published.
func (listener *Listener) Endpoint() Endpoint {
	return listener.endpoint
}

// CurrentHost returns the short local hostname used by endpoint records.
func CurrentHost() (string, error) {
	host, err := os.Hostname()
	if err != nil {
		return "", err
	}
	return strings.SplitN(host, ".", 2)[0], nil
}
