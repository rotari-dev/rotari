package resolution

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/conformance/support"
)

func writeWorkspaceFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWorkspaceInitAndCWDOnlyDiscovery(t *testing.T) {
	covers(t, "RES-23", "RES-24")
	e := support.NewEnv(t).Without("ROTARI_BASEDIR")
	e.MustRotari("init", "workspace-state", "demo")
	// init creates and registers the basedir it names, but no project.
	initBase := filepath.Join(e.Root, "workspace-state")
	if entries, err := os.ReadDir(filepath.Join(initBase, "projects")); err != nil || len(entries) != 0 {
		t.Fatalf("init did not create an empty basedir: %v %v", entries, err)
	}
	if listed := e.MustRotari("basedirs").Stdout; !strings.Contains(listed, initBase) {
		t.Fatalf("init did not register its basedir:\n%s", listed)
	}
	workspace := filepath.Join(e.Root, ".rotari.toml")
	before, _ := os.ReadFile(workspace)
	if result := e.Rotari("init", "replacement"); result.Code == 0 || !strings.Contains(result.Stderr, ".rotari.toml already exists") || strings.Contains(result.Stderr, ".rotari-init-") {
		t.Fatalf("unexpected overwrite diagnostic: %+v", result)
	}
	after, _ := os.ReadFile(workspace)
	if string(before) != string(after) {
		t.Fatal("init changed existing settings")
	}
	e.MustRotari("add", "--", "true")
	if !projectCreated(filepath.Join(e.Root, "workspace-state"), "demo") {
		t.Fatal("workspace defaults ignored")
	}
	e.WithVar("ROTARI_BASEDIR", e.Base).WithVar("ROTARI_PROJECT_NAME", "environment").MustRotari("add", "--", "true")
	if !projectCreated(e.Base, "environment") {
		t.Fatal("environment precedence ignored")
	}
	e.WithVar("ROTARI_BASEDIR", e.Base).MustRotari("add", "-b", filepath.Join(e.Root, "cli-state"), "-p", "cli", "--", "true")
	if !projectCreated(filepath.Join(e.Root, "cli-state"), "cli") {
		t.Fatal("CLI precedence ignored")
	}
	child := filepath.Join(e.Root, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	e.In(child).MustRotari("add", "--", "true")
	if !projectCreated(filepath.Join(e.Root, "state", "rotari"), "default") {
		t.Fatal("child inherited ancestor workspace")
	}
	if result := e.In(child).Rotari("init", e.Base); result.Code == 0 {
		t.Fatal("absolute init basedir accepted")
	}
	if result := e.In(child).Rotari("init", "state", `bad\project`); result.Code == 0 {
		t.Fatal("unsafe init project accepted")
	}
	// A basedir that cannot be created leaves no workspace file naming it.
	busy := filepath.Join(child, "src")
	writeWorkspaceFixture(t, filepath.Join(busy, "main.go"), "package main\n")
	if result := e.In(child).Rotari("init", "src"); result.Code == 0 || !strings.Contains(result.Stderr, "is not empty and is not a basedir") || !strings.Contains(result.Stderr, ".rotari.toml was not written") {
		t.Fatalf("init into a non-empty directory: %s", result)
	}
	if _, err := os.Stat(filepath.Join(child, ".rotari.toml")); !os.IsNotExist(err) {
		t.Fatalf("init wrote .rotari.toml for a basedir it refused: %v", err)
	}
	listing := e.MustRotari("config", "--list").Stdout
	if !strings.Contains(listing, workspace) {
		t.Fatalf("workspace absent from list: %s", listing)
	}
}

// TestWorkspaceInitDefaultTemplate runs init in a directory named my-repo,
// whose name is the project init writes when it is not given one.
func TestWorkspaceInitDefaultTemplate(t *testing.T) {
	covers(t, "RES-24")
	for _, args := range [][]string{nil, {"local-state"}, {"local-state", "sweep"}} {
		t.Run(strings.Join(args, "_"), func(t *testing.T) {
			e := support.NewEnv(t).Without("ROTARI_BASEDIR")
			dir := filepath.Join(e.Root, "my-repo")
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			base, project := ".rotari-state", "my-repo"
			if len(args) > 0 {
				base = args[0]
			}
			if len(args) > 1 {
				project = args[1]
			}
			out := e.In(dir).MustRotari(append([]string{"init"}, args...)...).Stdout
			if !strings.Contains(out, `basedir "`+base+`", project "`+project+`"`) || !strings.Contains(out, "Created basedir "+filepath.Join(dir, base)) {
				t.Errorf("init does not say what it wrote:\n%s", out)
			}
			data, err := os.ReadFile(filepath.Join(dir, ".rotari.toml"))
			if err != nil {
				t.Fatal(err)
			}
			content := string(data)
			if !strings.Contains(content, "project-name = \""+project+"\"") || !strings.Contains(content, "# retry = \"\"") {
				t.Fatalf("missing project %q or commented options: %s", project, content)
			}
			if !strings.Contains(content, "basedir = \""+base+"\"") {
				t.Fatalf("missing basedir %q: %s", base, content)
			}
			e.In(dir).MustRotari("add", "true")
			if !projectCreated(filepath.Join(dir, base), project) {
				t.Fatal("init defaults did not select the expected project")
			}
		})
	}
	t.Run("directory name that cannot name a project", func(t *testing.T) {
		e := support.NewEnv(t).Without("ROTARI_BASEDIR")
		dir := filepath.Join(e.Root, "latest")
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if result := e.In(dir).Rotari("init"); result.Code == 0 || !strings.Contains(result.Stderr, `"latest" is reserved`) || !strings.Contains(result.Stderr, "rotari init .rotari-state PROJECT") {
			t.Fatalf("init in a directory named latest: %s", result)
		}
		if _, err := os.Lstat(filepath.Join(dir, ".rotari.toml")); !os.IsNotExist(err) {
			t.Fatalf("init wrote a workspace it refused: %v", err)
		}
	})
}

// TestCreatingAnUnconfiguredProjectWarns adds and imports jobs, and resets
// projects, in a workspace whose project is my-repo. Only a command that
// creates a project other than my-repo, named by --project-name,
// ROTARI_PROJECT_NAME, or a PROJECT argument, warns, and it still creates it.
func TestCreatingAnUnconfiguredProjectWarns(t *testing.T) {
	covers(t, "RES-33")
	e := support.NewEnv(t).Without("ROTARI_BASEDIR")
	dir := filepath.Join(e.Root, "my-repo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	in := e.In(dir)
	in.MustRotari("init")
	manifest := filepath.Join(dir, "jobs.yaml")
	writeWorkspaceFixture(t, manifest, "version: 1\njobs:\n  - command: [\"true\"]\n")
	for _, test := range []struct {
		name string
		env  *support.Env
		args []string
		warn string
	}{
		{"configured project", in, []string{"add", "--", "true"}, ""},
		{"configured project named", in, []string{"add", "-p", "my-repo", "--", "true"}, ""},
		{"new project", in, []string{"add", "-p", "other", "--", "true"}, `add created the new project "other"`},
		{"existing project", in, []string{"add", "-p", "other", "--", "false"}, ""},
		{"previewed project", in, []string{"add", "--dry-run", "-p", "third", "--", "true"}, `add would create the new project "third"`},
		{"project from the environment", in.WithVar("ROTARI_PROJECT_NAME", "fourth"), []string{"add", "--", "true"}, `named by ROTARI_PROJECT_NAME`},
		{"configured project imported", in, []string{"import", "--overwrite", manifest}, ""},
		{"project imported by argument", in, []string{"import", manifest, "fifth"}, `import created the new project "fifth" in state directory`},
		{"project imported by option", in, []string{"import", "--dry-run", "-p", "sixth", manifest}, `import would create the new project "sixth"`},
		{"existing project imported", in, []string{"import", "--overwrite", manifest, "fifth"}, ""},
		{"configured project reset", in, []string{"reset"}, ""},
		{"existing project reset", in, []string{"reset", "-p", "fifth"}, ""},
		{"project reset by option", in, []string{"reset", "-p", "seventh"}, `reset created the new project "seventh"`},
		{"project reset by argument", in, []string{"reset", "eighth"}, "named by the PROJECT argument"},
		{"project reset from the environment", in.WithVar("ROTARI_PROJECT_NAME", "ninth"), []string{"reset"}, "named by ROTARI_PROJECT_NAME"},
		{"previewed reset", in, []string{"reset", "--dry-run", "-p", "tenth"}, `reset would create the new project "tenth"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			result := test.env.MustRotari(test.args...)
			if test.warn == "" {
				if strings.Contains(result.Stderr, "new project") {
					t.Errorf("%v warned:\n%s", test.args, result.Stderr)
				}
				return
			}
			for _, want := range []string{test.warn, `the configured project is "my-repo"`, filepath.Join(dir, ".rotari.toml")} {
				if !strings.Contains(result.Stderr, want) {
					t.Errorf("%v stderr lacks %q:\n%s", test.args, want, result.Stderr)
				}
			}
		})
	}
	for _, project := range []string{"other", "fifth", "seventh", "eighth", "ninth"} {
		if !projectCreated(filepath.Join(dir, ".rotari-state"), project) {
			t.Errorf("the project %q that was warned about was not created", project)
		}
	}
}

func TestRunEnvironmentLayersAndRetry(t *testing.T) {
	covers(t, "RUN-3")
	e := support.NewEnv(t)
	e.Setenv("PASS", "from-shell")
	e.Setenv("OMIT", "not-passed")
	global := filepath.Join(e.Root, "config", "rotari", "config.json")
	writeWorkspaceFixture(t, global, `{"environment":{"mode":"NONE","pass":["OMIT"],"set":{"A":"global","B":"old"}}}`)
	writeWorkspaceFixture(t, filepath.Join(e.Root, ".rotari.toml"), "[environment]\npass = ['PASS']\nset = { B = 'new' }\n")
	writeWorkspaceFixture(t, filepath.Join(e.Base, "config.yaml"), "environment:\n  set:\n    C: base\n")
	project := filepath.Join(e.Base, "projects", "demo")
	file := filepath.Join(project, "config.toml")
	writeWorkspaceFixture(t, file, "[environment.set]\nC = 'project'\n")
	e.MustRotari("add", "-p", "demo", "--", "sh", "-c", `echo "$PASS:$OMIT:$A:$B:$C" >> trace; test "$C" = retry`)
	e.MustRotari("add", "-p", "demo", "--", "sh", "-c", `echo "$C" >> carried`)
	first := e.RotariRun("run", "-p", "demo", "--quiet")
	if first.Code == 0 {
		t.Fatal("first job should fail")
	}
	runDir := filepath.Join(project, "runs", e.LastRunID("demo"))
	data, err := os.ReadFile(filepath.Join(runDir, "context.json"))
	var ctx struct {
		Environment struct {
			ConfigPath string `json:"config_path"`
		}
	}
	if err != nil || json.Unmarshal(data, &ctx) != nil || ctx.Environment.ConfigPath != global {
		t.Fatalf("environment mode source = %q, %v", ctx.Environment.ConfigPath, err)
	}
	writeWorkspaceFixture(t, file, "[environment.set]\nC = 'retry'\n")
	e.MustRotari("retry", "-p", "demo", "--quiet")
	for name, want := range map[string]string{
		"trace":   "from-shell::global:new:project\nfrom-shell::global:new:retry\n",
		"carried": "project\n",
	} {
		got, err := os.ReadFile(filepath.Join(e.Root, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s = %q (%v); want %q", name, got, err, want)
		}
	}
}

func TestMergedFileConfigSnapshotAndScopeValidation(t *testing.T) {
	covers(t, "RES-23", "RES-25")
	e := support.NewEnv(t)
	global := filepath.Join(e.Root, "config", "rotari", "config.json")
	workspace := filepath.Join(e.Root, ".rotari.toml")
	base := filepath.Join(e.Base, "config.yaml")
	project := filepath.Join(e.Base, "projects", "demo", "config.toml")
	writeWorkspaceFixture(t, global, `{"quiet":true,"run":{"retry":2},"data":{"global":"kept","array":["a","b"]}}`)
	writeWorkspaceFixture(t, workspace, "project-name = 'workspace'\nquiet = false\n[data]\narray = ['workspace']\n")
	writeWorkspaceFixture(t, base, "project-name: demo\nrun:\n  local-concurrency: 3\ndata:\n  base: kept\n")
	writeWorkspaceFixture(t, project, "[run]\nretry = 1\n[data]\nproject = 'kept'\n")
	e.MustRotari("add", "--", "true")
	e.WithVar("ROTARI_RUN_RETRY", "7").MustRotari("run", "--retry", "0", "--local-concurrency", "9", "--quiet")
	var meta struct {
		LastRunID string `json:"last_run_id"`
	}
	metaData, err := os.ReadFile(filepath.Join(e.Base, "projects", "demo", "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(metaData, &meta); err != nil || meta.LastRunID == "" {
		t.Fatalf("meta: %s, %v", metaData, err)
	}
	runDir := filepath.Join(e.Base, "projects", "demo", "runs", meta.LastRunID)
	snapshotPath := filepath.Join(runDir, "configs", "config.toml")
	snapshot, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"retry = 1", "local-concurrency = 3", "global = \"kept\"", "base = \"kept\"", "project = \"kept\"", "array = [\"workspace\"]", "quiet = false"} {
		if !strings.Contains(string(snapshot), want) {
			t.Fatalf("snapshot missing %s:\n%s", want, snapshot)
		}
	}
	for _, unwanted := range []string{"retry = 7", "retry = 0", "local-concurrency = 9", "async ="} {
		if strings.Contains(string(snapshot), unwanted) {
			t.Fatalf("runtime/default leaked: %s", snapshot)
		}
	}
	var context struct {
		ConfigSources       []struct{ Scope, Path string } `json:"config_sources"`
		ConfigSnapshotFiles []string                       `json:"config_snapshot_files"`
	}
	contextData, _ := os.ReadFile(filepath.Join(runDir, "context.json"))
	if err := json.Unmarshal(contextData, &context); err != nil || len(context.ConfigSources) != 4 || len(context.ConfigSnapshotFiles) != 1 {
		t.Fatalf("context = %s, %v", contextData, err)
	}
	for _, path := range []string{global, base, project} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	writeWorkspaceFixture(t, workspace, "basedir = 'other-state'\nproject-name = 'other-project'\n")
	e.Without("ROTARI_BASEDIR").MustRotari("show", meta.LastRunID, "--json")
	unchanged, _ := os.ReadFile(snapshotPath)
	if string(unchanged) != string(snapshot) {
		t.Fatal("run snapshot changed after source deletion")
	}
	for _, test := range []struct{ path, key, content string }{{base, "basedir", "basedir: forbidden\n"}, {base, "basedir", "run:\n  basedir: forbidden\n"}, {project, "project-name", "[run]\nproject-name = 'forbidden'\n"}, {project, "basedir", "basedir = 'forbidden'\n"}} {
		writeWorkspaceFixture(t, test.path, test.content)
		result := e.Rotari("check", "-p", "demo")
		if result.Code == 0 || !strings.Contains(result.Stderr, test.path) || !strings.Contains(result.Stderr, test.key) {
			t.Fatalf("scope validation: %s", result)
		}
		if err := os.Remove(test.path); err != nil {
			t.Fatal(err)
		}
	}
	selected := filepath.Join(e.Root, "selected.toml")
	writeWorkspaceFixture(t, selected, "project-name = 'explicit'\n")
	writeWorkspaceFixture(t, base, "[malformed")
	e.MustRotari("add", "--config", selected, "--", "true")
	if !projectCreated(e.Base, "explicit") {
		t.Fatal("--config did not replace automatic layers")
	}
}

func TestWebWorkspaceSourceSelectionAndRunSnapshot(t *testing.T) {
	covers(t, "RES-23", "RES-25")
	e := support.NewEnv(t)
	workspace := filepath.Join(e.Root, ".rotari.toml")
	base := filepath.Join(e.Base, "config.toml")
	project := filepath.Join(e.Base, "projects", "demo", "config.toml")
	writeWorkspaceFixture(t, workspace, "project-name = 'demo'\n[environment]\nmode = 'ALL'\nset = { DATA = 'hidden-literal' }\n")
	writeWorkspaceFixture(t, base, "quiet = false\n")
	writeWorkspaceFixture(t, project, "[run]\nretry = 1\n")
	e.MustRotari("add", "--", "true")
	e.MustRotari("run", "--quiet", "--async")
	e.MustRotari("wait", "-p", "demo")
	var meta struct {
		LastRunID string `json:"last_run_id"`
	}
	data, _ := os.ReadFile(filepath.Join(e.Base, "projects", "demo", "meta.json"))
	if err := json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	address := e.StartWeb("--allow-control")
	response := e.HTTPGet(address + "/api/config?project_name=demo")
	var payload struct {
		Configs []struct{ Scope, Path, Content string } `json:"configs"`
	}
	if response.Status != 200 {
		t.Fatalf("config: %#v", response)
	}
	if err := json.Unmarshal([]byte(response.Body), &payload); err != nil || len(payload.Configs) != 3 {
		t.Fatalf("sources: %#v, %v", response, err)
	}
	response = e.HTTPPostJSON(address+"/api/save-config", map[string]string{"project_name": "demo", "scope": "workspace", "path": workspace, "content": "project-name = 'demo'\nquiet = true\n"})
	if response.Status != 200 {
		t.Fatalf("selected save: %#v", response)
	}
	data, _ = os.ReadFile(base)
	if string(data) != "quiet = false\n" {
		t.Fatal("selected workspace save changed basedir")
	}
	for _, request := range []map[string]string{{"project_name": "demo", "scope": "project", "path": project, "content": "[run]\nproject-name = 'wrong'\n"}, {"project_name": "demo", "scope": "global", "path": filepath.Join(e.Root, "outside.toml"), "content": "quiet = true\n"}} {
		if response := e.HTTPPostJSON(address+"/api/save-config", request); response.Status == 200 {
			t.Fatalf("invalid save: %#v", response)
		}
	}
	response = e.HTTPGet(address + "/api/config?project_name=demo&run_id=" + meta.LastRunID)
	if response.Status != 200 || !strings.Contains(response.Body, "config.toml") || !strings.Contains(response.Body, "quiet = false") ||
		strings.Contains(response.Body, "hidden-literal") || !strings.Contains(response.Body, "[redacted]") {
		t.Fatalf("saved snapshot: %#v", response)
	}
}
