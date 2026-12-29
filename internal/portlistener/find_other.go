//go:build !linux && !darwin

package portlistener

import (
	"fmt"
	"runtime"
)

// Find is not implemented here.
func Find(...int) ([]Listener, error) {
	return nil, fmt.Errorf("listener ownership checks are not implemented on %s", runtime.GOOS)
}

func findAll(ports []int) ([]Listener, error) { return Find(ports...) }
