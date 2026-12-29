package portlistener

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// tcpListenState is TCP_LISTEN in /proc/net/tcp's st column.
const tcpListenState = "0A"

// Find reads listening sockets from /proc/net/tcp and tcp6, whoever owns
// them, and finds their holders among this user's processes. The kernel's own
// record of a socket's user says whose it is, so one held by a process whose
// /proc/PID/fd cannot be read is still told apart.
func Find(ports ...int) ([]Listener, error) {
	sockets := map[string]*Listener{}
	for _, table := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		if err := readListenTable(table, ports, os.Geteuid(), sockets); err != nil {
			if os.IsNotExist(err) && table == "/proc/net/tcp6" {
				continue
			}
			return nil, err
		}
	}
	if len(sockets) == 0 {
		return nil, nil
	}
	if err := findHolders(sockets); err != nil {
		return nil, err
	}
	listeners := make([]Listener, 0, len(sockets))
	for _, listener := range sockets {
		listeners = append(listeners, *listener)
	}
	return listeners, nil
}

// findAll is Find, which misses no one's sockets here.
func findAll(ports []int) ([]Listener, error) { return Find(ports...) }

// readListenTable adds, by inode, each listening socket on one of ports that
// accepts loopback connections.
func readListenTable(path string, ports []int, user int, sockets map[string]*Listener) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Scan() // header
	for scanner.Scan() {
		// sl local_address rem_address st tx:rx tr:when retrnsmt uid timeout inode
		fields := strings.Fields(scanner.Text())
		if len(fields) < 10 || fields[3] != tcpListenState {
			continue
		}
		hexIP, hexPort, ok := strings.Cut(fields[1], ":")
		if !ok {
			continue
		}
		port, err := strconv.ParseUint(hexPort, 16, 16)
		if err != nil || !slices.Contains(ports, int(port)) {
			continue
		}
		ip, err := parseProcIP(hexIP)
		if err != nil {
			return fmt.Errorf("parse %s: %w", path, err)
		}
		if acceptsLoopback(ip) && fields[9] != "0" {
			sockets[fields[9]] = &Listener{Port: int(port), IP: ip, Own: fields[7] == strconv.Itoa(user)}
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

// findHolders sets the process, and its group, that holds each socket.
func findHolders(sockets map[string]*Listener) error {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		fds, err := os.ReadDir(filepath.Join("/proc", entry.Name(), "fd"))
		if err != nil {
			// Another user's process, or one that has exited.
			continue
		}
		pgid := 0
		for _, fd := range fds {
			link, err := os.Readlink(filepath.Join("/proc", entry.Name(), "fd", fd.Name()))
			if err != nil {
				continue
			}
			inode, ok := strings.CutPrefix(link, "socket:[")
			if !ok {
				continue
			}
			socket := sockets[strings.TrimSuffix(inode, "]")]
			if socket == nil {
				continue
			}
			if pgid == 0 {
				if pgid, err = processGroup(pid); err != nil {
					break
				}
			}
			switch {
			case socket.PID == 0:
				socket.PID, socket.PGID = pid, pgid
			case socket.PGID != pgid:
				// A socket shared between groups belongs to neither.
				socket.PGID = -1
			}
		}
	}
	return nil
}

// processGroup reads the process group from /proc/PID/stat. The command
// name can contain spaces and parentheses, so fields are counted from its
// closing parenthesis.
func processGroup(pid int) (int, error) {
	data, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return 0, err
	}
	end := strings.LastIndexByte(string(data), ')')
	if end < 0 {
		return 0, fmt.Errorf("invalid /proc/%d/stat", pid)
	}
	// After the name: state ppid pgrp ...
	fields := strings.Fields(string(data[end+1:]))
	if len(fields) < 3 {
		return 0, fmt.Errorf("invalid /proc/%d/stat", pid)
	}
	return strconv.Atoi(fields[2])
}
