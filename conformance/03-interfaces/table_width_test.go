package interfaces

import (
	"bytes"
	"errors"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/creack/pty"

	"github.com/rotari-dev/rotari/conformance/support"
)

// TestListTablesFitTheTerminal runs the list commands on a pseudo-terminal
// narrower than their tables, and the same commands with --wide or into a
// pipe, which keep the whole table.
func TestListTablesFitTheTerminal(t *testing.T) {
	covers(t, "CLI-59")
	const width = 90
	e := support.NewEnv(t)
	// The state directory is under the home directory, which projects shows
	// as ~.
	e.Setenv("HOME", e.Root)
	project := "fit"
	// The commands differ from their start, so neither show nor jobs folds
	// them.
	longCommand := "echo " + strings.Repeat("x", 70)
	for _, name := range []string{"first-job-with-a-rather-long-descriptive-name", "second-job-with-a-rather-long-descriptive-name"} {
		for _, target := range []string{project, "queued"} {
			e.MustRotari("add", "-p", target, "--job-name", name, "--", "sh", "-c", "echo "+name+"; "+longCommand)
		}
	}
	e.MustRotari("run", "-p", project, "--quiet")

	for _, test := range []struct {
		name   string
		args   []string
		header string
	}{
		{name: "show run", args: []string{"show", "-p", project}, header: "JOB ID"},
		{name: "show queue", args: []string{"show", "-p", "queued"}, header: "JOB ID"},
		{name: "jobs", args: []string{"jobs", "-p", project}, header: "STATE"},
	} {
		t.Run(test.name, func(t *testing.T) {
			fitted := runOnTerminalOfWidth(t, e.Command(test.args...), width)
			rows := tableLines(t, fitted, test.header)
			for _, line := range rows {
				if utf8.RuneCountInString(line) > width {
					t.Errorf("line is %d columns wide on a %d-column terminal: %q", utf8.RuneCountInString(line), width, line)
				}
			}
			if !strings.Contains(strings.Join(rows[1:], "\n"), "…") {
				t.Errorf("no cell was shortened with …:\n%s", fitted)
			}

			piped := e.MustRotari(test.args...).Stdout
			if lines := tableLines(t, piped, test.header); widest(lines) <= width || strings.Contains(piped, "…") {
				t.Errorf("piped table was fitted to a terminal (widest line %d):\n%s", widest(lines), piped)
			}
			wide := runOnTerminalOfWidth(t, e.Command(append(test.args, "--wide")...), width)
			if !strings.Contains(wide, longCommand) || strings.Contains(wide, "…") {
				t.Errorf("--wide on a terminal does not print whole commands:\n%s", wide)
			}
		})
	}

	t.Run("jobs --format", func(t *testing.T) {
		chosen := runOnTerminalOfWidth(t, e.Command("jobs", "-p", project, "--format", "%a %n %c %f"), 60)
		if strings.Contains(chosen, "…") || widest(tableLines(t, chosen, "ATTEMPT_ID")) <= 60 {
			t.Errorf("jobs --format was fitted to the terminal:\n%s", chosen)
		}
	})

	t.Run("projects", func(t *testing.T) {
		fitted := runOnTerminalOfWidth(t, e.Command("projects", "-b", e.Base), width)
		rows := tableLines(t, fitted, "BASEDIR")
		if len(rows) < 2 || !strings.HasPrefix(rows[1], filepath.Join("~", "base")+" ") {
			t.Errorf("projects on a terminal does not show the state directory under ~:\n%s", fitted)
		}
		piped := e.MustRotari("projects", "-b", e.Base).Stdout
		if rows := tableLines(t, piped, "BASEDIR"); len(rows) < 2 || !strings.HasPrefix(rows[1], e.Base+" ") {
			t.Errorf("piped projects does not print the whole state directory:\n%s", piped)
		}
	})
}

// TestShortenedCommandsKeepWholeCharacters checks the commands that show and
// jobs shorten even into a pipe: a command of East Asian wide characters is
// cut between characters, by the columns it takes.
func TestShortenedCommandsKeepWholeCharacters(t *testing.T) {
	covers(t, "CLI-59")
	e := support.NewEnv(t)
	project := "wide"
	e.MustRotari("add", "-p", project, "--", "sh", "-c", "echo "+strings.Repeat("長", 40))
	e.MustRotari("run", "-p", project, "--quiet")
	for _, args := range [][]string{{"show", "-p", project}, {"jobs", "-p", project}} {
		output := e.MustRotari(args...).Stdout
		if !utf8.ValidString(output) {
			t.Errorf("%v printed a cut character: %q", args, output)
		}
		if !strings.Contains(output, "長...") {
			t.Errorf("%v did not shorten the command after a whole character:\n%s", args, output)
		}
		for _, line := range strings.Split(output, "\n") {
			if strings.Contains(line, "長") && strings.Count(line, "長") > 30 {
				t.Errorf("%v kept %d wide characters, more columns than the command column: %q", args, strings.Count(line, "長"), line)
			}
		}
	}
}

// runOnTerminalOfWidth runs cmd with a pseudo-terminal of width columns as its
// stdin, stdout, and stderr, and returns what it printed without carriage
// returns.
func runOnTerminalOfWidth(t *testing.T, cmd *exec.Cmd, width uint16) string {
	t.Helper()
	master, slave, err := openTerminal()
	if err != nil {
		t.Skipf("pseudo-terminal unavailable: %v", err)
	}
	defer master.Close()
	if err := pty.Setsize(master, &pty.Winsize{Rows: 50, Cols: width}); err != nil {
		t.Fatalf("set terminal size: %v", err)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	if err := cmd.Start(); err != nil {
		slave.Close()
		t.Fatal(err)
	}
	slave.Close()
	var output bytes.Buffer
	copied := make(chan struct{})
	go func() {
		// Reading ends with an error (EIO on Linux) once rotari closes the terminal.
		_, _ = io.Copy(&output, master)
		close(copied)
	}()
	err = cmd.Wait()
	select {
	case <-copied:
	case <-time.After(10 * time.Second):
		t.Fatalf("rotari's terminal output did not end after it exited:\n%s", output.String())
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) || err != nil {
		t.Fatalf("rotari %v: %v\n%s", cmd.Args[1:], err, output.String())
	}
	return withoutEscapes(strings.ReplaceAll(output.String(), "\r", ""))
}

// tableLines returns the table that starts with a header line beginning with
// header, up to the next blank line, without color.
func tableLines(t *testing.T, output, header string) []string {
	t.Helper()
	var lines []string
	for line := range strings.SplitSeq(withoutEscapes(output), "\n") {
		if lines == nil && !strings.HasPrefix(line, header) {
			continue
		}
		if strings.TrimSpace(line) == "" {
			break
		}
		lines = append(lines, line)
	}
	if len(lines) < 2 {
		t.Fatalf("no table with header %q:\n%s", header, output)
	}
	return lines
}

func widest(lines []string) int {
	most := 0
	for _, line := range lines {
		most = max(most, utf8.RuneCountInString(line))
	}
	return most
}

// withoutEscapes removes ANSI color sequences.
func withoutEscapes(text string) string {
	var builder strings.Builder
	for index := 0; index < len(text); index++ {
		if text[index] == 0x1b && index+1 < len(text) && text[index+1] == '[' {
			index += 2
			for index < len(text) && (text[index] < '@' || text[index] > '~') {
				index++
			}
			continue
		}
		builder.WriteByte(text[index])
	}
	return builder.String()
}
