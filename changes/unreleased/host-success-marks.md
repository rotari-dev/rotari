---
kind: changed
interfaces: [cli, web]
---
The Web Host report page's timeline, now titled Jobs over time, also draws each host's successes, low and green beneath its failures, so a host that recovered after a possible node issue, such as one a probe then passed on, shows it. `rotari host-report --json` gives their times as `success_marks`.
