package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// fakeCondor is a one-host HTCondor in a directory of e: condor_submit runs
// the job's wrapper at once, unless the file "first" there says what happens
// to the first job instead: "evict" stops it and puts it back in the queue,
// "hold" holds it as HTCondor does when it cannot open the job's output, and
// "queue" leaves it waiting, "late" for longer than any pending limit. It returns the directory, whose log lists the
// commands that changed a job.
func fakeCondor(t *testing.T, e *support.Env, first string) string {
	t.Helper()
	dir := filepath.Join(e.Root, "condor")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	const common = `#!/bin/sh
dir=$(dirname "$0")
field() { sed -n "s/^$2 = //p" "$dir/$1.sub" | sed 's/$(DOLLAR)/$/g'; }
print() {
    printf '[{"ClusterId": %s, "ProcId": 0, "GlobalJobId": "me@login1#%s.0#1", "RotariAttemptID": %s, %s}]\n' "$1" "$1" "$(field "$1" MY.RotariAttemptID)" "$(cat "$dir/$1.ad")"
}
for arg; do case $arg in [0-9]*.0) id=${arg%.0} ;; esac; done
`
	for name, script := range map[string]string{
		"condor_submit": `for arg; do sub=$arg; done
id=$(($(cat "$dir/last" 2>/dev/null || echo 0) + 1))
echo "$id" > "$dir/last"
cp "$sub" "$dir/$id.sub"
: > "$dir/$id.queued"
what=run
[ "$id" != 1 ] || what=$(cat "$dir/first")
case $what in
queue | late) echo '"JobStatus": 1, "NumJobStarts": 0' > "$dir/$id.ad" ;;
hold) echo '"JobStatus": 5, "NumJobStarts": 0, "HoldReasonCode": 7, "HoldReason": "Failed to open output"' > "$dir/$id.ad" ;;
*)
    echo '"JobStatus": 2, "NumJobStarts": 1' > "$dir/$id.ad"
    (
        "$(field "$id" executable)" > "$(field "$id" output)" 2>&1 &
        pid=$!
        if [ "$what" = evict ]; then
            while [ ! -f "$dir/started" ]; do sleep 0.05; done
            kill -TERM "$pid"
            wait "$pid"
            echo '"JobStatus": 1, "NumJobStarts": 1' > "$dir/$id.ad"
        else
            wait "$pid"
            code=$?
            rm -f "$dir/$id.queued"
            echo "\"JobStatus\": 4, \"ExitBySignal\": false, \"ExitCode\": $code" > "$dir/$id.ad"
        fi
    ) < /dev/null > /dev/null 2>&1 &
    ;;
esac
echo "$id.0 - $id.0"`,
		"condor_q": `# "late" jobs were submitted long ago, so that the test need not wait out
# a pending limit.
if [ "$(cat "$dir/first")" = late ]; then
    job=$(dirname "$(field "$id" output)")/job.json
    [ ! -f "$job" ] || { sed 's/"submitted_at": "[^"]*"/"submitted_at": "2000-01-01T00:00:00Z"/' "$job" > "$job.tmp" && mv "$job.tmp" "$job"; }
fi
[ ! -f "$dir/$id.queued" ] || print "$id"`,
		"condor_history": `if [ -f "$dir/$id.queued" ]; then printf '[\n]\n'; else print "$id"; fi`,
		"condor_rm": `echo "$(basename "$0") $*" >> "$dir/log"
rm -f "$dir/$id.queued"
echo '"JobStatus": 3, "ExitCode": 0, "RemoveReason": "via condor_rm"' > "$dir/$id.ad"`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(common+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "first"), []byte(first), 0o600); err != nil {
		t.Fatal(err)
	}
	e.Setenv("PATH", dir+":/usr/bin:/bin")
	return dir
}

// HTCondor starts an evicted job again by itself. rotari removes it and fails
// the attempt, so that only its own retry runs the command again, as a new
// attempt; without one the job fails, saying why.
func TestCondorAttemptRunsOnce(t *testing.T) {
	covers(t, "RUN-58")
	for _, test := range []struct {
		name, first string
		retry       bool
		runs        int
		want        string
	}{
		{"evicted", "evict", false, 1, "HTCondor evicted the job after it started"},
		{"evicted and retried", "evict", true, 2, "HTCondor evicted the job after it started"},
		{"cannot start", "hold", false, 0, "HTCondor could not start the job and held it: Failed to open output"},
		{"ends by itself", "run", false, 1, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			e := support.NewEnv(t)
			dir := fakeCondor(t, e, test.first)
			// The first execution waits to be evicted; a later one ends.
			command := `echo run >> "$1/runs"; [ "$(cat "$1/first")" != evict ] || [ -f "$1/started" ] || { : > "$1/started"; sleep 60; }`
			e.MustRotari("add", "-p", "c", "-e", "condor", "--executor-option", "request_cpus=1", "--", "sh", "-c", command, "job", dir)
			args := []string{"run", "-p", "c", "--quiet"}
			if test.retry {
				args = append(args, "--retry", "1")
			}
			result := e.Rotari(args...)
			if succeeds := test.want == "" || test.retry; (result.Code == 0) != succeeds {
				t.Fatalf("run: %s", result)
			}
			runs, _ := os.ReadFile(filepath.Join(dir, "runs"))
			if got := strings.Count(string(runs), "run\n"); got != test.runs {
				t.Errorf("the command ran %d times, want %d", got, test.runs)
			}
			statuses, err := filepath.Glob(filepath.Join(e.Base, "projects/c/runs/*/*/attempts/*/status.json"))
			if err != nil || len(statuses) == 0 {
				t.Fatalf("statuses = %q, %v", statuses, err)
			}
			var status struct {
				Phase, Error string
			}
			data, err := os.ReadFile(statuses[0])
			if err != nil || json.Unmarshal(data, &status) != nil || status.Phase != "finished" || !strings.HasPrefix(status.Error, test.want) || (status.Error == "") != (test.want == "") {
				t.Errorf("first attempt = %s, %v; want an error %q", data, err, test.want)
			}
			log, _ := os.ReadFile(filepath.Join(dir, "log"))
			if want := "condor_rm -name me@login1 1.0\n"; (string(log) == want) != (test.want != "") {
				t.Errorf("removals = %q", log)
			}
			if test.want != "" && !test.retry {
				if shown := e.MustRotari("show", "-p", "c", "--failed").Stdout; !strings.Contains(shown, test.want) {
					t.Errorf("show --failed lacks %q:\n%s", test.want, shown)
				}
			}
		})
	}
}

// Options that would take the job out of rotari's hands stop the run before
// anything is submitted, as do ones that are not submit commands.
func TestCondorRefusesOptionsItCannotHonor(t *testing.T) {
	covers(t, "RUN-58")
	e := support.NewEnv(t)
	dir := fakeCondor(t, e, "run")
	for project, option := range map[string]string{"retries": "max_retries=3", "output": "output=/tmp/x", "transfer": "should_transfer_files=YES", "flag": "-name other"} {
		e.MustRotari("add", "-p", project, "-e", "condor", "--", "true")
		if result := e.Rotari("run", "-p", project, "--condor-options="+option); result.Code == 0 || !strings.Contains(result.Stderr, "HTCondor option") {
			t.Errorf("%s: %s", option, result)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "last")); !os.IsNotExist(err) {
		t.Errorf("a job was submitted: %v", err)
	}
}

// A job cancelled while HTCondor has it queued is removed from the schedd it
// was submitted to and reads as cancelled.
func TestCondorCancelRemovesAQueuedJob(t *testing.T) {
	covers(t, "RUN-58")
	e := support.NewEnv(t)
	dir := fakeCondor(t, e, "queue")
	e.MustRotari("add", "-p", "c", "-e", "condor", "--", "true")
	e.MustRotari("run", "-p", "c", "--async", "--quiet")
	support.WaitUntil(t, 20*time.Second, func() (bool, string) {
		found, _ := filepath.Glob(filepath.Join(e.Base, "projects/c/runs/*/*/attempts/*/job.json"))
		return len(found) == 1, "the job was not submitted"
	})
	e.MustRotari("cancel", "-p", "c", "--wait")
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); string(log) != "condor_rm -name me@login1 1.0\n" {
		t.Errorf("removals = %q", log)
	}
	if shown := e.MustRotari("show", "-p", "c").Stdout; !strings.Contains(shown, "cancelled: 1") {
		t.Errorf("show lacks the cancelled job:\n%s", shown)
	}
}

// A pending limit removes a job HTCondor has not started in time.
func TestCondorPendingLimitRemovesAnIdleJob(t *testing.T) {
	covers(t, "RUN-55")
	e := support.NewEnv(t)
	dir := fakeCondor(t, e, "late")
	e.MustRotari("add", "-p", "c", "-e", "condor", "--pending-limit", "5m", "--", "true")
	if result := e.Rotari("run", "-p", "c", "--quiet"); result.Code == 0 {
		t.Fatalf("the run succeeded: %s", result)
	}
	if log, _ := os.ReadFile(filepath.Join(dir, "log")); string(log) != "condor_rm -name me@login1 1.0\n" {
		t.Errorf("removals = %q", log)
	}
	if shown := e.MustRotari("show", "-p", "c", "--failed").Stdout; !strings.Contains(shown, "did not start the job within its pending limit of 5m") {
		t.Errorf("show --failed lacks the pending limit:\n%s", shown)
	}
}
