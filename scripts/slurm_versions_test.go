package scripts_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// slurmVersionLabels returns the labels of scripts/slurm/versions in order.
func slurmVersionLabels(t *testing.T, path string) []string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
			continue
		}
		if len(fields) != 4 {
			t.Fatalf("want four columns in %s, got: %s", path, line)
		}
		labels = append(labels, fields[0])
	}
	return labels
}

// The workflow tests the labels it lists and image.sh pulls the ones the file
// lists; a version in only one of them would be untested or unpublished.
func TestSchedulerIntegrationTestsEverySlurmVersion(t *testing.T) {
	data, err := os.ReadFile("../.github/workflows/scheduler-integration.yml")
	if err != nil {
		t.Fatal(err)
	}
	var workflow struct {
		Jobs map[string]struct {
			Strategy struct {
				Matrix struct {
					Slurm []string
				}
			}
		}
	}
	if err := yaml.Unmarshal(data, &workflow); err != nil {
		t.Fatal(err)
	}
	got := workflow.Jobs["integration"].Strategy.Matrix.Slurm
	want := slurmVersionLabels(t, "slurm/versions")
	if len(want) == 0 || !reflect.DeepEqual(got, want) {
		t.Fatalf("scheduler-integration.yml tests Slurm %q, scripts/slurm/versions lists %q", got, want)
	}
}

// image.sh pulls a published version by its digest, builds one that is not
// published, and refuses a label or line it cannot use.
func TestSlurmImageScript(t *testing.T) {
	script, err := filepath.Abs("slurm/image.sh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	scriptCopy := filepath.Join(dir, "image.sh")
	data, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(scriptCopy, data, 0o755); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\necho \"docker $*\" >&2\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	writeVersions := func(content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "versions"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (string, string, error) {
		t.Helper()
		cmd := exec.Command(scriptCopy, args...)
		cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		var stdout, stderr strings.Builder
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		return stdout.String(), stderr.String(), err
	}

	writeVersions("# label tag base image\n" +
		"26.11 slurm-26-11-1-1 rockylinux/rockylinux:9 ghcr.io/example/slurm@sha256:abc\n" +
		"19.05 slurm-19-05-5-1 rockylinux/rockylinux:8 -\n")

	stdout, stderr, err := run()
	if err != nil || stdout != "ghcr.io/example/slurm@sha256:abc\n" || !strings.Contains(stderr, "docker pull ghcr.io/example/slurm@sha256:abc") {
		t.Fatalf("default label: err %v, stdout %q, stderr %q", err, stdout, stderr)
	}

	stdout, stderr, err = run("19.05")
	if err != nil || stdout != "rotari-slurm-test:19.05\n" ||
		!strings.Contains(stderr, "docker build --tag rotari-slurm-test:19.05 --build-arg SLURM_TAG=slurm-19-05-5-1 --build-arg BASE=rockylinux/rockylinux:8 "+dir) {
		t.Fatalf("unpublished label: err %v, stdout %q, stderr %q", err, stdout, stderr)
	}

	stdout, stderr, err = run("9.9")
	if err == nil || stdout != "" || !strings.Contains(stderr, "no Slurm version 9.9") {
		t.Fatalf("unknown label: err %v, stdout %q, stderr %q", err, stdout, stderr)
	}

	writeVersions("26.11 slurm-26-11-1-1 rockylinux/rockylinux:9\n")
	stdout, stderr, err = run()
	if err == nil || stdout != "" || !strings.Contains(stderr, "want four columns") {
		t.Fatalf("three columns: err %v, stdout %q, stderr %q", err, stdout, stderr)
	}
}
