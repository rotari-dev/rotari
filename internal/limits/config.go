package limits

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/state"
)

// Section is the config table of concurrency limits: one table per level,
// such as [concurrency.global].
const Section = "concurrency"

// Config scopes, as config.LoadScope and model.ConfigSource name them.
const (
	scopeGlobal    = "global"
	scopeWorkspace = "workspace"
	scopeBaseDir   = "basedir"
	scopeProject   = "project"
	scopeExplicit  = "explicit"
)

// placement lists, for each level above the run, the config files that may
// set it: its own and those above it, which every run it counts reads. The
// run level may be set anywhere.
var placement = map[string][]string{
	model.LimitLevelGlobal:  {scopeGlobal},
	model.LimitLevelBaseDir: {scopeGlobal, scopeBaseDir},
	model.LimitLevelProject: {scopeGlobal, scopeBaseDir, scopeProject},
}

// ParseSection parses the value of a file's [concurrency] table: each
// level's limits as the file sets them, keys it leaves unset absent. Null
// values are unset, as elsewhere in config.
func ParseSection(value any) (map[string]model.SharedLimits, error) {
	if value == nil {
		return nil, nil
	}
	section, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("[%s] must be a table of levels, not %T", Section, value)
	}
	tables := make(map[string]model.SharedLimits, len(section))
	for _, level := range sortedKeys(section) {
		if !slices.Contains(AllLevels, level) {
			return nil, fmt.Errorf("unknown level [%s.%s]; want one of %s", Section, level, strings.Join(AllLevels, ", "))
		}
		if section[level] == nil {
			continue
		}
		table, err := parseTable(level, section[level])
		if err != nil {
			return nil, err
		}
		tables[level] = table
	}
	return tables, nil
}

func parseTable(level string, value any) (model.SharedLimits, error) {
	name := Section + "." + level
	limits := model.SharedLimits{Level: level}
	table, ok := value.(map[string]any)
	if !ok {
		return limits, fmt.Errorf("[%s] must be a table, not %T", name, value)
	}
	for _, key := range sortedKeys(table) {
		item := table[key]
		if item == nil {
			continue
		}
		switch {
		case key == TotalKey:
			n, err := positive(item)
			if err != nil {
				return limits, fmt.Errorf("%s.%s %w", name, key, err)
			}
			limits.Total = n
		case key == TagKey:
			tags, ok := item.(map[string]any)
			if !ok {
				return limits, fmt.Errorf("%s.%s must be a table of tag keys and limits, such as %s.idea = 10, not %T", name, key, key, item)
			}
			for _, tag := range sortedKeys(tags) {
				if !model.ValidTagKey(tag) {
					return limits, fmt.Errorf("%s.%s: invalid tag key %q: want at most 64 letters, digits, '_', '-', or '.'", name, key, tag)
				}
				if tags[tag] == nil {
					continue
				}
				n, err := positive(tags[tag])
				if err != nil {
					return limits, fmt.Errorf("%s.%s.%s %w", name, key, tag, err)
				}
				if limits.Tags == nil {
					limits.Tags = make(map[string]int)
				}
				limits.Tags[tag] = n
			}
		case key == BatchKey || slices.Contains(ExecutorKinds, key):
			n, err := positive(item)
			if err != nil {
				return limits, fmt.Errorf("%s.%s %w", name, key, err)
			}
			if limits.Executors == nil {
				limits.Executors = make(map[string]int)
			}
			limits.Executors[key] = n
		default:
			return limits, fmt.Errorf("unknown key %s.%s; want %s, %s, %s, or %s.KEY", name, key, TotalKey, strings.Join(ExecutorKinds, ", "), BatchKey, TagKey)
		}
	}
	return limits, nil
}

// CheckFile parses the [concurrency] table of a config file of scope at
// path, as config.LoadScope names them ("explicit" for a --config file),
// and checks that it sets each level only where the level may be set.
func CheckFile(scope, path string, values map[string]any) (map[string]model.SharedLimits, error) {
	tables, err := ParseSection(values[Section])
	if err != nil {
		return nil, fmt.Errorf("%s: %w", describeFile(scope, path), err)
	}
	for _, level := range Levels {
		if _, ok := tables[level]; ok {
			if err := CheckPlacement(Section, level, scope, path); err != nil {
				return nil, err
			}
		}
	}
	if run, ok := tables[model.LimitLevelRun]; ok {
		if err := checkRunOptions(values, run); err != nil {
			return nil, fmt.Errorf("%s: %w", describeFile(scope, path), err)
		}
	}
	return tables, nil
}

// CheckPlacement checks that the config file of scope at path may set the
// table of level in section: a level above the run belongs only in the files
// every run it counts reads.
func CheckPlacement(section, level, scope, path string) error {
	allowed, shared := placement[level]
	if !shared || slices.Contains(allowed, scope) {
		return nil
	}
	return fmt.Errorf("%s: [%s.%s] belongs in %s, which every run it counts reads; move it there", describeFile(scope, path), section, level, placementText(level))
}

// DescribeFile names a config file and its scope in an error.
func DescribeFile(scope, path string) string { return describeFile(scope, path) }

// ScopeConfig is one config file that may set levels above the run, as read.
type ScopeConfig struct {
	Scope, Path string
	Values      map[string]any
}

// ReadScopes reads the config files that may set the levels of a run of
// project in baseDir, widest first, and gives each level's state directory.
// It reads them itself, as Load does, so --config cannot skip them.
func ReadScopes(baseDir, project string) ([]ScopeConfig, map[string]string, error) {
	files, levels, err := locate(baseDir, project)
	if err != nil {
		return nil, nil, err
	}
	var read []ScopeConfig
	for _, file := range files {
		loaded, err := config.LoadScope(file.scope, file.dir)
		if err != nil {
			return nil, nil, err
		}
		if len(loaded.Sources) > 0 {
			read = append(read, ScopeConfig{Scope: file.scope, Path: loaded.Sources[0].Path, Values: loaded.Values})
		}
	}
	dirs := make(map[string]string, len(levels))
	for _, item := range levels {
		if dirs[item.name], err = item.scopeDir(); err != nil {
			return nil, nil, fmt.Errorf("locate the %s level: %w", item.name, err)
		}
	}
	return read, dirs, nil
}

// runOptionSections are where run and retry options of the run level's
// limits, such as local-concurrency, may be set: the top level and the
// [run] and [retry] sections.
var runOptionSections = []string{"", "run", "retry"}

// checkRunOptions rejects a file that sets a run limit both in
// [concurrency.run] and as the run option of the same limit.
func checkRunOptions(values map[string]any, run model.SharedLimits) error {
	keys := sortedKeys(run.Executors)
	if run.Total > 0 {
		keys = append([]string{TotalKey}, keys...)
	}
	if len(run.Tags) > 0 {
		keys = append(keys, TagKey)
	}
	for _, key := range keys {
		option := key + "-concurrency"
		for _, section := range runOptionSections {
			table, where := values, option
			if section != "" {
				table, _ = values[section].(map[string]any)
				where = "[" + section + "] " + option
			}
			if table[option] != nil {
				return fmt.Errorf("[%s.%s] %s and %s both set the run's %s limit; keep one", Section, model.LimitLevelRun, key, where, key)
			}
		}
	}
	return nil
}

func placementText(level string) string {
	scopes := placement[level]
	switch len(scopes) {
	case 1:
		return "the " + scopes[0] + " config"
	case 2:
		return "the " + scopes[0] + " or " + scopes[1] + " config"
	}
	return "the " + strings.Join(scopes[:len(scopes)-1], ", ") + ", or " + scopes[len(scopes)-1] + " config"
}

func describeFile(scope, path string) string {
	if scope == scopeExplicit {
		return "--config file " + path
	}
	return scope + " config " + path
}

// Merge returns lower with higher's keys over it, key by key.
func Merge(lower, higher model.SharedLimits) model.SharedLimits {
	merged := lower
	if higher.Total > 0 {
		merged.Total = higher.Total
	}
	merged.Executors = mergeCounts(lower.Executors, higher.Executors)
	merged.Tags = mergeCounts(lower.Tags, higher.Tags)
	merged.Sources = append(slices.Clone(lower.Sources), higher.Sources...)
	return merged
}

func mergeCounts(lower, higher map[string]int) map[string]int {
	if len(lower) == 0 && len(higher) == 0 {
		return nil
	}
	merged := maps.Clone(lower)
	if merged == nil {
		merged = make(map[string]int, len(higher))
	}
	maps.Copy(merged, higher)
	return merged
}

// level is where one level above the run is counted.
type level struct {
	name string
	// scopeDir returns the level's scope directory.
	scopeDir func() (string, error)
}

// scopeFile is one config file that may set levels above the run.
type scopeFile struct {
	scope, dir string
}

// locate returns the config files that may set the levels of a run of
// project in baseDir, widest first, and those levels.
func locate(baseDir, project string) ([]scopeFile, []level, error) {
	home, err := config.HomeDir()
	if err != nil {
		return nil, nil, err
	}
	baseDir, err = filepath.Abs(baseDir)
	if err != nil {
		return nil, nil, err
	}
	files := []scopeFile{{scopeGlobal, home}, {scopeBaseDir, baseDir}}
	levels := []level{
		{name: model.LimitLevelGlobal, scopeDir: func() (string, error) { return state.ResolveMasterDir("") }},
		{name: model.LimitLevelBaseDir, scopeDir: func() (string, error) { return baseDir, nil }},
	}
	if project != "" {
		projectDir, err := state.SafeJoin(filepath.Join(baseDir, "projects"), project)
		if err != nil {
			return nil, nil, err
		}
		files = append(files, scopeFile{scopeProject, projectDir})
		levels = append(levels, level{name: model.LimitLevelProject, scopeDir: func() (string, error) { return projectDir, nil }})
	}
	return files, levels, nil
}

// Load reads the limits a run of project in baseDir shares with other
// runs: the global, basedir, and project levels, widest first, each merged
// key by key from the files that may set it, the nearest winning. It reads
// those files itself, not the run's config, so a --config file, which
// replaces every other config file, cannot skip them. fileConfig, when
// set, is the run's config as loaded; one of these levels in any other of
// its files is an error, as is an invalid [concurrency] table in any file.
func Load(baseDir, project string, fileConfig *model.FileConfigSnapshot) ([]model.SharedLimits, error) {
	files, levels, err := locate(baseDir, project)
	if err != nil {
		return nil, err
	}
	merged := make(map[string]model.SharedLimits, len(levels))
	read := make([]string, 0, len(files))
	for _, file := range files {
		loaded, err := config.LoadScope(file.scope, file.dir)
		if err != nil {
			return nil, err
		}
		if len(loaded.Sources) == 0 {
			continue
		}
		path := loaded.Sources[0].Path
		read = append(read, path)
		tables, err := CheckFile(file.scope, path, loaded.Values)
		if err != nil {
			return nil, err
		}
		for _, name := range Levels {
			if table, ok := tables[name]; ok {
				table.Sources = []string{path}
				merged[name] = Merge(merged[name], table)
			}
		}
	}
	var shared []model.SharedLimits
	for _, item := range levels {
		limits, ok := merged[item.name]
		if !ok || !hasLimit(limits) {
			continue
		}
		limits.Level = item.name
		if limits.ScopeDir, err = item.scopeDir(); err != nil {
			return nil, fmt.Errorf("locate the %s limits record: %w", item.name, err)
		}
		shared = append(shared, limits)
	}
	if err := validate(shared); err != nil {
		return nil, err
	}
	if fileConfig != nil {
		err := CheckOtherSources(Section, *fileConfig, read, func(scope, path string, values map[string]any) error {
			_, err := CheckFile(scope, path, values)
			return err
		})
		if err != nil {
			return nil, err
		}
	}
	return shared, nil
}

// CheckOtherSources calls check for each file of fileConfig other than read,
// the files a caller read itself. Only when the config as loaded has a
// section table does it read those files again.
func CheckOtherSources(section string, fileConfig model.FileConfigSnapshot, read []string, check func(scope, path string, values map[string]any) error) error {
	loaded, err := config.Parse("config.toml", []byte(fileConfig.Content))
	if err != nil {
		return fmt.Errorf("read the run's config: %w", err)
	}
	if loaded[section] == nil {
		return nil
	}
	for _, source := range fileConfig.Sources {
		if sameFile(source.Path, read) {
			continue
		}
		// A --config file is the only file of its config, as loaded; it
		// may be gone by now.
		values := loaded
		if source.Scope != scopeExplicit {
			if values, err = config.LoadPath(source.Path); err != nil {
				return fmt.Errorf("%s: %w", describeFile(source.Scope, source.Path), err)
			}
		}
		if err := check(source.Scope, source.Path, values); err != nil {
			return err
		}
	}
	return nil
}

func sameDir(first, second string) bool {
	if filepath.Clean(first) == filepath.Clean(second) {
		return true
	}
	return sameFile(first, []string{second})
}

func sameFile(path string, files []string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	for _, file := range files {
		if other, err := os.Stat(file); err == nil && os.SameFile(info, other) {
			return true
		}
	}
	return false
}

var errNotPositive = errors.New("must be a positive integer")

func positive(value any) (int, error) {
	var count int64
	switch typed := value.(type) {
	case int:
		count = int64(typed)
	case int64:
		count = typed
	case uint64:
		if typed > math.MaxInt32 {
			return 0, fmt.Errorf("%w, got %v", errNotPositive, value)
		}
		count = int64(typed)
	case float64:
		if typed != math.Trunc(typed) || math.Abs(typed) > math.MaxInt32 {
			return 0, fmt.Errorf("%w, got %v", errNotPositive, value)
		}
		count = int64(typed)
	default:
		return 0, fmt.Errorf("%w, got %v", errNotPositive, value)
	}
	if count <= 0 || count > math.MaxInt32 {
		return 0, fmt.Errorf("%w, got %v", errNotPositive, value)
	}
	return int(count), nil
}

func sortedKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
