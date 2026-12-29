# Plan: Forward ports that the Web terminal shows

Created: 2026-12-29 (before implementation)
Status: Agreed with the user on 2026-12-29; nothing is implemented. To be planned after
[periodic work](../2026-12-29-periodic-tasks/plan.md) and
[continuation](../2026-12-29-remote-continue/plan.md).

## Request

As VS Code Remote SSH does: when a program run in the Web terminal prints an
address it listens on, such as `http://127.0.0.1:8000`, rotari notices it and
manages the port forward, so that it opens from the user's own machine
without a hand-written `ssh -L`.

## Decided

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

## The list of ports

The user finds three things unclear in VS Code: whether the application
behind a port still runs after a restart, whether the forward was made again,
and what happens when the port is taken. The list answers them:

```text
Ports
 8000  running      python -m http.server            [Open]
 6006  stopped      (last: tensorboard)              [Remove]
 8888  unavailable  another user is using this port  [Remove]
```

- **Running or not** is looked up on the host when the list is shown, never
  remembered. Opening a stopped port says that nothing runs on it.
- **Nothing is connected again after a restart.** Each request connects to
  the port anew, so a program that kept running opens at the same address.
- **A port that was opened once is remembered**, across restarts of `rotari
  web` too, until the user removes it. Otherwise one that stopped could not be
  told from one that was forgotten. Only the port and the program's name are
  kept.
- **A port taken by another user** is never relayed, and the list says so. One
  now taken by another program of the same user opens that program, which is
  why the list names it.
- **No port is opened on the user's machine**, so applications cannot collide
  there. Only the Web UI's own port can: when it is taken at start and another
  is used, the addresses change and the user's `ssh -L` must follow. `--port`
  fixes it.

An address of this host that a shell prints offers **Open** beside the
terminal, and a click on the address opens it through the relay.

## To check or settle while building

- `*.localhost` in Safari, and in Chrome and Firefox through `ssh -L`.
- How the relayed name gets its own sign-in without exposing the Web UI's.
- What an application that checks `Host` or `Origin` is sent.
- Finding a port's owner and program on macOS as well as Linux.
- Where the list goes in the terminal panel.

## Non-goals of the first version

- Programs on other hosts, such as a compute node.
- Use at an HTTPS address of the server's own, which needs a wildcard name.
- Anything but HTTP and WebSocket.

## Validation

- Unit and conformance: a port of the same user is relayed, WebSocket
  included; one of another user, one nothing listens on, and a request that is
  not signed in are refused, each with its reason; a program kept running
  opens again after the server restarts, and the list still has a stopped one.
- A relayed page cannot read or call the rotari API.
- By hand, over `ssh -L`: TensorBoard, Jupyter Lab, and Gradio.
