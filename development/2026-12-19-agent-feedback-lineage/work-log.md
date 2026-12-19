# Work log

## 2026-12-19 16:24 +09:00 — `7cf0f0bc` Lineage and coordinator-loss reporting

- **Change:** Fixed RUN-46 so readers judge successful attempts that finished
  after a coordinator stopped only when no final result was recorded; added
  `lineage --latest RUN_ID`, interruption evidence in lineage, the
  `missing_written` recovery suggestion, and unknown-option suggestions.
  Updated contracts, CLI and Python references, the agent guide, recovery
  docs, conformance tests, generated CLI metadata, and release fragments.
- **Reason:** Repair false `missing_written` failures in E-669 and address
  the agent feedback items accepted by the plan.
- **Plan impact:** Implemented RUN-46 and feedback items 2, 4, and 5. Item 3
  is partial: lineage explains interruption and recovery, but adopting live
  scheduler jobs is deferred. Item 1, successful-job peak-memory warnings,
  is deferred for a separate design discussion.
- **Validation:** `scripts/check.sh` passed, including `go vet`, Web UI
  typecheck, release-note validation, all Go tests, and all race tests.
  Pre-commit passed. Generated CLI/API documentation checks, ruff, README
  sync check, and Python tests passed earlier in the work (`82 passed,
  5 skipped`). The added RUN-33 test inventory was verified with
  `go test ./conformance -run '^TestContractStatus$' -count=1`.
- **Remaining:** Decide on successful-job memory accounting in a separate
  thread. Adopting live jobs from an interrupted run remains out of scope.
  The existing `runwatch` race-test flake is documented in
  `development/ISSUES.md`; it reproduced in one standalone run but passed in
  the final full check.
