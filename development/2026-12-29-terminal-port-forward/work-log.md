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

## 2026-12-29 13:01:13 +09:00 — `0fab0813` List and edit ports from the Web UI's top bar

- **Change:** the top bar's **Ports (N)** opens the list (`web_shell.js`),
  where a port is added, running or not, and given a name and a path;
  `/_terminal/ports/add` and `/edit`, and `internal/openedports`, keep them.
  The panel's bar has the button only in the terminal's own window. WEB-102,
  the guides, and the release note fragment follow.
- **Reason:** "The list apart from the terminal" of the [plan](plan.md).
- **Plan impact:** a full list drops ports without a name or path first.
  What is known of Safari is under "Settled while building".
- **Validation:** the tests of `internal/webui`, `conformance/05-web`,
  `cmd/rotari`, `internal/openedports`, `internal/archtest`,
  `internal/doclinks`, and `conformance`, with `-race` on the port and
  terminal tests of `internal/webui` and on `internal/openedports`; the 15
  browser tests in Chromium 161; the Web UI type check, release note check,
  and pre-commit. `TestStoredValuesStayTextInBrowser` first hit an 8-minute
  limit and passed with its two parts run apart. A split run of `cmd/rotari`
  hung and failed in tests recorded in `ISSUES.md`; the package run whole
  passed. The commit then moved onto a newer `main`.
- **Remaining:** a warning before a port is opened in a browser that does not
  resolve its name, and Firefox.

## 2026-12-29 13:24:16 +09:00 — `cb77d03a` Open ports in tabs of the Web UI

- **Change:** **Open** shows a port in a tab of `/_views/`, with a session,
  cookies, and framing rules of its own there (`port_relay.go`); a browser tab
  stays a modified click or the choice in Settings. Signing in on the way to a
  port now leads there. WEB-103, the guides, and the release note follow.
- **Reason:** "In a tab of the Web UI" of the [plan](plan.md).
- **Plan impact:** none beyond that section.
- **Validation:** the tests of `internal/webui`, `conformance/05-web`,
  `cmd/rotari`, `internal/openedports`, `internal/archtest`,
  `internal/doclinks`, and `conformance`, with `-race` on the port, sign-in,
  and tab tests of `internal/webui`; the 15 browser tests in Chromium 161, of
  which `TestStoredValuesStayTextInBrowser` hit an 8-minute limit and passed
  with its two parts run apart; the Web UI type check, release note check, and
  pre-commit. In the same Chromium, in tabs: JupyterLab with a kernel answering
  over its WebSocket, and TensorBoard. The commit then moved onto a `main` with
  newer documentation only.
- **Remaining:** Gradio in a tab, which did not start here because of the
  host's proxy settings; Safari and Firefox.
