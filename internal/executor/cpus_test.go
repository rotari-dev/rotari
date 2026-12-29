package executor

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func runCPUWrapper(t *testing.T, environment, runEnvironment []string) (*int, string) {
	t.Helper()
	jobDir := filepath.Join(t.TempDir(), "job")
	if err := os.MkdirAll(jobDir, 0o755); err != nil {
		t.Fatal(err)
	}
	wrapperPath := filepath.Join(jobDir, "local-wrapper.sh")
	script := StatusWrapperScript([]string{"true"}, jobDir, runEnvironment, t.TempDir(), Prestart{}, "")
	if err := os.WriteFile(wrapperPath, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("/bin/sh", wrapperPath)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, environment...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("wrapper: %v\n%s", err, out)
	}
	data, err := os.ReadFile(filepath.Join(jobDir, "status.json"))
	if err != nil {
		t.Fatal(err)
	}
	var status WrapperStatus
	if err := json.Unmarshal(data, &status); err != nil {
		t.Fatalf("status.json %q: %v", data, err)
	}
	if status.ExitCode != 0 || status.FinishedAt == "" {
		t.Fatalf("unexpected status %s", data)
	}
	return status.CPUs, status.CPUsSource
}

func TestWrapperRecordsCPUAllocation(t *testing.T) {
	slotAd := filepath.Join(t.TempDir(), "machine.ad")
	if err := os.WriteFile(slotAd, []byte("TotalCpus = 64\nCpus = 6\nMyCpus = 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name       string
		env        []string
		runEnv     []string
		want       int
		wantSource string
	}{
		{name: "unknown without verified scheduler values"},
		{name: "assumption fallback", runEnv: []string{AssumedCPUsVariable + "=6"}, want: 6, wantSource: CPUsFromAssumption},
		{name: "slurm single node", env: []string{"SLURM_JOB_ID=1", "SLURM_JOB_CPUS_PER_NODE=8"}, want: 8, wantSource: CPUsFromSlurm},
		{name: "slurm compressed multi-node", env: []string{"SLURM_JOB_ID=1", "SLURM_JOB_CPUS_PER_NODE=72(x2),36"}, want: 180, wantSource: CPUsFromSlurm},
		{name: "slurm ignores separate node count", env: []string{"SLURM_JOB_ID=1", "SLURM_JOB_NUM_NODES=3", "SLURM_JOB_CPUS_PER_NODE=8(x2)"}, want: 16, wantSource: CPUsFromSlurm},
		{name: "malformed slurm falls back", env: []string{"SLURM_JOB_ID=1", "SLURM_JOB_CPUS_PER_NODE=8(x)"}, runEnv: []string{AssumedCPUsVariable + "=4"}, want: 4, wantSource: CPUsFromAssumption},
		{name: "slurm sum over limit falls back", env: []string{"SLURM_JOB_ID=1", "SLURM_JOB_CPUS_PER_NODE=100000(x2)"}, runEnv: []string{AssumedCPUsVariable + "=4"}, want: 4, wantSource: CPUsFromAssumption},
		{name: "lsf total", env: []string{"LSB_DJOB_NUMPROC=24"}, want: 24, wantSource: CPUsFromLSF},
		{name: "condor slot", env: []string{"_CONDOR_MACHINE_AD=" + slotAd}, want: 6, wantSource: CPUsFromCondor},
		{name: "slurm takes precedence", env: []string{"SLURM_JOB_ID=1", "SLURM_JOB_CPUS_PER_NODE=8", "LSB_DJOB_NUMPROC=24"}, want: 8, wantSource: CPUsFromSlurm},
		{name: "unverified scheduler values are unknown", env: []string{"PBS_NCPUS=32", "NSLOTS=16"}},
		{name: "invalid lsf falls back", env: []string{"LSB_DJOB_NUMPROC=0"}, runEnv: []string{AssumedCPUsVariable + "=3"}, want: 3, wantSource: CPUsFromAssumption},
		{name: "invalid assumption is unknown", runEnv: []string{AssumedCPUsVariable + "=0"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cpus, source := runCPUWrapper(t, tc.env, tc.runEnv)
			if tc.wantSource == "" {
				if cpus != nil || source != "" {
					t.Fatalf("got %v from %q, want unknown", cpus, source)
				}
				return
			}
			if cpus == nil || *cpus != tc.want || source != tc.wantSource {
				t.Fatalf("got %v from %q, want %d from %q", cpus, source, tc.want, tc.wantSource)
			}
		})
	}
}
