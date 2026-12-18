package webui

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A name has the same icon on pages the server renders as on pages the
// script renders, and names that differ only slightly, the same name as
// another kind, or a same-named project or run of another basedir or
// project, get different icons.
func TestIDIconIsTheSameInGoAndScript(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("node is not installed")
	}
	start := strings.Index(webAppCoreJS, "const idIconCache = new Map();")
	end := strings.Index(webAppCoreJS, "// idIconSelectHTML wraps")
	if start < 0 || end <= start {
		t.Fatal("idIconHTML was not found in web_app_core.js")
	}
	type icon struct {
		Kind  string
		Parts []string
	}
	icons := []icon{
		{"basedir", []string{"/nfs/work/se-hard-synth/.rotari-mcp"}},
		{"project", []string{"/nfs/work/se-hard-synth/.rotari-mcp", "r48-e592"}},
		{"project", []string{"/nfs/work/se-hard-synth/.rotari-mcp", "r48-e593"}},
		{"project", []string{"/nfs/work/se-hard-synth/.rotari-state", "r48-e593"}},
		{"run", []string{"/nfs/work/se-hard-synth/.rotari-mcp", "r48-e593", "r48-e593"}},
		{"run", []string{"/nfs/work/se-hard-synth/.rotari-mcp", "r48-e593", "20261218-075628-a86fc776"}},
		{"run", []string{"/nfs/work/se-hard-synth/.rotari-mcp", "r48-e592", "20261218-075628-a86fc776"}},
		{"run", []string{"/nfs/work/se-hard-synth/.rotari-state", "r48-e593", "20261218-075628-a86fc776"}},
		{"project", []string{"/data/実験", "実験 🚀"}},
		{"project", []string{"", ""}},
	}
	input, err := json.Marshal(icons)
	if err != nil {
		t.Fatal(err)
	}
	script := webAppCoreJS[start:end] + `
const icons = JSON.parse(process.argv[2]);
process.stdout.write(JSON.stringify(icons.map((icon) => idIconHTML(icon.Kind, ...icon.Parts))));
`
	path := filepath.Join(t.TempDir(), "id-icon.js")
	if err := os.WriteFile(path, []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	output, err := exec.Command("node", path, string(input)).Output()
	if err != nil {
		t.Fatalf("node: %v", err)
	}
	var drawn []string
	if err := json.Unmarshal(output, &drawn); err != nil {
		t.Fatalf("decode %s: %v", output, err)
	}
	seen := map[string]icon{}
	for index, want := range icons {
		got := idIconHTML(want.Kind, want.Parts...)
		if drawn[index] != got {
			t.Errorf("idIconHTML(%q, %q):\nscript %s\nGo     %s", want.Kind, want.Parts, drawn[index], got)
		}
		if other, ok := seen[got]; ok {
			t.Errorf("%v and %v have the same icon %s", other, want, got)
		}
		seen[got] = want
	}
}
