// Sticky notes: free-form reminders pinned to the Web UI page they were
// written on, kept by the server in the page's basedir (/api/stickies). The
// Stickies menu counts and lists the notes of every registered basedir, and
// the sidebar marks the links into each of them.
const stickyColors = ["yellow", "pink", "green", "blue", "orange"];
// [basedir ID, page key] pairs; the key of the old list of page keys alone
// is not read, since it cannot tell basedirs apart.
const stickiesHiddenKey = "rotari-stickies-hidden";
const stickySaveDelayMs = 600;
const stickyRefreshMs = 10000;
let stickyPage = "";
/** @type {{id: string, text: string, color: string, x: number, y: number, width?: number, height?: number, created_at?: string, updated_at?: string}[]} */
let stickyNotes = [];
// The IDs of the notes this browser has seen on stickyPage. A save sends them
// so the server keeps the notes put on the page since (by `rotari sticky` or
// another browser) rather than dropping them.
/** @type {Set<string>} */
let stickySeen = new Set();
let stickySaveTimer = 0;
// Saves wait here and go to the server one at a time, in order, so each
// sends the update times the server gave for the one before it: a save that
// sends an older update time for a note keeps the note's stored text and
// colour (see WEB-71). A save with `remove` reads the page's notes when its
// turn comes and saves them without that note.
/** @type {{basedirID: string, page: string, notes: {id: string, text: string, color: string, x: number, y: number, width?: number, height?: number, created_at?: string, updated_at?: string}[], seen: Set<string>, remove: string, shown: boolean, done: ((message: string) => void)[]}[]} */
let stickySaveQueue = [];
let stickySaving = false;
/** @type {{notes: {id: string, text: string, color: string}[], basedirID: string, page: string} | null} */
let stickySaveSending = null;
// How many saves have been answered, so a refresh read while one was on its
// way is not taken for newer than what it answered.
let stickySavesDone = 0;
// Whether a note is being dragged or resized, which a new rendering of the
// notes would cut short.
let stickyDragging = false;
// The notes of every page that has notes, by basedir ID and then page key.
/** @type {Map<string, Map<string, {text: string, color: string}[]>>} */
let stickyBasedirs = new Map();
// The registered basedirs as the last list of every basedir's notes gave
// them, with their errors; null until it has been read, or when it could not
// be.
/** @type {{id: string, path: string, parent: string, name: string, current: boolean, error?: string}[] | null} */
let stickyBasedirEntries = null;
// Whether the last attempt to read them failed.
let stickyBasedirsUnread = false;
/** The ID of the server's own basedir, which links without a mount open. */
function stickyCurrentBasedirID() {
  return (
    registeredBasedirs.find((item) => item.current)?.id ||
    stickyBasedirEntries?.find((item) => item.current)?.id ||
    ""
  );
}
/** The ID of the basedir this page belongs to, which keeps its notes. */
function stickyHomeBasedirID() {
  return mountedBasedirID || stickyCurrentBasedirID();
}
/** The path of /api/stickies in a basedir, mounted unless it is the page's. */
function stickiesAPI(basedirID, query = "") {
  const mount =
    basedirID === stickyHomeBasedirID()
      ? ""
      : "/_basedir/" + encodeURIComponent(basedirID);
  return mount + "/api/stickies" + query;
}
function setStickyBasedirs(entries) {
  stickyBasedirEntries = entries;
  stickyBasedirs = new Map(
    entries.map((entry) => [
      entry.id,
      new Map((entry.pages || []).map((page) => [page.page, page.notes || []])),
    ]),
  );
  markSidebarStickies();
  updateStickiesCount();
}
function setStickyPageNotes(basedirID, page, notes) {
  let pages = stickyBasedirs.get(basedirID);
  if (!pages) {
    pages = new Map();
    stickyBasedirs.set(basedirID, pages);
  }
  if (notes.length) pages.set(page, notes);
  else pages.delete(page);
  markSidebarStickies();
  updateStickiesCount();
}
// The Stickies button counts the notes of every basedir once their list has
// been read, and says so when it could not be.
function updateStickiesCount() {
  const button = document.getElementById("stickies-button");
  if (!button) return;
  if (!stickyBasedirEntries) {
    if (!stickyBasedirsUnread) return;
    button.textContent = "Stickies (?)";
    button.title = "Could not read the sticky notes of the registered basedirs";
    return;
  }
  let count = 0;
  let basedirs = 0;
  for (const pages of stickyBasedirs.values()) {
    let notes = 0;
    for (const items of pages.values()) notes += items.length;
    count += notes;
    if (notes) basedirs++;
  }
  const unread = stickyBasedirEntries.filter((entry) => entry.error).length;
  button.textContent = "Stickies (" + count + (unread ? "+?" : "") + ")";
  button.title =
    count +
    (count === 1 ? " sticky note" : " sticky notes") +
    " in " +
    basedirs +
    (basedirs === 1 ? " basedir" : " basedirs") +
    (unread
      ? "; the notes of " +
        unread +
        (unread === 1 ? " basedir" : " basedirs") +
        " could not be read"
      : "");
}
/**
 * The basedir ID and page key a sidebar link opens. A link with a
 * /_basedir/ID mount opens that basedir; one without opens the server's own
 * basedir, except a link of the application page that does not switch
 * basedirs, which applyBasedirLinks mounts in the page's basedir.
 */
function stickySidebarTarget(link) {
  const parts = new URL(link.href, location.origin).pathname
    .split("/")
    .filter(Boolean);
  let id;
  if (parts[0] === "_basedir") {
    id = decodeURIComponent(parts[1] || "");
    parts.splice(0, 2);
  } else if (
    link.classList.contains("basedir-switch") ||
    typeof applyBasedirLinks !== "function"
  ) {
    id = stickyCurrentBasedirID();
  } else {
    id = stickyHomeBasedirID();
  }
  return { id, key: stickyKeyOfParts(parts) };
}
// Marks the sidebar links of pages that have notes, in any basedir, with a
// dot in the colour of the first note, and the links of their parents (a
// project whose run has a note) with a faint one. A collapsed basedir shows
// only its own link, which is marked for the notes on its home page. The
// application page draws its sidebar again on each refresh, so it calls this
// after every render.
function markSidebarStickies() {
  const sidebar = document.querySelector(".sidebar");
  if (!sidebar) return;
  /** @type {Map<string, Set<string>>} */
  const parents = new Map();
  for (const [id, pages] of stickyBasedirs) {
    const below = new Set();
    for (const [page, notes] of pages) {
      const parts = page.split("/");
      if (notes.length && page !== "/")
        for (let length = 1; length < parts.length; length++)
          below.add(parts.slice(0, length).join("/"));
    }
    parents.set(id, below);
  }
  for (const link of sidebar.querySelectorAll("a[href]")) {
    link.querySelector(".sticky-pin")?.remove();
    // The logo links to the home page, which has its own link below it.
    if (link.classList.contains("sidebar-brand")) continue;
    const { id, key } = stickySidebarTarget(link);
    const notes = stickyBasedirs.get(id)?.get(key) || [];
    if (!notes.length && !parents.get(id)?.has(key)) continue;
    const pin = document.createElement("span");
    if (notes.length) {
      pin.className = "sticky-pin sticky-pin-" + notes[0].color;
      pin.title =
        stickySnippet(notes[0].text) +
        (notes.length > 1 ? " (+" + (notes.length - 1) + " more)" : "");
    } else {
      pin.className = "sticky-pin sticky-pin-below";
      pin.title = "Sticky notes on pages below";
    }
    link.appendChild(pin);
  }
}
// Reads the notes of every registered basedir for the count, the list, and
// the sidebar's marks. When they cannot be read, the count says so and the
// marks stay as they were.
async function loadStickyBasedirs() {
  const basedirID = stickyHomeBasedirID();
  const page = stickyPage;
  const savesDone = stickySavesDone;
  const data = await fetchWebJSON(stickiesAPI(basedirID, "?all_basedirs=1"));
  if (data) {
    stickyBasedirsUnread = false;
    setStickyBasedirs(data.basedirs || []);
    if (
      basedirID === stickyHomeBasedirID() &&
      page === stickyPage &&
      savesDone === stickySavesDone
    )
      refreshShownStickies(data.basedirs || []);
  } else {
    stickyBasedirsUnread = true;
    stickyBasedirEntries = null;
    updateStickiesCount();
  }
  return data;
}
// Takes into the notes on screen what changed on the server since this
// browser read them, such as a line added by `rotari stickies append`, and
// the notes put on the page since, such as by `rotari stickies add`. While
// this browser has changes of its own to save, it waits: their save answers
// with the same. A note whose last save failed stays on screen.
function refreshShownStickies(basedirs) {
  if (
    stickySaving ||
    stickySaveQueue.length ||
    stickySaveTimer ||
    stickyDragging
  )
    return;
  const entry = basedirs.find((item) => item.id === stickyHomeBasedirID());
  if (!entry || entry.error) return;
  const notes =
    (entry.pages || []).find((item) => item.page === stickyPage)?.notes || [];
  const savedIDs = new Set(notes.map((note) => note.id));
  let arrived = false;
  for (const note of notes) {
    const shown = stickyNotes.find((item) => item.id === note.id);
    if (!shown) {
      if (stickySeen.has(note.id)) continue;
      stickyNotes.push(note);
      stickySeen.add(note.id);
      arrived = true;
      continue;
    }
    // A note whose save failed keeps what was typed into it.
    if (
      !note.updated_at ||
      note.updated_at === shown.updated_at ||
      stickyCard(note.id)?.classList.contains("sticky-error")
    )
      continue;
    shown.text = note.text;
    shown.color = note.color;
    shown.updated_at = note.updated_at;
    showStickyCard(shown);
  }
  const removed = stickyNotes.filter(
    (note) =>
      !savedIDs.has(note.id) &&
      !stickyCard(note.id)?.classList.contains("sticky-error"),
  );
  if (removed.length) {
    const removedIDs = new Set(removed.map((note) => note.id));
    stickyNotes = stickyNotes.filter((note) => !removedIDs.has(note.id));
    for (const id of removedIDs) stickySeen.delete(id);
  }
  if (arrived || removed.length) renderStickies();
}
// stickyHomePageKey keeps the notes of Home, the live server's root, which
// belong to its own basedir like those of Activity; "/" stays a basedir's
// All projects page, wherever it is served.
const stickyHomePageKey = "home";
function stickyKeyOfParts(parts) {
  return parts[0] === "projects" && parts.length === 1
    ? "/"
    : parts.join("/") || "/";
}
function stickyPageKey() {
  return isHomePage() ? stickyHomePageKey : stickyKeyOfParts(pageParts());
}
/** Whether a basedir's page is the one shown, whose notes are on screen. */
function isShownStickyPage(basedirID, page) {
  return basedirID === stickyHomeBasedirID() && page === stickyPage;
}
/** The [basedir ID, page key] pairs whose notes this browser has hidden. */
function hiddenStickyPages() {
  try {
    const stored = JSON.parse(localStorage.getItem(stickiesHiddenKey) || "[]");
    return Array.isArray(stored)
      ? stored.filter(
          (item) =>
            Array.isArray(item) &&
            item.length === 2 &&
            item.every((part) => typeof part === "string"),
        )
      : [];
  } catch (error) {
    return [];
  }
}
function stickiesHidden() {
  const id = stickyHomeBasedirID();
  return hiddenStickyPages().some(
    ([basedir, page]) => basedir === id && page === stickyPage,
  );
}
function setStickiesHidden(hidden) {
  const id = stickyHomeBasedirID();
  const pages = hiddenStickyPages().filter(
    ([basedir, page]) => basedir !== id || page !== stickyPage,
  );
  if (hidden) pages.push([id, stickyPage]);
  localStorage.setItem(stickiesHiddenKey, JSON.stringify(pages));
}
function stickyLayer() {
  let layer = document.getElementById("sticky-layer");
  if (!layer) {
    layer = document.createElement("div");
    layer.id = "sticky-layer";
    document.body.appendChild(layer);
  }
  return layer;
}
function newStickyID() {
  return Date.now().toString(36) + Math.random().toString(36).slice(2, 8);
}
const stickyDefaultWidth = 220;
const stickyDefaultHeight = 160;
const stickyMinWidth = 120;
const stickyMinHeight = 80;
const stickyMaxSize = 2000;
function clampSticky(note) {
  note.x = Math.max(0, Math.min(note.x, window.innerWidth - 60));
  note.y = Math.max(0, Math.min(note.y, window.innerHeight - 40));
}
/** When a note's text or colour last changed, as the server last said. */
function stickyUpdatedAt(note) {
  return note.updated_at || note.created_at || "";
}
/** The same as a number to sort by; times with different offsets compare
 * right, unlike their text. */
function stickyUpdatedMs(note) {
  return Date.parse(stickyUpdatedAt(note)) || 0;
}
function showStickyTime(element, note) {
  const updated = stickyUpdatedAt(note);
  element.textContent = updated ? formatDateTime(updated) : "";
  element.title = updated
    ? "Last updated " +
      formatDateTime(updated) +
      (note.created_at ? ", created " + formatDateTime(note.created_at) : "")
    : "";
}
function stickyCard(id) {
  return document.querySelector('.sticky-note[data-sticky-id="' + id + '"]');
}
/** Shows a note's colour, text, and time again on its card, in place, so a
 * drag or the caret is not lost. */
function showStickyCard(note) {
  const element = stickyCard(note.id);
  if (!element) return;
  for (const color of stickyColors)
    element.classList.toggle("sticky-" + color, color === note.color);
  const body = element.querySelector(".sticky-text");
  if (body instanceof HTMLTextAreaElement && body.value !== note.text)
    body.value = note.text;
  const time = element.querySelector(".sticky-time");
  if (time instanceof HTMLElement) showStickyTime(time, note);
}
/**
 * Takes into a copy of a note what the server answered for the copy of it a
 * save sent: its update time and, when the server kept its own text and
 * colour because the save's copy was older, those. A copy that does not
 * come from the one sent is left alone.
 */
function adoptSavedSticky(note, sent, saved) {
  if ((note.updated_at || "") !== (sent.updated_at || "")) return false;
  if (saved.text !== sent.text || saved.color !== sent.color) {
    note.text = saved.text;
    note.color = saved.color;
  }
  note.updated_at = saved.updated_at;
  if (saved.created_at) note.created_at = saved.created_at;
  return true;
}
function stickyErrorOn(id, message) {
  const element = stickyCard(id);
  if (!element) return;
  element.classList.toggle("sticky-error", message !== "");
  element.title = message;
}
/**
 * Saves a page's notes as a client that has seen the notes in seen, after
 * the saves before it; with remove, the page's notes as the server has them
 * then, without that note. Resolves to an error message, or "" when saved.
 */
function saveStickies(basedirID, page, notes, seen, remove = "") {
  return new Promise((resolve) => {
    stickySaveQueue.push({
      basedirID,
      page,
      notes,
      seen: new Set(seen),
      remove,
      shown: false,
      done: [resolve],
    });
    runStickySaves();
  });
}
async function runStickySaves() {
  if (stickySaving) return;
  stickySaving = true;
  try {
    for (let save; (save = stickySaveQueue.shift());) {
      stickySaveSending = save;
      const message = await sendStickySave(save);
      stickySaveSending = null;
      stickySavesDone++;
      for (const done of save.done) done(message);
    }
  } finally {
    stickySaving = false;
    stickySaveSending = null;
  }
}
async function sendStickySave(save) {
  const { basedirID, page } = save;
  let { notes, seen } = save;
  if (save.remove) {
    const data = await fetchWebJSON(
      stickiesAPI(basedirID, "?page=" + encodeURIComponent(page)),
    );
    if (!data) return "Not deleted: could not read the notes of " + page;
    const current = data.notes || [];
    notes = current.filter((item) => item.id !== save.remove);
    seen = new Set(current.map((item) => item.id));
  }
  try {
    const sentSeen = new Set([...seen, ...notes.map((note) => note.id)]);
    const response = await fetch(stickiesAPI(basedirID), {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ page, notes, seen: [...sentSeen] }),
    });
    const text = await response.text();
    const message = response.ok ? "" : "Not saved: " + text.trim();
    if (isShownStickyPage(basedirID, page))
      for (const note of notes) stickyErrorOn(note.id, message);
    if (message) return message;
    const saved = JSON.parse(text).notes || [];
    setStickyPageNotes(basedirID, page, saved);
    const shownPage = isShownStickyPage(basedirID, page);
    if (shownPage) {
      const savedIDs = new Set(saved.map((note) => note.id));
      const removed = stickyNotes.filter(
        (note) => sentSeen.has(note.id) && !savedIDs.has(note.id),
      );
      if (removed.length) {
        const removedIDs = new Set(removed.map((note) => note.id));
        stickyNotes = stickyNotes.filter((note) => !removedIDs.has(note.id));
        for (const id of removedIDs) stickySeen.delete(id);
        renderStickies();
      }
    }
    // The server sets when a note was last updated, and keeps a note's text
    // and colour when they changed since this browser read it; the notes on
    // screen and the saves still to send take what it says.
    const sent = new Map(notes.map((note) => [note.id, note]));
    const waiting = stickySaveQueue
      .filter((item) => item.basedirID === basedirID && item.page === page)
      .flatMap((item) => item.notes);
    for (const note of saved) {
      const before = sent.get(note.id);
      if (!before) continue;
      for (const item of waiting)
        if (item.id === note.id) adoptSavedSticky(item, before, note);
      const shown = shownPage
        ? stickyNotes.find((item) => item.id === note.id)
        : undefined;
      if (shown && adoptSavedSticky(shown, before, note)) showStickyCard(shown);
    }
    if (shownPage) {
      const arrived = saved.filter(
        (note) =>
          !sentSeen.has(note.id) &&
          !stickyNotes.some((item) => item.id === note.id),
      );
      for (const note of arrived) {
        stickyNotes.push(note);
        stickySeen.add(note.id);
      }
      if (arrived.length) renderStickies();
    }
    return "";
  } catch (error) {
    const message = "Not saved: " + error;
    if (isShownStickyPage(basedirID, page))
      for (const note of notes) stickyErrorOn(note.id, message);
    return message;
  }
}
function flushStickySave() {
  if (!stickySaveTimer) return;
  clearTimeout(stickySaveTimer);
  stickySaveTimer = 0;
  const basedirID = stickyHomeBasedirID();
  const notes = stickyNotes.map((note) => ({ ...note }));
  // A newer copy of the notes on screen replaces one still waiting.
  const last = stickySaveQueue.at(-1);
  if (last?.shown && last.basedirID === basedirID && last.page === stickyPage) {
    last.notes = notes;
    for (const id of stickySeen) last.seen.add(id);
    return;
  }
  stickySaveQueue.push({
    basedirID,
    page: stickyPage,
    notes,
    seen: new Set(stickySeen),
    remove: "",
    shown: true,
    done: [],
  });
  runStickySaves();
}
// The page is going away and would not see the save on its way answered,
// so what waits behind it is sent at once. Without that answer, a note
// changed since that save would carry an update time it moves past, and lose
// the change, so it goes without one and is saved as sent.
function flushStickySavesNow() {
  flushStickySave();
  const sending = stickySaveSending;
  if (!sending) return;
  for (const save of stickySaveQueue.splice(0)) {
    if (save.basedirID === sending.basedirID && save.page === sending.page)
      save.notes = save.notes.map((note) => {
        const before = sending.notes.find((item) => item.id === note.id);
        return before &&
          (before.text !== note.text || before.color !== note.color)
          ? { ...note, updated_at: "" }
          : note;
      });
    sendStickySave(save);
  }
}
function scheduleStickySave() {
  clearTimeout(stickySaveTimer);
  stickySaveTimer = setTimeout(flushStickySave, stickySaveDelayMs);
}
function renderStickies() {
  const layer = stickyLayer();
  layer.hidden = stickiesHidden();
  const focused = document.activeElement;
  const focusedID = focused?.closest?.(".sticky-note")?.dataset.stickyId;
  layer.textContent = "";
  for (const note of stickyNotes) {
    clampSticky(note);
    const element = document.createElement("div");
    element.className = "sticky-note sticky-" + note.color;
    element.dataset.stickyId = note.id;
    element.style.left = note.x + "px";
    element.style.top = note.y + "px";
    element.style.width = (note.width || stickyDefaultWidth) + "px";
    element.style.height = (note.height || stickyDefaultHeight) + "px";
    const head = document.createElement("div");
    head.className = "sticky-head";
    const color = document.createElement("button");
    color.type = "button";
    color.className = "sticky-color";
    color.title = "Change color";
    color.setAttribute("aria-label", "Change sticky note color");
    color.addEventListener("click", () => {
      note.color =
        stickyColors[
          (stickyColors.indexOf(note.color) + 1) % stickyColors.length
        ];
      element.className = "sticky-note sticky-" + note.color;
      scheduleStickySave();
    });
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "sticky-remove";
    remove.title = "Delete sticky note";
    remove.setAttribute("aria-label", "Delete sticky note");
    remove.textContent = "×";
    remove.addEventListener("click", () => {
      stickyNotes = stickyNotes.filter((item) => item.id !== note.id);
      element.remove();
      removeStickyRow(note.id);
      scheduleStickySave();
      updateStickiesToggle();
    });
    const time = document.createElement("span");
    time.className = "sticky-time";
    showStickyTime(time, note);
    head.append(color, time, remove);
    const body = document.createElement("textarea");
    body.className = "sticky-text";
    body.value = note.text;
    body.maxLength = 4000;
    body.setAttribute("aria-label", "Sticky note");
    body.addEventListener("input", () => {
      note.text = body.value;
      scheduleStickySave();
    });
    head.addEventListener("pointerdown", (event) => {
      // The time is part of the bar the note is dragged by.
      if (
        (event.target !== head && event.target !== time) ||
        event.button !== 0
      )
        return;
      event.preventDefault();
      stickyDragging = true;
      head.setPointerCapture(event.pointerId);
      const startX = event.clientX - note.x;
      const startY = event.clientY - note.y;
      const move = (moveEvent) => {
        note.x = moveEvent.clientX - startX;
        note.y = moveEvent.clientY - startY;
        clampSticky(note);
        element.style.left = note.x + "px";
        element.style.top = note.y + "px";
      };
      const end = () => {
        head.removeEventListener("pointermove", move);
        head.removeEventListener("pointerup", end);
        head.removeEventListener("pointercancel", end);
        stickyDragging = false;
        scheduleStickySave();
      };
      head.addEventListener("pointermove", move);
      head.addEventListener("pointerup", end);
      head.addEventListener("pointercancel", end);
    });
    const grip = document.createElement("div");
    grip.className = "sticky-grip";
    grip.title = "Resize";
    grip.addEventListener("pointerdown", (event) => {
      if (event.button !== 0) return;
      event.preventDefault();
      stickyDragging = true;
      const startWidth = element.offsetWidth;
      const startHeight = element.offsetHeight;
      const startX = event.clientX;
      const startY = event.clientY;
      const move = (moveEvent) => {
        note.width = Math.round(
          Math.max(
            stickyMinWidth,
            Math.min(stickyMaxSize, startWidth + moveEvent.clientX - startX),
          ),
        );
        note.height = Math.round(
          Math.max(
            stickyMinHeight,
            Math.min(stickyMaxSize, startHeight + moveEvent.clientY - startY),
          ),
        );
        element.style.width = note.width + "px";
        element.style.height = note.height + "px";
      };
      // Listening on the window keeps the drag going when the pointer leaves
      // the grip or the note.
      const end = () => {
        window.removeEventListener("pointermove", move);
        window.removeEventListener("pointerup", end);
        window.removeEventListener("pointercancel", end);
        stickyDragging = false;
        scheduleStickySave();
      };
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", end);
      window.addEventListener("pointercancel", end);
    });
    element.append(head, body, grip);
    layer.appendChild(element);
    if (note.id === focusedID) body.focus();
  }
  updateStickiesToggle();
}
function updateStickiesToggle() {
  const toggle = document.getElementById("stickies-toggle");
  if (!toggle) return;
  toggle.disabled = stickyNotes.length === 0;
  toggle.textContent = stickiesHidden()
    ? "Show on this page"
    : "Hide on this page";
}
async function loadStickies() {
  const page = stickyPageKey();
  if (page === stickyPage) return;
  flushStickySave();
  stickyPage = page;
  stickyNotes = [];
  stickySeen = new Set();
  renderStickies();
  const data = await fetchWebJSON(
    "/api/stickies?page=" + encodeURIComponent(page),
  );
  if (page !== stickyPage || !data) return;
  stickyNotes = data.notes || [];
  stickySeen = new Set(stickyNotes.map((note) => note.id));
  setStickyPageNotes(stickyHomeBasedirID(), page, stickyNotes);
  renderStickies();
}
function addSticky() {
  setStickiesHidden(false);
  const offset = (stickyNotes.length % 8) * 24;
  const id = newStickyID();
  stickySeen.add(id);
  stickyNotes.push({
    id,
    text: "",
    color: stickyColors[stickyNotes.length % stickyColors.length],
    width: 0,
    height: 0,
    created_at: new Date().toISOString(),
    x: Math.max(16, window.innerWidth - 260) - offset,
    y: 80 + offset,
  });
  renderStickies();
  scheduleStickySave();
  document
    .querySelector(
      '.sticky-note[data-sticky-id="' + stickyNotes.at(-1).id + '"] textarea',
    )
    ?.focus();
}
function toggleStickies() {
  setStickiesHidden(!stickiesHidden());
  renderStickies();
}
/** The first characters of a note, on one line, for the list of all notes. */
function stickySnippet(text) {
  const line = text.replace(/\s+/g, " ").trim();
  if (!line) return "(empty)";
  return line.length > 24 ? line.slice(0, 24) + "…" : line;
}
function stickySearchText() {
  const input = /** @type {HTMLInputElement | null} */ (
    document.getElementById("stickies-search")
  );
  return input ? input.value.trim() : "";
}
/** The label of a basedir in the list of notes: its parent and name. */
function stickyBasedirLabel(entry) {
  return entry.parent
    ? entry.parent + "/" + entry.name
    : entry.name || entry.path;
}
/** The URL of a page of a basedir, as the sidebar links to it. */
function stickyPageURL(basedirID, page) {
  if (page === stickyHomePageKey && basedirID === stickyCurrentBasedirID())
    return "/";
  const path = page === "/" ? overviewPath() : "/" + page;
  if (basedirID === stickyHomeBasedirID()) return appURL(path);
  if (basedirID === stickyCurrentBasedirID()) return path;
  return "/_basedir/" + encodeURIComponent(basedirID) + path;
}
async function renderStickyList() {
  const list = document.getElementById("stickies-list");
  if (!list) return;
  flushStickySave();
  const query = stickySearchText();
  const data = query
    ? await fetchWebJSON(
        stickiesAPI(
          stickyHomeBasedirID(),
          "?all_basedirs=1&q=" + encodeURIComponent(query),
        ),
      )
    : await loadStickyBasedirs();
  // The answer of an older search must not replace that of a newer one.
  if (query !== stickySearchText()) return;
  list.textContent = "";
  const basedirs = data?.basedirs || [];
  const entries = [];
  for (const basedir of basedirs)
    for (const entry of basedir.pages || [])
      for (const note of entry.notes || [])
        entries.push({ basedir, page: entry.page, note });
  entries.sort((a, b) => stickyUpdatedMs(b.note) - stickyUpdatedMs(a.note));
  for (const basedir of basedirs) {
    if (!basedir.error) continue;
    const failed = document.createElement("div");
    failed.className = "stickies-error";
    failed.title = basedir.path;
    failed.textContent =
      "Could not read the notes of " +
      stickyBasedirLabel(basedir) +
      ": " +
      basedir.error;
    list.appendChild(failed);
  }
  if (!entries.length) {
    const empty = document.createElement("div");
    empty.className = "stickies-empty";
    empty.textContent = !data
      ? "Could not load notes."
      : query
        ? "No sticky notes match."
        : "No sticky notes yet.";
    list.appendChild(empty);
    return;
  }
  // With one basedir, its name on every row would say nothing.
  const named = basedirs.length > 1;
  for (const { basedir, page, note } of entries) {
    const row = document.createElement("div");
    row.className = "stickies-row";
    row.dataset.stickyId = note.id;
    const link = document.createElement("a");
    // applyBasedirLinks must not mount a link into another basedir in this
    // page's basedir.
    link.className = "stickies-item basedir-switch";
    link.href = stickyPageURL(basedir.id, page);
    const when = document.createElement("span");
    when.className = "stickies-item-time";
    showStickyTime(when, note);
    const text = document.createElement("span");
    text.className = "stickies-item-text";
    text.textContent = stickySnippet(note.text);
    const where = document.createElement("span");
    where.className = "stickies-item-page";
    if (named) {
      const label = document.createElement("span");
      label.className = "stickies-item-basedir";
      label.title = basedir.path;
      label.textContent = stickyBasedirLabel(basedir);
      where.append(label, " › ");
    }
    where.append(page);
    link.append(when, text, where);
    const remove = document.createElement("button");
    remove.type = "button";
    remove.className = "stickies-item-remove";
    remove.title = "Delete sticky note";
    remove.setAttribute("aria-label", "Delete sticky note");
    remove.textContent = "×";
    remove.addEventListener("click", () =>
      deleteStickyFromList(basedir.id, page, note.id),
    );
    row.append(link, remove);
    list.appendChild(row);
  }
}
// Drops a note's row from the open list at once, without waiting for a save.
function removeStickyRow(id) {
  const list = document.getElementById("stickies-list");
  if (!list) return;
  for (const row of list.querySelectorAll(".stickies-row"))
    if (row.dataset.stickyId === id) row.remove();
  if (!list.querySelector(".stickies-row")) {
    const empty = document.createElement("div");
    empty.className = "stickies-empty";
    empty.textContent = "No sticky notes yet.";
    list.appendChild(empty);
  }
}
async function deleteStickyFromList(basedirID, page, id) {
  removeStickyRow(id);
  if (isShownStickyPage(basedirID, page)) {
    stickyNotes = stickyNotes.filter((item) => item.id !== id);
    renderStickies();
    scheduleStickySave();
    flushStickySave();
  } else {
    const message = await saveStickies(basedirID, page, [], [], id);
    if (message) {
      alert(message);
      renderStickyList();
    }
  }
}
function setStickiesMenuOpen(open) {
  const panel = document.getElementById("stickies-panel");
  const button = document.getElementById("stickies-button");
  if (!panel || !button) return;
  panel.hidden = !open;
  document.documentElement.classList.toggle("stickies-menu-open", open);
  button.setAttribute("aria-expanded", String(open));
  if (open) renderStickyList();
}
// A static export has no server to keep notes; a demo shows the notes it
// recorded (staticDemo in web_static_bootstrap.js), and cannot save changes.
// The Recent jobs page loads this file without web_app_core.js, so it checks
// for itself.
if (
  typeof rewriteStaticLinks !== "function" ||
  (typeof staticDemo === "function" && staticDemo())
) {
  const menu = document.getElementById("stickies-menu");
  if (menu) menu.hidden = false;
  document.getElementById("stickies-button")?.addEventListener("click", () => {
    setStickiesMenuOpen(document.getElementById("stickies-panel").hidden);
  });
  document.getElementById("stickies-add")?.addEventListener("click", () => {
    addSticky();
    setStickiesMenuOpen(false);
  });
  let searchTimer = 0;
  document.getElementById("stickies-search")?.addEventListener("input", () => {
    clearTimeout(searchTimer);
    searchTimer = window.setTimeout(renderStickyList, 200);
  });
  document.getElementById("stickies-toggle")?.addEventListener("click", () => {
    toggleStickies();
    setStickiesMenuOpen(false);
  });
  document.addEventListener("click", (event) => {
    // The path is taken when the click is dispatched, so it still names the
    // menu after the click removed the row that was clicked.
    if (
      !event.composedPath().includes(document.getElementById("stickies-menu"))
    )
      setStickiesMenuOpen(false);
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") setStickiesMenuOpen(false);
  });
  window.addEventListener("pagehide", flushStickySavesNow);
  window.addEventListener("focus", loadStickyBasedirs);
  loadStickyBasedirs();
  loadStickies();
  setInterval(loadStickies, 1000);
  setInterval(loadStickyBasedirs, stickyRefreshMs);
}
