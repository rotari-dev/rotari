package autocontinue

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeClusters(t *testing.T, text string) (*Kind, string) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, FileName)
	if text != "" {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return NewKind(path, filepath.Join(dir, "master")), path
}

// What the Web UI saves reads back the same, and a value that ssh or the
// remote shell could take for something else is refused.
func TestClustersFile(t *testing.T) {
	off := false
	specs := []Spec{
		{Name: "a", Host: "login1"},
		{Name: "b", Host: "me@login.example", Enabled: &off, Rotari: "~/bin/rotari", MasterDir: "/work/m", Interval: "1h"},
	}
	clusters, err := FromSpecs(specs)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Parse(Marshal(clusters))
	if err != nil || !slices.Equal(again, clusters) {
		t.Fatalf("read back %+v, %v; want %+v", again, err, clusters)
	}
	if first := clusters[0]; !first.Enabled || first.Rotari != "rotari" || first.Interval != DefaultInterval {
		t.Errorf("defaults = %+v", first)
	}
	for _, bad := range []Spec{
		{Name: "a"}, {Host: "h"}, {Name: "a", Host: "-oProxyCommand=x"}, {Name: "a", Host: "h x"},
		{Name: "a", Host: "h", Rotari: "-x"}, {Name: "a", Host: "h", Rotari: "a\nb"},
		{Name: "a", Host: "h", MasterDir: "relative"}, {Name: "a", Host: "h", Interval: "10s"}, {Name: "a", Host: "h", Interval: "soon"},
	} {
		if _, err := FromSpecs([]Spec{bad}); err == nil {
			t.Errorf("%+v was accepted", bad)
		}
	}
	if _, err := FromSpecs([]Spec{specs[0], specs[0]}); err == nil {
		t.Error("a name given twice was accepted")
	}
	if _, err := Parse([]byte("[[cluster]]\nname = \"a\"\nhost = \"h\"\nport = 22\n")); err == nil {
		t.Error("an unknown key was accepted")
	}
}

func TestSaveKeepsWhatItDidNotRead(t *testing.T) {
	kind, path := writeClusters(t, "")
	specs := []Spec{{Name: "a", Host: "h"}}
	if err := SaveSpecs(path, "", specs, false); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v, %v", info, err)
	}
	revision := kind.Inspect(time.Now()).Revision
	if err := SaveSpecs(path, "", specs, false); !errors.Is(err, ErrChanged) {
		t.Errorf("a save over an unread file = %v", err)
	}
	if err := SaveSpecs(path, revision, specs, false); err != nil {
		t.Errorf("a save over rotari's own comments = %v", err)
	}
	if err := os.WriteFile(path, []byte("# mine\n[[cluster]]\nname = \"a\"\nhost = \"h\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	revision = kind.Inspect(time.Now()).Revision
	if err := SaveSpecs(path, revision, specs, false); !errors.Is(err, ErrOwnComments) {
		t.Errorf("a save over a comment = %v", err)
	}
	if err := SaveSpecs(path, revision, specs, true); err != nil {
		t.Error(err)
	}
	if err := os.Chmod(path, 0o666); err != nil {
		t.Fatal(err)
	}
	if problem := kind.Pass("", time.Now()); !strings.Contains(problem, FileName) {
		t.Errorf("a file others can write was used: %q", problem)
	}
}

// Each due cluster is checked once; one that fails keeps what its last
// answer said and is tried again later, and one moved elsewhere starts anew.
func TestPassChecksDueClusters(t *testing.T) {
	kind, path := writeClusters(t, `
[[cluster]]
name = "good"
host = "good"
[[cluster]]
name = "bad"
host = "bad"
[[cluster]]
name = "off"
host = "off"
enabled = false
`)
	var mu sync.Mutex
	var checked []string
	failing := map[string]bool{"bad": true}
	kind.check = func(_ context.Context, cluster Cluster) (Report, error) {
		mu.Lock()
		defer mu.Unlock()
		checked = append(checked, cluster.Host)
		if failing[cluster.Host] {
			return Report{}, errors.New("no route")
		}
		return Report{SchemaVersion: reportVersion, Runs: []Run{
			{Project: "p", RunID: fmt.Sprintf("r%d", len(checked)), Status: StatusContinued},
			{Project: "p", RunID: "left", Status: StatusRefused},
		}}, nil
	}
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	pass := func(after time.Duration, want ...string) []Status {
		t.Helper()
		checked = nil
		if problem := kind.Pass("", now.Add(after)); problem != "" {
			t.Fatal(problem)
		}
		slices.Sort(checked)
		if !slices.Equal(checked, want) {
			t.Fatalf("after %s checked %v, want %v", after, checked, want)
		}
		return kind.Inspect(now.Add(after)).Clusters
	}
	if on := kind.On(""); on != 2 {
		t.Errorf("%d on, want 2", on)
	}
	statuses := pass(0, "bad", "good")
	if good := statuses[0]; good.Error != "" || len(good.Continued) != 1 || len(good.Report.Runs) != 2 || !good.NextRoundAt.Equal(now.Add(5*time.Minute)) {
		t.Errorf("good = %+v", good)
	}
	if bad := statuses[1]; bad.Error != "no route" || bad.Report != nil {
		t.Errorf("bad = %+v", bad)
	}
	pass(time.Minute)
	failing["good"] = true
	statuses = pass(5*time.Minute, "good")
	if good := statuses[0]; good.Error == "" || good.Report == nil || len(good.Continued) != 1 {
		t.Errorf("a failed check lost the last answer: %+v", good)
	}
	failing = map[string]bool{}
	statuses = pass(15*time.Minute, "bad", "good")
	if good := statuses[0]; good.Error != "" || len(good.Continued) != 2 {
		t.Errorf("good after it answered again = %+v", good)
	}
	if err := SaveSpecs(path, kind.Inspect(now).Revision, []Spec{{Name: "good", Host: "moved"}}, true); err != nil {
		t.Fatal(err)
	}
	if moved := kind.Inspect(now).Clusters[0]; moved.Report != nil || len(moved.Continued) != 0 {
		t.Errorf("a moved cluster keeps the old one's record: %+v", moved)
	}
	pass(16*time.Minute, "moved")
}

// The remote shell runs the command given, whatever characters it holds, in
// the home directory there for ~/.
func TestRemoteCommandIsQuoted(t *testing.T) {
	home := filepath.Join(t.TempDir(), "it's home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "ro $(x)'tari"), []byte("#!/bin/sh\necho \"$ROTARI_MASTERDIR|$*\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	command := exec.Command("sh", "-c", remoteCommand(Cluster{Rotari: "~/ro $(x)'tari", MasterDir: "~/m;d"}))
	command.Env = append(os.Environ(), "HOME="+home)
	out, err := command.CombinedOutput()
	if want := home + "/m;d|continue --all --json\n"; err != nil || string(out) != want {
		t.Errorf("ran %q, %v; want %q", out, err, want)
	}
}

// No answer is an error that says what to do, never a report without runs,
// and what the remote shell prints first does not hide the report.
func TestCheckOverSSH(t *testing.T) {
	const report = `{"schema_version":1,"host":"h","runs":[]}`
	for _, test := range []struct{ name, script, want string }{
		{"report", "echo welcome; echo '" + report + "'", ""},
		{"runs left", "echo '" + report + "'; exit 1", ""},
		{"shared connection stays open", "echo '" + report + "'; sleep 30 & exit 0", ""},
		{"no login", "echo 'Permission denied' >&2; exit 255", "log in without a prompt: Permission denied"},
		{"no rotari", "echo 'sh: rotari: not found' >&2; exit 127", "give its full path"},
		{"old rotari", `printf 'flag provided but not defined: -all\033[2J\n' >&2; exit 2`, "not defined: -all [2J"},
		{"silence", "exit 0", "gave no report"},
		{"another JSON", `echo '{"x":1}'`, "gave no report"},
	} {
		t.Run(test.name, func(t *testing.T) {
			bin := t.TempDir()
			if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\n"+test.script+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			got, err := checkOverSSH(context.Background(), Cluster{Host: "h", Rotari: "rotari"})
			switch {
			case test.want == "" && (err != nil || got.Host != "h"):
				t.Errorf("report = %+v, %v", got, err)
			case test.want != "" && (err == nil || !strings.Contains(err.Error(), test.want)):
				t.Errorf("error = %v, want %q", err, test.want)
			}
		})
	}
}

// A cluster taken out of the file is forgotten: added again, it does not make
// up for a time of day that passed meanwhile.
func TestClusterTakenOutIsForgotten(t *testing.T) {
	daily := "[[cluster]]\nname = \"c\"\nhost = \"c\"\nat = \"02:00\"\n"
	kind, path := writeClusters(t, daily)
	checks := 0
	kind.check = func(context.Context, Cluster) (Report, error) {
		checks++
		return Report{SchemaVersion: reportVersion}, nil
	}
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.Local)
	for _, step := range []struct {
		text       string
		days, want int
	}{{daily, 0, 0}, {daily, 1, 1}, {"", 2, 1}, {daily, 5, 1}, {daily, 6, 2}} {
		if err := os.WriteFile(path, []byte(step.text), 0o600); err != nil {
			t.Fatal(err)
		}
		if problem := kind.Pass("", now.AddDate(0, 0, step.days)); problem != "" || checks != step.want {
			t.Errorf("day %d: %d checks, %q; want %d", step.days, checks, problem, step.want)
		}
	}
}
