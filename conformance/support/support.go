package support

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rotari-dev/rotari/internal/state"
)

var binary string

type CoordinatorProcess struct {
	Host         string `json:"host"`
	PID          int    `json:"pid"`
	PIDNamespace string `json:"pid_namespace"`
	ProcessStart string `json:"process_start"`
}

func CurrentCoordinator(t *testing.T) CoordinatorProcess {
	return ProcessIdentity(t, os.Getpid())
}

func ProcessIdentity(t *testing.T, pid int) CoordinatorProcess {
	t.Helper()
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "linux" {
		// Off Linux there is no /proc to read independently, so take rotari's
		// own platform facts: NoPIDNamespaces on macOS, where every process
		// shares one PID space, and the start time from sysctl.
		return CoordinatorProcess{Host: host, PID: pid, PIDNamespace: state.PIDNamespace(), ProcessStart: state.ProcessStart(pid)}
	}
	namespace, err := os.Readlink(fmt.Sprintf("/proc/%d/ns/pid", pid))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(data)[strings.LastIndexByte(string(data), ')')+1:])
	if len(fields) < 20 {
		t.Fatalf("incomplete process stat: %s", data)
	}
	return CoordinatorProcess{Host: host, PID: pid, PIDNamespace: namespace, ProcessStart: fields[19]}
}

const (
	flagJSON      = "--json"
	flagJobName   = "--job-name"
	flagQuiet     = "--quiet"
	supervisorArg = "__server"
)

var addedJobPattern = regexp.MustCompile(`job_id=(\S+)`)
var listeningPattern = regexp.MustCompile(`listening at (http://\S+)`)

type Result struct {
	Args   []string
	Code   int
	Stdout string
	Stderr string
}

type HTTPResult struct {
	Status int
	Body   string
	// URL is where HTTPGet's request ended, after redirects.
	URL string
}

type ActiveRun struct {
	Project string
	RunID   string
	Jobs    []string
}

type FinishedRun struct {
	Project    string
	RunID      string
	OKJob      string
	BadJob     string
	BadAttempt string
}

func (r Result) String() string {
	return fmt.Sprintf("rotari %q: exit %d\nstdout:\n%s\nstderr:\n%s", r.Args, r.Code, r.Stdout, r.Stderr)
}

type Env struct {
	T      *testing.T
	Root   string
	Base   string
	Master string
	vars   []string
	// dir is the working directory of commands; empty means Root.
	dir string
	// bin is the rotari binary commands run; empty means the one TestMain built.
	bin string
	// transcript records the commands of e and its copies; it is kept with
	// the state directory when the test fails (KeepOnFailure).
	transcript *Transcript
}

func Run(m *testing.M) int {
	dir, err := os.MkdirTemp("", "rotari-conformance-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	binary = filepath.Join(dir, "rotari")
	if err := BuildRotari(binary); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// BuildRotari builds cmd/rotari at path for a conformance test binary.
// Commands that run the binary must call TrackBuildInputs.
func BuildRotari(path string) error {
	return buildRotari(path)
}

// BuildReleaseRotari builds cmd/rotari at path reporting version, as a release build's
// -X main.version does, for a test of behavior that depends on the release version.
// Run it from e.UseBinary.
func BuildReleaseRotari(path, version string) error {
	return buildRotari(path, "-ldflags=-X main.version="+version)
}

// BuildDistributedRotari is BuildReleaseRotari with the install source a distribution's
// build stamps with -X main.installSource.
func BuildDistributedRotari(path, version, source string) error {
	return buildRotari(path, "-ldflags=-X main.version="+version+" -X main.installSource="+source)
}

// BuildFaultInjectionRotari builds cmd/rotari at path with the
// rotari_fault_injection tag: with ROTARI_FAULT_EXECUTE set in the
// supervisor's environment, each accepted run fails with that message
// before it starts a job, with ROTARI_FAULT_WARNING it reports that
// warning, and with ROTARI_FAULT_CRASH the supervisor crashes with an
// unrecovered panic of that message. Run it from e.UseBinary.
func BuildFaultInjectionRotari(path string) error {
	return buildRotari(path, "-tags=rotari_fault_injection")
}

// CoverDirVariable names a directory to collect statement coverage of the
// rotari binaries conformance tests run, for CI to merge with the in-process
// coverage profile. Unset, binaries are built without coverage. Set, it must
// be an absolute path to an existing directory: each binary is built with
// -cover over cmd and internal, and CoverageVars passes it a subdirectory of
// its own per test process as GOCOVERDIR; `go tool covdata` reads them all.
// A process that is killed rather than exiting writes no counters. Results
// pass stderr through WithoutCoverageNoise.
const CoverDirVariable = "ROTARI_CONFORMANCE_COVERDIR"

const coverPackages = "github.com/rotari-dev/rotari/cmd/...,github.com/rotari-dev/rotari/internal/..."

// processCoverDir is this test process's subdirectory of CoverDirVariable,
// or "" when it is unset.
var processCoverDir = sync.OnceValues(func() (string, error) {
	base := os.Getenv(CoverDirVariable)
	if base == "" {
		return "", nil
	}
	if !filepath.IsAbs(base) {
		return "", fmt.Errorf("%s=%q: not an absolute path", CoverDirVariable, base)
	}
	info, err := os.Stat(base)
	if err != nil {
		return "", fmt.Errorf("%s: %w", CoverDirVariable, err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s=%q: not a directory", CoverDirVariable, base)
	}
	dir, err := os.MkdirTemp(base, "process-")
	if err != nil {
		return "", fmt.Errorf("%s: %w", CoverDirVariable, err)
	}
	return dir, nil
})

// CoverageVars returns the variables an environment for the built binary
// needs when CoverDirVariable is set: GOCOVERDIR, without which an
// instrumented binary warns on stderr. Call it while a test runs, so Go's
// test cache keys the result on CoverDirVariable.
func CoverageVars(t testing.TB) []string {
	t.Helper()
	// processCoverDir may have read the variable before any test ran, which
	// the test cache does not record; read it again here, where it does.
	_ = os.Getenv(CoverDirVariable)
	dir, err := processCoverDir()
	if err != nil {
		t.Fatal(err)
	}
	if dir == "" {
		return nil
	}
	return []string{"GOCOVERDIR=" + dir}
}

// coverageEmitRace matches what an instrumented binary prints on stderr when
// it loses a race to write its meta-data file. Go 1.25's runtime rewrites that
// file on every run (it compares the existing file's size with the length of
// the meta-data alone, which never equals it), through a temporary file named
// after the clock in nanoseconds. When two concurrent runs read the same
// clock, they share that temporary file and the second rename fails. The
// first run wrote the same bytes, and both still write their counters, so the
// line reports nothing about rotari or about the coverage collected.
var coverageEmitRace = regexp.MustCompile(`(?m)^error: coverage meta-data emit failed: writing (\S+)/covmeta\.([0-9a-f]{32}): rename from (\S+)/tmp\.covmeta\.([0-9a-f]{32})[0-9]+ failed: rename \S+ \S+: no such file or directory\n\n?`)

// WithoutCoverageNoise returns stderr without the lines that report the
// meta-data race coverageEmitRace describes in this process's coverage
// directory. Any other text, including any other coverage error, stays. With
// CoverDirVariable unset it returns stderr unchanged.
func WithoutCoverageNoise(stderr string) string {
	dir, err := processCoverDir()
	if err != nil || dir == "" {
		return stderr
	}
	return withoutCoverageNoise(stderr, dir)
}

func withoutCoverageNoise(stderr, dir string) string {
	var kept strings.Builder
	last := 0
	for _, m := range coverageEmitRace.FindAllStringSubmatchIndex(stderr, -1) {
		group := func(i int) string { return stderr[m[2*i]:m[2*i+1]] }
		if group(1) != dir || group(3) != dir || group(2) != group(4) {
			continue
		}
		kept.WriteString(stderr[last:m[0]])
		last = m[1]
	}
	kept.WriteString(stderr[last:])
	return kept.String()
}

func buildRotari(path string, flags ...string) error {
	dir, err := processCoverDir()
	if err != nil {
		return err
	}
	if dir != "" {
		flags = append([]string{"-cover", "-coverpkg=" + coverPackages}, flags...)
	}
	args := append(append([]string{"build"}, flags...), "-o", path, "github.com/rotari-dev/rotari/cmd/rotari")
	build := exec.Command("go", args...)
	if output, err := build.CombinedOutput(); err != nil {
		return fmt.Errorf("build rotari: %w\n%s", err, output)
	}
	return nil
}

// UseBinary makes e's later commands run path, such as one BuildReleaseRotari built,
// instead of the binary TestMain built.
func (e *Env) UseBinary(path string) {
	e.bin = path
}

// Binary is the rotari binary e's commands run.
func (e *Env) Binary() string {
	if e.bin != "" {
		return e.bin
	}
	return binary
}

var trackBuildInputs = sync.OnceValue(statBuildInputs)

// TrackBuildInputs makes a cached test result depend on rotari's sources.
//
// BuildRotari runs `go build` in a subprocess, which Go's test cache does not
// observe, so a cached conformance result would survive a change to rotari.
// The cache does record files the test process stats while tests run (not
// in TestMain), so every command that runs the built binary calls this: it
// stats each file under the module's cmd and internal directories, plus
// go.mod and go.sum, once per test binary.
func TrackBuildInputs(t testing.TB) {
	t.Helper()
	if err := trackBuildInputs(); err != nil {
		t.Fatalf("track rotari sources: %v", err)
	}
}

// statBuildInputs stats the files a rotari build reads; see TrackBuildInputs.
func statBuildInputs() error {
	root, err := moduleRoot()
	if err != nil {
		return err
	}
	for _, name := range []string{"go.mod", "go.sum"} {
		if _, err := os.Stat(filepath.Join(root, name)); err != nil {
			return err
		}
	}
	for _, dir := range []string{"cmd", "internal"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			_, err = os.Stat(path)
			return err
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// moduleRoot finds the directory holding go.mod above the working directory,
// which go test sets to the test package's directory.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found above the working directory")
		}
		dir = parent
	}
}

func NewEnv(t *testing.T) *Env {
	t.Helper()
	root := t.TempDir()
	e := &Env{T: t, Root: root, Base: filepath.Join(root, "base"), Master: filepath.Join(root, "master"), transcript: &Transcript{}}
	for _, dir := range []string{"home", "config", "state", "cache", "tmp"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	e.vars = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + filepath.Join(root, "home"),
		"XDG_CONFIG_HOME=" + filepath.Join(root, "config"),
		"XDG_STATE_HOME=" + filepath.Join(root, "state"),
		"XDG_CACHE_HOME=" + filepath.Join(root, "cache"),
		"TMPDIR=" + filepath.Join(root, "tmp"),
		"TZ=UTC",
		"ROTARI_BASEDIR=" + e.Base,
		"ROTARI_MASTERDIR=" + e.Master,
	}
	e.vars = append(e.vars, CoverageVars(t)...)
	// Registered first, so it runs after the cleanups that stop processes.
	KeepOnFailure(t, root, e.transcript)
	t.Cleanup(func() { _ = e.command("server", "shutdown").Run() })
	return e
}

// Setenv sets name in the environment of e's later commands.
func (e *Env) Setenv(name, value string) {
	prefix := name + "="
	for index, entry := range e.vars {
		if strings.HasPrefix(entry, prefix) {
			e.vars[index] = prefix + value
			return
		}
	}
	e.vars = append(e.vars, prefix+value)
}

// CommandEnv is vars with PWD set to dir, as a shell sets it to the directory
// as the user named it. Without it, os.Getwd returns the resolved path, which
// differs where the temporary directory is under a symbolic link, as /var is on
// macOS.
func CommandEnv(vars []string, dir string) []string {
	return append(slices.DeleteFunc(slices.Clone(vars), func(entry string) bool {
		return strings.HasPrefix(entry, "PWD=")
	}), "PWD="+dir)
}

func (e *Env) command(args ...string) *exec.Cmd {
	TrackBuildInputs(e.T)
	path := binary
	if e.bin != "" {
		path = e.bin
	}
	cmd := exec.Command(path, args...)
	cmd.Dir = e.Root
	if e.dir != "" {
		cmd.Dir = e.dir
	}
	cmd.Env = CommandEnv(e.vars, cmd.Dir)
	e.transcript.Started(cmd.Dir, args)
	return cmd
}

// Command returns an unstarted rotari command in e's environment, for a
// test that talks to the process itself, such as over its stdin.
func (e *Env) Command(args ...string) *exec.Cmd {
	return e.command(args...)
}

func (e *Env) Rotari(args ...string) Result {
	e.T.Helper()
	var stdout, stderr bytes.Buffer
	cmd := e.command(args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	started := time.Now()
	err := cmd.Run()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		e.T.Fatal(err)
	}
	e.transcript.Finished(args, code, stdout.String(), stderr.String(), time.Since(started))
	return Result{Args: args, Code: code, Stdout: stdout.String(), Stderr: WithoutCoverageNoise(stderr.String())}
}

func (e *Env) MustRotari(args ...string) Result {
	e.T.Helper()
	r := e.Rotari(args...)
	if r.Code != 0 {
		e.T.Fatalf("unexpected failure: %s", r)
	}
	return r
}

// RotariRun runs a run or retry that must start a run, whatever its jobs
// do. A refusal to start also exits 1, like a run whose jobs failed, so it
// fails the test with the command's output unless a new run directory
// appeared in e's basedir or one the arguments name.
func (e *Env) RotariRun(args ...string) Result {
	e.T.Helper()
	before := e.runDirs(args)
	r := e.Rotari(args...)
	for dir := range e.runDirs(args) {
		if !before[dir] {
			return r
		}
	}
	e.T.Fatalf("no run started: %s", r)
	return r
}

// runDirs lists the run directories of every project in e's basedir and
// in the basedirs args name with -b or --basedir.
func (e *Env) runDirs(args []string) map[string]bool {
	bases := []string{e.Base}
	for index, arg := range args {
		switch {
		case (arg == "-b" || arg == "--basedir") && index+1 < len(args):
			bases = append(bases, args[index+1])
		case strings.HasPrefix(arg, "--basedir="):
			bases = append(bases, strings.TrimPrefix(arg, "--basedir="))
		}
	}
	workDir := e.Root
	if e.dir != "" {
		workDir = e.dir
	}
	dirs := map[string]bool{}
	for _, base := range bases {
		if !filepath.IsAbs(base) {
			base = filepath.Join(workDir, base)
		}
		matches, _ := filepath.Glob(filepath.Join(base, "projects", "*", "runs", "*"))
		for _, match := range matches {
			dirs[match] = true
		}
	}
	return dirs
}

// MemoryTempDir returns a directory on /dev/shm when it is writable,
// removed when the test ends, and t.TempDir otherwise. jj syncs its
// operation log to disk on every snapshot, which takes seconds on a host
// busy with synchronous writes, so jj repositories made by tests live in
// memory.
func MemoryTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/dev/shm", "rotari-test-")
	if err != nil {
		return t.TempDir()
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// ShortTempDir returns a new directory under /tmp, for Unix socket paths. A
// socket path holds at most 103 bytes on macOS, where t.TempDir() is under a
// long $TMPDIR.
func ShortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "rt-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// UseShortMaster moves e's master directory to a new directory under /tmp,
// for a test whose MCP listener uses the default socket
// MASTERDIR/mcp/HOST.sock. Call it before e's first command. A failed test
// keeps the directory and logs its path.
func (e *Env) UseShortMaster() {
	e.T.Helper()
	dir, err := os.MkdirTemp("/tmp", "rt-")
	if err != nil {
		e.T.Fatal(err)
	}
	e.Master = filepath.Join(dir, "master")
	e.Setenv("ROTARI_MASTERDIR", e.Master)
	e.T.Cleanup(func() {
		_ = e.command("server", "shutdown").Run()
		if e.T.Failed() {
			e.T.Logf("kept the master directory in %s", e.Master)
			return
		}
		_ = os.RemoveAll(dir)
	})
}

func (e *Env) Without(name string) *Env {
	copied := *e
	copied.vars = nil
	for _, item := range e.vars {
		if !strings.HasPrefix(item, name+"=") {
			copied.vars = append(copied.vars, item)
		}
	}
	return &copied
}

// In returns a copy of e whose commands run in dir.
func (e *Env) In(dir string) *Env {
	copied := *e
	copied.dir = dir
	return &copied
}

func (e *Env) WithVar(name, value string) *Env {
	copied := e.Without(name)
	copied.vars = append(copied.vars, name+"="+value)
	return copied
}

func (e *Env) FinishedJobRun(project string) (runID, attemptID string) {
	e.T.Helper()
	e.MustRotari("add", "-p", project, "--", "true")
	e.MustRotari("run", "-p", project, flagQuiet)
	var shown struct {
		RunID   string `json:"run_id"`
		Summary struct {
			Results []struct {
				AttemptID string `json:"attempt_id"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", project, flagJSON).Stdout), &shown); err != nil || shown.RunID == "" || len(shown.Summary.Results) == 0 {
		e.T.Fatalf("show --json did not describe the run of %s: %v", project, err)
	}
	return shown.RunID, shown.Summary.Results[0].AttemptID
}

func (e *Env) CreateFinishedRun() FinishedRun {
	e.T.Helper()
	run := FinishedRun{Project: "p1"}
	run.OKJob = AddedJobID(e.T, e.MustRotari("add", "-p", run.Project, flagJobName, "ok", "--", "sh", "-c", "echo hello"))
	run.BadJob = AddedJobID(e.T, e.MustRotari("add", "-p", run.Project, flagJobName, "bad", "--", "sh", "-c", "exit 3"))
	if result := e.Rotari("run", "-p", run.Project, flagQuiet); result.Code == 0 {
		e.T.Fatalf("run with a failing job should exit 1: %s", result)
	}
	var shown struct {
		RunID   string `json:"run_id"`
		Summary struct {
			Results []struct {
				ID        string `json:"id"`
				AttemptID string `json:"attempt_id"`
			} `json:"results"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(e.MustRotari("show", "-p", run.Project, flagJSON).Stdout), &shown); err != nil || shown.RunID == "" {
		e.T.Fatalf("show --json did not name the run: %v", err)
	}
	run.RunID = shown.RunID
	for _, result := range shown.Summary.Results {
		if result.ID == run.BadJob {
			run.BadAttempt = result.AttemptID
		}
	}
	return run
}

// WebToken is the token StartWeb gives a live server that would otherwise
// generate one, since job control, on by default, requires a token. The
// HTTP helpers send it to such a server unless a request names its own
// credentials.
const WebToken = "conformance-web-token-5f3c9a1e"

// webTokens maps the URL of each server StartWeb gave WebToken to it.
var webTokens sync.Map

// StartWeb starts rotari web on a free port and returns its URL. Unless args
// or e give a token, or args ask for a static export, the server gets
// WebToken, which the HTTP helpers then send it.
func (e *Env) StartWeb(args ...string) string {
	e.T.Helper()
	command := e
	injected := !e.webTokenGiven(args)
	if injected {
		command = e.WithVar("ROTARI_WEB_AUTH_TOKEN", WebToken)
	}
	url := command.startServer(append([]string{"web", "--port", "0"}, args...)...)
	if injected {
		webTokens.Store(url, WebToken)
		e.T.Cleanup(func() { webTokens.Delete(url) })
	}
	return url
}

// webTokenGiven reports whether args or e's environment give rotari web a
// token, or args ask for a static export, which has none.
func (e *Env) webTokenGiven(args []string) bool {
	for _, arg := range args {
		if arg == "--auth-token" || strings.HasPrefix(arg, "--auth-token=") || arg == "--static-dir" || strings.HasPrefix(arg, "--static-dir=") {
			return true
		}
	}
	for _, entry := range e.vars {
		if strings.HasPrefix(entry, "ROTARI_WEB_AUTH_TOKEN=") {
			return true
		}
	}
	return false
}

// WebTokenFor is the token StartWeb gave the server url belongs to, or "".
func WebTokenFor(url string) string {
	token := ""
	webTokens.Range(func(key, value any) bool {
		if base := key.(string); url == base || strings.HasPrefix(url, base+"/") || strings.HasPrefix(url, base+"?") {
			token = value.(string)
			return false
		}
		return true
	})
	return token
}

// AuthorizeWebRequest adds the token StartWeb gave request's server, unless
// request already names credentials. An empty X-Rotari-Token header asks for
// none, for a request that must go unauthenticated.
func AuthorizeWebRequest(request *http.Request) {
	for _, name := range []string{"X-Rotari-Token", "Authorization", "Cookie"} {
		if _, named := request.Header[name]; named {
			return
		}
	}
	if token := WebTokenFor(request.URL.String()); token != "" {
		request.Header.Set("X-Rotari-Token", token)
	}
}

// StartTableView starts rotari tableview on path and returns its URL.
func (e *Env) StartTableView(path string, args ...string) string {
	e.T.Helper()
	return e.startServer(append(append([]string{"tableview", "--port", "0"}, args...), path)...)
}

// startServer starts a rotari command that serves HTTP until killed and
// returns the URL it reports listening at.
func (e *Env) startServer(args ...string) string {
	e.T.Helper()
	cmd := e.command(args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		e.T.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		e.T.Fatal(err)
	}
	e.T.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	found := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		for scanner.Scan() {
			if match := listeningPattern.FindStringSubmatch(scanner.Text()); match != nil {
				found <- match[1]
				return
			}
		}
		_ = scanner.Err()
	}()
	select {
	case url := <-found:
		return url
	case <-time.After(10 * time.Second):
		e.T.Fatalf("rotari %s did not report its address", args[0])
		return ""
	}
}

func (e *Env) HTTPGet(url string) HTTPResult {
	e.T.Helper()
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		e.T.Fatal(err)
	}
	AuthorizeWebRequest(request)
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		e.T.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		e.T.Fatal(err)
	}
	return HTTPResult{Status: response.StatusCode, Body: string(body), URL: response.Request.URL.String()}
}

// RecentJobs gets the Recent jobs page at pageURL and then the rows it asks
// for, as a browser does, and returns them as one body after the page. A
// page that fails, or names no rows, is returned as it is.
func (e *Env) RecentJobs(pageURL string) HTTPResult {
	e.T.Helper()
	page := e.HTTPGet(pageURL)
	match := regexp.MustCompile(`data-jobs-rows-url="([^"]*)"`).FindStringSubmatch(page.Body)
	if page.Status != http.StatusOK || match == nil {
		return page
	}
	base, err := url.Parse(page.URL)
	if err != nil {
		e.T.Fatal(err)
	}
	relative, err := url.Parse(html.UnescapeString(match[1]))
	if err != nil {
		e.T.Fatal(err)
	}
	rows := e.HTTPGet(base.ResolveReference(relative).String())
	return HTTPResult{Status: rows.Status, Body: page.Body + rows.Body, URL: page.URL}
}

func (e *Env) HTTPPostJSON(url string, body any) HTTPResult {
	e.T.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		e.T.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(data))
	if err != nil {
		e.T.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	AuthorizeWebRequest(request)
	response, err := (&http.Client{Timeout: 10 * time.Second}).Do(request)
	if err != nil {
		e.T.Fatal(err)
	}
	defer response.Body.Close()
	result, err := io.ReadAll(response.Body)
	if err != nil {
		e.T.Fatal(err)
	}
	return HTTPResult{Status: response.StatusCode, Body: string(result)}
}

// HTTPDo sends one request with headers; a "Host" header sets the request's
// Host. body, when not empty, is sent as JSON.
func (e *Env) HTTPDo(method, url string, headers map[string]string, body string) HTTPResult {
	e.T.Helper()
	request, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		e.T.Fatal(err)
	}
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		if name == "Host" {
			request.Host = value
			continue
		}
		request.Header.Set(name, value)
	}
	AuthorizeWebRequest(request)
	response, err := (&http.Client{Timeout: 30 * time.Second}).Do(request)
	if err != nil {
		e.T.Fatal(err)
	}
	defer response.Body.Close()
	result, err := io.ReadAll(response.Body)
	if err != nil {
		e.T.Fatal(err)
	}
	return HTTPResult{Status: response.StatusCode, Body: string(result)}
}

func (e *Env) StartRun(project string, count int, async bool, runArgs ...string) ActiveRun {
	e.T.Helper()
	run := ActiveRun{Project: project}
	for i := 1; i <= count; i++ {
		name := fmt.Sprintf("hold%d", i)
		run.Jobs = append(run.Jobs, AddedJobID(e.T, e.MustRotari("add", "-p", project, flagJobName, name, "--", "sleep", "300")))
	}
	args := append([]string{"run", "-p", project, flagQuiet}, runArgs...)
	if async {
		e.MustRotari(append(args, "--async")...)
		e.T.Cleanup(func() { _ = e.command("cancel", "-p", project, "--wait").Run() })
	} else {
		client := e.command(append(args, "--disconnect-action", "cancel")...)
		if err := client.Start(); err != nil {
			e.T.Fatal(err)
		}
		e.T.Cleanup(func() {
			_ = client.Process.Kill()
			_ = client.Wait()
			_ = e.command("wait", "-p", project, "--timeout", "30s").Run()
			KillStrays(e.T, e.Root)
		})
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		running := strings.Count(e.Rotari("jobs", "--basedir", e.Base, project, "--format", "%a %s").Stdout, " running")
		if running == count {
			run.RunID = e.LastRunID(project)
			return run
		}
		if time.Now().After(deadline) {
			e.T.Fatalf("run did not start: running=%d, want=%d", running, count)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func (e *Env) CheckState(project string) string {
	e.T.Helper()
	for _, field := range strings.Fields(e.Rotari("check", project).Stdout) {
		if state, ok := strings.CutPrefix(field, "state="); ok {
			return state
		}
	}
	return ""
}

func (e *Env) RunLifecycle(project, runID string) string {
	e.T.Helper()
	var shown struct {
		Lifecycle string `json:"lifecycle"`
	}
	result := e.MustRotari("show", "-p", project, "--run-id", runID, "--json")
	if err := json.Unmarshal([]byte(result.Stdout), &shown); err != nil {
		e.T.Fatal(err)
	}
	return shown.Lifecycle
}

func (e *Env) LastRunID(project string) string {
	e.T.Helper()
	data, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "meta.json"))
	if err != nil {
		e.T.Fatal(err)
	}
	var meta struct {
		LastRunID string `json:"last_run_id"`
	}
	if err := json.Unmarshal(data, &meta); err != nil {
		e.T.Fatal(err)
	}
	if meta.LastRunID == "" {
		e.T.Fatal("no latest-started run recorded")
	}
	return meta.LastRunID
}

func (e *Env) ExportFinishedRun(project string) string {
	e.T.Helper()
	runID, _ := e.FinishedJobRun(project)
	manifest := filepath.Join(e.Root, "manifest.yaml")
	e.MustRotari("export", runID, manifest)
	return manifest
}

// GuardedCommands delete history that includes active or interrupted runs.
func GuardedCommands(project string) map[string][]string {
	return map[string][]string{
		"delete":           {"delete", "-p", project, "--all"},
		"delete --project": {"delete", "-p", project, "--project"},
	}
}

func (e *Env) OrphanRun(project, script string) string {
	e.T.Helper()
	jobID := AddedJobID(e.T, e.MustRotari("add", "-p", project, "--", "sh", "-c", script))
	client := e.command("run", "-p", project, flagQuiet)
	if err := client.Start(); err != nil {
		e.T.Fatal(err)
	}
	e.T.Cleanup(func() { _ = client.Wait() })
	WaitUntil(e.T, 15*time.Second, func() (bool, string) { return JobProcesses(e.T, e.Root, jobID) == 1, "the job did not start" })
	var lock struct {
		PID int `json:"pid"`
	}
	data, err := os.ReadFile(filepath.Join(e.Base, "projects", project, "run-locks", e.LastRunID(project)))
	if err != nil {
		e.T.Fatalf("read the run lock: %v", err)
	}
	if err := json.Unmarshal(data, &lock); err != nil || lock.PID <= 0 {
		e.T.Fatalf("the run lock does not name its supervisor (%v): %q", err, data)
	}
	if err := syscall.Kill(lock.PID, syscall.SIGKILL); err != nil {
		e.T.Fatal(err)
	}
	WaitForInterrupted(e.T, e, project)
	return jobID
}

func (e *Env) JobExitStatus(project, jobID string) string {
	e.T.Helper()
	var status string
	WaitUntil(e.T, 30*time.Second, func() (bool, string) {
		out := e.Rotari("show", "-p", project, "--job-id", jobID).Stdout
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(line, "Status:") {
				status = line
			}
		}
		return strings.Contains(status, "7"), "show reports " + status
	})
	return status
}

// KillSupervisors kills the supervisor processes of runs under root, as a
// crash would, and leaves their jobs running. It returns once they are gone,
// so a caller that then stops the jobs cannot let a supervisor record their
// results.
func KillSupervisors(t *testing.T, root string) {
	t.Helper()
	for _, pid := range supervisors(t, root) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	WaitUntil(t, 10*time.Second, func() (bool, string) {
		left := supervisors(t, root)
		return len(left) == 0, fmt.Sprintf("killed supervisors still running: %v", left)
	})
}

// underRoot reports whether process runs from root, as rotari's processes and
// their jobs do.
func underRoot(process Process, root string) bool {
	return strings.Contains(process.CommandLine(), root+string(filepath.Separator))
}

// supervisors lists the supervisor processes of runs under root. A killed
// process that is not yet reaped has no arguments, so it is not listed.
func supervisors(t *testing.T, root string) []int {
	t.Helper()
	var pids []int
	for _, process := range MustProcesses(t) {
		if underRoot(process, root) && process.HasArg(supervisorArg) {
			pids = append(pids, process.PID)
		}
	}
	return pids
}

func KillStrays(t *testing.T, root string) {
	t.Helper()
	var processes []strayProcess
	for _, process := range MustProcesses(t) {
		if !underRoot(process, root) {
			continue
		}
		if process.PGID != syscall.Getpgrp() {
			processes = append(processes, strayProcess{process.PID, process.PGID, process.HasArg(supervisorArg)})
		}
	}
	killStrayGroups(processes, func(pid int) {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		WaitUntil(t, 15*time.Second, func() (bool, string) {
			args, running, err := ProcessArgs(pid)
			if err != nil {
				t.Fatalf("cannot list processes: %v", err)
			}
			return !running || !slices.Contains(args, supervisorArg), fmt.Sprintf("supervisor %d did not stop", pid)
		})
	}, func(pgid int) {
		_ = syscall.Kill(-pgid, syscall.SIGKILL)
	})
}

type strayProcess struct {
	pid        int
	pgid       int
	supervisor bool
}

func killStrayGroups(processes []strayProcess, stopSupervisor func(int), killGroup func(int)) {
	// A supervisor can finalize its run as soon as the last job dies. Stop
	// every supervisor first and wait for it to exit before killing any jobs,
	// so crash fixtures stay interrupted regardless of /proc enumeration order.
	for _, process := range processes {
		if process.supervisor {
			stopSupervisor(process.pid)
		}
	}
	for _, process := range processes {
		killGroup(process.pgid)
	}
}

func WaitForInterrupted(t *testing.T, e *Env, project string) {
	WaitUntil(t, 15*time.Second, func() (bool, string) {
		state := e.RunLifecycle(project, e.LastRunID(project))
		return state == "interrupted", "state " + state + ", want interrupted"
	})
}

// WaitForSupervisors waits until no supervisor writes to baseDir any more. `rotari
// run` returns once its run's result is recorded, while its supervisor still logs
// that it stopped; removing its instance directory is the last thing it does.
func WaitForSupervisors(t *testing.T, baseDir string) {
	t.Helper()
	WaitForProjectSupervisors(t, baseDir, "*")
}

// WaitForProjectSupervisors is WaitForSupervisors for one project, while runs of
// others go on.
func WaitForProjectSupervisors(t *testing.T, baseDir, project string) {
	t.Helper()
	WaitUntil(t, 15*time.Second, func() (bool, string) {
		left, err := filepath.Glob(filepath.Join(baseDir, "projects", project, "supervisors", "*"))
		if err != nil {
			t.Fatal(err)
		}
		return len(left) == 0, fmt.Sprintf("supervisors still running: %v", left)
	})
}

// RemoveBaseDir removes a state directory whose runs have ended, once their
// supervisors are done with it.
func RemoveBaseDir(t *testing.T, baseDir string) {
	t.Helper()
	WaitForSupervisors(t, baseDir)
	if err := os.RemoveAll(baseDir); err != nil {
		t.Fatal(err)
	}
}

func JobProcesses(t *testing.T, root, job string) int {
	t.Helper()
	count := 0
	for _, process := range MustProcesses(t) {
		if !underRoot(process, root) {
			continue
		}
		line := process.CommandLine()
		if job == "" && !strings.Contains(line, "local-wrapper.sh") {
			continue
		}
		if job == "" || strings.Contains(line, string(filepath.Separator)+job+string(filepath.Separator)) {
			count++
		}
	}
	return count
}

// Finalized reports whether project's run runID has finalized jobID's latest
// attempt, and if not, why. A job's status file can say it failed before the
// run has taken that result: until then `lineage` and `show` already count
// the failure, but the run still answers a resubmit as if the attempt were
// running. Wait for this before acting on a job's final state.
func (e *Env) Finalized(project, runID, jobID string) (bool, string) {
	runDir := filepath.Join(e.Base, "projects", project, "runs", runID)
	jobDir, err := state.LatestAttemptJobDir(runDir, jobID)
	if err != nil {
		return false, err.Error()
	}
	if _, err := os.Stat(filepath.Join(jobDir, state.FinalResultFileName)); err != nil {
		return false, fmt.Sprintf("the run has not finalized %s yet: %v", jobID, err)
	}
	return true, ""
}

func WaitUntil(t *testing.T, timeout time.Duration, done func() (bool, string)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		if ok, message := done(); ok {
			return
		} else if time.Now().After(deadline) {
			t.Fatalf("after %s: %s", timeout, message)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func KillProcessGroup(pid int) error {
	return syscall.Kill(-pid, syscall.SIGKILL)
}

func AddedJobID(t *testing.T, result Result) string {
	t.Helper()
	match := addedJobPattern.FindStringSubmatch(result.Stdout)
	if match == nil {
		t.Fatalf("add did not print a job ID: %s", result)
	}
	return strings.TrimSpace(match[1])
}
