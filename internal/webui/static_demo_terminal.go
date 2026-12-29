package webui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/rotari-dev/rotari/internal/tableview"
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
	// staticTerminalFiles holds the pages of the files in the Explorer.
	staticTerminalFiles = staticTerminalDirectory + "/files"
	// staticTerminalFilesLimit is the most files and folders the Explorer may record.
	staticTerminalFilesLimit = 500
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
	// Links are the words of each shell's output that are links, by its ID and the
	// directory that the command which printed them ran in.
	Links map[string]map[string][]terminalLink `json:"links"`
	// Views are what the demo opens the files below the shells' directories in, by
	// their paths; it has none for a file that the Table viewer cannot show.
	Views map[string]staticTerminalView `json:"views"`
}

// staticTerminalView is a file's page of the Table viewer.
type staticTerminalView struct {
	// Path is from the export's root.
	Path string `json:"path"`
	// text is whether the page shows the file as text, rather than as a table or media.
	text bool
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
		// The shell and the server say where it is without symbolic links, which the paths
		// recorded from here have to match.
		dir, err := filepath.EvalSymlinks(shell.Dir)
		if err != nil {
			return fail(fmt.Errorf("shell %d: %w", index+1, err))
		}
		demo.Shells[index].Dir = dir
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
	ask := func(method, target, body string) (staticRecording, error) {
		request := httptest.NewRequest(method, target, strings.NewReader(body))
		request.Header.Set(headerContentType, "application/json")
		// The terminal answers a direct connection to localhost.
		request.Host, request.RemoteAddr = "localhost", "127.0.0.1:1"
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code < 200 || response.Code > 299 {
			return staticRecording{}, fmt.Errorf("static demo: %s %s answered %d: %s", method, target, response.Code, strings.TrimSpace(response.Body.String()))
		}
		return staticRecording{Status: response.Code, ContentType: response.Header().Get(headerContentType), Body: response.Body.String()}, nil
	}

	recording = &staticTerminalRecording{Answers: map[string]staticRecording{}, Output: map[string][]byte{}, Links: map[string]map[string][]terminalLink{}, Views: map[string]staticTerminalView{}}
	// Keyed by the target, with a project's name as it is.
	targets := map[string]string{}
	for _, shell := range demo.Shells {
		query := url.Values{"basedir": {""}, "dir": {shell.Dir}, "rows": {fmt.Sprint(staticTerminalRows)}, "cols": {fmt.Sprint(staticTerminalCols)}}
		answer, err := ask(http.MethodPost, terminalShellsPath+"?"+query.Encode(), "")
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
		for _, name := range []string{terminalCommandsName, terminalPreviewName} {
			target := terminalShellsPath + "/" + started.ID + "/" + name
			targets[target] = target
		}
		files := terminalFilesPath + "?shell=" + started.ID
		targets[files] = files
	}
	folders := map[string]bool{}
	for _, shell := range demo.Shells {
		if err := recording.addFiles(shell.Dir, folders); err != nil {
			return nil, fmt.Errorf("static demo terminal: shell %q: %w", shell.Name, err)
		}
	}
	for folder := range folders {
		targets[terminalFilesPath+"?path="+folder] = terminalFilesPath + "?" + url.Values{"path": {folder}}.Encode()
	}
	targets[terminalShellsPath] = terminalShellsPath
	targets[terminalHerePath+"?basedir="] = terminalHerePath + "?basedir="
	for _, queue := range state.Queues {
		targets[terminalHerePath+"?project="+queue.QueueName] = terminalHerePath + "?" + url.Values{"project": {queue.QueueName}}.Encode()
	}
	for key, target := range targets {
		if recording.Answers[key], err = ask(http.MethodGet, target, ""); err != nil {
			return nil, err
		}
	}
	for id, output := range recording.Output {
		recording.Links[id] = map[string][]terminalLink{}
		dirs, words := staticTerminalWords(output)
		for _, dir := range dirs {
			links := []terminalLink{}
			for asked := range slices.Chunk(words, linkCandidatesLimit) {
				body, err := json.Marshal(terminalLinksRequest{Candidates: asked, Dir: dir})
				if err != nil {
					return nil, err
				}
				answer, err := ask(http.MethodPost, terminalShellsPath+"/"+id+"/"+terminalLinksName, string(body))
				if err != nil {
					return nil, err
				}
				var found terminalLinksResponse
				if err := json.Unmarshal([]byte(answer.Body), &found); err != nil {
					return nil, fmt.Errorf("static demo terminal: %w", err)
				}
				for _, link := range found.Links {
					// A path is a link where the demo has something to show for it.
					if link.Link != "" || folders[link.Path] || recording.Views[link.Path].Path != "" {
						links = append(links, link)
					}
				}
			}
			recording.Links[id][dir] = links
		}
	}
	return recording, nil
}

// addFiles finds the folders below dir, and what the demo opens each file there in.
// Symbolic links are listed but not followed, so nothing from elsewhere is copied.
func (recording *staticTerminalRecording) addFiles(dir string, folders map[string]bool) error {
	return filepath.WalkDir(dir, func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			folders[name] = true
			return nil
		}
		if !entry.Type().IsRegular() || recording.Views[name].Path != "" {
			return nil
		}
		// A directory given by mistake, such as a home, must not be published.
		if len(recording.Views)+len(folders) >= staticTerminalFilesLimit {
			return fmt.Errorf("%s holds over %d files and folders", dir, staticTerminalFilesLimit)
		}
		view := staticTerminalView{Path: fmt.Sprintf("%s/%d.html", staticTerminalFiles, len(recording.Views))}
		if staticTableViewAccepts(name) || tableview.IsMediaFile(name) {
			recording.Views[name] = view
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Size() > staticArtifactTextLimit {
			return nil
		}
		content, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if utf8.Valid(content) && !bytes.ContainsRune(content, 0) {
			view.text = true
			recording.Views[name] = view
		}
		return nil
	})
}

var (
	staticTerminalEscape = regexp.MustCompile("\x1b(?:\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|\\[[0-?]*[ -/]*[@-~]|[=>])")
	staticTerminalDir    = regexp.MustCompile("\x1b\\]7;file://[^/\x07]*(/[^\x07]*)\x07")
	staticTerminalWord   = regexp.MustCompile("[^\\s\"'`<>()\\[\\]{},;|]+")
	staticTerminalID     = regexp.MustCompile(`\b(?:[0-9]{8}-[0-9]{6}-[0-9a-f]{8}|[0-9a-f]{9}(?:-[0-9]+)?)\b`)
	staticTerminalAt     = regexp.MustCompile(`^[^:]+:[0-9]+(?::[0-9]+)?`)
	// A path as a Python traceback says it.
	staticTerminalTraceback = regexp.MustCompile(`\bFile "([^"\r\n]+)", line ([0-9]+)`)
)

// staticTerminalWords are the directories an output says its commands ran in, and every
// word of it that the page may ask about (linkCandidates in web_shell.js): run and job
// IDs, paths, names with a line, and a traceback's files. It may give more than the page asks.
func staticTerminalWords(output []byte) (dirs, words []string) {
	seen := map[string]bool{}
	for _, match := range staticTerminalDir.FindAllSubmatch(output, -1) {
		if dir, err := url.PathUnescape(string(match[1])); err == nil && !seen[dir] {
			seen[dir] = true
			dirs = append(dirs, dir)
		}
	}
	seen = map[string]bool{}
	add := func(word string) {
		if word != "" && len(word) <= linkCandidateLimit && utf8.ValidString(word) && !seen[word] {
			seen[word] = true
			words = append(words, word)
		}
	}
	text := joinStaticTerminalWraps(string(staticTerminalEscape.ReplaceAll(output, nil)))
	for _, id := range staticTerminalID.FindAllString(text, -1) {
		add(id)
	}
	for _, traced := range staticTerminalTraceback.FindAllStringSubmatch(text, -1) {
		add(traced[1] + ":" + traced[2])
	}
	for _, word := range staticTerminalWord.FindAllString(text, -1) {
		add(staticTerminalAt.FindString(word))
		if strings.Contains(word, "/") {
			add(strings.TrimRight(word, ".,:;!?"))
		}
	}
	return dirs, words
}

// joinStaticTerminalWraps joins a command that its shell echoed across lines of the
// screen, within a word too. To wrap, bash and zsh print the next line's first character,
// return, and print it again; zsh prints a space and returns before that.
func joinStaticTerminalWraps(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	joined := make([]rune, 0, len(text))
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		if runes[i] == '\r' && len(joined) > 0 && i+1 < len(runes) {
			last := joined[len(joined)-1]
			if last == runes[i+1] {
				i++
				continue
			}
			if last == ' ' {
				joined = joined[:len(joined)-1]
				continue
			}
		}
		joined = append(joined, runes[i])
	}
	return string(joined)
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
	return recording.writeFiles(filepath.Join(outputDir, filepath.FromSlash(staticTerminalFiles)))
}

// writeFiles writes the pages of the Explorer's files to directory, which share their
// assets.
func (recording *staticTerminalRecording) writeFiles(directory string) error {
	if err := writeStaticTableViewAssets(directory); err != nil {
		return err
	}
	for name, view := range recording.Views {
		source, err := commandTableViewSource(name)
		if err != nil {
			return err
		}
		page := path.Base(view.Path)
		var snapshot staticTableView
		var copies map[string]string
		if view.text {
			content, readErr := os.ReadFile(name)
			if readErr != nil {
				return readErr
			}
			snapshot, err = snapshotTextView(source, string(content))
		} else {
			snapshot, copies, err = snapshotTableView(source, "media/"+strings.TrimSuffix(page, ".html")+"-")
		}
		if err != nil {
			return err
		}
		if _, err := writeStaticTableViewPage(source, snapshot, copies, directory, page); err != nil {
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
