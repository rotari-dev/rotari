// @ts-check
// Commit IDs that open the commit (web_app_commit_view.js), with a link beside them to its
// page on the website of the repository's remote. The server says which commits a remote has (/api/source-links, and /api/source-graph for those
// of Source history); how the website's addresses look is known for a few hosts, and the
// viewer says it for the others. The IDs are marked where the page draws them
// (commitRefHTML) and made links in place, so that an answer redraws nothing else.

const commitHostsKey = "rotari-commit-hosts";
/** @type {[string, string][]} */
const commitHostForms = [
  ["github", "GitHub"],
  ["gitlab", "GitLab"],
  ["none", "No links"],
];
const knownCommitHosts = new Map([
  ["github.com", "github"],
  ["gitlab.com", "gitlab"],
]);
// A commit can be pushed while the page is open, so an older answer is asked for again when
// the page is drawn.
const commitPagesAge = 60 * 1000;

/** What is known of the project last shown.
 * @type {{project: string, runs: string, at: number, asking: boolean, error: string,
 *   links: WebSourceLinks}} `runs` says which runs the links were asked for. */
let commitPagesKnown = {
  project: "",
  runs: "",
  at: 0,
  asking: false,
  error: "",
  links: {},
};

/** @type {Map<string, string>} the form chosen for each host */
let commitHostChoices = new Map();
let commitHostsProblem = "";

function readCommitHosts() {
  commitHostChoices = new Map();
  commitHostsProblem = "";
  try {
    const kept = JSON.parse(localStorage.getItem(commitHostsKey) || "{}");
    for (const [host, form] of Object.entries(kept || {}))
      if (commitHostForms.some(([name]) => name === form))
        commitHostChoices.set(host, form);
  } catch {
    commitHostsProblem = "The kept choices could not be read.";
  }
}

/**
 * @param {string} host
 * @param {string} form "" to be asked again
 */
function chooseCommitHost(host, form) {
  if (form) commitHostChoices.set(host, form);
  else commitHostChoices.delete(host);
  commitHostsProblem = "";
  try {
    localStorage.setItem(
      commitHostsKey,
      JSON.stringify(Object.fromEntries(commitHostChoices)),
    );
  } catch {
    commitHostsProblem =
      "This browser does not keep the choice; it lasts until the page is closed.";
  }
  commitHostsChanged();
}

function commitHostsChanged() {
  drawCommitHostSettings();
  redrawSourceGraph();
  applyCommitLinks();
  drawCommitView();
}

/** @param {string} host */
const commitHostForm = (host) =>
  commitHostChoices.get(host) || knownCommitHosts.get(host) || "";

/**
 * A commit's ID, or what else stands for the commit, as text that applyCommitLinks makes a
 * link.
 * @param {string | undefined} commitID
 * @param {string} text
 * @param {{root?: string, dirty?: boolean}} [source] where it was recorded
 * @param {string} [attemptID] the attempt that recorded it, when its run may not have
 */
function commitRefHTML(commitID, text, source = {}, attemptID = "") {
  if (!commitID) return esc(text);
  return (
    '<span class="commit-ref" data-commit="' +
    esc(commitID) +
    '"' +
    (source.root ? ' data-root="' + esc(source.root) + '"' : "") +
    (source.dirty ? " data-dirty" : "") +
    (attemptID ? ' data-attempt="' + esc(attemptID) + '"' : "") +
    ">" +
    esc(text) +
    "</span>"
  );
}

/**
 * A source's label from the server, with the commit IDs in it marked.
 * @param {string} label
 * @param {(WebRecordedSource | null | undefined)[]} sources those the label describes
 * @param {string} [attemptID] the attempt that recorded them
 */
function sourceLabelHTML(label, sources, attemptID) {
  let html = esc(label);
  for (const source of sources) {
    const short = (source?.commit_id || "").slice(0, 12);
    if (!source || !short) continue;
    // The VCS name before it tells the ID from the same digits in a path.
    const text = esc(source.vcs || "") + " " + esc(short);
    html = html.replace(
      text,
      () =>
        esc(source.vcs || "") +
        " " +
        commitRefHTML(source.commit_id, short, source, attemptID),
    );
  }
  return html;
}

/**
 * What is known of a commit's page: undefined when nothing is, null when no remote has it.
 * @param {string} commitID
 */
function commitPage(commitID) {
  const graph = sourceGraphKnown.graph;
  const answers = [commitPagesKnown.links, graph || {}].map((links) =>
    links.pages && Object.hasOwn(links.pages, commitID)
      ? links.pages[commitID]
      : undefined,
  );
  return answers.find(Boolean) ?? answers.find((page) => page === null);
}

/**
 * Where a commit is on a website, or why it is not known to be on one.
 * @param {string} commitID
 * @param {WebSourcePage | null | undefined} page
 * @param {string} error why the page is not known
 * @returns {{href?: string, note: string}}
 */
function commitSite(commitID, page, error) {
  if (page === null)
    return {
      note: "On no website: no remote of the repository has this commit, as of its last fetch or push.",
    };
  if (!page)
    return {
      note: error ? "No website: the remotes could not be read: " + error : "",
    };
  const form = commitHostForm(page.host);
  // Nothing is said about a host without links: the viewer chose that.
  if (!form || form === "none") return { note: "" };
  return {
    href:
      page.repository +
      (form === "gitlab" ? "/-/commit/" : "/commit/") +
      (page.commit_id || commitID),
    note: page.commit_id
      ? "The remote does not have the commit " +
        commitID.slice(0, 12) +
        " that ran, so this opens " +
        page.commit_id.slice(0, 12) +
        ", the version of its change that the remote has. Its code may differ."
      : "",
  };
}

/** Makes the page's marked commits buttons that open them, with a link to the website beside
 * those on a known one, except in the narrow Runs table. An export, which has no repository
 * to ask, leaves them text. A run page has its Source in the heading, outside #app. */
function applyCommitLinks() {
  if (logPageIsStatic()) return;
  for (const ref of /** @type {NodeListOf<HTMLElement>} */ (
    document.querySelectorAll(".commit-ref")
  )) {
    const commitID = ref.dataset.commit || "";
    const page = commitPage(commitID);
    const { href, note } = commitSite(
      commitID,
      page,
      commitPagesKnown.error ||
        commitPagesKnown.links.page_errors?.find(
          (item) => item.root === ref.dataset.root,
        )?.error ||
        "",
    );
    const drawn = JSON.stringify([href, note]);
    if (ref.dataset.drawn === drawn) continue;
    ref.dataset.drawn = drawn;
    let open = ref.querySelector("button");
    if (!open) {
      open = document.createElement("button");
      open.type = "button";
      open.className = "commit-open";
      open.textContent = ref.textContent;
      open.addEventListener("click", () => openCommitView(ref));
      ref.replaceChildren(open);
    }
    // The nearest title wins, so what is around the ID is said here too.
    const around = /** @type {HTMLElement | null | undefined} */ (
      ref.parentElement?.closest("[title]")
    );
    open.title = [
      around?.title || around?.dataset.tooltipTitle || "",
      "Show what the commit changed.",
      href ? "" : note,
    ]
      .filter(Boolean)
      .join("\n");
    ref.querySelector("a")?.remove();
    if (!href || ref.closest(".source-cell")) continue;
    const link = document.createElement("a");
    link.className = "commit-site";
    link.href = href;
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    link.textContent = "↗";
    link.title = ["Open the commit on " + page?.host + ".", note]
      .filter(Boolean)
      .join("\n");
    link.setAttribute("aria-label", "Open on " + page?.host);
    ref.append(link);
  }
}

/** Links the commits of the page just drawn, asking for their pages when needed. */
function linkCommits() {
  applyCommitLinks();
  const [kind, name] = pageParts();
  if (
    logPageIsStatic() ||
    kind !== "project" ||
    !document.querySelector(".commit-ref")
  )
    return;
  const project = state.projects.find(
    /** @param {WebProject} item */ (item) => item.project_name === name,
  );
  if (project) learnCommitPages(project);
}

/** @param {WebProject} project */
async function learnCommitPages(project) {
  if (commitPagesKnown.project !== project.project_name)
    commitPagesKnown = {
      project: project.project_name,
      runs: "",
      at: 0,
      asking: false,
      error: "",
      links: {},
    };
  const known = commitPagesKnown;
  const runs = sourceGraphRuns(project);
  if (
    known.asking ||
    (known.runs === runs && Date.now() - known.at < commitPagesAge)
  )
    return;
  known.asking = true;
  known.runs = runs;
  try {
    const response = await fetch(
      "/api/source-links?project_name=" +
        encodeURIComponent(project.project_name),
    );
    if (!response.ok)
      throw new Error(
        (await response.text()).trim() || "HTTP " + response.status,
      );
    known.links = await response.json();
    known.error = "";
  } catch (error) {
    known.error = error instanceof Error ? error.message : String(error);
  } finally {
    known.asking = false;
    known.at = Date.now();
  }
  if (known === commitPagesKnown) applyCommitLinks();
}

/**
 * Asks what website a host is, once for each host that has commits of the repository and
 * whose form is not known.
 * @param {WebSourceRepository} repository
 * @param {WebSourceGraph} graph
 */
function commitHostQuestionsHTML(repository, graph) {
  const hosts = new Set();
  for (const row of repository.rows || [])
    for (const item of [row, ...(row.versions || [])]) {
      const page = item.commit_id && graph.pages?.[item.commit_id];
      if (page && !commitHostForm(page.host)) hosts.add(page.host);
    }
  return [...hosts].map(commitHostQuestionHTML).join("");
}

/** @param {string} host */
function commitHostQuestionHTML(host) {
  // A name that says which it is puts that answer first, and decides nothing.
  const forms = [...commitHostForms].sort(
    ([a], [b]) => Number(host.includes(b)) - Number(host.includes(a)),
  );
  return (
    '<div class="commit-host-question"><span>Link commits to their pages on <b>' +
    esc(host) +
    "</b>? It is</span>" +
    forms
      .map(
        ([form, name]) =>
          '<button type="button" data-commit-host="' +
          esc(host) +
          '" data-commit-form="' +
          form +
          '"' +
          (form === "github"
            ? ' title="Gitea and Forgejo use the same addresses."'
            : form === "none"
              ? ' title="Leave the commits of this host without links."'
              : "") +
          ">" +
          name +
          "</button>",
      )
      .join("") +
    '<span class="meta">Kept in this browser; Settings changes it.</span></div>'
  );
}

/** @param {HTMLElement} body */
function listenCommitHostQuestions(body) {
  for (const button of /** @type {NodeListOf<HTMLElement>} */ (
    body.querySelectorAll("[data-commit-host]")
  ))
    button.addEventListener("click", () =>
      chooseCommitHost(
        button.dataset.commitHost || "",
        button.dataset.commitForm || "",
      ),
    );
}

/** The hosts chosen so far, in the Settings menu. */
function drawCommitHostSettings() {
  const place = document.getElementById("commit-hosts");
  if (!place) return;
  place.replaceChildren();
  for (const [host, chosen] of [...commitHostChoices].sort()) {
    const label = document.createElement("label");
    label.className = "theme-choice";
    const name = document.createElement("span");
    name.textContent = "Commits on " + host;
    const select = document.createElement("select");
    for (const [form, text] of [...commitHostForms, ["", "Ask again"]])
      select.append(new Option(text, form, false, form === chosen));
    select.addEventListener("change", () =>
      chooseCommitHost(host, select.value),
    );
    label.append(name, select);
    place.append(label);
  }
  if (commitHostsProblem) {
    const problem = document.createElement("div");
    problem.className = "error";
    problem.textContent = commitHostsProblem;
    place.append(problem);
  }
}

function initCommitLinks() {
  readCommitHosts();
  drawCommitHostSettings();
  // A choice made in another tab applies here too.
  window.addEventListener("storage", (event) => {
    if (event.key !== commitHostsKey) return;
    readCommitHosts();
    commitHostsChanged();
  });
}
