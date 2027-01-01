// The Scheduled page: every task this server runs periodically, in one table
// with a body for each kind. The kinds are scheduled queues
// (web_app_scheduled_queues.js), node probes (web_app_probe_hosts.js), and
// clusters whose interrupted runs are continued (web_app_clusters.js); below
// the table each has a section with what it is for and its form.

// scheduledHref is the page's address within the masterdir shown.
function scheduledHref() {
  return mountedMasterID ? appURL("/scheduled/") : "/scheduled/";
}
function renderScheduledPage() {
  setCrumbs([["Scheduled"]], "");
  document.getElementById("page-title").textContent = "Scheduled";
  document.getElementById("summary").textContent =
    "What rotari web does for you at set times, while it runs. It does only what you add.";
  const app = document.getElementById("app");
  if (app.querySelector(".scheduled-page")) return;
  if (staticWithoutServer()) {
    app.innerHTML =
      '<div class="scheduled-page"><div class="empty">Scheduled tasks need the rotari web server; a static export has none.</div></div>';
    return;
  }
  app.innerHTML =
    '<div class="scheduled-page"><div class="usage-status"><span class="scheduled-looked" role="status"></span>' +
    '<button type="button" class="scheduled-refresh">Refresh</button></div>' +
    '<div class="usage-notice scheduled-off" hidden>This server runs no scheduled tasks: start <code>rotari web</code> without <code>--allow-exec=false</code> or <code>--allow-control=false</code> to run them. The tasks below are kept as written.</div>' +
    '<section class="scheduled-list" aria-label="Scheduled tasks"><div class="table-wrap" hidden><table class="scheduled-tasks"><thead><tr><th>On</th><th>Task</th><th>State directory</th><th>When</th><th>Last round</th><th>Next round</th><th>State</th><th></th></tr></thead>' +
    '<tbody class="queue-schedules-rows"></tbody><tbody class="probe-hosts-rows"></tbody><tbody class="clusters-rows"></tbody></table></div>' +
    '<p class="meta scheduled-none">Nothing is scheduled yet.</p><div class="scheduled-message" role="status"></div></section>' +
    '<section class="queue-schedules" aria-label="Queues"></section><section class="probe-hosts" aria-label="Node probes"></section><section class="clusters" aria-label="Interrupted runs on clusters"></section></div>';
  const page = app.querySelector(".scheduled-page");
  queueSchedulesView.data = null;
  queueSchedulesView.error = "";
  queueSchedulesView.editing = null;
  queueSchedulesBind(page);
  probeHostsView.data = null;
  probeHostsView.error = "";
  probeHostsView.editing = null;
  probeHostsBind(page);
  clustersView.data = null;
  clustersView.error = "";
  clustersView.editing = null;
  clustersBind(page);
  const load = () => {
    queueSchedulesLoad();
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
// scheduledListen gives handler the clicks in a kind's rows and its section.
function scheduledListen(page, kind, handler) {
  page
    .querySelectorAll("." + kind + "-rows, ." + kind)
    .forEach((part) => part.addEventListener("click", handler));
}
// scheduledSay shows what a change did, beside the table.
function scheduledSay(message) {
  const place = document.querySelector(".scheduled-message");
  if (place) place.textContent = message;
}
const scheduledDrawn = new WeakMap();
// scheduledDrawRows draws a kind's rows of the table, which shows once any
// kind has one.
function scheduledDrawRows(kind, rows) {
  const list = document.querySelector(".scheduled-list");
  if (!list) return;
  const body = list.querySelector("tbody." + kind + "-rows");
  const html = rows.map(scheduledRowHTML).join("");
  // Rows that did not change keep the jobs opened in them.
  if (scheduledDrawn.get(body) !== html) body.innerHTML = html;
  scheduledDrawn.set(body, html);
  window.paintNotificationBells();
  const none = !list.querySelector("tbody tr");
  list.querySelector(".table-wrap").hidden = none;
  list.querySelector(".scheduled-none").hidden = !none;
}
// scheduledRowHTML is one task's row. Of row, attributes, bell, detail, where,
// last, state, and actions are HTML, and actions is "" where the page may
// not edit the task. href, if any, is the page of the task's project;
// onProject leaves out what that page itself says.
function scheduledRowHTML(row) {
  const { task } = row;
  const state = task.enabled ? "On" : "Off";
  return (
    "<tr" +
    row.attributes +
    (task.enabled ? "" : ' class="probe-hosts-disabled"') +
    "><td>" +
    (row.actions
      ? '<button type="button" role="switch" class="probe-hosts-toggle" aria-checked="' +
        task.enabled +
        '" aria-label="' +
        esc(task.name) +
        '" title="Turn ' +
        (task.enabled ? "off" : "on") +
        '">' +
        state +
        "</button>"
      : state) +
    "</td><td>" +
    (row.onProject
      ? ""
      : '<div class="scheduled-task">' +
        row.kind +
        ": " +
        (row.href
          ? '<a class="link" href="' +
            esc(row.href) +
            '">' +
            esc(task.name) +
            "</a>"
          : esc(task.name)) +
        (row.bell || "") +
        "</div>") +
    '<div class="meta">' +
    row.detail +
    "</div></td><td>" +
    (row.onProject ? "" : row.where + "</td><td>") +
    esc(
      task.at
        ? (task.once ? "once at " : "daily at ") + task.at
        : task.interval
          ? "every " + task.interval
          : "-",
    ) +
    "</td><td>" +
    row.last +
    "</td><td>" +
    (task.enabled ? hostsTime(task.next_round_at) : "-") +
    "</td><td>" +
    row.state +
    '</td><td class="probe-hosts-actions">' +
    row.actions +
    "</td></tr>"
  );
}
// scheduledRunHTML is when a task's newest round started, linked to its run
// in the project of listed's state directory.
function scheduledRunHTML(listed, project, task) {
  if (!task.run_id) return "-";
  const href = basedirURL(
    listed.basedir.id,
    "/project/" +
      encodeURIComponent(project) +
      "/run/" +
      encodeURIComponent(task.run_id),
  );
  return (
    hostsTime(task.last_round_at) +
    ' <a class="link" href="' +
    esc(href) +
    '">' +
    esc(task.run_id) +
    "</a>"
  );
}
// scheduledRoundState is what became of a task's newest round.
function scheduledRoundState(task) {
  const parts = [];
  if (task.running) parts.push(task.running);
  if (task.skipped)
    parts.push(
      "skipped " + formatDateTime(task.skipped_at) + ": " + task.skipped,
    );
  if (task.error)
    parts.push(
      "failed " +
        formatDateTime(task.last_tried_at) +
        ": " +
        task.error +
        "; tried again 10 minutes later",
    );
  if (!parts.length && task.run_id) parts.push("submitted");
  return parts.length ? esc(parts.join("; ")) : "-";
}
// scheduledControlsHTML is the When row of a form, whose element IDs start
// with prefix. hint says what an interval may be, and canOnce that the task
// may also run a single time.
function scheduledControlsHTML(prefix, task, hint, canOnce = false) {
  const id = (key) => ' id="' + prefix + "-" + key + '" name="' + key + '"';
  const row = (key, label, control, meaning) =>
    '<div class="probe-hosts-row"><label class="probe-hosts-label" for="' +
    prefix +
    "-" +
    key +
    '">' +
    label +
    '</label><div class="probe-hosts-control">' +
    control +
    '<div class="meta probe-hosts-hint">' +
    esc(meaning) +
    "</div></div></div>";
  return row(
    "when",
    "When",
    '<span class="scheduled-when"><select' +
      id("when") +
      ">" +
      probeHostsOptionsHTML(
        [
          ["every", "every"],
          ["at", "daily at"],
          ...(canOnce ? [["once", "once at"]] : []),
        ],
        scheduledWhenKind(task),
      ) +
      "</select> <input" +
      id("interval") +
      ' aria-label="Interval" placeholder="6h" value="' +
      esc(task?.interval || "") +
      '"><input type="time"' +
      id("at") +
      ' aria-label="Time of day" value="' +
      esc(task?.at || "") +
      '"></span>',
    "every: from one round's start to the next, " +
      hint +
      ". daily at: one round a day at that time of the machine rotari web runs on; a time missed while it was stopped is made up for once when it starts" +
      (canOnce
        ? ". once at: one round the next time it is that time, and then the schedule turns off"
        : ""),
  );
}
// scheduledWhenKind is the choice of the When row that a task has.
function scheduledWhenKind(task) {
  if (task?.once) return "once";
  return task?.at ? "at" : "every";
}
// scheduledShowWhen shows the field of the kind of time chosen.
function scheduledShowWhen(form) {
  const daily = form.elements.when.value !== "every";
  form.elements.interval.hidden = daily;
  form.elements.at.hidden = !daily;
}
// scheduledWhen reads the time chosen as a task is written; a time of day
// must be given, an interval left empty takes the task's default.
function scheduledWhen(form) {
  const kind = form.elements.when.value;
  if (kind === "every")
    return { interval: form.elements.interval.value.trim() };
  if (!form.elements.at.value) throw new Error("Choose the time of day.");
  const at = form.elements.at.value;
  return kind === "once" ? { at, once: true } : { at };
}
// scheduledDrawStatus says when the server last looked for due rounds, so a
// server that was stopped or asleep is noticed.
function scheduledDrawStatus(data) {
  const looked = document.querySelector(".scheduled-looked");
  if (!looked) return;
  document.querySelector(".scheduled-off").hidden = !data || data.enabled;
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
        (schedule) =>
          schedule.enabled &&
          (schedule.error || schedule.skipped || schedule.problem),
      ).length,
    0,
  );
}
// scheduledProblems counts, by kind of task, what needs a look.
const scheduledProblems = { queues: 0, probes: 0, clusters: 0 };
// scheduledMark marks the sidebar's link while a task of any kind fails.
function scheduledMark(kind, problems) {
  scheduledProblems[kind] = problems;
  const link = document.querySelector(".sidebar-scheduled-link");
  if (!link) return;
  const failing = Object.values(scheduledProblems).reduce((a, b) => a + b, 0);
  link.classList.toggle("scheduled-failing", failing > 0);
  link.title = failing
    ? failing + (failing === 1 ? " problem" : " problems") + " to look at"
    : "";
}
// scheduledCheck reads the tasks for the mark alone, on any other page. A
// check that fails leaves the mark as it was; the page itself says why.
async function scheduledCheck() {
  if (staticWithoutServer() || document.querySelector(".scheduled-page"))
    return;
  try {
    for (const [kind, url] of [
      ["queues", "/api/schedules"],
      ["probes", "/api/probe-hosts"],
    ]) {
      const response = await fetch(url);
      if (response.ok)
        scheduledMark(kind, scheduledFailing(await response.json()));
    }
    scheduledMark("clusters", clustersFailing(await clustersFetch()));
  } catch {
    // The page's own connection notice says that the server is gone.
  }
}
// scheduledTick keeps the open page, or the mark elsewhere, up to date; an
// open form is left alone, since drawing again would take its focus.
function scheduledTick() {
  if (!document.querySelector(".scheduled-page")) {
    scheduledCheck();
    queueSchedulesLoad();
  } else {
    queueSchedulesLoad();
    if (!probeHostsView.editing) probeHostsLoad();
    clustersLoad();
  }
}
