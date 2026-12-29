# Plan: Forward ports that the Web terminal shows

Created: 2026-12-29 (before implementation)
Status: Under discussion; nothing is decided or implemented. To be planned after
[periodic work](../2026-12-29-periodic-tasks/plan.md) and
[continuation](../2026-12-29-remote-continue/plan.md).

## Request

As VS Code Remote SSH does: when a program run in the Web terminal prints an
address it listens on, such as `http://127.0.0.1:8000`, rotari notices it and
manages the port forward, so that it opens from the user's own machine
without a hand-written `ssh -L`.

## Proposed, not yet agreed

- **The rotari Web server relays**, not ssh. A port 8000 opens at
  `http://p8000.localhost:8787/`, through the connection that already carries
  the Web UI, so nothing is added on the user's machine. Chrome and Firefox
  resolve `*.localhost` to the machine they run on; Safari is to be checked.
- **A name, not a path** such as `/_launch/ID/`: a program the user started
  does not know it is served under a path, and one on the Web UI's own origin
  could call the rotari API as the signed-in user.
- **Only ports that a process of the same user listens on**, checked on the
  host. Terminal output is not trusted text, so a printed address alone
  relays nothing. The process need not descend from a shell of this server: a
  program kept running apart from the terminal (`nohup`, tmux, a local rotari
  job) must open again after `rotari web` restarts.
- **Only the signed-in user** opens a relayed port.
- **First version: programs on the Web server's own host.** One on a compute
  node (`http://gpu01:8888`) needs another way to tell that the port is the
  user's, and may follow.

What it does not do, unlike a port opened on the user's machine as VS Code
does: carry anything but HTTP and WebSocket, or serve an application that has
`localhost:8000` fixed in it, such as a page calling an API on another port.
The relay ends with `rotari web`. A program still tied to one of its shells
ends too; any other keeps running and opens again once the server is back.

## To decide

- Whether the above is what the user wants.
- Whether a port is only offered when seen, or listed somewhere as well.
- Use behind an HTTPS address of its own, which needs a wildcard name.
