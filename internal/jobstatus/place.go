package jobstatus

import (
	"errors"
	"slices"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/state"
)

// Place is where an attempt runs or ran.
type Place struct {
	// Hosts are the recorded hosts, none before the attempt has started, and
	// SlurmNode is Slurm's name for the first.
	Hosts     []string
	SlurmNode string
	// SSH is set for a job of the SSH executor, whose host is the destination
	// that ssh took, with SSHOptions.
	SSH        bool
	SSHOptions []string
	// Running is set from the attempt's start until its end is recorded.
	Running bool
}

// AttemptPlace reads where the attempt in attemptDir runs or ran.
func AttemptPlace(store state.Store, attemptDir string) (Place, error) {
	if attemptDir == "" {
		return Place{}, errors.New("the job has no attempt")
	}
	attempt := ReadAttempt(store, attemptDir)
	place := Place{SlurmNode: attempt.Wrapper.SlurmNode, Running: attempt.HasWrapper && !attempt.Finished()}
	place.Hosts = slices.DeleteFunc(slices.Clone(attempt.Wrapper.Hosts), func(host string) bool { return host == "" })
	host, options, ok, err := executor.SSHDestination(store, attemptDir)
	if err != nil {
		return Place{}, err
	}
	if ok {
		place.Hosts, place.SSH, place.SSHOptions = []string{host}, true, options
	}
	return place, nil
}

// Host is the name to reach the attempt's host by, or "" when none is
// recorded: Slurm's for its nodes, which its users know them by.
func (place Place) Host() string {
	switch {
	case place.SlurmNode != "" && !place.SSH:
		return place.SlurmNode
	case len(place.Hosts) > 0:
		return place.Hosts[0]
	}
	return ""
}
