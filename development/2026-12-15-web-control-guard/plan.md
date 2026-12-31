# Plan: Guard Every Web Control Request Against Cross-Site and Cross-User Use

Created: 2026-12-15
Status: done. Implemented on 2026-12-15 (all phases; browser tests could not run
here, see the work log). D2 decided by the user; D1 and D3 adopted as
recommended.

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

## Decisions adopted

D1 and D3 were adopted on 2026-12-15 as written (the recommendation) when the
user asked to implement all plans; D2 (a) was decided by the user.

## What was done

- `webui.WithControlGuard` ([launch_guard.go](../../internal/webui/launch_guard.go))
  wraps every live `rotari web`, whatever its flags. For every request that is
  not `GET` or `HEAD` it applies `WithExecGuard`'s `Host` allow-list (421) and
  `Origin` rule (403), sharing their helpers, and for the control API (`/api/`
  and `/_server/`, also under `/_basedir/ID/`) requires
  `Content-Type: application/json` (415). It runs outside the token check, so
  it holds for a signed-in browser too. The Host and Origin checks cover every
  unsafe method rather than only `/api/`, so a route elsewhere (or a path
  spelled to dodge a prefix match) cannot be reached cross-site; the
  JSON rule is limited to the API, since `/_auth/login` is a form post and the
  terminal's upload is `application/octet-stream`.
- `--allowed-host` now applies without `--allow-exec` or `--allow-terminal`,
  since the Host check applies to state-changing requests on every server.
- D2 (a): with job control, `rotari web` (foreground, attached client, and
  `--detach`) requires a token, generating one when none is set, and prints
  `http://HOST:PORT/_auth/login?token=TOKEN` and the token. `GET
  /_auth/login?token=` signs the browser in and redirects to `next` without
  the token (`Referrer-Policy: no-referrer`); a wrong token gets 401 and the
  form. A configured token is never printed. Only `--allow-control=false`
  serves without a token. A reattached client still cannot print the URL,
  since only a digest of the token is recorded; it says to use the token
  printed at start, as before.
- The Web page's one bodyless control POST (`/api/generate-launcher-config`)
  now sends JSON; every other page request to `/api/` already did.
- Contracts: WEB-83 (guard) and WEB-84 (token and sign-in URL) added; WEB-13,
  WEB-40 and the control-plane security notes updated. Docs: SECURITY.md,
  WEB.md, GETTING_STARTED.md (README synced), NOTIFICATIONS.md, FAQ.md, CLI
  reference.
- Conformance support: `StartWeb` gives a server `support.WebToken` unless the
  test sets a token, and the HTTP helpers send it to that server; an empty
  `X-Rotari-Token` header asks for none.
