package support

import (
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
)

// SSHLoopback returns executor options that reach this host over a real SSH
// session: ssh's ProxyCommand starts sshd in inetd mode as the current user,
// so no daemon or privileges are needed. It skips when ssh or sshd is
// missing.
func SSHLoopback(t *testing.T, root string) []string {
	t.Helper()
	sshd := "/usr/sbin/sshd"
	if _, err := os.Stat(sshd); err != nil {
		t.Skipf("sshd not found: %v", err)
	}
	if _, err := os.Stat("/usr/bin/ssh"); err != nil {
		t.Skipf("ssh not found: %v", err)
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "ssh")
	// The remote side keeps its token state under XDG_RUNTIME_DIR, which
	// sshd sets to a directory of the test, not the user's shared one.
	if err := os.MkdirAll(filepath.Join(dir, "runtime"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"host_key", "client_key"} {
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", filepath.Join(dir, key)).CombinedOutput(); err != nil {
			t.Skipf("ssh-keygen: %v: %s", err, out)
		}
	}
	read := func(name string) string {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(string(data))
	}
	files := map[string]string{
		"authorized_keys": read("client_key.pub") + "\n",
		"known_hosts":     "rotari-ssh-test " + read("host_key.pub") + "\n",
		"sshd_config": fmt.Sprintf(`HostKey %s
AuthorizedKeysFile %s
UsePAM no
StrictModes no
PasswordAuthentication no
KbdInteractiveAuthentication no
PubkeyAuthentication yes
SetEnv XDG_RUNTIME_DIR=%s
`, filepath.Join(dir, "host_key"), filepath.Join(dir, "authorized_keys"), filepath.Join(dir, "runtime")),
		"config": fmt.Sprintf(`Host rotari-ssh-test
  User %s
  IdentityFile %s
  IdentitiesOnly yes
  UserKnownHostsFile %s
  StrictHostKeyChecking yes
  BatchMode yes
  LogLevel ERROR
  ProxyCommand %s -i -f %s
`, me.Username, filepath.Join(dir, "client_key"), filepath.Join(dir, "known_hosts"), sshd, filepath.Join(dir, "sshd_config")),
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("/usr/bin/ssh", "-F", filepath.Join(dir, "config"), "rotari-ssh-test", "true").CombinedOutput(); err != nil {
		t.Skipf("loopback SSH session unavailable: %v: %s", err, out)
	}
	return []string{"rotari-ssh-test", "-F " + filepath.Join(dir, "config")}
}
