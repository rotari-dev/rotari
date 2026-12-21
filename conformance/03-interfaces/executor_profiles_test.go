package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

const profileConfig = `[profiles.large-gpu]
executor = "slurm"
executor-option = ["--partition=a,b,c", "--exclude=gpu12"]

[profiles.cpu]
executor = "pbs"
`

const addDefaultsConfig = `
[add]
executor = "local"
executor-option = ["--configured"]
`

func writeProfileConfig(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// shownExecutor returns the executor and options show --json gives job.
func shownExecutor(t *testing.T, e *support.Env, project, job string) (string, []string) {
	t.Helper()
	var shown struct {
		Commands struct {
			Commands []struct {
				ID              string   `json:"id"`
				Executor        string   `json:"executor"`
				ExecutorOptions []string `json:"executor_options"`
			} `json:"commands"`
		} `json:"commands"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	for _, command := range shown.Commands.Commands {
		if command.ID == job {
			return command.Executor, append([]string{}, command.ExecutorOptions...)
		}
	}
	t.Fatalf("show --json lists no job %s", job)
	return "", nil
}

func assertShownExecutor(t *testing.T, e *support.Env, project, job, wantExecutor string, wantOptions ...string) {
	t.Helper()
	executor, options := shownExecutor(t, e, project, job)
	if wantOptions == nil {
		wantOptions = []string{}
	}
	if executor != wantExecutor || !reflect.DeepEqual(options, wantOptions) {
		t.Errorf("job %s has executor %q options %q, want %q %q", job, executor, options, wantExecutor, wantOptions)
	}
}

func TestAddProfileRecordsItsExecutorAndOptions(t *testing.T) {
	covers(t, "CLI-46")
	e := support.NewEnv(t)
	const project = "profiles"
	globalConfig := filepath.Join(e.Root, "config", "rotari", "config.toml")
	writeProfileConfig(t, globalConfig, profileConfig+addDefaultsConfig)
	add := func(env *support.Env, name string, args ...string) string {
		t.Helper()
		args = append([]string{"add", "-p", project, "--job-name", name}, args...)
		return support.AddedJobID(t, env.MustRotari(append(args, "--", "echo", name)...))
	}

	job := add(e, "plain")
	assertShownExecutor(t, e, project, job, "local", "--configured")
	job = add(e, "profile", "--profile", "large-gpu", "--executor-option=--time=1:00:00")
	assertShownExecutor(t, e, project, job, "slurm", "--partition=a,b,c", "--exclude=gpu12", "--time=1:00:00")
	// A dry run shows the executor and options it would record.
	preview := e.MustRotari("add", "-p", project, "--dry-run", "--profile", "large-gpu", "--executor-option=--time=1:00:00", "--", "true")
	if want := " executor=slurm executor_options=[--partition=a,b,c --exclude=gpu12 --time=1:00:00]"; !strings.Contains(preview.Stdout, want) {
		t.Errorf("add --dry-run = %q, want %q", preview.Stdout, want)
	}
	var previewJSON struct {
		DryRun          bool     `json:"dry_run"`
		Executor        string   `json:"executor"`
		ExecutorOptions []string `json:"executor_options"`
	}
	output := e.MustRotari("add", "-p", project, "--dry-run", "--json", "--profile", "large-gpu", "--", "true").Stdout
	if err := json.Unmarshal([]byte(output), &previewJSON); err != nil || !previewJSON.DryRun || previewJSON.Executor != "slurm" ||
		!reflect.DeepEqual(previewJSON.ExecutorOptions, []string{"--partition=a,b,c", "--exclude=gpu12"}) {
		t.Errorf("add --dry-run --json = %s (%v), want the profile's executor and options", output, err)
	}
	job = add(e.WithVar("ROTARI_EXECUTOR_OPTIONS", "--from-env"), "env-options", "--profile", "cpu")
	assertShownExecutor(t, e, project, job, "pbs", "--from-env")
	job = add(e.WithVar("ROTARI_ADD_PROFILE", "cpu").WithVar("ROTARI_EXECUTOR", "sge"), "env-profile")
	assertShownExecutor(t, e, project, job, "pbs")
	job = add(e.WithVar("ROTARI_EXECUTOR", "sge"), "flag-over-env", "--profile", "cpu")
	assertShownExecutor(t, e, project, job, "pbs")

	// A workspace config replaces the profile's options key by key, and its
	// [add] profile is a default the executor flag overrides.
	workspace := filepath.Join(e.Root, "workspace")
	writeProfileConfig(t, filepath.Join(workspace, ".rotari.toml"),
		"[profiles.large-gpu]\nexecutor-option = [\"--partition=d\"]\n\n[add]\nprofile = \"large-gpu\"\n")
	inWorkspace := e.In(workspace)
	job = add(inWorkspace, "configured")
	assertShownExecutor(t, e, project, job, "slurm", "--partition=d")
	job = add(inWorkspace, "configured-with-flag", "--executor-option=--mem=8G")
	assertShownExecutor(t, e, project, job, "slurm", "--partition=d", "--mem=8G")
	job = add(inWorkspace, "executor-flag", "--executor", "sge")
	assertShownExecutor(t, e, project, job, "sge", "--configured")
	job = add(inWorkspace.WithVar("ROTARI_EXECUTOR", "sge"), "executor-env")
	assertShownExecutor(t, e, project, job, "sge", "--configured")
	job = add(inWorkspace.WithVar("ROTARI_ADD_PROFILE", ""), "no-profile")
	assertShownExecutor(t, e, project, job, "local", "--configured")

	// The job records what the profile gave, not the profile's name.
	job = add(e, "recorded", "--profile", "large-gpu")
	writeProfileConfig(t, globalConfig, strings.Replace(profileConfig+addDefaultsConfig, "--exclude=gpu12", "--exclude=other", 1))
	assertShownExecutor(t, e, project, job, "slurm", "--partition=a,b,c", "--exclude=gpu12")
	queue, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(queue), "large-gpu") {
		t.Errorf("queue records the profile's name: %s", queue)
	}

	for _, test := range []struct {
		env  *support.Env
		args []string
		want []string
	}{
		{e, []string{"--profile", "large-gpu", "--executor", "local"}, []string{"--profile cannot be combined with --executor"}},
		{e, []string{"--profile", "gpu"}, []string{`unknown profile "gpu"; defined profiles: cpu, large-gpu`}},
		{e.WithVar("ROTARI_ADD_PROFILE", "gpu"), nil, []string{`unknown profile "gpu"`, "ROTARI_ADD_PROFILE"}},
		{e.WithVar("XDG_CONFIG_HOME", filepath.Join(e.Root, "none")), []string{"--profile", "large-gpu"}, []string{"no profiles are defined", "[profiles.large-gpu]"}},
	} {
		args := append([]string{"add", "-p", project, "--job-name", "rejected"}, test.args...)
		result := test.env.Rotari(append(args, "--", "true")...)
		if result.Code == 0 {
			t.Errorf("add %q succeeded", test.args)
		}
		for _, want := range test.want {
			if !strings.Contains(result.Stderr, want) {
				t.Errorf("add %q stderr %q does not contain %q", test.args, result.Stderr, want)
			}
		}
	}

	// A mistake in any profile is reported, naming its file and key.
	writeProfileConfig(t, filepath.Join(workspace, ".rotari.toml"), "[profiles.typo]\nexecutor = \"slurm\"\npartition = \"gpu\"\n")
	result := inWorkspace.Rotari("add", "-p", project, "--profile", "cpu", "--", "true")
	if result.Code == 0 || !strings.Contains(result.Stderr, "[profiles.typo] in workspace config "+filepath.Join(workspace, ".rotari.toml")) ||
		!strings.Contains(result.Stderr, `unknown key "partition"`) {
		t.Errorf("add with an invalid profile = %d, %q", result.Code, result.Stderr)
	}
}

func TestChangeProfileReplacesExecutorAndOptions(t *testing.T) {
	covers(t, "CLI-47")
	e := support.NewEnv(t)
	const project = "change-profiles"
	writeProfileConfig(t, filepath.Join(e.Root, "config", "rotari", "config.toml"), profileConfig)
	job := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "target",
		"-e", "local", "--executor-option=--old", "--", "true"))

	for _, conflict := range [][]string{{"--executor", "local"}, {"--executor-option=--x"}, {"--clear-executor-options"}} {
		args := append([]string{"change", "-p", project, "--job-name", "target", "--profile", "large-gpu"}, conflict...)
		result := e.Rotari(args...)
		if result.Code == 0 || !strings.Contains(result.Stderr, "--profile cannot be combined with "+strings.SplitN(conflict[0], "=", 2)[0]) {
			t.Errorf("change --profile %q = %d, %q", conflict, result.Code, result.Stderr)
		}
	}
	result := e.Rotari("change", "-p", project, "--job-name", "target", "--profile", "gpu")
	if result.Code == 0 || !strings.Contains(result.Stderr, "defined profiles: cpu, large-gpu") {
		t.Errorf("change --profile gpu = %d, %q", result.Code, result.Stderr)
	}
	assertShownExecutor(t, e, project, job, "local", "--old")

	e.MustRotari("change", "-p", project, "--job-name", "target", "--profile", "large-gpu")
	assertShownExecutor(t, e, project, job, "slurm", "--partition=a,b,c", "--exclude=gpu12")
	e.MustRotari("change", "-p", project, "--job-name", "target", "--profile", "cpu")
	assertShownExecutor(t, e, project, job, "pbs")
}

func TestChangeSetsOneExecutorOptionKeepingTheOthers(t *testing.T) {
	covers(t, "CLI-49")
	e := support.NewEnv(t)
	const project = "set-option"
	add := func(name, stage string, options ...string) string {
		args := append([]string{"add", "-p", project, "--job-name", name, "--stage", stage, "-e", "slurm"}, options...)
		return support.AddedJobID(t, e.MustRotari(append(args, "--", "echo", name)...))
	}
	inPlace := add("in-place", "train", "--executor-option=--mem=32G", "--executor-option=-p gpu --mem=32G --time=1:00:00")
	appended := add("appended", "train", "--executor-option=--mem-per-cpu=4G")
	quoted := add("quoted", "train", "--executor-option=--comment='two words' --mem=1G")
	own := add("own", "mixed", "--executor-option=--mem=8G")
	none := add("none", "mixed")
	bare := add("bare", "spaced", "--executor-option=--mem 32G")

	e.MustRotari("change", "-p", project, "--stage", "train", "--set-executor-option=--mem=56G", "--set-executor-option", "--exclude=gpu12")
	assertShownExecutor(t, e, project, inPlace, "slurm", "--mem=56G", "-p gpu --mem=56G --time=1:00:00", "--exclude=gpu12")
	assertShownExecutor(t, e, project, appended, "slurm", "--mem-per-cpu=4G", "--mem=56G", "--exclude=gpu12")
	assertShownExecutor(t, e, project, quoted, "slurm", "'--comment=two words' --mem=56G", "--exclude=gpu12")

	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{"a job without options of its own", []string{"--stage", "mixed", "--set-executor-option=--mem=56G"}, "job " + none + " has no executor options of its own"},
		{"a bare name", []string{"--stage", "spaced", "--set-executor-option=--mem=56G"}, `gives --mem without "="`},
		{"not one --NAME=VALUE word", []string{"--stage", "mixed", "--set-executor-option=-p long"}, "give one option as --NAME=VALUE"},
		{"one name twice", []string{"--stage", "mixed", "--set-executor-option=--mem=1G", "--set-executor-option=--mem=2G"}, "gives --mem more than once"},
		{"with --executor-option", []string{"--stage", "mixed", "--set-executor-option=--mem=1G", "--executor-option=--mem=1G"}, "--set-executor-option cannot be combined with --executor-option or --clear-executor-options"},
		{"with --clear-executor-options", []string{"--stage", "mixed", "--set-executor-option=--mem=1G", "--clear-executor-options"}, "--set-executor-option cannot be combined with --executor-option or --clear-executor-options"},
		{"with --profile", []string{"--stage", "mixed", "--set-executor-option=--mem=1G", "--profile", "cpu"}, "--profile cannot be combined with --set-executor-option"},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := e.Rotari(append([]string{"change", "-p", project}, test.args...)...)
			if result.Code == 0 || !strings.Contains(result.Stderr, test.want) {
				t.Fatalf("change %q = %d, stderr %q; want a failure saying %q", test.args, result.Code, result.Stderr, test.want)
			}
		})
	}
	assertShownExecutor(t, e, project, own, "slurm", "--mem=8G")
	assertShownExecutor(t, e, project, none, "slurm")
	assertShownExecutor(t, e, project, bare, "slurm", "--mem 32G")
}
