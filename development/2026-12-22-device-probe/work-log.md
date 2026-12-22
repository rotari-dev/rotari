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
