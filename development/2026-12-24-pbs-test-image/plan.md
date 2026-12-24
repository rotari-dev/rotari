# Plan: PBS test image built from source

Created: 2026-12-24 (before implementation)
Status: Done 2026-12-24 (phases 1–4; see [work-log.md](work-log.md)). P1–P5
approved by the user on 2026-12-24.

## Purpose

The scheduler integration test runs PBS in `naoso5/test-openpbs:latest`, a
third-party image whose tag is not pinned and whose OpenPBS version nothing
records; no document names a PBS version rotari is tested against. The
[Slurm test image plan](../2026-12-23-slurm-test-image/plan.md) fixed the same
problem for Slurm: images built from source, published to GHCR, pinned by
digest, and the tested versions stated. This plan does the same for PBS,
sharing that plan's tooling rather than copying it.

## Scope

- `scripts/pbs/`: a `Dockerfile` building OpenPBS from a tag of
  `github.com/openpbs/openpbs` on a given base image, and a start script that
  runs PostgreSQL (PBS's data store) and the PBS server, scheduler, comm, and
  MoM in one container.
- The Slurm tooling made scheduler-neutral: one `versions` file per scheduler
  (`scripts/slurm/versions`, `scripts/pbs/versions`), one script that pulls or
  builds an image for a scheduler and label, and one publishing workflow for
  both.
- `scripts/scheduler-integration.sh`: the `pbs` case uses that script, drops
  its container health special case, and prints the PBS version.
- `docs/EXECUTORS.md`: the OpenPBS version tested.

## Non-goals

- PBS Professional (Altair's commercial product): no source or image is
  available. Compatibility with it stays untested.
- Older OpenPBS releases; SGE and LSF images; any change to the PBS executor.

## What the image must provide

From `scripts/scheduler-integration.sh`, `cmd/rotari/scheduler_container*_test.go`,
and `internal/executor/pbs.go`:

- A user `testuser` that submits (PBS refuses root's jobs by default), and
  root for `qmgr`.
- `qsub` (with `-h`, `-J` arrays, `-j oe`), `qstat -f`, `qstat -xf`, `qdel`,
  and `qsig -s` on the login PATH of `sh -lc`; `PBS_ARRAY_INDEX` set in array
  tasks.
- The server's defaults kept: `TestSchedulerContainerJobDeletedInQueueFails`
  turns `job_history_enable` on and unsets it afterwards itself.
- The host's state directory at `/state`, writable by `testuser`.
- A readiness check the script can run: the server answers `qstat -Bf` and the
  node is `free` in `pbsnodes -a`.

## Decisions

- **P1 Version.** `v23.06.06`, the newest OpenPBS tag; there are none after
  it. The user has no PBS cluster whose version should also be tested.
- **P2 Shared tooling.** `scripts/slurm/image.sh` becomes
  `scripts/scheduler-image.sh SCHEDULER [LABEL]`, reading
  `scripts/SCHEDULER/versions` (same four columns) and naming the image
  `ghcr.io/rotari-dev/rotari-SCHEDULER-test`. `.github/workflows/slurm-image.yml`
  becomes `scheduler-images.yml`, building every entry of both files. PBS has
  one entry, so the Scheduler integration matrix gets no PBS axis; the
  label test stays Slurm's.
- **P3 Base OS.** `rockylinux/rockylinux:8` first; switch only if 23.06 does
  not build or run there. Recorded in `scripts/pbs/versions`.
- **P4 Host name.** The start script writes `/etc/pbs.conf` and the node from
  the container's host name at startup, not at build time, whose host name
  differs.
- **P5 Validation.** As in the Slurm plan: Docker is not usable on the
  development machine, so a pushed branch's workflows build and test, with
  the user's approval of each push.

## Phases

1. Make the Slurm tooling scheduler-neutral (P2) with no change in what the
   Slurm jobs run: same images, same digests.
2. Add the PBS image, unpublished (`-` in `scripts/pbs/versions`, so the
   scheduler integration script builds it), and switch the `pbs` job to it.
   All `TestSchedulerContainer*` tests pass as with the old image.
3. Publish it and pin its digest.
4. State the tested OpenPBS version in `docs/EXECUTORS.md`.

## Validation

- Phase 1: Scheduler integration and Example integration pass, the Slurm jobs
  logging the same digests as before; the publishing workflow publishes both
  Slurm entries.
- Phases 2–3: the `pbs` job passes, printing the OpenPBS version, first with
  the image built in the job, then with the pinned image.
- `go test ./scripts/...` passes locally before each push.
