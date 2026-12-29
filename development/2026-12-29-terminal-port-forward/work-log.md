# Work log: forward ports that the Web terminal shows

## 2026-12-29 12:12:30 +09:00 — `f699948d` Open ports of the Web terminal's programs through rotari web

- **Change:** `rotari web` relays `http://pPORT.localhost` to a port that
  this user's programs hold (`internal/webui/port_relay.go`), with a session
  per port. `/_terminal/ports` lists, finds, opens, and removes ports, kept
  per host in the master directory (`internal/openedports`). The terminal
  panel offers **Open** for an address in new output, opens one that is
  clicked, and has a **Ports** list. The launcher's listener lookup moved to
  `internal/portlistener`, which now also tells other users' sockets apart.
  WEB-101, `docs/WEB.md`, `docs/SECURITY.md`, `docs/ARCHITECTURE.md`, and a
  release note fragment follow.
- **Reason:** the [plan](plan.md).
- **Plan impact:** what was left open is under "Settled while building". A
  click on an address of this host no longer asks first when its own text was
  clicked.
- **Validation:** every Go package's tests, run in parts, with `-race` on
  `cmd/rotari`, `internal/webui`, `internal/launcher`, `internal/terminal`,
  `internal/portlistener`, and `internal/openedports`; `go vet`, also for
  macOS on the packages with code of its own; the Web UI type check, Python
  tests (150), release note check, and pre-commit. The
  browser tests of the terminal, the Table viewer's rows, and the view tabs
  passed in Chromium 161. The commit then moved onto a `main` with newer
  documentation only.
  In the same Chromium, through the relay on this host: JupyterLab with a kernel
  answering over its WebSocket, Gradio with a submitted form, and TensorBoard,
  each loading everything from the relayed name.
- **Remaining:** a real `ssh -L` with the user's browser, Firefox, Safari, and
  the lookup on a real macOS.
