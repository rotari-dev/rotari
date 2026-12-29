package terminal

import (
	"os"
	"strings"
	"testing"
)

func TestProgramLabel(t *testing.T) {
	t.Parallel()
	for want, args := range map[string][]string{
		"":                         {},
		"tensorboard":              {"/env/bin/python3", "/env/bin/tensorboard", "--logdir", "x"},
		"jupyter-lab":              {"/env/bin/python3.12", "-u", "/env/bin/jupyter-lab", "--token=secret"},
		"python app.py":            {"python", "/srv/app.py", "--password", "secret"},
		"python3 -m http.server":   {"python3", "-m", "http.server", "8000"},
		"python3":                  {"python3", "-c", "import secret"},
		"vite":                     {"node", "/x/node_modules/.bin/vite"},
		"node server.js":           {"node", "--enable-source-maps", "server.js"},
		"node":                     {"node", "--require", "secret", "server.js"},
		"caddy":                    {"/usr/bin/caddy", "run"},
		"sh serve.sh":              {"-sh", "serve.sh"},
		"python -m \uFFFD[31mevil": {"python", "-m", "\x1b[31mevil"},
	} {
		if got := programLabel(args); got != want {
			t.Errorf("programLabel(%q) = %q, want %q", args, got, want)
		}
	}
	label, err := ProgramLabel(os.Getpid())
	if err != nil || !strings.HasSuffix(label, ".test") {
		t.Errorf("this process is %q, %v", label, err)
	}
}
