# Work log: continue interrupted runs of a cluster

## 2026-12-29 11:20:28 +09:00 — `705f77bd` Restore a run's saved environment when continuing it

- **Change:** `run` and `retry` take `--save-env` (config `save-env`, off by
  default), which writes the inherited environment's values to
  `saved_environment.json` in the run directory, readable only by its owner.
  `continue` from the CLI, Web UI, MCP, and Python restores them in the new
  supervisor and runs the scheduler's commands of its assessment in them. The
  file is removed when the run is finalized or unlocked, and the Web UI and
  exports refuse to serve it. ADOPT-6, `docs/RECOVERING.md`,
  `docs/OPERATIONS.md`, `docs/EXECUTORS.md`, `docs/SECURITY.md`, the generated
  references, and a release note fragment follow.
- **Reason:** an ssh command has another environment than the shell a run was
  started in, so `continue` refused such runs ([plan](plan.md), "The
  environment").
- **Plan impact:** `ROTARI_MASTERDIR`, `XDG_STATE_HOME`, `HOME`, and the login
  session's variables are not restored; the plan records why.
- **Validation:** every Go package's tests passed, run in parts, with
  `go vet`, the Web UI type check, the Python tests (142), the generators'
  checks, and pre-commit. `-race` ran on `cmd/rotari`, `internal/executor`,
  `internal/project`, `internal/projectrun`, `internal/supervisor`,
  `internal/webui`, and `conformance/04-coordination`, not on the other
  packages. The change moved onto a `main` with newer documentation during
  the runs; packages finished before that did not run again.
- **Remaining:** the pass on the cluster, the targets, the periodic task, and
  the page.
