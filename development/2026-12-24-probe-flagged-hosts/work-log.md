# Work log: probe a host with a possible node issue

## 2026-12-24 20:26 +09:00 — Prerequisites (3f2f8beb, b82cdd1c)

- **Change:** `probe-hosts --hosts` submits a node outside the default
  partition to the first partition that has it and is up (3f2f8beb, CLI-63).
  `host-report` counts attempts that recorded only a hostname on the Slurm node
  other attempts recorded it for (b82cdd1c, CLI-65). The third prerequisite,
  what a probe checked, is in the
  [probe verdicts work log](../2026-12-24-host-report-probe-verdicts/work-log.md).
- **Reason:** without them a printed probe command could be refused by
  `sbatch` or name no node.
- **Validation:** `sbatch --test-only` accepted `kg2103` with the partition
  found; the 90-day report went from 125 rows to 100 with no node split. The
  full suite, plain and `-race`, passed on bc44202b.

## 2026-12-24 — The command, the button, and its API

- **Change:** `probe:` beside a suggested host in `lineage` and a flagged one
  in `host-report`, `probe_target` in their JSON, `POST
  /api/probe-hosts/round`, and Probe now on the Host report and run pages.
  CLI-48, CLI-62, WEB-97, `docs/INSPECT.md`, `docs/WEB.md`, `docs/RUNNING.md`,
  the failures guide, and `changes/unreleased/probe-flagged-hosts.md`.
- **Reason:** phases 2 and 3 of the [plan](plan.md).
- **Plan impact:** decisions A–D as proposed. A job without its own working
  directory runs in its run's, which only the run's context records, so
  `runlineage.Run` now carries it; without that the usual job's probe checked
  no directory. Runs of the `probe-hosts` project are passed over when
  choosing whose needs to check.
- **Validation:** `TestFailuresByNodeSuggestExcludingANodeWhereJobsFailedQuickly`
  runs the printed command as printed; `TestWebProbesOneHost`,
  `TestProbeNowButton`, and `TestBuildChoosesTheRunAHostsProbeIsFor`. On the
  90-day report 84 of 100 hosts got a command; the other 16 have no recorded
  Slurm name.
- **Remaining:** one real probe from each interface, with the user's approval.

## 2026-12-24 — One real probe from each interface

- **Change:** none to the code.
- **Validation:** the `command` that `host-report --json` gave for `ks000`,
  run as printed, and Probe now on the Host report page, clicked in headless
  Chrome with `confirm` replaced by one that accepts, each submitted one Slurm
  job. Both ran on `ks000` and passed their GPU and directory checks, and the
  page's link opened the run. `ks000` was not flagged, since one failed job
  does not flag a host, so the `probe:` text line was not seen on Slurm.
- **Remaining:** nothing.

## 2026-12-24 — Failed checks asked again, and flags kept

- **Change:** `probe_target` adds what probes of the host found not met until
  one meets it (`require_cuda` and `require_free` are new in it), in
  `host-report`, `lineage`, their JSON, and Probe now. A passing probe no
  longer clears a flag by itself; `probe_passed_after_flag` tells it apart.
  CLI-48, CLI-62, WEB-97.
- **Reason:** the user asked for both: a probe of `kg2103` would have passed
  with its Lustre still broken, and a cause no probe checked must keep the flag.
- **Plan impact:** this settles for flags what
  `../2026-12-24-host-report-probe-verdicts/plan.md` says of a probe's success
  clearing one.
- **Validation:** `TestStillUnmet`,
  `TestBuildKeepsAFlagUntilAProbeMetWhatFailed`,
  `TestProbeClearsAFlagOnlyForWhatItChecked`, `TestProbeNowButton`, and
  `TestWebProbesOneHost`; the full suite, plain and `-race`.
- **Remaining:** nothing.
