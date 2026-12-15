package mcptransport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"sync"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// Serve accepts independent MCP sessions until ctx is cancelled or the
// listener fails. Closing one session does not stop any other session.
func (listener *Listener) Serve(ctx context.Context, server *mcpsdk.Server) error {
	if server == nil {
		return errors.New("MCP server is required")
	}
	stopClose := context.AfterFunc(ctx, func() { _ = listener.Close() })
	defer stopClose()

	sessions := make(chan struct{}, maxSessions)
	var workers sync.WaitGroup
	for {
		connection, err := listener.listener.AcceptUnix()
		if err != nil {
			_ = listener.Close()
			workers.Wait()
			if ctx.Err() != nil {
				return nil
			}
			return fmt.Errorf("accept MCP connection: %w", err)
		}
		uid, err := peerUID(connection)
		if err != nil {
			log.Printf("reject MCP connection: cannot verify peer credentials: %v", err)
			_ = connection.Close()
			continue
		}
		if int(uid) != os.Getuid() {
			log.Printf("reject MCP connection from uid %d", uid)
			_ = connection.Close()
			continue
		}
		select {
		case sessions <- struct{}{}:
		default:
			_, _ = io.WriteString(connection, "{\"jsonrpc\":\"2.0\",\"id\":null,\"error\":{\"code\":-32000,\"message\":\"too many MCP sessions\"}}\n")
			_ = connection.Close()
			continue
		}
		active := listener.track(connection, true)
		log.Printf("MCP session started (%d active)", active)
		workers.Add(1)
		go func(connection *net.UnixConn) {
			defer workers.Done()
			defer func() {
				active := listener.track(connection, false)
				<-sessions
				log.Printf("MCP session ended (%d active)", active)
			}()
			session, err := server.Connect(ctx, &mcpsdk.IOTransport{Reader: connection, Writer: connection}, nil)
			if err != nil {
				log.Printf("MCP session setup failed: %v", err)
				return
			}
			if err := session.Wait(); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
				log.Printf("MCP session ended: %v", err)
			}
		}(connection)
	}
}

func (listener *Listener) track(connection *net.UnixConn, add bool) int {
	listener.mu.Lock()
	defer listener.mu.Unlock()
	if add {
		listener.connections[connection] = struct{}{}
		return len(listener.connections)
	}
	delete(listener.connections, connection)
	_ = connection.Close()
	return len(listener.connections)
}

// Close stops the listener and removes only the socket and endpoint record
// owned by this process.
func (listener *Listener) Close() error {
	listener.closeOnce.Do(func() {
		if err := listener.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			listener.closeErr = err
		}
		listener.mu.Lock()
		for connection := range listener.connections {
			_ = connection.Close()
		}
		listener.mu.Unlock()

		if current, err := readEndpoint(listener.recordPath); err == nil &&
			current.InstanceID == listener.endpoint.InstanceID &&
			current.Socket == listener.endpoint.Socket {
			if info, err := os.Lstat(listener.endpoint.Socket); err == nil && os.SameFile(info, listener.socketInfo) {
				if err := os.Remove(listener.endpoint.Socket); err != nil && !errors.Is(err, os.ErrNotExist) {
					listener.closeErr = errors.Join(listener.closeErr, fmt.Errorf("remove MCP socket: %w", err))
				}
			}
			if err := os.Remove(listener.recordPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				listener.closeErr = errors.Join(listener.closeErr, fmt.Errorf("remove MCP endpoint record: %w", err))
			}
		}
		if err := listener.lease.Close(); err != nil {
			listener.closeErr = errors.Join(listener.closeErr, fmt.Errorf("release MCP listener lease: %w", err))
		}
	})
	return listener.closeErr
}

// EndpointRecord reads the endpoint published by the current listener.
func EndpointRecord(masterDir string) (Endpoint, error) {
	endpoint, err := readEndpoint(EndpointPath(masterDir))
	if err != nil {
		return Endpoint{}, err
	}
	return *endpoint, nil
}

func (listener *Listener) trackDone() bool {
	listener.mu.Lock()
	defer listener.mu.Unlock()
	return len(listener.connections) == 0
}
