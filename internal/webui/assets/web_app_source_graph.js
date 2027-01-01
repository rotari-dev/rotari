// @ts-check
// The project page's Source history: the commits, or jj changes, that the project's runs ran
// from, as a graph with each one's runs beside it. The server reads the repositories and lays
// the graph out (web.BuildSourceRepository); this draws it. The section starts closed, and
// nothing is read until it is opened.

const sourceLanePitch = 16;
// A row's node stands this far from its top, and the lanes change places in its last pixels.
const sourceNodeTop = 15;
const sourceTurn = 14;
// More runs of one commit are counted; the Runs table has them all.
const sourceRunLimit = 20;

/** What is known of the project last shown.
 * @type {{project: string, runs: string, graph: WebSourceGraph | null, error: string,
 *   asking: boolean}} `runs` says which runs the graph was asked for. */
let sourceGraphKnown = {
  project: "",
  runs: "",
  graph: null,
  error: "",
  asking: false,
};

/** @param {WebProject} project */
const sourceGraphRuns = (project) =>
  JSON.stringify(
    project.runs.map((run) => [
      run.run_id,
      (run.sources || []).map((source) => source.commit_id),
    ]),
  );

/**
 * The section, or null when no run recorded a source.
 * @param {WebProject} project
 * @returns {HTMLElement | null}
 */
function sourceGraphSection(project) {
  if (
    !project.source_graph &&
    !project.runs.some((run) => run.sources?.length || run.source_error)
  )
    return null;
  if (sourceGraphKnown.project !== project.project_name)
    sourceGraphKnown = {
      project: project.project_name,
      runs: "",
      graph: project.source_graph || null,
      error: "",
      asking: false,
    };
  const section = runGraphicSection("source-graph", "Source history");
  const body = document.createElement("div");
  body.className = "source-graph-body";
  section.append(body);
  const open = () => {
    if (runSectionOpen("source-graph")) learnSourceGraph(project, false);
  };
  // Opening it again reads the repositories again.
  section.querySelector(".graphic-toggle")?.addEventListener("click", () => {
    if (runSectionOpen("source-graph")) learnSourceGraph(project, true);
  });
  drawSourceGraph(body, project);
  open();
  return section;
}

/**
 * @param {WebProject} project
 * @param {boolean} again ask even when the runs are those of the last answer
 */
async function learnSourceGraph(project, again) {
  if (project.source_graph || logPageIsStatic()) return;
  const known = sourceGraphKnown;
  const runs = sourceGraphRuns(project);
  if (known.asking || (!again && known.runs === runs)) return;
  known.asking = true;
  known.runs = runs;
  try {
    const response = await fetch(
      "/api/source-graph?project_name=" +
        encodeURIComponent(project.project_name),
    );
    if (!response.ok)
      throw new Error(
        (await response.text()).trim() || "HTTP " + response.status,
      );
    known.graph = await response.json();
    known.error = "";
  } catch (error) {
    known.error = error instanceof Error ? error.message : String(error);
  } finally {
    known.asking = false;
  }
  if (known !== sourceGraphKnown) return;
  const body = /** @type {HTMLElement | null} */ (
    document.querySelector("#app .source-graph-body")
  );
  const shown = state.projects.find(
    /** @param {WebProject} item */
    (item) => item.project_name === known.project,
  );
  if (!body || !shown) return;
  drawSourceGraph(body, shown);
  // A run that was recorded meanwhile is asked for now.
  if (runSectionOpen("source-graph")) learnSourceGraph(shown, false);
}

/**
 * @param {HTMLElement} body
 * @param {WebProject} project
 */
function drawSourceGraph(body, project) {
  const { graph, error } = sourceGraphKnown;
  const parts = [];
  if (error)
    parts.push(
      '<p class="error">The source history could not be loaded: ' +
        esc(error) +
        "</p>",
    );
  if (graph) {
    parts.push(
      ...graph.repositories.map((repository) =>
        sourceRepositoryHTML(repository, project),
      ),
      ...(graph.page_errors || []).map(
        (item) =>
          '<p class="error">Commits have no links: the remotes of <code>' +
          esc(item.root) +
          "</code> could not be read: " +
          esc(item.error) +
          "</p>",
      ),
    );
    parts.push(
      ...(graph.unreadable || []).map(
        (run) =>
          '<p class="error">' +
          sourceRunHTML(run, project) +
          " " +
          esc(run.error) +
          "</p>",
      ),
    );
    const notes = [
      "Each run is at the code recorded when it started, which covers the jobs it executed, not those carried from earlier runs. Its page warns when an attempt started from other code.",
    ];
    if (graph.unrecorded)
      notes.push(
        graph.unrecorded +
          (graph.unrecorded === 1 ? " run" : " runs") +
          " recorded no source.",
      );
    if (graph.titles_omitted)
      notes.push("An export leaves out the commits' descriptions.");
    parts.push('<p class="meta">' + notes.map(esc).join(" ") + "</p>");
  } else if (!error)
    parts.push('<p class="meta">Reading the repositories…</p>');
  body.innerHTML = parts.join("");
  listenCommitHostQuestions(body);
  applyBasedirLinks();
  applyCommitLinks();
}

/** Draws the section again from what is known, where the page has it. */
function redrawSourceGraph() {
  const body = /** @type {HTMLElement | null} */ (
    document.querySelector("#app .source-graph-body")
  );
  const shown = state?.projects?.find(
    /** @param {WebProject} item */
    (item) => item.project_name === sourceGraphKnown.project,
  );
  if (body && shown) drawSourceGraph(body, shown);
}

/**
 * @param {WebSourceRepository} repository
 * @param {WebProject} project
 */
function sourceRepositoryHTML(repository, project) {
  const rows = repository.rows || [];
  const notes = [];
  if (repository.error)
    notes.push(
      '<p class="error">The history could not be read: ' +
        esc(repository.error) +
        "</p>",
    );
  if (repository.cut)
    notes.push(
      '<p class="meta">There are too many commits between the runs to list them all, so some lines are missing.</p>',
    );
  if (repository.older)
    notes.push(
      '<p class="meta">' +
        repository.older +
        (repository.older === 1 ? " older run is" : " older runs are") +
        " left out.</p>",
    );
  const unplaced = repository.unplaced || [];
  return (
    '<div class="source-repository"><h3>' +
    esc(repository.vcs) +
    " <code>" +
    esc(repository.root) +
    "</code></h3>" +
    (sourceGraphKnown.graph
      ? commitHostQuestionsHTML(repository, sourceGraphKnown.graph)
      : "") +
    notes.join("") +
    (rows.length
      ? '<div class="source-rows">' +
        rows
          .map((row, index) => sourceRowHTML(repository, row, index, project))
          .join("") +
        "</div>"
      : "") +
    (unplaced.length
      ? '<p class="meta">' +
        (repository.error
          ? "The recorded commits:"
          : "Recorded commits that are no longer in the repository:") +
        "</p>" +
        unplaced
          .map((version) =>
            sourceVersionHTML(version, project, esc(sourceShortID(version))),
          )
          .join("")
      : "") +
    (repository.failed || [])
      .map(
        (run) =>
          '<p class="meta">' +
          sourceRunHTML(run, project) +
          " could not read its revision: " +
          esc(run.error) +
          "</p>",
      )
      .join("") +
    "</div>"
  );
}

/** @param {{commit_id?: string, change_id?: string}} item */
const sourceShortID = (item) =>
  (item.change_id || item.commit_id || "").slice(0, 12);

/**
 * @param {WebSourceRepository} repository
 * @param {WebSourceRow} row
 * @param {number} index
 * @param {WebProject} project
 */
function sourceRowHTML(repository, row, index, project) {
  const versions = row.versions || [];
  const label = row.folded
    ? '<span class="meta">' + row.folded + " commits without runs</span>"
    : '<code title="' +
      esc(
        (row.change_id ? "change " + row.change_id + "\ncommit " : "commit ") +
          (row.commit_id || ""),
      ) +
      '">' +
      commitRefHTML(row.commit_id, sourceShortID(row)) +
      "</code> " +
      (row.title
        ? '<span class="source-title">' + esc(row.title) + "</span>"
        : sourceGraphKnown.graph?.titles_omitted
          ? ""
          : '<span class="meta">(no description)</span>') +
      (row.hidden
        ? ' <span class="meta" title="jj no longer shows this change: it was abandoned.">abandoned</span>'
        : "");
  return (
    '<div class="source-row' +
    (versions.length ? "" : " bare") +
    '">' +
    sourceGutterHTML(repository, row, index) +
    '<div class="source-row-text"><div class="source-commit">' +
    label +
    "</div>" +
    versions
      .map((version) =>
        sourceVersionHTML(
          version,
          project,
          version.earlier
            ? "earlier version " +
                commitRefHTML(version.commit_id, version.commit_id.slice(0, 12))
            : "",
        ),
      )
      .join("") +
    "</div></div>"
  );
}

/**
 * The lines left of a row. A row is as high as its runs need, so the lanes are boxes that
 * stretch, and only the turn into the next row, of a fixed height, is an SVG.
 * @param {WebSourceRepository} repository
 * @param {WebSourceRow} row
 * @param {number} index
 */
function sourceGutterHTML(repository, row, index) {
  /** @param {number} lane */
  const x = (lane) => lane * sourceLanePitch + sourceLanePitch / 2;
  const above = new Set();
  const below = new Set();
  const turns = new Set();
  for (const edge of repository.edges || []) {
    if (edge.from < index && index <= edge.to)
      above.add(
        index === edge.to ? (repository.rows || [])[edge.to].lane : edge.lane,
      );
    if (edge.from <= index && index < edge.to) {
      const start = edge.from === index ? row.lane : edge.lane;
      const end =
        index + 1 === edge.to
          ? (repository.rows || [])[edge.to].lane
          : edge.lane;
      below.add(start);
      const middle = sourceTurn / 2;
      turns.add(
        `M${x(start)} 0C${x(start)} ${middle} ${x(end)} ${middle} ${x(end)} ${sourceTurn}`,
      );
    }
  }
  const width = Math.max(1, repository.lanes || 1) * sourceLanePitch;
  /** @param {number} lane @param {string} style */
  const line = (lane, style) =>
    '<i style="left:' + (x(lane) - 1) + "px;" + style + '"></i>';
  return (
    '<div class="source-gutter" aria-hidden="true" style="width:' +
    width +
    'px">' +
    [...above]
      .map((lane) => line(lane, "top:0;height:" + sourceNodeTop + "px"))
      .join("") +
    [...below]
      .map((lane) =>
        line(lane, "top:" + sourceNodeTop + "px;bottom:" + sourceTurn + "px"),
      )
      .join("") +
    (turns.size
      ? '<svg width="' +
        width +
        '" height="' +
        sourceTurn +
        '"><path d="' +
        [...turns].join("") +
        '"></path></svg>'
      : "") +
    (row.continues && !below.has(row.lane)
      ? '<i class="continues" style="left:' +
        (x(row.lane) - 1) +
        "px;top:" +
        sourceNodeTop +
        'px;height:14px"></i>'
      : "") +
    '<b class="' +
    (row.folded ? "folded" : row.versions?.length ? "ran" : "") +
    '" style="left:' +
    x(row.lane) +
    "px;top:" +
    sourceNodeTop +
    'px"></b></div>'
  );
}

/**
 * @param {WebSourceVersion} version
 * @param {WebProject} project
 * @param {string} label HTML
 */
function sourceVersionHTML(version, project, label) {
  const shown = version.runs.slice(0, sourceRunLimit);
  return (
    '<div class="source-version">' +
    (label ? '<span class="meta">' + label + "</span>" : "") +
    shown.map((run) => sourceRunHTML(run, project)).join("") +
    (version.runs.length > shown.length
      ? '<span class="meta">and ' +
        (version.runs.length - shown.length) +
        " older</span>"
      : "") +
    "</div>"
  );
}

/**
 * @param {{run_id: string, dirty?: boolean, untracked?: number}} item
 * @param {WebProject} project
 */
function sourceRunHTML(item, project) {
  const run = project.runs.find((other) => other.run_id === item.run_id);
  const status = run?.lifecycle || run?.status || "unknown";
  const notes = [item.run_id, status];
  if (item.dirty)
    notes.push("Uncommitted changes: the commit does not say what it ran.");
  if (item.untracked)
    notes.push(
      item.untracked +
        (item.untracked === 1 ? " untracked path" : " untracked paths"),
    );
  return (
    '<a class="source-run tone-' +
    statusTone(status) +
    '" href="/project/' +
    encodeURIComponent(project.project_name) +
    "/run/" +
    encodeURIComponent(item.run_id) +
    '" title="' +
    esc(notes.join("\n")) +
    '"><span class="source-run-status">' +
    esc(status) +
    "</span> " +
    esc(run?.run_name || item.run_id) +
    (item.dirty
      ? ' <span class="source-uncommitted">uncommitted changes</span>'
      : "") +
    "</a>"
  );
}
