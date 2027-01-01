package interfaces

import (
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

func TestShowLogOnly(t *testing.T) {
	covers(t, "CLI-68")
	e := support.NewEnv(t)
	const project = "logs"
	add := func(name string, args ...string) string {
		return support.AddedJobID(t, e.MustRotari(append([]string{"add", "-p", project, "--job-name", name}, args...)...))
	}
	merged := add("merged", "--", "sh", "-c", `printf '1%%\r2%%\n\377last'`)
	apart := add("apart", "--log-mode", "separate", "--", "sh", "-c", "echo out1; printf out2; echo err1 >&2; echo err2 >&2")
	empty := add("empty", "--", "true")
	retried := add("retried", "--retry", "1", "--", "sh", "-c", `echo "try $ROTARI_ATTEMPT_ID"; exit 3`)
	blocked := add("blocked", "--depends-on", "retried", "--", "echo", "never")
	array := add("array", "--array", "1-2", "--", "sh", "-c", "echo task $ROTARI_ARRAY_TASK_ID")
	e.MustRotari("add", "-p", project, "--job-name", "matrix", "--matrix", "V=a,b", "--", "sh", "-c", "echo $V")
	e.RotariRun("run", "-p", project, "--quiet")
	last := lastAttemptID(t, e, project, retried)
	first := strings.TrimSuffix(last, "-1") + "-0"

	check := func(want string, args ...string) {
		t.Helper()
		result := e.Rotari(append([]string{"show", "-p", project, "--log-only"}, args...)...)
		if result.Code != 0 || result.Stdout != want || result.Stderr != "" {
			t.Errorf("%v: exit %d\nstdout: %q\nwant:   %q\nstderr: %s", args, result.Code, result.Stdout, want, result.Stderr)
		}
	}
	checkAll := func() {
		t.Helper()
		check("1%\r2%\n\xfflast", "-j", merged)
		check("1%\r2%\n\xfflast", "--job-name", "merged")
		check("1%\r2%\n\xfflast", "merged")
		check("\xfflast", "-j", merged, "--tail", "1")
		check("out1\nout2\nerr1\nerr2\n", "-j", apart)
		check("out2\nerr2\n", "-j", apart, "--tail", "1")
		check("out1\nout2", "-j", apart, "--stream", "stdout")
		check("err2\n", "-j", apart, "--stream", "stderr", "--tail", "1")
		check("", "-j", empty)
		check("task 2\n", "-j", array+"-2")
		check("b\n", "--job-name", "matrix-Vb")
	}
	checkAll()
	check("try "+last+"\n", "-j", retried)
	check("try "+first+"\n", first)

	refuse := func(message string, args ...string) {
		t.Helper()
		result := e.Rotari(append([]string{"show", "-p", project, "--log-only"}, args...)...)
		if result.Code == 0 || result.Stdout != "" || !strings.Contains(result.Stderr, message) {
			t.Errorf("%v: exit %d, want an error with %q\nstdout: %q\nstderr: %s", args, result.Code, message, result.Stdout, result.Stderr)
		}
	}
	refuse("blocked by failed dependency", "-j", blocked)
	refuse("--log-mode separate", "-j", merged, "--stream", "stderr")
	refuse("--log-only requires --job-id")
	refuse("--log-only requires --job-id", "-r", "latest")
	refuse("--log-only requires --job-id", "-j", array)
	refuse("not found in run", "-r", "latest", "-j", "nosuchjob")
	for _, option := range []string{"--logs", "--failed-logs", "--no-logs", "--follow", "--json", "--report", "--artifacts", "--wide", "--queue"} {
		result := e.Rotari("show", "-p", project, "--log-only", "-j", merged, option)
		if result.Code == 0 || !strings.Contains(result.Stdout+result.Stderr, "--log-only cannot be combined") {
			t.Errorf("--log-only %s: exit %d\n%s%s", option, result.Code, result.Stdout, result.Stderr)
		}
	}

	// Queued again, the jobs still have the logs of the run, and a new one none.
	e.MustRotari("copy", "-p", project)
	queued := add("queued", "--", "true")
	checkAll()
	refuse("is queued and has no log yet", "-j", queued)
}

// A running job has the log so far, also once its run is interrupted: other
// views then put a notice before their output.
func TestShowLogOnlyOfAnUnfinishedJob(t *testing.T) {
	covers(t, "CLI-68")
	e := support.NewEnv(t)
	const project = "unfinished"
	// exec leaves no shell to report the killed sleep in the log.
	job := support.AddedJobID(t, e.MustRotari("add", "-p", project, "--", "sh", "-c", "echo early; exec sleep 300"))
	e.MustRotari("run", "-p", project, "--async")
	early := func() (bool, string) {
		result := e.Rotari("show", "-p", project, "-j", job, "--log-only")
		return result.Code == 0 && result.Stdout == "early\n", result.String()
	}
	support.WaitUntil(t, 30*time.Second, early)
	support.KillStrays(t, e.Root)
	support.WaitForInterrupted(t, e, project)
	if ok, output := early(); !ok {
		t.Errorf("the log of an interrupted run: %s", output)
	}
}
