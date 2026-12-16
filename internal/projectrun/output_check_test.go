package projectrun

import (
	"reflect"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestPrepareOutputWatchesDerivesDirectoriesAndSearches(t *testing.T) {
	runDir := t.TempDir()
	job := model.JobSpec{ID: "job", WorkingDirectory: "/work", RequireWritten: []string{"results/*.csv"}}
	if err := prepareOutputWatches(runDir, &job, nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(job.WatchedDirs, []string{"results"}) {
		t.Fatalf("derived watched directories = %q", job.WatchedDirs)
	}
	if want := "0\nwork\nresults\n1\n1\n./*.csv\n*"; job.OutputSearches != want {
		t.Fatalf("searches = %q, want %q", job.OutputSearches, want)
	}

	// A pattern with no directory is searched in the working directory
	// alone, without a watched directory.
	job = model.JobSpec{ID: "job", WorkingDirectory: "/work", RequireWritten: []string{"summary.csv"}}
	if err := prepareOutputWatches(runDir, &job, nil); err != nil {
		t.Fatalf("root-level declaration without a watch directory: %v", err)
	}
	if len(job.WatchedDirs) != 0 || job.OutputSearches != "0\nwork\n.\n1\n1\n./summary.csv\n*" {
		t.Fatalf("root-level pattern: watched %q, searches %q", job.WatchedDirs, job.OutputSearches)
	}
	if err := prepareOutputWatches(runDir, &job, []string{"/work"}); err != nil || !reflect.DeepEqual(job.WatchedDirs, []string{"/work"}) {
		t.Fatalf("run watch directory: %v, watched %q", err, job.WatchedDirs)
	}

	job = model.JobSpec{ID: "job", RequireWritten: []string{"out/$ROTARI_JOB_DIR/x"}}
	if err := prepareOutputWatches(runDir, &job, nil); err == nil || !strings.Contains(err.Error(), "other than at its start") {
		t.Fatalf("$ROTARI_JOB_DIR inside a pattern: %v", err)
	}
}
