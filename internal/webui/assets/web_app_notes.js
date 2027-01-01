// Notes: Markdown to read on any page, kept by the server with the run the page
// shows or in the page's basedir (/api/notes), where a sticky is a word pinned to
// it. The Notes button counts this page's notes and opens them. Reading every
// page's notes opens a file of each run, so that waits until the user asks.
const notesRefreshMs = 10000;
let notesPage = "";
/** @type {{id: string, page?: string, job_id?: string, attempt_id?: string, title?: string, text: string, url?: string, document?: {entry: string, files: number, bytes: number}, app?: {directory: string, command: string[]}, created_at: string, updated_at: string, revision: number}[]} */
let pageNotes = [];
// The form that is open, "" for a new note or a note's ID; while one is, the
// list is not drawn again, which would drop what was typed.
/** @type {string | null} */
let notesEditing = null;
// Counts changes, so that a read begun before one does not replace its result.
let notesChanges = 0;
function notesDialog() {
  return /** @type {HTMLDialogElement | null} */ (
    document.getElementById("notes-dialog")
  );
}
/** This page's key, as rotari notes --page takes it: its parts are not encoded. */
function notesPageKey() {
  return stickyPageKey().split("/").map(decodeURIComponent).join("/");
}
function notesPagePath(page) {
  return page.split("/").map(encodeURIComponent).join("/");
}
// noteAttachmentHTML links a note to the page (/note/) of its document or app, or
// to the page elsewhere that it holds. The page opens as a tab beside this one
// (web_views.js). A static export has neither to open, and only the app a note has
// now can be started.
function noteAttachmentHTML(note, page, revision) {
  if (note.url)
    return (
      '<p class="note-attachment"><a href="' +
      escapeMarkdownText(note.url) +
      '" target="_blank" rel="noopener noreferrer">' +
      escapeMarkdownText(note.url) +
      "</a></p>"
    );
  const query = new URLSearchParams({ page, id: note.id });
  if (revision) query.set("revision", String(revision));
  const open = (text) =>
    '<a class="note-document" target="_blank" rel="noopener" data-view="' +
    escapeMarkdownText(note.title || "Note") +
    '" href="' +
    escapeMarkdownText(appURL("/note/?" + query)) +
    '">' +
    escapeMarkdownText(text) +
    "</a>";
  const exported = typeof rewriteStaticLinks === "function";
  if (note.app)
    return (
      '<p class="note-attachment">' +
      (exported || revision ? "App" : open("Open app")) +
      " <code>" +
      escapeMarkdownText(shellLine(note.app.command)) +
      "</code>" +
      (exported ? " · not in this export" : "") +
      "</p>"
    );
  if (!note.document) return "";
  const files =
    note.document.files === 1 ? "1 file" : note.document.files + " files";
  const meta =
    ' <span class="note-document-size">' +
    files +
    ", " +
    formatBytes(note.document.bytes) +
    "</span>";
  if (exported)
    return (
      '<p class="note-attachment">' +
      escapeMarkdownText(note.document.entry) +
      meta +
      " · not in this export</p>"
    );
  return (
    '<p class="note-attachment">' +
    open("Open " + note.document.entry) +
    meta +
    "</p>"
  );
}
function showNotesProblem(message) {
  const problem = document.getElementById("notes-problem");
  problem.textContent = message;
  problem.hidden = !message;
}
function notesElement(tag, className, text = "") {
  const element = document.createElement(tag);
  if (className) element.className = className;
  if (text) element.textContent = text;
  return element;
}
function notesControl(label, title, action) {
  const button = notesElement("button", "", label);
  button.type = "button";
  button.title = title;
  button.addEventListener("click", action);
  return button;
}
function updateNotesButton(unread = false) {
  const button = document.getElementById("notes-button");
  if (unread) {
    button.textContent = "Notes (?)";
    button.title = "Could not read this page's notes";
    return;
  }
  button.textContent = "Notes (" + pageNotes.length + ")";
  button.title = "";
}
async function loadPageNotes() {
  const page = notesPageKey();
  if (page !== notesPage) {
    notesPage = page;
    pageNotes = [];
    notesEditing = null;
    if (notesDialog().open) notesDialog().close();
  }
  const changes = notesChanges;
  const data = await fetchWebJSON(
    "/api/notes?page=" + encodeURIComponent(page),
  );
  if (page !== notesPage || changes !== notesChanges) return;
  // A page of a run that is not there has no notes to count.
  if (data) pageNotes = data.notes || [];
  updateNotesButton(!data);
  if (notesDialog().open && notesEditing === null) renderPageNotes();
}
// Sends one change and takes its result into the list. It returns whether the
// server made it, and otherwise says why not.
async function changeNote(method, change) {
  const page = notesPage;
  let problem = "";
  try {
    const response = await fetch("/api/notes", {
      method,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ page, ...change }),
    });
    if (!response.ok) problem = (await response.text()).trim();
  } catch (error) {
    problem = "The server did not answer: " + error.message;
  }
  if (page !== notesPage) return !problem;
  showNotesProblem(problem);
  if (problem) return false;
  notesChanges++;
  notesEditing = null;
  await loadPageNotes();
  return true;
}
/** The form for a new note, or for a note's title and text. */
function noteForm(note) {
  const form = notesElement("form", "note-form");
  const title = notesElement("input", "");
  title.value = note?.title || "";
  title.maxLength = 200;
  title.placeholder = "Title (optional)";
  title.setAttribute("aria-label", "Title");
  const text = notesElement("textarea", "");
  text.value = note?.text || "";
  text.maxLength = 4000;
  text.rows = 10;
  // A document, a link, or an app needs no text beside it.
  text.required = !note?.document && !note?.url && !note?.app;
  text.placeholder = "Markdown";
  text.setAttribute("aria-label", "Note in Markdown");
  const save = notesElement("button", "", "Save");
  save.type = "submit";
  const actions = notesElement("div", "note-actions");
  actions.append(
    save,
    notesControl("Cancel", "Leave the note as it is", () => {
      notesEditing = null;
      showNotesProblem("");
      renderPageNotes();
    }),
  );
  form.append(title, text, actions);
  form.addEventListener("submit", async (event) => {
    event.preventDefault();
    save.disabled = true;
    const content = { title: title.value, text: text.value };
    await (note
      ? changeNote("PUT", { id: note.id, ...content })
      : changeNote("POST", content));
    save.disabled = false;
  });
  return form;
}
function noteTime(note) {
  return (
    formatDateTime(note.updated_at) +
    (note.revision > 1 ? " · revision " + note.revision : "") +
    (note.attempt_id ? " · attempt " + note.attempt_id : "")
  );
}
// Shows each content a note has had under it, the newest first.
async function showNoteRevisions(note, card) {
  const shown = card.querySelector(".note-revisions");
  if (shown) {
    shown.remove();
    return;
  }
  const data = await fetchWebJSON(
    "/api/notes?page=" +
      encodeURIComponent(notesPage) +
      "&id=" +
      encodeURIComponent(note.id),
  );
  if (!data) {
    showNotesProblem("Could not read the note's revisions.");
    return;
  }
  const list = notesElement("div", "note-revisions");
  for (const revision of (data.revisions || []).slice(0, -1).reverse()) {
    const item = notesElement("details", "");
    item.append(
      notesElement(
        "summary",
        "",
        "Revision " + revision.revision + " · " + formatDateTime(revision.at),
      ),
    );
    if (revision.title) item.append(notesElement("h3", "", revision.title));
    const body = notesElement("div", "note-body");
    body.innerHTML =
      renderMarkdown(revision.text) +
      noteAttachmentHTML(
        { ...revision, id: note.id },
        notesPage,
        revision.revision,
      );
    item.append(body);
    list.append(item);
  }
  card.append(list);
}
function noteCard(note) {
  if (notesEditing === note.id) return noteForm(note);
  const card = notesElement("article", "note-card");
  card.dataset.noteId = note.id;
  const head = notesElement("div", "note-head");
  const actions = notesElement("span", "note-actions");
  if (note.revision > 1)
    actions.append(
      notesControl("History", "Show what this note said before", () =>
        showNoteRevisions(note, card),
      ),
    );
  actions.append(
    notesControl("Edit", "Change this note; what it says now is kept", () => {
      notesEditing = note.id;
      renderPageNotes();
    }),
    notesControl("Remove", "Take this note off the page", () => {
      if (confirm("Remove this note?")) changeNote("DELETE", { id: note.id });
    }),
  );
  head.append(notesElement("span", "note-time", noteTime(note)), actions);
  card.append(head);
  if (note.title) card.append(notesElement("h2", "", note.title));
  const body = notesElement("div", "note-body");
  body.innerHTML =
    renderMarkdown(note.text) + noteAttachmentHTML(note, notesPage);
  card.append(body);
  return card;
}
function renderPageNotes() {
  document.getElementById("notes-page").textContent = notesPage;
  const list = document.getElementById("notes-list");
  list.textContent = "";
  if (notesEditing === "") list.append(noteForm(null));
  for (const note of pageNotes) list.append(noteCard(note));
  if (!list.childElementCount)
    list.append(notesElement("p", "notes-empty", "No notes on this page yet."));
  list.querySelector("textarea")?.focus();
}
async function renderOtherNotes() {
  const list = document.getElementById("notes-others-list");
  const search = /** @type {HTMLInputElement} */ (
    document.getElementById("notes-search")
  );
  const query = search.value.trim();
  const data = await fetchWebJSON(
    "/api/notes" + (query ? "?q=" + encodeURIComponent(query) : ""),
  );
  // The answer of an older search must not replace that of a newer one.
  if (query !== search.value.trim()) return;
  list.textContent = "";
  if (!data) {
    list.append(notesElement("p", "notes-empty", "Could not read the notes."));
    return;
  }
  for (const entry of data.pages || []) {
    if (entry.page === notesPage) continue;
    const row = notesElement("a", "notes-other");
    row.href = stickyPageURL(stickyHomeBasedirID(), notesPagePath(entry.page));
    const first = entry.notes[0];
    row.append(
      notesElement(
        "span",
        "",
        first.title ||
          stickySnippet(first.text) ||
          first.url ||
          first.document?.entry ||
          (first.app && shellLine(first.app.command)) ||
          "",
      ),
      notesElement(
        "span",
        "notes-page",
        entry.page +
          (entry.notes.length > 1 ? " · " + entry.notes.length + " notes" : ""),
      ),
    );
    list.append(row);
  }
  if (!list.childElementCount)
    list.append(
      notesElement(
        "p",
        "notes-empty",
        query ? "No notes match." : "No notes on other pages.",
      ),
    );
}
// A static export has no server to keep notes; a run page shows its run's.
if (typeof rewriteStaticLinks !== "function") {
  const button = document.getElementById("notes-button");
  const others = /** @type {HTMLDetailsElement} */ (
    document.getElementById("notes-others")
  );
  if (button) {
    button.hidden = false;
    button.addEventListener("click", () => {
      showNotesProblem("");
      renderPageNotes();
      if (others.open) renderOtherNotes();
      notesDialog().showModal();
    });
    document.getElementById("notes-add").addEventListener("click", () => {
      notesEditing = "";
      renderPageNotes();
    });
    document
      .getElementById("notes-close")
      .addEventListener("click", () => notesDialog().close());
    // Closing with Escape or the button leaves no half-written note behind.
    notesDialog().addEventListener("close", () => (notesEditing = null));
    others.addEventListener("toggle", () => {
      if (others.open) renderOtherNotes();
    });
    let notesSearchTimer = 0;
    document.getElementById("notes-search").addEventListener("input", () => {
      clearTimeout(notesSearchTimer);
      notesSearchTimer = window.setTimeout(renderOtherNotes, 200);
    });
    loadPageNotes();
    setInterval(() => {
      if (notesPageKey() !== notesPage) loadPageNotes();
    }, 1000);
    setInterval(loadPageNotes, notesRefreshMs);
    window.addEventListener("focus", loadPageNotes);
  }
}
