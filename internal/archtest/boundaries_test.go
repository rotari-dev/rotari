package archtest

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const module = "github.com/rotari-dev/rotari"

// fileAccess lists the standard packages that reach the filesystem, other
// processes, or the network. "net" also matches its subpackages.
var fileAccess = []string{"os", "os/exec", "io/fs", "io/ioutil", "path/filepath", "syscall", "net"}

type boundaryRule struct {
	pkg    string
	reason string
	// allowed lists the only rotari packages pkg may import; nil means any.
	allowed []string
	// forbidden lists other imports pkg must not have.
	forbidden []string
	// standardOnly forbids imports from outside the standard library.
	standardOnly bool
	// withTests applies the rule to the package's test files too.
	withTests bool
}

// boundaryRules mirrors "Go package boundaries" in
// contracts/00-overview.md and the package table in
// docs/ARCHITECTURE.md. Keep them in sync.
var boundaryRules = []boundaryRule{
	{
		pkg:       "internal/model",
		reason:    "model holds domain types and pure rules with no I/O",
		allowed:   []string{},
		forbidden: fileAccess,
	},
	{
		pkg:     "internal/state",
		reason:  "state owns file layout and makes no execution-policy decisions",
		allowed: []string{"internal/model"},
	},
	{
		pkg:     "internal/executor",
		reason:  "executors implement job execution only, with no run semantics",
		allowed: []string{"internal/model", "internal/state"},
	},
	{
		pkg:     "internal/stickies",
		reason:  "stickies keeps Web UI sticky notes in the basedir and holds no run, job, or HTTP rules",
		allowed: []string{"internal/pagekey", "internal/state"},
	},
	{
		pkg:     "internal/notes",
		reason:  "notes keeps the notes of Web UI pages and holds no run, job, or HTTP rules",
		allowed: []string{"internal/model", "internal/pagekey", "internal/state", "internal/trustedfile"},
	},
	{
		pkg:     "internal/pagekey",
		reason:  "pagekey names Web UI pages and reads nothing",
		allowed: []string{"internal/state"},
	},
	{
		pkg:       "internal/jobfilter",
		reason:    "jobfilter evaluates job filters from facts its callers supply, without file access",
		allowed:   []string{"internal/model"},
		forbidden: fileAccess,
	},
	{
		pkg:       "internal/artifact",
		reason:    "artifact classifies references from a job definition and source contents its callers supply, without file access",
		allowed:   []string{},
		forbidden: fileAccess,
	},
	{
		pkg:     "internal/sourcerev",
		reason:  "sourcerev reads a directory's version-control revision and holds no run rules",
		allowed: []string{"internal/model"},
	},
	{
		pkg:     "internal/limits",
		reason:  "limits reads shared concurrency limits and keeps their records, knowing nothing of the CLI, Web, or executors",
		allowed: []string{"internal/model", "internal/state", "internal/config", "internal/jobstatus"},
	},
	{
		pkg:       "internal/run",
		reason:    "run owns run rules without file access",
		allowed:   []string{"internal/model", "internal/executor", "internal/jobfilter"},
		forbidden: fileAccess,
	},
	{
		pkg:       "internal/runlineage",
		reason:    "runlineage compares loaded runs, with the probe reports they hold, and never reads state files",
		allowed:   []string{"internal/model", "internal/hostprobe"},
		forbidden: fileAccess,
	},
	{
		pkg:       "internal/launcher",
		reason:    "launcher runs registered commands and owns their processes, knowing nothing of jobs, runs, or HTTP",
		allowed:   []string{"internal/trustedfile", "internal/portlistener"},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/portlistener",
		reason:    "portlistener says who listens on a port, knowing nothing of launches, terminals, or HTTP",
		allowed:   []string{},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/nodeport",
		reason:    "nodeport reaches a port of another host through ssh, knowing nothing of jobs or HTTP",
		allowed:   []string{"internal/portlistener"},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/logaddress",
		reason:    "logaddress finds addresses in a log, knowing nothing of jobs or of how they open",
		allowed:   []string{},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/openedports",
		reason:    "openedports keeps which ports were opened, knowing nothing of HTTP or of who listens",
		allowed:   []string{"internal/fileops", "internal/lease"},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/trustedfile",
		reason:    "trustedfile checks that no other user can change a file, knowing nothing of what it holds",
		allowed:   []string{},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/terminal",
		reason:    "terminal runs interactive shells on pseudo-terminals, knowing nothing of jobs, runs, or HTTP",
		allowed:   []string{},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/tableview",
		reason:    "tableview reads tables and media under roots its callers supply, knowing nothing of jobs, runs, or HTTP",
		allowed:   []string{"internal/pathglob"},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/pathglob",
		reason:    "pathglob matches path strings against glob patterns, without file access",
		allowed:   []string{},
		forbidden: fileAccess,
	},
	{
		pkg:       "internal/fileops",
		reason:    "fileops changes files as a terminal's file pane does, knowing nothing of jobs, runs, or HTTP",
		allowed:   []string{},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/hostreport",
		reason:    "hostreport reads runs' attempts through the shared status chain and counts them per host, reusing lineage's node rule, knowing nothing of the CLI or HTTP",
		allowed:   []string{"internal/model", "internal/state", "internal/jobfilter", "internal/joblist", "internal/jobstatus", "internal/runlineage", "internal/runview", "internal/hostprobe", "internal/executor"},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/probehosts",
		reason:    "probehosts plans a round of probe jobs and submits it through the rotari binary's own add and run, so every rule of those commands applies, knowing nothing of HTTP",
		allowed:   []string{"internal/model", "internal/state", "internal/executor", "internal/fileops", "internal/hostprobe", "internal/lease", "internal/periodic", "internal/rounds", "internal/schedulefile"},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/queueschedule",
		reason:    "queueschedule writes a queue out as a manifest and imports it for each round through the rotari binary, so every rule of those commands applies, knowing nothing of the CLI or HTTP",
		allowed:   []string{"internal/fileops", "internal/lease", "internal/model", "internal/periodic", "internal/project", "internal/rounds", "internal/schedulefile", "internal/state", "internal/workflow"},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/rounds",
		reason:    "rounds starts periodic work's runs through the rotari binary and records them, knowing nothing of what fills the queue, the CLI, or HTTP",
		allowed:   []string{"internal/fileops", "internal/lease", "internal/periodic", "internal/project", "internal/queueops", "internal/state"},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/autocontinue",
		reason:    "autocontinue continues a host's interrupted runs through projectrun's one decision and asks other hosts over ssh to do so, knowing nothing of the CLI or HTTP",
		allowed:   []string{"internal/fileops", "internal/lease", "internal/periodic", "internal/project", "internal/projectrun", "internal/schedulefile", "internal/state", "internal/trustedfile"},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/schedulefile",
		reason:    "schedulefile reads what the files of periodic work share, knowing nothing of what they schedule",
		allowed:   []string{"internal/model", "internal/periodic"},
		forbidden: []string{"net/http"},
	},
	{
		pkg:       "internal/periodic",
		reason:    "periodic decides when work is due and loops over its kinds, knowing nothing of what a kind does, the CLI, or HTTP",
		allowed:   []string{},
		forbidden: fileAccess,
	},
	{
		pkg:     "internal/updatecheck",
		reason:  "updatecheck asks for the latest release and compares versions, knowing nothing of jobs, runs, or the Web UI",
		allowed: []string{},
	},
	{
		pkg:    "conformance",
		reason: "conformance checks the binary and Web API from outside the code",
		// conformance/support is the conformance packages' own harness.
		// This rule covers only the root package: the harness and the
		// subdirectories may import internal packages for state files.
		allowed:      []string{"conformance/support"},
		standardOnly: true,
		withTests:    true,
	},
}

func TestPackageBoundaries(t *testing.T) {
	imports := listImports(t, false)
	withTests := listImports(t, true)

	for _, rule := range boundaryRules {
		listed := imports
		if rule.withTests {
			listed = withTests
		}
		pkgImports, ok := listed[module+"/"+rule.pkg]
		if !ok {
			t.Errorf("%s: package not found; update the rule if it moved", rule.pkg)
			continue
		}
		for _, imported := range pkgImports {
			if violatesRule(rule, imported) {
				t.Errorf("%s imports %s, but %s", rule.pkg, imported, rule.reason)
			}
		}
	}
}

func TestInternalPackagesDoNotImportCommands(t *testing.T) {
	for pkg, pkgImports := range listImports(t, false) {
		if !strings.HasPrefix(pkg, module+"/internal/") {
			continue
		}
		for _, imported := range pkgImports {
			if strings.HasPrefix(imported, module+"/cmd/") {
				t.Errorf("%s imports %s; shared behavior moves down into internal packages", pkg, imported)
			}
		}
	}
}

func violatesRule(rule boundaryRule, imported string) bool {
	if local, ok := strings.CutPrefix(imported, module+"/"); ok {
		return rule.allowed != nil && !slices.Contains(rule.allowed, local)
	}
	if rule.standardOnly && strings.Contains(strings.Split(imported, "/")[0], ".") {
		return true
	}
	for _, forbidden := range rule.forbidden {
		if imported == forbidden || strings.HasPrefix(imported, forbidden+"/") {
			return true
		}
	}
	return false
}

// listImports returns the imports of every package in the module, adding
// the imports of its test files when withTests is set.
func listImports(t *testing.T, withTests bool) map[string][]string {
	t.Helper()
	trackModuleSources(t)
	format := `{{.ImportPath}} {{join .Imports " "}}`
	if withTests {
		format += ` {{join .TestImports " "}} {{join .XTestImports " "}}`
	}
	output, err := exec.Command("go", "list", "-f", format, module+"/...").Output()
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			t.Fatalf("go list: %v\n%s", err, exitErr.Stderr)
		}
		t.Fatalf("go list: %v", err)
	}
	imports := make(map[string][]string)
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 {
			imports[fields[0]] = fields[1:]
		}
	}
	return imports
}

// trackModuleSources makes a cached result of these tests depend on the
// module's Go sources. listImports reads imports through a `go list`
// subprocess, which Go's test cache does not observe; the cache does record
// files the test process stats, so this stats go.mod and every directory
// and .go file of the module. conformance/support does the same for the
// conformance packages, which may not import this package.
func trackModuleSources(t *testing.T) {
	t.Helper()
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(root)
		if parent == root {
			t.Fatal("go.mod not found above the working directory")
		}
		root = parent
	}
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() && path != root && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "node_modules" || entry.Name() == "testdata") {
			return filepath.SkipDir
		}
		if entry.IsDir() || strings.HasSuffix(path, ".go") {
			_, err = os.Stat(path)
		}
		return err
	})
	if err != nil {
		t.Fatalf("track module sources: %v", err)
	}
}
