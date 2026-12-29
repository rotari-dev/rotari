package portlistener

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// lsofPath and netstatPath are where macOS installs them. They are run by
// absolute path, not looked up on PATH, so a PATH directory another user can
// write cannot substitute the program whose answer decides whether a port is
// trusted.
const (
	lsofPath    = "/usr/sbin/lsof"
	netstatPath = "/usr/sbin/netstat"
)

// Find asks lsof, which macOS ships, for the processes listening on ports.
// lsof run by an ordinary user lists only that user's processes, so another
// user's listener is missing here; Lookup finds it.
func Find(ports ...int) ([]Listener, error) {
	if len(ports) == 0 {
		return nil, nil
	}
	list := make([]string, len(ports))
	for index, port := range ports {
		list[index] = strconv.Itoa(port)
	}
	output, err := exec.Command(lsofPath, "-nP", "-a", "-iTCP:"+strings.Join(list, ","), "-sTCP:LISTEN", "-Fpn").Output()
	if err != nil {
		var exitErr *exec.ExitError
		// lsof exits 1 when nothing matches, or when only some of ports do.
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			return nil, fmt.Errorf("lsof: %w", err)
		}
	}
	return parseLsof(output, ports, syscall.Getpgid)
}

// findAll adds to Find the sockets of other users, which netstat lists
// without saying whose they are: one that lsof does not name is not this
// user's.
func findAll(ports []int) ([]Listener, error) {
	if len(ports) == 0 {
		return nil, nil
	}
	own, err := Find(ports...)
	if err != nil {
		return nil, err
	}
	output, err := exec.Command(netstatPath, "-an", "-p", "tcp").Output()
	if err != nil {
		return nil, fmt.Errorf("netstat: %w", err)
	}
	return addForeign(own, parseNetstat(output, ports)), nil
}
