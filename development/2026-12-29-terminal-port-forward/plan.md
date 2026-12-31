# Plan: Forward ports that the Web terminal shows

Created: 2026-12-29 (before implementation)
Status: done. Implemented 2026-12-29, except the check in the user's own browser
over `ssh -L`, and in Safari. See the [work log](work-log.md) and "Settled
while building".
Remaining: the check in the user's own browser over `ssh -L`, and in Safari.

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

## The list apart from the terminal

Agreed 2026-12-29, after the first version was in use: the list is not the
terminal's, and the user edits it.

- **Ports (N)** in the top bar, beside Terminal and Launches, which also show
  what runs on the server. The sidebar's Views are pages about runs and hosts.
  N counts the ports running now.
- It opens a list with **Add port**, and **Open**, **Edit**, and **Remove** for
  each. A port can be added before its program runs. A name and the path
  opened first can be edited; status and program stay looked up.
- The terminal keeps its **Open** offer, and loses its own Ports button, except
  in its own window, which has no top bar.
- Without `--allow-terminal` there is still no port to open, and no button.

## In a tab of the Web UI

Requested once the list was in the top bar: opening a port shows it in a tab of
`/_views/`, as the Table viewer and launched services are, not in a browser tab.

- **The tab's address** is the Web UI's `/_auth/port`, which hands out a ticket,
  so reloading the page of tabs signs the port in again.
- **The cookie:** `pPORT.localhost` is another site than `localhost`, and
  Chromium sends no `SameSite=Lax` cookie to a frame of one. It does send
  `SameSite=None; Secure; Partitioned`, over plain HTTP at these names too. Only
  a session that begins in a frame gets it. Safari and Firefox are untried; one
  that drops the cookie is offered a browser tab.
- **Refusing frames:** Jupyter and others do, so for such a session the relay
  replaces what the program says of frames.
- **Not covered:** cookies that a page's script sets without those attributes.
- **After signing in**, a redirect to a port was blocked by the sign-in form's
  `form-action`, in a browser tab too. A page in between now leads on.

## Settled while building

- **Browsers:** Chromium 161 opens `*.localhost`, WebSocket included. Safari
  leaves the name to macOS, which reportedly resolves it to the machine itself
  only since macOS 26
  ([WebKit bug 160504](https://bugs.webkit.org/show_bug.cgi?id=160504)); it
  was not tried here, nor was Firefox.
- **Sign-in:** the relayed name has a cookie of its own, for one port. The Web
  UI gives the browser a ticket, usable once within a minute, that starts it.
  A page there whose session is gone goes to the Web UI and back by itself. The
  Web UI's `SameSite=Strict` cookie is left out when another site leads there,
  so the Web UI's side first loads itself once more. Only a port in the list
  opens this way, since a link on any page can lead there.
- **Another cookie remembers the name** (`localhost` or `127.0.0.1`) the Web
  UI was open at, since its session is only sent there. Both cookies' names
  hold the Web UI's port: cookies do not tell ports apart, so two `rotari web`
  would end each other's sessions.
- **`Host` and `Origin`:** the application is told `localhost:PORT` in both,
  since Jupyter refuses other hosts, and the browser's address in
  `X-Forwarded-Host`, from which Gradio builds its addresses. An application
  that compares `Origin` with `X-Forwarded-Host`, as Next.js server actions do,
  may refuse its own page.
- **Whose port it is:** the socket's user in `/proc/net/tcp` on Linux; on macOS
  `lsof`, which lists only the user's own, against `netstat`, which lists all.
  The macOS part is tested on sample output only. The lookup was the
  launcher's and moved to `internal/portlistener`.
- **IPv6:** a program on `::1` alone, as some take `localhost`, opens too.
- **Program names** leave out arguments, which may hold a token: `tensorboard`,
  `python app.py`, `python -m http.server`.
- **The list** is a dropdown in the terminal's bar, where a typed number opens
  a port no shell printed. **Remove** also ends the port's session.
- **Open** is offered for new output only, once for each start of a program,
  after the server confirmed that the port runs. A click on an address of this
  host does not ask first, except on a link whose text may hide it (OSC 8).
- **At an address other than a loopback one**, ports do not open and the list
  says why.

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
