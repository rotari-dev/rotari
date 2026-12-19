package mcptransport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var validSSHHost = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// Connect relays one stdio MCP session to a local Unix socket or the listener
// named by the endpoint record. A remote endpoint is reached through SSH.
func Connect(ctx context.Context, masterDir, address string, stdin io.Reader, stdout io.Writer, stderr io.Writer) error {
	if address == "" {
		endpoint, err := EndpointRecord(masterDir)
		if err != nil {
			return fmt.Errorf("read MCP endpoint: %w", err)
		}
		host, err := CurrentHost()
		if err != nil {
			return fmt.Errorf("detect local host: %w", err)
		}
		if endpoint.Host != host {
			return runSSHBridge(ctx, endpoint.Host, endpoint.Executable, endpoint.Socket, stdin, stdout, stderr)
		}
		address = "unix:" + endpoint.Socket
	}
	if strings.HasPrefix(address, "unix:") {
		path := strings.TrimPrefix(address, "unix:")
		if path == "" || !strings.HasPrefix(path, "/") {
			return errors.New("MCP unix endpoint needs an absolute socket path")
		}
		if err := checkSocketPathLength(path); err != nil {
			return fmt.Errorf("connect to MCP socket: %w", err)
		}
		connection, err := net.Dial("unix", path)
		if err != nil {
			return fmt.Errorf("connect to MCP socket %q: %w", path, err)
		}
		return Relay(ctx, connection, stdin, stdout)
	}
	if strings.HasPrefix(address, "ssh:") {
		target := strings.TrimPrefix(address, "ssh:")
		host, path, ok := strings.Cut(target, ":")
		if !ok {
			return errors.New("MCP SSH endpoint must be ssh:HOST:/absolute/socket/path")
		}
		return runSSHBridge(ctx, host, "rotari", path, stdin, stdout, stderr)
	}
	return errors.New("MCP endpoint must be unix:/absolute/socket/path or ssh:HOST:/absolute/socket/path; TCP is not supported")
}

// Relay copies MCP's newline-delimited protocol in both directions. EOF on
// stdin closes only the write half, allowing an in-flight reply to arrive.
func Relay(ctx context.Context, connection net.Conn, stdin io.Reader, stdout io.Writer) error {
	inputDone := make(chan error, 1)
	outputDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(connection, stdin)
		if closer, ok := connection.(interface{ CloseWrite() error }); ok {
			err = errors.Join(err, closer.CloseWrite())
		}
		inputDone <- err
	}()
	go func() {
		_, err := io.Copy(stdout, connection)
		outputDone <- err
	}()
	select {
	case <-ctx.Done():
		_ = connection.Close()
		return ctx.Err()
	case err := <-outputDone:
		_ = connection.Close()
		if err != nil && !errors.Is(err, net.ErrClosed) {
			return fmt.Errorf("read MCP socket response: %w", err)
		}
		return nil
	case err := <-inputDone:
		if err != nil && !errors.Is(err, net.ErrClosed) {
			_ = connection.Close()
			return fmt.Errorf("write MCP socket request: %w", err)
		}
		select {
		case <-ctx.Done():
			_ = connection.Close()
			return ctx.Err()
		case err := <-outputDone:
			_ = connection.Close()
			if err != nil && !errors.Is(err, net.ErrClosed) {
				return fmt.Errorf("read MCP socket response: %w", err)
			}
			return nil
		}
	}
}

func runSSHBridge(ctx context.Context, host, executable, socketPath string, stdin io.Reader, stdout io.Writer, stderr io.Writer) error {
	if !validSSHHost.MatchString(host) || strings.HasPrefix(host, "-") {
		return fmt.Errorf("invalid MCP listener host %q", host)
	}
	if executable == "" || strings.ContainsRune(executable, '\x00') {
		return errors.New("MCP endpoint has no valid executable path")
	}
	if socketPath == "" || !strings.HasPrefix(socketPath, "/") || strings.ContainsRune(socketPath, '\x00') {
		return errors.New("MCP endpoint has no valid absolute socket path")
	}
	remote := "exec " + shellQuote(executable) + " mcp --connect --endpoint " + shellQuote("unix:"+socketPath)
	// The user's own ssh is found on PATH, as their shell would find it. A
	// fixed path would protect nothing: whoever can write a directory on PATH
	// can already replace the rotari that MCP clients start by name.
	command := exec.CommandContext(ctx, "ssh", "-T", "-o", "BatchMode=yes", host, remote) // NOSONAR: ssh comes from the user's PATH by design; see above.
	command.Stderr = stderr
	remoteStdin, err := command.StdinPipe()
	if err != nil {
		return fmt.Errorf("open SSH MCP input: %w", err)
	}
	remoteStdout, err := command.StdoutPipe()
	if err != nil {
		_ = remoteStdin.Close()
		return fmt.Errorf("open SSH MCP output: %w", err)
	}
	if err := command.Start(); err != nil {
		_ = remoteStdin.Close()
		return fmt.Errorf("start SSH MCP bridge: %w", err)
	}
	inputDone := make(chan error, 1)
	outputDone := make(chan error, 1)
	go func() {
		_, err := io.Copy(remoteStdin, stdin)
		err = errors.Join(err, remoteStdin.Close())
		inputDone <- err
	}()
	go func() {
		_, err := io.Copy(stdout, remoteStdout)
		outputDone <- err
	}()
	// The remote side's output ending means no reply can follow, so the
	// bridge ends then rather than waiting for its own stdin to close.
	var inputErr, outputErr error
	select {
	case <-ctx.Done():
		_ = command.Process.Kill()
		_ = command.Wait()
		return ctx.Err()
	case outputErr = <-outputDone:
	case inputErr = <-inputDone:
		select {
		case <-ctx.Done():
			_ = command.Process.Kill()
			_ = command.Wait()
			return ctx.Err()
		case outputErr = <-outputDone:
		}
	}
	waitErr := command.Wait()
	if err := errors.Join(inputErr, outputErr); err != nil {
		return fmt.Errorf("relay MCP over SSH: %w", err)
	}
	if waitErr != nil {
		return fmt.Errorf("SSH MCP bridge failed: %w", waitErr)
	}
	return nil
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

// IsEndpointMissing reports whether an endpoint record is absent.
func IsEndpointMissing(err error) bool { return errors.Is(err, os.ErrNotExist) }
