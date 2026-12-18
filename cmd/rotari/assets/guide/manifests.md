# rotari guide manifests: editing many jobs at once

Read this when you need to change many jobs of a run at once, or to keep an
experiment's job list as a file.

Export a run as a manifest, edit it, preview the import, then import and run
it. Use the run ID retained from JSON (or find older runs with
`rotari status --json`), not a `Run:` line from `wait`:

```sh
rotari export -r RUN_ID > experiment.yaml
rotari import --dry-run experiment.yaml
rotari import experiment.yaml
rotari run --async --json
```

In a workspace, `import` uses its project; elsewhere, name the project after
the file. `import --dry-run` previews which jobs the manifest executes,
reuses, or accepts without writing the queue. `import FILE NAME` creates a
missing project and warns when a config names a different one. `import`
also takes `--if-revision REVISION` from the preview, so it applies only if
nothing changed the project since.

To rerun only a run's failed and unfinished jobs, `retry` is shorter; read
`rotari guide failures`. To change one executor option of many jobs, such
as `--mem`, `change --set-executor-option` with `--stage` or `--all` is
shorter too.
