package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestNotificationCommandRunsWhenARunEnds covers the command channel: the
// run's coordinator runs it once when the run ends, in the directory run
// was started in, with the batch on stdin and the run, including its
// absolute basedir and project name, in its environment;
// its failure or time-out is logged in the run's notify-command.log and
// leaves the run's result alone; and
// its filters decide which runs call it.
func TestNotificationCommandRunsWhenARunEnds(t *testing.T) {
	covers(t, "NOT-8")
	for _, test := range []struct {
		name     string
		script   string // after recording its call
		extra    string // more [command] settings
		calls    int
		logWants string
	}{
		{name: "runs once", calls: 1, logWants: "exited 0"},
		{name: "failure is logged", script: "exit 3", calls: 1, logWants: "failed: exit status 3"},
		{name: "time-out is killed", script: "sleep 60", extra: "timeout = \"1s\"\n", calls: 1, logWants: "killed after its timeout of 1s"},
		{name: "filtered out", extra: "run_success = false\n", calls: 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			record := t.TempDir()
			script := `cat > "$RECORD/stdin.json"; env | grep '^ROTARI_' | grep -v '^ROTARI_[A-Z_]*_\(DIR\|HOME\|PATH\)=' > "$RECORD/env.txt"; pwd > "$RECORD/pwd.txt"; echo call >> "$RECORD/calls.txt"; ` + test.script
			settings := "[command]\nargv = [\"sh\", \"-c\", " + strconv.Quote("RECORD="+strconv.Quote(record)+"; "+script) + "]\n" + test.extra
			if err := os.MkdirAll(e.Base, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(e.Base, "notifications.toml"), []byte(settings), 0o600); err != nil {
				t.Fatal(err)
			}
			started := filepath.Join(e.Root, "experiments")
			if err := os.MkdirAll(started, 0o700); err != nil {
				t.Fatal(err)
			}
			e.MustRotari("add", "-p", "p1", "--job-name", "ok", "--", "true")
			// The coordinator inherits a stale ROTARI_BASEDIR and is given
			// the real one as a relative --basedir: the command gets the
			// real one, absolute.
			relativeBase, err := filepath.Rel(started, e.Base)
			if err != nil {
				t.Fatal(err)
			}
			begin := time.Now()
			run := e.In(started).WithVar("ROTARI_BASEDIR", filepath.Join(e.Root, "stale-basedir")).RotariRun("run", "--basedir", relativeBase, "-p", "p1", "--quiet")
			if run.Code != 0 {
				t.Fatalf("the run's result changed: %s", run)
			}
			if took := time.Since(begin); took > 30*time.Second {
				t.Fatalf("run took %s, so the command's time limit did not end it", took)
			}
			calls, _ := os.ReadFile(filepath.Join(record, "calls.txt"))
			if got := strings.Count(string(calls), "call"); got != test.calls {
				t.Fatalf("command ran %d times, want %d", got, test.calls)
			}
			if test.calls == 0 {
				return
			}
			summary := readSummary(t, e, "p1")
			logged, err := os.ReadFile(filepath.Join(e.Base, "projects", "p1", "runs", summary.RunID, "notify-command.log"))
			if err != nil || !strings.Contains(string(logged), test.logWants) {
				t.Errorf("notify-command.log = %q, %v; want %q", logged, err, test.logWants)
			}
			var batch struct {
				Events []struct {
					Event  string `json:"event"`
					Fields []struct {
						Name  string `json:"name"`
						Value any    `json:"value"`
					} `json:"fields"`
				} `json:"events"`
			}
			stdin, _ := os.ReadFile(filepath.Join(record, "stdin.json"))
			if err := json.Unmarshal(stdin, &batch); err != nil || len(batch.Events) != 1 || batch.Events[0].Event != "run.finished" {
				t.Fatalf("stdin = %s (%v), want one run.finished event", stdin, err)
			}
			runID := ""
			for _, field := range batch.Events[0].Fields {
				if field.Name == "run_id" {
					runID, _ = field.Value.(string)
				}
			}
			if runID != summary.RunID {
				t.Errorf("stdin run_id = %q, want %q: %s", runID, summary.RunID, stdin)
			}
			environment, _ := os.ReadFile(filepath.Join(record, "env.txt"))
			absoluteBase, _ := filepath.Abs(e.Base)
			for _, want := range []string{"ROTARI_BASEDIR=" + absoluteBase, "ROTARI_PROJECT_NAME=p1", "ROTARI_EVENT=run.finished", "ROTARI_PROJECT=p1", "ROTARI_RUN_ID=" + summary.RunID, "ROTARI_RUN_STATUS=finished", "ROTARI_EXIT_CODE=0"} {
				if !strings.Contains(string(environment), want+"\n") {
					t.Errorf("environment lacks %s:\n%s", want, environment)
				}
			}
			pwd, _ := os.ReadFile(filepath.Join(record, "pwd.txt"))
			want, _ := filepath.EvalSymlinks(started)
			if got, _ := filepath.EvalSymlinks(strings.TrimSpace(string(pwd))); got != want {
				t.Errorf("command ran in %q, want %q, where run was started", got, want)
			}
		})
	}
}
