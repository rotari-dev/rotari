# Work log: scheduled node probes

## 2026-12-24 11:07:12 +09:00 — `903bf46b` Add rotari probe-hosts

- **Change:** `rotari probe-hosts` (phase 1, Slurm). `executor.SlurmNodes`
  lists a partition's or named nodes' states with `sinfo --Node`. The new
  `internal/probehosts` package plans one `rotari probe` job per usable
  host (`Prepare`), pinned with `--nodelist` and given `--nodes=1`,
  `--time=5`, `--deadline=now+(pending limit + time limit)`, one task, one
  CPU, 1G of memory, and a GPU only for GPU checks, each replaceable by the
  user's `--executor-option` except the options it owns. `Start` takes the
  lease `projects/probe-hosts/probe-hosts.lock`, refuses a non-empty
  queue, writes the project's `[concurrency.project] total` to its own
  `config.toml` (`EnsureLimit`), and runs `rotari add` per host and
  `rotari run --async` as subprocesses. `queueops.DuplicateCommandWarning`
  is exported so the expected duplicate-command warning is not passed on.
  Contract CLI-63 with its README row and the overview's boundary list,
  `TestProbeHostsSubmitsOneProbePerUsableHost` and
  `TestProbeHostsRefusesWhatItCannotHonor` with fake `sinfo`, `sbatch`,
  `squeue`, and `sacct`, unit tests, the flag-pair inventory and its doc,
  the archtest boundary, `docs/RUNNING.md`, `docs/INSPECT.md`,
  `docs/ARCHITECTURE.md`, the regenerated CLI reference, environment
  variables, goldens, and Python CLI metadata, and
  `changes/unreleased/probe-hosts.md`.
- **Reason:** the [plan](plan.md), decisions A–I and D2, decided with the
  user on 2026-12-23; the user asked to start phase 1 on 2026-12-24.
- **Plan impact:** the option is `--probe-concurrency`, not the plan's
  `--concurrency`: a configurable option named `concurrency` shares its
  config key with the `[concurrency]` table, so the `config.toml` written
  by the first round broke the second. The pending limit is Slurm's
  `--deadline`, and a removed probe ends failed in state `DEADLINE` with no
  node. MCP and the Python client are left out of phase 1. Recorded under
  "As built: phase 1" in the plan, and the plan's garbled F sentence fixed.
- **Validation:** `scripts/check.sh` with 40-minute package timeouts
  (vet, typecheck, release notes, `go test ./...`, `go test -race ./...`)
  passed; Python client tests (91) passed. A manual round with fake Slurm
  commands skipped drained and down hosts, wrote `config.toml`, listed the
  skipped hosts in the run note, and a second round submitted every job
  again. On this machine's Slurm 19.05, `sinfo` was read and
  `sbatch --test-only` accepted the job options; no real job was
  submitted.
- **Remaining:** a real round on a Slurm partition (needs the rotari binary
  at a path the nodes run); phases 2 (PBS), 3 (config file, scheduler in
  `rotari web`, Web UI), and 4 (`host-report` marks scheduled probes);
  whether agents get a tool to start rounds.
