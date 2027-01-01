---
kind: added
interfaces: [cli, web, python, mcp]
---
A note can hold a document: `rotari notes add --from PATH` copies in a Markdown or HTML page, a PDF, an image, a table, or a directory of pages that link to each other, such as the output of MkDocs, Sphinx, or nbconvert. The Web UI opens it from the page the note is on, and each revision keeps its own copy. HTML runs its scripts apart from rotari and loads nothing from the network; `add` warns of what will not show. `--url` links a note to a page elsewhere. In Python, `add_note()` and `update_note()` take `document=` and `url=`; the MCP tools take `from` or `files`, and `url`.
