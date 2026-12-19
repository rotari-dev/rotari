---
kind: added
interfaces: [cli, python]
---
`rotari lineage --latest RUN_ID` follows the jobs of one run through the
project's later runs and shows each job's newest run, job ID there, and
status, so a record that keeps the ID of the run it started does not read a
job that a retry fixed as still failing. Jobs are followed through the
origins that retries, copies, and runs record, and otherwise by name, so a
job added again and run separately is followed too; the `MATCHED BY` column
and `matched_by` in `--json` say which applied.
