package projectrun

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notification"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/state"
)

func testRunner(t *testing.T) (Runner, state.ProjectPaths) {
	t.Helper()
	paths, err := state.ResolveProjectPaths(t.TempDir(), "demo")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.ProjectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	store := state.NewStore(0o755, 0o644)
	return Runner{Store: store, Executors: executor.NewRegistry(store, nil)}, paths
}

func testRunLockPath(t *testing.T, paths state.ProjectPaths, runID string) string {
	t.Helper()
	path, err := state.RunLockPath(paths, runID)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestBeginRecordsContextBeforeMarkingRunning(t *testing.T) {
	runner, paths := testRunner(t)
	var contextSeen bool
	var recoveryStateSeen bool
	var ownershipSeen bool
	runner.RegisterRun = func(paths state.ProjectPaths, runID string) error {
		context, err := state.LoadContext(runner.Store, filepath.Join(paths.RunsDir, runID))
		contextSeen = err == nil && context.Coordinator != nil && context.Coordinator.PID == os.Getpid()
		owner, ownerErr := runner.Store.LoadCoordinatorOwnership(filepath.Join(paths.RunsDir, runID))
		ownershipSeen = ownerErr == nil && owner.Version == model.RunCoordinatorOwnershipVersion &&
			owner.RunID == runID && owner.Generation == 0 && owner.PID == os.Getpid()
		if options, optionsErr := LoadRunOptions(filepath.Join(paths.RunsDir, runID)); optionsErr == nil &&
			options.RunID == runID {
			_, fingerprintErr := CompareRunEnvironment(filepath.Join(paths.RunsDir, runID), options)
			recoveryStateSeen = fingerprintErr == nil
		}
		return nil
	}
	if err := runner.Begin(paths, Start{RunID: "run-1", RunName: "nightly", CWD: "/work"}); err != nil {
		t.Fatal(err)
	}
	if !contextSeen || !recoveryStateSeen || !ownershipSeen {
		t.Fatalf("context/recovery/ownership state written before registration = %t/%t/%t", contextSeen, recoveryStateSeen, ownershipSeen)
	}
	lock, err := state.LoadLock(testRunLockPath(t, paths, "run-1"))
	if err != nil || lock.RunID != "run-1" || lock.PID != os.Getpid() || lock.Host == "" {
		t.Fatalf("lock = %+v, err = %v", lock, err)
	}
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil || meta.Phase != model.ConcurrentProjectPhase || meta.RunPhase("run-1") != "running" || meta.LastRunID != "run-1" {
		t.Fatalf("meta = %+v, err = %v", meta, err)
	}
	context, err := state.LoadContext(runner.Store, filepath.Join(paths.RunsDir, "run-1"))
	if err != nil || context.CWD != "/work" {
		t.Fatalf("context = %+v, err = %v", context, err)
	}
	if context.Coordinator == nil || context.Coordinator.Generation != 0 || context.Coordinator.Host != lock.Host ||
		context.Coordinator.RecordedAt == "" || context.Coordinator.ProcessStart != state.ProcessStart(os.Getpid()) ||
		context.Coordinator.PIDNamespace != state.PIDNamespace() {
		t.Fatalf("coordinator identity = %+v", context.Coordinator)
	}
	if lock.Generation != 0 {
		t.Fatalf("lock generation = %d, want 0", lock.Generation)
	}
}

func TestBeginPersistsRunOptionsAndFingerprintsPassedEnvironment(t *testing.T) {
	const secret = "sensitive-inherited-value"
	const passedName = "ROTARI_CONTINUE_TEST_PASS"
	const missingName = "ROTARI_CONTINUE_TEST_MISSING"
	t.Setenv(passedName, secret)
	if err := os.Unsetenv(missingName); err != nil {
		t.Fatal(err)
	}
	runner, paths := testRunner(t)
	options := Options{
		Retry: 2, RetryOn: []string{"oom"}, NoRetryOn: []string{"timeout"},
		Executor: "slurm", ExecutorOptions: []string{"--partition=short"},
		LocalConcurrency: 3, BatchMaxActive: 8, TotalLimit: 9, TagLimits: map[string]int{"gpu": 2},
		EnvMode: model.EnvModeNone, EnvPass: []string{passedName, missingName}, EnvSet: []string{"FIXED=value"},
		WatchDirs: []string{"results"}, ExpectWritten: []string{"*.csv"},
		Settings: executor.RunSettingsMap{"slurm": {Concurrency: 4, Options: []string{"--qos=normal"}}},
	}
	if err := runner.Begin(paths, Start{RunID: "run-1", Options: options}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	saved, err := LoadRunOptions(runDir)
	if err != nil {
		t.Fatal(err)
	}
	if saved.RunID != "run-1" || saved.Retry != options.Retry ||
		!reflect.DeepEqual(saved.RetryOn, options.RetryOn) ||
		!reflect.DeepEqual(saved.NoRetryOn, options.NoRetryOn) ||
		saved.Executor != options.Executor ||
		!reflect.DeepEqual(saved.ExecutorOptions, options.ExecutorOptions) ||
		saved.LocalConcurrency != options.LocalConcurrency ||
		saved.BatchMaxActive != options.BatchMaxActive || saved.TotalLimit != options.TotalLimit ||
		!reflect.DeepEqual(saved.TagLimits, options.TagLimits) ||
		saved.EnvMode != model.EnvModeNone || !reflect.DeepEqual(saved.EnvPass, options.EnvPass) ||
		!reflect.DeepEqual(saved.EnvSet, options.EnvSet) ||
		!reflect.DeepEqual(saved.WatchDirs, options.WatchDirs) ||
		!reflect.DeepEqual(saved.ExpectWritten, options.ExpectWritten) ||
		!reflect.DeepEqual(saved.Settings, options.Settings) {
		t.Fatalf("saved options = %+v; want %+v", saved, options)
	}
	different, err := CompareRunEnvironment(runDir, saved)
	if err != nil || len(different) != 0 {
		t.Fatalf("initial environment differences = %v, %v", different, err)
	}
	for _, name := range []string{RunOptionsFileName, EnvironmentFingerprintsFileName} {
		data, err := os.ReadFile(filepath.Join(runDir, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), secret) {
			t.Fatalf("%s contains an inherited environment value", name)
		}
	}
	keyInfo, err := os.Stat(filepath.Join(runDir, environmentFingerprintKeyFileName))
	if err != nil || keyInfo.Mode().Perm() != 0o600 {
		t.Fatalf("environment fingerprint key mode = %v, %v; want 0600", keyInfo, err)
	}
	t.Setenv(passedName, "changed")
	different, err = CompareRunEnvironment(runDir, saved)
	if err != nil || !reflect.DeepEqual(different, []string{passedName}) {
		t.Fatalf("changed passed variable differences = %v, %v; want [%s]", different, err, passedName)
	}
	t.Setenv(passedName, secret)
	t.Setenv(missingName, "now-set")
	different, err = CompareRunEnvironment(runDir, saved)
	if err != nil || !reflect.DeepEqual(different, []string{missingName}) {
		t.Fatalf("newly-set variable differences = %v, %v; want [%s]", different, err, missingName)
	}
}

func TestLoadRunOptionsRejectsMissingAndUnknownVersions(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "run-1")
	if _, err := LoadRunOptions(runDir); err == nil || !strings.Contains(err.Error(), RunOptionsFileName) {
		t.Fatalf("missing run options error = %v", err)
	}
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(filepath.Join(runDir, RunOptionsFileName), savedRunOptions{Version: runOptionsVersion + 1, RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadRunOptions(runDir); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("unknown run options version error = %v", err)
	}
}

func TestCompareRunEnvironmentIgnoresVolatileNamesInAllMode(t *testing.T) {
	const volatileName = "SSH_CONNECTION"
	const stableName = "ROTARI_CONTINUE_TEST_STABLE"
	t.Setenv(volatileName, "first-connection")
	t.Setenv(stableName, "initial")
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1", Options: Options{EnvMode: model.EnvModeAll}}); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	options, err := LoadRunOptions(runDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(volatileName, "new-connection")
	different, err := CompareRunEnvironment(runDir, options)
	if err != nil || len(different) != 0 {
		t.Fatalf("volatile environment differences = %v, %v; want none", different, err)
	}
	t.Setenv(stableName, "changed")
	different, err = CompareRunEnvironment(runDir, options)
	if err != nil || !reflect.DeepEqual(different, []string{stableName}) {
		t.Fatalf("stable environment differences = %v, %v; want [%s]", different, err, stableName)
	}
}

func TestBeginRecordsClientHistoryWithoutLockAttachmentBoolean(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1", ClientStatus: model.RunClientStatus{Mode: model.RunClientModeSync, State: model.RunClientAttached}}); err != nil {
		t.Fatal(err)
	}
	lock, err := state.LoadLock(testRunLockPath(t, paths, "run-1"))
	if err != nil || lock.ClientAttached {
		t.Fatalf("lock after Begin = %+v, %v; attachment belongs to sessions, not the lock", lock, err)
	}
	status, err := state.LoadRunClientStatus(runner.Store, filepath.Join(paths.RunsDir, "run-1"))
	if err != nil || status.Mode != model.RunClientModeSync || status.State != model.RunClientAttached {
		t.Fatalf("status after Begin = %+v, %v; want sync attached", status, err)
	}
	if err := runner.SetRunClientStatus(paths, "run-1", model.RunClientStatus{Mode: model.RunClientModeSync, State: model.RunClientDetached, Reason: model.RunClientReasonCtrlD}); err != nil {
		t.Fatal(err)
	}
	status, err = state.LoadRunClientStatus(runner.Store, filepath.Join(paths.RunsDir, "run-1"))
	if err != nil || status.Mode != model.RunClientModeSync || status.State != model.RunClientDetached {
		t.Fatalf("status after detach = %+v, %v; want sync detached", status, err)
	}
}

func TestClientMetadataCannotPreventRunOrDetach(t *testing.T) {
	for _, collision := range []bool{false, true} {
		t.Run(fmt.Sprint("collision=", collision), func(t *testing.T) {
			runner, paths := testRunner(t)
			runDir := filepath.Join(paths.RunsDir, "run-1")
			jobID := "job"
			if collision {
				jobID = state.RunClientStatusFileName
			}
			if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: jobID, Command: []string{"true"}}}}); err != nil {
				t.Fatal(err)
			}
			if !collision {
				// An unreadable metadata destination must not prevent starting.
				if err := os.MkdirAll(filepath.Join(runDir, state.RunClientStatusFileName), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := runner.Begin(paths, Start{RunID: "run-1", ClientStatus: model.RunClientStatus{Mode: model.RunClientModeSync, State: model.RunClientAttached}}); err != nil {
				t.Fatal(err)
			}
			if collision {
				if err := os.MkdirAll(filepath.Join(runDir, jobID, "attempts"), 0o700); err != nil {
					t.Fatalf("metadata prevented job directory creation: %v", err)
				}
			}
			_ = runner.SetRunClientStatus(paths, "run-1", model.RunClientStatus{Mode: model.RunClientModeSync, State: model.RunClientDetached, Reason: model.RunClientReasonCtrlD})
			lock, err := state.LoadLock(testRunLockPath(t, paths, "run-1"))
			status, statusErr := state.LoadRunClientStatus(runner.Store, runDir)
			if err != nil || lock.ClientAttached || statusErr == nil && status.State == model.RunClientAttached {
				t.Fatalf("metadata failure prevented recording detach: lock=%+v status=%+v errors=%v/%v", lock, status, err, statusErr)
			}
		})
	}
}

func TestBeginSnapshotsLoadedConfigWithCanonicalName(t *testing.T) {
	const notificationFile = "[webhook]\nurl = \"https://hooks.example.test/hook-token\"\nrun_failure = false\n[command]\nargv = [\"notify\", \"argv-token\"]\n"
	runner, paths := testRunner(t)
	configPath := filepath.Join(t.TempDir(), "chosen.toml")
	notificationPath := filepath.Join(t.TempDir(), "notifications.toml")
	for path, content := range map[string]string{
		configPath:       "[run]\nretry = 2\n",
		notificationPath: notificationFile,
	} {
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runner.ConfigPaths = func(_ state.ProjectPaths, loadedConfig string) []string {
		return []string{loadedConfig, notificationPath}
	}
	if err := runner.Begin(paths, Start{RunID: "run-1", ConfigPath: configPath}); err != nil {
		t.Fatal(err)
	}
	context, err := state.LoadContext(runner.Store, filepath.Join(paths.RunsDir, "run-1"))
	if err != nil {
		t.Fatal(err)
	}
	wantPaths := []string{configPath, notificationPath}
	if !reflect.DeepEqual(context.ConfigPaths, wantPaths) {
		t.Fatalf("config paths = %#v, want %#v", context.ConfigPaths, wantPaths)
	}
	wantFiles := []string{"config.toml", "notifications.toml"}
	if !reflect.DeepEqual(context.ConfigSnapshotFiles, wantFiles) {
		t.Fatalf("config snapshot files = %#v, want %#v", context.ConfigSnapshotFiles, wantFiles)
	}
	data, err := os.ReadFile(filepath.Join(paths.RunsDir, "run-1", "configs", "config.toml"))
	if err != nil || string(data) != "[run]\nretry = 2\n" {
		t.Fatalf("snapshot config.toml = %q, err = %v", data, err)
	}
	// The notification snapshot others can read leaves out the command's
	// argv and the Webhook URL; the whole file is kept for its owner only.
	data, err = os.ReadFile(filepath.Join(paths.RunsDir, "run-1", "configs", "notifications.toml"))
	if err != nil || strings.Contains(string(data), "token") {
		t.Fatalf("snapshot notifications.toml = %q, err = %v", data, err)
	}
	if settings, err := notification.Parse(data); err != nil || settings.Webhook.RunFailure || !notification.IsRedacted(settings) {
		t.Fatalf("snapshot notifications.toml settings = %+v, %v", settings, err)
	}
	privatePath := filepath.Join(paths.RunsDir, "run-1", notification.PrivateSnapshotName)
	data, err = os.ReadFile(privatePath)
	info, statErr := os.Stat(privatePath)
	if err != nil || statErr != nil || string(data) != notificationFile || info.Mode().Perm() != 0o600 {
		t.Fatalf("private notification settings = %q (%v), %v, %v", data, info, err, statErr)
	}
}

func TestBeginRollsBackWhenRegistrationFails(t *testing.T) {
	runner, paths := testRunner(t)
	runner.RegisterRun = func(state.ProjectPaths, string) error { return errors.New("registry full") }
	err := runner.Begin(paths, Start{RunID: "run-1"})
	if err == nil || !strings.Contains(err.Error(), "registry full") {
		t.Fatalf("Begin error = %v", err)
	}
	if _, err := os.Stat(testRunLockPath(t, paths, "run-1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("run lock remains after failed Begin: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.RunsDir, "run-1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("run directory remains after failed Begin: %v", err)
	}
	if meta, err := state.LoadMeta(paths.MetaFile); err != nil || len(meta.Runs) != 0 {
		t.Fatalf("meta = %+v, err = %v", meta, err)
	}
}

func TestBeginMovesTheQueueIntoTheRun(t *testing.T) {
	runner, paths := testRunner(t)
	queue := model.Queue{DefaultExecutor: "local", DefaultExecutorOptions: []string{"--x"}, Commands: []model.QueuedCommand{
		{ID: "job-1", Command: []string{"true"}},
		{ID: "job-2", Command: []string{"false"}},
	}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := state.ReadQueueFile(filepath.Join(paths.RunsDir, "run-1", "commands.json"))
	if err != nil || !reflect.DeepEqual(snapshot.Commands, queue.Commands) || snapshot.DefaultExecutor != "local" {
		t.Fatalf("snapshot = %+v, err = %v", snapshot, err)
	}
	left, err := state.LoadQueue(paths.QueueFile)
	if err != nil || len(left.Commands) != 0 {
		t.Fatalf("queue after Begin = %+v, err = %v", left, err)
	}
	if left.DefaultExecutor != "local" || !reflect.DeepEqual(left.DefaultExecutorOptions, []string{"--x"}) {
		t.Fatalf("queue defaults after Begin = %+v", left)
	}
}

func TestBeginKeepsTheQueueWhenItFails(t *testing.T) {
	runner, paths := testRunner(t)
	queue := model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"true"}}}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	runner.RegisterRun = func(state.ProjectPaths, string) error { return errors.New("registry full") }
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err == nil {
		t.Fatal("Begin succeeded")
	}
	left, err := state.LoadQueue(paths.QueueFile)
	if err != nil || !reflect.DeepEqual(left.Commands, queue.Commands) {
		t.Fatalf("queue after failed Begin = %+v, err = %v", left, err)
	}
}

func TestFailedConcurrentStartRestoresOnlyItsOwnState(t *testing.T) {
	for _, failure := range []string{"registration", "queue write"} {
		t.Run(failure, func(t *testing.T) {
			runner, paths := testRunner(t)
			if err := runner.Begin(paths, Start{RunID: "sibling"}); err != nil {
				t.Fatal(err)
			}
			queue := model.Queue{Commands: []model.QueuedCommand{{ID: "next", Command: []string{"true"}}}}
			if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
				t.Fatal(err)
			}
			before, err := state.LoadMeta(paths.MetaFile)
			if err != nil {
				t.Fatal(err)
			}
			unregistered := false
			runner.UnregisterRun = func(id string) error {
				if id != "failed-start" {
					t.Errorf("unregistered sibling %s", id)
				}
				unregistered = true
				return nil
			}
			runner.RegisterRun = func(_ state.ProjectPaths, _ string) error {
				if failure == "registration" {
					return errors.New("registry full")
				}
				// Fail the queue replacement after registration and metadata.
				if err := os.Rename(paths.QueueFile, paths.QueueFile+".saved"); err != nil {
					return err
				}
				return os.Mkdir(paths.QueueFile, 0o700)
			}
			if err := runner.Begin(paths, Start{RunID: "failed-start"}); err == nil {
				t.Fatal("start succeeded despite persistence failure")
			}
			if unregistered != (failure == "queue write") {
				t.Fatalf("registration rollback = %v", unregistered)
			}
			after, err := state.LoadMeta(paths.MetaFile)
			if err != nil || !reflect.DeepEqual(before, after) {
				t.Fatalf("sibling metadata changed: before=%+v after=%+v error=%v", before, after, err)
			}
			for _, path := range []string{testRunLockPath(t, paths, "failed-start"), filepath.Join(paths.RunsDir, "failed-start")} {
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("failed start left %s: %v", path, err)
				}
			}
			if phase, err := project.RunPhaseOf(paths, "sibling"); err != nil || phase != project.RunPhaseRunning {
				t.Fatalf("sibling phase = %s, %v", phase, err)
			}
			if failure == "registration" {
				if remaining, err := state.LoadQueue(paths.QueueFile); err != nil || !reflect.DeepEqual(remaining.Commands, queue.Commands) {
					t.Fatalf("queue changed: %+v, %v", remaining, err)
				}
			}
		})
	}
}

func TestBeginAndFinishKeepQueueForSourceSnapshot(t *testing.T) {
	runner, paths := testRunner(t)
	queued := model.Queue{DefaultExecutor: "local", Commands: []model.QueuedCommand{{ID: "next", Command: []string{"true"}}}}
	if err := state.WriteJSON(paths.QueueFile, queued); err != nil {
		t.Fatal(err)
	}
	queueBytes, err := os.ReadFile(paths.QueueFile)
	if err != nil {
		t.Fatal(err)
	}
	snapshot := model.Queue{Commands: []model.QueuedCommand{{ID: "saved", Command: []string{"true"}}}}
	if err := runner.Begin(paths, Start{RunID: "run-1", Snapshot: &snapshot}); err != nil {
		t.Fatal(err)
	}
	started, err := state.ReadQueueFile(filepath.Join(paths.RunsDir, "run-1", "commands.json"))
	if err != nil || !reflect.DeepEqual(started.Commands, snapshot.Commands) {
		t.Fatalf("run snapshot = %+v, %v; want %+v", started, err, snapshot)
	}
	if left, err := os.ReadFile(paths.QueueFile); err != nil || !reflect.DeepEqual(left, queueBytes) {
		t.Fatalf("queue bytes after Begin = %q, %v; want unchanged %q", left, err, queueBytes)
	}
	if err := runner.Finish(paths, "run-1", 0); err != nil {
		t.Fatal(err)
	}
	if left, err := os.ReadFile(paths.QueueFile); err != nil || !reflect.DeepEqual(left, queueBytes) {
		t.Fatalf("queue bytes after Finish = %q, %v; want unchanged %q", left, err, queueBytes)
	}
}

// TestRunExecutesOnlyTheJobsItTook checks that jobs queued after a run starts
// are left for the next run: Execute reads the run's snapshot, and Finish no
// longer clears the queue.
func TestRunExecutesOnlyTheJobsItTook(t *testing.T) {
	runner, paths := testRunner(t)
	runner.Executors = executor.NewRegistry(runner.Store, func(string, ...any) {})
	taken := model.Queue{Commands: []model.QueuedCommand{{ID: "taken", Command: []string{"true"}}}}
	if err := state.WriteJSON(paths.QueueFile, taken); err != nil {
		t.Fatal(err)
	}
	startOptions := Options{LocalConcurrency: 1, EnvMode: model.EnvModeNone}
	beginPlanned(t, runner, paths, Start{RunID: "run-1", CWD: t.TempDir(), Options: startOptions}, PlanRequest{})
	next := model.Queue{Commands: []model.QueuedCommand{{ID: "next", Command: []string{"true"}}}}
	if err := state.WriteJSON(paths.QueueFile, next); err != nil {
		t.Fatal(err)
	}
	if code, err := runner.Run(paths, Options{RunID: "run-1", LocalConcurrency: 1, EnvMode: model.EnvModeNone}, Observer{}); err != nil || code != 0 {
		t.Fatalf("Run = %d, %v", code, err)
	}
	runDir := filepath.Join(paths.RunsDir, "run-1")
	if attempts := state.ListAttemptIDs(runDir, "taken"); len(attempts) != 1 {
		t.Fatalf("taken attempts = %v", attempts)
	}
	var intent model.SubmissionIntent
	attemptDir, err := state.LatestAttemptJobDir(runDir, "taken")
	if err != nil || runner.Store.ReadJSON(filepath.Join(attemptDir, "submission_intent.json"), &intent) != nil ||
		intent.Version != model.SubmissionIntentVersion || intent.Origin != model.AttemptOriginFirst {
		t.Fatalf("submission intent = %+v, %v", intent, err)
	}
	if attempts := state.ListAttemptIDs(runDir, "next"); len(attempts) != 0 {
		t.Fatalf("job queued after the start ran: %v", attempts)
	}
	left, err := state.LoadQueue(paths.QueueFile)
	if err != nil || !reflect.DeepEqual(left.Commands, next.Commands) {
		t.Fatalf("queue after Finish = %+v, err = %v", left, err)
	}
}

func TestSupersededCoordinatorDoesNotStartNextJobOrFinishRun(t *testing.T) {
	runner, paths := testRunner(t)
	runner.Executors = executor.NewRegistry(runner.Store, func(string, ...any) {})
	started, release, second := filepath.Join(t.TempDir(), "started"), filepath.Join(t.TempDir(), "release"), filepath.Join(t.TempDir(), "second")
	queue := model.Queue{Commands: []model.QueuedCommand{
		{ID: "first", Command: []string{"sh", "-c", `touch "$1"; while [ ! -e "$2" ]; do sleep 0.02; done`, "sh", started, release}},
		{ID: "second", Command: []string{"sh", "-c", `touch "$1"`, "sh", second}},
	}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	options := Options{RunID: "run-1", LocalConcurrency: 1, EnvMode: model.EnvModeNone}
	beginPlanned(t, runner, paths, Start{RunID: options.RunID, Options: options}, PlanRequest{})

	type runResult struct {
		code int
		err  error
	}
	finished := make(chan runResult, 1)
	go func() {
		code, err := runner.Run(paths, options, Observer{})
		finished <- runResult{code: code, err: err}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		select {
		case result := <-finished:
			t.Fatalf("run ended before first job started: %+v", result)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("first job did not start")
		}
		time.Sleep(10 * time.Millisecond)
	}

	releaseState, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		t.Fatal(err)
	}
	lockPath := testRunLockPath(t, paths, options.RunID)
	lock, err := state.LoadLock(lockPath)
	if err != nil {
		releaseState()
		t.Fatal(err)
	}
	lock.Generation++
	runDir := filepath.Join(paths.RunsDir, options.RunID)
	owner, err := runner.Store.LoadCoordinatorOwnership(runDir)
	if err != nil {
		releaseState()
		t.Fatal(err)
	}
	owner.Generation++
	owner.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if err := runner.Store.SaveCoordinatorOwnership(runDir, owner); err != nil {
		releaseState()
		t.Fatal(err)
	}
	if err := state.WriteJSON(lockPath, lock); err != nil {
		releaseState()
		t.Fatal(err)
	}
	releaseState()
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case result := <-finished:
		if !errors.Is(result.err, ErrCoordinatorStopped) {
			t.Fatalf("Run = %d, %v; want ownership loss to stop coordination", result.code, result.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("superseded coordinator did not stop")
	}
	if _, err := os.Stat(second); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("second job was started by superseded coordinator: %v", err)
	}
	firstAttempt, err := state.LatestAttemptJobDir(filepath.Join(paths.RunsDir, options.RunID), "first")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(firstAttempt, state.FinalResultFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("superseded coordinator wrote a final result: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.RunsDir, options.RunID, "summary.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("superseded coordinator wrote a summary: %v", err)
	}
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil || meta.RunPhase(options.RunID) != "running" {
		t.Fatalf("run lifecycle = %q, err = %v; want running", meta.RunPhase(options.RunID), err)
	}
	lock, err = state.LoadLock(lockPath)
	if err != nil || lock.Generation != 1 {
		t.Fatalf("new coordinator lock = %+v, err = %v", lock, err)
	}
	// The first job outlives its coordinator. Its last file is finished_at;
	// one written while the temporary directory is removed would fail that.
	for deadline := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(firstAttempt, "finished_at")); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the first job did not end")
		}
	}
}

func TestRunRecordsSubmissionIntentOriginForRetry(t *testing.T) {
	runner, paths := testRunner(t)
	runner.Executors = executor.NewRegistry(runner.Store, func(string, ...any) {})
	queue := model.Queue{Commands: []model.QueuedCommand{{
		ID: "retry", Command: []string{"sh", "-c", `if [ ! -e "$1" ]; then touch "$1"; exit 1; fi`, "sh", filepath.Join(t.TempDir(), "once")},
	}}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	options := Options{RunID: "run-1", LocalConcurrency: 1, Retry: 1, EnvMode: model.EnvModeNone}
	beginPlanned(t, runner, paths, Start{RunID: options.RunID, Options: options}, PlanRequest{})
	if code, err := runner.Run(paths, options, Observer{}); err != nil || code != 0 {
		t.Fatalf("Run = %d, %v; want a successful retry", code, err)
	}
	runDir := filepath.Join(paths.RunsDir, options.RunID)
	attempts := state.ListAttemptIDs(runDir, "retry")
	if len(attempts) != 2 {
		t.Fatalf("attempts = %v, want two", attempts)
	}
	wantOrigins := []model.AttemptOrigin{model.AttemptOriginFirst, model.AttemptOriginRetry}
	for index, attemptID := range attempts {
		attemptDir, err := state.SpecificAttemptJobDir(runDir, "retry", attemptID)
		if err != nil {
			t.Fatal(err)
		}
		var intent model.SubmissionIntent
		if err := runner.Store.ReadJSON(filepath.Join(attemptDir, "submission_intent.json"), &intent); err != nil {
			t.Fatal(err)
		}
		if intent.Version != model.SubmissionIntentVersion || intent.AttemptID != attemptID || intent.Origin != wantOrigins[index] || intent.IntendedAt == "" {
			t.Fatalf("intent for attempt %s = %+v", attemptID, intent)
		}
	}
}

func TestConcurrentRunsFinishIndependently(t *testing.T) {
	for _, order := range [][]string{{"run-1", "run-2"}, {"run-2", "run-1"}} {
		t.Run(strings.Join(order, "-"), func(t *testing.T) {
			runner, paths := testRunner(t)
			for _, id := range []string{"run-1", "run-2"} {
				queue := model.Queue{Commands: []model.QueuedCommand{{ID: id + "-job", Command: []string{"true"}}}}
				if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
					t.Fatal(err)
				}
				if err := runner.Begin(paths, Start{RunID: id}); err != nil {
					t.Fatal(err)
				}
				snapshot, err := state.ReadQueueFile(filepath.Join(paths.RunsDir, id, "commands.json"))
				if err != nil || !reflect.DeepEqual(snapshot.Commands, queue.Commands) {
					t.Fatalf("%s snapshot = %+v, %v", id, snapshot, err)
				}
				remaining, err := state.LoadQueue(paths.QueueFile)
				if err != nil || len(remaining.Commands) != 0 {
					t.Fatalf("remaining queue = %+v, %v", remaining, err)
				}
			}
			exitCodes := map[string]int{"run-1": 7, "run-2": 2}
			for index, id := range order {
				if err := runner.Finish(paths, id, exitCodes[id]); err != nil {
					t.Fatal(err)
				}
				meta, err := state.LoadMeta(paths.MetaFile)
				if err != nil || meta.LastRunID != "run-2" || len(meta.Runs) != 1-index {
					t.Fatalf("metadata after %s = %+v, %v", id, meta, err)
				}
				if _, exists := meta.Runs[id]; exists {
					t.Fatalf("finished run %s remains in the lifecycle map", id)
				}
				if _, err := os.Stat(testRunLockPath(t, paths, id)); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("%s ownership remains: %v", id, err)
				}
				if index == 0 {
					sibling := order[1]
					phase, err := project.RunPhaseOf(paths, sibling)
					if err != nil || phase != project.RunPhaseRunning || meta.RunPhase(sibling) != "running" {
						t.Fatalf("sibling %s after %s: phase=%s meta=%+v err=%v", sibling, id, phase, meta, err)
					}
				} else if meta.LastRunExitCode != exitCodes["run-2"] {
					t.Fatalf("latest-started run exit code was overwritten: %+v", meta)
				}
				wantLatest := id
				if index == 1 {
					wantLatest = "run-2"
				}
				if latest, err := project.LatestSettledRunID(paths); err != nil || latest != wantLatest {
					t.Fatalf("latest settled after %s = %s, %v; want %s", id, latest, err, wantLatest)
				}
			}
		})
	}
}

func TestBeginDoesNotOverwriteExistingRun(t *testing.T) {
	for _, finished := range []bool{false, true} {
		t.Run(fmt.Sprint("finished=", finished), func(t *testing.T) {
			runner, paths := testRunner(t)
			if err := runner.Begin(paths, Start{RunID: "run-1", CWD: "/original"}); err != nil {
				t.Fatal(err)
			}
			if finished {
				if err := runner.Finish(paths, "run-1", 0); err != nil {
					t.Fatal(err)
				}
			}
			path := state.ContextPath(filepath.Join(paths.RunsDir, "run-1"))
			before, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := runner.Begin(paths, Start{RunID: "run-1", CWD: "/replacement"}); err == nil || !strings.Contains(err.Error(), "already exists") {
				t.Fatalf("duplicate Begin = %v", err)
			}
			after, err := os.ReadFile(path)
			if err != nil || !reflect.DeepEqual(after, before) {
				t.Fatalf("existing run changed: %q, %v", after, err)
			}
		})
	}
}

// TestExecuteRunsThePlanAcceptedBeforeItsSourceDisappeared checks that
// Execute runs what PlanRun accepted and Begin kept, without planning
// again: a rerun of a run's failed jobs still runs them and carries the
// rest after that run's directory is gone, and the run's queue snapshot
// is the accepted one.
func TestExecuteRunsThePlanAcceptedBeforeItsSourceDisappeared(t *testing.T) {
	runner, paths := testRunner(t)
	runner.Executors = executor.NewRegistry(runner.Store, func(string, ...any) {})
	queue := model.Queue{Commands: []model.QueuedCommand{
		{ID: "ok", Command: []string{"true"}},
		{ID: "bad", Command: []string{"sh", "-c", "test -f flag"}},
	}}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	beginPlanned(t, runner, paths, Start{RunID: "source", CWD: work}, PlanRequest{})
	if code, err := runner.Run(paths, Options{RunID: "source", LocalConcurrency: 1, EnvMode: model.EnvModeNone}, Observer{}); err != nil || code != 1 {
		t.Fatalf("source run = %d, %v; want its failure", code, err)
	}
	if err := state.WriteJSON(paths.QueueFile, queue); err != nil {
		t.Fatal(err)
	}
	beginPlanned(t, runner, paths, Start{RunID: "rerun", CWD: work}, PlanRequest{Selection: "failed", SourceRunID: "source"})
	if err := os.RemoveAll(filepath.Join(paths.RunsDir, "source")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "flag"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, err := runner.Run(paths, Options{RunID: "rerun", LocalConcurrency: 1, EnvMode: model.EnvModeNone, Selection: "failed", SourceRunID: "source"}, Observer{}); err != nil || code != 0 {
		t.Fatalf("rerun = %d, %v; want the accepted plan run", code, err)
	}
	summary, err := state.LoadRunSummary(filepath.Join(paths.RunsDir, "rerun", "summary.json"))
	if err != nil {
		t.Fatal(err)
	}
	results := map[string]model.JobResult{}
	for _, result := range summary.Results {
		results[result.ID] = result
	}
	if len(results) != 2 || results["bad"].ExitCode != 0 || !strings.Contains(results["bad"].AttemptID, "rerun") || !strings.Contains(results["ok"].AttemptID, "source") {
		t.Fatalf("rerun results = %+v; want bad executed and ok carried from source", summary.Results)
	}
}

func TestFinishFinalizesProjectAndRemovesLock(t *testing.T) {
	runner, paths := testRunner(t)
	if err := state.WriteJSON(paths.QueueFile, model.Queue{Commands: []model.QueuedCommand{{ID: "job-1", Command: []string{"true"}}}}); err != nil {
		t.Fatal(err)
	}
	var notified []int
	runner.RunFinished = func(_ state.ProjectPaths, runID string, exitCode int) { notified = append(notified, exitCode) }
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	if err := runner.Finish(paths, "run-1", 2); err != nil {
		t.Fatal(err)
	}
	meta, err := state.LoadMeta(paths.MetaFile)
	if err != nil || meta.Phase != model.ConcurrentProjectPhase || len(meta.Runs) != 0 || meta.LastRunExitCode != 2 {
		t.Fatalf("meta = %+v, err = %v", meta, err)
	}
	if queue, err := state.LoadQueue(paths.QueueFile); err != nil || len(queue.Commands) != 0 {
		t.Fatalf("queue = %+v, err = %v", queue, err)
	}
	if _, err := os.Stat(testRunLockPath(t, paths, "run-1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("run lock remains after Finish: %v", err)
	}
	if len(notified) != 1 || notified[0] != 2 {
		t.Fatalf("RunFinished calls = %v", notified)
	}
	context, err := state.LoadContext(runner.Store, filepath.Join(paths.RunsDir, "run-1"))
	if err != nil || context.Coordinator == nil || context.Coordinator.ManagementFinishedAt == "" ||
		context.Coordinator.PID != os.Getpid() {
		t.Fatalf("coordinator after Finish = %+v, %v", context.Coordinator, err)
	}
}

func TestCoordinatorStopPreservesLifecycleAndSibling(t *testing.T) {
	runner, paths := testRunner(t)
	t.Setenv("SLURM_JOB_ID", "812345")
	for _, id := range []string{"run-1", "run-2"} {
		if err := runner.Begin(paths, Start{RunID: id}); err != nil {
			t.Fatal(err)
		}
	}
	before, err := os.ReadFile(paths.MetaFile)
	if err != nil {
		t.Fatal(err)
	}
	interrupt := make(chan struct{})
	runner.Interrupt = interrupt
	close(interrupt)
	if _, active, err := runner.RecordCoordinatorStop(context.Background(), paths, "run-1", "signal SIGTERM"); err != nil || !active {
		t.Fatalf("stop = %t, %v", active, err)
	}
	if err := runner.Finish(paths, "run-1", 0); !errors.Is(err, ErrCoordinatorStopped) {
		t.Fatalf("interrupted Finish = %v", err)
	}
	after, err := os.ReadFile(paths.MetaFile)
	if err != nil || string(after) != string(before) {
		t.Fatalf("stop finalized a lifecycle: %s, %v", after, err)
	}
	for _, id := range []string{"run-1", "run-2"} {
		record, err := state.LoadContext(runner.Store, filepath.Join(paths.RunsDir, id))
		if err != nil {
			t.Fatal(err)
		}
		if id == "run-1" {
			if stop := record.Coordinator.Stop; stop == nil || stop.StoppedBy != "signal SIGTERM" || stop.Scheduler == nil || stop.Scheduler.JobID != "812345" {
				t.Fatalf("stop evidence = %+v", stop)
			}
		} else if record.Coordinator.Stop != nil {
			t.Fatal("stop was applied to a sibling run")
		}
		if record.Coordinator.ManagementFinishedAt != "" {
			t.Fatal("stop manufactured coordinator completion")
		}
		if _, err := os.Stat(testRunLockPath(t, paths, id)); err != nil {
			t.Fatalf("stop removed %s's lock: %v", id, err)
		}
	}
}

func TestCoordinatorStopHonorsDeadlineAndIgnoresFinishedRun(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	release, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Millisecond)
	defer cancel()
	_, active, err := runner.RecordCoordinatorStop(ctx, paths, "run-1", "signal SIGTERM")
	release()
	if active || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("stop behind state lock = %t, %v", active, err)
	}
	if err := runner.Finish(paths, "run-1", 0); err != nil {
		t.Fatal(err)
	}
	if _, active, err := runner.RecordCoordinatorStop(context.Background(), paths, "run-1", "signal SIGTERM"); active || err != nil {
		t.Fatalf("stop of finished run = %t, %v", active, err)
	}
	record, err := state.LoadContext(runner.Store, filepath.Join(paths.RunsDir, "run-1"))
	if err != nil || record.Coordinator.Stop != nil {
		t.Fatalf("finished run gained a stop reason: %+v, %v", record, err)
	}
}

func TestFailedFinishPreservesCoordinatorWithoutCompletionMarker(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(testRunLockPath(t, paths, "run-1")); err != nil {
		t.Fatal(err)
	}
	if err := runner.Finish(paths, "run-1", 0); err == nil {
		t.Fatal("Finish succeeded without its lock")
	}
	context, err := state.LoadContext(runner.Store, filepath.Join(paths.RunsDir, "run-1"))
	if err != nil || context.Coordinator == nil || context.Coordinator.PID != os.Getpid() ||
		context.Coordinator.ManagementFinishedAt != "" {
		t.Fatalf("coordinator after failed Finish = %+v, %v", context.Coordinator, err)
	}
}

func TestFinishDoesNotReplaceUnreadableCoordinatorContext(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-1"}); err != nil {
		t.Fatal(err)
	}
	path := state.ContextPath(filepath.Join(paths.RunsDir, "run-1"))
	if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runner.Finish(paths, "run-1", 0); err == nil || !strings.Contains(err.Error(), "load run context") {
		t.Fatalf("Finish error = %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "{" {
		t.Fatalf("invalid identity was silently replaced: %s, %v", data, err)
	}
}

func TestFinishKeepsAnotherRunsLock(t *testing.T) {
	runner, paths := testRunner(t)
	if err := runner.Begin(paths, Start{RunID: "run-2"}); err != nil {
		t.Fatal(err)
	}
	foreign, err := state.LoadLock(testRunLockPath(t, paths, "run-2"))
	if err != nil {
		t.Fatal(err)
	}
	if err := state.WriteJSON(testRunLockPath(t, paths, "run-1"), foreign); err != nil {
		t.Fatal(err)
	}
	if err := runner.Finish(paths, "run-1", 0); err == nil || !strings.Contains(err.Error(), `belongs to "run-2"`) {
		t.Fatalf("Finish error = %v", err)
	}
	for _, id := range []string{"run-1", "run-2"} {
		if lock, err := state.LoadLock(testRunLockPath(t, paths, id)); err != nil || lock.RunID != "run-2" {
			t.Fatalf("%s lock = %+v, err = %v", id, lock, err)
		}
	}
	if meta, err := state.LoadMeta(paths.MetaFile); err != nil || meta.RunPhase("run-2") != "running" || len(meta.Runs) != 1 || meta.LastRunID != "run-2" {
		t.Fatalf("meta = %+v, err = %v", meta, err)
	}
	if _, err := os.Stat(filepath.Join(paths.RunsDir, "run-1")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("foreign finalization created run-1 history: %v", err)
	}
}
