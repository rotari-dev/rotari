const selectedRunJobsByRun = {};
let runJobControlBusy = false;
function selectedRunKey() {
  const parts = pageParts();
  return parts[0] === "project" && parts[2] === "run"
    ? decodeURIComponent(parts[1]) + "/" + decodeURIComponent(parts[3])
    : "";
}
function selectedRunJobIDs() {
  return [...document.querySelectorAll(".job-selection:checked")].map(
    (input) => input.closest("tr").dataset.jobId,
  );
}
function selectedRunJobs() {
  const selected = new Set(selectedRunJobIDs());
  return runJobItems().filter((item) => selected.has(item.job.id));
}
// runJobItems are the jobs of the run the page shows, with their displayed
// status, run, and project.
// jobControlStatus is a job's status as the run page's job controls read
// it: the server marks each unfinished state it read from the job's records
// " (recorded)", which tells no two controls apart. "waiting" is a job
// submitted to its executor and queued there.
function jobControlStatus(job, run) {
  return jobDisplayStatus(job, run).replace(" (recorded)", "");
}
function runJobItems() {
  const parts = pageParts();
  if (parts[0] !== "project" || parts[2] !== "run") return [];
  const project = state.projects.find(
    (item) => item.project_name === decodeURIComponent(parts[1]),
  );
  const run =
    project &&
    project.runs.find((item) => item.run_id === decodeURIComponent(parts[3]));
  if (!run) return [];
  return (run.jobs || []).map((job) => ({
    job,
    status: jobControlStatus(job, run),
    run,
    project,
  }));
}
// cancellableJobStatuses are the job-control statuses Cancel selected
// stops, as rotari cancel does: jobs not started yet, waiting in their
// executor's queue, running, or suspended.
const cancellableJobStatuses = ["pending", "waiting", "running", "suspended"];
function cancellableRunJobs(selected) {
  return selected.filter((item) =>
    cancellableJobStatuses.includes(item.status),
  );
}
function updateSelectedRunControlButtons() {
  const selected = selectedRunJobs();
  const hasRunning = selected.some((item) => item.status === "running");
  const hasSuspended = selected.some((item) => item.status === "suspended");
  const cancel = document.querySelector(".cancel-selected-jobs");
  const suspendResume = document.querySelector(".suspend-resume-selected-jobs");
  if (cancel)
    cancel.disabled = runJobControlBusy || !cancellableRunJobs(selected).length;
  const resubmit = document.querySelector(".resubmit-selected-jobs");
  if (resubmit) {
    const live = selected.length > 0 && selected[0].run.running;
    resubmit.disabled = runJobControlBusy || !live;
    resubmit.title = live
      ? "Run the selected jobs again in this run, optionally with other executor options"
      : selected.length
        ? "The run has ended: rerun these jobs with rotari retry"
        : "Check the jobs to run again first.";
  }
  if (suspendResume) {
    suspendResume.disabled =
      runJobControlBusy || (!hasRunning && !hasSuspended);
    const operation = hasRunning || !hasSuspended ? "suspend" : "resume";
    suspendResume.textContent =
      operation === "suspend" ? "Suspend selected" : "Resume selected";
    suspendResume.dataset.operation = operation;
  }
}
async function controlSelectedRunJobs(operation) {
  if (runJobControlBusy) return;
  const selected = selectedRunJobs();
  const hasRunning = selected.some((item) => item.status === "running");
  if (operation === "suspend-resume")
    operation = hasRunning ? "suspend" : "resume";
  let targets;
  let endpoint;
  if (operation === "cancel") {
    targets = cancellableRunJobs(selected);
    if (!targets.length) return;
    endpoint = "/api/cancel-job";
    if (!confirm("Cancel " + targets.length + " selected jobs?")) return;
  } else if (operation === "suspend") {
    if (!hasRunning) return;
    targets = selected.filter((item) => item.status === "running");
    endpoint = "/api/suspend-job";
  } else if (operation === "resume") {
    if (hasRunning) return;
    targets = selected.filter((item) => item.status === "suspended");
    endpoint = "/api/resume-job";
  } else {
    return;
  }
  if (!targets.length) return;
  runJobControlBusy = true;
  updateSelectedRunControlButtons();
  const { project, run } = targets[0];
  try {
    const response = await fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        project_name: project.project_name,
        run_id: run.run_id,
        job_ids: targets.map((item) => item.job.id),
      }),
    });
    const text = await response.text();
    if (!response.ok) alert(text);
    await refresh();
  } finally {
    runJobControlBusy = false;
    updateSelectedRunControlButtons();
  }
}
// resubmitPreview says what a resubmit request is expected to do with a
// selected job, from the status the page shows. The server decides; its
// answer replaces this preview once the request is sent.
function resubmitPreview(item, stopFirst, hasOptions) {
  const status = item.status;
  if (status.startsWith("success"))
    return { resubmit: false, reason: "it succeeded" };
  if (status === "blocked")
    return {
      resubmit: false,
      reason: "it is blocked by a failed dependency; resubmit that job instead",
    };
  // A job rotari has not submitted yet takes the options in place.
  if (status === "pending" && hasOptions)
    return { resubmit: true, reason: resubmitUpdatedReason };
  // An unfinished job is skipped unless it is stopped first.
  if (
    ["running", "pending", "waiting", "suspended"].includes(status) &&
    !stopFirst
  )
    return {
      resubmit: false,
      reason:
        "it is " +
        (status === "waiting"
          ? "waiting in its executor\u2019s queue"
          : status) +
        "; check \u201cStop running jobs first\u201d",
    };
  return {
    resubmit: true,
    reason: ["running", "waiting", "suspended"].includes(status)
      ? "stopped, then resubmitted"
      : "",
  };
}
const resubmitUpdatedReason =
  "not submitted yet; its next attempt takes the new options";
// resubmitDialog is the open resubmit dialog's state: the selected jobs
// and the run they belong to.
let resubmitDialog = null;
function resubmitSelectedRunJobs() {
  openResubmitDialog(selectedRunJobs());
}
// resubmitRunJob opens the dialog for one job from its row's button.
function resubmitRunJob(jobID) {
  openResubmitDialog(runJobItems().filter((item) => item.job.id === jobID));
}
function openResubmitDialog(selected) {
  if (runJobControlBusy || !selected.length) return;
  closeResubmitDialog();
  const dialog = document.createElement("dialog");
  dialog.id = "resubmit-dialog";
  dialog.className = "resubmit-dialog";
  dialog.innerHTML =
    '<form method="dialog">' +
    "<strong>Resubmit jobs</strong>" +
    '<p class="resubmit-note">Run these jobs again in this run. A job not submitted yet takes the executor options without stopping. A stopped or resubmitted attempt does not use up a retry. The queue stays unchanged. To keep these options later, use <code>retry --use-resubmit-options</code> from this saved run.</p>' +
    '<div class="resubmit-preview"></div>' +
    '<label class="resubmit-options">Executor options <span class="resubmit-hint">(one per line, added to the job\u2019s own; empty keeps them)</span>' +
    '<textarea rows="3" spellcheck="false" placeholder="--exclude=node12"></textarea></label>' +
    '<label class="resubmit-stop"><input type="checkbox" data-change-action="updateResubmitPreview"> Stop running jobs first</label>' +
    '<div class="resubmit-error" role="alert"></div>' +
    '<div class="toolbar">' +
    '<button type="button" class="resubmit-dry-run" data-action="previewResubmit">Preview</button>' +
    '<button type="button" class="resubmit-confirm" data-action="confirmResubmit">Resubmit</button>' +
    '<button type="button" data-action="closeResubmitDialog">Cancel</button>' +
    "</div></form>";
  document.body.append(dialog);
  // Escape closes the dialog without a click on Cancel.
  dialog.addEventListener("close", () => {
    if (resubmitDialog?.dialog === dialog) closeResubmitDialog();
  });
  resubmitDialog = { dialog, selected };
  dialog
    .querySelector(".resubmit-options textarea")
    .addEventListener("input", updateResubmitPreview);
  updateResubmitPreview();
  dialog.showModal();
}
function closeResubmitDialog() {
  if (!resubmitDialog) return;
  const { dialog } = resubmitDialog;
  resubmitDialog = null;
  if (dialog.open) dialog.close();
  dialog.remove();
}
function resubmitStopFirst() {
  return resubmitDialog.dialog.querySelector(".resubmit-stop input").checked;
}
function resubmitOptions() {
  return resubmitDialog.dialog
    .querySelector(".resubmit-options textarea")
    .value.split("\n")
    .map((line) => line.trim())
    .filter((line) => line);
}
function renderResubmitTargets(rows) {
  const list = (resubmit) =>
    rows
      .filter((row) => row.resubmit === resubmit)
      .map(
        (row) =>
          "<li><code>" +
          esc(row.id) +
          "</code>" +
          (row.reason ? " \u2014 " + esc(row.reason) : "") +
          (row.details ? "<br><code>" + esc(row.details) + "</code>" : "") +
          "</li>",
      )
      .join("");
  const will = list(true);
  const skip = list(false);
  resubmitDialog.dialog.querySelector(".resubmit-preview").innerHTML =
    (will ? "<p>Will resubmit:</p><ul>" + will + "</ul>" : "") +
    (skip ? "<p>Skipped:</p><ul>" + skip + "</ul>" : "");
}
function updateResubmitPreview() {
  if (!resubmitDialog) return;
  resubmitDialog.dialog.querySelector(".resubmit-error").textContent = "";
  const stopFirst = resubmitStopFirst();
  const hasOptions = resubmitOptions().length > 0;
  const rows = resubmitDialog.selected.map((item) => ({
    id: item.job.id,
    ...resubmitPreview(item, stopFirst, hasOptions),
  }));
  renderResubmitTargets(rows);
  const confirmButton =
    resubmitDialog.dialog.querySelector(".resubmit-confirm");
  confirmButton.textContent = stopFirst ? "Stop and resubmit" : "Resubmit";
  confirmButton.disabled = !rows.some((row) => row.resubmit);
}
// resubmitTargetRows turns the server's answer into the dialog's rows. Its
// reasons name the CLI flag; the dialog names its own checkbox.
function resubmitTargetRows(targets) {
  return (targets || []).map((target) => ({
    id: target.job_id,
    resubmit: target.action !== "skipped",
    details: target.executor
      ? [
          target.executor,
          ...(target.executor_options || []),
          "\u2014",
          ...(target.command || []),
        ].join(" ")
      : "",
    reason:
      target.action === "skipped"
        ? (target.reason || "").replace(
            /add --cancel/,
            "check \u201cStop running jobs first\u201d",
          )
        : target.action === "resubmitted"
          ? ""
          : target.action === "updated"
            ? resubmitUpdatedReason
            : target.action,
  }));
}
async function confirmResubmit(dryRun = false) {
  if (!resubmitDialog || runJobControlBusy) return;
  const { dialog, selected } = resubmitDialog;
  const { project, run } = selected[0];
  const options = resubmitOptions();
  const error = dialog.querySelector(".resubmit-error");
  let canApply = !dryRun;
  error.textContent = "";
  runJobControlBusy = true;
  updateSelectedRunControlButtons();
  dialog
    .querySelectorAll("button, input, textarea")
    .forEach((button) => (button.disabled = true));
  try {
    const url = dryRun ? "/api/resubmit-preview" : "/api/resubmit";
    const response = await fetch(url, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        project_name: project.project_name,
        run_id: run.run_id,
        job_ids: selected.map((item) => item.job.id),
        cancel: resubmitStopFirst(),
        executor_options: options,
      }),
    });
    const text = await response.text();
    if (resubmitDialog?.dialog !== dialog) return;
    let body = {};
    try {
      body = JSON.parse(text);
    } catch {
      body = { error: text };
    }
    if (!response.ok || !Array.isArray(body.targets)) {
      if (Array.isArray(body.targets))
        renderResubmitTargets(resubmitTargetRows(body.targets));
      error.textContent = body.error || text || "Missing resubmit targets.";
      return;
    }
    if (dryRun) {
      const rows = resubmitTargetRows(body.targets);
      renderResubmitTargets(rows);
      canApply = rows.some((row) => row.resubmit);
      return;
    }
    if ((body.targets || []).some((target) => target.action === "skipped")) {
      renderResubmitTargets(resubmitTargetRows(body.targets));
      dialog.querySelector(".resubmit-confirm").hidden = true;
      dialog.querySelector(".resubmit-dry-run").hidden = true;
      error.textContent = "Sent. The skipped jobs were left as they were.";
      await refresh();
      return;
    }
    closeResubmitDialog();
    await refresh();
  } finally {
    runJobControlBusy = false;
    updateSelectedRunControlButtons();
    if (resubmitDialog?.dialog === dialog) {
      dialog
        .querySelectorAll("button, input, textarea")
        .forEach((button) => (button.disabled = false));
      dialog.querySelector(".resubmit-confirm").disabled = !canApply;
    }
  }
}
function restoreSelectedRunJobs() {
  const selected = selectedRunJobsByRun[selectedRunKey()];
  if (!selected) return;
  document.querySelectorAll(".job-selection").forEach((input) => {
    input.checked = selected.has(input.closest("tr").dataset.jobId);
  });
}
function updateSelectedRunJobs() {
  const selected = selectedRunJobIDs();
  const key = selectedRunKey();
  if (key) selectedRunJobsByRun[key] = new Set(selected);
  const all = [...document.querySelectorAll(".job-selection")];
  const selectAll = document.getElementById("select-all-jobs");
  if (selectAll)
    selectAll.checked = all.length > 0 && selected.length === all.length;
  document
    .querySelectorAll(".create-selected,.append-selected")
    .forEach((button) => (button.disabled = selected.length === 0));
  document
    .querySelectorAll(".unselect-all")
    .forEach((button) => (button.disabled = selected.length === 0));
  document
    .querySelectorAll(".selection-count")
    .forEach(
      (count) =>
        (count.textContent = selected.length
          ? selected.length + " selected"
          : ""),
    );
  document
    .querySelectorAll(".run-ai")
    .forEach((button) => (button.disabled = selected.length === 0));
  updateSelectedRunControlButtons();
  const failed = document.querySelector(".select-failed");
  const failedUnfinished = document.querySelector(".select-failed-unfinished");
  if (failed || failedUnfinished) {
    const parts = pageParts();
    const project = state.projects.find(
      (item) => item.project_name === decodeURIComponent(parts[1]),
    );
    const run =
      project &&
      project.runs.find((item) => item.run_id === decodeURIComponent(parts[3]));
    const selectable = (run && run.jobs ? run.jobs : []).filter((job) => {
      const status = jobControlStatus(job, run);
      return (
        status === "failed" ||
        status === "pending" ||
        status === "running" ||
        status === "waiting" ||
        status === "suspended"
      );
    });
    if (failed)
      failed.disabled = !((run && run.jobs) || []).some(
        (job) => jobDisplayStatus(job, run) === "failed",
      );
    if (failedUnfinished) failedUnfinished.disabled = selectable.length === 0;
  }
}
function addRunJobSelection() {
  if (!document.querySelector(".job-selection")) return;
  restoreSelectedRunJobs();
  document
    .querySelectorAll(".job-selection")
    .forEach((input) => (input.onchange = updateSelectedRunJobs));
  updateSelectedRunJobs();
}
async function copySelectedJobs(queue, run, append) {
  const jobIDs = selectedRunJobIDs();
  if (!jobIDs.length) return;
  const q = state.projects.find((item) => item.project_name === queue);
  const existing = ((q && q.queue.commands) || []).length;
  if (
    !append &&
    existing &&
    !confirm("This will replace " + existing + " queued jobs. Continue?")
  )
    return;
  const response = await fetch("/api/copy", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      project_name: queue,
      run_id: run,
      job_ids: jobIDs,
      selection: "job-id",
      append: append,
      overwrite: !append && existing > 0,
    }),
  });
  const text = await response.text();
  if (!response.ok) {
    alert(text);
    return;
  }
  alert(JSON.parse(text).message);
  window.location.href = appURL("/project/" + encodeURIComponent(queue));
}
function selectJobsByStatus(statuses) {
  const parts = pageParts();
  const project = state.projects.find(
    (item) => item.project_name === decodeURIComponent(parts[1]),
  );
  const run =
    project &&
    project.runs.find((item) => item.run_id === decodeURIComponent(parts[3]));
  if (!run) return;
  (run.jobs || []).forEach((job) => {
    const row = [...document.querySelectorAll("tr[data-job-id]")].find(
      (item) => item.dataset.jobId === job.id,
    );
    const status = jobControlStatus(job, run);
    if (row)
      row.querySelector(".job-selection").checked = statuses.includes(status);
  });
  updateSelectedRunJobs();
}
// selectRunJobIDs checks exactly the rows of ids, as a failure cause's
// Select button asks, and brings the jobs table into view.
/** @param {string[]} ids */
function selectRunJobIDs(ids) {
  document.querySelectorAll("tr[data-job-id]").forEach((row) => {
    const input = row.querySelector(".job-selection");
    if (input) input.checked = ids.includes(row.dataset.jobId);
  });
  updateSelectedRunJobs();
  const bar = document.querySelector(".run-jobs-bar");
  if (bar && bar.scrollIntoView)
    bar.scrollIntoView({ behavior: "smooth", block: "start" });
}
function selectAllRunJobs() {
  document
    .querySelectorAll(".job-selection")
    .forEach((input) => (input.checked = true));
  updateSelectedRunJobs();
}
function selectFailedJobs() {
  selectJobsByStatus(["failed"]);
}
function selectFailedUnfinishedJobs() {
  selectJobsByStatus(["failed", "pending", "running", "waiting", "suspended"]);
}
function clearSelectedJobs() {
  document
    .querySelectorAll(".job-selection,#select-all-jobs")
    .forEach((input) => (input.checked = false));
  updateSelectedRunJobs();
}
async function cancelRun(queue, run) {
  if (!confirm("Cancel this run and all running jobs?")) return;
  const response = await fetch("/api/cancel-run", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ project_name: queue, run_id: run }),
  });
  const text = await response.text();
  if (!response.ok) {
    alert(text);
    return;
  }
  const result = JSON.parse(text);
  if ((result.warnings || []).length) alert(result.warnings.join("\n"));
  await refresh();
}
// queuedStatusText mirrors model.QueuedStatusText: a status the job was
// marked with replaces its source status.
function queuedStatusText(recorded, marked) {
  if (!marked || marked === recorded) return recorded || "-";
  if (marked === "success") return "success (accepted)";
  return marked + " (marked)";
}
async function copyCommandGuide(guide, button) {
  try {
    await copyText(guide.dataset.copyText || "");
    clearTimeout(button.copyResetTimer);
    guide.classList.add("copied");
    button.classList.add("copied");
    button.title = "Copied!";
    button.setAttribute("aria-label", "Copied!");
    button.innerHTML =
      '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 4 4L19 6"></path></svg>';
    button.copyResetTimer = setTimeout(() => {
      guide.classList.remove("copied");
      button.classList.remove("copied");
      button.title = "Copy command";
      button.setAttribute("aria-label", "Copy command");
      button.innerHTML = button.dataset.icon;
    }, 1200);
  } catch (error) {
    alert(error.message);
  }
}
async function deleteRun(queue, run) {
  if (!confirm("Delete run history " + run + "?")) return;
  const response = await fetch("/api/clear-run", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ project_name: queue, run_id: run }),
  });
  const text = await response.text();
  if (!response.ok) {
    alert(text);
    return;
  }
  window.location.href = appURL("/project/" + encodeURIComponent(queue));
}
async function deleteProject(project) {
  if (
    !confirm(
      "Delete project " +
        project +
        " with its queue, its schedule if it has one, all runs, and project configuration? This cannot be undone.",
    )
  )
    return;
  const response = await fetch("/api/delete-project", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ project_name: project }),
  });
  const text = await response.text();
  if (!response.ok) {
    alert(text);
    return;
  }
  const warnings = JSON.parse(text).warnings || [];
  if (warnings.length) alert(warnings.join("\n"));
  window.location.href = appURL(overviewPath());
}
function isCompactOutput(value) {
  return value.length < 1200 && value.split("\n").length <= 18;
}
function showPath(path) {
  selectedOutput = path;
  const output = ensureModalOutput();
  output.textContent = path;
  const modal = document.getElementById("output-modal");
  modal.dataset.view = "path";
  modal.querySelector("strong").textContent = "Job path";
  openOutputModal(true);
}
function updateDirtyField(field) {
  field.classList.toggle("dirty", field.value !== field.dataset.initial);
  updateRowSaveState(field.closest("tr"));
}
function updateRowSaveState(row) {
  if (!row) return;
  const save = row.querySelector(".save-job");
  if (!save) return;
  save.disabled = [...row.querySelectorAll("input,select")].every(
    (field) => field.value === field.dataset.initial,
  );
}
async function saveQueueJob(queue, jobID, row) {
  const parse = (selector, label) => {
    try {
      const value = JSON.parse(row.querySelector(selector).value);
      if (!Array.isArray(value)) throw new Error(label + " must be an array");
      return value;
    } catch (error) {
      throw new Error(label + ": " + error.message);
    }
  };
  let command, options, depends;
  try {
    command = parse(".command-input", "command");
    options = parse(".executor-option-input", "Executor options");
    depends = parse(".depends-input", "dependencies");
    if (!command.length) throw new Error("command must not be empty");
  } catch (error) {
    alert(error.message);
    return;
  }
  const response = await fetch("/api/change", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      project_name: queue,
      job_id: jobID,
      set_job_name: row.querySelector(".job-name-input").value,
      command: command,
      executor: row.querySelector(".executor-input").value,
      executor_options: options,
      clear_executor_options: options.length === 0,
      depends_on: depends,
      clear_depends_on: depends.length === 0,
      working_directory: row.querySelector(".working-directory-input").value,
      clear_working_directory:
        row.querySelector(".working-directory-input").value === "",
    }),
  });
  const text = await response.text();
  if (!response.ok) {
    alert(text);
    return;
  }
  const warnings = JSON.parse(text).warnings || [];
  if (warnings.length) alert(warnings.join("\n"));
  await refresh();
}
async function removeQueueJob(queue, jobID, label) {
  if (!confirm("Remove " + label + " from the queue?")) return;
  const response = await fetch("/api/remove", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ project_name: queue, job_id: jobID }),
  });
  const text = await response.text();
  if (!response.ok) {
    alert(text);
    return;
  }
  await refresh();
}
// recoverRunButton opens the recovery dialog for an interrupted run.
function recoverRunButton(project, runID) {
  return (
    '<button type="button" class="recover-run" data-project="' +
    esc(project) +
    '" data-run="' +
    esc(runID) +
    '" title="Continue the interrupted run or release it, as rotari continue or unlock do" data-action="showRecoverRun">Recover…</button>'
  );
}
// recoverActionText says what applying the preview does.
function recoverActionText(preview) {
  if (preview.action === "finalize")
    return "Finalize: the run is marked finished from its recorded results and finish time.";
  return "Release: the project returns to idle without inventing results; the run's failed and unfinished jobs can be rerun afterwards.";
}
// recoverEvidenceHTML shows the coordinator assessment and each managed
// execution's evidence, as rotari unlock --dry-run prints them.
function recoverEvidenceHTML(preview) {
  const coordinator = preview.coordinator || {};
  const rows = (
    preview.executions?.executions ||
    preview.repair?.executions ||
    []
  )
    .map(
      (execution) =>
        "<tr><td>" +
        esc(execution.job_id) +
        "</td><td>" +
        statusPill(execution.state) +
        "</td><td>" +
        esc(execution.reason || "") +
        "</td><td>" +
        esc(execution.source || "-") +
        '</td><td class="time-cell">' +
        esc(execution.observed_at || "-") +
        "</td></tr>",
    )
    .join("");
  return (
    "<p>Coordinator: " +
    statusPill(coordinator.state || "unknown") +
    " " +
    esc(coordinator.reason || "") +
    "</p>" +
    (rows
      ? '<table class="recover-executions"><thead><tr><th>Job</th><th>State</th><th>Reason</th><th>Source</th><th>Observed</th></tr></thead><tbody>' +
        rows +
        "</tbody></table>"
      : '<p class="meta">No managed executions are recorded.</p>')
  );
}
// showUnlockRun previews `rotari unlock` for an interrupted run and offers
// to apply it. A live coordinator or execution keeps it refused; unknown
// evidence needs the user's confirmation that the work stopped, sent as
// assume_stopped. The apply carries the preview's revision.
async function showUnlockRun(
  project,
  runID,
  assumeStopped = false,
  continueNote = "",
) {
  const modal = document.getElementById("output-modal");
  modal.dataset.view = "recover";
  modal.querySelector("strong").textContent = "Recover run";
  if (followTimer) clearInterval(followTimer);
  followTimer = null;
  selectedLog = null;
  selectedOutput = "";
  openOutputModal(true);
  const view = document.getElementById("recover-view");
  view.innerHTML = '<p class="meta">Assessing the run...</p>';
  const params = new URLSearchParams({ project_name: project, run_id: runID });
  if (assumeStopped) params.set("assume_stopped", "true");
  let preview;
  try {
    const response = await fetch("/api/unlock?" + params, {
      cache: "no-store",
    });
    if (!response.ok) throw new Error((await response.text()).trim());
    preview = await response.json();
  } catch (error) {
    view.innerHTML =
      '<p class="recover-refusal">Cannot assess the run: ' +
      esc(error.message) +
      "</p>";
    return;
  }
  if (!preview.run_id) {
    view.innerHTML =
      '<p class="meta">The project has no interrupted run; nothing to recover.</p>';
    return;
  }
  const unverified = ["coordinator_unknown", "execution_unknown"].includes(
    preview.refusal_code,
  );
  const attestable = unverified || (assumeStopped && preview.allowed);
  view.innerHTML =
    (continueNote
      ? '<p class="meta">Continue unavailable: ' + esc(continueNote) + "</p>"
      : "") +
    "<p><strong>" +
    esc(recoverActionText(preview)) +
    "</strong></p>" +
    (preview.repair?.reason
      ? '<p class="meta">' + esc(preview.repair.reason) + "</p>"
      : "") +
    recoverEvidenceHTML(preview) +
    (preview.refusal && !(unverified && assumeStopped)
      ? '<p class="recover-refusal">' + esc(preview.refusal) + "</p>"
      : "") +
    (attestable
      ? '<label class="recover-attest"><input type="checkbox" class="recover-assume-stopped"' +
        (assumeStopped ? " checked" : "") +
        "> <span>I confirmed that the coordinator and all of the run's jobs have stopped. rotari cannot verify this.</span></label>"
      : "") +
    '<p class="meta">Recovery never stops jobs.</p>' +
    '<div class="toolbar"><button type="button" class="recover-apply"' +
    (preview.allowed ? "" : " disabled") +
    ">" +
    (preview.action === "finalize" ? "Finalize run" : "Release run") +
    '</button></div><p class="recover-outcome" role="status"></p>';
  const attest = view.querySelector(".recover-assume-stopped");
  if (attest)
    attest.onchange = () => showRecoverRun(project, runID, attest.checked);
  view.querySelector(".recover-apply").onclick = async () => {
    const button = view.querySelector(".recover-apply");
    const outcome = view.querySelector(".recover-outcome");
    button.disabled = true;
    const response = await fetch("/api/unlock", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        project_name: project,
        run_id: runID,
        if_revision: preview.revision,
        assume_stopped: assumeStopped,
      }),
    });
    const text = await response.text();
    let result = {};
    try {
      result = JSON.parse(text);
    } catch {
      result = { error: text.trim() };
    }
    if (!response.ok) {
      outcome.className = "recover-outcome recover-refusal";
      outcome.textContent =
        "Not recovered: " +
        (result.error || text.trim()) +
        (response.status === 409 ? " Preview again before applying." : "");
      return;
    }
    outcome.className = "recover-outcome";
    outcome.textContent =
      result.action === "finalize"
        ? "Finalized: recorded results and finish time were preserved."
        : "Released. Rerun its failed and unfinished jobs with: " +
          result.rerun_command;
    await refresh();
  };
}
// showRecoverRun prefers continuing the same run when its preview is safe;
// otherwise it shows the existing explicit unlock/release flow.
async function showRecoverRun(
  project,
  runID,
  assumeStopped = false,
  acceptEnvironmentChange = false,
) {
  const params = new URLSearchParams({ project_name: project, run_id: runID });
  if (assumeStopped) params.set("assume_stopped", "true");
  if (acceptEnvironmentChange) params.set("accept_environment_change", "true");
  let preview;
  try {
    const response = await fetch("/api/continue?" + params, {
      cache: "no-store",
    });
    if (!response.ok) throw new Error((await response.text()).trim());
    preview = await response.json();
  } catch (error) {
    await showUnlockRun(project, runID, assumeStopped, error.message);
    return;
  }
  if (
    !preview.run_id ||
    (!preview.allowed && preview.refusal_code !== "environment_changed")
  ) {
    await showUnlockRun(
      project,
      runID,
      assumeStopped,
      preview.refusal || "the continuation preview did not allow takeover",
    );
    return;
  }

  const modal = document.getElementById("output-modal");
  modal.dataset.view = "recover";
  modal.querySelector("strong").textContent = "Continue run";
  if (followTimer) clearInterval(followTimer);
  followTimer = null;
  selectedLog = null;
  selectedOutput = "";
  openOutputModal(true);
  const view = document.getElementById("recover-view");
  const actions = preview.actions || {};
  const environmentChanged = preview.environment_changed || [];
  view.innerHTML =
    "<p><strong>This continues the same run; it does not create a replacement run.</strong></p>" +
    "<p>Recorded results kept: " +
    esc(actions.keep || 0) +
    "; stopped attempts imported: " +
    esc(actions.import || 0) +
    "; active executions monitored: " +
    esc(actions.monitor || 0) +
    "; jobs to dispatch: " +
    esc(actions.dispatch || 0) +
    ".</p>" +
    recoverEvidenceHTML(preview) +
    (preview.environment_saved
      ? '<p class="meta">The environment that --save-env saved when the run started is restored.</p>'
      : "") +
    (environmentChanged.length
      ? '<p class="recover-refusal">Coordinator environment differs for: ' +
        esc(environmentChanged.join(", ")) +
        "." +
        (preview.environment_saved
          ? ""
          : " A run started with --save-env has its environment restored instead.") +
        "</p>"
      : "") +
    (environmentChanged.length && !acceptEnvironmentChange
      ? '<label class="recover-attest"><input type="checkbox" class="continue-accept-environment"> <span>I accept these coordinator environment changes for the remaining jobs.</span></label>'
      : "") +
    (environmentChanged.length && acceptEnvironmentChange
      ? '<p class="meta">Coordinator environment changes accepted for: ' +
        esc(environmentChanged.join(", ")) +
        ".</p>"
      : "") +
    '<p class="meta">Continuation never resubmits an execution whose state is uncertain.</p>' +
    '<div class="toolbar"><button type="button" class="continue-apply"' +
    (preview.allowed ? "" : " disabled") +
    ">Continue run</button></div>" +
    '<p class="continue-outcome" role="status"></p>';
  const acceptEnvironment = view.querySelector(".continue-accept-environment");
  if (acceptEnvironment)
    acceptEnvironment.onchange = () =>
      showRecoverRun(project, runID, assumeStopped, acceptEnvironment.checked);
  view.querySelector(".continue-apply").onclick = async () => {
    const button = view.querySelector(".continue-apply");
    const outcome = view.querySelector(".continue-outcome");
    button.disabled = true;
    const response = await fetch("/api/continue", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        project_name: project,
        run_id: runID,
        if_revision: preview.revision,
        assume_stopped: assumeStopped,
        accept_environment_change: acceptEnvironmentChange,
      }),
    });
    const text = await response.text();
    let result = {};
    try {
      result = JSON.parse(text);
    } catch {
      result = { error: text.trim() };
    }
    if (!response.ok) {
      outcome.className = "continue-outcome recover-refusal";
      outcome.textContent =
        "Not continued: " +
        (result.error || text.trim()) +
        (response.status === 409 ? " Preview again before applying." : "");
      button.disabled = false;
      return;
    }
    outcome.className = "continue-outcome";
    outcome.textContent = "Continuing run " + runID + " in the background.";
    await refresh();
  };
}
// createBasedirDialog is the open dialog of the sidebar's +, which creates
// an empty basedir on the server through POST /api/create-basedir, as
// rotari basedirs create does, and then opens its page.
let createBasedirDialog = null;
function openCreateBasedirDialog() {
  closeCreateBasedirDialog();
  const dialog = document.createElement("dialog");
  dialog.className = "create-basedir-dialog";
  dialog.innerHTML =
    "<form>" +
    "<strong>Create a basedir</strong>" +
    '<p class="create-basedir-note">An empty state directory on the server, without a project, registered so that it is listed here. An existing basedir is registered; any other directory that is not empty is refused.</p>' +
    '<label>Path on the server <input name="path" type="text" spellcheck="false" autocomplete="off" placeholder="/data/experiments/.rotari-state or ~/state" required></label>' +
    '<div class="create-basedir-error" role="alert"></div>' +
    '<div class="toolbar">' +
    '<button type="submit" class="create-basedir-confirm">Create</button>' +
    '<button type="button" data-action="closeCreateBasedirDialog">Cancel</button>' +
    "</div></form>";
  document.body.append(dialog);
  // Enter in the path submits; Escape closes without a click on Cancel.
  dialog.querySelector("form").addEventListener("submit", (event) => {
    event.preventDefault();
    confirmCreateBasedir();
  });
  dialog.addEventListener("close", () => {
    if (createBasedirDialog === dialog) closeCreateBasedirDialog();
  });
  createBasedirDialog = dialog;
  dialog.showModal();
  dialog.querySelector("input").focus();
}
function closeCreateBasedirDialog() {
  if (!createBasedirDialog) return;
  const dialog = createBasedirDialog;
  createBasedirDialog = null;
  if (dialog.open) dialog.close();
  dialog.remove();
}
async function confirmCreateBasedir() {
  const dialog = createBasedirDialog;
  if (!dialog) return;
  const path = dialog.querySelector("input").value.trim();
  const error = dialog.querySelector(".create-basedir-error");
  error.textContent = "";
  if (!path) {
    error.textContent = "Enter a path on the server.";
    return;
  }
  const buttons = dialog.querySelectorAll("button");
  buttons.forEach((button) => (button.disabled = true));
  try {
    const response = await fetch("/api/create-basedir", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ path }),
    });
    const text = await response.text();
    if (!response.ok) {
      error.textContent = text.trim() || "HTTP " + response.status;
      return;
    }
    const body = JSON.parse(text);
    const entry = body.basedir;
    const target = entry.current ? "/" : "/_basedir/" + entry.id + "/";
    if ((body.warnings || []).length) {
      // The basedir exists; say what went wrong before leaving the page.
      error.innerHTML =
        esc(body.message + ". " + body.warnings.join(" ")) +
        ' <a href="' +
        esc(target) +
        '">Open it</a>';
      return;
    }
    closeCreateBasedirDialog();
    location.assign(target);
  } catch (err) {
    error.textContent = String(err);
  } finally {
    buttons.forEach((button) => (button.disabled = false));
  }
}
