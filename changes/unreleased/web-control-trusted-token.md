---
kind: fixed
interfaces: [cli, web]
---
`rotari web` with job control, the default, now reads `host` and `auth-token` only from the command line, the environment, the global config, or `--config FILE`, as it already did with the terminal or launchers on. A workspace, basedir, or project config can no longer choose the token or address of a server that controls jobs; its value is ignored with a warning, and a token is generated when none is set. Only a read-only server (`--allow-control=false`) still reads them from every config.
