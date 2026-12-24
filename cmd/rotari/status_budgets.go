package main

import (
	"fmt"
	"os"
	"time"

	"github.com/rotari-dev/rotari/internal/budget"
	"github.com/rotari-dev/rotari/internal/model"
)

// statusBudget is one level's usage budget, as the config files set it now.
type statusBudget struct {
	Level   string            `json:"level"`
	Project string            `json:"project,omitempty"`
	Since   string            `json:"since,omitempty"`
	Bounds  []statusBudgetRow `json:"bounds"`
	Error   string            `json:"error,omitempty"`
}

// statusBudgetRow is one bound and what is used of it. Unknown is why the use
// cannot be told, which keeps jobs from starting as Exceeded does.
type statusBudgetRow struct {
	Quantity      string  `json:"quantity"`
	WindowSeconds int64   `json:"window_seconds,omitempty"`
	Tag           string  `json:"tag,omitempty"`
	Value         string  `json:"value,omitempty"`
	Used          float64 `json:"used"`
	Allowed       float64 `json:"allowed"`
	Remaining     float64 `json:"remaining"`
	Exceeded      bool    `json:"exceeded"`
	Unknown       string  `json:"unknown,omitempty"`
	Source        string  `json:"source"`
}

func newStatusBudgets(usages []budget.Usage) []statusBudget {
	result := make([]statusBudget, 0, len(usages))
	for _, usage := range usages {
		level := statusBudget{Level: usage.Table.Level, Project: usage.Project, Bounds: []statusBudgetRow{}}
		if !usage.Table.Since.IsZero() {
			level.Since = usage.Table.Since.UTC().Format(time.RFC3339)
		}
		if usage.Err != nil {
			level.Error = usage.Err.Error()
		}
		for _, row := range usage.Rows {
			level.Bounds = append(level.Bounds, statusBudgetRow{
				Quantity: row.Limit.Quantity, WindowSeconds: int64(row.Limit.Window / time.Second), Tag: row.Limit.Tag, Value: row.Value,
				Used: row.Used, Allowed: row.Limit.Allowed, Remaining: max(0, row.Limit.Allowed-row.Used),
				Exceeded: row.Used >= row.Limit.Allowed, Unknown: row.Unknown, Source: row.Limit.Source,
			})
		}
		result = append(result, level)
	}
	return result
}

// printStatusBudgets prints each bound, such as "project sweep gpu_hours for
// idea=foo in 7d: 12.5/50 (from PATH)".
func printStatusBudgets(usages []budget.Usage) {
	if len(usages) == 0 {
		return
	}
	fmt.Fprintln(os.Stdout, "Budgets:")
	for _, usage := range usages {
		name := usage.Table.Level
		if usage.Project != "" {
			name += " " + usage.Project
		}
		if usage.Err != nil {
			fmt.Fprintf(os.Stdout, "  %s: %s%v\n", name, red("error: "), usage.Err)
			continue
		}
		since := ""
		if !usage.Table.Since.IsZero() {
			since = " since " + model.FormatDisplayTimestamp(usage.Table.Since.UTC().Format(time.RFC3339))
		}
		for _, row := range usage.Rows {
			state := ""
			switch {
			case row.Unknown != "":
				state = red(" unknown") + ", so no job starts: " + row.Unknown
			case row.Used >= row.Limit.Allowed:
				state = red(" used up")
			}
			fmt.Fprintf(os.Stdout, "  %s%s: %s/%s%s (from %s)\n", row.Limit.Name(name, row.Value), since, budget.AmountText(row.Used), budget.AmountText(row.Limit.Allowed), state, row.Limit.Source)
		}
	}
}
