// The Home page, the live server's root: which rotari serves it and where,
// the runs running now, and every registered basedir with its projects and
// the runs of the last week. It reads /api/server, /api/activity, as the
// Activity page does, and /api/projects of each basedir; a static export has
// no Home and shows its All projects there.
const homeDays = 7;
const homeReloadMs = 30000;
const homeView = { data: null, projects: {}, error: "", loading: false };
let homeReloadTimer = 0;

function renderHomePage() {
  document.getElementById("crumbs").innerHTML =
    '<span class="crumb-here">Home</span>';
  document.title = "Home · rotari";
  document.getElementById("page-title").textContent = "Home";
  const app = document.getElementById("app");
  if (!app.querySelector(".home-page")) {
    // Until the server and the basedirs first load, the page shows the
    // turning mark the other pages show, and any problem.
    app.innerHTML =
      '<div class="home-page home-pending" aria-busy="true"><div class="home-problems"></div>' +
      pageLoadingHTML("Loading Home…", "home-loading") +
      '<section class="home-server-panel" aria-label="This server"><div class="table-bar"><h2>This server</h2></div><div class="facts home-server"></div></section>' +
      '<section class="home-running-panel" aria-label="Running now"><div class="table-bar"><h2>Running now</h2></div><div class="home-running"></div></section>' +
      '<section class="home-basedirs-panel" aria-label="Registered basedirs"><div class="table-bar"><h2>Registered basedirs</h2></div><div class="home-basedirs"></div></section></div>';
    const page = app.querySelector(".home-page");
    void Promise.all([homeLoadServer(), homeLoad()]).then(() =>
      homeEndFirstLoad(page),
    );
  }
  homeDrawSummary();
  if (!homeReloadTimer)
    homeReloadTimer = setInterval(() => {
      if (document.querySelector(".home-page")) homeLoad();
    }, homeReloadMs);
}

// homeEndFirstLoad takes away the first load's mark to show the panels, drawn
// from the last data: a load already under way when the page was built
// draws only once it ends.
function homeEndFirstLoad(page) {
  page.classList.remove("home-pending");
  page.setAttribute("aria-busy", "false");
  page.querySelector(".home-loading")?.remove();
  homeDraw();
}

// homeLoadServer reads which rotari serves the page once a Home is built:
// none of it changes while the server runs.
async function homeLoadServer() {
  const target = () => document.querySelector(".home-server");
  try {
    const response = await fetch("/api/server");
    if (!response.ok) throw new Error(await response.text());
    const info = await response.json();
    if (target()) target().innerHTML = homeServerHTML(info);
  } catch (error) {
    if (target())
      target().innerHTML =
        '<span class="activity-notice">Could not read this server: ' +
        esc(error.message || String(error)) +
        "</span>";
  }
}

function homeServerHTML(info) {
  const facts = [
    fact(
      "rotari",
      esc(info.version || "unknown") +
        (info.release_notes_url
          ? ' <a class="link" href="' +
            esc(info.release_notes_url) +
            '" target="_blank" rel="noopener noreferrer">Release notes</a>'
          : ""),
    ),
    ...(info.install_source
      ? [fact("Installed from", esc(info.install_source))]
      : []),
    fact(
      "Binary",
      info.executable
        ? "<code>" +
            esc(info.executable) +
            "</code>" +
            copyIconForValue(info.executable, "path of this rotari")
        : '<span class="meta">not known: ' +
            esc(info.executable_error || "") +
            "</span>",
    ),
    fact(
      "Masterdir",
      "<code>" +
        esc(info.masterdir) +
        "</code>" +
        copyIconForValue(info.masterdir, "masterdir"),
    ),
    fact(
      "Host",
      info.host
        ? "<code>" +
            esc(info.host) +
            "</code>" +
            copyIconForValue(info.host, "host name")
        : '<span class="meta">not known: ' +
            esc(info.host_error || "") +
            "</span>",
    ),
    fact("PID", "<code>" + esc(info.pid) + "</code>"),
    fact("Started", esc(formatDateTime(info.started_at))),
  ];
  return facts.join("");
}

async function homeLoad() {
  if (homeView.loading) return;
  homeView.loading = true;
  try {
    const to = new Date();
    const from = new Date(+to - homeDays * 24 * 3600 * 1000);
    const response = await fetch(
      "/api/activity?from=" +
        encodeURIComponent(from.toISOString()) +
        "&to=" +
        encodeURIComponent(to.toISOString()),
    );
    if (!response.ok) throw new Error(await response.text());
    const data = await response.json();
    const projects = {};
    await Promise.all(
      (data.basedirs || [])
        .filter((entry) => !entry.missing)
        .map(async (entry) => {
          const listed = await fetchWebJSON(
            "/api/projects?basedir_id=" + encodeURIComponent(entry.id),
          );
          projects[entry.id] = listed ? listed.projects || [] : null;
        }),
    );
    homeView.data = data;
    homeView.projects = projects;
    homeView.error = "";
  } catch (error) {
    homeView.error = error.message || String(error);
  } finally {
    homeView.loading = false;
  }
  homeDraw();
}

// homeStats counts a basedir's runs of the week that are running or failed.
function homeStats(runs) {
  const stats = { runs: runs.length, running: 0, failed: 0 };
  for (const run of runs) {
    if (run.lifecycle === "running") stats.running++;
    else if (run.lifecycle === "failed") stats.failed++;
  }
  return stats;
}

function homeRunsByBasedir() {
  const byID = new Map();
  for (const run of homeView.data?.runs || []) {
    if (!byID.has(run.basedir_id)) byID.set(run.basedir_id, []);
    byID.get(run.basedir_id).push(run);
  }
  for (const list of byID.values())
    list.sort((a, b) => (a.started_at < b.started_at ? 1 : -1));
  return byID;
}

function homeBasedirIconKey(id) {
  return basedirIconKeyByID(id, homeView.data?.basedirs || registeredBasedirs);
}

function homeRunLink(run) {
  return (
    '<a class="link" href="' +
    esc(activityRunURL(run)) +
    '">' +
    idIconHTML(
      "run",
      homeBasedirIconKey(run.basedir_id),
      run.project_name,
      run.run_id,
    ) +
    esc(run.run_name || run.run_id) +
    "</a>"
  );
}

function homeProjectLink(entryID, project) {
  return (
    '<a class="link basedir-switch" href="' +
    esc(basedirURL(entryID, "/project/" + encodeURIComponent(project))) +
    '">' +
    idIconHTML("project", homeBasedirIconKey(entryID), project) +
    esc(project) +
    "</a>"
  );
}

function homeDrawSummary() {
  const summary = document.getElementById("summary");
  const data = homeView.data;
  if (!data) {
    summary.textContent = "Every registered state directory.";
    return;
  }
  const stats = homeStats(data.runs || []);
  summary.innerHTML =
    "<span>" +
    (data.basedirs || []).length +
    " basedirs</span><span>" +
    stats.running +
    " running</span><span>" +
    stats.runs +
    " runs in the last " +
    homeDays +
    " days</span><span>" +
    stats.failed +
    " failed</span>";
}

function homeDraw() {
  const page = document.querySelector(".home-page");
  if (!page) return;
  homeDrawSummary();
  const data = homeView.data;
  const notes = [];
  if (homeView.error)
    notes.push("Could not load the basedirs: " + esc(homeView.error));
  for (const entry of data?.basedirs || []) {
    if (entry.error)
      notes.push(
        basedirLabelHTML(entry) + " could not be read: " + esc(entry.error),
      );
  }
  page.querySelector(".home-problems").innerHTML = notes
    .map((note) => '<div class="activity-notice">' + note + "</div>")
    .join("");
  if (!data) return;
  const byID = homeRunsByBasedir();
  const running = (data.runs || [])
    .filter((run) => run.lifecycle === "running")
    .sort((a, b) => (a.started_at < b.started_at ? 1 : -1));
  const labels = new Map((data.basedirs || []).map((e) => [e.id, e]));
  page.querySelector(".home-running").innerHTML = running.length
    ? '<table class="runs home-table home-running-table"><thead><tr><th>Basedir</th><th>Project</th><th>Run</th><th>Started</th><th>Host</th></tr></thead><tbody>' +
      running
        .map(
          (run) =>
            "<tr><td>" +
            (labels.has(run.basedir_id)
              ? basedirLabelHTML(labels.get(run.basedir_id))
              : esc(run.basedir_id)) +
            "</td><td>" +
            homeProjectLink(run.basedir_id, run.project_name) +
            "</td><td>" +
            homeRunLink(run) +
            '</td><td class="time-cell">' +
            esc(formatDateTime(run.started_at)) +
            "</td><td>" +
            esc(run.host || "-") +
            "</td></tr>",
        )
        .join("") +
      "</tbody></table>"
    : '<div class="empty">No runs are running.</div>';
  const rows = (data.basedirs || []).map((entry) => {
    const runs = byID.get(entry.id) || [];
    const stats = homeStats(runs);
    const latest = runs[0];
    const projects = homeView.projects[entry.id];
    if (entry.missing)
      return (
        '<tr class="home-missing"><td>' +
        basedirLabelHTML(entry) +
        '<div class="home-path">' +
        esc(entry.path) +
        '</div></td><td colspan="6">No longer exists</td></tr>'
      );
    return (
      '<tr data-basedir-id="' +
      esc(entry.id) +
      '"><td><a class="link basedir-switch" href="' +
      esc(basedirURL(entry.id, overviewPath())) +
      '">' +
      basedirLabelHTML(entry) +
      "</a>" +
      (entry.current ? ' <span class="meta">(this server’s)</span>' : "") +
      '<div class="home-path">' +
      esc(entry.path) +
      copyIconForValue(entry.path, "basedir path") +
      "</div></td><td>" +
      (projects ? projects.length : "?") +
      "</td><td>" +
      stats.running +
      "</td><td>" +
      stats.runs +
      "</td><td>" +
      stats.failed +
      "</td><td>" +
      (latest
        ? statusPill(latest.lifecycle) +
          " " +
          homeProjectLink(entry.id, latest.project_name) +
          " / " +
          homeRunLink(latest) +
          '<div class="meta">' +
          esc(formatDateTime(latest.started_at)) +
          "</div>"
        : "-") +
      '</td><td><a class="link basedir-switch" href="' +
      esc("/jobs/?basedir=" + encodeURIComponent(entry.id)) +
      '">Recent jobs</a></td></tr>'
    );
  });
  page.querySelector(".home-basedirs").innerHTML = rows.length
    ? '<table class="runs home-table home-basedirs-table"><thead><tr><th>Basedir</th><th>Projects</th><th>Running</th><th>Runs (' +
      homeDays +
      " days)</th><th>Failed (" +
      homeDays +
      ' days)</th><th>Latest run</th><th><span class="visually-hidden">Links</span></th></tr></thead><tbody>' +
      rows.join("") +
      "</tbody></table>"
    : '<div class="empty">No basedirs are registered. <code>rotari basedirs create DIR</code> registers one.</div>';
}
