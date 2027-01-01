// The page of one note (/note/?page=KEY&id=ID, with revision=N for what it
// said then). It shows the note's text and the file of its document that the
// address names after #, or the one the document opens with. HTML runs in a
// sandboxed frame, apart from this page (note_documents.go). An app it shows with
// its whole command, and starts only when the person presses the button
// (note_apps.go).
"use strict";

const noteQuery = new URLSearchParams(location.search);
const notePage = noteQuery.get("page") || "/";
const noteElement = (id) => document.getElementById(id);
let noteDocument = null;
// The file on screen, and a count of showings, so that a slow one does not
// replace the next.
let noteShown = "";
let noteShowings = 0;

const noteExtension = (path) =>
  (path.match(/\.([^./]+)$/)?.[1] || "").toLowerCase();
function noteKind(path) {
  const extension = noteExtension(path);
  if (["html", "htm"].includes(extension)) return "html";
  if (["md", "markdown"].includes(extension)) return "markdown";
  if (["csv", "tsv"].includes(extension)) return "table";
  if (extension === "pdf") return "pdf";
  if (
    ["png", "jpg", "jpeg", "gif", "svg", "webp", "avif", "ico"].includes(
      extension,
    )
  )
    return "image";
  if (["wav", "mp3", "flac", "ogg", "oga", "opus", "m4a"].includes(extension))
    return "audio";
  if (["mp4", "webm", "mov"].includes(extension)) return "video";
  return "text";
}
const encodeNotePath = (path) =>
  path.split("/").map(encodeURIComponent).join("/");
const noteFileURL = (path) => noteDocument.base + encodeNotePath(path);
const noteHas = (path) => noteDocument.files.some((file) => file.path === path);
// The address after # is a file's path, and then, after another #, a heading.
function noteAddress() {
  const [path, heading] = location.hash.slice(1).split("#");
  try {
    return {
      path: decodeURIComponent(path),
      heading: decodeURIComponent(heading || ""),
    };
  } catch {
    return { path, heading: "" };
  }
}
/** The document's file that target names from the file at from, or "". */
function resolveNotePath(from, target) {
  let url;
  try {
    url = new URL(target, "http://note/" + encodeNotePath(from));
  } catch {
    return { path: "", heading: "" };
  }
  // A // or a scheme leaves the document, and a leading / is the site's.
  if (url.host !== "note" || /^([a-z][a-z0-9+.-]*:|\/)/i.test(target))
    return { path: "", heading: "" };
  let path;
  try {
    path = decodeURIComponent(url.pathname.slice(1));
  } catch {
    return { path: "", heading: "" };
  }
  if (!noteHas(path)) {
    const directory = path && !path.endsWith("/") ? path + "/" : path;
    path =
      ["index.html", "index.htm", "index.md"]
        .map((name) => directory + name)
        .find(noteHas) || "";
  }
  return { path, heading: url.hash.slice(1) };
}
function showNoteProblem(message) {
  noteElement("note-problem").textContent = message;
  noteElement("note-problem").hidden = !message;
}
async function noteAnswer(response) {
  if (!response.ok)
    throw new Error((await response.text()).trim() || response.statusText);
  return response;
}
/** Headings get the names that links within Markdown documents use. */
function nameNoteHeadings(element) {
  const used = new Map();
  for (const heading of element.querySelectorAll("h1, h2, h3, h4, h5, h6")) {
    const name = heading.textContent
      .trim()
      .toLowerCase()
      .replace(/[^\p{L}\p{N}\p{M}_ -]/gu, "")
      .replace(/ /g, "-");
    const count = used.get(name) || 0;
    used.set(name, count + 1);
    heading.id = count ? name + "-" + count : name;
  }
}
function scrollToNoteHeading(heading) {
  const main = noteElement("note-main");
  if (heading) document.getElementById(heading)?.scrollIntoView();
  else main.scrollTop = 0;
}
function noteTable(text, delimiter) {
  const rows = parseDelimited(text, delimiter);
  const table = document.createElement("table");
  // More rows than this take a browser long to lay out.
  const limit = 2000;
  rows.slice(0, limit).forEach((row, index) => {
    const line = table.insertRow();
    for (const cell of row) {
      const element = document.createElement(index ? "td" : "th");
      element.textContent = cell;
      line.append(element);
    }
  });
  const article = document.createElement("article");
  article.append(table);
  if (rows.length > limit) {
    const more = document.createElement("p");
    more.textContent =
      "The first " +
      limit +
      " of " +
      rows.length +
      " rows. Download the file for the rest.";
    article.append(more);
  }
  return article;
}
function noteMedia(tag, path) {
  const media = document.createElement(tag);
  media.src = noteFileURL(path);
  if (tag === "img") media.alt = path;
  else media.controls = true;
  const figure = document.createElement("figure");
  figure.append(media);
  return figure;
}
/** Draws a file of the document; HTML and PDF fill the page in a frame. */
async function drawNoteFile(path) {
  const kind = noteKind(path);
  if (kind === "html") {
    const frame = document.createElement("iframe");
    frame.setAttribute("sandbox", "allow-scripts allow-forms allow-downloads");
    frame.referrerPolicy = "no-referrer";
    frame.title = path;
    frame.src = noteFileURL(path);
    return frame;
  }
  if (kind === "pdf") {
    const holder = document.createElement("div");
    holder.className = "note-pdf";
    holder.innerHTML = pdfPreviewMarkup(noteFileURL(path), path, "");
    return holder;
  }
  if (kind === "image") return noteMedia("img", path);
  if (kind === "audio" || kind === "video") return noteMedia(kind, path);
  const response = await noteAnswer(await fetch(noteFileURL(path)));
  const text = await response.text();
  if (kind === "table")
    return noteTable(text, noteExtension(path) === "tsv" ? "\t" : ",");
  const article = document.createElement("article");
  if (kind === "markdown") {
    article.className = "note-body";
    article.innerHTML = renderMarkdown(text, {
      image: (target) => {
        const found = resolveNotePath(path, target).path;
        return found && noteFileURL(found);
      },
      page: (target) => {
        const found = resolveNotePath(path, target);
        return (
          found.path &&
          "#" +
            encodeNotePath(found.path) +
            (found.heading ? "#" + found.heading : "")
        );
      },
    });
    nameNoteHeadings(article);
  } else if (text.includes("\0")) {
    article.textContent = path + " is not text. Download it to open it.";
  } else {
    const code = document.createElement("pre");
    code.textContent = text;
    article.append(code);
  }
  return article;
}
function markNoteFile(path) {
  noteShown = path;
  for (const link of noteElement("note-files-list").children)
    if (link.dataset.path === path) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  const download = /** @type {HTMLAnchorElement} */ (
    noteElement("note-download")
  );
  download.href = noteFileURL(path) + "?download=1";
  download.hidden = false;
}
async function showNoteFile() {
  const address = noteAddress();
  const path = address.path || noteDocument.entry;
  if (path === noteShown) {
    scrollToNoteHeading(address.heading);
    return;
  }
  const showing = ++noteShowings;
  if (!noteHas(path)) {
    showNoteProblem(path + " is not in this note.");
    return;
  }
  try {
    const drawn = await drawNoteFile(path);
    if (showing !== noteShowings) return;
    showNoteProblem("");
    noteElement("note-main").replaceChildren(drawn);
    markNoteFile(path);
    scrollToNoteHeading(address.heading);
  } catch (error) {
    if (showing === noteShowings)
      showNoteProblem("Could not show " + path + ": " + error.message);
  }
}
// A page in the frame says which page it is and asks for links to be opened.
// What it says is the document's, not rotari's.
function hearNoteFrame(event) {
  const frame = noteElement("note-main").querySelector("iframe");
  const message = event.data;
  if (!frame || event.source !== frame.contentWindow || !message) return;
  let url;
  try {
    url = new URL(message.url);
  } catch {
    return;
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") return;
  const base = location.origin + noteDocument.base;
  let path = "";
  if (url.href.startsWith(base)) {
    try {
      path = decodeURIComponent((url.origin + url.pathname).slice(base.length));
    } catch {
      return;
    }
    if (!path || path.endsWith("/")) path += "index.html";
  }
  if (message.rotariNote === "shown" && path && noteHas(path)) {
    if (path === noteShown) return;
    markNoteFile(path);
    history.replaceState(null, "", "#" + encodeNotePath(path));
  } else if (message.rotariNote === "open") {
    if (path) location.hash = encodeNotePath(path);
    // Only a click may open a window, so a page cannot open them by itself.
    else if (navigator.userActivation?.isActive !== false)
      window.open(url.href, "_blank", "noopener,noreferrer");
  }
}
function listNoteFiles() {
  const list = noteElement("note-files-list");
  list.replaceChildren(
    ...noteDocument.files.map((file) => {
      const link = document.createElement("a");
      link.href = "#" + encodeNotePath(file.path);
      link.dataset.path = file.path;
      link.textContent = file.path;
      return link;
    }),
  );
  noteElement("note-files-count").textContent =
    noteDocument.files.length + " files";
  noteElement("note-files").hidden = noteDocument.files.length < 2;
}
/** The page the note is on, as titles name it: a project, or a run after its project. */
function notePageName() {
  if (notePage === "/") return "All projects";
  const [kind, project, view, run, ...rest] = notePage.split("/");
  if (kind === "project" && project) {
    if (!view) return project;
    if (view === "run" && run && !rest.length) return project + " / " + run;
  }
  return notePage;
}
function showNoteHead(note, revisions, shown) {
  document.title =
    (shown.title || "Note") + " · " + notePageName() + " · rotari";
  noteElement("note-title").textContent = shown.title || "Note";
  noteElement("note-meta").textContent = new Date(
    shown.at || note.updated_at,
  ).toLocaleString();
  const select = /** @type {HTMLSelectElement} */ (
    noteElement("note-revision")
  );
  for (const revision of [...revisions].reverse())
    select.add(
      new Option(
        revision.revision === revisions.length
          ? revision.revision + " (now)"
          : String(revision.revision),
        String(revision.revision),
      ),
    );
  select.value = String(shown.revision);
  noteElement("note-revision-label").hidden = revisions.length < 2;
  select.addEventListener("change", () => {
    const query = new URLSearchParams({ page: notePage, id: note.id });
    if (Number(select.value) !== revisions.length)
      query.set("revision", select.value);
    location.search = query.toString();
  });
}
function noteAppDetails(command, directory, who) {
  const details = document.createElement("dl");
  for (const [name, value] of [
    ["Command", command],
    ["Directory", directory],
    ["Runs as", who],
  ]) {
    if (!value) continue;
    const term = document.createElement("dt");
    term.textContent = name;
    const shown = document.createElement("dd");
    const text = document.createElement(name === "Command" ? "pre" : "span");
    text.textContent = value;
    shown.append(text);
    details.append(term, shown);
  }
  return details;
}
function noteAppLine(text, className = "") {
  const line = document.createElement("p");
  line.className = className;
  line.textContent = text;
  return line;
}
function noteAppButton(label, action) {
  const button = document.createElement("button");
  button.type = "button";
  button.textContent = label;
  button.addEventListener("click", async () => {
    button.disabled = true;
    try {
      await action();
    } catch (error) {
      showNoteProblem(error.message);
      button.disabled = false;
    }
  });
  return button;
}
async function noteLaunchAnswer(response) {
  const body = await response
    .json()
    .catch(() => ({ error: "HTTP " + response.status }));
  if (!response.ok)
    throw new Error([body.error, body.hint].filter(Boolean).join(" "));
  return body;
}
function postNote(path, body) {
  return fetch(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  }).then(noteLaunchAnswer);
}
/** Shows the app with what may be done with it: start it, or say why not. */
async function showNoteApp(ended) {
  const query = new URLSearchParams({
    page: notePage,
    id: noteQuery.get("id") || "",
  });
  const app = await fetch("../api/note-app?" + query).then(noteLaunchAnswer);
  if (app.launch) return followNoteApp(app.launch);
  const panel = document.createElement("article");
  panel.className = "note-app";
  panel.append(...(ended || []));
  if (app.reason) panel.append(noteAppLine(app.reason, "note-app-reason"));
  if (app.hint) panel.append(noteAppLine(app.hint));
  if (!app.reason)
    panel.append(
      noteAppLine(
        "This note holds an app. Starting it runs this command, which can do whatever you can on this host:",
      ),
    );
  panel.append(
    noteAppDetails(app.command, app.directory, app.user + "@" + app.host),
  );
  if (!app.reason)
    panel.append(
      noteAppButton("Start app", async () => {
        showNoteProblem("");
        await followNoteApp(
          await postNote("../api/note-app", {
            page: notePage,
            id: query.get("id"),
            revision: app.revision,
          }),
        );
      }),
    );
  noteElement("note-main").replaceChildren(panel);
}
/** Waits for a started app, shows it while it runs, and says how it ended. */
async function followNoteApp(launch) {
  const main = noteElement("note-main");
  const open = /** @type {HTMLAnchorElement} */ (noteElement("note-app-open"));
  const stop = noteAppButton("Stop app", () =>
    postNote("../api/launch-stop", { id: launch.id }),
  );
  noteElement("note-app-stop").replaceChildren(stop);
  let drawn = "";
  while (["starting", "running", "stopping"].includes(launch.state)) {
    if (launch.state !== drawn) {
      drawn = launch.state;
      open.hidden = drawn !== "running";
      if (drawn === "running") {
        open.href = launch.base_path + "/";
        const frame = document.createElement("iframe");
        frame.title = launch.name;
        frame.src = open.href;
        main.replaceChildren(frame);
      } else if (drawn === "starting") {
        const panel = document.createElement("article");
        panel.className = "note-app";
        panel.append(
          noteAppLine("Starting the app; waiting for it to answer..."),
          noteAppDetails(launch.command, launch.cwd, ""),
        );
        main.replaceChildren(panel);
      }
    }
    await new Promise((resolve) =>
      setTimeout(resolve, drawn === "running" ? 2000 : 300),
    );
    try {
      const { launches } =
        await fetch("../api/launches").then(noteLaunchAnswer);
      launch = launches.find((item) => item.id === launch.id) || {
        ...launch,
        state: "gone",
      };
      showNoteProblem("");
    } catch (error) {
      // The server may answer again; the app is where it was.
      showNoteProblem("Cannot follow the app: " + error.message);
    }
  }
  open.hidden = true;
  noteElement("note-app-stop").replaceChildren();
  const ended = [
    noteAppLine(
      launch.state === "stopped"
        ? "The app was stopped."
        : "The app ended: " +
            (launch.error ||
              (launch.signal
                ? "signal " + launch.signal
                : "exit " + (launch.exit_code ?? "unknown"))),
      "note-app-reason",
    ),
  ];
  const log = await fetch(
    "../api/launch-log?" + new URLSearchParams({ id: launch.id, from: "end" }),
  )
    .then(noteLaunchAnswer)
    .catch(() => null);
  if (log?.text && launch.state !== "stopped") {
    const output = document.createElement("pre");
    output.className = "note-app-log";
    output.textContent = log.text;
    ended.push(output);
  }
  await showNoteApp(ended);
}
/** The tabs this page is in (view_tabs.js), or null on a page of its own. */
function noteTabs() {
  try {
    return (window.parent !== window && window.parent.rotariViews) || null;
  } catch {
    return null;
  }
}
// In a tab, the page the note is on is the first tab, not this one. A click with a
// modifier stays the browser's.
function goBackFromNote(event) {
  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
  if (noteTabs()?.showPage(event.currentTarget.href)) event.preventDefault();
}
// A tab stays open while the note is updated, and its link shows the same tab again.
// So each time the page is looked at, it asks whether what it shows is still the note,
// and says so rather than reload under the reader. A check that fails changes nothing
// on screen, and the next look asks again.
async function checkNoteIsCurrent(query, revision) {
  if (document.visibilityState !== "visible") return;
  try {
    const response = await fetch("../api/notes?" + query);
    if (!response.ok) return;
    const { note } = await response.json();
    noteElement("note-newer").hidden = note.revision === revision;
  } catch {}
}
function watchNote(query, revision) {
  const check = () => checkNoteIsCurrent(query, revision);
  addEventListener("focus", check);
  document.addEventListener("visibilitychange", check);
  noteElement("note-newer-show").addEventListener("click", () =>
    location.reload(),
  );
}
async function openNote() {
  const back = /** @type {HTMLAnchorElement} */ (noteElement("note-back"));
  back.href =
    "../" + (notePage === "/" ? "projects/" : encodeNotePath(notePage));
  back.textContent = "‹ " + (notePage === "/" ? "All projects" : notePage);
  back.hidden = false;
  back.addEventListener("click", goBackFromNote);
  try {
    const query = new URLSearchParams({
      page: notePage,
      id: noteQuery.get("id") || "",
    });
    const response = await noteAnswer(await fetch("../api/notes?" + query));
    const { note, revisions } = await response.json();
    const wanted = Number(noteQuery.get("revision") || revisions.length);
    const shown = revisions[wanted - 1];
    if (!shown)
      throw new Error("It has revisions 1 to " + revisions.length + ".");
    showNoteHead(note, revisions, shown);
    // An earlier revision, asked for by its number, stays what it was.
    if (!noteQuery.has("revision"))
      watchNote(query.toString(), revisions.length);
    const summary = noteElement("note-summary");
    summary.innerHTML = renderMarkdown(shown.text);
    if (shown.url) {
      const link = document.createElement("a");
      link.href = shown.url;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      link.textContent = shown.url;
      summary.append(link);
    }
    summary.hidden = !summary.childNodes.length;
    if (shown.app) {
      if (shown.revision === revisions.length) return await showNoteApp();
      const panel = document.createElement("article");
      panel.className = "note-app";
      panel.append(
        noteAppLine("Only the app of the note as it is now can be started."),
        noteAppDetails(shellLine(shown.app.command), shown.app.directory, ""),
      );
      noteElement("note-main").replaceChildren(panel);
      return;
    }
    if (!shown.document) {
      document.body.classList.add("note-only-text");
      return;
    }
    query.set("revision", String(shown.revision));
    noteDocument = await (
      await noteAnswer(await fetch("../api/note-document?" + query))
    ).json();
    listNoteFiles();
    addEventListener("hashchange", showNoteFile);
    addEventListener("message", hearNoteFrame);
    noteElement("note-files-list").addEventListener("click", () =>
      noteElement("note-files").removeAttribute("open"),
    );
    await showNoteFile();
  } catch (error) {
    showNoteProblem("Could not open this note: " + error.message);
  }
}
openNote();
