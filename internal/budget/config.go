package budget

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/joblist"
	"github.com/rotari-dev/rotari/internal/limits"
	"github.com/rotari-dev/rotari/internal/model"
)

// Section is the config table of budgets: one table per level, such as
// [budget.project].
const Section = "budget"

// Quantities a budget can bound.
const (
	GPUHours  = "gpu_hours"
	CPUHours  = "cpu_hours"
	WallHours = "wall_hours"
	Attempts  = "attempts"
)

// Quantities lists them in the order views show them.
var Quantities = []string{GPUHours, CPUHours, WallHours, Attempts}

const (
	sinceKey   = "since"
	onLimitKey = "on_limit"
	perKey     = "per"
	tagKey     = "tag"
	// onLimitStop starts nothing more and lets running jobs end.
	onLimitStop = "stop"
	minWindow   = time.Hour
	maxWindow   = 3660 * 24 * time.Hour
)

// Limit is one bound: Allowed of Quantity, of all the level's jobs or, with
// Tag, of those with each value of that tag; in all or, with Window, in the
// last Window.
type Limit struct {
	Quantity string        `json:"quantity"`
	Allowed  float64       `json:"allowed"`
	Tag      string        `json:"tag,omitempty"`
	Window   time.Duration `json:"window_ns,omitempty"`
	Source   string        `json:"source"`
}

func (limit Limit) sameBound(other Limit) bool {
	return limit.Quantity == other.Quantity && limit.Tag == other.Tag && limit.Window == other.Window
}

// Table is one level's budget.
type Table struct {
	Level string `json:"level"`
	// Since leaves out attempts that started before it; zero counts all.
	Since  time.Time `json:"since,omitzero"`
	Limits []Limit   `json:"limits"`
	// scopeDir is the level's state directory; empty for the run.
	scopeDir string
}

// ParseSection parses a file's [budget] table, whose bounds name source.
func ParseSection(value any, source string) (map[string]Table, error) {
	if value == nil {
		return nil, nil
	}
	section, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("[%s] must be a table of levels, not %T", Section, value)
	}
	tables := make(map[string]Table, len(section))
	for _, level := range slices.Sorted(maps.Keys(section)) {
		if !slices.Contains(limits.AllLevels, level) {
			return nil, fmt.Errorf("unknown level [%s.%s]; want one of %s", Section, level, strings.Join(limits.AllLevels, ", "))
		}
		if section[level] == nil {
			continue
		}
		table := Table{Level: level}
		if err := table.parse(Section+"."+level, section[level], Limit{Source: source}); err != nil {
			return nil, err
		}
		tables[level] = table
	}
	return tables, nil
}

// parse adds the bounds of the table value, called name, to table; within
// is the tag and window it is in.
func (table *Table) parse(name string, value any, within Limit) error {
	values, ok := value.(map[string]any)
	if !ok {
		return fmt.Errorf("[%s] must be a table, not %T", name, value)
	}
	top := within.Tag == "" && within.Window == 0
	for _, key := range slices.Sorted(maps.Keys(values)) {
		item := values[key]
		if item == nil {
			continue
		}
		switch {
		case slices.Contains(Quantities, key):
			amount, err := positive(item, key == Attempts)
			if err != nil {
				return fmt.Errorf("%s.%s %w", name, key, err)
			}
			limit := within
			limit.Quantity, limit.Allowed = key, amount
			for _, other := range table.Limits {
				if other.sameBound(limit) {
					return fmt.Errorf("%s.%s sets the same window twice", name, key)
				}
			}
			table.Limits = append(table.Limits, limit)
		case key == sinceKey && top:
			since, err := parseSince(item)
			if err != nil {
				return fmt.Errorf("%s.%s %w", name, key, err)
			}
			table.Since = since
		case key == onLimitKey && top:
			if item != onLimitStop {
				return fmt.Errorf("%s.%s must be %q, the only behavior this version has, not %v", name, key, onLimitStop, item)
			}
		case key == perKey && within.Window == 0:
			windows, ok := item.(map[string]any)
			if !ok {
				return fmt.Errorf("%s.%s must be a table of windows, such as [%s.%s.\"7d\"], not %T", name, key, name, key, item)
			}
			for _, text := range slices.Sorted(maps.Keys(windows)) {
				window, err := joblist.ParseSince(text)
				if err != nil || window < minWindow || window > maxWindow {
					return fmt.Errorf("%s.%s: invalid window %q: want a duration from 1h, such as 24h or 7d", name, key, text)
				}
				limit := within
				limit.Window = window
				if err := table.parse(fmt.Sprintf("%s.%s.%q", name, key, text), windows[text], limit); err != nil {
					return err
				}
			}
		case key == tagKey && top:
			tags, ok := item.(map[string]any)
			if !ok {
				return fmt.Errorf("%s.%s must be a table of tag keys, such as [%s.%s.idea], not %T", name, key, name, key, item)
			}
			for _, tag := range slices.Sorted(maps.Keys(tags)) {
				if !model.ValidTagKey(tag) {
					return fmt.Errorf("%s.%s: invalid tag key %q: want at most 64 letters, digits, '_', '-', or '.'", name, key, tag)
				}
				limit := within
				limit.Tag = tag
				if err := table.parse(name+"."+key+"."+tag, tags[tag], limit); err != nil {
					return err
				}
			}
		default:
			want := strings.Join(Quantities, ", ")
			if within.Window == 0 {
				want += ", " + perKey
			}
			if top {
				want += ", " + strings.Join([]string{tagKey, sinceKey, onLimitKey}, ", ")
			}
			return fmt.Errorf("unknown key %s.%s; want one of %s", name, key, want)
		}
	}
	return nil
}

func parseSince(value any) (time.Time, error) {
	text, ok := value.(string)
	if ok {
		if day, err := time.ParseInLocation(time.DateOnly, text, time.Local); err == nil {
			return day, nil
		}
		if at, err := time.Parse(time.RFC3339, text); err == nil {
			return at, nil
		}
	}
	return time.Time{}, fmt.Errorf("must be a quoted date such as \"2026-01-31\" or time such as \"2026-01-31T09:00:00Z\", not %v", value)
}

func positive(value any, whole bool) (float64, error) {
	var amount float64
	switch typed := value.(type) {
	case int:
		amount = float64(typed)
	case int64:
		amount = float64(typed)
	case uint64:
		amount = float64(typed)
	case float64:
		amount = typed
	default:
		return 0, fmt.Errorf("must be a positive number, got %v", value)
	}
	if !(amount > 0) || amount > 1e12 {
		return 0, fmt.Errorf("must be a positive number, got %v", value)
	}
	if whole && amount != math.Trunc(amount) {
		return 0, fmt.Errorf("must be a whole number, got %v", value)
	}
	return amount, nil
}

// CheckFile parses the [budget] table of a config file of scope at path and
// checks that it sets each level only where the level may be set, as
// limits.CheckFile does for [concurrency].
func CheckFile(scope, path string, values map[string]any) (map[string]Table, error) {
	tables, err := ParseSection(values[Section], path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", limits.DescribeFile(scope, path), err)
	}
	for _, level := range limits.Levels {
		if _, ok := tables[level]; ok {
			if err := limits.CheckPlacement(Section, level, scope, path); err != nil {
				return nil, err
			}
		}
	}
	return tables, nil
}

// merge returns lower with higher's keys over it, bound by bound.
func merge(lower, higher Table) Table {
	merged := lower
	merged.Level = higher.Level
	if !higher.Since.IsZero() {
		merged.Since = higher.Since
	}
	merged.Limits = slices.Clone(lower.Limits)
	for _, limit := range higher.Limits {
		if index := slices.IndexFunc(merged.Limits, limit.sameBound); index >= 0 {
			merged.Limits[index] = limit
		} else {
			merged.Limits = append(merged.Limits, limit)
		}
	}
	return merged
}

// Load reads the budgets above the run that apply to project in baseDir now,
// widest level first. It reads the files that may set them itself, so a
// --config file cannot skip them. fileConfig, when set, is the run's config
// as loaded: one of these levels in any other of its files is an error.
func Load(baseDir, project string, fileConfig *model.FileConfigSnapshot) ([]Table, error) {
	files, dirs, err := limits.ReadScopes(baseDir, project)
	if err != nil {
		return nil, err
	}
	merged := make(map[string]Table)
	read := make([]string, 0, len(files))
	for _, file := range files {
		read = append(read, file.Path)
		tables, err := CheckFile(file.Scope, file.Path, file.Values)
		if err != nil {
			return nil, err
		}
		for level, table := range tables {
			merged[level] = merge(merged[level], table)
		}
	}
	if fileConfig != nil {
		err := limits.CheckOtherSources(Section, *fileConfig, read, func(scope, path string, values map[string]any) error {
			_, err := CheckFile(scope, path, values)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	var tables []Table
	for _, level := range limits.Levels {
		table, ok := merged[level]
		if !ok || len(table.Limits) == 0 {
			continue
		}
		dir, ok := dirs[level]
		if !ok {
			// The project level, when no project is named.
			continue
		}
		table.scopeDir = dir
		tables = append(tables, table)
	}
	return tables, nil
}

// LoadRun returns the budget of one run that its config, as loaded, sets, or
// nil when it sets none.
func LoadRun(fileConfig *model.FileConfigSnapshot) (*Table, error) {
	if fileConfig == nil || fileConfig.Content == "" {
		return nil, nil
	}
	values, err := config.Parse("config.toml", []byte(fileConfig.Content))
	if err != nil {
		return nil, fmt.Errorf("read the run's config: %w", err)
	}
	tables, err := ParseSection(values[Section], "the run's config")
	if err != nil {
		return nil, err
	}
	table, ok := tables[model.LimitLevelRun]
	if !ok || len(table.Limits) == 0 {
		return nil, nil
	}
	if !table.Since.IsZero() {
		return nil, errors.New("[budget.run] since has no meaning: a run's budget counts only that run")
	}
	return &table, nil
}

// windowText writes a window as config does: 7d, 36h.
func windowText(window time.Duration) string {
	if window%(24*time.Hour) == 0 {
		return fmt.Sprintf("%dd", window/(24*time.Hour))
	}
	if window%time.Hour == 0 {
		return fmt.Sprintf("%dh", window/time.Hour)
	}
	return window.String()
}

// AmountText writes an amount to two decimals, or to two significant digits
// below 1.
func AmountText(amount float64) string {
	if amount > 0 && amount < 1 {
		return strconv.FormatFloat(amount, 'g', 2, 64)
	}
	return strings.TrimSuffix(strings.TrimRight(strconv.FormatFloat(amount, 'f', 2, 64), "0"), ".")
}

// Name describes the bound at level, such as "project gpu_hours for idea=x
// in 7d". value is the tag's value, "" for each.
func (limit Limit) Name(level, value string) string {
	name := level + " " + limit.Quantity
	if limit.Tag != "" {
		name += " for " + limit.Tag + "=" + value
	}
	if limit.Window > 0 {
		name += " in " + windowText(limit.Window)
	}
	return name
}
