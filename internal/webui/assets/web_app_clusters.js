// Clusters, the kind of task the Scheduled page (web_app_scheduled.js) lists
// below node probes: the hosts of clusters.toml on which rotari web runs
// rotari continue --all over ssh, read and saved through /api/clusters
// (WEB-100).
const clustersView = {
  data: null,
  error: "",
  // editing is the form open: the name of the cluster edited, "" for a new
  // one, and the cluster as it was read.
  editing: null,
  message: "",
};
const clustersSpecKeys = [
  "name",
  "enabled",
  "host",
  "rotari",
  "masterdir",
  "interval",
];
function clustersSpec(cluster) {
  const spec = {};
  clustersSpecKeys.forEach((key) => {
    if (cluster[key] !== undefined) spec[key] = cluster[key];
  });
  return spec;
}
// clustersLeft are the runs of a cluster's last check that need a person.
function clustersLeft(cluster) {
  return (cluster.report?.runs || []).filter(
    (run) => run.status === "refused" || run.status === "failed",
  );
}
// clustersFailing counts the clusters that are on and need a look.
function clustersFailing(data) {
  if (!data.enabled) return 0;
  return (
    (data.problem || data.scheduler_problem ? 1 : 0) +
    data.clusters.filter(
      (cluster) =>
        cluster.enabled &&
        (cluster.error ||
          clustersLeft(cluster).length ||
          cluster.report?.problems?.length),
    ).length
  );
}
async function clustersFetch() {
  const response = await fetch("/api/clusters");
  if (!response.ok)
    throw new Error((await response.text()).trim() || response.statusText);
  return response.json();
}
async function clustersLoad() {
  if (!document.querySelector(".scheduled-page .clusters")) return;
  try {
    clustersView.data = await clustersFetch();
    clustersView.error = "";
  } catch (failure) {
    clustersView.error = failure.message;
  }
  clustersDraw();
}
function clustersDraw() {
  const panel = document.querySelector(".scheduled-page .clusters");
  // An open form keeps what is typed in it: it is drawn once.
  if (!panel || panel.querySelector("form")) return;
  const data = clustersView.data;
  const notice = (text) => '<div class="usage-notice">' + esc(text) + "</div>";
  let html = scheduledAboutHTML("Interrupted runs on clusters", [
    "<b>Keeps a run going when the cluster ends rotari.</b> While a run is active, a rotari process stays on the host where you started it and submits the next jobs as others finish. Some clusters end such long-lived processes on their login nodes. Jobs already submitted keep running, but the rest of the run waits until someone logs in and runs <code>rotari continue</code>.",
    "Add the cluster here and this server does that for you: at an interval it logs in with ssh, runs <code>rotari continue --all</code>, and logs out. The run keeps its ID, and jobs that finished are not run again. Runs you cancelled are not continued, and a run that cannot be continued safely is left alone, with the reason shown.",
    "You do not need this on a cluster that leaves the process running. It does not cover this machine: continue a run interrupted here from the run's own page.",
  ]);
  if (clustersView.error)
    html += '<div class="empty error">' + esc(clustersView.error) + "</div>";
  if (data) {
    scheduledMark("clusters", clustersFailing(data));
    if (data.problem) html += notice(data.problem);
    if (data.scheduler_problem && data.scheduler_problem !== data.problem)
      html += notice(data.scheduler_problem);
    if (clustersView.message)
      html +=
        '<div class="probe-hosts-message" role="status">' +
        esc(clustersView.message) +
        "</div>";
    html += clustersTableHTML(data);
    if (clustersView.editing)
      html += clustersFormHTML(clustersView.editing.cluster);
    else if (data.can_edit && !data.problem)
      html += '<button type="button" class="clusters-add">Add cluster</button>';
  }
  panel.innerHTML = html;
}
// clustersStateHTML is what a cluster's checks found: what failed first,
// then the runs left alone, then those continued.
function clustersStateHTML(cluster) {
  const lines = [];
  if (cluster.error)
    lines.push(
      esc(
        "failed " +
          formatDateTime(cluster.last_tried_at) +
          ": " +
          cluster.error +
          "; tried again 10 minutes later",
      ),
    );
  (cluster.report?.problems || []).forEach((problem) =>
    lines.push(esc("could not look at " + problem)),
  );
  clustersLeft(cluster).forEach((run) =>
    lines.push(
      esc(
        (run.status === "failed" ? "could not continue " : "left alone ") +
          run.project +
          " " +
          run.run_id +
          ": " +
          run.reason,
      ) +
        (run.supervisor_host
          ? " " +
            esc(
              "Add " +
                run.supervisor_host +
                " as another cluster to have it checked there.",
            )
          : run.command
            ? ' <code class="clusters-command">' + esc(run.command) + "</code>"
            : ""),
    ),
  );
  (cluster.continued || [])
    .slice(0, 3)
    .forEach((run) =>
      lines.push(
        esc(
          "continued " +
            run.project +
            " " +
            run.run_id +
            " " +
            formatDateTime(run.at),
        ),
      ),
    );
  if (!lines.length)
    return cluster.report ? "no interrupted runs" : "not checked yet";
  return lines.map((line) => "<div>" + line + "</div>").join("");
}
function clustersTableHTML(data) {
  if (!data.clusters.length) return '<p class="meta">No clusters yet.</p>';
  const rows = data.clusters.map((cluster, index) => {
    const state = cluster.enabled ? "On" : "Off";
    return (
      '<tr data-index="' +
      index +
      '"' +
      (cluster.enabled ? "" : ' class="probe-hosts-disabled"') +
      "><td>" +
      (data.can_edit
        ? '<button type="button" role="switch" class="probe-hosts-toggle" aria-checked="' +
          cluster.enabled +
          '" aria-label="' +
          esc(cluster.name) +
          '" title="Turn ' +
          (cluster.enabled ? "off" : "on") +
          '">' +
          state +
          "</button>"
        : state) +
      '</td><td><div class="scheduled-task">' +
      esc(cluster.name) +
      '</div><div class="meta">ssh ' +
      esc(cluster.host) +
      "</div></td><td>" +
      esc(cluster.interval) +
      "</td><td>" +
      (cluster.last_round_at ? hostsTime(cluster.last_round_at) : "-") +
      "</td><td>" +
      (cluster.enabled ? hostsTime(cluster.next_round_at) : "-") +
      "</td><td>" +
      clustersStateHTML(cluster) +
      "</td>" +
      (data.can_edit
        ? '<td class="probe-hosts-actions"><button type="button" class="clusters-edit">Edit</button> <button type="button" class="clusters-delete">Delete</button></td>'
        : "") +
      "</tr>"
    );
  });
  return (
    '<div class="table-wrap"><table class="scheduled-tasks"><thead><tr><th>On</th><th>Cluster</th><th>Every</th><th>Last check</th><th>Next check</th><th>State</th>' +
    (data.can_edit ? "<th></th>" : "") +
    "</tr></thead><tbody>" +
    rows.join("") +
    "</tbody></table></div>"
  );
}
function clustersFormHTML(cluster) {
  const field = (key, label, hint, size = "wide") =>
    '<div class="probe-hosts-row"><label class="probe-hosts-label" for="clusters-' +
    key +
    '">' +
    label +
    '</label><div class="probe-hosts-control"><input class="probe-hosts-' +
    size +
    '" id="clusters-' +
    key +
    '" name="' +
    key +
    '" value="' +
    esc(cluster?.[key] || "") +
    '"><div class="meta probe-hosts-hint">' +
    hint +
    "</div></div></div>";
  return (
    '<form class="probe-hosts-form clusters-form">' +
    '<p class="meta probe-hosts-form-intro">rotari must be installed on the cluster. Start runs there with <code>--save-env</code>, or set <code>save-env = true</code> in the config there: without it, a run whose environment differs from what ssh gives is left alone. Do not use this where the site forbids long-lived processes.</p>' +
    field("name", "Name", "any name you choose, e.g. gpu-cluster", "short") +
    field(
      "host",
      "Host",
      "what you type after ssh, e.g. login1 or me@login1; it must log in without a prompt. If the name leads to several login nodes, give one of them: a supervisor can be judged only on its own host",
    ) +
    field(
      "rotari",
      "rotari command",
      "where rotari is there, e.g. ~/.local/bin/rotari; default rotari, as ssh finds it",
    ) +
    field(
      "masterdir",
      "Master directory",
      "ROTARI_MASTERDIR there, only if your runs use one",
    ) +
    field(
      "interval",
      "Check every",
      "e.g. 5m or 1h; default 5m, at least 1m",
      "short",
    ) +
    '<div class="probe-hosts-form-buttons"><button type="submit">Save</button> <button type="button" class="clusters-cancel">Cancel</button></div></form>'
  );
}
function clustersCloseForm() {
  clustersView.editing = null;
  document.querySelector(".scheduled-page .clusters form")?.remove();
}
// clustersSave writes the whole list; a file with comments of its own is
// saved over them only once the user agrees. A save that fails says so and
// keeps an open form.
async function clustersSave(specs, message, closesForm) {
  const data = clustersView.data;
  const send = async (dropComments) => {
    const response = await fetch("/api/clusters", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        revision: data.revision || "",
        clusters: specs,
        drop_comments: dropComments,
      }),
    });
    if (response.ok) return { data: await response.json() };
    return {
      ownComments: response.headers.get("X-Rotari-Clusters") === "own-comments",
      error: (await response.text()).trim() || response.statusText,
    };
  };
  let answer;
  try {
    answer = await send(false);
    if (answer.ownComments) {
      if (
        !confirm(
          data.path +
            " holds comments of its own, which saving from here drops. Save anyway?",
        )
      )
        return;
      answer = await send(true);
    }
  } catch (failure) {
    // The server may have saved it before the connection was lost.
    answer = {
      error:
        "Could not tell whether the clusters were saved: " +
        failure.message +
        ". Refresh to see them as they are.",
    };
  }
  if (!answer.data) {
    alert(answer.error);
    return;
  }
  clustersView.data = answer.data;
  clustersView.message = message;
  if (closesForm) clustersCloseForm();
  clustersDraw();
  // A cluster that is due is checked at once; show what came of it.
  setTimeout(clustersLoad, 5000);
}
function clustersBind(page) {
  const panel = page.querySelector(".clusters");
  panel.addEventListener("click", (event) => {
    const button = event.target.closest("button");
    if (!button || !clustersView.data) return;
    const has = (name) => button.classList.contains(name);
    if (has("clusters-cancel")) {
      clustersCloseForm();
      clustersDraw();
      return;
    }
    const clusters = clustersView.data.clusters;
    const index = Number(button.closest("tr")?.dataset.index);
    if (has("clusters-add") || has("clusters-edit")) {
      clustersCloseForm();
      clustersView.editing = {
        cluster: has("clusters-edit") ? clusters[index] : null,
      };
      clustersView.message = "";
      clustersDraw();
      return;
    }
    const specs = clusters.map(clustersSpec);
    if (has("probe-hosts-toggle")) {
      specs[index].enabled = !specs[index].enabled;
      clustersSave(
        specs,
        "Cluster " +
          specs[index].name +
          " turned " +
          (specs[index].enabled ? "on" : "off") +
          ".",
        false,
      );
    } else if (has("clusters-delete")) {
      const [removed] = specs.splice(index, 1);
      if (!confirm("Delete cluster " + removed.name + " from this list?"))
        return;
      clustersSave(
        specs,
        "Cluster " + removed.name + " deleted.",
        clustersView.editing?.cluster?.name === removed.name,
      );
    }
  });
  panel.addEventListener("submit", (event) => {
    event.preventDefault();
    const form = event.target;
    const edited = clustersView.editing?.cluster;
    const spec = edited ? { enabled: edited.enabled } : {};
    ["name", "host", "rotari", "masterdir", "interval"].forEach((key) => {
      const text = form.elements[key].value.trim();
      if (text) spec[key] = text;
    });
    const specs = clustersView.data.clusters.map(clustersSpec);
    const place = edited
      ? specs.findIndex((item) => item.name === edited.name)
      : -1;
    if (place < 0) specs.push(spec);
    else specs[place] = spec;
    clustersSave(specs, "Cluster " + (spec.name || "") + " saved.", true);
  });
}
