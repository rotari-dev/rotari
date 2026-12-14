package projectrun

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/run"
)

func TestPrepareOutputWatchesDerivesDirectoryAndAcceptsCoveringRootWatch(t *testing.T) {
	runDir := t.TempDir()
	job := model.JobSpec{ID: "job", WorkingDirectory: "/work", RequireWritten: []string{"results/*.csv"}}
	if err := prepareOutputWatches(runDir, &job, nil, run.EnvironmentNames{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(job.WatchedDirs, []string{"results"}) {
		t.Fatalf("derived watched directories = %q", job.WatchedDirs)
	}

	job = model.JobSpec{ID: "job", WorkingDirectory: "/work", RequireWritten: []string{"summary.csv"}}
	if err := prepareOutputWatches(runDir, &job, []string{"/work"}, run.EnvironmentNames{}); err != nil {
		t.Fatalf("absolute watch directory covering the working directory was refused: %v", err)
	}
	if !reflect.DeepEqual(job.WatchedDirs, []string{"/work"}) {
		t.Fatalf("root-pattern watched directories = %q", job.WatchedDirs)
	}
	if err := prepareOutputWatches(runDir, &job, nil, run.EnvironmentNames{}); err == nil {
		t.Fatal("root-level declaration without a covering watch directory succeeded")
	}
	if filepath.Clean(job.WatchedDirs[0]) != "/work" {
		t.Fatalf("job watch changed after the rejected preparation: %q", job.WatchedDirs)
	}
}
