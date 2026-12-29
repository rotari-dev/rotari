// Package queueschedule runs a project's queue on a schedule. The queue is
// written out once as a workflow manifest, and each round imports it into a
// project of the schedule's own and runs that. It knows nothing of HTTP.
package queueschedule

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/lease"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/schedulefile"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/workflow"
)

const (
	// FileName is the schedules' file in each state directory.
	FileName = "schedules.toml"
	// jobsDir holds, beside it, each schedule's jobs as NAME.yaml.
	jobsDir = "schedules"
	// MinInterval bounds a schedule's interval from below.
	MinInterval = 10 * time.Minute

	maxFileSize = 1 << 20
	maxJobsSize = 64 << 20
	lockWait    = 10 * time.Second
)

// scheduleName is what a schedule may be called: it names its project too.
var scheduleName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Spec is a schedule as written: a [[schedule]] table of the file.
type Spec struct {
	Name     string `toml:"name" json:"name"`
	Enabled  *bool  `toml:"enabled" json:"enabled"`
	Interval string `toml:"interval" json:"interval,omitempty"`
	At       string `toml:"at" json:"at,omitempty"`
	Notify   string `toml:"notify" json:"notify,omitempty"`
	// Directory is where the rounds run, as rotari run would be typed there:
	// a queue does not say where its jobs run.
	Directory string `toml:"directory" json:"directory"`
	// From is the project whose queue was scheduled.
	From string `toml:"from" json:"from,omitempty"`
}

func (spec Spec) on() bool { return spec.Enabled == nil || *spec.Enabled }

func (spec Spec) when() (periodic.When, error) {
	if spec.At == "" && spec.Interval == "" {
		return periodic.When{}, errors.New("give interval or at")
	}
	return schedulefile.When(spec.Interval, spec.At, 0, MinInterval)
}

func (spec Spec) validate() error {
	if !scheduleName.MatchString(spec.Name) {
		return fmt.Errorf("invalid name %q: want up to 64 letters, digits, '.', '_', or '-', starting with a letter or digit", spec.Name)
	}
	if err := model.ValidateReservedName("project", spec.Name); err != nil {
		return err
	}
	if spec.Name == model.ProbeHostsProject {
		return fmt.Errorf("invalid name %q: the scheduled host probes run in the project of that name", spec.Name)
	}
	if spec.From != "" && !state.IsValidPathElement(spec.From) {
		return fmt.Errorf("invalid from %q: want a project name", spec.From)
	}
	if !filepath.IsAbs(spec.Directory) {
		return fmt.Errorf("invalid directory %q: want the absolute path of the directory the jobs run in", spec.Directory)
	}
	if err := schedulefile.ValidateNotify(spec.Notify); err != nil {
		return err
	}
	_, err := spec.when()
	return err
}

const header = `# Queues of this state directory that rotari web runs on a schedule, unless
# started with --allow-exec=false. The jobs of [[schedule]] NAME are in
# schedules/NAME.yaml here, as rotari export writes them; each round imports
# them into the project NAME and runs it. The Web UI's Scheduled page edits
# this file; it saves it in this layout, without comments of its own.
#
# Keys of a [[schedule]]:
#   name      unique; letters, digits, '.', '_', '-'
#   enabled   false keeps it from running (default true)
#   at        one round a day at this time of this host, "02:00"; or
#   interval  from one round's start to the next, "6h", at least "10m"
#   directory where the jobs run, an absolute path
#   notify    "always" or "never" instead of what notifications.toml selects
#             of a round's end
#   from      the project whose queue was scheduled
`

func parse(data []byte) ([]Spec, error) {
	var raw struct {
		Schedule []Spec `toml:"schedule"`
	}
	metadata, err := toml.NewDecoder(bytes.NewReader(data)).Decode(&raw)
	if err != nil {
		return nil, err
	}
	if undecoded := metadata.Undecoded(); len(undecoded) > 0 {
		return nil, fmt.Errorf("unknown key %s", undecoded[0])
	}
	seen := map[string]bool{}
	for index, spec := range raw.Schedule {
		if err := spec.validate(); err != nil {
			return nil, fmt.Errorf("schedule %d (%q): %w", index+1, spec.Name, err)
		}
		if seen[spec.Name] {
			return nil, fmt.Errorf("schedule %q is defined twice", spec.Name)
		}
		seen[spec.Name] = true
	}
	return raw.Schedule, nil
}

func marshal(specs []Spec) []byte {
	var out strings.Builder
	out.WriteString(header)
	for _, spec := range specs {
		fmt.Fprintf(&out, "\n[[schedule]]\nname = %s\n", strconv.Quote(spec.Name))
		if !spec.on() {
			out.WriteString("enabled = false\n")
		}
		for _, key := range []struct{ name, value string }{{"at", spec.At}, {"interval", spec.Interval}, {"directory", spec.Directory}, {"notify", spec.Notify}, {"from", spec.From}} {
			if key.value != "" {
				fmt.Fprintf(&out, "%s = %s\n", key.name, strconv.Quote(key.value))
			}
		}
	}
	return []byte(out.String())
}

// Path is the schedules file of baseDir.
func Path(baseDir string) string { return filepath.Join(baseDir, FileName) }

// JobsPath is the manifest with the jobs of the schedule name.
func JobsPath(baseDir, name string) string {
	return filepath.Join(baseDir, jobsDir, name+".yaml")
}

// load reads baseDir's schedules, none when it has no file.
func load(baseDir string) ([]Spec, []byte, error) {
	data, err := schedulefile.Read(Path(baseDir), maxFileSize)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	specs, err := parse(data)
	if err != nil {
		return nil, data, fmt.Errorf("%s: %w", Path(baseDir), err)
	}
	return specs, data, nil
}

// loadJobs reads the jobs of the schedule name.
func loadJobs(baseDir, name string) (workflow.Manifest, error) {
	data, err := schedulefile.Read(JobsPath(baseDir, name), maxJobsSize)
	if err != nil {
		return workflow.Manifest{}, fmt.Errorf("cannot read the schedule's jobs: %w", err)
	}
	manifest, err := workflow.Decode(bytes.NewReader(data), "yaml")
	if err != nil {
		return workflow.Manifest{}, fmt.Errorf("%s: %w", JobsPath(baseDir, name), err)
	}
	return manifest, nil
}

var (
	// ErrOwnComments says a save would drop comments that the caller has
	// not agreed to drop.
	ErrOwnComments = errors.New(FileName + " holds comments that saving drops")
	// ErrExists says that a schedule of the name exists already.
	ErrExists = errors.New("a schedule of this name exists")
	// ErrUnknown says that there is no schedule of the name.
	ErrUnknown = errors.New("no such schedule")
)

// edit replaces baseDir's schedules with what change makes of them, one edit
// at a time, and then removes the files no schedule needs any more.
func edit(baseDir string, dropComments bool, change func([]Spec) ([]Spec, error), unneeded ...string) error {
	dir := filepath.Join(baseDir, jobsDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	lock, err := lease.Hold(filepath.Join(dir, "edit.lock"), 0o600, lockWait)
	if err != nil {
		return fmt.Errorf("another edit of %s is under way: %w", Path(baseDir), err)
	}
	defer lock.Close()
	specs, data, err := load(baseDir)
	if err != nil {
		return err
	}
	if !dropComments && schedulefile.OwnComments(data, marshal(specs)) {
		return ErrOwnComments
	}
	specs, err = change(specs)
	if err != nil {
		return err
	}
	content := marshal(specs)
	if _, err := parse(content); err != nil {
		return err
	}
	if err := writePrivate(baseDir, FileName, content); err != nil {
		return err
	}
	for _, path := range unneeded {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// writePrivate replaces a file that Read accepts.
func writePrivate(dir, name string, content []byte) error {
	path, err := fileops.Replace(dir, name, bytes.NewReader(content))
	if err != nil {
		return err
	}
	return os.Chmod(path, 0o600)
}
