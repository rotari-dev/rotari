// @ts-check
// The dialog that a commit's ID opens: what the commit says and changed, read from the
// repository on the server's host (/api/source-commit), so that it also shows a commit that
// was never pushed, or a jj change's version that was rewritten since.

// Files are drawn open until this many lines are; the others are drawn when opened.
const commitOpenLines = 1500;

/** What the open dialog shows.
 * @type {{dialog: HTMLDialogElement, commitID: string, dirty: boolean,
 *   commit: WebSourceCommit | null, error: string} | null} */
let commitView = null;

/** @param {HTMLElement} ref a commit ID on the page (commitRefHTML) */
async function openCommitView(ref) {
  commitView?.dialog.close();
  const dialog = document.createElement("dialog");
  dialog.className = "commit-view";
  dialog.setAttribute("aria-label", "Commit");
  const view = {
    dialog,
    commitID: ref.dataset.commit || "",
    dirty: ref.dataset.dirty !== undefined,
    commit: null,
    error: "",
  };
  commitView = view;
  dialog.addEventListener("close", () => {
    dialog.remove();
    if (commitView === view) commitView = null;
  });
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) dialog.close();
  });
  drawCommitView();
  document.body.append(dialog);
  dialog.showModal();
  const query = new URLSearchParams({
    project_name: pageParts()[1] || "",
    commit: view.commitID,
  });
  if (ref.dataset.attempt) query.set("attempt_id", ref.dataset.attempt);
  try {
    const response = await fetch("/api/source-commit?" + query);
    if (!response.ok)
      throw new Error(
        (await response.text()).trim() || "HTTP " + response.status,
      );
    view.commit = await response.json();
  } catch (error) {
    view.error = error instanceof Error ? error.message : String(error);
  }
  if (commitView === view) drawCommitView();
}

function drawCommitView() {
  if (!commitView) return;
  const { dialog, commit, commitID, error } = commitView;
  const [title, ...rest] = (commit?.message || "").split("\n");
  dialog.innerHTML =
    '<div class="commit-view-head"><h2>' +
    (commit
      ? title
        ? esc(title)
        : '<span class="meta">(no description)</span>'
      : "Commit " + esc(commitID.slice(0, 12))) +
    '</h2><button type="button" class="commit-view-close" aria-label="Close" autofocus>✕</button></div>' +
    (error
      ? '<p class="error" role="alert">The commit could not be read: ' +
        esc(error) +
        "</p>"
      : "") +
    (commit
      ? commitFactsHTML(commit) +
        (rest.join("\n").trim()
          ? '<pre class="commit-message">' +
            esc(rest.join("\n").trim()) +
            "</pre>"
          : "") +
        commitFilesHTML(commit)
      : error
        ? ""
        : '<p class="meta" role="status">Reading the commit…</p>');
  dialog
    .querySelector(".commit-view-close")
    ?.addEventListener("click", () => dialog.close());
  listenCommitHostQuestions(dialog);
  for (const details of /** @type {NodeListOf<HTMLDetailsElement>} */ (
    dialog.querySelectorAll(".commit-file")
  ))
    details.addEventListener("toggle", () => drawCommitFile(details));
}

/** @param {WebSourceCommit} commit */
function commitFactsHTML(commit) {
  const ids =
    (commit.change_id
      ? "<span>change <code>" +
        esc(commit.change_id) +
        "</code>" +
        copyButtonHTML(commit.change_id, "change ID") +
        "</span>"
      : "") +
    "<span>commit <code>" +
    esc(commit.commit_id) +
    "</code>" +
    copyButtonHTML(commit.commit_id, "commit ID") +
    "</span>";
  const page = commit.pages?.[commit.commit_id];
  const site = commitSite(
    commit.commit_id,
    page,
    commit.page_errors?.[0]?.error || "",
  );
  const notes = [];
  if (commitView?.dirty)
    notes.push(
      "The run had uncommitted changes. They were not recorded, and are not shown here.",
    );
  if (commit.hidden)
    notes.push("This version of the change was rewritten or abandoned since.");
  if (commit.conflict) notes.push("Files of this commit hold conflicts.");
  if (commit.parents > 1)
    notes.push(
      commit.vcs === "jj"
        ? "A merge: the files are compared with its parents merged."
        : "A merge: the files are compared with its first parent.",
    );
  return (
    '<div class="commit-facts">' +
    ids +
    "<span>" +
    esc(commit.author || "") +
    "</span><span>" +
    esc(formatDateTime(commit.time)) +
    "</span><span>" +
    esc(commit.vcs) +
    " <code>" +
    esc(commit.root) +
    "</code></span></div>" +
    (page && !commitHostForm(page.host)
      ? commitHostQuestionHTML(page.host)
      : site.href
        ? '<p class="commit-site-line"><a class="link" target="_blank" rel="noopener noreferrer" href="' +
          esc(site.href) +
          '">Open on ' +
          esc(page?.host || "") +
          " ↗</a>" +
          (site.note
            ? ' <span class="meta">' + esc(site.note) + "</span>"
            : "") +
          "</p>"
        : site.note
          ? '<p class="meta">' + esc(site.note) + "</p>"
          : "") +
    notes.map((note) => '<p class="commit-note">' + note + "</p>").join("")
  );
}

/** @param {{added: number, removed: number}} counts */
const commitCountsHTML = ({ added, removed }) =>
  '<span class="commit-added">+' +
  added +
  '</span> <span class="commit-removed">−' +
  removed +
  "</span>";

/** @param {WebSourceCommit} commit */
function commitFilesHTML(commit) {
  const { files } = commit;
  if (!files.length) return '<p class="meta">It changed no files.</p>';
  const total = { added: 0, removed: 0 };
  let drawn = 0;
  const list = files.map((file, index) => {
    total.added += file.added;
    total.removed += file.removed;
    const lines = (file.lines || []).length;
    const open = drawn === 0 || drawn + lines <= commitOpenLines;
    if (open) drawn += lines;
    return (
      '<details class="commit-file" data-index="' +
      index +
      '"' +
      (open ? " open" : "") +
      "><summary><code>" +
      (file.from ? esc(file.from) + " → " : "") +
      esc(file.path) +
      "</code> " +
      (file.binary
        ? '<span class="meta">binary</span>'
        : commitCountsHTML(file)) +
      "</summary>" +
      (open ? commitFileHTML(file) : "") +
      "</details>"
    );
  });
  const count = files.length + (commit.other_files || 0);
  return (
    '<p class="commit-total">' +
    count +
    (count === 1 ? " file" : " files") +
    " changed " +
    (commit.other_files ? "" : commitCountsHTML(total)) +
    "</p>" +
    list.join("") +
    (commit.other_files
      ? '<p class="meta">' +
        commit.other_files +
        " more files are not listed.</p>"
      : "")
  );
}

/** Draws the lines of a file opened for the first time.
 * @param {HTMLDetailsElement} details */
function drawCommitFile(details) {
  const file = commitView?.commit?.files[Number(details.dataset.index)];
  if (details.open && file && details.children.length === 1)
    details.insertAdjacentHTML("beforeend", commitFileHTML(file));
}

/** @param {WebSourceCommitFile} file */
function commitFileHTML(file) {
  const kinds = { "+": "added", "-": "removed", "@": "hunk", "\\": "hunk" };
  const notes = (file.notes || []).filter((note) => !/^rename from/.test(note));
  return (
    '<div class="commit-file-body">' +
    (notes.length ? '<p class="meta">' + esc(notes.join(", ")) + "</p>" : "") +
    (file.lines?.length
      ? '<pre class="commit-lines">' +
        file.lines
          .map((line) => {
            const kind = kinds[/** @type {keyof typeof kinds} */ (line[0])];
            return (
              "<span" +
              (kind ? ' class="' + kind + '"' : "") +
              ">" +
              esc(line) +
              "\n</span>"
            );
          })
          .join("") +
        "</pre>"
      : notes.length
        ? ""
        : '<p class="meta">No lines to show.</p>') +
    (file.cut_lines
      ? '<p class="meta">' +
        file.cut_lines +
        " more lines of this file are not shown.</p>"
      : "") +
    "</div>"
  );
}
