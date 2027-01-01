package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/rotari-dev/rotari/conformance/support"
)

type logAddressAnswer struct {
	Address string `json:"address"`
	Host    string `json:"host"`
	Kind    string `json:"kind"`
	At      string `json:"at"`
	Connect bool   `json:"connect"`
	Command string `json:"command"`
	Reason  string `json:"reason"`
}

// addressJob is a job that runs until its file is there, as if on another host.
type addressJob struct {
	run, job, stop, status, host string
}

// startAddressJob runs a job in project, and with host records it as running there: a
// second host is not at hand, and what the record says is all that rotari knows of it.
func startAddressJob(t *testing.T, e *support.Env, project, host string) addressJob {
	t.Helper()
	job := addressJob{stop: filepath.Join(t.TempDir(), "stop")}
	job.job = support.AddedJobID(t, e.MustRotari("add", "-p", project, "--job-name", "notebook", "--", "sh", "-c", `while [ ! -e "$0" ]; do sleep 0.1; done`, job.stop))
	e.MustRotari("run", "-p", project, "--async", "--quiet")
	job.run = e.LastRunID(project)
	t.Cleanup(func() {
		job.end(t)
		// Or the run still writes while the test's directory is removed.
		support.WaitForProjectSupervisors(t, e.Base, project)
	})
	pattern := filepath.Join(e.Base, "projects", project, "runs", job.run, job.job, "attempts", "*", "status.json")
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		found, _ := filepath.Glob(pattern)
		if len(found) == 1 {
			data, err := os.ReadFile(found[0])
			var status map[string]any
			if err == nil && json.Unmarshal(data, &status) == nil && status["phase"] == "running" {
				job.status = found[0]
				if host == "" {
					return job
				}
				job.host = host
				job.recordHost(t, status)
				return job
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("the job did not start: %s", pattern)
		}
	}
}

func (job addressJob) recordHost(t *testing.T, status map[string]any) {
	t.Helper()
	status["hosts"] = []string{job.host}
	data, err := json.Marshal(status)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(job.status, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (job addressJob) end(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(job.stop, nil, 0o600); err != nil {
		t.Error(err)
	}
}

// waitEnded waits until the attempt's end is recorded, which names this host again.
func (job addressJob) waitEnded(t *testing.T) {
	t.Helper()
	job.end(t)
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		data, err := os.ReadFile(job.status)
		var status map[string]any
		if err == nil && json.Unmarshal(data, &status) == nil && status["phase"] == "finished" {
			if job.host != "" {
				job.recordHost(t, status)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the job did not end")
		}
	}
}

func (job addressJob) body(project string, more map[string]any) string {
	body := map[string]any{"project_name": project, "run_id": job.run, "job_id": job.job, "attempt_id": ""}
	for name, value := range more {
		body[name] = value
	}
	data, _ := json.Marshal(body)
	return string(data)
}

func postAddress(t *testing.T, e *support.Env, address, body string) support.HTTPResult {
	t.Helper()
	return e.HTTPDo(http.MethodPost, address, map[string]string{"X-Rotari-Token": launchToken, "Content-Type": "application/json"}, body)
}

func askAddress(t *testing.T, e *support.Env, base, project string, job addressJob, address, host string) logAddressAnswer {
	t.Helper()
	got := postAddress(t, e, base+"/api/log-addresses", job.body(project, map[string]any{"addresses": []map[string]string{{"address": address, "host": host}}}))
	var answer struct {
		Addresses []logAddressAnswer `json:"addresses"`
	}
	if err := json.Unmarshal([]byte(got.Body), &answer); got.Status != http.StatusOK || err != nil || len(answer.Addresses) != 1 {
		t.Fatalf("log-addresses of %s = %d %s", address, got.Status, got.Body)
	}
	return answer.Addresses[0]
}

// An address in a job's log that says only "this host" is on the job's host: here it opens
// as a port does, on another host the page is told a command for the user's own computer,
// and of an ended job there nothing is offered.
func TestWebJobLogAddresses(t *testing.T) {
	covers(t, "WEB-108")
	e := terminalEnv(t)
	own, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	_, port := portApp(t)
	here, there := startAddressJob(t, e, "here", ""), startAddressJob(t, e, "there", "gpu-03")
	terminal, plain := e.StartWeb("--allow-terminal"), e.StartWeb("--allow-terminal=false")
	local := fmt.Sprintf("http://127.0.0.1:%d/hello?token=x", port)
	forward := fmt.Sprintf("-L %d:127.0.0.1:%d ", port, port)
	for _, test := range []struct {
		name, base, project string
		job                 addressJob
		address, host       string
		want                logAddressAnswer
		reason              string
	}{
		{"on this host", terminal, "here", here, local, "", logAddressAnswer{Kind: "port", At: own}, ""},
		{"by this host's name", terminal, "there", there, fmt.Sprintf("http://%s:%d/", own, port), "", logAddressAnswer{Kind: "port", At: own}, ""},
		{"on this host, named beside", terminal, "there", there, local, own, logAddressAnswer{Kind: "port", At: own}, ""},
		{"nothing listens", terminal, "here", here, "http://localhost:1/", "", logAddressAnswer{Kind: "closed", At: own}, "Nothing is running"},
		{"without the terminal", plain, "here", here, local, "", logAddressAnswer{Kind: "host", At: own, Command: "ssh " + forward + own}, "--allow-terminal"},
		{"on another host", terminal, "there", there, local, "", logAddressAnswer{Kind: "host", At: "gpu-03", Connect: true, Command: "ssh -J " + own + " " + forward + "gpu-03"}, ""},
		{"by the other host's name", terminal, "there", there, fmt.Sprintf("http://gpu-03:%d/", port), "", logAddressAnswer{Kind: "host", At: "gpu-03", Connect: true, Command: "ssh -J " + own + " " + forward + "gpu-03"}, ""},
		{"there, without the terminal", plain, "there", there, local, "", logAddressAnswer{Kind: "host", At: "gpu-03", Command: "ssh -J " + own + " " + forward + "gpu-03"}, "--allow-terminal"},
		{"on a host that only the log names", terminal, "there", there, local, "login01", logAddressAnswer{Kind: "host", At: "login01", Command: "ssh -J " + own + " " + forward + "login01"}, "only to the hosts it recorded"},
		{"of the web", terminal, "there", there, "https://wandb.ai:443/me/p/runs/abc", "", logAddressAnswer{Kind: "web"}, ""},
	} {
		got := askAddress(t, e, test.base, test.project, test.job, test.address, test.host)
		if !strings.Contains(got.Reason, test.reason) || test.reason == "" && got.Reason != "" {
			t.Errorf("%s: reason %q, want %q", test.name, got.Reason, test.reason)
		}
		got.Reason, test.want.Address, test.want.Host = "", test.address, test.host
		if got != test.want {
			t.Errorf("%s:\n got %+v\nwant %+v", test.name, got, test.want)
		}
	}
	// It opens at the path it was printed with, and only from localhost.
	base := strings.Replace(terminal, "127.0.0.1", "localhost", 1)
	opened := postAddress(t, e, terminal+"/api/log-addresses/open", here.body("here", map[string]any{"address": local}))
	var answer struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal([]byte(opened.Body), &answer); opened.Status != http.StatusOK || err != nil {
		t.Fatalf("open = %d %s", opened.Status, opened.Body)
	}
	browser := portBrowser(t)
	if response, _ := portRequest(t, browser, http.MethodGet, answer.URL, nil); response.Header.Get("Location") != "/hello?token=x" {
		t.Errorf("entering = %d to %q", response.StatusCode, response.Header.Get("Location"))
	}
	if response, body := portRequest(t, browser, http.MethodGet, fmt.Sprintf("http://p%d.localhost%s/hello", port, base[strings.LastIndexByte(base, ':'):]), nil); response.StatusCode != http.StatusOK || !strings.Contains(body, "hello") {
		t.Errorf("the page = %d %s", response.StatusCode, body)
	}

	there.waitEnded(t)
	if got := askAddress(t, e, terminal, "there", there, local, ""); got.Kind != "closed" || got.Connect || got.Command != "" || !strings.Contains(got.Reason, "ended") {
		t.Errorf("of an ended job = %+v", got)
	}
	for name, body := range map[string]string{
		"an unknown job":   addressJob{run: here.run, job: "nope"}.body("here", map[string]any{"addresses": []any{}}),
		"a path as a run":  addressJob{run: "../x", job: here.job}.body("here", map[string]any{"addresses": []any{}}),
		"an unknown field": here.body("here", map[string]any{"addresses": []any{}, "dir": "/"}),
		"no web address":   here.body("here", map[string]any{"addresses": []map[string]string{{"address": "javascript:alert(1)"}}}),
	} {
		if got := postAddress(t, e, terminal+"/api/log-addresses", body); got.Status != http.StatusBadRequest {
			t.Errorf("%s = %d %s", name, got.Status, got.Body)
		}
	}
}

// fakeNodeSSH puts an ssh on the PATH of e that reaches this host as any node, whose user
// is 4321. Each call is a line in the returned file. What the node says of its ports is
// tableFile's, and a file named refuse beside it has ssh refused.
func fakeNodeSSH(t *testing.T, e *support.Env) (dir string) {
	t.Helper()
	dir = t.TempDir()
	script := `#!/bin/sh
dir='` + dir + `'
printf '%s\n' "$*" >> "$dir/calls"
if [ -e "$dir/refuse" ]; then cat "$dir/refuse" >&2; exit 255; fi
while [ $# -gt 0 ]; do
  case "$1" in
  -W) exec python3 "$dir/relay.py" "$2" ;;
  --) shift 2; break ;;
  -o) shift 2 ;;
  *) shift ;;
  esac
done
printf 'rotari-port-user\n4321\nrotari-port-tcp\n'; cat "$dir/tcp"
printf 'rotari-port-tcp6\nrotari-port-end\n'
`
	relay := `import os, socket, sys, threading
host, _, port = sys.argv[1].rpartition(":")
connection = socket.create_connection((host.strip("[]"), int(port)))
def forward():
    while data := os.read(0, 65536):
        connection.sendall(data)
    os._exit(0)
threading.Thread(target=forward, daemon=True).start()
while data := connection.recv(65536):
    os.write(1, data)
`
	for name, text := range map[string]string{"ssh": script, "relay.py": relay} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o700); err != nil { //nolint:gosec // The test runs it.
			t.Fatal(err)
		}
	}
	e.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

// nodePort has the node say that user listens on port at its loopback address.
func nodePort(t *testing.T, dir string, port, user int) {
	t.Helper()
	table := "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n" +
		fmt.Sprintf("   0: 0100007F:%04X 00000000:0000 0A 00000000:00000000 00:00000000 00000000 %d 0 77 1 0 100 0 0 10 0\n", port, user)
	if err := os.WriteFile(filepath.Join(dir, "tcp"), []byte(table), 0o600); err != nil {
		t.Fatal(err)
	}
}

func sshCalls(t *testing.T, dir string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "calls"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(data)), " ", "_"))
}

type jobPortEntry struct {
	ID    string `json:"id"`
	Port  int    `json:"port"`
	Host  string `json:"host"`
	Path  string `json:"path"`
	State string `json:"state"`
	RunID string `json:"run_id"`
	JobID string `json:"job_id"`
	Job   string `json:"job"`
}

func jobPortsOf(t *testing.T, e *support.Env, base string) []jobPortEntry {
	t.Helper()
	got := e.HTTPDo(http.MethodGet, base+"/_terminal/ports", map[string]string{"X-Rotari-Token": launchToken}, "")
	var listed struct {
		JobPorts []jobPortEntry `json:"job_ports"`
	}
	if err := json.Unmarshal([]byte(got.Body), &listed); got.Status != http.StatusOK || err != nil {
		t.Fatalf("ports: %d, %v: %s", got.Status, err, got.Body)
	}
	return listed.JobPorts
}

// A port of a running job on another host opens through ssh, once asked for and only if the
// node says that it is this user's, at a site of its own for each job; it closes when the
// job ends, and does not open when that is turned off.
func TestWebOpensAPortOfAJobOnAnotherHost(t *testing.T) {
	covers(t, "WEB-109")
	e := terminalEnv(t)
	dir := fakeNodeSSH(t, e)
	app, port := portApp(t)
	first, second := startAddressJob(t, e, "first", "gpu-03"), startAddressJob(t, e, "second", "gpu-04")
	web := e.StartWeb("--allow-terminal")
	webPort := web[strings.LastIndexByte(web, ':')+1:]
	local := fmt.Sprintf("http://127.0.0.1:%d/hello?token=s3cret", port)
	open := func(base, project string, job addressJob) support.HTTPResult {
		t.Helper()
		return postAddress(t, e, base+"/api/log-addresses/open", job.body(project, map[string]any{"address": local}))
	}

	// Nothing connects by itself, not even to say how an address opens.
	nodePort(t, dir, port, 4321)
	if got := askAddress(t, e, web, "first", first, local, ""); !got.Connect {
		t.Fatalf("the address = %+v", got)
	}
	if calls := sshCalls(t, dir); len(calls) != 0 {
		t.Errorf("ssh ran unasked: %q", calls)
	}
	// Turned off, on the command line.
	off := e.StartWeb("--allow-terminal", "--terminal-job-ports=false")
	if got := askAddress(t, e, off, "first", first, local, ""); got.Connect || got.Command == "" || !strings.Contains(got.Reason, "turned off") {
		t.Errorf("turned off = %+v", got)
	}
	if got := open(off, "first", first); got.Status != http.StatusConflict || !strings.Contains(got.Body, "turned off") {
		t.Errorf("opening while turned off = %d %s", got.Status, got.Body)
	}
	// Refused with the reason: another user's, none, and a site that lets no one in.
	nodePort(t, dir, port, 1)
	if got := open(web, "first", first); got.Status != http.StatusForbidden || !strings.Contains(got.Body, "another user on gpu-03") {
		t.Errorf("another user's port = %d %s", got.Status, got.Body)
	}
	nodePort(t, dir, 1, 4321)
	if got := open(web, "first", first); got.Status != http.StatusBadGateway || !strings.Contains(got.Body, "Nothing is running") {
		t.Errorf("a port nothing listens on = %d %s", got.Status, got.Body)
	}
	refuse := filepath.Join(dir, "refuse")
	if err := os.WriteFile(refuse, []byte("Access denied by pam_slurm_adopt\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := open(web, "first", first); got.Status != http.StatusBadGateway || !strings.Contains(got.Body, "Access denied by pam_slurm_adopt") {
		t.Errorf("a refused ssh = %d %s", got.Status, got.Body)
	}
	if err := os.Remove(refuse); err != nil {
		t.Fatal(err)
	}
	for _, call := range sshCalls(t, dir) {
		if strings.Contains(call, "_-W_") {
			t.Errorf("connected to a refused port: %s", call)
		}
	}
	if listed := jobPortsOf(t, e, web); len(listed) != 0 {
		t.Errorf("refused ports are listed: %+v", listed)
	}

	// Two jobs' ports of one number are two sites.
	nodePort(t, dir, port, 4321)
	type opened struct {
		URL string `json:"url"`
		Tab string `json:"tab"`
		ID  string `json:"id"`
	}
	openSite := func(project string, job addressJob) (opened, string, *http.Client) {
		t.Helper()
		got := open(web, project, job)
		var answer opened
		if err := json.Unmarshal([]byte(got.Body), &answer); got.Status != http.StatusOK || err != nil {
			t.Fatalf("open = %d %s", got.Status, got.Body)
		}
		site := fmt.Sprintf("http://p%d-%s.localhost:%s", port, answer.ID, webPort)
		browser := portBrowser(t)
		response, _ := portRequest(t, browser, http.MethodGet, answer.URL, nil)
		if !strings.HasPrefix(answer.URL, site+"/") || response.Header.Get("Location") != "/hello?token=s3cret" {
			t.Fatalf("entering %s = %d to %q", answer.URL, response.StatusCode, response.Header.Get("Location"))
		}
		return answer, site, browser
	}
	firstPort, firstSite, firstBrowser := openSite("first", first)
	secondPort, secondSite, secondBrowser := openSite("second", second)
	if firstSite == secondSite {
		t.Fatal("two jobs' ports share a site")
	}
	response, body := portRequest(t, firstBrowser, http.MethodPost, firstSite+"/echo", map[string]string{"Origin": firstSite})
	var seen map[string]string
	if err := json.Unmarshal([]byte(body), &seen); response.StatusCode != http.StatusOK || err != nil || seen["host"] != fmt.Sprintf("localhost:%d", port) || seen["origin"] != fmt.Sprintf("http://localhost:%d", port) {
		t.Errorf("the program saw %d %s", response.StatusCode, body)
	}
	if response, _ := portRequest(t, firstBrowser, http.MethodGet, firstSite+"/redirect", nil); response.Header.Get("Location") != firstSite+"/echo?from=redirect" {
		t.Errorf("a redirect to itself goes to %q", response.Header.Get("Location"))
	}
	if response, _ := portRequest(t, firstBrowser, http.MethodGet, secondSite+"/hello", nil); response.StatusCode != http.StatusUnauthorized {
		t.Errorf("one job's session at another's site = %d", response.StatusCode)
	}
	if response, _ := portRequest(t, secondBrowser, http.MethodGet, secondSite+"/hello", nil); response.StatusCode != http.StatusOK {
		t.Errorf("the second job's page = %d", response.StatusCode)
	}
	for _, call := range sshCalls(t, dir) {
		if !strings.Contains(call, "BatchMode=yes") || !strings.Contains(call, "--_gpu-0") {
			t.Errorf("ssh was called with %s", call)
		}
	}
	// The list has both, without the secret of the address, and keeps none in a file.
	listed := jobPortsOf(t, e, web)
	want := []jobPortEntry{
		{firstPort.ID, port, "gpu-03", "/hello", "connected", first.run, first.job, "notebook"},
		{secondPort.ID, port, "gpu-04", "/hello", "connected", second.run, second.job, "notebook"},
	}
	if len(listed) != 2 || listed[0] != want[0] || listed[1] != want[1] {
		t.Errorf("listed:\n got %+v\nwant %+v", listed, want)
	}
	if kept := portsOf(t, e, web); len(kept) != 0 {
		t.Errorf("a job's port is kept as one of this host: %+v", kept)
	}

	// A WebSocket ends with its job, and the port with it, while the other job's goes on.
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	socket, _, err := websocket.Dial(ctx, strings.Replace(firstSite, "http:", "ws:", 1)+"/ws", &websocket.DialOptions{HTTPClient: firstBrowser, HTTPHeader: http.Header{"Origin": {firstSite}}})
	if err != nil {
		t.Fatal(err)
	}
	defer socket.CloseNow()
	if err := socket.Write(ctx, websocket.MessageText, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	if _, message, err := socket.Read(ctx); err != nil || string(message) != "echo hello" {
		t.Fatalf("the WebSocket answered %q, %v", message, err)
	}
	first.waitEnded(t)
	if _, _, err := socket.Read(ctx); err == nil || ctx.Err() != nil {
		t.Errorf("the WebSocket outlived its job: %v", err)
	}
	if response, _ := portRequest(t, firstBrowser, http.MethodGet, firstSite+"/hello", nil); response.StatusCode != http.StatusUnauthorized {
		t.Errorf("an ended job's port = %d", response.StatusCode)
	}
	if response, body := portRequest(t, firstBrowser, http.MethodGet, web+firstPort.Tab, map[string]string{"X-Rotari-Token": launchToken}); response.StatusCode == http.StatusSeeOther && strings.Contains(response.Header.Get("Location"), "ticket=") {
		t.Errorf("an ended job's port gives a ticket: %s", body)
	}
	if got := open(web, "first", first); got.Status != http.StatusConflict || !strings.Contains(got.Body, "ended") {
		t.Errorf("opening an ended job's port = %d %s", got.Status, got.Body)
	}
	if listed := jobPortsOf(t, e, web); len(listed) != 2 || listed[0].State != "ended" || listed[1].State != "connected" {
		t.Errorf("after the first job ended: %+v", listed)
	}
	if response, _ := portRequest(t, secondBrowser, http.MethodGet, secondSite+"/hello", nil); response.StatusCode != http.StatusOK {
		t.Errorf("the second job's page after the first ended = %d", response.StatusCode)
	}
	// The list opens it again, and Disconnect ends it.
	target := fmt.Sprintf(`{"port":%d,"id":%q}`, port, secondPort.ID)
	if got := postAddress(t, e, web+"/_terminal/ports/open", target); got.Status != http.StatusOK || strings.Contains(got.Body, "s3cret") {
		t.Errorf("opening from the list = %d %s", got.Status, got.Body)
	}
	if got := postAddress(t, e, web+"/_terminal/ports/remove", target); got.Status != http.StatusNoContent {
		t.Errorf("disconnect = %d %s", got.Status, got.Body)
	}
	if response, _ := portRequest(t, secondBrowser, http.MethodGet, secondSite+"/hello", nil); response.StatusCode != http.StatusUnauthorized {
		t.Errorf("a disconnected port = %d", response.StatusCode)
	}
	if got := postAddress(t, e, web+"/_terminal/ports/open", target); got.Status != http.StatusConflict {
		t.Errorf("opening a disconnected port = %d %s", got.Status, got.Body)
	}
	app.Close()
}

// Only the owner of the setting can let rotari web connect to other hosts: a project's own
// config can turn that off, not on.
func TestWebJobPortsAreNotTurnedOnByAProject(t *testing.T) {
	covers(t, "WEB-109")
	e := terminalEnv(t)
	dir := fakeNodeSSH(t, e)
	server := httptest.NewServer(http.NotFoundHandler())
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	nodePort(t, dir, port, 4321)
	job := startAddressJob(t, e, "p", "gpu-03")
	address := fmt.Sprintf("http://127.0.0.1:%d/", port)
	connects := func(global, basedir string) bool {
		t.Helper()
		for path, value := range map[string]string{filepath.Join(e.Root, "config", "rotari", "config.toml"): global, filepath.Join(e.Base, "config.toml"): basedir} {
			text := ""
			if value != "" {
				text = "[web]\nterminal-job-ports = " + value + "\n"
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return askAddress(t, e, e.StartWeb("--allow-terminal"), "p", job, address, "").Connect
	}
	for _, test := range []struct {
		global, basedir string
		want            bool
	}{{"", "", true}, {"false", "", false}, {"false", "true", false}, {"", "false", false}} {
		if got := connects(test.global, test.basedir); got != test.want {
			t.Errorf("global %q, basedir %q: connects %v, want %v", test.global, test.basedir, got, test.want)
		}
	}
}
