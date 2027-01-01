# Repository scripts

These scripts support development, testing, documentation, and releases. They
are not part of the `rotari` command-line interface. Runnable samples are in
[examples](../examples/README.md).

## Documentation and generated assets

- `generate-demos.sh`: record the terminal demo GIFs.
- `promo-video/`: capture and render the promo videos (a vertical short and
  landscape videos for documentation pages) from real runs of rotari, its Web
  UI, and a namespaced Slurm cluster; see its README.
- `generate-static-web.sh`: build the static web demo: runs that cover the
  Web UI's states (an active run with waiting jobs, an interrupted run, smoke
  runs, missing expected writes, failures, a sweep, artifacts, runs over the
  commits of a small git repository), scheduled
  tasks of each kind, whose first rounds it runs, and stickies,
  in a master directory of its own, exported with the hidden
  `rotari web --static-demo`, which also records the live server's answers
  for Home, Usage, Scheduled, duration estimates, stickies, and the inbox, and, with
  `--static-demo-searches`, the script's example History searches, and, with
  `--static-demo-apps`, a recorded TensorBoard, and, with
  `--static-demo-terminal`, two shells for the terminal panel, which run the
  script's commands as the demo is exported, and copies of the files below their
  directories for its Explorer. Needs a Python with the
  `tensorboard` package (`TENSORBOARD_PYTHON`, by default `python3`). Every
  page of the demo opens with a "Static demo" banner.
- `screenshot-web.sh`: screenshot every page of the static web demo at desktop
  and phone widths in light and dark, for reviewing Web UI changes; needs
  Chrome or Chromium and Node 22 (`screenshot-web.mjs` drives the browser).
- `web-structure.sh`: record every Web UI page's title, toolbars, headings, and
  tables, static and live, for one state directory; diff the output of two
  builds to see what a Web UI change did to the pages. `DEMO_WORK_DIR=DIR
  generate-static-web.sh DIR/static` keeps a demo state in `DIR/state` for it.
  `web-browser.mjs` is the headless Chrome helper both scripts share.
- `demo_tensorboard.py`: write the static web demo's TensorBoard logs, and
  record TensorBoard's page and answers on them, so it works without a server.
- `demo_artifacts.py`: write the static web demo's sample artifact files
  (images, audio, video, tables, text, NumPy arrays) with the standard
  library; the demo's video clip is `templates/demo/clip.mp4`.
- `generate_go_docs.py`: generate the Go API HTML reference.
- `generate_cli_reference.py`: generate the CLI and environment reference from
  the CLI schema.
- `generate_python_api_docs.py`: generate Python client option documentation
  for all public methods from the CLI schema.
- `generate_python_cli.py`: generate the Python CLI wrapper from the CLI schema.
- `generate_pypi_index.py`: generate the static package index used by GitHub Pages.
- `mkdocs_llms.py`: generate `llms.txt` and `llms-full.txt` from rendered pages during
  the MkDocs build.
- `sync_readme.py`: synchronize `docs/GETTING_STARTED.md` into the GitHub README.

## Testing

- `flake-repeat.sh PACKAGE TEST_REGEX`: run one Go test many times under CPU
  contention to reproduce an intermittent failure. The test, its child
  processes, and busy loops share a few CPUs (`--cpus`, default `0-3`) at
  nice 19, so other users of a shared machine are not slowed; failing
  output is kept. See `--help`.
- `merge_coverprofiles.py -o OUT PROFILE...`: merge Go coverage profiles.
  CI uses it to count the statements the conformance tests' rotari binary ran
  along with those of in-process tests: with `ROTARI_CONFORMANCE_COVERDIR`
  set to an existing absolute directory, the conformance harness builds that
  binary with `-cover` and passes it a subdirectory per test process as
  `GOCOVERDIR`; `go tool covdata textfmt -i=SUBDIR,... -o binary-coverage.out`
  turns the counters into a profile to merge with the one `go test
  -coverprofile` writes. A process
  killed rather than exiting leaves no counters. Its tests are
  `python3 -m unittest discover -s scripts -p test_merge_coverprofiles.py`.

Run `python3 scripts/sync_readme.py --check` to verify that the README is in
sync with the Getting Started guide.

## Updating documentation

Use the source documents as the editing locations:

- User onboarding: `docs/GETTING_STARTED.md`
- CLI and environment reference: CLI schema in `cmd/rotari/cli_spec.go` and
  `cmd/rotari/environment.go`, generated into `docs/CLI_REFERENCE.md` and
  `docs/ENVIRONMENT_VARIABLES.md`
- Python client usage: `docs/PYTHON_CLIENT.md`
- Go and Python API output: the existing generators and CLI schema

After changing CLI or environment metadata, regenerate the checked-in views:

```sh
tmpdir=$(mktemp -d)
go run ./cmd/rotari schema --json > "$tmpdir/schema.json"
python3 scripts/generate_python_cli.py \
  --input "$tmpdir/schema.json" \
  --output python/rotari/generated_cli.py
PYTHONPATH=python python3 scripts/generate_cli_reference.py
PYTHONPATH=python python3 scripts/generate_python_api_docs.py
python3 scripts/sync_readme.py
```

For documentation-only edits, run the relevant generator after editing the
source document. Before committing, run the complete local validation:

```sh
PYTHONPATH=python python3 scripts/generate_cli_reference.py --check
PYTHONPATH=python python3 scripts/generate_python_api_docs.py --check
python3 scripts/sync_readme.py --check
PYTHONPATH=python python3 -m mkdocs build --strict --site-dir "$TMPDIR/mkdocs-site"
test -s "$TMPDIR/mkdocs-site/llms.txt"
test -s "$TMPDIR/mkdocs-site/llms-full.txt"
```

CI runs these synchronization checks and the strict MkDocs build for pull
requests and pushes to `main`.

## Checks and integration

- `check.sh`: run the repository's full validation checks.
- `scheduler-integration.sh`: start a Slurm, PBS, SGE, or LSF container and
  run the scheduler container tests against it. It downloads a pinned Python
  for the Python client's test, as the images' own is too old; where that
  download fails, pass the file as `SCHEDULER_PYTHON_ARCHIVE`. The scheduler
  integration workflow runs it with `SCHEDULER_TEST_RUNNER=gotestsum`. LSF
  Community Edition must be downloaded from IBM first and passed with
  `lsf --accept-license PACKAGE`; the image built from `lsf/` contains no LSF
  software and installs it when the container starts.
- `loadtest.sh`: run the web/API load test.
- `loadtest-job.sh`: submit a load-test job.
- `measure-state-reads.sh`: build a fixture of finished runs under `$TMPDIR`
  and report, per read command, its wall time and the opens, directory
  listings, and stats it makes; needs `strace`. Run it with `$TMPDIR` on NFS
  to see what a shared file system costs. `TestReadCountsStayBounded` in
  `conformance/` guards the same counts per file.

## Other tooling

- `generate-dep-graph.sh`: generate the Go package dependency graph.
- `install.sh`: install a released `rotari` binary.
- `templates/`: templates used by the documentation generators.

Dependency graph generation requires Graphviz (`dot`). If no `goda` binary is
available, the script installs `goda v0.7.1`, which supports the project's Go
1.23 minimum without downloading a newer Go toolchain. Keep that compatibility
when updating the pinned version. Set `GODA_BINARY` to reuse a specific binary.

Run `python3 -m unittest discover -s scripts -p test_generate_dep_graph.py -v`
to check the dependency graph bootstrap without downloading tools.
