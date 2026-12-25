package supervisor

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
)

func startRequestFingerprint(request server.Request) (string, error) {
	request.ClientSessionID = ""
	request.LaunchOrigin = nil
	request.StartedBy = nil
	request.HintLocation = ""
	if !request.SourceRunExplicit && request.SourceProject == "" {
		request.SourceRunID = ""
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return "", fmt.Errorf("fingerprint run start request: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func findAcceptedStart(paths state.ProjectPaths, request server.Request, fingerprint string) (string, error) {
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil {
		return "", fmt.Errorf("load project metadata for start replay: %w", err)
	}
	accepted, ok := meta.AcceptedStarts[request.IfRevision]
	if !ok {
		return "", nil
	}
	if accepted.RequestFingerprint != fingerprint {
		return "", fmt.Errorf("start revision %q was already accepted with different inputs as run %s", request.IfRevision, accepted.RunID)
	}
	runDir, err := state.SafeJoin(paths.RunsDir, accepted.RunID)
	if err != nil {
		return "", fmt.Errorf("resolve previously accepted run %q: %w", accepted.RunID, err)
	}
	info, err := os.Stat(runDir)
	if errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("start revision %q was already accepted as run %s, but that run is no longer available", request.IfRevision, accepted.RunID)
	}
	if err != nil {
		return "", fmt.Errorf("inspect previously accepted run %s: %w", accepted.RunID, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("previously accepted run %s is not a directory", accepted.RunID)
	}
	return accepted.RunID, nil
}

// repeatedStart reports whether request is an asynchronous start at a
// revision its project has already accepted a start with, which
// findAcceptedStart then answers under the project's state lock.
func (ops Operations) repeatedStart(request server.Request) (bool, error) {
	if !request.Async {
		return false, nil
	}
	paths, err := state.ResolveProjectPaths(ops.BaseDir, request.QueueName)
	if err != nil {
		return false, err
	}
	return projectrun.StartAccepted(paths, request.IfRevision)
}
