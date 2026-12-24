package lifecycle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// fakeQueuedPBS is a PBS whose jobs never leave the queue: qstat shows each
// queued, and, so the test need not wait out a real pending limit, moves
// the submission time rotari recorded for it an hour back. qdel deletes it,
// which qstat then answers as OpenPBS does for a deleted job.
func fakeQueuedPBS(t *testing.T, e *support.Env) string {
	t.Helper()
	deleted := filepath.Join(e.Root, "qdel.log")
	for name, script := range map[string]string{
		"qsub": `for arg; do last=$arg; done
dirname "$last" > '` + e.Root + `/jobdir'
echo 123.server`,
		"qstat": `if [ -s '` + deleted + `' ]; then
  case "$1" in
  -xf) printf 'job_state = F\nsubstate = 91\n' ;;
  *) echo "qstat: Unknown Job Id $2" >&2; exit 153 ;;
  esac
  exit 0
fi
job=$(cat '` + e.Root + `/jobdir')/job.json
if [ -f "$job" ]; then
  sed 's/"submitted_at": "[^"]*"/"submitted_at": "2000-01-01T00:00:00Z"/' "$job" > "$job.tmp" && mv "$job.tmp" "$job"
fi
printf 'job_state = Q\ncomment = Not Running: Insufficient amount of resource\n'`,
		"qdel": `echo "$*" >> '` + deleted + `'`,
	} {
		if err := os.WriteFile(filepath.Join(e.Root, name), []byte("#!/bin/sh\n"+script+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	e.Setenv("PATH", e.Root+":/usr/bin:/bin")
	return deleted
}

// A job the scheduler has not started within its pending limit, counted
// from the submission rotari recorded, is cancelled by rotari and fails as
// not started, on no host; --failed selects it.
func TestPendingLimitCancelsAJobStillQueued(t *testing.T) {
	covers(t, "RUN-55")
	e := support.NewEnv(t)
	deleted := fakeQueuedPBS(t, e)
	added := e.MustRotari("add", "-p", "pl", "-e", "pbs", "--pending-limit", "5m", "--", "true").Stdout
	jobID := addedJobID(t, added)
	if shown := e.MustRotari("show", "-p", "pl", "-j", jobID).Stdout; !strings.Contains(shown, "Pending limit: 5m") {
		t.Errorf("show of the queue lacks the pending limit:\n%s", shown)
	}
	if run := e.Rotari("run", "-p", "pl", "--quiet"); run.Code == 0 {
		t.Fatalf("the run succeeded:\n%s%s", run.Stdout, run.Stderr)
	}
	if data, err := os.ReadFile(deleted); err != nil || strings.TrimSpace(string(data)) != "123.server" {
		t.Errorf("qdel ran with %q, %v; want the job's ID once", data, err)
	}
	failed := e.MustRotari("show", "-p", "pl", "--failed").Stdout
	if !strings.Contains(failed, "did not start the job within its pending limit of 5m; rotari cancelled it") || !strings.Contains(failed, "failed: 1") {
		t.Errorf("show --failed lacks the job failed by its pending limit:\n%s", failed)
	}
}

// addedJobID is the job ID add printed.
func addedJobID(t *testing.T, stdout string) string {
	t.Helper()
	_, rest, ok := strings.Cut(stdout, "job_id=")
	if !ok {
		t.Fatalf("add printed no job ID: %q", stdout)
	}
	return strings.Fields(rest)[0]
}

// A pending limit needs a queue: add refuses it unless the job has its own
// scheduler executor, change refuses to move such a job to local, and
// change edits the limit.
func TestPendingLimitNeedsASchedulerAndCanBeChanged(t *testing.T) {
	covers(t, "RUN-55")
	e := support.NewEnv(t)
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"-e", "local", "--pending-limit", "5m"}, "--pending-limit: a pending limit needs a scheduler executor"},
		{[]string{"-e", "ssh", "--executor-option", "host1", "--pending-limit", "5m"}, "the ssh executor starts a job at once"},
		{[]string{"--pending-limit", "5m"}, "a pending limit needs the job's own scheduler executor"},
		{[]string{"-e", "pbs", "--pending-limit", "30s"}, "invalid --pending-limit"},
		{[]string{"-e", "pbs", "--pending-limit", "31d"}, "invalid --pending-limit"},
	} {
		result := e.Rotari(append(append([]string{"add", "-p", "refused"}, test.args...), "--", "true")...)
		if result.Code == 0 || !strings.Contains(result.Stderr, test.want) {
			t.Errorf("add %q = %d %q, want a refusal naming %q", test.args, result.Code, result.Stderr, test.want)
		}
	}
	laterID := addedJobID(t, e.MustRotari("add", "-p", "later", "-e", "slurm", "--job-name", "job", "--pending-limit", "5m", "--", "true").Stdout)
	if result := e.Rotari("change", "-p", "later", "--job-name", "job", "-e", "local"); result.Code == 0 || !strings.Contains(result.Stderr, "the local executor starts a job at once") {
		t.Errorf("change -e local = %d %q, want a refusal", result.Code, result.Stderr)
	}
	e.MustRotari("change", "-p", "later", "--job-name", "job", "--pending-limit", "2h")
	if shown := e.MustRotari("show", "-p", "later", "-j", laterID).Stdout; !strings.Contains(shown, "Pending limit: 2h") {
		t.Errorf("show after change lacks the new limit:\n%s", shown)
	}
	e.MustRotari("change", "-p", "later", "--job-name", "job", "--clear-pending-limit")
	if shown := e.MustRotari("show", "-p", "later", "-j", laterID).Stdout; strings.Contains(shown, "Pending limit:") {
		t.Errorf("show after --clear-pending-limit still shows a limit:\n%s", shown)
	}
}
