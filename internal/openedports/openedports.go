// Package openedports keeps the ports of a host that its rotari Web UI lists:
// those opened from it and those added by hand, so that one whose program has
// stopped still shows, after rotari web restarts too. It holds a port, what the
// user calls it and opens there, and the name of the program last seen on it,
// never whether it runs. It knows nothing of HTTP or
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

// Limit is how many ports are kept: one more forgets the first that the user
// gave neither a name nor a path.
const Limit = 50

var (
	// ErrListed is returned for adding a port that is in the list.
	ErrListed = errors.New("the port is already in the list")
	// ErrNotListed is returned for editing a port that is not in the list.
	ErrNotListed = errors.New("the port is not in the list")
	// ErrFull is returned when the user named every one of Limit ports.
	ErrFull = fmt.Errorf("the list already has %d ports with a name or a path; remove one first", Limit)
)

// lockWait is how long another rotari web may take to save.
const lockWait = 5 * time.Second

// Port is a port in the list. Name and Path are the user's: what to call it,
// and what to open there, the root when empty. Program was last seen on it.
type Port struct {
	Port    int    `json:"port"`
	Name    string `json:"name,omitempty"`
	Path    string `json:"path,omitempty"`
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

// List is the ports in the order they were added; none when none was.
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

// Opened keeps port with the program now on it, and whatever the user had set
// for it. An empty program leaves the one kept before.
func (store Store) Opened(port int, program string) error {
	return store.change(func(ports []Port) ([]Port, error) {
		for index := range ports {
			if ports[index].Port == port {
				if program != "" {
					ports[index].Program = program
				}
				return ports, nil
			}
		}
		return appended(ports, Port{Port: port, Program: program})
	})
}

// Add puts port in the list, whether anything listens on it or not.
func (store Store) Add(port Port) error {
	return store.change(func(ports []Port) ([]Port, error) {
		if slices.ContainsFunc(ports, func(kept Port) bool { return kept.Port == port.Port }) {
			return nil, ErrListed
		}
		return appended(ports, port)
	})
}

// Edit sets what the user calls port and opens there.
func (store Store) Edit(port int, name, path string) error {
	return store.change(func(ports []Port) ([]Port, error) {
		for index := range ports {
			if ports[index].Port == port {
				ports[index].Name, ports[index].Path = name, path
				return ports, nil
			}
		}
		return nil, ErrNotListed
	})
}

func appended(ports []Port, port Port) ([]Port, error) {
	for len(ports) >= Limit {
		plain := slices.IndexFunc(ports, func(kept Port) bool { return kept.Name == "" && kept.Path == "" })
		if plain < 0 {
			return nil, ErrFull
		}
		ports = slices.Delete(ports, plain, plain+1)
	}
	return append(ports, port), nil
}

// Remove forgets port.
func (store Store) Remove(port int) error {
	return store.change(func(ports []Port) ([]Port, error) {
		return slices.DeleteFunc(ports, func(kept Port) bool { return kept.Port == port }), nil
	})
}

func (store Store) change(edit func([]Port) ([]Port, error)) error {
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
	after, err := edit(slices.Clone(before))
	if err != nil {
		return err
	}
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
