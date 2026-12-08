# Work log: Agents Offer `rotari init` Before First Use

## Plan and guide rule

Commits:

- `5588ecd5` (2026-12-09, plan): plan written; `.gitignore` decision
  recorded in the same commit.
- `0b8b5040` (2026-12-09 04:14:51 +09:00): guide rule, test, and docs.

**Change:** `cmd/rotari/assets/agent_guide.md` gains a paragraph at the top
of "Workspace configuration". Before the first `add`, if no basedir has been
chosen (`--basedir`, `ROTARI_BASEDIR`, a config `basedir` shown by
`rotari config --list`, or `./.rotari-state`), the agent asks whether to run
`rotari init` in the project root. The question says where state will go,
that `.rotari-state` usually belongs in `.gitignore`, and that `.rotari.toml`
is read only from the current directory. An agent that cannot ask keeps the
default location and reports it.
`cmd/rotari/guide_test.go` adds `TestAgentGuideAsksBeforeWorkspaceInit`.
`docs/CONFIGURATION.md` (workspace defaults) explains what agents do and
that `init` does not edit `.gitignore`.

**Reason:** without being told anything, an agent followed the guide and
wrote state to the shared XDG default. Many users keep state in the project
instead, so the agent should ask rather than choose either way.

**Plan impact:** the guide rule is implemented. The user decided that the
guide only advises about `.gitignore` and `init` does not edit it. The agent
guide contract (`contracts/01-resolution-and-config.md`) describes the
guide's form, not each rule, so it needs no change. The MCP server's
instructions do not cover project setup and were left unchanged.

**Validation:** `go test ./cmd/rotari` passed (go1.25.8,
`NODE_PATH` set to the main checkout's `node_modules` for the JSDOM tests,
which otherwise fail with "Cannot find module 'jsdom'" in a fresh
workspace). `go test ./scripts/...` passed.

**Remaining:** the real-agent trial in the plan's Validation section has not
been run.
