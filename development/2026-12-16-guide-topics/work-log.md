# Work Log: Split `rotari guide` into a Short Core and Indexed Topics

## 2026-12-16: plan and implementation

Commits:

- `74937ce1` (2026-12-16 14:36:26 +0900): the plan.
- `97d9c32c` (2026-12-16 15:08:44 +0900): the implementation, the trial
  report, and its scripts.

### Change

- **`cmd/rotari/assets/agent_guide.md`** is now the opening paragraph plus
  the core. The core holds the rules every session needs and the typical
  loop, and is 127 lines instead of 274.
- **Seven new topic files** under `cmd/rotari/assets/guide/`: `setup`,
  `waiting`, `failures`, `experiment-design`, `reporting`, `manifests`, and
  `notifications`. They hold the moved text and restate the core facts they
  depend on.
- **The `notifications` topic** has new text, condensed from
  `docs/NOTIFICATIONS.md`: what the `[command]` program receives, where it
  runs, its log, and each run event with what to check.
- **`cmd/rotari/guide.go`**
  - The topics are registered in `guideTopics`, and each summary starts with
    the situation in which to read the topic.
  - `agentGuide()` prints the topic index after the opening paragraph, which
    it splits at the first `## ` heading, instead of after the rules.
  - `rotari guide` output went from 335 lines (20.8 KB) to 196 lines
    (12.2 KB).
- **`cmd/rotari/guide_test.go`**
  - New test `TestAgentGuideCoreKeepsSafetyRules`: six safety rules must be
    in core bullets that name their topic. The rules are ask before `init`,
    no resubmit on unknown, no runs inside short jobs, distinct output paths,
    no agent-added `[command]`, and no `unlock` on `run.unresponsive` alone.
  - `TestCmdGuidePrintsGuideAndTopics` now also checks that the index comes
    before `## Rules`. It also had a bug: it compared each topic's index line
    against a buffer that the previous iteration had overwritten with a
    topic's text, so only the first topic was ever checked. It now keeps the
    guide output.
  - `TestAgentGuideUsesJSONForHandoffsAndProtectsUnknownRuns` and
    `TestAgentGuideAsksBeforeWorkspaceInit` check the same strings, now in
    the `failures` and `setup` topics. The line breaks changed only because
    topic text is not indented as a bullet.
- **`contracts/01-resolution-and-config.md`**, "Agent guide", now describes
  the output order, the topics, and the safety-rule rule, with the new test.
- **Agent trial:** [agent-trial-2026-12-16.md](agent-trial-2026-12-16.md)
  and [trial/](trial/).
- **`development/ISSUES.md`**: the recurrence of a known flaky test (see
  Validation).

### Reason

The topic index sat after 274 lines of rules, where truncated output may
never reach it, and each feature added a rule of equal weight. The user
agreed that for an AI the index matters most.

### Plan impact

- Decisions D1 to D4 were implemented as planned.
- The open questions were settled:
  - no `guide --all`;
  - `waiting` stays a topic;
  - topics reference no repository document.

  The last decision came from the trial: the old guide's "(see
  NOTIFICATIONS.md)" made an agent run `find /`.
- **A content audit found two dropped facts.** It compared each sentence of
  the old guide with the new core and topics. The two facts were restored
  after the trial: `rotari check` prints the revision alone, and the saved
  `[command]` runs for `run.interrupted`.
- **One pre-existing inaccuracy was corrected.** The guide said to
  "uncomment `executor = "slurm"`", but the template `init` writes contains
  `# executor = ""`. Found while building the trial fixture.

### Validation

- `go test ./cmd/rotari -run 'Guide|Help'`, `go test ./cmd/rotari`,
  `TestContractStatus`, and `TestRelativeLinks` passed.
- **The commands the topics recommend** were run on a disposable state
  directory and behaved as described: `add --json` then `--depends-on JOB_ID`,
  `export -r`, `import --dry-run` in a workspace, `retry --dry-run --json`,
  `notifications --since 7d`, `unlock -r --dry-run`, and
  `show -r --logs --tail --no-pager`.
- **`scripts/check.sh`**
  - `go vet` passed.
  - `npm run typecheck` could not run in the new workspace (`tsc: not
    found`, no `node_modules`). No Web UI file changed.
  - `go test -timeout 15m ./...` passed.
  - `go test -race -timeout 15m ./...` failed only
    `TestWebRecordsInterruptedRunsOnce`, with the known temp-directory
    cleanup flake (`directory not empty`) recorded in ISSUES.md. It passed
    three times alone with `-race` (load average 25 to 35 on 56 cores).
- **Eight headless `claude -p` trials**, four scenarios before and after the
  change:
  - all completed correctly, and none broke a safety rule;
  - with the new guide, agents opened `experiment-design`, `failures`, and
    `notifications` in the matching scenarios.

### Remaining

- **Pointers from command output to topics**, such as an exit-4 result
  naming `rotari guide failures`: a separate plan.
- **Untried topics:** `waiting`, `reporting`, `manifests`, and `short-jobs`
  were not exercised by the trials.
