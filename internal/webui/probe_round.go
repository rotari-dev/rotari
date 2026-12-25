package webui

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/probehosts"
	"github.com/rotari-dev/rotari/internal/runlineage"
)

// webProbeRound is the body of POST /api/probe-hosts/round: the state
// directory that records the probe, by its ID, and the host and checks of a
// probe_target. With DryRun it is only planned.
type webProbeRound struct {
	BaseDir string `json:"basedir"`
	runlineage.ProbeTarget
	DryRun bool `json:"dry_run"`
}

// probeRoundRequest is the round that probes target alone, recorded in
// baseDir, as its command (ProbeTarget.Command) asks for it: with the
// defaults of `rotari probe-hosts`.
func probeRoundRequest(baseDir string, target runlineage.ProbeTarget) probehosts.Request {
	request := probehosts.Request{
		BaseDir: baseDir, Executor: target.Executor,
		Checks:      probehosts.Checks{RequireGPUs: target.RequireGPUs, RequireCUDA: target.RequireCUDA, RequireCUDAInit: target.RequireCUDAInit, RequireFree: target.RequireFree, RequireWritable: target.RequireWritable, RequireReadable: target.RequireReadable},
		Concurrency: probehosts.DefaultConcurrency,
	}
	// local takes no host: it probes the one this server runs on, which
	// handleProbeRound compares with the target's.
	if target.Executor != "local" {
		request.Hosts = []string{target.Host}
	}
	if probehosts.TakesPendingLimit(target.Executor) {
		request.PendingLimit = probehosts.DefaultPendingLimit
	}
	return request
}

// handleProbeRound serves /api/probe-hosts/round: with job control, one
// probe of one host as `rotari probe-hosts` submits it. It answers the plan
// for a dry run and otherwise the submitted round with its run ID. It needs
// no --allow-probe-hosts, which is for rounds nobody confirms.
func (s site) handleProbeRound(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		methodNotAllowed(writer)
		return
	}
	if !s.AllowControl {
		forbiddenReadOnly(writer)
		return
	}
	decoder := json.NewDecoder(request.Body)
	decoder.DisallowUnknownFields()
	var body webProbeRound
	if err := decoder.Decode(&body); err != nil {
		writeWebError(writer, err)
		return
	}
	for _, field := range []struct{ name, value string }{{"basedir", body.BaseDir}, {"executor", body.Executor}, {"host", body.Host}} {
		if field.value == "" {
			writeWebError(writer, errors.New(field.name+" is required"))
			return
		}
	}
	if len(body.NotChecked) > 0 {
		writeWebError(writer, errors.New("not_checked says what a probe leaves out and cannot be requested"))
		return
	}
	if body.HostUnconfirmed {
		writeWebError(writer, errors.New("host_unconfirmed says how the host is known and cannot be requested"))
		return
	}
	baseDirs, err := s.usageBaseDirs(body.BaseDir)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	if s.RotariPath == nil {
		http.Error(writer, "this server does not know the rotari binary the probe job runs", http.StatusInternalServerError)
		return
	}
	rotariPath, err := s.RotariPath()
	if err != nil {
		http.Error(writer, "cannot find the rotari binary the probe job runs: "+err.Error(), http.StatusInternalServerError)
		return
	}
	plan, err := probehosts.Prepare(probeRoundRequest(baseDirs[0], body.ProbeTarget), rotariPath, executor.ListNodes)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	if own := plan.Jobs[0].Host; own != body.Host {
		writeWebError(writer, fmt.Errorf("the %s executor probes only the host this server runs on, %s, not %s: choose another executor", body.Executor, own, body.Host))
		return
	}
	if body.DryRun {
		writeWebJSON(writer, plan)
		return
	}
	round, err := probehosts.Start(plan, rotariPath)
	if err != nil {
		writeWebError(writer, err)
		return
	}
	writeWebJSON(writer, round)
}
