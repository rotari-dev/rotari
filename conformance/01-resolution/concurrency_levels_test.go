package resolution

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestConcurrencyLevelsAreReadOnlyFromTheFilesTheyBelongIn writes a
// [concurrency] table to one config file and checks that run, run
// --dry-run, and retry refuse a level that file may not set, a run limit set
// in both of its forms, and an invalid limit, naming the file and starting
// no run, and that they accept each level in the files it may be set in.
func TestConcurrencyLevelsAreReadOnlyFromTheFilesTheyBelongIn(t *testing.T) {
	covers(t, "RES-39")
	const (
		globalFile    = "config/rotari/config.toml"
		basedirFile   = "base/config.toml"
		projectFile   = "base/projects/p/config.toml"
		workspaceFile = "work/.rotari.toml"
		explicitFile  = "explicit.toml"
	)
	for _, test := range []struct {
		name    string
		file    string
		content string
		// want lists what the error says after the file's description,
		// such as "project config PATH: "; none means the runs start.
		want []string
	}{
		{
			name:    "basedir level in a project config",
			file:    projectFile,
			content: "[concurrency.basedir]\ntotal = 1\n",
			want:    []string{"project config {file}: [concurrency.basedir] belongs in the global or basedir config"},
		},
		{
			name:    "global level in a basedir config",
			file:    basedirFile,
			content: "[concurrency.global]\ntotal = 1\n",
			want:    []string{"basedir config {file}: [concurrency.global] belongs in the global config"},
		},
		{
			name:    "global level in a workspace config",
			file:    workspaceFile,
			content: "[concurrency.global]\ntotal = 1\n",
			want:    []string{"workspace config {file}: [concurrency.global] belongs in the global config"},
		},
		{
			name:    "project level in a --config file",
			file:    explicitFile,
			content: "[concurrency.project]\ntag.idea = 1\n",
			want:    []string{"--config file {file}: [concurrency.project] belongs in the global, basedir, or project config"},
		},
		{
			name:    "a run limit in both forms",
			file:    projectFile,
			content: "[concurrency.run]\ntotal = 1\n\n[run]\ntotal-concurrency = 2\n",
			want:    []string{"project config {file}: [concurrency.run] total and [run] total-concurrency both set the run's total limit"},
		},
		{
			name:    "a limit that is not positive",
			file:    basedirFile,
			content: "[concurrency.basedir]\ntotal = 0\n",
			want:    []string{"basedir config {file}: concurrency.basedir.total must be a positive integer, got 0"},
		},
		{
			name:    "an unknown key",
			file:    globalFile,
			content: "[concurrency.global]\ngpus = 1\n",
			want:    []string{"global config {file}: unknown key concurrency.global.gpus"},
		},
		{name: "every level in the global config", file: globalFile, content: "[concurrency.global]\ntotal = 9\n[concurrency.basedir]\ntotal = 9\n[concurrency.project]\ntotal = 9\n[concurrency.run]\ntotal = 9\n"},
		{name: "basedir and nearer levels in a basedir config", file: basedirFile, content: "[concurrency.basedir]\nlocal = 9\n[concurrency.project]\nbatch = 9\n[concurrency.run]\ntag.idea = 9\n"},
		{name: "project and run levels in a project config", file: projectFile, content: "[concurrency.project]\ntag.idea = 9\n[concurrency.run]\nslurm = 9\n"},
		{name: "the run level in a workspace config", file: workspaceFile, content: "[concurrency.run]\ntotal = 9\n"},
		{name: "the run level in a --config file", file: explicitFile, content: "[concurrency.run]\nlocal = 9\n"},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			work := filepath.Join(e.Root, "work")
			if err := os.MkdirAll(work, 0o755); err != nil {
				t.Fatal(err)
			}
			e.In(work).MustRotari("add", "-p", "p", "--", "false")
			e.In(work).Rotari("run", "-p", "p", "--quiet")
			runs := filepath.Join(e.Base, "projects", "p", "runs")
			before, err := os.ReadDir(runs)
			if err != nil || len(before) != 1 {
				t.Fatalf("the first run: %v, %v", before, err)
			}

			path := filepath.Join(e.Root, test.file)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(test.content), 0o600); err != nil {
				t.Fatal(err)
			}
			var extra []string
			if test.file == explicitFile {
				extra = []string{"--config", path}
			}
			for _, args := range [][]string{
				{"run", "-p", "p", "--dry-run"},
				{"run", "-p", "p", "--quiet"},
				{"retry", "-p", "p", "--quiet"},
			} {
				args = append(args, extra...)
				result := e.In(work).Rotari(args...)
				if len(test.want) == 0 {
					// The job fails; a refused run exits 1 too, so check
					// that nothing was said about the config.
					if strings.Contains(result.Stderr, "config") {
						t.Errorf("rotari %v refused the config: %s", args, result)
					}
					continue
				}
				if result.Code == 0 {
					t.Errorf("rotari %v accepted the config: %s", args, result)
				}
				for _, want := range test.want {
					if want = strings.ReplaceAll(want, "{file}", path); !strings.Contains(result.Stderr, want) {
						t.Errorf("rotari %v does not say %q: %s", args, want, result)
					}
				}
			}
			after, err := os.ReadDir(runs)
			if err != nil {
				t.Fatal(err)
			}
			if refused := len(test.want) > 0; refused != (len(after) == len(before)) {
				t.Errorf("%d runs after the commands, %d before; refused: %t", len(after), len(before), refused)
			}
		})
	}
}
