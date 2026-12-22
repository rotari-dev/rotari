package main

import (
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/textwidth"
)

// textTable is a table of the CLI's list views. Each column is as wide as its
// longest value, so long values keep the later columns aligned.
type textTable struct {
	columns []tableColumn
	rows    [][]string
	// wide prints every column in full, as --wide asks. Otherwise wideOnly
	// columns are left out, and a foldable column with one value in every row
	// is printed once above the table, followed by "(all <rowNoun>)".
	wide    bool
	rowNoun string
	// width, when positive and the table is not wide, is the width of the
	// terminal the table is fitted to; see fit. Callers set it from
	// stdoutTableWidth, which is 0 unless stdout is a terminal.
	width int
}

type tableColumn struct {
	header     string
	alignRight bool
	wideOnly   bool
	// fold labels the column when it is folded; a folded "-" is not printed.
	fold string
	// color, when set, colors a cell; widths count the plain value.
	color func(row int, value string) string
	// shrink is how the column gives up width when the table is fitted to a
	// terminal.
	shrink columnShrink
	// homePath shows a path under the home directory from ~ when the table
	// is fitted to a terminal.
	homePath bool
}

// columnShrink is a way a column gives up width to fit a terminal; see fit.
// ID columns have none, so they stay whole.
type columnShrink int

const (
	shrinkNone columnShrink = iota
	// shrinkCommand truncates a command with "…".
	shrinkCommand
	// shrinkFinished shows a finish time as the time of day when it is today
	// and as the date otherwise.
	shrinkFinished
	// shrinkHosts folds a hosts column when every row has the same hosts or
	// none ("-").
	shrinkHosts
	// shrinkName truncates a job name with "…".
	shrinkName
)

var shrinkOrder = []columnShrink{shrinkCommand, shrinkFinished, shrinkHosts, shrinkName}

// minTruncatedWidth is the narrowest a truncated column becomes, unless its
// header is wider.
const minTruncatedWidth = 12

// tableClock gives the day that shrinkFinished compares finish times with.
var tableClock = time.Now

// tableLayout is what a table prints: the lines of its folded columns, the
// indexes of its shown columns, their widths, and the cells.
type tableLayout struct {
	folded []string
	shown  []int
	widths []int
	rows   [][]string
}

func (layout tableLayout) totalWidth() int {
	total := 2 * max(len(layout.shown)-1, 0)
	for _, index := range layout.shown {
		total += layout.widths[index]
	}
	return total
}

func (table textTable) write(writer io.Writer) {
	fitting := !table.wide && table.width > 0
	layout := tableLayout{rows: table.rows, widths: make([]int, len(table.columns))}
	if fitting {
		for index, column := range table.columns {
			if column.homePath {
				layout.setColumn(index, homeRelativePath)
			}
		}
	}
	header := make([]string, len(table.columns))
	for index, column := range table.columns {
		if !table.wide && column.wideOnly {
			continue
		}
		if value, folded := table.folded(index, layout.rows); folded {
			if value != "-" {
				layout.folded = append(layout.folded, table.foldLine(column, value, ""))
			}
			continue
		}
		layout.shown = append(layout.shown, index)
		header[index] = column.header
		layout.measure(index, column.header)
	}
	if fitting {
		table.fit(&layout)
	}
	for _, line := range layout.folded {
		fmt.Fprintln(writer, line)
	}
	fmt.Fprintln(writer, cyan(table.line(layout.shown, layout.widths, header, -1)))
	for rowIndex, row := range layout.rows {
		fmt.Fprintln(writer, table.line(layout.shown, layout.widths, row, rowIndex))
	}
}

// measure sets column index's width from its header and cells.
func (layout *tableLayout) measure(index int, header string) {
	layout.widths[index] = textwidth.Width(header)
	for _, row := range layout.rows {
		layout.widths[index] = max(layout.widths[index], textwidth.Width(row[index]))
	}
}

// setColumn replaces column index's cells by change, copying the rows so the
// table's own are left as they were.
func (layout *tableLayout) setColumn(index int, change func(string) string) {
	rows := make([][]string, len(layout.rows))
	for rowIndex, row := range layout.rows {
		rows[rowIndex] = slices.Clone(row)
		rows[rowIndex][index] = change(row[index])
	}
	layout.rows = rows
}

// fit shrinks the shown columns until the table is no wider than
// table.width. It takes the ways in shrinkOrder one more at a time, so a later
// way is used only when the earlier ones cannot fit the table. Of the ways
// taken, it first shortens finish times and folds hosts, then truncates
// commands and then names only as much as is still needed. A table that does
// not fit with every way is printed as narrow as they make it.
func (table textTable) fit(layout *tableLayout) {
	if layout.totalWidth() <= table.width {
		return
	}
	for count := 1; count <= len(shrinkOrder); count++ {
		candidate := *layout
		candidate.shown = slices.Clone(layout.shown)
		candidate.widths = slices.Clone(layout.widths)
		candidate.folded = slices.Clone(layout.folded)
		taken := shrinkOrder[:count]
		for _, shrink := range taken {
			if shrink == shrinkFinished || shrink == shrinkHosts {
				table.shrinkColumns(&candidate, shrink)
			}
		}
		for _, shrink := range taken {
			if shrink == shrinkCommand || shrink == shrinkName {
				table.shrinkColumns(&candidate, shrink)
			}
		}
		if candidate.totalWidth() <= table.width || count == len(shrinkOrder) {
			*layout = candidate
			return
		}
	}
}

// shrinkColumns applies shrink to each shown column that has it. Truncation
// stops once the table fits.
func (table textTable) shrinkColumns(layout *tableLayout, shrink columnShrink) {
	for _, index := range slices.Clone(layout.shown) {
		column := table.columns[index]
		if column.shrink != shrink {
			continue
		}
		switch shrink {
		case shrinkCommand, shrinkName:
			excess := layout.totalWidth() - table.width
			narrowest := max(textwidth.Width(column.header), minTruncatedWidth)
			if width := max(narrowest, layout.widths[index]-excess); excess > 0 && width < layout.widths[index] {
				layout.setColumn(index, func(value string) string { return textwidth.Truncate(value, width) })
			}
		case shrinkFinished:
			today := tableClock().In(time.Local).Format(time.DateOnly)
			layout.setColumn(index, func(value string) string { return shortTimestamp(value, today) })
		case shrinkHosts:
			value, partial, ok := sharedOrNone(layout.rows, index)
			if !ok {
				continue
			}
			layout.shown = slices.DeleteFunc(layout.shown, func(shown int) bool { return shown == index })
			if value != "-" {
				suffix := ""
				if partial {
					suffix = " with hosts"
				}
				layout.folded = append(layout.folded, table.foldLine(column, value, suffix))
			}
			continue
		}
		layout.measure(index, column.header)
	}
}

// foldLine is the line a folded column prints above the table.
func (table textTable) foldLine(column tableColumn, value, suffix string) string {
	label := column.fold
	if label == "" {
		label = column.header[:1] + strings.ToLower(column.header[1:])
	}
	return fmt.Sprintf("%s %s (all %s%s)", cyan(label+":"), value, table.rowNoun, suffix)
}

// sharedOrNone reports the one value other than "-" that column index has,
// or "-" when it has none; partial is whether other rows have "-".
func sharedOrNone(rows [][]string, index int) (value string, partial, ok bool) {
	value = "-"
	for _, row := range rows {
		switch cell := row[index]; {
		case cell == "-":
			partial = true
		case value == "-":
			value = cell
		case cell != value:
			return "", false, false
		}
	}
	return value, partial && value != "-", true
}

// shortTimestamp shows a "YYYY-MM-DD hh:mm:ss[ ZONE]" time as hh:mm:ss when
// its date is today and as its date otherwise; other values, such as "-",
// are kept.
func shortTimestamp(value, today string) string {
	if len(value) < len(time.DateTime) || value[4] != '-' || value[7] != '-' || value[10] != ' ' || value[13] != ':' || value[16] != ':' {
		return value
	}
	if value[:10] == today {
		return value[11:19]
	}
	return value[:10]
}

// folded reports the one value of a foldable column. A single row is not
// folded, so a one-job table keeps its columns.
func (table textTable) folded(index int, rows [][]string) (string, bool) {
	if table.wide || table.columns[index].fold == "" || len(rows) < 2 {
		return "", false
	}
	value := rows[0][index]
	for _, row := range rows[1:] {
		if row[index] != value {
			return "", false
		}
	}
	return value, true
}

// line lays out one row; rowIndex is -1 for the header, which is not colored
// per cell.
func (table textTable) line(shown, widths []int, values []string, rowIndex int) string {
	var builder strings.Builder
	for position, index := range shown {
		column, value := table.columns[index], values[index]
		padding := strings.Repeat(" ", max(widths[index]-textwidth.Width(value), 0))
		cell := value
		if rowIndex >= 0 && column.color != nil {
			cell = column.color(rowIndex, value)
		}
		if position > 0 {
			builder.WriteString("  ")
		}
		switch {
		case column.alignRight:
			builder.WriteString(padding + cell)
		case position < len(shown)-1:
			builder.WriteString(cell + padding)
		default:
			builder.WriteString(cell)
		}
	}
	return strings.TrimRight(builder.String(), " ")
}
