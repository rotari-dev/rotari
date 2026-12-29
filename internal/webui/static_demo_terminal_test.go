package webui

import (
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func writeStaticDemoTerminal(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "terminal.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// A demo with --static-demo-terminal records real shells, with the marks their
// commands print, and every page loads them before its own scripts; one without it
// has no terminal.
func TestStaticDemoRecordsShells(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash here")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("NOT_FOR_THE_DEMO", "leaked")
	baseDir := t.TempDir()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Shells and the server say where a directory given through a link really is.
	throughLink := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, throughLink); err != nil {
		t.Fatal(err)
	}
	day := time.Now().Add(-2 * time.Hour)
	const run = "20261230-010203-0123abcd"
	writeActivityRun(t, baseDir, "train", "run-1", "", day, day.Add(time.Hour))
	writeActivityRun(t, baseDir, "train", run, "", day, day.Add(time.Hour))
	outside := filepath.Join(t.TempDir(), "outside.txt")
	for path, content := range map[string]string{
		filepath.Join(dir, "out", "scores.csv"): "a,b\n1,2\n",
		filepath.Join(dir, "train.sh"):          "echo hello\n",
		filepath.Join(dir, "tone.wav"):          "RIFF",
		filepath.Join(dir, "my notes.txt"):      "one\ntwo\n",
		filepath.Join(dir, "raw.bin"):           "\x00\x01",
		outside:                                 "outside\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(dir, "linked.txt")); err != nil {
		t.Fatal(err)
	}
	spec, err := json.Marshal(staticDemoTerminal{
		Shell: bash,
		Env:   map[string]string{"HOME": dir, "PATH": os.Getenv("PATH"), "HOSTNAME": "demo", "PS1": strings.Repeat("p", 22) + "$ "},
		Shells: []staticDemoTerminalShell{
			{Name: "first", Dir: dir, Commands: []string{"echo six-$((2*3))[$NOT_FOR_THE_DEMO]", "false"}},
			{Name: "second", Dir: throughLink, Commands: []string{"echo '</script>'", "echo " + run + " 20261230-010203-ffffffff ./out out/scores.csv, train.sh:1: raw.bin:1 " + outside, `echo 'File "my notes.txt", line 2'`}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	demo := staticDemoSite(t, baseDir)
	demo.StaticDemoTerminal = writeStaticDemoTerminal(t, string(spec))
	outputDir := filepath.Join(t.TempDir(), "site")
	if err := demo.generateStaticWeb(outputDir); err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile(filepath.Join(outputDir, staticTerminalFile))
	if err != nil {
		t.Fatal(err)
	}
	_, data, _ := strings.Cut(string(script), "const recorded = ")
	var recorded staticTerminalRecording
	if err := json.NewDecoder(strings.NewReader(data)).Decode(&recorded); err != nil {
		t.Fatal(err)
	}
	var listed struct{ Shells []terminalShellResponse }
	if err := json.Unmarshal([]byte(recorded.Answers[terminalShellsPath].Body), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Shells) != 2 || listed.Shells[0].Name != "first" || listed.Shells[1].Name != "second" {
		t.Fatalf("recorded shells %+v, want first and second", listed.Shells)
	}
	for _, shell := range listed.Shells {
		if shell.BaseDir == "" || shell.Project != "" {
			t.Errorf("shell %s is of %q %q, want the state directory's own", shell.Name, shell.BaseDir, shell.Project)
		}
	}
	first := string(recorded.Output[listed.Shells[0].ID])
	for _, want := range []string{"six-6[]", "\x1b]133;D;1\a", "file://demo/"} {
		if !strings.Contains(first, want) {
			t.Errorf("the first shell's output lacks %q: %q", want, first)
		}
	}
	if !strings.HasSuffix(strings.TrimSuffix(first, "\x1b[?2004h"), staticTerminalPrompt) {
		t.Errorf("the first shell's output does not end at a prompt: %q", first)
	}
	for _, key := range []string{"/_terminal/here?basedir=", "/_terminal/here?project=train", terminalShellsPath + "/" + listed.Shells[0].ID + "/commands"} {
		if recorded.Answers[key].Status != 200 {
			t.Errorf("%s was not recorded", key)
		}
	}
	texts := map[string]string{}
	for _, link := range recorded.Links[listed.Shells[1].ID][dir] {
		texts[link.Text] = link.Kind
	}
	// Neither a run that is not there, nor a file the demo has nothing to show for.
	if want := map[string]string{run: "run", "./out": "dir", "out/scores.csv": "file", "train.sh:1": "file", "my notes.txt:2": "file"}; !maps.Equal(texts, want) {
		t.Errorf("links %v, want %v", texts, want)
	}
	for _, folder := range []string{dir, filepath.Join(dir, "out")} {
		if recorded.Answers[terminalFilesPath+"?path="+folder].Status != 200 {
			t.Errorf("the files of %s were not recorded", folder)
		}
	}
	for path, want := range map[string]string{"out/scores.csv": `"rows":[{"number":1,`, "train.sh": `"text":"echo hello\n"`, "tone.wav": `"kind":"audio"`} {
		view := recorded.Views[filepath.Join(dir, path)]
		page, err := os.ReadFile(filepath.Join(outputDir, view.Path))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), want) {
			t.Errorf("the page of %s lacks %s", path, want)
		}
	}
	for _, path := range []string{"raw.bin", "linked.txt"} {
		if view, ok := recorded.Views[filepath.Join(dir, path)]; ok {
			t.Errorf("%s has view %+v, want none", path, view)
		}
	}
	for page, source := range map[string]string{
		"index.html":                         "static-terminal.js",
		"jobs/index.html":                    "../static-terminal.js",
		"project/train/index.html":           "../../static-terminal.js",
		"project/train/run/run-1/index.html": "../../../../static-terminal.js",
	} {
		html, err := os.ReadFile(filepath.Join(outputDir, page))
		if err != nil {
			t.Fatal(err)
		}
		if at := strings.Index(string(html), "<script"); !strings.HasPrefix(string(html)[at:], `<script src="`+source+`"></script>`) {
			t.Errorf("%s does not load %s before its other scripts", page, source)
		}
		if !strings.Contains(string(html), `id="terminal-button"`) || strings.Contains(string(html), `id="ports-button"`) {
			t.Errorf("%s wants the Terminal button without Ports", page)
		}
	}
	if _, err := os.Stat(filepath.Join(outputDir, staticTerminalDirectory, "xterm.js")); err != nil {
		t.Error(err)
	}

	plain := filepath.Join(t.TempDir(), "site")
	if err := staticDemoSite(t, baseDir).generateStaticWeb(plain); err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(filepath.Join(plain, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(html), `id="terminal-button"`) || strings.Contains(string(html), `src="static-terminal.js"`) {
		t.Error("a demo without shells offers a terminal")
	}
}

// A command longer than the screen is wide is echoed with returns and repeated
// characters where it wraps, which do not end a word there. The echoes are what bash 5.1
// and zsh 5.8 printed for prompts of 22 to 26 columns.
func TestStaticTerminalWordsJoinsWrappedLines(t *testing.T) {
	const rest = " out/scores.csv, train.sh:1:\r\nsrc/a.go \r\nsrc/b.go\r\n"
	want := []string{"./out", "out/scores.csv", "train.sh:1", "src/a.go", "src/b.go"}
	for _, echo := range []string{
		"./ou\rut", "./o\rout", "./\r/out", ".\r./out", "\r ./out",
		"./o \r\x1b[Ku\rut", "./ \r\x1b[Ko\rout", ". \r\x1b[K/\r/out", " \r\x1b[K.\r./out", "\r\x1b[K \r ./out",
	} {
		dirs, words := staticTerminalWords([]byte("\x1b]7;file://demo/a%20b\a$ echo ffff " + echo + rest))
		if !slices.Equal(dirs, []string{"/a b"}) || !slices.Equal(words, want) {
			t.Errorf("%q: directories %q and words %q, want /a b and %q", echo, dirs, words, want)
		}
	}
}

func TestStaticDemoRejectsShells(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash here")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for content, want := range map[string]string{
		`{"shell":"/bin/sh","shells":[]}`: "is not bash or zsh",
		`{"shell":"bash","shells":[]}`:    "no shells",
		`{"shell":"bash","typo":1}`:       "unknown field",
		`{"shell":"bash","shells":[{"name":"a","dir":"relative","commands":["ls"]}]}`:             "an absolute dir",
		`{"shell":"bash","shells":[{"name":"a","dir":"/","commands":["ls\nls"]}]}`:                "is not one line",
		`{"shell":"` + bash + `","shells":[{"name":"a","dir":"/","commands":["exit 3"]}]}`:        "the shell ended after",
		`{"shell":"` + bash + `","shells":[{"name":"a","dir":"/no/such/dir","commands":["ls"]}]}`: "no such file",
	} {
		baseDir := t.TempDir()
		demo := staticDemoSite(t, baseDir)
		demo.StaticDemoTerminal = writeStaticDemoTerminal(t, content)
		if err := demo.generateStaticWeb(filepath.Join(t.TempDir(), "site")); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want %q", content, err, want)
		}
	}
}
