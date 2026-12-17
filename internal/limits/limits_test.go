package limits

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// setup isolates the global config and masterdir and returns a basedir.
func setup(t *testing.T) (configHome, baseDir string) {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(root, "config"))
	t.Setenv(state.MasterDirEnv, filepath.Join(root, "master"))
	configHome = filepath.Join(root, "config", "rotari")
	baseDir = filepath.Join(root, "base")
	for _, dir := range []string{configHome, baseDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return configHome, baseDir
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testStore() state.Store { return state.NewStore(0o755, 0o644) }

func TestLoadMergesEachLevelKeyByKey(t *testing.T) {
	configHome, baseDir := setup(t)
	global := filepath.Join(configHome, "config.toml")
	writeFile(t, global, `[concurrency.global]
total = 50
tag.idea = 10
[concurrency.basedir]
slurm = 20
batch = 4
[concurrency.project]
total = 5
[concurrency.run]
local = 2
`)
	basedir := filepath.Join(baseDir, "config.yaml")
	writeFile(t, basedir, "concurrency:\n  basedir:\n    slurm: 30\n  project:\n    tag:\n      idea: 3\n")
	project := filepath.Join(baseDir, "projects", "p", "config.toml")
	writeFile(t, project, "[concurrency.project]\ntotal = 2\n")
	shared, err := Load(baseDir, "p", nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []model.SharedLimits{
		{Level: model.LimitLevelGlobal, ScopeDir: os.Getenv(state.MasterDirEnv), Sources: []string{global}, Total: 50, Tags: map[string]int{"idea": 10}},
		{Level: model.LimitLevelBaseDir, ScopeDir: baseDir, Sources: []string{global, basedir}, Executors: map[string]int{"slurm": 30, "batch": 4}},
		{Level: model.LimitLevelProject, ScopeDir: filepath.Join(baseDir, "projects", "p"), Sources: []string{global, basedir, project}, Total: 2, Tags: map[string]int{"idea": 3}},
	}
	if !reflect.DeepEqual(shared, want) {
		t.Fatalf("Load =\n%+v\nwant\n%+v", shared, want)
	}
	// Without a project, there is no project level.
	if shared, err := Load(baseDir, "", nil); err != nil || len(shared) != 2 {
		t.Fatalf("Load without a project = %+v, %v", shared, err)
	}
	// [concurrency.project] in the global config applies to each project.
	shared, err = Load(baseDir, "q", nil)
	if err != nil || len(shared) != 3 || shared[2].Total != 5 || shared[2].ScopeDir != filepath.Join(baseDir, "projects", "q") {
		t.Fatalf("Load of another project = %+v, %v", shared, err)
	}
}

func TestLoadWithoutLimits(t *testing.T) {
	configHome, baseDir := setup(t)
	writeFile(t, filepath.Join(configHome, "config.toml"), "[run]\nretry = 1\n[concurrency.run]\ntotal = 4\n")
	writeFile(t, filepath.Join(baseDir, "config.toml"), "[concurrency.basedir]\n")
	shared, err := Load(baseDir, "p", nil)
	if err != nil || shared != nil {
		t.Fatalf("Load = %+v, %v; want no limits", shared, err)
	}
}

func TestLoadRejectsInvalidLimits(t *testing.T) {
	for _, test := range []struct{ content, want string }{
		{"[concurrency.global]\ntotal = 0\n", "concurrency.global.total must be a positive integer"},
		{"[concurrency.global]\ntotal = -3\n", "must be a positive integer"},
		{"[concurrency.global]\ntotal = 1.5\n", "must be a positive integer"},
		{"[concurrency.global]\nslurm = \"4\"\n", "concurrency.global.slurm must be a positive integer"},
		{"[concurrency.basedir]\nmax = 4\n", "unknown key concurrency.basedir.max"},
		{"[concurrency.global.tag]\n\"a/b\" = 4\n", "invalid tag key \"a/b\""},
		{"[concurrency.project.tag]\nidea = 0\n", "concurrency.project.tag.idea must be a positive integer"},
		{"[concurrency.global]\ntag = 3\n", "must be a table of tag keys"},
		{"[concurrency.cluster]\ntotal = 3\n", "unknown level [concurrency.cluster]"},
		{"[concurrency]\nglobal = 3\n", "[concurrency.global] must be a table"},
		{"concurrency = 3\n", "[concurrency] must be a table of levels"},
		{"[concurrency.run]\nlocal = 0\n", "concurrency.run.local must be a positive integer"},
	} {
		configHome, baseDir := setup(t)
		path := filepath.Join(configHome, "config.toml")
		writeFile(t, path, test.content)
		_, err := Load(baseDir, "p", nil)
		if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), "global config "+path) {
			t.Errorf("%q: Load error = %v, want %q naming the file", test.content, err, test.want)
		}
	}
}

func TestLoadRejectsLevelsInFilesThatMayNotSetThem(t *testing.T) {
	configHome, baseDir := setup(t)
	global := filepath.Join(configHome, "config.toml")
	writeFile(t, global, "[concurrency.global]\ntotal = 5\n")
	workspace := filepath.Join(t.TempDir(), ".rotari.toml")
	writeFile(t, workspace, "[concurrency.project]\ntotal = 100\n")
	explicit := filepath.Join(t.TempDir(), "mine.toml")
	writeFile(t, explicit, "[concurrency.global.tag]\nidea = 100\n")
	runOnly := filepath.Join(t.TempDir(), "run.toml")
	writeFile(t, runOnly, "[concurrency.run]\ntotal = 2\n")
	for _, test := range []struct {
		file, content string
		want          string
	}{
		{filepath.Join(baseDir, "config.toml"), "[concurrency.global]\ntotal = 9\n", "basedir config %s: [concurrency.global] belongs in the global config"},
		{filepath.Join(baseDir, "projects", "p", "config.toml"), "[concurrency.basedir]\ntotal = 9\n", "project config %s: [concurrency.basedir] belongs in the global or basedir config"},
	} {
		writeFile(t, test.file, test.content)
		if _, err := Load(baseDir, "p", nil); err == nil || !strings.Contains(err.Error(), fmt.Sprintf(test.want, test.file)) {
			t.Errorf("Load error = %v, want %q", err, fmt.Sprintf(test.want, test.file))
		}
		if err := os.Remove(test.file); err != nil {
			t.Fatal(err)
		}
	}
	both := filepath.Join(t.TempDir(), "both.toml")
	writeFile(t, both, "[run]\nslurm-concurrency = 4\n[concurrency.run]\nslurm = 2\n")
	tags := filepath.Join(t.TempDir(), "tags.toml")
	writeFile(t, tags, "tag-concurrency = [\"idea=2\"]\n[concurrency.run.tag]\nuser = 2\n")
	for _, test := range []struct {
		sources []model.ConfigSource
		want    string
	}{
		{[]model.ConfigSource{{Scope: "workspace", Path: both}}, "workspace config " + both + ": [concurrency.run] slurm and [run] slurm-concurrency both set the run's slurm limit"},
		{[]model.ConfigSource{{Scope: "explicit", Path: tags}}, "--config file " + tags + ": [concurrency.run] tag and tag-concurrency both set the run's tag limit"},
		{[]model.ConfigSource{{Scope: "workspace", Path: workspace}, {Scope: "global", Path: global}}, "workspace config " + workspace + ": [concurrency.project] belongs in the global, basedir, or project config"},
		{[]model.ConfigSource{{Scope: "explicit", Path: explicit}}, "--config file " + explicit + ": [concurrency.global] belongs in the global config"},
	} {
		if _, err := Load(baseDir, "p", snapshot(t, test.sources...)); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%v: Load error = %v, want %q", test.sources, err, test.want)
		}
	}
	// A --config file replaces every other config file, yet the global
	// limits still apply; the run level may be set in any file.
	shared, err := Load(baseDir, "p", snapshot(t, model.ConfigSource{Scope: "explicit", Path: runOnly}))
	if err != nil || len(shared) != 1 || shared[0].Total != 5 {
		t.Fatalf("Load with --config = %+v, %v; want the global limit", shared, err)
	}
	// A workspace config that is the basedir config may set its levels.
	writeFile(t, filepath.Join(baseDir, "config.toml"), "[concurrency.basedir]\ntotal = 3\n")
	if _, err := Load(baseDir, "p", snapshot(t, model.ConfigSource{Scope: "workspace", Path: filepath.Join(baseDir, "config.toml")})); err != nil {
		t.Fatalf("Load with the basedir config as workspace config: %v", err)
	}
}

func TestLoadChecksTheConfigAsLoaded(t *testing.T) {
	configHome, baseDir := setup(t)
	writeFile(t, filepath.Join(configHome, "config.toml"), "[concurrency.global]\ntotal = 5\n")
	plain := filepath.Join(t.TempDir(), "plain.toml")
	writeFile(t, plain, "[run]\nretry = 2\n")
	explicit := filepath.Join(t.TempDir(), "mine.toml")
	writeFile(t, explicit, "[concurrency.basedir]\ntotal = 100\n")
	loadedPlain := snapshot(t, model.ConfigSource{Scope: "explicit", Path: plain})
	loadedExplicit := snapshot(t, model.ConfigSource{Scope: "explicit", Path: explicit})
	// The run's config was loaded before its files changed.
	for _, path := range []string{plain, explicit} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if shared, err := Load(baseDir, "p", loadedPlain); err != nil || len(shared) != 1 {
		t.Errorf("Load of a removed --config file without limits = %+v, %v", shared, err)
	}
	if _, err := Load(baseDir, "p", loadedExplicit); err == nil || !strings.Contains(err.Error(), "--config file "+explicit) {
		t.Errorf("Load of a removed --config file with limits: error = %v, want one naming it", err)
	}
}

// snapshot returns the config of a run that reads the files of sources.
func snapshot(t *testing.T, sources ...model.ConfigSource) *model.FileConfigSnapshot {
	t.Helper()
	loaded := config.Loaded{Values: map[string]any{}}
	for _, source := range sources {
		values, err := config.LoadPath(source.Path)
		if err != nil {
			t.Fatal(err)
		}
		loaded.Add(config.Loaded{Values: values, Sources: []config.Source{source}})
	}
	snapshot, err := loaded.Snapshot()
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

func TestLoadRejectsLevelsSharingARecord(t *testing.T) {
	configHome, baseDir := setup(t)
	t.Setenv(state.MasterDirEnv, baseDir)
	writeFile(t, filepath.Join(configHome, "config.toml"), "[concurrency.global]\ntotal = 5\n")
	writeFile(t, filepath.Join(baseDir, "config.toml"), "[concurrency.basedir]\ntotal = 2\n")
	if _, err := Load(baseDir, "p", nil); err == nil || !strings.Contains(err.Error(), "the global and basedir limits would share the record") {
		t.Fatalf("Load error = %v, want the shared record refused", err)
	}
}

func TestExecutorLimit(t *testing.T) {
	limits := map[string]int{"slurm": 3, "batch": 2}
	for kind, want := range map[string]int{"slurm": 3, "pbs": 2, "ssh": 2, "local": 0} {
		if got := ExecutorLimit(limits, kind); got != want {
			t.Errorf("ExecutorLimit(%s) = %d, want %d", kind, got, want)
		}
	}
	if got := ExecutorLimit(map[string]int{"local": 4}, "slurm"); got != 0 {
		t.Errorf("ExecutorLimit without batch = %d, want none", got)
	}
}

// testRun returns a run directory in baseDir with jobs whose attempt
// directories exist.
func testRun(t *testing.T, baseDir, runID string) Run {
	t.Helper()
	runDir := filepath.Join(baseDir, "projects", "p", "runs", runID)
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return Run{BaseDir: baseDir, Project: "p", RunID: runID, RunDir: runDir}
}

func job(id string, tags map[string]string) model.JobSpec {
	return model.JobSpec{ID: id, AttemptID: "a1", Tags: tags}
}

func openGate(t *testing.T, shared []model.SharedLimits, run Run) *Gate {
	t.Helper()
	gate, err := Open(shared, run, testStore(), t.Errorf)
	if err != nil {
		t.Fatal(err)
	}
	return gate
}

func baseDirLimits(baseDir string, total int, tags map[string]int) []model.SharedLimits {
	return []model.SharedLimits{{Level: model.LimitLevelBaseDir, ScopeDir: baseDir, Sources: []string{filepath.Join(baseDir, "config.toml")}, Total: total, Tags: tags}}
}

func recordOf(shared []model.SharedLimits) *record { return &record{dir: RecordDir(shared[0])} }

func TestOpenWithoutLimitsReturnsNil(t *testing.T) {
	gate, err := Open(nil, Run{}, testStore(), nil)
	if gate != nil || err != nil {
		t.Fatalf("Open(nil) = %v, %v", gate, err)
	}
}

func TestAcquireHoldsOnlyJobsALimitAppliesTo(t *testing.T) {
	_, baseDir := setup(t)
	shared := baseDirLimits(baseDir, 3, map[string]int{"idea": 1})
	first, second := openGate(t, shared, testRun(t, baseDir, "r1")), openGate(t, shared, testRun(t, baseDir, "r2"))
	if index, err := first.Acquire("local", []model.JobSpec{job("a", map[string]string{"idea": "foo"})}); err != nil || index != 0 {
		t.Fatalf("first Acquire = %d, %v", index, err)
	}
	// foo is at its limit in the other run; bar and an untagged job fit.
	jobs := []model.JobSpec{job("b", map[string]string{"idea": "foo"}), job("c", map[string]string{"idea": "bar"})}
	if index, err := second.Acquire("slurm", jobs); err != nil || index != 1 {
		t.Fatalf("second Acquire = %d, %v; want bar's job", index, err)
	}
	if index, err := second.Acquire("slurm", []model.JobSpec{jobs[0], job("d", nil)}); err != nil || index != 1 {
		t.Fatalf("Acquire = %d, %v; want the untagged job", index, err)
	}
	// Three jobs count now: the basedir limit holds every job.
	if index, err := second.Acquire("slurm", []model.JobSpec{job("e", nil)}); err != nil || index != -1 {
		t.Fatalf("Acquire at the limit = %d, %v; want -1", index, err)
	}
	snapshot, err := Read(shared, testStore())
	if err != nil {
		t.Fatal(err)
	}
	if holding, held := snapshot.Holding("local", job("e", nil)); !held || holding.String() != "basedir total limit (3/3)" {
		t.Errorf("Holding = %v, %v", holding, held)
	}
	first.Release(job("a", nil))
	if index, err := second.Acquire("slurm", []model.JobSpec{jobs[0]}); err != nil || index != 0 {
		t.Fatalf("Acquire after release = %d, %v", index, err)
	}
	snapshot, err = Read(shared, testStore())
	if err != nil {
		t.Fatal(err)
	}
	if holding, held := snapshot.Holding("local", job("f", map[string]string{"idea": "foo"})); !held || holding.String() != "basedir total limit (3/3)" {
		t.Errorf("Holding = %v, %v; the concurrency limit comes before tag limits", holding, held)
	}
	second.Release(job("d", nil))
	snapshot, _ = Read(shared, testStore())
	if holding, held := snapshot.Holding("local", job("f", map[string]string{"idea": "foo"})); !held || holding.String() != "basedir tag limit idea=foo (1/1)" {
		t.Errorf("Holding = %v, %v", holding, held)
	}
	if holding, held := snapshot.Holding("local", job("g", map[string]string{"idea": "baz"})); held {
		t.Errorf("Holding of a value with room = %v", holding)
	}
	var none *Snapshot
	if _, held := none.Holding("local", job("g", nil)); held {
		t.Error("a nil snapshot holds a job")
	}
}

func TestAcquireAppliesExecutorLimits(t *testing.T) {
	_, baseDir := setup(t)
	shared := []model.SharedLimits{{Level: model.LimitLevelBaseDir, ScopeDir: baseDir, Executors: map[string]int{"slurm": 1, "batch": 2}}}
	gate := openGate(t, shared, testRun(t, baseDir, "r1"))
	for _, test := range []struct {
		executor, id string
		want         int
	}{
		{"slurm", "a", 0}, {"slurm", "b", -1}, {"pbs", "c", 0}, {"pbs", "d", 0}, {"pbs", "e", -1}, {"sge", "f", 0}, {"local", "g", 0}, {"local", "h", 0},
	} {
		if index, err := gate.Acquire(test.executor, []model.JobSpec{job(test.id, nil)}); err != nil || index != test.want {
			t.Errorf("Acquire(%s, %s) = %d, %v; want %d", test.executor, test.id, index, err, test.want)
		}
	}
	snapshot, err := Read(shared, testStore())
	if err != nil {
		t.Fatal(err)
	}
	for executor, want := range map[string]string{"slurm": "basedir slurm limit (1/1)", "pbs": "basedir pbs limit (2/2)"} {
		if holding, held := snapshot.Holding(executor, job("x", nil)); !held || holding.String() != want {
			t.Errorf("Holding(%s) = %q, %v; want %q", executor, holding.String(), held, want)
		}
	}
	if holding, held := snapshot.Holding("lsf", job("x", nil)); held {
		t.Errorf("Holding(lsf) = %q; batch counts each kind on its own", holding.String())
	}
}

func TestAcquireAppliesEveryLevel(t *testing.T) {
	configHome, baseDir := setup(t)
	writeFile(t, filepath.Join(configHome, "config.toml"), "[concurrency.global]\ntotal = 3\n")
	writeFile(t, filepath.Join(baseDir, "config.toml"), "[concurrency.basedir.tag]\nidea = 1\n")
	writeFile(t, filepath.Join(baseDir, "projects", "p", "config.toml"), "[concurrency.project]\ntotal = 1\n")
	otherBase := filepath.Join(filepath.Dir(baseDir), "other")
	shared, err := Load(baseDir, "p", nil)
	if err != nil || len(shared) != 3 {
		t.Fatalf("Load = %+v, %v", shared, err)
	}
	otherShared, err := Load(otherBase, "p", nil)
	if err != nil || len(otherShared) != 1 {
		t.Fatalf("Load other basedir = %+v, %v", otherShared, err)
	}
	gate := openGate(t, shared, testRun(t, baseDir, "r1"))
	other := openGate(t, otherShared, testRun(t, otherBase, "r2"))
	if index, _ := other.Acquire("local", []model.JobSpec{job("x", map[string]string{"idea": "foo"})}); index != 0 {
		t.Fatal("the other basedir's first job does not fit")
	}
	// The other basedir's foo job counts globally but not in this basedir.
	if index, err := gate.Acquire("local", []model.JobSpec{job("a", map[string]string{"idea": "foo"})}); err != nil || index != 0 {
		t.Fatalf("Acquire = %d, %v", index, err)
	}
	if index, _ := gate.Acquire("local", []model.JobSpec{job("b", nil)}); index != -1 {
		t.Fatal("the project limit does not hold a job")
	}
	if index, _ := other.Acquire("local", []model.JobSpec{job("y", nil)}); index != 0 {
		t.Fatal("the other basedir's second job does not fit")
	}
	snapshot, err := Read(shared, testStore())
	if err != nil {
		t.Fatal(err)
	}
	if holding, _ := snapshot.Holding("local", job("b", map[string]string{"idea": "foo"})); holding.String() != "global total limit (3/3)" {
		t.Errorf("Holding = %q; the global level comes first", holding.String())
	}
	other.Release(job("y", nil))
	snapshot, _ = Read(shared, testStore())
	if holding, _ := snapshot.Holding("local", job("b", map[string]string{"idea": "foo"})); holding.String() != "basedir tag limit idea=foo (1/1)" {
		t.Errorf("Holding = %q; the basedir level comes before the project level", holding.String())
	}
	if holding, _ := snapshot.Holding("local", job("b", nil)); holding.String() != "project total limit (1/1)" {
		t.Errorf("Holding = %q", holding.String())
	}
	usages, err := Current(baseDir, []string{"p", "q"}, testStore())
	if err != nil || len(usages) != 3 {
		t.Fatalf("Current = %+v, %v; want global, basedir, and project p", usages, err)
	}
	if usages[0].Limits.Level != model.LimitLevelGlobal || usages[0].Running.Total != 2 || usages[1].Running.Total != 1 || usages[1].Running.Tags["idea"]["foo"] != 1 ||
		usages[2].Project != "p" || usages[2].Running.Total != 1 || usages[2].Limits.Total != 1 {
		t.Errorf("Current = %+v", usages)
	}
}

func TestAcquireIsAtomicAcrossGates(t *testing.T) {
	_, baseDir := setup(t)
	const limit, runs, jobsPerRun = 3, 6, 5
	shared := baseDirLimits(baseDir, limit, nil)
	var (
		mu      sync.Mutex
		running int
		most    int
		wg      sync.WaitGroup
	)
	for r := range runs {
		gate := openGate(t, shared, testRun(t, baseDir, "r"+string(rune('a'+r))))
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobsPerRun {
				spec := job("j"+string(rune('0'+j)), nil)
				for {
					index, err := gate.Acquire("local", []model.JobSpec{spec})
					if err != nil {
						t.Error(err)
						return
					}
					if index == 0 {
						break
					}
					time.Sleep(time.Millisecond)
				}
				mu.Lock()
				running++
				most = max(most, running)
				mu.Unlock()
				time.Sleep(2 * time.Millisecond)
				mu.Lock()
				running--
				mu.Unlock()
				gate.Release(spec)
			}
		}()
	}
	wg.Wait()
	if most > limit || most == 0 {
		t.Fatalf("at most %d jobs ran at once, want 1..%d", most, limit)
	}
	entries, err := recordOf(shared).entries()
	if err != nil || len(entries) != 0 {
		t.Fatalf("entries left = %v, %v", entries, err)
	}
}

func TestAcquirePrunesEndedEntries(t *testing.T) {
	_, baseDir := setup(t)
	shared := baseDirLimits(baseDir, 1, nil)
	crashed := testRun(t, baseDir, "crashed")
	openGate(t, shared, crashed).Acquire("slurm", []model.JobSpec{job("a", nil)})
	gate := openGate(t, shared, testRun(t, baseDir, "next"))
	gate.lastPrune = time.Now()
	if index, _ := gate.Acquire("local", []model.JobSpec{job("b", nil)}); index != -1 {
		t.Fatal("a running attempt of a stopped coordinator does not count")
	}
	// The attempt wrote a terminal status.
	attemptDir, err := state.AttemptJobDir(crashed.RunDir, job("a", nil))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(attemptDir, "status.json"), `{"phase":"finished","exit_code":0,"finished_at":"2026-01-01T00:00:00Z"}`)
	snapshot, err := Read(shared, testStore())
	if err != nil {
		t.Fatal(err)
	}
	if _, held := snapshot.Holding("local", job("b", nil)); held {
		t.Error("a view counts an attempt that ended")
	}
	gate.lastPrune = time.Time{}
	if index, err := gate.Acquire("local", []model.JobSpec{job("b", nil)}); err != nil || index != 0 {
		t.Fatalf("Acquire after the attempt ended = %d, %v", index, err)
	}
	entries, _ := recordOf(shared).entries()
	if len(entries) != 1 {
		t.Fatalf("entries = %v, want only the new one", entries)
	}
	// A run directory that is gone, or a run with a summary, ends its
	// entries too.
	for _, end := range []func(Run){
		func(run Run) { _ = os.RemoveAll(run.RunDir) },
		func(run Run) { writeFile(t, filepath.Join(run.RunDir, "summary.json"), "{}") },
	} {
		run := testRun(t, baseDir, "other")
		gate.ReleaseRun()
		openGate(t, shared, run).Acquire("local", []model.JobSpec{job("c", nil)})
		end(run)
		gate.lastPrune = time.Time{}
		if index, err := gate.Acquire("local", []model.JobSpec{job("d", nil)}); err != nil || index != 0 {
			t.Fatalf("Acquire after the run ended = %d, %v", index, err)
		}
	}
}

// TestPruneEndsAnotherHostsEntryOnlyByItsStatus checks that a missing run
// directory or a run summary ends only this host's entries, since another
// host may see that run at another path or not at all.
func TestPruneEndsAnotherHostsEntryOnlyByItsStatus(t *testing.T) {
	_, baseDir := setup(t)
	writeFile(t, filepath.Join(baseDir, "config.toml"), "[concurrency.basedir]\ntotal = 2\n")
	shared := baseDirLimits(baseDir, 2, nil)
	remote, mine := testRun(t, baseDir, "remote"), testRun(t, baseDir, "mine")
	remoteGate := openGate(t, shared, remote)
	remoteGate.host += "-other"
	remoteGate.Acquire("slurm", []model.JobSpec{job("a", nil)})
	openGate(t, shared, mine).Acquire("slurm", []model.JobSpec{job("b", nil)})
	for _, run := range []Run{remote, mine} {
		if err := os.RemoveAll(run.RunDir); err != nil {
			t.Fatal(err)
		}
	}
	gate := openGate(t, shared, testRun(t, baseDir, "next"))
	if index, err := gate.Acquire("local", []model.JobSpec{job("c", nil)}); err != nil || index != 0 {
		t.Fatalf("Acquire = %d, %v; this host's entry of a removed run should be pruned", index, err)
	}
	remoteName := entryName(remote.RunDir, "a", "a1")
	held := func(when string) {
		t.Helper()
		gate.lastPrune = time.Time{}
		if index, err := gate.Acquire("local", []model.JobSpec{job("d", nil)}); err != nil || index != -1 {
			t.Fatalf("%s: Acquire = %d, %v; another host's entry should stay counted", when, index, err)
		}
		if entries, _ := recordOf(shared).entries(); len(entries) != 2 || entries[remoteName].Host != remoteGate.host {
			t.Fatalf("%s: entries = %v, want another host's and the new one", when, entries)
		}
		snapshot, err := Read(shared, testStore())
		if err != nil {
			t.Fatal(err)
		}
		if holding, held := snapshot.Holding("local", job("d", nil)); !held || holding.String() != "basedir total limit (2/2)" {
			t.Errorf("%s: Holding = %v, %v", when, holding, held)
		}
		usages, err := Current(baseDir, nil, testStore())
		if err != nil || len(usages) != 1 || usages[0].Running.Total != 2 {
			t.Errorf("%s: Current = %+v, %v; want 2 running", when, usages, err)
		}
	}
	held("run directory missing")
	writeFile(t, filepath.Join(remote.RunDir, "summary.json"), "{}")
	held("run summarized")
	// The attempt's own terminal status ends it on any host.
	attemptDir, err := state.AttemptJobDir(remote.RunDir, job("a", nil))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(attemptDir, "status.json"), `{"phase":"finished","exit_code":0,"finished_at":"2026-01-01T00:00:00Z"}`)
	gate.lastPrune = time.Time{}
	if index, err := gate.Acquire("local", []model.JobSpec{job("d", nil)}); err != nil || index != 0 {
		t.Fatalf("Acquire after another host's attempt finished = %d, %v", index, err)
	}
}

func TestAcquireFailsOnUnreadableEntry(t *testing.T) {
	_, baseDir := setup(t)
	shared := baseDirLimits(baseDir, 5, nil)
	gate := openGate(t, shared, testRun(t, baseDir, "r1"))
	bad := filepath.Join(RecordDir(shared[0]), entryName("/x", "y", "z"))
	writeFile(t, bad, "{not json")
	if _, err := gate.Acquire("local", []model.JobSpec{job("a", nil)}); err == nil || !strings.Contains(err.Error(), bad) {
		t.Fatalf("Acquire error = %v, want one naming %s", err, bad)
	}
	if _, err := Read(shared, testStore()); err == nil {
		t.Fatal("Read of an unreadable entry succeeded")
	}
	// Files that are not entries are not counted.
	if err := os.Remove(bad); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(RecordDir(shared[0]), "notes.txt"), "x")
	if index, err := gate.Acquire("local", []model.JobSpec{job("a", nil)}); err != nil || index != 0 {
		t.Fatalf("Acquire = %d, %v", index, err)
	}
}

func TestReleaseRunFreesOnlyThatRun(t *testing.T) {
	_, baseDir := setup(t)
	shared := baseDirLimits(baseDir, 5, nil)
	stopped, other := testRun(t, baseDir, "stopped"), testRun(t, baseDir, "other")
	stoppedGate, otherGate := openGate(t, shared, stopped), openGate(t, shared, other)
	for _, id := range []string{"a", "b"} {
		stoppedGate.Acquire("slurm", []model.JobSpec{job(id, nil)})
	}
	otherGate.Acquire("slurm", []model.JobSpec{job("c", nil)})
	// unlock may name the run through another path to it.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(stopped.RunDir, link); err != nil {
		t.Fatal(err)
	}
	removed, err := ReleaseRun(shared, link)
	if err != nil || removed != 2 {
		t.Fatalf("ReleaseRun = %d, %v; want 2", removed, err)
	}
	entries, _ := recordOf(shared).entries()
	if len(entries) != 1 {
		t.Fatalf("entries = %v, want the other run's", entries)
	}
	if removed, err := ReleaseRun(baseDirLimits(filepath.Join(baseDir, "missing"), 1, nil), stopped.RunDir); err != nil || removed != 0 {
		t.Fatalf("ReleaseRun of a missing record = %d, %v", removed, err)
	}
	otherGate.ReleaseRun()
	entries, _ = recordOf(shared).entries()
	if len(entries) != 0 {
		t.Fatalf("entries after ReleaseRun = %v", entries)
	}
}

func TestOpenFailsWhenLocksAreNotEnforced(t *testing.T) {
	_, baseDir := setup(t)
	shared := baseDirLimits(baseDir, 1, nil)
	defer func(saved func(int, int) error) { flock = saved }(flock)
	for _, test := range []struct {
		flock func(int, int) error
		want  string
	}{
		{func(int, int) error { return nil }, "does not enforce flock locks"},
		{func(fd, how int) error {
			if how&syscall.LOCK_UN == 0 && how&syscall.LOCK_NB != 0 {
				return syscall.ENOLCK
			}
			return nil
		}, "no locks available"},
	} {
		flock = test.flock
		_, err := Open(shared, testRun(t, baseDir, "r"), testStore(), nil)
		if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), "cannot be enforced") {
			t.Errorf("Open error = %v, want %q", err, test.want)
		}
	}
	flock = syscall.Flock
	if _, err := Open(shared, testRun(t, baseDir, "r"), testStore(), nil); err != nil {
		t.Fatalf("Open = %v", err)
	}
	files, _ := os.ReadDir(RecordDir(shared[0]))
	if slices.ContainsFunc(files, func(file os.DirEntry) bool { return strings.HasPrefix(file.Name(), ".lock-probe-") }) {
		t.Error("the self-test left its probe file")
	}
}

func TestCurrentReportsErrorsPerLevel(t *testing.T) {
	configHome, baseDir := setup(t)
	if usages, err := Current(baseDir, []string{"p"}, testStore()); err != nil || len(usages) != 0 {
		t.Fatalf("Current without limits = %+v, %v", usages, err)
	}
	writeFile(t, filepath.Join(baseDir, "config.toml"), "[concurrency.basedir]\ntotal = 2\n")
	writeFile(t, filepath.Join(baseDir, "limits", entryName("/x", "y", "z")), "[")
	writeFile(t, filepath.Join(baseDir, "projects", "p", "config.toml"), "[concurrency.global]\ntotal = 2\n")
	usages, err := Current(baseDir, []string{"p"}, testStore())
	if err != nil || len(usages) != 2 {
		t.Fatalf("Current = %+v, %v", usages, err)
	}
	if usages[0].Err == nil || usages[0].Limits.Total != 2 || !strings.Contains(usages[0].Err.Error(), "unreadable") {
		t.Errorf("basedir = %+v; want the record's error", usages[0])
	}
	if usages[1].Project != "p" || usages[1].Err == nil || !strings.Contains(usages[1].Err.Error(), "belongs in the global config") {
		t.Errorf("project = %+v; want the project config's error", usages[1])
	}
	// An error in the global config shows on every level it may set.
	writeFile(t, filepath.Join(baseDir, "projects", "p", "config.toml"), "")
	writeFile(t, filepath.Join(configHome, "config.toml"), "[concurrency.global]\ntotal = 0\n")
	usages, err = Current(baseDir, []string{"p"}, testStore())
	if err != nil || len(usages) != 3 {
		t.Fatalf("Current = %+v, %v", usages, err)
	}
	for _, usage := range usages {
		if usage.Err == nil || !strings.Contains(usage.Err.Error(), errNotPositive.Error()) {
			t.Errorf("%s: error = %v, want the global config's", usage.Limits.Level, usage.Err)
		}
	}
}

// TestAcquireIsAtomicAcrossProcesses runs gates in separate processes,
// each logging when its jobs start and end, and checks that no more jobs
// overlapped than the limit allows.
func TestAcquireIsAtomicAcrossProcesses(t *testing.T) {
	if os.Getenv("LIMITS_TEST_HELPER") != "" {
		runHelperProcess(t)
		return
	}
	_, baseDir := setup(t)
	const limit, processes = 2, 4
	logPath := filepath.Join(t.TempDir(), "log")
	commands := make([]*exec.Cmd, 0, processes)
	for index := range processes {
		command := exec.Command(os.Args[0], "-test.run=^TestAcquireIsAtomicAcrossProcesses$", "-test.count=1")
		command.Env = append(os.Environ(), "LIMITS_TEST_HELPER=1", "LIMITS_TEST_BASEDIR="+baseDir, "LIMITS_TEST_LOG="+logPath,
			fmt.Sprintf("LIMITS_TEST_RUN=r%d", index), fmt.Sprintf("LIMITS_TEST_LIMIT=%d", limit))
		command.Stdout, command.Stderr = os.Stderr, os.Stderr
		if err := command.Start(); err != nil {
			t.Fatal(err)
		}
		commands = append(commands, command)
	}
	for _, command := range commands {
		if err := command.Wait(); err != nil {
			t.Fatalf("helper process: %v", err)
		}
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	type event struct {
		at    int64
		delta int
	}
	var events []event
	for _, line := range strings.Fields(string(data)) {
		kind, at, _ := strings.Cut(line, ":")
		nanos, err := strconv.ParseInt(at, 10, 64)
		if err != nil {
			t.Fatalf("log line %q: %v", line, err)
		}
		delta := 1
		if kind == "end" {
			delta = -1
		}
		events = append(events, event{nanos, delta})
	}
	if len(events) != processes*4*2 {
		t.Fatalf("logged %d events, want %d", len(events), processes*4*2)
	}
	// An end sorts before a start at the same instant.
	slices.SortFunc(events, func(a, b event) int {
		return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.delta, b.delta))
	})
	running, most := 0, 0
	for _, item := range events {
		running += item.delta
		most = max(most, running)
	}
	if most > limit {
		t.Fatalf("%d jobs overlapped, want at most %d", most, limit)
	}
}

func runHelperProcess(t *testing.T) {
	baseDir := os.Getenv("LIMITS_TEST_BASEDIR")
	limit, err := strconv.Atoi(os.Getenv("LIMITS_TEST_LIMIT"))
	if err != nil {
		t.Fatal(err)
	}
	shared := baseDirLimits(baseDir, limit, nil)
	gate := openGate(t, shared, testRun(t, baseDir, os.Getenv("LIMITS_TEST_RUN")))
	logFile, err := os.OpenFile(os.Getenv("LIMITS_TEST_LOG"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	for index := range 4 {
		spec := job(fmt.Sprintf("j%d", index), nil)
		for {
			got, err := gate.Acquire("local", []model.JobSpec{spec})
			if err != nil {
				t.Fatal(err)
			}
			if got == 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		fmt.Fprintf(logFile, "start:%d\n", time.Now().UnixNano())
		time.Sleep(10 * time.Millisecond)
		fmt.Fprintf(logFile, "end:%d\n", time.Now().UnixNano())
		gate.Release(spec)
	}
}
