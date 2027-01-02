const executorNames = __ROTARI_EXECUTORS__;
let registeredBasedirs = __ROTARI_BASEDIRS__;
const mountedBasedirID = (() => {
  const parts = location.pathname.split("/").filter(Boolean);
  return parts[0] === "_basedir" ? parts[1] : "";
})();
const mountedMasterID = mountedBasedirID.includes(".")
  ? mountedBasedirID.split(".")[0]
  : "";
const sidebarScrollKey =
  "rotari-sidebar-scroll:" +
  (registeredBasedirs.find((item) => item.current)?.id || mountedBasedirID);
// Status tones (ok, bad, run, warn, off) name a status's colour and icon.
// The table is statusTones in internal/webui/status.go, the Web UI's one
// status-to-colour rule; statusBase normalises a label the same way Go does.
// The Web UI writes dates in English whatever the browser's language, as
// all its other text is English; every client-side date goes through these.
const uiLocale = "en-US";
/** A local date and time as the server writes them, "2026-10-11 05:52:22". */
function formatDateTime(value) {
  const date = new Date(value);
  if (Number.isNaN(+date)) return "";
  const two = (number) => String(number).padStart(2, "0");
  return (
    date.getFullYear() +
    "-" +
    two(date.getMonth() + 1) +
    "-" +
    two(date.getDate()) +
    " " +
    formatClock(date)
  );
}
/** A local time of day, "05:52:22". */
function formatClock(value) {
  const date = new Date(value);
  const two = (number) => String(number).padStart(2, "0");
  return (
    two(date.getHours()) +
    ":" +
    two(date.getMinutes()) +
    ":" +
    two(date.getSeconds())
  );
}
/** A local date with English names, such as "Sun, Oct 11" or "October 2026". */
function formatDate(value, options) {
  return new Date(value).toLocaleDateString(uiLocale, options);
}
const statusTones = __ROTARI_STATUS_TONES__;
function statusBase(status) {
  let base = String(status).trim().toLowerCase();
  if (base.endsWith("...")) base = base.slice(0, -3).trim();
  const open = base.indexOf(" (");
  if (open >= 0 && base.endsWith(")")) base = base.slice(0, open);
  return base;
}
function statusTone(status) {
  return statusTones[statusBase(status)] || "off";
}
function statusColor(status) {
  return "var(--s-" + statusTone(status) + ")";
}
// A status pill: the label in its tone's colour, with its icon; a carried
// result keeps its tone and gets a dashed outline.
function statusPillClass(status) {
  return (
    "status-pill tone-" +
    statusTone(status) +
    (String(status).toLowerCase().includes("(carried)") ? " carried" : "")
  );
}
function statusPill(status, text = status) {
  return (
    '<span class="' + statusPillClass(status) + '">' + esc(text) + "</span>"
  );
}
// heartbeatWarningPill marks a running run whose coordinator, on another
// host, has stopped writing its heartbeat (runview.HeartbeatWarning). It
// proves nothing about the run, which the title says.
function heartbeatWarningPill(run) {
  if (!run.heartbeat_warning) {
    return "";
  }
  return (
    ' <span class="status-pill tone-warn heartbeat-warning" title="The run may have stopped, or its host may be unreachable or suspended; check on that host before recovering it.">' +
    esc(run.heartbeat_warning) +
    "</span>"
  );
}
function interruptionNotice(run) {
  if (!run.interruption) return "";
  return (
    '<div class="run-interruption" role="note"><span class="tone-warn">' +
    esc(run.interruption.message) +
    "</span><pre>" +
    esc(run.interruption.recovery) +
    "</pre></div>"
  );
}
// releasedNotice says what an incomplete run left behind, as rotari runs does.
function releasedNotice(run) {
  if (!run.released_label) return "";
  return '<div class="meta">' + esc(run.released_label) + "</div>";
}
// smokeBadge labels a smoke run (rotari run --smoke), which tried another
// project's run with shortened settings.
function smokeBadge(run) {
  if (!run.smoke) return "";
  return (
    '<span class="latest-badge smoke-badge" title="A trial of project ' +
    esc(run.smoke.source_project) +
    "'s run with shortened settings\">smoke</span>"
  );
}
// smokeVerdictHTML shows a smoke run's verdicts, as the CLI's completion
// does: whether every job passed, why each failed one failed, and the real
// run --then-run started.
function smokeVerdictHTML(run) {
  const smoke = run.smoke;
  if (!smoke) return "";
  const source = smoke.source_project;
  let verdict;
  if (smoke.read_error) {
    verdict = "the smoke record cannot be read: " + smoke.read_error;
  } else if (!smoke.finished && run.running) {
    verdict = "not judged yet; the trial is running";
  } else if (!smoke.finished) {
    verdict = "not judged: the run ended before its jobs were judged";
  } else {
    verdict = smoke.passed ? "passed" : "failed";
  }
  const lines = [];
  if (smoke.error) lines.push("Error: " + esc(smoke.error));
  (smoke.jobs || []).forEach((job) => {
    const details = [esc(job.status)];
    if (job.cause) details.push(esc(job.cause));
    let line =
      statusPill(
        job.passed ? "success" : "failed",
        job.passed ? "PASS" : "FAIL",
      ) +
      " " +
      esc(job.name || job.id) +
      ' <span class="mono">' +
      esc(job.id) +
      "</span> · " +
      details.join(" · ");
    if ((job.missing_written || []).length) {
      line +=
        "<br>wrote nothing matching: " +
        job.missing_written
          .map((item) => "<code>" + esc(item) + "</code>")
          .join(", ");
    }
    if (job.written_note) line += "<br>" + esc(job.written_note);
    if (!job.passed && job.suggestion)
      line += "<br>fix: " + esc(job.suggestion);
    lines.push(line);
  });
  if (smoke.then_run_id) {
    lines.push(
      'Real run: <a class="link" href="/project/' +
        encodeURIComponent(source) +
        "/run/" +
        encodeURIComponent(smoke.then_run_id) +
        '">' +
        idIconHTML("run", pageBasedirIconKey(), source, smoke.then_run_id) +
        esc(smoke.then_run_id) +
        "</a> in project " +
        idIconHTML("project", pageBasedirIconKey(), source) +
        esc(source),
    );
  } else if (smoke.then_run_error) {
    lines.push("Real run: not started: " + esc(smoke.then_run_error));
  } else if (smoke.then_run && smoke.finished && !smoke.passed) {
    lines.push("Real run: not started, as not every job passed");
  } else if (smoke.then_run && !smoke.finished && run.running) {
    lines.push("Real run: starts once every job passed");
  } else if (smoke.then_run && !smoke.finished) {
    lines.push("Real run: not started, as the jobs were not judged");
  }
  return (
    '<div class="run-notes smoke-verdict"><div class="run-note"><div class="run-note-meta">Smoke run of project ' +
    esc(source) +
    '</div><div class="run-note-body"><p>Verdict: ' +
    (smoke.finished && !smoke.read_error
      ? statusPill(smoke.passed ? "success" : "failed", verdict)
      : esc(verdict)) +
    "</p>" +
    lines.map((line) => '<p class="smoke-job">' + line + "</p>").join("") +
    "</div></div></div>"
  );
}
// Row actions. A table renderer emits its actions cell itself, last in the
// row (first only in the queue table, beside its editors); its buttons carry
// their arguments in data- attributes and call one of these handlers.
function actionsCell(buttons) {
  return (
    '<td class="actions"><div class="action-buttons">' +
    buttons.filter(Boolean).join(" ") +
    "</div></td>"
  );
}
function showJobReport(button) {
  const project = state.projects.find(
    (item) => item.project_name === button.dataset.project,
  );
  const run =
    project && project.runs.find((item) => item.run_id === button.dataset.run);
  const job =
    run && (run.jobs || []).find((item) => item.id === button.dataset.job);
  if (job) showAIReport(project, run, job);
}
function pathButton(path) {
  return (
    '<button class="show-path" data-path="' +
    esc(path) +
    '" data-action="showPath">Path</button>'
  );
}
function deleteRunButton(projectName, runID) {
  return (
    '<button class="delete-run-row" data-project="' +
    esc(projectName) +
    '" data-run="' +
    esc(runID) +
    '" data-action="deleteRun">Delete</button>'
  );
}
function deleteProjectButton(projectName, running) {
  return (
    '<button class="delete-project-row" data-project="' +
    esc(projectName) +
    '"' +
    (running
      ? ' disabled title="Running projects cannot be deleted"'
      : ' title="Delete the project: its queue, runs, and project configuration"') +
    ' data-action="deleteProject">Delete</button>'
  );
}
// actionAttributes names the action a control runs and its arguments, which
// web_shell.js passes to it as data. An inline handler would need the arguments
// quoted for JavaScript, and a Content-Security-Policy that forbids it.
function actionAttributes(name, ...args) {
  return (
    'data-action="' + name + '" data-args="' + esc(JSON.stringify(args)) + '"'
  );
}
// pageLoadingHTML is the turning rotari mark a page shows until its first
// data arrives, as web_template.html shows it before the first state, with
// text naming what loads and the page's own class.
function pageLoadingHTML(text, className) {
  const mark =
    document.querySelector(".sidebar-brand .brand-mark")?.innerHTML || "";
  return (
    '<div class="page-loading ' +
    className +
    '" role="status"><span class="page-loading-mark" aria-hidden="true">' +
    mark +
    '</span><span class="page-loading-text">' +
    esc(text) +
    "</span></div>"
  );
}
// reportShowLoading shows that a report page (Usage, Host report) waits for its
// report: the page's loading mark in place of the panels when it has no
// report to show, or else the panels it will replace dimmed.
function reportShowLoading(page, loading, hasReport) {
  page.setAttribute("aria-busy", String(loading));
  page.classList.toggle("report-pending", loading && !hasReport);
  page.classList.toggle("report-busy", loading && hasReport);
}
// staticWithoutServer says whether the page is a static export without the
// live server's answers for Home, Usage, duration estimates, stickies, and
// the inbox. A demo export (staticDemo in web_static_bootstrap.js) recorded
// them, so it shows those pages as the live server does.
function staticWithoutServer() {
  return (
    typeof rewriteStaticLinks === "function" &&
    !(typeof staticDemo === "function" && staticDemo())
  );
}
// The live server's root is Home, which lists every registered basedir, so a
// basedir's All projects page is /projects/ below its mount; a static export
// has no Home and keeps All projects at its root, except a demo, which is
// laid out as the live server is.
function hasHomePage() {
  return !staticWithoutServer();
}
function overviewPath() {
  return hasHomePage() ? "/projects/" : "/";
}
function isHomePage() {
  return hasHomePage() && !mountedBasedirID && pageParts().length === 0;
}
function isOverviewPage() {
  const parts = pageParts();
  return parts[0] === "projects" || (parts.length === 0 && !isHomePage());
}
function basedirURL(id, path) {
  const entry = registeredBasedirs.find((item) => item.id === id);
  const prefix = entry?.current ? "" : "/_basedir/" + id;
  return prefix + (path.startsWith("/") ? path : "/" + path);
}
function appURL(path) {
  if (!path.startsWith("/")) path = "/" + path;
  return mountedBasedirID && !path.startsWith("/_basedir/")
    ? "/_basedir/" + mountedBasedirID + path
    : path;
}
// The server root, without a basedir mount: notification links add the
// mount of each run's own basedir.
function currentWebBaseURL() {
  const prefix = mountedMasterID ? "/_masterdir/" + mountedMasterID + "/" : "/";
  return new URL(prefix, location.origin).href;
}
const nativeFetch = window.fetch.bind(window);
window.fetch = function (input, options) {
  if (typeof input === "string" && input.startsWith("/")) input = appURL(input);
  return nativeFetch(input, options);
};
let state;
let projectRuntimeDetailsOpen = false;
let stateJSON = "";
const projectStateCache = new Map();
const runDetailCache = new Map();
// A run section's open state chosen on this page (runSectionOpen).
/** @type {Record<string, boolean>} */
const expandedRunGraphics = {};
let selectedOutput = "";
let selectedLog = null;
let selectedReportContext = null;
let followTimer = null;
let sidebarScrollActive = false;
let sidebarRenderDeferred = false;
let sidebarScrollTimer = 0;
const selectedAttemptByJob = {};
let sortState = {
  queue: { key: "name", direction: 1 },
  run: { key: "started", direction: -1 },
  job: { key: "name", direction: 1 },
  queueJobs: { key: "name", direction: 1 },
};
function pageParts() {
  const parts =
    typeof routeParts === "function"
      ? routeParts()
      : location.pathname.split("/").filter(Boolean);
  if (parts[0] === "_basedir") parts.splice(0, 2);
  return parts;
}
async function fetchWebJSON(path) {
  try {
    const response = await fetch(path);
    return response.ok ? await response.json() : null;
  } catch (error) {
    // Secondary detail routes may be unavailable in static exports or during a transient disconnect.
    return null;
  }
}
function pruneProjectRunCache(projectName, project) {
  const knownRuns = new Set((project.runs || []).map((run) => run.run_id));
  const prefix = projectName + "/";
  for (const [key, detail] of runDetailCache) {
    if (key.startsWith(prefix) && !knownRuns.has(key.slice(prefix.length)))
      runDetailCache.delete(key);
  }
}
function projectNeedsRefresh(index, projectName, force) {
  if (!projectName || typeof rewriteStaticLinks === "function") return false;
  const indexed = (index.projects || []).find(
    (project) => project.project_name === projectName,
  );
  const cached = projectStateCache.get(projectName);
  const changed = !cached || cached.revision !== indexed?.revision;
  return force || changed;
}
async function refreshProjectOverview(index, projectName, force) {
  if (!projectNeedsRefresh(index, projectName, force)) return;
  const project = await fetchWebJSON(
    "/api/project?project_name=" + encodeURIComponent(projectName),
  );
  if (!project) return;
  project._loaded = true;
  projectStateCache.set(projectName, project);
  pruneProjectRunCache(projectName, project);
}
async function refreshActiveRunDetails(index) {
  const activeRunKeys = new Set();
  for (const project of index.projects || []) {
    for (const run of project.runs || []) {
      const key = project.project_name + "/" + run.run_id;
      if (run.running) activeRunKeys.add(key);
      if (run.running || Array.isArray(run.jobs)) runDetailCache.set(key, run);
    }
  }
  const finishedRuns = [...runDetailCache].filter(
    ([key, run]) => run.running && !activeRunKeys.has(key),
  );
  await Promise.all(
    finishedRuns.map(async ([key]) => {
      const [projectName, runID] = key.split("/");
      const detail = await fetchWebJSON(
        "/api/run?project_name=" +
          encodeURIComponent(projectName) +
          "&run_id=" +
          encodeURIComponent(runID),
      );
      if (detail) runDetailCache.set(key, detail);
    }),
  );
  return activeRunKeys;
}
async function refreshSelectedRun(index, projectName, runID, activeRunKeys) {
  if (!runID) return;
  const key = projectName + "/" + runID;
  const indexed = (index.projects || []).find(
    (project) => project.project_name === projectName,
  );
  const isRunning = projectActiveRuns(indexed).some(
    (run) => run.run_id === runID,
  );
  const cached = runDetailCache.get(key);
  if (
    !cached ||
    (isRunning && !activeRunKeys.has(key)) ||
    (cached.running && !isRunning) ||
    ["interrupted", "incomplete"].includes(cached.lifecycle || cached.status)
  ) {
    const detail = await fetchWebJSON(
      "/api/run?project_name=" +
        encodeURIComponent(projectName) +
        "&run_id=" +
        encodeURIComponent(runID),
    );
    if (detail) runDetailCache.set(key, detail);
  }
}
function mergeWebIndex(index) {
  return {
    ...index,
    projects: (index.projects || []).map((indexed) => {
      const loaded = projectStateCache.get(indexed.project_name);
      const project = loaded
        ? { ...indexed, ...loaded, _loaded: true }
        : { ...indexed, _loaded: typeof rewriteStaticLinks === "function" };
      project.running_run_id = indexed.running_run_id;
      project.runner_pid = indexed.runner_pid;
      project.runner_host = indexed.runner_host;
      project.runner_started_at = indexed.runner_started_at;
      project.active_runs = indexed.active_runs;
      project.interrupted_runs = indexed.interrupted_runs;
      project.servers = indexed.servers;
      project.server = indexed.server;
      const runs = new Map(
        (project.runs || []).map((run) => [run.run_id, run]),
      );
      for (const run of indexed.runs || [])
        runs.set(run.run_id, { ...runs.get(run.run_id), ...run });
      for (const [key, detail] of runDetailCache) {
        const prefix = indexed.project_name + "/";
        if (key.startsWith(prefix)) {
          const runID = key.slice(prefix.length);
          runs.set(runID, { ...runs.get(runID), ...detail });
        }
      }
      project.run_order = indexed.run_order;
      project.runs = orderedRuns({
        runs: [...runs.values()],
        run_order: indexed.run_order,
      });
      return project;
    }),
  };
}
function renderRefreshedState(nextState, projectName, runID) {
  document.getElementById("disconnect-banner").classList.remove("show");
  const nextStateJSON = JSON.stringify(nextState);
  if (nextStateJSON === stateJSON) return;
  stateJSON = nextStateJSON;
  state = nextState;
  const selectedRunKey = runID ? projectName + "/" + runID : "";
  for (const [key, detail] of runDetailCache) {
    if (!detail.running && key !== selectedRunKey) runDetailCache.delete(key);
  }
  if (sidebarScrollActive) {
    sidebarRenderDeferred = true;
    return;
  }
  render();
  if (typeof rewriteStaticLinks === "function") rewriteStaticLinks();
}
async function refresh(forceProject = true) {
  if (
    document.activeElement?.closest(
      ".web-queue-commands input,.web-queue-commands select",
    )
  )
    return;
  try {
    const response = await fetch("/api/state");
    if (!response.ok) {
      const app = document.getElementById("app");
      const firstLoad = Boolean(app.querySelector(".page-loading"));
      app.textContent = await response.text();
      if (firstLoad)
        document.getElementById("page-title").textContent =
          "Could not load rotari state";
      return;
    }
    const index = await response.json();
    const parts = pageParts();
    const projectName =
      parts[0] === "project" ? decodeURIComponent(parts[1]) : "";
    const runID = parts[2] === "run" ? decodeURIComponent(parts[3]) : "";
    const activeRunKeys = await refreshActiveRunDetails(index);
    await refreshProjectOverview(index, projectName, forceProject);
    await refreshSelectedRun(index, projectName, runID, activeRunKeys);
    renderRefreshedState(mergeWebIndex(index), projectName, runID);
  } catch (error) {
    // The primary index request failed; keep the existing view and show its disconnected state.
    document.getElementById("disconnect-banner").classList.add("show");
  }
}
// The Refresh button: what the 2-second poll reads, plus the registered
// basedirs and the other basedirs' project lists.
async function refreshWithBasedirs() {
  if (typeof rewriteStaticLinks !== "function") {
    const data = await fetchWebJSON("/api/basedirs");
    if (data) {
      registeredBasedirs = data.basedirs;
      for (const id of Object.keys(remoteProjectsByBasedir))
        delete remoteProjectsByBasedir[id];
      stateJSON = "";
    }
  }
  await refresh();
}
function render() {
  const queues = state.projects || [];
  renderSidebar(queues);
  const parts = pageParts();
  if (parts[0] === "search") {
    renderHistorySearchPage();
    return;
  }
  if (parts[0] === "activity") {
    renderActivityPage();
    return;
  }
  if (parts[0] === "usage") {
    renderUsagePage();
    return;
  }
  if (parts[0] === "hosts") {
    renderHostsPage();
    return;
  }
  if (parts[0] === "scheduled") {
    renderScheduledPage();
    return;
  }
  if (isHomePage()) {
    renderHomePage();
    return;
  }
  if (parts[0] !== "project") {
    renderOverview(queues);
    return;
  }
  const queue = queues.find(
    (q) => q.project_name === decodeURIComponent(parts[1]),
  );
  if (!queue) {
    renderMissing("Project not found");
    return;
  }
  if (parts[2] === "run") {
    renderRun(queue, decodeURIComponent(parts[3]));
    return;
  }
  renderQueue(queue);
}
const expandedSidebarProjects = {};
const expandedSidebarBasedirs = {};
const remoteProjectsByBasedir = {};
function sidebarRunLinksHTML(q, isActive, activeRun, entry) {
  const basedirID = entry.id;
  const runs = orderedRuns(q);
  const runLinks = runs
    .map(
      (r) =>
        '<a class="sidebar-run' +
        (isActive && r.run_id === activeRun ? " active" : "") +
        '" href="' +
        basedirURL(
          basedirID,
          "/project/" +
            encodeURIComponent(q.project_name) +
            "/run/" +
            encodeURIComponent(r.run_id),
        ) +
        '"><span class="sidebar-run-dot tone-' +
        statusTone(r.lifecycle || r.status || "") +
        '" aria-hidden="true"></span>' +
        idIconHTML("run", basedirIconKey(entry), q.project_name, r.run_id) +
        esc(r.run_name || r.run_id) +
        "</a>",
    )
    .join("");
  return runLinks || '<span class="sidebar-run">No runs</span>';
}
// basedirIconKeyByID is basedirIconKey of the basedir with an ID in entries,
// the registered ones unless given, and pageBasedirIconKey is the page's
// basedir's.
function basedirIconKeyByID(id, entries = registeredBasedirs) {
  return basedirIconKey(entries.find((item) => item.id === id) || { id });
}
function pageBasedirIconKey() {
  const entry = registeredBasedirs.find((item) =>
    mountedBasedirID ? item.id === mountedBasedirID : item.current,
  );
  return entry ? basedirIconKey(entry) : (state && state.base_dir) || "";
}
// idIconData is the data-id-icon attribute of an option that stands for a
// basedir, project, or run, with idIconHTML's parts; an attribute cannot
// hold the NUL that joins them, so they are written as JSON.
/** @param {...string} parts */
function idIconData(...parts) {
  return ' data-id-icon="' + esc(JSON.stringify(parts)) + '"';
}
// idIconSelectHTML wraps a select of basedirs, projects, or runs so that the
// chosen one's identicon shows inside it, before its text; an option that
// stands for one names it in data-id-icon (idIconData). A change event
// redraws the icon, and syncIdIconSelects redraws those under root after the
// script changes a select's options or value. The browser's own list of
// options shows text only, so the select opens openIdIconList's instead.
function idIconSelectHTML(kind, selectHTML) {
  return (
    '<span class="id-icon-select" data-id-icon-kind="' +
    kind +
    '"><span class="select-id-icon" aria-hidden="true"></span>' +
    selectHTML +
    "</span>"
  );
}
function syncIdIconSelect(select) {
  const wrapper = select.parentElement;
  const key = select.hidden
    ? undefined
    : select.selectedOptions[0]?.dataset.idIcon;
  wrapper.classList.toggle("has-id-icon", key !== undefined);
  wrapper.firstElementChild.innerHTML =
    key === undefined
      ? ""
      : idIconHTML(wrapper.dataset.idIconKind, ...JSON.parse(key));
}
function syncIdIconSelects(root) {
  root.querySelectorAll(".id-icon-select > select").forEach(syncIdIconSelect);
}
document.addEventListener(
  "change",
  (event) => {
    if (event.target.matches?.(".id-icon-select > select"))
      syncIdIconSelect(event.target);
  },
  true,
);
// openIdIconList opens a list of a wrapped select's options (idIconSelectHTML)
// with each one's identicon, below the select or above it when there is more
// room there. The select keeps the focus and stays the source of the options
// and the value: the list follows the options while it is open, and choosing
// one selects it and fires the select's input and change events, as the
// browser's list does. A mouse press on the select, or Enter, Space, F4, or
// an arrow key on it, opens the list (a touch opens the browser's own); in
// the list, the arrows, Home, End, Page Up, Page Down, and typing an option's
// start move, Enter, Space, or a click chooses, and Escape, Tab, or a press
// elsewhere closes it.
let idIconList = null;
function openIdIconList(select) {
  closeIdIconList();
  const list = document.createElement("div");
  list.className = "id-icon-list";
  list.id = "id-icon-list";
  list.setAttribute("role", "listbox");
  const label =
    select.getAttribute("aria-label") ||
    select.labels?.[0]?.firstChild?.textContent?.trim();
  if (label) list.setAttribute("aria-label", label);
  list.style.fontSize = getComputedStyle(select).fontSize;
  const open = { select, list, options: [], active: -1, typed: "", typedAt: 0 };
  idIconList = open;
  list.addEventListener("mousedown", (event) => event.preventDefault());
  list.addEventListener("mousemove", (event) => {
    const item = event.target.closest?.('[role="option"]');
    if (item) moveIdIconList(Number(item.dataset.index), false);
  });
  list.addEventListener("click", (event) => {
    const item = event.target.closest?.('[role="option"]');
    if (item) chooseIdIconList(Number(item.dataset.index));
  });
  fillIdIconList();
  document.body.append(list);
  placeIdIconList();
  open.follow = (event) => {
    if (!(event?.target instanceof Node && list.contains(event.target)))
      placeIdIconList();
  };
  window.addEventListener("scroll", open.follow, true);
  window.addEventListener("resize", open.follow);
  open.observer = new MutationObserver((records) => {
    if (idIconList !== open) return;
    if (!select.isConnected || select.disabled || select.closest("[hidden]"))
      closeIdIconList();
    else if (records.some((record) => select.contains(record.target))) {
      fillIdIconList();
      placeIdIconList();
    }
  });
  open.observer.observe(document.body, {
    subtree: true,
    childList: true,
    attributes: true,
    attributeFilter: [
      "hidden",
      "disabled",
      "label",
      "value",
      "title",
      "data-id-icon",
    ],
  });
  select.setAttribute("aria-expanded", "true");
  select.setAttribute("aria-controls", list.id);
}
function closeIdIconList() {
  const open = idIconList;
  if (!open) return;
  idIconList = null;
  open.observer?.disconnect();
  window.removeEventListener("scroll", open.follow, true);
  window.removeEventListener("resize", open.follow);
  open.list.remove();
  for (const name of [
    "aria-expanded",
    "aria-controls",
    "aria-activedescendant",
  ])
    open.select.removeAttribute(name);
}
function fillIdIconList() {
  const open = idIconList;
  const kind = open.select.parentElement.dataset.idIconKind;
  const activeValue = open.options[open.active]?.value;
  open.options = [...open.select.options].filter((option) => !option.hidden);
  const icons = open.options.some((option) => option.dataset.idIcon);
  open.list.replaceChildren(
    ...open.options.map((option, index) => {
      const item = document.createElement("div");
      item.id = "id-icon-list-" + index;
      item.dataset.index = String(index);
      item.setAttribute("role", "option");
      item.setAttribute("aria-selected", String(option.selected));
      if (option.disabled) item.setAttribute("aria-disabled", "true");
      if (option.title) item.title = option.title;
      const key = option.dataset.idIcon;
      item.innerHTML =
        (key
          ? idIconHTML(kind, ...JSON.parse(key))
          : icons
            ? '<span class="id-icon-list-blank"></span>'
            : "") +
        "<span>" +
        esc(option.label) +
        "</span>";
      return item;
    }),
  );
  open.active = -1;
  const active = open.options.findIndex(
    (option) => option.value === activeValue,
  );
  moveIdIconList(
    active >= 0 ? active : open.options.findIndex((option) => option.selected),
  );
}
function placeIdIconList() {
  const { select, list } = idIconList;
  const box = select.getBoundingClientRect();
  const margin = 8;
  const below = window.innerHeight - box.bottom - margin;
  const above = box.top - margin;
  const up = below < Math.min(list.scrollHeight, 240) && above > below;
  list.style.minWidth = box.width + "px";
  list.style.maxWidth = window.innerWidth - 2 * margin + "px";
  list.style.maxHeight = Math.max(0, Math.min(360, up ? above : below)) + "px";
  list.style.top = up ? "" : box.bottom + 2 + "px";
  list.style.bottom = up ? window.innerHeight - box.top + 2 + "px" : "";
  list.style.left =
    Math.max(
      margin,
      Math.min(box.left, window.innerWidth - margin - list.offsetWidth),
    ) + "px";
}
// moveIdIconList makes the index'th option the active one, which Enter
// chooses, and scrolls the list to it unless the pointer chose it.
function moveIdIconList(index, scroll = true) {
  const { select, list } = idIconList;
  list.children[idIconList.active]?.classList.remove("active");
  idIconList.active = index;
  const item = list.children[index];
  if (!item) {
    select.removeAttribute("aria-activedescendant");
    return;
  }
  item.classList.add("active");
  select.setAttribute("aria-activedescendant", item.id);
  if (!scroll) return;
  if (item.offsetTop < list.scrollTop) list.scrollTop = item.offsetTop;
  else if (
    item.offsetTop + item.offsetHeight >
    list.scrollTop + list.clientHeight
  )
    list.scrollTop = item.offsetTop + item.offsetHeight - list.clientHeight;
}
// stepIdIconList is the option steps enabled options after (or, when steps
// is negative, before) the index'th, or the last enabled one on the way.
function stepIdIconList(index, steps) {
  const options = idIconList.options;
  const direction = Math.sign(steps);
  let found = idIconList.active;
  for (
    let next = index + direction, left = Math.abs(steps);
    left > 0 && next >= 0 && next < options.length;
    next += direction
  )
    if (!options[next].disabled) {
      found = next;
      left--;
    }
  return found;
}
function chooseIdIconList(index) {
  const { select, options } = idIconList;
  const option = options[index];
  if (!option || option.disabled || !select.contains(option)) return;
  closeIdIconList();
  select.focus();
  if (option.selected) return;
  option.selected = true;
  select.dispatchEvent(new Event("input", { bubbles: true }));
  select.dispatchEvent(new Event("change", { bubbles: true }));
}
// typeIdIconList moves to the next option whose label starts with what was
// typed within a second; typing one letter again goes on to the next.
function typeIdIconList(key) {
  const open = idIconList;
  const now = Date.now();
  open.typed =
    (now - open.typedAt < 1000 ? open.typed : "") + key.toLowerCase();
  open.typedAt = now;
  const count = open.options.length;
  const start = Math.max(0, open.active + (open.typed.length === 1 ? 1 : 0));
  for (let offset = 0; offset < count; offset++) {
    const index = (start + offset) % count;
    const option = open.options[index];
    if (
      !option.disabled &&
      option.label.trim().toLowerCase().startsWith(open.typed)
    ) {
      moveIdIconList(index);
      return;
    }
  }
}
// A touch opens the browser's own list, whatever mousedown does, so a press
// that follows one leaves the select to it.
let idIconListPointer = "mouse";
document.addEventListener(
  "pointerdown",
  (event) => {
    idIconListPointer = event.pointerType;
  },
  true,
);
document.addEventListener(
  "mousedown",
  (event) => {
    const open = idIconList;
    if (open?.list.contains(event.target)) return;
    const select = event.target.closest?.(".id-icon-select > select");
    if (open) closeIdIconList();
    if (
      !select ||
      event.button !== 0 ||
      select.disabled ||
      idIconListPointer === "touch"
    )
      return;
    event.preventDefault();
    select.focus();
    if (select !== open?.select) openIdIconList(select);
  },
  true,
);
document.addEventListener(
  "keydown",
  (event) => {
    const select = event.target;
    if (
      !select.matches?.(".id-icon-select > select") ||
      select.disabled ||
      event.ctrlKey ||
      event.metaKey
    )
      return;
    const key = event.key;
    const open = idIconList?.select === select ? idIconList : null;
    if (!open) {
      if (["ArrowDown", "ArrowUp", "Enter", " ", "F4"].includes(key)) {
        event.preventDefault();
        openIdIconList(select);
      }
      return;
    }
    const typing =
      key.length === 1 &&
      !event.altKey &&
      (key !== " " || (open.typed && Date.now() - open.typedAt < 1000));
    const steps = { ArrowDown: 1, ArrowUp: -1, PageDown: 10, PageUp: -10 };
    if (key === "Tab") {
      closeIdIconList();
      return;
    }
    if (key === "Escape") {
      event.stopPropagation();
      closeIdIconList();
    } else if (typing) typeIdIconList(key);
    else if (
      key === "Enter" ||
      key === " " ||
      key === "F4" ||
      (key === "ArrowUp" && event.altKey)
    )
      chooseIdIconList(open.active);
    else if (key in steps)
      moveIdIconList(stepIdIconList(open.active, steps[key]));
    else if (key === "Home") moveIdIconList(stepIdIconList(-1, 1));
    else if (key === "End")
      moveIdIconList(stepIdIconList(open.options.length, -1));
    else return;
    event.preventDefault();
  },
  true,
);
document.addEventListener("focusout", (event) => {
  if (idIconList && event.target === idIconList.select) closeIdIconList();
});
// basedirLabelHTML labels a basedir by its parent directory, in bold, and
// its own name, from the label newWebBaseDir (assets.go) computes; it is the
// same markup as Go's basedirLabelHTML.
// basedirLabelText is basedirLabelHTML as plain text, for a select option.
function basedirLabelText(entry) {
  const name = entry.name || entry.path;
  return entry.parent ? entry.parent + "/" + name : name;
}
function basedirLabelHTML(entry) {
  const name = esc(entry.name || entry.path);
  const label =
    idIconHTML("basedir", basedirIconKey(entry)) +
    (entry.parent
      ? '<span class="basedir-parent">' +
        esc(entry.parent) +
        '</span><span class="basedir-name">/' +
        name +
        "</span>"
      : '<span class="basedir-name">' + name + "</span>");
  // A registered basedir whose directory is gone (basedirMissingHTML in assets.go).
  return entry.missing
    ? label +
        ' <span class="basedir-missing" title="This basedir does not exist; rotari gc removes it from the registry">missing</span>'
    : label;
}
const bellIconSVG =
  '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 16V11a6 6 0 1 1 12 0v5l1.5 2h-15z"></path><path d="M10 20a2 2 0 0 0 4 0"></path><path class="bell-off" d="M4 3l16 18"></path></svg>';
// projectBellHTML is the switch that notifies about runs in one project. note
// is added to its title. It stays hidden until paintNotificationBells
// (web_shell.js) knows whether it is on.
function projectBellHTML(basedirID, project, note = "") {
  return (
    '<label class="basedir-bell project-bell" hidden><input class="project-notification-toggle" type="checkbox" data-basedir-id="' +
    esc(basedirID) +
    '" data-project-name="' +
    esc(project) +
    '" data-bell-note="' +
    esc(note) +
    '" aria-label="Notify about runs in project ' +
    esc(project) +
    '" data-change-action="toggleNotificationBell" />' +
    bellIconSVG +
    "</label>"
  );
}
function sidebarProjectLink(name, entry, active) {
  return (
    '<div class="sidebar-project-row"><span class="sidebar-toggle-placeholder" aria-hidden="true"></span><a class="sidebar-project-link basedir-switch' +
    (active ? " active" : "") +
    '" href="' +
    basedirURL(entry.id, "/project/" + encodeURIComponent(name)) +
    '">' +
    idIconHTML("project", basedirIconKey(entry), name) +
    esc(name) +
    "</a>" +
    projectBellHTML(entry.id, name) +
    "</div>"
  );
}
function activeSidebarProjectsHTML(entry, queues, activeProject, activeRun) {
  return queues
    .map((project) => {
      const projectName = project.project_name;
      const key = entry.id + "/" + projectName;
      const projectActive = projectName === activeProject;
      if (!Object.hasOwn(expandedSidebarProjects, key))
        expandedSidebarProjects[key] = projectActive;
      const expanded = !!expandedSidebarProjects[key];
      let currentRun = "";
      if (projectActive) currentRun = activeRun;
      const runsHTML = expanded
        ? sidebarRunLinksHTML(project, projectActive, currentRun, entry)
        : "";
      return (
        '<div class="sidebar-project' +
        (expanded ? " expanded" : "") +
        '" data-basedir-id="' +
        entry.id +
        '" data-project-name="' +
        esc(projectName) +
        '"><div class="sidebar-project-row"><button type="button" class="sidebar-toggle" aria-expanded="' +
        (expanded ? "true" : "false") +
        '" aria-label="Toggle runs" data-action="toggleSidebarProject"></button><a class="sidebar-project-link' +
        (projectActive ? " active" : "") +
        ' basedir-switch" href="' +
        basedirURL(entry.id, "/project/" + encodeURIComponent(projectName)) +
        '">' +
        idIconHTML("project", basedirIconKey(entry), projectName) +
        esc(projectName) +
        "</a>" +
        projectBellHTML(entry.id, projectName) +
        '</div><div class="sidebar-runs"' +
        (expanded ? "" : " hidden") +
        ">" +
        runsHTML +
        "</div></div>"
      );
    })
    .join("");
}
function sidebarBasedirHTML(
  entry,
  activeID,
  projects,
  activeProject,
  activeRun,
) {
  const isActive = entry.id === activeID;
  if (!Object.hasOwn(expandedSidebarBasedirs, entry.id))
    expandedSidebarBasedirs[entry.id] = isActive;
  const isExpanded = !!expandedSidebarBasedirs[entry.id];
  let projectLinks = "";
  if (isExpanded && isActive) {
    projectLinks = activeSidebarProjectsHTML(
      entry,
      projects,
      activeProject,
      activeRun,
    );
  } else if (isExpanded) {
    projectLinks = (remoteProjectsByBasedir[entry.id] || [])
      .map((name) => sidebarProjectLink(name, entry, false))
      .join("");
  }
  return (
    '<div class="sidebar-project basedir-entry' +
    (isExpanded ? " expanded" : "") +
    '" data-basedir-id="' +
    entry.id +
    '"><div class="sidebar-project-row basedir-row"><button type="button" class="sidebar-toggle" aria-expanded="' +
    (isExpanded ? "true" : "false") +
    '" aria-label="Toggle projects" data-action="toggleSidebarBasedir"></button><a class="sidebar-project-link' +
    (isActive ? " active" : "") +
    ' basedir-path basedir-switch" title="' +
    esc(entry.path) +
    '" href="' +
    basedirURL(entry.id, overviewPath()) +
    '">' +
    basedirLabelHTML(entry) +
    '</a><label class="basedir-bell" hidden><input class="basedir-notification-toggle" type="checkbox" data-basedir-id="' +
    entry.id +
    '" aria-label="Notify about runs in this basedir" data-change-action="toggleNotificationBell" />' +
    bellIconSVG +
    '</label></div><div class="sidebar-projects basedir-contents project-list"' +
    (isExpanded ? ">" : " hidden>") +
    projectLinks +
    "</div></div>"
  );
}
function renderSidebar(queues) {
  const container = document.getElementById("sidebar-basedirs");
  if (!container) return;
  const sidebar = container.closest(".sidebar");
  const scrollTop = sidebar.scrollTop;
  const parts = pageParts();
  const homeLink = sidebar.querySelector(".sidebar-home-link");
  if (homeLink) {
    homeLink.classList.toggle("active", isHomePage());
    homeLink.hidden = !hasHomePage();
  }
  sidebar
    .querySelector(".sidebar-activity-link")
    ?.classList.toggle("active", parts[0] === "activity");
  const searchLink = sidebar.querySelector(".sidebar-search-link");
  if (searchLink) {
    searchLink.classList.toggle("active", parts[0] === "search");
    // History search runs on the server; a static export has none, unless
    // it is a demo with example searches (staticWithoutSearch, in
    // web_app_search.js).
    searchLink.hidden = staticWithoutSearch();
  }
  const usageLink = sidebar.querySelector(".sidebar-usage-link");
  if (usageLink) {
    usageLink.classList.toggle("active", parts[0] === "usage");
    // Usage is computed by the server; only a demo export recorded it.
    usageLink.hidden = staticWithoutServer();
  }
  const hostsLink = sidebar.querySelector(".sidebar-hosts-link");
  if (hostsLink) {
    hostsLink.classList.toggle("active", parts[0] === "hosts");
    hostsLink.hidden = hostsIsStatic();
  }
  const scheduledLink = sidebar.querySelector(".sidebar-scheduled-link");
  if (scheduledLink) {
    scheduledLink.classList.toggle("active", parts[0] === "scheduled");
    // A plain export lacks the page, so the link goes rather than hides.
    if (staticWithoutServer()) scheduledLink.remove();
  }
  const activeProject =
    parts[0] === "project" ? decodeURIComponent(parts[1]) : "";
  const activeRun = parts[2] === "run" ? decodeURIComponent(parts[3]) : "";
  const activeBaseID =
    mountedBasedirID ||
    registeredBasedirs.find((item) => item.current)?.id ||
    "";
  container.innerHTML = registeredBasedirs
    .map((entry) =>
      sidebarBasedirHTML(
        entry,
        activeBaseID,
        queues || [],
        activeProject,
        activeRun,
      ),
    )
    .join("");
  window.paintNotificationBells();
  if (!sidebar.dataset.scrollStored) {
    sidebar.dataset.scrollStored = "true";
    sidebar.addEventListener(
      "scroll",
      () => {
        sidebarScrollActive = true;
        sessionStorage.setItem(sidebarScrollKey, String(sidebar.scrollTop));
        clearTimeout(sidebarScrollTimer);
        sidebarScrollTimer = setTimeout(() => {
          sidebarScrollActive = false;
          if (sidebarRenderDeferred) {
            sidebarRenderDeferred = false;
            render();
            if (typeof rewriteStaticLinks === "function") rewriteStaticLinks();
          }
        }, 180);
      },
      { passive: true },
    );
  }
  const savedLocationKey = sidebarScrollKey + ":location";
  const previousLocation = sessionStorage.getItem(savedLocationKey);
  const locationChanged = previousLocation !== location.pathname;
  sessionStorage.setItem(savedLocationKey, location.pathname);
  const storedScroll = Number(sessionStorage.getItem(sidebarScrollKey));
  sidebar.scrollTop = Number.isFinite(storedScroll) ? storedScroll : scrollTop;
  const activeItem =
    sidebar.querySelector(".sidebar-run.active") ||
    sidebar.querySelector(
      ".sidebar-project:not(.basedir-entry) .sidebar-project-link.active",
    ) ||
    sidebar.querySelector(".sidebar-project-link.active");
  if (activeItem && locationChanged) {
    const sidebarBounds = sidebar.getBoundingClientRect();
    const itemBounds = activeItem.getBoundingClientRect();
    if (itemBounds.top < sidebarBounds.top)
      sidebar.scrollTop -= sidebarBounds.top - itemBounds.top;
    else if (itemBounds.bottom > sidebarBounds.bottom)
      sidebar.scrollTop += itemBounds.bottom - sidebarBounds.bottom;
  }
  registeredBasedirs.forEach((entry) => {
    if (
      entry.id !== activeBaseID &&
      expandedSidebarBasedirs[entry.id] &&
      !remoteProjectsByBasedir[entry.id]
    )
      loadBasedirProjects(entry.id);
  });
}
async function loadBasedirProjects(id) {
  try {
    const response = await fetch(
      "/api/projects?basedir_id=" + encodeURIComponent(id),
    );
    if (!response.ok) return;
    const data = await response.json();
    remoteProjectsByBasedir[id] = data.projects || [];
    renderSidebar(state ? state.projects || [] : []);
  } catch (error) {
    // Leave the expanded basedir without projects when its directory is unavailable.
  }
}
function toggleSidebarBasedir(button) {
  const base = button.closest(".basedir-entry");
  const id = base.dataset.basedirId;
  expandedSidebarBasedirs[id] = button.getAttribute("aria-expanded") !== "true";
  renderSidebar(state ? state.projects || [] : []);
}
function toggleSidebarProject(button) {
  const project = button.closest(".sidebar-project");
  const key = project.dataset.basedirId + "/" + project.dataset.projectName;
  const expanded = button.getAttribute("aria-expanded") !== "true";
  expandedSidebarProjects[key] = expanded;
  renderSidebar(state ? state.projects || [] : []);
  const activeID =
    mountedBasedirID || registeredBasedirs.find((item) => item.current)?.id;
  if (
    expanded &&
    project.dataset.basedirId === activeID &&
    typeof rewriteStaticLinks !== "function"
  )
    void loadSidebarProject(project.dataset.projectName);
}
async function loadSidebarProject(projectName) {
  if (!state || !projectNeedsRefresh(state, projectName, false)) return;
  const project = await fetchWebJSON(
    "/api/project?project_name=" + encodeURIComponent(projectName),
  );
  if (!project) return;
  project._loaded = true;
  projectStateCache.set(projectName, project);
  pruneProjectRunCache(projectName, project);
  state.projects = mergeWebIndex(state).projects;
  renderSidebar(state.projects);
}
function applyBasedirLinks() {
  if (!mountedBasedirID) return;
  const prefix = "/_basedir/" + mountedBasedirID;
  document.querySelectorAll('a[href^="/"]').forEach((link) => {
    const href = link.getAttribute("href");
    if (
      link.classList.contains("basedir-switch") ||
      href.startsWith("/_basedir/") ||
      href.startsWith("/_launch/") ||
      href.startsWith(prefix + "/")
    )
      return;
    link.setAttribute("href", prefix + href);
  });
}
function webStatePath(...segments) {
  const separator = String(segments[0] || "").includes("\\") ? "\\" : "/";
  let path = String(segments.shift() || "").replace(/[\\/]+$/, "");
  if (!path) path = separator;
  for (const segment of segments) {
    const part = String(segment).replace(/^[\\/]+|[\\/]+$/g, "");
    if (!part) continue;
    path = path.endsWith(separator) ? path + part : path + separator + part;
  }
  return path;
}
// setCrumbs fills the top bar: the page's basedir, with a button that copies
// copyPath (the page's state path), then trail, [label, href, icon] entries
// whose last is the page itself; icon is HTML put before the label. It also
// names the window after the page.
function setCrumbs(trail, copyPath) {
  const entry = registeredBasedirs.find((item) =>
    mountedBasedirID ? item.id === mountedBasedirID : item.current,
  );
  const basePath = entry ? entry.path : (state && state.base_dir) || "";
  const parts = [];
  if (basePath)
    parts.push(
      '<a class="crumb-basedir" href="' +
        overviewPath() +
        '" title="' +
        esc(basePath) +
        '">' +
        (entry ? basedirLabelHTML(entry) : esc(basePath)) +
        "</a>" +
        (copyPath ? copyIconForValue(copyPath, "state path") : ""),
    );
  trail.forEach(([label, href, icon = ""], index) =>
    parts.push(
      index === trail.length - 1 || !href
        ? '<span class="crumb-here">' + icon + esc(label) + "</span>"
        : '<a href="' + href + '">' + icon + esc(label) + "</a>",
    ),
  );
  document.getElementById("crumbs").innerHTML = parts.join(
    '<span class="crumb-sep">/</span>',
  );
  document.title = trail[trail.length - 1][0] + " · rotari";
}
function setModalConfigPaths(paths) {
  const container = document.getElementById("modal-config-paths");
  container.replaceChildren();
  for (const path of paths || []) {
    const item = document.createElement("div");
    item.className = "modal-config-path";
    const value = document.createElement("span");
    value.textContent = path;
    item.append(
      value,
      document
        .createRange()
        .createContextualFragment(copyIconForValue(path, "config path")),
    );
    container.append(item);
  }
  container.hidden = !paths?.length;
}
function pageConfigPaths() {
  const parts = pageParts();
  if (parts[0] !== "project")
    return (
      state.config_sources?.map((source) => source.path) ||
      (state.config_path ? [state.config_path] : [])
    );
  const project = state.projects.find(
    (item) => item.project_name === decodeURIComponent(parts[1]),
  );
  if (!project) return [];
  return (
    project.config_sources?.map((source) => source.path) ||
    (project.config_path ? [project.config_path] : [])
  );
}
async function showConfig(snapshot = false) {
  const modal = document.getElementById("output-modal");
  const generator = document.getElementById("config-generator");
  const editor = document.getElementById("config-editor");
  const notificationEditor = document.getElementById(
    "notification-config-editor",
  );
  const output = ensureModalOutput();
  document.getElementById("config-source-select")?.remove();
  setModalConfigPaths([]);
  generator.hidden = true;
  editor.hidden = true;
  notificationEditor.hidden = true;
  output.hidden = false;
  const parts = pageParts();
  const params = new URLSearchParams();
  if (parts[0] === "project")
    params.set("project_name", decodeURIComponent(parts[1]));
  if (snapshot) params.set("run_id", decodeURIComponent(parts[3]));
  const response = await fetch("/api/config?" + params);
  const text = await response.text();
  if (!response.ok) {
    alert(text);
    return;
  }
  const payload = JSON.parse(text);
  const files = payload.configs || [];
  setModalConfigPaths(files.map((file) => file.path));
  const content = files
    .map((item) => "# " + item.path + "\n" + item.content)
    .join("\n\n");
  selectedLog = null;
  selectedOutput = content;
  const project = configGenerationProject();
  const displayFile = (file) => {
    if (!file) return;
    setModalConfigPaths([file.path]);
    selectedOutput = file.content;
    output.hidden = true;
    editor.hidden = false;
    const textarea = editor.querySelector("textarea");
    const saveButton = editor.querySelector("button");
    textarea.value = file.content;
    textarea.dataset.initial = file.content;
    textarea.oninput = () => updateConfigSaveState(editor);
    updateConfigSaveState(editor);
    saveButton.onclick = async () => {
      saveButton.disabled = true;
      const response = await fetch("/api/save-config", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          project_name: project,
          scope: file.scope,
          path: file.path,
          content: textarea.value,
        }),
      });
      const saveText = await response.text();
      saveButton.disabled = false;
      if (!response.ok) {
        alert(saveText);
        return;
      }
      file.content = textarea.value;
      textarea.dataset.initial = textarea.value;
      updateConfigSaveState(editor);
      selectedOutput = textarea.value;
      await refresh();
      alert("Saved " + JSON.parse(saveText).path);
    };
    modal.dataset.editing = "true";
  };
  if (snapshot) {
    delete modal.dataset.editing;
    output.textContent = content;
  } else {
    if (!files.length) {
      alert("No config file exists to edit.");
      return;
    }
    if (files.length > 1) {
      const chooser = document.createElement("select");
      chooser.id = "config-source-select";
      chooser.setAttribute("aria-label", "Configuration source");
      files.forEach((file, index) => {
        const option = document.createElement("option");
        option.value = index;
        option.textContent = (file.scope || "config") + ": " + file.path;
        chooser.appendChild(option);
      });
      chooser.onchange = () => displayFile(files[Number(chooser.value)]);
      editor.parentNode.insertBefore(chooser, editor);
    }
    displayFile(files[0]);
  }
  modal.querySelector("strong").textContent = snapshot
    ? "Run config snapshot"
    : "Config";
  modal.dataset.view = snapshot ? "config-snapshot" : "config";
  openOutputModal(false);
}
function updateConfigSaveState(editor) {
  const textarea = editor.querySelector("textarea");
  const changed = textarea.value !== textarea.dataset.initial;
  textarea.classList.toggle("dirty", changed);
  editor.querySelector("button").disabled = !changed;
}
function configGenerationProject() {
  const parts = pageParts();
  return parts[0] === "project" ? decodeURIComponent(parts[1]) : "";
}
function notificationConfigProject() {
  return configGenerationProject();
}
function showGenerateConfig() {
  const project = configGenerationProject();
  const modal = document.getElementById("output-modal");
  const output = ensureModalOutput();
  const generator = document.getElementById("config-generator");
  const editor = document.getElementById("config-editor");
  const notificationEditor = document.getElementById(
    "notification-config-editor",
  );
  output.hidden = true;
  editor.hidden = true;
  notificationEditor.hidden = true;
  generator.hidden = false;
  delete modal.dataset.editing;
  generator.replaceChildren();
  generator.textContent = "Loading config locations...";
  const params = new URLSearchParams();
  if (project) params.set("project_name", project);
  fetch("/api/config-targets?" + params)
    .then(async (response) => {
      const text = await response.text();
      if (!response.ok) throw new Error(text);
      return JSON.parse(text);
    })
    .then((payload) => {
      renderConfigTargetOptions(
        generator,
        payload.targets,
        "config.toml",
        async (target, button) => {
          if (
            !confirm(
              "Generate config.toml at " +
                target.path +
                "? Existing contents of that file will be replaced.",
            )
          )
            return;
          button.disabled = true;
          const response = await fetch("/api/generate-config", {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({
              project_name: project,
              location: target.location,
            }),
          });
          const text = await response.text();
          button.disabled = false;
          if (!response.ok) {
            alert(text);
            return;
          }
          const result = JSON.parse(text);
          closeOutputModal();
          await refresh();
          alert("Generated " + result.path);
        },
      );
    })
    .catch((error) => {
      generator.textContent =
        "Failed to load config locations: " + error.message;
    });
  modal.querySelector("strong").textContent = "Generate config";
  modal.dataset.view = "generate-config";
  openOutputModal(true);
}
function notificationFieldControl(channel, field, selected) {
  const label = document.createElement("label");
  const input = document.createElement("input");
  input.type = "checkbox";
  input.name = channel + "-field";
  input.value = field;
  input.checked = selected.includes(field);
  if (channel === "webhook" && field === "link") input.disabled = true;
  label.append(input, field.replaceAll("_", " "));
  return label;
}
// notificationFieldEditor lists the selected fields in the order a
// notification shows them, each movable up or down, above the unselected
// fields in their default order. Checking a field appends it to the order;
// saving reads the checked boxes in document order.
function notificationFieldEditor(channel, settings, fields) {
  const container = document.createElement("div");
  container.className = "notification-field-editor";
  const hint = document.createElement("p");
  hint.className = "notification-field-hint";
  hint.textContent = "Selected fields appear in notifications in this order.";
  const ordered = document.createElement("ol");
  ordered.className = "notification-field-order";
  const defaultOrder = document.createElement("button");
  defaultOrder.type = "button";
  defaultOrder.className = "notification-field-default-order";
  defaultOrder.textContent = "Use default order";
  const unselected = document.createElement("div");
  unselected.className = "notification-field-grid";
  const labels = new Map(
    fields.map((field) => [
      field,
      notificationFieldControl(channel, field, settings.fields || []),
    ]),
  );
  let order = (settings.fields || []).filter((field) => labels.has(field));
  const changed = () =>
    ordered.dispatchEvent(new Event("change", { bubbles: true }));
  const moveButton = (field, index, delta) => {
    const button = document.createElement("button");
    button.type = "button";
    button.className = "notification-field-move";
    button.dataset.delta = String(delta);
    button.textContent = delta < 0 ? "↑" : "↓";
    button.title = (delta < 0 ? "Move up: " : "Move down: ") + field;
    button.setAttribute("aria-label", button.title);
    button.disabled = index + delta < 0 || index + delta >= order.length;
    button.onclick = () => {
      order.splice(index, 1);
      order.splice(index + delta, 0, field);
      render();
      const row = ordered.children[index + delta];
      const next = row.querySelector(
        `.notification-field-move[data-delta="${delta}"]`,
      );
      (next.disabled
        ? row.querySelector(`.notification-field-move:not([disabled])`)
        : next
      )?.focus();
      changed();
    };
    return button;
  };
  const render = () => {
    ordered.replaceChildren(
      ...order.map((field, index) => {
        const row = document.createElement("li");
        row.append(
          labels.get(field),
          moveButton(field, index, -1),
          moveButton(field, index, 1),
        );
        return row;
      }),
    );
    unselected.replaceChildren(
      ...fields
        .filter((field) => !order.includes(field))
        .map((field) => labels.get(field)),
    );
    ordered.hidden = !order.length;
    ordered.dataset.value = order.join(",");
    const sorted = fields.filter((field) => order.includes(field));
    defaultOrder.disabled = sorted.join(",") === ordered.dataset.value;
  };
  labels.forEach((label, field) => {
    label.querySelector("input").addEventListener("change", (event) => {
      order = event.target.checked
        ? [...order, field]
        : order.filter((item) => item !== field);
      render();
    });
  });
  defaultOrder.onclick = () => {
    order = fields.filter((field) => order.includes(field));
    render();
    changed();
  };
  render();
  container.append(hint, ordered, defaultOrder, unselected);
  return container;
}
function notificationChannelEditor(name, settings, fields, maxJobsContainer) {
  const fieldset = document.createElement("fieldset");
  const legend = document.createElement("legend");
  const [title, summary] = {
    browser: [
      "Desktop notifications (this browser)",
      "Display selected events as desktop notifications from this browser.",
    ],
    webhook: [
      "External notifications (webhook)",
      "Deliver selected events to a webhook URL, for example Slack or Discord.",
    ],
    command: [
      "Command notifications (the run's coordinator)",
      "Run a program for selected events of a run, on the coordinator's host and in the directory rotari run was started in, with the events as JSON on stdin. A run uses the command it started with.",
    ],
  }[name];
  legend.textContent = title;
  fieldset.append(legend);
  const description = document.createElement("p");
  description.className = "notification-channel-description";
  description.textContent = summary;
  fieldset.append(description);
  const eventGroup = document.createElement("div");
  eventGroup.className = "notification-setting-group";
  const eventHeading = document.createElement("h3");
  eventHeading.textContent = "When to notify";
  eventGroup.append(eventHeading);
  for (const [key, labelText] of [
    ["job_failure", "Job failure"],
    ["job_success", "Job success"],
    ["run_failure", "Run failure"],
    ["run_success", "Run success"],
  ]) {
    const label = document.createElement("label");
    const input = document.createElement("input");
    input.type = "checkbox";
    input.name = name + "-" + key;
    input.checked = !!settings[key];
    label.append(input, labelText);
    eventGroup.append(label);
  }
  fieldset.append(eventGroup);
  const contentGroup = document.createElement("div");
  contentGroup.className = "notification-setting-group";
  const contentHeading = document.createElement("h3");
  contentHeading.textContent = "Information to send";
  contentGroup.append(contentHeading);
  contentGroup.append(notificationFieldEditor(name, settings, fields));
  const maxLabel = document.createElement("label");
  maxLabel.className = "notification-max-jobs";
  const maxText = document.createElement("span");
  maxText.textContent = "Maximum jobs";
  const maxInput = document.createElement("input");
  maxInput.type = "number";
  maxInput.name = name + "-max-jobs";
  maxInput.min = "1";
  maxInput.value = settings.max_jobs;
  maxLabel.append(maxText, maxInput);
  if (maxJobsContainer) maxJobsContainer.prepend(maxLabel);
  else contentGroup.append(maxLabel);
  fieldset.append(contentGroup);
  return fieldset;
}
// notificationTerminalEditor is the form's group for commands run in the Web terminal: which
// ends raise a desktop notification, and how long a command must run for one.
function notificationTerminalEditor(settings) {
  const fieldset = document.createElement("fieldset");
  fieldset.className = "notification-channel notification-terminal";
  const legend = document.createElement("legend");
  legend.textContent = "Terminal commands (this browser)";
  const description = document.createElement("p");
  description.className = "notification-channel-description";
  description.textContent =
    "Display a desktop notification when a command run in a Web terminal shell of this project ends while its shell is not in view.";
  const group = document.createElement("div");
  group.className = "notification-setting-group";
  const heading = document.createElement("h3");
  heading.textContent = "When to notify";
  group.append(heading);
  for (const [key, labelText] of [
    ["command_failure", "Command failure"],
    ["command_success", "Command success"],
  ]) {
    const label = document.createElement("label");
    const input = document.createElement("input");
    input.type = "checkbox";
    input.name = "terminal-" + key;
    input.checked = !!settings[key];
    label.append(input, labelText);
    group.append(label);
  }
  const minLabel = document.createElement("label");
  minLabel.className = "notification-max-jobs";
  const minText = document.createElement("span");
  minText.textContent = "Only commands that ran at least (seconds)";
  const minInput = document.createElement("input");
  minInput.type = "number";
  minInput.name = "terminal-min-seconds";
  minInput.min = "0";
  minInput.value = settings.min_seconds;
  minLabel.append(minText, minInput);
  group.append(minLabel);
  fieldset.append(legend, description, group);
  return fieldset;
}
function readNotificationTerminal(form) {
  return {
    command_failure: form.elements["terminal-command_failure"].checked,
    command_success: form.elements["terminal-command_success"].checked,
    min_seconds: Number(form.elements["terminal-min-seconds"].value),
  };
}
// notificationCommandEditor is the form's group for the [command] section. Its argv is never
// shown, as its arguments may hold secrets: a JSON array typed here replaces it, and Remove
// takes the section out. The section's other settings exist only while it names a program,
// so they are disabled until it does. read returns the save request's command fields and
// throws when the typed array is not a command.
function notificationCommandEditor(payload) {
  const fieldset = notificationChannelEditor(
    "command",
    payload.command,
    payload.fields,
  );
  const settings = document.createElement("fieldset");
  settings.className = "notification-command-settings";
  settings.append(
    ...fieldset.querySelectorAll(":scope > .notification-setting-group"),
  );
  const limits = document.createElement("div");
  limits.className = "notification-setting-group";
  const limitsHeading = document.createElement("h3");
  limitsHeading.textContent = "Time limit";
  const timeout = document.createElement("input");
  timeout.type = "text";
  timeout.name = "command-timeout";
  timeout.value = payload.command.timeout;
  timeout.title = "A duration such as 5m or 90s";
  const timeoutLabel = document.createElement("label");
  timeoutLabel.className = "notification-max-jobs";
  const timeoutText = document.createElement("span");
  timeoutText.textContent = "Kill the program after";
  timeoutLabel.append(timeoutText, timeout);
  limits.append(limitsHeading, timeoutLabel);
  settings.append(limits);

  const program = document.createElement("div");
  program.className = "notification-setting-group notification-command-program";
  const programHeading = document.createElement("h3");
  programHeading.textContent = "Program";
  const argv = document.createElement("input");
  argv.type = "text";
  argv.name = "command-argv";
  argv.autocomplete = "off";
  argv.spellcheck = false;
  argv.placeholder = payload.command_set
    ? "A command is set; type a JSON array to replace it"
    : '["/home/me/bin/on-run-end.sh"]';
  const argvLabel = document.createElement("label");
  argvLabel.className = "notification-command-argv-label";
  argvLabel.append("Program and arguments (JSON array) ", argv);
  const hint = document.createElement("p");
  hint.className = "notification-field-hint";
  hint.id = "notification-command-argv-hint";
  hint.textContent = payload.command_set
    ? "A command is set in " +
      payload.path +
      ". Its program and arguments are not shown, since they may hold secrets; type a new array to replace them, or remove the command."
    : 'No command is set. Type the program and its arguments to set one. It runs without a shell; to use one, write ["sh", "-c", "..."].';
  argv.setAttribute("aria-describedby", hint.id);
  program.append(programHeading, argvLabel, hint);
  let remove = null;
  if (payload.command_set) {
    remove = document.createElement("input");
    remove.type = "checkbox";
    remove.name = "command-remove";
    const removeLabel = document.createElement("label");
    removeLabel.append(remove, "Remove the command");
    program.append(removeLabel);
  }
  const sync = () => {
    argv.disabled = !!remove?.checked;
    settings.disabled =
      !!remove?.checked || (!payload.command_set && !argv.value.trim());
  };
  argv.addEventListener("input", sync);
  remove?.addEventListener("change", sync);
  sync();
  fieldset
    .querySelector(".notification-channel-description")
    .after(program, settings);
  const read = (form) => {
    if (remove?.checked) return { change_command_argv: true, command_argv: [] };
    const text = argv.value.trim();
    const request = {};
    if (text) {
      let value;
      try {
        value = JSON.parse(text);
      } catch (error) {
        throw new Error("Command: " + error.message);
      }
      if (
        !Array.isArray(value) ||
        !value.length ||
        value.some((arg) => typeof arg !== "string") ||
        value[0] === ""
      )
        throw new Error(
          'Command: type a JSON array of strings that starts with the program, for example ["/home/me/bin/on-run-end.sh"]',
        );
      request.change_command_argv = true;
      request.command_argv = value;
    }
    if (payload.command_set || text)
      request.command = {
        ...readNotificationChannel(form, "command"),
        timeout: timeout.value.trim(),
      };
    return request;
  };
  return { fieldset, read };
}
function readNotificationChannel(form, name) {
  const checked = (suffix) => form.elements[name + "-" + suffix].checked;
  return {
    job_failure: checked("job_failure"),
    job_success: checked("job_success"),
    run_failure: checked("run_failure"),
    run_success: checked("run_success"),
    max_jobs: Number(form.elements[name + "-max-jobs"].value),
    fields: [
      ...form.querySelectorAll(`input[name="${name}-field"]:checked`),
    ].map((input) => input.value),
  };
}
function updateNotificationConfigDirty(form) {
  const dirty =
    [...form.querySelectorAll("input,select")].some((control) => {
      const value =
        control.type === "checkbox" ? String(control.checked) : control.value;
      return value !== control.dataset.initialValue;
    }) ||
    [...form.querySelectorAll(".notification-field-order")].some(
      (list) => list.dataset.value !== list.dataset.initialValue,
    );
  form.classList.toggle("dirty", dirty);
  form
    .querySelectorAll("fieldset")
    .forEach((fieldset) => fieldset.classList.toggle("dirty", dirty));
}
function initializeNotificationConfigDirtyState(form) {
  form.querySelectorAll("input,select").forEach((control) => {
    control.dataset.initialValue =
      control.type === "checkbox" ? String(control.checked) : control.value;
  });
  form.querySelectorAll(".notification-field-order").forEach((list) => {
    list.dataset.initialValue = list.dataset.value;
  });
  form.oninput = () => updateNotificationConfigDirty(form);
  form.onchange = () => updateNotificationConfigDirty(form);
  updateNotificationConfigDirty(form);
}
async function generateNotificationConfig(project, target, button) {
  if (
    !confirm(
      "Generate notifications.toml at " +
        target.path +
        "? Existing contents of that file will be replaced.",
    )
  )
    return;
  button.disabled = true;
  const response = await fetch("/api/generate-notification-config", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      project_name: project,
      location: target.location,
    }),
  });
  const text = await response.text();
  button.disabled = false;
  if (!response.ok) {
    alert(text);
    return;
  }
  await showNotificationConfig();
}
function renderConfigTargetOptions(container, targets, fileName, generate) {
  container.replaceChildren(
    Object.assign(document.createElement("p"), {
      textContent: "Choose where to generate " + fileName + ".",
    }),
  );
  const options = document.createElement("div");
  options.className = "config-target-options";
  for (const target of targets || []) {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = target.path;
    button.title = "Generate " + fileName + " in " + target.location;
    button.onclick = () => generate(target, button);
    options.append(button);
  }
  container.append(options);
}
async function showGenerateNotificationConfig() {
  const project = notificationConfigProject();
  const modal = document.getElementById("output-modal");
  const output = ensureModalOutput();
  const configEditor = document.getElementById("config-editor");
  const generator = document.getElementById("config-generator");
  const form = document.getElementById("notification-config-editor");
  setModalConfigPaths([]);
  output.hidden = true;
  configEditor.hidden = true;
  generator.hidden = false;
  form.hidden = true;
  form.dataset.editable = "false";
  generator.replaceChildren();
  generator.textContent = "Loading notification config locations...";
  const params = new URLSearchParams();
  if (project) params.set("project_name", project);
  const response = await fetch("/api/notification-config?" + params, {
    cache: "no-store",
  });
  const text = await response.text();
  if (!response.ok) {
    alert(text);
    return;
  }
  renderConfigTargetOptions(
    generator,
    JSON.parse(text).targets,
    "notifications.toml",
    (target, button) => generateNotificationConfig(project, target, button),
  );
  modal.querySelector("strong").textContent = "Generate notification config";
  modal.dataset.view = "notification-config-generate";
  openOutputModal(true);
}
async function showNotificationConfig() {
  const project = notificationConfigProject();
  const modal = document.getElementById("output-modal");
  const output = ensureModalOutput();
  const configEditor = document.getElementById("config-editor");
  const generator = document.getElementById("config-generator");
  const form = document.getElementById("notification-config-editor");
  setModalConfigPaths([]);
  output.hidden = true;
  configEditor.hidden = true;
  generator.hidden = true;
  form.hidden = false;
  form.replaceChildren();
  const params = new URLSearchParams();
  if (project) params.set("project_name", project);
  const response = await fetch("/api/notification-config?" + params, {
    cache: "no-store",
  });
  const text = await response.text();
  if (!response.ok) {
    alert(text);
    return;
  }
  const payload = JSON.parse(text);
  form.dataset.editable = payload.path ? "true" : "false";
  if (!payload.path) {
    renderConfigTargetOptions(
      form,
      payload.targets,
      "notifications.toml",
      (target, button) => generateNotificationConfig(project, target, button),
    );
  } else {
    const settings = payload.settings;
    const webhookExtras = document.createElement("div");
    webhookExtras.className = "notification-webhook-settings";
    const format = document.createElement("select");
    format.name = "webhook-format";
    for (const value of ["json", "slack", "teams", "discord"]) {
      const option = new Option(
        value,
        value,
        false,
        value === settings.webhook.format,
      );
      format.add(option);
    }
    const url = document.createElement("input");
    const savedWebhookURLMessage = payload.url_set
      ? "Webhook URL is set — edit to replace or clear"
      : "";
    url.type = payload.url_set ? "text" : "password";
    url.name = "webhook-url";
    url.value = savedWebhookURLMessage;
    url.placeholder = "Webhook URL";
    url.title = payload.url_set
      ? "Replace the saved URL, or clear this field to remove it"
      : "Enter a webhook URL";
    url.onfocus = () => {
      if (url.value === savedWebhookURLMessage && savedWebhookURLMessage)
        url.select();
    };
    url.oninput = () => {
      if (url.value !== savedWebhookURLMessage) url.type = "password";
      updateNotificationConfigDirty(form);
    };
    const urlLabel = document.createElement("label");
    urlLabel.className = "notification-webhook-url-label";
    urlLabel.append("Webhook URL ", url);
    const formatLabel = document.createElement("label");
    formatLabel.className = "notification-webhook-format-label";
    formatLabel.append("Webhook format ", format);
    const webURL = document.createElement("input");
    webURL.type = "url";
    webURL.name = "webhook-web-url";
    webURL.value = settings.webhook.web_url || "";
    webURL.placeholder = "https://rotari.example.com";
    webURL.title =
      "Base URL for links to matching runs and jobs in the Rotari Web UI";
    webURL.oninput = () => updateNotificationConfigDirty(form);
    const webURLLabel = document.createElement("label");
    webURLLabel.className =
      "notification-webhook-url-label notification-web-base-url-label";
    webURLLabel.append("Rotari Web URL ", webURL);
    const webURLHint = document.createElement("p");
    webURLHint.className = "notification-field-hint";
    webURLHint.id = "notification-web-url-hint";
    webURLHint.textContent =
      "Optional. When set, Webhook messages, and the JSON a [command] reads, include a link (the link field) that opens the run or job on the Rotari Web server at this URL. Leave it empty to send them without that link; desktop notifications open their runs either way.";
    webURL.setAttribute("aria-describedby", webURLHint.id);
    const webURLControl = document.createElement("div");
    webURLControl.className = "notification-web-base-url-control";
    const useCurrentWebURL = document.createElement("button");
    useCurrentWebURL.type = "button";
    useCurrentWebURL.textContent = "Use current Web URL";
    useCurrentWebURL.onclick = () => {
      webURL.value = currentWebBaseURL();
      webURL.dispatchEvent(new Event("input", { bubbles: true }));
    };
    webURLControl.append(webURLLabel, webURLHint, useCurrentWebURL);
    webhookExtras.append(formatLabel, urlLabel, webURLControl);
    const webhook = notificationChannelEditor(
      "webhook",
      settings.webhook,
      payload.fields,
      webhookExtras,
    );
    webhook.append(webhookExtras);
    form.append(
      notificationChannelEditor("browser", settings.browser, payload.fields),
    );
    form.append(webhook);
    form.append(notificationTerminalEditor(settings.terminal));
    const command = notificationCommandEditor(payload);
    form.append(command.fieldset);
    setModalConfigPaths([payload.path]);
    initializeNotificationConfigDirtyState(form);
    const save = document.getElementById("notification-config-save");
    form.onsubmit = async (event) => {
      event.preventDefault();
      let commandRequest;
      try {
        commandRequest = command.read(form);
      } catch (error) {
        alert(error.message);
        return;
      }
      save.disabled = true;
      const webhookSettings = readNotificationChannel(form, "webhook");
      webhookSettings.format = format.value;
      webhookSettings.web_url = webURL.value;
      const webhookURLChanged = url.value !== savedWebhookURLMessage;
      const saveResponse = await fetch("/api/save-notification-config", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          project_name: project,
          settings: {
            webhook: webhookSettings,
            browser: readNotificationChannel(form, "browser"),
            terminal: readNotificationTerminal(form),
          },
          webhook_url: webhookURLChanged ? url.value : "",
          change_webhook_url: webhookURLChanged,
          ...commandRequest,
        }),
      });
      const saveText = await saveResponse.text();
      save.disabled = false;
      if (!saveResponse.ok) {
        alert(saveText);
        return;
      }
      await showNotificationConfig();
    };
  }
  modal.querySelector("strong").textContent = "Notification config";
  modal.dataset.view = "notification-config";
  openOutputModal(false);
}
function addConfigButton() {
  document
    .querySelectorAll(
      ".config-button,.notification-config-button,.generate-config-button,.notification-generate-config-button,.launcher-config-button,.launcher-generate-config-button",
    )
    .forEach((button) => button.remove());
  const paths = pageConfigPaths();
  const toolbar = document.getElementById("settings-actions");
  if (!toolbar) return;
  const viewButton = document.createElement("button");
  viewButton.className = "config-button";
  viewButton.textContent = "View config";
  viewButton.disabled = !paths.length;
  viewButton.title = paths.length ? "View config" : "No config file";
  if (paths.length) viewButton.onclick = () => showConfig();
  toolbar.append(viewButton);
  const generateConfigButton = document.createElement("button");
  generateConfigButton.className = "generate-config-button";
  generateConfigButton.textContent = "Generate config";
  generateConfigButton.title = "Generate or replace a config template";
  generateConfigButton.onclick = showGenerateConfig;
  toolbar.append(generateConfigButton);
  const notificationButton = document.createElement("button");
  notificationButton.className = "notification-config-button";
  notificationButton.textContent = "Notification config";
  notificationButton.onclick = showNotificationConfig;
  toolbar.append(notificationButton);
  const generateNotificationButton = document.createElement("button");
  generateNotificationButton.className = "notification-generate-config-button";
  generateNotificationButton.textContent = "Generate notification config";
  generateNotificationButton.title =
    "Generate or replace a notifications.toml template";
  generateNotificationButton.onclick = showGenerateNotificationConfig;
  toolbar.append(generateNotificationButton);
  addLauncherConfigButtons(toolbar);
}
function openRequestedConfigAction() {
  const url = new URL(window.location.href);
  const action = url.searchParams.get("rotari-action");
  if (
    action !== "notification-config" &&
    action !== "generate-notification-config"
  )
    return;
  url.searchParams.delete("rotari-action");
  history.replaceState(null, "", url.pathname + url.search + url.hash);
  const open =
    action === "notification-config"
      ? showNotificationConfig
      : showGenerateNotificationConfig;
  open().catch((error) => alert(error.message));
}
function renderOverview(queues) {
  let runs = 0,
    running = 0,
    interrupted = 0;
  queues.forEach((q) => {
    runs += q.run_count || q.runs.length;
    running += projectActiveRuns(q).length;
    interrupted += projectInterruptedRuns(q).length;
  });
  setCrumbs([["All projects"]], webStatePath(state.base_dir, "projects"));
  document.getElementById("page-title").textContent = "All projects";
  document.getElementById("summary").innerHTML =
    "<span>" +
    queues.length +
    " projects</span><span>" +
    runs +
    " runs</span><span>" +
    running +
    " running</span><span>" +
    interrupted +
    " interrupted</span>";
  const rows = queues
    .map((q) => {
      const latest = latestRun(q);
      return (
        '<tr><td><a class="link project-name" href="/project/' +
        encodeURIComponent(q.project_name) +
        '">' +
        idIconHTML("project", pageBasedirIconKey(), q.project_name) +
        esc(q.project_name) +
        "</a></td><td>" +
        (q._loaded ? (q.queue.commands || []).length : "—") +
        "</td><td>" +
        (q.run_count || q.runs.length) +
        "</td><td>" +
        projectActiveRuns(q).length +
        "</td><td>" +
        projectInterruptedRuns(q).length +
        "</td><td>" +
        (latest
          ? '<a class="link" href="/project/' +
            encodeURIComponent(q.project_name) +
            "/run/" +
            encodeURIComponent(latest.run_id) +
            '">' +
            idIconHTML(
              "run",
              pageBasedirIconKey(),
              q.project_name,
              latest.run_id,
            ) +
            esc(latest.run_name || latest.run_id) +
            "</a>"
          : "-") +
        "</td><td>" +
        (latest ? statusPill(latest.status) : "-") +
        '</td><td class="time-cell">' +
        esc(latest ? latest.started_at : "-") +
        "</td>" +
        actionsCell([
          pathButton(state.base_dir + "/projects/" + q.project_name),
          deleteProjectButton(
            q.project_name,
            projectActiveRuns(q).length > 0 ||
              projectInterruptedRuns(q).length > 0,
          ),
        ]) +
        "</tr>"
      );
    })
    .join("");
  document.getElementById("app").innerHTML = queues.length
    ? '<table class="runs queue-overview"><thead><tr><th data-sort="name">Project</th><th data-sort="queued">Queued</th><th data-sort="runs">Runs</th><th data-sort="running">Running</th><th data-sort="interrupted">Interrupted</th><th>Latest run</th><th data-sort="status">Status</th><th data-sort="started">Started</th><th class="actions"><span class="visually-hidden">Actions</span></th></tr></thead><tbody>' +
      rows +
      "</tbody></table>"
    : '<div class="empty">No projects found. The first <code>rotari add -b ' +
      esc(state.base_dir || "BASEDIR") +
      " -p NAME -- COMMAND</code> creates one.</div>";
}
function renderQueue(q) {
  recordRecentView();
  setCrumbs(
    [
      ["All projects", overviewPath()],
      [
        q.project_name,
        "",
        idIconHTML("project", pageBasedirIconKey(), q.project_name),
      ],
    ],
    webStatePath(state.base_dir, "projects", q.project_name),
  );
  document.getElementById("page-title").textContent = q.project_name;
  document.getElementById("summary").innerHTML =
    "<span>" +
    (q.queue.commands || []).length +
    " queued</span><span>" +
    q.runs.length +
    " runs</span><span>" +
    q.runs.filter((r) => r.running).length +
    " running</span>" +
    projectUsageLink(q.project_name);
  const app = document.getElementById("app");
  // The Schedule section stays over redraws, and so does what is typed in it.
  const typing = document.activeElement?.closest(".project-schedule")
    ? /** @type {HTMLElement} */ (document.activeElement)
    : null;
  // The runs come last: a long list would hide what is below it.
  app.innerHTML = projectRuntimeHTML(q) + projectRunsHTML(q);
  lightSameSource(app.querySelector(".project-runs"));
  const sourceGraph = sourceGraphSection(q);
  if (sourceGraph)
    app.querySelector(".project-runs-section")?.before(sourceGraph);
  app.prepend(renderQueueCommands(q));
  if (hostsHasServer()) projectScheduleRender(q);
  typing?.focus();
}
// projectUsageLink opens the Usage page on the project's attempts; a static
// export other than a demo has no Usage page.
function projectUsageLink(projectName) {
  if (staticWithoutServer()) return "";
  const basedir =
    mountedBasedirID ||
    registeredBasedirs.find((item) => item.current)?.id ||
    "";
  const params = new URLSearchParams();
  if (basedir) params.set("basedir", basedir);
  params.set("project", projectName);
  return (
    '<a class="link project-usage-link basedir-switch" href="' +
    (mountedMasterID ? appURL("/usage/") : "/usage/") +
    "?" +
    esc(params.toString()) +
    '">Usage</a>'
  );
}
// projectRunsHTML is a project page's runs: name over ID, status, source,
// client, exit code, and times, with Path and Delete last in each row.
function projectRunsHTML(q) {
  const latest = latestRun(q);
  const rows = q.runs
    .map(
      (r) =>
        "<tr" +
        (r === latest ? ' class="latest-run"' : "") +
        '><td class="run-cell" data-sort-value="' +
        esc(r.run_name || r.run_id) +
        '"><a class="link run-name" href="/project/' +
        encodeURIComponent(q.project_name) +
        "/run/" +
        encodeURIComponent(r.run_id) +
        '">' +
        idIconHTML("run", pageBasedirIconKey(), q.project_name, r.run_id) +
        esc(r.run_name || r.run_id) +
        "</a>" +
        (r === latest ? '<span class="latest-badge">latest</span>' : "") +
        smokeBadge(r) +
        '<div class="run-id mono">' +
        esc(r.run_id) +
        copyButtonHTML(r.run_id, "run ID") +
        "</div></td><td>" +
        statusPill(
          r.lifecycle || r.status,
          (r.lifecycle || r.status) + (r.running ? " ..." : ""),
        ) +
        heartbeatWarningPill(r) +
        interruptionNotice(r) +
        releasedNotice(r) +
        "</td>" +
        runSourceCell(r, q.runs) +
        '<td class="client-cell">' +
        esc(r.client_label || clientStatusLabel(r.client_status)) +
        "</td><td>" +
        (r.finished_at ? esc(r.exit_code) : "-") +
        '</td><td class="time-cell">' +
        runTimeHTML(r.started_at) +
        '</td><td class="time-cell">' +
        runTimeHTML(r.finished_at) +
        "</td>" +
        actionsCell([
          pathButton(
            state.base_dir +
              "/projects/" +
              q.project_name +
              "/runs/" +
              r.run_id,
          ),
          r.lifecycle === "interrupted"
            ? recoverRunButton(q.project_name, r.run_id)
            : "",
          deleteRunButton(q.project_name, r.run_id),
        ]) +
        "</tr>",
    )
    .join("");
  return (
    '<section class="project-runs-section"><div class="table-bar"><h2>Runs</h2><span class="meta">' +
    q.runs.length +
    (q.runs.length === 1 ? " run" : " runs") +
    "</span></div>" +
    (rows
      ? '<table class="runs project-runs"><thead><tr><th data-sort="run_name">Run</th><th data-sort="status">Status</th><th data-sort="source">Source</th><th data-sort="client">Client</th><th data-sort="exit">Exit</th><th data-sort="started">Started</th><th data-sort="finished">Finished</th><th class="actions"><span class="visually-hidden">Actions</span></th></tr></thead><tbody>' +
        rows +
        "</tbody></table>"
      : '<div class="empty">No runs found.</div>') +
    "</section>"
  );
}
// runTimeHTML lets a time break between its date and its clock only, where the
// table has no room for it in one line.
function runTimeHTML(time) {
  const [date, ...clock] = (time || "-").split(" ");
  return (
    esc(date) +
    (clock.length ? " <span>" + esc(clock.join(" ")) + "</span>" : "")
  );
}
// runSourceCell is a run's Source in the Runs table: the change (jj) or the
// commit of the code its executed jobs ran from. source_key, which the server
// gives, says which of the runs ran the same code.
function runSourceCell(run, runs) {
  if (run.source_error)
    return (
      '<td class="source-cell" data-sort-value="-" title="' +
      esc(run.source_error) +
      '"><span class="error">unreadable</span></td>'
    );
  const sources = run.sources || [];
  if (!sources.length)
    return '<td class="source-cell" data-sort-value="-" title="No source was recorded for this run.">-</td>';
  const source = sources[0];
  const notes = [];
  if (source.change_id)
    notes.push(
      commitRefHTML(
        source.commit_id,
        (source.commit_id || "").slice(0, 12),
        source,
      ),
    );
  if (source.dirty) notes.push("uncommitted changes");
  if (source.untracked)
    notes.push(
      source.untracked +
        (source.untracked === 1 ? " untracked path" : " untracked paths"),
    );
  if (sources.length > 1)
    notes.push(
      "+" +
        (sources.length - 1) +
        (sources.length === 2 ? " repository" : " repositories"),
    );
  const same = run.source_key
    ? runs.filter((other) => other.source_key === run.source_key).length - 1
    : 0;
  const title = [
    ...(run.source_labels || []),
    !run.source_key
      ? "The record does not show whether another run had the same code."
      : same
        ? "Same code as " + same + (same === 1 ? " other run." : " other runs.")
        : "No other run of this project is known to have run this code.",
  ].join("\n");
  // The VCS first keeps an ID of digits from being sorted as a number.
  const order = [
    source.vcs,
    source.root,
    source.change_id || "",
    source.commit_id || "",
  ].join(" ");
  return (
    '<td class="source-cell" tabindex="0" data-sort-value="' +
    esc(order) +
    '" data-source-key="' +
    esc(run.source_key || "") +
    '" title="' +
    esc(title) +
    '"><span class="mono">' +
    (source.error
      ? "unknown"
      : source.change_id
        ? esc(source.change_id.slice(0, 12))
        : commitRefHTML(
            source.commit_id,
            (source.commit_id || "").slice(0, 12),
            source,
          )) +
    "</span>" +
    (notes.length ? '<div class="meta">' + notes.join(" · ") + "</div>" : "") +
    "</td>"
  );
}
// lightSameSource lights the runs of the same code while the pointer or the
// focus is on one's Source.
function lightSameSource(table) {
  if (!table) return;
  const light = (event) => {
    const key = event.target.closest(".source-cell")?.dataset.sourceKey;
    for (const cell of table.querySelectorAll(".source-cell"))
      cell
        .closest("tr")
        .classList.toggle(
          "same-source",
          !!key && cell.dataset.sourceKey === key,
        );
  };
  const clear = () => {
    for (const row of table.querySelectorAll(".same-source"))
      row.classList.remove("same-source");
  };
  table.addEventListener("mouseover", light);
  table.addEventListener("focusin", light);
  table.addEventListener("mouseleave", clear);
  table.addEventListener("focusout", clear);
}
function projectActiveRuns(project) {
  if (project?.active_runs) return project.active_runs;
  if (!project?.running_run_id) return [];
  return [
    {
      run_id: project.running_run_id,
      pid: project.runner_pid,
      host: project.runner_host,
      started_at: project.runner_started_at,
    },
  ];
}
function projectInterruptedRuns(project) {
  return (
    project?.interrupted_runs ||
    (project?.runs || []).filter((run) => run.lifecycle === "interrupted")
  );
}
// Older static exports have only the singular runner fields.
function projectRuntimeHTML(queue) {
  const owners = projectActiveRuns(queue);
  const interrupted = projectInterruptedRuns(queue);
  const active = owners.length > 0;
  const runner = active
    ? owners
        .map(
          (run) =>
            "Active runner: " +
            run.run_id +
            (run.host ? " on " + run.host : "") +
            (run.pid ? " (PID " + run.pid + ")" : ""),
        )
        .join("; ")
    : "No runner lock";
  const servers = queue.servers?.length ? queue.servers : [queue.server || {}];
  const coordinator = servers
    .map(
      (server) =>
        (server.instance_id ? server.instance_id + ": " : "") +
        (server.pid_file_exists
          ? server.pid
            ? "PID " + server.pid
            : "PID record unreadable"
          : "no PID record"),
    )
    .join("; ");
  const starts = owners
    .filter((run) => run.started_at)
    .map((run) => run.run_id + ": " + run.started_at)
    .join("; ");
  return (
    '<section class="project-runtime"><div class="table-bar"><h2>Project runtime</h2><span class="' +
    (active ? statusPillClass("running") : "meta") +
    '">' +
    esc(runner) +
    "</span></div>" +
    (interrupted.length
      ? '<div class="meta">Interrupted runs: ' +
        esc(interrupted.map((run) => run.run_id).join(", ")) +
        ". Jobs may still be running.</div>"
      : "") +
    "<details" +
    (projectRuntimeDetailsOpen ? " open" : "") +
    '><summary>Internal state</summary><div class="meta runtime-details">Runner lock: ' +
    (active ? "present" : "absent") +
    (starts ? " | Started: " + esc(starts) : "") +
    "<br>Coordinator record: " +
    esc(coordinator) +
    "<br>State lock: advisory and intentionally not probed</div></details></section>"
  );
}
// lineageDiagnosisText lists a run's rule diagnoses as the CLI summary does,
// leaving out no_match, which only says that no rule applied.
function lineageDiagnosisText(diagnoses) {
  return (diagnoses || [])
    .filter((item) => item.name !== "no_match")
    .map((item) => item.name + " " + item.count)
    .join(", ");
}
function renderRun(q, runID) {
  const run = q.runs.find((r) => r.run_id === runID);
  if (!run) {
    renderMissing("Run not found");
    return;
  }
  recordRecentView(run.run_name || "");
  setCrumbs(
    [
      [
        q.project_name,
        "/project/" + encodeURIComponent(q.project_name),
        idIconHTML("project", pageBasedirIconKey(), q.project_name),
      ],
      [
        run.run_name || runID,
        "",
        idIconHTML("run", pageBasedirIconKey(), q.project_name, runID),
      ],
    ],
    webStatePath(state.base_dir, "projects", q.project_name, "runs", runID),
  );
  document.getElementById("page-title").innerHTML =
    esc(run.run_name || runID) +
    " " +
    statusPill(run.lifecycle || run.status) +
    smokeBadge(run);
  const lineage = run.lineage_summary;
  const diagnosisText = lineage ? lineageDiagnosisText(lineage.diagnoses) : "";
  const originHTML = lineage
    ? (lineage.origins || [])
        .map(
          (item) =>
            (item.run_id
              ? idIconHTML(
                  "run",
                  pageBasedirIconKey(),
                  q.project_name,
                  item.run_id,
                ) + esc(item.run_id)
              : "new") +
            " " +
            esc(item.count),
        )
        .join(", ")
    : "";
  const cwd = run.cwd || "-";
  const host = run.context && run.context.hostname;
  const usage = run.usage;
  const basedirEntry = registeredBasedirs.find(
    (entry) => entry.path === state.base_dir,
  );
  const usageLink = basedirEntry
    ? basedirURL(
        basedirEntry.id,
        "/usage/?" +
          new URLSearchParams({
            basedir: basedirEntry.id,
            project: q.project_name,
            run: runID,
            by: "job-id",
          }).toString(),
      )
    : "";
  const usageSummary =
    usage &&
    (usage.attempts || usage.cpu_unknown_attempts || usage.gpu_unknown_attempts)
      ? fact(
          "Usage",
          (usage.cpu_hours == null
            ? "CPU core-hours unknown"
            : Number(usage.cpu_hours).toFixed(1) + " CPU core-hours") +
            " · " +
            (usage.gpu_hours == null
              ? "GPU hours unknown"
              : Number(usage.gpu_hours).toFixed(1) + " GPU hours") +
            (usage.cpu_unknown_attempts || usage.gpu_unknown_attempts
              ? " · unknown counts: " +
                usage.cpu_unknown_attempts +
                " CPU, " +
                usage.gpu_unknown_attempts +
                " GPU"
              : "") +
            (usage.unmeasured_attempts
              ? ' · <span class="error" title="Their records cannot be measured; the job rows give each reason. Their time is in no total.">' +
                usage.unmeasured_attempts +
                (usage.unmeasured_attempts === 1 ? " attempt" : " attempts") +
                " unmeasured</span>"
              : "") +
            (usageLink && !staticWithoutServer()
              ? ' · <a class="link" href="' +
                esc(usageLink) +
                '">Usage details</a>'
              : ""),
        )
      : "";
  document.getElementById("summary").innerHTML = [
    fact(
      "Project",
      idIconHTML("project", pageBasedirIconKey(), q.project_name) +
        esc(q.project_name),
    ),
    fact(
      "Run ID",
      idIconHTML("run", pageBasedirIconKey(), q.project_name, run.run_id) +
        "<code>" +
        esc(run.run_id) +
        "</code>" +
        copyIconForValue(run.run_id, "run ID"),
    ),
    fact("Status", esc(run.status)),
    fact(
      "Lifecycle",
      esc(run.lifecycle || "unknown") +
        heartbeatWarningPill(run) +
        interruptionNotice(run) +
        releasedNotice(run),
    ),
    fact(
      "Client",
      esc(run.client_label || clientStatusLabel(run.client_status)),
    ),
    fact("Exit", run.finished_at ? esc(run.exit_code) : "-"),
    run.error
      ? fact(
          "Run error",
          '<span class="run-error">' + esc(run.error) + "</span>",
        )
      : "",
    runWarningsFact(run.warnings),
    fact("Started", esc(run.started_at || "-")),
    fact("Finished", esc(run.finished_at || "-")),
    usageSummary,
    host ? fact("Host", esc(host)) : "",
    run.context && run.context.started_by
      ? fact("Started by", esc(startedByLabel(run.context.started_by)))
      : "",
    fact(
      "Working directory",
      "<code>" +
        esc(cwd) +
        "</code>" +
        copyIconForValue(cwd, "working directory") +
        (run.cwd ? terminalHereIcon() : ""),
    ),
    ...(run.source_labels || []).map((label, index) =>
      fact(
        "Source",
        "<code>" + sourceLabelHTML(label, [run.sources?.[index]]) + "</code>",
      ),
    ),
    run.source_error
      ? fact(
          "Source",
          '<span class="error">' + esc(run.source_error) + "</span>",
        )
      : "",
    diagnosisText ? fact("Diagnoses", esc(diagnosisText)) : "",
    originHTML ? fact("Origins", originHTML) : "",
  ].join("");
  if (run.unreadable) {
    // The run's files come from a newer rotari; only the reason is known.
    document.getElementById("app").innerHTML =
      '<div class="empty error">' + esc(run.unreadable) + "</div>";
    return;
  }
  if (!Array.isArray(run.jobs)) {
    document.getElementById("app").innerHTML =
      '<div class="empty">Loading run details…</div>';
    return;
  }
  (run.jobs || []).forEach((job) => {
    const attemptID =
      selectedAttemptByJob[q.project_name + "/" + runID + "/" + job.id];
    if (attemptID) selectJobAttemptFields(job, attemptID);
  });
  const latest = latestRun(q);
  const goToRun =
    run.cwd && run.cwd !== "-" ? ["cd " + shellQuote(run.cwd)] : [];
  const retry =
    "# To retry failed or unfinished jobs from this run\n" +
    (goToRun.length ? goToRun[0] + "\n" : "") +
    "rotari retry -r " +
    shellQuote(runID) +
    (latest && latest.run_id === runID
      ? ""
      : "\nrotari retry -r " + shellQuote(runID) + " --job-id JOB_ID");
  document.getElementById("app").innerHTML =
    smokeVerdictHTML(run) +
    runNotesHTML(run) +
    commandGuideHTML(retry, [
      ...goToRun,
      "rotari retry -r " + shellQuote(runID),
    ]) +
    runCardsHTML(run) +
    ((run.jobs || []).length
      ? runJobsHTML(q, run, runID)
      : '<div class="empty">No job definitions yet.</div>');
}
// selectJobAttemptFields shows an older attempt in a job's row: the row
// already shows the latest attempt with the job's summary result.
function selectJobAttemptFields(job, attemptID) {
  const attempt = (job.attempts || []).find((item) => item.id === attemptID);
  if (!attempt || attempt === job.attempts[0]) return;
  job.attempt_id = attempt.id;
  job.result = attempt.result;
  job.execution_status = attempt.execution_status;
  job.diagnosis_outdated = false;
  job.submitted_at = attempt.submitted_at;
  job.finished_at = attempt.finished_at;
  job.elapsed = attempt.elapsed;
  job.scheduler_state = attempt.scheduler_state;
  // A wait belongs to the job's latest attempt.
  job.wait_reason = "";
  job.wait = null;
}
// waitKindLabels name runview.Wait kinds for people.
const waitKindLabels = {
  rotari_limit: "rotari limit",
  dependency: "dependency",
  awaiting_dispatch: "awaiting dispatch",
  scheduler_capacity: "busy cluster",
  scheduler_account_limit: "account limit",
  scheduler_blocked: "blocked in scheduler",
  scheduler_other: "other scheduler reason",
  scheduler_queue: "scheduler queue",
};
function waitKindLabel(kind) {
  return waitKindLabels[kind] || kind;
}
// jobWaitHTML explains, under an active run's job status, why the job has
// not started (status and show's wait reason), with its kind and when the
// scheduler last reported it in the title.
function jobWaitHTML(job) {
  if (!job.wait_reason) return "";
  const wait = job.wait || {};
  const title = [
    wait.kind ? "Kind: " + waitKindLabel(wait.kind) : "",
    wait.observed_at ? "Observed " + formatDateTime(wait.observed_at) : "",
  ]
    .filter(Boolean)
    .join("\n");
  return (
    '<div class="meta job-wait"' +
    (title ? ' title="' + esc(title) + '"' : "") +
    ">" +
    esc(job.wait_reason) +
    "</div>"
  );
}
// runWaitsCard counts an active run's waits by kind and shows each
// executor's occupied slots against its limit (status --json's waits).
function runWaitsCard(run, card) {
  const waits = run.waits;
  if (!waits) return "";
  const kinds = Object.entries(waits.by_kind || {}).sort((a, b) => b[1] - a[1]);
  const total = kinds.reduce((sum, [, count]) => sum + count, 0);
  const lanes = Object.entries(waits.executors || {})
    .sort((a, b) => a[0].localeCompare(b[0]))
    .map(
      ([name, lane]) =>
        name +
        " " +
        lane.occupied +
        (lane.limit ? "/" + lane.limit : "") +
        " slots",
    );
  return card(
    "Waiting",
    total,
    esc(
      kinds
        .map(([kind, count]) => count + " " + waitKindLabel(kind))
        .join(" · "),
    ),
    lanes.length
      ? '<div class="run-card-detail meta">' + esc(lanes.join(" · ")) + "</div>"
      : "",
  );
}
// runJobColumns are the run page's job table columns (columnTable) between
// the selection box and the row's actions.
const runJobColumns = [
  { key: "name", label: "Job", show: "fixed" },
  { key: "status", label: "Status", show: "fixed" },
  { key: "exit", label: "Exit", show: "fixed" },
  { key: "attempt", label: "Attempt", show: "shown" },
  { key: "id", label: "Job ID", show: "hidden" },
  { key: "hosts", label: "Hosts", show: "shown" },
  { key: "executor", label: "Executor", show: "auto" },
  { key: "options", label: "Executor options", show: "auto" },
  { key: "stage", label: "Stage", show: "auto" },
  { key: "tags", label: "Tags", show: "auto" },
  { key: "gpus", label: "GPUs", show: "auto" },
  { key: "probe", label: "Probe", show: "shown" },
  { key: "cpus", label: "CPUs", show: "auto" },
  { key: "cpu_hours", label: "CPU core-hours", show: "hidden" },
  { key: "gpu_hours", label: "GPU hours", show: "hidden" },
  { key: "depends", label: "Dependencies", show: "auto" },
  { key: "working_directory", label: "Working directory", show: "auto" },
  { key: "started", label: "Started", show: "shown" },
  { key: "finished", label: "Finished", show: "hidden" },
  { key: "duration", label: "Duration", show: "shown" },
];
// columnTable draws a table whose columns the viewer can turn on and off
// from a Columns menu (a run's jobs, a project's queue). A column is "fixed"
// (always shown), "shown" or "hidden" by default, or "auto": shown only when
// its value differs between rows (cell.same, or else its HTML). The viewer's
// choices are kept per browser under rotari-NAME-columns. Every column stays
// in the table, so sorting and clamping find it by its data-sort key; one
// that is turned off carries the hidden attribute. Each row gives its
// attributes, its cells by column key, and the HTML of its cells before
// (lead) and after (trail) the columns; header gives the matching headers.
function columnTable(name, columns, rows, header, className) {
  const choices = tableColumnChoices(name);
  const shownColumns = columns.map((column) => {
    const same =
      new Set(
        rows.map((row) => {
          const cell = row.cells[column.key];
          return cell.same !== undefined ? cell.same : cell.html;
        }),
      ).size <= 1;
    const auto =
      column.show === "fixed" ||
      column.show === "shown" ||
      (column.show === "auto" && !same);
    const shown =
      column.show === "fixed" || (choices[column.key] ?? auto) === true;
    return { ...column, same, shown };
  });
  const hidden = (column) => (column.shown ? "" : " hidden");
  const menu =
    '<details class="popup-menu columns-menu"' +
    popupMenuAttributes(name + "-columns") +
    '><summary>Columns</summary><div class="popup-menu-items"><p class="meta">Columns whose values are the same for every row start hidden.</p>' +
    shownColumns
      .filter((column) => column.show !== "fixed")
      .map(
        (column) =>
          '<label><input type="checkbox" data-table="' +
          name +
          '" data-column="' +
          column.key +
          '"' +
          (column.shown ? " checked" : "") +
          ' data-change-action="setTableColumn"> ' +
          column.label +
          (column.show === "auto" && column.same
            ? ' <span class="meta">same for all</span>'
            : "") +
          "</label>",
      )
      .join("") +
    "</div></details>";
  const table =
    '<table class="runs ' +
    className +
    '"><thead><tr>' +
    (header.lead || "") +
    shownColumns
      .map(
        (column) =>
          '<th data-sort="' +
          column.key +
          '"' +
          hidden(column) +
          ">" +
          column.label +
          "</th>",
      )
      .join("") +
    (header.trail || "") +
    "</tr></thead><tbody>" +
    rows
      .map(
        (row) =>
          "<tr" +
          (row.attributes || "") +
          ">" +
          (row.lead || "") +
          shownColumns
            .map((column) => {
              const cell = row.cells[column.key];
              return (
                "<td" +
                (cell.className ? ' class="' + cell.className + '"' : "") +
                (cell.sort !== undefined
                  ? ' data-sort-value="' + esc(cell.sort) + '"'
                  : "") +
                hidden(column) +
                ">" +
                cell.html +
                "</td>"
              );
            })
            .join("") +
          (row.trail || "") +
          "</tr>",
      )
      .join("") +
    "</tbody></table>";
  return { menu, table };
}
function tableColumnChoices(name) {
  try {
    const value = JSON.parse(
      localStorage.getItem("rotari-" + name + "-columns") || "{}",
    );
    return value && typeof value === "object" ? value : {};
  } catch {
    return {};
  }
}
function setTableColumn(input) {
  const choices = tableColumnChoices(input.dataset.table);
  choices[input.dataset.column] = input.checked;
  try {
    localStorage.setItem(
      "rotari-" + input.dataset.table + "-columns",
      JSON.stringify(choices),
    );
  } catch {
    // The choice then lasts until the next render.
  }
  render();
}
// runJobsHTML draws a run's jobs table under its Jobs heading, selection
// buttons, Columns menu, and toolbar.
function runJobsHTML(q, run, runID) {
  // The Probe column is there when any attempt of the run saved a probe
  // report: not "auto", which would hide it when every job failed the same
  // way, as when all of them landed on one bad node.
  const probed = run.jobs.some((job) =>
    (job.attempts || []).some(
      (attempt) => (attempt.probes || []).length || attempt.probes_error,
    ),
  );
  const { menu, table } = columnTable(
    "run",
    probed
      ? runJobColumns
      : runJobColumns.filter((column) => column.key !== "probe"),
    run.jobs.map((job) => ({
      attributes: ' data-job-id="' + esc(job.id) + '"',
      lead:
        '<td class="selection"><input class="job-selection" type="checkbox" aria-label="Select ' +
        esc(job.id) +
        '"></td>',
      cells: runJobCells(q, run, runID, job),
      trail: runJobActions(q, run, runID, job, probed),
    })),
    {
      lead: '<th class="selection"></th>',
      trail:
        '<th class="actions"><span class="visually-hidden">Actions</span></th>',
    },
    "run-jobs",
  );
  return (
    '<div class="table-bar run-jobs-bar"><h2>Jobs</h2>' +
    runSelectionHTML() +
    menu +
    "</div>" +
    runActionsHTML(q, run, runID) +
    table
  );
}
// runSelectionHTML is the jobs table's selection buttons and count. They
// change only the check boxes; updateSelectedRunJobs (web_app_actions.js)
// enables them and keeps the count.
function runSelectionHTML() {
  return (
    '<div class="toolbar run-selection" role="group" aria-label="Select jobs">' +
    '<button type="button" data-action="selectAllRunJobs" title="Select every job">Select all</button>' +
    '<button type="button" class="select-failed" data-action="selectFailedJobs">Select failed</button>' +
    '<button type="button" class="select-failed-unfinished" data-action="selectFailedUnfinishedJobs">Select failed + unfinished</button>' +
    '<button type="button" class="unselect-all" disabled data-action="clearSelectedJobs" title="Clear all selected jobs">Unselect all</button>' +
    '<span class="selection-count meta" aria-live="polite"></span></div>'
  );
}
// runActionsHTML is the run page's toolbar: actions on the checked jobs on
// the left, then the run's own actions on the right: Files for the
// directory holding the basedir on the live server, View config snapshot,
// Cancel run while the run is running, and Delete run. Buttons that need a
// selection start disabled until updateSelectedRunJobs enables them.
function runActionsHTML(q, run, runID) {
  const data =
    ' data-project="' + esc(q.project_name) + '" data-run="' + esc(runID) + '"';
  const filesButton = runFilesButton(q.project_name, runID);
  return (
    '<div class="toolbar web-copy-controls run-toolbar">' +
    '<button type="button" class="create-selected" disabled' +
    data +
    ' data-action="copySelectedJobs" data-args="[false]" title="Replace the queue with the selected jobs">Create queue</button>' +
    '<button type="button" class="append-selected" disabled' +
    data +
    ' data-action="copySelectedJobs" data-args="[true]" title="Add the selected jobs to the queue">Append to queue</button>' +
    '<button type="button" class="run-ai" disabled title="Prepare run report"' +
    data +
    ' data-action="showRunReport">Report</button>' +
    '<button type="button" class="cancel-selected-jobs" disabled data-action="controlSelectedRunJobs" data-args="[&quot;cancel&quot;]">Cancel selected</button>' +
    '<button type="button" class="suspend-resume-selected-jobs" disabled data-action="controlSelectedRunJobs" data-args="[&quot;suspend-resume&quot;]">Suspend selected</button>' +
    (typeof window.__ROTARI_STATIC_STATE__ === "undefined"
      ? '<button type="button" class="resubmit-selected-jobs" disabled data-action="resubmitSelectedRunJobs" title="Run the selected jobs again in this run, optionally with other executor options">Resubmit selected</button>'
      : "") +
    '<span class="toolbar-gap"></span>' +
    filesButton +
    '<button type="button" class="run-config-snapshot" data-action="showConfig" data-args="[true]"' +
    (run.context?.config_snapshot_paths?.length
      ? ' title="View the configuration saved with this run"'
      : ' disabled title="No config snapshot"') +
    ">View config snapshot</button>" +
    (run.lifecycle === "interrupted"
      ? recoverRunButton(q.project_name, runID)
      : "") +
    (run.running
      ? '<button type="button" class="cancel-run"' +
        data +
        ' data-action="cancelRun">Cancel run</button>'
      : "") +
    '<button type="button" class="delete-run"' +
    data +
    (run.running
      ? ' disabled title="Running runs cannot be deleted"'
      : ' title="Delete run history"') +
    ' data-action="deleteRun">Delete run</button></div>'
  );
}
function showRunReport(button) {
  const project = state.projects.find(
    (item) => item.project_name === button.dataset.project,
  );
  const run =
    project && project.runs.find((item) => item.run_id === button.dataset.run);
  if (run) showAIReport(project, run, null, selectedRunJobIDs());
}
// copyButtonHTML is a small icon that copies value; label names it.
function copyButtonHTML(value, label) {
  return (
    '<button class="table-copy identity-copy" type="button" title="Copy ' +
    label +
    '" aria-label="Copy ' +
    label +
    '" data-copy-value="' +
    esc(value) +
    '" data-copy-title="Copy ' +
    label +
    '" data-action="copyIdentityValue">' +
    copyIconSVG +
    "</button>" +
    sendValueButtonHTML(value, label, "table-copy identity-copy")
  );
}
// sendValueButtonHTML types a value beside its copy button into the terminal, as a word
// of a command, on a page that has the terminal.
function sendValueButtonHTML(value, label, classes) {
  if (!document.getElementById("terminal-button")) return "";
  return (
    '<button class="' +
    classes +
    ' terminal-send" type="button" title="Send ' +
    label +
    ' to the terminal" aria-label="Send ' +
    label +
    // A command is already a command, and anything else is one word of one.
    ' to the terminal" data-send-' +
    (label === "command" ? "text" : "value") +
    '="' +
    esc(value) +
    '" data-action="sendToTerminal"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 12h15"></path><path d="m13 6 6 6-6 6"></path></svg></button>'
  );
}
// idTailHTML shows a long ID by its end, which tells a run's attempts
// apart (.id-tail in web_shell.css); its text and title keep the whole ID.
// assets.go writes the same markup on the Recent jobs page.
function idTailHTML(id) {
  return (
    '<span class="id-tail" title="' +
    esc(id) +
    '"><bdi>' +
    esc(id) +
    "</bdi></span>"
  );
}
// runTimeCell shows a job's time without the date when it is the run's start
// date; the full time is in its title and sorts the column.
function runTimeCell(value, run) {
  if (!value) return { className: "time-cell", html: "-" };
  const day = (run.started_at || "").slice(0, 11);
  const short =
    day.length === 11 && value.startsWith(day)
      ? value.slice(11).replace(/ [A-Z]+$/, "")
      : value;
  return {
    className: "time-cell",
    sort: value,
    html: '<span title="' + esc(value) + '">' + esc(short) + "</span>",
  };
}
// elapsedSeconds reads a duration as rotari formats it ("5s", "3m 05s",
// "2h 07m") for sorting.
function elapsedSeconds(text) {
  const units = { h: 3600, m: 60, s: 1 };
  let total = 0;
  for (const match of String(text).matchAll(/(\d+)([hms])/g))
    total += Number(match[1]) * units[match[2]];
  return total;
}
function attemptCPUs(j) {
  const attempt = (j.attempts || []).find((a) => a.id === j.attempt_id);
  if (attempt && attempt.cpus != null)
    return (
      attempt.cpus +
      (attempt.cpus_source ? " (" + attempt.cpus_source + ")" : "")
    );
  return j.cpus != null ? j.cpus + " (assumed)" : "";
}
function runUsageHoursCell(j, key) {
  const carried = !!j.carried;
  const attempt = carried
    ? j.carried_usage
    : (j.attempts || []).find((item) => item.id === j.attempt_id)?.usage;
  const error =
    j.usage_error ||
    (j.attempts || []).find((item) => item.id === j.attempt_id)?.usage_error;
  if (error)
    return {
      html:
        '<span class="error" title="' +
        esc(error) +
        '">usage unavailable: ' +
        esc(error) +
        "</span>",
    };
  if (!attempt) return { html: "-" };
  const value = attempt[key];
  const formatted =
    value == null
      ? "unknown"
      : Number(value).toFixed(1) +
        (attempt.running ? "*" : "") +
        (attempt.end_estimated ? "~" : "");
  const total = j.usage || {};
  const totalLine =
    !carried && total.attempts > 1
      ? '<div class="meta">Σ ' +
        total.attempts +
        " attempts: " +
        (total[key] == null ? "unknown" : Number(total[key]).toFixed(1)) +
        (total.unmeasured_attempts
          ? " (" + total.unmeasured_attempts + " unmeasured)"
          : "") +
        "</div>"
      : "";
  const carriedLine =
    carried && j.origin
      ? '<div class="meta">carried from ' + esc(j.origin.run_id) + "</div>"
      : "";
  return {
    sort: value == null ? "-" : String(value),
    html:
      '<span title="Allocated hours: wall time × recorded count' +
      (attempt.end_estimated
        ? "; ~ measured up to the run's end, since the attempt recorded no end"
        : "") +
      '">' +
      formatted +
      "</span>" +
      totalLine +
      carriedLine,
  };
}
// runJobCells is a job's cell in each of runJobColumns: its HTML, and its
// sort value when that differs from the text.
function runJobCells(q, run, runID, j) {
  const result = j.result;
  const carried =
    j.origin && (!j.attempt_id || j.attempt_id === (j.origin.attempt_id || ""));
  const hosts = (result && result.hosts) || [];
  const commandText = (j.command || []).join(" ");
  const plain = (value, copyLabel) => ({
    html:
      esc(value || "-") +
      (value && copyLabel ? copyButtonHTML(value, copyLabel) : ""),
  });
  const attemptMenu =
    (j.attempts || []).length > 1
      ? '<details class="popup-menu attempt-menu"' +
        popupMenuAttributes(attemptMenuKey(q.project_name, runID, j.id)) +
        '><summary title="Select attempt" aria-label="Select attempt"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m7 10 5 5 5-5"></path></svg></summary><div class="attempt-options">' +
        j.attempts
          .map(
            (attempt, index) =>
              '<button type="button" class="' +
              (attempt.id === j.attempt_id ? "selected" : "") +
              '" ' +
              actionAttributes(
                "selectJobAttempt",
                q.project_name,
                runID,
                j.id,
                attempt.id,
              ) +
              ">" +
              (index === 0 ? "Latest: " : "") +
              (attempt.attempt_number
                ? "#" + attempt.attempt_number + " "
                : "") +
              esc(attempt.id) +
              ((attempt.hosts || []).length
                ? ' <span class="meta">on ' +
                  esc(attempt.hosts.join(",")) +
                  "</span>"
                : "") +
              (attempt.label
                ? ' <span class="meta job-label">' +
                  esc(attempt.label) +
                  "</span>"
                : "") +
              "</button>",
          )
          .join("") +
        "</div></details>"
      : "";
  const status = jobDisplayStatus(j, run);
  return {
    name: {
      className: "job-cell",
      sort: j.name || j.id,
      html:
        '<div class="job-title"><strong>' +
        esc(j.name || "-") +
        "</strong>" +
        (j.name ? copyButtonHTML(j.name, "job name") : "") +
        "</div>" +
        // The label the job wrote for the attempt shown; text only.
        (j.label
          ? '<div class="meta job-label" title="Label written to $ROTARI_LABEL_FILE">' +
            esc(j.label) +
            copyButtonHTML(j.label, "label") +
            "</div>"
          : j.label_error
            ? '<div class="error job-label">label unreadable: ' +
              esc(j.label_error) +
              "</div>"
            : "") +
        (carried
          ? '<div class="meta">carried from ' + esc(j.origin.run_id) + "</div>"
          : "") +
        attemptSourceHTML(j) +
        '<div class="job-command" data-clamp="command">' +
        esc(commandText) +
        copyButtonHTML(commandText, "command") +
        "</div>",
    },
    status: { sort: status, html: statusPill(status) + jobWaitHTML(j) },
    exit: {
      html:
        (result ? esc(result.exit_code) : "-") +
        (result && result.error
          ? '<div class="error">' + esc(result.error) + "</div>"
          : "") +
        (result && result.retry_skipped
          ? '<div class="meta">not retried: ' +
            esc(result.retry_skipped) +
            "</div>"
          : "") +
        // Other jobs that wrote files this one wrote (run --watch-dir);
        // the job's Artifacts list names the files.
        ((result && result.written_overlaps) || [])
          .map(
            (overlap) =>
              '<div class="written-overlap"><span class="written-warning">⚠</span> ' +
              esc(describeWrittenOverlap(overlap)) +
              ": " +
              writtenOverlapLink(overlap) +
              "</div>",
          )
          .join("") +
        (result && result.written_overlaps_omitted
          ? '<div class="written-overlap"><span class="written-warning">⚠</span> ' +
            esc(describeOmittedOverlaps(result.written_overlaps_omitted)) +
            "</div>"
          : "") +
        (result && result.missing_written && result.missing_written.length
          ? '<div class="written-overlap"><span class="written-warning">⚠</span> wrote nothing matching: ' +
            esc(result.missing_written.join(", ")) +
            "</div>"
          : "") +
        (result &&
        result.required_written_missing &&
        result.required_written_missing.length
          ? '<div class="written-overlap"><span class="written-warning">⚠</span> required output missing: ' +
            esc(result.required_written_missing.join(", ")) +
            "</div>"
          : "") +
        (result && result.written_error
          ? '<div class="written-overlap"><span class="written-warning">⚠</span> ' +
            esc(result.written_error) +
            "</div>"
          : ""),
    },
    attempt: {
      className: "id-cell",
      sort: j.attempt_id || "-",
      html: j.attempt_id
        ? idTailHTML(j.attempt_id) +
          copyButtonHTML(j.attempt_id, "attempt ID") +
          attemptMenu
        : "-" + attemptMenu,
    },
    id: {
      className: "id-cell",
      html:
        '<span class="mono">' +
        esc(j.id) +
        "</span>" +
        copyButtonHTML(j.id, "job ID"),
    },
    hosts: {
      html: hosts.length
        ? hosts.map(hostLinkHTML).join(",") +
          copyButtonHTML(hosts.join(","), "hosts") +
          failedNodeLoadHTML(j)
        : "-",
    },
    executor: plain(j.executor || "default"),
    // Options a resubmit added follow the job's own, marked as such.
    options: plain(
      [
        ...(j.executor_options || []),
        ...(j.resubmit_executor_options?.length
          ? ["(resubmit: " + j.resubmit_executor_options.join(" ") + ")"]
          : []),
      ].join(" "),
      "executor options",
    ),
    stage: plain(j.stage, "stage name"),
    tags: plain(formatTags(j.tags), "tags"),
    gpus: attemptGPUsCell(j),
    probe: attemptProbeCell(j),
    cpus: plain(attemptCPUs(j)),
    cpu_hours: runUsageHoursCell(j, "cpu_hours"),
    gpu_hours: runUsageHoursCell(j, "gpu_hours"),
    depends: plain(formatDependencies(j)),
    working_directory: plain(j.working_directory, "working directory"),
    started: runTimeCell(j.submitted_at, run),
    finished: runTimeCell(j.finished_at, run),
    duration: {
      className: "time-cell",
      sort: j.elapsed ? String(elapsedSeconds(j.elapsed)) : "-",
      html: esc(j.elapsed || "-"),
    },
  };
}
// attemptSourceHTML warns when the shown attempt started from code other
// than its run recorded, such as after an earlier job committed (RUN-15),
// or when its record cannot be read; the run's Source lists the rest.
function attemptSourceHTML(j) {
  const attempt = (j.attempts || []).find((a) => a.id === j.attempt_id);
  if (!attempt) return "";
  if (attempt.source_error)
    return (
      '<div class="error attempt-source">source unreadable: ' +
      esc(attempt.source_error) +
      "</div>"
    );
  if (!attempt.source || !attempt.source.differs) return "";
  return (
    '<div class="written-overlap attempt-source" title="This attempt did not start from the code its run recorded">' +
    '<span class="written-warning">⚠</span> source: ' +
    sourceLabelHTML(
      attempt.source_label || "",
      [attempt.source.revision, attempt.source.run_revision],
      attempt.id,
    ) +
    "</div>"
  );
}
// attemptGPUs is the GPU count the shown attempt recorded, with its source,
// such as "2 (slurm)"; before the attempt records one, a job given
// --assume-gpus has that fallback count, as rotari show prints it.
function attemptGPUs(j) {
  const attempt = (j.attempts || []).find((a) => a.id === j.attempt_id);
  if (attempt && attempt.gpus != null)
    return (
      attempt.gpus +
      (attempt.gpus_source ? " (" + attempt.gpus_source + ")" : "")
    );
  return j.gpus != null ? j.gpus + " (assumed)" : "";
}
// nodeLoadText is how busy a node was (model.NodeLoad), as show -j prints it.
function nodeLoadText(node) {
  const parts = [];
  if (node.load)
    parts.push(
      "load " +
        node.load.one.toFixed(1) +
        (node.cpus ? " (" + node.cpus + " CPUs)" : ""),
    );
  if (node.memory_available_bytes != null && node.memory_total_bytes != null)
    parts.push(
      "memory " +
        (node.memory_available_bytes / 2 ** 30).toFixed(1) +
        " of " +
        (node.memory_total_bytes / 2 ** 30).toFixed(1) +
        " GiB available",
    );
  return parts.join(", ");
}
// failedNodeLoadHTML is, under a failed job's hosts, how busy its node was at
// the failure, with the start in its title.
function failedNodeLoadHTML(j) {
  const attempt = shownAttempt(j);
  const node = attempt?.node_at_finish;
  if (!node || !attempt.result?.exit_code) return "";
  const start = attempt.node_at_start;
  return (
    '<div class="meta node-load" title="' +
    esc(
      "At the failure" +
        (start ? "; at the start: " + nodeLoadText(start) : ""),
    ) +
    '">' +
    esc(nodeLoadText(node)) +
    "</div>"
  );
}
// shownAttempt is the attempt a job row shows, if it ran in this run.
function shownAttempt(j) {
  return (j.attempts || []).find((a) => a.id === j.attempt_id);
}
// attemptGPUsCell is the GPUs cell: the shown attempt's recorded count,
// marked when rotari probe, run in that attempt, saw fewer usable GPUs than
// it was allocated.
function attemptGPUsCell(j) {
  const text = attemptGPUs(j);
  const attempt = shownAttempt(j);
  const seen =
    attempt && attempt.gpus != null
      ? (attempt.probes || [])
          .map((probe) => probe.report?.gpus?.usable)
          .filter((usable) => usable != null && usable < attempt.gpus)
      : [];
  if (!seen.length) return { html: esc(text || "-") };
  const fewest = Math.min(...seen);
  return {
    sort: text,
    html:
      '<span class="written-overlap probe-gpus" title="' +
      esc(
        "allocated " + attempt.gpus + ", seen " + fewest + " by rotari probe",
      ) +
      '">' +
      esc(text) +
      ' <span class="written-warning">⚠</span> seen ' +
      fewest +
      "</span>",
  };
}
// attemptProbeCell sums up what rotari probe found in the shown attempt
// (jobstatus.ProbeVerdict): "ok", or the requirements it did not meet.
function attemptProbeCell(j) {
  const attempt = shownAttempt(j);
  if (!attempt) return { html: "-" };
  if (attempt.probes_error)
    return {
      sort: "unreadable",
      html: '<span class="error">unreadable</span>',
    };
  const verdict = attempt.probe_verdict || "";
  if (!verdict) return { html: "-" };
  if (verdict === "ok") return { sort: verdict, html: "ok" };
  const text = verdict.replace(/^FAIL /, "✗ ");
  return {
    sort: verdict,
    html:
      '<span class="error probe-verdict" title="' +
      esc(verdict) +
      '">' +
      esc(text) +
      "</span>",
  };
}
// runJobActions is a job row's actions cell, last in the row: the log, the
// artifacts of a finished job and, where launching is available, a launch
// on its working directory, the diagnosis of a failed job, in a run where
// some job saved a probe report the shown attempt's probes, the job's notes,
// its report, and its path.
function runJobActions(q, run, runID, j, probed) {
  const result = j.result;
  // A carried job's log and artifacts are asked for in this run without an
  // attempt; the server follows every carry to the attempt that produced
  // the result (jobstatus.ResultAttemptDir).
  const carried =
    j.origin && (!j.attempt_id || j.attempt_id === (j.origin.attempt_id || ""));
  const logRun = runID;
  const logJob = j.id;
  const logAttemptID = carried ? "" : j.attempt_id;
  const jobData =
    ' data-project="' +
    esc(q.project_name) +
    '" data-run="' +
    esc(runID) +
    '" data-job="' +
    esc(j.id) +
    '"';
  // A finished job's log is its result's attempt, in the origin run for a
  // carried job; an unfinished job's log is its current attempt.
  const started = !!j.submitted_at || !!result || run.running;
  const viewLog = result
    ? '<button class="view-log" data-project="' +
      esc(q.project_name) +
      '" data-log-run="' +
      esc(logRun) +
      '" data-log-job="' +
      esc(logJob) +
      '" data-attempt="' +
      esc(logAttemptID) +
      '" data-log-mode="' +
      esc(j.log_mode || "merge") +
      '" data-action="log">Log</button>'
    : '<button class="view-log"' +
      jobData +
      ' data-attempt="' +
      esc(j.attempt_id || "") +
      '" data-log-mode="' +
      esc(j.log_mode || "") +
      '"' +
      (started ? "" : ' disabled title="Job has not started yet"') +
      ' data-action="showLog">Log</button>';
  const diagnoses = (result && result.diagnoses) || [];
  const diagnosisStatus = (result && result.diagnosis_status) || "";
  const failed = !!(result && result.exit_code !== 0);
  const diagnosisControl = !failed
    ? ""
    : diagnosisStatus || diagnoses.length
      ? '<button class="diagnosis" data-diagnoses="' +
        esc(
          JSON.stringify({
            status: diagnosisStatus,
            note: result.diagnosis_note || "",
            outdated: !!j.diagnosis_outdated,
            diagnoses: diagnoses,
          }),
        ) +
        '" data-action="showDiagnosis">Diagnosis</button>'
      : '<button class="diagnosis" disabled title="Available after a finalized failed result with saved analysis">Diagnosis</button>';
  const noteLabels = j.note_labels || [];
  const notesControl = noteLabels.length
    ? '<button class="view-notes" data-notes="' +
      esc(JSON.stringify(noteLabels)) +
      '" data-action="showNotes">Notes (' +
      noteLabels.length +
      ")</button>"
    : '<button class="view-notes" disabled title="No notes on this job; add one with rotari notes add --page ATTEMPT_ID TEXT">Notes</button>';
  const probeAttempt = shownAttempt(j);
  const probesControl = !probed
    ? ""
    : probeAttempt &&
        ((probeAttempt.probes || []).length || probeAttempt.probes_error)
      ? '<button class="view-probes" data-probes="' +
        esc(
          JSON.stringify({
            probes: probeAttempt.probes || [],
            error: probeAttempt.probes_error || "",
          }),
        ) +
        '" data-action="showProbes">Probe</button>'
      : '<button class="view-probes" disabled title="No probe in this attempt; put rotari probe in front of the job\'s command, such as rotari probe --require-gpus 1 &amp;&amp; python train.py">Probe</button>';
  // An unfinished job's artifacts are its current attempt's, as its log is;
  // its record exists once the attempt has started.
  const artifactAttemptID = result ? logAttemptID : j.attempt_id || "";
  const artifactsReady = !!result || !!j.submitted_at;
  const notStarted = ' disabled title="Job has not started yet"';
  const artifacts = artifactsReady
    ? '<button class="view-artifacts" ' +
      actionAttributes(
        "showArtifacts",
        q.project_name,
        logRun,
        logJob,
        artifactAttemptID,
      ) +
      ">Artifacts</button>"
    : '<button class="view-artifacts"' + notStarted + ">Artifacts</button>";
  return actionsCell([
    viewLog,
    artifacts,
    diagnosisControl,
    probesControl,
    notesControl,
    '<button class="job-ai" title="Prepare job report"' +
      jobData +
      ' data-action="showJobReport">Report</button>',
    resubmitJobButton(run, j),
    pathButton(
      state.base_dir +
        "/projects/" +
        q.project_name +
        "/runs/" +
        runID +
        "/" +
        j.id,
    ),
  ]);
}
// resubmitJobButton opens the resubmit dialog for one job of a run that is
// still running and that the job has not succeeded in; a finished run's
// jobs are rerun with rotari retry instead.
// A static export cannot send requests, so it shows none.
function resubmitJobButton(run, j) {
  if (
    typeof window.__ROTARI_STATIC_STATE__ !== "undefined" ||
    !run.running ||
    jobDisplayStatus(j, run).startsWith("success")
  )
    return "";
  return (
    '<button class="resubmit-job" ' +
    actionAttributes("resubmitRunJob", j.id) +
    ' title="Run this job again in this run, optionally with other executor options">Resubmit</button>'
  );
}
// startedByLabel shows how a run was started as model.StartedBy.Label
// does: "cli", or "cli · claude-code" with an actor.
function startedByLabel(startedBy) {
  return startedBy.actor
    ? startedBy.interface + " · " + startedBy.actor
    : startedBy.interface;
}
// runWarningsFact gives the warnings the run journaled in its progress
// (runview.RunWarnings): their count, opening to the most recent of them.
function runWarningsFact(warnings) {
  if (!warnings || !warnings.count) {
    return "";
  }
  const recent = warnings.recent || [];
  const shown =
    recent.length < warnings.count
      ? " (the last " + recent.length + " shown)"
      : "";
  return fact(
    "Warnings",
    '<details class="run-warnings"><summary>' +
      esc(warnings.count) +
      esc(shown) +
      "</summary><ul>" +
      recent.map((warning) => "<li>" + esc(warning) + "</li>").join("") +
      "</ul></details>",
  );
}
// fact is one "Label: value" entry of a page's facts line; valueHTML is
// already escaped.
function fact(label, valueHTML) {
  return (
    '<span class="fact"><span class="fact-label">' +
    label +
    ":</span> " +
    valueHTML +
    "</span>"
  );
}
// runNotesHTML shows the notes on a run itself, oldest first; notes on a job
// are behind that job's Notes button.
function runNotesHTML(run) {
  const notes = (run.notes || []).filter((note) => !note.job_id);
  if (!notes.length) return "";
  return (
    '<div class="run-notes">' +
    notes
      .map(
        (note) =>
          '<div class="run-note"><div class="run-note-meta">Note · ' +
          esc(note.created_at ? formatDateTime(note.created_at) : "") +
          '</div><div class="run-note-body">' +
          (note.title ? "<h3>" + esc(note.title) + "</h3>" : "") +
          renderMarkdown(note.text) +
          noteAttachmentHTML(note, notesPageKey()) +
          "</div></div>",
      )
      .join("") +
    "</div>"
  );
}
// jobCountGroups are the Jobs card's groups, in the order its bar and
// counts list them.
const jobCountGroups = [
  ["ok", "succeeded"],
  ["bad", "failed"],
  ["run", "in progress"],
  ["pending", "pending"],
  ["warn", "blocked"],
  ["off", "other"],
];
// jobCountGroup groups a job's displayed status (jobDisplayStatus) by its
// tone, telling jobs waiting to start from the rest of the "off" tone. All
// shells counts a project's last run with its Go twin (status.go), and
// TestJobCountGroupMatchesInGoAndJS keeps the two in step.
function jobCountGroup(status) {
  const tone = statusTone(status);
  if (tone !== "off") return tone;
  const base = statusBase(status);
  return base === "pending" || base === "waiting" ? "pending" : "off";
}
// runCardsHTML summarises a run in four cards: its jobs by result, its
// failure causes, its wall time, and the host load when it ended.
function runCardsHTML(run) {
  const jobs = run.jobs || [];
  const counts = { ok: 0, bad: 0, run: 0, pending: 0, warn: 0, off: 0 };
  jobs.forEach((job) => counts[jobCountGroup(jobDisplayStatus(job, run))]++);
  const lineage = run.lineage_summary;
  const failures = (lineage && lineage.failures) || [];
  const failureCount = failures.reduce((sum, group) => sum + group.count, 0);
  const elapsed = lineage && lineage.run && lineage.run.elapsed;
  const context = run.context || {};
  const samples = context.load_samples || [];
  const load = samples.length
    ? samples[samples.length - 1]
    : context.started_load;
  const fixed = (value) => Number(value).toFixed(2);
  const card = (label, value, detail, extra = "") =>
    '<div class="run-card"><div class="run-card-label">' +
    label +
    '</div><div class="run-card-value">' +
    value +
    (detail ? " <small>" + detail + "</small>" : "") +
    "</div>" +
    extra +
    "</div>";
  const bar =
    '<div class="run-card-bar" aria-hidden="true">' +
    jobCountGroups
      .filter(([group]) => counts[group])
      .map(
        ([group]) =>
          '<span class="tone-' +
          (group === "pending" ? "off" : group) +
          '" style="flex:' +
          counts[group] +
          '"></span>',
      )
      .join("") +
    "</div>";
  // Succeeded, failed, in progress, and pending are always counted; blocked
  // and other only when a job is.
  const jobDetail = jobCountGroups
    .filter(([group]) => counts[group] || !["warn", "off"].includes(group))
    .map(([group, label]) => counts[group] + " " + label)
    .join(" · ");
  return (
    '<div class="run-cards">' +
    card("Jobs", jobs.length, esc(jobDetail), jobs.length ? bar : "") +
    card(
      "Failure causes",
      failureCount,
      esc(failures.map((group) => group.cause + " " + group.count).join(" · ")),
    ) +
    runWaitsCard(run, card) +
    card("Wall time", esc(elapsed || "-"), "") +
    card(
      "Load at end",
      load ? fixed(load.one) : "-",
      load ? "/ " + fixed(load.five) + " / " + fixed(load.fifteen) : "",
    ) +
    "</div>"
  );
}
const copyIconSVG =
  '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 9H5a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1h9a1 1 0 0 0 1-1v-4"></path><rect x="9" y="4" width="11" height="11" rx="1"></rect></svg>';
// commandGuideHTML is a command a reader can copy to a terminal.
// commandGuideHTML shows commands to copy. On a page with the terminal, sendCommands are
// what its send button types, joined into one line: a line break would run what came
// before it, and only the person may do that. They leave out comments and alternatives.
function commandGuideHTML(text, sendCommands) {
  const sendable =
    sendCommands?.length && document.getElementById("terminal-button");
  return (
    '<pre class="command-guide execution-guide command-example" data-copy-text="' +
    esc(text) +
    '">' +
    esc(text) +
    '<span class="command-guide-copied" role="status">Copied!</span>' +
    (sendable
      ? '<button class="command-guide-copy command-guide-send" type="button" title="Send to the terminal, without running it" aria-label="Send to the terminal, without running it" data-send-text="' +
        esc(sendCommands.join(" && ")) +
        '" data-action="sendToTerminal"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 12h15"></path><path d="m13 6 6 6-6 6"></path></svg></button>'
      : "") +
    '<button class="command-guide-copy" type="button" title="Copy command" aria-label="Copy command" data-icon="' +
    esc(copyIconSVG) +
    '" data-action="copyCommandGuide">' +
    copyIconSVG +
    "</button></pre>"
  );
}

function clientStatusLabel(status) {
  if (!status) return "unknown";
  switch (status.state) {
    case "attached":
      return "attached";
    case "detached":
      return (
        {
          async: "detached (async)",
          "ctrl-d": "detached (Ctrl-D)",
          disconnect: "detached (disconnect)",
        }[status.reason] || "detached"
      );
    case "cancelling":
      return "disconnecting/cancelling";
    case "completed":
      if (status.mode === "async") return "async (completed)";
      return (
        {
          "ctrl-d": "sync (completed; Ctrl-D detached)",
          disconnect: "sync (completed; disconnected)",
          "disconnect-cancel": "sync (completed; cancelled after disconnect)",
          "ctrl-c": "sync (completed; Ctrl-C)",
        }[status.reason] || "sync (completed)"
      );
    default:
      return status.mode === "async" ? "async (unknown)" : "unknown";
  }
}
function attemptMenuKey(projectName, runID, jobID) {
  return "attempt:" + projectName + "/" + runID + "/" + jobID;
}
function selectJobAttempt(projectName, runID, jobID, attemptID) {
  selectedAttemptByJob[projectName + "/" + runID + "/" + jobID] = attemptID;
  setPopupMenuOpen(attemptMenuKey(projectName, runID, jobID), false);
  render();
}
function setAttemptMenuOpen(projectName, runID, jobID, open) {
  setPopupMenuOpen(attemptMenuKey(projectName, runID, jobID), open);
}
// A popup menu in a table (a job's attempts or other actions, the Columns
// menu) is a <details class="popup-menu"> whose open state is kept by key,
// so the periodic re-render leaves it open; a press outside closes it. Its
// items are placed in the viewport beside the menu's button, so the
// sideways-scrolling #app does not clip them.
const openPopupMenus = new Set();
function popupMenuAttributes(key) {
  return (
    ' data-menu-key="' +
    esc(key) +
    '" data-toggle-action="popupMenuToggled"' +
    (openPopupMenus.has(key) ? " open" : "")
  );
}
function setPopupMenuOpen(key, open) {
  if (open) openPopupMenus.add(key);
  else openPopupMenus.delete(key);
}
function popupMenuToggled(menu) {
  setPopupMenuOpen(menu.dataset.menuKey, menu.open);
  placePopupMenu(menu);
}
// placePopupMenu puts an open menu's items under its button, aligned to the
// button's right edge, or above the button when there is no room below.
function placePopupMenu(menu) {
  const items = menu.querySelector(":scope > div");
  const button = menu.querySelector(":scope > summary");
  if (!menu.open || !items || !button) return;
  const rect = button.getBoundingClientRect();
  items.style.position = "fixed";
  items.style.left = "auto";
  items.style.right =
    Math.max(8, document.documentElement.clientWidth - rect.right) + "px";
  const height = items.offsetHeight;
  const below = rect.bottom + 4;
  items.style.top =
    below + height > window.innerHeight && rect.top - 4 - height > 0
      ? rect.top - 4 - height + "px"
      : below + "px";
}
function placePopupMenus() {
  document.querySelectorAll("details.popup-menu[open]").forEach(placePopupMenu);
}
document.addEventListener("scroll", placePopupMenus, true);
window.addEventListener("resize", placePopupMenus);
function closePopupMenus(except) {
  document.querySelectorAll("details.popup-menu[open]").forEach((menu) => {
    if (menu === except) return;
    menu.open = false;
    setPopupMenuOpen(menu.dataset.menuKey, false);
  });
}
document.addEventListener("pointerdown", (event) => {
  const target = event.target instanceof Element ? event.target : null;
  closePopupMenus(target && target.closest("details.popup-menu"));
});
function renderMissing(message) {
  forgetRecentView();
  setCrumbs([["Not found"]], "");
  document.getElementById("page-title").textContent = "Not found";
  document.getElementById("summary").textContent = "";
  document.getElementById("app").innerHTML =
    '<a class="link" href="' +
    overviewPath() +
    '">All projects</a><p>' +
    esc(message) +
    "</p>";
}
function copyIconForValue(value, label) {
  return (
    '<button class="command-guide-copy identity-copy" type="button" title="Copy ' +
    label +
    '" aria-label="Copy ' +
    label +
    '" data-copy-value="' +
    esc(value) +
    '" data-copy-title="Copy ' +
    label +
    '" data-action="copyIdentityValue"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 9H5a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1h9a1 1 0 0 0 1-1v-4"></path><rect x="9" y="4" width="11" height="11" rx="1"></rect></svg></button>' +
    sendValueButtonHTML(value, label, "command-guide-copy identity-copy")
  );
}
// terminalHereIcon starts a shell where the page's run started, on a page that has the
// terminal. A static export has none.
function terminalHereIcon() {
  if (!document.getElementById("terminal-button")) return "";
  return '<button class="command-guide-copy identity-copy" type="button" title="Open a terminal here" aria-label="Open a terminal here" data-action="openTerminalHere"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 8 5 4-5 4"></path><path d="M12 17h7"></path></svg></button>';
}
async function copyIdentityValue(button) {
  try {
    await copyText(button.dataset.copyValue || "");
    button.classList.add("copied");
    button.title = "Copied!";
    button.setAttribute("aria-label", "Copied!");
    button.innerHTML =
      '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 4 4L19 6"></path></svg>';
    clearTimeout(button.copyResetTimer);
    button.copyResetTimer = setTimeout(() => {
      button.classList.remove("copied");
      button.title = button.dataset.copyTitle || "Copy value";
      button.setAttribute(
        "aria-label",
        button.dataset.copyTitle || "Copy value",
      );
      button.innerHTML =
        '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 9H5a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1h9a1 1 0 0 0 1-1v-4"></path><rect x="9" y="4" width="11" height="11" rx="1"></rect></svg>';
    }, 1200);
  } catch (error) {
    alert(error.message);
  }
}
// queueJobColumns are the queue table's columns (columnTable) after its
// actions. Hidden editors stay in the row, so Save still reads them.
const queueJobColumns = [
  { key: "name", label: "Job name / ID", show: "fixed" },
  { key: "array", label: "Array", show: "auto" },
  { key: "status", label: "Status", show: "auto" },
  { key: "executor", label: "Executor", show: "auto" },
  { key: "options", label: "Executor options", show: "auto" },
  { key: "stage", label: "Stage", show: "auto" },
  { key: "tags", label: "Tags", show: "auto" },
  { key: "depends", label: "Dependencies", show: "auto" },
  { key: "working_directory", label: "Working directory", show: "auto" },
  { key: "command", label: "Command", show: "fixed" },
  { key: "estimate", label: "Estimate", show: "shown" },
  { key: "source_run", label: "Source run", show: "auto" },
  { key: "source_status", label: "Source status", show: "shown" },
  { key: "source_started", label: "Source started", show: "hidden" },
  { key: "source_finished", label: "Source finished", show: "hidden" },
];
// queueJobActions is a queued job's actions cell, first in its row beside
// the editors: its source attempt's log, Save, and Remove.
function queueJobActions(queue, j) {
  const origin = j.origin;
  const jobData =
    ' data-project="' +
    esc(queue.project_name) +
    '" data-job="' +
    esc(j.id) +
    '"';
  return actionsCell([
    origin
      ? '<button class="view-log" data-run="' +
        esc(origin.run_id) +
        '" data-job="' +
        esc(origin.job_id) +
        '" data-action="showOriginalOutput">View log</button>'
      : "",
    '<button class="save-job"' +
      jobData +
      ' disabled data-action="saveQueueJob">Save</button>',
    '<button class="remove-job"' +
      jobData +
      ' data-label="' +
      esc(j.name || j.id) +
      '" data-action="removeQueueJob">Remove</button>',
  ]);
}
// queueJobCells is a queued job's cell in each of queueJobColumns.
function queueJobCells(project, j, executorOptions, input, estimates) {
  const origin = j.origin;
  const recorded = queuedStatusText(
    origin ? origin.status : "",
    j.marked_status,
  );
  const options = JSON.stringify(j.executor_options || []);
  const depends = JSON.stringify(j.depends_on || []);
  return {
    name: {
      html:
        input("job-name-input", j.name || "") +
        '<div class="meta">' +
        esc(j.id) +
        "</div>",
    },
    array: { html: j.array ? esc(j.array.first + "-" + j.array.last) : "-" },
    status: { html: statusPill("pending") },
    executor: {
      same: j.executor || "local",
      html: '<select class="executor-input">' + executorOptions + "</select>",
    },
    options: { same: options, html: input("executor-option-input", options) },
    stage: {
      html:
        esc(j.stage || "-") +
        (j.stage ? copyIconForValue(j.stage, "stage name") : ""),
    },
    tags: { html: esc(formatTags(j.tags) || "-") },
    depends: {
      same: depends,
      html: input("depends-input", depends) + taskDependenciesMeta(j),
    },
    working_directory: {
      same: j.working_directory || "",
      html: input(
        "working-directory-input",
        j.working_directory || "",
        "working directory",
      ),
    },
    command: { html: input("command-input", JSON.stringify(j.command)) },
    estimate: {
      html:
        '<div class="queue-estimate" data-job-id="' +
        esc(j.id) +
        '">' +
        queueEstimateHTML(estimates, j.id) +
        "</div>",
    },
    source_run: {
      html: origin
        ? idIconHTML("run", pageBasedirIconKey(), project, origin.run_id) +
          esc(origin.run_id + "/" + origin.job_id)
        : "-",
    },
    source_status: { html: recorded === "-" ? "-" : statusPill(recorded) },
    source_started: { html: esc((origin && origin.submitted_at) || "-") },
    source_finished: { html: esc((origin && origin.finished_at) || "-") },
  };
}
// renderQueueCommands returns a project's queue section: the jobs' source,
// one table with the Actions cell first (the source run's log, Save,
// Remove), editors for the fields a queued job can change, and the run each
// job was copied from, then the command that runs the queue.
function renderQueueCommands(queue) {
  const commands = queue.queue.commands || [];
  const section = document.createElement("section");
  section.className = "web-queue-commands";
  const executorOptions = executorNames
    .map(
      (name) => '<option value="' + esc(name) + '">' + esc(name) + "</option>",
    )
    .join("");
  const input = (className, value, placeholder) =>
    '<input class="' +
    className +
    '"' +
    (placeholder ? ' placeholder="' + placeholder + '"' : "") +
    ' value="' +
    esc(value) +
    '">';
  section.dataset.project = queue.project_name;
  const estimates = commands.length ? queueEstimateEntry(queue) : null;
  const { menu, table } = columnTable(
    "queue",
    estimates
      ? queueJobColumns
      : queueJobColumns.filter((column) => column.key !== "estimate"),
    commands.map((j) => ({
      attributes: ' data-job-id="' + esc(j.id) + '"',
      lead: queueJobActions(queue, j),
      cells: queueJobCells(
        queue.project_name,
        j,
        executorOptions,
        input,
        estimates,
      ),
    })),
    {
      lead: '<th class="actions">Actions</th>',
    },
    "web-queue-jobs",
  );
  const origins = commands.filter((job) => job.origin);
  const sourceRuns = [...new Set(origins.map((job) => job.origin.run_id))];
  const sourceDirectories = [
    ...new Set(origins.map((job) => job.origin.cwd).filter(Boolean)),
  ];
  const directories = [
    ...new Set(
      commands.map((job) => job.origin && job.origin.cwd).filter(Boolean),
    ),
  ];
  section.innerHTML =
    '<div class="table-bar"><h2>Queue</h2><span class="meta">' +
    commands.length +
    (commands.length === 1 ? " job" : " jobs") +
    "</span>" +
    (commands.length ? menu : "") +
    (hostsHasServer()
      ? '<button type="button" class="schedule-queue" data-project="' +
        esc(queue.project_name) +
        '" data-jobs="' +
        commands.length +
        '" data-directory="' +
        esc(directories.length === 1 ? directories[0] : "") +
        '" data-action="openScheduleQueueDialog" title="Run these jobs every night, or every few hours">Schedule…</button>'
      : "") +
    "</div>" +
    (origins.length
      ? '<p class="meta queue-source">Source run: ' +
        esc(sourceRuns.join(", ")) +
        " · Source working directory: " +
        esc(sourceDirectories.join(", ") || "-") +
        "</p>"
      : "") +
    (commands.length ? table : '<div class="empty">Queue is empty.</div>') +
    (estimates
      ? '<p class="meta queue-estimate-total">' +
        queueEstimateTotalHTML(estimates) +
        "</p>"
      : "");
  const goToQueue =
    directories.length === 1 ? ["cd " + shellQuote(directories[0])] : [];
  const runQueue =
    "rotari run" +
    (state && state.base_dir ? " -b " + shellQuote(state.base_dir) : " ") +
    " --project-name " +
    shellQuote(queue.project_name);
  section.insertAdjacentHTML(
    "beforeend",
    commandGuideHTML(
      "# To execute jobs in current queue\n" +
        (goToQueue.length ? goToQueue[0] + "\n" : "") +
        runQueue,
      [...goToQueue, runQueue],
    ),
  );
  // Each field remembers its first value so Save is enabled only after an
  // edit.
  section.querySelectorAll("tbody tr").forEach((row, index) => {
    row.querySelector(".executor-input").value =
      commands[index].executor || "local";
    row.querySelectorAll("input,select").forEach((field) => {
      field.dataset.initial = field.value;
      field.addEventListener("input", () => updateDirtyField(field));
      field.addEventListener("change", () => updateDirtyField(field));
    });
  });
  return section;
}
// taskDependenciesMeta notes a queued job's task dependencies (task:NAME,
// finished:task:NAME), which the dependency field does not edit.
function taskDependenciesMeta(j) {
  const names = (j.depends_on_task || [])
    .map((name) => "task:" + name)
    .concat(
      (j.depends_on_task_finished || []).map((name) => "finished:task:" + name),
    );
  return names.length
    ? '<div class="meta task-dependencies">' + esc(names.join(", ")) + "</div>"
    : "";
}
// formatDependencies lists a job's prerequisites, marking those that only
// need to finish (depends_on_finished) with a "finished:" prefix, like the CLI.
function formatDependencies(job) {
  return (job.depends_on || [])
    .concat((job.depends_on_finished || []).map((name) => "finished:" + name))
    .join(", ");
}
// formatTags lists a job's tags (add --tag) as sorted KEY=VALUE entries,
// like the CLI.
function formatTags(tags) {
  return Object.keys(tags || {})
    .sort()
    .map((key) => key + "=" + tags[key])
    .join(", ");
}
