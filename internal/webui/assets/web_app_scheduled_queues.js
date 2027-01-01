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
      (schedule.job_count || "no") +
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
      : schedule.job_count
        ? scheduledRoundState(schedule)
        : "no jobs yet: " +
          (schedule.from
            ? 'add some to the queue of <a class="link" href="' +
              esc(
                basedirURL(
                  listed.basedir.id,
                  "/project/" + encodeURIComponent(schedule.from),
                ),
              ) +
              '">' +
              esc(schedule.from) +
              "</a> and press Schedule… there again"
            : "add some to " + esc(schedule.path)),
    actions: data.can_edit
      ? (schedule.problem
          ? ""
          : '<button type="button" class="queue-schedules-edit">Edit</button> ') +
        (data.can_schedule &&
        schedule.from &&
        schedule.job_count &&
        !schedule.problem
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
        "<b>Runs your own jobs again and again.</b> Fill a project's queue as usual, then press <b>Schedule a queue</b> here, or <b>Schedule…</b> above the queue on the project's page. This server then runs those jobs at the time you give, such as an evaluation every night, or once, such as tonight.",
        "A schedule is a project of its own, with the name you give. It keeps a copy of the queue's jobs and when to run them, in its <code>workflow.yaml</code>, and each round is a run there. What you do with the queue later changes nothing in it until you schedule the queue again under the same name; only a schedule that runs once takes the jobs out of the queue. An empty queue can be scheduled too: nothing runs until you add jobs and schedule it again. A round is left out while the one before it is still running.",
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
        true,
      ) +
      '<div class="probe-hosts-form-buttons"><button type="submit">Save</button> <button type="button" class="queue-schedules-cancel">Cancel</button></div></form>';
  } else if (!section && data?.can_edit)
    html +=
      '<button type="button" class="queue-schedules-add" data-action="openScheduleQueueDialog">Schedule a queue</button>';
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
  if (asks === "pending" && !change.replace)
    return confirm(
      "Schedule " +
        change.name +
        " has not run its jobs yet, and they may be in no queue any more. Replacing it drops them; cancel and choose another name to run both. Drop them?",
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
            " and its copy of the jobs? " +
            (schedule.pending
              ? "They have not run yet, and may be in no queue any more: Edit jobs puts them back in one. "
              : "") +
            "The runs in project " +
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
// scheduleQueueRowHTML is one labelled row of the dialog's form.
function scheduleQueueRowHTML(key, label, control, hint) {
  return (
    '<div class="probe-hosts-row"><label class="probe-hosts-label" for="schedule-queue-' +
    key +
    '">' +
    label +
    '</label><div class="probe-hosts-control">' +
    control +
    '<div class="meta probe-hosts-hint schedule-queue-' +
    key +
    '-hint">' +
    hint +
    "</div></div></div>"
  );
}
// scheduleQueuePickHTML is the rows that choose the queue, from the state
// directories places.
function scheduleQueuePickHTML(places, chosen) {
  return (
    scheduleQueueRowHTML(
      "basedir",
      "State directory",
      idIconSelectHTML(
        "basedir",
        '<select id="schedule-queue-basedir" name="basedir">' +
          usageOptions(
            places.map((listed) => [
              listed.basedir.id,
              basedirLabelText(listed.basedir),
              [basedirIconKey(listed.basedir)],
            ]),
            chosen,
          ) +
          "</select>",
      ),
      "where the project is, and the schedule is kept",
    ) +
    scheduleQueueRowHTML(
      "project",
      "Project",
      '<select id="schedule-queue-project" name="project" required></select>',
      "",
    )
  );
}
// openScheduleQueueDialog asks for the name and times of a schedule of the
// queue of button's project or, from the Scheduled page, whose button has
// none, for the project too. A schedule already made from the project fills
// it in, so that changed jobs go back to it.
async function openScheduleQueueDialog(button) {
  closeScheduleQueueDialog();
  let { project } = button.dataset;
  const picks = !project;
  let basedir =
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
      "?" +
        new URLSearchParams(
          picks ? { queues: "1" } : { basedir: basedir || "", from: project },
        ),
    );
    if (!data.can_schedule)
      problem = data.can_edit
        ? "Scheduling a queue runs its commands as you without asking again, so this server must run with --allow-terminal."
        : "This page is read-only: this server does not allow job control.";
  } catch (failure) {
    problem = failure.message;
  }
  if (scheduleQueueDialog !== dialog) return;
  const places = (data?.basedirs || []).filter((item) => item.queues?.length);
  if (!problem && picks && !places.length)
    problem =
      "There is no project whose queue could be scheduled. Make one first, such as with rotari add.";
  if (problem) {
    dialog.innerHTML =
      '<p class="schedule-queue-problem">' + esc(problem) + "</p>" + cancel;
    return;
  }
  if (picks && !places.some((item) => item.basedir.id === basedir))
    basedir = places[0].basedir.id;
  dialog.innerHTML =
    '<form><strong>Run a queue on a schedule</strong><p class="resubmit-note">rotari web runs a copy of the jobs now in the queue of ' +
    (picks ? "the project chosen" : esc(project)) +
    " at the times below, while it runs" +
    (data.enabled
      ? ""
      : "; this server was started so that it runs no scheduled tasks, and only keeps the schedule") +
    ", with its own environment for jobs that have none. " +
    '<span class="schedule-queue-after"></span></p>' +
    '<div class="probe-hosts-form">' +
    (picks ? scheduleQueuePickHTML(places, basedir) : "") +
    scheduleQueueRowHTML(
      "name",
      "Name",
      '<input class="probe-hosts-short" id="schedule-queue-name" name="name" required spellcheck="false" autocomplete="off">',
      "",
    ) +
    scheduleQueueRowHTML(
      "directory",
      "Directory",
      '<input class="probe-hosts-wide" id="schedule-queue-directory" name="directory" required spellcheck="false" autocomplete="off">',
      "where the jobs run: the directory you would type rotari run in",
    ) +
    scheduledControlsHTML(
      "schedule-queue",
      null,
      "e.g. 6h or 1d; at least 10m; the first round starts at once",
      true,
    ) +
    '</div><p class="usage-notice schedule-queue-empty" hidden>This queue is empty. The schedule is made without jobs, and nothing runs until you add some to the queue and schedule it again under the same name.</p><div class="schedule-queue-error error" role="alert"></div><div class="toolbar"><button type="submit">Schedule</button>' +
    cancel +
    "</div></form>";
  const form = dialog.querySelector("form");
  const fields = form.elements;
  const showWhen = () => {
    scheduledShowWhen(form);
    form.querySelector(".schedule-queue-after").textContent =
      fields.when.value === "once"
        ? "To run once, the jobs leave the queue, which is then free for the next ones."
        : "The queue itself stays as it is.";
  };
  // suggest fills the form in for the project chosen.
  const suggest = (directory) => {
    const listed = data.basedirs.find((item) => item.basedir.id === basedir);
    const made = (listed?.schedules || []).filter(
      (item) => item.from === project,
    );
    const known = made.length === 1 ? made[0] : null;
    fields.name.value = known?.name || "";
    form.querySelector(".schedule-queue-name-hint").textContent = known
      ? "the schedule already made from this queue; keep the name to replace its jobs"
      : "any name you choose, e.g. nightly-eval; the runs go into a project of this name";
    fields.directory.value = known?.directory || directory || "";
    if (known) {
      fields.when.value = scheduledWhenKind(known);
      fields.interval.value = known.interval || "";
      fields.at.value = known.at || "";
    }
    showWhen();
  };
  const showEmpty = (empty) => {
    form.querySelector(".schedule-queue-empty").hidden = !empty;
  };
  const pickProject = async () => {
    const { queues } = places.find((item) => item.basedir.id === basedir);
    project = fields.project.value;
    const queue = queues.find((item) => item.project === project);
    showEmpty(queue && !queue.jobs);
    suggest(queue?.directory);
    if (!queue || fields.directory.value) return;
    // Nothing says where the jobs ran: suggest where the project last did.
    const asked = [basedir, project].join("/");
    try {
      const { directory } = await queueSchedulesFetch(
        "?" + new URLSearchParams({ basedir, from: project }),
      );
      if (asked === [basedir, project].join("/") && !fields.directory.value)
        fields.directory.value = directory || "";
    } catch (failure) {
      form.querySelector(".schedule-queue-error").textContent = failure.message;
    }
  };
  const pickBasedir = () => {
    basedir = fields.basedir.value;
    const { queues } = places.find((item) => item.basedir.id === basedir);
    fields.project.innerHTML = probeHostsOptionsHTML(
      queues
        .filter((queue) => !queue.problem)
        .map((queue) => [
          queue.project,
          queue.project +
            " (" +
            (queue.jobs || "no") +
            (queue.jobs === 1 ? " job)" : " jobs)"),
        ]),
    );
    form.querySelector(".schedule-queue-project-hint").textContent = [
      "whose queue to copy",
      ...queues
        .filter((queue) => queue.problem)
        .map(
          (queue) =>
            "the queue of " +
            queue.project +
            " cannot be read: " +
            queue.problem,
        ),
    ].join("; ");
    pickProject();
  };
  if (picks) {
    pickBasedir();
    syncIdIconSelects(form);
    fields.basedir.addEventListener("change", pickBasedir);
    fields.project.addEventListener("change", pickProject);
    fields.project.focus();
  } else {
    showEmpty(button.dataset.jobs === "0");
    suggest(button.dataset.directory || data.directory);
    fields.name.focus();
  }
  form.elements.when.addEventListener("change", showWhen);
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
          '<div class="toolbar">' +
          (picks
            ? ""
            : '<a class="link" href="' +
              esc(scheduledHref()) +
              '">Open Scheduled</a>') +
          cancel +
          "</div>";
      // The queue on the project's page may have lost its jobs.
      if (answer && !picks) refresh();
      if (answer && picks) {
        queueSchedulesLoad();
        // A round that is due starts at once; show what came of it.
        setTimeout(queueSchedulesLoad, 5000);
      }
    } catch (failure) {
      failed.textContent = failure.message;
    } finally {
      submit.disabled = false;
    }
  });
}
