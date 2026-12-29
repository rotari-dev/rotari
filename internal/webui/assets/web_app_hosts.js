// The Hosts page: per host, how job attempts across the registered state
// directories ended there, as `rotari host-report` reports it. It reads
// /api/hosts, which answers what `rotari host-report --json` prints for the
// same options (WEB-95); the page lays the report out in its order and
// works out no figure of its own. Its choices are its URL's query
// parameters: the API's, and host, which keeps the rows of the hosts named.
const hostsView = {
  data: null,
  error: "",
  loading: false,
  sequence: 0,
  // expanded are the hosts whose failures are listed.
  expanded: new Set(),
};
const hostsWindows = [
  ["1d", "1 day"],
  ["7d", "7 days"],
  ["30d", "30 days"],
];
const hostsDefaultSince = "7d";

// hostsIsStatic reports a static export without the server's answers: the
// report is computed by the server, which only a demo export recorded.
function hostsIsStatic() {
  return staticWithoutServer();
}
// hostsHasServer reports a live server, which alone submits probes and runs
// scheduled tasks; a demo export shows its recorded report without them.
function hostsHasServer() {
  return typeof rewriteStaticLinks !== "function";
}
// hostsPageHref is the Hosts page for one host, or "" where there is none.
function hostsPageHref(host) {
  if (hostsIsStatic() || !host) return "";
  return (
    (mountedMasterID ? appURL("/hosts/") : "/hosts/") +
    "?host=" +
    encodeURIComponent(host)
  );
}
// hostLinkHTML is a host's name, linked to its row on the Hosts page.
function hostLinkHTML(host) {
  const href = hostsPageHref(host);
  if (!href) return esc(host);
  return (
    '<a class="link host-link basedir-switch" href="' +
    esc(href) +
    '" title="How jobs ended on ' +
    esc(host) +
    ' across runs">' +
    esc(host) +
    "</a>"
  );
}
// hostsChoices are the page's choices, read from its URL.
function hostsChoices() {
  const params = new URLSearchParams(location.search);
  return {
    since: params.get("since") || hostsDefaultSince,
    basedir: params.get("basedir") || "",
    project: params.get("project") || "",
    hosts: (params.get("host") || "").split(/[\s,]+/).filter(Boolean),
  };
}
function hostsQuery(choices) {
  const params = new URLSearchParams();
  if (choices.since !== hostsDefaultSince) params.set("since", choices.since);
  if (choices.basedir) params.set("basedir", choices.basedir);
  if (choices.project) params.set("project", choices.project);
  return params;
}
function hostsWriteURL(choices) {
  const params = hostsQuery(choices);
  if (choices.hosts.length) params.set("host", choices.hosts.join(","));
  const query = params.toString();
  history.replaceState(
    null,
    "",
    location.pathname + (query ? "?" + query : "") + location.hash,
  );
}
function renderHostsPage() {
  setCrumbs([["Host report"]], "");
  document.getElementById("page-title").textContent = "Host report";
  document.getElementById("summary").textContent =
    "Find faulty nodes: how job attempts ended on each host, across runs, projects, and state directories.";
  const app = document.getElementById("app");
  if (app.querySelector(".hosts-page")) return;
  if (hostsIsStatic()) {
    app.innerHTML =
      '<div class="hosts-page"><div class="empty">Host report needs the rotari web server; a static export has no Host report page. Run <code>rotari host-report</code> instead.</div></div>';
    return;
  }
  app.innerHTML =
    '<div class="hosts-page"><div class="hosts-problems usage-problems"></div>' +
    '<form class="hosts-controls usage-controls" aria-label="Hosts options">' +
    '<label>Window <select class="hosts-since"></select></label>' +
    "<label>State directory " +
    idIconSelectHTML("basedir", '<select class="hosts-basedir"></select>') +
    "</label>" +
    '<label>Project <input class="hosts-project" type="search" placeholder="all projects" autocomplete="off"></label>' +
    '<label>Hosts <input class="hosts-filter" type="search" placeholder="all hosts" autocomplete="off"></label>' +
    "</form>" +
    '<div class="usage-status"><span class="hosts-computed" role="status"></span>' +
    '<button type="button" class="hosts-refresh">Refresh</button></div>' +
    '<p class="meta hosts-caveat">What jobs saw on each host when they ran there, not the host\'s current state.</p>' +
    '<div class="hosts-error usage-error"></div>' +
    (hostsHasServer()
      ? '<p class="meta hosts-scheduled">To probe hosts at an interval, add a node probe on the <a class="link basedir-switch" href="' +
        esc(scheduledHref()) +
        '">Scheduled</a> page.</p>'
      : "") +
    pageLoadingHTML("Reading runs…", "report-loading") +
    '<section class="report-panel hosts-timeline-panel" aria-label="Jobs over time"><div class="hosts-timeline"></div></section>' +
    '<section class="report-panel hosts-table-panel" aria-label="Hosts table"><div class="hosts-table"></div></section>' +
    '<div class="hosts-command"></div>' +
    "</div>";
  const page = app.querySelector(".hosts-page");
  hostsView.data = null;
  hostsView.error = "";
  hostsView.expanded = new Set();
  hostsBindControls(page);
  hostsDrawControls(page);
  hostsLoad();
}
function hostsBindControls(page) {
  const update = (change, reload = true) => {
    const choices = hostsChoices();
    change(choices);
    hostsWriteURL(choices);
    if (reload) hostsLoad();
    else hostsDraw();
  };
  page.querySelector(".hosts-controls").onsubmit = (event) =>
    event.preventDefault();
  page.querySelector(".hosts-since").onchange = (event) =>
    update((choices) => (choices.since = event.target.value));
  page.querySelector(".hosts-basedir").onchange = (event) =>
    update((choices) => (choices.basedir = event.target.value));
  page.querySelector(".hosts-project").onchange = (event) =>
    update((choices) => (choices.project = event.target.value.trim()));
  page.querySelector(".hosts-filter").onchange = (event) =>
    update(
      (choices) =>
        (choices.hosts = event.target.value.split(/[\s,]+/).filter(Boolean)),
      false,
    );
  page.querySelector(".hosts-refresh").onclick = () => hostsLoad(true);
  page.querySelector(".hosts-timeline").addEventListener("click", (event) => {
    const button = event.target.closest(".hosts-timeline-host");
    if (!button) return;
    // A host's name on the timeline lists its failures in the table.
    hostsView.expanded.add(button.dataset.host);
    hostsDrawTable(page);
    const row = [...page.querySelectorAll(".hosts-hosts tr.hosts-row")].find(
      (item) => item.dataset.host === button.dataset.host,
    );
    row?.scrollIntoView?.({ block: "nearest" });
  });
  page.querySelector(".hosts-table").addEventListener("click", (event) => {
    const button = event.target.closest(".usage-expand");
    if (!button) return;
    const host = button.dataset.host;
    if (hostsView.expanded.has(host)) hostsView.expanded.delete(host);
    else hostsView.expanded.add(host);
    hostsDrawTable(page);
  });
}
// hostsLoad reads the report; the server answers one it gathered within a
// minute for the same choices unless refresh asks it to read the runs again.
async function hostsLoad(refresh = false) {
  const page = document.querySelector(".hosts-page");
  if (!page) return;
  const sequence = ++hostsView.sequence;
  hostsView.loading = true;
  hostsDrawStatus(page);
  let data = null;
  let error = "";
  try {
    const params = hostsQuery(hostsChoices());
    if (refresh) params.set("refresh", "true");
    const query = params.toString();
    const response = await fetch("/api/hosts" + (query ? "?" + query : ""));
    if (!response.ok)
      throw new Error((await response.text()).trim() || response.statusText);
    data = await response.json();
  } catch (failure) {
    error = failure.message;
  }
  if (sequence !== hostsView.sequence) return;
  hostsView.loading = false;
  hostsView.data = data;
  hostsView.error = error;
  hostsDraw();
}
function hostsDraw() {
  const page = document.querySelector(".hosts-page");
  if (!page) return;
  hostsDrawControls(page);
  hostsDrawProblems(page);
  hostsDrawStatus(page);
  hostsDrawTimeline(page);
  hostsDrawTable(page);
  hostsDrawCommand(page);
}
function hostsDrawControls(page) {
  const choices = hostsChoices();
  const windows = hostsWindows.some(([value]) => value === choices.since)
    ? hostsWindows
    : [...hostsWindows, [choices.since, choices.since]];
  page.querySelector(".hosts-since").innerHTML = usageOptions(
    windows,
    choices.since,
  );
  const basedirs = registeredBasedirs.filter(
    (entry) => !entry.missing || entry.id === choices.basedir,
  );
  page.querySelector(".hosts-basedir").innerHTML = usageOptions(
    [
      ["", "all"],
      ...basedirs.map((entry) => [
        entry.id,
        basedirLabelText(entry),
        [basedirIconKey(entry)],
      ]),
    ],
    choices.basedir,
  );
  const project = page.querySelector(".hosts-project");
  if (document.activeElement !== project) project.value = choices.project;
  const filter = page.querySelector(".hosts-filter");
  if (document.activeElement !== filter)
    filter.value = choices.hosts.join(", ");
  syncIdIconSelects(page);
}
// hostsDrawProblems names the registered basedirs that are gone and what
// the report could not read.
function hostsDrawProblems(page) {
  const problems = registeredBasedirs
    .filter((entry) => entry.missing)
    .map(
      (entry) =>
        '<div class="usage-notice">' +
        basedirLabelHTML(entry) +
        " is registered but no longer exists (" +
        esc(entry.path) +
        "); its attempts are not counted.</div>",
    );
  (hostsView.data?.problems || []).forEach((problem) =>
    problems.push(
      '<div class="usage-notice">Left out ' + esc(problem) + "</div>",
    ),
  );
  page.querySelector(".hosts-problems").innerHTML = problems.join("");
}
function hostsDrawStatus(page) {
  const status = page.querySelector(".hosts-computed");
  const data = hostsView.data;
  reportShowLoading(page, hostsView.loading, Boolean(data));
  // Without a report to show, the loading mark says what the page waits for.
  if (hostsView.loading) status.textContent = data ? "Reading runs…" : "";
  else if (data)
    status.textContent =
      usageCount(data.hosts.length, "host") +
      " in " +
      usageCount(data.runs, "run") +
      ", attempts from " +
      formatDateTime(data.since) +
      " to " +
      formatDateTime(data.until) +
      ", read at " +
      formatClock(data.until) +
      ".";
  else status.textContent = "";
  page.querySelector(".hosts-refresh").disabled = hostsView.loading;
  page.querySelector(".hosts-error").innerHTML = hostsView.error
    ? '<div class="empty error">' + esc(hostsView.error) + "</div>"
    : "";
}
function hostsTime(value) {
  return value ? esc(formatDateTime(value)) : "-";
}
// gpuFaultHTML is the log line that shows a fault of a flagged host's GPU.
function gpuFaultHTML(fault) {
  return fault
    ? '<div class="meta gpu-fault">GPU fault in the log of job ' +
        esc(fault.job_id) +
        ": " +
        esc(fault.evidence) +
        "</div>"
    : "";
}
// hostsFlagHTML is a host's possible node issue: the runs whose Failures by
// node flagged it, the newest linked, and either the option that keeps
// Slurm jobs off it or when a job last succeeded there since.
function hostsFlagHTML(host) {
  const flags = host.flags || [];
  if (!flags.length) return "-";
  const newest = flags[0];
  const entry = usageBasedir(newest.base_dir);
  const runText = esc(newest.project_name) + " " + idTailHTML(newest.run_id);
  const run = entry
    ? '<a class="link" href="' +
      esc(
        basedirURL(
          entry.id,
          "/project/" +
            encodeURIComponent(newest.project_name) +
            "/run/" +
            encodeURIComponent(newest.run_id),
        ),
      ) +
      '">' +
      runText +
      "</a>"
    : runText;
  let html =
    usageCount(flags.length, "run") +
    ', newest <span class="hosts-flag-run">' +
    run +
    "</span>";
  const passed = host.probe_passed_after_flag;
  if (passed)
    html +=
      '<div class="meta">' +
      (host.succeeded_after_flag
        ? "a probe has since met what the jobs failed on, last " +
          hostsTime(passed)
        : "no job succeeded here since, and the probe that passed " +
          hostsTime(passed) +
          " did not check all they failed on") +
      "</div>";
  else if (host.succeeded_after_flag)
    html +=
      '<div class="meta">a job succeeded here since, last ' +
      hostsTime(host.last_succeeded) +
      "</div>";
  html += gpuFaultHTML(newest.gpu_fault);
  if (host.succeeded_after_flag) return html;
  if (host.exclude_option)
    html +=
      '<div class="hosts-exclude"><code>' +
      esc(host.exclude_option) +
      "</code>" +
      copyButtonHTML(host.exclude_option, "Slurm option") +
      "</div>";
  else if (!passed)
    html += '<div class="meta">no job succeeded here since</div>';
  return html;
}
// hostsProbeHTML is the newest probe report's facts of the node, and how
// many attempts saw fewer usable GPUs than they were allocated.
function hostsProbeHTML(probe) {
  if (!probe) return "-";
  const latest = probe.latest;
  const facts = [];
  if (latest?.driver_version)
    facts.push(
      "driver " +
        esc(latest.driver_version) +
        (latest.driver_cuda_version
          ? " (CUDA " + esc(latest.driver_cuda_version) + ")"
          : ""),
    );
  if (latest?.memory_total_bytes != null)
    facts.push("memory " + esc(formatBytes(latest.memory_total_bytes)));
  (latest?.local_disks || []).forEach((disk) => {
    if (disk.free_bytes != null)
      facts.push(
        "<code>" +
          esc(disk.path) +
          "</code> " +
          esc(formatBytes(disk.free_bytes)) +
          " free",
      );
  });
  let html =
    usageCount(probe.attempts, "attempt") +
    (latest ? ", newest " + hostsTime(latest.probed_at) : "") +
    (facts.length ? '<div class="meta">' + facts.join(", ") + "</div>" : "") +
    hostsProbeChecksHTML(probe.checked);
  if (probe.fewer_gpus_than_allocated)
    html +=
      '<div class="hosts-fewer-gpus">fewer GPUs usable than allocated in ' +
      usageCount(probe.fewer_gpus_than_allocated, "attempt") +
      "</div>";
  return html;
}
// hostsProbeCellHTML is what probes found on a host and, where a probe can
// be pinned to it, the button that sends one now.
function hostsProbeCellHTML(host) {
  const target = host.probe_target;
  const button = target
    ? probeRoundHTML(usageBasedir(target.base_dir), target)
    : "";
  return host.probe || !button ? hostsProbeHTML(host.probe) + button : button;
}
// hostsProbeChecksHTML is what the newest probe with requirements found of
// them, those not met first, as the CLI words them.
function hostsProbeChecksHTML(checked) {
  if (!checked) return "";
  const name = probeRequirementText;
  const unmet = checked.requirements.filter((item) => !item.met);
  const met = checked.requirements.filter((item) => item.met);
  return (
    (unmet.length
      ? '<div class="hosts-unmet">not met ' +
        hostsTime(checked.probed_at) +
        ": " +
        unmet.map((item) => esc(name(item) + ": " + item.have)).join(", ") +
        "</div>"
      : "") +
    (met.length
      ? '<div class="meta">met ' +
        hostsTime(checked.probed_at) +
        ": " +
        met.map((item) => esc(name(item))).join(", ") +
        "</div>"
      : "")
  );
}
// hostsFailureURL is the run page of a failure's job, "" when its state
// directory is not registered.
function hostsFailureURL(failure) {
  const entry = usageBasedir(failure.base_dir);
  if (!entry) return "";
  return basedirURL(
    entry.id,
    "/project/" +
      encodeURIComponent(failure.project_name) +
      "/run/" +
      encodeURIComponent(failure.run_id) +
      "?job_id=" +
      encodeURIComponent(failure.job_id),
  );
}
// hostsCausesHTML is a host's failures by cause, each with when its newest
// failure was, linked to that job.
function hostsCausesHTML(host) {
  const causes = host.causes || [];
  if (!causes.length) return "-";
  return causes
    .map((cause) => {
      const when = hostsTime(cause.last?.at);
      const href = cause.last ? hostsFailureURL(cause.last) : "";
      return (
        '<div class="hosts-cause">' +
        esc(cause.cause) +
        " ×" +
        cause.count +
        ' <span class="meta">last ' +
        (href
          ? '<a class="link" href="' +
            esc(href) +
            '" title="The newest failure with this cause">' +
            when +
            "</a>"
          : when) +
        "</span></div>"
      );
    })
    .join("");
}
// hostsFailureLoadHTML is, under a failure's cause, how busy the host was as
// the attempt finished, where that was recorded.
function hostsFailureLoadHTML(failure) {
  const text = failure.node_at_finish
    ? nodeLoadText(failure.node_at_finish)
    : "";
  return text
    ? '<div class="meta node-load" title="At the failure, not now">' +
        esc(text) +
        "</div>"
    : "";
}
// hostsFailuresTable lists a host's newest failures, each linked to its job.
function hostsFailuresTable(host) {
  const failures = host.recent_failures || [];
  const rows = failures
    .map((failure) => {
      const href = hostsFailureURL(failure);
      const job = failure.job_name || failure.job_id;
      const entry = usageBasedir(failure.base_dir);
      return (
        "<tr" +
        (failure.node_issue
          ? ' class="hosts-failure-node" title="Its run flagged this host as a possible node issue"'
          : "") +
        '><td class="time-cell">' +
        hostsTime(failure.at) +
        "</td><td>" +
        (entry && registeredBasedirs.length > 1
          ? esc(basedirLabelText(entry)) + " / "
          : "") +
        esc(failure.project_name) +
        "</td><td>" +
        idTailHTML(failure.run_id) +
        "</td><td>" +
        (href
          ? '<a class="link" href="' + esc(href) + '">' + esc(job) + "</a>"
          : esc(job)) +
        "</td><td>" +
        esc(failure.cause) +
        hostsFailureLoadHTML(failure) +
        '</td><td class="usage-number">' +
        usageWall(failure.elapsed_seconds, false) +
        "</td></tr>"
      );
    })
    .join("");
  const more =
    host.failed > failures.length
      ? '<p class="meta">The newest ' +
        failures.length +
        " of " +
        host.failed +
        " failures.</p>"
      : "";
  return (
    '<div class="usage-attempts-scroll"><table class="runs usage-attempts hosts-failures"><thead><tr><th>Failed</th><th>Project</th><th>Run</th><th>Job</th><th>Cause</th><th>Ran for</th></tr></thead><tbody>' +
    rows +
    "</tbody></table></div>" +
    more
  );
}
// hostsNamed reports whether host goes by name: its name as the scheduler
// knows it, such as a Slurm node's, or one of its own (hostnames), such as
// the fully qualified name a job's Hosts cell links with.
function hostsNamed(host, name) {
  return host.host === name || (host.hostnames || []).includes(name);
}
// hostsShown are the report's hosts the host filter keeps, in its order.
function hostsShown(data) {
  const names = hostsChoices().hosts;
  return names.length
    ? data.hosts.filter((host) => names.some((name) => hostsNamed(host, name)))
    : data.hosts;
}
// hostsTimelineTicks are the times to label on a timeline from from to to:
// every 3 hours over up to 2 days, every day over up to 10, else every
// week, at local hour or day boundaries.
function hostsTimelineTicks(from, to) {
  const hour = 3600e3;
  const span = to - from;
  const step = span <= 48 * hour ? 3 : span <= 240 * hour ? 24 : 168;
  const start = new Date(from);
  start.setMinutes(0, 0, 0);
  if (step === 3) start.setHours(Math.ceil(start.getHours() / 3) * 3);
  else start.setHours(24, 0, 0, 0);
  const ticks = [];
  for (
    let time = start.getTime();
    time < to && ticks.length < 60;
    time = step === 3 ? time + 3 * hour : hostsAddDays(time, step / 24)
  ) {
    if (time > from) ticks.push(time);
  }
  return { ticks, hourly: step === 3 };
}
function hostsAddDays(time, days) {
  const date = new Date(time);
  date.setDate(date.getDate() + days);
  return date.getTime();
}
// hostsDrawTimeline places each listed host's failures on the report's
// window, one lane per host with failures, in the table's order: red where
// the failure's run flagged the host as a possible node issue, amber for
// any other failure, and its successes low and green beneath them, so a
// host that recovered shows green after its red. Marks of one kind that
// fall on the same spot share one mark.
function hostsDrawTimeline(page) {
  const container = page.querySelector(".hosts-timeline");
  const data = hostsView.data;
  const hosts = data
    ? hostsShown(data).filter((host) => (host.failure_marks || []).length)
    : [];
  if (!hosts.length) {
    container.innerHTML = "";
    return;
  }
  const from = Date.parse(data.since);
  const to = Date.parse(data.until);
  const span = Math.max(to - from, 1);
  const at = (time) => Math.min(100, Math.max(0, ((time - from) / span) * 100));
  const { ticks, hourly } = hostsTimelineTicks(from, to);
  const two = (number) => String(number).padStart(2, "0");
  const tickHTML = ticks
    .map((time) => {
      const date = new Date(time);
      const label = hourly
        ? two(date.getHours()) + ":00"
        : two(date.getMonth() + 1) + "-" + two(date.getDate());
      return (
        '<span class="hosts-timeline-tick" style="left:' +
        at(time).toFixed(3) +
        '%">' +
        esc(label) +
        "</span>"
      );
    })
    .join("");
  const gridHTML = ticks
    .map(
      (time) =>
        '<span class="hosts-timeline-gridline" style="left:' +
        at(time).toFixed(3) +
        '%"></span>',
    )
    .join("");
  const lanes = hosts
    .map((host) => {
      const slots = new Map();
      // kind 0 is a success, 1 another failure, 2 a possible node issue.
      const place = (at_, kind) => {
        const time = Date.parse(at_);
        if (Number.isNaN(time)) return;
        const slot = Math.round(at(time) * 4) / 4;
        const key = slot + ":" + kind;
        const entry = slots.get(key) || {
          slot,
          kind,
          count: 0,
          first: time,
          last: time,
        };
        entry.count++;
        entry.first = Math.min(entry.first, time);
        entry.last = Math.max(entry.last, time);
        slots.set(key, entry);
      };
      (host.success_marks || []).forEach((time) => place(time, 0));
      host.failure_marks.forEach((mark) =>
        place(mark.at, mark.node_issue ? 2 : 1),
      );
      const kinds = [
        { class: "hosts-mark-ok", noun: "success", extra: "" },
        { class: "hosts-mark-other", noun: "failure", extra: "" },
        {
          class: "hosts-mark-node",
          noun: "failure",
          extra: ", possible node issue",
        },
      ];
      const marks = [...slots.values()]
        // Green first, then amber, red last, over the others at one spot.
        .sort((left, right) => left.kind - right.kind)
        .map(
          (entry) =>
            '<span class="hosts-mark ' +
            kinds[entry.kind].class +
            '" style="left:' +
            entry.slot.toFixed(2) +
            '%" title="' +
            esc(
              usageCount(entry.count, kinds[entry.kind].noun) +
                kinds[entry.kind].extra +
                ", " +
                formatDateTime(new Date(entry.first).toISOString()) +
                (entry.last !== entry.first
                  ? " – " + formatDateTime(new Date(entry.last).toISOString())
                  : ""),
            ) +
            '"></span>',
        )
        .join("");
      const shown = host.failure_marks.length;
      return (
        '<button type="button" class="hosts-timeline-host" data-host="' +
        esc(host.host) +
        '" title="List the failures on ' +
        esc(host.host) +
        (host.failed > shown
          ? " (the newest " +
            shown +
            " of " +
            host.failed +
            " are on the timeline)"
          : "") +
        '">' +
        esc(host.host) +
        '</button><div class="hosts-timeline-lane">' +
        gridHTML +
        marks +
        "</div>"
      );
    })
    .join("");
  container.innerHTML =
    '<div class="table-bar"><h2>Jobs over time</h2><span class="meta hosts-timeline-legend">' +
    '<span class="hosts-mark-key hosts-mark-node"></span>possible node issue (its run flagged the host) ' +
    '<span class="hosts-mark-key hosts-mark-other"></span>other failure ' +
    '<span class="hosts-mark-key hosts-mark-ok"></span>succeeded</span></div>' +
    '<div class="hosts-timeline-grid"><span></span><div class="hosts-timeline-axis">' +
    tickHTML +
    "</div>" +
    lanes +
    "</div>";
}
function hostsDrawTable(page) {
  const data = hostsView.data;
  const container = page.querySelector(".hosts-table");
  if (!data) {
    container.innerHTML = "";
    return;
  }
  const choices = hostsChoices();
  const hosts = hostsShown(data);
  const missing = choices.hosts.filter(
    (name) => !data.hosts.some((host) => hostsNamed(host, name)),
  );
  const missingNote = missing.length
    ? '<p class="meta hosts-missing">No counted attempt ran on ' +
      missing.map(esc).join(", ") +
      " within " +
      esc(choices.since) +
      ".</p>"
    : "";
  if (!hosts.length) {
    container.innerHTML =
      missingNote ||
      '<div class="empty">No job attempt on a recorded host was seen within ' +
        esc(choices.since) +
        ".</div>";
    return;
  }
  const rows = hosts
    .map((host) => {
      const flagged = (host.flags || []).length && !host.succeeded_after_flag;
      const failures = host.recent_failures || [];
      const expanded = failures.length > 0 && hostsView.expanded.has(host.host);
      const toggle = failures.length
        ? '<button type="button" class="usage-expand" data-host="' +
          esc(host.host) +
          '" aria-expanded="' +
          expanded +
          '" aria-label="' +
          (expanded ? "Hide" : "Show") +
          " failures on " +
          esc(host.host) +
          '"></button>'
        : "";
      return (
        '<tr class="hosts-row' +
        (flagged ? " hosts-flagged" : "") +
        '" data-host="' +
        esc(host.host) +
        '"><td class="hosts-name">' +
        toggle +
        "<strong>" +
        esc(host.host) +
        "</strong>" +
        ((host.hostnames || []).length
          ? ' <span class="meta hosts-hostnames" title="The host\'s own name, which its jobs recorded">' +
            esc(host.hostnames.join(", ")) +
            "</span>"
          : "") +
        (flagged
          ? ' <span class="hosts-flag-mark" title="A run\'s Failures by node flagged this host, and no job succeeded here since">possible node issue</span>'
          : "") +
        '</td><td class="usage-number">' +
        host.attempts +
        '</td><td class="usage-number">' +
        host.failed +
        (host.quick_failed
          ? '<div class="meta">' + host.quick_failed + " within 60s</div>"
          : "") +
        (host.last_failed
          ? '<div class="meta hosts-last-failed">last ' +
            hostsTime(host.last_failed) +
            "</div>"
          : "") +
        '</td><td class="usage-number">' +
        host.succeeded +
        '</td><td class="usage-number">' +
        host.running +
        "</td><td>" +
        hostsCausesHTML(host) +
        "</td><td>" +
        hostsFlagHTML(host) +
        "</td><td>" +
        hostsProbeCellHTML(host) +
        "</td><td>" +
        hostsTime(host.last_seen) +
        "</td></tr>" +
        (expanded
          ? '<tr class="usage-attempts-row hosts-failures-row"><td colspan="9">' +
            hostsFailuresTable(host) +
            "</td></tr>"
          : "")
      );
    })
    .join("");
  container.innerHTML =
    '<div class="table-bar"><h2>Hosts</h2><span class="meta">' +
    usageCount(hosts.length, "host") +
    (hosts.length < data.hosts.length ? " of " + data.hosts.length : "") +
    "</span></div>" +
    missingNote +
    '<div class="usage-table-scroll"><table class="runs hosts-hosts"><thead><tr>' +
    '<th>Host</th><th class="usage-number">Attempts</th><th class="usage-number">Failed</th><th class="usage-number">Succeeded</th><th class="usage-number">Running</th><th title="Why the failed attempts failed, as their logs and records show">Causes</th><th title="Runs in which jobs failed on this host in a way that points at the host rather than the job">Possible node issue</th><th title="What the newest rotari probe saw on the host. Probe now checks it again.">Probe</th><th>Last seen</th>' +
    "</tr></thead><tbody>" +
    rows +
    "</tbody></table></div>";
}
// hostsCommand is the rotari host-report command that prints the page's
// report.
function hostsCommand() {
  const choices = hostsChoices();
  const words = ["rotari host-report"];
  if (choices.since !== hostsDefaultSince)
    words.push("--since " + shellQuote(choices.since));
  const entry = registeredBasedirs.find((item) => item.id === choices.basedir);
  if (entry) words.push("-b " + shellQuote(entry.path));
  if (choices.project)
    words.push("--project-name " + shellQuote(choices.project));
  return words.join(" ");
}
function hostsDrawCommand(page) {
  if (!hostsView.data) {
    page.querySelector(".hosts-command").innerHTML = "";
    return;
  }
  const command = hostsCommand();
  page.querySelector(".hosts-command").innerHTML =
    '<p class="meta">The same report in a terminal (<code>--json</code> for scripts):</p>' +
    commandGuideHTML(command, [command]);
}
