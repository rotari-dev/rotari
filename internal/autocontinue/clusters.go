package autocontinue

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
	"time"

	"github.com/BurntSushi/toml"

	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/schedulefile"
	"github.com/rotari-dev/rotari/internal/trustedfile"
)

// FileName is the clusters' file in the global config directory.
const FileName = "clusters.toml"

const (
	// DefaultInterval is how long a cluster waits from one check to the next.
	DefaultInterval = 5 * time.Minute
	// MinInterval bounds the interval from below: each check logs in.
	MinInterval = time.Minute
	// DefaultRotari is the remote command when a cluster names none.
	DefaultRotari = "rotari"

	maxFileSize = 1 << 20
)

var (
	clusterName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)
	// sshDestination is a host or user@host. It never begins with a dash,
	// which ssh would read as an option.
	sshDestination = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._@-]{0,254}$`)
)

// Cluster is one [[cluster]] of the file: a host on which interrupted runs
// are continued.
type Cluster struct {
	Name    string
	Enabled bool
	// Host is what follows ssh on a command line.
	Host string
	// Rotari is the rotari command there.
	Rotari string
	// MasterDir is ROTARI_MASTERDIR there, "" to leave it as ssh sets it.
	MasterDir string
	Interval  time.Duration
	// At is the time of day of a daily check, in place of Interval.
	At string
}

// When is when the cluster is checked.
func (cluster Cluster) When() periodic.When {
	if cluster.At != "" {
		return periodic.When{At: cluster.At}
	}
	return periodic.When{Every: cluster.Interval}
}

// Spec is a cluster as written: a [[cluster]] table of the file, and what
// the Web UI sends and receives. Unset values take their defaults.
type Spec struct {
	Name      string `toml:"name" json:"name"`
	Enabled   *bool  `toml:"enabled" json:"enabled,omitempty"`
	Host      string `toml:"host" json:"host"`
	Rotari    string `toml:"rotari" json:"rotari,omitempty"`
	MasterDir string `toml:"masterdir" json:"masterdir,omitempty"`
	Interval  string `toml:"interval" json:"interval,omitempty"`
	At        string `toml:"at" json:"at,omitempty"`
}

// Spec is the cluster as written, every value given.
func (cluster Cluster) Spec() Spec {
	enabled := cluster.Enabled
	return Spec{Name: cluster.Name, Enabled: &enabled, Host: cluster.Host, Rotari: cluster.Rotari, MasterDir: cluster.MasterDir, Interval: schedulefile.Interval(cluster.When()), At: cluster.At}
}

// address tells where a check goes, so that what an earlier one found is
// forgotten once it goes elsewhere.
func (cluster Cluster) address() string {
	return strings.Join([]string{cluster.Host, cluster.Rotari, cluster.MasterDir}, "\n")
}

func (entry Spec) cluster() (Cluster, error) {
	cluster := Cluster{
		Name: entry.Name, Enabled: entry.Enabled == nil || *entry.Enabled, Host: entry.Host,
		Rotari: entry.Rotari, MasterDir: entry.MasterDir,
	}
	if cluster.Rotari == "" {
		cluster.Rotari = DefaultRotari
	}
	if !clusterName.MatchString(cluster.Name) {
		return cluster, fmt.Errorf("invalid name %q: want up to 64 letters, digits, '.', '_', or '-', starting with a letter or digit", cluster.Name)
	}
	if !sshDestination.MatchString(cluster.Host) {
		return cluster, fmt.Errorf("invalid host %q: want what you type after ssh, a host or user@host; put a port or other options in ~/.ssh/config", cluster.Host)
	}
	for _, value := range []struct{ key, text string }{{"rotari", cluster.Rotari}, {"masterdir", cluster.MasterDir}} {
		if len(value.text) > 4096 || strings.ContainsFunc(value.text, func(r rune) bool { return r < ' ' || r == 0x7f }) {
			return cluster, fmt.Errorf("invalid %s %q: it holds a control character or is too long", value.key, value.text)
		}
	}
	if strings.HasPrefix(cluster.Rotari, "-") {
		return cluster, fmt.Errorf("invalid rotari %q: want a command name or a path", cluster.Rotari)
	}
	if cluster.MasterDir != "" && !strings.HasPrefix(cluster.MasterDir, "/") && !strings.HasPrefix(cluster.MasterDir, "~/") {
		return cluster, fmt.Errorf("invalid masterdir %q: want an absolute path or one that starts with ~/", cluster.MasterDir)
	}
	when, err := schedulefile.When(entry.Interval, entry.At, DefaultInterval, MinInterval)
	cluster.Interval, cluster.At = when.Every, when.At
	return cluster, err
}

// FromSpecs reads written clusters with their defaults and validates them.
func FromSpecs(specs []Spec) ([]Cluster, error) {
	clusters := make([]Cluster, 0, len(specs))
	seen := map[string]bool{}
	for index, entry := range specs {
		cluster, err := entry.cluster()
		if err != nil {
			label := fmt.Sprintf("cluster %d", index+1)
			if entry.Name != "" {
				label = fmt.Sprintf("cluster %q", entry.Name)
			}
			return nil, fmt.Errorf("%s: %w", label, err)
		}
		if seen[cluster.Name] {
			return nil, fmt.Errorf("cluster %q is defined twice", cluster.Name)
		}
		seen[cluster.Name] = true
		clusters = append(clusters, cluster)
	}
	return clusters, nil
}

// Parse reads a clusters file's content; an unknown key is an error.
func Parse(data []byte) ([]Cluster, error) {
	var raw struct {
		Cluster []Spec `toml:"cluster"`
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
	return FromSpecs(raw.Cluster)
}

const header = `# Clusters on which rotari web continues interrupted runs, unless started
# with --allow-exec=false. Every interval it runs, for each [[cluster]],
# ssh HOST rotari continue --all. The Web UI's Scheduled page edits this file;
# it saves it in this layout, without comments of its own.
#
# Keys of a [[cluster]]:
#   name       unique; letters, digits, '.', '_', '-'
#   enabled    false keeps it from being checked (default true)
#   host       what you type after ssh; it must log in without a prompt
#   rotari     the rotari command there (default "rotari"), such as
#              "~/.local/bin/rotari" when ssh does not find it
#   masterdir  ROTARI_MASTERDIR there, when your runs use one
#   interval   from one check to the next (default "5m"); or
#   at         one check a day at this time of this host, "02:00"
`

// Marshal writes clusters in the layout the Web UI saves, defaults left out.
func Marshal(clusters []Cluster) []byte {
	var out strings.Builder
	out.WriteString(header)
	for _, cluster := range clusters {
		fmt.Fprintf(&out, "\n[[cluster]]\nname = %s\n", strconv.Quote(cluster.Name))
		if !cluster.Enabled {
			out.WriteString("enabled = false\n")
		}
		fmt.Fprintf(&out, "host = %s\n", strconv.Quote(cluster.Host))
		if cluster.Rotari != DefaultRotari {
			fmt.Fprintf(&out, "rotari = %s\n", strconv.Quote(cluster.Rotari))
		}
		if cluster.MasterDir != "" {
			fmt.Fprintf(&out, "masterdir = %s\n", strconv.Quote(cluster.MasterDir))
		}
		if cluster.At != "" {
			fmt.Fprintf(&out, "at = %s\n", strconv.Quote(cluster.At))
		} else if cluster.Interval != DefaultInterval {
			fmt.Fprintf(&out, "interval = %s\n", strconv.Quote(schedulefile.FormatDuration(cluster.Interval)))
		}
	}
	return []byte(out.String())
}

// readFile reads the clusters file at path, refusing one that another OS
// user could have written: it says which commands run as this user, and
// where. A missing file satisfies errors.Is(err, os.ErrNotExist).
func readFile(path string) ([]byte, error) {
	file, err := trustedfile.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileSize {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, maxFileSize)
	}
	return data, nil
}

func load(path string) ([]Cluster, error) {
	data, err := readFile(path)
	if err != nil {
		return nil, err
	}
	clusters, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return clusters, nil
}

var (
	// ErrChanged says the file changed since the revision a save names.
	ErrChanged = errors.New(FileName + " changed since it was read")
	// ErrOwnComments says a save would drop comments that the caller has
	// not agreed to drop.
	ErrOwnComments = errors.New(FileName + " holds comments that saving drops")
)

// SaveSpecs replaces the clusters in the file at path with specs when it is
// still at revision ("" for a file that does not exist yet) and, when it
// holds comments of its own, only if dropComments.
func SaveSpecs(path, revision string, specs []Spec, dropComments bool) error {
	clusters, err := FromSpecs(specs)
	if err != nil {
		return err
	}
	data, err := readFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		if revision != "" {
			return fmt.Errorf("%w: it no longer exists", ErrChanged)
		}
	case err != nil:
		return err
	case schedulefile.Revision(data) != revision:
		return ErrChanged
	case !dropComments:
		existing, _ := Parse(data)
		if schedulefile.OwnComments(data, Marshal(existing)) {
			return ErrOwnComments
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	written, err := fileops.Replace(dir, filepath.Base(path), bytes.NewReader(Marshal(clusters)))
	if err != nil {
		return err
	}
	return os.Chmod(written, 0o600)
}
