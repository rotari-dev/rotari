# Plan: Usage in the Web UI

Created: 2026-12-14 (before implementation)
Status: done. Implemented; D1–D8 accepted; all code and tests done; validation and integration in progress. Depends on
[GPU time by tag](../2026-12-14-gpu-time-by-tag/plan.md) (#5), whose D7
left the Web UI out of that plan; the user asked for it as a plan of its own.

## Problem

`rotari usage --by idea` (#5) answers "how much GPU time did each idea
take" in the terminal. The user picks experiments by expected result ÷ GPU
time and wants to look at the same numbers in the Web UI: compare ideas at
a glance, see which jobs a figure is made of, and see the estimate for
what is queued next.

## Findings (verified 2026-12-14 on `main` at `ceb86c11`)

- **Views across projects already exist:** **Activity** (`/api/activity`),
  **Recent jobs** (its own page, `/jobs/`, `jobs_template.html` and
  `jobs_page_controls.js`, built on `joblist.Collect`), and **History
  search** (`/api/history-search`, live server only). The sidebar links to
  them.
- **Charts are drawn in SVG by hand** in `web_app_charts.js` (job
  timeline, load average, failure causes, word cloud), as collapsible
  sections whose open state is kept per browser. There is no chart library.
- **Static exports** (`rotari web --static-dir`) write the pages a live
  server serves, without the cross-project search.
- Every number the Web UI shows for runs comes from the same Go code as
  the CLI (`jobstatus`, `joblist`), per AGENTS.md's shared-behavior rule.

## Proposal

A **Usage** page at `/usage/`, linked from the sidebar next to **Recent
jobs**, and from each project page with that project chosen.

```text
Usage                         Group by [idea ▾] then [none ▾]   Window [30 days ▾]
                              Projects [all ▾]   [ ] successful attempts only
──────────────────────────────────────────────────────────────────────────────
GPU hours by idea
I-14  ████████████████████████████▒▒▒  62.7 h   (14 attempts, 2 failed)
I-15  █████                               9.0 h   (+1 job, GPUs unknown)
none  ░░░░░░░░░░░░                         -     (7 jobs, GPUs unknown; 3h10m wall)
      █ succeeded  ▒ failed  ░ wall time, GPUs unknown

IDEA  JOBS  ATTEMPTS  FAILED  WALL     GPU HOURS  GPU UNKNOWN
I-14  12    14        2       31h20m   62.7       0            ▸
  ▾ e72  sweep / 20261210-…  2h05m  2 GPUs  success   (link to the job)
    …
Computed 14:02 from 41 runs in 3 projects.   [Refresh]
```

- The table and the bars come from `/api/usage`, which returns what
  `rotari usage --json` prints for the same options, from the same
  package, so the CLI and the page never disagree.
- A row expands to its attempts, each linking to its job on the run page,
  so a figure can be checked.
- The page's choices are kept in its URL, so a view can be bookmarked or
  shared, and the CLI command giving the same table is shown under it
  (`rotari usage --by idea --since 30d`).

## Decisions

- **D1. Where the page lives.** Recommended: its own page `/usage/`, like
  **Recent jobs**, across the sidebar's state directories, with a project
  page's link choosing that project. Alternative: a section on each
  project page only, which cannot compare ideas spread over projects.
- **D2. One source of numbers.** Recommended: `/api/usage` calls the
  package `rotari usage` uses and returns its JSON unchanged; the page only
  lays it out. No figure is computed in JavaScript.
- **D3. Controls.** Recommended: group by a tag key (offered from the keys
  found in the window), project, script, stage, or job name, with an
  optional second grouping; window 7, 30, or 90 days or a custom start;
  projects; successful attempts only. Each choice is a query parameter.
- **D4. Chart.** Recommended: one horizontal bar per group, GPU hours split
  into succeeded and failed attempts, with wall time drawn hatched where
  the GPU count is unknown, in the run page's SVG style. A chart over time
  (GPU hours per day) is not in this plan; it can follow if the bars prove
  useful.
- **D5. Estimates in the Web UI.** Recommended: the queue view shows each
  queued job's estimate (#5 D6: median, range, count, and the matching
  level) in a column, and the queue's total under the table, from the same
  code as `run --dry-run`. Alternative: estimates only in the CLI.
- **D6. Cost.** Scanning 30 days of runs on NFS per page load may be slow
  (#5 D5 measures it). Recommended: the server computes on request, keeps
  the answer for 60 seconds per set of choices, and the page says when it
  was computed, with **Refresh**; a request that takes over 2 seconds shows
  progress text rather than an empty page. Running attempts are counted up
  to the computation time and marked.
- **D7. Static exports.** Recommended: no Usage page in a static export,
  as with History search; the sidebar link is hidden there. Alternative:
  export the default view (30 days, grouped by the first tag key), which
  is a snapshot that cannot be regrouped.
- **D8. Read-only servers.** Usage only reads state, so it is available on
  every live server, read-only included, like **Recent jobs**.

## Validation

- Go tests: `/api/usage` equals `rotari usage --json` for the same options
  on a fixture with two projects, retries, a failure, a carried result,
  and attempts with and without a GPU count; bad options are 400s.
- jsdom tests: the controls write the URL and reload; bars and rows match
  the JSON; a row expands to its attempts with links; the unknown-GPU
  hatching; the queue's estimate column.
- Browser screenshot check of the page in light and dark themes.
