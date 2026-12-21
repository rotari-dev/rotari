package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCoordinatorCrashReadsTheLatestSection(t *testing.T) {
	header := coordinatorLogHeader + "started 2026-12-21T00:00:00Z: PID 1 ===\n"
	for _, test := range []struct {
		name, log, want string
	}{
		{"no crash", header + "submit job=a\nsuccess job=a\n", ""},
		{"panic", header + "submit job=a\npanic: boom\n\ngoroutine 1 [running]:\nmain.main()\n", "panic: boom"},
		{"fatal error with signal line", header + "fatal error: fault\n[signal SIGBUS: bus error code=0x2 addr=0x0 pc=0x1]\n\ngoroutine 1 [running]:\n", "fatal error: fault [signal SIGBUS: bus error code=0x2 addr=0x0 pc=0x1]"},
		{"signal line after a blank line is not taken", header + "panic: boom\n\ngoroutine 1 [running]:\n[signal SIGSEGV: x]\n", "panic: boom"},
		{"fatal signal", header + "SIGABRT: abort\nPC=0x1 m=0 sigcode=0\n", "SIGABRT: abort"},
		{"job line naming a signal is not a crash", header + "fail job=a signal=SIGKILL: killed\nSIGnal: no\n", ""},
		{"crash of an earlier coordinator", header + "panic: old\n\n" + header + "submit job=a\n", ""},
		{"crash of the latest coordinator", header + "panic: old\n\n" + header + "panic: new\n", "panic: new"},
		{"control characters are removed", header + "panic: a\x1b[31mb\tc\n", "panic: a[31mb c"},
		{"long headline is cut", header + "panic: " + strings.Repeat("é", coordinatorCrashLimit) + "\n", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := coordinatorCrash(test.log)
			if test.name == "long headline is cut" {
				if len(got) > coordinatorCrashLimit+len("…") || !strings.HasPrefix(got, "panic: é") || !strings.HasSuffix(got, "…") || !strings.HasSuffix(strings.TrimSuffix(got, "…"), "é") {
					t.Fatalf("headline not cut at a rune boundary: %d bytes, %q", len(got), got[len(got)-8:])
				}
				return
			}
			if got != test.want {
				t.Fatalf("coordinatorCrash = %q, want %q", got, test.want)
			}
		})
	}
}

// The log holds the coordinator's job lines, which carry each job's command
// unquoted: a multi-line script puts its lines in the log as they are. Only
// a report shaped as the Go runtime writes it, the last in the section, is a
// crash (RUN-53).
func TestCoordinatorCrashIgnoresJobLinesShapedLikeACrash(t *testing.T) {
	header := coordinatorLogHeader + "started 2026-12-21T00:00:00Z: PID 1 ===\n"
	submit := func(job, script string) string {
		return "[2026-12-21T00:00:01Z] submit job=" + job + " pid=7 command=bash -c " + script + "\n"
	}
	forged := submit("a", "echo start\nfatal error: disk full\necho done") + submit("b", "true")
	for _, test := range []struct {
		name, log, want string
	}{
		{"script line followed by more of the log", header + forged, ""},
		{"script lines for each headline kind", header + submit("a", "x\npanic: no\nSIGTERM: no\ny") + submit("b", "true"), ""},
		{"script line, a blank line, and no goroutine header", header + submit("a", "x\npanic: no\n\ngoroutine 1 leaked\ngoroutine x [running]:") + submit("b", "true"), ""},
		{"script line at the section's end without a report", header + submit("a", "x\npanic: no\nexit"), ""},
		{"script line before a real crash", header + forged + "panic: real\n\ngoroutine 1 [running]:\nmain.main()\n", "panic: real"},
		{"script line after a real crash's headline", header + "panic: real\n\ngoroutine 1 [running]:\nmain.main()\n" + submit("c", "x\npanic: no\ny"), "panic: real"},
		{"report without a traceback (GOTRACEBACK=none)", header + forged + "panic: real\n", "panic: real"},
		{"signal report without a traceback", header + forged + "panic: runtime error: invalid memory address or nil pointer dereference\n[signal SIGSEGV: segmentation violation code=0x1 addr=0x0 pc=0x1]\n", "panic: runtime error: invalid memory address or nil pointer dereference [signal SIGSEGV: segmentation violation code=0x1 addr=0x0 pc=0x1]"},
		{"panic value continued on indented lines", header + "panic: line1\n\tpanic: line2\n\ngoroutine 1 [running]:\n", "panic: line1"},
		{"fatal error with a runtime stack", header + "fatal error: unexpected signal during runtime execution\n[signal SIGSEGV: segmentation violation code=0x1 addr=0x0 pc=0x1]\n\nruntime stack:\nruntime.throw()\n", "fatal error: unexpected signal during runtime execution [signal SIGSEGV: segmentation violation code=0x1 addr=0x0 pc=0x1]"},
		{"fatal signal with a goroutine 0 header", header + forged + "SIGQUIT: quit\nPC=0x402fee m=0 sigcode=0\n\ngoroutine 0 gp=0x528ba0 m=0 mp=0x5298a0 [idle]:\n", "SIGQUIT: quit"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := coordinatorCrash(test.log); got != test.want {
				t.Fatalf("coordinatorCrash = %q, want %q", got, test.want)
			}
		})
	}
}

func TestCoordinatorLogAppendsSections(t *testing.T) {
	runDir := t.TempDir()
	if crash, err := CoordinatorCrash(runDir); err != nil || crash != "" {
		t.Fatalf("a run without a log: %q, %v", crash, err)
	}
	for _, who := range []string{"first", "second"} {
		file, err := OpenCoordinatorLog(runDir, who, time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.WriteString("panic: " + who + "\n"); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(filepath.Join(runDir, CoordinatorLogFileName))
	if err != nil {
		t.Fatal(err)
	}
	want := "=== rotari coordinator started 2026-12-21T00:00:00Z: first ===\npanic: first\n=== rotari coordinator started 2026-12-21T00:00:00Z: second ===\npanic: second\n"
	if string(data) != want {
		t.Fatalf("log = %q, want %q", data, want)
	}
	if crash, err := CoordinatorCrash(runDir); err != nil || crash != "panic: second" {
		t.Fatalf("CoordinatorCrash = %q, %v", crash, err)
	}
}

func TestCoordinatorCrashReadsOnlyTheLogsEnd(t *testing.T) {
	runDir := t.TempDir()
	header := coordinatorLogHeader + "started x ===\n"
	log := header + strings.Repeat("submit job=a command=true\n", coordinatorCrashWindow/20) + "panic: late\n"
	if err := os.WriteFile(filepath.Join(runDir, CoordinatorLogFileName), []byte(log), 0o600); err != nil {
		t.Fatal(err)
	}
	if crash, err := CoordinatorCrash(runDir); err != nil || crash != "panic: late" {
		t.Fatalf("CoordinatorCrash past the window's start = %q, %v", crash, err)
	}
}

func TestCoordinatorCrashRefusesANonRegularLog(t *testing.T) {
	runDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(runDir, CoordinatorLogFileName), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := CoordinatorCrash(runDir); err == nil {
		t.Fatal("a directory named coordinator.log was read as a log")
	}
}
