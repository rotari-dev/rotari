package written

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// TestExpandDeclarationsUsesTheDocumentedVariables checks the one expansion
// every site uses: a job's --env and matrix variables, an array task's ID,
// and the job directory, joined literally; no other variable.
func TestExpandDeclarationsUsesTheDocumentedVariables(t *testing.T) {
	task := 3
	for _, test := range []struct {
		name     string
		job      model.JobSpec
		jobDir   string
		expected []string
		required []string
		err      string
	}{
		{name: "plain", job: model.JobSpec{ID: "j", Environment: []string{"OUT=results"}, ExpectWritten: []string{"$OUT/a.csv"}, RequireWritten: []string{"${OUT}/b.json"}},
			expected: []string{"results/a.csv"}, required: []string{"results/b.json"}},
		{name: "array task", job: model.JobSpec{ID: "j-3", ArrayTaskID: &task, RequireWritten: []string{"out/$ROTARI_ARRAY_TASK_ID.txt"}},
			required: []string{"out/3.txt"}},
		{name: "matrix member", job: model.JobSpec{ID: "m", Environment: model.MatrixEnvironment([]string{"A=1"}, []model.MatrixValue{{Name: "LR", Value: "0.1"}}), RequireWritten: []string{"runs/$LR/done"}},
			required: []string{"runs/0.1/done"}},
		{name: "env dot", job: model.JobSpec{ID: "j", Environment: []string{"OUT=."}, RequireWritten: []string{"$OUT/x.txt"}},
			required: []string{"x.txt"}},
		{name: "job directory with glob characters", job: model.JobSpec{ID: "j", RequireWritten: []string{"$ROTARI_JOB_DIR/out.txt"}}, jobDir: "/base/w[x/runs/r/j",
			required: []string{`/base/w\[x/runs/r/j/out.txt`}},
		{name: "job directory not known yet", job: model.JobSpec{ID: "j", RequireWritten: []string{"$ROTARI_JOB_DIR/out.txt"}},
			required: []string{"$ROTARI_JOB_DIR/out.txt"}},
		{name: "PWD", job: model.JobSpec{ID: "j", RequireWritten: []string{"$PWD/out.txt"}}, err: "uses $PWD"},
		{name: "run directory", job: model.JobSpec{ID: "j", ExpectWritten: []string{"${ROTARI_RUN_DIR}/x"}}, err: "uses $ROTARI_RUN_DIR"},
		{name: "unknown", job: model.JobSpec{ID: "j", Environment: []string{"OUT=o"}, RequireWritten: []string{"$OUT/$MISSING.txt"}}, err: "uses $MISSING"},
	} {
		t.Run(test.name, func(t *testing.T) {
			declared, err := ExpandDeclarations(test.job, test.jobDir)
			if test.err != "" {
				if err == nil || !strings.Contains(err.Error(), test.err) {
					t.Fatalf("error = %v, want %q", err, test.err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(declared.Expected, test.expected) || !reflect.DeepEqual(declared.Required, test.required) {
				t.Fatalf("ExpandDeclarations = %+v, %v; want %q, %q", declared, err, test.expected, test.required)
			}
		})
	}
}

// TestWatchDirectoriesUnescapeTheJobDirectory checks that a job directory
// with glob characters is watched as itself, and that a pattern in the
// working directory needs a covering watch.
func TestWatchDirectoriesUnescapeTheJobDirectory(t *testing.T) {
	declared, err := ExpandDeclarations(model.JobSpec{ID: "j", ExpectWritten: []string{"top.txt"}, RequireWritten: []string{"$ROTARI_JOB_DIR/*.txt", "out/x"}}, "/b/w[x/j")
	if err != nil {
		t.Fatal(err)
	}
	directories, undirected := declared.WatchDirectories()
	if !reflect.DeepEqual(directories, []string{"/b/w[x/j", "out"}) || !reflect.DeepEqual(undirected, []string{"top.txt"}) {
		t.Fatalf("WatchDirectories = %q, %q", directories, undirected)
	}
}

// TestJudgeMatchesAnEscapedJobDirectory checks that the recorded verdict
// finds a file in a job directory whose name has glob characters.
func TestJudgeMatchesAnEscapedJobDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "w[x")
	jobDir := filepath.Join(root, "job")
	attemptDir := filepath.Join(jobDir, "attempts", "a")
	if err := os.MkdirAll(attemptDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(attemptDir, state.WrittenFileName), []byte(filepath.Join(jobDir, "out.txt")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	job := model.JobSpec{ID: "job", RequireWritten: []string{"$ROTARI_JOB_DIR/out.txt", "$ROTARI_JOB_DIR/missing.txt"}}
	declared, err := ExpandDeclarations(job, jobDir)
	if err != nil {
		t.Fatal(err)
	}
	check := Judge(attemptDir, root, nil, job.RequireWritten, declared)
	if !reflect.DeepEqual(check.MissingRequired, []string{"$ROTARI_JOB_DIR/missing.txt"}) || check.Error != "" {
		t.Fatalf("Judge = %+v", check)
	}
}

// TestDeclaredCollisionsJoinTheWorkingDirectoryLiterally checks that a
// working directory with glob characters neither fails the check nor
// matches other paths, and that an expanded job directory is compared.
func TestDeclaredCollisionsJoinTheWorkingDirectoryLiterally(t *testing.T) {
	declarations := []DeclaredOutput{
		{Project: "p", JobID: "a", Pattern: "out/x.txt", WorkingDirectory: "/work/w[x"},
		{Project: "p", JobID: "b", Pattern: "/work/wx/out/x.txt"},
		{Project: "p", JobID: "c", Pattern: "out/x.txt", WorkingDirectory: "/work/w[x"},
	}
	warnings, err := DeclaredCollisions(declarations, t.TempDir(), time.Now())
	if err != nil {
		t.Fatalf("DeclaredCollisions: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], "jobs job a and job c") {
		t.Fatalf("warnings = %q, want only a and c", warnings)
	}
	jobs := []model.JobSpec{
		{ID: "a", RequireWritten: []string{"$ROTARI_JOB_DIR/../shared.txt"}},
		{ID: "b", RequireWritten: []string{"/runs/r/shared.txt"}},
	}
	declared := DeclarationsFromJobs(jobs, "p", nil, func(job model.JobSpec) string { return "/runs/r/" + job.ID })
	if warnings, err := DeclaredCollisions(declared, "", time.Now()); err != nil || len(warnings) != 1 {
		t.Fatalf("job directory collisions = %q, %v; want one", warnings, err)
	}
}
