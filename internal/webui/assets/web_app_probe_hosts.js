// Scheduled probes on the Host report page: each registered state
// directory's probe-hosts.toml, read and saved through /api/probe-hosts
// (WEB-96). rotari web --allow-probe-hosts submits their rounds; without it
// the schedules are kept and can be edited, but none runs. A save names the
// revision the page read, so a file changed since is not overwritten, and
// asks before dropping comments the file holds of its own.
const probeHostsView = {
  data: null,
  error: "",
  // editing is the form open: the state directory's ID and the index of
  // the schedule edited, -1 for a new one.
  editing: null,
  message: "",
};
// probeHostsSpecKeys are what a schedule is written as; the rest of a
// listed schedule is what the scheduler records of it.
const probeHostsSpecKeys = [
  "name",
  "enabled",
  "executor",
  "hosts",
  "partition",
  "executor_options",
  "require_gpus",
  "require_cuda",
  "require_free",
  "require_writable",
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
  if (schedule.partition) return "partition " + schedule.partition;
  return (schedule.hosts || []).join(", ");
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
function probeHostsDraw() {
  const page = document.querySelector(".hosts-page");
  const panel = page?.querySelector(".probe-hosts");
  if (!panel) return;
  const data = probeHostsView.data;
  let html = "<h2>Scheduled probes</h2>";
  html +=
    '<p class="meta">Rounds of <code>rotari probe-hosts</code> submitted on a schedule into each state directory\'s <code>probe-hosts</code> project; their results show above as probe facts.</p>';
  if (probeHostsView.error)
    html += '<div class="empty error">' + esc(probeHostsView.error) + "</div>";
  if (!data) {
    panel.innerHTML = html;
    return;
  }
  if (!data.enabled)
    html +=
      '<div class="usage-notice probe-hosts-off">This server does not submit scheduled probes: start <code>rotari web --allow-probe-hosts</code> to run them. The schedules below are kept as written.</div>';
  if (probeHostsView.message)
    html +=
      '<div class="probe-hosts-message" role="status">' +
      esc(probeHostsView.message) +
      "</div>";
  const choices = hostsChoices();
  data.basedirs
    .filter(
      (listed) => !choices.basedir || listed.basedir.id === choices.basedir,
    )
    .forEach((listed) => (html += probeHostsBaseDirHTML(data, listed)));
  panel.innerHTML = html;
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
  } else if (!listed.problem) {
    html +=
      '<p class="meta">No schedules' +
      (listed.exists ? "" : " (no " + esc(listed.path) + ")") +
      ".</p>";
  }
  const editing = probeHostsView.editing;
  if (data.can_edit && !listed.problem) {
    if (editing && editing.basedir === id)
      html += probeHostsFormHTML(listed.schedules[editing.index] || null);
    else
      html +=
        '<button type="button" class="probe-hosts-add">Add schedule</button>';
  }
  return html + "</div>";
}
// probeHostsFormHTML is the form for schedule, or for a new one; an empty
// field takes its default.
function probeHostsFormHTML(schedule) {
  const value = (key) => {
    const item = schedule?.[key];
    if (item === undefined || item === null) return "";
    return Array.isArray(item) ? item.join("\n") : String(item);
  };
  const field = (key, label, hint, area = false) =>
    "<label>" +
    esc(label) +
    (area
      ? ' <textarea rows="2" name="' +
        key +
        '">' +
        esc(value(key)) +
        "</textarea>"
      : ' <input name="' + key + '" value="' + esc(value(key)) + '">') +
    (hint ? ' <span class="meta">' + esc(hint) + "</span>" : "") +
    "</label>";
  return (
    '<form class="probe-hosts-form">' +
    field("name", "Name", "letters, digits, '.', '_', '-'") +
    '<label><input type="checkbox" name="enabled"' +
    (schedule && !schedule.enabled ? "" : " checked") +
    "> On</label>" +
    field("partition", "Partition", "every usable node of it, or") +
    field("hosts", "Hosts", "one per line", true) +
    field(
      "executor_options",
      "Executor options",
      "one per line, e.g. --account=lab",
      true,
    ) +
    field("interval", "Every", "default 6h, at least 10m") +
    field("pending_limit", "Pending limit", "default 10m") +
    field("concurrency", "Concurrency", "probe jobs at a time, default 2") +
    field("require_gpus", "Require GPUs", "") +
    field("require_cuda", "Require CUDA", "") +
    field("require_free", "Require free", "PATH=SIZE, one per line", true) +
    field("require_writable", "Require writable", "one per line", true) +
    field("paths", "Paths", "one per line", true) +
    '<div class="probe-hosts-form-buttons"><button type="submit">Save</button> <button type="button" class="probe-hosts-cancel">Cancel</button></div>' +
    "</form>"
  );
}
// probeHostsFormSpec reads the form into a schedule as written, keeping
// the executor of the schedule edited.
function probeHostsFormSpec(form, previous) {
  const text = (key) => form.elements[key].value.trim();
  const lines = (key) =>
    form.elements[key].value
      .split("\n")
      .map((line) => line.trim())
      .filter(Boolean);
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
    executor: previous?.executor || "",
    hosts: lines("hosts"),
    partition: text("partition"),
    executor_options: lines("executor_options"),
    require_gpus: number("require_gpus"),
    require_cuda: text("require_cuda"),
    require_free: lines("require_free"),
    require_writable: lines("require_writable"),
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
// with comments of its own is saved over them only once the user agrees.
async function probeHostsSave(listed, specs, message) {
  const send = (dropComments) =>
    fetch("/api/probe-hosts", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        basedir: listed.basedir.id,
        revision: listed.revision || "",
        schedules: specs,
        drop_comments: dropComments,
      }),
    });
  let response = await send(false);
  if (
    response.status === 409 &&
    response.headers.get("X-Rotari-Probe-Hosts") === "own-comments"
  ) {
    if (
      !confirm(
        listed.path +
          " holds comments of its own, which saving from here drops. Save anyway?",
      )
    )
      return false;
    response = await send(true);
  }
  if (!response.ok) {
    alert((await response.text()).trim() || response.statusText);
    return false;
  }
  probeHostsView.data = await response.json();
  probeHostsView.editing = null;
  probeHostsView.message = message;
  probeHostsDraw();
  return true;
}
function probeHostsBind(page) {
  const panel = page.querySelector(".probe-hosts");
  if (!panel) return;
  const listedOf = (element) => {
    const id = element.closest(".probe-hosts-basedir")?.dataset.basedir;
    return probeHostsView.data?.basedirs.find((item) => item.basedir.id === id);
  };
  const indexOf = (element) => Number(element.closest("tr").dataset.index);
  panel.addEventListener("click", (event) => {
    const button = event.target.closest("button");
    if (!button) return;
    const listed = listedOf(button);
    if (!listed) return;
    const specs = listed.schedules.map(probeHostsSpec);
    if (button.classList.contains("probe-hosts-add")) {
      probeHostsView.editing = { basedir: listed.basedir.id, index: -1 };
      probeHostsView.message = "";
      probeHostsDraw();
    } else if (button.classList.contains("probe-hosts-edit")) {
      probeHostsView.editing = {
        basedir: listed.basedir.id,
        index: indexOf(button),
      };
      probeHostsView.message = "";
      probeHostsDraw();
    } else if (button.classList.contains("probe-hosts-cancel")) {
      probeHostsView.editing = null;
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
      );
    } else if (button.classList.contains("probe-hosts-delete")) {
      const [removed] = specs.splice(indexOf(button), 1);
      if (!confirm("Delete schedule " + removed.name + "?")) return;
      probeHostsSave(listed, specs, "Schedule " + removed.name + " deleted.");
    }
  });
  panel.addEventListener("submit", (event) => {
    event.preventDefault();
    const form = event.target;
    const listed = listedOf(form);
    const editing = probeHostsView.editing;
    if (!listed || !editing) return;
    const specs = listed.schedules.map(probeHostsSpec);
    let spec;
    try {
      spec = probeHostsFormSpec(form, specs[editing.index]);
    } catch (failure) {
      alert(failure.message);
      return;
    }
    if (editing.index >= 0) specs[editing.index] = spec;
    else specs.push(spec);
    probeHostsSave(listed, specs, "Schedule " + spec.name + " saved.");
  });
}
