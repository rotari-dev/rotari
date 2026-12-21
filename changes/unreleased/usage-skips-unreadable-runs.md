---
kind: fixed
interfaces: [cli, web, mcp]
---
One run that cannot be read, such as one written by an unreleased build, no longer fails `rotari usage`, the Web **Usage** page, or duration estimates for every other run. It is left out and named, with its state directory and the reason, in a warning and in the JSON's `unreadable_runs`; `rotari run --dry-run` and a project's queue estimates say so too. Asking for that run alone with `--run-id` still fails with the reason.
