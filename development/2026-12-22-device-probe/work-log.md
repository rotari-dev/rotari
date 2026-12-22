# Work log: `rotari probe`

## Phase 1: the command — `6d146e10` (2026-12-22 13:55:30 +09:00)

- **Change:** New package `internal/hostprobe` collects the process's CPUs
  (`runtime.NumCPU` and the cgroup v1/v2 CPU quota, smallest up the tree),
  memory (`/proc/meminfo` or `hw.memsize` on macOS, and the cgroup memory
  limit), NVIDIA GPUs (`nvidia-smi --query-gpu`, narrowed by
  `CUDA_VISIBLE_DEVICES` as the CUDA runtime reads it; `/dev/nvidia*`), and
  disks (`statfs` on Linux and macOS, and a write check in named directories
  only, each under a timeout), and checks `--require-gpus`, `--require-cpus`,
  `--require-memory`, `--require-free DIR=SIZE`, and `--require-writable`.
  Its sources are injectable. `cmd/rotari/probe.go` is the command; it is
  excluded from config loading and the coordinator check. A new diagnosis
  rule, "Probe requirement not met on the node", matches the stderr line
  `rotari probe: requirement not met:`. Docs: RUNNING.md section, GPU counts
  pointer, LOCAL_DIAGNOSIS.md row, ARCHITECTURE.md package row, agent guide
  (`failures.md`), CLI reference and Python CLI schema regenerated. Contract
  CLI-60 with three conformance tests; flag-pair inventory lists `probe` as
  deferred (its report holds a timestamp and live free space); help and
  schema goldens updated; release note `rotari-probe.md`.
- **Reason:** Phase 1 of the [plan](plan.md).
- **Plan impact:** Phase 1 done. As built: no failure kind yet (phase 3
  adds one); `nvidia-smi` "No devices were found" counts as zero GPUs; a MIG
  entry in `CUDA_VISIBLE_DEVICES` leaves the count unknown. Open question
  from the user: whether to also report the CUDA version the driver supports
  and add a requirement on it (done in the next entry).
- **Validation:** `scripts/check.sh` (taskset 0-11) passed every package
  except `conformance` (help/schema goldens) and `conformance/03-interfaces`
  (`TestCLIFlagPairInventory`), both expected from the new command; after
  updating the goldens and the inventory, `go test ./conformance
  ./conformance/03-interfaces ./cmd/rotari -count=1` passed. Python tests
  (`uvx pytest`, 84 passed, 5 skipped). `rotari probe` run by hand on
  ks001 (2× GTX 1080 Ti, cgroup v2): reported both GPUs, an unmet
  `--require-writable /proc` exited 1 with the stderr line. Not run: the
  manual check through Slurm on a GPU and a CPU-only node, and macOS (CI
  covers macOS builds and tests).
- **Remaining:** Phases 2 and 3; the Slurm node check.

## Driver CUDA version and `--require-cuda` — `a2c0f94c` (2026-12-22 14:10:52 +09:00)

- **Change:** `internal/hostprobe` reads `CUDA Version` from
  `nvidia-smi -q -d COMPUTE` when a device is listed (no `--query-gpu` field
  gives it) and reports it as `gpus.driver_cuda_version`;
  `Requirements.CUDA` with `ParseCUDAVersion` (MAJOR or MAJOR.MINOR) backs
  `rotari probe --require-cuda VERSION`, unmet when the driver supports an
  older version or the version cannot be read. Unit tests for the version
  line, its absence, an odd value, no devices, and no `nvidia-smi`; the
  conformance test's fake `nvidia-smi` answers `-q`. RUNNING.md, CLI-60 note
  and row, release note, CLI reference, Python CLI schema, schema golden,
  flag-pair inventory (9 flags, 36 pairs deferred) updated.
- **Reason:** Requested by the user after phase 1: a driver too old for the
  framework's CUDA is a common node fault.
- **Plan impact:** Added to phase 1's as-built notes.
- **Validation:** `go test ./internal/hostprobe ./internal/diagnose
  ./cmd/rotari ./conformance ./internal/doclinks -count=1` passed;
  `TestProbe*` and `TestCLIFlagPairInventory` in `conformance/03-interfaces`
  passed; `go vet` on Linux and `GOOS=darwin`; Python tests (84 passed, 5
  skipped); release-note check. By hand on ks001: `--require-cuda 12.1`
  met (driver supports 12.5), `12.6` exited 1, `v12` was refused. The full
  `scripts/check.sh` was not rerun for this change.
- **Remaining:** Phases 2 and 3; the Slurm node check.

## Phase 2: probe reports saved in the attempt — `74f9adec` (2026-12-22 15:22:04 +09:00)

- **Change:** `rotari probe` with `ROTARI_JOB_DIR` naming an attempt's job
  directory (one holding `command.json`) saves its `--json` report as
  `probes/<UTC time>-<pid>.json`, at most 20 of at most 256 KiB, through a
  temporary file and rename, with the directory's permissions
  (`state.WriteAttemptProbe`); otherwise it warns on stderr and keeps its
  exit code. `jobstatus.ReadProbes` and `ProbeVerdict` are the one reader.
  `show JOB` prints a `Probe:` line and one line per report; `show --json`
  and `/api/run` attempts carry `probes`, `probe_verdict`, `probes_error`;
  `bugreport` collects the files. Web run page: Probe column, Probe button
  ("What the job saw"), and a `⚠ seen N` mark in the GPUs cell, the column
  and button only in runs where some attempt saved a report. Contract
  CLI-61 (CLI-60 now notes the attempt write); docs RUNNING, INSPECT, WEB,
  EXECUTORS (SSH), ARCHITECTURE; help notes; release note
  `rotari-probe-saved.md`.
- **Reason:** Phase 2 of the plan, with the Web table design the user
  approved.
- **Plan impact:** Phase 2 done; as-built notes in the plan. The diagnosis
  evidence link was not built (the log line and the Probe column already
  show it). The verdict lets a failed requirement win over an unreadable
  report. The Probe button is hidden in runs without reports so existing
  run pages keep their row actions; `TestWebRunJobsTable` is unchanged.
- **Validation:** `scripts/check.sh` (taskset 0-11) passed in full; Python
  tests (84 passed, 5 skipped). New tests: state probe writer/reader,
  `jobstatus` verdict and reader, Web `TestRunPageShowsProbeReports`,
  conformance `TestProbeInAJobIsSavedInTheAttempt` and
  `TestProbeOutsideAnAttemptSavesNothing`. Not run: a real SSH or Slurm
  job saving a report.
- **Remaining:** Phase 3; the Slurm node check.

## Phase 3: `add --require-gpus` and `--require-free` — `4eb48343` (2026-12-22 16:25:10 +09:00)

- **Change:** Jobs keep `require_gpus` and `require_free`; `add`, `change`
  (with `--clear-require-gpus` / `--clear-require-free`), manifests,
  executor profiles (`require-gpus`, `require-free`), Python, MCP `add`,
  and `POST /api/change` set them, validated by
  `model.ValidateProbeRequirements` (size and DIR=SIZE parsing moved from
  `hostprobe` to `model`). `executor.JobPrestart` gives every wrapper
  (local, scheduler plain and array, SSH) a probe step running the
  coordinator's `os.Executable` by path in the job's environment after the
  readable-path checks; any non-zero exit ends the attempt with exit 1 and
  `requirement not met on HOST: DETAIL`. New failure kind and cause
  `unmet_requirement`; `lineage` names the hosts to exclude. Contracts
  RUN-54, RES-41, WEB-94; docs RUNNING, CONFIGURATION, WORKFLOW_MANIFESTS,
  PYTHON_CLIENT, MCP, EXECUTORS, ARCHITECTURE, guide; release note
  `add-require-gpus-free.md`; flag-pair inventory (add 42, change 69).
- **Reason:** Phase 3 of the plan as decided with the user.
- **Plan impact:** Done, with deviations recorded in the plan: options are
  command-line only (profiles are the configured way, as
  `--require-readable` has no `[add]` default); MCP `change` not extended;
  DIR not expanded per matrix member; `change --profile` applies a
  profile's requirements.
- **Validation:** `scripts/check.sh` (taskset 0-11) passed in full; Python
  tests (85 passed, 5 skipped). New tests: executor
  `probe_prestart_test.go` (met, unmet with JSON-escaped detail, other
  exit, missing binary under both env modes, no binary needed without
  requirements), model parsing/validation, conformance
  `TestJobRequirementsAreCheckedByProbeBeforeTheCommand` (local job met and
  unmet, smoke trial, show, lineage, retry filters),
  `TestJobRequirementsAreEditedKeptAndTakenFromProfiles`, and
  `TestWebChangeSetsAndClearsProbeRequirements`. Not run: a real Slurm or
  SSH job with requirements; the SSH path is covered only by the shared
  prestart and log-line parsing tests. `ruff check` on
  `python/tests/test_object_api.py` reports an import-order finding that
  main has too.
- **Remaining:** The manual Slurm check on a GPU and a CPU-only node.

## Slurm trial and the node name in `--exclude` — `641c65cd` (2026-12-22 19:17:16 +09:00)

- **Trial:** On the cluster's `test` partition (ks000/ks001, GTX 1080 Ti),
  `rotari probe` alone and eight `add` jobs in an isolated state
  directory: `--require-gpus 1` with `--gres=gpu:1` ran; `--require-gpus
  2`, `--require-free DIR=1P`, and `--require-gpus 1` without gres
  (0 usable) failed as `unmet_requirement` without running the command; a
  profile's requirements and a command-line override, under `run --smoke`;
  a coordinator binary the node cannot see gave `cannot run PATH`.
- **Found:** Every `--exclude` suggestion named the recorded hostname, a
  fully qualified name here, and `sbatch --exclude=ks000.<domain>` fails
  with "Invalid node name specified" (`--exclude=ks000` works). It
  predates the probe (`unreadable_path`, failures by node).
- **Change:** The wrapper records `SLURMD_NODENAME` as `slurm_node` in
  `status.json` and the job result; lineage's group and per-host exclude
  suggestions use it, else the accounting row's single node, else the
  hostname. Host lists and `--filter-host` keep the hostname. Contracts
  RES-40, RES-41, CLI-48; docs INSPECT, RUNNING, guide; release note
  `slurm-exclude-node-name.md`.
- **Reason:** The user asked to fix it after the trial.
- **Validation:** New conformance
  `TestSlurmHostSuggestionsExcludeNodesBySlurmName` failed on the unfixed
  main for this reason and passes; unit tests for the wrapper, failure
  groups, and node failures; `scripts/check.sh` (taskset 0-11) passed. On
  the cluster, three unmet jobs now suggest `--exclude=ks000,ks001`,
  which `sbatch --test-only` accepts.
- **Remaining:** A CPU-only node was not tried; the suggestion to exclude
  nodes for a requirement no node can meet (more GPUs than requested) is
  unchanged.

## Addendum to phase 3: unmet requirements every node shares — `af4adab4` (2026-12-22 22:22:29 +09:00)

- **Change:** `rotari probe --allocated-gpus N` (refused without
  `--require-gpus`); an unmet `--require-gpus` beyond it gets scope
  `allocation`, an unmet `--require-free` on nfs, cifs, smb2, lustre,
  gpfs, beegfs, ceph, or panfs scope `shared`, each ending its line with
  `, the same on every node)`. The wrapper passes the GPU count it
  detected (Slurm, `PBS_GPUFILE`, `CUDA_VISIBLE_DEVICES`; not
  `--assume-gpus`), also under `--env-mode NONE`. `lineage` reads the
  scope from the error (`model.UnmetRequirementScope`) and excludes only
  the hosts of failures without one. New diagnosis "Probe requirement not
  met on any node"; the node rule excludes the noted line. Contracts
  CLI-60, RUN-54, RES-41; docs RUNNING, LOCAL_DIAGNOSIS, guide, CLI
  reference; the two unreleased fragments updated; flag-pair inventory
  (probe 10).
- **Reason:** The Slurm trial's `--require-gpus 2` with `--gres=gpu:1` was
  told to exclude nodes; decided with the user (plan addendum).
- **Plan impact:** Addendum done as planned. The existing conformance case
  (`--require-gpus 3` with `CUDA_VISIBLE_DEVICES=0,1`) is now an allocation
  shortfall; a case with three allocated and two usable keeps the exclude
  path covered.
- **Validation:** Two `scripts/check.sh` runs (taskset 0-11). The first
  failed only `TestCLIFlagPairInventory` (cmd/rotari passed); after the
  inventory update, the second passed everything but cmd/rotari, where
  `TestCommandHelpCoversEveryOptionAndExitsZero/run` hung for 15 minutes:
  `captureShowStdout` reads its pipe only after the command returns, and
  new pipes on this machine had 8,192 bytes of capacity at the time
  (`F_GETPIPE_SZ`), less than `run --help`'s write. A later cmd/rotari run
  also did not finish. On the cluster's `test` partition:
  `--require-gpus 2` with `--gres=gpu:1` (also under `--env NONE`), no
  gres, and `--require-free` of 1P on NFS each failed with their note, and
  `lineage` suggested no `--exclude`; a met job ran.
- **Remaining:** A CPU-only node; the help-test pipe deadlock above is
  unrelated to the probe.

## Agent reachability — `2170d61f` (2026-12-23 02:40:47 +09:00)

- **Change:** The agent guide (`rotari guide`) gains a rule naming
  `--require-gpus` and `--require-free`; the "CUDA/GPU unavailable"
  diagnosis suggests them; the job report (`show --report`, agent MCP
  `rotari_get_job_info`) lists the attempt's probe verdict and reports
  through the new shared `jobstatus.ProbeLines`, which `show -j` now uses
  too; MCP `change` takes `require_gpus`, `require_free`, and their
  clear forms. A probe line says `1 GPU usable`. Contracts MCP-11, RUN-54,
  CLI-61; docs MCP, INSPECT, RUNNING, LOCAL_DIAGNOSIS; the v0.1.41
  changelog section, collected but not yet published, edited in place.
- **Reason:** Asked whether an agent can reach the probe features: only
  `rotari guide failures` and the failure groups led there, and agent MCP
  could neither see probe reports nor (cli profile) change requirements.
  The v0.1.41 release run was cancelled and its tag deleted before
  anything was published, to include this.
- **Validation:** New unit tests and conformance tests
  (`TestMCPChangeReplacesAndClearsProbeRequirements`, report and
  `rotari_get_job_info` in `TestProbeInAJobIsSavedInTheAttempt`) failed on
  the unfixed code and pass; `internal/...`, webui (with NODE_PATH),
  goldens, `conformance/02-lifecycle` and `03-interfaces` pass.
  `cmd/rotari` did not finish here: with 8,192-byte pipes, the guide test
  hung in `captureShowStdout` (fixed in `9206b4c2`), then
  `TestCmdEnvironmentListsCurrentValues` hung the same way (ISSUES.md).
  `scripts/check.sh` was not run for that reason.
