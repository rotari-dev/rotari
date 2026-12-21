---
kind: changed
interfaces: [web]
---
A Web terminal shell opened from Activity, History search, or Usage no longer inherits `ROTARI_BASEDIR` and `ROTARI_PROJECT_NAME` from the environment `rotari web` started in, so `rotari` typed there no longer acts on that project unasked. Give `-b` and `-p`, or `cd` into a workspace. Other variables still pass on to every shell; the Environment variables guide now lists what a shell gets.
