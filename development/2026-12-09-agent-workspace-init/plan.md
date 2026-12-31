# Plan: Agents Offer `rotari init` Before First Use

Created: 2026-12-09
Status: done. Implemented 2026-12-09 (guide rule, test, docs); real-agent trial not yet run
Remaining: the real-agent trial.

## Problem

A coding agent that is told only to "use rotari" reads `rotari guide` and
follows it. The guide's "Workspace configuration" section explains what
`rotari init` writes and how configuration merges, but not when to use it.
So the agent starts with `rotari add` and its state lands in the default
location (`$XDG_STATE_HOME/rotari` or `~/.local/state/rotari`), shared with
every other experiment on the machine.

Many users keep each project's state next to the project instead: they run
`rotari init` in the project root so that `.rotari-state` and `.rotari.toml`
live there. This is a matter of each user's preference, so the agent should
not pick for them in either direction; it should ask.

Current state (verified 2026-12-09):

- [cmd/rotari/assets/agent_guide.md](../../cmd/rotari/assets/agent_guide.md)
  describes `init` mechanically, with no advice on when to run it.
- Basedir resolution ([docs/CONCEPTS.md](../../docs/CONCEPTS.md#state-and-project-resolution)):
  `--basedir` → `ROTARI_BASEDIR` → cwd `.rotari.toml`, then global config →
  `./.rotari-state` if present → XDG default.
- `rotari init [BASEDIR [PROJECT]]` writes only cwd `.rotari.toml`
  (default basedir `.rotari-state`, project `default`), refuses to overwrite
  an existing one, and creates no state
  ([cmd/rotari/init_workspace.go](../../cmd/rotari/init_workspace.go)).
- Workspace discovery never searches parent directories, so a workspace
  file applies only to commands run from that same directory.
- `rotari config --list` lists the config files that exist; it prints
  nothing when there are none.
- The MCP server's instructions
  ([internal/mcp/server.go](../../internal/mcp/server.go)) cover
  inspecting and running existing projects, not setting up a project, so
  they need no change.

## Purpose and scope

Add one rule to the agent guide: before the first `rotari add` in a
project, if no basedir has been chosen yet, ask the user whether to run
`rotari init` in the project root.

### Non-goals

- Changing basedir resolution or the default location.
- Making `rotari init` run automatically, or making agents run it without
  asking.
- A hint printed by the CLI itself (for example from `add` when it creates a
  project in the default location). It would reach people and agents that
  never read the guide, but adds output to every first `add`; reconsider if
  the guide rule proves not to be enough.

## Proposed rule

1. **When to ask:** a basedir has not been chosen: no `--basedir`, no
   `ROTARI_BASEDIR`, no `basedir` in a file that `rotari config --list`
   shows (cwd workspace or global config), and no `./.rotari-state`. If any of
   these exists, the user has chosen already; do not ask. This also keeps
   the agent from pushing `init` on users who mean to use the shared default.
2. **What to say with the question:**
   - state (queue, logs, results) will be kept in `./.rotari-state` in the
     project root, and `.rotari.toml` records that choice;
   - `.rotari-state` should normally go in `.gitignore`;
   - rotari reads `.rotari.toml` only from the current directory, never
     from parents, so later commands must be run from the same directory
     (or pass `--basedir`). Agents often `cd` into subdirectories, so this
     warning matters most for them.
3. **When the agent cannot ask** (non-interactive runs such as
   `claude -p`): do not run `init`; use the default location and tell the
   user in the final report where the state went and that `rotari init` can
   keep it in the project. This avoids choosing silently.

The rule goes in the guide's "Workspace configuration" section, ahead of the
existing mechanics, and stays short: the contract for the guide
([contracts/01-resolution-and-config.md](../../contracts/01-resolution-and-config.md#agent-guide))
asks that the guide stay short because agents read it first.

## `.gitignore` (decided)

The user decided on 2026-12-09 that the guide only advises: the agent
includes the `.gitignore` advice in its question and edits `.gitignore` if
the user agrees. `rotari init` does not touch `.gitignore`.

Why:

- `init` keeps its documented promise to write only `.rotari.toml`.
- It works the same in directories that are not Git repositories or that
  use other VCSs.

Rejected: `init` adds the basedir to `.gitignore` itself. Fewer steps, but
`init` would start editing a file it does not own, and would need rules for
non-Git directories, an existing entry, and a basedir outside the
repository.

## Implementation

1. Edit `agent_guide.md` as above.
2. Extend `cmd/rotari/guide_test.go` (as `TestAgentGuideRecommendsAsyncRunWithWait`
   does for run rules) so the guide keeps mentioning asking before
   `rotari init`, `.rotari-state`, and the current-directory-only lookup.
3. Docs: [docs/CONFIGURATION.md](../../docs/CONFIGURATION.md#workspace-defaults-and-initialization)
   already explains `init` for people; add one sentence that agents
   following `rotari guide` will offer it. Check
   [docs/CLI_REFERENCE.md](../../docs/CLI_REFERENCE.md) `rotari guide` for
   anything that lists the guide's topics.
4. Contract: the agent guide contract describes the guide's form, not each
   rule; confirm no change is needed there.

## Validation

- `go test ./cmd/rotari -run 'Guide'`.
- A real-agent trial through the CLI (MCP cannot be connected here): in a
  fresh Git project with no rotari config, ask an agent to "try rotari on
  this script" and check that it asks before `init` and mentions the three
  points; repeat with an existing `.rotari.toml` and check that it does not
  ask; repeat non-interactively and check the final report names the state
  location.
