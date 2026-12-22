package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/rotari-dev/rotari/internal/project"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/state"
	"github.com/rotari-dev/rotari/internal/supervisor"
)

const maxServerLogSize = 1 << 20

// serverIdleTimeout stops a supervisor whose client never sent its run
// request.
const serverIdleTimeout = time.Minute

// cmdServer dispatches server lifecycle subcommands such as status, list, and
// shutdown.
func cmdServer(args []string) int {
	if len(args) == 0 {
		printError("usage: " + cliUsage("server"))
		return 1
	}

	if isHelpArgument(args[0]) {
		printSubcommandHelp("server")
		return 1
	}
	switch args[0] {
	case "shutdown":
		return cmdServerShutdown(args[1:])
	case "status":
		return cmdServerStatus(args[1:])
	case "list":
		return cmdServerList(args[1:])
	default:
		return printUnknownSubcommand("server", args[0])
	}
}

// startSupervisor starts the supervisor of one run of paths' project. Tests
// replace it to serve the run in their own process.
var startSupervisor = startSupervisorProcess

// startSupervisorProcess starts the supervisor of one run of paths' project
// as a child of this process, pinning the registry independently of the
// run's job environment; a supervisor is never reused.
// The returned client is connected to it through inherited pipes.
func startSupervisorProcess(paths state.ProjectPaths) (*serverinternal.Client, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("failed to detect executable path: %w", err)
	}
	command := []string{exe, "__server", "--basedir", paths.BaseDir, "--project-name", paths.ProjectName}
	// MCP has already resolved this to an absolute path. Do not introduce
	// a new job variable for a CLI that uses the default registry.
	client, err := serverinternal.Start(command, serverLogPath(paths.BaseDir), os.Getenv(envMasterDir))
	if errors.Is(err, serverinternal.ErrAlreadyRunning) {
		return nil, alreadyRunningError(paths)
	}
	return client, err
}

// alreadyRunningError reports that paths' project has another supervisor.
func alreadyRunningError(paths state.ProjectPaths) error {
	return fmt.Errorf("project %q already has a run starting or running", paths.ProjectName)
}

// runningSupervisor holds an instance lease, or a legacy project lease.
type runningSupervisor struct {
	paths      state.ProjectPaths
	pid        int
	instanceID string
}

func projectSupervisors(paths state.ProjectPaths) ([]runningSupervisor, error) {
	instances, err := serverinternal.ProjectInstances(paths)
	if err != nil {
		return nil, err
	}
	var supervisors []runningSupervisor
	for _, instance := range instances {
		supervisors = append(supervisors, runningSupervisor{paths: paths, pid: instance.PID, instanceID: instance.ID})
	}
	return supervisors, nil
}

// runningSupervisors returns the supervisors of baseDir's projects that
// hold their lease, in project order, and an error naming each project whose
// supervisors could not be read, so a caller still acts on the others.
func runningSupervisors(baseDir string) ([]runningSupervisor, []error, error) {
	names, err := state.ProjectNamesOrNone(baseDir)
	if err != nil {
		return nil, nil, err
	}
	var supervisors []runningSupervisor
	var problems []error
	for _, name := range names {
		paths, err := state.ResolveProjectPaths(baseDir, name)
		if err != nil {
			continue
		}
		projectServers, err := projectSupervisors(paths)
		if err != nil {
			problems = append(problems, fmt.Errorf("project %q: %w", name, err))
			continue
		}
		supervisors = append(supervisors, projectServers...)
	}
	return supervisors, problems, nil
}

// cmdServerStatus reports the running supervisors of the selected base
// directory, including multiple supervisors of the same project.
func cmdServerStatus(args []string) int {
	fs := flag.NewFlagSet("server status", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	baseDir, _, err := state.ResolveBaseDir(*basedir)
	if err != nil {
		printErrorf("failed to resolve state directory: %v", err)
		return 1
	}
	supervisors, problems, err := runningSupervisors(baseDir)
	if err != nil {
		printErrorf("failed to list projects: %v", err)
		return 1
	}
	code := reportSupervisorProblems(problems)
	if len(supervisors) == 0 {
		printError("server is not running")
		return 1
	}
	for _, supervisor := range supervisors {
		fmt.Printf("server is running pid=%d project=%s instance=%s state=%s\n", supervisor.pid, supervisor.paths.ProjectName, supervisor.instanceID, baseDir)
	}
	return code
}

// reportSupervisorProblems prints each project whose supervisors could not
// be read, and returns the exit code they call for.
func reportSupervisorProblems(problems []error) int {
	for _, problem := range problems {
		printErrorf("failed to read supervisors of %v", problem)
	}
	if len(problems) > 0 {
		return 1
	}
	return 0
}

// cmdServerList lists registered servers from the master registry.
func cmdServerList(args []string) int {
	fs := flag.NewFlagSet("server list", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	masterdir := cliString(fs, "masterdir", "")
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	masterDir, err := state.ResolveMasterDir(*masterdir)
	if err != nil {
		printErrorf("failed to resolve master directory: %v", err)
		return 1
	}
	servers, err := listServers(masterDir)
	if err != nil {
		printErrorf("failed to list servers: %v", err)
		return 1
	}
	fmt.Printf("master=%s\n%s\n", masterDir, formatServerList(servers))
	return 0
}

// shutdownTimeout bounds how long server shutdown waits for a supervisor to
// release its lease.
const shutdownTimeout = coordinatorStopTimeout + 5*time.Second

// cmdServerShutdown stops every running supervisor of the selected base
// directory with SIGTERM and waits for each to release its lease.
func cmdServerShutdown(args []string) int {
	fs := flag.NewFlagSet("server shutdown", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	baseDir, _, err := state.ResolveBaseDir(*basedir)
	if err != nil {
		printErrorf("failed to resolve state directory: %v", err)
		return 1
	}
	supervisors, problems, err := runningSupervisors(baseDir)
	if err != nil {
		printErrorf("failed to list projects: %v", err)
		return 1
	}
	code := reportSupervisorProblems(problems)
	if len(supervisors) == 0 {
		printError("server is not running")
		return 1
	}
	for _, supervisor := range supervisors {
		if err := stopSupervisor(supervisor); err != nil {
			printErrorf("failed to stop server of project %q: %v", supervisor.paths.ProjectName, err)
			code = 1
			continue
		}
		fmt.Print(colorMessage("server stopped (project " + supervisor.paths.ProjectName + ")\n"))
	}
	return code
}

// stopSupervisor sends SIGTERM to supervisor and waits until its lease is
// released.
func stopSupervisor(supervisor runningSupervisor) error {
	dir, err := state.SupervisorDir(supervisor.paths, supervisor.instanceID)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(shutdownTimeout)
	// A supervisor has no PID record just after it starts, until it writes
	// one, and once its run's jobs have ended, until it exits (COORD-7).
	for supervisor.pid == 0 {
		pid, running := serverinternal.Running(dir)
		if !running {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("its PID record %s is unreadable", serverinternal.PIDPath(dir))
		}
		supervisor.pid = pid
		if pid == 0 {
			time.Sleep(20 * time.Millisecond)
		}
	}
	if err := syscall.Kill(supervisor.pid, syscall.SIGTERM); err != nil {
		return fmt.Errorf("signal pid %d: %w", supervisor.pid, err)
	}
	for {
		if _, running := serverinternal.Running(dir); !running {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("pid %d still holds the lease after %s", supervisor.pid, shutdownTimeout)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// cmdServerProcess runs the hidden supervisor process of one run of one
// project.
func cmdServerProcess(args []string) int {
	fs := flag.NewFlagSet("__server", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	basedir := cliString(fs, "basedir", "")
	projectName := cliString(fs, "project-name", "")
	if err := cliParse(fs, args); err != nil {
		return 1
	}
	paths, err := state.ResolveProjectPaths(*basedir, *projectName)
	if err != nil {
		printErrorf("failed to resolve project: %v", err)
		return 1
	}
	conn, err := serverinternal.InheritedConn()
	if err != nil {
		printError(err)
		return 1
	}
	return runServer(paths, conn)
}

// runServer serves the run of paths' project to the client on conn and
// returns once the supervisor stops.
func runServer(paths state.ProjectPaths, conn io.ReadWriteCloser) int {
	defer conn.Close()
	logger := newServerLogger(paths)
	fail := func(err error) int {
		// Until it accepts a run, a detached server's output is discarded,
		// so record why it stopped and tell the client.
		if !errors.Is(err, serverinternal.ErrAlreadyRunning) {
			logger.Writef("start failed: %v", err)
		}
		_ = serverinternal.Ready(conn, err)
		return 1
	}
	// The project exists: the run client checked it before starting this
	// process, and the supervisor must not create one.
	releaseState, err := state.AcquireStateLock(paths.StateLockFile)
	if err != nil {
		return fail(err)
	}
	instanceID := makeRunID()
	leaseDir, err := createSupervisorDirectory(paths, instanceID)
	releaseState()
	if err != nil {
		return fail(err)
	}
	defer func() {
		if err := os.RemoveAll(leaseDir); err != nil {
			logger.Writef("remove supervisor directory: %v", err)
		}
	}()
	release, err := serverinternal.Acquire(leaseDir, state.FileMode())
	if err != nil {
		return fail(err)
	}
	defer release()
	masterDir, err := state.ResolveMasterDir("")
	if err != nil {
		return fail(fmt.Errorf("failed to resolve master directory: %w", err))
	}
	record := serverRecord{
		BaseDir: paths.BaseDir, Project: paths.ProjectName, InstanceID: instanceID, PID: os.Getpid(),
		StartedAt: nowRFC3339(), LastSeen: nowRFC3339(),
	}
	if err := registerServer(masterDir, record); err != nil {
		return fail(fmt.Errorf("failed to register server: %w", err))
	}
	defer func() {
		if err := unregisterServer(masterDir, paths.BaseDir, paths.ProjectName, instanceID); err != nil {
			logger.Writef("unregister supervisor: %v", err)
		}
	}()
	if err := registerBasedir(paths.BaseDir); err != nil {
		return fail(fmt.Errorf("failed to register state directory: %w", err))
	}

	// Notification warnings of the runs this process coordinates go to the
	// run's notify-command.log and to server.log.
	runNotifications.Warnf = logger.Writef
	ops := supervisorOperations(paths, logger)
	ops.CaptureOutput = captureCoordinatorOutput
	interrupt := make(chan struct{})
	ops.Runner.Interrupt = interrupt
	ops.NewRunID = func() string { return instanceID }
	ops.Runner.ExecutionEnded = func(state.ProjectPaths, error) {
		if err := serverinternal.Withdraw(leaseDir); err != nil {
			logger.Writef("%v", err)
		}
	}
	server := serverinternal.New(ops, logger)
	logger.Writef("started pid=%d instance=%s", os.Getpid(), instanceID)
	defer logger.Writef("stopped")
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(signals)
	if err := serverinternal.Ready(conn, nil); err != nil {
		logger.Writef("client gone before the run request: %v", err)
		return 1
	}
	idleDone := make(chan struct{})
	go func() {
		defer close(idleDone)
		server.WatchIdle(5*time.Second, serverIdleTimeout, func() {
			if err := touchServerRecord(masterDir, paths.BaseDir, paths.ProjectName, instanceID); err != nil {
				logger.Writef("update supervisor registry: %v", err)
			}
		})
	}()
	go server.Serve(conn)
	select {
	case received := <-signals:
		close(interrupt)
		if err := noticeCoordinatorStop(ops.Runner, paths, instanceID, received); err != nil {
			logger.Writef("WARNING: coordinator stop notification: %v", err)
		}
		server.Stop()
	case <-server.Done():
	}
	<-idleDone
	return 0
}

// captureCoordinatorOutput points this supervisor's standard output and
// standard error, until now the null device, at the coordinator log of the
// run it accepted: its job lines, the warnings it prints, and the Go
// runtime's report if it crashes then land with the run.
func captureCoordinatorOutput(runDir string) error {
	host, err := os.Hostname()
	if err != nil {
		host = "unknown host"
	}
	file, err := state.OpenCoordinatorLog(runDir, fmt.Sprintf("PID %d on %s, %s", os.Getpid(), host, versionString()), time.Now())
	if err != nil {
		return err
	}
	defer file.Close()
	return redirectSupervisorOutput(file)
}

// redirectSupervisorOutput is redirectOutput. Tests that serve a supervisor
// in their own process replace it, so the coordinator log does not take over
// the test binary's standard output and standard error.
var redirectSupervisorOutput = redirectOutput

// The caller holds the project state lock, so deletion cannot race creation.
func createSupervisorDirectory(paths state.ProjectPaths, instanceID string) (string, error) {
	if err := project.EnsureStartable(paths); err != nil {
		return "", err
	}
	dir, err := state.SupervisorDir(paths, instanceID)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(paths.SupervisorsDir, state.DirectoryMode()); err != nil {
		return "", err
	}
	if err := os.Mkdir(dir, state.DirectoryMode()); err != nil {
		return "", fmt.Errorf("create supervisor instance: %w", err)
	}
	return dir, nil
}

func serverLogPath(baseDir string) string {
	return filepath.Join(baseDir, "server.log")
}

// newServerLogger returns the log of the supervisor of paths' project, which
// shares the base directory's server.log with other projects' supervisors.
func newServerLogger(paths state.ProjectPaths) *serverinternal.Logger {
	return &serverinternal.Logger{Path: serverLogPath(paths.BaseDir), FileMode: state.FileMode(), MaxBytes: maxServerLogSize, Prefix: "project=" + paths.ProjectName + " "}
}

// newRotariServer returns a supervisor for paths' project that is served
// through Handle.
func newRotariServer(paths state.ProjectPaths) *serverinternal.Server {
	logger := newServerLogger(paths)
	return serverinternal.New(supervisorOperations(paths, logger), logger)
}

// supervisorOperations performs the run of paths' project.
func supervisorOperations(paths state.ProjectPaths, logger *serverinternal.Logger) supervisor.Operations {
	runner := projectRunner()
	// The supervisor's output is a file only once it accepts a run
	// (captureCoordinatorOutput); its run errors belong in server.log.
	runner.Errorf = logger.Writef
	return supervisor.Operations{
		BaseDir: paths.BaseDir, Project: paths.ProjectName, Controller: jobController(), Runner: runner,
		NewRunID: makeRunID, Logf: logger.Writef, StartThenRun: startThenRun(paths.BaseDir),
	}
}

// startThenRun starts the real run a passed smoke run asks for in its own
// supervisor, as `rotari run --async` would, and returns its acceptance.
func startThenRun(baseDir string) func(serverinternal.Request) (serverinternal.Response, error) {
	return func(request serverinternal.Request) (serverinternal.Response, error) {
		paths, err := state.ResolveProjectPaths(baseDir, request.QueueName)
		if err != nil {
			return serverinternal.Response{}, err
		}
		client, err := startSupervisor(paths)
		if err != nil {
			return serverinternal.Response{}, err
		}
		defer client.Close()
		return client.Send(request)
	}
}
