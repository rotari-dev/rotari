# Plan: Guard Every Web Control Request Against Cross-Site and Cross-User Use

Created: 2026-12-15
Status: D2 decided (2026-12-15); not started. Security fix; recommended first.

## Problem

A default `rotari web` allows control, has no token on 127.0.0.1, and wraps
the handler in `WithExecGuard` only with `--allow-exec` or
`--allow-terminal` ([web.go](../../cmd/rotari/web.go)). Control POSTs decode
any body as JSON, so a `text/plain` form post from another site needs no CORS
preflight. Since the Web UI can set the run-end notification command
(`eec44753`), that is arbitrary command execution at the next run end; before
it, `/api/change` could already rewrite a queued job. Only `/api/stop` and
a few terminal routes check `Content-Type: application/json`. See
[ISSUES.md](../ISSUES.md).

## Decisions to confirm

- **D1. One middleware for all state-changing routes**, not a check per
  handler: every non-GET `/api/` request must be `application/json` and pass
  the same Origin/Host check `WithExecGuard` does, whatever the flags.
  `WithExecGuard` keeps its extra rules for exec and terminal.
- **D2. Other local users.** The Origin check does not stop another user on
  the host calling the loopback port with curl. Options: (a) require the
  token when control is on and the listener is TCP, generating one if none is
  given (changes the default experience: the URL carries the token); (b)
  require a token only to set `[command]`; (c) document it.
  **Decided 2026-12-15 by the user: (a).** Control on a TCP listener always
  requires a token, as launching and the terminal already do; `rotari web`
  generates one when none is given and prints the URL that signs in with it.
  Update `docs/SECURITY.md`, `docs/WEB.md`, and the SSH port-forwarding and
  `--detach` instructions for the changed way of opening the page.
- **D3.** `--allow-control` stays on by default.

## Phases

1. Middleware and its unit tests (wrong content type, foreign Origin, missing
   Origin with a matching Host).
2. Apply to the whole `/api/` mux; list the routes in the contract.
3. D2 (a): token required with control, generated when absent; `docs/SECURITY.md`, the WEB contract rows.
4. Conformance: a `text/plain` POST to `/api/save-notification-config` and
   `/api/change` is refused with the default flags; the page still works
   (browser tests).
