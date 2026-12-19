package projectrun

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/rotari-dev/rotari/internal/state"
)

// startHeartbeat writes the run's heartbeat now and every interval until
// the returned function is called. A failed write does not stop the run; it
// is reported when writing starts to fail and again when it recovers, not on
// every beat.
func (runner Runner) startHeartbeat(paths state.ProjectPaths, runID string, interval time.Duration) func() {
	runDir, err := state.SafeJoin(paths.RunsDir, runID)
	if err != nil {
		runner.errorf("run %s writes no heartbeat: %v", runID, err)
		return func() {}
	}
	host, err := os.Hostname()
	if err != nil {
		runner.errorf("run %s heartbeat names no host: %v", runID, err)
	}
	beat := state.Heartbeat{Generation: runner.Generation, Host: host, PID: os.Getpid(), PIDNamespace: state.PIDNamespace()}
	failing := false
	write := func() {
		writeBeat := func() error {
			beat.Seq++
			beat.At = runner.timestampNano()
			if err := requireRunDir(runDir); err != nil {
				return err
			}
			return runner.Store.WriteHeartbeat(runDir, beat)
		}
		var err error
		if runner.ownership != nil {
			err = runner.withOwnership(paths, runID, writeBeat)
			if errors.Is(err, ErrCoordinatorStopped) {
				return
			}
		} else {
			err = writeBeat()
		}
		switch {
		case err != nil && !failing:
			runner.errorf("run %s failed to write its heartbeat: %v", runID, err)
		case err == nil && failing:
			runner.errorf("run %s writes its heartbeat again", runID)
		}
		failing = err != nil
	}
	write()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				write()
			case <-stop:
				return
			}
		}
	}()
	return func() {
		close(stop)
		<-done
	}
}

// requireRunDir fails when runDir is not there. The periodic writers check it
// first, since a state write makes its missing parents: a run directory
// removed while the run is active would come back holding only their files.
func requireRunDir(runDir string) error {
	info, err := os.Stat(runDir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", runDir)
	}
	return nil
}
