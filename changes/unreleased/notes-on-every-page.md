---
kind: breaking
interfaces: [cli, web, python, mcp]
---
Notes can be on every page of the Web UI, not only on a run or job attempt, with a title, and can be updated, appended to, and removed; what a note said before stays readable. The new **Notes** button on each page opens them. `rotari note RUN_ID TEXT` is now `rotari notes add --page RUN_ID TEXT` (`--page` also takes an attempt ID or a page such as `project/NAME`), beside `notes list`, `show`, `update`, `append`, and `remove`. In Python, `run.note()` and `client.note()` are now `add_note()`; the MCP tools `note` and `rotari_note` are now `notes_add` and `rotari_notes_add`, with `_list`, `_update`, `_append`, and `_remove`. In `--json` output and the Web API, a note's `at` is now `created_at`, beside `updated_at`, `id`, and `revision`. Notes written before are kept.
