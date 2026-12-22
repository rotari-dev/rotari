package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/textwidth"
)

func TestTextTableAlignsColoredAndRightAlignedCells(t *testing.T) {
	oldCheck := terminalCheck
	terminalCheck = func(*os.File) bool { return false }
	defer func() { terminalCheck = oldCheck }()

	table := textTable{
		columns: []tableColumn{{header: "STATE"}, {header: "N", alignRight: true}, {header: "NAME"}},
		rows:    [][]string{{"success", "7", "a"}, {"failed", "12", "long-name"}},
	}
	var output bytes.Buffer
	table.write(&output)
	want := "STATE     N  NAME\nsuccess   7  a\nfailed   12  long-name\n"
	if output.String() != want {
		t.Fatalf("table =\n%s\nwant\n%s", output.String(), want)
	}

	// Escape codes do not count toward a column's width.
	terminalCheck = func(*os.File) bool { return true }
	table.columns[0].color = func(_ int, value string) string { return colorJobsState(value) }
	output.Reset()
	table.write(&output)
	want = ansiCyan + "STATE     N  NAME" + ansiReset + "\n" +
		ansiGreen + "success" + ansiReset + "   7  a\n" +
		ansiRed + "failed" + ansiReset + "   12  long-name\n"
	if output.String() != want {
		t.Fatalf("colored table = %q, want %q", output.String(), want)
	}
}

// fitTestTable is a run table with every way of shrinking: a 7-column ID,
// a 30-column name, a 23-column finish time, 10-column hosts that one row
// lacks, and a 40-column command.
func fitTestTable(width int, wide bool) textTable {
	return textTable{wide: wide, width: width, rowNoun: "listed jobs", columns: []tableColumn{
		{header: "JOB ID"},
		{header: "NAME", shrink: shrinkName},
		{header: "FINISHED", shrink: shrinkFinished},
		{header: "HOSTS", fold: "Hosts", shrink: shrinkHosts},
		{header: "COMMAND", shrink: shrinkCommand},
	}, rows: [][]string{
		{"job-one", strings.Repeat("n", 30), "2026-12-22 09:00:00 UTC", "node-01234", strings.Repeat("c", 40)},
		{"job-two", "short", "2026-12-21 23:00:00 UTC", "-", "true"},
	}}
}

func TestTextTableFitsTheTerminalInTheDecidedOrder(t *testing.T) {
	oldCheck, oldClock := terminalCheck, tableClock
	terminalCheck = func(*os.File) bool { return false }
	tableClock = func() time.Time { return time.Date(2026, 12, 22, 12, 0, 0, 0, time.Local) }
	t.Cleanup(func() { terminalCheck, tableClock = oldCheck, oldClock })
	today := tableClock().Format(time.DateOnly)
	fitTable := func(width int) textTable {
		table := fitTestTable(width, false)
		for _, row := range table.rows {
			// The times are in the local zone, as the tables print them.
			if row[2] == "2026-12-22 09:00:00 UTC" {
				row[2] = today + " 09:00:00 UTC"
			}
		}
		return table
	}

	// The full table: 7+30+23+10+40 plus 4 gaps of 2 is 118 columns.
	var full bytes.Buffer
	fitTable(0).write(&full)
	for _, test := range []struct {
		width int
		want  string
	}{
		{width: 118, want: full.String()},
		// COMMAND alone gives up the 18 columns.
		{width: 100, want: "JOB ID   NAME                            FINISHED                 HOSTS       COMMAND\n" +
			"job-one  nnnnnnnnnnnnnnnnnnnnnnnnnnnnnn  " + today + " 09:00:00 UTC  node-01234  ccccccccccccccccccccc…\n" +
			"job-two  short                           2026-12-21 23:00:00 UTC  -           true\n"},
		// COMMAND at its narrowest is not enough, so FINISHED is shortened,
		// and COMMAND gives up only what is still needed.
		{width: 80, want: "JOB ID   NAME                            FINISHED    HOSTS       COMMAND\n" +
			"job-one  nnnnnnnnnnnnnnnnnnnnnnnnnnnnnn  09:00:00    node-01234  cccccccccccccc…\n" +
			"job-two  short                           2026-12-21  -           true\n"},
		// Then HOSTS, which one job lacks, is folded.
		{width: 70, want: "Hosts: node-01234 (all listed jobs with hosts)\n" +
			"JOB ID   NAME                            FINISHED    COMMAND\n" +
			"job-one  nnnnnnnnnnnnnnnnnnnnnnnnnnnnnn  09:00:00    cccccccccccccccc…\n" +
			"job-two  short                           2026-12-21  true\n"},
		// Last, NAME is truncated, after COMMAND reached its narrowest.
		{width: 55, want: "Hosts: node-01234 (all listed jobs with hosts)\n" +
			"JOB ID   NAME                  FINISHED    COMMAND\n" +
			"job-one  nnnnnnnnnnnnnnnnnnn…  09:00:00    ccccccccccc…\n" +
			"job-two  short                 2026-12-21  true\n"},
		// ID columns are never cut, so a table can stay wider than a very
		// narrow terminal.
		{width: 20, want: "Hosts: node-01234 (all listed jobs with hosts)\n" +
			"JOB ID   NAME          FINISHED    COMMAND\n" +
			"job-one  nnnnnnnnnnn…  09:00:00    ccccccccccc…\n" +
			"job-two  short         2026-12-21  true\n"},
	} {
		var output bytes.Buffer
		fitTable(test.width).write(&output)
		if output.String() != test.want {
			t.Errorf("width %d: table =\n%s\nwant\n%s", test.width, output.String(), test.want)
		}
		if test.width >= 55 {
			for _, line := range strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n") {
				if strings.HasPrefix(line, "Hosts:") {
					continue
				}
				if textwidth.Width(line) > test.width {
					t.Errorf("width %d: line is %d columns: %q", test.width, textwidth.Width(line), line)
				}
			}
		}
	}

	// --wide, and a table not fitted to a terminal, keep everything.
	for _, table := range []textTable{fitTestTable(20, true), fitTestTable(0, false)} {
		var output bytes.Buffer
		table.write(&output)
		if !strings.Contains(output.String(), strings.Repeat("c", 40)) || strings.Contains(output.String(), "…") || !strings.Contains(output.String(), "2026-12-21 23:00:00 UTC") {
			t.Errorf("wide %v width %d: table was shrunk:\n%s", table.wide, table.width, output.String())
		}
	}
}

func TestTextTableFoldsHostsOnlyWhenJobsShareThem(t *testing.T) {
	oldCheck := terminalCheck
	terminalCheck = func(*os.File) bool { return false }
	t.Cleanup(func() { terminalCheck = oldCheck })
	for _, test := range []struct {
		name   string
		hosts  []string
		folded string
	}{
		{name: "none", hosts: []string{"-", "-"}, folded: ""},
		{name: "every job on one host", hosts: []string{"a", "a"}, folded: "Hosts: a (all listed jobs)\n"},
		{name: "different hosts", hosts: []string{"a", "b"}},
	} {
		table := textTable{width: 1, rowNoun: "listed jobs", columns: []tableColumn{{header: "ID"}, {header: "HOSTS", shrink: shrinkHosts}}}
		for index, hosts := range test.hosts {
			table.rows = append(table.rows, []string{fmt.Sprintf("job-%d", index), hosts})
		}
		var output bytes.Buffer
		table.write(&output)
		hasColumn := strings.Contains(output.String(), "HOSTS")
		if test.name == "different hosts" {
			if !hasColumn {
				t.Errorf("%s: hosts were folded:\n%s", test.name, output.String())
			}
			continue
		}
		if hasColumn || !strings.HasPrefix(output.String(), test.folded+"ID") {
			t.Errorf("%s: table =\n%s\nwant hosts folded as %q", test.name, output.String(), test.folded)
		}
	}
}

func TestTextTableCountsWideCharactersAsTwoColumns(t *testing.T) {
	oldCheck := terminalCheck
	terminalCheck = func(*os.File) bool { return false }
	t.Cleanup(func() { terminalCheck = oldCheck })
	table := textTable{width: 30, columns: []tableColumn{{header: "ID"}, {header: "NAME", shrink: shrinkName}, {header: "STATE"}}, rows: [][]string{
		{"j1", "日本語のジョブの名前", "success"},
		{"j2", "ascii", "failed"},
	}}
	var output bytes.Buffer
	table.write(&output)
	// The name is 20 columns wide; the table is 2+2+20+2+7 = 33, so the name
	// gives up 3 columns: eight characters (16 columns) and "…".
	want := "ID  NAME               STATE\n" +
		"j1  日本語のジョブの…  success\n" +
		"j2  ascii              failed\n"
	if output.String() != want {
		t.Fatalf("table =\n%s\nwant\n%s", output.String(), want)
	}
	for _, line := range strings.Split(strings.TrimSuffix(output.String(), "\n"), "\n") {
		if textwidth.Width(line) > 30 {
			t.Errorf("line is %d columns: %q", textwidth.Width(line), line)
		}
	}
	for text, width := range map[string]int{"abc": 3, "日本": 4, "ｶﾞ": 2, "ＡＢ": 4, "e\u0301": 1, "…": 1, "🙂": 2} {
		if got := textwidth.Width(text); got != width {
			t.Errorf("textwidth.Width(%q) = %d, want %d", text, got, width)
		}
	}
	if got := textwidth.Truncate("sh -c echo abcdef...", 13); got != "sh -c echo a…" {
		t.Errorf("truncateToWidth = %q", got)
	}
	if got := textwidth.Truncate("sh -c echo ab...", 15); got != "sh -c echo ab…" {
		t.Errorf("truncateToWidth of a shortened command = %q", got)
	}
}

func TestTextTableShowsHomePathsFromTildeOnlyOnATerminal(t *testing.T) {
	oldCheck := terminalCheck
	terminalCheck = func(*os.File) bool { return false }
	t.Cleanup(func() { terminalCheck = oldCheck })
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, "state")
	for _, test := range []struct {
		width int
		want  string
	}{
		{width: 0, want: path},
		{width: 200, want: filepath.Join("~", "state")},
	} {
		table := textTable{width: test.width, columns: []tableColumn{{header: "BASEDIR", homePath: true}, {header: "PROJECT"}}, rows: [][]string{{path, "p"}, {"/elsewhere", "q"}}}
		var output bytes.Buffer
		table.write(&output)
		lines := strings.Split(output.String(), "\n")
		if !strings.HasPrefix(lines[1], test.want+" ") || !strings.HasPrefix(lines[2], "/elsewhere ") {
			t.Errorf("width %d: table =\n%s\nwant %s", test.width, output.String(), test.want)
		}
		if table.rows[0][0] != path {
			t.Errorf("write changed the table's rows: %q", table.rows[0][0])
		}
	}
}

func TestStdoutTableWidthNeedsATerminal(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	oldStdout := os.Stdout
	os.Stdout = writer
	t.Cleanup(func() { os.Stdout = oldStdout })
	t.Setenv("COLUMNS", "80")
	if width := stdoutTableWidth(); width != 0 {
		t.Fatalf("stdoutTableWidth() on a pipe = %d, want 0", width)
	}
	if width := terminalWidth(writer, "80"); width != 80 {
		t.Fatalf("terminalWidth() without a terminal size = %d, want COLUMNS 80", width)
	}
	if width := terminalWidth(writer, "x"); width != 0 {
		t.Fatalf("terminalWidth() with COLUMNS x = %d, want 0", width)
	}
}
