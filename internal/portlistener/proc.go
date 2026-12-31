package portlistener

import (
	"bufio"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strconv"
	"strings"
)

// tcpListenState is TCP_LISTEN in /proc/net/tcp's st column.
const tcpListenState = "0A"

// StatusFromProc says what port is on another Linux host, from the text of its
// /proc/net/tcp and /proc/net/tcp6 (empty where it has none) and this user's
// number there. Text it cannot read whole is an error, so that a socket is
// never missed. No process is named.
func StatusFromProc(tcp, tcp6 string, user, port int) (Status, error) {
	var listeners []Listener
	for _, table := range []struct{ name, text string }{{"tcp", tcp}, {"tcp6", tcp6}} {
		if table.text == "" && table.name == "tcp6" {
			continue
		}
		err := parseListenTable(strings.NewReader(table.text), []int{port}, user, func(listener Listener, _ string) {
			listeners = append(listeners, listener)
		})
		if err != nil {
			return Status{}, fmt.Errorf("parse /proc/net/%s: %w", table.name, err)
		}
	}
	status := statusOf(listeners, port)
	// A socket on every IPv6 address may not take IPv4, which only a connection
	// would show, so the address that surely answers goes first.
	if !slices.ContainsFunc(listeners, func(listener Listener) bool { return listener.IP.To4() != nil }) {
		slices.Reverse(status.Addresses)
	}
	return status, nil
}

// parseListenTable gives found each socket of a /proc/net/tcp or tcp6 table
// that listens on one of ports and accepts loopback connections, with its inode.
func parseListenTable(table io.Reader, ports []int, user int, found func(listener Listener, inode string)) error {
	scanner := bufio.NewScanner(table)
	if !scanner.Scan() {
		return errors.Join(errors.New("no header"), scanner.Err())
	}
	if !strings.Contains(scanner.Text(), "local_address") {
		return fmt.Errorf("unexpected header %q", scanner.Text())
	}
	for scanner.Scan() {
		// sl local_address rem_address st tx:rx tr:when retrnsmt uid timeout inode
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 {
			return fmt.Errorf("incomplete line %q", scanner.Text())
		}
		if fields[3] != tcpListenState {
			continue
		}
		hexIP, hexPort, _ := strings.Cut(fields[1], ":")
		port, err := strconv.ParseUint(hexPort, 16, 16)
		if err != nil {
			return fmt.Errorf("invalid address %q", fields[1])
		}
		if !slices.Contains(ports, int(port)) {
			continue
		}
		ip, err := parseProcIP(hexIP)
		if err != nil {
			return err
		}
		if acceptsLoopback(ip) {
			found(Listener{Port: int(port), IP: ip, Own: fields[7] == strconv.Itoa(user)}, fields[9])
		}
	}
	return scanner.Err()
}

// parseProcIP decodes /proc/net/tcp's address: 32-bit words in host (little
// endian on supported platforms) byte order.
func parseProcIP(text string) (net.IP, error) {
	raw, err := hex.DecodeString(text)
	if err != nil || (len(raw) != net.IPv4len && len(raw) != net.IPv6len) {
		return nil, fmt.Errorf("invalid address %q", text)
	}
	ip := make(net.IP, len(raw))
	for word := 0; word < len(raw); word += 4 {
		for i := range 4 {
			ip[word+i] = raw[word+3-i]
		}
	}
	return ip, nil
}
