package jobstatus

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/hostprobe"
	"github.com/rotari-dev/rotari/internal/state"
)

func probeWith(requirements ...hostprobe.Verdict) AttemptProbe {
	return AttemptProbe{Name: "p.json", Report: &hostprobe.Report{SchemaVersion: hostprobe.SchemaVersion, Requirements: requirements}}
}

func TestProbeVerdict(t *testing.T) {
	gpus := hostprobe.Verdict{Kind: "gpus", Want: "1", Have: "0 usable"}
	free := hostprobe.Verdict{Kind: "free", Path: "/scratch", Want: "1 GiB", Have: "10 MiB free"}
	met := hostprobe.Verdict{Kind: "gpus", Want: "1", Have: "1 usable", Met: true}
	unreadable := AttemptProbe{Name: "bad.json", Error: "invalid probe report"}
	for _, test := range []struct {
		name   string
		probes []AttemptProbe
		want   string
	}{
		{"none", nil, ""},
		{"all met", []AttemptProbe{probeWith(met), probeWith()}, "ok"},
		{"the latest failure", []AttemptProbe{probeWith(gpus), probeWith(met), probeWith(gpus, free)}, "FAIL " + gpus.String() + "; " + free.String()},
		{"a failure before a met report", []AttemptProbe{probeWith(gpus), probeWith(met)}, "FAIL " + gpus.String()},
		{"an unreadable report", []AttemptProbe{probeWith(met), unreadable}, "unreadable report"},
		{"a failure is not hidden by an unreadable report", []AttemptProbe{probeWith(gpus), unreadable}, "FAIL " + gpus.String()},
	} {
		if got := ProbeVerdict(test.probes); got != test.want {
			t.Errorf("%s: ProbeVerdict = %q, want %q", test.name, got, test.want)
		}
	}
}

func TestReadProbesKeepsUnreadableReportsAsErrors(t *testing.T) {
	jobDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(jobDir, "command.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 22, 5, 0, 0, 0, time.UTC)
	for i, data := range []string{`{"schema_version":1,"host":"gpu12"}`, `{"schema_version":99}`, `not json`} {
		if _, err := state.WriteAttemptProbe(jobDir, at.Add(time.Duration(i)*time.Second), 100, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	probes, err := ReadProbes(jobDir)
	if err != nil || len(probes) != 3 {
		t.Fatalf("ReadProbes = %+v, %v; want three entries", probes, err)
	}
	if probes[0].Report == nil || probes[0].Report.Host != "gpu12" || probes[0].Error != "" {
		t.Errorf("first probe = %+v, want gpu12's report", probes[0])
	}
	for _, probe := range probes[1:] {
		if probe.Report != nil || probe.Error == "" {
			t.Errorf("probe %s = %+v, want an error entry", probe.Name, probe)
		}
	}
}

func TestProbeLinesCountGPUsAndKeepErrors(t *testing.T) {
	usable := func(n int) AttemptProbe {
		return AttemptProbe{Name: "p.json", Report: &hostprobe.Report{SchemaVersion: hostprobe.SchemaVersion, Host: "gpu12", GPUs: hostprobe.GPUs{Usable: &n}}}
	}
	lines := ProbeLines([]AttemptProbe{usable(1), usable(2), {Name: "bad.json", Error: "invalid probe report"}})
	for i, want := range []string{"on gpu12, 1 GPU usable", "on gpu12, 2 GPUs usable", "bad.json: unreadable (invalid probe report)"} {
		if i >= len(lines) || !strings.HasSuffix(lines[i], want) {
			t.Errorf("ProbeLines = %q, want line %d ending %q", lines, i, want)
		}
	}
}

func TestFewestGPUsSeen(t *testing.T) {
	usable := func(count int) AttemptProbe {
		return AttemptProbe{Report: &hostprobe.Report{GPUs: hostprobe.GPUs{Usable: &count}}}
	}
	two := 2
	unknown := AttemptProbe{Report: &hostprobe.Report{}}
	unreadable := AttemptProbe{Error: "bad"}
	for _, test := range []struct {
		name      string
		allocated *int
		probes    []AttemptProbe
		want      int
		ok        bool
	}{
		{"fewer", &two, []AttemptProbe{usable(2), usable(1), usable(0)}, 0, true},
		{"as allocated", &two, []AttemptProbe{usable(2), usable(3)}, 0, false},
		{"allocation unknown", nil, []AttemptProbe{usable(0)}, 0, false},
		{"usable unknown or unreadable", &two, []AttemptProbe{unknown, unreadable}, 0, false},
	} {
		if got, ok := FewestGPUsSeen(test.allocated, test.probes); got != test.want || ok != test.ok {
			t.Errorf("%s: FewestGPUsSeen = %d, %v, want %d, %v", test.name, got, ok, test.want, test.ok)
		}
	}
}
