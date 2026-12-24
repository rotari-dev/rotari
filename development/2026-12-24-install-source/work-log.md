# Work log: say how rotari was installed

## Install source and go install version — `96667794` (2026-12-24 17:16:31 +09:00)

- **Change:** `rotari version` prints `Installed from:` (`cmd/rotari/version.go`);
  the release workflow, now building the wheel's binary separately, and the
  Dockerfile stamp `main.installSource`. A `go install MODULE@VERSION` build takes
  its module version. Contract CLI-66 and its conformance test; CLI reference, FAQ
  (how to update each install), Getting Started; two release note fragments.
- **Reason:** The plan: the way to update rotari depends on how it was installed.
- **Plan impact:** Everything in this repository is done.
- **Validation:** `go vet`, the Web UI type check, fragments, `go test` and
  `go test -race` over all packages, and the Python tests pass. A real
  `go install` at a made-up v0.1.99 through a local module proxy printed that version
  and `go install`; builds with the workflow's release and pip flags printed theirs.
  The release workflow and the image build were not run.
- **Remaining:** None. The Homebrew formula was changed as planned in
  rotari-dev/homebrew-tap `1eeb694`; it was not built with `brew`.
