# Work log: Safe retries and experiment recovery

## 2026-12-21 07:21:23 +09:00 — `6c8a687a` Recover the selected result and replay a lost reply

- **Change:** `change -r` and `remove -r` rebuild origins from settled
  results. CLI and MCP previews identify the producing attempts and bind
  them to the revision. A command replacement mixed with edits needs `--`.
  Guarded async starts record the request and run ID across completion.
- **Reason:** E-671 and E-687 carried older failures despite the correct
  counts. An unquoted option could also replace a command. A lost start
  reply should not make the next chat guess whether to submit again.
- **Plan impact:** phases 1 and 2 and the request-replay part of phase 3.
  The operator verified the pre-cancellation successes and withdrew the
  lineage report; no change to `lineage --latest`.
- **Validation:** the pre-fix reproduction carried exit 137 instead of 0;
  replay initially failed on a stale revision. The new binary tests passed,
  as did `go test ./conformance/...`, `scripts/check.sh` (including race),
  pre-commit and the release note check. Rechecked the CLI/MCP replay,
  queue race, concurrent snapshot (plain, array and matrix), cancellation,
  listener restart, local takeover and unknown-execution tests after
  incorporating the independent supervisor reply fix. All passed.
- **Remaining:** the repository and available session history contain the
  E-735 report but not the two requests, revisions or scheduler IDs. Neither
  the named session directory nor the sibling experiment's session directory
  was available here. Do not classify it as a replay. A listener restart
  alone preserved the run locally; that does not reproduce the site's
  service manager stopping a process group.
