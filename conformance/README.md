# Conformance tests

The tests in this directory exercise the built `rotari` binary and Web API from
outside the implementation packages. Contract coverage is checked by
`TestContractStatus` in `contracts_test.go`.

Maintainer notes on test strategy and coverage are indexed in
[docs/internal](../docs/internal/README.md). Package-specific run instructions
remain beside their tests.

## Where a test belongs

| What the test checks | Where it goes |
| --- | --- |
| Behavior rotari promises, visible through the binary or Web API | Here, in the directory of its contract page, with `covers(t, "ID")` |
| CLI code that is not a promise by itself, or a condition that is hard to cause from outside: flag helpers, agreement between internal lists, injected failures | `cmd/rotari/*_test.go`, calling the functions in process |
| Logic owned by an `internal/` package | Beside that package |

When a behavior fits both of the first two rows, put the promise here and keep
in `cmd/rotari` only the cases this suite does not reach. Do not repeat the
same cases in both.

## Imports

The root `conformance` package imports only the standard library and
`conformance/support`; `internal/archtest` enforces this. The harness and the
tests in the subdirectories may also import other modules, such as a WebSocket
client, and `internal/` packages, to prepare or read state files or to reuse a
small helper. Run the behavior under test through the binary or Web API, not
by calling the implementation. Moving an `internal/` package can require
updating those imports, but should not change what a test expects.

## Golden outputs

`golden_test.go` compares stable representative CLI output with the files in
`testdata/golden/`:

- `help.txt` covers `rotari --help`.
- `schema.json` covers the command and flag metadata from `rotari schema --json`.
- `show.json` covers the deterministic queue projection from `rotari show --queue --json`.

Run the tests normally to detect an intentional or accidental output change:

```sh
go test ./conformance -run TestGoldenOutputs
```

When a deliberate CLI metadata or output change is made, regenerate the files,
inspect the diff, and commit the updated golden files with the implementation:

```sh
go test ./conformance -run TestGoldenOutputs -update
```

The schema golden keeps command and flag names, short names, value names, and
fixed value choices. Descriptions and other derived metadata are covered by
help output or focused tests rather than duplicated in the schema snapshot.
Dynamic paths, IDs, and timestamps in JSON output are normalized before
comparison.

## Evidence from a failing test

When a test that uses `support.NewEnv` (or `newEnv` in this directory)
fails, its state directory is moved to
`$TMPDIR/rotari-conformance-failed/TEST-NNNN/state`, and
`commands.log` beside it lists every rotari command the test ran: when it
started, where, its exit code, and the full output of the commands run to
completion. The failure output names the directory. A passing test keeps
nothing, and nothing removes these directories, so delete them when done.

To reproduce an intermittent failure, run the test many times under CPU
contention with [scripts/flake-repeat.sh](../scripts/flake-repeat.sh), which
keeps the `TMPDIR` of each failing process.

## Statement coverage of the binary

`go test -coverprofile` counts only the statements that run inside a test
process, not those of the `rotari` binary these tests run. Set
`ROTARI_CONFORMANCE_COVERDIR` to an existing absolute directory and the
harness builds the binary with `-cover` over `cmd/...` and `internal/...` and
gives it a subdirectory per test process as `GOCOVERDIR`. CI turns the
counters into a profile and merges it with the in-process one; see
`merge_coverprofiles.py` in [scripts](../scripts/README.md). A command that
starts the binary outside the harness's environment must add
`support.CoverageVars(t)`, or the instrumented binary warns on stderr. A
process killed rather than exiting writes no counters. Go's runtime rewrites
the binary's meta-data file on every run and concurrent runs can collide
doing so; results drop that one stderr line through
`support.WithoutCoverageNoise`, and a helper that captures stderr itself
should do the same.
