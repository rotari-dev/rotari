package mcp

import (
	"errors"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/basedirregistry"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/projectrun"
	"github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
)

func testWriteTools(f toolFixture, started *[]server.Request) writeTools {
	next := 0
	return writeTools{masterDir: f.masterDir, options: Options{
		NewJobID: func() string { next++; return "new" + string(rune('a'+next)) },
		StartRun: func(_ state.ProjectPaths, request server.Request) (server.Response, error) {
			paths, err := state.ResolveProjectPaths(f.firstBaseDir, request.QueueName)
			if err != nil {
				return server.Response{}, err
			}
			if _, err := projectrun.CheckRunQueueRevision(paths, request.IfRevision); err != nil {
				return server.Response{}, err
			}
			*started = append(*started, request)
			return server.Response{OK: true, RunID: "20260101-000001-dddddddd"}, nil
		},
	}}
}

func TestImportToolsPreviewThenApplyAtTheRevision(t *testing.T) {
	f := newToolFixture(t)
	tools := testWriteTools(f, &[]server.Request{})
	input := ImportInput{BaseDirRef: basedirregistry.Ref(f.secondBaseDir), Project: "fresh", Manifest: "version: 1\njobs:\n  - name: train\n    command: [\"true\"]\n"}
	paths, _ := state.ResolveProjectPaths(f.secondBaseDir, "fresh")

	preview, err := tools.importManifest(input, project.Guard{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Jobs) != 1 || preview.Revision == "" || preview.Counts["unfinished"] != 1 || preview.Plan != nil {
		t.Fatalf("preview = %+v", preview)
	}
	detailed := input
	detailed.Detail = true
	if full, err := tools.importManifest(detailed, project.Guard{DryRun: true}); err != nil || full.Plan == nil || len(full.Plan.Jobs[0].Command) == 0 {
		t.Fatalf("detailed preview = %+v, %v", full, err)
	}
	if queue, _ := state.LoadQueue(paths.QueueFile); len(queue.Commands) != 0 {
		t.Fatal("the preview wrote the queue")
	}

	if _, err := tools.importManifest(input, project.Guard{IfRevision: "0000000000000000"}); err == nil || !strings.Contains(err.Error(), "project changed") {
		t.Fatalf("stale import error = %v", err)
	}
	applied, err := tools.importManifest(input, project.Guard{IfRevision: preview.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if queue, _ := state.LoadQueue(paths.QueueFile); len(queue.Commands) != 1 || applied.Revision == preview.Revision {
		t.Fatalf("applied import: queue %+v, revision %s", queue, applied.Revision)
	}

	input.Manifest = "not: [a manifest"
	if _, err := tools.importManifest(input, project.Guard{DryRun: true}); err == nil {
		t.Fatal("an invalid manifest was accepted")
	}
}

func TestRunToolsPreviewAndStartTheRetry(t *testing.T) {
	f := newToolFixture(t)
	var started []server.Request
	tools := testWriteTools(f, &started)
	input := RunInput{BaseDirRef: basedirregistry.Ref(f.firstBaseDir), Project: "exp", Retry: true}
	paths, _ := state.ResolveProjectPaths(f.firstBaseDir, "exp")

	// The first basedir's last run failed tasks 2 and 3, and its queue is
	// empty, so a retry copies that run and executes those tasks.
	preview, err := tools.previewRun(input)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, job := range preview.Execute {
		ids = append(ids, job.ID)
	}
	if strings.Join(ids, ",") != "tr-2,tr-3" || preview.Jobs != 3 || preview.Carried != 1 || preview.SourceRun != f.secondRun {
		t.Fatalf("retry preview = %+v", preview)
	}
	if queue, _ := state.LoadQueue(paths.QueueFile); len(queue.Commands) != 0 {
		t.Fatal("the preview copied the run into the queue")
	}

	if _, err := tools.startRun(StartRunInput{RunInput: input, IfRevision: "q0000000000000000"}); err == nil || !strings.Contains(err.Error(), "project changed") || len(started) != 0 {
		t.Fatalf("stale start: %v, requests %d", err, len(started))
	}
	if _, err := tools.startRun(StartRunInput{RunInput: input, IfRevision: "0000000000000000"}); !errors.Is(err, project.ErrRevisionKind) || len(started) != 0 {
		t.Fatalf("start at a project revision: %v, requests %d", err, len(started))
	}
	output, err := tools.startRun(StartRunInput{RunInput: input, IfRevision: preview.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if output.RunID != "20260101-000001-dddddddd" || len(started) != 1 {
		t.Fatalf("start = %+v, requests %d", output, len(started))
	}
	request := started[0]
	now, _ := project.QueueRevision(paths)
	if !request.Async || request.Selection != model.ResultSelection(true, true, false) || request.SourceRunID != f.secondRun || request.SourcePolicy != string(projectrun.SourceCopyIfEmpty) || request.IfRevision != preview.Revision || !strings.HasPrefix(preview.Revision, now+".") || output.SourceRun != f.secondRun {
		t.Fatalf("run request = %+v; want an async retry of %s at the unchanged preview revision %s (current %s)", request, f.secondRun, preview.Revision, now)
	}
	if queue, _ := state.LoadQueue(paths.QueueFile); len(queue.Commands) != 0 {
		t.Fatal("the start copied the last run into the next queue")
	}
}

// TestRunToolsStartFromTheGivenCWD checks that a run starts from the cwd
// given, whose workspace config the starter loads, and that the result says
// whether the cwd came from the request or the server.
func TestRunToolsStartFromTheGivenCWD(t *testing.T) {
	f := newToolFixture(t)
	var started []server.Request
	tools := testWriteTools(f, &started)
	workspace := t.TempDir()
	input := RunInput{BaseDirRef: basedirregistry.Ref(f.firstBaseDir), Project: "exp", Retry: true, CWD: workspace}
	preview, err := tools.previewRun(input)
	if err != nil {
		t.Fatal(err)
	}
	output, err := tools.startRun(StartRunInput{RunInput: input, IfRevision: preview.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if preview.CWDSource != "request" || output.CWDSource != "request" || len(started) != 1 || started[0].CWD != workspace {
		t.Fatalf("preview source %q, start %+v, requests %+v; want the run started from %s", preview.CWDSource, output, started, workspace)
	}
	input.CWD = ""
	if preview, err = tools.previewRun(input); err != nil || preview.CWDSource != "server" {
		t.Fatalf("preview without cwd: source %q, %v; want server", preview.CWDSource, err)
	}
	for _, cwd := range []string{"relative/dir", filepath.Join(workspace, "missing")} {
		input.CWD = cwd
		if _, err := tools.previewRun(input); err == nil || !strings.Contains(err.Error(), "cwd") {
			t.Errorf("preview with cwd %q: %v, want a cwd error", cwd, err)
		}
		if _, err := tools.startRun(StartRunInput{RunInput: input, IfRevision: preview.Revision}); err == nil || !strings.Contains(err.Error(), "cwd") {
			t.Errorf("start with cwd %q: %v, want a cwd error", cwd, err)
		}
	}
	if len(started) != 1 {
		t.Fatalf("refused starts sent %d requests", len(started)-1)
	}
}

// TestRunToolsPassWatchDirs checks that watch_dirs reach the plan and the
// start as --watch-dir does, that a root-level output pattern needs none,
// and that the shared validation refuses a bad directory.
func TestRunToolsPassWatchDirs(t *testing.T) {
	f := newToolFixture(t)
	var started []server.Request
	tools := testWriteTools(f, &started)
	ref := basedirregistry.Ref(f.firstBaseDir)
	manifest := "version: 1\njobs:\n  - name: summarize\n    command: [\"true\"]\n    require_written: [\"summary.csv\"]\n"
	preview, err := tools.importManifest(ImportInput{BaseDirRef: ref, Project: "outputs", Manifest: manifest}, project.Guard{DryRun: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tools.importManifest(ImportInput{BaseDirRef: ref, Project: "outputs", Manifest: manifest}, project.Guard{IfRevision: preview.Revision}); err != nil {
		t.Fatal(err)
	}
	input := RunInput{BaseDirRef: ref, Project: "outputs", CWD: t.TempDir()}
	if _, err := tools.previewRun(input); err != nil {
		t.Fatalf("preview of a root-level pattern without watch_dirs: %v", err)
	}
	input.WatchDirs = []string{"bad\ndir"}
	if _, err := tools.previewRun(input); err == nil || !strings.Contains(err.Error(), "must not contain a newline") {
		t.Fatalf("preview with a bad watched directory: %v", err)
	}
	input.WatchDirs = []string{"."}
	runPreview, err := tools.previewRun(input)
	if err != nil {
		t.Fatalf("preview with watch_dirs: %v", err)
	}
	if _, err := tools.startRun(StartRunInput{RunInput: input, IfRevision: runPreview.Revision}); err != nil {
		t.Fatalf("start with watch_dirs: %v", err)
	}
	if len(started) != 1 || strings.Join(started[0].WatchDirs, ",") != "." {
		t.Fatalf("started %+v; want one run watching .", started)
	}
}

func TestStartRunKeepsInterruptedRunWarning(t *testing.T) {
	f := newToolFixture(t)
	tools := testWriteTools(f, &[]server.Request{})
	starter := tools.options.StartRun
	tools.options.StartRun = func(paths state.ProjectPaths, request server.Request) (server.Response, error) {
		response, err := starter(paths, request)
		response.InterruptedRuns = []string{"unresolved"}
		return response, err
	}
	input := RunInput{BaseDirRef: basedirregistry.Ref(f.firstBaseDir), Project: "exp", Retry: true}
	preview, err := tools.previewRun(input)
	if err != nil {
		t.Fatal(err)
	}
	output, err := tools.startRun(StartRunInput{RunInput: input, IfRevision: preview.Revision})
	if err != nil || !reflect.DeepEqual(output.InterruptedRuns, []string{"unresolved"}) {
		t.Fatalf("start warning = %+v, %v", output, err)
	}
}

func TestRunToolsReportFailedJobsOmittedByQueue(t *testing.T) {
	f := newToolFixture(t)
	var started []server.Request
	tools := testWriteTools(f, &started)
	paths, _ := state.ResolveProjectPaths(f.firstBaseDir, "exp")
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "local-job", Command: []string{"true"}}}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	before, err := project.QueueRevision(paths)
	if err != nil {
		t.Fatal(err)
	}
	input := RunInput{BaseDirRef: basedirregistry.Ref(f.firstBaseDir), Project: "exp", Retry: true}
	preview, err := tools.previewRun(input)
	if err != nil {
		t.Fatal(err)
	}
	if preview.SourceRun != f.secondRun || !reflect.DeepEqual(preview.OmittedSourceJobs, []string{"tr-2", "tr-3"}) {
		t.Fatalf("preview source report = %+v", preview)
	}
	if !strings.HasPrefix(preview.Revision, before+".") {
		t.Fatalf("preview revision = %s, want the queue revision %s and the plan's hash", preview.Revision, before)
	}
	output, err := tools.startRun(StartRunInput{RunInput: input, IfRevision: preview.Revision})
	if err != nil {
		t.Fatal(err)
	}
	if output.SourceRun != f.secondRun || !reflect.DeepEqual(output.OmittedSourceJobs, preview.OmittedSourceJobs) || len(started) != 1 {
		t.Fatalf("start source report = %+v, requests %d", output, len(started))
	}
	if after, _ := project.QueueRevision(paths); after != before {
		t.Fatalf("start changed queue revision: %s -> %s", before, after)
	}
	if got, err := state.LoadQueue(paths.QueueFile); err != nil || !reflect.DeepEqual(got.Commands, queue.Commands) {
		t.Fatalf("next queue after start = %+v, %v", got, err)
	}
}

func TestStartRunNeedsARevisionAndAStarter(t *testing.T) {
	f := newToolFixture(t)
	input := StartRunInput{RunInput: RunInput{BaseDirRef: basedirregistry.Ref(f.firstBaseDir), Project: "exp"}}
	if _, err := testWriteTools(f, &[]server.Request{}).startRun(input); err == nil || !strings.Contains(err.Error(), "if_revision is required") {
		t.Fatalf("start without a revision: %v", err)
	}
	input.IfRevision = "x"
	if _, err := (writeTools{masterDir: f.masterDir}).startRun(input); err == nil || !strings.Contains(err.Error(), "cannot start runs") {
		t.Fatalf("start without a starter: %v", err)
	}
}

func TestExportRunRedactsAndImportRefusesTheRedactedView(t *testing.T) {
	f := newToolFixture(t)
	paths, _ := state.ResolveProjectPaths(f.secondBaseDir, "exp")
	commands := model.Queue{Commands: []model.QueuedCommand{{
		ID: "tr", Name: "train", Command: []string{"python", "/home/alice/train.py"}, Array: &model.ArraySpec{First: 1, Last: 3},
		Environment: []string{"API_TOKEN=s3cret"}, WorkingDirectory: "/data/alice/exp", ExecutorOptions: []string{"--account=alice-lab"},
	}}}
	if err := state.WriteJSON(paths.RunsDir+"/"+f.healthyRun+"/commands.json", commands); err != nil {
		t.Fatal(err)
	}
	output, err := exportRun(f.masterDir, ExportRunInput{RunID: f.healthyRun})
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"s3cret", "/home/alice", "/data/alice", "alice-lab", f.secondBaseDir} {
		if strings.Contains(output.Manifest, secret) {
			t.Errorf("exported manifest reveals %q:\n%s", secret, output.Manifest)
		}
	}
	for _, kept := range []string{"API_TOKEN", "train", "python"} {
		if !strings.Contains(output.Manifest, kept) {
			t.Errorf("exported manifest lost %q:\n%s", kept, output.Manifest)
		}
	}

	tools := testWriteTools(f, &[]server.Request{})
	_, err = tools.importManifest(ImportInput{BaseDirRef: basedirregistry.Ref(f.secondBaseDir), Project: "exp", Manifest: output.Manifest, Overwrite: true}, project.Guard{DryRun: true})
	if err == nil || !strings.Contains(err.Error(), "redacted placeholders") {
		t.Fatalf("import of the redacted view: %v", err)
	}
}

func TestExportRunRefusesAnActiveRun(t *testing.T) {
	f := newToolFixture(t)
	paths, _ := state.ResolveProjectPaths(f.firstBaseDir, "exp")
	if err := state.WriteJSON(paths.MetaFile, model.Meta{Phase: "running", LastRunID: f.secondRun}); err != nil {
		t.Fatal(err)
	}
	if _, err := exportRun(f.masterDir, ExportRunInput{RunID: f.secondRun}); err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("export of an unsettled run: %v", err)
	}
}

// TestStartRunRefusesAnotherPlanThanItsPreview previews a retry and starts a
// plain run with the preview's revision: the project has not changed, but
// the plan has, so nothing starts.
func TestStartRunRefusesAnotherPlanThanItsPreview(t *testing.T) {
	f := newToolFixture(t)
	var started []server.Request
	tools := testWriteTools(f, &started)
	input := RunInput{BaseDirRef: basedirregistry.Ref(f.firstBaseDir), Project: "exp", Retry: true}
	preview, err := tools.previewRun(input)
	if err != nil {
		t.Fatal(err)
	}
	other := input
	other.Retry = false
	other.RunID = f.secondRun
	if _, err := tools.startRun(StartRunInput{RunInput: other, IfRevision: preview.Revision}); !errors.Is(err, projectrun.ErrPlanChanged) || len(started) != 0 {
		t.Fatalf("start of another plan: %v, requests %d; want ErrPlanChanged and no request", err, len(started))
	}
}

// The import, preview, and start tools' warnings name no path, neither the
// state directory's nor one a job declares, and the environment warning
// keeps the text a session recognizes it by.
func TestRunToolsWarnWithoutPaths(t *testing.T) {
	f := newToolFixture(t)
	var started []server.Request
	tools := testWriteTools(f, &started)
	tools.options.RunWarnings = []string{model.DefaultEnvironmentWarning, "config " + f.firstBaseDir + "/config.toml ignored"}
	ref := basedirregistry.Ref(f.firstBaseDir)
	manifest := "version: 1\njobs:\n" +
		"  - name: a\n    command: [\"true\"]\n    expect_written: [\"/data/secret/out.csv\"]\n" +
		"  - name: b\n    command: [\"true\"]\n    expect_written: [\"/data/secret/out.csv\"]\n"
	check := func(tool string, warnings []string, collision bool) {
		t.Helper()
		text := strings.Join(warnings, "\n")
		if strings.Contains(text, "/data/secret") || strings.Contains(text, f.firstBaseDir) {
			t.Errorf("%s warnings name a path: %q", tool, warnings)
		}
		if collision && !strings.Contains(text, "same output") {
			t.Errorf("%s warnings = %q, want the output collision", tool, warnings)
		}
	}
	imported, err := tools.importManifest(ImportInput{BaseDirRef: ref, Project: "clash", Manifest: manifest, Detail: true}, project.Guard{})
	if err != nil {
		t.Fatal(err)
	}
	check("import", imported.Warnings, true)
	check("import plan", imported.Plan.Warnings, true)
	input := RunInput{BaseDirRef: ref, Project: "clash"}
	preview, err := tools.previewRun(input)
	if err != nil {
		t.Fatal(err)
	}
	check("preview", preview.Warnings, true)
	start, err := tools.startRun(StartRunInput{RunInput: input, IfRevision: preview.Revision})
	if err != nil {
		t.Fatal(err)
	}
	check("start", start.Warnings, false)
	if !slices.Contains(start.Warnings, model.DefaultEnvironmentWarning) || !slices.Contains(preview.Warnings, model.DefaultEnvironmentWarning) {
		t.Errorf("preview %q or start %q lacks the environment warning as written", preview.Warnings, start.Warnings)
	}
}
