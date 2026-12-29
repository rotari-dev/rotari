package probehosts

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// A file's schedules take their defaults, and Marshal writes them back in a
// layout that parses to the same schedules.
func TestParseAndMarshalSchedules(t *testing.T) {
	schedules, err := Parse([]byte(`
[[schedule]]
name = "gpu-nodes"
partition = "gpu,cpu"
exclude_hosts = ["gpu03"]
require_gpus = 2
require_cuda_init = true
require_readable = ["/shared"]
require_free = ["/tmp=10G"]
executor_options = ["--account=lab"]
interval = "1d"
pending_limit = "30m"
concurrency = 3

[[schedule]]
name = "cpu"
enabled = false
hosts = ["cpu01", "cpu02"] # the two old ones
`))
	if err != nil {
		t.Fatal(err)
	}
	want := Schedules{
		{Name: "gpu-nodes", Enabled: true, Executor: "slurm", Partition: "gpu,cpu", ExcludeHosts: []string{"gpu03"}, ExecutorOptions: []string{"--account=lab"},
			Checks: Checks{RequireGPUs: "2", RequireCUDAInit: true, RequireFree: []string{"/tmp=10G"}, RequireReadable: []string{"/shared"}}, Interval: 24 * time.Hour, PendingLimit: 30 * time.Minute, Concurrency: 3},
		{Name: "cpu", Enabled: false, Executor: "slurm", Hosts: []string{"cpu01", "cpu02"},
			Interval: DefaultInterval, PendingLimit: DefaultPendingLimit, Concurrency: DefaultConcurrency},
	}
	if !reflect.DeepEqual(schedules, want) {
		t.Fatalf("schedules = %+v, want %+v", schedules, want)
	}
	again, err := Parse(Marshal(schedules))
	if err != nil || !reflect.DeepEqual(again, want) {
		t.Errorf("Marshal does not parse back: %v\n%+v\n%s", err, again, Marshal(schedules))
	}
	if strings.Contains(string(Marshal(schedules)), "interval = \"6h\"") {
		t.Errorf("Marshal writes a default:\n%s", Marshal(schedules))
	}
	// The template schedules nothing, and neither its comments nor
	// Marshal's are a person's own; a comment someone added is.
	if empty, err := Parse(Template()); err != nil || len(empty) != 0 {
		t.Errorf("the template parses to %+v, %v; want no schedule", empty, err)
	}
	if OwnComments(Template(), nil) || OwnComments(Marshal(schedules), schedules) {
		t.Error("the template's or Marshal's comments count as a person's own")
	}
	withNote := strings.Replace(string(Marshal(schedules)), "name = \"cpu\"", "name = \"cpu\" # the two old ones", 1)
	if !OwnComments([]byte(withNote), schedules) || !OwnComments([]byte("# mine\n"+string(Template())), nil) {
		t.Error("a comment someone added does not count as their own")
	}
	if OwnComments([]byte(`[[schedule]]
name = "a#b"
partition = "p"
`), nil) {
		t.Error("a # inside a string is read as a comment")
	}
}

// What a round would refuse, a schedule refuses too, and so do an unknown
// key, a repeated name, PBS for now, and an interval a round cannot fit in.
func TestParseRefusesInvalidSchedules(t *testing.T) {
	for want, text := range map[string]string{
		"unknown key schedule.partitions":                "[[schedule]]\nname = \"a\"\npartitions = \"gpu\"\n",
		`invalid name ""`:                                "[[schedule]]\npartition = \"gpu\"\n",
		`invalid name "a b"`:                             "[[schedule]]\nname = \"a b\"\npartition = \"gpu\"\n",
		`schedule "a" is defined twice`:                  "[[schedule]]\nname = \"a\"\npartition = \"gpu\"\n[[schedule]]\nname = \"a\"\npartition = \"cpu\"\n",
		`invalid executor "nosuch"`:                      "[[schedule]]\nname = \"a\"\nexecutor = \"nosuch\"\nhosts = [\"n1\"]\n",
		"--partition is for slurm, not the pbs executor": "[[schedule]]\nname = \"a\"\nexecutor = \"pbs\"\npartition = \"gpu\"\n",
		"--pending-limit is not for the ssh executor":    "[[schedule]]\nname = \"a\"\nexecutor = \"ssh\"\nhosts = [\"n1\"]\npending_limit = \"5m\"\n",
		"give --hosts HOST,... or --partition":           "[[schedule]]\nname = \"a\"\n",
		"is set by probe-hosts itself":                   "[[schedule]]\nname = \"a\"\npartition = \"gpu\"\nexecutor_options = [\"--time=60\"]\n",
		"invalid --require-gpus":                         "[[schedule]]\nname = \"a\"\npartition = \"gpu\"\nrequire_gpus = 0\n",
		"invalid interval 5m: want at least 10m":         "[[schedule]]\nname = \"a\"\npartition = \"gpu\"\ninterval = \"5m\"\n",
		"interval 20m is shorter than a round":           "[[schedule]]\nname = \"a\"\npartition = \"gpu\"\ninterval = \"20m\"\npending_limit = \"30m\"\n",
		`invalid interval "soon"`:                        "[[schedule]]\nname = \"a\"\npartition = \"gpu\"\ninterval = \"soon\"\n",
	} {
		if _, err := Parse([]byte(text)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Parse(%q) = %v, want an error naming %q", text, err, want)
		}
	}
}

// The file is read only when no other user could have written it, and
// written private; the template never replaces a file.
func TestScheduleFileIsReadOnlyWhenOnlyTheUserCanWriteIt(t *testing.T) {
	dir := t.TempDir()
	if _, err := ReadFile(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a missing file = %v, want not exist", err)
	}
	if err := WriteTemplate(dir); err != nil {
		t.Fatal(err)
	}
	if err := WriteTemplate(dir); !errors.Is(err, ErrFileExists) {
		t.Errorf("a second template = %v, want ErrFileExists", err)
	}
	if info, err := os.Stat(Path(dir)); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("template mode = %v, %v; want 0600", info.Mode(), err)
	}
	schedules := Schedules{{Name: "a", Enabled: true, Executor: "slurm", Partition: "gpu", Interval: DefaultInterval, PendingLimit: DefaultPendingLimit, Concurrency: 1}}
	if err := Save(dir, schedules); err != nil {
		t.Fatal(err)
	}
	loaded, _, err := Load(dir)
	if err != nil || !reflect.DeepEqual(loaded, schedules) {
		t.Fatalf("Load = %+v, %v; want %+v", loaded, err, schedules)
	}
	if err := Save(dir, Schedules{{Name: "a"}}); err == nil {
		t.Error("Save wrote an invalid schedule")
	}
	if err := os.Chmod(Path(dir), 0o664); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFile(dir); err == nil || !strings.Contains(err.Error(), "can be written by other users") {
		t.Errorf("a group-writable file = %v, want refused", err)
	}
	// Saving keeps it private again.
	if err := Save(dir, schedules); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFile(dir); err != nil {
		t.Errorf("after Save: %v", err)
	}
	other := filepath.Join(t.TempDir(), "elsewhere.toml")
	if err := os.WriteFile(other, Template(), 0o600); err != nil {
		t.Fatal(err)
	}
	linked := t.TempDir()
	if err := os.Symlink(other, Path(linked)); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadFile(linked); err == nil || !strings.Contains(err.Error(), "symbolic link") {
		t.Errorf("a symbolic link = %v, want refused", err)
	}
}

// A schedule takes any probe-hosts executor: a queue for PBS, LSF, and Grid
// Engine, and no pending limit for ssh and local, which it writes back
// without one.
func TestSchedulesTakeEveryExecutor(t *testing.T) {
	schedules, err := Parse([]byte("[[schedule]]\nname = \"pbs\"\nexecutor = \"pbs\"\nqueue = \"gpu\"\n\n[[schedule]]\nname = \"ws\"\nexecutor = \"ssh\"\nhosts = [\"ws01\"]\n\n[[schedule]]\nname = \"here\"\nexecutor = \"local\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(schedules) != 3 || schedules[0].Queue != "gpu" || schedules[0].PendingLimit != DefaultPendingLimit || schedules[1].PendingLimit != 0 || schedules[2].PendingLimit != 0 {
		t.Fatalf("schedules = %+v", schedules)
	}
	if request := schedules[0].Request("/state"); request.Executor != "pbs" || request.Queue != "gpu" {
		t.Errorf("pbs request = %+v", request)
	}
	if spec := schedules[1].Spec(); spec.PendingLimit != "" || spec.Executor != "ssh" {
		t.Errorf("ssh spec = %+v, want no pending limit", spec)
	}
	if _, err := FromSpecs([]Spec{schedules[1].Spec(), schedules[2].Spec()}); err != nil {
		t.Errorf("ssh and local specs do not read back: %v", err)
	}
}

// What a save writes is read back the same for every executor, also those
// that take no pending limit.
func TestSavedSchedulesAreReadBack(t *testing.T) {
	for _, spec := range []Spec{
		{Name: "a", Executor: "local"},
		{Name: "a", Executor: "ssh", Hosts: []string{"n1"}, At: "02:00", Notify: "never"},
		{Name: "a", Executor: "slurm", Partition: "gpu", PendingLimit: "20m", Interval: "1d"},
	} {
		dir := t.TempDir()
		if err := SaveSpecs(dir, "", []Spec{spec}, false); err != nil {
			t.Fatal(err)
		}
		overview := Inspect(dir, time.Now())
		if overview.Problem != "" || len(overview.Schedules) != 1 {
			t.Errorf("%s: read back as %+v", spec.Executor, overview)
			continue
		}
		if got := overview.Schedules[0]; got.At != spec.At || got.Notify != spec.Notify || got.PendingLimit != spec.PendingLimit && spec.PendingLimit != "" {
			t.Errorf("%s: read back as %+v", spec.Executor, got.Spec)
		}
	}
}
