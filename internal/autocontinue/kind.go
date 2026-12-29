package autocontinue

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/rotari-dev/rotari/internal/fileops"
	"github.com/rotari-dev/rotari/internal/lease"
	"github.com/rotari-dev/rotari/internal/periodic"
	"github.com/rotari-dev/rotari/internal/schedulefile"
)

// KindName is the name of clusters among the kinds of periodic work.
const KindName = "clusters"

const (
	stateFileName = "clusters.json"
	lockFileName  = "clusters.lock"
	// checkTimeout bounds one check, which also starts the supervisors.
	checkTimeout = 2 * time.Minute
	// maxOutput bounds what is kept of a check's output.
	maxOutput = 4 << 20
	// maxError bounds an error taken from a check's output.
	maxError = 300
	// continuedKept is how many continued runs are remembered per cluster.
	continuedKept = 20
)

// record is what is kept of one cluster between checks.
type record struct {
	periodic.Record
	// Address is the cluster's address() the rest was found at.
	Address string `json:"address"`
	// Report is what the newest check that was answered found.
	Report *Report `json:"report,omitempty"`
	// Continued are the runs continued so far, newest first.
	Continued []Continued `json:"continued,omitempty"`
}

// Continued is a run a check continued.
type Continued struct {
	At      time.Time `json:"at"`
	Project string    `json:"project"`
	RunID   string    `json:"run_id"`
}

type stateFile struct {
	Version  int               `json:"version"`
	Clusters map[string]record `json:"clusters"`
}

// Kind is the clusters as periodic work.
type Kind struct {
	path, stateDir string
	check          func(context.Context, Cluster) (Report, error)
	// Logf, when set, says what a check continued or that it failed.
	Logf func(format string, args ...any)
}

// NewKind returns the clusters of the file at path, whose checks are
// recorded in stateDir.
func NewKind(path, stateDir string) *Kind {
	return &Kind{path: path, stateDir: stateDir, check: checkOverSSH}
}

// Name implements periodic.Kind.
func (kind *Kind) Name() string { return KindName }

// Scopes implements periodic.Kind: the one clusters file.
func (kind *Kind) Scopes() []string { return []string{kind.path} }

// On implements periodic.Kind.
func (kind *Kind) On(string) int {
	clusters, err := load(kind.path)
	if err != nil {
		return 0
	}
	on := 0
	for _, cluster := range clusters {
		if cluster.Enabled {
			on++
		}
	}
	return on
}

func (kind *Kind) logf(format string, args ...any) {
	if kind.Logf != nil {
		kind.Logf(format, args...)
	}
}

func (kind *Kind) loadRecords() (map[string]record, error) {
	path := filepath.Join(kind.stateDir, stateFileName)
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]record{}, nil
	}
	if err != nil {
		return nil, err
	}
	var file stateFile
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if file.Clusters == nil {
		file.Clusters = map[string]record{}
	}
	return file.Clusters, nil
}

// recordOf is what records hold of cluster, nothing once it is elsewhere.
func recordOf(records map[string]record, cluster Cluster) record {
	if found := records[cluster.Name]; found.Address == cluster.address() {
		return found
	}
	return record{Address: cluster.address()}
}

// settle notes in records since when each cluster has its time of day,
// forgets the clusters that are gone, and says whether that changed any.
func settle(clusters []Cluster, records map[string]record, now time.Time) bool {
	any := false
	for _, cluster := range clusters {
		current := recordOf(records, cluster)
		settled, changed := current.Settle(cluster.When(), cluster.Enabled, now)
		if changed {
			current.Record = settled
			records[cluster.Name] = current
			any = true
		}
	}
	for name := range records {
		if !slices.ContainsFunc(clusters, func(cluster Cluster) bool { return cluster.Name == name }) {
			delete(records, name)
			any = true
		}
	}
	return any
}

func dueClusters(clusters []Cluster, records map[string]record, now time.Time) []Cluster {
	var due []Cluster
	for _, cluster := range clusters {
		if cluster.Enabled && recordOf(records, cluster).Due(cluster.When(), now) {
			due = append(due, cluster)
		}
	}
	return due
}

// Pass implements periodic.Kind: it checks every due cluster, all at once,
// under a lock that keeps a second server from checking them too.
func (kind *Kind) Pass(_ string, now time.Time) string {
	clusters, err := load(kind.path)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		return err.Error()
	}
	records, err := kind.loadRecords()
	if err != nil {
		return err.Error()
	}
	if !settle(clusters, records, now) && len(dueClusters(clusters, records, now)) == 0 {
		return ""
	}
	if err := os.MkdirAll(kind.stateDir, 0o700); err != nil {
		return err.Error()
	}
	lock, err := lease.Hold(filepath.Join(kind.stateDir, lockFileName), 0o600, 0)
	if errors.Is(err, lease.ErrHeld) {
		return "" // another server is checking
	}
	if err != nil {
		return err.Error()
	}
	defer lock.Close()
	// Decide again under the lock: another server may have checked.
	if records, err = kind.loadRecords(); err != nil {
		return err.Error()
	}
	settle(clusters, records, now)
	due := dueClusters(clusters, records, now)
	checked := make([]record, len(due))
	var wait sync.WaitGroup
	for index, cluster := range due {
		wait.Go(func() { checked[index] = kind.checkOne(cluster, recordOf(records, cluster), now) })
	}
	wait.Wait()
	kept := make(map[string]record, len(clusters))
	for _, cluster := range clusters {
		kept[cluster.Name] = recordOf(records, cluster)
	}
	for index, cluster := range due {
		kept[cluster.Name] = checked[index]
	}
	data, err := json.MarshalIndent(stateFile{Version: 1, Clusters: kept}, "", "  ")
	if err == nil {
		_, err = fileops.Replace(kind.stateDir, stateFileName, bytes.NewReader(append(data, '\n')))
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

func (kind *Kind) checkOne(cluster Cluster, current record, now time.Time) record {
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	report, err := kind.check(ctx, cluster)
	if err != nil {
		current.LastTriedAt, current.Error = now, err.Error()
		kind.logf("cluster %s: %v", cluster.Name, err)
		return current
	}
	current.Record = current.Started(now, "")
	current.Report = &report
	var continued []Continued
	for _, run := range report.Runs {
		if run.Status == StatusContinued {
			continued = append(continued, Continued{At: now, Project: run.Project, RunID: run.RunID})
			kind.logf("cluster %s: continued run %s of project %s", cluster.Name, printable(run.RunID), printable(run.Project))
		}
	}
	current.Continued = append(continued, current.Continued...)
	current.Continued = current.Continued[:min(len(current.Continued), continuedKept)]
	return current
}

// remoteCommand is the shell command a check runs on the cluster.
func remoteCommand(cluster Cluster) string {
	command := "exec "
	if cluster.MasterDir != "" {
		command += "env ROTARI_MASTERDIR=" + quoteRemote(cluster.MasterDir) + " "
	}
	return command + quoteRemote(cluster.Rotari) + " continue --all --json"
}

// quoteRemote quotes text for the remote shell, leaving a leading ~/ to be
// the home directory there.
func quoteRemote(text string) string {
	quote := func(text string) string { return "'" + strings.ReplaceAll(text, "'", `'"'"'`) + "'" }
	if rest, ok := strings.CutPrefix(text, "~/"); ok {
		return `"$HOME"/` + quote(rest)
	}
	return quote(text)
}

// limitedBuffer keeps the first maxOutput bytes written to it.
type limitedBuffer struct{ bytes.Buffer }

func (buffer *limitedBuffer) Write(data []byte) (int, error) {
	if room := maxOutput - buffer.Len(); room > 0 {
		buffer.Buffer.Write(data[:min(len(data), room)])
	}
	return len(data), nil
}

// checkOverSSH runs a pass on cluster. No answer is an error, never a report
// without interrupted runs.
func checkOverSSH(ctx context.Context, cluster Cluster) (Report, error) {
	// The user's own ssh is found on PATH, as their shell would find it.
	command := exec.CommandContext(ctx, "ssh", "-T", "-o", "BatchMode=yes", "-o", "ConnectTimeout=20", "-o", "LogLevel=ERROR", "--", cluster.Host, remoteCommand(cluster)) // NOSONAR: ssh comes from the user's PATH by design.
	var stdout, stderr limitedBuffer
	command.Stdout, command.Stderr = &stdout, &stderr
	// A connection the user's ssh config keeps open for sharing holds the
	// output open after ssh has ended.
	command.WaitDelay = 2 * time.Second
	err := command.Run()
	if report, ok := parseReport(stdout.Bytes()); ok {
		return report, nil
	}
	if ctx.Err() != nil {
		return Report{}, fmt.Errorf("could not check: no answer within %s", schedulefile.FormatDuration(checkTimeout))
	}
	said := lastLine(stderr.String())
	if said == "" {
		said = lastLine(stdout.String())
	}
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit) && exit.ExitCode() == 127:
		return Report{}, fmt.Errorf("could not check: ssh does not find %s there; give its full path: %s", cluster.Rotari, said)
	case errors.As(err, &exit) && exit.ExitCode() == 255:
		return Report{}, fmt.Errorf("could not check: ssh failed; ssh %s must log in without a prompt: %s", cluster.Host, said)
	case err != nil && said != "":
		return Report{}, fmt.Errorf("could not check: rotari continue --all failed there (%v): %s", err, said)
	case err != nil:
		return Report{}, fmt.Errorf("could not check: %w", err)
	}
	return Report{}, fmt.Errorf("could not check: rotari continue --all gave no report: %s", said)
}

// parseReport finds the report in a check's output, which the remote shell's
// startup files may have written to before.
func parseReport(output []byte) (Report, bool) {
	lines := bytes.Split(bytes.TrimSpace(output), []byte("\n"))
	var report Report
	if err := json.Unmarshal(lines[len(lines)-1], &report); err != nil || report.SchemaVersion != reportVersion || report.Runs == nil {
		return Report{}, false
	}
	return report, true
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return printable(lines[len(lines)-1])
}

// printable is text from another host as an error or a log may hold it.
func printable(text string) string {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(text, "?")))
	if runes := []rune(text); len(runes) > maxError {
		return string(runes[:maxError]) + "..."
	}
	return text
}

// Status is a cluster with what its checks found.
type Status struct {
	Spec
	record
	// NextRoundAt is when its next check falls due, zero while it is off.
	NextRoundAt time.Time `json:"next_round_at,omitzero"`
}

// Overview is the clusters file and its clusters' status, for the Web UI.
type Overview struct {
	Path string `json:"path"`
	// Revision is the file's content hash, which a save must name, "" for
	// a file that does not exist.
	Revision string `json:"revision,omitempty"`
	// Problem is why the file or the checks' records cannot be read.
	Problem  string   `json:"problem,omitempty"`
	Clusters []Status `json:"clusters"`
}

// Path is the clusters file.
func (kind *Kind) Path() string { return kind.path }

// Inspect reads the clusters file and what is recorded of its clusters.
func (kind *Kind) Inspect(now time.Time) Overview {
	overview := Overview{Path: kind.path, Clusters: []Status{}}
	data, err := readFile(kind.path)
	if errors.Is(err, os.ErrNotExist) {
		return overview
	}
	if err != nil {
		overview.Problem = err.Error()
		return overview
	}
	overview.Revision = schedulefile.Revision(data)
	clusters, err := Parse(data)
	if err != nil {
		overview.Problem = fmt.Sprintf("%s: %v", kind.path, err)
		return overview
	}
	records, err := kind.loadRecords()
	if err != nil {
		overview.Problem = err.Error()
	}
	for _, cluster := range clusters {
		current := recordOf(records, cluster)
		status := Status{Spec: cluster.Spec(), record: current}
		if cluster.Enabled {
			status.NextRoundAt = current.Next(cluster.When(), now)
		}
		overview.Clusters = append(overview.Clusters, status)
	}
	return overview
}
