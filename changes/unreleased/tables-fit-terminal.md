---
kind: changed
interfaces: [cli]
---
On a terminal, the tables of `rotari show`, `jobs`, `runs`, and `projects` now fit the terminal's width. A table that is too wide truncates commands with `…` first, then shows finish times as the time of day for today and the date otherwise, then prints hosts once above the table when every job shares them or has none, and last truncates job names; IDs are never shortened. `runs` and `projects` show state directories under your home directory from `~`. `--wide`, `jobs --format`, and output to a pipe or file print the full table as before. Table columns now also count East Asian wide characters as two columns, so such names stay aligned.
