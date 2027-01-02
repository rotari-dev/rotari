---
kind: added
interfaces: [web]
---
Click a commit ID on a project or run page to see what the commit changed: its description and the diff of each file. It is read from the repository on the server's host, so it also works for commits you never pushed, and for a jj change it shows the version that ran even if you rewrote it since. Everyone who can open the live page can read these diffs; a static export has none.
