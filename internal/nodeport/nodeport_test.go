package nodeport

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/portlistener"
)

const tableHeader = "  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode\n"

func tableLine(address string, port, user int) string {
	return fmt.Sprintf("   0: %s:%04X 00000000:0000 0A 00000000:00000000 00:00000000 00000000 %d 0 77 1 0 100 0 0 10 0\n", address, port, user)
}

func answerOf(user, tcp, tcp6 string) string {
	return markUser + "\n" + user + "\n" + markTCP + "\n" + tcp + markTCP6 + "\n" + tcp6 + markEnd + "\n"
}

func TestReadLookup(t *testing.T) {
	t.Parallel()
	own := tableHeader + tableLine("0100007F", 8888, 1234)
	for name, answer := range map[string]string{
		"whole":                     answerOf("1234", own, tableHeader),
		"no tcp6":                   answerOf("1234", own, ""),
		"after what a shell prints": "Welcome to gpu-03\n" + answerOf("1234", own, tableHeader),
	} {
		if status, err := readLookup(answer, 8888); err != nil || status.State != portlistener.Running {
			t.Errorf("%s = %+v, %v", name, status, err)
		}
	}
	// The user there decides, not the one here.
	if status, err := readLookup(answerOf("4321", own, ""), 8888); err != nil || status.State != portlistener.Unavailable {
		t.Errorf("another user = %+v, %v", status, err)
	}
	whole := answerOf("1234", own, tableHeader)
	for cut := range len(whole) {
		if status, err := readLookup(whole[:cut], 8888); err == nil {
			t.Fatalf("cut off after %d bytes = %+v", cut, status)
		}
	}
	if _, err := readLookup(answerOf("me", own, ""), 8888); err == nil {
		t.Error("a user without a number was accepted")
	}
}

// fakeSSH puts an ssh on PATH that runs script, with its arguments in $*.
func fakeSSH(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte("#!/bin/sh\n"+script), 0o700); err != nil { //nolint:gosec // The test runs it.
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestLookupSaysWhatSSHSaid(t *testing.T) {
	for _, test := range []struct{ script, want string }{
		{"echo 'Access denied by pam_slurm_adopt: you have no active jobs on this node' >&2; exit 255", "ssh to gpu-03 failed: Access denied by pam_slurm_adopt"},
		{"exit 255", "ssh to gpu-03 failed: exit status 255"},
		{"echo 'cat: /proc/net/tcp: No such file' >&2; exit 1", "needs Linux: cat: /proc/net/tcp"},
		{"echo hello", "its answer is not whole"},
	} {
		fakeSSH(t, test.script)
		if status, err := (Node{Host: "gpu-03"}).Lookup(context.Background(), 8888); err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("%s = %+v, %v; want %q", test.script, status, err, test.want)
		}
	}
	for _, host := range []string{"", "-oProxyCommand=touch /tmp/x"} {
		if _, err := (Node{Host: host}).Lookup(context.Background(), 1); err == nil {
			t.Errorf("host %q was accepted", host)
		}
		if _, err := (Node{Host: host}).Dial(context.Background(), "127.0.0.1", 1); err == nil {
			t.Errorf("host %q was dialled", host)
		}
	}
}

func TestDialPassesOptionsAndEnds(t *testing.T) {
	log := filepath.Join(t.TempDir(), "arguments")
	fakeSSH(t, `printf '%s\n' "$*" > '`+log+`'; exec cat`)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	connection, err := (Node{Host: "gpu-03", Options: []string{"-p", "2222"}}).Dial(ctx, "::1", 8888)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	if _, err := connection.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 5)
	if _, err := io.ReadFull(connection, got); err != nil || string(got) != "hello" {
		t.Fatalf("read %q, %v", got, err)
	}
	arguments, err := os.ReadFile(log)
	if err != nil || !strings.HasSuffix(string(arguments), " -W [::1]:8888 -p 2222 -- gpu-03\n") || !strings.Contains(string(arguments), "BatchMode=yes") {
		t.Fatalf("arguments = %q, %v", arguments, err)
	}
	if err := connection.SetReadDeadline(time.Now().Add(-time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Read(got); !os.IsTimeout(err) {
		t.Fatalf("read after the deadline = %v", err)
	}
	_ = connection.SetReadDeadline(time.Time{})
	cancel()
	if _, err := connection.Read(got); err == nil {
		t.Fatal("the connection outlived its context")
	}
}

// A refusal that comes only with the connection is what the reader and the writer see.
func TestDialSaysWhySSHEnded(t *testing.T) {
	fakeSSH(t, "exec <&-; echo 'channel 0: open failed: administratively prohibited: open failed' >&2; exit 1")
	connection, err := (Node{Host: "gpu-03"}).Dial(context.Background(), "127.0.0.1", 8888)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	if _, err := connection.Read(make([]byte, 1)); err == nil || !strings.Contains(err.Error(), "administratively prohibited") {
		t.Fatalf("read = %v", err)
	}
	if _, err := connection.Write([]byte("x")); err == nil || !strings.Contains(err.Error(), "administratively prohibited") {
		t.Fatalf("write = %v", err)
	}
}

// With a real ssh and sshd, as .github/workflows/ssh-integration.yml sets up.
func TestSSHIntegrationReachesAPort(t *testing.T) {
	config := os.Getenv("ROTARI_SSH_INTEGRATION_CONFIG")
	if config == "" {
		t.Skip("set ROTARI_SSH_INTEGRATION_CONFIG to run against a test sshd")
	}
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(writer, "from the node") }))
	defer server.Close()
	port := server.Listener.Addr().(*net.TCPAddr).Port
	node := Node{Host: "rotari-ssh-test", Options: []string{"-F", config}}
	if runtime.GOOS == "linux" {
		if status, err := node.Lookup(t.Context(), port); err != nil || status.State != portlistener.Running || !status.Reaches("127.0.0.1") {
			t.Fatalf("lookup = %+v, %v", status, err)
		}
		if status, err := node.Lookup(t.Context(), 1); err != nil || status.State != portlistener.Stopped {
			t.Fatalf("lookup of a port nothing listens on = %+v, %v", status, err)
		}
		// sshd's own port is root's.
		listed, err := os.ReadFile(config)
		if err != nil {
			t.Fatal(err)
		}
		var sshPort int
		for line := range strings.Lines(string(listed)) {
			if _, err := fmt.Sscanf(strings.TrimSpace(line), "Port %d", &sshPort); err == nil {
				break
			}
		}
		if status, err := node.Lookup(t.Context(), sshPort); err != nil || status.State != portlistener.Unavailable {
			t.Fatalf("lookup of root's port %d = %+v, %v", sshPort, status, err)
		}
	} else if _, err := node.Lookup(t.Context(), port); err == nil {
		t.Fatal("a host without /proc said who listens")
	}
	client := &http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) {
		return node.Dial(t.Context(), "127.0.0.1", port)
	}}}
	defer client.CloseIdleConnections()
	for range 2 {
		response, err := client.Get("http://localhost/")
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil || string(body) != "from the node" {
			t.Fatalf("answer = %q, %v", body, err)
		}
	}
	refused, err := node.Dial(t.Context(), "127.0.0.1", 1)
	if err != nil {
		t.Fatal(err)
	}
	defer refused.Close()
	if _, err := refused.Read(make([]byte, 1)); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("a port nothing listens on = %v", err)
	}
}
