# Work log: Clock-Independent Usage Flag-Pair Checks

The plan is [plan.md](plan.md).

## 2026-12-14 19:44:11 +09:00 - `c2bcd8f0`

- **Change:** The flag-pair harness validates successful Usage JSON's
  `computed_at` as RFC3339 and removes only that field before comparing
  reports. All other data, stderr, exit codes, non-Usage output, text
  output, and failed commands retain their existing comparisons.
- **Reason:** Otherwise identical reports can legitimately be computed on
  opposite sides of a clock-second boundary. This caused the earlier
  Scheduler CI failure without a scheduler-adapter defect.
- **Plan impact:** Completed the deterministic regression and narrowly scoped
  harness fix. Production Usage output and timestamp semantics are
  unchanged. Updated the flag-pair coverage documentation.
- **Validation:** The second-boundary regression failed before normalization
  and now passes. Changed totals still compare unequal; missing, malformed,
  null, and non-string computation times are rejected. All 45 Usage
  flag pairs passed in both orders. The inventory check and full normal/race
  conformance suites passed. Changed-file pre-commit passed, and
  `GOMAXPROCS=4 scripts/check.sh` exited zero with `==> all checks passed`.
- **Remaining:** No implementation work. The user's requested push and CI
  monitoring follow this completion record.
