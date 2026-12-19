package mcp

import (
	"errors"
	"fmt"
	"strings"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/server"
)

type ContinueInput struct {
	BaseDirRef              string `json:"basedir_ref" jsonschema:"basedir_ref of the project, from rotari_list_projects"`
	Project                 string `json:"project" jsonschema:"project that owns the interrupted run"`
	RunID                   string `json:"run_id" jsonschema:"the interrupted run to continue"`
	AssumeStopped           bool   `json:"assume_stopped,omitempty" jsonschema:"attest that an unverifiable coordinator stopped; never overrides verified live ownership"`
	AcceptEnvironmentChange bool   `json:"accept_environment_change,omitempty" jsonschema:"accept the listed environment variable name differences for jobs dispatched by the replacement coordinator"`
}

type ApplyContinueInput struct {
	ContinueInput
	IfRevision string `json:"if_revision" jsonschema:"revision from rotari_preview_continue; continuation applies only while run evidence is unchanged"`
}

type ContinueOutput struct {
	Project string `json:"project"`
	projectrun.ContinuationAssessment
}

func (tools writeTools) previewContinue(input ContinueInput) (ContinueOutput, error) {
	_, paths, err := projectPaths(tools.masterDir, input.BaseDirRef, input.Project)
	if err != nil {
		return ContinueOutput{}, err
	}
	assessment, err := projectrun.AssessContinuation(paths, input.RunID, input.AssumeStopped, input.AcceptEnvironmentChange)
	if err != nil {
		return ContinueOutput{}, err
	}
	return ContinueOutput{Project: paths.ProjectName, ContinuationAssessment: assessment}, nil
}

func (tools writeTools) continueRun(input ApplyContinueInput) (ContinueOutput, error) {
	if tools.options.StartRun == nil {
		return ContinueOutput{}, errors.New("this MCP server cannot start runs")
	}
	if input.IfRevision == "" {
		return ContinueOutput{}, errors.New("if_revision is required; take it from rotari_preview_continue")
	}
	output, err := tools.previewContinue(input.ContinueInput)
	if err != nil {
		return ContinueOutput{}, err
	}
	if output.Revision != input.IfRevision {
		return ContinueOutput{}, fmt.Errorf("run %s changed since its continuation preview; preview it again", input.RunID)
	}
	if !output.Allowed {
		return ContinueOutput{}, errors.New(projectrun.ContinuationRefusal(output.ContinuationAssessment))
	}
	_, paths, err := projectPaths(tools.masterDir, input.BaseDirRef, input.Project)
	if err != nil {
		return ContinueOutput{}, err
	}
	cwd, _, err := runDirectory(RunInput{})
	if err != nil {
		return ContinueOutput{}, err
	}
	response, err := tools.options.StartRun(paths, server.Request{
		Op: server.OpRun, QueueName: paths.ProjectName, ContinueRunID: input.RunID,
		ExpectedRecoveryRevision: input.IfRevision, AssumeStopped: input.AssumeStopped,
		AcceptEnvironmentChange: input.AcceptEnvironmentChange, Async: true, CWD: cwd,
		DisconnectAction: server.DisconnectActionDetach,
		StartedBy:        &model.StartedBy{Interface: model.StartedByMCP, Actor: tools.options.Actor},
		Environment:      model.RunEnvironment{Mode: model.EnvModeNone},
	})
	if err != nil {
		return ContinueOutput{}, err
	}
	if !response.OK {
		return ContinueOutput{}, errors.New(strings.TrimSpace(response.Message))
	}
	return output, nil
}
