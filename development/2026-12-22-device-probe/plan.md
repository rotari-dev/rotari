# Plan: `rotari probe`, a report of what a job's process can use

Created: 2026-12-22
Status: Proposed; decisions A–D taken with the user on 2026-12-22. Not started.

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
- Changing scheduling, retry, or the wrapper. The wrapper's shell GPU count
  ([internal/executor/wrapper.go](../../internal/executor/wrapper.go)
  `detectGPUsShell`) stays the allocation record; `probe` reports the
  process's view. The docs explain the difference.
- Containers. `probe` runs wherever its binary can run; nothing here is
  specific to them.
- Replacing `add --require-readable`. That job option is checked by the
  wrapper before the command and recorded as `unreadable_path`; `probe`'s
  disk requirements are checked by the job's own command. Whether writable
  and free-space conditions should later become job options checked the
  same way is left for after phase 2, once probe records show which checks
  users rely on.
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
  - Web: the job page's attempt view gains a "What the job saw" section:
    host, CPUs, memory, GPUs, disks, and each requirement's verdict, with
    failed ones first; `/api/run` (or the per-attempt endpoint the job page
    uses) carries the probes. Static export includes them.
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

## Validation

- `go test ./internal/hostprobe ./internal/diagnose ./cmd/rotari`.
- Conformance tests above; contract table in sync.
- Manual check on a GPU node and a CPU-only node of the cluster
  (`rotari add --executor slurm -- rotari probe --json`), recorded in the
  work log with the actual output.
- `scripts/check.sh` before commit.

## Remaining

Phase 1, then phase 2.
