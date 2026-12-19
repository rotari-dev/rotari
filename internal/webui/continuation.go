package webui

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rotari-dev/rotari/internal/projectrun"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
)

type webContinueRequest struct {
	ProjectName             string `json:"project_name"`
	RunID                   string `json:"run_id"`
	IfRevision              string `json:"if_revision"`
	AssumeStopped           bool   `json:"assume_stopped"`
	AcceptEnvironmentChange bool   `json:"accept_environment_change"`
}

type webContinueResult struct {
	projectrun.ContinuationAssessment
	Refusal string `json:"refusal,omitempty"`
	Applied bool   `json:"applied,omitempty"`
	Error   string `json:"error,omitempty"`
}

func newWebContinueResult(assessment projectrun.ContinuationAssessment) webContinueResult {
	result := webContinueResult{ContinuationAssessment: assessment}
	if !assessment.Allowed {
		result.Refusal = projectrun.ContinuationRefusal(assessment)
	}
	return result
}

func (s site) handleContinue(baseDir string) http.HandlerFunc {
	return func(writer http.ResponseWriter, request *http.Request) {
		switch request.Method {
		case http.MethodGet:
			query := request.URL.Query()
			assumeStopped, err := parseContinueBool(query.Get("assume_stopped"), "assume_stopped")
			if err != nil {
				writeWebError(writer, err)
				return
			}
			acceptEnvironmentChange, err := parseContinueBool(query.Get("accept_environment_change"), "accept_environment_change")
			if err != nil {
				writeWebError(writer, err)
				return
			}
			paths, err := unlockProjectPaths(baseDir, query.Get("project_name"), query.Get("run_id"))
			if err != nil {
				writeWebError(writer, err)
				return
			}
			assessment, err := projectrun.AssessContinuation(paths, query.Get("run_id"), assumeStopped, acceptEnvironmentChange)
			if err != nil {
				writeWebError(writer, err)
				return
			}
			writeWebJSON(writer, newWebContinueResult(assessment))
		case http.MethodPost:
			if !s.AllowControl {
				forbiddenReadOnly(writer)
				return
			}
			var input webContinueRequest
			if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
				writeWebError(writer, err)
				return
			}
			if input.IfRevision == "" {
				writeWebError(writer, errors.New("if_revision is required; take it from the continuation preview"))
				return
			}
			paths, err := unlockProjectPaths(baseDir, input.ProjectName, input.RunID)
			if err != nil {
				writeWebError(writer, err)
				return
			}
			assessment, err := projectrun.AssessContinuation(paths, input.RunID, input.AssumeStopped, input.AcceptEnvironmentChange)
			if err != nil {
				writeWebError(writer, err)
				return
			}
			result := newWebContinueResult(assessment)
			if assessment.Revision != input.IfRevision {
				result.Error = "run changed since its continuation preview; preview it again"
				writeWebContinueJSON(writer, http.StatusConflict, result)
				return
			}
			if !assessment.Allowed {
				result.Error = result.Refusal
				writeWebContinueJSON(writer, http.StatusConflict, result)
				return
			}
			if s.ContinueRun == nil {
				result.Error = "this Web server cannot start a continuation"
				writeWebContinueJSON(writer, http.StatusServiceUnavailable, result)
				return
			}
			response, err := s.ContinueRun(paths, serverinternal.Request{
				Op: serverinternal.OpRun, QueueName: paths.ProjectName, ContinueRunID: input.RunID,
				ExpectedRecoveryRevision: input.IfRevision, AssumeStopped: input.AssumeStopped,
				AcceptEnvironmentChange: input.AcceptEnvironmentChange, Async: true,
				DisconnectAction: serverinternal.DisconnectActionDetach,
			})
			if err != nil {
				http.Error(writer, err.Error(), http.StatusInternalServerError)
				return
			}
			if !response.OK {
				result.Error = response.Message
				if result.Error == "" {
					result.Error = "supervisor refused continuation"
				}
				writeWebContinueJSON(writer, http.StatusConflict, result)
				return
			}
			if response.RunID != input.RunID {
				result.Error = "supervisor accepted a different run than the previewed run"
				writeWebContinueJSON(writer, http.StatusConflict, result)
				return
			}
			result.Applied = true
			writeWebJSON(writer, result)
		default:
			methodNotAllowed(writer)
		}
	}
}

func parseContinueBool(value, name string) (bool, error) {
	switch value {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, errors.New(name + " must be true or false")
	}
}

func writeWebContinueJSON(writer http.ResponseWriter, status int, result webContinueResult) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(result)
}
