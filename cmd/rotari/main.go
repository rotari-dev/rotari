package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/rotari-dev/rotari/internal/executor"
	"github.com/rotari-dev/rotari/internal/jobcontrol"
	"github.com/rotari-dev/rotari/internal/launcher"
	"github.com/rotari-dev/rotari/internal/model"
	"github.com/rotari-dev/rotari/internal/notificationlog"
	"github.com/rotari-dev/rotari/internal/notifydelivery"
	"github.com/rotari-dev/rotari/internal/project"
	"github.com/rotari-dev/rotari/internal/queueops"
	"github.com/rotari-dev/rotari/internal/state"
)

const jobIDLen = 9
const commandJSONName = "command.json"
const mimeApplicationJSON = "application/json"

func main() {
	code := run(os.Args[1:])
	os.Exit(code)
}

// run runs the command args name. A command that printed its help exits 0,
// although its parse reported flag.ErrHelp.
func run(args []string) int {
	helpShown = false
	if len(args) > 0 {
		cliConfigCommand = args[0]
		if wantsMachineReply(args[0], args[1:]) {
			machineCLI = &machineInvocation{}
			defer func() { machineCLI = nil }()
		}
	}
	code := dispatch(args)
	if helpShown {
		return 0
	}
	if machineCLI != nil && !machineCLI.replied && code != 0 {
		if code == 1 {
			code = 4 // No job result: do not report a confirmed job failure.
		}
		if writeCode := printMachineJSON(struct {
			SchemaVersion int     `json:"schema_version"`
			ExitCode      int     `json:"exit_code"`
			Message       *string `json:"message"`
		}{machineSchemaVersion, code, optionalString(machineCLI.message)}); writeCode != 0 {
			return writeCode
		}
	}
	return code
}

func dispatch(args []string) int {
	if len(args) == 0 {
		printUsage()
		return 1
	}
	if args[0] == "__log-forward" {
		return executor.RunLogForward(args[1:])
	}
	// Delivers one notification a reader found, apart from it.
	if args[0] == notifydelivery.DetachedCommand {
		return notifydelivery.RunDetached(args[1:], os.Stdin)
	}
	// The wrapper of one launched command; it loads no configuration.
	if args[0] == launcher.WrapperCommand {
		return launcher.RunWrapper(args[1:])
	}
	if isHelpArgument(args[0]) || args[0] == "help" {
		printUsage()
		return 0
	}
	if !knownSubcommand(args[0]) {
		return unknownSubcommand(args[0])
	}
	cliConfigCommand = args[0]
	// Commands that parse no options of their own still answer --help.
	if len(args) == 2 && isHelpArgument(args[1]) && args[0] == "--version" {
		writeCommandHelp(os.Stdout, "version", nil)
		return 0
	}
	if len(args) == 2 && isHelpArgument(args[1]) && (args[0] == "schema" || args[0] == "env" || args[0] == "version") {
		writeCommandHelp(os.Stdout, args[0], nil)
		return 0
	}
	if args[0] != "__server" && args[0] != schedulerCommand && args[0] != "init" && args[0] != "config" && args[0] != "schema" && args[0] != "guide" && args[0] != "probe" && args[0] != "--version" && args[0] != "version" {
		if err := loadCLIConfigForCommand(args[0], args[1:]); err != nil {
			printErrorf("failed to load config: %v", err)
			return 1
		}
		warnMissingGivenBaseDir(args[0], args[1:])
	}
	if args[0] == "--version" || args[0] == "version" {
		return cmdVersion(args[1:])
	}
	// A CLI command prints commands for the user who ran it, so it omits an
	// implicit --basedir (CLI-22). Servers print for readers elsewhere.
	if args[0] != "__server" && args[0] != schedulerCommand && args[0] != "web" && args[0] != "mcp" && args[0] != "tableview" {
		project.SetCommandLocation(hintLocation)
	}

	checkCoordinatorsAtStart(args[0], args[1:])
	warnInterruptedRuns(args[0], args[1:])

	switch args[0] {
	case "init":
		return cmdInit(args[1:])
	case "config":
		return cmdConfig(args[1:])
	case "check":
		return cmdCheck(args[1:])
	case "probe":
		return cmdProbe(args[1:])
	case "info":
		return cmdInfo(args[1:])
	case "reset":
		return cmdReset(args[1:])
	case "cancel":
		return cmdCancel(args[1:])
	case "resubmit":
		return cmdResubmit(args[1:])
	case "suspend":
		return cmdJobSignal(args[1:], "suspend")
	case "resume":
		return cmdJobSignal(args[1:], "resume")
	case "delete":
		return cmdDelete(args[1:])
	case "gc":
		return cmdGC(args[1:])
	case "unlock":
		return cmdUnlock(args[1:])
	case "continue":
		return cmdContinue(args[1:])
	case "notes":
		return cmdNotes(args[1:])
	case "change":
		return cmdChange(args[1:])
	case "export":
		return cmdExport(args[1:])
	case "import":
		return cmdImport(args[1:])
	case "remove":
		return cmdRemove(args[1:])
	case "show":
		return cmdShow(args[1:])
	case "basedirs":
		return cmdBasedirs(args[1:])
	case "projects":
		return cmdProjects(args[1:])
	case "runs":
		return cmdRuns(args[1:])
	case "status":
		return cmdStatus(args[1:])
	case "notifications":
		return cmdNotifications(args[1:])
	case "stickies":
		return cmdStickies(args[1:])
	case "lineage":
		return cmdLineage(args[1:])
	case "jobs":
		return cmdJobs(args[1:])
	case "usage":
		return cmdUsage(args[1:])
	case "host-report":
		return cmdHostReport(args[1:])
	case "probe-hosts":
		return cmdProbeHosts(args[1:])
	case "wait":
		return cmdWait(args[1:])
	case "run":
		return cmdRun(args[1:])
	case "retry":
		return cmdRetry(args[1:])
	case "add":
		return cmdAdd(args[1:])
	case "copy":
		return cmdCopy(args[1:])
	case "server":
		return cmdServer(args[1:])
	case "web":
		return cmdWeb(args[1:])
	case "mcp":
		return cmdMCP(args[1:])
	case "tableview":
		return cmdTableView(args[1:])
	case "env":
		return cmdEnvironment(args[1:])
	case "bug-report":
		return cmdBugReport(args[1:])
	case "completion":
		return cmdCompletion(args[1:])
	case "schema":
		return cmdSchema(args[1:])
	case "guide":
		return cmdGuide(args[1:])
	case "__complete":
		return cmdComplete(args[1:])
	case "__server":
		return cmdServerProcess(args[1:])
	case schedulerCommand:
		return cmdScheduler(args[1:])
	default:
		return unknownSubcommand(args[0])
	}
}

// knownSubcommand reports whether dispatch has a command named name. Unknown
// names are rejected before configuration is loaded: reading their options
// needs the command's option metadata, which they do not have.
func knownSubcommand(name string) bool {
	switch name {
	case "--version", "__complete", "__server", schedulerCommand:
		return true
	}
	return slices.Contains(cliCommandNames(), name)
}

func unknownSubcommand(name string) int {
	if suggestion := cliSimilarCommand(name); suggestion != "" {
		printErrorf("unknown subcommand: %s; did you mean %s?", name, suggestion)
		printError("usage: " + cliUsage(suggestion))
		return 1
	}
	printErrorf("unknown subcommand: %s", name)
	printError("available subcommands: " + strings.Join(cliCommandNames(), ", "))
	return 1
}

func printUsage() {
	fmt.Println("rotari: lightweight local job queue")
	fmt.Println("")
	fmt.Println("Coding agents: run `rotari guide` first for the recommended workflow; `rotari COMMAND --help` lists a command's usage and options.")
	fmt.Println("")
	fmt.Println("Usage: rotari COMMAND [options] [arguments]")
	fmt.Println("")
	fmt.Println("Commands:")
	// One line per command keeps this short; each command's own --help has
	// its full usage, which repeated here would cost several times as much.
	width := 0
	for _, command := range cliCommandSpecs {
		width = max(width, len(command.Name))
	}
	for _, command := range cliCommandSpecs {
		fmt.Printf("  %-*s  %s\n", width, command.Name, command.Description)
	}
}

func formatProjectRunningError(paths state.ProjectPaths, runID string) string {
	return fmt.Sprintf("%s\n  Run: %s\n\nWait for completion:\n  rotari wait %s--run-id %s\n\nCancel run:\n  rotari cancel %s\n",
		redError(fmt.Sprintf("project '%s' is running; new jobs are not allowed", paths.ProjectName)),
		runID, runHintLocation(paths), executor.ShellQuote(runID), hintLocation(paths))
}

func runOneJob(runDir string, job model.JobSpec) model.JobResult {
	return executor.RunLocalJob(runDir, model.JobSpec(job), jsonStore(), jobLogf)
}

const (
	stateFileCommandsJSON  = "commands.json"
	stateFileSummaryJSON   = "summary.json"
	stateFileSchedulerJSON = "scheduler_status.json"
	stateFileStatusJSON    = "status.json"
	stateFileStatus        = "status"
	stateFileSubmittedAt   = "submitted_at"
	stateFileFinishedAt    = "finished_at"
	stateFileJobJSON       = "job.json"
	stateFilePID           = "pid"
	stateFileCancelled     = "cancelled"
	stateFileName          = "name"
)

func isRunning(paths state.ProjectPaths) (bool, error) {
	inspection, err := project.Inspect(paths)
	return inspection.State == project.Running, err
}

func makeRunID() string {
	return state.NewRunID(time.Now())
}

func makeJobID() string {
	var value [5]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic(fmt.Sprintf("failed to generate job id: %v", err))
	}
	return hex.EncodeToString(value[:])[:jobIDLen]
}

func nowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func nowRFC3339Nano() string {
	return time.Now().UTC().Format(time.RFC3339Nano)
}

func jsonStore() state.Store {
	return state.NewStore(state.DirectoryMode(), state.FileMode())
}

func jobController() jobcontrol.Controller {
	return jobcontrol.Controller{Store: jsonStore(), Executors: executorRegistry}
}

func queueEditor() queueops.Editor {
	return queueops.Editor{Store: jsonStore(), Executors: executorRegistry, NewJobID: makeJobID, UnregisterRun: unregisterRun, ForgetBell: forgetBell, RegisterBaseDir: registerBasedir}
}

// forgetBell turns a deleted project's notification bell in the default
// master directory back on.
func forgetBell(baseDir, project string) error {
	log, err := notificationlog.Default()
	if err != nil {
		return err
	}
	return log.ForgetProject(baseDir, project)
}

func loadWrapperStatus(path string) (executor.WrapperStatus, bool) {
	return executor.LoadWrapperStatus(jsonStore(), path)
}
