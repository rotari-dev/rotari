package interfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestChangeDoesNotApplyConfiguredMutationDefaults(t *testing.T) {
	covers(t, "CLI-37")
	e := support.NewEnv(t)
	const project = "change-config"
	e.MustRotari("add", "-p", project, "--job-name", "prep", "--", "true")
	target := support.AddedJobID(t, e.MustRotari("add", "-p", project,
		"--job-name", "target", "-e", "local", "--executor-option=--partition=cpu",
		"--working-directory=/original", "--env=ORIGINAL=kept", "--", "true"))

	configPath := filepath.Join(e.Root, "config", "rotari", "config.toml")
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "executor = \"slurm\"\n" +
		"executor-option = [\"--partition=gpu\"]\n" +
		"working-directory = \"/wrong\"\n" +
		"env = [\"FROM_CONFIG=bad\"]\n" +
		"depends-on = [\"prep\"]\n"
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	changeEnv := e.WithVar("ROTARI_CHANGE_EXECUTOR", "pbs")
	changeEnv.MustRotari("change", "-p", project, "--job-name", "target", "--env", "FROM_CLI=good")

	queueData, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "queue.json"))
	if err != nil {
		t.Fatal(err)
	}
	var queue struct {
		Commands []struct {
			ID               string   `json:"id"`
			Executor         string   `json:"executor"`
			ExecutorOptions  []string `json:"executor_options"`
			WorkingDirectory string   `json:"working_directory"`
			Environment      []string `json:"environment"`
			DependsOn        []string `json:"depends_on"`
		} `json:"commands"`
	}
	if err := json.Unmarshal(queueData, &queue); err != nil {
		t.Fatal(err)
	}
	for _, command := range queue.Commands {
		if command.ID != target {
			continue
		}
		if command.Executor != "local" || len(command.ExecutorOptions) != 1 || command.ExecutorOptions[0] != "--partition=cpu" {
			t.Errorf("configured executor changed job: executor=%q options=%v", command.Executor, command.ExecutorOptions)
		}
		if command.WorkingDirectory != "/original" {
			t.Errorf("configured working directory changed job to %q", command.WorkingDirectory)
		}
		if len(command.Environment) != 1 || command.Environment[0] != "FROM_CLI=good" {
			t.Errorf("configured environment changed job to %v", command.Environment)
		}
		if len(command.DependsOn) != 0 {
			t.Errorf("configured dependency changed job to %v", command.DependsOn)
		}
		return
	}
	t.Fatalf("changed job %s is missing from queue", target)
}

func TestChangeAcceptsMultipleExecutorOptions(t *testing.T) {
	covers(t, "CLI-47")
	e := support.NewEnv(t)
	const project = "change-executor-options"
	target := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "target",
		"--executor", "slurm", "--executor-option=--old", "--", "true"))

	e.MustRotari("change", "-p", project, "--job-name", "target",
		"--executor-option=--partition=a", "--executor-option=--exclude=gpu12")

	var shown struct {
		Commands struct {
			Commands []struct {
				ID              string   `json:"id"`
				ExecutorOptions []string `json:"executor_options"`
			} `json:"commands"`
		} `json:"commands"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, "--json").Stdout), &shown); err != nil {
		t.Fatal(err)
	}
	for _, command := range shown.Commands.Commands {
		if command.ID == target {
			if got, want := command.ExecutorOptions, []string{"--partition=a", "--exclude=gpu12"}; !reflect.DeepEqual(got, want) {
				t.Fatalf("executor options = %q, want %q", got, want)
			}
			return
		}
	}
	t.Fatalf("changed job %s is missing from show", target)
}
