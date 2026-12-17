package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"testing"
)

// profileTestConfig writes a global config and a cwd workspace config, and
// returns a basedir for the jobs.
func profileTestConfig(t *testing.T, workspace string) string {
	t.Helper()
	dir := workspaceCWD(t)
	global := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "rotari", "config.toml")
	if err := os.MkdirAll(filepath.Dir(global), 0o755); err != nil {
		t.Fatal(err)
	}
	profiles := "[profiles.large-gpu]\nexecutor = \"slurm\"\nexecutor-option = [\"--partition=a,b\", \"--exclude=gpu12\"]\n\n" +
		"[profiles.cpu]\nexecutor = \"pbs\"\n"
	if err := os.WriteFile(global, []byte(profiles), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".rotari.toml"), []byte(workspace), 0o644); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "state")
}

type profileAddCase struct {
	name        string
	env         map[string]string
	args        []string
	wantFailure bool
	executor    string
	options     []string
}

func runProfileAddCases(t *testing.T, workspace string, cases []profileAddCase) {
	baseDir := profileTestConfig(t, workspace)
	for index, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			for _, name := range []string{envAddProfile, envExecutor, envExecutorOpts} {
				t.Setenv(name, "")
				if value, ok := test.env[name]; ok {
					t.Setenv(name, value)
				} else if err := os.Unsetenv(name); err != nil {
					t.Fatal(err)
				}
			}
			jobName := "job-" + strconv.Itoa(index)
			args := append([]string{"add", "--basedir", baseDir, "--project-name", "demo", "--job-name", jobName, "--quiet"}, test.args...)
			code := run(append(args, "--", "echo", jobName))
			if test.wantFailure {
				if code == 0 {
					t.Fatalf("add %q succeeded, want an error", test.args)
				}
				return
			}
			if code != 0 {
				t.Fatalf("add %q = %d", test.args, code)
			}
			queue, err := loadQueue(filepath.Join(baseDir, "projects", "demo", "queue.json"))
			if err != nil {
				t.Fatal(err)
			}
			for _, command := range queue.Commands {
				if command.Name != jobName {
					continue
				}
				if command.Executor != test.executor || !reflect.DeepEqual(append([]string{}, command.ExecutorOptions...), test.options) {
					t.Fatalf("add %q recorded executor %q options %q, want %q %q", test.args, command.Executor, command.ExecutorOptions, test.executor, test.options)
				}
				return
			}
			t.Fatalf("add %q queued no job %s", test.args, jobName)
		})
	}
}

func TestAddProfileGivesItsExecutorAndOptions(t *testing.T) {
	// The workspace config replaces the global profile's options and keeps
	// its executor; the profile replaces the configured add defaults.
	workspace := "[profiles.large-gpu]\nexecutor-option = [\"--partition=c\"]\n\n" +
		"[add]\nexecutor = \"local\"\nexecutor-option = [\"--configured\"]\n"
	runProfileAddCases(t, workspace, []profileAddCase{
		{name: "without profile", executor: "local", options: []string{"--configured"}},
		{name: "merged profile", args: []string{"--profile", "large-gpu"}, executor: "slurm", options: []string{"--partition=c"}},
		{name: "profile without options", args: []string{"--profile", "cpu"}, executor: "pbs", options: []string{}},
		{name: "command-line options follow", args: []string{"--executor-option=--time=1", "--profile", "large-gpu", "--executor-option", "--mem=8G"},
			executor: "slurm", options: []string{"--partition=c", "--time=1", "--mem=8G"}},
		{name: "environment options follow", env: map[string]string{envExecutorOpts: "--from-env"}, args: []string{"--profile", "cpu", "--executor-option=--cli"},
			executor: "pbs", options: []string{"--from-env", "--cli"}},
		{name: "environment profile over environment executor", env: map[string]string{envAddProfile: "cpu", envExecutor: "sge"}, executor: "pbs", options: []string{}},
		{name: "profile flag over environment executor", env: map[string]string{envExecutor: "sge"}, args: []string{"--profile", "cpu"}, executor: "pbs", options: []string{}},
		{name: "profile and executor flags", args: []string{"--profile", "cpu", "-e", "local"}, wantFailure: true},
		{name: "unknown profile", args: []string{"--profile", "gpu"}, wantFailure: true},
	})
}

func TestAddConfiguredProfileIsADefault(t *testing.T) {
	workspace := "[add]\nprofile = \"large-gpu\"\nexecutor-option = [\"--configured\"]\n"
	runProfileAddCases(t, workspace, []profileAddCase{
		{name: "configured profile", executor: "slurm", options: []string{"--partition=a,b", "--exclude=gpu12"}},
		{name: "profile flag", args: []string{"--profile", "cpu"}, executor: "pbs", options: []string{}},
		{name: "executor flag", args: []string{"--executor", "sge"}, executor: "sge", options: []string{"--configured"}},
		{name: "environment executor", env: map[string]string{envExecutor: "sge"}, executor: "sge", options: []string{"--configured"}},
		{name: "empty profile flag", args: []string{"--profile="}, executor: "", options: []string{"--configured"}},
		{name: "empty environment profile", env: map[string]string{envAddProfile: ""}, executor: "", options: []string{"--configured"}},
	})
}

func TestAddProfileRejectsInvalidProfiles(t *testing.T) {
	workspace := "[profiles.typo]\nexecutor = \"slurm\"\npartition = \"gpu\"\n"
	runProfileAddCases(t, workspace, []profileAddCase{
		// Every profile is checked, not only the one used.
		{name: "unknown key elsewhere", args: []string{"--profile", "cpu"}, wantFailure: true},
		{name: "without profile", executor: "", options: []string{}},
	})
}

func TestChangeProfileReplacesExecutorAndOptions(t *testing.T) {
	baseDir := profileTestConfig(t, "")
	t.Setenv(envExecutor, "")
	t.Setenv(envExecutorOpts, "")
	common := []string{"--basedir", baseDir, "--project-name", "demo", "--quiet"}
	if code := run(append([]string{"add"}, append(common, "--executor", "local", "--executor-option=--old", "--", "true")...)); code != 0 {
		t.Fatalf("add = %d", code)
	}
	job := func() (string, []string) {
		t.Helper()
		queue, err := loadQueue(filepath.Join(baseDir, "projects", "demo", "queue.json"))
		if err != nil || len(queue.Commands) != 1 {
			t.Fatalf("queue = %#v, %v", queue, err)
		}
		return queue.Commands[0].Executor, queue.Commands[0].ExecutorOptions
	}
	for _, conflict := range [][]string{{"--executor", "local"}, {"--executor-option=--x"}, {"--clear-executor-options"}} {
		if code := run(append([]string{"change", "--all", "--profile", "large-gpu"}, append(common, conflict...)...)); code == 0 {
			t.Fatalf("change --profile %q succeeded", conflict)
		}
	}
	for _, name := range []string{"gpu", ""} {
		if code := run(append([]string{"change", "--all", "--profile", name}, common...)); code == 0 {
			t.Fatalf("change --profile %q succeeded", name)
		}
	}
	if executor, options := job(); executor != "local" || !reflect.DeepEqual(options, []string{"--old"}) {
		t.Fatalf("rejected changes changed the job: %q %q", executor, options)
	}
	if code := run(append([]string{"change", "--all", "--profile", "large-gpu"}, common...)); code != 0 {
		t.Fatalf("change --profile large-gpu = %d", code)
	}
	if executor, options := job(); executor != "slurm" || !reflect.DeepEqual(options, []string{"--partition=a,b", "--exclude=gpu12"}) {
		t.Fatalf("change --profile large-gpu recorded %q %q", executor, options)
	}
	if code := run(append([]string{"change", "--all", "--profile", "cpu"}, common...)); code != 0 {
		t.Fatalf("change --profile cpu = %d", code)
	}
	if executor, options := job(); executor != "pbs" || len(options) != 0 {
		t.Fatalf("change --profile cpu recorded %q %q", executor, options)
	}
}
