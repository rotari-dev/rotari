# Plan: Slurm test images built from source

Created: 2026-12-23 (before implementation)
Status: Done 2026-12-24 (phases 1–5; see [work-log.md](work-log.md)). The
[PBS test image plan](../2026-12-24-pbs-test-image/plan.md) later made
`image.sh` and the publishing workflow serve any scheduler
(`scripts/scheduler-image.sh`, `scheduler-images.yml`).

## Purpose

CI tests rotari against one real Slurm, `giovtorres/docker-centos7-slurm:latest`,
in `scripts/scheduler-integration.sh` and in the Slurm example job of
`.github/workflows/examples.yml`. The tag is not pinned, neither job records
the Slurm version, and the only other real-Slurm checks were made by hand on
one cluster with Slurm 19.05.5 (see the `ISSUES.md` item "Which Slurm
versions rotari works with is neither tested nor stated"). The executor
parses text whose form a Slurm release can change (`sacct --parsable2`
states and `ExitCode`, `squeue --format=%T|%r`, the message for a job
`squeue` no longer holds, `sbatch --parsable`).

This plan replaces the third-party image with images rotari builds itself
from Slurm's source, one per chosen version, so CI says which versions pass.

## Scope

- `scripts/slurm/`: a `Dockerfile` taking `SLURM_TAG` (a tag of
  `github.com/SchedMD/slurm`, such as `slurm-19-05-5-1`) and `BASE` (the base
  OS image), the Slurm configuration, and `start-slurm.sh`, laid out like
  `scripts/lsf/`.
- `scripts/scheduler-integration.sh`: build that image for `slurm` instead of
  pulling `giovtorres/...:latest`, and print the Slurm version before the
  tests.
- `.github/workflows/scheduler-integration.yml`: a job per Slurm version.
- `.github/workflows/examples.yml`: the Slurm example uses the same image.
- `development/ISSUES.md`: move the item to Resolved once CI runs the
  versions; user documentation then states the tested versions (D4).

## Non-goals

- PBS. It gets its own plan after this one (one plan per feature).
- Slurm's REST API, `--json` output, or any change to the Slurm executor.
- cgroup enforcement, GPUs (GRES), multiple nodes, or federation in the
  image: the container tests do not use them.

## What the image must provide

From `scripts/scheduler-integration.sh`, `cmd/rotari/scheduler_container*_test.go`,
and `examples.yml`:

- Hostname `slurmctl`; the host's state directory mounted at `/state`, with
  rotari at `/state/bin/rotari`.
- `docker exec --user root ... sh -lc` finds `sbatch`, `squeue`, `sacct`,
  `scancel`, and `scontrol` on the login PATH (install with `--prefix=/usr`).
- `sbatch --parsable`, `--hold`, `--array`, `--wrap`; `scancel`;
  `scontrol suspend|resume` as root.
- `sacct --allocations` answers, so slurmdbd and MariaDB run in the
  container and the cluster is registered.
- A user `slurm` with home `/home/slurm` (the example job runs as it).
- Readiness the script can test: the node is `idle` in `sinfo` and the
  cluster appears in `sacctmgr show cluster`.

## Decisions

- **D1 Versions.** Decided 2026-12-24 (user): `slurm-19-05-5-1` (the cluster this project is
  used on) and the newest release of the newest series, currently
  `slurm-26-11`'s latest tag, chosen when implementing. More series can be
  added to the matrix later.
- **D2 Base OS.** Decided 2026-12-24 (user): `rockylinux/rockylinux:8` for 19.05 (its gcc 8 still defaults to
  `-fcommon`, which 19.05 needs); `rockylinux/rockylinux:9` for current Slurm. `BASE` is
  a build argument, set per matrix entry.
- **D3 Build caching.** Decided 2026-12-23 (user): start by building in
  the test job with `docker/build-push-action` and the GitHub Actions cache
  (`type=gha,mode=max`, one scope per version), so no registry permission is
  needed. The cache is evicted after 7 days unused or past the repository's
  10 GB, and a rebuild then installs the base packages current at that
  time, so the image can change under an unchanged Dockerfile. Building once
  into GHCR and pinning the test to the digest removes that; revisit after
  phase 2. Revisited in phase 5 (2026-12-24): the images are published to
  GHCR and the tests pull them by digest (D6–D9).
- **D4 Stating versions.** Decided 2026-12-24 (user): `docs/EXECUTORS.md` lists the Slurm
  versions CI tests; versions outside the list are untested, not refused.
  No contract change.
- **D5 Validation route.** Docker cannot be used on the development
  machine (the user is not in the `docker` group and has no subordinate IDs
  for rootless containers), so a branch is pushed and the push-triggered
  workflows build and test the images. Used from 2026-12-23, with the
  user's approval of each push.

- **D6 Source of versions.** `scripts/slurm/versions` lists, per tested
  version, its label (`26.11`), SchedMD tag, base image, and published
  image pinned by digest (`-` until published). The test workflows name
  only labels; a test checks the Scheduler integration matrix lists the
  same labels as the file. The Dockerfile's defaults go: the file passes
  both build arguments.
- **D7 Getting an image.** `scripts/slurm/image.sh [LABEL]` prints the image
  for a label (the first entry by default): it pulls the pinned image, or,
  for an entry not yet published, builds it locally. The scheduler
  integration script and the Slurm example job use it; the test jobs no
  longer build.
- **D8 Publishing.** `.github/workflows/slurm-image.yml` builds every entry
  and pushes `ghcr.io/rotari-dev/rotari-slurm-test:LABEL-COMMIT` (no
  moving tag), with the GitHub Actions layer cache. It runs on pushes that
  change the Dockerfile, the configuration, `start-slurm.sh`, or itself,
  and by hand (`workflow_dispatch`, for a new version); a change to
  `versions` alone does not run it, so pinning a digest does not publish
  again. Each job uploads its `versions` line with the digest as an
  artifact, from which the pin is updated in a separate commit.
- **D9 Visibility.** The package must be public, as `ghcr.io/rotari-dev/rotari`
  is, so tests, forks, and local runs pull without signing in. A new
  package may start private; then the user makes it public once in its
  settings, since that cannot be done through the API.

## Phases

1. Image for current Slurm only; `scheduler-integration.sh` builds it and
   prints the version. All `TestSchedulerContainer*` tests pass in CI as
   they do with the old image. Done 2026-12-23 with Slurm 26.11.1.
2. Add 19.05.5 to the matrix. Fix build or configuration differences in the
   image only; a difference in rotari's parsing becomes an `ISSUES.md` item
   or a bug fix of its own. Done 2026-12-24; rotari needed no change.
3. Switch the Slurm example in `examples.yml` to the same image. The promo
   video pipeline (`scripts/promo-video/setup.sh`) keeps `giovtorres/...`:
   it unpacks the image with singularity on a machine without Docker, and
   the `scripts/slurm` image is not published anywhere it could pull from.
   Publishing it (D3's GHCR revisit) would let it switch. Done 2026-12-24.
4. State tested versions in the documentation (D4) and resolve the
   `ISSUES.md` item. Done 2026-12-24.
5. Publish the images to GHCR and pin the tests to digests (D3's revisit,
   D6–D9). The promo video pipeline stays on `giovtorres/...`: its
   `slurm-up.sh` and setgroups shim are built around that CentOS 7 image run
   unprivileged under singularity, so switching it is a plan of its own. Done 2026-12-24.

## Validation

- Each phase: the Scheduler integration workflow passes for every Slurm
  version in the matrix, and its log shows the version printed.
- Phase 3: the Examples workflow passes.
- No Go code changes are expected; if one is needed, it gets its own test
  and the usual checks.
