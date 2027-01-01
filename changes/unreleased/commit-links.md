---
kind: added
interfaces: [web]
---
Commit IDs on project and run pages link to the commit on GitHub or GitLab, when the repository's remote has it as of the last fetch or push. For a host other than `github.com` and `gitlab.com`, **Source history** asks once which of the two it is, or whether to leave its commits without links; the answer stays in your browser, and **Settings** changes it. A jj commit that was rewritten before it was pushed links to the pushed version of its change, and says so.
