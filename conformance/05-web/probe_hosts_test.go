package web

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/conformance/support"
)

// probeHostsWebCluster is a fake Slurm whose partition gpu has gpu01 and
// gpu02, whose sbatch records its arguments, and whose jobs keep running
// while the returned hold file exists.
func probeHostsWebCluster(t *testing.T, e *support.Env) (*support.Env, string, string) {
	t.Helper()
	bin := t.TempDir()
	submitted := filepath.Join(bin, "sbatch.log")
	hold := filepath.Join(bin, "hold")
	for name, script := range map[string]string{
		"sinfo": `printf 'gpu01|idle\ngpu02|mix\n'`,
		"sbatch": `echo "$*" >> '` + submitted + `'
echo $$`,
		"squeue": "exit 0",
		"sacct": `state=COMPLETED
[ -e '` + hold + `' ] && state=RUNNING
case "$*" in
*NodeList,ElapsedRaw*) echo "$state|0:0|gpu01|3" ;;
*) echo "$state|0:0" ;;
esac`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return e.WithVar("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH")), submitted, hold
}

type probeHostsListing struct {
	Enabled  bool `json:"enabled"`
	BaseDirs []struct {
		Path             string `json:"path"`
		Revision         string `json:"revision"`
		SchedulerProblem string `json:"scheduler_problem"`
		Schedules        []struct {
			Name        string `json:"name"`
			RunID       string `json:"run_id"`
			LastRoundAt string `json:"last_round_at"`
			Skipped     string `json:"skipped"`
			Running     string `json:"running"`
			Error       string `json:"error"`
		} `json:"schedules"`
	} `json:"basedirs"`
}

func probeHostsListingOf(t *testing.T, e *support.Env, base string) probeHostsListing {
	t.Helper()
	response := e.HTTPGet(base + "/api/probe-hosts")
	var listing probeHostsListing
	if response.Status != 200 || json.Unmarshal([]byte(response.Body), &listing) != nil || len(listing.BaseDirs) != 1 {
		t.Fatalf("GET /api/probe-hosts = %d %s", response.Status, response.Body)
	}
	return listing
}

// rotari web, with --allow-exec on by default, submits each enabled schedule's round when
// it falls due, as a run of the probe-hosts project tagged and noted with
// the schedule, records it, and skips a round while the previous one has
// not ended. With --allow-exec=false the schedules are saved but none is
// submitted, and a server without the scheduler's commands records no
// failure that would hold back one that has them.
func TestWebSubmitsScheduledProbes(t *testing.T) {
	covers(t, "WEB-96")
	e := support.NewEnv(t)
	cluster, submitted, hold := probeHostsWebCluster(t, e)
	if err := os.WriteFile(hold, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	schedule := []map[string]any{{"name": "gpu-nodes", "partition": "gpu", "interval": "10m", "pending_limit": "5m"}}

	// With --allow-exec=false a saved schedule submits nothing.
	off := cluster.StartWeb("--allow-exec=false")
	if listing := probeHostsListingOf(t, e, off); listing.Enabled || len(listing.BaseDirs[0].Schedules) != 0 {
		t.Fatalf("listing before any schedule = %+v", listing)
	}
	if response := e.HTTPPostJSON(off+"/api/probe-hosts", map[string]any{"basedir": basedirIDOf(t, e.Base), "revision": "", "schedules": schedule}); response.Status != 200 {
		t.Fatalf("save = %d %s", response.Status, response.Body)
	}
	time.Sleep(2 * time.Second)
	if _, err := os.Stat(submitted); !os.IsNotExist(err) {
		t.Fatalf("a server with --allow-exec=false submitted: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(e.Base, "probe-hosts.toml")); err != nil || !strings.Contains(string(data), `name = "gpu-nodes"`) {
		t.Fatalf("probe-hosts.toml = %q, %v", data, err)
	}

	// A server on a host without Slurm leaves the round due, says so, and
	// records nothing.
	records := filepath.Join(e.Base, "projects", "probe-hosts", "schedules.json")
	outside := e.WithVar("PATH", t.TempDir()).StartWeb()
	var listing probeHostsListing
	deadline := time.Now().Add(30 * time.Second)
	for {
		listing = probeHostsListingOf(t, e, outside)
		if listing.BaseDirs[0].SchedulerProblem != "" || time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if problem := listing.BaseDirs[0].SchedulerProblem; !strings.Contains(problem, "gpu-nodes is not submitted from this host") || listing.BaseDirs[0].Schedules[0].Error != "" {
		t.Fatalf("listing on a host without sinfo = %+v", listing)
	}
	if _, err := os.Stat(records); !os.IsNotExist(err) {
		t.Fatalf("a server without sinfo recorded the round: %v", err)
	}

	// The due schedule is submitted when a server that can starts.
	base := cluster.StartWeb()
	deadline = time.Now().Add(30 * time.Second)
	for {
		listing = probeHostsListingOf(t, e, base)
		if !listing.Enabled {
			t.Fatalf("listing with --allow-exec on = %+v", listing)
		}
		if listing.BaseDirs[0].Schedules[0].RunID != "" || time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	first := listing.BaseDirs[0].Schedules[0]
	if first.RunID == "" || first.Error != "" {
		t.Fatalf("schedule after the server started = %+v", first)
	}
	shown := e.MustRotari("show", "-p", "probe-hosts", first.RunID).Stdout
	if !strings.Contains(shown, "rotari probe-hosts schedule gpu-nodes: 2 hosts of partition gpu") {
		t.Errorf("show lacks the schedule's note:\n%s", shown)
	}
	tagged := e.MustRotari("show", "-p", "probe-hosts", first.RunID, "--filter-tag", "schedule=gpu-nodes").Stdout
	other := e.MustRotari("show", "-p", "probe-hosts", first.RunID, "--filter-tag", "schedule=other").Stdout
	if !strings.Contains(tagged, "gpu01") || !strings.Contains(tagged, "gpu02") || strings.Contains(other, "gpu01") {
		t.Errorf("the round's jobs are not tagged schedule=gpu-nodes:\n%s\nschedule=other:\n%s", tagged, other)
	}

	// A round falling due while the previous one runs is skipped, and
	// counts as the last round for the interval.
	data, err := os.ReadFile(records)
	if err != nil {
		t.Fatal(err)
	}
	backdated := strings.Replace(string(data), first.LastRoundAt, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano), 1)
	if backdated == string(data) {
		t.Fatalf("schedules.json does not hold the round's time %s:\n%s", first.LastRoundAt, data)
	}
	if err := os.WriteFile(records, []byte(backdated), 0o600); err != nil {
		t.Fatal(err)
	}
	// A save passes over the schedules at once.
	if response := e.HTTPPostJSON(base+"/api/probe-hosts", map[string]any{"basedir": basedirIDOf(t, e.Base), "revision": listing.BaseDirs[0].Revision, "schedules": schedule}); response.Status != 200 {
		t.Fatalf("save = %d %s", response.Status, response.Body)
	}
	deadline = time.Now().Add(30 * time.Second)
	for {
		listing = probeHostsListingOf(t, e, base)
		if listing.BaseDirs[0].Schedules[0].Skipped != "" || time.Now().After(deadline) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	skipped := listing.BaseDirs[0].Schedules[0]
	if !strings.Contains(skipped.Skipped, first.RunID) || skipped.RunID != first.RunID || skipped.Running == "" {
		t.Fatalf("schedule while its round runs = %+v", skipped)
	}
	if err := os.Remove(hold); err != nil {
		t.Fatal(err)
	}
	e.MustRotari("wait", "-p", "probe-hosts", first.RunID)
	if data, _ := os.ReadFile(submitted); strings.Count(string(data), "\n") != 2 {
		t.Errorf("sbatch ran for other than one round of 2 hosts:\n%s", data)
	}
}

// The periodic work needs no Web server: the internal scheduler command
// submits a due round, submits none twice beside a server that runs the same
// schedules, and ends at SIGTERM. Help and the schema do not name it.
func TestSchedulerRunsWithoutTheWebUI(t *testing.T) {
	covers(t, "WEB-96")
	e := support.NewEnv(t)
	cluster, submitted, _ := probeHostsWebCluster(t, e)
	e.MustRotari("config", "--probe-hosts")
	path := filepath.Join(e.Base, "probe-hosts.toml")
	if err := os.WriteFile(path, []byte("[[schedule]]\nname = \"gpu-nodes\"\npartition = \"gpu\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	scheduler := cluster.Command("__scheduler")
	var output bytes.Buffer
	scheduler.Stdout, scheduler.Stderr = &output, &output
	if err := scheduler.Start(); err != nil {
		t.Fatal(err)
	}
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			_ = scheduler.Process.Kill()
			_ = scheduler.Wait()
		}
	})
	web := cluster.StartWeb()
	var listing probeHostsListing
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		listing = probeHostsListingOf(t, e, web)
		if schedules := listing.BaseDirs[0].Schedules; len(schedules) == 1 && schedules[0].RunID != "" || time.Now().After(deadline) {
			break
		}
	}
	if schedules := listing.BaseDirs[0].Schedules; len(schedules) != 1 || schedules[0].RunID == "" || schedules[0].Error != "" {
		t.Fatalf("schedules = %+v", schedules)
	}
	e.MustRotari("wait", "-p", "probe-hosts", listing.BaseDirs[0].Schedules[0].RunID)
	if err := scheduler.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	err := scheduler.Wait()
	stopped = true
	if err != nil {
		t.Errorf("the scheduler at SIGTERM: %v\n%s", err, output.String())
	}
	if data, _ := os.ReadFile(submitted); strings.Count(string(data), "\n") != 2 {
		t.Errorf("sbatch ran for other than one round of 2 hosts:\n%s", data)
	}
	for _, args := range [][]string{{"--help"}, {"schema", "--json"}} {
		if shown := e.MustRotari(args...); strings.Contains(shown.Stdout, "__scheduler") {
			t.Errorf("rotari %s names the internal command", strings.Join(args, " "))
		}
	}
}

// A server that stops says on stderr how many schedules that are on stop
// with it.
func TestWebSaysWhichSchedulesStopWithIt(t *testing.T) {
	covers(t, "WEB-96")
	e := support.NewEnv(t)
	e.MustRotari("config", "--probe-hosts")
	path := filepath.Join(e.Base, "probe-hosts.toml")
	schedules := "[[schedule]]\nname = \"a\"\npartition = \"gpu\"\n[[schedule]]\nname = \"b\"\npartition = \"gpu\"\nenabled = false\n"
	if err := os.WriteFile(path, []byte(schedules), 0o600); err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(filepath.Join(t.TempDir(), "web.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	web := e.WithVar("PATH", t.TempDir()).WithVar("ROTARI_WEB_AUTH_TOKEN", support.WebToken).Command("web", "--port", "0")
	web.Stdout, web.Stderr = log, log
	if err := web.Start(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if data, _ := os.ReadFile(log.Name()); strings.Contains(string(data), "http://") {
			break
		}
	}
	_ = web.Process.Signal(syscall.SIGTERM)
	waitErr := web.Wait()
	data, _ := os.ReadFile(log.Name())
	if waitErr != nil || !strings.Contains(string(data), "1 scheduled task that is on no longer runs here") {
		t.Errorf("rotari web at SIGTERM (%v) printed:\n%s", waitErr, data)
	}
}

// The scheduler command alone submits a due round.
func TestSchedulerAloneSubmitsADueRound(t *testing.T) {
	covers(t, "WEB-96")
	e := support.NewEnv(t)
	cluster, submitted, _ := probeHostsWebCluster(t, e)
	e.MustRotari("config", "--probe-hosts")
	path := filepath.Join(e.Base, "probe-hosts.toml")
	if err := os.WriteFile(path, []byte("[[schedule]]\nname = \"gpu-nodes\"\npartition = \"gpu\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	scheduler := cluster.Command("__scheduler")
	if err := scheduler.Start(); err != nil {
		t.Fatal(err)
	}
	records := filepath.Join(e.Base, "projects", "probe-hosts", "schedules.json")
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if _, err := os.Stat(records); err == nil {
			break
		}
	}
	_ = scheduler.Process.Signal(syscall.SIGTERM)
	if err := scheduler.Wait(); err != nil {
		t.Errorf("the scheduler at SIGTERM: %v", err)
	}
	e.MustRotari("wait", "-p", "probe-hosts")
	if data, _ := os.ReadFile(submitted); strings.Count(string(data), "\n") != 2 {
		t.Errorf("sbatch ran for other than one round of 2 hosts:\n%s", data)
	}
}
