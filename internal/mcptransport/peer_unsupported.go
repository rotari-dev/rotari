//go:build !linux && !darwin

package mcptransport

import (
	"errors"
	"net"
)

func peerUID(*net.UnixConn) (uint32, error) {
	return 0, errors.New("owner-checked MCP sockets are supported on Linux and macOS")
}
