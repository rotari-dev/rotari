---
kind: changed
interfaces: [cli, web]
---
When jobs fail because a `--require-written` output is missing, their
failure group in `lineage`, `show`, and the Web now suggests a fix: correct
the command or pattern if the job should write the output, and otherwise
change the declaration with `rotari change` (`--require-written` or
`--clear-require-written`, with `--expect-written` to keep a warning)
before `rotari retry`, since a retry alone checks the same declaration.
