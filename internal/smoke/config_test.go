package smoke

import (
	"strings"
	"testing"

	"github.com/rotari-dev/rotari/internal/config"
	"github.com/rotari-dev/rotari/internal/model"
)

// TestLoadConfigNamesTheFileOfAnInvalidSetting: an invalid [smoke] setting
// is reported with the config file it is in, and valid layers merge.
func TestLoadConfigNamesTheFileOfAnInvalidSetting(t *testing.T) {
	global := config.Loaded{Values: map[string]any{ConfigSection: map[string]any{"timeout": "5m"}}, Sources: []model.ConfigSource{{Scope: "global", Path: "/home/u/.config/rotari/config.toml"}}}
	project := config.Loaded{Values: map[string]any{ConfigSection: map[string]any{"env": map[string]any{"EPOCHS": "1"}}}, Sources: []model.ConfigSource{{Scope: "project", Path: "/base/projects/p/config.toml"}}}
	settings, err := LoadConfig([]config.Loaded{global, project}, map[string]any{"timeout": "5m", "env": map[string]any{"EPOCHS": "1"}})
	if err != nil || settings.Timeout != "5m" || len(settings.Env) != 1 {
		t.Fatalf("LoadConfig = %+v, %v", settings, err)
	}
	for _, bad := range []map[string]any{{"bogus": int64(1)}, {"timeout": int64(5)}} {
		invalid := config.Loaded{Values: map[string]any{ConfigSection: bad}, Sources: []model.ConfigSource{{Scope: "global", Path: "/home/u/.config/rotari/config.toml"}}}
		_, err := LoadConfig([]config.Loaded{invalid, project}, bad)
		if err == nil || !strings.Contains(err.Error(), "global config /home/u/.config/rotari/config.toml") {
			t.Errorf("LoadConfig with %v: %v, want the file named", bad, err)
		}
	}
}
