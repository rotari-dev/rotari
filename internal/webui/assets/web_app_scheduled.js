// The Scheduled page: every task this server runs periodically, in one list.
// Its kinds are scheduled node probes (web_app_probe_hosts.js) and clusters
// whose interrupted runs are continued (web_app_clusters.js).

// scheduledHref is the page's address within the masterdir shown.
function scheduledHref() {
  return mountedMasterID ? appURL("/scheduled/") : "/scheduled/";
}
function renderScheduledPage() {
  setCrumbs([["Scheduled"]], "");
  document.getElementById("page-title").textContent = "Scheduled";
  document.getElementById("summary").textContent =
    "What rotari web does for you at an interval, while it runs. It does only what you add here.";
  const app = document.getElementById("app");
  if (app.querySelector(".scheduled-page")) return;
  if (!hostsHasServer()) {
    app.innerHTML =
      '<div class="scheduled-page"><div class="empty">Scheduled tasks need the rotari web server; a static export has none.</div></div>';
    return;
  }
  app.innerHTML =
    '<div class="scheduled-page"><div class="usage-status"><span class="scheduled-looked" role="status"></span>' +
    '<button type="button" class="scheduled-refresh">Refresh</button></div>' +
    '<section class="probe-hosts" aria-label="Scheduled tasks"></section><section class="clusters" aria-label="Interrupted runs on clusters"></section></div>';
  const page = app.querySelector(".scheduled-page");
  probeHostsView.data = null;
  probeHostsView.error = "";
  probeHostsView.editing = null;
  probeHostsView.message = "";
  probeHostsBind(page);
  clustersView.data = null;
  clustersView.error = "";
  clustersView.editing = null;
  clustersView.message = "";
  clustersBind(page);
  const load = () => {
    probeHostsLoad();
    clustersLoad();
  };
  page.querySelector(".scheduled-refresh").onclick = load;
  load();
}
// scheduledAboutHTML heads a kind of task with what it is for, one paragraph
// of HTML each, so that the page makes sense without the guides.
function scheduledAboutHTML(title, paragraphs) {
  return (
    "<h3>" +
    title +
    '</h3><div class="scheduled-about">' +
    paragraphs.map((text) => "<p>" + text + "</p>").join("") +
    "</div>"
  );
}
// scheduledDrawStatus says when the server last looked for due rounds, so a
// server that was stopped or asleep is noticed.
function scheduledDrawStatus(data) {
  const looked = document.querySelector(".scheduled-looked");
  if (!looked) return;
  looked.textContent = !data?.enabled
    ? ""
    : data.looked_at
      ? "Last looked for due tasks " + formatDateTime(data.looked_at)
      : "Looking for due tasks for the first time";
}
// scheduledFailing counts what keeps tasks from running: tasks that are on
// and whose newest try failed or was skipped, and state directories whose
// tasks could not be read or run.
function scheduledFailing(data) {
  if (!data.enabled) return 0;
  return data.basedirs.reduce(
    (total, listed) =>
      total +
      (listed.problem || listed.scheduler_problem ? 1 : 0) +
      listed.schedules.filter(
        (schedule) => schedule.enabled && (schedule.error || schedule.skipped),
      ).length,
    0,
  );
}
// scheduledProblems counts, by kind of task, what needs a look.
const scheduledProblems = { probes: 0, clusters: 0 };
// scheduledMark marks the sidebar's link while a task of any kind fails.
function scheduledMark(kind, problems) {
  scheduledProblems[kind] = problems;
  const link = document.querySelector(".sidebar-scheduled-link");
  if (!link) return;
  const failing = scheduledProblems.probes + scheduledProblems.clusters;
  link.classList.toggle("scheduled-failing", failing > 0);
  link.title = failing
    ? failing + (failing === 1 ? " problem" : " problems") + " to look at"
    : "";
}
// scheduledCheck reads the tasks for the mark alone, on any live page. A
// check that fails leaves the mark as it was; the page itself says why.
async function scheduledCheck() {
  if (!hostsHasServer() || document.querySelector(".scheduled-page")) return;
  try {
    const response = await fetch("/api/probe-hosts");
    if (response.ok)
      scheduledMark("probes", scheduledFailing(await response.json()));
    scheduledMark("clusters", clustersFailing(await clustersFetch()));
  } catch {
    // The page's own connection notice says that the server is gone.
  }
}
// scheduledTick keeps the open page, or the mark elsewhere, up to date; an
// open form is left alone, since drawing again would take its focus.
function scheduledTick() {
  if (!document.querySelector(".scheduled-page")) scheduledCheck();
  else {
    if (!probeHostsView.editing) probeHostsLoad();
    clustersLoad();
  }
}
