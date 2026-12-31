// Scheduled queues, the first kind of task on the Scheduled page
// (web_app_scheduled.js), and the Schedule button of a project's queue that
// makes them, through /api/schedules (WEB-105). The server keeps a copy of
// the queue's jobs in the workflow definition of a project named as the
// schedule, where each round runs; that project's page shows it too.
const queueSchedulesView = {
  data: null,
  error: "",
  // editing is the form open: the state directory's ID and the schedule as
  // it was read.
  editing: null,
};
async function queueSchedulesFetch(query = "") {
  const response = await fetch("/api/schedules" + query);
  if (!response.ok)
    throw new Error((await response.text()).trim() || response.statusText);
  return response.json();
}
// queueSchedulesPanel is where the form goes, on the Scheduled page or in the
// Schedule section of a project's page.
function queueSchedulesPanel() {
  const page = document.querySelector(".web-queue-commands")
    ? projectScheduleElement
    : document.querySelector(".scheduled-page");
  return page?.querySelector(".queue-schedules");
}
async function queueSchedulesLoad() {
  if (!queueSchedulesPanel()) return;
  try {
    queueSchedulesView.data = await queueSchedulesFetch();
    queueSchedulesView.error = "";
  } catch (failure) {
    queueSchedulesView.error = failure.message;
  }
  queueSchedulesDraw();
}
function queueSchedulesRows(data) {
  return data.basedirs.flatMap((listed) =>
    listed.schedules.map((schedule, index) =>
      queueScheduleRow(data, listed, schedule, index),
    ),
  );
}
// queueScheduleRow is a schedule as scheduledRowHTML draws it, the one at
// index of listed's.
function queueScheduleRow(data, listed, schedule, index) {
  const jobs = schedule.jobs.map(
    (job) => job.name || (job.command || []).join(" "),
  );
  const more = schedule.job_count - jobs.length;
  return {
    task: schedule,
    kind: "Queue",
    href: basedirURL(
      listed.basedir.id,
      "/project/" + encodeURIComponent(schedule.name),
    ),
    attributes:
      ' data-basedir="' +
      esc(listed.basedir.id) +
      '" data-index="' +
      index +
      '"',
    bell: projectBellHTML(listed.basedir.id, schedule.name),
    detail:
      "<details><summary>" +
      schedule.job_count +
      (schedule.job_count === 1 ? " job" : " jobs") +
      (schedule.from ? " of project " + esc(schedule.from) : "") +
      "</summary>" +
      (schedule.directory
        ? "<div>in " + esc(schedule.directory) + "</div>"
        : "") +
      jobs.map((job) => "<div>" + esc(job) + "</div>").join("") +
      (more > 0 ? "<div>and " + more + " more</div>" : "") +
      "</details>",
    where: basedirLabelHTML(listed.basedir),
    last: scheduledRunHTML(listed, schedule.name, schedule),
    state: schedule.problem
      ? esc(schedule.problem)
      : scheduledRoundState(schedule),
    actions: data.can_edit
      ? (schedule.problem
          ? ""
          : '<button type="button" class="queue-schedules-edit">Edit</button> ') +
        (data.can_schedule && schedule.from && !schedule.problem
          ? '<button type="button" class="queue-schedules-jobs" title="Put the jobs back in the queue of project ' +
            esc(schedule.from) +
            ' to change them">Edit jobs</button> '
          : "") +
        '<button type="button" class="queue-schedules-delete">Delete</button>'
      : "",
  };
}
// projectScheduleElement is the Schedule section of the project's page, kept
// over the page's redraws with the form and jobs open in it.
let projectScheduleElement = null;
// projectScheduleRender reads the schedule of queue's project again for the
// page just drawn, which has the section only while there is something to say.
function projectScheduleRender(queue) {
  const project = queue.project_name;
  if (projectScheduleElement?.dataset.project !== project) {
    projectScheduleElement = document.createElement("section");
    projectScheduleElement.className = "project-schedule";
    projectScheduleElement.dataset.project = project;
    projectScheduleElement.setAttribute("aria-label", "Schedule");
    projectScheduleElement.innerHTML =
      '<div class="table-bar"><h2>Schedule</h2><a class="link" href="' +
      esc(scheduledHref()) +
      '">All scheduled tasks</a></div>' +
      '<div class="table-wrap" hidden><table class="scheduled-tasks"><thead><tr><th>On</th><th>Jobs of each round</th><th>When</th><th>Last round</th><th>Next round</th><th>State</th><th></th></tr></thead><tbody class="queue-schedules-rows"></tbody></table></div>' +
      '<p class="usage-notice project-schedule-held" hidden></p><p class="meta project-schedule-made"></p>' +
      '<div class="scheduled-message" role="status"></div><div class="queue-schedules"></div>';
    queueSchedulesView.editing = null;
    queueSchedulesBind(projectScheduleElement);
  }
  projectScheduleElement.dataset.queued = (queue.queue.commands || []).length;
  queueSchedulesDraw();
  queueSchedulesLoad();
}
// projectScheduleShow puts the section first in the project's page, or takes
// it out.
function projectScheduleShow(section, shown) {
  if (!shown) section.remove();
  else if (!section.isConnected)
    document.getElementById("app").prepend(section);
}
// projectScheduleDraw shows the schedule whose rounds run in the section's
// project, and those made from its queue.
function projectScheduleDraw(section, data) {
  const { project, queued } = section.dataset;
  const basedir =
    mountedBasedirID || registeredBasedirs.find((item) => item.current)?.id;
  const listed = data.basedirs?.find((item) => item.basedir.id === basedir);
  const schedules = listed?.schedules || [];
  const index = schedules.findIndex((schedule) => schedule.name === project);
  const own = schedules[index];
  const body = section.querySelector("tbody");
  const html = own
    ? scheduledRowHTML({
        ...queueScheduleRow(data, listed, own, index),
        onProject: true,
      })
    : "";
  if (scheduledDrawn.get(body) !== html) body.innerHTML = html;
  scheduledDrawn.set(body, html);
  section.querySelector(".table-wrap").hidden = !own;
  const notices = [];
  if (own && !data.enabled)
    notices.push(
      "This server was started so that it runs no scheduled tasks, so no round starts here.",
    );
  if (own && queued !== "0")
    notices.push(
      "The queue below holds " +
        (queued === "1" ? "1 job" : queued + " jobs") +
        ". No round starts until it is empty; the jobs of each round are those above.",
    );
  const held = section.querySelector(".project-schedule-held");
  held.hidden = !notices.length;
  held.textContent = notices.join(" ");
  const made = schedules.filter(
    (schedule) => schedule.from === project && schedule !== own,
  );
  section.querySelector(".project-schedule-made").innerHTML = made.length
    ? "This project's queue was scheduled as " +
      made
        .map(
          (schedule) =>
            '<a class="link" href="' +
            esc(
              basedirURL(
                basedir,
                "/project/" + encodeURIComponent(schedule.name),
              ),
            ) +
            '">' +
            esc(schedule.name) +
            "</a>",
        )
        .join(", ") +
      "."
    : "";
  projectScheduleShow(
    section,
    own ||
      made.length ||
      section.querySelector(".scheduled-message").textContent,
  );
  // A queue here would be scheduled over the project's own rounds.
  const button = document.querySelector(".web-queue-commands .schedule-queue");
  if (button) button.hidden = !!own;
}
function queueSchedulesDraw() {
  const panel = queueSchedulesPanel();
  if (!panel) return;
  const section = panel.closest(".project-schedule");
  const data = queueSchedulesView.data;
  if (data) {
    scheduledMark("queues", scheduledFailing(data));
    if (section) projectScheduleDraw(section, data);
    else scheduledDrawRows("queue-schedules", queueSchedulesRows(data));
  }
  // A failure to read shows in a section that is there; a project not known to
  // have a schedule stays without one, and the Scheduled page says why.
  // An open form keeps what is typed in it: it is drawn once.
  if (panel.querySelector("form")) return;
  let html = section
    ? ""
    : scheduledAboutHTML("Queues", [
        "<b>Runs your own jobs again and again.</b> Fill a project's queue as usual, open that project here, and press <b>Schedule…</b> above its queue. This server then runs those jobs at the time you give, such as an evaluation every night.",
        "The jobs are copied when you press it, so what you do with the queue later changes nothing here. Each round is an ordinary run in a project named as the schedule. A round is left out while the one before it is still running. The jobs and the time are in that project's <code>workflow.yaml</code>, which you can also write by hand.",
      ]);
  if (queueSchedulesView.error)
    html +=
      '<div class="empty error">' + esc(queueSchedulesView.error) + "</div>";
  (section ? [] : data?.basedirs || []).forEach((listed) =>
    new Set([listed.problem, listed.scheduler_problem]).forEach((problem) => {
      if (problem)
        html +=
          '<div class="usage-notice">' +
          basedirLabelHTML(listed.basedir) +
          ": " +
          esc(problem) +
          "</div>";
    }),
  );
  if (queueSchedulesView.editing) {
    const { schedule } = queueSchedulesView.editing;
    html +=
      '<form class="probe-hosts-form"><p class="meta probe-hosts-form-intro">Schedule <b>' +
      esc(schedule.name) +
      "</b></p>" +
      scheduledControlsHTML(
        "queue-schedules",
        schedule,
        "e.g. 6h or 1d; at least 10m",
      ) +
      '<div class="probe-hosts-form-buttons"><button type="submit">Save</button> <button type="button" class="queue-schedules-cancel">Cancel</button></div></form>';
  }
  panel.innerHTML = html;
  const form = panel.querySelector("form");
  if (!form) return;
  scheduledShowWhen(form);
  form.scrollIntoView?.({ block: "nearest" });
}
function queueSchedulesCloseForm() {
  queueSchedulesView.editing = null;
  queueSchedulesPanel()?.querySelector("form")?.remove();
}
// queueSchedulesPost sends one change and returns the listing after it, null
// when the user declines what the server asks: to drop the file's own
// comments, or to replace a schedule of the name. It throws what failed.
async function queueSchedulesPost(change) {
  const response = await fetch("/api/schedules", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(change),
  });
  if (response.ok) return response.json();
  const error = (await response.text()).trim() || response.statusText;
  const asks = response.headers.get("X-Rotari-Schedules");
  if (asks === "own-comments" && !change.drop_comments)
    return confirm(
      "The workflow.yaml of " +
        change.name +
        " holds comments of its own, which saving from here drops. Save anyway?",
    )
      ? queueSchedulesPost({ ...change, drop_comments: true })
      : null;
  if (asks === "exists" && !change.replace)
    return confirm(
      "Schedule " +
        change.name +
        " exists already. Replace its jobs and settings with these?",
    )
      ? queueSchedulesPost({ ...change, replace: true })
      : null;
  throw new Error(error);
}
function queueSchedulesBind(page) {
  const panel = page.querySelector(".queue-schedules");
  const save = async (change, message) => {
    try {
      const answer = await queueSchedulesPost(change);
      if (!answer) return false;
      queueSchedulesView.data = answer;
      scheduledSay(message);
    } catch (failure) {
      alert(failure.message);
      return false;
    }
    // A round that is due starts at once; show what came of it.
    setTimeout(queueSchedulesLoad, 5000);
    return true;
  };
  panel.addEventListener("change", (event) => {
    if (event.target.name === "when") scheduledShowWhen(event.target.form);
  });
  scheduledListen(page, "queue-schedules", async (event) => {
    const button = event.target.closest("button");
    if (!button || !queueSchedulesView.data) return;
    const has = (name) => button.classList.contains(name);
    if (has("queue-schedules-cancel")) {
      queueSchedulesCloseForm();
      queueSchedulesDraw();
      return;
    }
    const row = button.closest("tr");
    const listed = queueSchedulesView.data.basedirs.find(
      (item) => item.basedir.id === row?.dataset.basedir,
    );
    const schedule = listed?.schedules[Number(row.dataset.index)];
    if (!schedule) return;
    const { name } = schedule;
    const change = { basedir: listed.basedir.id, name };
    if (has("queue-schedules-edit")) {
      queueSchedulesCloseForm();
      queueSchedulesView.editing = { basedir: listed.basedir.id, schedule };
      scheduledSay("");
    } else if (has("probe-hosts-toggle")) {
      const enabled = !schedule.enabled;
      await save(
        { ...change, action: "change", enabled },
        "Schedule " + name + " turned " + (enabled ? "on" : "off") + ".",
      );
    } else if (has("queue-schedules-delete")) {
      if (
        !confirm(
          "Delete schedule " +
            name +
            " and its copy of the jobs? The runs in project " +
            name +
            " stay.",
        )
      )
        return;
      if (
        (await save(
          { ...change, action: "delete" },
          "Schedule " + name + " deleted.",
        )) &&
        queueSchedulesView.editing?.schedule.name === name &&
        queueSchedulesView.editing.basedir === listed.basedir.id
      )
        queueSchedulesCloseForm();
    } else if (has("queue-schedules-jobs")) {
      if (
        !confirm(
          "Put the jobs of " +
            name +
            " in the queue of project " +
            schedule.from +
            "? Change them there and press Schedule… again; until then the schedule keeps running as it is.",
        )
      )
        return;
      try {
        const answer = await queueSchedulesPost({ ...change, action: "edit" });
        if (answer)
          location.assign(
            basedirURL(
              listed.basedir.id,
              "/project/" + encodeURIComponent(answer.project),
            ),
          );
      } catch (failure) {
        alert(failure.message);
      }
      return;
    }
    queueSchedulesDraw();
  });
  panel.addEventListener("submit", async (event) => {
    event.preventDefault();
    const form = event.target;
    const { basedir, schedule } = queueSchedulesView.editing;
    let when;
    try {
      when = scheduledWhen(form);
    } catch (failure) {
      alert(failure.message);
      return;
    }
    const saved = await save(
      {
        basedir,
        name: schedule.name,
        action: "change",
        ...when,
      },
      "Schedule " + schedule.name + " saved.",
    );
    if (saved) queueSchedulesCloseForm();
    queueSchedulesDraw();
  });
}
// scheduleQueueDialog is the open dialog of a queue's Schedule button.
let scheduleQueueDialog = null;
function closeScheduleQueueDialog() {
  const dialog = scheduleQueueDialog;
  scheduleQueueDialog = null;
  if (dialog?.open) dialog.close();
  dialog?.remove();
}
// openScheduleQueueDialog asks for the name and times. A schedule already
// made from this project fills it in, so that changed jobs go back to it.
async function openScheduleQueueDialog(button) {
  closeScheduleQueueDialog();
  const { project, directory } = button.dataset;
  const basedir =
    mountedBasedirID || registeredBasedirs.find((item) => item.current)?.id;
  const dialog = document.createElement("dialog");
  dialog.className = "resubmit-dialog schedule-queue-dialog";
  document.body.append(dialog);
  dialog.addEventListener("close", () => {
    if (scheduleQueueDialog === dialog) closeScheduleQueueDialog();
  });
  scheduleQueueDialog = dialog;
  const cancel =
    '<button type="button" data-action="closeScheduleQueueDialog">Close</button>';
  dialog.innerHTML = '<p class="meta">Loading…</p>' + cancel;
  dialog.showModal();
  let data;
  let problem = "";
  try {
    // The answer suggests where the project last ran.
    data = await queueSchedulesFetch(
      "?" + new URLSearchParams({ basedir: basedir || "", from: project }),
    );
    if (!data.can_schedule)
      problem = data.can_edit
        ? "Scheduling a queue runs its commands as you without asking again, so this server must run with --allow-terminal."
        : "This page is read-only: this server does not allow job control.";
  } catch (failure) {
    problem = failure.message;
  }
  if (scheduleQueueDialog !== dialog) return;
  if (problem) {
    dialog.innerHTML =
      '<p class="schedule-queue-problem">' + esc(problem) + "</p>" + cancel;
    return;
  }
  const listed = data.basedirs.find((item) => item.basedir.id === basedir);
  const made = (listed?.schedules || []).filter(
    (item) => item.from === project,
  );
  const known = made.length === 1 ? made[0] : null;
  dialog.innerHTML =
    '<form><strong>Run this queue on a schedule</strong><p class="resubmit-note">rotari web runs a copy of the jobs now in the queue of ' +
    esc(project) +
    " at the times below, while it runs" +
    (data.enabled
      ? ""
      : "; this server was started so that it runs no scheduled tasks, and only keeps the schedule") +
    ", with its own environment for jobs that have none. The queue itself stays as it is.</p>" +
    '<div class="probe-hosts-form"><div class="probe-hosts-row"><label class="probe-hosts-label" for="schedule-queue-name">Name</label><div class="probe-hosts-control"><input class="probe-hosts-short" id="schedule-queue-name" name="name" required spellcheck="false" autocomplete="off" value="' +
    esc(known?.name || "") +
    '"><div class="meta probe-hosts-hint">' +
    (known
      ? "the schedule already made from this queue; keep the name to replace its jobs"
      : "any name you choose, e.g. nightly-eval; the runs go into a project of this name") +
    '</div></div></div><div class="probe-hosts-row"><label class="probe-hosts-label" for="schedule-queue-directory">Directory</label><div class="probe-hosts-control"><input class="probe-hosts-wide" id="schedule-queue-directory" name="directory" required spellcheck="false" autocomplete="off" value="' +
    esc(known?.directory || directory || data.directory || "") +
    '"><div class="meta probe-hosts-hint">where the jobs run: the directory you would type rotari run in</div></div></div>' +
    scheduledControlsHTML(
      "schedule-queue",
      known,
      "e.g. 6h or 1d; at least 10m; the first round starts at once",
    ) +
    '</div><div class="schedule-queue-error error" role="alert"></div><div class="toolbar"><button type="submit">Schedule</button>' +
    cancel +
    "</div></form>";
  const form = dialog.querySelector("form");
  scheduledShowWhen(form);
  form.elements.name.focus();
  form.elements.when.addEventListener("change", () => scheduledShowWhen(form));
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    const failed = dialog.querySelector(".schedule-queue-error");
    const submit = form.querySelector('button[type="submit"]');
    failed.textContent = "";
    submit.disabled = true;
    try {
      const name = form.elements.name.value.trim();
      const answer = await queueSchedulesPost({
        basedir,
        name,
        action: "create",
        from: project,
        directory: form.elements.directory.value.trim(),
        ...scheduledWhen(form),
      });
      if (answer)
        dialog.innerHTML =
          '<p role="status">Scheduled as <b>' +
          esc(name) +
          "</b>.</p>" +
          (answer.warnings || [])
            .map(
              (warning) => '<p class="usage-notice">' + esc(warning) + "</p>",
            )
            .join("") +
          '<div class="toolbar"><a class="link" href="' +
          esc(scheduledHref()) +
          '">Open Scheduled</a>' +
          cancel +
          "</div>";
    } catch (failure) {
      failed.textContent = failure.message;
    } finally {
      submit.disabled = false;
    }
  });
}
