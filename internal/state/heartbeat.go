package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// HeartbeatFileName is the run-directory file a run's coordinator rewrites
// while the run is active, so a reader on any host can tell whether it is
// still writing.
const HeartbeatFileName = "heartbeat.json"

// HeartbeatInterval is how often a coordinator rewrites its heartbeat.
const HeartbeatInterval = 30 * time.Second

// HeartbeatStaleAfter is how long a heartbeat may go unchanged before its
// run is called unresponsive: ten missed beats.
const HeartbeatStaleAfter = 10 * HeartbeatInterval

// HeartbeatClockMargin is added to HeartbeatStaleAfter by a reader that
// compares a beat's own time with its clock, which another host's clock need
// not agree with.
const HeartbeatClockMargin = time.Minute

// Heartbeat is one beat of a run's coordinator. Generation identifies the
// owner; Seq changes with every beat and starts again when another
// coordinator takes the run over, so a reader compares it for change, not
// order. At is the coordinator's own clock, which another host's clock need
// not agree with.
type Heartbeat struct {
	Seq          uint64 `json:"seq"`
	At           string `json:"at"`
	Generation   int    `json:"generation"`
	Host         string `json:"host,omitempty"`
	PID          int    `json:"pid,omitempty"`
	PIDNamespace string `json:"pid_namespace,omitempty"`
}

// WriteHeartbeat replaces runDir's heartbeat. The write goes through a
// temporary file and a rename, so a reader sees one whole beat or another.
func (s Store) WriteHeartbeat(runDir string, beat Heartbeat) error {
	return s.WriteJSON(filepath.Join(runDir, HeartbeatFileName), beat)
}

// LoadHeartbeat reads runDir's heartbeat. found is false when the run has
// none, such as a run started by a rotari that wrote no heartbeat; a
// heartbeat that cannot be read or decoded is an error naming the file.
func (s Store) LoadHeartbeat(runDir string) (beat Heartbeat, found bool, err error) {
	path := filepath.Join(runDir, HeartbeatFileName)
	err = s.ReadJSON(path, &beat)
	if errors.Is(err, fs.ErrNotExist) {
		return Heartbeat{}, false, nil
	}
	if errors.Is(err, ErrInvalidJSON) {
		return Heartbeat{}, false, fmt.Errorf("%s: %w", path, err)
	}
	if err != nil {
		return Heartbeat{}, false, err
	}
	return beat, true, nil
}

// fileClockTolerance is the least difference FileClockOffset reports. A
// smaller one may be the time a beat took to reach the file.
const fileClockTolerance = 5 * time.Second

// FileClockOffset is how far the clock that stamps runDir's files is behind
// the coordinator's, negative when it is ahead: adding it to a file's
// modification time gives the coordinator's time. On NFS the server stamps
// them, and its clock may be minutes off. It compares a beat's own time with
// its file's modification time, so it writes nothing. It is zero when the
// clocks agree to within fileClockTolerance, and when the run has no readable
// heartbeat to compare.
func FileClockOffset(runDir string) time.Duration {
	path := filepath.Join(runDir, HeartbeatFileName)
	if ValidateStatePath(path) != nil {
		return 0
	}
	// codeql[go/path-injection]: path is validated before it reaches the filesystem boundary.
	file, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer file.Close()
	// Both come from the open file: the next beat replaces the path, and
	// mixing two beats would read as an offset of HeartbeatInterval.
	info, err := file.Stat()
	if err != nil {
		return 0
	}
	var beat Heartbeat
	if err := json.NewDecoder(file).Decode(&beat); err != nil {
		return 0
	}
	at, err := time.Parse(time.RFC3339Nano, beat.At)
	if err != nil {
		return 0
	}
	if offset := at.Sub(info.ModTime()); offset.Abs() >= fileClockTolerance {
		return offset
	}
	return 0
}
