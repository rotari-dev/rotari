# Work log: MCP run environment

The [plan](plan.md) records the decisions and the original reproductions.

## 2026-12-18 16:24:21 +09:00 — `d4951bef` One registry per MCP server

- **Change:** `rotari mcp` sets the resolved absolute master directory
  before starting concurrent work. In-process previews, CLI subprocesses
  and agent supervisors now agree on registration and global limits.
- **Reason:** An inherited registry could override the listener's choice in
  an agent run, including a smoke follow-up.
- **Plan impact:** Part 1, MCP-12 and RUN-38. The other commands accepting
  `--masterdir` did not need this change.
- **Validation:** `TestMCPAgentUsesServerMasterDir` and
  `TestMCPSmokeRunTriesJobsThenStartsTheRealRun` failed before the fix
  and passed after it. The first run waited for the single global slot
  held by the CLI and did not create the conflicting registry.
- **Remaining:** Exercise the same cases over a resident socket (done in 3B).

## 2026-12-18 16:26:27 +09:00 — `f8083465` Separate server settings from CLI defaults

- **Change:** Clear job context and command defaults once at MCP startup.
  Retain the resolved master directory, actor, private-state setting and
  webhook URL. Warn at startup and on run tools by name, without values.
- **Reason:** Neither profile should silently select jobs or change
  execution settings based on the server's old shell.
- **Plan impact:** Part 2A, MCP-11 and RUN-38. Both profiles use the same
  rule, replacing the earlier dual-role variable exception.
- **Validation:** The default classification, real CLI-profile calls and
  agent concurrency cases passed. Configured limits applied without
  reading inherited command defaults.
- **Remaining:** Share the rest of the execution defaults in 2B.

## 2026-12-18 16:36:21 +09:00 — `51777127` Bind agent approval to execution settings

- **Change:** CLI and agent requests share typed run option registration.
  The agent reads the request's config layers, reports sources, warns on
  ignored selection and actor settings, and checks an execution digest as
  part of the preview revision, including for smoke.
- **Reason:** The agent recorded `retry = 2` in the snapshot but made one
  attempt instead of the CLI's three.
- **Plan impact:** Part 2B and MCP-16. The agent takes selection from its
  inputs. CLI revisions retain their existing format.
- **Validation:** A changed retry count invalidated the old preview without
  creating a run; a new preview allowed three attempts. CLI and agent tests
  agreed on Slurm options, expected-write warnings and whole-array retry.
  The shared option, smoke and affected package tests passed.
- **Remaining:** Report and resolve the environment in 3A and 3B.

## 2026-12-18 16:38:30 +09:00 — `e8dedffd` Record what the launcher selected

- **Change:** Added environment metadata and a summary to CLI dry runs,
  MCP previews and receipts. The supervisor records mode and source in
  the run context. Updated the MCP and agent guidance.
- **Reason:** A connecting shell and a long-lived listener can have
  completely different environments.
- **Plan impact:** Part 3A exposed the existing behavior before changing
  the MCP default. No inherited values are recorded in this metadata.
- **Validation:** `TestMCPAgentRunStartsFromTheGivenCWD` checked preview,
  receipt and context together and excluded a server-only value. The
  affected CLI and MCP package tests passed.
- **Remaining:** Add declarations and switch MCP to `NONE` together.

## 2026-12-18 17:26:20 +09:00 — `94a1f15b` Apply the merged declaration

- **Change:** The shared `[environment]` parser validates `mode` before
  any CLI override, replaces `pass` lists and merges literal `set` values
  by name. Supervisors read passed values at execution time. Job variables,
  smoke overrides and rotari metadata take precedence. Web run snapshots
  and static config copies hide `set` values; the original config and its
  on-disk snapshot retain them. Updated templates, guides and release notes.
- **Reason:** A run needs a predictable environment without forwarding the
  connecting shell or requiring credentials in tool arguments.
- **Plan impact:** Part 3B, RUN-3 and MCP-20. Only an absent declaration
  defaults to `NONE` for MCP and `ALL` for CLI/Python. The server inventory
  now identifies the retained variables explicitly. Supervisor launch pins
  the supplied registry without introducing a variable for a CLI using its
  default registry.
- **Validation:** All 12 launcher/declaration cases passed, as did config
  layering, retry, carried jobs, resubmit, smoke and follow-up, resident
  agent registry checks, fake SSH and four scheduler wrappers, Web API
  and static redaction, and bounded MCP receipts. The Python suite passed
  (86 tests), as did Ruff, pre-commit, `go test ./conformance` and
  `GOFLAGS=-p=6 scripts/check.sh` including vet, Web typecheck, release
  fragments and normal and race Go suites. The first run exposed fixtures
  expecting silent startup despite `ROTARI_BASEDIR`; quiet handshake tests
  now omit that default and separate tests check the warning. The known
  coordinator deadline test once measured 10.528 s, then passed twice in
  isolation and in both full suites without changes to the deadline.
- **Headless trial:** Called both resident profiles from a shell with
  `FROM=connecting-shell` against a server with `FROM=listener`. Without a
  declaration the job saw no `FROM`; `NONE` with `pass` and declared `ALL`
  both gave `listener`. A `set` value of `~/$FROM` arrived unchanged and
  did not appear in the preview, receipt, `show --json` or `export`.
- **Remaining:** None for the five parts.

## 2026-12-18 17:28:52 +09:00 — `6360c8c3` Integrate the concurrent MCP tool change

- **Change:** Combined the MCP tool instructions and contract test lists
  with the queued-job `change` tool published on `main` during validation.
- **Reason:** Keep both the revision-guarded job edits and the new run
  environment rules without rewriting either line of work.
- **Plan impact:** No decision changed. Job-level `set_env` is distinct
  from the run-level declaration.
- **Validation:** All 20 selected MCP interface tests passed, including
  editing and retrying a queue. CLI, MCP and conformance packages passed
  under the race detector. The merged binary passed 87 Python tests.
  Targeted Web, scheduler, SSH, lifecycle and config tests, `go vet ./...`,
  `go test ./conformance`, pre-commit and all 10 release fragments passed.
- **Remaining:** None.

## 2026-12-18 18:46:24 +09:00 — `7730a554` Fix post-push CI failures

- **Change:** The generated API documentation was corrected in
  `43a8271b` (2026-12-18 18:13:02 +09:00). This commit uses a short master
  directory for the Slurm conformance test and stops supervisors for every
  basedir during concurrency-test cleanup.
- **Reason:** The first post-push CI run exposed a generated-doc mismatch,
  a macOS Unix-socket path-length failure, and a leftover supervisor writing
  into a test directory during cleanup.
- **Plan impact:** No plan decisions changed; these fixes address all three
  failures from the initial CI run.
- **Validation:** The Slurm test passed with a long `TMPDIR` and race
  detection. The concurrency-limit test passed four repetitions with race
  detection. Documentation generators, the MkDocs LLM test, and the strict
  MkDocs build passed under Python 3.12. `GOFLAGS=-p=6 scripts/check.sh`
  passed, including normal and race suites; pre-commit passed on all four
  changed files.
- **Remaining:** Confirm the pushed revision's GitHub Actions runs.
