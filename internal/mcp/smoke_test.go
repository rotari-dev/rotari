package mcp

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/state"
)

func TestRunToolsPreviewAndStartASmokeRun(t *testing.T) {
	f := newToolFixture(t)
	var started []server.Request
	tools := testWriteTools(f, &started)
	settings := smoke.Settings{Env: []string{"STEPS=2"}}
	smokeConfig := func(settings smoke.Settings) func(state.ProjectPaths, string, RunInput) (RunConfig, error) {
		return func(paths state.ProjectPaths, _ string, input RunInput) (RunConfig, error) {
			return RunConfig{Request: server.Request{PartialArray: true, Smoke: &smoke.Request{
				Project: paths.ProjectName, Settings: settings, ThenRun: input.ThenRun,
			}}}, nil
		}
	}
	tools.options.RunConfig = smokeConfig(settings)
	tools.options.StartRun = func(_ state.ProjectPaths, request server.Request) (server.Response, error) {
		started = append(started, request)
		return server.Response{OK: true, RunID: "20260101-000001-eeeeeeee"}, nil
	}
	input := RunInput{BaseDirRef: basedirregistry.Ref(f.firstBaseDir), Project: "exp", Retry: true, Smoke: true, ThenRun: true}

	preview, err := tools.previewRun(input)
	if err != nil {
		t.Fatal(err)
	}
	if preview.Smoke == nil || preview.Smoke.Project != "exp.smoke" || strings.Join(preview.Smoke.Try, ",") != "tr-2,tr-3" || !preview.Smoke.ThenRun || preview.Project != "exp" {
		t.Fatalf("smoke preview = %+v, trial %+v", preview, preview.Smoke)
	}
	output, err := tools.startRun(StartRunInput{RunInput: input, IfRevision: preview.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if output.Project != "exp.smoke" || output.SmokeOf != "exp" || len(started) != 1 {
		t.Fatalf("smoke start = %+v, requests %d", output, len(started))
	}
	if request := started[0]; request.QueueName != "exp.smoke" || request.Smoke == nil || request.Smoke.Project != "exp" || !request.Smoke.ThenRun || strings.Join(request.Smoke.Settings.Env, ",") != "STEPS=2" {
		t.Fatalf("smoke request = %+v, trial %+v", request, request.Smoke)
	}

	for _, refused := range []struct {
		name     string
		input    RunInput
		settings func(state.ProjectPaths, string, RunInput) (RunConfig, error)
		want     string
	}{
		{"then_run alone", RunInput{BaseDirRef: input.BaseDirRef, Project: "exp", Retry: true, ThenRun: true}, tools.options.RunConfig, "then_run needs smoke"},
		{"expect_written", input, smokeConfig(smoke.Settings{ExpectWritten: []string{"results/*.json"}}), "pass watch_dirs"},
		{"no settings source", input, nil, "cannot start smoke runs"},
	} {
		refusing := tools
		refusing.options.RunConfig = refused.settings
		if _, err := refusing.previewRun(refused.input); err == nil || !strings.Contains(err.Error(), refused.want) {
			t.Errorf("%s preview: %v, want %q", refused.name, err, refused.want)
		}
		if _, err := refusing.startRun(StartRunInput{RunInput: refused.input, IfRevision: preview.Revision}); err == nil || !strings.Contains(err.Error(), refused.want) {
			t.Errorf("%s start: %v, want %q", refused.name, err, refused.want)
		}
	}
	if len(started) != 1 {
		t.Fatalf("refused starts sent %d requests", len(started)-1)
	}
	// With watch_dirs, [smoke] expect_written can be checked.
	watching := tools
	watching.options.RunConfig = smokeConfig(smoke.Settings{ExpectWritten: []string{"results/*.json"}})
	watched := input
	watched.WatchDirs = []string{"results"}
	if _, err := watching.startRun(StartRunInput{RunInput: watched, IfRevision: preview.Revision}); err == nil || len(started) != 1 {
		t.Fatal("changed smoke settings and watch_dirs bypassed the preview")
	}
	preview, err = watching.previewRun(watched)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := watching.startRun(StartRunInput{RunInput: watched, IfRevision: preview.Revision}); err != nil {
		t.Fatalf("smoke start with watch_dirs: %v", err)
	}
	if request := started[len(started)-1]; strings.Join(request.WatchDirs, ",") != "results" || strings.Join(request.Smoke.Settings.ExpectWritten, ",") != "results/*.json" {
		t.Fatalf("smoke request with watch_dirs = %+v", request)
	}
}

func TestRunSummaryShowsSmokeVerdictsWithLogPaths(t *testing.T) {
	f := newToolFixture(t)
	paths, _ := state.ResolveProjectPaths(f.firstBaseDir, "exp")
	runDir := filepath.Join(paths.RunsDir, f.firstRun)
	exit := 1
	record := smoke.Record{
		SourceProject: "real", Settings: smoke.Settings{Env: []string{"TOKEN=secret-value"}}, ThenRun: true, Finished: true,
		Jobs: []smoke.JobVerdict{{
			ID: "tr-1", Status: "failed", ExitCode: &exit,
			Logs:     []string{filepath.Join(runDir, "tr-1", "attempts", "att-1", "output")},
			Evidence: "cannot open /home/alice/data/shard-1.bin", MissingWritten: []string{"results/*.json"}, WrittenNote: "watching /home/alice/work failed",
		}, {
			ID: "tr-2", Status: "success", Passed: true,
			Logs: []string{
				filepath.Join(runDir, "tr-2", "attempts", "att-2", "stdout"),
				filepath.Join(runDir, "tr-2", "attempts", "att-2", "stderr"),
			},
		}, {
			ID: "tr-3", Status: "blocked",
		}},
	}
	if err := smoke.WriteRecord(state.NewStore(0o700, 0o600), runDir, record); err != nil {
		t.Fatal(err)
	}
	output, err := runSummary(f.masterDir, RunSummaryInput{RunID: f.firstRun})
	if err != nil {
		t.Fatal(err)
	}
	if output.Smoke == nil || output.Smoke.SourceProject != "real" || !output.Smoke.Finished || output.Smoke.Passed || len(output.Smoke.Jobs) != 3 || output.Smoke.Jobs[0].MissingWritten[0] != "results/*.json" {
		t.Fatalf("smoke = %+v", output.Smoke)
	}
	encoded, err := json.Marshal(output.Smoke)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Jobs []struct {
			Logs []string `json:"logs"`
		} `json:"jobs"`
	}
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("BASEDIR", "projects", "exp", "runs", f.firstRun)
	wantLogs := [][]string{
		{filepath.Join(root, "tr-1", "attempts", "att-1", "output")},
		{filepath.Join(root, "tr-2", "attempts", "att-2", "stdout"), filepath.Join(root, "tr-2", "attempts", "att-2", "stderr")},
		nil,
	}
	for index, job := range decoded.Jobs {
		if !reflect.DeepEqual(job.Logs, wantLogs[index]) {
			t.Errorf("job %s logs = %q, want %q", record.Jobs[index].ID, job.Logs, wantLogs[index])
		}
	}
	if text := string(encoded); strings.Contains(text, f.firstBaseDir) || strings.Contains(text, "/home/alice") || strings.Contains(text, "secret-value") || !strings.Contains(text, "[REDACTED_PATH]") {
		t.Fatalf("smoke output shows absolute paths or settings: %s", text)
	}
	if plain, err := runSummary(f.masterDir, RunSummaryInput{RunID: f.secondRun}); err != nil || plain.Smoke != nil {
		t.Fatalf("a plain run's smoke = %+v, %v", plain.Smoke, err)
	}
}
