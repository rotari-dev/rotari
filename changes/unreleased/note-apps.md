---
kind: added
interfaces: [cli, web, python, mcp]
---
A note can hold an app, a program that serves pages over HTTP, in any language: `rotari notes add --app DIR -- COMMAND`. The Web UI shows its command, and runs it in the page when you press **Start app**, if `rotari web` has `--allow-exec` and no other user of the host could have written the note or the app. The Web UI cannot add an app or change its command. In Python, `add_note()` and `update_note()` take `app=` and `app_command=`; the `cli` MCP tools take `app` and `command`. `/api/notes` now refuses fields it does not know.
