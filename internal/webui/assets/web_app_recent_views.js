// Recently viewed: the project and run pages last opened in this browser, newest
// first, in the sidebar of the live application and Recent jobs pages. The list is
// kept in the browser's local storage; a static export has none.
const recentViewsKey = "rotari-recent-views";
const recentViewsKept = 30;
const recentViewsShown = 5;
let recentViewsExpanded = false;
// The page recordRecentView has recorded, so that a refresh does not record it again.
let recentViewRecorded = "";
// What the section shows, so that a refresh leaves it alone unless that changes.
let recentViewsDrawn = "";
/** @typedef {{basedir: string, project: string, run: string, name: string, at: number}} RecentView */

/** The stored list, without anything that is not an entry of it.
 * @returns {RecentView[]} */
function readRecentViews() {
  try {
    const stored = JSON.parse(localStorage.getItem(recentViewsKey) || "[]");
    if (!Array.isArray(stored)) return [];
    return stored.filter(
      (view) =>
        view &&
        ["basedir", "project", "run", "name"].every(
          (field) => typeof view[field] === "string",
        ) &&
        view.basedir &&
        view.project &&
        Number.isFinite(view.at),
    );
  } catch (error) {
    // Unreadable text, or a browser that keeps no storage for this page.
    return [];
  }
}
/** @param {RecentView[]} views */
function writeRecentViews(views) {
  try {
    localStorage.setItem(
      recentViewsKey,
      JSON.stringify(views.slice(0, recentViewsKept)),
    );
  } catch (error) {
    console.warn("Recently viewed was not kept: " + error.message);
  }
}
function sameRecentView(one, other) {
  return (
    one.basedir === other.basedir &&
    one.project === other.project &&
    one.run === other.run
  );
}
/** The project or run page being shown, or null for any other page.
 * @returns {RecentView | null} */
function currentRecentView() {
  const parts = pageParts();
  if (parts[0] !== "project" || !parts[1]) return null;
  const basedir =
    mountedBasedirID || registeredBasedirs.find((item) => item.current)?.id;
  if (!basedir) return null;
  return {
    basedir,
    project: decodeURIComponent(parts[1]),
    run: parts[2] === "run" ? decodeURIComponent(parts[3] || "") : "",
    name: "",
    at: Date.now(),
  };
}
/** Puts the shown page first, once per visit, with its run's name if it has one. */
function recordRecentView(name = "") {
  if (typeof rewriteStaticLinks === "function") return;
  const current = currentRecentView();
  if (!current) return;
  const visit = JSON.stringify([
    current.basedir,
    current.project,
    current.run,
    name,
  ]);
  if (visit === recentViewRecorded) return;
  recentViewRecorded = visit;
  current.name = name;
  writeRecentViews([
    current,
    ...readRecentViews().filter((view) => !sameRecentView(view, current)),
  ]);
}
/** Drops the shown page, which does not exist. */
function forgetRecentView() {
  if (typeof rewriteStaticLinks === "function") return;
  const current = currentRecentView();
  if (!current) return;
  recentViewRecorded = "";
  const views = readRecentViews();
  const kept = views.filter((view) => !sameRecentView(view, current));
  if (kept.length !== views.length) writeRecentViews(kept);
}
function recentViewAge(at) {
  const minutes = Math.floor((Date.now() - at) / 60000);
  if (minutes < 1) return "now";
  if (minutes < 60) return minutes + "m";
  if (minutes < 48 * 60) return Math.floor(minutes / 60) + "h";
  return Math.floor(minutes / (24 * 60)) + "d";
}
/** @param {RecentView} view */
function recentViewLink(view, entry, elsewhere) {
  const span = (className, text) => {
    const element = document.createElement("span");
    element.className = className;
    element.textContent = text;
    return element;
  };
  const link = document.createElement("a");
  // basedir-switch: the address already names its basedir.
  link.className = "sidebar-recent basedir-switch";
  link.href =
    (entry.current ? "" : "/_basedir/" + entry.id) +
    "/project/" +
    encodeURIComponent(view.project) +
    (view.run ? "/run/" + encodeURIComponent(view.run) : "");
  link.title = [
    view.project,
    ...(view.run ? [view.run] : []),
    entry.path,
    "Opened " + formatDateTime(view.at),
  ].join("\n");
  const project = span("sidebar-recent-project", view.project);
  if (elsewhere)
    project.prepend(
      span("sidebar-recent-basedir", (entry.parent || entry.name) + " / "),
    );
  // The same icons as the page's breadcrumbs.
  const icon = (kind, ...parts) =>
    document
      .createRange()
      .createContextualFragment(
        idIconHTML(kind, basedirIconKey(entry), ...parts),
      );
  project.prepend(icon("project", view.project));
  link.append(project, span("sidebar-recent-age", recentViewAge(view.at)));
  if (view.run) {
    const run = span("sidebar-recent-run", view.name || view.run);
    run.prepend(icon("run", view.project, view.run));
    link.append(run);
  }
  return link;
}
/** Draws the section: the pages of the basedirs this page lists, without itself. */
function drawRecentViews() {
  const section = document.getElementById("sidebar-recent");
  if (!section || typeof rewriteStaticLinks === "function") return;
  const current = currentRecentView();
  const home =
    mountedBasedirID || registeredBasedirs.find((item) => item.current)?.id;
  const views = readRecentViews().flatMap((view) => {
    const entry = registeredBasedirs.find((item) => item.id === view.basedir);
    if (!entry || (current && sameRecentView(view, current))) return [];
    return [{ view, entry }];
  });
  const drawn = JSON.stringify([
    recentViewsExpanded,
    views.map(({ view, entry }) => [view, entry, recentViewAge(view.at)]),
  ]);
  if (drawn === recentViewsDrawn) return;
  recentViewsDrawn = drawn;
  section.hidden = !views.length;
  const list = section.querySelector(".sidebar-recent-list");
  list.replaceChildren(
    ...views
      .slice(0, recentViewsExpanded ? views.length : recentViewsShown)
      .map(({ view, entry }) => recentViewLink(view, entry, entry.id !== home)),
  );
  const more = section.querySelector("button");
  more.hidden = views.length <= recentViewsShown;
  more.setAttribute("aria-expanded", String(recentViewsExpanded));
  more.textContent = recentViewsExpanded
    ? "Show fewer"
    : "Show all (" + views.length + ")";
  markSidebarStickies();
}
document
  .querySelector("#sidebar-recent button")
  ?.addEventListener("click", () => {
    recentViewsExpanded = !recentViewsExpanded;
    drawRecentViews();
  });
// Another browser tab opened a page.
window.addEventListener("storage", (event) => {
  if (event.key === recentViewsKey || event.key === null) drawRecentViews();
});
// The browser's Back can show a page as it was left, without loading it.
window.addEventListener("pageshow", (event) => {
  if (!event.persisted) return;
  const recorded = recentViewRecorded;
  recentViewRecorded = "";
  if (recorded) recordRecentView(JSON.parse(recorded)[3]);
  drawRecentViews();
});
setInterval(drawRecentViews, 30000);
drawRecentViews();
