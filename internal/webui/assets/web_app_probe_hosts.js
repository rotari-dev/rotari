// Scheduled probes on the Host report page: each registered state
// directory's probe-hosts.toml, read and saved through /api/probe-hosts
// (WEB-96). rotari web --allow-exec, on by default, submits their rounds; without it
// the schedules are kept and can be edited, but none runs. A save names the
// revision the page read, so a file changed since is not overwritten, and
// asks before dropping comments the file holds of its own.
const probeHostsView = {
  data: null,
  error: "",
  // editing is the form open: the state directory's ID, the schedule edited
  // as it was read (null for a new one), the form drawn for it, and the draft
  // typed into that form, kept while the section is drawn again.
  editing: null,
  message: "",
  // open is whether the section is expanded; it starts folded.
  open: false,
};
// probeHostsSpecKeys are what a schedule is written as; the rest of a
// listed schedule is what the scheduler records of it.
const probeHostsSpecKeys = [
  "name",
  "enabled",
  "executor",
  "hosts",
  "partition",
  "queue",
  "exclude_hosts",
  "executor_options",
  "require_gpus",
  "require_cuda",
  "require_cuda_init",
  "require_free",
  "require_writable",
  "require_readable",
  "paths",
  "interval",
  "pending_limit",
  "concurrency",
];
function probeHostsSpec(schedule) {
  const spec = {};
  probeHostsSpecKeys.forEach((key) => {
    if (schedule[key] !== undefined) spec[key] = schedule[key];
  });
  return spec;
}
async function probeHostsLoad() {
  const page = document.querySelector(".hosts-page");
  if (!page || !hostsHasServer()) return;
  try {
    const response = await fetch("/api/probe-hosts");
    if (!response.ok)
      throw new Error((await response.text()).trim() || response.statusText);
    probeHostsView.data = await response.json();
    probeHostsView.error = "";
  } catch (failure) {
    probeHostsView.error = failure.message;
  }
  probeHostsDraw();
}
function probeHostsTargets(schedule) {
  const group = schedule.partition
    ? ["partition", schedule.partition]
    : schedule.queue
      ? ["queue", schedule.queue]
      : null;
  const targets = group
    ? group[0] + (group[1].includes(",") ? "s " : " ") + group[1]
    : schedule.executor === "local"
      ? "this host"
      : (schedule.hosts || []).join(", ");
  const excluded = schedule.exclude_hosts || [];
  return excluded.length ? targets + " except " + excluded.join(", ") : targets;
}
// probeHostsState is what became of a schedule's newest round.
function probeHostsState(schedule) {
  const parts = [];
  if (!schedule.enabled) parts.push("off");
  if (schedule.running) parts.push(schedule.running);
  if (schedule.skipped)
    parts.push(
      "skipped " +
        formatDateTime(schedule.skipped_at) +
        ": " +
        schedule.skipped,
    );
  if (schedule.error)
    parts.push(
      "failed " +
        formatDateTime(schedule.last_tried_at) +
        ": " +
        schedule.error +
        "; tried again 10 minutes later",
    );
  if (!parts.length && schedule.run_id) parts.push("submitted");
  return parts.length ? esc(parts.join("; ")) : "-";
}
function probeHostsRunLink(listed, schedule) {
  if (!schedule.run_id) return "-";
  const href = basedirURL(
    listed.basedir.id,
    "/project/probe-hosts/run/" + encodeURIComponent(schedule.run_id),
  );
  return (
    hostsTime(schedule.last_round_at) +
    ' <a class="link" href="' +
    esc(href) +
    '">' +
    esc(schedule.run_id) +
    "</a>"
  );
}
// probeHostsKeepDraft reads what is typed in the open form before the section
// is drawn again, and probeHostsRestoreDraft puts it back.
function probeHostsKeepDraft() {
  const editing = probeHostsView.editing;
  if (!editing?.form) return;
  editing.draft = [...editing.form.elements]
    .filter((control) => control.name)
    .map((control) => [control.name, control.value, control.checked]);
}
function probeHostsRestoreDraft(form, editing) {
  (editing.draft || []).forEach(([name, value, checked]) => {
    const control = form.elements[name];
    if (control.type === "checkbox") control.checked = checked;
    else if (
      control.tagName !== "SELECT" ||
      [...control.options].some((option) => option.value === value)
    )
      control.value = value;
  });
  editing.form = form;
}
function probeHostsDraw() {
  const page = document.querySelector(".hosts-page");
  const panel = page?.querySelector(".probe-hosts");
  if (!panel) return;
  probeHostsKeepDraft();
  const data = probeHostsView.data;
  const open = probeHostsView.open;
  const count = (data?.basedirs || []).reduce(
    (total, listed) => total + listed.schedules.length,
    0,
  );
  let html =
    '<div class="table-bar"><button type="button" class="probe-hosts-open" aria-expanded="' +
    open +
    '" aria-label="' +
    (open ? "Fold" : "Open") +
    ' scheduled probes">' +
    (open ? "\u2212" : "+") +
    "</button><h2>Scheduled probes</h2>" +
    (data
      ? '<span class="meta">' +
        count +
        (count === 1 ? " schedule" : " schedules") +
        (data.enabled ? "" : ", not run by this server") +
        "</span>"
      : "") +
    "</div>";
  if (!open) {
    if (probeHostsView.error)
      html +=
        '<div class="empty error">' + esc(probeHostsView.error) + "</div>";
    panel.innerHTML = html;
    if (probeHostsView.editing) probeHostsView.editing.form = null;
    return;
  }
  html +=
    '<p class="meta">Rounds of <code>rotari probe-hosts</code> submitted on a schedule into each state directory\'s <code>probe-hosts</code> project; their results show below as probe facts.</p>';
  if (probeHostsView.error)
    html += '<div class="empty error">' + esc(probeHostsView.error) + "</div>";
  if (!data) {
    panel.innerHTML = html;
    return;
  }
  if (!data.enabled)
    html +=
      '<div class="usage-notice probe-hosts-off">This server does not submit scheduled probes: start <code>rotari web</code> without <code>--allow-exec=false</code> or <code>--allow-control=false</code> to run them. The schedules below are kept as written.</div>';
  if (probeHostsView.message)
    html +=
      '<div class="probe-hosts-message" role="status">' +
      esc(probeHostsView.message) +
      "</div>";
  // Only state directories with schedules, or with a problem to tell,
  // are listed.
  const choices = hostsChoices();
  const shown = data.basedirs.filter(
    (listed) =>
      (!choices.basedir || listed.basedir.id === choices.basedir) &&
      (listed.schedules.length || listed.problem || listed.scheduler_problem),
  );
  shown.forEach((listed) => (html += probeHostsBaseDirHTML(data, listed)));
  if (!shown.length) html += '<p class="meta">No schedules yet.</p>';
  const editable = probeHostsEditable(data);
  const editing = probeHostsView.editing;
  if (editing)
    // The state directory being edited stays a choice though the page's
    // choice or a problem would leave it out.
    html += probeHostsFormHTML(
      data.basedirs.filter(
        (listed) =>
          editable.includes(listed) || listed.basedir.id === editing.basedir,
      ),
      editing.basedir,
      editing.schedule,
    );
  else if (data.can_edit && editable.length)
    html +=
      '<button type="button" class="probe-hosts-add">Add schedule</button>';
  panel.innerHTML = html;
  const form = panel.querySelector(".probe-hosts-form");
  if (form) probeHostsRestoreDraft(form, editing);
  syncIdIconSelects(panel);
  if (form) probeHostsShowExecutorFields(form);
}
// probeHostsScrollBack brings the section's top back into view once its
// form closes, which leaves the page scrolled to what was below the form.
function probeHostsScrollBack() {
  document
    .querySelector(".hosts-page .probe-hosts")
    ?.scrollIntoView?.({ block: "start" });
}
// probeHostsEditable are the state directories a schedule can be saved
// into: those the page shows whose file could be read.
function probeHostsEditable(data) {
  const choices = hostsChoices();
  return data.basedirs.filter(
    (listed) =>
      !listed.problem &&
      (!choices.basedir || listed.basedir.id === choices.basedir),
  );
}
function probeHostsBaseDirHTML(data, listed) {
  const id = listed.basedir.id;
  let html =
    '<div class="probe-hosts-basedir" data-basedir="' +
    esc(id) +
    '"><h3>' +
    basedirLabelHTML(listed.basedir) +
    "</h3>";
  [listed.problem, listed.scheduler_problem].forEach((problem) => {
    if (problem) html += '<div class="usage-notice">' + esc(problem) + "</div>";
  });
  if (listed.schedules.length) {
    html +=
      '<div class="table-wrap"><table class="probe-hosts-schedules"><thead><tr><th>Schedule</th><th>Hosts</th><th>Every</th><th>Last round</th><th>Next round</th><th>State</th>' +
      (data.can_edit ? "<th></th>" : "") +
      "</tr></thead><tbody>";
    listed.schedules.forEach((schedule, index) => {
      html +=
        '<tr data-index="' +
        index +
        '"' +
        (schedule.enabled ? "" : ' class="probe-hosts-disabled"') +
        "><td>" +
        esc(schedule.name) +
        "</td><td>" +
        esc(probeHostsTargets(schedule)) +
        "</td><td>" +
        esc(schedule.interval) +
        "</td><td>" +
        probeHostsRunLink(listed, schedule) +
        "</td><td>" +
        (schedule.enabled ? hostsTime(schedule.next_round_at) : "-") +
        "</td><td>" +
        probeHostsState(schedule) +
        "</td>" +
        (data.can_edit
          ? '<td class="probe-hosts-actions"><button type="button" class="probe-hosts-toggle">' +
            (schedule.enabled ? "Turn off" : "Turn on") +
            '</button> <button type="button" class="probe-hosts-edit">Edit</button> <button type="button" class="probe-hosts-delete">Delete</button></td>'
          : "") +
        "</tr>";
    });
    html += "</tbody></table></div>";
  }
  return html + "</div>";
}
// probeHostsFormHTML is the form for schedule of the state directory
// basedir, or for a new one, whose state directory is picked from editable;
// an empty field takes its default.
function probeHostsFormHTML(editable, basedir, schedule) {
  const value = (key) => {
    const item = schedule?.[key];
    if (item === undefined || item === null) return "";
    return Array.isArray(item) ? item.join("\n") : String(item);
  };
  // field is one labelled row; size is "short" for a single value, "wide"
  // for a longer one, "lines" for one value per line.
  const field = (key, label, hint, size = "short", executors) =>
    probeHostsRowHTML(
      key,
      label,
      size === "lines"
        ? '<textarea rows="2" id="probe-hosts-' +
            key +
            '" name="' +
            key +
            '">' +
            esc(value(key)) +
            "</textarea>"
        : '<input class="probe-hosts-' +
            size +
            '" id="probe-hosts-' +
            key +
            '" name="' +
            key +
            '" value="' +
            esc(value(key)) +
            '">',
      hint,
      executors,
    );
  const basedirOptions = usageOptions(
    editable.map((listed) => [
      listed.basedir.id,
      basedirLabelText(listed.basedir),
      [basedirIconKey(listed.basedir)],
    ]),
    basedir,
  );
  return (
    '<form class="probe-hosts-form">' +
    '<p class="meta probe-hosts-form-intro">Each round submits one small <code>rotari probe</code> job to every host chosen here, which records the host\'s GPUs, driver, memory, and file systems and checks the requirements below; a host that fails a check is marked in the report below. Empty fields take their defaults.</p>' +
    probeHostsRowHTML(
      "basedir",
      "State directory",
      idIconSelectHTML(
        "basedir",
        '<select id="probe-hosts-basedir" name="basedir"' +
          (schedule ? " disabled" : "") +
          ">" +
          basedirOptions +
          "</select>",
      ),
      schedule
        ? "the schedule stays in the state directory it was saved in"
        : "where the schedule is kept (its probe-hosts.toml) and the rounds are recorded (its probe-hosts project)",
    ) +
    field(
      "name",
      "Schedule name",
      "any name you choose to tell schedules apart, e.g. gpu-nodes; shown in the table and on each round's run; letters, digits, '.', '_', '-'",
    ) +
    probeHostsRowHTML(
      "enabled",
      "Enabled",
      '<label class="probe-hosts-check"><input type="checkbox" id="probe-hosts-enabled" name="enabled"' +
        (schedule && !schedule.enabled ? "" : " checked") +
        "> run this schedule</label>",
      "off keeps the schedule without running it",
    ) +
    probeHostsExecutorHTML(schedule?.executor || "slurm") +
    '<h4 class="probe-hosts-form-group">Which hosts</h4>' +
    probeHostsRowHTML(
      "local_host",
      "Host",
      '<span class="meta">this host, where rotari web runs</span>',
      "a local schedule probes only the host the server runs on",
      ["local"],
    ) +
    field(
      "partition",
      "Partition",
      "probe every usable node of this Slurm partition; several comma-separated, e.g. gpu,cpu: a node in both is probed once, in the first; leave empty to list hosts instead",
      "wide",
      ["slurm"],
    ) +
    field(
      "queue",
      "Queue",
      "probe every usable host of this queue, as the scheduler lists it; several comma-separated, e.g. gpu,cpu: a host in both is probed once, in the first; leave empty to list hosts instead",
      "wide",
      ["pbs", "lsf", "sge"],
    ) +
    field(
      "hosts",
      "Hosts",
      "probe these hosts, by the name the scheduler or ssh uses, one per line, e.g. gpu01; with a scheduler, instead of a partition or queue",
      "lines",
      ["slurm", "pbs", "lsf", "sge", "ssh"],
    ) +
    field(
      "exclude_hosts",
      "Exclude hosts",
      "leave these out of the hosts listed above, one per line, e.g. gpu03; each must be among them",
      "lines",
      ["slurm", "pbs", "lsf", "sge", "ssh"],
    ) +
    '<h4 class="probe-hosts-form-group">When and how</h4>' +
    field(
      "interval",
      "Run every",
      "time from one round's start to the next, e.g. 6h or 1d; default 6h, at least 10m",
    ) +
    field(
      "pending_limit",
      "Pending limit",
      "a probe job the scheduler has not started within this is removed (by Slurm, or by rotari on PBS, LSF, and Grid Engine), so a busy host does not hold up the round, e.g. 30m; default 10m",
      "short",
      ["slurm", "pbs", "lsf", "sge"],
    ) +
    field(
      "concurrency",
      "Concurrency",
      "probe jobs submitted or running at once, across all rounds; default 2",
    ) +
    field(
      "executor_options",
      "Executor options",
      "more options for each probe job, one per line, e.g. --account=lab on Slurm, -A lab on PBS, -l gpu=1 on Grid Engine, -oConnectTimeout=10 for ssh; each job already asks for 1 CPU, 1G of memory, and 5 minutes on its host",
      "lines",
      ["slurm", "pbs", "lsf", "sge", "ssh"],
    ) +
    '<h4 class="probe-hosts-form-group">What to check on each host</h4>' +
    field(
      "require_gpus",
      "Require GPUs",
      "the host must have this many usable GPUs, e.g. 1; the probe job asks Slurm, PBS, or LSF for them; elsewhere it counts every GPU the host has",
    ) +
    field(
      "require_cuda",
      "Require CUDA",
      "the host's GPU driver must support this CUDA version, e.g. 12.4",
    ) +
    probeHostsRowHTML(
      "require_cuda_init",
      "Require CUDA to start",
      '<label class="probe-hosts-check"><input type="checkbox" id="probe-hosts-require_cuda_init" name="require_cuda_init"' +
        (schedule?.require_cuda_init ? " checked" : "") +
        "> start CUDA on the host</label>",
      "a faulty GPU or driver can keep CUDA from starting though the GPUs are listed; the probe job asks for a GPU and needs python3 there",
    ) +
    field(
      "require_free",
      "Require free space",
      "the directory must be writable with at least this much free, DIR=SIZE one per line, e.g. /tmp=10G",
      "lines",
    ) +
    field(
      "require_writable",
      "Require writable",
      "a file must be creatable and writable in the directory, one per line, e.g. /scratch",
      "lines",
    ) +
    field(
      "require_readable",
      "Require readable",
      "the file or directory must be readable, one per line, e.g. /shared/data",
      "lines",
    ) +
    field(
      "paths",
      "Also report",
      "record these directories' file system and free space without requiring anything, one per line, e.g. /data",
      "lines",
    ) +
    '<div class="probe-hosts-form-buttons"><button type="submit">Save</button> <button type="button" class="probe-hosts-cancel">Cancel</button></div>' +
    "</form>"
  );
}
// probeHostsRowHTML is one row of the schedule form: its label, the
// control, and below it what the field means.
// executors, when given, are the executors the row is for; the form hides
// it for the others and leaves it out of what it saves.
function probeHostsRowHTML(key, label, control, hint, executors) {
  return (
    '<div class="probe-hosts-row"' +
    (executors ? ' data-executors="' + esc(executors.join(" ")) + '"' : "") +
    '><label class="probe-hosts-label" for="probe-hosts-' +
    key +
    '">' +
    esc(label) +
    '</label><div class="probe-hosts-control">' +
    control +
    (hint ? '<div class="meta probe-hosts-hint">' + esc(hint) + "</div>" : "") +
    "</div></div>"
  );
}
// probeHostsExecutors are the executors a probe can be submitted with.
const probeHostsExecutors = [
  ["slurm", "Slurm"],
  ["pbs", "PBS"],
  ["lsf", "LSF"],
  ["sge", "Grid Engine"],
  ["ssh", "ssh"],
  ["local", "local (this host)"],
];
// probeHostsOptionsHTML is choices, each a value and its label, as the
// options of a select with selected chosen.
function probeHostsOptionsHTML(choices, selected) {
  return choices
    .map(
      ([value, label]) =>
        '<option value="' +
        esc(value) +
        '"' +
        (value === selected ? " selected" : "") +
        ">" +
        esc(label) +
        "</option>",
    )
    .join("");
}
// probeHostsExecutorHTML is the form's executor choice, keeping one the
// file names that the page does not offer.
function probeHostsExecutorHTML(executor) {
  const choices = probeHostsExecutors.some(([value]) => value === executor)
    ? probeHostsExecutors
    : [...probeHostsExecutors, [executor, executor]];
  return probeHostsRowHTML(
    "executor",
    "Executor",
    '<select id="probe-hosts-executor" name="executor">' +
      probeHostsOptionsHTML(choices, executor) +
      "</select>",
    "how the probe jobs are submitted: to a scheduler, over ssh to each listed host, or on this host; the fields below follow it",
  );
}
// probeHostsShowExecutorFields shows the form's rows that the chosen
// executor takes and hides the others.
function probeHostsShowExecutorFields(form) {
  const executor = form.elements.executor.value;
  form.querySelectorAll(".probe-hosts-row[data-executors]").forEach((row) => {
    row.hidden = !row.dataset.executors.split(" ").includes(executor);
  });
}
// probeHostsFormSpec reads the form into a schedule as written.
function probeHostsFormSpec(form) {
  // A field hidden for the chosen executor is not saved.
  const shown = (key) =>
    !form.elements[key].closest(".probe-hosts-row")?.hidden;
  const text = (key) => (shown(key) ? form.elements[key].value.trim() : "");
  const lines = (key) =>
    shown(key)
      ? form.elements[key].value
          .split("\n")
          .map((line) => line.trim())
          .filter(Boolean)
      : [];
  const number = (key) => {
    const item = text(key);
    if (!item) return undefined;
    if (!/^\d+$/.test(item))
      throw new Error(key.replace(/_/g, " ") + " must be a whole number");
    return Number(item);
  };
  const spec = {
    name: text("name"),
    enabled: form.elements.enabled.checked,
    executor: text("executor"),
    hosts: lines("hosts"),
    partition: text("partition"),
    queue: text("queue"),
    exclude_hosts: lines("exclude_hosts"),
    executor_options: lines("executor_options"),
    require_gpus: number("require_gpus"),
    require_cuda: text("require_cuda"),
    require_cuda_init: form.elements.require_cuda_init.checked || undefined,
    require_free: lines("require_free"),
    require_writable: lines("require_writable"),
    require_readable: lines("require_readable"),
    paths: lines("paths"),
    interval: text("interval"),
    pending_limit: text("pending_limit"),
    concurrency: number("concurrency"),
  };
  Object.keys(spec).forEach((key) => {
    const item = spec[key];
    if (
      item === undefined ||
      item === "" ||
      (Array.isArray(item) && !item.length)
    )
      delete spec[key];
  });
  return spec;
}
// probeHostsSave writes one state directory's whole schedule list; a file
// with comments of its own is saved over them only once the user agrees. A
// save that fails says so and keeps an open form; closesForm is whether one
// that succeeds closes it.
async function probeHostsSave(listed, specs, message, closesForm) {
  const send = async (dropComments) => {
    const response = await fetch("/api/probe-hosts", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        basedir: listed.basedir.id,
        revision: listed.revision || "",
        schedules: specs,
        drop_comments: dropComments,
      }),
    });
    if (response.ok) return { data: await response.json() };
    return {
      conflict: response.status === 409,
      ownComments:
        response.status === 409 &&
        response.headers.get("X-Rotari-Probe-Hosts") === "own-comments",
      error: (await response.text()).trim() || response.statusText,
    };
  };
  // What an earlier save did is not what became of this one.
  probeHostsView.message = "";
  let answer;
  try {
    answer = await send(false);
    if (answer.ownComments) {
      if (
        !confirm(
          listed.path +
            " holds comments of its own, which saving from here drops. Save anyway?",
        )
      ) {
        probeHostsDraw();
        return;
      }
      answer = await send(true);
    }
  } catch (failure) {
    // The server may have saved it before the connection was lost.
    answer = {
      error:
        "Could not tell whether the schedules were saved: " +
        failure.message +
        ". Refresh to see them as they are.",
    };
  }
  if (!answer.data) {
    if (answer.conflict && !answer.ownComments) {
      await probeHostsLoad();
      alert(
        listed.path +
          " changed since this page read it, so nothing was saved. " +
          (probeHostsView.error
            ? "Reading it again failed: " + probeHostsView.error
            : "The page has read it again: check the schedules and try again."),
      );
      return;
    }
    probeHostsDraw();
    alert(answer.error);
    return;
  }
  probeHostsView.data = answer.data;
  if (closesForm) probeHostsView.editing = null;
  probeHostsView.message = message;
  probeHostsDraw();
  if (closesForm) probeHostsScrollBack();
}
// probeHostsPlace is where the schedule a form edits stands in the list as it
// is now, the list's end for a new one. It asks before a save goes over a
// change made since the form opened, and is -1 when the user declines.
function probeHostsPlace(specs, editing) {
  const opened = editing.schedule && probeHostsSpec(editing.schedule);
  if (!opened) return specs.length;
  const place = specs.findIndex((spec) => spec.name === opened.name);
  if (place < 0)
    return confirm(
      "Schedule " +
        opened.name +
        " is no longer in the file. Add it again as this form has it?",
    )
      ? specs.length
      : -1;
  if (
    JSON.stringify(specs[place]) !== JSON.stringify(opened) &&
    !confirm(
      "Schedule " +
        opened.name +
        " changed since this form was opened. Save the form over it?",
    )
  )
    return -1;
  return place;
}
function probeHostsBind(page) {
  const panel = page.querySelector(".probe-hosts");
  if (!panel) return;
  const listedByID = (id) =>
    probeHostsView.data?.basedirs.find((item) => item.basedir.id === id);
  const listedOf = (element) =>
    listedByID(element.closest(".probe-hosts-basedir")?.dataset.basedir);
  const indexOf = (element) => Number(element.closest("tr").dataset.index);
  panel.addEventListener("click", (event) => {
    const button = event.target.closest("button");
    if (!button) return;
    if (button.classList.contains("probe-hosts-open")) {
      probeHostsView.open = !probeHostsView.open;
      probeHostsDraw();
      return;
    }
    if (button.classList.contains("probe-hosts-add")) {
      const editable = probeHostsEditable(probeHostsView.data);
      if (!editable.length) return;
      probeHostsView.editing = {
        basedir: editable[0].basedir.id,
        schedule: null,
      };
      probeHostsView.message = "";
      probeHostsDraw();
      return;
    }
    if (button.classList.contains("probe-hosts-cancel")) {
      probeHostsView.editing = null;
      probeHostsDraw();
      probeHostsScrollBack();
      return;
    }
    const listed = listedOf(button);
    if (!listed) return;
    const specs = listed.schedules.map(probeHostsSpec);
    if (button.classList.contains("probe-hosts-edit")) {
      probeHostsView.editing = {
        basedir: listed.basedir.id,
        schedule: listed.schedules[indexOf(button)],
      };
      probeHostsView.message = "";
      probeHostsDraw();
    } else if (button.classList.contains("probe-hosts-toggle")) {
      const spec = specs[indexOf(button)];
      spec.enabled = !spec.enabled;
      probeHostsSave(
        listed,
        specs,
        "Schedule " +
          spec.name +
          " turned " +
          (spec.enabled ? "on" : "off") +
          ".",
        false,
      );
    } else if (button.classList.contains("probe-hosts-delete")) {
      const [removed] = specs.splice(indexOf(button), 1);
      if (!confirm("Delete schedule " + removed.name + "?")) return;
      const editing = probeHostsView.editing;
      probeHostsSave(
        listed,
        specs,
        "Schedule " + removed.name + " deleted.",
        editing?.basedir === listed.basedir.id &&
          editing.schedule?.name === removed.name,
      );
    }
  });
  panel.addEventListener("change", (event) => {
    if (event.target.id === "probe-hosts-executor")
      probeHostsShowExecutorFields(event.target.form);
  });
  panel.addEventListener("submit", (event) => {
    event.preventDefault();
    const form = event.target;
    const editing = probeHostsView.editing;
    if (!editing) return;
    const listed = listedByID(
      editing.schedule ? editing.basedir : form.elements.basedir.value,
    );
    if (!listed || listed.problem) {
      alert(listed?.problem || "The state directory is no longer listed.");
      return;
    }
    const specs = listed.schedules.map(probeHostsSpec);
    let spec;
    try {
      spec = probeHostsFormSpec(form);
    } catch (failure) {
      alert(failure.message);
      return;
    }
    const place = probeHostsPlace(specs, editing);
    if (place < 0) return;
    specs[place] = spec;
    probeHostsSave(listed, specs, "Schedule " + spec.name + " saved.", true);
  });
}
// probeRounds are the probes sent from Probe now buttons, by state directory
// and host, kept here since a page draws its rows again as it refreshes.
const probeRounds = new Map();
// probeRoundHTML is the Probe now button for a probe_target, recorded in the
// state directory entry, with what became of its last click. A static export
// has no server to submit it.
function probeRoundHTML(entry, target) {
  if (!hostsHasServer() || !entry) return "";
  const key = entry.id + " " + target.host;
  const round = probeRounds.get(key) || {};
  round.entry = entry;
  round.target = target;
  probeRounds.set(key, round);
  return (
    '<div class="probe-round" data-key="' +
    esc(key) +
    '">' +
    probeRoundBodyHTML(round) +
    "</div>"
  );
}
// probeRoundExecutor is what a round is submitted with: the viewer's choice,
// else the executor its host's jobs ran with, "" when that is not known.
function probeRoundExecutor(round) {
  return round.executor ?? round.target.executor ?? "";
}
function probeRoundBodyHTML(round) {
  const executor = probeRoundExecutor(round);
  let html =
    '<button type="button" class="probe-round-button" title="Submit rotari probe to ' +
    esc(round.target.host) +
    ' to see its state now"' +
    (round.busy ? " disabled" : "") +
    ">" +
    (round.busy ? "Probing…" : "Probe now") +
    '</button> <select class="probe-round-executor" aria-label="Executor of the probe of ' +
    esc(round.target.host) +
    '" title="How the probe job is submitted; local probes only the host this server runs on"' +
    (round.busy ? " disabled" : "") +
    ">" +
    probeHostsOptionsHTML(
      executor
        ? probeHostsExecutors
        : [["", "choose executor"], ...probeHostsExecutors],
      executor,
    ) +
    "</select>";
  const notChecked = round.target.not_checked || [];
  if (notChecked.length)
    html +=
      '<div class="meta">not checked: ' + esc(notChecked.join(", ")) + "</div>";
  if (round.runID)
    html +=
      ' <span class="meta" role="status">submitted <a class="link" href="' +
      esc(
        basedirURL(
          round.entry.id,
          "/project/probe-hosts/run/" + encodeURIComponent(round.runID),
        ),
      ) +
      '">' +
      esc(round.runID) +
      "</a></span>";
  if (round.error)
    html += '<div class="error" role="alert">' + esc(round.error) + "</div>";
  return html;
}
function probeRoundDraw(key) {
  document.querySelectorAll(".probe-round").forEach((item) => {
    if (item.dataset.key === key)
      item.innerHTML = probeRoundBodyHTML(probeRounds.get(key));
  });
}
async function probeRoundPost(entry, target, dryRun) {
  const {
    executor,
    host,
    require_gpus,
    require_cuda,
    require_cuda_init,
    require_free,
    require_writable,
    require_readable,
  } = target;
  const response = await fetch("/api/probe-hosts/round", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      basedir: entry.id,
      executor,
      host,
      require_gpus,
      require_cuda,
      require_cuda_init,
      require_free,
      require_writable,
      require_readable,
      dry_run: dryRun,
    }),
  });
  if (!response.ok)
    throw new Error((await response.text()).trim() || response.statusText);
  return response.json();
}
// probeRoundSend asks the server for the plan, shows it, and submits it once
// confirmed.
async function probeRoundSend(key) {
  const round = probeRounds.get(key);
  if (!round || round.busy) return;
  // A page refreshed meanwhile may give the button another target: what is
  // submitted is what was planned and confirmed.
  const { entry } = round;
  const target = { ...round.target, executor: probeRoundExecutor(round) };
  round.busy = true;
  round.error = "";
  probeRoundDraw(key);
  try {
    const plan = await probeRoundPost(entry, target, true);
    const checks = [
      ...(plan.checks.require_gpus
        ? [
            plan.checks.require_gpus +
              " usable GPU" +
              (plan.checks.require_gpus === "1" ? "" : "s"),
          ]
        : []),
      ...(plan.checks.require_cuda
        ? ["CUDA " + plan.checks.require_cuda + " or later"]
        : []),
      ...(plan.checks.require_cuda_init ? ["CUDA starts"] : []),
      ...(plan.checks.require_free || []).map((free) => {
        const split = free.lastIndexOf("=");
        return (
          free.slice(0, split) + " with " + free.slice(split + 1) + " free"
        );
      }),
      ...(plan.checks.require_writable || []).map((dir) => dir + " writable"),
      ...(plan.checks.require_readable || []).map((path) => path + " readable"),
    ];
    const job = plan.jobs[0];
    if (
      confirm(
        "Probe " +
          job.host +
          " now?\n\nThis submits one " +
          plan.executor +
          " job there" +
          (checks.length ? ", checking: " + checks.join("; ") : "") +
          ((target.not_checked || []).length
            ? ".\nNot checked, though jobs failed for it: " +
              target.not_checked.join(", ")
            : "") +
          "." +
          ((job.executor_options || []).length
            ? "\nOptions: " + job.executor_options.join(" ")
            : "") +
          "\nRecorded in project " +
          plan.project +
          " of " +
          plan.basedir +
          (plan.pending_limit
            ? ".\nIt is removed if not started within " + plan.pending_limit
            : "") +
          ".",
      )
    )
      round.runID = (await probeRoundPost(entry, target, false)).run_id;
  } catch (failure) {
    round.error = failure.message;
  }
  round.busy = false;
  probeRoundDraw(key);
}
document.addEventListener("click", (event) => {
  const button = event.target.closest?.(".probe-round-button");
  if (button) probeRoundSend(button.closest(".probe-round").dataset.key);
});
document.addEventListener("change", (event) => {
  const select = event.target.closest?.(".probe-round-executor");
  if (!select) return;
  const key = select.closest(".probe-round").dataset.key;
  probeRounds.get(key).executor = select.value;
  probeRoundDraw(key);
});
