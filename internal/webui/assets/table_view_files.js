// Making, renaming, moving, and deleting the files of a directory the Table viewer shows,
// where the server offers it (editingOffered). A path here is an entry's path inside the
// source's directory, the topmost the viewer shows, whichever directory of it the page is on.
"use strict";

// topSource is the source's query without the place inside it.
function topSource() {
  const query = new URLSearchParams(sourceQuery);
  query.delete("child");
  return query.toString();
}

function entryName(path) {
  return path.slice(path.lastIndexOf("/") + 1);
}

function entryFolder(path) {
  return path.includes("/") ? path.slice(0, path.lastIndexOf("/")) : "";
}

function joinEntry(folder, name) {
  return folder ? folder + "/" + name : name;
}

function isOrIsIn(path, entry) {
  return path === entry || path.startsWith(entry + "/");
}

// changeFile asks the server for one change, and throws its refusal.
async function changeFile(change) {
  const response = await fetch(apiURL("api/files", {}, topSource()), {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(change),
  });
  const body = await response.text();
  if (!response.ok) throw new Error(body.trim() || "HTTP " + response.status);
}

// tabEntry is the path of the file a tab shows, or null for one outside the source's
// directory, or that the tab names in another way.
function tabEntry(media) {
  if (["notice", "histogram"].includes(media.kind)) return null;
  const query = new URLSearchParams(media.source);
  const child = query.get("child") || "";
  query.delete("child");
  if (query.toString() !== topSource() || media.ref.startsWith("/"))
    return null;
  // A directory's page gives the whole path (placeMedia). A file's page names itself, and
  // what its cells name, from its own directory.
  if (!media.base && (!child || media.path !== media.ref)) return media.path;
  return !media.base || media.base === "file"
    ? joinEntry(entryFolder(child), media.ref)
    : null;
}

// tabsOn are the open tabs of an entry, or of what is in it, with their panes.
function tabsOn(entry) {
  return allPanes().flatMap((pane) =>
    pane.tabs
      .filter((tab) => {
        const shown = tabEntry(tab.media);
        return shown !== null && isOrIsIn(shown, entry);
      })
      .map((tab) => ({ pane, tab })),
  );
}

// retargetTab shows a moved file in the tab it was open in. Its row is another now, so
// the tab no longer follows the table.
function retargetTab(tab, path) {
  const here = currentChild();
  const inside = !here || path.startsWith(here + "/");
  const view = tabViews.get(tab.id);
  if (view) view.dispose();
  tabViews.delete(tab.id);
  const media = Object.assign({}, tab.media, {
    source:
      info.kind === "directory" && inside
        ? sourceQuery.toString()
        : topSource(),
    ref:
      info.kind === "directory" && inside && here
        ? path.slice(here.length + 1)
        : path,
    path,
  });
  delete media.base;
  delete media.origin;
  delete media.url;
  if (media.kind === "markdown") media.kind = "text";
  tab.media = media;
}

// showRefusal says why a change was not made: by the table, or in a dialog on a page whose
// table, and the place for errors with it, is hidden.
function showRefusal(message) {
  if (document.querySelector(".tv-table-area").hidden) alert(message);
  else showError(message);
}

function fileStatus(message) {
  const status = document.getElementById("tv-file-status");
  if (status) status.textContent = message;
}

// showEntry makes the row of an entry of this directory current, if the page has it.
function showEntry(path) {
  const row =
    rows &&
    rows.rows.find(
      (row) => childOf(row.directory || row.cells[0] || "") === path,
    );
  if (row) setCurrentRow(row);
}

// moveExpanded keeps a renamed directory expanded, and forgets one that went elsewhere.
function moveExpanded(from, to) {
  view.expanded = view.expanded.flatMap((directory) => {
    const path = childOf(directory);
    if (!isOrIsIn(path, from)) return [directory];
    if (to === null || entryFolder(from) !== entryFolder(to)) return [];
    const moved = to + path.slice(from.length);
    const here = currentChild();
    return [here ? moved.slice(here.length + 1) : moved];
  });
}

// showInstead puts another entry on this page in place of the one it shows, which is gone.
function showInstead(path) {
  history.replaceState(null, "", childURL(path));
  sourceQuery = new URLSearchParams(location.search);
  readView();
  return loadSource();
}

async function makeEntry(op) {
  const kind = op === "mkdir" ? "folder" : "file";
  const folder = currentChild();
  const name = prompt(
    "Name of the new " + kind + " in " + (folder || rootName()) + ":",
    "",
  );
  if (!name) return;
  const path = joinEntry(folder, name);
  try {
    await changeFile({ op, path });
  } catch (error) {
    showRefusal("Cannot make " + name + ": " + error.message);
    return;
  }
  await loadRows();
  fileStatus("Made " + name);
  showEntry(path);
  if (op === "mkdir") return;
  noteActiveWindow();
  openMedia({ kind: "text", ref: name });
  showPanes();
  tabViews.get(activePane().current).startEdit();
}

async function renameEntry(path) {
  const name = prompt("New name for " + path + ":", entryName(path));
  if (!name || name === entryName(path)) return;
  await moveEntry(path, joinEntry(entryFolder(path), name), "rename");
}

async function moveEntryToFolder(path) {
  const given = prompt(
    "Move " +
      path +
      " to which folder? Give its path inside " +
      rootName() +
      ", or nothing for the top:",
    entryFolder(path),
  );
  if (given === null) return;
  const folder = given.trim().replace(/^(\.?\/)+|\/+$|^\.$/g, "");
  if (folder === entryFolder(path)) return;
  await moveEntry(path, joinEntry(folder, entryName(path)), "move");
}

async function moveEntry(from, to, verb) {
  const open = tabsOn(from);
  const unsaved = unsavedNames(open.map(({ tab }) => tab));
  if (unsaved.length) {
    showRefusal(
      "Save or drop the changes to " +
        unsaved.join(", ") +
        " before you " +
        verb +
        " it.",
    );
    return;
  }
  try {
    await changeFile({ op: "move", path: from, to });
  } catch (error) {
    showRefusal("Cannot " + verb + " " + from + ": " + error.message);
    return;
  }
  const places = open.map(({ pane, tab }) => ({
    pane,
    tab,
    path: to + tabEntry(tab.media).slice(from.length),
  }));
  if (isOrIsIn(currentChild(), from)) {
    // The file's own page opens it again.
    places
      .filter((place) => place.path === to)
      .forEach(({ pane, tab }) => closeTab(pane, tab.id));
    await showInstead(to + currentChild().slice(from.length));
  } else {
    moveExpanded(from, to);
    await loadRows();
  }
  places
    .filter(({ pane, tab }) => pane.tabs.includes(tab))
    .forEach(({ tab, path }) => retargetTab(tab, path));
  renderPanes();
  fileStatus(
    verb === "rename"
      ? "Renamed to " + entryName(to)
      : "Moved to " + (entryFolder(to) || rootName()),
  );
  showEntry(to);
}

// heldBy says how much a directory holds directly; its depth is not walked.
async function heldBy(path) {
  try {
    const listed = await fetchJSON(
      apiURL("api/rows", { child: path, view: "files", limit: 1 }, topSource()),
    );
    return listed.total === 1
      ? "the 1 entry in it"
      : "the " + formatCount(listed.total) + " entries in it";
  } catch {
    return "what it holds";
  }
}

async function deleteEntry(path, directory) {
  const open = tabsOn(path);
  const unsaved = unsavedNames(open.map(({ tab }) => tab));
  const question =
    (directory
      ? "Delete the folder " +
        path +
        ", " +
        (await heldBy(path)) +
        ", and everything below?"
      : "Delete " + path + "?") +
    (unsaved.length
      ? " The unsaved changes to " + unsaved.join(", ") + " go too."
      : "") +
    " This cannot be undone.";
  if (!confirm(question)) return;
  try {
    await changeFile({ op: "delete", path });
  } catch (error) {
    showRefusal("Cannot delete " + path + ": " + error.message);
    // A folder may be partly gone.
    if (info.kind === "directory") loadRows({ keepOnFailure: true });
    return;
  }
  open.forEach(({ pane, tab }) => closeTab(pane, tab.id));
  if (isOrIsIn(currentChild(), path)) {
    await showInstead(entryFolder(path));
  } else {
    moveExpanded(path, null);
    await loadRows();
  }
  fileStatus("Deleted " + path);
}

// entryMenuButton opens the menu of what can be done with an entry, or is null where files
// are not changed.
function entryMenuButton(path, directory) {
  if (!editingOffered()) return null;
  return el(
    "button",
    {
      type: "button",
      className: "tv-entry-menu-button",
      title: "Rename, move, or delete",
      "aria-label": "Rename, move, or delete " + path,
      "aria-haspopup": "menu",
      onclick: (event) => openEntryMenu(event.currentTarget, path, directory),
    },
    "⋯",
  );
}

function openEntryMenu(button, path, directory) {
  document.getElementById("tv-entry-menu")?.remove();
  const close = () => {
    menu.remove();
    document.removeEventListener("pointerdown", outside, true);
    window.removeEventListener("scroll", scrolled, true);
  };
  const outside = (event) => {
    if (!menu.contains(event.target)) close();
  };
  // The menu stays where it opened, so it closes once its button has moved. The
  // event of a scroll from before it opened, such as one by typing, can come late.
  const scrolled = () => {
    const now = button.getBoundingClientRect();
    if (now.left !== at.left || now.top !== at.top) close();
  };
  const item = (label, run) =>
    el(
      "button",
      {
        type: "button",
        role: "menuitem",
        onclick: () => {
          close();
          run();
        },
      },
      label,
    );
  const menu = el(
    "div",
    { id: "tv-entry-menu", className: "tv-entry-menu", role: "menu" },
    item("Rename…", () => renameEntry(path)),
    item("Move…", () => moveEntryToFolder(path)),
    item("Delete…", () => deleteEntry(path, directory)),
  );
  menu.addEventListener("keydown", (event) => {
    event.stopPropagation();
    const items = [...menu.children];
    const at = items.indexOf(document.activeElement);
    if (event.key === "Escape" || event.key === "Tab") {
      event.preventDefault();
      close();
      button.focus();
    } else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      const step = event.key === "ArrowDown" ? 1 : items.length - 1;
      items[(at + step) % items.length].focus();
    }
  });
  document.body.append(menu);
  // Over the table, whose own scrolling would cut it off.
  const at = button.getBoundingClientRect();
  menu.style.left =
    Math.max(0, Math.min(at.left, window.innerWidth - menu.offsetWidth)) + "px";
  menu.style.top =
    (at.bottom + menu.offsetHeight > window.innerHeight
      ? Math.max(0, at.top - menu.offsetHeight)
      : at.bottom) + "px";
  menu.firstChild.focus();
  document.addEventListener("pointerdown", outside, true);
  window.addEventListener("scroll", scrolled, true);
}

// makeEntryButtons are the toolbar's, and where the last change is told.
function makeEntryButtons() {
  if (!editingOffered()) return [];
  const button = (label, op) =>
    el("button", { type: "button", onclick: () => makeEntry(op) }, label);
  return [
    button("New file", "create"),
    button("New folder", "mkdir"),
    el("span", { id: "tv-file-status", className: "tv-muted", role: "status" }),
  ];
}

// entryKey handles the keys for the current row's entry, and says whether it did.
function entryKey(event, row) {
  if (!editingOffered() || info.kind !== "directory") return false;
  if (view.listing !== "files" || !row) return false;
  const path = childOf(row.directory || row.cells[0]);
  if (event.key === "F2") renameEntry(path);
  else if (event.key === "Delete") deleteEntry(path, !!row.directory);
  else return false;
  return true;
}
