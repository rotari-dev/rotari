# Plan: `rotari probe`, a report of what a job's process can use

Created: 2026-12-22
Status: done. Phases 1, 2, and 3 and the addendum to phase 3 implemented on 2026-12-22 (see [work-log.md](work-log.md)); the Slurm check on a GPU partition was done, a CPU-only node remains. Decisions A–D and phase 3's scope taken with the user on 2026-12-22.
Remaining: a check on a CPU-only node.

## Purpose

A job can start on a node where it cannot use what it needs and still not
fail: in the case that prompted this plan, six training jobs found no
usable CUDA device on one host, fell back to the CPU, and ran for 20 hours
instead of stopping in seconds. Rotari already records what the scheduler
allocated (the wrapper's GPU count, `ROTARI_GPU_COUNT`, `gpus_source`), but
not what the job's own process can see, and a job has no simple way to refuse
to start when the two differ.

`rotari probe` is a small, standalone subcommand that reports what the
calling process can use on its host and, given requirements, exits non-zero
when they are not met. A job uses it as a guard in front of its own command:

```sh
rotari add -- 'rotari probe --require-gpus 1 && python train.py'
```

and a user or agent can submit it alone to look at a node:

```sh
rotari add --executor slurm --executor-option=--gres=gpu:1 -- rotari probe
```

It is deliberately not a GPU-specific feature of the run engine: it reports
facts and checks requirements stated against those facts, and it changes
nothing in how rotari runs jobs.

## Scope

Facts reported (Linux first):

- **host**: hostname.
- **cpus**: CPUs usable by this process (scheduling affinity, via
  `golang.org/x/sys/unix.SchedGetaffinity`, already a dependency), and the
  cgroup CPU quota when one is set (cgroup v2 `cpu.max`, v1
  `cpu.cfs_quota_us` / `cpu.cfs_period_us`).
- **memory**: host total (`/proc/meminfo`) and the cgroup limit when one is
  set (v2 `memory.max`, v1 `memory.limit_in_bytes`); the effective limit is
  the smaller.
- **gpus**: `CUDA_VISIBLE_DEVICES` as set, NVIDIA device files
  (`/dev/nvidia[0-9]*`), and `nvidia-smi --query-gpu=index,name,memory.total,driver_version --format=csv,noheader`
  run with a short timeout. The usable count is what `nvidia-smi` lists
  (it honors `CUDA_VISIBLE_DEVICES`). Each source's outcome is reported,
  including why it failed (not found, timed out, exit status and the first
  line of its error).
- **disks**: for the working directory, `TMPDIR` (or `/tmp`), and each
  `--path DIR` given: free bytes and free inodes (`statfs`), the filesystem
  type, and whether it is mounted read-only; for each `--path DIR` (and
  each directory a requirement names), also whether a small file can be
  created, written, synced, and removed there. Each check runs under a
  timeout, so a hung network filesystem (an unresponsive NFS server, a
  stale handle) is reported as `timed out` instead of hanging the job; the
  probe abandons the stuck call and exits.

Requirements, each checked only against a fact above:

- `--require-gpus N`: at least N GPUs listed by `nvidia-smi`.
- `--require-cpus N`: at least N usable CPUs (affinity, capped by quota).
- `--require-memory SIZE`: an effective memory limit of at least SIZE.
- `--require-free DIR=SIZE` (repeatable): DIR is writable within the
  timeout and has at least SIZE free. DIR is also probed as if given with
  `--path`. Only an absolute DIR or one relative to the working directory;
  no `~` or variable expansion.
- `--require-writable DIR` (repeatable): DIR is writable within the timeout,
  with no size condition.

Output: a human summary, and `--json` with the facts, each source's
outcome, and each requirement's verdict, in the machine-JSON style of other
commands.

The write check leaves nothing behind on success; its file name starts with
`.rotari-probe-` and holds the PID, so a leftover from a killed probe is
recognizable. The probe writes only to directories named by
`--require-free`, `--require-writable`, or `--path`; without them it
reports `statfs` facts for the working directory and `TMPDIR` and writes
nothing (decision D).

## Non-goals

- Disk health (SMART), I/O throughput benchmarks, or quota systems beyond
  what `statfs` reports. A user quota stricter than the filesystem's free
  space is not seen; document it.
- Proving that CUDA initializes. Rotari is built without cgo and does not
  load CUDA or NVML; a framework-level check (`torch.cuda.is_available()`)
  stays the job's responsibility. Document this limit.
- AMD/ROCm, Intel, or Apple GPUs. Report `gpus` as unsupported on platforms
  without NVIDIA tooling rather than as zero.
- Changing scheduling or retry, or the wrapper's GPU count. The wrapper's
  shell GPU count ([internal/executor/wrapper.go](../../internal/executor/wrapper.go)
  `detectGPUsShell`) stays the allocation record; `probe` reports the
  process's view. The docs explain the difference. Phase 3 adds a step to
  the wrapper, nothing more.
- Containers. `probe` runs wherever its binary can run; nothing here is
  specific to them.
- Replacing `add --require-readable`. It stays a shell check in the
  wrapper that needs no rotari binary on the node; phase 3's options follow
  its pattern beside it.
- `add` options for CPUs, memory, or writability (decided 2026-12-22). The
  scheduler already enforces requested CPUs and memory, and such names read
  as reservations; `--require-writable` would be confused with the existing
  `--require-written`, and `--require-free` checks writability anyway.
  These stay `probe` flags only.
- Recording a content hash of inputs (`--record-hash`); declined on
  2026-12-22 in favor of versioned, never-overwritten input paths.

## Decisions and constraints

1. **Unknown is not success.** A requirement whose fact cannot be
   determined (no `nvidia-smi`, unreadable cgroup files, unsupported
   platform) fails, naming the missing source. A fact that is merely
   unknown without a requirement is reported as unknown, never as zero.
2. **Exit codes.** 0 when every requirement is met (or none given); 1 when
   a requirement is not met or cannot be checked; usage errors as other
   commands report them.
3. **Failure text feeds diagnosis.** A failed requirement prints a stable
   first line on stderr, `rotari probe: requirement not met: …`. Add a
   local diagnosis rule for it ([internal/diagnose/default_rules.go](../../internal/diagnose/default_rules.go)),
   so `--filter-diagnosis`, failure groups, and the per-host failure
   suggestion (`--filter-host`, `--exclude`) pick up a guarded job that
   stopped on a bad node. A GPU requirement failure also keeps matching the
   existing `CUDA/GPU unavailable` rule only if its text does; do not imitate
   that rule's patterns on purpose.
4. **Package boundary.** Fact collection and requirement checks live in a
   new `internal/hostprobe` package with injectable sources (filesystem
   root for `/proc`, `/sys/fs/cgroup`, `/dev`; command runner for
   `nvidia-smi`), so parsing is unit-tested without the real host. The CLI
   adapter is `cmd/rotari/probe.go`, registered in `cli_spec.go`.
5. **No project state.** `probe` reads no basedir, config, or project and
   takes no `--project-name`, so it works inside any job, on any node.

## Decided

All with the user on 2026-12-22.

- **A. Name: `rotari probe`.** `check` is taken (project state readiness,
  `rotari check --deep`), and `doctor` reads as a check of rotari itself.
- **B. First-version facts: host, CPUs, memory, GPUs, and disks**, as in
  the scope above. Disks were added at the user's request.
- **C. Record into the attempt and show it on the Web** (user, 2026-12-22).
  Inside a job, `probe` saves its result beside the attempt, and the Web job
  page shows it. Done as phase 2, after the command itself (phase 1), since
  it touches every interface.
- **D. Write checks only where asked.** The probe creates its test file
  only in directories named by `--require-free`, `--require-writable`, or
  `--path`; it never writes to the working directory or `TMPDIR` unasked.

## Phases

### Phase 1: the command

Implemented on 2026-12-22. As built: the diagnosis rule has no failure kind
(phase 3 adds `unmet_requirement`); the contract is CLI-60; sizes take K, M,
G, T, P as powers of 1024; `nvidia-smi` exit status 6 with "No devices were
found" counts as zero GPUs, not as a failure; a MIG entry in
`CUDA_VISIBLE_DEVICES` leaves the count unknown.

Added at the user's request on 2026-12-22: the report gives the newest CUDA
version the driver supports (`CUDA Version` from `nvidia-smi -q -d
COMPUTE`, read only when a device is listed), and `--require-cuda VERSION`
(MAJOR or MAJOR.MINOR) requires at least that version.

- `internal/hostprobe`: sources, parsing, requirements, unit tests with
  fixture trees for cgroup v1, v2, no limit, and `nvidia-smi` outputs
  (normal, empty, error, timeout, missing); disk checks with an injectable
  `statfs`/write layer covering full, inode-exhausted, read-only, and hung
  (blocked until the timeout) directories.
- `cmd/rotari/probe.go`, `cli_spec.go` entry, help text, shell completion.
- Diagnosis rule and its test; add it to the rule table in
  [docs/LOCAL_DIAGNOSIS.md](../../docs/LOCAL_DIAGNOSIS.md).
- Interfaces: CLI only. MCP and the Python client run it through `add`;
  regenerate the Python CLI schema and
  [docs/CLI_REFERENCE.md](../../docs/CLI_REFERENCE.md)
  (`scripts/generate_cli_reference.py`). No Web change.
- Docs: a "Guarding a job with `rotari probe`" section in
  [docs/RUNNING.md](../../docs/RUNNING.md) near GPU counts, including the
  allocation-versus-process distinction and the CUDA limit; a short mention
  in the agent guide ([cmd/rotari/assets/guide/failures.md](../../cmd/rotari/assets/guide/failures.md)
  or `setup.md`).
- Contract row(s) in [contracts/README.md](../../contracts/README.md)
  (03, command interfaces) and conformance tests through the binary: a fake
  `nvidia-smi` on `PATH` with `CUDA_VISIBLE_DEVICES`, a met and an unmet
  `--require-gpus`, a missing `nvidia-smi` with a requirement (fails) and
  without one (unknown, exit 0), `--require-free` met and unmet on a temp
  directory, `--require-writable` on a read-only directory (chmod), and a
  guarded job whose failure gets the new diagnosis.
- Release-note fragment in `changes/unreleased/`.

### Phase 2: record the probe in the attempt and show it

- **Where.** When `ROTARI_JOB_DIR` is set and is a directory, `probe` writes
  its JSON (the same document as `--json`, with a schema version and the
  time it ran) to `probes/<time>-<pid>.json` under the attempt's job
  directory, so a job that probes more than once keeps every result in
  order. The file is written to a temporary name and renamed, so a reader
  never sees half a file.
- **When it cannot record.** Writing is auxiliary to the guard: if the
  directory is missing (an SSH job, whose job directory lives on the
  coordinator's host, not the remote one) or the write fails, `probe` prints
  a warning naming the reason on stderr and its exit code still follows the
  requirements alone. SSH probes are therefore visible only in the job's
  log; documented with the SSH executor's other per-attempt limits.
  Size is bounded (cap the number of probe files per attempt and the size
  of captured error text), as other per-attempt records are.
- **Reading.** One owning reader in `internal/state` (or the package that
  already reads per-attempt files) loads an attempt's probes, tolerating
  none and reporting an unreadable or invalid file as an error entry rather
  than skipping it.
- **Interfaces.**
  - Web (decided with the user on 2026-12-22): the run page's job table
    ([internal/webui/assets/web_app_core.js](../../internal/webui/assets/web_app_core.js)
    `runJobColumns` and the row actions) shows probes in three ways.
    - A **Probe** column with a one-line verdict for the shown attempt:
      `ok`, or the unmet requirements in short (`✗ gpus 0/1`,
      `✗ /scratch full`). Beside Hosts it shows when failures gather on
      one node. Its default is not `auto`, which hides a column whose
      cells are all the same and would hide it exactly when every job
      failed the same way: it is shown when any attempt of the run has a
      probe record, and absent otherwise.
    - A **Probe** button among the row actions, beside Diagnosis and
      Notes, opening "What the job saw": host, CPUs, memory, GPUs, disks,
      and each requirement's verdict, failed ones first, for each probe of
      the attempt in order. Disabled without a record, with a tooltip on
      how to get one (`rotari probe` in the command, or
      `--require-gpus` / `--require-free`).
    - **GPUs column cross-check.** When a probe saw fewer GPUs than the
      attempt's recorded allocation (`gpus`, such as `1 (slurm)`), the
      GPUs cell is highlighted, with a tooltip such as `allocated 1, seen
      0 by rotari probe`.
    `/api/run` carries the probes for each attempt. Static export
    includes them, button included (it only reads).
  - CLI: `show JOB` prints a short probe summary for the shown attempt;
    `show --json` adds `probes` to each attempt row.
  - Python client and MCP `show`: pass the same field through; check the
    agent profile's result types.
  - `bug-report`: include probe files of the collected run (no secrets are
    involved, but paths are subject to its existing path redaction).
- **Diagnosis link.** When a failed attempt has a probe whose requirement
  failed, the diagnosis cites that probe as evidence, so the Web shows why
  the guard stopped without opening the log.
- Contract rows and conformance tests through the binary and the Web API:
  a guarded job's probe appears in `show --json` and `/api/run`; two probes
  keep their order; a probe without `ROTARI_JOB_DIR` writes nothing and
  warns nothing; an unwritable job directory warns and keeps the exit code.
  A browser test of the job page section if the existing Web tests cover
  attempt details that way.
- Docs: [docs/WEB.md](../../docs/WEB.md), [docs/INSPECT.md](../../docs/INSPECT.md)
  (attempt details), the RUNNING.md section from phase 1, release-note
  fragment.

As built (2026-12-22):

- `probe` saves only into a directory holding `command.json`, so a job
  directory that is not an attempt's (an SSH job's path on the remote host,
  even if something created it) is refused with the warning rather than
  filled. At most 20 reports of at most 256 KiB per attempt; the file keeps
  the job directory's permissions (0700/0600 or 0755/0644).
- Writer `state.WriteAttemptProbe` / reader `state.ReadAttemptProbes`;
  `jobstatus.ReadProbes` decodes them (`hostprobe.Decode` refuses another
  schema version) and `jobstatus.ProbeVerdict` sums them up. A failed
  requirement wins over an unreadable report in the verdict, so an
  unreadable later file never hides a failure. Contract CLI-61.
- `show JOB` gives a `Probe:` line for the shown attempt with one line per
  report; `show --json` and `/api/run` give `probes`, `probe_verdict`, and
  `probes_error` on every attempt row.
- Web: the Probe column and the Probe button both appear only in a run
  where some attempt saved a report, so runs that never probe keep their
  row actions as before; inside such a run a job without a report has the
  button disabled.
- Diagnosis link: not built. The diagnosis "Probe requirement not met on
  the node" already cites the log line naming the requirement, and the
  Probe column shows the verdict without opening the log, so the extra
  evidence link would repeat both.
- Python client and MCP `show` pass `show --json` through untyped, so they
  carry the new fields without change.
- The "unwritable job directory" conformance case is tested as a directory
  that is not an attempt's; a write failure on a real attempt is covered by
  the state unit tests (limits) rather than by chmod in conformance.

### Phase 3: job options checked by the wrapper

Decided with the user on 2026-12-22. Follows the pattern of
`add --require-readable` ([docs/RUNNING.md](../../docs/RUNNING.md),
"Checking paths on the node before a job starts").

- **Options.** `add --require-gpus N` and `add --require-free DIR=SIZE`
  (repeatable, one entry per DIR). Only these two: they catch node faults
  (an allocated GPU the process cannot see; a missing, read-only, full, or
  hung scratch directory). DIR is used as given, relative to the job's
  working directory, no `~` or `$VAR` expansion; empty values and NUL or
  newline are refused, as for `--require-readable`.
- **Who checks.** The wrapper runs `rotari probe` with the job's
  requirements after recording the attempt's host and start, and before
  the command, so the check, its attempt record (phase 2), and its Web view
  are the same as a guard the user writes. The requirement parsing and
  verdicts are the ones `probe` uses (`internal/hostprobe`); nothing is
  reimplemented in shell.
- **The rotari binary on the node.** Accepted: a job with these options
  needs rotari reachable on its node. The wrapper calls the coordinator's
  executable path (`os.Executable`, as `executable_identity.go` resolves
  it), recorded in the run; it does not search `PATH`, so the binary that
  checks is the one that planned the run. When no
  binary can be run, the requirement is not met: the command does not run
  and the attempt fails saying rotari could not be run on HOST to check
  it. Never run the command unchecked. Jobs without these options keep
  needing no binary on the node.
- **Failure record.** A new failure kind, such as `unmet_requirement`, with
  exit code 1 and a stderr last line `rotari: requirement not met on HOST:
  …`, read from stderr for SSH as `unreadable_path` is. It works with
  `--filter-failure-kind`, `--no-retry-on kind:…`, the diagnosis rule from
  phase 1, `lineage`'s host grouping, and the per-host `--exclude`
  suggestion.
- **Every interface.** `change --require-gpus` / `--clear-require-gpus`,
  `change --require-free` / `--clear-require-free`; `show` and
  `show --json`; workflow manifests and `export`; matrix and array members
  (variables in DIR expanded per member, as for other per-member values);
  Python `add()` / `change()`; MCP `add` and `change`; the Web change API
  and job page. Not part of the fingerprint, as `--require-readable` is
  not. `copy` keeps them.
- **Profiles.** `[profiles.NAME]` accepts `require-gpus` and `require-free`
  besides `executor` and `executor-option`; the job records the values, not
  the profile name, as today. On the command line, `--require-gpus`
  replaces the profile's value, and `--require-free` entries are added,
  replacing a profile entry with the same DIR. `[add]` defaults for both
  follow the same rules as other `[add]` keys.
- **Smoke runs.** A trial checks the job's requirements unchanged. A
  trial keeps the job's own executor options unless `[smoke]` executor
  options or `--smoke-executor-option` replace them; if those send trials
  to a partition without GPUs, `--require-gpus` fails the trial, which
  correctly reports that the trial cannot run there. Documented in "Smoke
  runs". No `[smoke]` override for now.
- Contract rows and conformance tests through the binary: a met and an
  unmet requirement on the local executor with a fake `nvidia-smi`; the
  failure kind and stderr line; a missing binary fails the attempt without
  running the command; `change` and `--clear-*`; profile precedence;
  manifest round trip; a smoke trial that checks the requirement; an SSH
  job reading the failure from stderr (integration test).
- Docs: the RUNNING.md section beside `--require-readable`, CONFIGURATION.md
  profiles, EXECUTORS.md (binary on the node, SSH), CLI reference,
  WORKFLOW_MANIFESTS.md, release-note fragment.

As built (2026-12-22):

- Jobs keep `require_gpus` (a count) and `require_free` (the DIR=SIZE
  entries as given). Size and DIR=SIZE parsing moved from
  `internal/hostprobe` to `internal/model` (`ParseSize`,
  `ParseFreeRequirement`, `ValidateProbeRequirements`), so `add`, `change`,
  manifests, profiles, and `probe` refuse the same values; `internal/model`
  may import nothing, and `internal/executor` cannot import `hostprobe`.
- Every executor builds its checks with `executor.JobPrestart`, which turns
  the old `requireReadable []string` argument of the wrapper builders into
  a `Prestart` struct carrying the probe's command line. The probe runs the
  coordinator's binary (`os.Executable`) by its absolute path, in the
  job's environment as `--env-mode` gives it to the command; its stdout is
  dropped (the report is saved in the attempt by phase 2) and its stderr
  kept in the job's log. Exit 126/127 reads as `cannot run PATH to check
  the requirements`. The path is resolved at submission, not recorded in
  the run: `continue` and `resubmit` resolve it again.
- Failure kind `unmet_requirement` with prefixes
  `model.UnmetRequirementErrorPrefix` / `UnmetRequirementLogPrefix`; SSH
  reads it with `model.PrestartErrorFromLog`. `lineage`'s host suggestion
  is shared with `unreadable_path` (`hostFailureSuggestion`). No new
  diagnosis rule: the probe's own stderr line already matches phase 1's.
- Deviations: the options are command-line only, like `--require-readable`,
  so there are no `[add] require-gpus` defaults or environment variables;
  profiles are the configured way. MCP `change` keeps its narrow input set,
  as for `--require-readable`, so only MCP `add` takes them. DIR in a matrix
  or array is not expanded per member, as `--require-readable` paths are
  not. `change --profile` applies a profile's requirements as `add` does.
- Contracts RUN-54, RES-41, WEB-94 (CLI-60 and CLI-61 unchanged).

### Addendum to phase 3: failures no other node changes

The Slurm trial showed `lineage` suggesting `--exclude` for a job that
asked `--require-gpus 2` with `--gres=gpu:1`: every node gives that job one
GPU, so excluding nodes only wastes retries. Whether no node at all could
meet a requirement needs a probe on every node; what one probe can tell is
whether its shortfall comes from something other nodes share. Decided with
the user on 2026-12-22:

- The probe marks an unmet verdict with a `scope`:
  - `allocation`: `--require-gpus` exceeds the GPUs allocated to the job.
    Under `--env-mode NONE` the probe cannot see `CUDA_VISIBLE_DEVICES` or
    Slurm's variables, so the wrapper passes the count it already detects
    in the full environment (status.json's `gpus`, from Slurm,
    `PBS_GPUFILE`, or `CUDA_VISIBLE_DEVICES`, not `--assume-gpus`) as
    `rotari probe --allocated-gpus N`. A job given 0 GPUs is the same case
    (no GPU requested).
  - `shared`: `--require-free` on a directory whose file system is a
    network one (nfs, cifs/smb, lustre, gpfs, beegfs, ceph, panfs), seen
    the same from every node. FUSE is not assumed shared.
  - none otherwise: the usable GPUs fall short of the allocation, the
    driver, a missing or unwritable directory, a local file system, or an
    unknown fact may be the node's.
- The unmet line and the recorded error end with a note saying so, such as
  `gpus >= 2: 1 usable (the job's allocation has 1 GPU, the same on every
  node)`. `model` reads the scope back from the error, so `lineage`,
  `show` failure groups, and the Web need no new files.
- Suggestions: `--exclude` names only the hosts of failures without a
  scope; a failure with one says to request more GPUs (such as
  `--gres=gpu:N`) or lower `--require-gpus`, or to free space on the shared
  file system or lower `--require-free`. A mixed group says both. A
  diagnosis rule for the marked line comes before CLI-60's generic one.
- The failure kind stays `unmet_requirement`, so filters and retry
  conditions do not change.

## Validation

- `go test ./internal/hostprobe ./internal/diagnose ./cmd/rotari`.
- Conformance tests above; contract table in sync.
- Manual check on a GPU node and a CPU-only node of the cluster
  (`rotari add --executor slurm -- rotari probe --json`), recorded in the
  work log with the actual output.
- `scripts/check.sh` before commit.

## Remaining

The manual Slurm check on a GPU and a CPU-only node, with `rotari probe`
alone and with `add --require-gpus`.
