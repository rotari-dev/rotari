package state

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
)

// Run-directory files of resubmit requests: requests and responses are
// exchanged through ResubmitDirName, each request and its outcomes are
// recorded in ResubmitsFileName, and the executor options requests added
// per job are kept in ResubmitOptionsFileName.
const (
	ResubmitDirName         = "resubmit"
	ResubmitsFileName       = "resubmits.jsonl"
	ResubmitOptionsFileName = "resubmit-options.json"
)

func resubmitPath(runDir, kind, requestID string) (string, error) {
	if !IsValidPathElement(requestID) {
		return "", fmt.Errorf("invalid resubmit request ID %q", requestID)
	}
	return filepath.Join(runDir, ResubmitDirName, kind, requestID+".json"), nil
}

// WriteResubmitRequest leaves request for runDir's coordinator.
func (store Store) WriteResubmitRequest(runDir string, request model.ResubmitRequest) error {
	path, err := resubmitPath(runDir, "requests", request.ID)
	if err != nil {
		return err
	}
	return store.WriteJSON(path, request)
}

// PendingResubmitRequests returns the requests in runDir without a
// response, oldest first. A request file that cannot be decoded is answered
// by the caller with its error, so it is returned with only its ID set and
// the error. A run without requests has none; a requests directory that
// cannot be listed is the returned error.
func (store Store) PendingResubmitRequests(runDir string) ([]model.ResubmitRequest, []error, error) {
	entries, err := os.ReadDir(filepath.Join(runDir, ResubmitDirName, "requests"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if name, ok := strings.CutSuffix(entry.Name(), ".json"); ok && !entry.IsDir() && IsValidPathElement(name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	var requests []model.ResubmitRequest
	var errs []error
	for _, name := range names {
		responsePath, _ := resubmitPath(runDir, "responses", name)
		if _, err := os.Stat(responsePath); err == nil {
			continue
		}
		requestPath, _ := resubmitPath(runDir, "requests", name)
		var request model.ResubmitRequest
		err := store.ReadJSON(requestPath, &request)
		if err == nil && request.ID != name {
			err = fmt.Errorf("request ID %q differs from its file name", request.ID)
		}
		request.ID = name
		requests = append(requests, request)
		errs = append(errs, err)
	}
	return requests, errs, nil
}

// WriteResubmitResponse answers the request of response.ID.
func (store Store) WriteResubmitResponse(runDir string, response model.ResubmitResponse) error {
	path, err := resubmitPath(runDir, "responses", response.ID)
	if err != nil {
		return err
	}
	return store.WriteJSON(path, response)
}

// LoadResubmitResponse reads the response to requestID; it reports false
// while there is none.
func (store Store) LoadResubmitResponse(runDir, requestID string) (model.ResubmitResponse, bool, error) {
	path, err := resubmitPath(runDir, "responses", requestID)
	if err != nil {
		return model.ResubmitResponse{}, false, err
	}
	var response model.ResubmitResponse
	if err := store.ReadJSON(path, &response); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return response, false, nil
		}
		return response, false, err
	}
	return response, true, nil
}

// AppendResubmitRecord appends record to runDir's resubmits.jsonl.
func AppendResubmitRecord(runDir string, record model.ResubmitRecord) error {
	data, err := json.Marshal(record)
	if err != nil {
		return err
	}
	// codeql[go/path-injection]: runDir is a validated run directory and the file name is fixed.
	file, err := os.OpenFile(filepath.Join(runDir, ResubmitsFileName), os.O_WRONLY|os.O_APPEND|os.O_CREATE, FileMode())
	if err != nil {
		return err
	}
	if _, err := file.Write(append(data, '\n')); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

// LoadResubmitOptions reads the executor options resubmit requests added to
// each job of runDir; a run without any has none.
func (store Store) LoadResubmitOptions(runDir string) (map[string][]string, error) {
	options := map[string][]string{}
	err := store.ReadJSON(filepath.Join(runDir, ResubmitOptionsFileName), &options)
	if errors.Is(err, os.ErrNotExist) {
		return map[string][]string{}, nil
	}
	return options, err
}

// SaveResubmitOptions replaces runDir's resubmit executor options.
func (store Store) SaveResubmitOptions(runDir string, options map[string][]string) error {
	return store.WriteJSON(filepath.Join(runDir, ResubmitOptionsFileName), options)
}
