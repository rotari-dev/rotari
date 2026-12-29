# Work log: Explanations under the pointer in the Web UI

## 2026-12-29 13:15:03.000 +09:00 — `a63e8846` One tooltip and its list of explanations

**Change:** `web_app_tooltips.js` holds the tooltip, `tooltipHelp`, and the meaning of each status;
Settings has **Explain what the pointer is on**. `web_shell.js`'s copy button reads a title the tooltip
has emptied from `data-tooltip-title`. Host report and Usage columns got titles, and Resubmit selected's
title says to check jobs first while none is. WEB-104, `docs/WEB.md`, `docs/ARCHITECTURE.md`, and a
release note.

**Reason:** the plan's tooltip and first set of explanations.

**Plan impact:** the plan is implemented except for the undecided help mode. Found on the way: a tooltip
below a sidebar link covered the next link, so those open beside the sidebar; and Chrome reports the
pointer over the replacement when the page is drawn again, which had started the wait anew.

**Validation:** on the code as merged with WEB-103: all of `internal/webui` and `conformance/05-web`,
`go test ./conformance`, and in Chrome 159 the tooltip, port, page policy, tab, and terminal panel checks.
Before that merge: every other package, the remaining browser checks, and
`TestStoredValuesStayTextInBrowser`. `go test -race` and pre-commit were not run (pre-commit finds no Git
repository in a jj workspace); Prettier, gofmt, and the type check were run on their own.

**Remaining:** the help mode, and the pages listed as non-goals.
