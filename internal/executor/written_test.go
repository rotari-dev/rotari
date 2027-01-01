package executor

import (
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/written"
)

// runWatchedWrapper runs a status wrapper for command in work with the given
// watched directories, and returns the attempt's written.txt (or "" with
// ok false when there is none) and its status.json.
func runWatchedWrapper(t *testing.T, work string, command []string, timeout, watched string, signal func(*exec.Cmd)) (written string, ok bool, status string) {
	t.Helper()
	jobDir := filepath.Join(t.TempDir(), "job")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	var environment []string
	if watched != "" {
		environment = append(environment, WatchedDirsVariable+"="+watched)
	}
	wrapperPath := filepath.Join(jobDir, "local-wrapper.sh")
	if err := os.WriteFile(wrapperPath, []byte(StatusWrapperScript(command, jobDir, environment, work, Prestart{}, timeout)), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", wrapperPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if signal != nil {
		signal(cmd)
	}
	_ = cmd.Wait()
	data, err := os.ReadFile(filepath.Join(jobDir, state.WrittenFileName))
	statusData, _ := os.ReadFile(filepath.Join(jobDir, "status.json"))
	if _, markerErr := os.Stat(filepath.Join(jobDir, "written.marker")); markerErr == nil {
		t.Errorf("written.marker left behind")
	}
	return string(data), err == nil, string(statusData)
}

func writtenSetup(t *testing.T) (work, other string) {
	t.Helper()
	work = t.TempDir()
	other = t.TempDir()
	for _, dir := range []string{filepath.Join(work, "results"), filepath.Join(work, "data")} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	old := filepath.Join(work, "results", "old.json")
	if err := os.WriteFile(old, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	return work, other
}

func TestWrapperListsFilesChangedInWatchedDirectories(t *testing.T) {
	work, other := writtenSetup(t)
	script := `mkdir -p results/sub && echo a > results/summary_e72.json && echo b > results/sub/rows.json && echo c > data/unwatched.json && echo d > "$OTHER/x.txt"; exit 3`
	command := []string{"sh", "-c", "OTHER=" + ShellQuote(other) + "; " + script}
	written, ok, status := runWatchedWrapper(t, work, command, "", "results\n"+other+"\nmissing", nil)
	if !ok {
		t.Fatalf("no %s; status %s", state.WrittenFileName, status)
	}
	got := strings.Fields(written)
	want := map[string]bool{
		filepath.Join(work, "results", "summary_e72.json"): true,
		filepath.Join(work, "results", "sub", "rows.json"): true,
		filepath.Join(other, "x.txt"):                      true,
	}
	if len(got) != len(want) {
		t.Fatalf("written = %q, want %v", got, want)
	}
	for _, path := range got {
		if !want[path] {
			t.Errorf("written lists %s, which the job did not change in a watched directory", path)
		}
	}
	if !strings.Contains(status, `"exit_code":3`) {
		t.Errorf("status = %s, want the command's exit code", status)
	}
}

func TestWrapperWithoutWatchedDirectoriesRecordsNothing(t *testing.T) {
	work, _ := writtenSetup(t)
	if _, ok, _ := runWatchedWrapper(t, work, []string{"sh", "-c", "echo a > results/new.json"}, "", "", nil); ok {
		t.Fatalf("%s written without watched directories", state.WrittenFileName)
	}
}

func TestWrapperListsWrittenFilesWhenCancelledOrTimedOut(t *testing.T) {
	previous := timeoutGraceSeconds
	timeoutGraceSeconds = 1
	defer func() { timeoutGraceSeconds = previous }()
	for _, test := range []struct {
		name    string
		timeout string
		cancel  bool
		phase   string
	}{
		{name: "cancelled", cancel: true, phase: `"phase":"cancelled"`},
		{name: "timed out", timeout: "1s", phase: `"exit_code":124`},
	} {
		t.Run(test.name, func(t *testing.T) {
			work, _ := writtenSetup(t)
			partial := filepath.Join(work, "results", "partial.json")
			var signal func(*exec.Cmd)
			if test.cancel {
				signal = func(cmd *exec.Cmd) {
					// Stop the command only once it has written its file.
					deadline := time.Now().Add(20 * time.Second)
					for time.Now().Before(deadline) {
						if info, err := os.Stat(partial); err == nil && info.Size() > 0 {
							break
						}
						time.Sleep(10 * time.Millisecond)
					}
					_ = cmd.Process.Signal(syscall.SIGTERM)
				}
			}
			written, ok, status := runWatchedWrapper(t, work, []string{"sh", "-c", "echo a > results/partial.json; sleep 30"}, test.timeout, "results", signal)
			if !ok || strings.TrimSpace(written) != partial {
				t.Fatalf("written = %q (%v), want the file written before the stop; status %s", written, ok, status)
			}
			if !strings.Contains(status, test.phase) {
				t.Fatalf("status = %s, want %s", status, test.phase)
			}
		})
	}
}

func TestWrapperStopsListingAtTheLimit(t *testing.T) {
	work, _ := writtenSetup(t)
	command := []string{"sh", "-c", "i=0; while [ $i -le " + "10005" + " ]; do : > results/f$i; i=$((i+1)); done"}
	written, ok, _ := runWatchedWrapper(t, work, command, "", "results", nil)
	if lines := strings.Count(written, "\n"); !ok || lines != state.WrittenLimit+1 {
		t.Fatalf("written has %d lines, want %d (the limit and one more)", lines, state.WrittenLimit+1)
	}
}

// TestWrapperSearchesFindWhatThePatternsMatch runs the wrapper's output
// searches over files that each pattern matches or narrowly misses, and
// checks that the files found are exactly those that pathglob.Match takes,
// newer than the attempt's start, and that the command does not see the
// searches.
func TestWrapperSearchesFindWhatThePatternsMatch(t *testing.T) {
	work, _ := writtenSetup(t)
	jobDir := filepath.Join(t.TempDir(), "job")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	patterns := []string{
		"summary.csv", "results/*/x.csv", "results/[^o]*.json", "deep/**/y.txt", "r/{a,b}.txt",
		"$" + model.EnvJobDir + "/made.txt",
	}
	searches, err := written.OutputSearches(written.Declared{Required: patterns})
	if err != nil {
		t.Fatal(err)
	}
	files := []string{
		"summary.csv", "data/summary.csv", "results/a/x.csv", "results/a/b/x.csv", "results/x.csv",
		"results/new.json", "results/other.json", "deep/y.txt", "deep/c/d/y.txt", "deep/c/y.txt.bak",
		"r/a.txt", "r/c.txt",
	}
	script := `for f in ` + strings.Join(files, " ") + `; do mkdir -p "$(dirname "$f")"; echo > "$f"; done; echo > "$` + model.EnvJobDir + `/made.txt"; touch results/old.json; echo "searches=${` + OutputSearchesVariable + `:-}"`
	environment := []string{OutputSearchesVariable + "=" + searches, model.EnvJobDir + "=" + jobDir}
	wrapperPath := filepath.Join(jobDir, "local-wrapper.sh")
	if err := os.WriteFile(wrapperPath, []byte(StatusWrapperScript([]string{"sh", "-c", script}, jobDir, environment, work, Prestart{}, "")), 0o755); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command("/bin/sh", wrapperPath).CombinedOutput()
	if err != nil {
		t.Fatalf("wrapper: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "searches=\n") {
		t.Errorf("the command saw the searches: %q", output)
	}
	data, err := os.ReadFile(filepath.Join(jobDir, state.DeclaredWrittenFileName))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if !strings.HasPrefix(line, ">") {
			path := filepath.Clean(line)
			if relative, err := filepath.Rel(work, path); err == nil && !strings.HasPrefix(relative, "..") {
				path = relative
			} else if path == filepath.Join(jobDir, "made.txt") {
				path = "$JOB_DIR/made.txt"
			}
			found = append(found, path)
		}
	}
	sort.Strings(found)
	want := []string{"$JOB_DIR/made.txt", "deep/c/d/y.txt", "deep/y.txt", "r/a.txt", "results/a/x.csv", "results/new.json", "summary.csv"}
	if strings.Join(found, " ") != strings.Join(want, " ") {
		t.Fatalf("found %q, want %q\nlisting:\n%s", found, want, data)
	}
	if _, err := os.Stat(filepath.Join(jobDir, state.WrittenFileName)); err == nil {
		t.Errorf("%s written without watched directories", state.WrittenFileName)
	}
}
