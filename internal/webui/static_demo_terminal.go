package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rotari-dev/rotari/internal/terminal"
	webprojection "github.com/rotari-dev/rotari/internal/web"
)

// A static demo's terminal shows shells recorded as the demo was exported: real
// shells of the exported state directory that ran the commands of
// --static-demo-terminal. The panel restores a shell's screen from the output the
// server replays, so a page given the same output (web_static_terminal.js) shows
// the same screen, with its commands marked.

const (
	// staticTerminalFile holds the recorded shells and what answers for the
	// server, at the export root.
	staticTerminalFile = "static-terminal.js"
	// staticTerminalDirectory holds the files the panel loads as it opens.
	staticTerminalDirectory = "terminal"
	staticTerminalRows      = 30
	// staticTerminalCols fits a pane of a split panel on a laptop, since the lines
	// of a recorded table cannot be laid out again.
	staticTerminalCols = 80
	// staticTerminalWait is how long a shell may take to its next prompt.
	staticTerminalWait = 30 * time.Second
	// staticTerminalPrompt is the mark at a prompt's end (OSC 133;B), where a shell
	// with rotari's integration reads its next command.
	staticTerminalPrompt = "\x1b]133;B\a"
)

// staticDemoTerminal is the file of --static-demo-terminal.
type staticDemoTerminal struct {
	// Shell is the shell's program, bash or zsh, whose integration marks commands.
	Shell string `json:"shell"`
	// Env is the shells' whole environment, so that nothing of the exporting
	// account's comes along.
	Env    map[string]string         `json:"env"`
	Shells []staticDemoTerminalShell `json:"shells"`
}

type staticDemoTerminalShell struct {
	Name     string   `json:"name"`
	Dir      string   `json:"dir"`
	Commands []string `json:"commands"`
}

// staticTerminalRecording is what the page's stand-in for the server answers from.
type staticTerminalRecording struct {
	// Answers are the live handler's, by path and query.
	Answers map[string]staticRecording `json:"answers"`
	// Output is what each shell printed, by its ID.
	Output map[string][]byte `json:"output"`
}

func readStaticDemoTerminal(name string) (staticDemoTerminal, error) {
	var demo staticDemoTerminal
	fail := func(err error) (staticDemoTerminal, error) {
		return demo, fmt.Errorf("static demo terminal %s: %w", name, err)
	}
	data, err := os.ReadFile(name)
	if err != nil {
		return demo, fmt.Errorf("static demo terminal: %w", err)
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&demo); err != nil {
		return fail(err)
	}
	if base := filepath.Base(demo.Shell); base != "bash" && base != "zsh" {
		return fail(fmt.Errorf("the shell %q is not bash or zsh, which mark their commands", demo.Shell))
	}
	if len(demo.Shells) == 0 {
		return fail(errors.New("no shells"))
	}
	for index, shell := range demo.Shells {
		if strings.TrimSpace(shell.Name) == "" || !filepath.IsAbs(shell.Dir) || len(shell.Commands) == 0 {
			return fail(fmt.Errorf("shell %d needs a name, an absolute dir, and commands", index+1))
		}
		for _, command := range shell.Commands {
			if command == "" || strings.ContainsAny(command, "\r\n") {
				return fail(fmt.Errorf("shell %d: the command %q is not one line", index+1, command))
			}
		}
	}
	return demo, nil
}

// recordStaticTerminal runs the demo's shells and records what they printed and
// what the live server says of them.
func (s site) recordStaticTerminal(state webprojection.State) (recording *staticTerminalRecording, err error) {
	demo, err := readStaticDemoTerminal(s.StaticDemoTerminal)
	if err != nil {
		return nil, err
	}
	env := make([]string, 0, len(demo.Env))
	for name, value := range demo.Env {
		env = append(env, name+"="+value)
	}
	keeper, err := terminal.NewKeeper(terminal.KeeperOptions{
		Shell:            terminal.Options{Shell: demo.Shell, Dir: demo.Shells[0].Dir, Env: env},
		RingSize:         1 << 20,
		ShellLimit:       len(demo.Shells),
		GroupLimit:       len(demo.Shells),
		Log:              func(string) {},
		ShellIntegration: true,
	})
	if err != nil {
		return nil, fmt.Errorf("static demo terminal: %w", err)
	}
	defer keeper.Close()
	options := s.Options
	options.AllowControl = false
	options.AuthEnabled = false
	options.StaticDemo = false
	options.Terminal = keeper
	handler := newSite(options).handler()
	ask := func(method, target string) (staticRecording, error) {
		request := httptest.NewRequest(method, target, nil)
		// The terminal answers a direct connection to localhost.
		request.Host, request.RemoteAddr = "localhost", "127.0.0.1:1"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code < 200 || response.Code > 299 {
			return staticRecording{}, fmt.Errorf("static demo: %s %s answered %d: %s", method, target, response.Code, strings.TrimSpace(response.Body.String()))
		}
		return staticRecording{Status: response.Code, ContentType: response.Header().Get(headerContentType), Body: response.Body.String()}, nil
	}

	recording = &staticTerminalRecording{Answers: map[string]staticRecording{}, Output: map[string][]byte{}}
	// Keyed by the target, with a project's name as it is.
	targets := map[string]string{}
	for _, shell := range demo.Shells {
		query := url.Values{"basedir": {""}, "dir": {shell.Dir}, "rows": {fmt.Sprint(staticTerminalRows)}, "cols": {fmt.Sprint(staticTerminalCols)}}
		answer, err := ask(http.MethodPost, terminalShellsPath+"?"+query.Encode())
		if err != nil {
			return nil, err
		}
		var started terminalShellResponse
		if err := json.Unmarshal([]byte(answer.Body), &started); err != nil {
			return nil, fmt.Errorf("static demo terminal: %w", err)
		}
		if _, err := keeper.Rename(started.ID, shell.Name); err != nil {
			return nil, fmt.Errorf("static demo terminal: %w", err)
		}
		output, err := runStaticTerminalShell(keeper, started.ID, shell.Commands)
		if err != nil {
			return nil, fmt.Errorf("static demo terminal: shell %q: %w", shell.Name, err)
		}
		recording.Output[started.ID] = output
		commands := terminalShellsPath + "/" + started.ID + "/" + terminalCommandsName
		targets[commands] = commands
	}
	targets[terminalShellsPath] = terminalShellsPath
	targets[terminalHerePath+"?basedir="] = terminalHerePath + "?basedir="
	for _, queue := range state.Queues {
		targets[terminalHerePath+"?project="+queue.QueueName] = terminalHerePath + "?" + url.Values{"project": {queue.QueueName}}.Encode()
	}
	for key, target := range targets {
		if recording.Answers[key], err = ask(http.MethodGet, target); err != nil {
			return nil, err
		}
	}
	return recording, nil
}

// runStaticTerminalShell types each command at a prompt of the shell and returns
// all it printed, up to the prompt after the last.
func runStaticTerminalShell(keeper *terminal.Keeper, id string, commands []string) ([]byte, error) {
	attachment, err := keeper.Attach(id, staticTerminalRows, staticTerminalCols)
	if err != nil {
		return nil, err
	}
	defer attachment.Detach()
	var mu sync.Mutex
	var output []byte
	grown := make(chan struct{}, 1)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		for {
			next, ok := attachment.Next()
			mu.Lock()
			output = append(output, next...)
			mu.Unlock()
			select {
			case grown <- struct{}{}:
			default:
			}
			if !ok {
				return
			}
		}
	}()
	// waitPrompt waits for the count-th prompt.
	waitPrompt := func(count int, after string) error {
		timeout := time.NewTimer(staticTerminalWait)
		defer timeout.Stop()
		for {
			mu.Lock()
			prompts := bytes.Count(output, []byte(staticTerminalPrompt))
			mu.Unlock()
			if prompts >= count {
				return nil
			}
			select {
			case <-grown:
			case <-ended:
				return fmt.Errorf("the shell ended after %s", after)
			case <-timeout.C:
				return fmt.Errorf("no prompt within %s after %s", staticTerminalWait, after)
			}
		}
	}
	if err := waitPrompt(1, "starting"); err != nil {
		return nil, err
	}
	for index, command := range commands {
		if _, err := attachment.Write([]byte(command + "\r")); err != nil {
			return nil, err
		}
		if err := waitPrompt(index+2, fmt.Sprintf("%q", command)); err != nil {
			return nil, err
		}
	}
	mu.Lock()
	defer mu.Unlock()
	return bytes.Clone(output), nil
}

// writeStaticTerminal writes the recorded shells and the panel's files at the export
// root.
func writeStaticTerminal(outputDir string, recording *staticTerminalRecording) error {
	data, err := json.Marshal(recording)
	if err != nil {
		return err
	}
	script := strings.Replace(webStaticTerminalJS, "__ROTARI_STATIC_TERMINAL_DATA__", string(data), 1)
	if err := os.WriteFile(filepath.Join(outputDir, staticTerminalFile), []byte(script), 0o644); err != nil {
		return err
	}
	directory := filepath.Join(outputDir, staticTerminalDirectory)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	for name, asset := range terminalAssets {
		if name == terminalPrefix+"transcript.css" {
			continue
		}
		if err := os.WriteFile(filepath.Join(directory, path.Base(name)), []byte(asset.content), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// withStaticTerminal has a page, toRoot away from the export's root, load the
// recorded shells before any script of its own.
func withStaticTerminal(page, toRoot string) string {
	return strings.Replace(page, "<head>", `<head><script src="`+path.Join(toRoot, staticTerminalFile)+`"></script>`, 1)
}
