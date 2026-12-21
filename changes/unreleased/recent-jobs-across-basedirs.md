---
kind: changed
interfaces: [web, cli, python]
---

The Web **Recent jobs** page is one page across every registered state directory, under the sidebar's Views, with an icon of its own; state directories no longer have their own (their old `/_basedir/ID/jobs/` links open it with that one chosen). Choose one state directory, each shown with its icon, or all, and show running, failed, succeeded, or other jobs. Failed jobs show their cause and whether a later run fixed them, failed again, or is still running them, and can be grouped by cause with the hosts they ran on. The range bar shows the chosen state directories' runs. The page opens at once, with a loading mark until its jobs are listed. `rotari jobs --show running,failed` takes the same groups, `--json` adds `failure_cause` and `followup` to failed jobs, and a table of failed jobs alone adds CAUSE and SINCE. One state directory that cannot be read no longer fails `rotari jobs` or the page: it is named and the rest is listed.
