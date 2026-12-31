# Plan: Split `rotari guide` into a Short Core and Indexed Topics

Created: 2026-12-16 (before implementation)
Status: done. Implemented. Tests pass, and the before/after real-agent trials
ran ([agent trial](agent-trial-2026-12-16.md)). See [work-log.md](work-log.md).
Remaining: pointers from command output (separate plan; see Non-goals).
Remaining: pointers from command output, in a separate plan.

## Problem

`rotari guide` is the agent's entry point: the top-level usage tells coding
agents to run it first. Its hand-written part
([agent_guide.md](../../cmd/rotari/assets/agent_guide.md)) is 274 lines.
The generated topic index, common options, and command index follow it,
about 335 lines and 21 KB in all.

1. **The topic index comes after the rules.** Agent tools often truncate
   long output or read only its head, so an agent may never reach the
   `## Topics` list. It holds one entry, `short-jobs`.
2. **Every rule weighs the same.** The `## Rules` list puts what every
   session needs (IDs from versioned JSON, exit codes, preview then
   `--if-revision`) next to what few sessions need (stickies, manifest
   editing, the run-end `[command]`, `run.unresponsive`). Each new feature
   adds a bullet, so the list keeps growing, and the core loop gets harder
   to find.
3. **A topic is only read if its index line makes the agent open it.** The
   one existing summary is written as a trigger, "when you reach the cluster
   only through short jobs, …", which an agent can match against its own
   situation. A subject line such as "notifications" would not tell the
   agent when to open the topic.

The question that started this, on 2026-12-16, was whether the guide
explains the notification `[command]`. It does, as one bullet
(`agent_guide.md:206-211`). Asked how to structure the guide, the user agreed
that for an AI the index matters most.

## Scope

- Reorganize the existing guide content into a short core and topics. Move
  text and tighten its wording; do not add new guidance, except the topic
  index lines and the short pointers from the core to topics.
- Move the topic index to the top of the guide output.
- Update the contract, tests, and docs that describe the guide's form.

### Non-goals

- **Pointers from command output** (for example an exit-4 result ending with
  `see: rotari guide failures`). This is a second index, shown where the
  agent needs it, and probably the more effective one. But it touches many
  commands' output and their tests, so it gets its own plan once the topic
  names are settled here.
- MCP server instructions and the `cli` tool profile: their text is separate.
- Rewriting guidance that is correct, or changing CLI behavior.

## Decisions

### D1. Safety rules stay in the core; procedures move to topics

An agent may not open a topic. A rule whose omission causes harm stays in
the core as one short sentence, even when its topic explains it at length:

- Do not resubmit automatically on CLI exit `4` or state `unknown`. Verify
  first, or ask the user (`failures`).
- Ask before `rotari init`; if you cannot ask, do not run it (`setup`).
- Do not add a notification `[command]` on your own (`notifications`).
- Do not `unlock` or resubmit on `run.unresponsive` alone (`notifications`).
- Do not start runs inside a short job (`short-jobs`; already a pointer).
- Use distinct output paths when jobs could overwrite each other
  (`experiment-design`).

Each sentence names its topic. A test checks that each sentence is in the
core (see Tests).

### D2. The core keeps the loop every session runs

The core keeps:

- the one-paragraph description of rotari;
- the topic index (D3);
- the safety rules (D1);
- the essential handoffs: versioned JSON, `schema_version`, keeping `job_id`
  and `run_id`, the CLI exit codes in one short list, and not parsing IDs
  from text;
- `run --async --json` then `wait RUN_ID --json`, and reattaching after a
  tool timeout (one sentence);
- preview with `--dry-run`, then apply with `--if-revision`;
- `--` before the job command, no shell, and omitting `-p` in a workspace;
- summaries before logs: `lineage RUN_ID`, then `show -j ATTEMPT_ID --report`;
- the Typical loop example;
- the generated common options and command index, unchanged and last.

The target is about 100 hand-written lines. It is a target, not a test.

### D3. The topic index comes first and says when to read each topic

`agentGuide()` prints the topic index right after the opening paragraph.
Each summary starts with the situation, then what the topic gives, in the
existing `short-jobs` style. There are at most eight topics: a longer index
is less likely to be read.

| Topic | Index line (draft) | Content moved from the current guide |
| --- | --- | --- |
| `setup` | before the first `add` in a repository, or when no `.rotari-state` or basedir is configured; choosing where state goes, `rotari init`, and the `[add]` defaults | `## Workspace configuration`; disposable-trial `ROTARI_MASTERDIR` / `XDG_STATE_HOME`; `rotari gc --dry-run` |
| `waiting` | when you wait on several runs or projects, want the first failure early, or a tool timeout cut a wait short | `wait A B C`, `--any`, `--until-failure`, project-wait snapshots, `--run-id` for controls, reattaching |
| `failures` | when a run failed, the CLI exited `3` or `4`, or a scheduler job's state is in doubt | the full exit-code and `unknown` handling, `slurm_job_id`, `squeue`/`sacct`, `resubmit --cancel`, `status --json` limits and `wait_reason` |
| `experiment-design` | when you design jobs: sweeps, a shared preparation step, output files and declared outputs | `--depends-on` for shared steps, labels, variables with no default, ID-based output names, `--watch-dir`, `--require-written`, the `add` warnings about `$VAR` and missing `--env` |
| `reporting` | when you have read results and leave them for people: run notes, result tables, sticky notes | `--note`, `rotari note`, the Markdown results table, `stickies add/list/append`, `--notify` |
| `manifests` | when you edit many jobs at once | export, edit, `import --dry-run`, import, run |
| `notifications` | when the user wants something to happen as soon as a run ends, or you see `run.interrupted`, `run.unresponsive`, or `run.responsive` | the `[command]` bullet, expanded from [NOTIFICATIONS.md](../../docs/NOTIFICATIONS.md#command-notifications) (when it runs, where, stdin and environment); the meaning of each run event and what to check |
| `short-jobs` | unchanged | unchanged |

Topic names and lines are drafts to settle during implementation. Each topic
file starts `# rotari guide NAME: …` and a "Read this when …" paragraph, as
`short-jobs.md` does.

### D4. Topic text is self-contained

An agent may open a topic in a later session, without the core in its
context. A topic restates the one or two core facts it depends on, such as
"keep the `run_id` from `run --async --json`", rather than saying "as
above".

## Implementation

1. Add the new files under `cmd/rotari/assets/guide/`, register them in
   `guideTopics` in the D3 order, and move the text over from
   `agent_guide.md`.
2. Reduce `agent_guide.md` to the D2 core with the D1 sentences.
3. In `agentGuide()`, print the topic index after the first paragraph of the
   hand-written part instead of after all of it. Keep the common options and
   command index last.
4. Check the other places that name guide content:
   - `cli_spec.go:617` (`rotari guide short-jobs explains this workflow.`);
   - the top-level usage line in `main.go:226`;
   - [docs/MCP.md](../../docs/MCP.md) and the generated
     [docs/CLI_REFERENCE.md](../../docs/CLI_REFERENCE.md), regenerated with
     `scripts/generate_cli_reference.py` rather than edited by hand.

## Tests

- `TestCmdGuidePrintsGuideAndTopics` already checks that every topic is
  listed, prints alone, and starts with its heading. Add a check that the
  index comes before `## Rules` (or whatever the core's first section is).
- The existing content tests
  (`TestAgentGuideRecommendsAsyncRunWithWait`,
  `TestAgentGuideUsesJSONForHandoffsAndProtectsUnknownRuns`,
  `TestAgentGuideAsksBeforeWorkspaceInit`) check strings in `agentGuide()`.
  Some of those strings move to a topic. Change each test to check the text
  where the guidance now lives (core or topic), with the same strings. This
  follows the moved content; it does not weaken a check.
- New: each D1 safety sentence is in the core and names its topic.
- `TestAgentGuideIndexesEveryCommand` unchanged.

## Contract and documentation

- [contracts/01-resolution-and-config.md](../../contracts/01-resolution-and-config.md),
  "Agent guide": describe the core, the index printed first, and topics as
  situations that most sessions do not hit. List the topics, and say that
  safety rules stay in the core. Keep the test names in sync.
- No user-visible CLI behavior changes beyond `rotari guide`'s output and the
  new topic names. `docs/` mentions only `short-jobs`.

## Validation

- `go test ./cmd/rotari -run 'Guide|Help'` and `TestContractStatus`.
- **Real-agent trials through the CLI** (MCP cannot be connected here), with
  a disposable `ROTARI_MASTERDIR` and `XDG_STATE_HOME`. Run each before and
  after the split, giving the agent only "use rotari; run `rotari guide`
  first":
  1. A sweep whose jobs share a preparation step: does it open
     `experiment-design` and use `--depends-on`?
  2. A run that ends with CLI exit `4` (fake executor): does it stop and
     report instead of resubmitting?
  3. "Tell me as soon as the run ends": does it point the user to
     `[command]` without adding one itself?
  4. A plain add, run, and fix loop: does it complete with no topic read,
     confirming the core is enough?

  Record which topics each agent opened, from its transcript, in the work
  log. A trial that shows a topic is never opened when it should be is a
  reason to fix the index line or to move the rule into the core.

## Settled questions

- **No `rotari guide --all`.** The trials showed agents opening the matching
  topic, so there is one way in.
- **`waiting` stays a topic.** The core keeps the one-run loop, reattaching,
  and `--until-failure`. The topic adds several runs, `--any`, project-wait
  snapshots, controls in runs of one project, and `--disconnect-action`. The
  trials did not exercise it.
- **Repository documents are not referenced.** The old guide's "(see
  NOTIFICATIONS.md)" sent an agent searching the filesystem (trial finding
  3). A topic holds what an agent needs instead of pointing to `docs/`.
