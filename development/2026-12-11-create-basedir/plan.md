# Create an empty basedir

Created 2026-12-11.
Status: done. Implemented.

## Purpose

A basedir appears in the registry, and so in `rotari basedirs`, the Web UI
sidebar, and every cross-basedir listing, only once a command creates a project
in it (`add`, `import`, `copy`, `run`). A basedir cannot be made ahead of its
first project: to put sticky notes or open shells on its page in the Web UI,
or to see a workspace's basedir in the sidebar right after `rotari init`.

This plan adds one way to create a basedir without a project, used by:

- the CLI: `rotari basedirs create PATH`;
- `rotari init`, which now creates and registers the basedir it writes;
- the Web UI: a **+** button by the sidebar's Registered basedirs heading.

## Decisions

1. **What creating a basedir is.** `basedirregistry.Registry.Create(path)`
   is the one implementation. It makes the directory (with parents) and its
   `projects` directory, and registers the basedir. It creates no project.
   The `projects` directory marks an empty basedir on disk, so a later
   `Create` can tell it from an unrelated directory.
2. **Existing paths.**
   - Missing (including a registered basedir whose directory is gone), or an
     empty directory: created and registered.
   - A directory that has `projects`, or is already registered: an existing
     basedir. It is registered if it was not, nothing else changes, and the
     result says so. It is not an error, so scripts and `init` can rerun it.
   - A directory with other contents: an error, so that a home directory or
     a source tree is not made a basedir by a slip.
   - A file, or anything else that is not a directory: an error.
3. **Path rules.** `Create` takes an absolute path and cleans it. Callers
   resolve it first: the CLI against its cwd, `init` against its cwd, the Web
   UI by expanding a leading `~` or `~/` to the server user's home and
   otherwise requiring an absolute path, since a relative path has no clear
   base in a browser. `~user` is refused. A path with control characters is
   refused, since it would be printed in the sidebar and in terminals.
4. **CLI.** `rotari basedirs` gains the subcommands `list` and `create`;
   plain `rotari basedirs` still lists, so existing scripts keep working.
   `create` takes exactly one PATH and `--masterdir`, and prints whether it
   created the basedir or found one already there, with its absolute path.
5. **`init` creates the basedir.** This reverses a non-goal of
   [workspace-config-resolution](../2026-10-07-workspace-config-resolution/plan.md),
   which kept `init` free of state; a workspace's basedir now shows in the
   Web UI and `rotari basedirs` at once. The order keeps failures clean:
   `init` refuses an existing `.rotari.toml` first, then creates the
   basedir, and only then writes `.rotari.toml`, so a basedir that cannot be
   created (for example a non-empty directory) leaves nothing written. It
   still creates no project; the first `add` does. The `.rotari-state`
   directory now appears in `git status` right after `init`, which the agent
   guide already asks to add to `.gitignore`.
6. **Web UI.** `POST /api/create-basedir {"path": ...}` creates the basedir
   through the same function and answers its sidebar entry (`id`, `path`)
   and whether it was created. It needs job control (403 without), and a
   bad or refused path is 400. The main page's sidebar shows **+** by the
   Registered basedirs heading only on a live server with job control; it
   opens a dialog for the path, and after creation the sidebar reloads and
   the page moves to the new basedir. An empty basedir's overview says how
   to add its first project instead of "No projects found."
   A directory picker would need the terminal's file API, which only exists
   with `--allow-terminal`, so the dialog takes typed text.

## Non-goals

- Removing a basedir from the registry (only `rotari gc` removes gone ones).
- Creating a basedir from the Python client or MCP; neither lists
  basedirs today.
- A **+** on the server-rendered Recent jobs page.

## Contracts

- RES-24 (revised): `init` creates and registers the basedir, not a project.
- RES-34 (new): creating a basedir, its existing-path rules, and
  `rotari basedirs create`.
- WEB-75 (new; drafted as WEB-71, renumbered at integration because WEB-71 was taken): `POST /api/create-basedir` and the sidebar's **+**.

## Tests

- Conformance: `TestBasedirsCreate` (RES-34, RES-8), revised
  `TestWorkspaceInitAndCWDOnlyDiscovery` / `TestWorkspaceInitDefaultTemplate`
  (RES-24), `TestWebCreatesABasedir` (WEB-75).
- Unit: `basedirregistry` create rules; Web path resolution (`~`, relative,
  control characters).
- JSDOM: the **+** button only with control, the dialog's request, the
  empty-basedir overview.
