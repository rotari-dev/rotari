# Plan: Read Web tokens and exposure only from configs no one else can write

Created: 2026-12-22
Status: done. Implemented on 2026-12-22 (pnmzqqlu, rrmwpqsm, xknmutyz); see work-log.md.

## Purpose

Resolve "A workspace or project config can still set `auth-token` when only
job control is on" and a gap the user found while deciding it: the global
config is trusted for `auth-token`, `host`, `allow-exec`, `allow-terminal`
and `allowed-host` by its location alone; rotari never checks that no other
user can write it.

## Decisions

1. **Control too (option A).** `auth-token` and `host` are read only from
   trusted sources whenever job control is on, not only with the terminal or
   launchers ([cmd/rotari/web.go](../../cmd/rotari/web.go),
   `trustedWebExposedValue`). An untrusted config's value is ignored with
   the existing warning; with no token, rotari generates one as it does now.
2. **Trust means "no one else can write it".** The global config and a
   `--config FILE` are trusted only when they pass the StrictModes check that
   launcher files already use (`launcher.OpenTrustedFile`: the file and each
   directory to it owned by the user or root, not writable by group or
   others, sticky directories excepted). A file that fails is treated like a
   project config for these options, with a warning naming the reason.
3. **Project, workspace and basedir configs stay untrusted** even when their
   permissions pass, since their content can come from someone else (a
   cloned repository). Per-project tokens use `--config FILE` or the
   environment. No "trust this file" registry for now.

## Approach

- Move the StrictModes check out of `internal/launcher` into a package both
  the launcher and config loading can use (it is not launcher-specific);
  keep its behavior and tests.
- In config layer loading ([internal/config/layers.go](../../internal/config/layers.go)),
  record whether each global/explicit layer passed the check; make
  `trustedConfigScope` take that into account
  ([cmd/rotari/web_config.go](../../cmd/rotari/web_config.go)).
- Apply the trusted read of `host` and `auth-token` when control is on.
- Ordinary options keep reading every config layer.

## Validation

- Unit tests: a group-writable global config is untrusted for the trusted
  options and still read for ordinary ones; a control-only server ignores a
  project config's token and generates one.
- Conformance for the Web guard rows (WEB-83/84/85) as applicable; docs in
  [docs/WEB.md](../../docs/WEB.md) and the configuration guide; fragment.

## Remaining

None. A "trust this file" registry (like direnv `allow`) for per-project
configs was declined by the user on 2026-12-22; per-project tokens use
`--config FILE` or the environment.
