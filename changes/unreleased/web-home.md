---
kind: changed
interfaces: [web]
---
`rotari web` now opens on a **Home** page that says which server answers (rotari version, binary, masterdir, host, process ID, and start time, also at `GET /api/server`) and lists every registered state directory with its path, number of projects, and runs of the last 7 days (running, all, failed, and the latest), below the runs running now. The rotari brand and a new **Home** link in the sidebar return to it, and the sidebar's Views links now have icons. A state directory's **All projects** page moved to `/projects/` (`/_basedir/ID/projects/`); links to `/_basedir/ID/` still open it. Static exports are unchanged.
