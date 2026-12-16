---
kind: breaking
interfaces: [cli, web]
---
`rotari web` now has the Web terminal (`--allow-terminal`) and command
launching (`--allow-exec`) on by default, as it already requires sign-in.
It says so when it starts, and with a generated token, how to serve without
authentication. Turn either off with `--allow-terminal=false` or
`--allow-exec=false`, in the environment, or in any config;
`--allow-control=false` and `--static-dir` turn both off. Because the
terminal is now on, `host` and `auth-token` in a workspace, basedir, or
project config are ignored with a warning: set them on the command line, in
the environment, or in the global config. A detached server started by an
earlier version runs with different options; stop it with
`rotari web --shutdown` before starting a new one.
