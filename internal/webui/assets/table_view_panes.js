// The Table viewer's panes: files a table names, opened in tabs, in panes
// split right or down. One pane is active, and files clicked in the table
// open there. Images and PDFs show inline; audio and video have a player, a
// waveform, and a spectrogram, which the browser computes from the
// decoded samples for the time range in view; text can render Markdown or
// highlight supported source and config languages.
"use strict";

// panes is the layout: a tree of splits whose leaves are panes, or null when
// nothing is open.
const panes = { layout: null, active: null, nextID: 1 };
// tabViews keeps each open tab's elements, so re-laying out the panes moves
// them without reloading or stopping a player.
const tabViews = new Map();

// Bounds on what the browser decodes and analyzes for one file.
const maxDecodeBytes = 512 * 1024 * 1024;
const maxAnalysisSeconds = 600;
// The spectrogram's range below its loudest point, in decibels.
const spectrogramRange = 80;
// The waveform's default height and bounds, in pixels. The spectrogram takes the
// rest of the pane.
const waveHeightDefault = 64;
// A video's waveform starts taller, as its player is large.
const videoWaveHeightDefault = 128;
const waveHeightMin = 32;
const waveHeightMax = 800;
// A plot whose size changes is stretched from its last drawing until the
// size has held this long, and then computed again.
const resizeSettleMs = 150;

function newPane(tabs) {
  return {
    type: "pane",
    id: "p" + panes.nextID++,
    tabs: tabs || [],
    current: tabs && tabs.length ? tabs[0].id : null,
    wave: true,
    spec: true,
    // range is the time range in view, in seconds, or null for the whole.
    range: null,
  };
}

// newTab holds a file. withRow marks one opened with its whole row, which
// follows row moves whichever pane is active.
function newTab(media, withRow) {
  return { id: "t" + panes.nextID++, media, withRow: !!withRow };
}

// eachPane visits the panes of a layout in order.
function eachPane(node, visit) {
  if (!node) return;
  if (node.type === "pane") {
    visit(node);
    return;
  }
  node.children.forEach((child) => eachPane(child, visit));
}

function allPanes() {
  const found = [];
  eachPane(panes.layout, (pane) => found.push(pane));
  return found;
}

function findPane(id) {
  return allPanes().find((pane) => pane.id === id) || null;
}

// parentOf returns the split holding a node, or null for the root.
function parentOf(target, node = panes.layout) {
  if (!node || node.type === "pane") return null;
  for (const child of node.children) {
    if (child === target) return node;
    const found = parentOf(target, child);
    if (found) return found;
  }
  return null;
}

function activePane() {
  return findPane(panes.active) || allPanes()[0] || null;
}

function sameMedia(a, b) {
  return (
    a.ref === b.ref &&
    (a.base || "") === (b.base || "") &&
    a.source === b.source
  );
}

// openMedia opens a file in a tab of the active pane, or shows its tab
// there if it is already open.
function openMedia(opened) {
  const media = placeMedia(opened);
  if (!panes.layout) {
    panes.layout = newPane();
    panes.active = panes.layout.id;
  }
  const pane = activePane();
  let tab = pane.tabs.find((tab) => sameMedia(tab.media, media));
  if (!tab) {
    tab = newTab(media);
    pane.tabs.push(tab);
  }
  // The same file named by another row now follows that row.
  tab.media.origin = media.origin;
  selectTab(pane, tab.id);
}

// showPanes scrolls the page to the panes. A file the user asked to open calls it;
// one that follows a row move does not, so moving through rows leaves the page still.
function showPanes() {
  const page = document.querySelector(".tv-main");
  const area = document.getElementById("tv-panes");
  page.scrollTop +=
    area.getBoundingClientRect().top - page.getBoundingClientRect().top;
}

// followActiveTab replaces the active pane's current tab, and every pane's
// current tab opened with its whole row, if it was opened from a row of this
// table, with the file fileOf gives for its column in another row. The layout
// and every other tab stay. The time range and playback position start over,
// as the new file has its own length.
function followActiveTab(table, row, fileOf) {
  const active = activePane();
  let moved = false;
  allPanes().forEach((pane) => {
    let tab = pane.tabs.find((tab) => tab.id === pane.current);
    if (!tab || (pane !== active && !tab.withRow)) return;
    const origin = tab.media.origin;
    if (!origin || origin.table !== table || origin.row === row) return;
    const view = tabViews.get(tab.id);
    if (view && view.unsaved()) {
      // Its tab stays with the unsaved text; another follows in its place.
      const left = tab;
      tab = newTab(left.media, left.withRow);
      left.withRow = false;
      pane.tabs.splice(pane.tabs.indexOf(left) + 1, 0, tab);
      pane.current = tab.id;
    } else if (view) {
      view.dispose();
      tabViews.delete(tab.id);
    }
    tab.media = placeMedia(fileOf(origin.column));
    pane.range = null;
    moved = true;
  });
  if (!moved) return;
  link.range = null;
  link.time = 0;
  renderPanes();
}

// rowFollowed is the row the panes opened with a whole row show, or null when
// no pane shows one.
function rowFollowed() {
  for (const pane of allPanes()) {
    const tab = pane.tabs.find((tab) => tab.id === pane.current);
    if (tab && tab.withRow && tab.media.origin) return tab.media.origin.row;
  }
  return null;
}

function playerOfView(view) {
  return view ? view.root.querySelector("audio, video") : null;
}

// activePlayer is the audio or video element of the active pane's file.
function activePlayer() {
  const pane = activePane();
  return playerOfView(pane && tabViews.get(pane.current));
}

// playerOf is the player of a file: its tab, shown if it was hidden, or a new
// tab in the active pane.
function playerOf(media) {
  const placed = placeMedia(media);
  const found = [];
  allPanes().forEach((pane) => {
    pane.tabs.forEach((tab) => {
      if (sameMedia(tab.media, placed)) found.push({ pane, tab });
    });
  });
  const shown =
    found.find(({ pane, tab }) => pane.current === tab.id) || found[0];
  if (shown) {
    shown.tab.media.origin = placed.origin;
    selectTab(shown.pane, shown.tab.id);
  } else {
    openMedia(placed);
  }
  return activePlayer();
}

// togglePlayer plays or pauses a player. Playing one pauses the others, so
// that moving the frame to another file does not play both.
function togglePlayer(player) {
  if (!player.paused) {
    player.pause();
    return;
  }
  postToWindow("*", "pause");
  // A hidden tab's player is not in the page, and would go on playing.
  tabViews.forEach((view) => {
    const other = playerOfView(view);
    if (other && other !== player && !other.paused) other.pause();
  });
  const started = player.play();
  if (started)
    started.catch((error) => {
      // Pausing again before playback starts is not a failure.
      if (error.name !== "AbortError")
        showError("Cannot play the file: " + error.message);
    });
}

// pauseAllPlayers pauses this window's players when another window plays one.
function pauseAllPlayers() {
  tabViews.forEach((view) => {
    const player = playerOfView(view);
    if (player && !player.paused) player.pause();
  });
}

// toggleActivePlayer plays or pauses the active pane's file, and reports
// whether it has a player.
function toggleActivePlayer() {
  const player = activePlayer();
  if (!player) return false;
  togglePlayer(player);
  return true;
}

// openMediaRow lays out a row's files, one pane each, replacing what was
// open, to compare them: up to three side by side, more in a grid. Their
// tabs follow row moves together.
function openMediaRow(list) {
  if (!list.length) return;
  if (!mayDiscard(allPanes().flatMap((pane) => pane.tabs))) return;
  tabViews.forEach((tabView) => tabView.dispose());
  tabViews.clear();
  const opened = list.map((media) =>
    newPane([newTab(placeMedia(media), true)]),
  );
  panes.layout = gridLayout(opened);
  panes.active = opened[0].id;
  if (typeof setLinked === "function") setLinked(true);
  renderPanes();
}

// gridLayout lays panes out in reading order: one row of up to three, or
// rows of about as many panes as there are rows.
function gridLayout(list) {
  const across =
    list.length <= 3 ? list.length : Math.ceil(Math.sqrt(list.length));
  const line = (members) =>
    members.length === 1
      ? members[0]
      : {
          type: "split",
          dir: "row",
          children: members,
          sizes: members.map(() => 1),
        };
  const lines = [];
  for (let start = 0; start < list.length; start += across)
    lines.push(line(list.slice(start, start + across)));
  if (lines.length === 1) return lines[0];
  return {
    type: "split",
    dir: "column",
    children: lines,
    sizes: lines.map(() => 1),
  };
}

function selectTab(pane, tabID) {
  if (pane.current !== tabID) pane.range = null;
  pane.current = tabID;
  panes.active = pane.id;
  renderPanes();
}

function closeTab(pane, tabID) {
  pane.tabs = pane.tabs.filter((tab) => tab.id !== tabID);
  const view = tabViews.get(tabID);
  if (view) {
    view.dispose();
    tabViews.delete(tabID);
  }
  if (!pane.tabs.length) {
    closePane(pane);
    return;
  }
  if (pane.current === tabID) {
    pane.current = pane.tabs[pane.tabs.length - 1].id;
    pane.range = null;
  }
  renderPanes();
}

// closePane removes a pane and its tabs; the pane beside it becomes active
// when it was.
function closePane(pane) {
  pane.tabs.forEach((tab) => {
    const view = tabViews.get(tab.id);
    if (view) view.dispose();
    tabViews.delete(tab.id);
  });
  const order = allPanes();
  const index = order.indexOf(pane);
  removeNode(pane);
  if (panes.active === pane.id) {
    const rest = allPanes();
    const next = rest[Math.max(0, index - 1)] || null;
    panes.active = next ? next.id : null;
  }
  renderPanes();
}

// removeNode takes a node out of the layout, folding a split left with one
// child into that child.
function removeNode(node) {
  const parent = parentOf(node);
  if (!parent) {
    panes.layout = null;
    return;
  }
  const index = parent.children.indexOf(node);
  parent.children.splice(index, 1);
  parent.sizes.splice(index, 1);
  if (parent.children.length === 1) {
    const only = parent.children[0];
    const grand = parentOf(parent);
    if (!grand) {
      panes.layout = only;
    } else {
      grand.children[grand.children.indexOf(parent)] = only;
    }
  }
}

// insertBeside puts a new pane beside an existing one, to its right
// ("row") or below it ("column"), or before it when before is set.
function insertBeside(pane, created, dir, before) {
  const parent = parentOf(pane);
  if (parent && parent.dir === dir) {
    const index = parent.children.indexOf(pane) + (before ? 0 : 1);
    const share = parent.sizes[parent.children.indexOf(pane)] / 2;
    parent.sizes[parent.children.indexOf(pane)] = share;
    parent.children.splice(index, 0, created);
    parent.sizes.splice(index, 0, share);
    return;
  }
  const split = {
    type: "split",
    dir,
    children: before ? [created, pane] : [pane, created],
    sizes: [1, 1],
  };
  if (!parent) {
    panes.layout = split;
  } else {
    parent.children[parent.children.indexOf(pane)] = split;
  }
}

// delimiterOf is the separator of a CSV or TSV file by its name, or "" for
// any other file.
function delimiterOf(ref) {
  if (/\.csv$/i.test(ref)) return ",";
  if (/\.tsv$/i.test(ref)) return "\t";
  return "";
}

// paneSpan counts the panes a node lays side by side in a direction: a
// split that way adds up its children's, and one across takes its widest.
function paneSpan(node, dir) {
  if (node.type === "pane") return 1;
  const spans = node.children.map((child) => paneSpan(child, dir));
  return node.dir === dir
    ? spans.reduce((sum, span) => sum + span, 0)
    : Math.max(...spans);
}

// equalizeSizes gives the panes equal shares of the space: each split
// shares out by the panes its children lay its way, so a split nested the
// same way does not halve its panes.
function equalizeSizes(node) {
  if (!node || node.type === "pane") return;
  node.sizes = node.children.map((child) => paneSpan(child, node.dir));
  node.children.forEach(equalizeSizes);
}

// splitPane opens a new pane beside one, with its current file, and makes
// it active, so the next file clicked opens beside the first.
function splitPane(pane, dir) {
  const current = pane.tabs.find((tab) => tab.id === pane.current);
  const created = newPane(current ? [newTab(current.media)] : []);
  created.wave = pane.wave;
  created.spec = pane.spec;
  created.waveHeight = pane.waveHeight;
  insertBeside(pane, created, dir, false);
  panes.active = created.id;
  renderPanes();
}

function iconImage(path) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 16 16");
  svg.setAttribute("aria-hidden", "true");
  svg.innerHTML = path;
  return svg;
}

// downloadIconLink saves the file a tab shows, or is null if it shows none.
function downloadIconLink(media) {
  const href = media ? downloadURL(media) : "";
  if (!href) return null;
  const name = media.ref.slice(media.ref.lastIndexOf("/") + 1);
  const label = "Download " + name;
  return el(
    "a",
    {
      className: "tv-icon",
      href,
      download: name,
      title: label,
      "aria-label": label,
    },
    iconImage(downloadIcon),
  );
}

function iconButton(label, path, onclick) {
  const svg = iconImage(path);
  return el(
    "button",
    {
      type: "button",
      className: "tv-icon",
      title: label,
      "aria-label": label,
      onclick,
    },
    svg,
  );
}

const splitRightIcon =
  '<rect x="1.5" y="2.5" width="13" height="11" rx="1.5"/><path d="M8 2.5v11"/>';
const splitDownIcon =
  '<rect x="1.5" y="2.5" width="13" height="11" rx="1.5"/><path d="M1.5 8h13"/>';
const closeIcon = '<path d="M4 4l8 8M12 4l-8 8"/>';
const popOutIcon = '<path d="M9 2.5h4.5V7M13.5 2.5L8 8M6.5 3.5h-4v10h10v-4"/>';
const dockIcon = '<path d="M13.5 8H4M7.5 4.5L4 8l3.5 3.5M2 2.5v11"/>';
const downloadIcon = '<path d="M8 2v8.5M4.5 7L8 10.5 11.5 7M3 13.5h10"/>';

function renderPanes() {
  const area = document.getElementById("tv-panes");
  const handle = document.getElementById("tv-panes-handle");
  area.hidden = handle.hidden = !panes.layout;
  // Its last file gone, a popped-out window has nothing left to show.
  if (!panes.layout && document.body.classList.contains("tv-popout"))
    window.close();
  if (typeof renderPaneToolbar === "function") renderPaneToolbar();
  if (!panes.layout) {
    setChildren(document.getElementById("tv-pane-root"));
    return;
  }
  if (!findPane(panes.active)) panes.active = allPanes()[0].id;
  setChildren(
    document.getElementById("tv-pane-root"),
    renderNode(panes.layout),
  );
  tabViews.forEach((view) => view.redraw());
  markUnsaved();
}

function renderNode(node) {
  if (node.type === "pane") return renderPane(node);
  const box = el("div", { className: "tv-split tv-split-" + node.dir });
  node.children.forEach((child, index) => {
    if (index) box.append(splitHandle(node, index));
    const rendered = renderNode(child);
    rendered.style.flex = node.sizes[index] + " 1 0";
    box.append(rendered);
  });
  return box;
}

// splitHandle resizes the two children of a split on either side of it.
function splitHandle(split, index) {
  const handle = el("div", {
    className: "tv-split-handle",
    role: "separator",
    "aria-orientation": split.dir === "row" ? "vertical" : "horizontal",
  });
  handle.addEventListener("pointerdown", (event) => {
    event.preventDefault();
    const before = handle.previousElementSibling;
    const after = handle.nextElementSibling;
    const horizontal = split.dir === "row";
    const total = split.sizes[index - 1] + split.sizes[index];
    const startSize = horizontal ? before.offsetWidth : before.offsetHeight;
    const pairSize =
      startSize + (horizontal ? after.offsetWidth : after.offsetHeight);
    const start = horizontal ? event.clientX : event.clientY;
    const move = (moved) => {
      const delta = (horizontal ? moved.clientX : moved.clientY) - start;
      const share = Math.min(
        0.9,
        Math.max(0.1, (startSize + delta) / pairSize),
      );
      split.sizes[index - 1] = total * share;
      split.sizes[index] = total * (1 - share);
      before.style.flex = split.sizes[index - 1] + " 1 0";
      after.style.flex = split.sizes[index] + " 1 0";
    };
    const up = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      tabViews.forEach((view) => view.redraw());
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  });
  return handle;
}

function renderPane(pane) {
  const active = pane.id === panes.active;
  const tabs = pane.tabs.map((tab) =>
    el(
      "div",
      {
        className:
          "tv-tab" + (tab.id === pane.current ? " tv-tab-current" : ""),
        role: "tab",
        "aria-selected": String(tab.id === pane.current),
        "data-tab": tab.id,
        title: tab.media.path,
        draggable: true,
        ondragstart: (event) => {
          dragging = { pane: pane.id, tab: tab.id };
          // Another window would open the file without its unsaved text, so it is
          // offered only within this one.
          if (!unsavedNames([tab]).length)
            event.dataTransfer.setData(
              tabDragType,
              JSON.stringify({
                media: tab.media,
                window: windowID,
                tab: tab.id,
              }),
            );
          event.dataTransfer.effectAllowed = "move";
          event.dataTransfer.setData("text/plain", tab.media.ref);
        },
        ondragend: (event) => {
          dragging = null;
          clearDropMarks();
          if (droppedOutsideWindow(event))
            popOutTab(pane, tab, event.screenX, event.screenY);
        },
      },
      el(
        "button",
        {
          type: "button",
          className: "tv-tab-name",
          onclick: () => selectTab(pane, tab.id),
        },
        el("span", { className: "tv-tab-kind" }, tab.media.kind),
        tab.media.ref.slice(tab.media.ref.lastIndexOf("/") + 1),
      ),
      el(
        "button",
        {
          type: "button",
          className: "tv-tab-close",
          "aria-label": "Close tab",
          onclick: () => {
            if (mayDiscard([tab])) closeTab(pane, tab.id);
          },
        },
        "×",
      ),
    ),
  );
  const strip = el(
    "div",
    { className: "tv-tabs", role: "tablist", "data-pane": pane.id },
    tabs,
    el("span", { className: "tv-spacer" }),
    active
      ? el("span", { className: "tv-active-label" }, "Files open here")
      : null,
    downloadIconLink(
      (pane.tabs.find((tab) => tab.id === pane.current) || {}).media,
    ),
    homeWindow
      ? iconButton("Back to the table", dockIcon, () => {
          const tab = pane.tabs.find((tab) => tab.id === pane.current);
          if (tab) dockTab(tab);
        })
      : iconButton("Open in a new window", popOutIcon, () => {
          const tab = pane.tabs.find((tab) => tab.id === pane.current);
          if (tab) popOutTab(pane, tab);
        }),
    iconButton("Split right", splitRightIcon, () => splitPane(pane, "row")),
    iconButton("Split down", splitDownIcon, () => splitPane(pane, "column")),
    iconButton("Close pane", closeIcon, () => {
      if (mayDiscard(pane.tabs)) closePane(pane);
    }),
  );
  // A tab dropped on the strip moves into this pane at that place.
  strip.addEventListener("dragover", (event) => {
    if (!dragging && !foreignTabDrag(event)) return;
    event.preventDefault();
    clearDropMarks();
    strip.classList.add("tv-drop-strip");
  });
  strip.addEventListener("drop", (event) => {
    if (!dragging && !foreignTabDrag(event)) return;
    event.preventDefault();
    const before = [...strip.querySelectorAll(".tv-tab")].findIndex((tab) => {
      const box = tab.getBoundingClientRect();
      return event.clientX < box.left + box.width / 2;
    });
    const index = before < 0 ? pane.tabs.length : before;
    if (dragging) dropTab(dragging, pane.id, "center", index);
    else receiveTab(event, pane.id, "center", index);
  });
  const current = pane.tabs.find((tab) => tab.id === pane.current);
  const body = el("div", { className: "tv-pane-body" });
  // A tab dropped on the body moves here, or near an edge splits this pane
  // that way and opens in the new pane.
  body.addEventListener("dragover", (event) => {
    if (!dragging && !foreignTabDrag(event)) return;
    event.preventDefault();
    clearDropMarks();
    body.dataset.drop = dropZone(event, body);
  });
  body.addEventListener("drop", (event) => {
    if (!dragging && !foreignTabDrag(event)) return;
    event.preventDefault();
    const zone = dropZone(event, body);
    if (dragging) dropTab(dragging, pane.id, zone, pane.tabs.length);
    else receiveTab(event, pane.id, zone, pane.tabs.length);
  });
  if (current) {
    let view = tabViews.get(current.id);
    if (!view) {
      view = new TabView(current.media);
      tabViews.set(current.id, view);
    }
    view.pane = pane;
    body.append(view.root);
    view.update();
  }
  const section = el(
    "section",
    {
      className: "tv-pane" + (active ? " tv-pane-active" : ""),
      "aria-label": active ? "Active pane" : "Pane",
      "data-pane": pane.id,
    },
    strip,
    body,
  );
  // Any click in a pane makes it the one files open in.
  section.addEventListener("pointerdown", () => {
    noteActiveWindow();
    if (panes.active === pane.id) return;
    panes.active = pane.id;
    document.querySelectorAll(".tv-pane").forEach((other) => {
      const now = other.dataset.pane === pane.id;
      other.classList.toggle("tv-pane-active", now);
      other.setAttribute("aria-label", now ? "Active pane" : "Pane");
    });
    document
      .querySelectorAll(".tv-active-label")
      .forEach((label) => label.remove());
    strip.insertBefore(
      el("span", { className: "tv-active-label" }, "Files open here"),
      strip.querySelector(".tv-icon"),
    );
    if (typeof renderPaneToolbar === "function") renderPaneToolbar();
  });
  return section;
}

// dragging is the tab being dragged: its pane and tab IDs.
let dragging = null;

function clearDropMarks() {
  document
    .querySelectorAll("[data-drop]")
    .forEach((node) => delete node.dataset.drop);
  document
    .querySelectorAll(".tv-drop-strip")
    .forEach((node) => node.classList.remove("tv-drop-strip"));
}

// dropZone names where in a pane's body the pointer is: an edge quarter
// ("left", "right", "top", "bottom") or the middle ("center").
function dropZone(event, body) {
  const box = body.getBoundingClientRect();
  const x = box.width ? (event.clientX - box.left) / box.width : 0.5;
  const y = box.height ? (event.clientY - box.top) / box.height : 0.5;
  const edges = [
    ["left", x],
    ["right", 1 - x],
    ["top", y],
    ["bottom", 1 - y],
  ].sort((a, b) => a[1] - b[1]);
  return edges[0][1] < 0.25 ? edges[0][0] : "center";
}

// dropTab moves a dragged tab into a pane at index, or, for an edge zone,
// into a new pane split off that side. The pane it lands in becomes active;
// a pane left without tabs closes.
function dropTab(source, targetID, zone, index) {
  dragging = null;
  clearDropMarks();
  const from = findPane(source.pane);
  let target = findPane(targetID);
  const tab = from && from.tabs.find((tab) => tab.id === source.tab);
  if (!tab || !target) return;
  if (zone !== "center" && from === target && from.tabs.length === 1) {
    renderPanes();
    return;
  }
  if (zone !== "center") {
    const created = newPane();
    created.wave = from.wave;
    created.spec = from.spec;
    const dir = zone === "left" || zone === "right" ? "row" : "column";
    insertBeside(target, created, dir, zone === "left" || zone === "top");
    target = created;
    index = 0;
  }
  const at = from.tabs.indexOf(tab);
  from.tabs.splice(at, 1);
  if (from === target && at < index) index--;
  target.tabs.splice(Math.min(index, target.tabs.length), 0, tab);
  if (from !== target) {
    target.range = null;
    if (from.current === tab.id) {
      from.current = from.tabs.length
        ? from.tabs[Math.max(0, at - 1)].id
        : null;
      from.range = null;
    }
  }
  target.current = tab.id;
  panes.active = target.id;
  if (!from.tabs.length) removeNode(from);
  renderPanes();
}

// link is the shared view of linked panes: the time range in view, or
// null for every file's whole length, and the playback time.
const link = { on: false, range: null, time: 0 };

function linkToggle() {
  return el(
    "button",
    {
      type: "button",
      className: "tv-link-toggle",
      "aria-pressed": String(link.on),
      title: "Show the same time range and playback position in every pane",
      onclick: () => setLinked(!link.on),
    },
    "Link time & zoom",
  );
}

// setLinked links or unlinks the panes. Linking starts from the active
// pane's range and playback time.
function setLinked(on) {
  const pane = activePane();
  const view = pane && tabViews.get(pane.current);
  link.on = on;
  link.range = on && pane && pane.range ? pane.range : null;
  link.time = on && view && view.player ? view.player.currentTime : 0;
  tabViews.forEach((other) => other.redraw());
  renderPaneToolbar();
}

// linkedRange is the range every linked pane shows, or null when unlinked.
function linkedRange() {
  if (!link.on) return null;
  if (link.range) return link.range;
  let longest = 0;
  tabViews.forEach((view) => {
    if (view.player && view.root.isConnected)
      longest = Math.max(longest, view.duration());
  });
  return { start: 0, end: longest || 1 };
}

// setLinkedRange shows a range in every linked pane; false when unlinked.
function setLinkedRange(range) {
  if (!link.on) return false;
  link.range = range;
  tabViews.forEach((view) => view.redraw());
  renderPaneToolbar();
  return true;
}

function linkedTime() {
  return link.on ? link.time : null;
}

// playbackMoved shares a pane's playback position with the others. Playing
// one pane pauses the others and starts from the shared time, so the line
// stays at the same second in every pane.
function playbackMoved(view, name, time) {
  if (!link.on) return;
  if (name === "play") {
    tabViews.forEach((other) => {
      if (other !== view && other.player && !other.player.paused)
        other.player.pause();
    });
    if (
      Math.abs(view.player.currentTime - link.time) > 0.05 &&
      link.time < view.duration()
    ) {
      view.player.currentTime = link.time;
    }
    return;
  }
  if (name === "pause" || name === "loadedmetadata") return;
  link.time = time ?? view.player.currentTime;
  tabViews.forEach((other) => {
    if (other !== view) other.drawOverlays();
  });
}

// The radix-2 FFT of one window, reused across columns of one size.
const fftTables = new Map();

function fftTable(size) {
  let table = fftTables.get(size);
  if (table) return table;
  const window = new Float32Array(size);
  for (let index = 0; index < size; index++) {
    window[index] = 0.5 - 0.5 * Math.cos((2 * Math.PI * index) / (size - 1));
  }
  const reversed = new Uint32Array(size);
  const bits = Math.log2(size);
  for (let index = 0; index < size; index++) {
    let value = 0;
    for (let bit = 0; bit < bits; bit++)
      value |= ((index >> bit) & 1) << (bits - 1 - bit);
    reversed[index] = value;
  }
  // The twiddle factors of the full size; a stage of length L takes every
  // size/L-th one.
  const cos = new Float64Array(size / 2);
  const sin = new Float64Array(size / 2);
  for (let index = 0; index < size / 2; index++) {
    cos[index] = Math.cos((-2 * Math.PI * index) / size);
    sin[index] = Math.sin((-2 * Math.PI * index) / size);
  }
  table = {
    window,
    reversed,
    cos,
    sin,
    real: new Float32Array(size),
    imag: new Float32Array(size),
  };
  fftTables.set(size, table);
  return table;
}

// magnitudes writes the windowed spectrum of samples from start into out,
// one value per bin up to half the size.
function magnitudes(samples, start, size, out) {
  const { window, reversed, cos, sin, real, imag } = fftTable(size);
  for (let index = 0; index < size; index++) {
    const sample = samples[start + index];
    real[reversed[index]] = sample === undefined ? 0 : sample * window[index];
    imag[reversed[index]] = 0;
  }
  for (let length = 2; length <= size; length <<= 1) {
    const half = length >> 1;
    const step = size / length;
    for (let offset = 0; offset < size; offset += length) {
      for (let index = 0; index < half; index++) {
        const c = cos[index * step];
        const s = sin[index * step];
        const a = offset + index;
        const b = a + half;
        const tr = real[b] * c - imag[b] * s;
        const ti = real[b] * s + imag[b] * c;
        real[b] = real[a] - tr;
        imag[b] = imag[a] - ti;
        real[a] += tr;
        imag[a] += ti;
      }
    }
  }
  for (let bin = 0; bin < size / 2; bin++) {
    out[bin] = Math.sqrt(real[bin] * real[bin] + imag[bin] * imag[bin]);
  }
}

// viridis maps 0..1 to a perceptually even colour scale, from its stops.
const viridisStops = [
  [68, 1, 84],
  [59, 82, 139],
  [33, 145, 140],
  [94, 201, 98],
  [253, 231, 37],
];

// viridisTable holds 256 colours of the scale, three bytes each.
const viridisTable = (() => {
  const table = new Uint8Array(256 * 3);
  for (let step = 0; step < 256; step++) {
    const scaled = (step / 255) * (viridisStops.length - 1);
    const low = Math.floor(scaled);
    const high = Math.min(viridisStops.length - 1, low + 1);
    const mix = scaled - low;
    for (let channel = 0; channel < 3; channel++) {
      table[step * 3 + channel] = Math.round(
        viridisStops[low][channel] +
          (viridisStops[high][channel] - viridisStops[low][channel]) * mix,
      );
    }
  }
  return table;
})();

// niceTicks is up to about count round values between start and end, a step of
// 1, 2, or 5 times a power of ten apart, for a plot's grid and labels.
function niceTicks(start, end, count) {
  const span = end - start;
  if (!(span > 0) || count < 1) return { values: [], step: 0 };
  const raw = span / count;
  const power = 10 ** Math.floor(Math.log10(raw));
  const ratio = raw / power;
  // Decimal fractions are inexact, so a ratio of 1 can read slightly above it.
  const close = 1 + 1e-9;
  const step =
    (ratio <= close
      ? 1
      : ratio <= 2 * close
        ? 2
        : ratio <= 5 * close
          ? 5
          : 10) * power;
  const values = [];
  const first = Math.ceil(start / step - 1e-9);
  for (let index = first; index * step <= end + step * 1e-9; index++) {
    values.push(index * step);
  }
  return { values, step };
}

// formatFrequency writes a frequency for the spectrogram's scale.
function formatFrequency(hertz) {
  return hertz >= 1000
    ? Number((hertz / 1000).toFixed(2)) + " kHz"
    : hertz + " Hz";
}

// decoded keeps decoded audio by URL, a few files at a time.
const decoded = new Map();

// decodeAudio fetches a file and decodes it in the browser into the samples
// of each channel, at most maxAnalysisSeconds long.
function decodeAudio(url, size) {
  if (decoded.has(url)) return decoded.get(url);
  const pending = (async () => {
    if (size > maxDecodeBytes) {
      throw new Error(
        "too large to analyze in the browser (" + formatBytes(size) + ")",
      );
    }
    const Context = window.AudioContext || window.webkitAudioContext;
    if (!Context) throw new Error("this browser cannot decode audio");
    const response = await fetch(url);
    if (!response.ok)
      throw new Error(
        (await response.text()).trim() || "HTTP " + response.status,
      );
    const context = new Context();
    try {
      const buffer = await context.decodeAudioData(
        await response.arrayBuffer(),
      );
      const length = Math.min(
        buffer.length,
        Math.floor(maxAnalysisSeconds * buffer.sampleRate),
      );
      const channels = [];
      for (let channel = 0; channel < buffer.numberOfChannels; channel++) {
        channels.push(buffer.getChannelData(channel).slice(0, length));
      }
      return {
        channels,
        rate: buffer.sampleRate,
        duration: buffer.duration,
        truncated: length < buffer.length,
      };
    } finally {
      if (context.close) context.close();
    }
  })();
  decoded.set(url, pending);
  if (decoded.size > 8) decoded.delete(decoded.keys().next().value);
  pending.catch(() => decoded.delete(url));
  return pending;
}

// channelSamples is one channel of decoded audio, or for "mix" the mean of
// them all, worked out once.
function channelSamples(audio, channel) {
  if (channel !== "mix") return audio.channels[channel];
  if (audio.channels.length === 1) return audio.channels[0];
  if (!audio.mix) {
    const mix = new Float32Array(audio.channels[0].length);
    for (const data of audio.channels) {
      for (let index = 0; index < mix.length; index++) {
        mix[index] += data[index] / audio.channels.length;
      }
    }
    audio.mix = mix;
  }
  return audio.mix;
}

// playbackContext is the one audio context the players play a single
// channel through, made when a channel is first chosen.
let playbackContext = null;

// Up to this many channels are chosen with buttons; more, with a list.
const maxChannelButtons = 8;

// TabView is one open file's elements: its title line, the image, video, or
// audio player, and for audio the waveform and spectrogram.
// The scales an image may be shown at, against its own pixels, and the step
// the Zoom buttons take.
const imageScaleMin = 0.01;
const imageScaleMax = 32;
const imageZoomStep = 1.5;

// ImageZoom shows an image fitted to its pane, then zoomed and moved: Ctrl+wheel
// (and a trackpad pinch, which browsers send as one) zooms about the pointer,
// a drag moves it, and the toolbar's buttons zoom about the middle or fit it
// again. Scale counts screen pixels per image pixel, so 1 is its actual size.
class ImageZoom {
  constructor(url, alt) {
    this.scale = 1;
    this.x = 0;
    this.y = 0;
    // fitted keeps the image fitted as the pane changes size, until it is zoomed.
    this.fitted = true;
    this.image = el("img", { className: "tv-image", src: url, alt });
    this.root = el(
      "div",
      {
        className: "tv-image-view",
        title: "Ctrl+wheel to zoom · drag to move",
      },
      this.image,
    );
    this.image.addEventListener("load", () => {
      this.fit();
      // The Zoom buttons work once the image's size is known.
      this.changed();
    });
    this.image.draggable = false;
    this.root.addEventListener("wheel", (event) => this.wheel(event), {
      passive: false,
    });
    this.root.addEventListener("pointerdown", (event) => this.drag(event));
    this.resizer =
      typeof ResizeObserver === "function"
        ? new ResizeObserver(() => (this.fitted ? this.fit() : this.place()))
        : null;
    if (this.resizer) this.resizer.observe(this.root);
  }

  // size is the image's own size; an SVG without one takes the pane's.
  size() {
    const view = this.view();
    return {
      width: this.image.naturalWidth || view.width,
      height: this.image.naturalHeight || view.height,
    };
  }

  view() {
    return { width: this.root.clientWidth, height: this.root.clientHeight };
  }

  loaded() {
    return this.image.complete && this.size().width > 0;
  }

  // fit shows the whole image as large as the pane allows.
  fit() {
    const size = this.size();
    const view = this.view();
    if (!size.width || !size.height || !view.width || !view.height) return;
    this.fitted = true;
    this.scale = Math.min(view.width / size.width, view.height / size.height);
    this.place();
  }

  // zoomAt scales by factor keeping the image point under (cx, cy), in the
  // pane's pixels, where it is; without a point, about the pane's middle.
  zoomAt(factor, cx, cy) {
    if (!this.loaded()) return;
    const view = this.view();
    if (cx === undefined) {
      cx = view.width / 2;
      cy = view.height / 2;
    }
    const scale = Math.min(
      imageScaleMax,
      Math.max(imageScaleMin, this.scale * factor),
    );
    this.x = cx - ((cx - this.x) * scale) / this.scale;
    this.y = cy - ((cy - this.y) * scale) / this.scale;
    this.scale = scale;
    this.fitted = false;
    this.place();
  }

  // place keeps the image in view: centered along an axis it fits in,
  // otherwise with no gap at either edge, and draws it there.
  place() {
    const size = this.size();
    const view = this.view();
    const width = size.width * this.scale;
    const height = size.height * this.scale;
    const clamp = (offset, length, room) =>
      length <= room
        ? (room - length) / 2
        : Math.min(0, Math.max(room - length, offset));
    this.x = clamp(this.x, width, view.width);
    this.y = clamp(this.y, height, view.height);
    this.image.style.width = width + "px";
    this.image.style.height = height + "px";
    this.image.style.transform =
      "translate(" + this.x + "px, " + this.y + "px)";
    this.root.classList.toggle(
      "tv-image-movable",
      width > view.width || height > view.height,
    );
    this.changed();
  }

  // changed lets the toolbar show the new scale when this is the file it acts on.
  changed() {
    if (typeof renderPaneToolbar !== "function") return;
    const pane = activePane();
    if (pane && tabViews.get(pane.current)?.image === this) renderPaneToolbar();
  }

  wheel(event) {
    if (!event.ctrlKey || !this.loaded()) return;
    event.preventDefault();
    const box = this.root.getBoundingClientRect();
    this.zoomAt(
      Math.exp(-event.deltaY * 0.002),
      event.clientX - box.left,
      event.clientY - box.top,
    );
  }

  drag(event) {
    if (event.button !== 0 || !this.loaded()) return;
    event.preventDefault();
    const start = {
      x: event.clientX,
      y: event.clientY,
      left: this.x,
      top: this.y,
    };
    this.root.classList.add("tv-image-dragging");
    const move = (moved) => {
      this.x = start.left + moved.clientX - start.x;
      this.y = start.top + moved.clientY - start.y;
      this.fitted = false;
      this.place();
    };
    const up = () => {
      this.root.classList.remove("tv-image-dragging");
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  }

  dispose() {
    if (this.resizer) this.resizer.disconnect();
  }
}

class TabView {
  constructor(media) {
    this.media = media;
    this.url = mediaURL(media);
    this.pane = null;
    this.audioData = null;
    this.videoPlots = { wave: false, spec: false };
    // routing is the player's audio nodes once a channel is chosen.
    this.routing = null;
    // channel is the channel the plots draw, an index or "mix".
    this.channel = "mix";
    this.cache = {};
    this.selection = null;
    this.root = el("div", { className: "tv-tab-view" });
    if (media.kind === "text" || media.kind === "markdown") {
      this.showText();
      return;
    }
    if (media.kind === "histogram") {
      setChildren(this.root, histogramView(media, this.root));
      return;
    }
    if (media.kind === "notice") {
      this.root.append(
        el("p", { className: "tv-row-notice", role: "status" }, media.message),
      );
      return;
    }
    const properties = media.properties
      ? formatProperties(media.properties)
      : "";
    const title = el(
      "div",
      { className: "tv-tab-title" },
      el("strong", {}, media.path),
      el("span", { className: "tv-media-properties" }, properties),
      media.kind === "pdf"
        ? null
        : el(
            "a",
            { href: this.url, target: "_blank", rel: "noopener" },
            "Open in a new tab",
          ),
    );
    this.root.append(title);
    if (media.kind === "image") {
      this.image = new ImageZoom(this.url, media.ref);
      this.root.append(this.image.root);
      this.image.image.addEventListener("error", () => this.refuseFormat());
      return;
    }
    if (media.kind === "pdf") {
      const preview = el("div", { className: "tv-pdf-preview" });
      preview.innerHTML = pdfPreviewMarkup(this.url, this.media.ref, "tv-pdf");
      this.root.append(preview);
      return;
    }
    // A video has the same plots as audio, drawn from its sound track.
    this.player =
      media.kind === "video"
        ? el("video", {
            className: "tv-video",
            src: this.url,
            controls: true,
            preload: "metadata",
          })
        : el("audio", {
            className: "tv-audio",
            src: this.url,
            controls: true,
            preload: "metadata",
          });
    this.waveButton = el(
      "button",
      { type: "button", onclick: () => this.toggle("wave") },
      "Waveform",
    );
    this.specButton = el(
      "button",
      { type: "button", onclick: () => this.toggle("spec") },
      "Spectrogram",
    );
    this.channelChoice = el("span", { className: "tv-channel-choice" });
    this.channelChoice.hidden = true;
    this.status = el("p", { className: "tv-analysis-status" });
    this.wave = this.plot("tv-waveform");
    this.spec = this.plot("tv-spectrogram");
    this.axis = el("div", { className: "tv-time-axis" });
    const plotControls = [this.waveButton, this.specButton, this.channelChoice];
    // A video's plot buttons sit at the top right, in its title line.
    if (media.kind === "video")
      title.append(
        el("span", { className: "tv-plot-buttons" }, ...plotControls),
      );
    this.root.append(
      el(
        "div",
        { className: "tv-audio-controls" },
        this.player,
        ...(media.kind === "video" ? [] : plotControls),
      ),
      this.status,
      this.wave.box,
      this.plotHandle(),
      this.spec.box,
      this.axis,
    );
    this.player.addEventListener("error", () => this.refuseFormat());
    // A context the browser started suspended resumes when playback does.
    this.player.addEventListener("play", () => {
      if (this.routing && playbackContext.state === "suspended")
        playbackContext.resume();
    });
    ["play", "pause", "seeked", "timeupdate", "loadedmetadata"].forEach(
      (name) =>
        this.player.addEventListener(name, () => this.playbackChanged(name)),
    );
    this.resizer =
      typeof ResizeObserver === "function"
        ? new ResizeObserver(() => this.redraw())
        : null;
    if (this.resizer) {
      this.resizer.observe(this.wave.canvas);
      this.resizer.observe(this.spec.canvas);
    }
  }

  // refuseFormat says that the browser could not read the file in the format
  // chosen for it, which its contents need not be in.
  refuseFormat() {
    if (!this.media.chosen || this.refused) return;
    this.refused = el(
      "p",
      { className: "tv-row-notice", role: "alert" },
      "This file cannot be shown as " +
        formatNamed(this.media.chosen).label +
        ". Choose another format under Open as.",
    );
    this.root.append(this.refused);
  }

  // showText shows a file a page at a time with its line numbers, rendering
  // Markdown, CSV and TSV as a table, and highlighting source by its
  // extension.
  showText() {
    const markdown =
      this.media.kind === "markdown" ||
      /\.(md|markdown)$/i.test(this.media.ref);
    const delimiter = markdown ? "" : delimiterOf(this.media.ref);
    const language =
      !delimiter && typeof scriptLanguage === "function"
        ? scriptLanguage(this.media.language ?? this.media.ref)
        : "";
    const pre = el("pre", { className: "tv-text" });
    const numbers = el("pre", {
      className: "tv-line-numbers",
      "aria-hidden": "true",
    });
    const text = {
      pre,
      numbers,
      source: el("div", { className: "tv-source" }, numbers, pre),
      end: 0,
      content: "",
      markdown,
      delimiter,
      rendered: markdown || !!delimiter,
      language,
    };
    if (language) {
      text.code = el("code", { className: "tv-highlighted" });
      text.pre.append(text.code);
    }
    if (markdown) {
      text.preview = el("div", { className: "tv-markdown markdown-view" });
      text.source.hidden = true;
      text.toggle = el(
        "button",
        {
          type: "button",
          "aria-pressed": "true",
          onclick: () => {
            text.rendered = !text.rendered;
            text.toggle.textContent = text.rendered
              ? "Show source"
              : "Render Markdown";
            text.toggle.setAttribute("aria-pressed", String(text.rendered));
            this.updateMarkdownPane(text);
          },
        },
        "Show source",
      );
    }
    if (delimiter) {
      text.preview = el("div", { className: "tv-cells" });
      text.source.hidden = true;
      text.toggle = el(
        "button",
        {
          type: "button",
          "aria-pressed": "true",
          onclick: () => {
            text.rendered = !text.rendered;
            text.toggle.textContent = text.rendered
              ? "Show source"
              : "Show as table";
            text.toggle.setAttribute("aria-pressed", String(text.rendered));
            this.updateCellsPane(text);
          },
        },
        "Show source",
      );
    }
    text.editStatus = el("span", { className: "tv-muted", role: "status" });
    if (editingOffered())
      text.edit = el(
        "button",
        {
          type: "button",
          title: "Edit this file",
          onclick: () => this.startEdit(),
        },
        "Edit",
      );
    text.status = el("p", { className: "tv-analysis-status" }, "Loading…");
    text.more = el(
      "button",
      { type: "button", onclick: () => this.moreText() },
      "Load more",
    );
    text.more.hidden = true;
    this.text = text;
    this.root.append(
      el(
        "div",
        { className: "tv-tab-title" },
        el("strong", {}, this.media.path),
        text.toggle,
        text.edit,
        text.editStatus,
      ),
      text.status,
      ...(text.preview ? [text.preview] : []),
      text.source,
      text.more,
    );
    return this.moreText();
  }

  // startEdit puts the file's editor in place of its text, at the line in view. What
  // cannot be edited stays on show with the reason.
  async startEdit() {
    const text = this.text;
    text.edit.disabled = true;
    text.editStatus.textContent = "Opening the editor…";
    let editor;
    try {
      editor = await openEditor(this.media, {
        line: this.topLine(text),
        onDone: (force) => this.finishEdit(force),
        onChange: markUnsaved,
        onSaved: () => fileSaved(this.media),
      });
    } catch (error) {
      text.edit.disabled = false;
      text.editStatus.textContent = "Cannot edit: " + error.message;
      return;
    }
    if (this.disposed) {
      editor.destroy();
      return;
    }
    this.editor = editor;
    setChildren(this.root, editor.root);
    editor.redraw();
    editor.focus();
  }

  // finishEdit returns to reading the file as it is now, at the line in view.
  async finishEdit(force) {
    const editor = this.editor;
    if (
      !force &&
      editor.unsaved() &&
      !confirm("Drop the unsaved changes to " + editor.name + "?")
    )
      return;
    const line = editor.topLine();
    const source = this.text.toggle && !this.text.rendered;
    this.editor = null;
    editor.destroy();
    setChildren(this.root);
    markUnsaved();
    const loaded = this.showText();
    if (source) this.text.toggle.click();
    await loaded;
    const text = this.text;
    text.source.scrollTop = (line - 1) * this.lineHeight(text);
  }

  lineHeight(text) {
    return parseFloat(getComputedStyle(text.source).lineHeight) || 18;
  }

  // topLine is the number of the first line of the source in view.
  topLine(text) {
    if (text.source.hidden) return 1;
    return Math.floor(text.source.scrollTop / this.lineHeight(text)) + 1;
  }

  // unsaved says whether the file has text that a save has not written.
  unsaved() {
    return !!this.editor && this.editor.unsaved();
  }

  // updateMarkdownPane renders a bounded preview and keeps the source
  // available as text when the user switches views.
  updateMarkdownPane(text) {
    if (!text.markdown) return;
    text.preview.hidden = !text.rendered;
    text.source.hidden = text.rendered;
    if (text.rendered) {
      text.preview.innerHTML = renderMarkdown(text.content);
    } else {
      text.pre.textContent = text.content;
      this.numberLines(text);
    }
  }

  // updateCellsPane shows the CSV or TSV rows read so far as a table, its
  // first row as the header, or the source as text. A row the pages read so
  // far cut short is shown as far as it goes.
  updateCellsPane(text) {
    text.preview.hidden = !text.rendered;
    text.source.hidden = text.rendered;
    if (!text.rendered) return;
    const [head, ...body] = parseDelimited(text.content, text.delimiter);
    const width = Math.max(
      head ? head.length : 0,
      ...body.map((row) => row.length),
    );
    const cells = (row, tag) =>
      Array.from({ length: width }, (_, index) =>
        el(tag, {}, row[index] === undefined ? "" : row[index]),
      );
    setChildren(
      text.preview,
      el(
        "table",
        { className: "tv-cells-table" },
        el("thead", {}, el("tr", {}, cells(head || [], "th"))),
        el(
          "tbody",
          {},
          body.map((row) => el("tr", {}, cells(row, "td"))),
        ),
      ),
    );
  }

  // numberLines numbers the lines on show. It counts them in the element, not
  // in the pages read: a page may end inside a line, and markup turns a
  // carriage return into a line break.
  numberLines(text) {
    const shown = text.pre.textContent;
    let count = shown.split("\n").length;
    if (shown === "" || shown.endsWith("\n")) count--;
    text.numbers.textContent = Array.from(
      { length: count },
      (_, index) => index + 1,
    ).join("\n");
  }

  async moreText() {
    const text = this.text;
    text.more.disabled = true;
    try {
      const response = await fetch(
        apiURL(
          "api/text",
          {
            ref: this.media.ref,
            base: this.media.base || undefined,
            offset: text.end || undefined,
          },
          this.media.source,
        ),
      );
      const body = await response.text();
      if (!response.ok)
        throw new Error(body.trim() || "HTTP " + response.status);
      const page = JSON.parse(body);
      if (text.markdown) {
        text.content += page.text;
        if (page.end > markdownPreviewByteLimit) {
          text.rendered = false;
          text.toggle.disabled = true;
          text.toggle.textContent = "Markdown preview limit reached";
        }
        this.updateMarkdownPane(text);
      } else if (text.delimiter) {
        text.content += page.text;
        text.pre.append(page.text);
        this.updateCellsPane(text);
      } else if (text.language) {
        text.content += page.text;
        if (page.end > highlightPreviewByteLimit) {
          text.highlightingLimited = true;
          text.language = "";
          text.pre.textContent = text.content;
        } else {
          text.code.insertAdjacentHTML(
            "beforeend",
            highlightScriptChunk(page.text, text.language),
          );
        }
      } else {
        text.pre.append(page.text);
      }
      if (!text.markdown) this.numberLines(text);
      text.end = page.end;
      text.status.textContent =
        (page.end < page.size
          ? formatBytes(page.end) + " of " + formatBytes(page.size)
          : "") +
        (text.markdown && page.end > markdownPreviewByteLimit
          ? " · showing source after the 2 MiB Markdown preview limit"
          : "") +
        (text.highlightingLimited
          ? " · showing source after the 2 MiB syntax highlighting limit"
          : "");
      text.more.hidden = page.end >= page.size;
    } catch (error) {
      text.status.textContent = "Cannot show as text: " + error.message;
    }
    text.more.disabled = false;
  }

  // plot makes a canvas for one view of the samples, with its pointer
  // handling: a click seeks, a drag zooms to its range, and a sideways or
  // Shift wheel scrolls it; a plain wheel scrolls the page.
  plot(className) {
    const canvas = el("canvas", { className });
    const box = el(
      "div",
      { className: "tv-plot " + className + "-box" },
      canvas,
    );
    canvas.addEventListener("pointerdown", (event) =>
      this.pointerDown(event, canvas),
    );
    canvas.addEventListener("wheel", (event) => this.wheel(event), {
      passive: false,
    });
    return { canvas, box };
  }

  // plotHandle is the bar between the plots, which sets the waveform's height for
  // the pane, so it holds as the pane shows other files.
  plotHandle() {
    this.handle = el("div", {
      className: "tv-plot-handle",
      role: "separator",
      "aria-orientation": "horizontal",
      title: "Drag to resize the waveform",
    });
    this.handle.addEventListener("pointerdown", (event) => {
      event.preventDefault();
      const start = event.clientY;
      const height = this.pane.waveHeight || this.waveDefault();
      const move = (moved) => {
        this.pane.waveHeight = Math.min(
          waveHeightMax,
          Math.max(waveHeightMin, height + moved.clientY - start),
        );
        this.update();
      };
      const up = () => {
        window.removeEventListener("pointermove", move);
        window.removeEventListener("pointerup", up);
      };
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", up);
    });
    return this.handle;
  }

  toggle(which) {
    if (!this.pane) return;
    const shown = this.shown();
    shown[which] = !shown[which];
    this.update();
  }

  waveDefault() {
    return this.media.kind === "video"
      ? videoWaveHeightDefault
      : waveHeightDefault;
  }

  // shown is which plots are on: the pane's for audio, and a video's own, off
  // until asked for, since decoding a video can be slow.
  shown() {
    return this.media.kind === "video" ? this.videoPlots : this.pane;
  }

  // update matches the elements to the pane's settings and draws.
  update() {
    if (!this.player) return;
    const pane = this.pane;
    const shown = this.shown();
    this.waveButton.setAttribute("aria-pressed", String(shown.wave));
    this.specButton.setAttribute("aria-pressed", String(shown.spec));
    this.wave.box.hidden = !shown.wave;
    this.spec.box.hidden = !shown.spec;
    this.handle.hidden = !shown.wave || !shown.spec;
    // Alone, an audio waveform takes the room the spectrogram would; a
    // video's keeps its height, as its player already fills the pane.
    this.wave.box.style.flex =
      shown.spec || this.media.kind === "video"
        ? "0 0 " + (pane.waveHeight || this.waveDefault()) + "px"
        : "1 1 " + this.waveDefault() + "px";
    this.axis.hidden = !shown.wave && !shown.spec;
    this.player.classList.toggle("tv-plots-on", shown.wave || shown.spec);
    if ((shown.wave || shown.spec) && !this.audioData && !this.loading)
      this.analyze();
    this.redraw();
  }

  async analyze() {
    this.loading = true;
    this.status.textContent = "Decoding…";
    try {
      this.audioData = await decodeAudio(
        this.url,
        this.media.properties ? this.media.properties.size : 0,
      );
      this.status.textContent = this.audioData.truncated
        ? "Only the first " + maxAnalysisSeconds / 60 + " minutes are drawn."
        : "";
    } catch (error) {
      this.status.textContent = "Cannot draw the waveform: " + error.message;
    }
    this.loading = false;
    this.renderChannelChoice();
    this.redraw();
  }

  // renderChannelChoice offers the decoded file's channels, and their mix,
  // for the plots; a file of one channel has no choice.
  renderChannelChoice() {
    const count = this.audioData ? this.audioData.channels.length : 0;
    this.channelChoice.hidden = count < 2;
    if (count < 2) {
      setChildren(this.channelChoice);
      return;
    }
    const choices = [{ value: "mix", label: "Mix" }];
    for (let channel = 0; channel < count; channel++)
      choices.push({ value: channel, label: String(channel + 1) });
    const label = el("span", { className: "tv-muted" }, "Channel");
    if (count > maxChannelButtons) {
      const list = el(
        "select",
        {
          "aria-label": "Channel",
          onchange: () =>
            this.setChannel(list.value === "mix" ? "mix" : Number(list.value)),
        },
        choices.map((choice) =>
          el(
            "option",
            {
              value: String(choice.value),
              selected: choice.value === this.channel,
            },
            choice.label === "Mix" ? "Mix" : "Channel " + choice.label,
          ),
        ),
      );
      setChildren(this.channelChoice, label, list);
      return;
    }
    setChildren(
      this.channelChoice,
      label,
      el(
        "span",
        { className: "tv-segmented", role: "group", "aria-label": "Channel" },
        choices.map((choice) =>
          el(
            "button",
            {
              type: "button",
              "aria-pressed": String(choice.value === this.channel),
              "aria-label":
                choice.value === "mix" ? "Mix" : "Channel " + choice.label,
              onclick: () => this.setChannel(choice.value),
            },
            choice.label,
          ),
        ),
      ),
    );
  }

  setChannel(channel) {
    this.channel = channel;
    this.renderChannelChoice();
    this.route();
    this.redraw();
  }

  // route sends the player's sound through the audio context so that one
  // chosen channel plays from every speaker, and Mix plays the file as it
  // is. A player stays on its own output until a channel is first chosen,
  // since it cannot leave the context once it joins.
  route() {
    if (!this.routing && this.channel === "mix") return;
    try {
      if (!this.routing) {
        const Context = window.AudioContext || window.webkitAudioContext;
        if (!Context) throw new Error("this browser has no Web Audio");
        if (!playbackContext) playbackContext = new Context();
        const source = playbackContext.createMediaElementSource(this.player);
        const splitter = playbackContext.createChannelSplitter(
          this.audioData.channels.length,
        );
        // One channel in; the speakers get it on both sides.
        const single = playbackContext.createGain();
        single.channelCount = 1;
        single.channelCountMode = "explicit";
        single.connect(playbackContext.destination);
        this.routing = { source, splitter, single };
      }
      const { source, splitter, single } = this.routing;
      source.disconnect();
      splitter.disconnect();
      if (this.channel === "mix") {
        source.connect(playbackContext.destination);
      } else {
        source.connect(splitter);
        splitter.connect(single, this.channel, 0);
      }
      if (playbackContext.state === "suspended") playbackContext.resume();
    } catch (error) {
      this.status.textContent =
        "Cannot play one channel: " + error.message + "; all channels play.";
    }
  }

  samples() {
    return channelSamples(this.audioData, this.channel);
  }

  duration() {
    if (this.audioData)
      return this.audioData.channels[0].length / this.audioData.rate;
    return this.player && Number.isFinite(this.player.duration)
      ? this.player.duration
      : 0;
  }

  // range is the time range in view: the linked one, the pane's, or all.
  range() {
    if (typeof linkedRange === "function") {
      const linked = linkedRange();
      if (linked) return linked;
    }
    return this.pane && this.pane.range
      ? this.pane.range
      : { start: 0, end: this.duration() || 1 };
  }

  setRange(range) {
    if (typeof setLinkedRange === "function" && setLinkedRange(range)) return;
    this.pane.range = range;
    this.redraw();
    if (typeof renderPaneToolbar === "function") renderPaneToolbar();
  }

  // cursor is the time the playback line marks.
  cursor() {
    if (typeof linkedTime === "function") {
      const linked = linkedTime(this);
      if (linked !== null) return linked;
    }
    return this.player ? this.player.currentTime : 0;
  }

  playbackChanged(name) {
    if (typeof playbackMoved === "function") playbackMoved(this, name);
    if (name === "play") this.follow();
    this.drawOverlays();
  }

  // follow redraws the playback line while the player plays, and pages the
  // view along when it runs past the end.
  follow() {
    const step = () => {
      if (!this.player || this.player.paused) return;
      const time = this.player.currentTime;
      const range = this.range();
      if (time > range.end && range.end < this.duration()) {
        const width = range.end - range.start;
        this.setRange({ start: time, end: time + width });
      }
      if (typeof playbackMoved === "function")
        playbackMoved(this, "timeupdate");
      this.drawOverlays();
      requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  }

  timeAt(event, canvas) {
    const box = canvas.getBoundingClientRect();
    const range = this.range();
    const share = box.width ? (event.clientX - box.left) / box.width : 0;
    return (
      range.start + Math.min(1, Math.max(0, share)) * (range.end - range.start)
    );
  }

  pointerDown(event, canvas) {
    const start = this.timeAt(event, canvas);
    const startX = event.clientX;
    const move = (moved) => {
      this.selection = [start, this.timeAt(moved, canvas)];
      this.drawOverlays();
    };
    const up = (released) => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      this.selection = null;
      const end = this.timeAt(released, canvas);
      if (Math.abs(released.clientX - startX) < 4) {
        this.seek(end);
      } else {
        this.setRange({
          start: Math.min(start, end),
          end: Math.max(start, end),
        });
      }
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  }

  seek(time) {
    if (this.player) this.player.currentTime = time;
    if (typeof playbackMoved === "function")
      playbackMoved(this, "seeked", time);
    this.drawOverlays();
  }

  wheel(event) {
    const sideways = event.shiftKey
      ? event.deltaY || event.deltaX
      : Math.abs(event.deltaX) > Math.abs(event.deltaY)
        ? event.deltaX
        : 0;
    if (!sideways) return;
    event.preventDefault();
    const range = this.range();
    const width = range.end - range.start;
    const delta = Math.sign(sideways) * width * 0.1;
    const start = Math.max(
      0,
      Math.min(this.duration() - width, range.start + delta),
    );
    this.setRange({ start, end: start + width });
  }

  // zoom scales the range about its middle; Fit shows the whole file.
  zoom(factor) {
    const range = this.range();
    const middle = (range.start + range.end) / 2;
    const width = Math.min(
      this.duration(),
      Math.max(0.01, (range.end - range.start) * factor),
    );
    const start = Math.max(
      0,
      Math.min(this.duration() - width, middle - width / 2),
    );
    this.setRange({ start, end: start + width });
  }

  redraw() {
    if (this.editor && this.root.isConnected) this.editor.redraw();
    if (!this.player || !this.root.isConnected) return;
    this.drawAxis();
    this.drawOverlays();
  }

  // current says whether a plot's cache was computed from the samples and
  // range in view, whatever its size.
  current(cache) {
    const range = this.range();
    return (
      cache &&
      cache.samples === this.samples() &&
      cache.start === range.start &&
      cache.end === range.end
    );
  }

  // settled says whether a plot may be computed again for a new size. While
  // the size keeps changing it may not, and the plots are drawn again once
  // it has held for resizeSettleMs.
  settled(plot, size) {
    if (plot.settled === size) return true;
    // Playback draws every frame; only a new size starts the wait again.
    if (plot.pending === size) return false;
    plot.pending = size;
    clearTimeout(plot.timer);
    plot.timer = setTimeout(() => {
      plot.pending = null;
      plot.settled = size;
      this.drawOverlays();
    }, resizeSettleMs);
    return false;
  }

  // size matches a canvas's pixels to its box; 0 when it is not shown.
  size(canvas) {
    const ratio = window.devicePixelRatio || 1;
    const width = Math.round(canvas.clientWidth * ratio);
    const height = Math.round(canvas.clientHeight * ratio);
    if (canvas.width !== width) canvas.width = width;
    if (canvas.height !== height) canvas.height = height;
    return { width, height };
  }

  // timeTicks is the round times in view, which the axis labels and both plots'
  // grids share.
  timeTicks() {
    const range = this.range();
    const room = this.axis.clientWidth || 400;
    return niceTicks(
      range.start,
      range.end,
      Math.max(2, Math.floor(room / 100)),
    );
  }

  drawAxis() {
    const range = this.range();
    const span = range.end - range.start || 1;
    const { values, step } = this.timeTicks();
    const digits = Math.max(0, -Math.floor(Math.log10(step)));
    setChildren(
      this.axis,
      values.map((time) => {
        const place = (time - range.start) / span;
        // A label at an edge stays inside the plot.
        const shift = place < 0.05 ? 0 : place > 0.95 ? -100 : -50;
        return el(
          "span",
          {
            style:
              "left: " +
              place * 100 +
              "%; transform: translateX(" +
              shift +
              "%)",
          },
          time.toFixed(digits) + " s",
        );
      }),
    );
  }

  // drawGrid draws lines at the round times in view, and across at each height.
  drawGrid(context, width, height, color, heights) {
    const range = this.range();
    const span = range.end - range.start || 1;
    const thickness = Math.max(1, Math.round(window.devicePixelRatio || 1));
    context.fillStyle = color;
    this.timeTicks().values.forEach((time) => {
      const x = ((time - range.start) / span) * width;
      context.fillRect(Math.round(x), 0, thickness, height);
    });
    heights.forEach((y) => {
      context.fillRect(0, Math.round(y), width, thickness);
    });
  }

  // drawScale writes a plot's vertical scale at its left, each label inside the
  // plot, on a backing that keeps it readable over whatever is drawn.
  drawScale(context, height, labels, color, backing) {
    const ratio = window.devicePixelRatio || 1;
    const size = 10 * ratio;
    const pad = 2 * ratio;
    context.font = size + "px monospace";
    context.textBaseline = "middle";
    context.textAlign = "left";
    labels.forEach(({ y, text }) => {
      const middle = Math.min(
        height - size / 2 - pad,
        Math.max(size / 2 + pad, y),
      );
      context.fillStyle = backing;
      context.fillRect(
        pad,
        middle - size / 2 - pad / 2,
        context.measureText(text).width + 2 * pad,
        size + pad,
      );
      context.fillStyle = color;
      context.fillText(text, 2 * pad, middle);
    });
  }

  // drawOverlays draws both plots from their cached pixels, with the
  // playback line and any selection over them.
  drawOverlays() {
    if (!this.player || !this.audioData || !this.root.isConnected) return;
    if (this.shown().wave) this.drawWave();
    if (this.shown().spec) this.drawSpectrogram();
  }

  // overlay draws the playback line and a selection on a plot.
  overlay(context, width, height, color) {
    const range = this.range();
    const span = range.end - range.start || 1;
    const x = ((this.cursor() - range.start) / span) * width;
    if (this.selection) {
      const [a, b] = this.selection;
      context.fillStyle = "rgba(31, 99, 196, 0.25)";
      const left = ((Math.min(a, b) - range.start) / span) * width;
      context.fillRect(left, 0, (Math.abs(b - a) / span) * width, height);
    }
    if (x >= 0 && x <= width) {
      context.fillStyle = color;
      context.fillRect(Math.round(x) - 1, 0, 2, height);
    }
  }

  drawWave() {
    const canvas = this.wave.canvas;
    const context = canvas.getContext && canvas.getContext("2d");
    if (!context) return;
    const { width, height } = this.size(canvas);
    if (!width || !height) return;
    const { rate } = this.audioData;
    const samples = this.samples();
    const range = this.range();
    // A new width is drawn stretched from the last until it settles; the
    // height needs no new samples.
    let cache = this.cache.wave;
    if (
      !this.current(cache) ||
      (cache.width !== width && this.settled(this.wave, String(width)))
    ) {
      const low = new Float32Array(width);
      const high = new Float32Array(width);
      const perPixel = ((range.end - range.start) * rate) / width;
      for (let x = 0; x < width; x++) {
        const from = Math.floor(range.start * rate + x * perPixel);
        const to = Math.max(
          from + 1,
          Math.floor(range.start * rate + (x + 1) * perPixel),
        );
        let min = 0;
        let max = 0;
        for (let index = from; index < to && index < samples.length; index++) {
          const sample = samples[index];
          if (sample < min) min = sample;
          if (sample > max) max = sample;
        }
        low[x] = min;
        high[x] = max;
      }
      cache = this.cache.wave = {
        samples,
        start: range.start,
        end: range.end,
        width,
        low,
        high,
      };
    }
    const style = getComputedStyle(document.documentElement);
    const played = style.getPropertyValue("--link").trim() || "#1f63c4";
    const rest = style.getPropertyValue("--muted").trim() || "#6b7887";
    const line = style.getPropertyValue("--line").trim() || "#d7dee6";
    const backing =
      style.getPropertyValue("--surface-sunken").trim() || "#ffffff";
    const amplitudes = [0.5, 0, -0.5];
    const amplitudeY = (amplitude) => ((1 - amplitude) / 2) * height;
    context.clearRect(0, 0, width, height);
    this.drawGrid(context, width, height, line, amplitudes.map(amplitudeY));
    const span = range.end - range.start || 1;
    const cursorX = ((this.cursor() - range.start) / span) * width;
    const { low, high } = cache;
    const scale = cache.width / width;
    for (let x = 0; x < width; x++) {
      const at = Math.floor(x * scale);
      context.fillStyle = x < cursorX ? played : rest;
      const top = ((1 - high[at]) / 2) * height;
      const bottom = ((1 - low[at]) / 2) * height;
      context.fillRect(x, top, 1, Math.max(1, bottom - top));
    }
    this.overlay(
      context,
      width,
      height,
      style.getPropertyValue("--s-bad").trim() || "#c42b2b",
    );
    this.drawScale(
      context,
      height,
      amplitudes.map((amplitude) => ({
        y: amplitudeY(amplitude),
        text: String(amplitude),
      })),
      rest,
      backing,
    );
  }

  drawSpectrogram() {
    const canvas = this.spec.canvas;
    const context = canvas.getContext && canvas.getContext("2d");
    if (!context) return;
    const { width, height } = this.size(canvas);
    if (!width || !height) return;
    const { rate } = this.audioData;
    const samples = this.samples();
    const range = this.range();
    // A new size is drawn stretched from the last until it settles; then
    // only a new width needs the spectra again.
    let cache = this.cache.spec;
    const current = this.current(cache);
    if (
      !current ||
      ((cache.width !== width || cache.height !== height) &&
        this.settled(this.spec, width + "x" + height))
    ) {
      if (!current || cache.width !== width) {
        // A window of about 32 ms, as a power of two.
        const size = Math.min(
          4096,
          Math.max(256, 2 ** Math.round(Math.log2(rate * 0.032))),
        );
        const bins = size / 2;
        const levels = new Float32Array(width * bins);
        const column = new Float32Array(bins);
        const perPixel = ((range.end - range.start) * rate) / width;
        let loudest = -Infinity;
        for (let x = 0; x < width; x++) {
          const middle = Math.floor(range.start * rate + (x + 0.5) * perPixel);
          magnitudes(samples, middle - bins, size, column);
          for (let bin = 0; bin < bins; bin++) {
            const level = 20 * Math.log10(column[bin] + 1e-10);
            levels[x * bins + bin] = level;
            if (level > loudest) loudest = level;
          }
        }
        cache = this.cache.spec = {
          samples,
          start: range.start,
          end: range.end,
          width,
          bins,
          levels,
          loudest,
        };
        this.spec.box.dataset.top = formatRate(rate / 2);
      }
      const { bins, levels, loudest } = cache;
      const image = context.createImageData(width, height);
      for (let y = 0; y < height; y++) {
        const bin = Math.min(
          bins - 1,
          Math.floor((1 - (y + 0.5) / height) * bins),
        );
        for (let x = 0; x < width; x++) {
          const level =
            (levels[x * bins + bin] - loudest + spectrogramRange) /
            spectrogramRange;
          const color = Math.round(Math.min(1, Math.max(0, level)) * 255) * 3;
          const offset = (y * width + x) * 4;
          image.data[offset] = viridisTable[color];
          image.data[offset + 1] = viridisTable[color + 1];
          image.data[offset + 2] = viridisTable[color + 2];
          image.data[offset + 3] = 255;
        }
      }
      // The pixels live on a canvas of their own, which a new size draws
      // stretched.
      const pixels = document.createElement("canvas");
      pixels.width = width;
      pixels.height = height;
      pixels.getContext("2d").putImageData(image, 0, 0);
      cache.height = height;
      cache.pixels = pixels;
    }
    context.drawImage(cache.pixels, 0, 0, width, height);
    const ratio = window.devicePixelRatio || 1;
    const nyquist = rate / 2;
    const frequencies = niceTicks(
      0,
      nyquist,
      Math.max(2, Math.floor(height / (40 * ratio))),
    ).values.filter((hertz) => hertz > 0);
    const frequencyY = (hertz) => (1 - hertz / nyquist) * height;
    this.drawGrid(
      context,
      width,
      height,
      "rgba(255, 255, 255, 0.25)",
      frequencies.map(frequencyY),
    );
    this.overlay(context, width, height, "#ffffff");
    this.drawScale(
      context,
      height,
      frequencies.map((hertz) => ({
        y: frequencyY(hertz),
        text: formatFrequency(hertz),
      })),
      "#ffffff",
      "rgba(0, 0, 0, 0.55)",
    );
  }

  dispose() {
    this.disposed = true;
    if (this.editor) this.editor.destroy();
    if (this.image) this.image.dispose();
    if (this.player && !this.player.paused) this.player.pause();
    if (this.resizer) this.resizer.disconnect();
    if (this.wave) clearTimeout(this.wave.timer);
    if (this.spec) clearTimeout(this.spec.timer);
    if (this.routing) {
      this.routing.source.disconnect();
      this.routing.splitter.disconnect();
      this.routing.single.disconnect();
    }
    this.root.remove();
  }
}

// The handle between the panes and the table sets the panes' height.
function startPanesHandle() {
  const handle = document.getElementById("tv-panes-handle");
  const area = document.getElementById("tv-panes");
  handle.addEventListener("pointerdown", (event) => {
    event.preventDefault();
    const start = event.clientY;
    const height = area.offsetHeight;
    const move = (moved) => {
      const next = Math.max(160, height + moved.clientY - start);
      area.style.height = next + "px";
    };
    const up = () => {
      window.removeEventListener("pointermove", move);
      window.removeEventListener("pointerup", up);
      tabViews.forEach((view) => view.redraw());
    };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  });
}

// renderPaneToolbar lays out the zoom controls, which act on the active
// pane's current file.
function renderPaneToolbar() {
  const toolbar = document.getElementById("tv-pane-toolbar");
  if (!toolbar) return;
  const pane = activePane();
  const view = pane && tabViews.get(pane.current);
  const audio = view && view.player;
  const range = audio ? view.range() : null;
  const image = view && view.image && view.image.loaded() ? view.image : null;
  const zoomable = Boolean(audio || image);
  const followed = rowFollowed();
  setChildren(
    toolbar,
    typeof linkToggle === "function" ? linkToggle() : null,
    el(
      "button",
      {
        type: "button",
        title: "Give every pane the same share of the space",
        disabled: !panes.layout || panes.layout.type === "pane",
        onclick: () => {
          equalizeSizes(panes.layout);
          renderPanes();
        },
      },
      "Equal sizes",
    ),
    followed === null
      ? null
      : el(
          "span",
          { className: "tv-muted tv-row-followed" },
          "Row " +
            followed.toLocaleString("en-US") +
            " · ↑↓ change every pane of the row",
        ),
    el("span", { className: "tv-spacer" }),
    el("span", { className: "tv-muted" }, "Zoom"),
    el(
      "span",
      { className: "tv-segmented" },
      el(
        "button",
        {
          type: "button",
          "aria-label": "Zoom out",
          disabled: !zoomable,
          onclick: () => zoomActive(2),
        },
        "−",
      ),
      el(
        "button",
        {
          type: "button",
          "aria-label": "Zoom in",
          disabled: !zoomable,
          onclick: () => zoomActive(0.5),
        },
        "+",
      ),
      el(
        "button",
        { type: "button", disabled: !zoomable, onclick: () => zoomActive(0) },
        "Fit",
      ),
    ),
    range
      ? el(
          "span",
          { className: "tv-range" },
          range.start.toFixed(2) + " – " + range.end.toFixed(2) + " s",
        )
      : null,
    image
      ? el(
          "span",
          { className: "tv-range", "aria-label": "Image scale" },
          Math.round(image.scale * 100) + "%",
        )
      : null,
    el(
      "span",
      { className: "tv-muted tv-hint" },
      image
        ? "Ctrl+wheel to zoom at the pointer · drag to move"
        : "drag on a plot to zoom to a range · Shift+wheel to scroll · click to seek",
    ),
  );
}

// zoomActive zooms the active pane's audio, or the linked panes, by a
// factor, or fits it for 0.
function zoomActive(factor) {
  const pane = activePane();
  const view = pane && tabViews.get(pane.current);
  // An image zooms on its own, never with linked panes.
  if (view && view.image) {
    if (factor)
      view.image.zoomAt(factor < 1 ? imageZoomStep : 1 / imageZoomStep);
    else view.image.fit();
    renderPaneToolbar();
    return;
  }
  if (!view || !view.player) return;
  if (factor) {
    view.zoom(factor);
  } else if (!setLinkedRange(null)) {
    // Linked panes fit the longest file; one pane fits its own.
    view.setRange({ start: 0, end: view.duration() || 1 });
  }
  renderPaneToolbar();
}
