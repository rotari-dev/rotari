package mcp

import (
	"context"
	"runtime"
	"strings"
	"sync"
	"weak"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/rotari-dev/rotari/internal/model"
)

// onceNote ends the default-environment warning the first time a session
// hears it for a project, so the agent knows the later silence is not a
// change of environment.
const onceNote = " This warning is given once per MCP session for each project; every run response's environment field still reports the mode."

type sessionContextKey struct{}

// withSession records the MCP session a tool call came from; tool handlers
// read it with sessionOf.
func withSession(ctx context.Context, session *mcpsdk.ServerSession) context.Context {
	if session == nil {
		return ctx
	}
	return context.WithValue(ctx, sessionContextKey{}, session)
}

func sessionOf(ctx context.Context) *mcpsdk.ServerSession {
	session, _ := ctx.Value(sessionContextKey{}).(*mcpsdk.ServerSession)
	return session
}

// sessionNotices remembers, for each live MCP session, the projects whose
// default-environment warning (model.DefaultEnvironmentWarning) it has
// already been given. A session's record goes when the session is
// collected, so a long-lived listener does not accumulate them.
type sessionNotices struct {
	mu    sync.Mutex
	given map[weak.Pointer[mcpsdk.ServerSession]]map[string]bool
}

func newSessionNotices() *sessionNotices {
	return &sessionNotices{given: map[weak.Pointer[mcpsdk.ServerSession]]map[string]bool{}}
}

// first reports whether ctx's session has not yet been given project's
// warning, and records that it now has. A call without a session (not
// served over MCP) is always first.
func (notices *sessionNotices) first(ctx context.Context, project string) bool {
	session := sessionOf(ctx)
	if session == nil {
		return true
	}
	key := weak.Make(session)
	notices.mu.Lock()
	defer notices.mu.Unlock()
	projects, ok := notices.given[key]
	if !ok {
		projects = map[string]bool{}
		notices.given[key] = projects
		runtime.AddCleanup(session, notices.forget, key)
	}
	if projects[project] {
		return false
	}
	projects[project] = true
	return true
}

func (notices *sessionNotices) forget(key weak.Pointer[mcpsdk.ServerSession]) {
	notices.mu.Lock()
	defer notices.mu.Unlock()
	delete(notices.given, key)
}

// filter returns warnings with the default-environment warning kept, with
// onceNote, only the first time ctx's session sees it for project; other
// warnings pass unchanged.
func (notices *sessionNotices) filter(ctx context.Context, project string, warnings []string) []string {
	if !hasDefaultEnvironmentWarning(warnings) {
		return warnings
	}
	return withDefaultEnvironmentWarning(warnings, notices.first(ctx, project), onceNote)
}

func hasDefaultEnvironmentWarning(warnings []string) bool {
	for _, warning := range warnings {
		if isDefaultEnvironmentWarning(warning) {
			return true
		}
	}
	return false
}

// withDefaultEnvironmentWarning keeps the first default-environment warning
// of warnings, followed by note, if keep, and drops the rest of them; other
// warnings pass unchanged.
func withDefaultEnvironmentWarning(warnings []string, keep bool, note string) []string {
	filtered := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		switch {
		case !isDefaultEnvironmentWarning(warning):
			filtered = append(filtered, warning)
		case keep:
			filtered = append(filtered, warning+note)
			keep = false
		}
	}
	return filtered
}

// isDefaultEnvironmentWarning matches the warning as the environment gives
// it and as the CLI prints it on stderr, after "WARNING: ".
func isDefaultEnvironmentWarning(warning string) bool {
	if prefix, rest, ok := strings.Cut(warning, ":"); ok && strings.EqualFold(prefix, "warning") {
		warning = strings.TrimSpace(rest)
	}
	return warning == model.DefaultEnvironmentWarning
}
