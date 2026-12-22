# Work log: Read Web tokens and exposure only from configs no one else can write

## 2026-12-22 09:32:28 +09:00 — pnmzqqlu "Move the StrictModes file check into internal/trustedfile"

### Change

Moved `launcher.OpenTrustedFile` and `trustedDirectory` into the new package
`internal/trustedfile` as `Open` and `Directory`, and exported `Resolve` for
`launcher.SaveConfig`, which used the unexported resolver. The launcher, its
runtime directory, and the Web UI's launcher view call the new package. The
tests moved with it; the launcher keeps its test helpers
(`trusted_helpers_test.go`). The boundary test, `contracts/00-overview.md`,
and `docs/ARCHITECTURE.md` list the new package; the launcher may import it.

### Reason

The plan's approach: config loading needs the same check, and it is not
launcher-specific. `internal/state` would have pulled filesystem-trust rules
into the state package, so a small package that imports no rotari package
was used.

### Plan impact

None; behavior unchanged.

### Validation

- `go test ./internal/trustedfile ./internal/launcher ./internal/archtest`: ok
  (trustedfile tests ran, not skipped).
- `go test ./internal/webui -run Launcher`: ok.

### Remaining

None.

## 2026-12-22 09:42:09 +09:00 — rrmwpqsm "Read a control server's host and token only from trusted configs"

### Change

Decision 1. `parseWebFlags` reads `host` and `auth-token` the trusted way on
every live server that accepts job control (`webAcceptsControl`: control on
and no `--static-dir`, or exec/terminal on), not only with exec or the
terminal. The warning now says "with job control on". A read-only server
(`--allow-control=false`) and `--static-dir` read every config as before; a
token is still generated when none is set. WEB-36/WEB-85, README row,
docs/WEB.md, CONFIGURATION.md, SECURITY.md, `--host`/`--auth-token` help (CLI
reference and Python CLI regenerated), fragment
`web-control-trusted-token.md`, ISSUES item resolved.

### Reason

A control server always requires a token, so a config someone else can
write could choose it when the terminal and launchers were both off.

### Plan impact

The static-dir question: `--static-dir` serves nothing, so it is not covered.
`rotari tableview` serves no control and is unchanged.

### Validation

- Regression first: new unit case "with only job control on, a local host and
  token are ignored" failed with `parseWebFlags([--allow-terminal=false
  --allow-exec=false]) = {... host:0.0.0.0 ... authToken:workspace-secret
  ...}, 0; stderr ""`; new conformance subtest "with only job control, a
  basedir config cannot choose the host or token" failed with `listening at
  http://127.0.0.2:..., want 127.0.0.1` and `GET /api/projects with the
  basedir's token: status 200, want 401`. Both pass after the fix.
- Two tests that described the old behavior now use `--allow-control=false`.
- `go test ./cmd/rotari`: ok. `go test ./conformance/...`: all ok.
  `go test ./conformance -run TestContract`: ok.
  `python3 scripts/release_notes.py check`: ok.
  `generate_cli_reference.py --check`: ok.

### Remaining

None.

## 2026-12-22 10:03:06 +09:00 — xknmutyz "Trust the global and --config files only when no other user can change them"

### Change

Decision 2. `config.LoadScope` records `Loaded.Private` / `NotPrivate` from
`config.CheckPrivate` (`trustedfile.Open`) before reading a file; `--config
FILE` does the same in `cmd/rotari/config.go`. `trustedConfigLayer` requires
a trusted scope and a private file; `configSetting` carries both, and the
warning for a global or `--config` file adds "which another user could
change (REASON; run: chmod go-w DIR)". The file's other options still apply,
and a `false` for allow-exec/allow-terminal still narrows. Decision 3 kept:
project, workspace, and basedir configs stay untrusted. Contracts, docs,
option help, fragment `web-config-trust-permissions.md`, ISSUES Resolved
entry.

### Reason

The user's finding: the global config was trusted by location alone.

### Plan impact

None. No existing fixture needed a permission change: test helpers write
0644 files in 0755 directories under a private `t.TempDir()`, which passes.
The unit helper `configLayer` marks its synthetic files private.

### Validation

- Regression first: `TestWebTrustsOnlyConfigsNoOtherUserCanChange` (global
  config and `--config FILE` in a 0775 directory) failed with `GET
  /api/projects with the shared token: status 200, want 401` and no warning;
  passes after the fix, as does its private-config case.
- New `TestLoadScopeRecordsWhetherAFileIsPrivate` and two new cases of
  `TestWebTrustedOptionsComeOnlyFromTrustedConfigs`: pass.
- `go test ./cmd/... ./internal/...`: all ok. `go test ./conformance/...`:
  all ok. `go test ./conformance -run TestContract`: ok. Release notes and
  CLI reference checks: ok.
- `scripts/check.sh` not run (left to the coordinator).

### Remaining

A "trust this file" registry for per-project configs, as the plan says.
