# Work log: Web control request guard

## 2026-12-15 — Guard state-changing requests; token with job control

Commit: `b83f347f` (2026-12-15 18:51:17 +0900).

- **Change:** `internal/webui/launch_guard.go` adds `WithControlGuard`
  (Host allow-list, Origin rule, and JSON content type for `/api/` and
  `/_server/`), sharing helpers with `WithExecGuard`; `cmd/rotari/web.go`
  applies it to every live server. `internal/webui/auth.go` adds
  `GET /_auth/login?token=` and `SignInPath`. `cmd/rotari/web.go` and
  `web_detach.go` require a token whenever job control is on, generate one,
  and print the sign-in URL after the listener exists (also for `--detach`);
  `--allowed-host` no longer needs `--allow-exec`/`--allow-terminal`. The
  page's `/api/generate-launcher-config` POST sends JSON. Contracts WEB-83,
  WEB-84 added; WEB-13, WEB-40, control-plane notes updated. Docs: SECURITY,
  WEB, GETTING_STARTED (README synced), NOTIFICATIONS, FAQ, ARCHITECTURE, CLI
  reference and `python/rotari/generated_cli.py` regenerated. Conformance
  support: `StartWeb` injects `support.WebToken` and the HTTP helpers send it;
  tests that start servers by hand were given tokens. `scripts/web-structure.*`
  and the promo capture scripts send a token.
- **Reason:** plan D1 and D2 (a); ISSUES item "A cross-site request to a
  default `rotari web` can set the notification command that rotari then
  runs".
- **Plan impact:** phases 1–4 done. D1 and D3 adopted as recommended; D2 (a)
  as the user decided. Host/Origin apply to every unsafe method (not only
  `/api/`), JSON only to the control API, since login is a form post and
  terminal uploads are octet-stream.
- **Validation:**
  - Before the fix, an old `rotari web` built from `main` accepted
    `curl -X POST -H 'Origin: http://attacker.example' -H 'Content-Type: text/plain'`
    to `/api/save-notification-config` with 200 and wrote
    `[command] argv = ["touch", ...]`.
  - `go test ./conformance/05-web/ -run 'TestWebRefusesCrossSiteStateChanges|TestWebControlRequiresATokenAndPrintsASignInURL'`
    on `main` plus the new tests: both FAIL (cross-site and text/plain
    requests answered 200; no sign-in URL). After the fix: pass.
  - `go test ./internal/webui ./cmd/rotari`: ok (with `NODE_PATH`).
  - `go test ./conformance/05-web/...`: all pass after fixing the tests that
    needed a token (the failing ones re-run by name: ok); browser
    (Chrome) tests skip here, no headless browser installed.
  - `go test` of every other conformance package: ok, after
    `TestSchedulerAllocationWarnsBeforeWebStartup` was given a token (re-run:
    ok).
  - `tsc -p internal/webui/tsconfig.json`: ok; `go vet` of the touched
    packages: ok; `generate_cli_reference.py --check`, `ruff format --check`:
    ok.
- **Remaining:** browser tests and the promo/web-structure scripts were not
  run (no Chrome). A reattached client still cannot print the sign-in URL
  (only a digest of the token is recorded). The `rotari bug-report` check was
  not run.
