package probehosts

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/state"
)

// FileName is the schedules' file in each state directory, beside the
// probe-hosts project its rounds record into.
const FileName = "probe-hosts.toml"

const (
	// DefaultInterval is how long a schedule waits from the start of one
	// round to the next.
	DefaultInterval = 6 * time.Hour
	// MinInterval bounds the interval from below; it must also leave room
	// for a round's pending limit and time limit.
	MinInterval = 10 * time.Minute
	// maxFileSize bounds what is read of a schedules file.
	maxFileSize = 1 << 20
)

// scheduleName is what a schedule's name may hold: it goes into a run's
// note and a job tag.
var scheduleName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Schedule is one [[schedule]] of the file: the round it submits and how
// often.
type Schedule struct {
	Name            string        `json:"name"`
	Enabled         bool          `json:"enabled"`
	Executor        string        `json:"executor"`
	Hosts           []string      `json:"hosts,omitempty"`
	Partition       string        `json:"partition,omitempty"`
	Queue           string        `json:"queue,omitempty"`
	ExcludeHosts    []string      `json:"exclude_hosts,omitempty"`
	ExecutorOptions []string      `json:"executor_options,omitempty"`
	Checks          Checks        `json:"checks"`
	Interval        time.Duration `json:"-"`
	PendingLimit    time.Duration `json:"-"`
	Concurrency     int           `json:"concurrency"`
}

// Schedules are a file's schedules, in its order.
type Schedules []Schedule

// Spec is a schedule as written: a [[schedule]] table of the file, and what
// the Web UI sends and receives. Unset values take their defaults.
type Spec struct {
	Name            string   `toml:"name" json:"name"`
	Enabled         *bool    `toml:"enabled" json:"enabled,omitempty"`
	Executor        string   `toml:"executor" json:"executor,omitempty"`
	Hosts           []string `toml:"hosts" json:"hosts,omitempty"`
	Partition       string   `toml:"partition" json:"partition,omitempty"`
	Queue           string   `toml:"queue" json:"queue,omitempty"`
	ExcludeHosts    []string `toml:"exclude_hosts" json:"exclude_hosts,omitempty"`
	ExecutorOptions []string `toml:"executor_options" json:"executor_options,omitempty"`
	RequireGPUs     *int     `toml:"require_gpus" json:"require_gpus,omitempty"`
	RequireCUDA     string   `toml:"require_cuda" json:"require_cuda,omitempty"`
	RequireCUDAInit bool     `toml:"require_cuda_init" json:"require_cuda_init,omitempty"`
	RequireFree     []string `toml:"require_free" json:"require_free,omitempty"`
	RequireWritable []string `toml:"require_writable" json:"require_writable,omitempty"`
	RequireReadable []string `toml:"require_readable" json:"require_readable,omitempty"`
	Paths           []string `toml:"paths" json:"paths,omitempty"`
	Interval        string   `toml:"interval" json:"interval,omitempty"`
	PendingLimit    string   `toml:"pending_limit" json:"pending_limit,omitempty"`
	Concurrency     *int     `toml:"concurrency" json:"concurrency,omitempty"`
}

// Spec is the schedule as written, every value given.
func (schedule Schedule) Spec() Spec {
	enabled := schedule.Enabled
	concurrency := schedule.Concurrency
	spec := Spec{
		Name: schedule.Name, Enabled: &enabled, Executor: schedule.Executor, Hosts: schedule.Hosts, Partition: schedule.Partition, Queue: schedule.Queue,
		ExcludeHosts: schedule.ExcludeHosts, ExecutorOptions: schedule.ExecutorOptions, RequireCUDA: schedule.Checks.RequireCUDA, RequireCUDAInit: schedule.Checks.RequireCUDAInit, RequireFree: schedule.Checks.RequireFree,
		RequireWritable: schedule.Checks.RequireWritable, RequireReadable: schedule.Checks.RequireReadable, Paths: schedule.Checks.Paths,
		Interval: formatDuration(schedule.Interval), Concurrency: &concurrency,
	}
	if schedule.PendingLimit > 0 {
		spec.PendingLimit = formatDuration(schedule.PendingLimit)
	}
	if schedule.Checks.RequireGPUs != "" {
		count, _ := strconv.Atoi(schedule.Checks.RequireGPUs)
		spec.RequireGPUs = &count
	}
	return spec
}

// FromSpecs reads written schedules with their defaults and validates them.
func FromSpecs(specs []Spec) (Schedules, error) {
	schedules := make(Schedules, 0, len(specs))
	for index, entry := range specs {
		schedule, err := entry.schedule(index)
		if err != nil {
			return nil, err
		}
		schedules = append(schedules, schedule)
	}
	return schedules, schedules.Validate()
}

// Request is the round the schedule submits into baseDir.
func (schedule Schedule) Request(baseDir string) Request {
	return Request{
		BaseDir: baseDir, Executor: schedule.Executor, Hosts: schedule.Hosts, Partition: schedule.Partition, Queue: schedule.Queue, ExcludeHosts: schedule.ExcludeHosts, ExecutorOptions: schedule.ExecutorOptions,
		Checks: schedule.Checks, Concurrency: schedule.Concurrency, PendingLimit: schedule.PendingLimit,
	}
}

// Validate checks one schedule as a round of it would be checked, and its
// interval.
func (schedule Schedule) Validate() error {
	if !scheduleName.MatchString(schedule.Name) {
		return fmt.Errorf("invalid name %q: want up to 64 letters, digits, '.', '_', or '-', starting with a letter or digit", schedule.Name)
	}
	if _, err := targetOf(schedule.Executor); err != nil {
		return err
	}
	if err := schedule.Request("-").Validate(); err != nil {
		return err
	}
	if schedule.Interval < MinInterval {
		return fmt.Errorf("invalid interval %s: want at least %s", formatDuration(schedule.Interval), formatDuration(MinInterval))
	}
	if schedule.Interval < schedule.PendingLimit+TimeLimit {
		return fmt.Errorf("interval %s is shorter than a round can take: the pending limit %s plus the %s time limit", formatDuration(schedule.Interval), formatDuration(schedule.PendingLimit), formatDuration(TimeLimit))
	}
	return nil
}

// Validate checks every schedule and that their names differ.
func (schedules Schedules) Validate() error {
	seen := map[string]bool{}
	for index, schedule := range schedules {
		if err := schedule.Validate(); err != nil {
			label := fmt.Sprintf("schedule %d", index+1)
			if schedule.Name != "" {
				label = fmt.Sprintf("schedule %q", schedule.Name)
			}
			return fmt.Errorf("%s: %w", label, err)
		}
		if seen[schedule.Name] {
			return fmt.Errorf("schedule %q is defined twice", schedule.Name)
		}
		seen[schedule.Name] = true
	}
	return nil
}

// Parse reads a schedules file's content. An unknown key, a missing name or
// target, and any value a round would refuse are errors.
func Parse(data []byte) (Schedules, error) {
	var raw struct {
		Schedule []Spec `toml:"schedule"`
	}
	metadata, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&raw)
	if err != nil {
		return nil, err
	}
	if undecoded := metadata.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, 0, len(undecoded))
		for _, key := range undecoded {
			keys = append(keys, key.String())
		}
		return nil, fmt.Errorf("unknown key %s", strings.Join(keys, ", "))
	}
	return FromSpecs(raw.Schedule)
}

// schedule is the written schedule with its defaults; index numbers it in
// errors when it has no name.
func (entry Spec) schedule(index int) (Schedule, error) {
	schedule := Schedule{
		Name: entry.Name, Enabled: entry.Enabled == nil || *entry.Enabled, Executor: entry.Executor,
		Hosts: entry.Hosts, Partition: entry.Partition, Queue: entry.Queue, ExcludeHosts: entry.ExcludeHosts, ExecutorOptions: entry.ExecutorOptions,
		Checks: Checks{
			RequireCUDA: entry.RequireCUDA, RequireCUDAInit: entry.RequireCUDAInit, RequireFree: entry.RequireFree,
			RequireWritable: entry.RequireWritable, RequireReadable: entry.RequireReadable, Paths: entry.Paths,
		},
		Interval: DefaultInterval, PendingLimit: DefaultPendingLimit, Concurrency: DefaultConcurrency,
	}
	label := fmt.Sprintf("schedule %d", index+1)
	if entry.Name != "" {
		label = fmt.Sprintf("schedule %q", entry.Name)
	}
	if schedule.Executor == "" {
		// Files written before other executors meant Slurm.
		schedule.Executor = "slurm"
	}
	if !TakesPendingLimit(schedule.Executor) {
		// ssh and local start a job at once; a pending_limit is refused.
		schedule.PendingLimit = 0
	}
	if entry.RequireGPUs != nil {
		schedule.Checks.RequireGPUs = strconv.Itoa(*entry.RequireGPUs)
	}
	if entry.Concurrency != nil {
		schedule.Concurrency = *entry.Concurrency
	}
	for _, duration := range []struct {
		key   string
		text  string
		value *time.Duration
	}{{"interval", entry.Interval, &schedule.Interval}, {"pending_limit", entry.PendingLimit, &schedule.PendingLimit}} {
		if duration.text == "" {
			continue
		}
		parsed, err := parseDuration(duration.text)
		if err != nil {
			return Schedule{}, fmt.Errorf("%s: invalid %s %q: want a duration such as 30m, 6h, or 1d", label, duration.key, duration.text)
		}
		*duration.value = parsed
	}
	return schedule, nil
}

// parseDuration reads a duration as the file writes it: Go's units, or a
// whole number of days such as 1d.
func parseDuration(text string) (time.Duration, error) {
	if days, ok := strings.CutSuffix(text, "d"); ok {
		count, err := strconv.Atoi(days)
		if err != nil || count < 1 || count > 365 {
			return 0, fmt.Errorf("invalid duration %q", text)
		}
		return time.Duration(count) * 24 * time.Hour, nil
	}
	parsed, err := time.ParseDuration(text)
	if err != nil || parsed <= 0 {
		return 0, fmt.Errorf("invalid duration %q", text)
	}
	return parsed, nil
}

// formatDuration writes a duration as the file takes it: 6h, 90m, 1d.
func formatDuration(value time.Duration) string {
	switch {
	case value > 0 && value%(24*time.Hour) == 0:
		return strconv.Itoa(int(value/(24*time.Hour))) + "d"
	case value > 0 && value%time.Hour == 0:
		return strconv.Itoa(int(value/time.Hour)) + "h"
	case value > 0 && value%time.Minute == 0:
		return strconv.Itoa(int(value/time.Minute)) + "m"
	}
	return value.String()
}

// header is the comment that opens every schedules file probe-hosts
// writes.
const header = `# Scheduled host probes of this state directory, which rotari web runs
# unless started with --allow-exec=false. Each [[schedule]] submits one
# rotari probe job per host, as rotari probe-hosts does, every interval,
# into the probe-hosts project here. The Web UI's Host report page edits
# this file; it saves it in this layout, without comments of its own.
#
# Keys of a [[schedule]]:
#   name              unique; letters, digits, '.', '_', '-'
#   enabled           false keeps it from running (default true)
#   executor          "slurm" (default), "pbs", "lsf", "sge", "ssh", "local"
#   partition         slurm: probe the nodes of this partition, or of
#                     several, "gpu,cpu": a node in several goes to the
#                     first; or
#   queue             pbs, lsf, sge: the hosts of this queue, or several; or
#   hosts             these hosts, such as ["gpu01", "gpu02"] (ssh: needed)
#   exclude_hosts     leave these hosts out, such as ["gpu03"]
#   executor_options  more scheduler or ssh options, such as ["--account=lab"]
#   require_gpus      check this many GPUs are usable (asks for them)
#   require_cuda      check the driver supports this CUDA version, "12.4"
#   require_cuda_init check CUDA starts there (asks for a GPU), true or false
#   require_free      check free space, such as ["/tmp=10G"]
#   require_writable  check these directories are writable
#   require_readable  check these files or directories can be read
#   paths             report these directories' file systems
#   interval          from one round's start to the next (default "6h")
#   pending_limit     a probe not started by then is removed ("10m");
#                     not for ssh or local
#   concurrency       probe jobs of the project at once (default 2)
#
# Down, drained, and other unusable nodes are skipped. Each probe asks for
# 1 CPU, 1G of memory, a GPU only for GPU checks, and 5 minutes; local
# probes this host.
`

// Template is the file `rotari config --probe-hosts` writes: the header and
// an example that is a comment, so it schedules nothing.
func Template() []byte {
	return []byte(header + `
# [[schedule]]
# name = "gpu-nodes"
# partition = "gpu"
# require_gpus = 1
# require_free = ["/tmp=10G"]
# interval = "6h"
`)
}

// Marshal writes schedules in the layout probe-hosts reads and the Web UI
// saves: the header, then each schedule with the keys it sets, defaults
// left out.
func Marshal(schedules Schedules) []byte {
	var out strings.Builder
	out.WriteString(header)
	quote := strconv.Quote
	list := func(values []string) string {
		quoted := make([]string, 0, len(values))
		for _, value := range values {
			quoted = append(quoted, quote(value))
		}
		return "[" + strings.Join(quoted, ", ") + "]"
	}
	for _, schedule := range schedules {
		out.WriteString("\n[[schedule]]\n")
		fmt.Fprintf(&out, "name = %s\n", quote(schedule.Name))
		if !schedule.Enabled {
			out.WriteString("enabled = false\n")
		}
		if schedule.Executor != "" && schedule.Executor != "slurm" {
			fmt.Fprintf(&out, "executor = %s\n", quote(schedule.Executor))
		}
		if schedule.Partition != "" {
			fmt.Fprintf(&out, "partition = %s\n", quote(schedule.Partition))
		}
		if len(schedule.Hosts) > 0 {
			fmt.Fprintf(&out, "hosts = %s\n", list(schedule.Hosts))
		}
		if len(schedule.ExcludeHosts) > 0 {
			fmt.Fprintf(&out, "exclude_hosts = %s\n", list(schedule.ExcludeHosts))
		}
		if len(schedule.ExecutorOptions) > 0 {
			fmt.Fprintf(&out, "executor_options = %s\n", list(schedule.ExecutorOptions))
		}
		if schedule.Checks.RequireGPUs != "" {
			fmt.Fprintf(&out, "require_gpus = %s\n", schedule.Checks.RequireGPUs)
		}
		if schedule.Checks.RequireCUDA != "" {
			fmt.Fprintf(&out, "require_cuda = %s\n", quote(schedule.Checks.RequireCUDA))
		}
		if schedule.Checks.RequireCUDAInit {
			out.WriteString("require_cuda_init = true\n")
		}
		for _, key := range []struct {
			name   string
			values []string
		}{{"require_free", schedule.Checks.RequireFree}, {"require_writable", schedule.Checks.RequireWritable}, {"require_readable", schedule.Checks.RequireReadable}, {"paths", schedule.Checks.Paths}} {
			if len(key.values) > 0 {
				fmt.Fprintf(&out, "%s = %s\n", key.name, list(key.values))
			}
		}
		if schedule.Interval != DefaultInterval {
			fmt.Fprintf(&out, "interval = %s\n", quote(formatDuration(schedule.Interval)))
		}
		if schedule.PendingLimit != DefaultPendingLimit {
			fmt.Fprintf(&out, "pending_limit = %s\n", quote(formatDuration(schedule.PendingLimit)))
		}
		if schedule.Concurrency != DefaultConcurrency {
			fmt.Fprintf(&out, "concurrency = %d\n", schedule.Concurrency)
		}
	}
	return []byte(out.String())
}

// OwnComments reports whether data holds a comment that neither the
// template nor Marshal of its schedules writes: one a person added, which
// saving through Marshal would drop.
func OwnComments(data []byte, schedules Schedules) bool {
	known := map[string]bool{}
	for _, text := range [][]byte{Template(), Marshal(schedules)} {
		for _, line := range strings.Split(string(text), "\n") {
			if comment := commentOf(line); comment != "" {
				known[comment] = true
			}
		}
	}
	for _, line := range strings.Split(string(data), "\n") {
		if comment := commentOf(line); comment != "" && !known[comment] {
			return true
		}
	}
	return false
}

// commentOf is a line's comment, trimmed, when the line is only a comment,
// or what follows a value's # outside a string; "" otherwise.
func commentOf(line string) string {
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "#") {
		if text := strings.TrimSpace(strings.TrimLeft(trimmed, "#")); text != "" {
			return trimmed
		}
		return ""
	}
	inString := byte(0)
	for index := 0; index < len(trimmed); index++ {
		switch char := trimmed[index]; {
		case inString != 0 && char == '\\' && inString == '"':
			index++
		case inString != 0 && char == inString:
			inString = 0
		case inString == 0 && (char == '"' || char == '\''):
			inString = char
		case inString == 0 && char == '#':
			return strings.TrimSpace(trimmed[index:])
		}
	}
	return ""
}

// Path is the schedules file of baseDir.
func Path(baseDir string) string {
	return filepath.Join(baseDir, FileName)
}

// ReadFile reads baseDir's schedules file, refusing one that another OS
// user could have written: it must be a regular file, not a link, owned by
// the current user and not writable by group or others, since its rounds
// are submitted as that user. A missing file returns an error satisfying
// errors.Is(err, os.ErrNotExist).
func ReadFile(baseDir string) ([]byte, error) {
	path := Path(baseDir)
	file, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		if errors.Is(err, syscall.ELOOP) {
			return nil, fmt.Errorf("%s is a symbolic link; rotari reads only a regular file there", path)
		}
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && int(stat.Uid) != os.Getuid() {
		return nil, fmt.Errorf("%s is owned by another user (uid %d); its schedules would submit jobs as you", path, stat.Uid)
	}
	if info.Mode().Perm()&0o022 != 0 {
		return nil, fmt.Errorf("%s can be written by other users (mode %04o); chmod go-w it", path, info.Mode().Perm())
	}
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, maxFileSize)
	}
	return data, nil
}

// Load reads and parses baseDir's schedules file.
func Load(baseDir string) (Schedules, []byte, error) {
	data, err := ReadFile(baseDir)
	if err != nil {
		return nil, nil, err
	}
	schedules, err := Parse(data)
	if err != nil {
		return nil, data, fmt.Errorf("%s: %w", Path(baseDir), err)
	}
	return schedules, data, nil
}

// ErrFileExists is returned by WriteTemplate when the file exists.
var ErrFileExists = errors.New("probe-hosts.toml already exists")

// WriteTemplate creates baseDir's schedules file with Template, private to
// the user. It never replaces a file.
func WriteTemplate(baseDir string) error {
	if err := os.MkdirAll(baseDir, state.DirectoryMode()); err != nil {
		return err
	}
	file, err := os.OpenFile(Path(baseDir), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%w: %s", ErrFileExists, Path(baseDir))
	}
	if err != nil {
		return err
	}
	if _, err := file.Write(Template()); err != nil {
		file.Close()
		return err
	}
	return file.Close()
}

// Save replaces baseDir's schedules file with schedules in Marshal's layout,
// private to the user, after validating them.
func Save(baseDir string, schedules Schedules) error {
	if err := schedules.Validate(); err != nil {
		return err
	}
	// A state directory nothing has written to yet is made, as a project's
	// first add makes it.
	if err := os.MkdirAll(baseDir, state.DirectoryMode()); err != nil {
		return err
	}
	mode := os.FileMode(0o600)
	if info, err := os.Lstat(Path(baseDir)); err == nil {
		mode = info.Mode().Perm() &^ 0o022
	}
	path, err := fileops.Replace(baseDir, FileName, bytes.NewReader(Marshal(schedules)))
	if err != nil {
		return err
	}
	// ReadFile refuses a file others can write.
	return os.Chmod(path, mode)
}
