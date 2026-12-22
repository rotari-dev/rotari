---
kind: added
interfaces: [cli, web, mcp]
---
Each attempt now records the git or jj revision it started from, read as it
is submitted, so code committed or edited while a run is going (by you or
by an earlier job) no longer reaches later jobs unrecorded. `show -j`
prints the attempt's own `Source:` and, when it differs, the revision the
run recorded; `show -j --json` and the Web run page's attempts give it as
`source`, and the Web job row flags an attempt that started from other
code. The run also warns, once per new revision, naming the job and
attempt, as in `job train attempt … started from git 2222… (clean), the
run recorded git 1111… (clean) in /home/me/project`.
