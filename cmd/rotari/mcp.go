package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/rotari-dev/rotari/internal/config"
	rotarimcp "github.com/rotari-dev/rotari/internal/mcp"
	"github.com/rotari-dev/rotari/internal/mcptransport"
	"github.com/rotari-dev/rotari/internal/model"
	serverinternal "github.com/rotari-dev/rotari/internal/server"
	"github.com/rotari-dev/rotari/internal/smoke"
	"github.com/rotari-dev/rotari/internal/state"
)

// cmdMCP serves rotari's MCP tools over stdio for one master directory.
// Stdout carries the protocol, so nothing else is printed there.
func cmdMCP(args []string) int {
	fs := flag.NewFlagSet("mcp", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	masterdir := cliString(fs, "masterdir", "")
	listen := cliString(fs, "listen", "")
	connect := cliBool(fs, "connect", false)
	endpoint := cliString(fs, "endpoint", "")
	tools := cliString(fs, "tools", "")
	call := cliString(fs, "call", "")
	listTools := cliBool(fs, "list-tools", false)
	arguments := cliString(fs, "arguments", "")
	jsonOutput := cliBool(fs, "json", false)
	if err := cliParse(fs, normalizeMCPListenArgs(args)); err != nil {
		return 1
	}
	if len(fs.Args()) != 0 {
		printError("usage: " + cliUsage("mcp"))
		return 1
	}
	calling := cliOptionSet(fs, "call")
	oneRequest := calling || *listTools
	switch {
	case *listen != "" && *connect:
		printError("--listen and --connect cannot be used together")
		return 1
	case calling && *call == "":
		printError("--call needs a tool name, such as --call status; --list-tools lists them")
		return 1
	case calling && *listTools:
		printError("--call and --list-tools cannot be used together")
		return 1
	case oneRequest && (*listen != "" || *connect):
		printError("--call and --list-tools connect to a running listener themselves; they cannot be used with --listen or --connect")
		return 1
	case cliOptionSet(fs, "arguments") && !calling:
		printError("--arguments requires --call")
		return 1
	case *jsonOutput && !oneRequest:
		printError("--json requires --call or --list-tools")
		return 1
	case *endpoint != "" && !*connect && !oneRequest:
		printError("--endpoint requires --connect, --call, or --list-tools")
		return 1
	case (*connect || oneRequest) && *tools != "":
		printError("--tools cannot be used with --connect, --call, or --list-tools; the listener's --tools chooses the tools")
		return 1
	case *endpoint != "" && cliOptionSet(fs, "masterdir"):
		printError("--masterdir cannot be used with --endpoint; --endpoint names the listener directly")
		return 1
	}
	if *connect || oneRequest {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		masterDir := ""
		if *endpoint == "" {
			var err error
			masterDir, err = state.ResolveMasterDir(*masterdir)
			if err != nil {
				printErrorf("failed to resolve master directory: %v", err)
				return 1
			}
		}
		if oneRequest {
			return runMCPCall(ctx, mcpCallRequest{
				MasterDir: masterDir, Endpoint: *endpoint, Tool: *call,
				Arguments: *arguments, ListTools: *listTools, JSON: *jsonOutput,
			}, os.Stdin, os.Stdout, os.Stderr)
		}
		if err := mcptransport.Connect(ctx, masterDir, *endpoint, os.Stdin, os.Stdout, os.Stderr); err != nil {
			printErrorf("MCP connection failed: %v", err)
			return 1
		}
		return 0
	}
	masterDir, err := state.ResolveMasterDir(*masterdir)
	if err != nil {
		printErrorf("failed to resolve master directory: %v", err)
		return 1
	}
	listening := *listen != ""
	toolProfile := *tools
	if toolProfile == "" {
		if listening {
			toolProfile = "cli"
		} else {
			toolProfile = "agent"
		}
	}
	if toolProfile != "agent" && toolProfile != "cli" {
		printErrorf("invalid --tools %q: choose agent or cli", toolProfile)
		return 1
	}
	// An agent marks the runs it starts through MCP by setting ROTARI_ACTOR
	// in the environment it starts this server with.
	actor, err := model.NormalizeActor(os.Getenv(envActor))
	if err != nil {
		printErrorf("invalid %s: %v", envActor, err)
		return 1
	}
	// Resolve once, before serving concurrent requests. In-process previews
	// and every supervisor (including smoke's then-run) use this registry.
	if err := os.Setenv(envMasterDir, masterDir); err != nil {
		printErrorf("failed to set MCP master directory: %v", err)
		return 1
	}
	options := rotarimcp.Options{
		NewJobID: makeJobID, StartRun: startRunForMCP, Actor: actor,
		SmokeSettings: smokeSettingsForMCP,
		FileConfig:    fileConfigForMCP,
		RunCLI: func(ctx context.Context, invocation rotarimcp.CLIInvocation) (rotarimcp.CLIResult, error) {
			return runMCPCLI(ctx, masterDir, invocation)
		},
		CLICommand: mcpCLICommand,
	}
	// The server checks every listed coordinator, not only the runs it
	// starts, so an agent hears of a run that stopped.
	go watchCoordinatorList(masterDir)
	var server *mcpsdk.Server
	if toolProfile == "cli" {
		server = rotarimcp.NewCLIServer(masterDir, options)
	} else {
		server = rotarimcp.NewServer(masterDir, options)
	}
	if listening {
		socketPath, ok := strings.CutPrefix(*listen, "unix:")
		if !ok {
			printError("MCP listener must use unix:/absolute/socket/path; TCP is not supported, so connect from another host with --connect --endpoint ssh:HOST:/absolute/socket/path")
			return 1
		}
		executable, err := os.Executable()
		if err != nil {
			printErrorf("failed to resolve rotari executable: %v", err)
			return 1
		}
		listener, err := mcptransport.Listen(masterDir, socketPath, executable, versionString(), toolProfile)
		if errors.Is(err, mcptransport.ErrSocketPathTooLong) {
			printErrorf("failed to start MCP listener: %v; choose a shorter path with --listen unix:/absolute/path", err)
			return 1
		}
		if err != nil {
			printErrorf("failed to start MCP listener: %v", err)
			return 1
		}
		defer listener.Close()
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		announceMCPListener(os.Stdout, masterDir, listener.Endpoint())
		if err := listener.Serve(ctx, server); err != nil {
			printErrorf("MCP listener failed: %v", err)
			return 1
		}
		fmt.Println("rotari mcp listener stopped")
		return 0
	}
	if err := mcpStdioError(server.Run(context.Background(), &mcpsdk.StdioTransport{})); err != nil {
		printErrorf("MCP server failed: %v", err)
		return 1
	}
	return 0
}

// announceMCPListener tells the person who started a listener where it is
// and how clients reach it. Stdout is free here: the protocol uses the socket.
func announceMCPListener(writer io.Writer, masterDir string, endpoint mcptransport.Endpoint) {
	fmt.Fprintf(writer, "rotari mcp listening on unix:%s\n", endpoint.Socket)
	fmt.Fprintf(writer, "  master directory: %s\n", masterDir)
	fmt.Fprintf(writer, "  tools: %s\n", endpoint.Tools)
	fmt.Fprintf(writer, "  pid: %d\n", endpoint.PID)
	fmt.Fprintln(writer, "Connect by configuring an MCP client to run one of:")
	fmt.Fprintf(writer, "  rotari mcp --connect --masterdir %s    (any host that sees this master directory)\n", mcpShellWord(masterDir))
	fmt.Fprintf(writer, "  rotari mcp --connect --endpoint %s    (this host)\n", mcpShellWord("unix:"+endpoint.Socket))
	fmt.Fprintf(writer, "  rotari mcp --connect --endpoint %s    (another host, over SSH)\n", mcpShellWord("ssh:"+endpoint.Host+":"+endpoint.Socket))
	fmt.Fprintln(writer, "Stop with Ctrl-C or SIGTERM. Sessions are logged on stderr.")
}

func mcpShellWord(value string) string {
	const safe = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789@%+=:,./_-"
	if value != "" && strings.Trim(value, safe) == "" {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func normalizeMCPListenArgs(args []string) []string {
	normalized := append([]string(nil), args...)
	for index, arg := range normalized {
		if arg == "--listen" && (index+1 == len(normalized) || normalized[index+1] == "" || strings.HasPrefix(normalized[index+1], "-")) {
			normalized[index] = "--listen=unix:"
		} else if arg == "--listen=" {
			normalized[index] = "--listen=unix:"
		}
	}
	return normalized
}

// limitedCLIWriter captures a command's output for an MCP response: its
// first maxCLIOutputBytes and its last maxCLIOutputBytes, while counting all
// of it, so log output can be shown by its end.
type limitedCLIWriter struct {
	mu           sync.Mutex
	buffer       bytes.Buffer
	tail         []byte
	totalBytes   int64
	newlineCount int
	lastByte     byte
	truncated    bool
}

func (writer *limitedCLIWriter) Write(data []byte) (int, error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	writer.totalBytes += int64(len(data))
	writer.newlineCount += bytes.Count(data, []byte{'\n'})
	if len(data) > 0 {
		writer.lastByte = data[len(data)-1]
	}
	remaining := maxCLIOutputBytes - writer.buffer.Len()
	if remaining > 0 {
		if len(data) < remaining {
			_, _ = writer.buffer.Write(data)
		} else {
			_, _ = writer.buffer.Write(data[:remaining])
		}
	}
	if len(data) >= maxCLIOutputBytes {
		writer.tail = append(writer.tail[:0], data[len(data)-maxCLIOutputBytes:]...)
	} else {
		writer.tail = append(writer.tail, data...)
		if excess := len(writer.tail) - maxCLIOutputBytes; excess > 0 {
			writer.tail = append(writer.tail[:0], writer.tail[excess:]...)
		}
	}
	if writer.totalBytes > maxCLIOutputBytes {
		writer.truncated = true
	}
	return len(data), nil
}

// result returns the captured start, the byte and line counts, whether the
// output was cut, and, when it was, its captured end.
func (writer *limitedCLIWriter) result() (string, int64, int, bool, string) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	lines := writer.newlineCount
	if writer.totalBytes > 0 && writer.lastByte != '\n' {
		lines++
	}
	tail := ""
	if writer.truncated {
		tail = string(writer.tail)
	}
	return writer.buffer.String(), writer.totalBytes, lines, writer.truncated, tail
}

const maxCLIOutputBytes = 64 * 1024

func runMCPCLI(ctx context.Context, masterDir string, invocation rotarimcp.CLIInvocation) (rotarimcp.CLIResult, error) {
	executable, err := os.Executable()
	if err != nil {
		return rotarimcp.CLIResult{}, fmt.Errorf("resolve rotari executable: %w", err)
	}
	if invocation.CWD == "" {
		return rotarimcp.CLIResult{}, errors.New("MCP CLI invocation has no working directory")
	}
	command := exec.CommandContext(ctx, executable, invocation.Args...)
	command.Dir = invocation.CWD
	command.Env = mcpCLIEnvironment(masterDir, os.Environ())
	command.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, stderr := &limitedCLIWriter{}, &limitedCLIWriter{}
	command.Stdout, command.Stderr = stdout, stderr
	err = command.Run()
	result := rotarimcp.CLIResult{Stdout: "", Stderr: ""}
	result.Stdout, result.StdoutBytes, result.StdoutLines, result.StdoutTruncated, result.StdoutTail = stdout.result()
	result.Stderr, result.StderrBytes, result.StderrLines, result.StderrTruncated, _ = stderr.result()
	if err == nil {
		return result, nil
	}
	if ctx.Err() != nil {
		return result, ctx.Err()
	}
	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		result.ExitCode = exitError.ExitCode()
		return result, nil
	}
	return result, fmt.Errorf("run rotari %v: %w", invocation.Args, err)
}

// mcpCLIEnvironment is the environment of a command an MCP CLI-shaped tool
// runs. It drops the job-context variables (those environmentDefinitions
// marks Job or Array) that a listener started inside a job inherits, such as
// ROTARI_RUN_ID or ROTARI_PROJECT_NAME, so they cannot redirect a call, and
// keeps the user's other defaults, such as ROTARI_RUN_SLURM_OPTIONS. It
// sets the listener's master directory and marks runs as started by MCP.
func mcpCLIEnvironment(masterDir string, environment []string) []string {
	dropped := map[string]bool{envMasterDir: true, envInternalStartedBy: true}
	for _, name := range mcpDroppedEnvironmentVariables() {
		dropped[name] = true
	}
	clean := make([]string, 0, len(environment)+2)
	for _, entry := range environment {
		name, _, ok := strings.Cut(entry, "=")
		if ok && !dropped[name] {
			clean = append(clean, entry)
		}
	}
	clean = append(clean, envMasterDir+"="+masterDir, envInternalStartedBy+"="+model.StartedByMCP)
	return clean
}

// mcpDroppedEnvironmentVariables lists the job-context variables the MCP
// CLI-shaped tools do not pass on: those a job's environment sets.
func mcpDroppedEnvironmentVariables() []string {
	var names []string
	for _, definition := range environmentDefinitions() {
		if definition.Job || definition.Array {
			names = append(names, definition.Name)
		}
	}
	return names
}

// mcpCLICommand returns command's definition from cliCommandSpecs, for the
// MCP CLI-shaped tools to build their arguments against.
func mcpCLICommand(name string) (rotarimcp.CLICommand, bool) {
	for _, spec := range cliCommandSpecs {
		if spec.Name != name {
			continue
		}
		command := rotarimcp.CLICommand{Options: make(map[string]rotarimcp.CLIOption, len(spec.Flags)), Positional: spec.Positional != ""}
		for _, subcommand := range spec.Subcommands {
			command.Subcommands = append(command.Subcommands, subcommand.Name)
		}
		for _, flagSpec := range spec.Flags {
			command.Options[flagSpec.Name] = rotarimcp.CLIOption{TakesValue: flagSpec.ValueName != "", Repeated: cliFlagRepeated(flagSpec)}
		}
		return command, true
	}
	return rotarimcp.CLICommand{}, false
}

// mcpStdioError treats the SDK's write-after-EOF shutdown race as a clean
// disconnect. go-sdk v1.4.1 ignores a read EOF in Wait, but a response racing
// with that EOF records ErrServerClosing as its write error. The SDK wraps
// only ErrServerClosing (%w), not EOF (%v), so errors.Is(err, io.EOF) cannot
// identify it. Match this exact typed error, not other shutdown/I/O failures.
func mcpStdioError(err error) error {
	var rpcErr *jsonrpc.Error
	// -32004 is go-sdk's internal ErrServerClosing code, not exported by jsonrpc.
	if errors.As(err, &rpcErr) && rpcErr.Code == -32004 && err.Error() == "server is closing: "+io.EOF.Error() {
		return nil
	}
	return err
}

// startRunForMCP starts paths' supervisor, as `rotari run` does in
// request.CWD, and sends it request.
func startRunForMCP(paths state.ProjectPaths, request serverinternal.Request) (serverinternal.Response, error) {
	if request.CWD == "" {
		return serverinternal.Response{}, errors.New("an MCP run start has no working directory")
	}
	// A smoke run runs with the configuration of the project it tries.
	configProject := paths.ProjectName
	if request.Smoke != nil {
		configProject = request.Smoke.Project
		if err := createSmokeProject(paths); err != nil {
			return serverinternal.Response{}, err
		}
	}
	layers, err := config.LoadLayers(request.CWD, paths.BaseDir, configProject)
	if err != nil {
		return serverinternal.Response{}, err
	}
	loaded := config.Loaded{Values: map[string]any{}}
	for _, layer := range layers {
		loaded.Add(layer)
	}
	request.FileConfig, err = loaded.Snapshot()
	if err != nil {
		return serverinternal.Response{}, err
	}
	// The run honors the concurrency limits rotari run or, for a retry,
	// rotari retry would read in cwd; the levels above the run are read by
	// the run itself.
	command := "run"
	if request.Selection == model.ResultSelection(true, true, false) {
		command = "retry"
	}
	configured, err := configuredRunLimits(layers, command)
	if err != nil {
		return serverinternal.Response{}, err
	}
	request.LocalConcurrency, request.BatchMaxActive, request.ExecutorSettings = configured.LocalConcurrency, configured.BatchMaxActive, configured.ExecutorSettings
	request.TotalConcurrency, request.TagConcurrency, request.ConcurrencySources = configured.TotalConcurrency, configured.TagConcurrency, configured.ConcurrencySources
	reportInterruptedProject(paths)
	client, err := startSupervisor(paths)
	if err != nil {
		return serverinternal.Response{}, err
	}
	defer client.Close()
	return client.Send(request)
}

// fileConfigForMCP returns the config `rotari run` of paths' project, run
// in cwd, reads.
func fileConfigForMCP(paths state.ProjectPaths, cwd string) (*model.FileConfigSnapshot, error) {
	loaded, err := config.Load(cwd, paths.BaseDir, paths.ProjectName)
	if err != nil {
		return nil, err
	}
	return loaded.Snapshot()
}

// smokeSettingsForMCP returns the [smoke] settings the configuration sets
// for paths' project, as `rotari run --smoke` run in cwd reads them without
// flags.
func smokeSettingsForMCP(paths state.ProjectPaths, cwd string) (smoke.Settings, error) {
	loaded, err := config.Load(cwd, paths.BaseDir, paths.ProjectName)
	if err != nil {
		return smoke.Settings{}, err
	}
	return smoke.ParseConfig(loaded.Values[smoke.ConfigSection])
}
