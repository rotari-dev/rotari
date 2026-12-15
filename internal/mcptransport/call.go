package mcptransport

import (
	"context"
	"errors"
	"io"
	"time"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// relayDrainTimeout bounds how long Close waits for the relay to finish on
// its own before stopping it.
const relayDrainTimeout = 5 * time.Second

var errRelayEnded = errors.New("MCP listener closed the connection")

// ClientSession is an MCP client session carried by the same relay Connect
// uses, so it reaches a listener through a Unix socket or SSH alike.
type ClientSession struct {
	*mcpsdk.ClientSession
	cancel  context.CancelFunc
	relayed chan error
}

// Dial opens client's session to the listener Connect would reach for
// masterDir and address.
func Dial(ctx context.Context, masterDir, address string, client *mcpsdk.Client, stderr io.Writer) (*ClientSession, error) {
	requestReader, requestWriter := io.Pipe()
	responseReader, responseWriter := io.Pipe()
	relayCtx, cancel := context.WithCancel(ctx)
	relayed := make(chan error, 1)
	go func() {
		err := Connect(relayCtx, masterDir, address, requestReader, responseWriter, stderr)
		ended := err
		if ended == nil {
			ended = errRelayEnded
		}
		_ = responseWriter.CloseWithError(ended)
		_ = requestReader.CloseWithError(ended)
		relayed <- err
	}()
	session, err := client.Connect(ctx, &mcpsdk.IOTransport{Reader: responseReader, Writer: requestWriter}, nil)
	if err != nil {
		_ = responseReader.Close()
		_ = requestWriter.Close()
		cancel()
		if relayErr := <-relayed; relayErr != nil && !errors.Is(relayErr, context.Canceled) {
			return nil, relayErr
		}
		return nil, err
	}
	return &ClientSession{ClientSession: session, cancel: cancel, relayed: relayed}, nil
}

// RelayError returns the relay's error once it has ended, waiting briefly
// because a failed request can be seen before the relay reports why.
func (session *ClientSession) RelayError() error {
	select {
	case err := <-session.relayed:
		session.relayed <- err
		if err == nil {
			return errRelayEnded
		}
		return err
	case <-time.After(time.Second):
		return nil
	}
}

// Close ends the session and its relay.
func (session *ClientSession) Close() error {
	err := session.ClientSession.Close()
	select {
	case <-session.relayed:
	case <-time.After(relayDrainTimeout):
		session.cancel()
		<-session.relayed
	}
	session.cancel()
	return err
}
