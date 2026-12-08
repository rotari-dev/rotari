package lifecycle

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestArrayConcurrencyLimitsRunningTasks runs an eight-task array with a
// limit of two on the local executor, with room for six jobs. Each task
// marks itself running in a shared directory and records how many marks it
// sees, so no record may exceed the limit; and with the limit removed the
// tasks overlap more, which shows the limit, not the fixture, held them.
func TestArrayConcurrencyLimitsRunningTasks(t *testing.T) {
	covers(t, "RUN-20")
	e := support.NewEnv(t)
	running := filepath.Join(e.Root, "running")
	if err := os.MkdirAll(running, 0o755); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf(`mark=%[1]q/$ROTARI_ARRAY_TASK_ID; touch "$mark"; ls %[1]q | wc -l >> %[1]q.counts; sleep 0.4; ls %[1]q | wc -l >> %[1]q.counts; rm "$mark"`, running)
	if result := e.Rotari("add", "-p", "limited", "--array-concurrency", "2", "--", "true"); result.Code == 0 {
		t.Fatalf("--array-concurrency without --array was accepted: %s", result)
	}
	e.MustRotari("add", "-p", "limited", "--job-name", "shards", "--array", "0-7", "--array-concurrency", "2", "--", "sh", "-c", script)
	if shown := e.MustRotari("show", "-p", "limited", "--job-name", "shards[0]").Stdout; !strings.Contains(shown, "Array concurrency: 2 tasks at once") {
		t.Fatalf("show does not report the limit:\n%s", shown)
	}
	peak := func() int {
		t.Helper()
		data, err := os.ReadFile(running + ".counts")
		if err != nil {
			t.Fatal(err)
		}
		highest := 0
		for _, line := range strings.Fields(string(data)) {
			count, err := strconv.Atoi(line)
			if err != nil {
				t.Fatalf("count %q: %v", line, err)
			}
			highest = max(highest, count)
		}
		return highest
	}
	e.MustRotari("run", "-p", "limited", "--local-concurrency", "6", "--quiet")
	if got := peak(); got > 2 {
		t.Fatalf("%d tasks ran at once, want at most the limit 2", got)
	}

	if err := os.Remove(running + ".counts"); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("add", "-p", "unlimited", "--job-name", "shards", "--array", "0-7", "--", "sh", "-c", script)
	e.MustRotari("run", "-p", "unlimited", "--local-concurrency", "6", "--quiet")
	if got := peak(); got <= 2 {
		t.Fatalf("without the limit at most %d tasks overlapped; the fixture cannot show the limit", got)
	}
}
