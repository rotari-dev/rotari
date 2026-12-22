package mcp

import (
	"context"
	"reflect"
	"testing"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rotari-dev/rotari/internal/model"
)

func TestSessionNoticesGiveTheDefaultEnvironmentWarningOnce(t *testing.T) {
	notices := newSessionNotices()
	first, second := withSession(context.Background(), &mcpsdk.ServerSession{}), withSession(context.Background(), &mcpsdk.ServerSession{})
	given := []string{"other warning", model.DefaultEnvironmentWarning}
	once := []string{"other warning", model.DefaultEnvironmentWarning + onceNote}
	for _, test := range []struct {
		name     string
		ctx      context.Context
		project  string
		warnings []string
		want     []string
	}{
		{"first time", first, "a", given, once},
		{"again", first, "a", given, []string{"other warning"}},
		{"as the CLI prints it", first, "a", []string{"WARNING: " + model.DefaultEnvironmentWarning}, []string{}},
		{"another project", first, "b", given, once},
		{"another session", second, "a", given, once},
		{"without the warning", second, "a", []string{"other warning"}, []string{"other warning"}},
		{"no session", context.Background(), "a", given, once},
		{"no session again", context.Background(), "a", given, once},
	} {
		if got := notices.filter(test.ctx, test.project, test.warnings); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
	}
}

func TestSessionWarningsDecideOnceForTheResponseAndTheCLIJSON(t *testing.T) {
	notices := newSessionNotices()
	ctx := withSession(context.Background(), &mcpsdk.ServerSession{})
	input := cliCommonInput{CWD: "/work", Project: "p"}
	response := func() cliCallOutput {
		return cliCallOutput{
			"warnings": []string{model.DefaultEnvironmentWarning},
			"result":   map[string]any{"warnings": []any{model.DefaultEnvironmentWarning, "kept"}},
		}
	}
	output := response()
	sessionWarnings(ctx, notices, input, output)
	if got := output["warnings"]; !reflect.DeepEqual(got, []string{model.DefaultEnvironmentWarning + onceNote}) {
		t.Errorf("first warnings = %q", got)
	}
	if got := output["result"].(map[string]any)["warnings"]; !reflect.DeepEqual(got, []any{model.DefaultEnvironmentWarning, "kept"}) {
		t.Errorf("first result warnings = %q", got)
	}
	output = response()
	sessionWarnings(ctx, notices, input, output)
	if got := output["warnings"]; !reflect.DeepEqual(got, []string{}) {
		t.Errorf("second warnings = %q", got)
	}
	if got := output["result"].(map[string]any)["warnings"]; !reflect.DeepEqual(got, []any{"kept"}) {
		t.Errorf("second result warnings = %q", got)
	}
}
