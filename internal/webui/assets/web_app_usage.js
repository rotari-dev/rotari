// The Usage page: the wall time, CPU core-hours, and GPU hours of job attempts, grouped by a
// tag key, project, script, stage, or job name, across the registered
// basedirs. It reads /api/usage, which returns what `rotari usage --json`
// prints for the same options (WEB-76); the page lays the report out and
// works out no figure of its own. Its choices are its URL's query
// parameters, which are the API's.
const usageView = {
  data: null,
  error: "",
  loading: false,
  sequence: 0,
  expanded: new Set(),
  projects: new Map(),
  projectErrors: [],
  runs: [],
  runError: "",
  notice: "",
  pickerSequence: 0,
};
const usageFieldKeys = [
  "project",
  "script",
  "stage",
  "job-name",
  "run-id",
  "job-id",
];
const usageWindows = [
  ["7d", "7 days"],
  ["30d", "30 days"],
  ["90d", "90 days"],
];
const usageDefaultSince = "30d";
const usageMetrics = [
  ["wall", "Wall time"],
  ["cpu", "CPU core-hours"],
  ["gpu", "GPU hours"],
];

function usageIsStatic() {
  return staticWithoutServer();
}
// usageChoices are the page's choices, read from its URL.
function usageChoices() {
  const params = new URLSearchParams(location.search);
  const run = params.get("run") || "";
  return {
    by: params.getAll("by").filter(Boolean),
    since: params.get("since") || (run ? "whole run" : usageDefaultSince),
    basedir: params.get("basedir") || "",
    project: params.get("project") || "",
    run,
    metric: usageMetrics.some(([key]) => key === params.get("metric"))
      ? params.get("metric")
      : "wall",
    success: params.get("success") === "true",
  };
}
function usageQuery(choices) {
  const params = new URLSearchParams();
  choices.by.forEach((key) => params.append("by", key));
  if (
    choices.since !== "whole run" &&
    (choices.run || choices.since !== usageDefaultSince)
  )
    params.set("since", choices.since);
  if (choices.basedir) params.set("basedir", choices.basedir);
  if (choices.project) params.set("project", choices.project);
  if (choices.run) params.set("run", choices.run);
  if (choices.success) params.set("success", "true");
  return params;
}
function usageWriteURL(choices) {
  const params = usageQuery(choices);
  if (choices.metric !== "wall") params.set("metric", choices.metric);
  const query = params.toString();
  history.replaceState(
    null,
    "",
    location.pathname + (query ? "?" + query : "") + location.hash,
  );
}
// usageWall writes seconds as the CLI's WALL column does (formatUsageWall
// in cmd/rotari/usage.go): 31h20m, 5m03s, or 12s, with * while running.
function usageWall(seconds, running) {
  const total = Math.floor(seconds);
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const value =
    hours > 0
      ? hours + "h" + String(minutes).padStart(2, "0") + "m"
      : minutes > 0
        ? minutes + "m" + String(total % 60).padStart(2, "0") + "s"
        : total + "s";
  return value + (running ? "*" : "");
}
function usageGPUHours(hours) {
  return hours === null || hours === undefined ? "-" : hours.toFixed(1);
}
function usageMetricSegments(metric) {
  if (metric === "cpu")
    return [
      ["ok", "succeeded", (group) => group.succeeded_cpu_hours],
      ["bad", "failed", (group) => group.failed_cpu_hours],
      [
        "off",
        "cancelled, running, or unknown",
        (group) => group.other_cpu_hours,
      ],
    ];
  if (metric === "gpu")
    return [
      ["ok", "succeeded", (group) => group.succeeded_gpu_hours],
      ["bad", "failed", (group) => group.failed_gpu_hours],
      [
        "off",
        "cancelled, running, or unknown",
        (group) => group.other_gpu_hours,
      ],
    ];
  return [
    ["ok", "succeeded", (group) => group.succeeded_wall_seconds / 3600],
    ["bad", "failed", (group) => group.failed_wall_seconds / 3600],
    [
      "off",
      "cancelled, running, or unknown",
      (group) => group.other_wall_seconds / 3600,
    ],
  ];
}
function usageMetricHours(group, metric) {
  if (metric === "cpu") return group.cpu_hours;
  if (metric === "gpu") return group.gpu_hours;
  return group.wall_seconds / 3600;
}
function usageMetricLabel(metric) {
  return usageMetrics.find(([key]) => key === metric)?.[1] || "Wall time";
}
function usageMetricUnit(metric) {
  return metric === "cpu"
    ? "CPU core-hours"
    : metric === "gpu"
      ? "GPU hours"
      : "wall hours";
}
function usageCount(count, noun) {
  return count + " " + noun + (count === 1 ? "" : "s");
}
function usageKeyLabel(key) {
  return key === "job-name"
    ? "job name"
    : key === "run-id"
      ? "run ID"
      : key === "job-id"
        ? "job ID"
        : key;
}
function usageGroupKey(report, group) {
  return JSON.stringify(report.by.map((key) => group.by?.[key] ?? ""));
}
// usageBasedir is the registered basedir an attempt's state directory is.
function usageBasedir(path) {
  return registeredBasedirs.find((entry) => entry.path === path);
}
function usageAttemptURL(attempt, includeJob = true) {
  const entry = usageBasedir(attempt.basedir);
  if (!entry) return "";
  return basedirURL(
    entry.id,
    "/project/" +
      encodeURIComponent(attempt.project) +
      "/run/" +
      encodeURIComponent(attempt.run_id) +
      (includeJob ? "?job_id=" + encodeURIComponent(attempt.job_id) : ""),
  );
}
function usageRunEntry(project) {
  const matches = usageView.projects.get(project) || [];
  const choices = usageChoices();
  const selected = choices.basedir
    ? matches.filter((entry) => entry.id === choices.basedir)
    : matches;
  return selected.length === 1 ? selected[0] : null;
}
async function usageLoadProjects(sequence) {
  const choices = usageChoices();
  const entries = registeredBasedirs.filter(
    (entry) =>
      !entry.missing && (!choices.basedir || entry.id === choices.basedir),
  );
  const results = await Promise.all(
    entries.map(async (entry) => {
      try {
        const response = await fetch(
          "/api/projects?basedir_id=" + encodeURIComponent(entry.id),
        );
        if (!response.ok)
          throw new Error(
            (await response.text()).trim() || response.statusText,
          );
        const data = await response.json();
        return { entry, projects: data.projects || [], error: "" };
      } catch (error) {
        return { entry, projects: [], error: error.message };
      }
    }),
  );
  if (sequence !== usageView.pickerSequence) return;
  const projects = new Map();
  usageView.projectErrors = [];
  results.forEach(({ entry, projects: names, error }) => {
    if (error) {
      usageView.projectErrors.push(basedirLabelText(entry) + ": " + error);
      return;
    }
    names.forEach((name) => {
      const matches = projects.get(name) || [];
      matches.push(entry);
      projects.set(name, matches);
    });
  });
  usageView.projects = projects;
}
async function usageLoadRuns(sequence) {
  const choices = usageChoices();
  usageView.runs = [];
  usageView.runError = "";
  if (!choices.project) return;
  const entry = usageRunEntry(choices.project);
  if (!entry) {
    if ((usageView.projects.get(choices.project) || []).length > 1)
      usageView.runError =
        "Choose a state directory to choose one of this project's runs.";
    return;
  }
  try {
    const response = await fetch(
      basedirURL(
        entry.id,
        "/api/project?project_name=" + encodeURIComponent(choices.project),
      ),
    );
    if (!response.ok)
      throw new Error((await response.text()).trim() || response.statusText);
    const project = await response.json();
    if (sequence !== usageView.pickerSequence) return;
    usageView.runs = project.runs || [];
  } catch (error) {
    if (sequence !== usageView.pickerSequence) return;
    usageView.runError = error.message;
  }
}
async function usageLoadPickers() {
  const sequence = ++usageView.pickerSequence;
  await usageLoadProjects(sequence);
  if (sequence !== usageView.pickerSequence) return;
  await usageLoadRuns(sequence);
  if (sequence !== usageView.pickerSequence) return;
  const page = document.querySelector(".usage-page");
  if (page) usageDrawControls(page);
}

function renderUsagePage() {
  setCrumbs([["Usage"]], "");
  document.getElementById("page-title").textContent = "Usage";
  document.getElementById("summary").textContent =
    "Wall time, CPU core-hours, and GPU hours of job attempts across every registered state directory.";
  const app = document.getElementById("app");
  if (app.querySelector(".usage-page")) return;
  if (usageIsStatic()) {
    app.innerHTML =
      '<div class="usage-page"><div class="empty">Usage needs the rotari web server; a static export has no Usage page. Run <code>rotari usage</code> instead.</div></div>';
    return;
  }
  app.innerHTML =
    '<div class="usage-page"><div class="usage-problems"></div>' +
    '<form class="usage-controls" aria-label="Usage options">' +
    '<label>Group by <select class="usage-by-first"></select></label>' +
    '<label>then <select class="usage-by-second"></select></label>' +
    '<label>Window <select class="usage-since"></select></label>' +
    '<label>Measure <select class="usage-metric"></select></label>' +
    '<input class="usage-since-custom" type="text" placeholder="such as 14d or 36h" aria-label="Custom window" hidden>' +
    "<label>State directory " +
    idIconSelectHTML("basedir", '<select class="usage-basedir"></select>') +
    "</label>" +
    "<label>Project " +
    idIconSelectHTML("project", '<select class="usage-project"></select>') +
    '<input class="usage-project-fallback" type="search" placeholder="project name" autocomplete="off" hidden></label>' +
    '<label class="usage-run-label" hidden>Run ' +
    idIconSelectHTML("run", '<select class="usage-run"></select>') +
    "</label>" +
    '<label class="usage-success-label"><input class="usage-success" type="checkbox"> successful attempts only</label>' +
    "</form>" +
    '<div class="usage-status"><span class="usage-computed" role="status"></span>' +
    '<button type="button" class="usage-refresh">Refresh</button></div>' +
    '<div class="usage-error"></div>' +
    pageLoadingHTML("Computing usage…", "report-loading") +
    '<section class="report-panel usage-chart-panel" aria-label="Usage by group"><div class="table-bar"><h2 class="usage-chart-title">Usage</h2></div>' +
    '<div class="usage-chart"></div><div class="usage-legend"></div></section>' +
    '<section class="report-panel usage-table-panel" aria-label="Usage table"><div class="usage-table"></div></section>' +
    '<div class="usage-command"></div></div>';
  const page = app.querySelector(".usage-page");
  usageView.data = null;
  usageView.error = "";
  usageView.expanded = new Set();
  usageBindControls(page);
  usageDrawControls(page);
  usageLoadPickers();
  usageLoad(false);
}
function usageBindControls(page) {
  const update = (change) => {
    const choices = usageChoices();
    if (!choices.by.length && usageView.data) choices.by = usageView.data.by;
    change(choices);
    usageWriteURL(choices);
    usageView.expanded = new Set();
    usageLoad(false);
  };
  page.querySelector(".usage-controls").onsubmit = (event) =>
    event.preventDefault();
  page.querySelector(".usage-by-first").onchange = (event) =>
    update((choices) => {
      const second = choices.by[1];
      choices.by = [event.target.value];
      if (second && second !== event.target.value) choices.by.push(second);
    });
  page.querySelector(".usage-by-second").onchange = (event) =>
    update((choices) => {
      choices.by = [choices.by[0]];
      if (event.target.value) choices.by.push(event.target.value);
    });
  page.querySelector(".usage-since").onchange = (event) => {
    const custom = page.querySelector(".usage-since-custom");
    if (event.target.value === "custom") {
      custom.hidden = false;
      custom.focus();
      return;
    }
    custom.hidden = true;
    update((choices) => (choices.since = event.target.value));
  };
  page.querySelector(".usage-since-custom").onchange = (event) => {
    const value = event.target.value.trim();
    if (value) update((choices) => (choices.since = value));
  };
  page.querySelector(".usage-basedir").onchange = async (event) => {
    const choices = usageChoices();
    const previousProject = choices.project;
    choices.basedir = event.target.value;
    choices.run = "";
    if (choices.since === "whole run") choices.since = usageDefaultSince;
    usageWriteURL(choices);
    usageView.notice = "";
    await usageLoadPickers();
    if (
      previousProject &&
      usageView.projectErrors.length === 0 &&
      !(usageView.projects.get(previousProject) || []).length
    ) {
      choices.project = "";
      usageView.notice =
        "Project " +
        previousProject +
        " is not in the selected state directory; reset to All projects.";
      usageWriteURL(choices);
    }
    usageLoad(false);
  };
  page.querySelector(".usage-project").onchange = (event) =>
    update((choices) => {
      choices.project = event.target.value;
      choices.run = "";
      if (choices.since === "whole run") choices.since = usageDefaultSince;
      usageLoadPickers();
    });
  page.querySelector(".usage-project-fallback").onchange = (event) =>
    update((choices) => {
      choices.project = event.target.value.trim();
      choices.run = "";
      if (choices.since === "whole run") choices.since = usageDefaultSince;
      usageLoadPickers();
    });
  page.querySelector(".usage-run").onchange = (event) =>
    update((choices) => {
      choices.run = event.target.value;
      choices.since = choices.run ? "whole run" : usageDefaultSince;
    });
  page.querySelector(".usage-success").onchange = (event) =>
    update((choices) => (choices.success = event.target.checked));
  page.querySelector(".usage-metric").onchange = (event) =>
    update((choices) => (choices.metric = event.target.value));
  page.querySelector(".usage-refresh").onclick = () => usageLoad(true);
  page.querySelector(".usage-table").addEventListener("click", (event) => {
    const button = event.target.closest(".usage-expand");
    if (!button) return;
    const key = button.dataset.group;
    if (usageView.expanded.has(key)) usageView.expanded.delete(key);
    else usageView.expanded.add(key);
    usageDrawTable(page);
  });
}
async function usageFetch(choices, refresh) {
  const params = usageQuery(choices);
  params.set("attempts", "true");
  if (refresh) params.set("refresh", "true");
  const response = await fetch("/api/usage?" + params);
  if (!response.ok)
    throw new Error((await response.text()).trim() || response.statusText);
  return response.json();
}
// usageLoad asks for the URL's report. Without a grouping it groups by the
// first tag key found in the window, or else by project, and writes that
// choice to the URL; the server keeps the scan, so the second request
// reads nothing again.
async function usageLoad(refresh) {
  const page = document.querySelector(".usage-page");
  if (!page) return;
  const choices = usageChoices();
  const defaulted = !choices.by.length;
  if (defaulted) choices.by = ["project"];
  const sequence = ++usageView.sequence;
  usageView.loading = true;
  usageDrawStatus(page);
  let data = null;
  let error = "";
  try {
    data = await usageFetch(choices, refresh);
    if (defaulted && data.tag_keys.length) {
      choices.by = [data.tag_keys[0]];
      data = await usageFetch(choices, false);
    }
  } catch (failure) {
    error = failure.message;
  }
  if (sequence !== usageView.sequence) return;
  if (defaulted && data) usageWriteURL(choices);
  usageView.loading = false;
  usageView.data = data;
  usageView.error = error;
  usageDraw();
}

function usageDraw() {
  const page = document.querySelector(".usage-page");
  if (!page) return;
  usageDrawControls(page);
  usageDrawProblems(page);
  usageDrawStatus(page);
  usageDrawChart(page);
  usageDrawTable(page);
  usageDrawCommand(page);
}
// usageOptions is a select's options from [value, label] pairs; a third
// element is the idIconHTML parts of the basedir, project, or run whose
// identicon the option shows (idIconSelectHTML).
function usageOptions(values, selected) {
  return values
    .map(
      ([value, label, icon]) =>
        '<option value="' +
        esc(value) +
        '"' +
        (icon === undefined ? "" : idIconData(...icon)) +
        (value === selected ? " selected" : "") +
        ">" +
        esc(label) +
        "</option>",
    )
    .join("");
}
// usageKeyOptions offers the tag keys found in the window, then the job
// fields, keeping a chosen key that is neither.
function usageKeyOptions(selected, exclude) {
  const tags = [...(usageView.data?.tag_keys || [])];
  if (
    selected &&
    !tags.includes(selected) &&
    !usageFieldKeys.includes(selected)
  )
    tags.push(selected);
  const group = (label, keys) => {
    const options = keys
      .filter((key) => key !== exclude)
      .map((key) => [key, usageKeyLabel(key)]);
    return options.length
      ? '<optgroup label="' +
          label +
          '">' +
          usageOptions(options, selected) +
          "</optgroup>"
      : "";
  };
  return group("Tags", tags) + group("Job fields", usageFieldKeys);
}
function usageDrawControls(page) {
  const choices = usageChoices();
  const by = choices.by.length ? choices.by : usageView.data?.by || [];
  const first = page.querySelector(".usage-by-first");
  first.innerHTML = usageKeyOptions(by[0] || "project", "");
  first.value = by[0] || "project";
  const second = page.querySelector(".usage-by-second");
  second.innerHTML =
    '<option value="">none</option>' + usageKeyOptions(by[1] || "", by[0]);
  second.value = by[1] || "";
  const windows = [
    ...(choices.run ? [["whole run", "Whole run"]] : []),
    ...usageWindows,
    ["custom", "Custom…"],
  ];
  const preset = windows.some(([value]) => value === choices.since);
  page.querySelector(".usage-since").innerHTML = usageOptions(
    windows,
    preset ? choices.since : "custom",
  );
  const custom = page.querySelector(".usage-since-custom");
  if (!preset) {
    custom.hidden = false;
    custom.value = choices.since;
  } else if (document.activeElement !== custom) custom.hidden = true;
  const basedirs = registeredBasedirs.filter(
    (entry) => !entry.missing || entry.id === choices.basedir,
  );
  page.querySelector(".usage-basedir").innerHTML = usageOptions(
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
  const project = page.querySelector(".usage-project");
  const fallback = page.querySelector(".usage-project-fallback");
  const projectsFailed = usageView.projectErrors.length > 0;
  project.hidden = projectsFailed;
  fallback.hidden = !projectsFailed;
  if (projectsFailed) {
    if (document.activeElement !== fallback) fallback.value = choices.project;
  } else {
    const projectOptions = [
      ["", "All projects"],
      ...[...usageView.projects.entries()]
        .sort(([left], [right]) => left.localeCompare(right))
        .map(([name, entries]) => [
          name,
          name +
            (entries.length > 1
              ? " (" + entries.length + " state directories)"
              : ""),
          // Same-named projects of several basedirs have no one icon.
          entries.length === 1 ? [basedirIconKey(entries[0]), name] : undefined,
        ]),
    ];
    if (choices.project && !usageView.projects.has(choices.project))
      projectOptions.push([choices.project, choices.project + " (not found)"]);
    project.innerHTML = usageOptions(projectOptions, choices.project);
    if (document.activeElement !== project) project.value = choices.project;
  }
  const runLabel = page.querySelector(".usage-run-label");
  const runSelect = page.querySelector(".usage-run");
  runLabel.hidden = !choices.project;
  const runEntry = usageRunEntry(choices.project);
  const runIcon = (runID) =>
    runEntry ? [basedirIconKey(runEntry), choices.project, runID] : undefined;
  const runOptions = [
    ["", "All runs"],
    ...usageView.runs.map((run) => [
      run.run_id,
      (run.run_name ? run.run_name + " — " : "") +
        run.run_id +
        (run.started_at ? " (" + run.started_at + ")" : ""),
      runIcon(run.run_id),
    ]),
  ];
  if (choices.run && !usageView.runs.some((run) => run.run_id === choices.run))
    runOptions.push([
      choices.run,
      choices.run + " (not found)",
      runIcon(choices.run),
    ]);
  runSelect.innerHTML = usageOptions(runOptions, choices.run);
  runSelect.disabled = !runEntry || !!usageView.runError;
  page.querySelector(".usage-success").checked = choices.success;
  page.querySelector(".usage-metric").innerHTML = usageOptions(
    usageMetrics,
    choices.metric,
  );
  page.querySelector(".usage-metric").value = choices.metric;
  syncIdIconSelects(page);
}
// usageDrawProblems names the registered basedirs the report could not
// read, as the Activity page does.
function usageDrawProblems(page) {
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
  usageView.projectErrors.forEach((error) =>
    problems.push(
      '<div class="usage-notice">Could not list projects: ' +
        esc(error) +
        ". Project names can be entered manually.</div>",
    ),
  );
  if (usageView.runError)
    problems.push(
      '<div class="usage-notice">' + esc(usageView.runError) + "</div>",
    );
  if (usageView.notice)
    problems.push(
      '<div class="usage-notice">' + esc(usageView.notice) + "</div>",
    );
  (usageView.data?.warnings || []).forEach((warning) =>
    problems.push('<div class="usage-notice">' + esc(warning) + "</div>"),
  );
  page.querySelector(".usage-problems").innerHTML = problems.join("");
}
function usageDrawStatus(page) {
  const status = page.querySelector(".usage-computed");
  const data = usageView.data;
  reportShowLoading(page, usageView.loading, Boolean(data));
  // Without a report to show, the loading mark says what the page waits for.
  if (usageView.loading) status.textContent = data ? "Computing usage…" : "";
  else if (data)
    status.textContent =
      "Computed " +
      formatClock(data.computed_at) +
      " from " +
      usageCount(data.total.runs, "run") +
      " in " +
      usageCount(data.total.projects, "project") +
      (data.run_id
        ? ", run " + data.run_id + " (" + data.since + ")"
        : ", attempts started within " + data.since) +
      ".";
  else status.textContent = "";
  page.querySelector(".usage-refresh").disabled = usageView.loading;
  page.querySelector(".usage-error").innerHTML = usageView.error
    ? '<div class="empty error">' + esc(usageView.error) + "</div>"
    : "";
}
// usageBar is one group's bar: outcome segments of the selected measure.
function usageBar(group, scale, metric, segments) {
  let x = 0;
  const rects = segments
    .map(([tone, label, value]) => {
      const hours = value(group);
      if (!(hours > 0) || !(scale > 0)) return "";
      const width = (hours / scale) * 1000;
      const rect =
        '<rect class="usage-segment usage-segment-' +
        tone +
        '" x="' +
        x.toFixed(2) +
        '" y="0" width="' +
        width.toFixed(2) +
        '" height="10"><title>' +
        esc(label) +
        ": " +
        hours.toFixed(1) +
        " " +
        usageMetricUnit(metric) +
        "</title></rect>";
      x += width;
      return rect;
    })
    .join("");
  return (
    '<svg class="usage-bar" viewBox="0 0 1000 10" preserveAspectRatio="none" aria-hidden="true">' +
    rects +
    "</svg>"
  );
}
function usageBarText(group, metric) {
  const notes = [usageCount(group.attempts, "attempt")];
  if (group.failed) notes.push(group.failed + " failed");
  if (group.unmeasured) notes.push(group.unmeasured + " unmeasured");
  if (metric === "cpu" && group.cpu_unknown_jobs)
    notes.push(
      usageCount(group.cpu_unknown_jobs, "job") +
        " CPU counts unknown, " +
        usageWall(group.cpu_unknown_wall_seconds, false) +
        " wall omitted",
    );
  if (metric === "gpu" && group.gpu_unknown_jobs)
    notes.push(
      usageCount(group.gpu_unknown_jobs, "job") +
        " GPU counts unknown, " +
        usageWall(group.gpu_unknown_wall_seconds, false) +
        " wall omitted",
    );
  const hours = usageMetricHours(group, metric);
  return (
    '<span class="usage-hours">' +
    (hours === null ? "-" : hours.toFixed(1) + " h") +
    (group.running ? "*" : "") +
    '</span> <span class="meta">(' +
    esc(notes.join(", ")) +
    ")</span>"
  );
}
function usageGroupLabel(report, group) {
  return report.by
    .map((key) => usageGroupValue(report, group, key))
    .join(" / ");
}
function usageGroupHref(report, group) {
  const attempt = group.attempt_list?.[0];
  if (
    !attempt ||
    !report.by.some((key) => key === "run-id" || key === "job-id")
  )
    return "";
  return usageAttemptURL(attempt, report.by.includes("job-id"));
}
function usageGroupValue(report, group, key) {
  const value = group.by?.[key] ?? "";
  const attempt = group.attempt_list?.[0];
  if (key === "run-id" && attempt?.run_name)
    return attempt.run_name + " (" + value + ")";
  if (key === "job-id" && attempt?.job_name)
    return attempt.job_name + " (" + value + ")";
  return value;
}
// usageGroupIconHTML is the identicon of a group's project or run, and
// empty for the other keys, or when the group's attempts come from more than
// one basedir and project: it groups by name, and same-named projects or
// runs elsewhere have icons of their own.
function usageGroupIconHTML(group, key) {
  if (key !== "project" && key !== "run-id") return "";
  const [first, ...rest] = group.attempt_list || [];
  if (
    !first ||
    rest.some(
      (attempt) =>
        attempt.basedir !== first.basedir || attempt.project !== first.project,
    )
  )
    return "";
  return key === "project"
    ? idIconHTML("project", first.basedir, first.project)
    : idIconHTML("run", first.basedir, first.project, first.run_id);
}
// usageGroupLabelHTML is usageGroupLabel with the identicons.
function usageGroupLabelHTML(report, group) {
  return report.by
    .map(
      (key) =>
        usageGroupIconHTML(group, key) +
        esc(usageGroupValue(report, group, key)),
    )
    .join(" / ");
}
// usageGroupValueHTML is a group's value in the table: a project or run
// with its identicon, and a run or job as a link to it.
function usageGroupValueHTML(data, group, by, href) {
  const icon = usageGroupIconHTML(group, by);
  const value = icon + esc(usageGroupValue(data, group, by));
  if (href && (by === "run-id" || by === "job-id"))
    return (
      '<a class="usage-group-link" href="' + esc(href) + '">' + value + "</a>"
    );
  return icon ? "<span>" + value + "</span>" : value;
}
function usageDrawChart(page) {
  const data = usageView.data;
  const chart = page.querySelector(".usage-chart");
  const legend = page.querySelector(".usage-legend");
  const metric = usageChoices().metric;
  const segments = usageMetricSegments(metric);
  page.querySelector(".usage-chart-panel").hidden = !data;
  if (!data) return;
  page.querySelector(".usage-chart-title").textContent =
    usageMetricLabel(metric) +
    " by " +
    data.by.map(usageKeyLabel).join(" and ");
  if (!data.groups.length) {
    chart.innerHTML =
      '<div class="empty">No started attempts matched ' +
      (data.run_id
        ? "in run " + esc(data.run_id) + "."
        : "in the selected projects (started within " +
          esc(data.since) +
          ").") +
      "</div>";
    legend.innerHTML = "";
    return;
  }
  const sum = (group) =>
    segments.reduce((total, [, , value]) => total + value(group), 0);
  const scale = Math.max(...data.groups.map(sum));
  chart.innerHTML = data.groups
    .map((group) => {
      const label = usageGroupLabel(data, group);
      const href = usageGroupHref(data, group);
      return (
        '<div class="usage-row" data-group="' +
        esc(usageGroupKey(data, group)) +
        '"><span class="usage-label" title="' +
        esc(label) +
        '">' +
        (href
          ? '<a class="usage-group-link" href="' +
            esc(href) +
            '">' +
            usageGroupLabelHTML(data, group) +
            "</a>"
          : usageGroupLabelHTML(data, group)) +
        '</span><span class="usage-plot">' +
        usageBar(group, scale, metric, segments) +
        '</span><span class="usage-value">' +
        usageBarText(group, metric) +
        "</span></div>"
      );
    })
    .join("");
  legend.innerHTML =
    segments
      .map(
        ([tone, label]) =>
          '<span class="usage-legend-item"><span class="usage-swatch usage-swatch-' +
          tone +
          '" aria-hidden="true"></span>' +
          esc(label) +
          " " +
          usageMetricUnit(metric) +
          "</span>",
      )
      .join("") +
    (metric !== "wall"
      ? '<span class="usage-legend-item">Unknown counts and their wall time are listed, not plotted.</span>'
      : "") +
    (data.total.running
      ? '<span class="usage-legend-item">* includes running attempts measured up to now</span>'
      : "") +
    usageEstimatedEndsNote(data, "span", "usage-legend-item");
}
// usageEstimatedEndsNote says how many attempts recorded no end and were
// measured up to their run's end, in a tag element of class className.
function usageEstimatedEndsNote(data, tag, className) {
  const count = data.total.estimated_ends;
  if (!count) return "";
  return (
    "<" +
    tag +
    ' class="' +
    className +
    '">' +
    esc(usageCount(count, "attempt")) +
    " recorded no end and " +
    (count === 1 ? "is" : "are") +
    " measured up to the end of " +
    (count === 1 ? "its run" : "their runs") +
    "</" +
    tag +
    ">"
  );
}
function usageAttemptsTable(group) {
  const rows = (group.attempt_list || [])
    .map((attempt) => {
      const url = usageAttemptURL(attempt);
      const job =
        attempt.job_name && attempt.job_name !== attempt.job_id
          ? attempt.job_id + " (" + attempt.job_name + ")"
          : attempt.job_id;
      const gpus =
        attempt.gpus === null
          ? "-"
          : attempt.gpus +
            (attempt.gpus_source ? " (" + attempt.gpus_source + ")" : "");
      const cpus =
        attempt.cpus === null
          ? "-"
          : attempt.cpus +
            (attempt.cpus_source ? " (" + attempt.cpus_source + ")" : "");
      return (
        "<tr><td><span>" +
        idIconHTML("project", attempt.basedir, attempt.project) +
        esc(attempt.project) +
        '</span></td><td class="mono"><span>' +
        idIconHTML("run", attempt.basedir, attempt.project, attempt.run_id) +
        esc(
          attempt.run_name
            ? attempt.run_name + " (" + attempt.run_id + ")"
            : attempt.run_id,
        ) +
        "</span></td><td>" +
        (url
          ? '<a class="link usage-attempt-link" href="' +
            esc(url) +
            '">' +
            esc(job) +
            "</a>"
          : esc(job)) +
        '</td><td class="mono">' +
        esc(attempt.attempt_id) +
        '</td><td class="time-cell">' +
        esc(formatDateTime(attempt.started_at)) +
        '</td><td class="usage-number">' +
        (attempt.unmeasured
          ? '<span class="error" title="' +
            esc(attempt.unmeasured) +
            '">unmeasured: ' +
            esc(attempt.unmeasured) +
            "</span>"
          : usageWall(attempt.wall_seconds, attempt.outcome === "running") +
            (attempt.end_estimated
              ? ' <span class="meta" title="No end was recorded; measured up to the run\'s end">to run end</span>'
              : "")) +
        '</td><td class="usage-number">' +
        esc(cpus) +
        '</td><td class="usage-number">' +
        usageGPUHours(attempt.cpu_hours) +
        '</td><td class="usage-number">' +
        esc(gpus) +
        '</td><td class="usage-number">' +
        usageGPUHours(attempt.gpu_hours) +
        "</td><td>" +
        statusPill(attempt.outcome) +
        "</td></tr>"
      );
    })
    .join("");
  return (
    '<div class="usage-attempts-scroll"><table class="runs usage-attempts"><thead><tr><th>Project</th><th>Run</th><th>Job</th><th>Attempt</th><th>Started</th><th>Wall</th><th>CPUs</th><th>CPU core-hours</th><th>GPUs</th><th>GPU hours</th><th>Outcome</th></tr></thead><tbody>' +
    rows +
    "</tbody></table></div>"
  );
}
function usageCells(group) {
  return (
    '<td class="usage-number">' +
    group.jobs +
    '</td><td class="usage-number">' +
    group.attempts +
    (group.unmeasured ? " (" + group.unmeasured + " unmeasured)" : "") +
    '</td><td class="usage-number">' +
    group.failed +
    '</td><td class="usage-number">' +
    usageWall(group.wall_seconds, group.running) +
    '</td><td class="usage-number">' +
    usageGPUHours(group.cpu_hours) +
    '</td><td class="usage-number">' +
    usageCount(group.cpu_unknown_jobs, "job") +
    '</td><td class="usage-number">' +
    usageGPUHours(group.gpu_hours) +
    '</td><td class="usage-number">' +
    usageCount(group.gpu_unknown_jobs, "job") +
    "</td>"
  );
}
// usageDrawTable is the CLI's table, one row per group with its attempts
// a click away, then the total.
function usageDrawTable(page) {
  const data = usageView.data;
  const container = page.querySelector(".usage-table");
  if (!data || !data.groups.length) {
    container.innerHTML = "";
    return;
  }
  const width = data.by.length + 8;
  const rows = data.groups
    .map((group) => {
      const key = usageGroupKey(data, group);
      const expanded = usageView.expanded.has(key);
      const href = usageGroupHref(data, group);
      return (
        '<tr class="usage-group" data-group="' +
        esc(key) +
        '">' +
        data.by
          .map(
            (by, index) =>
              "<td>" +
              (index === 0
                ? '<span class="usage-group-name"><button type="button" class="usage-expand" data-group="' +
                  esc(key) +
                  '" aria-expanded="' +
                  expanded +
                  '" aria-label="' +
                  (expanded ? "Hide" : "Show") +
                  ' attempts"></button>' +
                  usageGroupValueHTML(data, group, by, href) +
                  "</span>"
                : usageGroupValueHTML(data, group, by, href)) +
              "</td>",
          )
          .join("") +
        usageCells(group) +
        "</tr>" +
        (expanded
          ? '<tr class="usage-attempts-row"><td colspan="' +
            width +
            '">' +
            usageAttemptsTable(group) +
            "</td></tr>"
          : "")
      );
    })
    .join("");
  container.innerHTML =
    '<div class="table-bar"><h2>Groups</h2><span class="meta">' +
    usageCount(data.groups.length, "group") +
    "</span></div>" +
    '<div class="usage-table-scroll"><table class="runs usage-groups"><thead><tr>' +
    data.by.map((key) => "<th>" + esc(usageKeyLabel(key)) + "</th>").join("") +
    '<th class="usage-number">Jobs</th><th class="usage-number">Attempts</th><th class="usage-number">Failed</th><th class="usage-number" title="Time from start to end, added up over the attempts">Wall</th><th class="usage-number" title="Wall time × the CPUs recorded as allocated, not how busy they were">CPU core-hours</th><th class="usage-number" title="Jobs with no recorded CPU count, which are in no core-hours">CPU unknown</th><th class="usage-number" title="Wall time × the GPUs recorded as allocated, not how busy they were">GPU hours</th><th class="usage-number" title="Attempts with no recorded GPU count, which are in no GPU hours">GPU unknown</th></tr></thead><tbody>' +
    rows +
    '</tbody><tfoot><tr class="usage-total"><th>total</th>' +
    "<td></td>".repeat(data.by.length - 1) +
    usageCells(data.total) +
    "</tr></tfoot></table></div>" +
    (data.total.running
      ? '<p class="meta">* includes running attempts measured up to now</p>'
      : "") +
    usageEstimatedEndsNote(data, "p", "meta");
}
// usageCommand is the rotari usage command that prints the page's table.
function usageCommand(data) {
  const choices = usageChoices();
  const words = ["rotari usage"];
  data.by.forEach((key) => words.push("--by " + shellQuote(key)));
  if (choices.run) words.push("--run-id " + shellQuote(choices.run));
  if (data.since !== usageDefaultSince && data.since !== "whole run")
    words.push("--since " + shellQuote(data.since));
  const entry = registeredBasedirs.find((item) => item.id === choices.basedir);
  if (entry) words.push("-b " + shellQuote(entry.path));
  if (choices.success) words.push("--success");
  if (choices.project)
    words.push("--project-name " + shellQuote(choices.project));
  return words.join(" ");
}
function usageDrawCommand(page) {
  const data = usageView.data;
  if (!data) {
    page.querySelector(".usage-command").innerHTML = "";
    return;
  }
  const command = usageCommand(data);
  page.querySelector(".usage-command").innerHTML =
    '<p class="meta">The same table in a terminal (add <code>--attempts</code> to list each group\'s attempts):</p>' +
    commandGuideHTML(command, [command]);
}

// The queue's duration estimates (WEB-78): /api/queue-estimates estimates
// each queued job from the basedir's successful history, as run --dry-run
// does. A project page renders whenever its state changes, so the answers
// are kept by project and fetched again only when the queue or the
// project's runs change or the answer is a minute old; a run that finished
// since asks the server to read the history again.
const queueEstimateCache = new Map();
const queueEstimateTTL = 60000;
function queueEstimateEntry(queue) {
  if (usageIsStatic()) return null;
  const key = mountedBasedirID + "\0" + queue.project_name;
  const commands = JSON.stringify(queue.queue.commands || []);
  const runs = (queue.runs || [])
    .map((run) => run.run_id + ":" + (run.finished_at || ""))
    .join(",");
  let entry = queueEstimateCache.get(key);
  const stale =
    !entry ||
    entry.commands !== commands ||
    entry.runs !== runs ||
    (!entry.loading && Date.now() - entry.at > queueEstimateTTL);
  if (stale) {
    const refresh = !!entry && entry.runs !== runs;
    entry = {
      commands,
      runs,
      at: Date.now(),
      loading: true,
      data: entry && entry.commands === commands ? entry.data : null,
      error: "",
    };
    queueEstimateCache.set(key, entry);
    void queueEstimatesLoad(queue.project_name, entry, refresh);
  }
  return entry;
}
async function queueEstimatesLoad(project, entry, refresh) {
  try {
    const response = await fetch(
      "/api/queue-estimates?project_name=" +
        encodeURIComponent(project) +
        (refresh ? "&refresh=true" : ""),
    );
    if (!response.ok)
      throw new Error((await response.text()).trim() || response.statusText);
    entry.data = await response.json();
    entry.error = "";
  } catch (error) {
    entry.error = error.message;
  }
  entry.loading = false;
  entry.at = Date.now();
  queueEstimatesPatch(project, entry);
}
// queueEstimatesPatch writes arrived estimates into a shown queue in place,
// so an edit in progress in the queue's editors survives.
function queueEstimatesPatch(project, entry) {
  const section = document.querySelector(".web-queue-commands");
  if (!section || section.dataset.project !== project) return;
  section.querySelectorAll(".queue-estimate[data-job-id]").forEach((cell) => {
    cell.innerHTML = queueEstimateHTML(entry, cell.dataset.jobId);
  });
  const total = section.querySelector(".queue-estimate-total");
  if (total) total.innerHTML = queueEstimateTotalHTML(entry);
}
// queueJobEstimates are a queued job's task estimates: the job's own, or
// each task's for an array.
function queueJobEstimates(data, jobID) {
  return (data.jobs || []).filter(
    (job) => job.job_id === jobID || job.array_group === jobID,
  );
}
function queueEstimateHTML(entry, jobID) {
  if (!entry) return "-";
  if (!entry.data) return entry.loading ? "…" : "-";
  const jobs = queueJobEstimates(entry.data, jobID);
  const estimates = jobs.map((job) => job.estimate);
  if (!jobs.length || estimates.some((estimate) => !estimate))
    return '<span class="meta" title="No successful attempt of this script in the basedir\'s history">no history</span>';
  const medians = estimates.map((estimate) => estimate.median_seconds);
  const low = Math.min(...medians);
  const high = Math.max(...medians);
  const median =
    low === high
      ? usageWall(low, false)
      : usageWall(low, false) + "–" + usageWall(high, false);
  if (estimates.length > 1)
    return (
      '<span class="queue-estimate-median">' +
      median +
      '</span><div class="meta">median per task, ' +
      estimates.length +
      " tasks</div>"
    );
  const estimate = estimates[0];
  return (
    '<span class="queue-estimate-median">' +
    median +
    '</span><div class="meta">' +
    usageWall(estimate.min_seconds, false) +
    "–" +
    usageWall(estimate.max_seconds, false) +
    '</div><div class="meta">' +
    usageCount(estimate.samples, "sample") +
    ", " +
    esc(estimate.match_level) +
    "</div>"
  );
}
function queueEstimateTotalHTML(entry) {
  if (!entry) return "";
  if (entry.error)
    return (
      '<span class="error">Estimates could not be read: ' +
      esc(entry.error) +
      "</span>"
    );
  const data = entry.data;
  if (!data) return entry.loading ? "Estimating durations…" : "";
  const total = data.total_estimate;
  return (
    (total
      ? "If every queued job runs" +
        (total.concurrency
          ? ", up to " + total.concurrency + " at a time"
          : " at once") +
        ": about <strong>" +
        usageWall(total.seconds, false) +
        "</strong> (" +
        (total.method === "longest-job"
          ? "the longest job"
          : "the jobs' medians divided by " + total.concurrency) +
        ")."
      : "No total estimate: a queued job has no successful history.") +
    " Estimated from successful history read " +
    esc(formatClock(data.computed_at)) +
    "; a run skips jobs whose result it can carry." +
    queueEstimateUnreadableHTML(data.unreadable_runs || [])
  );
}
// queueEstimateUnreadableHTML says how many runs of the history could not be
// read, naming each with its reason in the hover text.
function queueEstimateUnreadableHTML(runs) {
  if (!runs.length) return "";
  const title = runs
    .map(
      (run) =>
        "run " +
        run.run_id +
        " of project " +
        run.project +
        " in " +
        run.basedir +
        ": " +
        run.error,
    )
    .join("\n");
  return (
    ' <span class="error" title="' +
    esc(title) +
    '">' +
    runs.length +
    (runs.length === 1 ? " run" : " runs") +
    " could not be read and " +
    (runs.length === 1 ? "is" : "are") +
    " left out.</span>"
  );
}
