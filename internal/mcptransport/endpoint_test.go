package mcptransport

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestListenerServesMultipleIndependentSessions(t *testing.T) {
	masterDir := shortTempDir(t)
	listener, err := Listen(masterDir, "", "/tmp/rotari", "test", "agent")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	server := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "test", Version: "1"}, nil)
	mcpsdk.AddTool(server, &mcpsdk.Tool{Name: "ping"}, func(_ context.Context, _ *mcpsdk.CallToolRequest, _ struct{}) (*mcpsdk.CallToolResult, struct{}, error) {
		return nil, struct{}{}, nil
	})
	go func() { done <- listener.Serve(ctx, server) }()

	first := connectClient(t, listener.endpoint.Socket)
	second := connectClient(t, listener.endpoint.Socket)
	listTools(t, first)
	listTools(t, second)
	_ = first.Close()
	listTools(t, second)
	_ = second.Close()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("listener did not stop after cancellation")
	}
	if _, err := os.Lstat(listener.endpoint.Socket); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("socket after shutdown: %v", err)
	}
	if _, err := os.Lstat(EndpointPath(masterDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("endpoint after shutdown: %v", err)
	}
}

func TestListenSecuresSocketAndRefusesSecondListener(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("peer credentials are supported only on Linux and macOS")
	}
	masterDir := shortTempDir(t)
	listener, err := Listen(masterDir, "", "/tmp/rotari", "test", "agent")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	socketInfo, err := os.Lstat(listener.endpoint.Socket)
	if err != nil {
		t.Fatal(err)
	}
	if socketInfo.Mode().Perm() != 0o600 || socketInfo.Mode()&os.ModeSocket == 0 {
		t.Fatalf("socket mode/type = %s, want socket 0600", socketInfo.Mode())
	}
	dirInfo, err := os.Stat(filepath.Dir(listener.endpoint.Socket))
	if err != nil {
		t.Fatal(err)
	}
	if dirInfo.Mode().Perm() != 0o700 {
		t.Fatalf("MCP directory mode = %04o, want 0700", dirInfo.Mode().Perm())
	}
	if _, err := Listen(masterDir, "", "/tmp/rotari", "test", "agent"); !errors.Is(err, ErrAlreadyListening) {
		t.Fatalf("second listener error = %v, want ErrAlreadyListening", err)
	}
}

func TestListenRefusesUnrecognizedSocketPath(t *testing.T) {
	masterDir := shortTempDir(t)
	socketPath := filepath.Join(shortTempDir(t), "already-exists")
	if err := os.WriteFile(socketPath, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(masterDir, socketPath, "/tmp/rotari", "test", "agent"); err == nil {
		t.Fatal("Listen accepted an unrecognized existing path")
	}
	data, err := os.ReadFile(socketPath)
	if err != nil || string(data) != "keep" {
		t.Fatalf("existing path was changed: %q, %v", data, err)
	}
}

func TestListenRemovesRecordedStaleSocket(t *testing.T) {
	masterDir := shortTempDir(t)
	first, err := Listen(masterDir, "", "/tmp/rotari", "test", "agent")
	if err != nil {
		t.Fatal(err)
	}
	socketPath := first.endpoint.Socket
	if err := first.listener.Close(); err != nil {
		t.Fatal(err)
	}
	if err := first.lease.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := Listen(masterDir, "", "/tmp/rotari", "test", "agent")
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if second.endpoint.Socket != socketPath {
		t.Fatalf("socket path = %q, want %q", second.endpoint.Socket, socketPath)
	}
	if _, err := os.Stat(socketPath); err != nil {
		t.Fatalf("stale listener removed replacement socket: %v", err)
	}
}

func TestListenRejectsAnotherHostsEndpoint(t *testing.T) {
	masterDir := shortTempDir(t)
	mcpDir := filepath.Join(masterDir, "mcp")
	if err := os.Mkdir(mcpDir, 0o700); err != nil {
		t.Fatal(err)
	}
	endpoint := Endpoint{InstanceID: "other", Host: "another-host", PID: os.Getpid(), Socket: filepath.Join(mcpDir, "other.sock")}
	if err := writeEndpoint(EndpointPath(masterDir), endpoint); err != nil {
		t.Fatal(err)
	}
	if _, err := Listen(masterDir, "", "/tmp/rotari", "test", "agent"); err == nil {
		t.Fatal("Listen accepted an endpoint owned by another host")
	}
	if _, err := os.Stat(EndpointPath(masterDir)); err != nil {
		t.Fatalf("foreign endpoint record was removed: %v", err)
	}
}

func TestConnectRelaysACompleteMCPSession(t *testing.T) {
	masterDir := shortTempDir(t)
	listener, err := Listen(masterDir, "", "/tmp/rotari", "test", "agent")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	server := mcpsdk.NewServer(&mcpsdk.Implementation{Name: "test", Version: "1"}, nil)
	mcpsdk.AddTool(server, &mcpsdk.Tool{Name: "ping"}, func(_ context.Context, _ *mcpsdk.CallToolRequest, _ struct{}) (*mcpsdk.CallToolResult, struct{}, error) {
		return nil, struct{}{}, nil
	})
	go func() { done <- listener.Serve(ctx, server) }()

	clientConn, bridgeConn := net.Pipe()
	bridgeDone := make(chan error, 1)
	go func() {
		bridgeDone <- Connect(context.Background(), masterDir, "unix:"+listener.endpoint.Socket, bridgeConn, bridgeConn, &bytes.Buffer{})
	}()
	client, err := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "bridge-test", Version: "1"}, nil).
		Connect(context.Background(), &mcpsdk.IOTransport{Reader: clientConn, Writer: clientConn}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, requestCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer requestCancel()
	result, err := client.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 1 || result.Tools[0].Name != "ping" {
		t.Fatalf("tools = %+v, want ping", result.Tools)
	}
	_ = client.Close()
	if err := <-bridgeDone; err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestConnectRejectsSSHOptionInjection(t *testing.T) {
	err := Connect(context.Background(), t.TempDir(), "ssh:-oProxyCommand=bad:/tmp/mcp.sock", nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "invalid MCP listener host") {
		t.Fatalf("Connect error = %v, want invalid host", err)
	}
}

func TestListenAndConnectRefuseSocketPathsTooLongForTheSystem(t *testing.T) {
	short := shortTempDir(t)
	tooLong := filepath.Join(short, strings.Repeat("s", maxSocketPathBytes))
	if _, err := Listen(shortTempDir(t), tooLong, "/tmp/rotari", "test", "agent"); !errors.Is(err, ErrSocketPathTooLong) {
		t.Fatalf("Listen on an explicit long path: error = %v, want ErrSocketPathTooLong", err)
	}
	if _, err := os.Lstat(tooLong); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("long socket path after refusal: %v", err)
	}
	deepMaster := filepath.Join(short, strings.Repeat("m", maxSocketPathBytes))
	if _, err := Listen(deepMaster, "", "/tmp/rotari", "test", "agent"); !errors.Is(err, ErrSocketPathTooLong) {
		t.Fatalf("Listen on the default path under a deep master directory: error = %v, want ErrSocketPathTooLong", err)
	}
	if listener, err := Listen(deepMaster, filepath.Join(short, "ok.sock"), "/tmp/rotari", "test", "agent"); err != nil {
		t.Fatalf("Listen after a refused path: %v", err)
	} else {
		_ = listener.Close()
	}
	if err := Connect(context.Background(), short, "unix:"+tooLong, nil, nil, nil); !errors.Is(err, ErrSocketPathTooLong) {
		t.Fatalf("Connect to a long path: error = %v, want ErrSocketPathTooLong", err)
	}
}

// shortTempDir returns a new directory under /tmp. On macOS, t.TempDir() is
// under a long $TMPDIR, so the default MASTERDIR/mcp/HOST.sock can pass the
// 103 bytes a socket path holds there, as it did with a CI runner's host name.
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "rt-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func connectClient(t *testing.T, socketPath string) *mcpsdk.ClientSession {
	t.Helper()
	connection, err := net.Dial("unix", socketPath)
	if err != nil {
		t.Fatal(err)
	}
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "test-client", Version: "1"}, nil)
	session, err := client.Connect(context.Background(), &mcpsdk.IOTransport{Reader: connection, Writer: connection}, nil)
	if err != nil {
		_ = connection.Close()
		t.Fatal(err)
	}
	return session
}

func listTools(t *testing.T, session *mcpsdk.ClientSession) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Tools) != 1 || result.Tools[0].Name != "ping" {
		t.Fatalf("tools = %+v, want ping", result.Tools)
	}
}
