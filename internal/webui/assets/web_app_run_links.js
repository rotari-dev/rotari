// @ts-check
// The run page's Links: the web addresses in the logs of the run's jobs, so that a page
// such as Jupyter's or a run on W&B is found without opening each log. The server finds
// them (run_links.go), by the rules of the log dialog (logAddresses in web_app_logs.js),
// and the links are the dialog's. The section shows once there is one.

// A running job may print another, and what opens changes as programs start and jobs end.
const runLinksAge = 10000;
/**
 * @typedef {{job_id: string, attempt_id?: string, stream: string, line: number,
 *   jobs: number, address: string, host?: string, kind: string}} RunLink
 * @typedef {{links: RunLink[], more?: number, complete: boolean, unread?: number,
 *   problem?: string}} RunLinks
 */
/** What is known of the run last shown.
 * @type {{key: string, answer: RunLinks | null, error: string, at: number, asking: boolean,
 *   timer: ReturnType<typeof setTimeout> | null}} */
let runLinksKnown = {
  key: "",
  answer: null,
  error: "",
  at: 0,
  asking: false,
  timer: null,
};

/**
 * @param {WebProject} queue
 * @param {WebRun} run
 * @param {string} runID
 */
function runLinksSection(queue, run, runID) {
  const key = queue.project_name + "/" + runID;
  if (runLinksKnown.key !== key) {
    if (runLinksKnown.timer) clearTimeout(runLinksKnown.timer);
    runLinksKnown = {
      key,
      answer: logPageIsStatic()
        ? staticRunLinks(queue.project_name, run, runID)
        : null,
      error: "",
      at: 0,
      asking: false,
      timer: null,
    };
  }
  const section = runGraphicSection("run-links", "Links", graphicNote(""));
  drawRunLinks(section, queue.project_name, run, runID);
  if (!logPageIsStatic())
    learnRunLinks(queue.project_name, runID, !!run.running);
  return section;
}
/**
 * learnRunLinks asks for the run's links unless they are known, and again while its logs
 * are still searched or its jobs run.
 * @param {string} projectName
 * @param {string} runID
 * @param {boolean} running
 */
async function learnRunLinks(projectName, runID, running) {
  const known = runLinksKnown;
  if (known.asking || known.timer) return;
  const waits = known.at + runLinksAge - Date.now();
  if (known.at && waits > 0) {
    if (running) askRunLinksLater(known, projectName, runID, waits);
    return;
  }
  // What a finished run's links open changes too, but is asked again on a click.
  if (known.at && !running) return;
  known.asking = true;
  try {
    for (;;) {
      const response = await fetch(
        "/api/run-links?project_name=" +
          encodeURIComponent(projectName) +
          "&run_id=" +
          encodeURIComponent(runID),
      );
      if (!response.ok)
        throw new Error(
          (await response.text()).trim() || "HTTP " + response.status,
        );
      known.answer = await response.json();
      known.error = "";
      if (known !== runLinksKnown) return;
      redrawRunLinks(projectName, runID);
      if (known.answer?.complete !== false || !runLinksShown()) break;
    }
  } catch (error) {
    known.error = error instanceof Error ? error.message : String(error);
    if (known === runLinksKnown) redrawRunLinks(projectName, runID);
  } finally {
    known.asking = false;
    known.at = Date.now();
  }
  if (known === runLinksKnown && running)
    askRunLinksLater(known, projectName, runID, runLinksAge);
}
const runLinksShown = () =>
  /** @type {HTMLElement | null} */ (
    document.querySelector("#app section.run-links")
  );
/**
 * @param {typeof runLinksKnown} known
 * @param {string} projectName
 * @param {string} runID
 * @param {number} delay
 */
function askRunLinksLater(known, projectName, runID, delay) {
  known.timer = setTimeout(() => {
    known.timer = null;
    if (known !== runLinksKnown || !runLinksShown()) return;
    if (document.hidden) {
      askRunLinksLater(known, projectName, runID, runLinksAge);
      return;
    }
    known.at = 0;
    learnRunLinks(projectName, runID, !!shownRun(projectName, runID)?.running);
  }, delay);
}
/**
 * @param {string} projectName
 * @param {string} runID
 * @returns {WebRun | undefined}
 */
function shownRun(projectName, runID) {
  return state.projects
    .find((item) => item.project_name === projectName)
    ?.runs.find((item) => item.run_id === runID);
}
/**
 * @param {string} projectName
 * @param {string} runID
 */
function redrawRunLinks(projectName, runID) {
  const section = runLinksShown();
  const run = shownRun(projectName, runID);
  if (section && run) drawRunLinks(section, projectName, run, runID);
}
/**
 * @param {HTMLElement} section
 * @param {string} projectName
 * @param {WebRun} run
 * @param {string} runID
 */
function drawRunLinks(section, projectName, run, runID) {
  const { answer, error } = runLinksKnown;
  const links = answer?.links || [];
  section.hidden = !links.length && !error;
  const notes = [];
  if (links.length)
    notes.push(links.length + (links.length === 1 ? " link" : " links"));
  if (answer?.more) notes.push(answer.more + " more not shown");
  if (answer?.complete === false) notes.push("searching the logs…");
  if (answer?.unread)
    notes.push(
      answer.unread +
        (answer.unread === 1 ? " log" : " logs") +
        " could not be read: " +
        answer.problem,
    );
  if (error) notes.push("Links could not be found: " + error);
  const note = section.querySelector(".graphic-note");
  if (note) note.textContent = notes.join(" · ");
  // Drawing the same again would lose a selection, or the focus.
  const drawn = JSON.stringify(links);
  if (section.dataset.links === drawn) return;
  section.dataset.links = drawn;
  section.querySelector(".run-links-list")?.remove();
  if (!links.length) return;
  const list = document.createElement("div");
  list.className = "run-links-list";
  const table = document.createElement("table");
  const head = table.createTHead().insertRow();
  for (const title of ["Job", "Line", "Link"]) {
    const cell = document.createElement("th");
    cell.scope = "col";
    cell.textContent = title;
    head.append(cell);
  }
  const body = table.createTBody();
  const jobs = new Map((run.jobs || []).map((job) => [job.id, job]));
  for (const link of links)
    body.append(
      runLinkRow(link, jobs.get(link.job_id), { projectName, runID }),
    );
  list.append(table);
  section.append(list);
}
/**
 * @param {RunLink} link
 * @param {WebJob | undefined} job
 * @param {{projectName: string, runID: string}} run
 */
function runLinkRow(link, job, run) {
  const row = document.createElement("tr");
  const name =
    (job?.name || link.job_id) +
    (job?.name && job.array_task_id != null
      ? "[" + job.array_task_id + "]"
      : "");
  const jobButton = document.createElement("button");
  jobButton.type = "button";
  jobButton.className = "lane-label";
  jobButton.textContent = name;
  jobButton.title = "Show " + name + " in the table";
  jobButton.onclick = () => focusMatrixJob(link.job_id);
  const jobCell = row.insertCell();
  jobCell.append(jobButton);
  if (link.jobs > 1)
    jobCell.append(
      graphicNote(
        "and " +
          (link.jobs - 1) +
          (link.jobs === 2 ? " more job" : " more jobs"),
      ),
    );
  const separate = job?.log_mode === "separate";
  const lineButton = document.createElement("button");
  lineButton.type = "button";
  lineButton.className = "lane-label";
  lineButton.textContent =
    link.line.toLocaleString(uiLocale) + (separate ? " " + link.stream : "");
  lineButton.title = "Show this line in the log";
  lineButton.onclick = () =>
    showLog(
      run.projectName,
      run.runID,
      link.job_id,
      link.attempt_id || "",
      link.stream,
      job?.log_mode,
      link.line,
    );
  row.insertCell().append(lineButton);
  const item = {
    text: link.address,
    url: new URL(link.address),
    host: link.host || "",
    ask: link.kind !== "web",
  };
  const log = {
    queue: run.projectName,
    run: run.runID,
    job: link.job_id,
    attemptID: link.attempt_id || "",
    addresses: new Map([
      [logAddressKey(item), { answer: link, until: Infinity }],
    ]),
  };
  row.insertCell().append(logAddressLink(log, item) || link.address);
  return row;
}
/**
 * staticRunLinks searches the logs that a static export holds.
 * @param {string} projectName
 * @param {WebRun} run
 * @param {string} runID
 * @returns {RunLinks}
 */
function staticRunLinks(projectName, run, runID) {
  /** @type {Map<string, RunLink>} */
  const links = new Map();
  for (const job of run.jobs || []) {
    /** @type {Set<string>} */
    const counted = new Set();
    for (const stream of job.log_mode === "separate"
      ? ["stdout", "stderr"]
      : ["stdout"]) {
      const text =
        window.__ROTARI_STATIC_LOGS__?.[
          [projectName, runID, job.id, stream, ""].join("/")
        ] || "";
      if (!text.includes("://")) continue;
      text.split("\n").forEach((line, index) => {
        if (!line.includes("://") || line.length > logLinkLineLimit) return;
        for (const { text: address } of logAddresses(line)) {
          const known = links.get(address);
          if (!known)
            links.set(address, {
              job_id: job.id,
              stream,
              line: index + 1,
              jobs: 1,
              address,
              kind: "web",
            });
          else if (!counted.has(address)) known.jobs++;
          counted.add(address);
        }
      });
    }
  }
  const all = [...links.values()];
  const limit = 200;
  return {
    links: all.slice(0, limit),
    more: Math.max(0, all.length - limit),
    complete: true,
  };
}
