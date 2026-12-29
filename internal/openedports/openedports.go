// Package openedports keeps which ports of a host were opened from its rotari
// Web UI, so that its list of ports still shows one whose program has
// stopped, after rotari web restarts too. It holds a port and the name of the
// program last seen on it, never whether it runs. It knows nothing of HTTP or
// of who listens.
package openedports

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/lease"
)

// Limit is how many ports are kept: adding one more forgets the one added
// first.
const Limit = 50

// lockWait is how long another rotari web may take to save.
const lockWait = 5 * time.Second

// Port is a port that was opened, and the program last seen on it.
type Port struct {
	Port    int    `json:"port"`
	Program string `json:"program,omitempty"`
}

// Store is the file of one host's ports under a master directory, which
// several rotari web of the user may share.
type Store struct {
	dir, name string
}

type content struct {
	Ports []Port `json:"ports"`
}

// For returns host's store under masterDir. The host name becomes part of a
// file name, so it may not hold a separator.
func For(masterDir, host string) (Store, error) {
	if host == "" || strings.ContainsAny(host, "/\\\x00") || host == "." || host == ".." {
		return Store{}, fmt.Errorf("host name %q cannot name a file", host)
	}
	return Store{dir: filepath.Join(masterDir, "web"), name: host + ".ports"}, nil
}

func (store Store) path() string { return filepath.Join(store.dir, store.name+".json") }

// List is the ports in the order they were first opened; none when none was.
func (store Store) List() ([]Port, error) {
	data, err := os.ReadFile(store.path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var saved content
	if err := json.Unmarshal(data, &saved); err != nil {
		return nil, fmt.Errorf("%s: %w", store.path(), err)
	}
	return saved.Ports, nil
}

// Add keeps port with the program now on it. An empty program leaves the name
// kept before.
func (store Store) Add(port int, program string) error {
	return store.change(func(ports []Port) []Port {
		for index := range ports {
			if ports[index].Port == port {
				if program != "" {
					ports[index].Program = program
				}
				return ports
			}
		}
		ports = append(ports, Port{Port: port, Program: program})
		return ports[max(0, len(ports)-Limit):]
	})
}

// Remove forgets port.
func (store Store) Remove(port int) error {
	return store.change(func(ports []Port) []Port {
		return slices.DeleteFunc(ports, func(kept Port) bool { return kept.Port == port })
	})
}

func (store Store) change(edit func([]Port) []Port) error {
	if err := os.MkdirAll(store.dir, 0o700); err != nil {
		return err
	}
	lock, err := lease.Hold(filepath.Join(store.dir, store.name+".lock"), 0o600, lockWait)
	if err != nil {
		return fmt.Errorf("lock %s: %w", store.path(), err)
	}
	defer lock.Close()
	before, err := store.List()
	if err != nil {
		return err
	}
	after := edit(slices.Clone(before))
	if slices.Equal(before, after) {
		return nil
	}
	data, err := json.MarshalIndent(content{Ports: after}, "", "  ")
	if err != nil {
		return err
	}
	written, err := fileops.Replace(store.dir, store.name+".json", bytes.NewReader(append(data, '\n')))
	if err != nil {
		return err
	}
	return os.Chmod(written, 0o600)
}
