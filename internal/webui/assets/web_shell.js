// The controls of the application and Recent jobs pages name an action in
// data-action (click), data-change-action, or data-toggle-action, with any
// arguments as JSON in data-args. A Content-Security-Policy forbids inline
// handlers, and only these actions can run, so a control cannot call anything
// else on the page.
(() => {
  const actions = {
    cancelRun: (el) => cancelRun(el.dataset.project, el.dataset.run),
    changeLogStream: (el) => changeLogStream(el.value),
    chooseArtifactLaunch: (el, args) => chooseArtifactLaunch(...args, el),
    clearSelectedJobs: () => clearSelectedJobs(),
    closeArtifactLaunch: () => closeArtifactLaunch(),
    closeDrawer: () => closeDrawer(),
    closeOutputModal: () => closeOutputModal(),
    controlSelectedRunJobs: (_, args) => controlSelectedRunJobs(...args),
    resubmitSelectedRunJobs: () => resubmitSelectedRunJobs(),
    resubmitRunJob: (_, args) => resubmitRunJob(...args),
    previewResubmit: () => confirmResubmit(true),
    confirmResubmit: () => confirmResubmit(),
    closeResubmitDialog: () => closeResubmitDialog(),
    openCreateBasedirDialog: () => openCreateBasedirDialog(),
    closeCreateBasedirDialog: () => closeCreateBasedirDialog(),
    openScheduleQueueDialog: (el) => openScheduleQueueDialog(el),
    closeScheduleQueueDialog: () => closeScheduleQueueDialog(),
    updateResubmitPreview: () => updateResubmitPreview(),
    copyCommandGuide: (el) => copyCommandGuide(el.closest("pre"), el),
    sendToTerminal: (el) => sendButtonPressed(el),
    sendModalOutput: () => sendModalOutput(),
    sendLogTail: () => sendLogTail(),
    copyIdentityValue: (el) => copyIdentityValue(el),
    copyJobsValue: (el) => copyJobsValue(el),
    copyLogTail: (el) => copyLogTail(el),
    copyModalOutput: (el) => copyModalOutput(el),
    copySelectedJobs: (el, args) =>
      copySelectedJobs(el.dataset.project, el.dataset.run, ...args),
    deleteProject: (el) => deleteProject(el.dataset.project),
    deleteRun: (el) => deleteRun(el.dataset.project, el.dataset.run),
    focusMatrixJob: (_, args) => focusMatrixJob(...args),
    generateLauncherConfig: () => generateLauncherConfig(),
    historySearchAddCondition: () => historySearchAddCondition(),
    historySearchAddScope: () => historySearchAddScope(),
    historySearchBasedirChanged: (el) => historySearchBasedirChanged(el),
    historySearchExample: (_, args) => historySearchExample(...args),
    historySearchPage: (_, args) => historySearchPage(...args),
    historySearchProjectChanged: (el) => historySearchProjectChanged(el),
    historySearchRemoveCondition: (el) => historySearchRemoveCondition(el),
    historySearchRemoveScope: (el) => historySearchRemoveScope(el),
    historySearchToggleCustomRange: (el) => historySearchToggleCustomRange(el),
    historySearchUpdateTarget: (el) => historySearchUpdateTarget(el),
    historySearchUpdateValueControl: (el) =>
      historySearchUpdateValueControl(el),
    loadArtifactDirectory: (_, args) => loadArtifactDirectory(...args),
    loadArtifactText: (_, args) => loadArtifactText(...args),
    log: (el) =>
      log(
        el.dataset.project,
        el.dataset.logRun,
        el.dataset.logJob,
        el.dataset.attempt,
        el.dataset.logMode,
      ),
    moreArtifactTable: () => moreArtifactTable(),
    moreArtifactText: () => moreArtifactText(),
    openArtifact: (_, args) => openArtifact(...args),
    openArtifactInEditor: (_, args) => openArtifactInEditor(...args),
    openMatrixCell: (el) => openMatrixCell(el),
    popupMenuToggled: (el) => popupMenuToggled(el),
    refreshWithBasedirs: () => refreshWithBasedirs(),
    removeQueueJob: (el) =>
      removeQueueJob(el.dataset.project, el.dataset.job, el.dataset.label),
    saveQueueJob: (el) =>
      saveQueueJob(el.dataset.project, el.dataset.job, el.closest("tr")),
    selectAllRunJobs: () => selectAllRunJobs(),
    selectFailedJobs: () => selectFailedJobs(),
    selectFailedUnfinishedJobs: () => selectFailedUnfinishedJobs(),
    selectJobAttempt: (_, args) => selectJobAttempt(...args),
    setMatrixAxis: (el) => setMatrixAxis(el),
    setTableColumn: (el) => setTableColumn(el),
    showArtifacts: (_, args) => showArtifacts(...args),
    showConfig: (_, args) => showConfig(...args),
    showDiagnosis: (el) => showDiagnosis(el),
    showJobReport: (el) => showJobReport(el),
    showLaunchLog: (_, args) => showLaunchLog(...args),
    showLaunches: (_, args) => showLaunches(...args),
    showLog: (el) =>
      showLog(
        el.dataset.project,
        el.dataset.run,
        el.dataset.job,
        el.dataset.attempt,
        "stdout",
        el.dataset.logMode,
      ),
    showNotes: (el) => showNotes(el),
    showProbes: (el) => showProbes(el),
    showNotificationConfig: () => showNotificationConfig(),
    showOriginalOutput: (el) =>
      showOriginalOutput(el.dataset.run, el.dataset.job, el),
    showPath: (el) => showPath(el.dataset.path),
    showRecoverRun: (el) => showRecoverRun(el.dataset.project, el.dataset.run),
    showRunFiles: (_, args) => showRunFiles(...args),
    showRunReport: (el) => showRunReport(el),
    startArtifactLaunch: (_, args) => startArtifactLaunch(...args),
    stopLaunch: (_, args) => stopLaunch(...args),
    toggleAllNotificationBells: (el) => toggleAllNotificationBells(el),
    toggleArtifactMarkdown: () => toggleArtifactMarkdown(),
    toggleDrawer: () => toggleDrawer(),
    toggleJobsNotifications: () => toggleJobsNotifications(),
    toggleJobsSidebar: (el) => toggleJobsSidebar(el),
    toggleNotificationBell: (el) => toggleNotificationBell(el),
    toggleReportRedaction: () => toggleReportRedaction(),
    toggleReportSource: () => toggleReportSource(),
    toggleRunNotifications: () => toggleRunNotifications(),
    toggleSettingsMenu: () => toggleSettingsMenu(),
    showPorts: () => showPorts(),
    toggleTerminalPanel: () => toggleTerminalPanel(),
    openTerminalHere: () => openTerminalHere(),
    toggleSidebarBasedir: (el) => toggleSidebarBasedir(el),
    toggleSidebarProject: (el) => toggleSidebarProject(el),
    closeOutputModalOnBackdrop: (el, _, event) => {
      if (event.target === el) closeOutputModal();
    },
    reloadPage: () => location.reload(),
    submitNotificationConfig: () =>
      document.getElementById("notification-config-editor").requestSubmit(),
  };
  const run = (element, name, event) => {
    if (!Object.hasOwn(actions, name)) {
      console.error("rotari: unknown page action " + name);
      return;
    }
    actions[name](element, JSON.parse(element.dataset.args || "[]"), event);
  };
  // Clicks run every action from the target outward, as bubbling would.
  document.addEventListener("click", (event) => {
    for (let element = event.target; element; element = element.parentElement) {
      if (element.dataset?.action) run(element, element.dataset.action, event);
    }
  });
  // These are caught on their way down: a toggle event does not bubble.
  for (const [type, key] of [
    ["change", "changeAction"],
    ["toggle", "toggleAction"],
  ]) {
    document.addEventListener(
      type,
      (event) => {
        const name = event.target.dataset?.[key];
        if (name) run(event.target, name, event);
      },
      true,
    );
  }
})();

// copyJobsValue copies the value of a copy button the server draws (writeJobsCopyButton in
// assets.go), on the Recent jobs page and in either page's Settings menu, and shows a
// check mark for a moment; copyJobsValueFallback is for a browser without the clipboard API.
function copyJobsValueFallback(value) {
  const input = document.createElement("textarea");
  input.value = value;
  input.style.position = "fixed";
  input.style.opacity = "0";
  document.body.append(input);
  input.select();
  const copied = document.execCommand("copy");
  input.remove();
  if (!copied) throw new Error("Copy failed");
}

async function copyJobsValue(button) {
  const value = button.dataset.copyValue;
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      try {
        await navigator.clipboard.writeText(value);
      } catch (error) {
        copyJobsValueFallback(value);
      }
    } else {
      copyJobsValueFallback(value);
    }
  } catch (error) {
    alert(error.message);
    return;
  }
  // Show the same check-mark feedback as the main Web UI, then
  // restore the button.
  // A tooltip empties the title while it shows it (web_app_tooltips.js).
  const title =
    button.dataset.copyTitle || button.dataset.tooltipTitle || button.title;
  button.dataset.copyTitle = title;
  button.classList.add("copied");
  button.title = "Copied!";
  button.setAttribute("aria-label", "Copied!");
  button.innerHTML =
    '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 4 4L19 6"></path></svg>';
  clearTimeout(button.copyResetTimer);
  button.copyResetTimer = setTimeout(() => {
    button.classList.remove("copied");
    button.title = title;
    button.setAttribute("aria-label", title);
    button.innerHTML =
      '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 9H5a1 1 0 0 0-1 1v9a1 1 0 0 0 1 1h9a1 1 0 0 0 1-1v-4"></path><rect x="9" y="4" width="11" height="11" rx="1"></rect></svg>';
  }, 1200);
}

// shellQuote makes a value one word of a shell command, the same in POSIX shells, tcsh,
// and fish: it goes in single quotes, and each ' and \ goes outside them as \'
// and \\, which every one of those shells reads as the character itself. Which shell will
// read it is not known, and could be a program running in it, so the form does not depend
// on one. Control characters stay as they are; sending refuses them. shellWord leaves a
// value that needs no quotes as it is.
function shellQuote(value) {
  return "'" + String(value ?? "").replace(/['\\]/g, "'\\$&'") + "'";
}
// formatBytes says a size in binary units, as the artifact list and the Explorer's upload do.
function formatBytes(size) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  let value = size;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return (unit ? value.toFixed(1) : String(value)) + " " + units[unit];
}
function shellWord(value) {
  value = String(value ?? "");
  return /^[A-Za-z0-9_\/.:=@%+,-]+$/.test(value) ? value : shellQuote(value);
}

// The terminal panel along the bottom of the page, with a tab for each shell of the
// page's project, as an editor keeps a window's terminals with its folder. Shells live
// on the server, and every page load lists them, attaches to the tab this browser tab
// last showed for the project, and replays recent output, so following a link ends none
// of them. A tab says which shell, and a pane says where it shows, in up to four panes
// as columns of rows. Only shells shown in a pane are connected; the others carry on with no one
// reading, and replay when shown. Moving between projects with the panel open starts nothing: browsing
// must not leave a shell in every project. Nothing loads until the panel first opens; a
// page without the top bar's Terminal button has no terminal to offer.
(() => {
  // The panel can have a window of its own, whose page holds nothing else. Its path is
  // windowPath and then the path of a page of the project it shows.
  const windowPath = "/_terminal/window";
  const inWindow = document.documentElement.hasAttribute(
    "data-terminal-window",
  );
  // demo stands in for the server in a static demo, whose shells are recordings
  // (web_static_terminal.js). What needs the server is then left out, or refused.
  const demo = window.staticTerminal || null;
  const openKey = "rotari-terminal-open";
  const heightKey = "rotari-terminal-height";
  const widthKey = "rotari-terminal-width";
  const placeKey = "rotari-terminal-place";
  // The line that marks where the panel is, in a picture of the window.
  const placeLines = {
    bottom: "M1.5 9.5h13",
    left: "M5.5 2.5v11",
    right: "M10.5 2.5v11",
  };
  // The bar's pictures, drawn in a 16 by 16 box: a string is a path, and an object a rectangle.
  const paneFrame = { x: 1.5, y: 2.5, width: 13, height: 11, rx: 1.5 };
  const icons = {
    clear: [
      "M2.5 4.5h8",
      "M2.5 8h8",
      "M2.5 11.5h4.5",
      "M10 10l3.5 3.5",
      "M13.5 10L10 13.5",
    ],
    closePane: [paneFrame, "M6 6l4 4", "M10 6l-4 4"],
    // Sliders.
    options: [
      "M2 4.5h6.5",
      "M11.5 4.5H14",
      "M10 3v3",
      "M2 11.5h2.5",
      "M7.5 11.5H14",
      "M6 10v3",
    ],
    maximize: [
      "M9.5 2.5h4v4",
      "M13.5 2.5L9 7",
      "M6.5 13.5h-4v-4",
      "M2.5 13.5L7 9",
    ],
    restore: [
      "M13.5 2.5L9.5 6.5",
      "M9.5 3v3.5H13",
      "M2.5 13.5l4-4",
      "M6.5 13V9.5H3",
    ],
    hide: ["M3.5 12.5h9"],
    // A clock with its hand turned back: where the shells have been.
    recentDirs: [
      "M2.5 8a5.5 5.5 0 1 0 1.6-3.9",
      "M2.5 2.5v2.5H5",
      "M8 5v3l2 1.5",
    ],
    newTab: ["M8 3.5v9", "M3.5 8h9"],
    copy: [
      { x: 5.5, y: 5.5, width: 8, height: 8, rx: 1 },
      "M10.5 3.5v-1h-8v8h1",
    ],
    rename: ["M10 3.5l2.5 2.5L6 12.5H3.5V10z", "M8.5 5l2.5 2.5"],
    endShell: ["M4.5 4.5l7 7", "M11.5 4.5l-7 7"],
    moveShell: ["M2.5 8h8", "M8 5l3 3-3 3", "M13.5 3.5v9"],
    // A play mark: run something here.
    launch: ["M5 3.5l7.5 4.5L5 12.5z"],
    // A prompt's chevron over lines: the commands run in a pane.
    commands: [
      "M2.5 3.5l2.5 2-2.5 2",
      "M7 7.5h6.5",
      "M2.5 10.5h11",
      "M2.5 13.5h7.5",
    ],
    // A socket with its two holes.
    ports: [
      { x: 2, y: 2, width: 12, height: 12, rx: 3 },
      "M6 6v3",
      "M10 6v3",
      "M6.5 11.5h3",
    ],
    overview: [
      { x: 1.5, y: 2.5, width: 5.5, height: 4.5, rx: 1 },
      { x: 9, y: 2.5, width: 5.5, height: 4.5, rx: 1 },
      { x: 1.5, y: 9, width: 5.5, height: 4.5, rx: 1 },
      { x: 9, y: 9, width: 5.5, height: 4.5, rx: 1 },
    ],
    projectLink: [
      "M6.5 9.5l3-3",
      "M7 4.5l1.5-1.5a2.5 2.5 0 0 1 3.5 3.5L10.5 8",
      "M9 11.5L7.5 13A2.5 2.5 0 0 1 4 9.5L5.5 8",
    ],
    projectUnlink: [
      "M6.5 9.5l3-3",
      "M7 4.5l1.5-1.5a2.5 2.5 0 0 1 3.5 3.5L10.5 8",
      "M9 11.5L7.5 13A2.5 2.5 0 0 1 4 9.5L5.5 8",
      "M2 2l12 12",
    ],
  };
  // drawIcon replaces what a button shows with a picture. Its label names it for those who
  // cannot see the picture, and its title for those who point at it.
  const drawIcon = (button, shapes) => {
    const svgNS = "http://www.w3.org/2000/svg";
    const icon = document.createElementNS(svgNS, "svg");
    icon.setAttribute("viewBox", "0 0 16 16");
    icon.setAttribute("aria-hidden", "true");
    for (const shape of shapes) {
      const element = document.createElementNS(
        svgNS,
        typeof shape === "string" ? "path" : "rect",
      );
      if (typeof shape === "string") element.setAttribute("d", shape);
      else
        for (const [name, value] of Object.entries(shape))
          element.setAttribute(name, String(value));
      icon.append(element);
    }
    button.classList.add("terminal-icon");
    button.replaceChildren(icon);
  };
  const shownKey = "rotari-terminal-shell";
  const layoutKey = "rotari-terminal-layout";
  // The panes last shown, with their group, which a page of another group reads for the
  // state directory's own shells among them.
  const lastPanesKey = "rotari-terminal-last-panes";
  const projectLinkKey = "rotari-terminal-project-link";
  const projectPathKey = "rotari-terminal-project-path";
  // What a browser tab's panes showed for each project, which goes to its window and back.
  const isPaneKey = (key) =>
    typeof key === "string" &&
    (key.startsWith(shownKey + ":") ||
      key.startsWith(layoutKey + ":") ||
      key === lastPanesKey);
  const isHandoverKey = (key) =>
    isPaneKey(key) || key === projectLinkKey || key === projectPathKey;
  // A browser tab whose panel is in a window says so here, so that following a link finds
  // the window again rather than taking its shells.
  const windowedKey = "rotari-terminal-windowed";
  const windowTokenKey = "rotari-terminal-window-token";
  // A window says it is there this often, and a page loaded while it was waits this long
  // to hear it before putting the panel back.
  const windowBeat = 1000;
  // The project page this browser tab last had its window follow, so that the window
  // follows the page only when the page moves to another project, and a project chosen
  // in the window stays until then.
  const followedKey = "rotari-terminal-followed";
  const windowWait = 3000;
  // A window takes the panes its page handed it in its address, once.
  if (inWindow && location.hash.length > 1) {
    try {
      const handover = JSON.parse(decodeURIComponent(location.hash.slice(1)));
      for (const [key, value] of Object.entries(handover)) {
        if (isHandoverKey(key) && typeof value === "string")
          sessionStorage.setItem(key, value);
      }
    } catch {}
    history.replaceState(null, "", location.pathname + location.search);
  }
  // A page that asked for a shell in its place, such as a run's directory, opens the window
  // on its project with that place, for the next shell started.
  let placeOverride = "";
  if (inWindow) {
    placeOverride = new URLSearchParams(location.search).get("start") || "";
    if (placeOverride) history.replaceState(null, "", location.pathname);
  }
  const maximizedKey = "rotari-terminal-maximized";
  const fontSizeKey = "rotari-terminal-font-size";
  // "0" turns off the line that keeps a command at the top of its scrolled output.
  // The name of a font installed on the browser's machine, before the page's own.
  const fontKey = "rotari-terminal-font";
  const maxFontName = 100;
  // "1" has a Mac's Option send Meta, and anything else leaves it typing characters.
  const optionMetaKey = "rotari-terminal-option-meta";
  // "1" lets programs in the terminal copy to the clipboard, and anything else does not.
  const programsCopyKey = "rotari-terminal-osc52";
  const stickyKey = "rotari-terminal-sticky";
  const defaultFontSize = 13;
  const minFontSize = 8;
  const maxFontSize = 32;
  // Lines each pane keeps: room for the default replay of lines of 26 bytes or more,
  // at about 12 bytes a cell, some 24 MB for a 200-column pane when full.
  const terminalScrollback = 10000;
  const shellsPath = "/_terminal/shells";
  const projectsPath = "/_terminal/projects";
  // How often a page in view picks up shells started or ended from elsewhere, for its tabs
  // and the count on the Terminal button, with the panel open or not.
  const shellsRefresh = 5000;
  // A hidden page asks less often, for the desktop notifications of commands ending.
  const hiddenShellsRefresh = 30000;
  // How often any open page says so, whether its panel is open or in view, which keeps
  // the shells. Browsers slow a background page's timers to about this. It is far under
  // the server's idle limit.
  const aliveInterval = 60000;
  const minHeight = 120;
  const minWidth = 320;
  const minContentWidth = 400;
  const maxPanes = 4;
  const minPaneWidth = 200;
  const minPaneHeight = 100;
  // Colours programs ask for by name, and the tokens that hold them.
  const themeTokens = {
    background: "background",
    foreground: "foreground",
    cursor: "cursor",
    selectionBackground: "selection",
    black: "black",
    red: "red",
    green: "green",
    yellow: "yellow",
    blue: "blue",
    magenta: "magenta",
    cyan: "cyan",
    white: "white",
    brightBlack: "bright-black",
    brightRed: "bright-red",
    brightGreen: "bright-green",
    brightYellow: "bright-yellow",
    brightBlue: "bright-blue",
    brightMagenta: "bright-magenta",
    brightCyan: "bright-cyan",
    brightWhite: "bright-white",
  };
  const closeTakenOver = 4001;
  const closeExited = 4002;
  const closeFailed = 4000;
  const closeNoShell = 4005;
  const scriptNonce = document.currentScript?.nonce || "";
  // The terminal belongs to the server, not to a basedir, so its requests skip the
  // application script's wrapper, which puts a mounted basedir's prefix on every path.
  // This script runs first.
  const rootFetch = window.fetch;
  const serverFetch = (path, ...args) => {
    if (demo) return demo.fetch(path, ...args);
    // Terminal project lookups and links need the page's registry, even in
    // the separate terminal window where there is no application script.
    const mount = pagePath().match(/^\/_basedir\/[^/]+\.[^/]+/);
    if (mount && (path.startsWith("/_terminal/") || path.startsWith("/api/")))
      path = mount[0] + path;
    return rootFetch.call(window, path, ...args);
  };
  let panel,
    panesBox,
    groups,
    ownLabel,
    tabs,
    add,
    sharedPart,
    sharedTabs,
    sharedAdd,
    launchButton,
    viewerButton,
    editorButton,
    dirsButton,
    commandsButton,
    portsButton,
    splitRightButton,
    splitDownButton,
    closePaneButton,
    placeButton,
    projectLinkButton,
    maximize;
  let shells = [];
  let shellLimit = 0;
  let groupLimit = 0;
  let here = { basedir: "", project: "", dir: "" }; // The terminal's place.
  let projectLinked = true;
  let terminalPath = "";
  let groupSerial = 0;
  let beginSerial = 0;
  let changingGroup = false;
  let groupPending = false;
  let tabsDrawn = "";
  let groupsDrawn = "";
  let startAsked = false; // Someone opened the panel: start a shell if there is none.
  let newAsked = false; // Someone asked for a new shell here.
  let listSerial = 0;
  let latestList = null;
  let endingHere = new Set(); // Shells this page asked to end, which need no telling.
  let terminalWindow = null; // The window the panel moved to, while it is open.
  let windowTimer;
  // Loaded while the panel was in a window, this page waits to hear from it.
  let awaitingWindow = false;
  if (!inWindow) {
    try {
      awaitingWindow = sessionStorage.getItem(windowedKey) === "1";
    } catch {}
  }
  // What a connection brought and xterm.js has not been given (see giveOutput), how many
  // bytes of it came after the replay, and how many of the bytes given are not parsed yet.
  const emptyQueue = () => ({ messages: [], waiting: 0, unparsed: 0 });
  // newPane makes a place to show a shell: one terminal screen, and one connection to
  // the shell it shows. All of a connection's state is its pane's own.
  const newPane = () => ({
    element: null,
    status: null,
    action: null,
    term: null,
    fit: null,
    observer: null,
    viewport: null,
    socket: null,
    shown: null, // The ID of the shell this pane shows.
    queue: emptyQueue(),
    answered: false, // xterm.js is parsing output whose questions were answered before.
    fellBehind: null, // The ID of a shell whose output it could not keep up with, until said.
    pendingSend: null, // A command waiting for this pane to connect to a shell.
    heldResize: null, // The last size a drag gave it, for its shell when the drag ends.
    connectSerial: 0,
    waitingToOpen: false,
    retryTimer: undefined,
    retryDelay: 1000,
    // What to do when this tab next becomes visible: a tab nobody is looking at
    // neither connects nor retries. Browsers make connections to a server wait for
    // each other, and old tabs retrying would hold up the tab in use.
    whenVisible: null,
    letGo: false, // The page was left while this pane had its shell.
  });
  // What the bar's buttons and sending from the page act on. It exists before the panel
  // does, since a command can wait for the panel to open.
  let focused = newPane();
  // The panes in the order they appear. A shell is never in two of them: a second
  // connection would take it from the first.
  let panes = [focused];
  // Where they are: columns side by side, each holding panes one above another. A share
  // is a part of what holds it, and the shares of its neighbors add up to one.
  let columns = [{ share: 1, rows: [{ share: 1, pane: focused }] }];
  const readingOrder = () =>
    columns.flatMap((column) => column.rows.map((row) => row.pane));
  const handles = [];
  // A panel too narrow for screens side by side stacks everything, and the columns stay as
  // they are for when it has room. At the bottom, its width is the window's.
  const stackedUnder = 720;
  let laidStacked = false;
  const paneShowing = (id) => panes.find((pane) => pane.shown === id);

  // A window's panel is open as long as the window is, which says nothing of the pages'.
  const remember = (open) => {
    if (inWindow) return;
    try {
      localStorage.setItem(openKey, open ? "1" : "0");
    } catch {}
  };
  const remembered = () => {
    try {
      const open = localStorage.getItem(openKey);
      // A demo shows its terminal until someone closes it.
      return demo && open === null ? true : open === "1";
    } catch {
      return false;
    }
  };
  // The page cannot lose all its room to the panel, nor the panel all of its own.
  const clampHeight = (height) =>
    Math.max(
      minHeight,
      Math.min(height, Math.max(minHeight, innerHeight - minHeight)),
    );
  // The page beside a panel needs its sidebar, which someone can resize, and room for the
  // rest. Before the page exists there is no sidebar to measure, so this runs again then.
  const pageWidthNeeded = () =>
    (document.querySelector(".sidebar")?.offsetWidth || 0) + minContentWidth;
  const clampWidth = (width) =>
    Math.max(
      minWidth,
      Math.min(width, Math.max(minWidth, innerWidth - pageWidthNeeded())),
    );
  const root = document.documentElement;
  const rememberedMaximized = () => {
    try {
      return localStorage.getItem(maximizedKey) === "1";
    } catch {
      return false;
    }
  };
  const applyMaximized = (maximized) => {
    root.classList.toggle("terminal-maximized", maximized);
    if (!maximize) return;
    const label = maximized ? "Restore" : "Maximize";
    drawIcon(maximize, maximized ? icons.restore : icons.maximize);
    maximize.title = maximized
      ? "Restore the panel's size"
      : "Give the panel the whole window";
    maximize.setAttribute("aria-label", label);
    maximize.setAttribute("aria-pressed", String(maximized));
  };
  const toggleMaximized = () => {
    const maximized = !root.classList.contains("terminal-maximized");
    applyMaximized(maximized);
    try {
      localStorage.setItem(maximizedKey, maximized ? "1" : "0");
    } catch {}
    focused.term?.focus();
  };
  // A value someone edited or an older version left must not make the shell unreadable.
  const savedFontSize = () => {
    try {
      const size = Number(localStorage.getItem(fontSizeKey));
      if (Number.isInteger(size) && size >= minFontSize && size <= maxFontSize)
        return size;
    } catch {}
    return defaultFontSize;
  };
  const changeFontSize = (step) => {
    const { term } = focused;
    term?.focus();
    if (!term) return;
    const size = term.options.fontSize + step;
    if (size < minFontSize || size > maxFontSize) return;
    for (const pane of panes) pane.term.options.fontSize = size;
    // Fewer or more cells fit now, and the shells hear of it through the resize.
    fitPanes();
    try {
      localStorage.setItem(fontSizeKey, String(size));
    } catch {}
  };
  const fontButton = (text, label, step) => {
    const button = document.createElement("button");
    button.type = "button";
    button.textContent = text;
    button.title = label;
    button.setAttribute("aria-label", label);
    button.onclick = () => changeFontSize(step);
    return button;
  };
  // Where the panel sits. Its height at the bottom and its width at a side are kept apart,
  // so that moving it and back finds each as it was.
  const chosenPlace = () => {
    try {
      const place = localStorage.getItem(placeKey);
      if (place === "left" || place === "right") return place;
    } catch {}
    return "bottom";
  };
  let chosen = chosenPlace();
  // A page narrower than its layouts expect is the danger of a panel at a side, and the
  // sidebar of a narrow window needs the left edge. The choice stays for a wider window.
  const wideWindow = window.matchMedia?.("(min-width: 1000px)");
  const panelPlace = () =>
    inWindow || wideWindow?.matches === false ? "bottom" : chosen;
  const panelSizes = {
    height: {
      key: heightKey,
      variable: "--terminal-saved-height",
      clamp: clampHeight,
    },
    width: {
      key: widthKey,
      variable: "--terminal-saved-width",
      clamp: clampWidth,
    },
  };
  const panelAxis = () => (panelPlace() === "bottom" ? "height" : "width");
  const applySize = (axis, size) => {
    // Only an open panel takes room, which web_shell.css decides from this.
    root.style.setProperty(
      panelSizes[axis].variable,
      panelSizes[axis].clamp(size) + "px",
    );
  };
  const savedSize = (axis) => {
    try {
      return Number(localStorage.getItem(panelSizes[axis].key)) || 0;
    } catch {
      return 0;
    }
  };
  const currentSize = (axis) =>
    panel?.getBoundingClientRect()[axis] || savedSize(axis);
  const saveSize = (axis) => {
    try {
      localStorage.setItem(
        panelSizes[axis].key,
        String(Math.round(currentSize(axis))),
      );
    } catch {}
  };
  // applyPlace puts the panel where it goes, which web_shell.css decides from this. Every
  // screen fits itself to its new room, and no connection changes.
  const applyPlace = () => {
    const place = panelPlace();
    if (place === "bottom") delete root.dataset.terminalPlace;
    else root.dataset.terminalPlace = place;
    if (!panel) return;
    panel
      .querySelector(".terminal-resizer")
      ?.setAttribute(
        "aria-orientation",
        place === "bottom" ? "horizontal" : "vertical",
      );
    placeButton.querySelector("path").setAttribute("d", placeLines[place]);
    applyLayout();
  };
  const choosePlace = (place) => {
    chosen = place;
    try {
      localStorage.setItem(placeKey, place);
    } catch {}
    applyPlace();
    focused.term?.focus();
  };
  const applySavedSizes = () => {
    for (const axis of Object.keys(panelSizes)) {
      if (savedSize(axis)) applySize(axis, savedSize(axis));
    }
  };
  const theme = () => {
    const style = getComputedStyle(root);
    const colours = {};
    for (const [name, token] of Object.entries(themeTokens)) {
      const value = style.getPropertyValue("--terminal-" + token).trim();
      if (value) colours[name] = value;
    }
    return colours;
  };
  const applyTheme = () => {
    for (const pane of panes) {
      if (!pane.term) continue;
      pane.term.options.theme = theme();
      recolourBlocks(pane);
    }
  };
  // fontProblem says why a font name is not used, or "". A launched service shares this
  // origin and could write the storage, and xterm.js puts the name in a style sheet, so a
  // name is checked whenever it is read, and always quoted.
  const fontProblem = (name) =>
    name.length > maxFontName
      ? "A font name has at most " + maxFontName + " characters."
      : /[\p{Cc}\p{Cf}\p{Cs}]/u.test(name)
        ? "A font name has no control characters."
        : "";
  const savedFont = () => {
    let name = "";
    try {
      name = localStorage.getItem(fontKey) || "";
    } catch {}
    const problem = fontProblem(name);
    return { name: problem ? "" : name, problem };
  };
  let font = savedFont();
  // The page's own fonts follow the chosen one, for when it or a character of it is missing.
  const quotedFont = (name) => '"' + name.replace(/["\\]/g, "\\$&") + '"';
  const fontFamily = (name = font.name) =>
    (name ? quotedFont(name) + ", " : "") +
    (getComputedStyle(root).getPropertyValue("--font-mono").trim() ||
      "monospace");
  // measureFont returns the width of text in a list of families, or null where nothing can
  // be measured.
  const measureFont = () => {
    const context = document.createElement("canvas").getContext("2d");
    if (!context) return null;
    return (text, families) => {
      context.font = "32px " + families;
      return context.measureText(text).width;
    };
  };
  // A font this browser does not have shows as whichever generic font follows it.
  const fontPresent = (width, name) =>
    ["monospace", "serif", "sans-serif"].some(
      (generic) =>
        width("mmwwiill10Oo", quotedFont(name) + ", " + generic) !==
        width("mmwwiill10Oo", generic),
    );
  const fontMonospaced = (width, name) =>
    width("iiii", quotedFont(name) + ", serif") ===
    width("WWWW", quotedFont(name) + ", serif");
  const fontLooks = (name) => {
    const width = name && measureFont();
    if (!width) return "";
    if (!fontPresent(width, name))
      return "This browser does not seem to have " + name + ".";
    return fontMonospaced(width, name)
      ? ""
      : name + " is not monospaced, so text will not line up.";
  };
  // Monospaced fonts people use, of which those this browser has are offered. The page's own
  // font, IBM Plex Mono, is the default.
  const knownFonts = () => [
    ...[
      "BIZ UDGothic",
      "Cascadia Code",
      "Cascadia Mono",
      "Cica",
      "Consolas",
      "Courier New",
      "DejaVu Sans Mono",
      "Fira Code",
      "Fira Mono",
      "Geist Mono",
      "Hack",
      "HackGen Console",
      "HackGen Console NF",
      "HackGen35 Console NF",
      "Inconsolata",
      "Iosevka",
      "JetBrains Mono",
      "Liberation Mono",
      "Menlo",
      "MesloLGS NF",
      "Monaco",
      "Monaspace Neon",
      "Moralerspace Neon",
      "MS Gothic",
      "Noto Sans Mono",
      "Noto Sans Mono CJK JP",
      "Osaka-Mono",
      "PlemolJP Console",
      "PlemolJP Console NF",
      "Ricty Diminished",
      "Roboto Mono",
      "SF Mono",
      "Source Code Pro",
      "Source Han Code JP",
      "Ubuntu Mono",
      "UDEV Gothic",
      "UDEV Gothic NF",
      "Victor Mono",
    ],
    // Nerd Fonts' own names for the fonts they add icons to.
    ...[
      "BlexMono",
      "CaskaydiaCove",
      "CaskaydiaMono",
      "CommitMono",
      "DejaVuSansM",
      "FiraCode",
      "FiraMono",
      "GeistMono",
      "Hack",
      "Inconsolata",
      "Iosevka",
      "IosevkaTerm",
      "JetBrainsMono",
      "MesloLGL",
      "MesloLGM",
      "MesloLGS",
      "RobotoMono",
      "SauceCodePro",
      "UbuntuMono",
      "VictorMono",
    ].flatMap((name) => [name + " Nerd Font", name + " Nerd Font Mono"]),
  ];
  let fontSerial = 0;
  const applyFont = async () => {
    const serial = ++fontSerial;
    const family = fontFamily();
    // xterm.js measures its cells as it is given a font, so a font still loading waits.
    try {
      await document.fonts?.load("16px " + family);
    } catch {}
    if (serial !== fontSerial) return;
    for (const pane of panes)
      if (pane.term) pane.term.options.fontFamily = family;
    // Other cells, so another size, which the shells hear of.
    fitPanes();
    for (const pane of panes) if (pane.term) updateSticky(pane);
  };
  // Option as Meta: off unless chosen, since with it on, Option types none of the characters
  // that some layouts have only there, such as the backslash of a Japanese Mac keyboard.
  let optionMeta = false;
  try {
    optionMeta = localStorage.getItem(optionMetaKey) === "1";
  } catch {}
  // As xterm.js decides it, so that the choice is offered where it does something.
  const onMac = () =>
    ["Macintosh", "MacIntel", "MacPPC", "Mac68K"].includes(navigator.platform);
  const setOptionMeta = (on) => {
    optionMeta = on;
    // xterm.js reads it at each key.
    for (const pane of panes)
      if (pane.term) pane.term.options.macOptionIsMeta = on;
    try {
      localStorage.setItem(optionMetaKey, on ? "1" : "0");
    } catch {
      showNote(
        "The choice was not kept, as this browser does not let the page store it.",
        6000,
      );
    }
    focused.term?.focus();
  };
  // openFontDialog asks for the terminal's font, with a line of it to look at.
  const openFontDialog = () => {
    closeOverview();
    closeLaunchDialog();
    launchDialog = makeElement("div", "output-modal terminal-launch-modal");
    launchDialog.setAttribute("role", "dialog");
    launchDialog.setAttribute("aria-modal", "true");
    launchDialog.setAttribute("aria-labelledby", "terminal-font-title");
    const done = () => {
      closeLaunchDialog();
      focused.term?.focus();
    };
    launchDialog.onclick = (event) => {
      if (event.target === launchDialog) done();
    };
    launchDialog.onkeydown = (event) => {
      event.stopPropagation();
      if (event.key !== "Escape") return;
      event.preventDefault();
      done();
    };
    const box = makeElement("div", "output-panel terminal-launch");
    const head = makeElement("header");
    const title = makeElement("strong", "", "Terminal font");
    title.id = "terminal-font-title";
    head.append(title);
    const form = makeElement("form", "terminal-font-form");
    const row = makeElement("label", "", "Font ");
    const select = makeElement("select");
    row.append(select);
    const otherRow = makeElement("label", "", "Name ");
    const input = makeElement("input");
    input.type = "text";
    input.autocomplete = "off";
    input.spellcheck = false;
    otherRow.append(input);
    const other = makeElement("option", "", "Other...");
    // fill lists fonts by name, and the chosen one whether it was found or not.
    const fill = (names, chosen) => {
      const all = new Set(names);
      if (chosen) all.add(chosen);
      const listed = [...all].sort((a, b) => a.localeCompare(b));
      const option = (name, text) => {
        const made = makeElement("option", "", text);
        made.value = name;
        made.selected = name === chosen;
        return made;
      };
      select.replaceChildren(
        option("", "Default"),
        ...listed.map((name) => option(name, name)),
        other,
      );
    };
    // Other... is told by the option itself, since a font may have any name.
    const isOther = () => select.selectedOptions[0] === other;
    const chosenName = () => (isOther() ? input.value.trim() : select.value);
    const width = measureFont();
    const found = width
      ? knownFonts().filter((name) => fontPresent(width, name))
      : [];
    fill(found, font.name);
    const hint = makeElement(
      "p",
      "terminal-launch-hint",
      "A font of the computer this browser runs on. Those listed are the ones found here; Other... takes any name.",
    );
    // Text, box drawing, and icons of Powerline and Nerd Fonts.
    const preview = makeElement(
      "div",
      "terminal-font-preview",
      "AaBb Il1 O0 {} => \u3042\u6f22 \u2502\u2500\u253c\u256d\u256e \ue0b0 \ue0a0 \uf07b",
    );
    const says = makeElement("p", "terminal-launch-problem", font.problem);
    says.setAttribute("role", "status");
    const look = () => {
      otherRow.hidden = !isOther();
      const name = chosenName();
      const problem = fontProblem(name);
      preview.style.fontFamily = fontFamily(problem ? "" : name);
      says.textContent = problem || fontLooks(name);
    };
    input.oninput = look;
    select.onchange = () => {
      look();
      if (isOther()) input.focus();
    };
    otherRow.hidden = true;
    // Chrome and Edge can list every font, after asking.
    const listAll = textButton("List installed fonts", async () => {
      const dialog = launchDialog;
      listAll.disabled = true;
      let fonts;
      let refused = "";
      try {
        fonts = await window.queryLocalFonts();
      } catch (error) {
        refused = error.message;
      }
      if (launchDialog !== dialog) return;
      listAll.disabled = false;
      if (!fonts?.length) {
        says.textContent =
          "The browser did not list its fonts" +
          (refused
            ? ": " + refused
            : ". Allow it for this site, and try again.");
        return;
      }
      const families = [...new Set(fonts.map((each) => each.family))].filter(
        (name) => name && !fontProblem(name),
      );
      says.textContent = "Looking through " + families.length + " fonts...";
      const fixed = [];
      for (const [index, name] of families.entries()) {
        if (index % 40 === 0) {
          await new Promise((resolve) => setTimeout(resolve));
          if (launchDialog !== dialog) return;
        }
        if (width && fontMonospaced(width, name)) fixed.push(name);
      }
      const typed = isOther();
      fill([...found, ...fixed], typed ? font.name : chosenName());
      if (typed) other.selected = true;
      look();
      listAll.hidden = true;
      if (!says.textContent)
        says.textContent =
          fixed.length +
          " monospaced " +
          (fixed.length === 1 ? "font is" : "fonts are") +
          " installed, and listed above.";
      select.focus();
    });
    listAll.hidden = !width || typeof window.queryLocalFonts !== "function";
    preview.style.fontFamily = fontFamily();
    if (!font.problem) look();
    const choices = makeElement("div", "terminal-launch-choices");
    const save = makeElement("button", "", "Save");
    save.type = "submit";
    choices.append(listAll, textButton("Cancel", done), save);
    form.append(row, otherRow, hint, preview, says, choices);
    form.onsubmit = (event) => {
      event.preventDefault();
      const name = chosenName();
      if (fontProblem(name)) {
        look();
        input.focus();
        return;
      }
      font = { name, problem: "" };
      let kept = true;
      try {
        if (name) localStorage.setItem(fontKey, name);
        else localStorage.removeItem(fontKey);
      } catch {
        kept = false;
      }
      done();
      applyFont();
      if (!kept)
        showNote(
          "The font was not kept, as this browser does not let the page store it.",
          6000,
        );
    };
    box.append(head, form);
    launchDialog.append(box);
    document.body.append(launchDialog);
    select.focus();
  };
  const buildResizer = () => {
    const resizer = document.createElement("div");
    resizer.className = "terminal-resizer";
    resizer.tabIndex = 0;
    resizer.setAttribute("role", "separator");
    resizer.setAttribute("aria-orientation", "horizontal");
    resizer.setAttribute("aria-label", "Resize the terminal");
    resizer.onpointerdown = (event) => {
      event.preventDefault();
      resizer.setPointerCapture?.(event.pointerId);
      holdResizes();
      const place = panelPlace();
      const axis = panelAxis();
      const start = currentSize(axis);
      const { clientX: startX, clientY: startY } = event;
      resizer.onpointermove = ({ clientX: x, clientY: y }) => {
        const moved = {
          bottom: () => startY - y,
          left: () => x - startX,
          right: () => startX - x,
        }[place]();
        applySize(axis, start + moved);
      };
      resizer.onpointerup = resizer.onpointercancel = () => {
        resizer.onpointermove =
          resizer.onpointerup =
          resizer.onpointercancel =
            null;
        saveSize(axis);
        releaseResizes();
      };
    };
    resizer.onkeydown = (event) => {
      const steps = {
        bottom: { ArrowUp: 24, ArrowDown: -24 },
        left: { ArrowRight: 24, ArrowLeft: -24 },
        right: { ArrowLeft: 24, ArrowRight: -24 },
      };
      const step = steps[panelPlace()][event.key];
      if (!step) return;
      event.preventDefault();
      const axis = panelAxis();
      applySize(axis, currentSize(axis) + step);
      saveSize(axis);
    };
    return resizer;
  };
  const loadScript = (src) =>
    new Promise((resolve, reject) => {
      const script = document.createElement("script");
      script.src = demo ? demo.asset(src) : src;
      script.nonce = scriptNonce;
      script.onload = resolve;
      script.onerror = () => reject(new Error("cannot load " + src));
      document.head.append(script);
    });
  let loaded;
  const loadAssets = () => {
    if (loaded) return loaded;
    const style = document.createElement("link");
    style.rel = "stylesheet";
    style.href = demo
      ? demo.asset("/_terminal/xterm.css")
      : "/_terminal/xterm.css";
    document.head.append(style);
    loaded = (async () => {
      if (!window.Terminal) await loadScript("/_terminal/xterm.js");
      if (!window.FitAddon) await loadScript("/_terminal/xterm-addon-fit.js");
      if (!window.WebLinksAddon)
        await loadScript("/_terminal/xterm-addon-web-links.js");
    })();
    return loaded;
  };
  // A pane says what it is waiting for or what went wrong, and two panes can differ. It
  // sits over the screen rather than taking room from it: a message coming and going must
  // not resize the shell.
  const showStatus = (pane, message, action, handler) => {
    const { status, action: button } = pane;
    status.textContent = message;
    status.hidden = !message;
    button.textContent = action || "";
    button.hidden = !action;
    button.onclick = handler || null;
    pane.element.querySelector(".terminal-pane-status").hidden =
      !message && !action;
  };
  const fitPanes = () => {
    for (const pane of panes) pane.fit.fit();
  };
  // While an edge is dragged, the screens follow it but their shells are not told: each
  // new size makes a shell draw its prompt again, which a screen just folded to a new width
  // shows as stray lines, and a drag goes through many sizes. Each shell hears of the last
  // one when the drag ends.
  let dragging = false;
  const holdResizes = () => {
    dragging = true;
  };
  const releaseResizes = () => {
    dragging = false;
    for (const pane of panes) {
      const held = pane.heldResize;
      pane.heldResize = null;
      if (held) send(pane, JSON.stringify({ type: "resize", ...held }));
    }
  };
  const send = (pane, data) => {
    // Text is the page's own message, such as a new size; the rest is typed.
    if (demo) {
      if (typeof data !== "string") showBriefly(pane, demo.refusal);
      return;
    }
    if (pane.socket?.readyState === WebSocket.OPEN) pane.socket.send(data);
  };
  // Each project keeps its own last tab and panes, for this browser tab alone.
  const shownStorageKey = () =>
    shownKey + ":" + here.basedir + ":" + here.project;
  const layoutStorageKey = () =>
    layoutKey + ":" + here.basedir + ":" + here.project;
  // While the panel is in a window, the window decides what the panes are.
  const rememberLayout = () => {
    if (terminalWindow || awaitingWindow || changingGroup || groupPending)
      return;
    try {
      if (panes[0].shown !== null)
        sessionStorage.setItem(shownStorageKey(), panes[0].shown);
      const arrangement = {
        columns: columns.map((column) => ({
          share: column.share,
          rows: column.rows.map((row) => ({
            share: row.share,
            shell: row.pane.shown,
          })),
        })),
        focused: focused.shown,
      };
      if (panes.length > 1) {
        sessionStorage.setItem(layoutStorageKey(), JSON.stringify(arrangement));
      } else {
        sessionStorage.removeItem(layoutStorageKey());
      }
      sessionStorage.setItem(
        lastPanesKey,
        JSON.stringify({ group: groupKeyOf(here), ...arrangement }),
      );
      if (inWindow) {
        const entries = {
          [shownStorageKey()]: sessionStorage.getItem(shownStorageKey()),
          [layoutStorageKey()]: sessionStorage.getItem(layoutStorageKey()),
          [lastPanesKey]: sessionStorage.getItem(lastPanesKey),
        };
        shareWithOpener(entries);
        tellOpener({ type: "rotari-terminal-saved", entries });
      }
    } catch {}
  };
  const rememberedShown = () => {
    try {
      return sessionStorage.getItem(shownStorageKey());
    } catch {
      return null;
    }
  };
  // A list's shares as parts of one. A value someone edited or an older version left must
  // not make a pane vanish.
  const evenShares = (items) => {
    const shares = items.map(({ share }) =>
      Number.isFinite(share) && share > 0
        ? Math.max(0.1, Math.min(share, 1))
        : 1 / items.length,
    );
    const whole = shares.reduce((sum, share) => sum + share, 0);
    items.forEach((item, index) => (item.share = shares[index] / whole));
  };
  // removeRow takes a row out of a layout and returns who got its room: its neighbor in
  // the column, or the first of the next column to it if it was alone.
  const removeRow = (layout, row) => {
    const column = layout.find((item) => item.rows.includes(row));
    const place = column.rows.indexOf(row);
    if (column.rows.length > 1) {
      column.rows.splice(place, 1);
      const neighbor = column.rows[Math.max(place - 1, 0)];
      neighbor.share += row.share;
      return neighbor;
    }
    const at = layout.indexOf(column);
    layout.splice(at, 1);
    const neighbor = layout[Math.max(at - 1, 0)];
    if (neighbor) neighbor.share += column.share;
    return neighbor?.rows[0];
  };
  const groupKeyOf = (group) => group.basedir + ":" + group.project;
  // rememberedLayout reads what this project last had, as far as it still makes sense: only
  // shells there are, each once, up to the limit, as if the panes of the rest had closed.
  const rememberedLayout = (available) => {
    let saved;
    try {
      saved = JSON.parse(sessionStorage.getItem(layoutStorageKey()));
    } catch {}
    return readLayout(saved, available);
  };
  // carriedLayout keeps, coming from a page of another group, the panes that showed a state
  // directory's own shells still shown here, in their places and with the focus they had.
  // The pane that had focus otherwise, or the first other, shows this group's shell, the
  // one last shown here or its first; the others go, as following a link reset them.
  const carriedLayout = (available) => {
    let last;
    try {
      last = JSON.parse(sessionStorage.getItem(lastPanesKey));
    } catch {}
    if (!last || last.group === groupKeyOf(here)) return null;
    const layout = readLayout(last, shells)?.layout;
    const carries = (id) =>
      available.some(
        (shell) => shell.id === id && shell.basedir && !shell.project,
      );
    const rows = layout?.flatMap((column) => column.rows) || [];
    if (!rows.some((row) => carries(row.shell))) return null;
    const kept = new Set(
      rows.filter((row) => carries(row.shell)).map((row) => row.shell),
    );
    const free = available.filter((shell) => !kept.has(shell.id));
    const fillShell =
      free.find((shell) => shell.id === rememberedShown()) ||
      free.find((shell) => sameGroup(shell, here)) ||
      free[0];
    const others = rows.filter((row) => !kept.has(row.shell));
    const fill =
      others.find((row) => row.shell === last.focused) || others[0] || null;
    for (const row of others) {
      if (row === fill && fillShell) row.shell = fillShell.id;
      else removeRow(layout, row);
    }
    return {
      layout,
      focused: kept.has(last.focused) ? last.focused : fillShell?.id,
    };
  };
  // readLayout is a saved arrangement of panes as far as it still makes sense.
  const readLayout = (saved, available) => {
    if (!Array.isArray(saved?.columns)) return null;
    const layout = saved.columns
      .filter((column) => Array.isArray(column?.rows) && column.rows.length)
      .map((column) => ({
        share: column.share,
        rows: column.rows
          .filter(Boolean)
          .map((row) => ({ share: row.share, shell: row.shell })),
      }))
      .filter((column) => column.rows.length);
    evenShares(layout);
    layout.forEach((column) => evenShares(column.rows));
    const seen = new Set();
    for (const row of layout.flatMap((column) => column.rows)) {
      if (
        available.some((shell) => shell.id === row.shell) &&
        !seen.has(row.shell) &&
        seen.size < maxPanes
      ) {
        seen.add(row.shell);
      } else {
        removeRow(layout, row);
      }
    }
    return layout.length ? { layout, focused: saved.focused } : null;
  };
  const pagePath = () => {
    if (demo) return demo.pagePath();
    return inWindow
      ? location.pathname.slice(windowPath.length)
      : location.pathname;
  };
  // pageOfPath is whose shells a page shows, as the application script routes it: a
  // project's page or a run's belongs to the project; Activity, History search, Usage, Hosts, and Scheduled,
  // which cover every basedir, to no project (global); and any other page, such as All projects
  // or Recent jobs, to its basedir. mounted is the basedir's ID, empty for the server's own.
  const pageOfPath = (path) => {
    const parts = path.split("/").filter(Boolean);
    let mounted = "";
    if (parts[0] === "_basedir" && parts[1]) mounted = parts.splice(0, 2)[1];
    if (parts[0] === "project" && parts[1])
      return {
        mounted,
        project: parts[1],
        run: parts[2] === "run" ? parts[3] || "" : "",
      };
    if (
      ["activity", "search", "usage", "hosts", "scheduled"].includes(parts[0])
    )
      return { global: parts[0] };
    return { mounted };
  };
  // The page's path as far as whose shells it shows.
  const projectPath = (path = pagePath()) => {
    const page = pageOfPath(path);
    if (page.global) return "/" + page.global;
    const prefix = page.mounted ? "/_basedir/" + page.mounted : "";
    return prefix + (page.project ? "/project/" + page.project : "/");
  };
  const pathSegment = (part) => {
    try {
      return encodeURIComponent(decodeURIComponent(part));
    } catch (error) {
      if (!(error instanceof URIError)) throw error;
      console.warn("The terminal could not decode a path segment:", error);
      return encodeURIComponent(part);
    }
  };
  const groupPath = (path) => {
    const page = pageOfPath(path);
    if (page.global) return "/activity";
    const prefix = page.mounted ? "/_basedir/" + pathSegment(page.mounted) : "";
    return (
      prefix + (page.project ? "/project/" + pathSegment(page.project) : "/")
    );
  };
  const localPath = (path) =>
    typeof path === "string" && path.startsWith("/") && !path.startsWith("//");
  const shareWithOpener = (entries) => {
    if (!inWindow) return false;
    try {
      if (!window.opener || window.opener.closed) return false;
      const storage = window.opener.sessionStorage;
      if (
        !storage ||
        storage.getItem(windowedKey) !== "1" ||
        !window.name ||
        storage.getItem(windowTokenKey) !== window.name
      )
        return false;
      for (const [key, value] of Object.entries(entries)) {
        if (!isHandoverKey(key)) continue;
        if (typeof value === "string") storage.setItem(key, value);
        else storage.removeItem(key);
      }
      return true;
    } catch (error) {
      console.warn("The terminal could not hand its state to its page:", error);
      return false;
    }
  };
  // placeOfPath is a page path's place: a shell's link gives its group's.
  const placeOfPath = (path) => {
    const page = pageOfPath(path);
    if (page.global) return "";
    // A project's page names the server's own basedir by leaving it out, and a basedir's
    // own page by an empty ID.
    const query =
      page.mounted || !page.project
        ? ["basedir=" + pathSegment(page.mounted)]
        : [];
    if (page.project) query.push("project=" + pathSegment(page.project));
    if (page.run) query.push("run=" + pathSegment(page.run));
    return query.join("&");
  };
  // The page's place and the terminal's place differ while the link is off.
  const pagePlace = () => placeOfPath(pagePath());
  const terminalPlace = () =>
    placeOverride || placeOfPath(projectLinked ? pagePath() : terminalPath);
  try {
    projectLinked = sessionStorage.getItem(projectLinkKey) !== "0";
    const savedPath = sessionStorage.getItem(projectPathKey);
    terminalPath =
      !projectLinked && localPath(savedPath)
        ? groupPath(savedPath)
        : groupPath(pagePath());
  } catch (error) {
    console.warn(
      "The terminal could not read its project link setting:",
      error,
    );
    terminalPath = groupPath(pagePath());
  }
  const rememberTerminalContext = () => {
    const entries = {
      [projectLinkKey]: projectLinked ? "1" : "0",
      [projectPathKey]: terminalPath,
    };
    try {
      for (const [key, value] of Object.entries(entries))
        sessionStorage.setItem(key, value);
    } catch (error) {
      console.error("The terminal could not remember its project link:", error);
      showNote(
        "The browser could not remember the terminal's project link.",
        6000,
      );
    }
    if (inWindow) {
      const shared = shareWithOpener(entries);
      tellOpener({
        type: "rotari-terminal-context",
        linked: projectLinked,
        path: terminalPath,
        shared,
      });
    }
  };
  const updateProjectLinkButton = () => {
    if (!projectLinkButton) return;
    projectLinkButton.setAttribute("aria-pressed", String(projectLinked));
    projectLinkButton.title = projectLinked
      ? "Terminal and project follow each other. Click to unlink them."
      : "Terminal and project switch independently. Click to link them.";
    drawIcon(
      projectLinkButton,
      projectLinked ? icons.projectLink : icons.projectUnlink,
    );
  };
  const readTerminalContext = () => {
    try {
      const linked = sessionStorage.getItem(projectLinkKey);
      const path = sessionStorage.getItem(projectPathKey);
      if (linked === null && path === null) return false;
      if ((linked !== "0" && linked !== "1") || !localPath(path)) {
        console.warn("The terminal's saved project link is invalid.");
        return false;
      }
      projectLinked = linked === "1";
      terminalPath = groupPath(path);
      updateProjectLinkButton();
      return true;
    } catch (error) {
      console.warn(
        "The terminal could not read its project link setting:",
        error,
      );
      return false;
    }
  };
  const sameGroup = (shell, other) =>
    shell.basedir === other.basedir && shell.project === other.project;
  const shellsHere = () => shells.filter((shell) => sameGroup(shell, here));
  // A project's page also shows its state directory's own shells, those started for work
  // across its projects, after the project's.
  const sharedGroup = () =>
    here.project && here.basedir
      ? { basedir: here.basedir, project: "" }
      : null;
  const isShared = (shell) => {
    const shared = sharedGroup();
    return Boolean(shared) && sameGroup(shell, shared);
  };
  const inView = (shell) => sameGroup(shell, here) || isShared(shell);
  const sharedShells = () => shells.filter(isShared);
  const shellsInView = () => [...shellsHere(), ...sharedShells()];
  // projectName names a group: its project, its basedir for a basedir's own shells, or none.
  const projectName = (group) => group.project || group.basedir || "No project";
  // inBasedir tells apart projects of the same name in different basedirs.
  const inBasedir = (entry, entries) =>
    entry.project &&
    entries.some((item) => item !== entry && item.project === entry.project)
      ? " in " + entry.basedir
      : "";
  const refreshHere = async () => {
    const serial = groupSerial;
    const response = await serverFetch("/_terminal/here?" + terminalPlace());
    if (!response.ok) return response;
    const next = await response.json();
    if (serial !== groupSerial) return null;
    const moved = next.dir !== here.dir;
    here = next;
    if (moved) explorerSoon(0);
    if (add) add.title = "New shell in " + here.dir;
    if (inWindow) document.title = projectName(here) + " - Terminal - rotari";
    return null;
  };
  // The projects with shells, the terminal's first.
  const renderGroups = () => {
    const entries = [{ ...here, link: "", count: shellsHere().length }];
    for (const shell of shells) {
      if (sameGroup(shell, here)) continue;
      const entry = entries.find((item) => sameGroup(item, shell));
      if (entry) {
        entry.count++;
        entry.unseen ||= shell.unseen_output;
      } else {
        entries.push({
          basedir: shell.basedir,
          project: shell.project,
          link: shell.link,
          count: 1,
          unseen: shell.unseen_output,
        });
      }
    }
    const label = (entry) =>
      (entry.unseen ? "\u2022 " : "") +
      projectName(entry) +
      inBasedir(entry, entries) +
      " (" +
      entry.count +
      ")";
    const drawn = JSON.stringify(
      entries.map((entry) => [label(entry), entry.link]),
    );
    if (drawn === groupsDrawn) return;
    groupsDrawn = drawn;
    groups.replaceChildren(
      ...entries.map((entry) => {
        const option = document.createElement("option");
        option.value =
          inWindow && entry.link ? windowPath + entry.link : entry.link;
        option.textContent = label(entry);
        return option;
      }),
    );
    groups.value = "";
  };
  // endShells ends several shells after asking once, in the words given or its own, and
  // says whether it did; a refusal is told as renameShell's is. Those shown go last and the
  // focused pane's last of all, so that moving on from one does not land on one about to end.
  const endShells = async (
    targets,
    { refused = paneRefusal, question } = {},
  ) => {
    if (!targets.length) return false;
    const noun = targets.length === 1 ? "shell" : targets.length + " shells";
    if (!(await askToEnd(targets, question || "End " + noun))) return false;
    const rank = (shell) =>
      shell.id === focused.shown ? 2 : paneShowing(shell.id) ? 1 : 0;
    const ordered = [...targets].sort((a, b) => rank(a) - rank(b));
    for (const shell of targets) endingHere.add(shell.id);
    for (const shell of ordered) {
      if (paneShowing(shell.id)) await refreshShells();
      let response;
      try {
        response = await serverFetch(
          shellsPath + "/" + encodeURIComponent(shell.id),
          { method: "DELETE" },
        );
      } catch {}
      if (!response?.ok && response?.status !== 404) {
        await refused(response, "The shell did not end", () =>
          endShells(targets, { refused, question }),
        );
        return false;
      }
    }
    if (!targets.some((shell) => paneShowing(shell.id))) await refreshShells();
    return true;
  };
  // The questions for ending a project's shells, and every shell of the server.
  const projectEndQuestion = (count, name) =>
    "End " +
    (count === 1 ? "the shell" : "the " + count + " shells") +
    " of " +
    name;
  const everyEndQuestion = (count) =>
    "End " +
    (count === 1 ? "the one shell" : "all " + count + " shells") +
    ", of every project";
  // askToEnd asks whether to end shells, saying how many processes run in them and naming a
  // few, as the shells' previews list them now; when it cannot look, it says so and asks.
  const askToEnd = async (targets, question) => {
    const pronoun = targets.length === 1 ? "it" : "them";
    const previews = await Promise.all(
      targets.map(async (shell) => {
        try {
          const response = await serverFetch(
            shellsPath + "/" + encodeURIComponent(shell.id) + "/preview",
          );
          if (response.status === 404) return { processes: [] };
          if (!response.ok)
            return {
              problem:
                (await response.text()).trim() || "status " + response.status,
            };
          const preview = await response.json();
          return Array.isArray(preview.processes)
            ? preview
            : { problem: preview.processes_error || "the server did not say" };
        } catch {
          return { problem: "the server did not answer" };
        }
      }),
    );
    const problem = previews.find((preview) => preview.problem)?.problem;
    const below = previews.flatMap((preview) => preview.processes || []);
    let detail;
    if (problem)
      detail = "What runs in " + pronoun + " is not known: " + problem + ".";
    else if (!below.length) detail = "Nothing runs in " + pronoun + ".";
    else {
      const named = [...new Set(below.map((process) => process.command))].slice(
        0,
        3,
      );
      detail =
        below.length +
        (below.length === 1 ? " process runs" : " processes run") +
        " in " +
        pronoun +
        ": " +
        named.join(", ") +
        (below.length > named.length ? ", and others" : "") +
        ".";
    }
    return confirm(question + "? " + detail);
  };
  // arrangeShells puts one group's shells in the order given, here at once and then on
  // the server, so that later pages and other browser tabs see it.
  const arrangeShells = async (arranged) => {
    const others = shells.filter((shell) => !sameGroup(shell, arranged[0]));
    listSerial++;
    shells = [...arranged, ...others];
    renderTabs();
    let response;
    try {
      response = await serverFetch("/_terminal/order", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ids: arranged.map((shell) => shell.id) }),
      });
    } catch {}
    if (!response?.ok) {
      await refusal(focused, response, "The tabs were not rearranged", () =>
        arrangeShells(arranged),
      );
      await refreshShells();
    }
  };
  const moveShell = (shell, place) => {
    const arranged = shells.filter(
      (item) => sameGroup(item, shell) && item.id !== shell.id,
    );
    arranged.splice(place, 0, shell);
    arrangeShells(arranged);
  };
  // draggingShell is the tab being dragged. Drawing the tabs again would end the drag.
  let draggingShell = null;
  const clearDropMarks = () => {
    for (const tab of [...tabs.children, ...sharedTabs.children])
      tab.classList.remove("terminal-drop-before", "terminal-drop-after");
  };
  const dropsAfter = (event, tab) => {
    const box = tab.getBoundingClientRect();
    return event.clientX > box.left + box.width / 2;
  };
  const makeDraggable = (tab, shell) => {
    tab.draggable = true;
    tab.ondragstart = (event) => {
      draggingShell = shell;
      if (event.dataTransfer) {
        event.dataTransfer.effectAllowed = "move";
        // Some browsers start no drag without data.
        event.dataTransfer.setData(
          "text/plain",
          shell.name || String(shell.number),
        );
      }
    };
    tab.ondragover = (event) => {
      // A tab moves only among its own group's.
      if (!draggingShell || !sameGroup(draggingShell, shell)) return;
      event.preventDefault();
      clearDropMarks();
      tab.classList.add(
        dropsAfter(event, tab) ? "terminal-drop-after" : "terminal-drop-before",
      );
    };
    tab.ondrop = (event) => {
      event.preventDefault();
      const dragged = draggingShell;
      if (!dragged || !sameGroup(dragged, shell)) return;
      const after = dropsAfter(event, tab);
      draggingShell = null;
      clearDropMarks();
      if (dragged.id === shell.id) return;
      const arranged = shells.filter(
        (item) => sameGroup(item, dragged) && item.id !== dragged.id,
      );
      arranged.splice(
        arranged.findIndex((item) => item.id === shell.id) + (after ? 1 : 0),
        0,
        dragged,
      );
      arrangeShells(arranged);
    };
    tab.ondragend = () => {
      draggingShell = null;
      clearDropMarks();
      renderTabs();
    };
  };
  // renameShell and endShell say whether they did it. A refusal is told in the pane with
  // the keys, or as the caller says, with a way to try again.
  const paneRefusal = (response, what, retry) =>
    refusal(focused, response, what, retry);
  const renameShell = async (shell, refused = paneRefusal) => {
    const name = prompt(
      "Name for shell " + shell.number + " (empty for its number):",
      shell.name || "",
    );
    if (name === null) return false;
    let response;
    try {
      response = await serverFetch(
        shellsPath + "/" + encodeURIComponent(shell.id),
        {
          method: "PATCH",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ name }),
        },
      );
    } catch {}
    if (!response?.ok) {
      await refused(response, "The tab was not renamed", () =>
        renameShell(shell, refused),
      );
      return false;
    }
    await refreshShells();
    return true;
  };
  let panelMenu = null;
  // The button whose click opened the menu, which a second click closes it with.
  let panelMenuButton = null;
  const closePanelMenu = () => {
    panelMenu?.remove();
    panelMenu = null;
    panelMenuButton = null;
  };
  // openPanelMenu lists choices by the pointer, or by what opened it for the keyboard. Each
  // is a label, what it does, and whether it can be chosen, and in a list of alternatives
  // whether it is the current one.
  const openPanelMenu = (event, choices) => {
    event.preventDefault();
    const button = event.type === "click" ? event.currentTarget : null;
    if (panelMenu && button && panelMenuButton === button) {
      closePanelMenu();
      focused.term?.focus();
      return;
    }
    closePanelMenu();
    panelMenuButton = button;
    panelMenu = document.createElement("div");
    panelMenu.className = "terminal-tab-menu";
    panelMenu.setAttribute("role", "menu");
    for (const [label, action, enabled, current] of choices) {
      const item = document.createElement("button");
      item.type = "button";
      item.setAttribute(
        "role",
        current === undefined ? "menuitem" : "menuitemradio",
      );
      if (current !== undefined)
        item.setAttribute("aria-checked", String(current));
      item.textContent = label;
      item.disabled = !enabled;
      item.onclick = () => {
        closePanelMenu();
        action();
      };
      panelMenu.append(item);
    }
    document.body.append(panelMenu);
    const anchor = event.currentTarget.getBoundingClientRect();
    const size = panelMenu.getBoundingClientRect();
    const x = event.clientX || anchor.left;
    const y = event.clientY || anchor.bottom;
    panelMenu.style.left =
      Math.max(0, Math.min(x, innerWidth - size.width)) + "px";
    panelMenu.style.top =
      Math.max(0, Math.min(y, innerHeight - size.height)) + "px";
    panelMenu.querySelector("button:not(:disabled)").focus();
  };
  // What is set for every pane, from the bar, since the pane's own menu does not open while
  // a program takes the mouse.
  const openOptionsMenu = (event) => {
    const choices = [["Font...", openFontDialog, true]];
    if (onMac())
      choices.push([
        "Use Option as Meta",
        () => setOptionMeta(!optionMeta),
        true,
        optionMeta,
      ]);
    choices.push([
      "Let programs copy",
      () => setProgramsCopy(!programsCopy),
      true,
      programsCopy,
    ]);
    openPanelMenu(event, choices);
  };
  const openTabMenu = (event, shell) => {
    const inGroup = shells.filter((item) => sameGroup(item, shell));
    const place = inGroup.findIndex((item) => item.id === shell.id);
    const right = inGroup.slice(place + 1);
    openPanelMenu(event, [
      ["Rename...", () => renameShell(shell), true],
      ["Move left", () => moveShell(shell, place - 1), place > 0],
      ["Move right", () => moveShell(shell, place + 1), right.length > 0],
      ["Close tabs to the right", () => endShells(right), right.length > 0],
      ["Close all tabs", () => endShells(inGroup), true],
      [
        "Close all shells of every project",
        () => endShells(shells, { question: everyEndQuestion(shells.length) }),
        shells.length > inGroup.length,
      ],
    ]);
  };
  // A narrow window has only the bottom to offer, and the menu says why. A window of the
  // panel's own has only the page to go back to.
  const openPlaceMenu = (event) => {
    if (inWindow) {
      openPanelMenu(event, [["Back to page", backToPage, true]]);
      return;
    }
    const wide = wideWindow?.matches !== false;
    openPanelMenu(
      event,
      [
        ["Bottom", "bottom"],
        ["Left", "left"],
        ["Right", "right"],
      ]
        .map(([label, place]) => [
          place === "bottom" || wide
            ? label
            : label + " (needs a wider window)",
          () => choosePlace(place),
          place === "bottom" || wide,
          chosen === place,
        ])
        .concat(demo ? [] : [["Window", popOut, true, false]]),
    );
  };
  document.addEventListener("pointerdown", (event) => {
    if (
      panelMenu &&
      !panelMenu.contains(event.target) &&
      !panelMenuButton?.contains(event.target)
    )
      closePanelMenu();
  });
  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape" && panelMenu) {
      closePanelMenu();
      focused.term?.focus();
    }
  });
  // A tab shows in the focused pane. One already in another pane changes places with
  // what is here, since a shell cannot be in two.
  const chooseTab = (id) => {
    const showing = paneShowing(id);
    if (!showing) show(focused, id);
    else if (showing === focused) focused.term.focus();
    else swapInto(showing);
  };
  // swapInto puts a pane where the focused one is. Only their places change: connecting
  // again would replay both.
  const swapInto = (pane) => {
    const slots = columns.flatMap((column) => column.rows);
    const here = slots.find((slot) => slot.pane === focused);
    const there = slots.find((slot) => slot.pane === pane);
    here.pane = pane;
    there.pane = focused;
    panes = readingOrder();
    focusPane(pane);
    pane.term.focus();
  };
  // showShellCount puts the number of shells, of every project, on the Terminal button. With
  // no answer from the server it shows none, rather than one that may be out of date.
  const showShellCount = (known = true) => {
    const button = document.getElementById("terminal-button");
    if (button)
      button.textContent = known
        ? "Terminal (" + shells.length + ")"
        : "Terminal";
  };
  const renderTabs = () => {
    if (groupPending) return;
    showShellCount();
    renderGroups();
    const inGroup = shellsHere();
    add.disabled = inGroup.length >= groupLimit || shells.length >= shellLimit;
    updatePaneButtons();
    // A project's page offers its state directory's own shells, and a + for another,
    // whether it has any or not.
    const sharing = Boolean(sharedGroup());
    const shared = sharedShells();
    sharedPart.hidden = !sharing;
    ownLabel.hidden = !sharing;
    sharedAdd.disabled =
      shared.length >= groupLimit || shells.length >= shellLimit;
    const drawn = JSON.stringify([
      here.basedir,
      sharing,
      [...inGroup, ...shared].map((shell) => [
        shell.id,
        shell.number,
        shell.name,
        shell.dir,
        shell.unseen_output,
        shell.command_finished,
        shell.running,
        shell.program,
      ]),
      panes.map((pane) => pane.shown),
      panes.indexOf(focused),
    ]);
    // Drawing them again would take focus from a tab and move nothing.
    if (drawn === tabsDrawn || draggingShell) return;
    tabsDrawn = drawn;
    const drawTab = (shell) => {
      const tab = document.createElement("span");
      tab.className = "terminal-tab";
      tab.setAttribute("role", "presentation");
      // A shown tab is connected, whatever the list said a moment ago.
      const showing = paneShowing(shell.id);
      const elsewhere = Boolean(showing) && showing !== focused;
      const unseen = Boolean(shell.unseen_output) && !showing;
      // A command that ended out of sight rings a bell, in place of the dot.
      const finished = Boolean(shell.command_finished) && !showing;
      // A command that ended out of sight with a failure rings a red bell.
      const ended = finished ? lastCommand(shell) : null;
      // A command runs in its foreground, whether the tab is shown or not.
      const running = Boolean(shell.running);
      // The program it is, when the server could tell.
      const program = running ? shell.program || "" : "";
      tab.classList.toggle("terminal-tab-running", running);
      tab.classList.toggle("terminal-tab-unseen", unseen && !finished);
      tab.classList.toggle("terminal-tab-finished", finished);
      tab.classList.toggle("terminal-tab-failed", Boolean(ended?.failed));
      tab.classList.toggle("terminal-tab-other-pane", elsewhere);
      const label = document.createElement("button");
      label.type = "button";
      label.setAttribute("role", "tab");
      label.setAttribute("aria-selected", String(shell.id === focused.shown));
      label.setAttribute(
        "aria-label",
        "Shell " +
          shell.number +
          (shell.name ? ", " + shell.name : "") +
          (ended?.failed
            ? ", command failed"
            : finished
              ? ", command finished"
              : unseen
                ? ", new output"
                : "") +
          (running
            ? ", " + (program ? "running " + program : "command running")
            : "") +
          (elsewhere ? ", in another pane" : "") +
          (isShared(shell) ? ", of all projects" : ""),
      );
      // The times are worded as the pointer arrives: the list's refresh redraws no tab.
      const titled = () => {
        const times = shellTimes(
          shells.find((item) => item.id === shell.id) || shell,
        );
        label.title =
          (ended
            ? ended.sentence + " "
            : finished
              ? "A command finished. "
              : unseen
                ? "New output. "
                : "") +
          (program
            ? "Running " + program + ". "
            : running
              ? "A command is running. "
              : "") +
          (elsewhere ? "In another pane. " : "") +
          "Started in " +
          shell.dir +
          (times
            ? " at " +
              times.startedAt +
              ", " +
              times.startedAgo +
              ". " +
              (times.idle ? "Idle " + times.idle + "." : "Active now.")
            : "");
      };
      titled();
      label.onpointerenter = titled;
      label.textContent = shell.name || String(shell.number);
      if (program) {
        label.classList.add("terminal-tab-labelled");
        label.replaceChildren(
          makeElement("span", "terminal-tab-name", label.textContent),
          makeElement("span", "terminal-tab-program", program),
        );
      }
      label.onclick = () => chooseTab(shell.id);
      const close = document.createElement("button");
      close.type = "button";
      close.className = "terminal-tab-close";
      close.setAttribute("aria-label", "End shell " + shell.number);
      close.textContent = "\u00d7";
      close.onclick = () => endShell(shell);
      if (demo) {
        tab.append(label);
        return tab;
      }
      tab.oncontextmenu = (event) => openTabMenu(event, shell);
      makeDraggable(tab, shell);
      tab.append(label, close);
      return tab;
    };
    tabs.replaceChildren(...inGroup.map(drawTab));
    sharedTabs.replaceChildren(...shared.map(drawTab));
    if (sharing)
      sharedPart.querySelector(".terminal-tab-divider").title =
        "Shells of " + here.basedir + " for work across its projects";
  };
  // sharedPlace is where the state directory's own shells start: its All projects page's
  // place, for the terminal's project.
  const sharedPlace = () =>
    placeOfPath(
      groupPath(projectLinked ? pagePath() : terminalPath).replace(
        /\/project\/[^/]+$/,
        "/",
      ),
    );
  // A sign-in that has gone cannot be retried away.
  const signInGone = (pane, response) => {
    if (response?.status !== 401 && response?.status !== 403) return false;
    showStatus(pane, "Sign in again to use the terminal.", "Reload", () =>
      location.reload(),
    );
    return true;
  };
  const refusal = async (pane, response, what, handler) => {
    if (signInGone(pane, response)) return;
    const reason = response
      ? (await response.text()).trim()
      : "the server did not answer";
    showStatus(pane, what + ": " + reason, "Try again", handler);
  };
  const shellName = (shell) => {
    const name = shell.name || "Shell " + shell.number;
    return shell.basedir ? name + " of " + projectName(shell) : name;
  };
  // noteEndedShells tells of shells that ended out of sight: the shown one's connection
  // says so itself, and a shell someone ended from this page is no news.
  const noteEndedShells = (now) => {
    const ended = shells.filter(
      (shell) =>
        !paneShowing(shell.id) &&
        !endingHere.has(shell.id) &&
        !now.some((other) => other.id === shell.id),
    );
    if (!ended.length) return;
    showNote(
      (ended.length === 1 ? shellName(ended[0]) : ended.length + " shells") +
        " ended.",
      6000,
    );
  };
  // markSidebarProjects marks each project in the sidebar that has shells, and each
  // basedir whose All projects page has shells of its own, which web_shell.css draws as an
  // icon on its row. Links are compared decoded, since the
  // server and the page encode a project's name differently.
  const linkPath = (href) => {
    try {
      return decodeURIComponent(
        new URL(href, location.origin).pathname,
      ).replace(/\/$/, "");
    } catch {
      return "";
    }
  };
  const markSidebarProjects = () => {
    const counts = new Map();
    for (const shell of shells) {
      if (!shell.basedir) continue; // Of no project, which no row stands for.
      const path = linkPath(shell.link);
      counts.set(path, (counts.get(path) || 0) + 1);
    }
    for (const link of document.querySelectorAll(
      "#sidebar-basedirs .sidebar-project-link",
    )) {
      const row = link.closest(".sidebar-project-row");
      if (!row) continue;
      const count = counts.get(linkPath(link.getAttribute("href") || "")) || 0;
      const marked = row.dataset.terminalShells || "";
      if (marked === (count ? String(count) : "")) continue;
      if (count) {
        row.dataset.terminalShells = String(count);
        row.title =
          count + (count === 1 ? " shell" : " shells") + " in the terminal";
      } else {
        delete row.dataset.terminalShells;
        row.removeAttribute("title");
      }
    }
  };
  // The launch dialog starts a registered command, such as TensorBoard, on the directory a
  // shell is in now, as an artifact's Launch does: the commands that accept it, what one
  // would run, then the launch, and a service's Open link once it answers. The server
  // looks the directory up from the shell; the page names only the shell and the command.
  let launchDialog = null;
  let launchSerial = 0;
  const closeLaunchDialog = () => {
    if (!launchDialog) return;
    launchSerial++;
    launchDialog.remove();
    launchDialog = null;
  };
  const makeElement = (tag, className, text) => {
    const made = document.createElement(tag);
    if (className) made.className = className;
    if (text !== undefined) made.textContent = text;
    return made;
  };
  const answerOf = async (response) => {
    if (!response) return { error: "the server did not answer" };
    return response.json().catch(() => ({ error: "HTTP " + response.status }));
  };
  // launchProblem shows a refusal and how to get past it, as the server words both.
  const launchProblem = (body, error, hint) => {
    const shown = [makeElement("p", "terminal-launch-problem", error)];
    if (hint) shown.push(makeElement("p", "terminal-launch-hint", hint));
    body.replaceChildren(...shown);
  };
  const launchButtons = (...buttons) => {
    const row = makeElement("div", "terminal-launch-choices");
    row.append(...buttons.filter(Boolean));
    return row;
  };
  const textButton = (text, onclick) => {
    const button = makeElement("button", "", text);
    button.type = "button";
    button.onclick = onclick;
    return button;
  };
  const launchOpen = (launch) => {
    if (launch.mode !== "service" || launch.state !== "running") return null;
    const link = makeElement("a", "terminal-launch-open", "Open");
    link.href = launch.base_path + "/";
    link.target = "_blank";
    link.rel = "noopener";
    link.dataset.view = launch.name;
    return link;
  };
  const showInLaunches = (id) =>
    typeof window.showLaunches === "function"
      ? textButton("Show in Launches", () => {
          closeLaunchDialog();
          window.showLaunches(id);
        })
      : null;
  const followLaunch = async (serial, body, id, name) => {
    for (;;) {
      let launch;
      try {
        const response = await serverFetch("/api/launches");
        launch = ((await response.json()).launches || []).find(
          (item) => item.id === id,
        );
      } catch (error) {
        if (serial === launchSerial)
          launchProblem(body, "Cannot follow " + name + ": " + error.message);
        return;
      }
      if (serial !== launchSerial || !launch) return;
      if (launch.state === "starting") {
        body.replaceChildren(
          makeElement(
            "p",
            "",
            "Starting " + name + "; waiting for it to answer...",
          ),
          launchButtons(showInLaunches(id)),
        );
        await new Promise((resolve) => setTimeout(resolve, 500));
        continue;
      }
      body.replaceChildren(
        makeElement(
          "p",
          launch.state === "running" ? "" : "terminal-launch-problem",
          launch.state === "running"
            ? name + " is ready."
            : name + " has " + launch.state + ".",
        ),
        launchButtons(launchOpen(launch), showInLaunches(id)),
      );
      return;
    }
  };
  const startShellLaunch = async (serial, body, subject, name, newInstance) => {
    body.replaceChildren(makeElement("p", "", "Starting..."));
    let response;
    try {
      response = await serverFetch("/api/launch", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          ...subject,
          name,
          new_instance: newInstance,
        }),
      });
    } catch {}
    const answer = await answerOf(response);
    if (serial !== launchSerial) return;
    if (!response?.ok) {
      launchProblem(body, answer.error, answer.hint);
      if (answer.launch)
        body.append(launchButtons(showInLaunches(answer.launch.id)));
      return;
    }
    if (answer.reused) {
      body.replaceChildren(
        makeElement("p", "", name + " is already running here."),
        launchButtons(
          launchOpen(answer),
          showInLaunches(answer.id),
          textButton("Start another instance", () =>
            startShellLaunch(serial, body, subject, name, true),
          ),
        ),
      );
      return;
    }
    if (answer.mode === "service") {
      await followLaunch(serial, body, answer.id, name);
      return;
    }
    body.replaceChildren(
      makeElement("p", "", "Started " + name + "."),
      launchButtons(showInLaunches(answer.id)),
    );
  };
  const previewShellLaunch = async (serial, body, subject, name, back) => {
    body.replaceChildren(makeElement("p", "", "Loading..."));
    let response;
    try {
      response = await serverFetch(
        "/api/launch-preview?" +
          new URLSearchParams(subject).toString() +
          "&name=" +
          encodeURIComponent(name),
      );
    } catch {}
    const answer = await answerOf(response);
    if (serial !== launchSerial) return;
    if (!response?.ok) {
      launchProblem(body, answer.error, answer.hint);
      body.append(launchButtons(textButton("Back", back)));
      return;
    }
    const labels = answer.labels || {};
    const details = makeElement("dl", "terminal-launch-details");
    for (const [label, value] of [
      ["Command", answer.name],
      ["Target", answer.target + " (" + answer.kind + ")"],
      ["Working directory", answer.cwd],
      ["Mode", answer.mode],
      ["Runs as", answer.user + "@" + answer.host],
      [
        "From",
        labels.shell
          ? (labels.project ? "project " + labels.project + ", " : "") +
            "shell " +
            labels.shell
          : "Explorer",
      ],
    ]) {
      details.append(
        makeElement("dt", "", label),
        makeElement("dd", "", value),
      );
    }
    const runs = makeElement("dd");
    runs.append(
      makeElement(
        "pre",
        "terminal-launch-command",
        answer.shell + " -c " + answer.command,
      ),
    );
    details.append(makeElement("dt", "", "Runs"), runs);
    const confirmButton = textButton("Launch", () =>
      startShellLaunch(serial, body, subject, name, false),
    );
    confirmButton.className = "terminal-launch-confirm";
    body.replaceChildren(
      details,
      launchButtons(confirmButton, textButton("Back", back)),
    );
    confirmButton.focus();
  };
  const openLaunchDialog = async (shell) => {
    closeOverview();
    closeLaunchDialog();
    const serial = ++launchSerial;
    launchDialog = makeElement("div", "output-modal terminal-launch-modal");
    launchDialog.setAttribute("role", "dialog");
    launchDialog.setAttribute("aria-modal", "true");
    launchDialog.setAttribute("aria-labelledby", "terminal-launch-title");
    const done = () => {
      closeLaunchDialog();
      focused.term?.focus();
    };
    launchDialog.onclick = (event) => {
      if (event.target === launchDialog) done();
    };
    launchDialog.onkeydown = (event) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      done();
    };
    const box = makeElement("div", "output-panel terminal-launch");
    const head = makeElement("header");
    const title = makeElement(
      "strong",
      "",
      "Launch in " + (shell.name || "shell " + shell.number),
    );
    title.id = "terminal-launch-title";
    const actions = makeElement("div", "modal-actions");
    actions.append(textButton("Close", done));
    head.append(title, actions);
    const body = makeElement(
      "div",
      "terminal-launch-body",
      "Finding where the shell is...",
    );
    box.append(head, body);
    launchDialog.append(box);
    document.body.append(launchDialog);
    actions.firstElementChild.focus();
    let response;
    try {
      response = await serverFetch(
        shellsPath + "/" + encodeURIComponent(shell.id) + "/preview",
      );
    } catch {}
    if (serial !== launchSerial) return;
    if (!response?.ok) {
      launchProblem(
        body,
        "Where the shell is could not be found: " +
          (response
            ? (await response.text()).trim()
            : "the server did not answer"),
      );
      return;
    }
    const where = await response.json();
    if (serial !== launchSerial) return;
    if (!where.cwd) {
      launchProblem(
        body,
        "Where the shell is now is not known: " +
          (where.cwd_error || "the server did not say"),
      );
      return;
    }
    title.textContent = "Launch in " + where.cwd;
    const listCommands = async () => {
      body.replaceChildren(makeElement("p", "", "Listing the commands..."));
      let answer;
      let listing;
      try {
        listing = await serverFetch(
          "/api/launchers?kind=directory&name=" +
            encodeURIComponent(
              where.cwd.split("/").filter(Boolean).pop() || "/",
            ),
        );
      } catch {}
      answer = await answerOf(listing);
      if (serial !== launchSerial) return;
      if (!listing?.ok) {
        launchProblem(body, answer.error, answer.hint);
        return;
      }
      const commands = answer.available ? answer.commands || [] : [];
      if (!commands.length) {
        launchProblem(
          body,
          answer.available
            ? (answer.unmatched || {}).directory ||
                "No registered command accepts a directory."
            : answer.reason,
          answer.available ? undefined : answer.hint,
        );
        return;
      }
      const list = makeElement("div", "terminal-launch-commands");
      for (const command of commands) {
        const button = textButton(command.name, () =>
          previewShellLaunch(
            serial,
            body,
            { shell: shell.id },
            command.name,
            listCommands,
          ),
        );
        button.disabled = Boolean(command.unavailable);
        if (command.unavailable)
          button.title = "Not installed: " + command.unavailable;
        list.append(button);
      }
      body.replaceChildren(
        makeElement(
          "p",
          "terminal-launch-intro",
          "Run a registered command on this directory, as you, on " +
            (answer.user || "this user") +
            "@" +
            (answer.host || "this host") +
            ":",
        ),
        list,
      );
      body.querySelector("button:not(:disabled)")?.focus();
    };
    await listCommands();
  };
  // openPathLaunchDialog lists the registered commands that accept a file or folder the
  // Explorer names, and launches one on it as a launch on a shell's directory does.
  const openPathLaunchDialog = async (path, folder) => {
    closeOverview();
    closeLaunchDialog();
    const serial = ++launchSerial;
    launchDialog = makeElement("div", "output-modal terminal-launch-modal");
    launchDialog.setAttribute("role", "dialog");
    launchDialog.setAttribute("aria-modal", "true");
    launchDialog.setAttribute("aria-labelledby", "terminal-launch-title");
    const done = () => {
      closeLaunchDialog();
      focused.term?.focus();
    };
    launchDialog.onclick = (event) => {
      if (event.target === launchDialog) done();
    };
    launchDialog.onkeydown = (event) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      done();
    };
    const box = makeElement("div", "output-panel terminal-launch");
    const head = makeElement("header");
    const title = makeElement("strong", "", "Launch on " + path);
    title.id = "terminal-launch-title";
    const actions = makeElement("div", "modal-actions");
    actions.append(textButton("Close", done));
    head.append(title, actions);
    const body = makeElement(
      "div",
      "terminal-launch-body",
      "Listing the commands...",
    );
    box.append(head, body);
    launchDialog.append(box);
    document.body.append(launchDialog);
    actions.firstElementChild.focus();
    const subject = { path };
    const listCommands = async () => {
      body.replaceChildren(makeElement("p", "", "Listing the commands..."));
      let listing;
      try {
        listing = await serverFetch(
          "/api/launchers?kind=" +
            (folder ? "directory" : "file") +
            "&name=" +
            encodeURIComponent(baseName(path) || "/"),
        );
      } catch {}
      const answer = await answerOf(listing);
      if (serial !== launchSerial) return;
      if (!listing?.ok) {
        launchProblem(body, answer.error, answer.hint);
        return;
      }
      const commands = answer.available ? answer.commands || [] : [];
      if (!commands.length) {
        launchProblem(
          body,
          answer.available
            ? (answer.unmatched || {})[folder ? "directory" : "file"] ||
                "No registered command accepts a " +
                  (folder ? "directory" : "file") +
                  "."
            : answer.reason,
          answer.available ? undefined : answer.hint,
        );
        return;
      }
      const list = makeElement("div", "terminal-launch-commands");
      for (const command of commands) {
        const button = textButton(command.name, () =>
          previewShellLaunch(serial, body, subject, command.name, listCommands),
        );
        button.disabled = Boolean(command.unavailable);
        if (command.unavailable)
          button.title = "Not installed: " + command.unavailable;
        list.append(button);
      }
      body.replaceChildren(
        makeElement(
          "p",
          "terminal-launch-intro",
          "Run a registered command on this " +
            (folder ? "directory" : "file") +
            ", as you, on " +
            (answer.user || "this user") +
            "@" +
            (answer.host || "this host") +
            ":",
        ),
        list,
      );
      body.querySelector("button:not(:disabled)")?.focus();
    };
    await listCommands();
  };
  // The overview shows every shell of the server at once, grouped by project with this
  // page's first, to choose one from, in a dialog over the page as a log is. Choosing one
  // closes it. It is a still view, taken when it opens: the list refreshing meanwhile
  // leaves it alone, and Refresh takes it again.
  let overview = null;
  let overviewButton;
  let overviewSerial = 0;
  const closeOverview = () => {
    if (!overview) return;
    overviewSerial++;
    overview.remove();
    overview = null;
    overviewButton?.setAttribute("aria-pressed", "false");
  };
  // preferShell has the focused pane of a shell's project show it when that project's page
  // next begins in this browser tab, in the layout it had, rather than the panes carried.
  const preferShell = (shell) => {
    const suffix = ":" + shell.basedir + ":" + shell.project;
    try {
      sessionStorage.removeItem(lastPanesKey);
      sessionStorage.setItem(shownKey + suffix, shell.id);
      const saved = JSON.parse(sessionStorage.getItem(layoutKey + suffix));
      const rows = Array.isArray(saved?.columns)
        ? saved.columns.flatMap((column) =>
            Array.isArray(column?.rows) ? column.rows.filter(Boolean) : [],
          )
        : [];
      if (rows.length) {
        if (!rows.some((row) => row.shell === shell.id)) {
          (rows.find((row) => row.shell === saved.focused) || rows[0]).shell =
            shell.id;
        }
        saved.focused = shell.id;
        sessionStorage.setItem(layoutKey + suffix, JSON.stringify(saved));
      }
      shareWithOpener({
        [shownKey + suffix]: sessionStorage.getItem(shownKey + suffix),
        [layoutKey + suffix]: sessionStorage.getItem(layoutKey + suffix),
        [lastPanesKey]: null,
      });
    } catch {}
  };
  // A shell of this group is shown as choosing its tab would; another group's follows
  // the project link setting.
  const chooseFromOverview = (shell) => {
    closeOverview();
    if (inView(shell)) {
      chooseTab(shell.id);
      return;
    }
    preferShell(shell);
    if (projectLinked) goToPage(shell.link);
    else switchGroup(shell.link);
  };
  // goToPage takes the page to a path of this server. A window of the panel's own takes
  // the page it belongs to there too, and follows it.
  const goToPage = (path) => {
    if (demo) {
      location.assign(demo.href(path));
      return;
    }
    if (inWindow) {
      if (window.opener && !window.opener.closed) {
        // Navigate the opener before replacing this document. A posted message
        // can reach the page too late to be recognized as coming from us.
        try {
          const page = window.openerPage();
          if (page.goWithTerminal) page.goWithTerminal(window, path);
          else tellOpener({ type: "rotari-terminal-go", path });
        } catch (error) {
          console.warn("The terminal could not move its page:", error);
          showNote("The terminal could not move its page.", 6000);
        }
        if (projectLinked) location.assign(windowPath + path);
      } else if (projectLinked) {
        location.assign(windowPath + path);
      } else {
        const opened = window.open(path, "_blank");
        if (opened) opened.opener = null;
        else showNote("The browser blocked opening the page.", 6000);
      }
    } else {
      location.assign(path);
    }
  };
  // Where a shell is now comes from the server for each card. When it cannot say, the card
  // shows where the shell started, and says that is what it is.
  // A refusal in the overview is told at its top, where the cards are, rather than in a
  // pane under the dialog.
  let overviewProblem = null;
  const overviewRefusal = async (response, what) => {
    const reason = response
      ? (await response.text()).trim()
      : "the server did not answer";
    if (!overviewProblem) return;
    overviewProblem.hidden = false;
    overviewProblem.textContent =
      what + ": " + (reason || "status " + response.status);
  };
  // Renaming keeps the card with the keys; ending moves them to the card after it.
  const renameFromOverview = async (shell) => {
    if (await renameShell(shell, overviewRefusal)) drawOverview(shell.id);
  };
  // A project's + starts another shell there, where its page would, and shows it in no
  // pane: the overview draws it as a card, with the keys on it.
  const startFromOverview = async (entry) => {
    let response;
    try {
      const place = placeOfPath(entry.link);
      response = await serverFetch(
        shellsPath +
          "?rows=" +
          (focused.term?.rows || 24) +
          "&cols=" +
          (focused.term?.cols || 80) +
          (place && "&" + place),
        { method: "POST" },
      );
    } catch {}
    if (!response?.ok) {
      await overviewRefusal(response, "The shell did not start");
      return;
    }
    const started = await response.json();
    drawOverview(started.id);
  };
  // moveToGroup moves a shell to the group whose page is link, named name: the server gives
  // it that place's project at its next command, or when what runs now ends.
  const moveToGroup = async (shell, link, name) => {
    let response;
    try {
      response = await serverFetch(
        shellsPath +
          "/" +
          encodeURIComponent(shell.id) +
          "/place?" +
          placeOfPath(link),
        { method: "POST" },
      );
    } catch {}
    if (!response?.ok) {
      await overviewRefusal(
        response,
        "Shell " +
          shell.number +
          " of " +
          projectName(shell) +
          " did not move to " +
          name,
      );
      return false;
    }
    await refreshShells();
    showNote(
      "Moved shell " +
        shell.number +
        " of " +
        projectName(shell) +
        " to " +
        name +
        ". Its next command uses " +
        name +
        "; a command running now keeps the project it had.",
      6000,
    );
    if (overview) drawOverview(shell.id);
    return true;
  };
  // Where the overview's shells can move: the groups listed with shells (overviewGroups)
  // and the projects with none yet (overviewNewGroups, from drawOverviewNew), each
  // { name, link, basedir, project, full }; never no project.
  let overviewGroups = [];
  let overviewNewGroups = [];
  const moveTargets = (shell) =>
    [...overviewGroups, ...overviewNewGroups].filter(
      (target) => target.basedir && !sameGroup(target, shell),
    );
  // Why a shell cannot move, or "" when it can.
  const unmovable = (shell) =>
    !shell.basedir
      ? "A shell of no project does not move: rotari set no project in it to replace."
      : !shell.movable
        ? "This shell was not started with rotari's shell integration, so it cannot take another project."
        : "";
  // The shell a card's drag carries, while it is dragged.
  let overviewDragged = null;
  // drawOverviewNew offers, under the cards, a shell where there is none yet: every basedir
  // the server knows and each of its projects that has no shell, and no project at all,
  // which starts in the home directory.
  const drawOverviewNew = async (serial, listed) => {
    const row = document.createElement("div");
    row.className = "terminal-overview-new";
    const label = document.createElement("label");
    label.textContent = "New shell in ";
    const choice = document.createElement("select");
    choice.setAttribute("aria-label", "Project for a new shell");
    choice.disabled = true;
    label.append(choice);
    const start = document.createElement("button");
    start.type = "button";
    start.textContent = "Start";
    start.disabled = true;
    const said = document.createElement("span");
    said.className = "terminal-overview-new-note";
    said.textContent = "Listing the projects...";
    row.append(label, start, said);
    overview?.firstElementChild.append(row);
    const reason = async (response) =>
      response
        ? (await response.text()).trim() || "status " + response.status
        : "the server did not answer";
    let response;
    try {
      response = await serverFetch("/api/basedirs");
    } catch {}
    if (serial !== overviewSerial) return;
    if (!response?.ok) {
      said.textContent =
        "The projects could not be listed: " + (await reason(response));
      return;
    }
    const basedirs = (await response.json()).basedirs || [];
    const lists = await Promise.all(
      basedirs.map(async (basedir) => {
        let answer;
        try {
          answer = await serverFetch(
            "/api/projects?basedir_id=" + encodeURIComponent(basedir.id),
          );
        } catch {}
        return answer?.ok
          ? { basedir, projects: (await answer.json()).projects || [] }
          : { basedir, problem: await reason(answer) };
      }),
    );
    if (serial !== overviewSerial) return;
    const hasShells = (basedir, project) =>
      listed.some(
        (entry) => entry.basedir === basedir && entry.project === project,
      );
    const option = (text, link) => {
      const item = document.createElement("option");
      item.value = link;
      item.textContent = text;
      return item;
    };
    const options = [];
    overviewNewGroups = [];
    const target = (basedir, project, link) =>
      overviewNewGroups.push({
        name:
          (project || "All projects") +
          (basedirs.length > 1 ? " in " + basedir.path : ""),
        link,
        basedir: basedir.path,
        project,
        full: false,
      });
    if (!hasShells("", ""))
      options.push(option("No project (home directory)", "/activity"));
    for (const { basedir, projects } of lists) {
      const prefix = basedir.current ? "" : "/_basedir/" + basedir.id;
      // The basedir's own shells, which its All projects shows.
      const items = [];
      if (!hasShells(basedir.path, "")) {
        items.push(option("All projects (the basedir)", prefix + "/projects/"));
        target(basedir, "", prefix + "/projects/");
      }
      for (const project of projects || []) {
        if (!hasShells(basedir.path, project)) {
          const link = prefix + "/project/" + encodeURIComponent(project);
          items.push(option(project, link));
          target(basedir, project, link);
        }
      }
      if (!items.length) continue;
      if (basedirs.length > 1) {
        const group = document.createElement("optgroup");
        group.label = basedir.path;
        group.append(...items);
        options.push(group);
      } else options.push(...items);
    }
    const problems = lists
      .filter((item) => item.problem)
      .map((item) => item.basedir.path + ": " + item.problem);
    choice.replaceChildren(...options);
    const full =
      shells.length >= shellLimit
        ? "at most " + shellLimit + " shells can run at once"
        : "";
    choice.disabled = !options.length;
    start.disabled = !options.length || Boolean(full);
    said.textContent = [
      !options.length && !problems.length
        ? "Every project has a shell; use its + for another."
        : "",
      full ? "No more: " + full + "." : "",
      problems.length ? "Not listed: " + problems.join("; ") : "",
    ]
      .filter(Boolean)
      .join(" ");
    start.onclick = () => startFromOverview({ link: choice.value });
  };
  const endFromOverview = async (shell) => {
    const cards = [
      ...(overview?.querySelectorAll(".terminal-overview-card") || []),
    ];
    const at = cards.findIndex((item) => item.dataset.shell === shell.id);
    const next = cards[at + 1] || cards[at - 1];
    if (await endShell(shell, overviewRefusal))
      drawOverview(next?.dataset.shell);
  };
  // A shell's last command, from the marks it prints (last_command in the list): whether it
  // failed (an exit code other than 0; none is not a failure), a sentence for a title, and
  // a line for its card.
  const lastCommand = (shell) => {
    const last = shell.last_command;
    if (!last) return null;
    const command = last.command || "A command";
    const failed = typeof last.exit === "number" && last.exit !== 0;
    const ms = Date.parse(last.ended_at) - Date.parse(last.started_at);
    const took = ms >= 0 ? " after " + blockDuration(ms) : "";
    const end =
      last.exit === null
        ? " ended without an exit code"
        : failed
          ? " failed (exit " + last.exit + ")"
          : " finished";
    const at = new Date(last.ended_at).toLocaleTimeString([], {
      hour: "2-digit",
      minute: "2-digit",
    });
    const code = last.exit === null ? "no exit code" : "exit " + last.exit;
    return {
      failed,
      sentence: command + end + took + ".",
      line:
        "last: " +
        (last.command || "a command") +
        " \u2014 " +
        code +
        took +
        ", at " +
        at,
    };
  };
  // Desktop notifications of commands that ended out of sight: a shell's last command newer
  // than this page has seen, which its group's notification config asks to be notified
  // (notify), in a shell this page does not show or while the page is hidden. The first
  // list only says what has been seen, so that a page opened later announces nothing old.
  // They go under the toggle and permission of the runs' notifications, and pages open on
  // one browser give one notification of each.
  const seenCommands = new Map();
  let commandsSeen = false;
  const noteCommandEnds = (listed) => {
    const first = !commandsSeen;
    commandsSeen = true;
    for (const shell of listed) {
      const last = shell.last_command;
      if (!last) continue;
      const seen = seenCommands.get(shell.id);
      seenCommands.set(shell.id, last.ended_at);
      if (first || seen === last.ended_at || !last.notify) continue;
      if (!document.hidden && paneShowing(shell.id)) continue;
      notifyCommandEnd(shell);
    }
  };
  // canNotify says that desktop notifications can be shown: the browser permits them and the
  // page's toggle is on.
  const canNotify = () =>
    typeof Notification !== "undefined" &&
    Notification.permission === "granted" &&
    typeof notificationsEnabled === "function" &&
    notificationsEnabled() &&
    !(
      typeof notificationUnavailableReason === "function" &&
      notificationUnavailableReason()
    );
  const notifyCommandEnd = (shell) => {
    if (!canNotify()) return;
    const tag =
      "rotari-terminal-" + shell.id + "-" + shell.last_command.ended_at;
    try {
      if (localStorage.getItem("rotari-terminal-notified") === tag) return;
      localStorage.setItem("rotari-terminal-notified", tag);
    } catch {}
    const ended = lastCommand(shell);
    const where = shell.project
      ? shell.project
      : shell.basedir
        ? "the state directory " + shell.basedir
        : "no project";
    const notification = new Notification(ended.sentence, {
      body:
        (shell.name || "Shell " + shell.number) +
        " of " +
        where +
        ". Click to show it.",
      tag,
      ...(typeof notificationIconURL === "string" && {
        icon: notificationIconURL,
      }),
    });
    notification.onclick = () => {
      window.focus();
      notification.close();
      setOpen(true);
      chooseFromOverview(shell);
    };
  };
  const overviewCard = (shell, serial) => {
    const card = document.createElement("button");
    card.type = "button";
    card.className = "terminal-overview-card";
    card.dataset.shell = shell.id;
    const ours = inView(shell);
    const current = ours && focused.shown === shell.id;
    const elsewhere = ours && !current && Boolean(paneShowing(shell.id));
    const unseen =
      Boolean(shell.unseen_output) && !(ours && paneShowing(shell.id));
    const finished =
      Boolean(shell.command_finished) && !(ours && paneShowing(shell.id));
    const last = lastCommand(shell);
    card.classList.toggle("terminal-overview-current", current);
    card.classList.toggle("terminal-overview-unseen", unseen && !finished);
    card.classList.toggle("terminal-overview-finished", finished);
    card.classList.toggle(
      "terminal-overview-failed",
      finished && Boolean(last?.failed),
    );
    const name = document.createElement("span");
    name.className = "terminal-overview-name";
    name.textContent = shell.name || "Shell " + shell.number;
    const state = document.createElement("span");
    state.className = "terminal-overview-state";
    state.textContent = [
      current && "shown",
      elsewhere && "in another pane",
      finished
        ? last?.failed
          ? "command failed"
          : "command finished"
        : unseen && "new output",
    ]
      .filter(Boolean)
      .join(", ");
    const top = document.createElement("span");
    top.className = "terminal-overview-top";
    top.append(name, state);
    const dir = document.createElement("span");
    dir.className = "terminal-overview-dir";
    const path = document.createElement("bdi");
    path.textContent = "…";
    dir.append(path);
    // What the shell runs in the foreground, if anything; nothing at its prompt.
    const running = document.createElement("span");
    running.className = "terminal-overview-command";
    running.hidden = true;
    const times = shellTimes(shell);
    const when = document.createElement("span");
    when.className = "terminal-overview-times";
    when.hidden = !times;
    if (times)
      when.textContent =
        "started " +
        times.startedAgo +
        " \u00b7 " +
        (times.idle ? "idle " + times.idle : "active now");
    // How its last command ended, in the run's tone: red for a failure.
    const ended = document.createElement("span");
    ended.className = "terminal-overview-last";
    ended.hidden = !last;
    if (last) {
      ended.textContent = last.line;
      ended.title = last.sentence;
      ended.classList.toggle("terminal-overview-last-failed", last.failed);
    }
    card.append(top, dir, when, ended);
    card.onclick = () => chooseFromOverview(shell);
    // Under the card, outside its button: what runs in the foreground, and how many
    // processes the shell has started, which open into their tree.
    const run = document.createElement("div");
    run.className = "terminal-overview-run";
    run.hidden = true;
    const count = document.createElement("button");
    count.type = "button";
    count.className = "terminal-overview-processes";
    count.hidden = true;
    count.setAttribute("aria-expanded", "false");
    const tree = document.createElement("ul");
    tree.className = "terminal-overview-process-list";
    tree.hidden = true;
    count.onclick = () => {
      tree.hidden = !tree.hidden;
      count.setAttribute("aria-expanded", String(!tree.hidden));
    };
    run.append(running, count);
    const label = shell.name
      ? "shell " + shell.number + ", " + shell.name
      : "shell " + shell.number;
    const rename = document.createElement("button");
    rename.type = "button";
    rename.setAttribute("aria-label", "Rename " + label);
    rename.title = "Rename this tab";
    drawIcon(rename, icons.rename);
    rename.onclick = () => renameFromOverview(shell);
    const end = document.createElement("button");
    end.type = "button";
    end.setAttribute("aria-label", "End " + label);
    end.title = "End this shell, and the processes running in it";
    drawIcon(end, icons.endShell);
    end.onclick = () => endFromOverview(shell);
    const launchHere = document.createElement("button");
    launchHere.type = "button";
    launchHere.setAttribute("aria-label", "Launch in " + label);
    launchHere.title =
      "Launch a registered command, such as TensorBoard, in the directory this shell is in now";
    drawIcon(launchHere, icons.launch);
    launchHere.onclick = () => openLaunchDialog(shell);
    const viewHere = document.createElement("button");
    viewHere.type = "button";
    viewHere.setAttribute(
      "aria-label",
      "Open " + label + " in the Table viewer",
    );
    viewHere.title =
      "Open the directory this shell is in now in the Table viewer";
    drawIcon(viewHere, explorerIcons.open);
    viewHere.onclick = () => openShellInViewer(shell);
    const editorHere = [];
    if (window.editorAvailable()) {
      const button = document.createElement("button");
      button.type = "button";
      button.className = "editor-action";
      window.labelEditorAction(button, {
        label: "Open " + label,
        title: "Open the directory this shell is in now",
      });
      drawIcon(button, explorerIcons.editor);
      button.onclick = () => openShellInEditor(shell.id);
      editorHere.push(button);
    }
    // Move to another project: a menu of where it can go, as dragging its card does.
    const moveTo = document.createElement("button");
    moveTo.type = "button";
    moveTo.className = "terminal-overview-move";
    moveTo.setAttribute("aria-label", "Move " + label + " to another project");
    moveTo.setAttribute("aria-haspopup", "menu");
    const why = unmovable(shell);
    moveTo.disabled = Boolean(why);
    moveTo.title =
      why ||
      "Move this shell to another project, or drag its card onto one; its next command uses that project";
    drawIcon(moveTo, icons.moveShell);
    moveTo.onclick = (event) => {
      const targets = moveTargets(shell);
      openPanelMenu(
        event,
        targets.length
          ? targets.map((target) => [
              target.full ? target.name + " (full)" : target.name,
              () => moveToGroup(shell, target.link, target.name),
              !target.full,
            ])
          : [["No other project", () => {}, true]],
      );
    };
    const actions = document.createElement("span");
    actions.className = "terminal-overview-actions";
    actions.append(viewHere, ...editorHere, launchHere, moveTo, rename, end);
    const item = document.createElement("div");
    item.className = "terminal-overview-item";
    item.append(card, run, tree, actions);
    item.dataset.shell = shell.id;
    if (!why) {
      item.draggable = true;
      item.ondragstart = (event) => {
        overviewDragged = shell;
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("text/plain", shell.name || label);
        item.classList.add("terminal-overview-dragged");
      };
      item.ondragend = () => {
        overviewDragged = null;
        item.classList.remove("terminal-overview-dragged");
        for (const group of overview?.querySelectorAll(
          ".terminal-overview-drop",
        ) || [])
          group.classList.remove("terminal-overview-drop");
      };
    }
    const started = (reason) => {
      if (serial !== overviewSerial) return;
      path.textContent = "started in " + shell.dir;
      dir.classList.add("terminal-overview-dir-unknown");
      dir.title = "Where it is now is not known: " + reason;
    };
    serverFetch(shellsPath + "/" + encodeURIComponent(shell.id) + "/preview")
      .then(async (response) => {
        if (!response.ok) {
          started(
            (await response.text()).trim() || "status " + response.status,
          );
          return;
        }
        const preview = await response.json();
        if (serial !== overviewSerial) return;
        if (preview.command) {
          running.hidden = false;
          running.textContent = preview.command;
          running.title = "Running " + preview.command;
        } else if (preview.command_error) {
          running.hidden = false;
          running.textContent = "running program not known";
          running.classList.add("terminal-overview-command-unknown");
          running.title = preview.command_error;
        }
        const below = preview.processes;
        if (Array.isArray(below) && below.length) {
          const noun = below.length === 1 ? " process" : " processes";
          count.hidden = false;
          // With nothing in the foreground, they run in the background.
          count.textContent = running.hidden
            ? below.length + " background" + noun
            : below.length + noun;
          count.title = "Show the processes this shell has started";
          tree.replaceChildren(
            ...below.map((process) => {
              const line = document.createElement("li");
              line.style.paddingLeft = (process.depth - 1) * 14 + "px";
              const pid = document.createElement("span");
              pid.className = "terminal-overview-pid";
              pid.textContent = String(process.pid);
              const command = document.createElement("span");
              command.textContent = process.command;
              line.title = process.command;
              line.append(pid, command);
              return line;
            }),
          );
        } else if (preview.processes_error) {
          count.hidden = false;
          count.disabled = true;
          count.textContent = "processes not known";
          count.title = preview.processes_error;
        }
        run.hidden = running.hidden && count.hidden;
        if (!preview.cwd) {
          started(preview.cwd_error || "the server did not say");
          return;
        }
        path.textContent = preview.cwd;
        dir.title = preview.cwd;
      })
      .catch(() => started("the server did not answer"));
    return item;
  };
  // drawProjectStates says under each project's name what its last run is doing: its
  // lifecycle, when, and its jobs in progress, pending, and failed, counted as its run
  // page's Jobs card counts them. The line opens that run's page. The projects are read
  // once each time the overview is drawn, not with the list of shells: reading runs is
  // far heavier.
  const projectJobGroups = [
    ["run", "in progress"],
    ["pending", "pending"],
    ["bad", "failed"],
  ];
  const drawProjectStates = async (serial, body) => {
    const lines = [
      ...body.querySelectorAll(".terminal-overview-project-state"),
    ].filter((line) => !line.hidden);
    if (!lines.length) return;
    let response;
    try {
      response = await serverFetch(projectsPath);
    } catch {}
    if (serial !== overviewSerial) return;
    if (!response?.ok) {
      const reason = response
        ? (await response.text()).trim() || "status " + response.status
        : "the server did not answer";
      if (serial !== overviewSerial) return;
      for (const line of lines) {
        line.classList.add("terminal-overview-project-state-error");
        line.textContent = "Its state could not be read: " + reason;
      }
      return;
    }
    const listed = await response.json();
    if (serial !== overviewSerial) return;
    if (Number.isFinite(Date.parse(listed.now)))
      serverClock = Date.parse(listed.now) - Date.now();
    for (const line of lines) {
      const project = listed.projects.find(
        (item) =>
          item.basedir === line.dataset.basedir &&
          item.project === line.dataset.project,
      );
      line.replaceChildren();
      if (!project) {
        line.classList.add("terminal-overview-project-state-error");
        line.textContent =
          "Its state could not be read: the server did not list it";
      } else if (project.status_error) {
        line.classList.add("terminal-overview-project-state-error");
        line.textContent =
          "Its state could not be read: " + project.status_error;
      } else if (!project.last_run) {
        line.textContent = "No runs yet";
      } else {
        line.append(projectStateButton(project.last_run, line.dataset.link));
      }
    }
  };
  // The line is a button when the project has a page to go to: a shell of a basedir no
  // longer registered has none, and its line only tells.
  const projectStateButton = (run, link) => {
    const opens = link.includes("/project/");
    const button = document.createElement(opens ? "button" : "span");
    if (opens) button.type = "button";
    button.className =
      "terminal-overview-project-state-run tone-" + (run.tone || "off");
    // An ended run says when it ended, "Last run failed 2h ago"; one still going says
    // when it started, "Last run running, started 12m ago".
    const ago = (stamp) => {
      const age = ageOf(stamp);
      return age === null
        ? ""
        : age < 60000
          ? "just now"
          : spanText(age) + " ago";
    };
    const ended = ago(run.finished_at);
    const started = ago(run.started_at);
    const lifecycle = document.createElement("span");
    lifecycle.className = "terminal-overview-project-state-lifecycle";
    lifecycle.textContent =
      "Last run " +
      run.lifecycle +
      (ended ? " " + ended : started ? ", started " + started : "");
    button.append(lifecycle);
    const counts = [];
    for (const [group, label] of projectJobGroups) {
      const count = (run.jobs && run.jobs[group]) || 0;
      const part = document.createElement("span");
      part.className =
        "terminal-overview-project-state-count" +
        (count ? " tone-" + group : " terminal-overview-project-state-none");
      part.textContent = count + " " + label;
      button.append(" \u00b7 ", part);
      counts.push(part.textContent);
    }
    const runName = run.run_name
      ? run.run_name + " (" + run.run_id + ")"
      : run.run_id;
    if (!opens) {
      button.title = "Run " + runName;
      return button;
    }
    button.title = "Open run " + runName;
    button.setAttribute(
      "aria-label",
      lifecycle.textContent +
        ", " +
        counts.join(", ") +
        ". Open run " +
        runName,
    );
    button.onclick = () => {
      closeOverview();
      goToPage(link + "/run/" + encodeURIComponent(run.run_id));
    };
    return button;
  };
  const drawOverview = async (focusOn) => {
    const serial = ++overviewSerial;
    const head = document.createElement("header");
    const title = document.createElement("strong");
    title.id = "terminal-overview-title";
    title.textContent = "All shells";
    const actions = document.createElement("div");
    actions.className = "modal-actions";
    const refresh = document.createElement("button");
    refresh.type = "button";
    refresh.textContent = "Refresh";
    refresh.onclick = () => drawOverview();
    const close = document.createElement("button");
    close.type = "button";
    close.textContent = "Close";
    close.onclick = () => {
      closeOverview();
      focused.term?.focus();
    };
    const endEvery = document.createElement("button");
    endEvery.type = "button";
    endEvery.textContent = "End all shells";
    endEvery.title = "End every shell of every project, after asking";
    endEvery.disabled = true;
    endEvery.onclick = async () => {
      const every = [...shells];
      if (
        await endShells(every, {
          refused: overviewRefusal,
          question: everyEndQuestion(every.length),
        })
      )
        drawOverview();
    };
    actions.append(endEvery, refresh, close);
    head.append(title, actions);
    overviewProblem = document.createElement("p");
    overviewProblem.className = "terminal-overview-problem";
    overviewProblem.setAttribute("role", "alert");
    overviewProblem.hidden = true;
    const body = document.createElement("div");
    body.className = "terminal-overview-body";
    body.textContent = "Listing the shells...";
    overview.firstElementChild.replaceChildren(head, overviewProblem, body);
    const { ok, response } = await refreshShells();
    if (serial !== overviewSerial) return;
    if (!ok) {
      const reason = response
        ? (await response.text()).trim()
        : "the server did not answer";
      if (serial === overviewSerial)
        body.textContent = "The shells could not be listed: " + reason;
      return;
    }
    const entries = [{ ...here, shells: [] }];
    for (const shell of shells) {
      let entry = entries.find((item) => sameGroup(item, shell));
      if (!entry)
        entries.push(
          (entry = {
            basedir: shell.basedir,
            project: shell.project,
            link: shell.link,
            shells: [],
          }),
        );
      entry.link = shell.link;
      entry.shells.push(shell);
    }
    const listed = entries.filter((entry) => entry.shells.length);
    overviewGroups = listed.map((entry) => ({
      name: projectName(entry) + inBasedir(entry, listed),
      link: entry.link,
      basedir: entry.basedir,
      project: entry.project,
      full: entry.shells.length >= groupLimit,
    }));
    overviewNewGroups = [];
    endEvery.disabled = !shells.length;
    if (!listed.length) {
      body.textContent = "No shells are running.";
      drawOverviewNew(serial, listed);
      return;
    }
    body.replaceChildren(
      ...listed.map((entry) => {
        const group = document.createElement("section");
        group.className = "terminal-overview-group";
        const heading = document.createElement("h3");
        const name = projectName(entry) + inBasedir(entry, listed);
        // Shown as its basedir over the project, or All projects for the basedir's own, so
        // that projects of one name in two basedirs are told apart at a glance.
        const named = document.createElement("span");
        named.className = "terminal-overview-heading";
        if (entry.basedir) {
          const base = makeElement(
            "span",
            "terminal-overview-basedir",
            entry.basedir,
          );
          base.title = entry.basedir;
          named.append(base);
        }
        named.append(
          makeElement(
            "span",
            "terminal-overview-project",
            entry.project || (entry.basedir ? "All projects" : "No project"),
          ),
        );
        const more = document.createElement("button");
        more.type = "button";
        more.className = "terminal-overview-add";
        more.setAttribute("aria-label", "New shell in " + name);
        more.textContent = "+";
        const full =
          entry.shells.length >= groupLimit
            ? "at most " +
              groupLimit +
              " shells can run for one " +
              (entry.basedir && !entry.project ? "basedir" : "project")
            : shells.length >= shellLimit
              ? "at most " + shellLimit + " shells can run at once"
              : "";
        more.disabled = Boolean(full);
        more.title = full
          ? "No more: " + full
          : "Start another shell here, where its page would, without showing it";
        more.onclick = () => startFromOverview(entry);
        const endAll = document.createElement("button");
        endAll.type = "button";
        endAll.className = "terminal-overview-end-all";
        endAll.textContent = "End all";
        endAll.setAttribute("aria-label", "End all shells of " + name);
        endAll.title = "End every shell of " + name + ", after asking";
        endAll.onclick = async () => {
          if (
            await endShells(entry.shells, {
              refused: overviewRefusal,
              question: projectEndQuestion(entry.shells.length, name),
            })
          )
            drawOverview();
        };
        heading.append(named, more, endAll);
        // What the project's last run is doing, filled in by drawProjectStates. Shells
        // without a project have none.
        const projectState = document.createElement("div");
        projectState.className = "terminal-overview-project-state";
        projectState.dataset.basedir = entry.basedir || "";
        projectState.dataset.project = entry.project || "";
        projectState.dataset.link = entry.link || "";
        projectState.hidden = !entry.project;
        if (entry.project) projectState.textContent = "Reading its runs...";
        const cards = document.createElement("div");
        cards.className = "terminal-overview-cards";
        cards.append(
          ...entry.shells.map((shell) => overviewCard(shell, serial)),
        );
        group.setAttribute("aria-label", name);
        group.append(heading, projectState, cards);
        // A card dragged here from another group moves its shell here, when there is room;
        // no project takes none.
        const takes = () =>
          Boolean(entry.basedir) &&
          overviewDragged !== null &&
          !sameGroup(entry, overviewDragged) &&
          entry.shells.length < groupLimit;
        group.ondragover = (event) => {
          if (!takes()) return;
          event.preventDefault();
          event.dataTransfer.dropEffect = "move";
          group.classList.add("terminal-overview-drop");
        };
        group.ondragleave = (event) => {
          if (!group.contains(event.relatedTarget))
            group.classList.remove("terminal-overview-drop");
        };
        group.ondrop = (event) => {
          group.classList.remove("terminal-overview-drop");
          if (!takes()) return;
          event.preventDefault();
          const shell = overviewDragged;
          overviewDragged = null;
          moveToGroup(shell, entry.link, name);
        };
        return group;
      }),
    );
    drawOverviewNew(serial, listed);
    drawProjectStates(serial, body);
    const cardList = [...body.querySelectorAll(".terminal-overview-card")];
    (
      cardList.find((item) => item.dataset.shell === focusOn) ||
      body.querySelector(".terminal-overview-current") ||
      cardList[0]
    )?.focus();
  };
  // Arrows move between cards, up and down to the nearest card of the next row; Enter
  // chooses, as a button does, and Escape goes back to the shell.
  const overviewKeys = (event) => {
    if (event.key === "Escape") {
      event.preventDefault();
      closeOverview();
      focused.term?.focus();
      return;
    }
    const cards = [...overview.querySelectorAll(".terminal-overview-card")];
    const at = cards.indexOf(document.activeElement);
    if (at < 0) return;
    // F2 renames the card's shell, and Delete ends it, as in a file list.
    const shell = shells.find((item) => item.id === cards[at].dataset.shell);
    if (shell && (event.key === "F2" || event.key === "Delete")) {
      event.preventDefault();
      if (event.key === "F2") renameFromOverview(shell);
      else endFromOverview(shell);
      return;
    }
    let next;
    if (event.key === "ArrowRight") next = cards[at + 1];
    else if (event.key === "ArrowLeft") next = cards[at - 1];
    else if (event.key === "Home") next = cards[0];
    else if (event.key === "End") next = cards.at(-1);
    else if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      const down = event.key === "ArrowDown";
      const from = cards[at].getBoundingClientRect();
      let best = Infinity;
      for (const card of cards) {
        const box = card.getBoundingClientRect();
        const rise = down ? box.top - from.top : from.top - box.top;
        if (rise <= 1) continue;
        const distance = rise * 1000 + Math.abs(box.left - from.left);
        if (distance < best) [best, next] = [distance, card];
      }
    } else return;
    event.preventDefault();
    next?.focus();
  };
  const toggleOverview = () => {
    if (overview) {
      closeOverview();
      focused.term?.focus();
      return;
    }
    // The page's dialog, with the panel's room left to it as a log's is.
    overview = document.createElement("div");
    overview.className = "output-modal terminal-overview-modal";
    overview.setAttribute("role", "dialog");
    overview.setAttribute("aria-modal", "true");
    overview.setAttribute("aria-labelledby", "terminal-overview-title");
    overview.onkeydown = overviewKeys;
    overview.onclick = (event) => {
      if (event.target !== overview) return;
      closeOverview();
      focused.term?.focus();
    };
    const box = document.createElement("div");
    box.className = "output-panel terminal-overview";
    overview.append(box);
    document.body.append(overview);
    overviewButton.setAttribute("aria-pressed", "true");
    drawOverview();
  };
  // A shell's times are the server's, so a page dates them by the server's clock: the list
  // says what time it is there, and serverClock is how far that is from this browser's.
  let serverClock = 0;
  const ageOf = (stamp) => {
    const at = Date.parse(stamp);
    return Number.isFinite(at)
      ? Math.max(0, Date.now() + serverClock - at)
      : null;
  };
  const spanText = (milliseconds) => {
    const minutes = Math.floor(milliseconds / 60000);
    const days = Math.floor(minutes / 1440);
    const hours = Math.floor((minutes % 1440) / 60);
    if (days) return days + "d " + hours + "h";
    if (hours) return hours + "h " + (minutes % 60) + "m";
    return minutes + "m";
  };
  // shellTimes words when a shell started and how long it has been idle, or is null when
  // the list did not say.
  const shellTimes = (shell) => {
    const started = ageOf(shell.started_at);
    const idle = ageOf(shell.active_at);
    if (started === null || idle === null) return null;
    const at = new Date(Date.parse(shell.started_at));
    return {
      startedAgo: started < 60000 ? "just now" : spanText(started) + " ago",
      startedAt:
        String(at.getHours()).padStart(2, "0") +
        ":" +
        String(at.getMinutes()).padStart(2, "0"),
      idle: idle < 60000 ? null : spanText(idle),
    };
  };
  // An older request waits for the newer list, or for a local change already applied.
  const refreshShells = () => {
    const serial = ++listSerial;
    const request = (async () => {
      let response;
      try {
        response = await serverFetch(shellsPath);
      } catch {}
      const newer = () => {
        if (serial !== listSerial && latestList?.serial > serial)
          return latestList.request;
        return null;
      };
      let superseding = newer();
      if (superseding) return superseding;
      if (!response?.ok) {
        showShellCount(false);
        return { response };
      }
      const listed = await response.json();
      superseding = newer();
      if (superseding) return superseding;
      if (serial !== listSerial) return { ok: true };
      if (panel && !terminalWindow) noteEndedShells(listed.shells);
      noteCommandEnds(listed.shells);
      const before = shells;
      shells = listed.shells;
      if (Number.isFinite(Date.parse(listed.now)))
        serverClock = Date.parse(listed.now) - Date.now();
      shellLimit = listed.limit;
      groupLimit = listed.group_limit;
      showShellCount();
      markSidebarProjects();
      if (panel) {
        renderTabs();
        refreshExplorer();
        followMovedShells(before);
      }
      return { ok: true };
    })();
    const latest = { serial, request, pending: true };
    latestList = latest;
    request.then(
      () => (latest.pending = false),
      (error) => {
        latest.pending = false;
        console.error("The shell list could not be read:", error);
      },
    );
    return request;
  };
  // connect attaches a pane to its shell. Reconnecting by itself passes takeOver false,
  // so it cannot take the shell from a tab in use; only someone opening a page or
  // pressing a button does that.
  const connect = (pane, takeOver = true) => {
    clearTimeout(pane.retryTimer);
    pane.whenVisible = null;
    panel.classList.remove("terminal-empty");
    const previous = pane.socket;
    pane.socket = null;
    previous?.close();
    // The replay brings back what was still waiting.
    pane.queue = emptyQueue();
    showStatus(pane, "Connecting...");
    const serial = ++pane.connectSerial;
    pane.waitingToOpen = true;
    // xterm.js parses what it has been given later, and reset leaves that waiting, so a
    // fast program's output would land on the next shell's screen. Wait for it to finish.
    pane.term.write("", () => {
      if (serial !== pane.connectSerial) return;
      pane.waitingToOpen = false;
      open(pane, takeOver);
    });
  };
  // resetTerm resets a terminal and gives its viewport back its row height at once.
  // xterm.js 5's viewport reset sets the row height to 0 until its next frame, and it
  // reads a scroll as scrollTop / row height: a scroll at the top in between comes out
  // as NaN lines, which leaves the view's line NaN for good and the screen blank, as
  // CI's TestTerminalFoldInBrowser showed after an unfold. Syncing the scroll area now
  // does what that frame would.
  const resetTerm = (term) => {
    term.reset();
    term._core?.viewport?.syncScrollArea?.(true);
  };
  const open = (pane, takeOver) => {
    const { term } = pane;
    // Replay brings the screen back, so what is here would appear twice, and its blocks.
    dropBlocks(pane);
    pane.blocksLive = false;
    pane.answered = false;
    pane.printed = "";
    if (pane.offered && pane.offered.shell !== pane.shown) hideOffer(pane);
    resetRecord(pane);
    resetTerm(term);
    const scheme = location.protocol === "https:" ? "wss:" : "ws:";
    const current = demo
      ? demo.connect(pane.shown)
      : new WebSocket(
          scheme +
            "//" +
            location.host +
            "/_terminal/ws?shell=" +
            encodeURIComponent(pane.shown) +
            "&rows=" +
            term.rows +
            "&cols=" +
            term.cols +
            (takeOver ? "" : "&takeover=0"),
        );
    pane.socket = current;
    // How much of the replay was shown before, which the server says first if any was.
    let answered = 0;
    current.binaryType = "arraybuffer";
    current.onopen = () => {
      if (pane.socket !== current) return;
      pane.retryDelay = 1000;
      // A login shell can take a while to read its profile.
      showStatus(pane, "Waiting for the shell...");
    };
    current.onmessage = (event) => {
      // Closing leaves what was already on its way, which is another shell's output now.
      if (pane.socket !== current) return;
      if (typeof event.data === "string") {
        const message = JSON.parse(event.data);
        if (message.type !== "replay")
          throw new Error("unknown terminal message " + message.type);
        answered = message.answered;
        return;
      }
      showStatus(pane, "");
      // The first message of output is the replay (Keeper.Attach); what follows is seen as it comes.
      const replay = !current.replayed;
      current.replayed = true;
      // After the replay, so that it lands at the end of what is on screen.
      const sending = Boolean(pane.pendingSend);
      const done = () => {
        if (replay && pane.socket === current) {
          // xterm.js follows output only while the view is at the bottom, and a late
          // scroll event for where its scroll bar stood partway through the replay can
          // leave the view there, off the bottom, for good.
          holdScroll(pane);
          pane.blocksLive = true;
          // A shell whose replay brought no marks needs no gutter.
          if (!pane.blocks.length) showBlockGutter(pane, false);
          refold(pane);
          updateSticky(pane);
          sayFellBehind(pane);
        }
        if (sending) deliverSend(pane);
      };
      const bytes = new Uint8Array(event.data);
      pane.queue.messages.push({
        bytes,
        at: 0,
        replay,
        answered: replay ? answered : 0,
        done,
      });
      if (!replay) {
        pane.queue.waiting += bytes.length;
        watchAddresses(pane, bytes);
      }
      giveOutput(pane);
      if (pane.queue.waiting > waitingLimit) fallBehind(pane);
    };
    current.onclose = (event) => {
      if (pane.socket !== current) return;
      pane.socket = null;
      settleSend(
        pane,
        event.code === closeTakenOver
          ? "Another browser tab is using this shell, so nothing was sent."
          : "The terminal lost its connection, so nothing was sent.",
      );
      if (event.code === closeTakenOver) {
        showStatus(pane, "Another tab has this terminal.", "Use it here", () =>
          connect(pane),
        );
      } else if (event.code === closeExited) {
        shellGone(pane, "The shell ended: " + event.reason + ".");
      } else if (event.code === closeNoShell) {
        shellGone(pane, "The shell has ended.");
      } else if (event.code === closeFailed) {
        showStatus(
          pane,
          "The shell could not be shown: " + event.reason,
          "Try again",
          () => connect(pane),
        );
      } else {
        reconnect(pane);
      }
    };
  };
  const show = (pane, id, takeOver = true) => {
    pane.shown = id;
    rememberLayout();
    renderTabs();
    connect(pane, takeOver);
    if (pane === focused) {
      pane.term.focus();
      explorerSoon(0);
    }
  };
  // startShell starts a shell at a pane's size, and returns it, or says why not there.
  // A directory given, as the Explorer gives one, is where the shell starts, still of the
  // terminal's project; the server refuses one that is not a directory rather than starting
  // the shell elsewhere.
  const startShell = async (pane, again, dir = "") => {
    showStatus(pane, "Starting a shell...");
    const serial = groupSerial;
    let response;
    try {
      const place = terminalPlace();
      placeOverride = "";
      response = await serverFetch(
        shellsPath +
          "?rows=" +
          pane.term.rows +
          "&cols=" +
          pane.term.cols +
          (place && "&" + place) +
          (dir && "&dir=" + encodeURIComponent(dir)),
        { method: "POST" },
      );
    } catch {}
    if (!response?.ok) {
      if (serial !== groupSerial) {
        const reason = response
          ? (await response.text()).trim() || "status " + response.status
          : "the server did not answer";
        showNote("The shell did not start: " + reason, 6000);
        return null;
      }
      await refusal(pane, response, "The shell did not start", again);
      return null;
    }
    const shell = await response.json();
    listSerial++;
    if (!shells.some((item) => item.id === shell.id))
      shells = [...shells, shell];
    if (serial !== groupSerial) {
      renderTabs();
      showNote(
        shellName(shell) + " started in the previous terminal group.",
        6000,
      );
      return null;
    }
    return shell;
  };
  const newShell = async (pane, dir = "") => {
    clearTimeout(pane.retryTimer);
    const shell = await startShell(pane, () => newShell(pane, dir), dir);
    if (shell) show(pane, shell.id);
  };
  // newSharedShell starts one of the state directory's own shells from a project's page.
  const newSharedShell = async (pane) => {
    clearTimeout(pane.retryTimer);
    placeOverride = sharedPlace();
    const shell = await startShell(pane, () => newSharedShell(pane));
    if (shell) show(pane, shell.id);
  };
  // addPane gives a new row in the layout its pane, which gets its screen once placed.
  const addPane = (row) => {
    row.pane = newPane();
    buildPane(row.pane);
    return row.pane;
  };
  // closePane takes a pane away and leaves its shell running, or gone if it has ended.
  const closePane = (pane) => {
    if (panes.length < 2 || !panes.includes(pane)) return;
    clearTimeout(pane.retryTimer);
    pane.whenVisible = null;
    pane.connectSerial++;
    const { socket } = pane;
    pane.socket = null;
    socket?.close();
    pane.queue = emptyQueue();
    settleSend(pane, "That pane closed, so nothing was sent.");
    pane.observer.disconnect();
    pane.term.dispose();
    pane.element.remove();
    const row = columns
      .flatMap((column) => column.rows)
      .find((item) => item.pane === pane);
    const neighbor = removeRow(columns, row);
    panes = readingOrder();
    if (focused === pane) {
      focused = neighbor.pane;
      focused.term.focus();
    }
    applyLayout();
    rememberLayout();
    renderTabs();
  };
  // withSplit is the layout after splitting a pane, with a row for the new one. Right makes
  // a column of the whole height, beside the pane's column; this goes no deeper.
  const withSplit = (pane, right) => {
    const layout = columns.map((column) => ({
      ...column,
      rows: column.rows.map((row) => ({ ...row })),
    }));
    const column = layout.find((item) =>
      item.rows.some((row) => row.pane === pane),
    );
    const row = column.rows.find((item) => item.pane === pane);
    if (right) {
      const added = { share: 1, pane: null };
      column.share /= 2;
      layout.splice(layout.indexOf(column) + 1, 0, {
        share: column.share,
        rows: [added],
      });
      return { layout, added };
    }
    const added = { share: row.share / 2, pane: null };
    row.share /= 2;
    column.rows.splice(column.rows.indexOf(row) + 1, 0, added);
    return { layout, added };
  };
  // A box of no size has not been laid out, which says nothing about the room.
  const hasRoom = (layout) => {
    const { width, height } = panesBox.getBoundingClientRect();
    if (!width || !height) return true;
    return layoutGeometry(layout, isStacked()).places.every(
      ({ box }) =>
        box.w * width >= minPaneWidth && box.h * height >= minPaneHeight,
    );
  };
  let splitting = false;
  // splitPane shows another shell beside this one, starting one if there is no other. Nothing
  // is started past the limit, and a pane appears only once it has something to show.
  const splitPane = async (right) => {
    if (splitting || panes.length >= maxPanes) return;
    const pane = focused;
    if (!hasRoom(withSplit(pane, right).layout)) {
      showBriefly(pane, "There is too little room to split this pane.");
      return;
    }
    const inGroup = shellsInView();
    const place = inGroup.findIndex((shell) => shell.id === pane.shown);
    const free = inGroup.filter((shell) => !paneShowing(shell.id));
    let shell =
      inGroup.slice(place + 1).find((item) => !paneShowing(item.id)) || free[0];
    if (!shell) {
      if (demo) {
        showBriefly(pane, "This demo has no other shell to show beside these.");
        return;
      }
      if (shellsHere().length >= groupLimit || shells.length >= shellLimit) {
        showBriefly(
          pane,
          "No more shells can start here, so there is nothing to split with.",
        );
        return;
      }
      splitting = true;
      shell = await startShell(pane, () => splitPane(right));
      splitting = false;
      if (!shell) return;
      showStatus(pane, "");
    }
    // The panes may have changed while the shell started, so this splits what is there now.
    if (!panes.includes(pane) || panes.length >= maxPanes) return;
    const { layout, added } = withSplit(pane, right);
    columns = layout;
    const opened = addPane(added);
    panes = readingOrder();
    focused = opened;
    applyLayout();
    // It fits itself on opening, and the others follow through their observers.
    openTerminal(opened);
    show(opened, shell.id);
  };
  // A pane's shell has ended. The screen stays if there is nothing to show instead,
  // and a new shell is a choice: it may have been the last thing wanted.
  const shellGone = async (pane, message) => {
    const before = shellsInView();
    const place = before.findIndex((shell) => shell.id === pane.shown);
    const gone = pane.shown;
    pane.shown = null;
    shells = shells.filter((shell) => shell.id !== gone);
    renderTabs();
    showStatus(pane, message, "New shell", () => newShell(pane));
    const { response, ok } = await refreshShells();
    if (!ok) {
      signInGone(pane, response);
      return;
    }
    if (pane.shown !== null || !panes.includes(pane)) return; // Someone chose meanwhile.
    const left = shellsInView().filter((shell) => !paneShowing(shell.id));
    const next = left[Math.min(Math.max(place, 0), left.length - 1)];
    if (next) show(pane, next.id, false);
    else closePane(pane); // The other panes have all there is. With none, this stays.
  };
  // followMovedShells lets go of a shell a pane shows that has moved to another project
  // out of this page's view since the list before, here or from another page: the pane
  // shows another shell of the view, closes if others show them all, or else says so, as
  // when a shell ends.
  const followMovedShells = (before) => {
    for (const pane of [...panes]) {
      const now = shells.find((shell) => shell.id === pane.shown);
      const was = before.find((shell) => shell.id === pane.shown);
      if (!now || !was || sameGroup(now, was) || inView(now)) continue;
      const message =
        "Shell " +
        was.number +
        " of " +
        projectName(was) +
        " moved to " +
        projectName(now) +
        ".";
      const left = shellsInView().filter((shell) => !paneShowing(shell.id));
      if (left.length) {
        show(pane, left[0].id, false);
        showNote(message, 4000);
      } else if (panes.length > 1) {
        closePane(pane);
        showNote(message, 4000);
      } else {
        const previous = pane.socket;
        pane.socket = null;
        previous?.close();
        pane.shown = null;
        rememberLayout();
        renderTabs();
        showStatus(pane, message, "New shell", () => newShell(pane));
      }
    }
  };
  const endShell = async (shell, refused = paneRefusal) => {
    if (
      !(await askToEnd(
        [shell],
        "End " +
          (shell.basedir && !sameGroup(shell, here)
            ? "shell " + shell.number + " of " + projectName(shell)
            : "shell " + shell.number),
      ))
    )
      return false;
    endingHere.add(shell.id);
    let response;
    try {
      response = await serverFetch(
        shellsPath + "/" + encodeURIComponent(shell.id),
        { method: "DELETE" },
      );
    } catch {}
    if (!response?.ok && response?.status !== 404) {
      await refused(response, "The shell did not end", () =>
        endShell(shell, refused),
      );
      return false;
    }
    // A shown shell's connection closes, which moves on to another.
    if (!paneShowing(shell.id)) await refreshShells();
    return true;
  };
  const noShellMessage = () =>
    (here.basedir
      ? "No shell for " + projectName(here) + "."
      : "No shell here.") + " Open the terminal to start one.";
  const settleSend = (pane, problem) => {
    if (!pane.pendingSend) return;
    const { resolve, timer } = pane.pendingSend;
    clearTimeout(timer);
    pane.pendingSend = null;
    resolve(problem);
  };
  // Several lines are safe only where the program takes them as pasted text; anywhere
  // else, each line break would run what came before it. Only the program knows, and it
  // says so by turning on bracketed paste.
  const pasteProblem = (pane, text) =>
    text.includes("\n") && !pane.term.modes.bracketedPasteMode
      ? "What is running in this tab would run each line, so nothing was sent."
      : null;
  const deliverSend = (pane) => {
    if (!pane.pendingSend) return;
    const problem = pasteProblem(pane, pane.pendingSend.text);
    if (!problem) {
      pane.term.paste(pane.pendingSend.text);
      pane.term.focus();
    }
    settleSend(pane, problem);
  };
  const awaitSend = (pane, text, resolve) => {
    pane.pendingSend = {
      text,
      resolve,
      timer: setTimeout(
        () =>
          settleSend(
            pane,
            "The terminal did not connect, so nothing was sent.",
          ),
        15000,
      ),
    };
  };
  const moveSend = (from, to) => {
    if (!from.pendingSend) return;
    const { text, resolve, timer } = from.pendingSend;
    clearTimeout(timer);
    from.pendingSend = null;
    awaitSend(to, text, resolve);
  };
  // restoreLayout brings back the panes this browser tab last had here, with a waiting
  // command going to the one that had focus, fitted before any of them connects.
  const restoreLayout = (pane, { layout, focused: wanted }, takeOver) => {
    const rows = layout.flatMap((column) => column.rows);
    const shellOf = new Map(rows.map((row) => [row, row.shell]));
    rows.forEach((row, place) => {
      if (place === 0) row.pane = pane;
      else addPane(row);
      delete row.shell;
    });
    columns = layout;
    panes = readingOrder();
    const chosen =
      rows.find((row) => shellOf.get(row) === wanted)?.pane || pane;
    if (chosen !== pane) moveSend(pane, chosen);
    focused = chosen;
    applyLayout();
    for (const opened of panes) if (!opened.term) openTerminal(opened);
    fitPanes();
    for (const row of rows) show(row.pane, shellOf.get(row), takeOver);
  };
  // begin shows what this browser tab last showed for this project, in the same panes, or
  // the project's first shell. It starts one only if someone asked.
  const begin = async (takeOver = true) => {
    const serial = ++beginSerial;
    const pane = focused;
    pane.whenVisible = null;
    showStatus(pane, "Connecting...");
    // Someone sending a command has not asked to take a shell from another browser tab.
    if (pane.pendingSend) takeOver = false;
    const listFailed = (response) => {
      settleSend(pane, "The shells could not be listed, so nothing was sent.");
      return refusal(pane, response, "The shells could not be listed", () =>
        begin(),
      );
    };
    let refused;
    try {
      refused = await refreshHere();
    } catch {
      if (serial === beginSerial) await listFailed();
      return;
    }
    if (serial !== beginSerial) return;
    if (refused) {
      await listFailed(refused);
      return;
    }
    groupPending = false;
    const { response, ok } = await refreshShells();
    if (serial !== beginSerial) return;
    if (!ok) {
      await listFailed(response);
      return;
    }
    const wantsNew = newAsked;
    const mayStart = startAsked;
    newAsked = startAsked = false;
    if (wantsNew) {
      await newShell(pane);
      return;
    }
    // Other panes are there only when this runs again on a panel in use.
    const others = panes.length > 1;
    const inGroup = shellsInView().filter(
      (item) => item.id === pane.shown || !paneShowing(item.id),
    );
    const saved = others
      ? null
      : carriedLayout(inGroup) || rememberedLayout(inGroup);
    const wanted = saved?.layout[0].rows[0].shell ?? rememberedShown();
    const shell = inGroup.find((item) => item.id === wanted) || inGroup[0];
    if (saved && saved.layout.flatMap((column) => column.rows).length > 1) {
      restoreLayout(pane, saved, takeOver);
    } else if (shell) show(pane, shell.id, takeOver);
    else if (others) closePane(pane);
    else if (mayStart) await newShell(pane);
    else {
      settleSend(pane, noShellMessage());
      renderTabs();
      panel.classList.add("terminal-empty");
      showStatus(
        pane,
        here.basedir
          ? "No shell for " + projectName(here) + " yet."
          : "No shell here yet.",
        "Start a shell",
        () => newShell(pane),
      );
    }
  };
  // Leave the old group's panes without overwriting their saved layout.
  const resetGroupPanes = () => {
    changingGroup = true;
    try {
      while (panes.length > 1) closePane(panes[panes.length - 1]);
      const pane = focused;
      clearTimeout(pane.retryTimer);
      pane.whenVisible = null;
      pane.connectSerial++;
      pane.waitingToOpen = false;
      const socket = pane.socket;
      pane.socket = null;
      socket?.close();
      pane.queue = emptyQueue();
      settleSend(pane, "The terminal's project changed, so nothing was sent.");
      pane.shown = null;
      if (pane.term) {
        const serial = pane.connectSerial;
        pane.term.write("", () => {
          if (serial !== pane.connectSerial) return;
          dropBlocks(pane);
          pane.blocksLive = false;
          resetRecord(pane);
          resetTerm(pane.term);
          showBlockGutter(pane, false);
        });
      }
    } finally {
      changingGroup = false;
    }
  };
  const switchGroup = (path, load = true) => {
    const next = groupPath(path);
    if (next === terminalPath) return;
    if (panel) rememberLayout();
    groupSerial++;
    beginSerial++;
    groupPending = true;
    resetGroupPanes();
    terminalPath = next;
    placeOverride = "";
    newAsked = startAsked = false;
    if (inWindow && !projectLinked) {
      try {
        history.replaceState(null, "", windowPath + next);
      } catch (error) {
        console.error(
          "The terminal window could not update its address:",
          error,
        );
        showNote("The terminal window could not update its address.", 6000);
      }
    }
    rememberTerminalContext();
    if (panel) {
      tabs.replaceChildren();
      sharedTabs.replaceChildren();
      sharedPart.hidden = true;
      ownLabel.hidden = true;
      tabsDrawn = "";
      add.disabled = true;
      updatePaneButtons();
      closeDropdown();
      refreshExplorer();
    }
    if (load && focused.term && !panel.hidden)
      begin().catch((error) => {
        console.error(error);
        showStatus(focused, "The terminal could not switch: " + error.message);
      });
  };
  const toggleProjectLink = () => {
    projectLinked = !projectLinked;
    updateProjectLinkButton();
    rememberTerminalContext();
    if (projectLinked && !inWindow) switchGroup(groupPath(pagePath()));
  };
  const reconnect = (pane) => {
    if (document.hidden) {
      showStatus(pane, "Disconnected.");
      pane.whenVisible = () => reconnect(pane);
      return;
    }
    showStatus(pane, "Reconnecting...");
    pane.retryTimer = setTimeout(async () => {
      // A refused WebSocket does not say why, so ask with a plain request. After
      // the server restarts the sign-in is gone, and retrying can never succeed.
      let response;
      try {
        response = await serverFetch("/_terminal/xterm-license.txt", {
          method: "HEAD",
        });
      } catch {}
      if (!panes.includes(pane) || signInGone(pane, response)) return;
      if (document.hidden) reconnect(pane);
      else if (response?.ok) connect(pane, false);
      else {
        pane.retryDelay = Math.min(pane.retryDelay * 2, 10000);
        reconnect(pane);
      }
    }, pane.retryDelay);
    pane.retryDelay = Math.min(pane.retryDelay * 2, 10000);
  };
  document.addEventListener("visibilitychange", () => {
    if (document.hidden) return;
    panes.forEach(sayFellBehind);
    const waiting = panes.filter((pane) => pane.whenVisible);
    if (waiting.length) waiting.forEach((pane) => pane.whenVisible());
    else refreshShells();
  });
  // The browser may keep a page being left, frozen, for Back, and its connections with it
  // for seconds. What a shell asked the terminal then would go to a page that cannot answer,
  // so the page lets go of its shells. Back here, it takes them as an opened page does.
  window.addEventListener("pagehide", () => {
    for (const pane of panes) {
      if (!pane.socket && !pane.waitingToOpen) continue;
      pane.connectSerial++;
      pane.waitingToOpen = false;
      const { socket } = pane;
      pane.socket = null;
      socket?.close();
      pane.queue = emptyQueue();
      settleSend(pane, "The page was left, so nothing was sent.");
      showStatus(pane, "Disconnected.");
      pane.letGo = true;
    }
  });
  window.addEventListener("pageshow", (event) => {
    if (!event.persisted) return;
    for (const pane of panes) {
      if (!pane.letGo) continue;
      pane.letGo = false;
      connect(pane);
    }
  });
  // percent writes a part of the panel for a style, and place sets where an element goes,
  // keeping half a handle clear of each edge that has a neighbor.
  const percent = (part) => Math.round(part * 1e6) / 1e4 + "%";
  const inset = (start, hasBefore) =>
    hasBefore ? "calc(" + percent(start) + " + 3px)" : percent(start);
  const span = (size, edges) =>
    edges ? "calc(" + percent(size) + " - " + edges * 3 + "px)" : percent(size);
  const place = (element, box, before, after) => {
    element.style.left = inset(box.x, before.x);
    element.style.top = inset(box.y, before.y);
    element.style.width = span(box.w, before.x + after.x);
    element.style.height = span(box.h, before.y + after.y);
  };
  const isStacked = () => {
    const { width } = panesBox.getBoundingClientRect();
    return width > 0 && width < stackedUnder;
  };
  // layoutGeometry works out where everything in a layout goes, as parts of the panes' box.
  const layoutGeometry = (layout, stacked) => {
    const places = [];
    const boundaries = [];
    let across = 0;
    layout.forEach((column, c) => {
      const lastColumn = c === layout.length - 1;
      let down = 0;
      column.rows.forEach((row, r) => {
        const lastRow = r === column.rows.length - 1;
        places.push({
          row,
          box: stacked
            ? {
                x: 0,
                y: across + down * column.share,
                w: 1,
                h: row.share * column.share,
              }
            : { x: across, y: down, w: column.share, h: row.share },
          before: stacked
            ? { x: 0, y: Number(c > 0 || r > 0) }
            : { x: Number(c > 0), y: Number(r > 0) },
          after: stacked
            ? { x: 0, y: Number(!lastColumn || !lastRow) }
            : { x: Number(!lastColumn), y: Number(!lastRow) },
        });
        if (!lastRow) {
          const scale = stacked ? column.share : 1;
          const start = (stacked ? across : 0) + down * scale;
          boundaries.push({
            a: row,
            b: column.rows[r + 1],
            horizontal: true,
            start,
            scale,
            at: start + row.share * scale,
            from: stacked ? 0 : across,
            size: stacked ? 1 : column.share,
          });
        }
        down += row.share;
      });
      if (!lastColumn) {
        boundaries.push({
          a: column,
          b: layout[c + 1],
          horizontal: stacked,
          start: across,
          scale: 1,
          at: across + column.share,
          from: 0,
          size: 1,
        });
      }
      across += column.share;
    });
    return { places, boundaries };
  };
  const updatePaneButtons = () => {
    const canSplit = panes.length < maxPanes && focused.shown !== null;
    splitRightButton.disabled = splitDownButton.disabled = !canSplit;
    closePaneButton.disabled = panes.length < 2;
    launchButton.disabled = focused.shown === null;
    viewerButton.disabled = focused.shown === null;
    if (editorButton) editorButton.disabled = focused.shown === null;
    dirsButton.disabled = focused.shown === null;
    commandsButton.disabled = focused.shown === null;
  };
  // applyLayout places the panes and the handles between them, by position alone: moving
  // a screen in the page, as columns of their own elements would need, would make
  // browsers forget its scrolling.
  const applyLayout = () => {
    laidStacked = isStacked();
    const { places, boundaries } = layoutGeometry(columns, laidStacked);
    for (const { row, box, before, after } of places) {
      place(row.pane.element, box, before, after);
      row.pane.element.classList.toggle(
        "terminal-pane-focused",
        row.pane === focused,
      );
    }
    panesBox.classList.toggle("terminal-panes-split", panes.length > 1);
    while (handles.length > boundaries.length) handles.pop().remove();
    boundaries.forEach((boundary, index) => {
      if (!handles[index]) {
        handles[index] = buildSplitHandle();
        panesBox.append(handles[index]);
      }
      const handle = handles[index];
      handle.boundary = boundary;
      handle.classList.toggle(
        "terminal-split-handle-rows",
        boundary.horizontal,
      );
      handle.setAttribute(
        "aria-orientation",
        boundary.horizontal ? "horizontal" : "vertical",
      );
      handle.setAttribute(
        "aria-valuenow",
        String(
          Math.round(
            (boundary.a.share / (boundary.a.share + boundary.b.share)) * 100,
          ),
        ),
      );
      const line = "calc(" + percent(boundary.at) + " - 3px)";
      handle.style.left = boundary.horizontal ? percent(boundary.from) : line;
      handle.style.top = boundary.horizontal ? line : percent(boundary.from);
      handle.style.width = boundary.horizontal ? percent(boundary.size) : "6px";
      handle.style.height = boundary.horizontal
        ? "6px"
        : percent(boundary.size);
    });
    updatePaneButtons();
  };
  // focusPane makes a pane the one the bar and sending act on, following where the keys go.
  const focusPane = (pane) => {
    focused = pane;
    applyLayout();
    rememberLayout();
    renderTabs();
    explorerSoon(0);
  };
  // moveBoundary gives one neighbor a share, and the other what is left of the two, leaving
  // neither under the smallest pane, unless the two have less room than that between them.
  const moveBoundary = ({ a, b, horizontal, scale }, share) => {
    const both = a.share + b.share;
    const { width, height } = panesBox.getBoundingClientRect();
    const room = (horizontal ? height : width) * scale;
    const smallest = room
      ? (horizontal ? minPaneHeight : minPaneWidth) / room
      : 0.05;
    const least = Math.min(smallest, both / 2);
    a.share = Math.max(least, Math.min(share, both - least));
    b.share = both - a.share;
    applyLayout();
  };
  const buildSplitHandle = () => {
    const handle = document.createElement("div");
    handle.className = "terminal-split-handle";
    handle.tabIndex = 0;
    handle.setAttribute("role", "separator");
    handle.setAttribute("aria-label", "Resize the panes");
    handle.onpointerdown = (event) => {
      event.preventDefault();
      handle.setPointerCapture?.(event.pointerId);
      holdResizes();
      handle.onpointermove = (move) => {
        const box = panesBox.getBoundingClientRect();
        const { boundary } = handle;
        const part = boundary.horizontal
          ? (move.clientY - box.top) / box.height
          : (move.clientX - box.left) / box.width;
        if (Number.isFinite(part))
          moveBoundary(boundary, (part - boundary.start) / boundary.scale);
      };
      handle.onpointerup = handle.onpointercancel = () => {
        handle.onpointermove =
          handle.onpointerup =
          handle.onpointercancel =
            null;
        rememberLayout();
        releaseResizes();
        focused.term.focus();
      };
    };
    handle.onkeydown = (event) => {
      const step = {
        ArrowLeft: -0.05,
        ArrowUp: -0.05,
        ArrowRight: 0.05,
        ArrowDown: 0.05,
      }[event.key];
      if (!step) return;
      event.preventDefault();
      moveBoundary(handle.boundary, handle.boundary.a.share + step);
      rememberLayout();
    };
    return handle;
  };
  // The Explorer: a tree of the files where the focused pane's shell is (with none, where a
  // new shell would start, while following), in a column at the
  // left of the panel's body, beside the panes wherever the panel is. It is open unless
  // someone closed it, which the browser remembers. While
  // Follow is on, its root is the shell's directory, looked up on the server; Up shows the
  // parent and turns Follow off. It lists only what a folder holds, a folder at a time, and
  // lists again with the panel's shells, shortly after Enter in the focused pane, and when
  // asked. Names are the server's: one that is not UTF-8 is shown but never named back.
  const explorerOpenKey = "rotari-terminal-explorer";
  const explorerWidthKey = "rotari-terminal-explorer-width";
  const explorerPathType = "application/x-rotari-explorer-path";
  const filesPath = "/_terminal/files";
  const explorerDefaultWidth = 260;
  const explorerMinWidth = 160;
  // The panes beside it keep at least this much, however wide it is dragged.
  const explorerPanesRoom = 200;
  const explorer = {
    open: false,
    follow: true,
    root: "", // The directory at the top of the tree.
    shellDir: "", // Where the focused pane's shell was when last asked.
    shellID: null,
    problem: "", // Why the tree shows nothing, such as a pane with no shell.
    expanded: new Set(),
    listings: new Map(), // A directory's answer: { entries, total } or { error }.
    selected: "",
    visible: [], // The rows shown, top to bottom, for the keys.
    serial: 0,
    soon: undefined,
    element: null,
    tree: null,
    title: null,
    where: null,
    footer: null,
    followButton: null,
    toggle: null,
    body: null,
    busy: "", // A change waiting for the server, said in the footer.
    progress: null, // How far an upload has come, from 0 to 1, for the footer's bar.
    clipboard: null, // { path, folder, cut } until pasted.
    dragging: "", // The path of a row being dragged.
    hoverTimer: undefined,
    hoverPath: "", // A closed folder held over while dragging.
  };
  try {
    explorer.open = localStorage.getItem(explorerOpenKey) !== "0";
  } catch {
    explorer.open = true;
  }
  const explorerIcons = {
    explorer: ["M1.5 3.5h4.5l1.5 1.5h6.5v8h-12.5z", "M1.5 6.5h12.5"],
    up: ["M8 13V3", "M4 7l4-4 4 4"],
    follow: [
      "M6.5 9.5l3-3",
      "M7 4.5l1.5-1.5a2.5 2.5 0 0 1 3.5 3.5L10.5 8",
      "M9 11.5L7.5 13A2.5 2.5 0 0 1 4 9.5L5.5 8",
    ],
    refresh: ["M13 8a5 5 0 1 1-1.5-3.5", "M13 2.5V5h-2.5"],
    // Folders closed into one: a box in front of another, with a minus, as editors draw it.
    collapse: [
      "M5.5 3.5V2.5h8v8h-1",
      { x: 2.5, y: 5.5, width: 8, height: 8, rx: 1 },
      "M4.5 9.5h4",
    ],
    send: ["M2.5 8h10", "M9 4.5L12.5 8 9 11.5"],
    open: [
      { x: 2, y: 2.5, width: 12, height: 11, rx: 1 },
      "M2 6h12",
      "M6 6v7.5",
    ],
    // Angle brackets, for an editor.
    editor: ["M6 4.5L2.5 8 6 11.5", "M10 4.5L13.5 8 10 11.5"],
    chevronRight: ["M6 4l4 4-4 4"],
    chevronDown: ["M4 6l4 4 4-4"],
    folder: ["M1.5 3.5h4.5l1.5 1.5h6.5v8h-12.5z"],
    file: ["M3.5 1.5h6l3 3v10h-9z", "M9.5 1.5v3h3"],
    newFile: ["M3.5 1.5h6l3 3v4", "M3.5 1.5v13h5", "M12 10.5v4", "M10 12.5h4"],
    newFolder: ["M8 12.5H1.5v-9h4.5l1.5 1.5h6.5v3", "M12 9.5v4", "M10 11.5h4"],
  };
  // fileCategories group file extensions for the Explorer's icon colours.
  const fileCategories = {
    table: ["csv", "tsv", "parquet"],
    image: ["png", "jpg", "jpeg", "gif", "svg", "webp"],
    text: ["log", "txt", "md"],
    structured: ["json", "yaml", "yml", "toml"],
    code: ["py", "go", "js", "ts", "sh", "c", "h", "cpp", "rs"],
    archive: ["zip", "gz", "tar", "tgz", "pt", "ckpt", "npy", "npz"],
  };
  const fileCategoryByExtension = new Map(
    Object.entries(fileCategories).flatMap(([category, extensions]) =>
      extensions.map((extension) => [extension, category]),
    ),
  );
  // window.fileCategory is shared with the application's artifact listings.
  const fileCategory = (window.fileCategory = (name) => {
    const dot = name.lastIndexOf(".");
    return dot > 0
      ? fileCategoryByExtension.get(name.slice(dot + 1).toLowerCase()) || ""
      : "";
  });
  const joinPath = (dir, name) => (dir === "/" ? "/" : dir + "/") + name;
  const parentOf = (path) => path.slice(0, path.lastIndexOf("/")) || "/";
  const baseName = (path) =>
    path === "/" ? "/" : path.slice(path.lastIndexOf("/") + 1);
  const under = (path, dir) =>
    path === dir || path.startsWith(dir === "/" ? "/" : dir + "/");
  // The path that goes into the shell: relative to where the shell is, when it is there,
  // so that it finishes a command typed there, and never with "..".
  const pathFromShell = (path) => {
    const dir = explorer.shellDir;
    if (!dir || !under(path, dir)) return path;
    if (path === dir) return ".";
    return path.slice(dir === "/" ? 1 : dir.length + 1);
  };
  const explorerShell = () =>
    shells.find((shell) => shell.id === focused.shown);
  const explorerShowing = () =>
    explorer.open && panel && !panel.hidden && !document.hidden;
  // A name as text, with each control character as an escape in a mark of its own, so
  // that a line break or an escape sequence in a name shows as what it is.
  const drawName = (target, name) => {
    let plain = "";
    const flush = () => {
      if (plain) target.append(plain);
      plain = "";
    };
    for (const character of name) {
      const code = character.codePointAt(0);
      if (code < 0x20 || (code >= 0x7f && code <= 0x9f)) {
        flush();
        const mark = document.createElement("span");
        mark.className = "terminal-explorer-escape";
        mark.textContent =
          { 9: "\\t", 10: "\\n", 13: "\\r" }[code] ||
          "\\x" + code.toString(16).padStart(2, "0");
        target.append(mark);
      } else plain += character;
    }
    flush();
  };
  const unnamedNote =
    "This name is not valid UTF-8, so the Explorer cannot open, send, or copy it.";
  const listDirectory = async (query) => {
    let response;
    try {
      response = await serverFetch(filesPath + "?" + query);
    } catch {
      return { error: "The server did not answer." };
    }
    if (response.status === 401 || response.status === 403)
      return {
        error: "Sign in again to use the terminal.",
        status: response.status,
      };
    if (!response.ok)
      return {
        error:
          ((await response.text()) || "").trim() || "Status " + response.status,
        status: response.status,
      };
    return response.json();
  };
  // refreshExplorer lists what the tree shows again: the root, looked up from the shell
  // while following, and each folder open in it. A folder that cannot be listed any more
  // closes. Answers that come after a newer refresh started are dropped.
  const refreshExplorer = async () => {
    if (!explorerShowing()) return;
    const serial = ++explorer.serial;
    const shell = explorerShell();
    explorer.shellID = shell?.id ?? null;
    explorer.problem = "";
    if (!shell) {
      explorer.shellDir = "";
      // With no shell to follow, Follow shows where a new shell would start.
      if (explorer.follow) {
        if (!here.dir) {
          explorer.problem = "This pane shows no shell.";
          renderExplorer();
          return;
        }
        if (here.dir !== explorer.root) moveExplorerRoot(here.dir);
      }
    } else if (explorer.follow) {
      const listed = await listDirectory(
        "shell=" + encodeURIComponent(shell.id),
      );
      if (serial !== explorer.serial) return;
      if (listed.error) {
        explorer.problem = listed.error;
        explorer.shellDir = "";
        renderExplorer();
        return;
      }
      explorer.shellDir = listed.dir;
      if (listed.dir !== explorer.root) moveExplorerRoot(listed.dir);
      explorer.listings.set(listed.dir, listed);
    } else {
      let preview;
      try {
        const response = await serverFetch(
          shellsPath + "/" + encodeURIComponent(shell.id) + "/preview",
        );
        if (response.ok) preview = await response.json();
      } catch {}
      if (serial !== explorer.serial) return;
      explorer.shellDir = preview?.cwd || "";
    }
    const wanted = (explorer.follow && shell ? [] : [explorer.root]).concat(
      [...explorer.expanded].filter((path) => under(path, explorer.root)),
    );
    const answers = await Promise.all(
      wanted.map((path) => listDirectory("path=" + encodeURIComponent(path))),
    );
    if (serial !== explorer.serial) return;
    wanted.forEach((path, index) => {
      const answer = answers[index];
      if (answer.error && path !== explorer.root) {
        explorer.expanded.delete(path);
        explorer.listings.delete(path);
      } else explorer.listings.set(path, answer);
    });
    renderExplorer();
  };
  const explorerSoon = (delay = 400) => {
    clearTimeout(explorer.soon);
    explorer.soon = setTimeout(() => refreshExplorer(), delay);
  };
  // moveExplorerRoot shows another directory at the top, keeping the folders open under it.
  const moveExplorerRoot = (dir) => {
    explorer.root = dir;
    for (const path of [...explorer.expanded])
      if (!under(path, dir) || path === dir) explorer.expanded.delete(path);
    for (const path of [...explorer.listings.keys()])
      if (!under(path, dir)) explorer.listings.delete(path);
    if (explorer.selected && !under(explorer.selected, dir))
      explorer.selected = "";
  };
  const setFollow = (follow) => {
    explorer.follow = follow;
    explorer.followButton?.setAttribute("aria-pressed", String(follow));
    refreshExplorer();
  };
  const explorerUp = () => {
    if (!explorer.root || explorer.root === "/") return;
    const parent = parentOf(explorer.root);
    const child = explorer.root;
    explorer.follow = false;
    explorer.followButton?.setAttribute("aria-pressed", "false");
    moveExplorerRoot(parent);
    explorer.expanded.add(child);
    explorer.selected = child;
    refreshExplorer();
  };
  const toggleFolder = (path) => {
    if (explorer.expanded.has(path)) explorer.expanded.delete(path);
    else explorer.expanded.add(path);
    renderExplorer();
    if (explorer.expanded.has(path) && !explorer.listings.has(path))
      listDirectory("path=" + encodeURIComponent(path)).then((answer) => {
        explorer.listings.set(path, answer);
        renderExplorer();
      });
  };
  const openShellInViewer = (shell) =>
    openTableViewer({ shell: shell.id }, shellName(shell));
  const openInViewer = (path) => {
    if (!demo) return openTableViewer({ path }, path);
    const href = demo.view(path);
    if (!href) showNote(path + " was not recorded in this demo.", 6000);
    else if (!window.openViewTab(href, "Table viewer"))
      window.open(href, "_blank", "noopener");
  };
  // openShellInEditor opens the directory a shell is in now.
  const openShellInEditor = async (id) => {
    const { cwd, cwd_error, error } = await fetchShellJSON(id, "preview");
    // A name that is not UTF-8 comes with U+FFFD in place of what it is.
    const problem =
      error ||
      cwd_error ||
      (!cwd && "it is not known") ||
      (cwd.includes("\ufffd") && "its name is not valid UTF-8");
    if (problem)
      showNote(
        "Cannot open the shell's directory in " +
          window.editorName() +
          ": " +
          problem,
        6000,
      );
    else window.openInEditor({ path: cwd, folder: true });
  };
  // openTableViewer opens the Table viewer on what the request names, a path or a running
  // shell, whose directory is pinned.
  const openTableViewer = async (request, named) => {
    // A browser tab opened only after the answer would be a pop-up to the browser, so it
    // opens now.
    const inTab = window.opensViewTabs();
    const tab = inTab ? null : window.open("about:blank", "_blank");
    if (tab) tab.opener = null;
    let response, answer;
    try {
      response = await serverFetch("/api/tableview-sources", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(request),
      });
      answer = await answerOf(response);
    } catch {}
    if (!response?.ok || !answer?.source) {
      tab?.close();
      showNote(
        "Cannot open " +
          named +
          " in the Table viewer: " +
          (answer?.error || "the server did not answer."),
        6000,
      );
      return;
    }
    const address =
      "/tableview/?source=" +
      encodeURIComponent(answer.source) +
      (answer.child ? "&child=" + encodeURIComponent(answer.child) : "");
    // An about:blank tab has no address of its own to resolve a relative one against.
    const full = new URL(address, location.href).href;
    if (inTab) window.openViewTab(full, "Table viewer");
    else if (tab) tab.location.href = full;
    else
      showNote("The browser blocked the new tab for the Table viewer.", 6000);
  };
  const sendExplorerPath = async (path) => {
    await window.sendToTerminalAndSay(pathFromShell(path), { word: true });
  };
  // copyText copies text and says so, naming it as said, or as itself, and says whether it
  // could.
  const copyText = async (text, said = text) => {
    try {
      if (navigator.clipboard?.writeText)
        await navigator.clipboard.writeText(text);
      else copyJobsValueFallback(text);
      showNote("Copied " + said, 2500);
      return true;
    } catch (error) {
      showNote("Copy failed: " + error.message, 6000);
      return false;
    }
  };
  // Programs copy with OSC 52: 52 ; SELECTION ; BASE64. Anything that prints can send it, so
  // it is off unless chosen, every copy is shown, and what asks for the clipboard (?) is never
  // answered. Only live output counts: a replay and a rewrite show old copies again.
  let programsCopy = false;
  try {
    programsCopy = localStorage.getItem(programsCopyKey) === "1";
  } catch {}
  const setProgramsCopy = (on) => {
    programsCopy = on;
    let kept = true;
    try {
      localStorage.setItem(programsCopyKey, on ? "1" : "0");
    } catch {
      kept = false;
    }
    showNote(
      (on
        ? "Programs in the terminal, also on hosts reached with ssh, can now replace what is on the clipboard. They cannot read it."
        : "Programs in the terminal can no longer copy.") +
        (kept
          ? ""
          : " The choice was not kept, as this browser does not let the page store it."),
      8000,
    );
    focused.term?.focus();
  };
  const programCopyLimit = 1024 * 1024;
  // programCopy reads an OSC 52: the text to copy, why there is none, or that it asks.
  const programCopy = (data) => {
    const at = data.indexOf(";");
    if (at < 0) return { problem: "it is not understood" };
    const selection = data.slice(0, at);
    const coded = data.slice(at + 1);
    if (coded === "?") return { asks: true };
    if (selection && !selection.includes("c"))
      return { problem: "it is not for the clipboard" };
    if (!coded) return { problem: "it has no text" };
    if (coded.length > Math.ceil(programCopyLimit / 3) * 4)
      return { problem: "it is longer than 1 MiB" };
    let text;
    try {
      if (!/^[A-Za-z0-9+/]+={0,2}$/.test(coded)) throw new Error();
      const bytes = Uint8Array.from(atob(coded), (each) => each.charCodeAt(0));
      text = new TextDecoder("utf-8", { fatal: true, ignoreBOM: true }).decode(
        bytes,
      );
    } catch {
      return { problem: "it is not UTF-8 text in base64" };
    }
    // Such as an escape sequence, which could do something where it is pasted.
    if (/[\0-\x08\x0b\x0c\x0e-\x1f\x7f-\x9f]/.test(text))
      return { problem: "it has control characters" };
    return { text };
  };
  let copySerial = 0;
  let toldOfCopies = false;
  const characters = (text) => {
    const count = [...text].length;
    return (
      count.toLocaleString("en-US") +
      (count === 1 ? " character" : " characters")
    );
  };
  // offerCopy leaves a copy that could not be made at once to a click.
  const offerCopy = (text) => {
    showNote("A program wants to copy " + characters(text) + ".", 0);
    clearTimeout(sendNoteTimer);
    const back = (act) => () => {
      act();
      focused.term?.focus();
    };
    sendNote.append(
      textButton(
        "Copy",
        back(() => copyText(text, characters(text))),
      ),
      textButton(
        "Dismiss",
        back(() => (sendNote.hidden = true)),
      ),
    );
  };
  const takeCopy = async (pane, text) => {
    const serial = ++copySerial;
    const here =
      pane === focused &&
      !panel.hidden &&
      !document.hidden &&
      document.hasFocus();
    if (!here || !navigator.clipboard?.writeText) {
      offerCopy(text);
      return;
    }
    let copied = true;
    try {
      await navigator.clipboard.writeText(text);
    } catch {
      copied = false;
    }
    // A later one has said what became of it.
    if (serial !== copySerial) return;
    if (copied) showNote("A program copied " + characters(text) + ".", 2500);
    else offerCopy(text);
  };
  const readProgramCopy = (pane, data) => {
    // What another shell left to parse is not this one's.
    if (!pane.blocksLive || pane.waitingToOpen) return true;
    const { text, problem, asks } = programCopy(data);
    if (asks) return true;
    if (!programsCopy) {
      if (!toldOfCopies && !document.hidden) {
        toldOfCopies = true;
        showNote(
          "A program tried to copy to the clipboard. Let programs copy, in the bar's Options, allows it.",
          8000,
        );
      }
    } else if (problem)
      showNote("A program's copy was not taken: " + problem + ".", 6000);
    else takeCopy(pane, text);
    return true;
  };
  // Recent directories: where the shells of the focused pane's group have been, and where
  // its project's recent runs started, or its workspace, from the shell's dirs. Choosing
  // one types cd and the quoted path into the pane without running it, and only while
  // the shell is at its prompt, so that it cannot land in vim or ssh. A row also shows in
  // the Explorer, opens a new tab there, or copies the path. A directory that is gone, or
  // whose name is not UTF-8, is shown but cannot be chosen, and a run that could not be
  // read says why.
  //
  // A dropdown, of directories or of commands, is a filter over a list of rows, moved
  // through with the arrow keys and chosen with Enter or a click; one is open at a time.
  let dropdown = null;
  let dropdownAnchor = null;
  const closeDropdown = (refocus = false) => {
    if (!dropdown) return;
    dropdown.remove();
    dropdown = null;
    dropdownAnchor = null;
    if (refocus) focused.term?.focus();
  };
  document.addEventListener("pointerdown", (event) => {
    if (
      dropdown &&
      !dropdown.contains(event.target) &&
      !dropdownAnchor?.contains(event.target)
    )
      closeDropdown();
  });
  // openDropdown opens one under anchor, or closes the one anchor opened. load gives what
  // it lists, or { error } to say failed and why; show draws what matches the filter's
  // lowercased text into the list, as rows of class terminal-dirs-row; choose is given the
  // row Enter chose. When what load gives names basedirs or projects, pulldowns of them sit
  // under the filter, at the ones it says, and choosing another calls load with
  // { basedir, project }: choosing a basedir names none of its projects, and so asks for
  // its own shells.
  const openDropdown = async (
    anchor,
    {
      label,
      items,
      className = "",
      hint = "Filter",
      load,
      show,
      choose,
      failed,
    },
  ) => {
    if (dropdown) {
      const again = dropdownAnchor === anchor;
      closeDropdown(again);
      if (again) return;
    }
    const box = makeElement("div", ("terminal-dirs " + className).trim());
    box.setAttribute("role", "dialog");
    box.setAttribute("aria-label", label);
    const filter = makeElement("input", "terminal-dirs-filter");
    filter.type = "search";
    filter.placeholder = hint;
    filter.setAttribute("aria-label", "Filter " + items);
    const list = makeElement("div", "terminal-dirs-list", "Loading...");
    list.setAttribute("role", "listbox");
    list.setAttribute("aria-label", items[0].toUpperCase() + items.slice(1));
    const pickerRow = makeElement("div", "terminal-dirs-pickers");
    const basedirPicker = makeElement("select", "terminal-dirs-project");
    basedirPicker.setAttribute("aria-label", "State directory of the " + items);
    const picker = makeElement("select", "terminal-dirs-project");
    picker.setAttribute("aria-label", "Project of the " + items);
    pickerRow.hidden = true;
    const pickers = [basedirPicker, picker];
    pickerRow.append(basedirPicker, picker);
    box.append(filter, pickerRow, list);
    dropdown = box;
    dropdownAnchor = anchor;
    document.body.append(box);
    // place puts the box under the anchor, or above it when the panel is at the bottom
    // and there is no room below, and keeps it within the page, so that its list scrolls
    // rather than runs off the screen. It is done again whenever the content changes.
    const place = () => {
      const near = anchor.getBoundingClientRect();
      box.style.maxHeight = "";
      const size = box.getBoundingClientRect();
      box.style.left =
        Math.max(0, Math.min(near.left, innerWidth - size.width)) + "px";
      const room = {
        below: innerHeight - near.bottom - 8,
        above: near.top - 8,
      };
      const below = size.height <= room.below || room.below >= room.above;
      const height = Math.min(size.height, below ? room.below : room.above);
      box.style.maxHeight = Math.max(height, 120) + "px";
      box.style.top =
        Math.max(0, below ? near.bottom : near.top - Math.max(height, 120)) +
        "px";
    };
    place();
    // The keys work from the start, so that Escape closes it while it loads or after a
    // refusal.
    let active = null;
    const rows = () => [...list.querySelectorAll(".terminal-dirs-row")];
    const choosable = () =>
      rows().filter((row) => row.getAttribute("aria-disabled") !== "true");
    const activate = (row) => {
      active = row;
      for (const other of rows())
        other.setAttribute("aria-selected", String(other === row));
      row?.scrollIntoView?.({ block: "nearest" });
    };
    box.onkeydown = (event) => {
      // The pulldown keeps its own arrow keys and Enter.
      if (pickers.includes(event.target) && event.key !== "Escape") return;
      const choices = choosable();
      const at = choices.indexOf(active);
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        event.preventDefault();
        if (!choices.length) return;
        const step = event.key === "ArrowDown" ? 1 : -1;
        activate(choices[(at + step + choices.length) % choices.length]);
      } else if (event.key === "Enter" && active) {
        event.preventDefault();
        choose(active);
      } else if (event.key === "Escape") {
        event.preventDefault();
        event.stopPropagation();
        closeDropdown(true);
      }
    };
    filter.focus();
    let loaded = await load();
    if (dropdown !== box) return;
    if (loaded.error) {
      list.textContent = failed + loaded.error;
      return;
    }
    const render = () => {
      list.replaceChildren();
      show(list, filter.value.trim().toLowerCase(), loaded);
      if (!list.childElementCount)
        list.append(
          makeElement("div", "terminal-dirs-empty", "Nothing matches."),
        );
      activate(choosable()[0] || null);
      place();
    };
    filter.oninput = render;
    // fillPickers sets the pulldowns to what was loaded: the basedirs when there is a
    // choice of them, and the projects, with the basedir's own shells first.
    const fillPickers = () => {
      const options = (select, entries) => {
        select.replaceChildren();
        for (const [value, text] of entries) {
          const option = makeElement("option", "", text);
          option.value = value;
          select.append(option);
        }
      };
      const basedirs = loaded.basedirs || [];
      options(
        basedirPicker,
        basedirs.map((entry) => [
          entry.id,
          (entry.parent ? entry.parent + "/" : "") +
            entry.name +
            (entry.missing ? " (missing)" : ""),
        ]),
      );
      basedirPicker.value = loaded.basedir;
      basedirPicker.hidden = basedirs.length < 2;
      pickerRow.hidden = basedirPicker.hidden && picker.hidden;
      options(picker, [
        ["", "(this basedir)"],
        ...(loaded.projects || []).map((name) => [name, name]),
      ]);
      picker.value = loaded.project;
      picker.hidden = !loaded.basedir;
      pickerRow.hidden = basedirPicker.hidden && picker.hidden;
    };
    // A request that a later choice overtakes is dropped, so that the last choice shows.
    let choices = 0;
    const pick = async (selection) => {
      const mine = ++choices;
      list.textContent = "Loading...";
      place();
      const next = await load(selection);
      if (dropdown !== box || mine !== choices) return;
      if (next.error) {
        list.textContent = failed + next.error;
        return;
      }
      loaded = next;
      fillPickers();
      render();
    };
    basedirPicker.onchange = () => pick({ basedir: basedirPicker.value });
    picker.onchange = () =>
      pick({ basedir: loaded.basedir, project: picker.value });
    fillPickers();
    render();
  };
  const shellURL = (id, name) =>
    shellsPath + "/" + encodeURIComponent(id) + "/" + name;
  // fetchShellJSON is a shell's dirs or preview, or the reason it could not be had.
  const fetchShellJSON = async (id, name, selection) => {
    let response;
    const query = new URLSearchParams();
    if (selection?.basedir !== undefined)
      query.set("basedir", selection.basedir);
    if (selection?.project !== undefined)
      query.set("project", selection.project);
    try {
      response = await serverFetch(
        shellURL(id, name) + (query.toString() ? "?" + query : ""),
      );
    } catch {}
    if (!response) return { error: "the server did not answer" };
    if (!response.ok) {
      const text = await response.text().catch(() => "");
      return { error: text.trim() || "HTTP " + response.status };
    }
    return response.json().catch(() => ({ error: "the answer was not JSON" }));
  };
  // dirSections are the dropdown's sections, each a heading and its rows.
  const dirSections = (answer) => {
    const when = (time) => (time ? new Date(time).toLocaleString() : "");
    const sections = [
      [
        "Recent",
        (answer.history || []).map((entry) => ({
          ...entry,
          detail: when(entry.entered_at),
        })),
        "No directories yet.",
      ],
    ];
    if (answer.runs_error)
      sections.push(["Runs", [{ error: answer.runs_error }], ""]);
    else if (answer.runs?.length)
      sections.push([
        "Runs",
        answer.runs.map((entry) => ({
          ...entry,
          detail:
            entry.run +
            (entry.started_at ? " · " + when(entry.started_at) : ""),
        })),
        "",
      ]);
    if (answer.workspace)
      sections.push(["Workspace", [{ ...answer.workspace, detail: "" }], ""]);
    return sections;
  };
  // whyNotDir is why a row cannot be chosen, or "".
  const whyNotDir = (entry) =>
    entry.error
      ? entry.error
      : entry.not_utf8
        ? "This name is not valid UTF-8, so it cannot be typed or copied."
        : entry.missing
          ? "Not on this host."
          : "";
  const openDirs = (anchor) => {
    const id = focused.shown;
    if (id === null) {
      closeDropdown();
      return;
    }
    openDropdown(anchor, {
      label: "Recent directories",
      items: "directories",
      load: (selection) => fetchShellJSON(id, "dirs", selection),
      failed: "Cannot list the directories: ",
      show: (list, wanted, answer) => {
        for (const [heading, entries, empty] of dirSections(answer)) {
          const shown = entries.filter(
            (entry) =>
              !wanted || (entry.dir || "").toLowerCase().includes(wanted),
          );
          if (!shown.length && (wanted || !empty)) continue;
          list.append(makeElement("div", "terminal-dirs-heading", heading));
          if (!shown.length)
            list.append(makeElement("div", "terminal-dirs-empty", empty));
          for (const entry of shown) list.append(dirRow(entry, id));
        }
      },
      choose: (row) => typeCd(id, row.dirEntry.dir),
    });
  };
  const dirRow = (entry, id) => {
    const row = makeElement("div", "terminal-dirs-row");
    row.setAttribute("role", "option");
    row.dirEntry = entry;
    const why = whyNotDir(entry);
    row.append(makeElement("span", "terminal-dirs-path", entry.dir || "—"));
    const detail = [entry.detail, why, entry.stat_error]
      .filter(Boolean)
      .join(" · ");
    if (detail) row.append(makeElement("span", "terminal-dirs-detail", detail));
    row.title = [entry.dir, why || entry.stat_error].filter(Boolean).join("\n");
    if (why) {
      row.setAttribute("aria-disabled", "true");
      // A directory that is gone can still be copied; a bad name or a run with no
      // directory has nothing to offer.
      if (!entry.missing || entry.not_utf8 || entry.error) return row;
    } else {
      row.onclick = (event) => {
        if (event.target.closest("button")) return;
        typeCd(id, entry.dir);
      };
    }
    const actions = makeElement("span", "terminal-dirs-actions");
    const action = (label, shapes, run) => {
      const button = explorerIconButton(label, shapes, (event) => {
        event.stopPropagation();
        run();
      });
      actions.append(button);
    };
    if (!why) {
      action("Show in the Explorer", explorerIcons.explorer, () =>
        showDirInExplorer(entry.dir),
      );
      action("Open in a new terminal tab", icons.newTab, () => {
        closeDropdown();
        newShell(focused, entry.dir);
      });
    }
    action("Copy the path", icons.copy, () => {
      closeDropdown(true);
      copyText(entry.dir);
    });
    row.append(actions);
    return row;
  };
  // typeAtPrompt types text into the focused pane, which shows shell id, once the shell is
  // known to be at its prompt, so that it cannot land in vim or ssh, and says why not
  // otherwise, naming the text as what.
  const typeAtPrompt = async (id, text, what) => {
    const preview = await fetchShellJSON(id, "preview");
    const notTyped = ", so " + what + " was not typed.";
    const refusal = preview.error
      ? "Cannot tell what runs in this shell (" + preview.error + ")" + notTyped
      : preview.command
        ? preview.command + " is running in this shell" + notTyped
        : preview.command_error
          ? "Cannot tell what runs in this shell (" +
            preview.command_error +
            ")" +
            notTyped
          : focused.shown !== id
            ? "This pane shows another shell now" + notTyped
            : "";
    if (refusal) {
      showNote(refusal, 6000);
      return;
    }
    await window.sendToTerminalAndSay(text);
  };
  // typeCd types cd and the directory into the focused pane, at the shell's prompt.
  const typeCd = async (id, dir) => {
    closeDropdown();
    await typeAtPrompt(id, "cd " + shellWord(dir), "cd");
  };
  const showDirInExplorer = (dir) => {
    closeDropdown();
    explorer.follow = false;
    explorer.followButton?.setAttribute("aria-pressed", "false");
    moveExplorerRoot(dir);
    if (explorer.open) refreshExplorer();
    else setExplorerOpen(true);
  };
  // Links in a shell's output: run IDs, job IDs, and paths. The page picks out words of
  // their forms and the server answers which of them name something, so that a git hash
  // that looks like a job ID stays text. A run or job takes the page there, or opens a new
  // tab with Ctrl or Cmd; a directory opens in the Explorer, and a file in the Table
  // viewer. Answers are kept per shell: a run or job for the page's life, anything else
  // for a few seconds, since files come and go and the shell moves.
  const linkForms = [
    /\b[0-9]{8}-[0-9]{6}-[0-9a-f]{8}\b/g,
    /\b[0-9a-f]{9}(?:-[0-9]+)?\b/g,
    /[^\s"'`<>()[\]{},;|]*\/[^\s"'`<>()[\]{},;|]*/g,
  ];
  // A path with a line, and column, as compilers and grep -n print it, which may have no
  // slash; what follows another colon, as grep's text does, is not of it.
  const linkPositionForm =
    /(?<![^\s"'`<>()[\]{},;|])[^\s"'`<>()[\]{},;|:]+:[0-9]+(?::[0-9]+)?(?![^\s"'`<>()[\]{},;|:.!?])/g;
  // A path as a Python traceback says it, which may hold spaces.
  const linkTracebackForm = /\bFile "([^"]+)", line ([0-9]+)/g;
  // The server's limit on candidates in one request.
  const linkAskLimit = 64;
  const linkAnswerLife = 5000;
  const linkAnswers = new Map();
  let linksFailedNoted = false;
  // linkCandidates are the words of a line that may be links, where they are in it. A
  // traceback's is asked as PATH:LINE, whatever it is written as.
  const linkCandidates = (text) => {
    const found = new Map();
    for (const match of text.matchAll(linkTracebackForm)) {
      const start = match.index + 'File "'.length;
      const end = match.index + match[0].length;
      found.set(start + ":" + (end - start), {
        text: match[1] + ":" + match[2],
        start,
        end,
      });
    }
    for (const match of text.matchAll(linkPositionForm))
      if (!match[0].startsWith("//"))
        found.set(match.index + ":" + match[0].length, {
          text: match[0],
          start: match.index,
          end: match.index + match[0].length,
        });
    for (const form of linkForms) {
      for (const match of text.matchAll(form)) {
        // A full stop, comma, or colon after a word ends the sentence, not the path.
        const word = match[0].replace(/[.,:;!?]+$/, "");
        if (!word || word.includes("://") || /^\/+$/.test(word)) continue;
        const start = match.index;
        found.set(start + ":" + word.length, {
          text: word,
          start,
          end: start + word.length,
        });
      }
    }
    return [...found.values()];
  };
  // A job's log finds paths as a shell's output does (web_app_logs.js), and neither runs
  // nor jobs.
  window.outputPathCandidates = (text) =>
    linkCandidates(text).filter((candidate) =>
      /\/|:[0-9]+$/.test(candidate.text),
    );
  // askLinks is what the server says each text is, null for none, or null altogether when
  // it could not be asked. place is where the command that printed them ran, as the shell
  // said it (OSC 7): relative paths are resolved there, none at all when it could not be
  // read, and where the shell is now when no shell said.
  const askLinks = async (id, asked, place = null) => {
    const texts = place?.unknown
      ? asked.filter((text) => !relativePath(text))
      : asked;
    const now = Date.now();
    const where = place ? place.dir + "\n" + place.host : "";
    const key = (text) => id + "\n" + where + "\n" + text;
    const unknown = texts
      .filter((text) => !(linkAnswers.get(key(text))?.until > now))
      .slice(0, linkAskLimit);
    if (unknown.length) {
      let answer;
      try {
        const response = await serverFetch(shellURL(id, "links"), {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            candidates: unknown,
            ...(place && !place.unknown ? { dir: place.dir } : {}),
            ...(place?.host ? { host: place.host } : {}),
          }),
        });
        answer = response.ok ? await response.json() : null;
      } catch {}
      if (!answer) {
        if (!linksFailedNoted) {
          linksFailedNoted = true;
          showNote(
            "The server did not say which words in the terminal are links, so none are shown.",
            6000,
          );
        }
        return null;
      }
      const asked = Date.now();
      for (const text of unknown)
        linkAnswers.set(key(text), {
          link: null,
          until: asked + linkAnswerLife,
        });
      for (const link of answer.links || [])
        linkAnswers.set(key(link.text), {
          link,
          until:
            link.kind === "run" || link.kind === "job"
              ? Infinity
              : asked + linkAnswerLife,
        });
    }
    const answers = new Map(
      texts.map((text) => [text, linkAnswers.get(key(text))?.link || null]),
    );
    return asked.map((text) => answers.get(text) || null);
  };
  // relativePath says whether a candidate would be read as a path relative to a directory:
  // not a run's or job's ID, and not starting at /.
  const relativePath = (text) =>
    !linkForms
      .slice(0, 2)
      .some((form) => new RegExp("^" + form.source + "$").test(text)) &&
    (text.includes("/") || /:[0-9]+$/.test(text)) &&
    !text.startsWith("/");
  // fileURL reads file://HOST/PATH, with the path percent-encoded, as shells say their
  // directory (OSC 7) and programs link a file (OSC 8): the host and the path, or null
  // when the path does not decode to an absolute one in UTF-8.
  const fileURL = (data) => {
    const found = /^file:\/\/([^/]*)(\/.*)$/i.exec(data);
    if (!found) return null;
    try {
      const bytes = [];
      const raw = found[2];
      for (let i = 0; i < raw.length; i++) {
        if (
          raw[i] === "%" &&
          /^[0-9A-Fa-f]{2}$/.test(raw.slice(i + 1, i + 3))
        ) {
          bytes.push(parseInt(raw.slice(i + 1, i + 3), 16));
          i += 2;
        } else if (raw.charCodeAt(i) < 128) bytes.push(raw.charCodeAt(i));
        else return null;
      }
      const path = new TextDecoder("utf-8", { fatal: true }).decode(
        new Uint8Array(bytes),
      );
      return path.startsWith("/") ? { host: found[1], path } : null;
    } catch {
      return null;
    }
  };
  // readDirMark keeps the directory a shell says at its prompt (OSC 7), for the block
  // that prompt starts. One that does not decode is kept as unknown, so that later
  // output is not read against an older directory.
  const readDirMark = (pane, data) => {
    const found = fileURL(data);
    pane.place = found
      ? { dir: found.path, host: found.host }
      : { dir: "", host: "", unknown: true };
    return true;
  };
  // joinedLine is a line of the screen with the lines it wraps onto, and the cell of each
  // character, so that a link may run across the wrap.
  const joinedLine = (term, y) => {
    const buffer = term.buffer.active;
    let first = y - 1;
    while (first > 0 && buffer.getLine(first)?.isWrapped) first--;
    let text = "";
    const cells = [];
    for (let row = first; ; row++) {
      const line = buffer.getLine(row);
      if (!line || (row > first && !line.isWrapped)) break;
      for (let x = 0; x < line.length; x++) {
        const cell = line.getCell(x);
        // The second half of a wide character has no text of its own.
        if (!cell || cell.getWidth() === 0) continue;
        const chars = cell.getChars() || " ";
        for (let i = 0; i < chars.length; i++)
          cells.push({ x: x + 1, y: row + 1 });
        text += chars;
      }
    }
    return { text, cells };
  };
  const linkTitle = (link) =>
    ({
      run:
        "Open this run of " +
        link.project +
        "; Ctrl- or Cmd-click opens a new tab",
      job:
        "Open this job of " +
        link.project +
        "; Ctrl- or Cmd-click opens a new tab",
      dir: demo
        ? "Show " + link.path + " in the Explorer; right-click for more"
        : "Open a new terminal tab in " + link.path + "; right-click for more",
      file: "Open " + link.path + " in the Table viewer; right-click for more",
    })[link.kind] || "";
  const followOutputLink = (link, event) => {
    // A directory opens a shell there, which leaves the Explorer following the shell.
    if (link.kind === "dir" && demo) showDirInExplorer(link.path);
    else if (link.kind === "dir") newShell(focused, link.path);
    else if (link.kind === "file") openInViewer(link.path);
    else if (event?.ctrlKey || event?.metaKey)
      window.open(
        demo ? demo.href(link.link) : link.link,
        "_blank",
        "noopener",
      );
    else goToPage(link.link);
  };
  // Ports: a program on the server's host that listens on a port opens through rotari
  // web itself, at a name of its own (port_relay.go), so that nothing is forwarded by hand.
  // Only a page at localhost, there or through ssh -L, can lead the browser to that name.
  const portsPath = "/_terminal/ports";
  const loopbackName = /^(localhost|127(\.[0-9]+){3}|0\.0\.0\.0|\[::1?\])$/;
  const portsOpenHere =
    location.protocol === "http:" && loopbackName.test(location.hostname);
  // askPorts is the server's answer, or the reason it could not be had. With an action it
  // is a request to find, open, add, edit, or remove, and the list without one.
  const askPorts = (action, body) =>
    askServer(portsPath + (action ? "/" + action : ""), action && body);
  const askServer = async (path, body) => {
    let response;
    try {
      response = await serverFetch(
        path,
        body
          ? {
              method: "POST",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify(body),
            }
          : undefined,
      );
    } catch {}
    if (!response) return { error: "the server did not answer" };
    if (!response.ok) {
      const text = await response.text().catch(() => "");
      return { error: text.trim() || "HTTP " + response.status };
    }
    if (response.status === 204) return {};
    return response.json().catch(() => ({ error: "the answer was not JSON" }));
  };
  // openPort opens { port }, { port, id } of a job, or { address } in a tab of the Web UI (web_views.js), or in a
  // browser tab where Settings or the click's modifier says so. A browser tab gets no hold
  // on this page, and opens before the server is asked, since a browser may block one that
  // opens later than the click. say shows why it could not. ask gets the server's answer.
  // It returns whether it opened.
  const openPort = async (
    wanted,
    event,
    say = (message) => showNote(message, 8000),
    ask = () => askPorts("open", wanted),
  ) => {
    const within =
      window.opensViewTabs() &&
      !(event?.ctrlKey || event?.metaKey || event?.shiftKey);
    const tab = within ? null : window.open("about:blank", "_blank");
    if (tab) tab.opener = null;
    const answer = await ask();
    if (answer.error) {
      tab?.close();
      say("Could not open it: " + answer.error);
      return false;
    }
    refreshPortCount();
    for (const pane of panes)
      if (!answer.id && pane.offered?.port === answer.port) hideOffer(pane);
    if (within)
      window.openViewTab(answer.tab, answer.name || "Port " + answer.port);
    else if (tab) tab.location.replace(answer.url);
    else {
      say(
        "The browser blocked the new tab. Allow pop-ups for this page, then open port " +
          answer.port +
          " again.",
      );
      return false;
    }
    return true;
  };
  // A job's log opens what its address names (web_app_logs.js), on the job's host.
  window.openLogAddress = (wanted, event, say) =>
    openPort(wanted, event, say, () =>
      askServer("/api/log-addresses/open", wanted),
    );
  const httpAddress = (uri) => {
    try {
      const address = new URL(uri);
      return address.protocol === "http:" ? address : null;
    } catch {
      return null;
    }
  };
  // openWebAddress opens a web address from a shell's output in a new tab, which gets no
  // hold on this page. One of the server's own host opens through rotari, as this browser
  // could not reach it. It asks first, since any program may print an address, except for
  // one of this host whose text is what was clicked: a link's text (OSC 8) may hide where
  // it goes.
  const openWebAddress = async (uri, event, hidden = false) => {
    const address = portsOpenHere ? httpAddress(uri) : null;
    const own =
      address !== null &&
      (loopbackName.test(address.hostname) ||
        Boolean((await askPorts("find", { addresses: [uri] })).ports?.length));
    if (own && !hidden) await openPort({ address: uri }, event);
    else if (confirm("Open this address in a new tab?\n\n" + uri)) {
      if (own) await openPort({ address: uri }, event);
      else window.open(uri, "_blank", "noopener");
    }
  };
  // An address with a port, as a program prints where it listens. What is typed or printed
  // is only a hint: the server says whether a program of this user answers there.
  const printedAddress =
    /http:\/\/(?:\[[0-9A-Fa-f:]+\]|[A-Za-z0-9._-]+):[0-9]{1,5}(?![0-9])(?:[/?#][^\s"'`<>()[\]{}|\\^]*)?/gi;
  // Colours and links (OSC 8) in the middle of an address are not of it.
  const escapeSequence =
    /\x1b(?:\[[0-9:;<=>?]*[ -/]*[@-~]|\][^\x07\x1b]*(?:\x07|\x1b\\))/g;
  const printedScanLimit = 64 * 1024;
  const printedLineLimit = 2048;
  // A program may print its address before it listens, or take a while to load.
  const findDelays = [300, 2000, 6000];
  const findPause = 10000;
  const findPending = 16;
  const askedAddresses = new Map();
  const offeredPorts = new Set();
  let finding = 0;
  // watchAddresses looks for addresses in output as it comes, a whole line at a time, and
  // offers to open one that this host answers.
  const watchAddresses = (pane, bytes) => {
    if (!portsOpenHere) return;
    const text =
      (pane.printed || "") +
      new TextDecoder("latin1").decode(bytes.slice(-printedScanLimit));
    const end = text.lastIndexOf("\n") + 1;
    pane.printed = text.slice(end).slice(-printedLineLimit);
    const lines = text.slice(0, end);
    if (!/http/i.test(lines)) return;
    // The longest address of a port says the most, such as a token.
    const wanted = new Map();
    for (const match of lines
      .replace(escapeSequence, "")
      .matchAll(printedAddress)) {
      const uri = match[0].replace(/[.,:;!?]+$/, "");
      const host = httpAddress(uri)?.host;
      if (host && uri.length > (wanted.get(host)?.length || 0))
        wanted.set(host, uri);
    }
    const now = Date.now();
    for (const uri of wanted.values()) {
      if (finding >= findPending) return;
      if (now - (askedAddresses.get(uri) ?? -Infinity) < findPause) continue;
      askedAddresses.set(uri, now);
      findPort(pane, pane.shown, uri);
    }
    for (const [uri, asked] of askedAddresses)
      if (now - asked >= findPause) askedAddresses.delete(uri);
  };
  const findPort = async (pane, id, uri) => {
    finding++;
    try {
      for (const delay of findDelays) {
        await new Promise((resolve) => setTimeout(resolve, delay));
        const found = (await askPorts("find", { addresses: [uri] })).ports?.[0];
        if (!found) continue;
        if (pane.shown === id) offerPort(pane, found);
        return;
      }
    } finally {
      finding--;
    }
  };
  // offerPort says beside the terminal that a port can be opened, once for each start of
  // its program.
  const offerPort = (pane, found) => {
    const start = found.port + ":" + found.pid;
    if (pane.offered?.port === found.port) {
      // The same port again, at an address that says more.
      if (found.address.length > pane.offered.address.length)
        pane.offered.address = found.address;
      return;
    }
    if (offeredPorts.has(start)) return;
    offeredPorts.add(start);
    const offered = {
      port: found.port,
      address: found.address,
      shell: pane.shown,
    };
    pane.offered = offered;
    const open = textButton("Open", (event) =>
      openPort({ address: offered.address }, event),
    );
    const dismiss = explorerIconButton("Dismiss", icons.endShell, () => {
      hideOffer(pane);
      pane.term?.focus();
    });
    pane.offer.replaceChildren(
      makeElement(
        "span",
        "terminal-port-text",
        "Port " +
          found.port +
          (found.program ? " (" + found.program + ")" : "") +
          " is listening",
      ),
      open,
      dismiss,
    );
    pane.offer.hidden = false;
  };
  const hideOffer = (pane) => {
    pane.offered = null;
    pane.offer.hidden = true;
    pane.offer.replaceChildren();
  };
  // The top bar's Ports button says how many of the listed ports run, looked up again while
  // the page is seen. The terminal's own window has no top bar, and no count.
  const portCountInterval = 10000;
  const refreshPortCount = async () => {
    if (document.getElementById("ports-button"))
      showPortCount(await askPorts());
  };
  const showPortCount = (answer) => {
    const button = document.getElementById("ports-button");
    if (!button) return;
    button.textContent = answer.error
      ? "Ports (?)"
      : "Ports (" +
        ((answer.ports || []).filter((port) => port.state === "running")
          .length +
          (answer.job_ports || []).filter((port) => port.state === "connected")
            .length) +
        ")";
    button.title = answer.error
      ? "Cannot list the ports: " + answer.error
      : "Ports of the server's host, and of jobs, to open in this browser";
  };
  const portDetail = (port) =>
    ({
      running: port.program || "",
      stopped: port.program ? "last: " + port.program : "",
      unavailable: "another user is using this port",
    })[port.state] || "";
  // showPorts is the list of ports, kept as they are now while it is open: to open one, to
  // add one that runs or not, and to change its name and the path opened there.
  const portListInterval = 3000;
  window.showPorts = () => {
    if (document.getElementById("ports-dialog")) return;
    const dialog = makeElement("dialog", "ports-dialog");
    dialog.id = "ports-dialog";
    dialog.setAttribute("aria-label", "Ports");
    const problem = makeElement("div", "ports-problem");
    problem.setAttribute("role", "alert");
    const say = (message) => (problem.textContent = message);
    const note = makeElement("p", "ports-note");
    const list = makeElement("div", "ports-list");
    const form = makeElement("form", "ports-form");
    form.hidden = true;
    const addButton = textButton("Add port", () => showForm(null));
    const head = makeElement("div", "ports-head");
    head.append(
      makeElement("strong", "", "Ports"),
      addButton,
      textButton("Close", () => dialog.close()),
    );
    dialog.append(head, note, form, problem, list);

    // showForm asks for a new port, or with one for what can change about it.
    const showForm = (port) => {
      say("");
      const field = (label, value, options) => {
        const input = Object.assign(document.createElement("input"), {
          type: "text",
          autocomplete: "off",
          spellcheck: false,
          value,
          ...options,
        });
        const holder = makeElement("label", "", label);
        holder.append(input);
        return { holder, input };
      };
      const number = field("Port", port ? String(port.port) : "", {
        name: "port",
        inputMode: "numeric",
        pattern: "[0-9]{1,5}",
        required: true,
        disabled: Boolean(port),
        placeholder: "8000",
      });
      const name = field("Name", port?.name || "", {
        name: "name",
        maxLength: 100,
        placeholder: "optional",
      });
      const path = field("Path", port?.path || "", {
        name: "path",
        placeholder: "/",
      });
      const save = makeElement("button", "", port ? "Save" : "Add");
      save.type = "submit";
      form.replaceChildren(
        number.holder,
        name.holder,
        path.holder,
        save,
        textButton("Cancel", () => hideForm(port)),
      );
      form.onsubmit = async (event) => {
        event.preventDefault();
        say("");
        save.disabled = true;
        const answer = await askPorts(port ? "edit" : "add", {
          port: Number(number.input.value),
          name: name.input.value,
          path: path.input.value,
        });
        save.disabled = false;
        if (answer.error) {
          say("Could not save it: " + answer.error);
          return;
        }
        hideForm(port);
        await refresh();
      };
      form.hidden = false;
      (port ? name : number).input.focus();
    };
    const rowButton = (port, action) =>
      list.querySelector(
        '[data-port="' + port + '"][data-port-action="' + action + '"]',
      );
    const hideForm = (port) => {
      form.hidden = true;
      form.replaceChildren();
      say("");
      ((port && rowButton(port.port, "Edit")) || addButton).focus();
    };

    const portRow = (port, unavailable) => {
      const row = makeElement("tr", "ports-row");
      const cell = (text, className) => {
        const made = makeElement("td", className, text);
        made.title = text;
        row.append(made);
      };
      cell(String(port.port), "ports-number");
      cell(port.name || "", "ports-name");
      cell(port.state, "ports-state ports-" + port.state);
      cell(portDetail(port), "ports-program");
      cell(port.path || "/", "ports-path");
      const action = (text, onclick) => {
        const button = textButton(text, onclick);
        button.dataset.port = port.port;
        button.dataset.portAction = text;
        button.setAttribute("aria-label", text + " port " + port.port);
        return button;
      };
      const open = action("Open", (event) => {
        say("");
        openPort({ port: port.port }, event, say);
      });
      open.disabled = unavailable || port.state !== "running";
      const actions = makeElement("td", "ports-actions");
      actions.append(
        open,
        action("Edit", () => showForm(port)),
        action("Remove", async () => {
          say("");
          const answer = await askPorts("remove", { port: port.port });
          if (answer.error) say("Could not remove it: " + answer.error);
          await refresh();
          if (!dialog.contains(document.activeElement)) addButton.focus();
        }),
      );
      row.append(actions);
      return row;
    };
    // A job's port on another host, opened from its log, ends with the job.
    const jobPortRow = (port) => {
      const row = makeElement("tr", "ports-row ports-job");
      const cell = (text, className, title = text) => {
        const made = makeElement("td", className, text);
        made.title = title;
        row.append(made);
      };
      const connected = port.state === "connected";
      cell(String(port.port), "ports-number");
      cell(port.job, "ports-name", port.project_name + " / " + port.run_id);
      cell(port.state, "ports-state" + (connected ? " ports-running" : ""));
      cell("job on " + port.host, "ports-program");
      cell(port.path || "/", "ports-path");
      const target = { port: port.port, id: port.id };
      const action = (text, onclick) => {
        const button = textButton(text, onclick);
        button.dataset.port = port.port + "-" + port.id;
        button.dataset.portAction = text;
        button.setAttribute(
          "aria-label",
          text + " port " + port.port + " of " + port.job,
        );
        return button;
      };
      const actions = makeElement("td", "ports-actions");
      if (connected)
        actions.append(
          action("Open", (event) => {
            say("");
            openPort(target, event, say);
          }),
        );
      actions.append(
        action(connected ? "Disconnect" : "Remove", async () => {
          say("");
          const answer = await askPorts("remove", target);
          if (answer.error) say("Could not remove it: " + answer.error);
          await refresh();
          if (!dialog.contains(document.activeElement)) addButton.focus();
        }),
      );
      row.append(actions);
      return row;
    };
    // The rows are drawn again only when something changed, with the focus kept.
    let shown = "";
    const show = (answer) => {
      const now = JSON.stringify(answer);
      if (now === shown) return;
      shown = now;
      note.textContent = answer.error
        ? "Cannot list the ports: " + answer.error
        : answer.unavailable || "";
      const held = list.contains(document.activeElement)
        ? document.activeElement.dataset
        : null;
      const ports = answer.ports || [];
      const jobPorts = answer.job_ports || [];
      if (answer.error) list.replaceChildren();
      else if (!ports.length && !jobPorts.length)
        list.replaceChildren(
          makeElement(
            "p",
            "ports-empty",
            "No port yet. Add one, or click an address that a program prints in the terminal or in a job's log.",
          ),
        );
      else {
        const table = makeElement("table", "ports-table");
        const heading = document.createElement("tr");
        for (const text of ["Port", "Name", "Status", "Program", "Path", ""])
          heading.append(makeElement("th", "", text));
        table.createTHead().append(heading);
        table
          .createTBody()
          .append(
            ...ports.map((port) => portRow(port, Boolean(answer.unavailable))),
            ...jobPorts.map(jobPortRow),
          );
        list.replaceChildren(table);
      }
      if (held) rowButton(held.port, held.portAction)?.focus();
    };
    // An answer that a later question has overtaken is not shown.
    let asked = 0;
    const refresh = async () => {
      const serial = ++asked;
      const answer = await askPorts();
      if (serial !== asked || !dialog.isConnected) return;
      showPortCount(answer);
      show(answer);
    };
    const timer = setInterval(() => {
      if (!document.hidden) refresh();
    }, portListInterval);
    dialog.addEventListener("close", () => {
      clearInterval(timer);
      dialog.remove();
    });
    // A click beside the dialog closes it, unless something is being typed in it.
    dialog.addEventListener("click", (event) => {
      if (event.target === dialog && form.hidden) dialog.close();
    });
    document.body.append(dialog);
    dialog.showModal();
    addButton.focus();
    refresh();
  };
  // addressLink says what a link a program printed with OSC 8 opens: a web address, a
  // file: path the server finds on this host (a "dir" or "file" link, as a printed path
  // is), or nothing, with a note saying why.
  const addressLink = async (pane, uri) => {
    const scheme = /^([A-Za-z][A-Za-z0-9+.-]*):/.exec(uri)?.[1].toLowerCase();
    if (scheme === "http" || scheme === "https")
      return { kind: "address", uri, web: true };
    if (scheme !== "file")
      return {
        kind: "address",
        uri,
        note:
          (scheme ? "A " + scheme + ": link" : "This link") +
          " does not open here; right-click to copy its address.",
      };
    const file = fileURL(uri);
    if (!file)
      return {
        kind: "address",
        uri,
        note: "The path in " + uri + " could not be read.",
      };
    const id = pane.shown;
    const answers =
      id === null
        ? null
        : await askLinks(id, [file.path], { dir: "/", host: file.host });
    const found = answers?.[0];
    if (found?.kind === "dir" || found?.kind === "file")
      return { ...found, uri };
    return {
      kind: "address",
      uri,
      note: answers
        ? file.path +
          (file.host ? " on " + file.host : "") +
          " is not a file or folder on this computer."
        : "Could not check " + file.path + " on the server.",
    };
  };
  const addressTitle = (link) =>
    link.web
      ? "Open " + link.uri + " in a new tab; right-click for more"
      : link.note || linkTitle(link) || link.uri;
  // osc8Links handles the links programs print with OSC 8, which xterm.js finds and
  // draws itself, for a pane.
  const osc8Links = (pane) => ({
    allowNonHttpProtocols: true,
    activate: async (event, uri) => {
      const link = await addressLink(pane, uri);
      if (link.web) openWebAddress(uri, event, true);
      else if (link.kind === "address") showNote(link.note, 6000);
      else followOutputLink(link, event);
    },
    // The title says the address at once, and what it opens once the server has said.
    hover: (_, uri) => {
      const asked = { kind: "address", uri };
      pane.hoveredLink = asked;
      pane.viewport.title = uri;
      addressLink(pane, uri).then((link) => {
        if (pane.hoveredLink !== asked) return;
        pane.hoveredLink = link;
        pane.viewport.title = addressTitle(link);
      });
    },
    leave: (_, uri) => {
      if (pane.hoveredLink?.uri === uri) pane.hoveredLink = null;
      pane.viewport.removeAttribute("title");
    },
  });
  // outputLinkProvider gives xterm.js the links on a line of a pane, as the pointer
  // reaches it.
  const outputLinkProvider = (pane) => ({
    provideLinks(y, callback) {
      const id = pane.shown;
      if (id === null || !pane.term) {
        callback(undefined);
        return;
      }
      // The command line being typed is for moving in and copying, not for following.
      const typing = commandLine(pane);
      if (typing && y - 1 >= typing.start.y && y - 1 <= typing.last) {
        callback(undefined);
        return;
      }
      const { text, cells } = joinedLine(pane.term, y);
      const found = linkCandidates(text).filter((candidate) =>
        cells
          .slice(candidate.start, candidate.end)
          .some((cell) => cell.y === y),
      );
      if (!found.length) {
        callback(undefined);
        return;
      }
      const texts = [...new Set(found.map((candidate) => candidate.text))];
      askLinks(id, texts, placeAt(pane, y - 1)).then((answers) => {
        if (!answers || pane.shown !== id) {
          callback(undefined);
          return;
        }
        const linked = found
          .map((candidate) => ({
            candidate,
            link: answers[texts.indexOf(candidate.text)],
          }))
          .filter((item) => item.link);
        // A longer link holds a shorter one, as a path holds a run ID.
        const size = (item) => item.candidate.end - item.candidate.start;
        const kept = linked.filter(
          (item) =>
            !linked.some(
              (other) =>
                other.candidate.start <= item.candidate.start &&
                other.candidate.end >= item.candidate.end &&
                size(other) > size(item),
            ),
        );
        callback(
          kept.length
            ? kept.map(({ candidate, link }) => ({
                range: {
                  start: cells[candidate.start],
                  end: cells[candidate.end - 1],
                },
                text: candidate.text,
                decorations: { pointerCursor: true, underline: true },
                activate: (event) => followOutputLink(link, event),
                hover: () => {
                  pane.hoveredLink = link;
                  pane.viewport.title = linkTitle(link);
                },
                leave: () => {
                  if (pane.hoveredLink === link) pane.hoveredLink = null;
                  pane.viewport.removeAttribute("title");
                },
              }))
            : undefined,
        );
      });
    },
  });
  const rowOf = (path) =>
    [...(explorer.tree?.children || [])].find(
      (row) => row.explorerPath === path,
    );
  const selectRow = (path, focus = true) => {
    explorer.selected = path;
    for (const row of explorer.tree.children) {
      if (!row.explorerPath) continue;
      const selected = row.explorerPath === path;
      row.setAttribute("aria-selected", String(selected));
      row.tabIndex = selected ? 0 : -1;
    }
    if (focus) rowOf(path)?.focus();
  };
  const explorerIconButton = (label, shapes, onclick) => {
    const button = document.createElement("button");
    button.type = "button";
    button.setAttribute("aria-label", label);
    button.title = label;
    drawIcon(button, shapes);
    button.onclick = onclick;
    return button;
  };
  const explorerNoteRow = (level, text, className, button) => {
    const row = document.createElement("div");
    row.className = "terminal-explorer-note " + (className || "");
    row.style.setProperty("--level", String(level));
    row.append(text);
    if (button) row.append(" ", button);
    return row;
  };
  const explorerRow = (entry, dir, level) => {
    const path = joinPath(dir, entry.name);
    const folder =
      entry.kind === "dir" ||
      (entry.kind === "symlink" && entry.target_kind === "dir");
    const named = !entry.not_utf8;
    const open = folder && explorer.expanded.has(path);
    const row = document.createElement("div");
    row.className = "terminal-explorer-row";
    row.explorerPath = path;
    row.setAttribute("role", "treeitem");
    row.setAttribute("aria-level", String(level + 1));
    if (folder) row.setAttribute("aria-expanded", String(open));
    row.setAttribute("aria-selected", String(explorer.selected === path));
    row.tabIndex = explorer.selected === path ? 0 : -1;
    row.style.setProperty("--level", String(level));
    const chevron = document.createElement("span");
    chevron.className = "terminal-explorer-chevron";
    if (folder)
      drawIcon(
        chevron,
        open ? explorerIcons.chevronDown : explorerIcons.chevronRight,
      );
    const icon = document.createElement("span");
    icon.className = "terminal-explorer-kind";
    drawIcon(icon, folder ? explorerIcons.folder : explorerIcons.file);
    const category = folder ? "dir" : fileCategory(entry.name);
    if (category) icon.dataset.category = category;
    const name = document.createElement("span");
    name.className = "terminal-explorer-name";
    drawName(name, entry.name);
    row.append(chevron, icon, name);
    if (entry.kind === "symlink") {
      row.classList.add("terminal-explorer-link");
      const target = document.createElement("span");
      target.className = "terminal-explorer-target";
      target.append("→ ");
      drawName(target, entry.target || "?");
      if (entry.target_kind === "missing") target.append(" (missing)");
      row.append(target);
    }
    if (!named) {
      row.classList.add("terminal-explorer-unnamed");
      row.title = unnamedNote;
    } else {
      row.title = path;
      const actions = document.createElement("span");
      actions.className = "terminal-explorer-actions";
      const send = explorerIconButton(
        "Send the path to the terminal",
        explorerIcons.send,
        (event) => {
          event.stopPropagation();
          sendExplorerPath(path);
        },
      );
      const view = explorerIconButton(
        "Open in the Table viewer",
        explorerIcons.open,
        (event) => {
          event.stopPropagation();
          openInViewer(path);
        },
      );
      const launch = explorerIconButton("Launch...", icons.launch, (event) => {
        event.stopPropagation();
        openPathLaunchDialog(path, folder);
      });
      const buttons = demo ? (demo.view(path) ? [view] : []) : [send, view];
      if (!demo && window.editorAvailable()) {
        const edit = explorerIconButton(
          "Open in editor",
          explorerIcons.editor,
          (event) => {
            event.stopPropagation();
            window.openInEditor({ path, folder });
          },
        );
        edit.classList.add("editor-action");
        window.labelEditorAction(edit, { label: "Open", title: "Open" });
        buttons.push(edit);
      }
      if (!demo) buttons.push(launch);
      for (const button of buttons) button.tabIndex = -1;
      actions.append(...buttons);
      row.append(actions);
      row.draggable = !demo;
      row.ondragstart = (event) => {
        event.dataTransfer.setData(explorerPathType, path);
        event.dataTransfer.setData("text/plain", path);
        // Copied into a pane as its path, moved within the tree.
        event.dataTransfer.effectAllowed = "copyMove";
        explorer.dragging = path;
        // Dragged out of the browser, it downloads, where the browser knows how.
        const saved = folder ? baseName(path) + ".zip" : baseName(path);
        if (!saved.includes(":"))
          event.dataTransfer.setData(
            "DownloadURL",
            (folder ? "application/zip" : "application/octet-stream") +
              ":" +
              saved +
              ":" +
              new URL(downloadPath(path), location.href).href,
          );
      };
      row.ondragend = () => {
        explorer.dragging = "";
        clearDragMarks();
      };
      takesDrops(row, folder ? path : dir, folder && !open);
      if (explorer.clipboard?.cut && explorer.clipboard.path === path)
        row.classList.add("terminal-explorer-cut");
    }
    row.onclick = () => {
      selectRow(path);
      if (folder && named) toggleFolder(path);
    };
    row.ondblclick = () => {
      if (!folder && named) openInViewer(path);
    };
    row.oncontextmenu = (event) => {
      selectRow(path);
      if (!named) {
        event.preventDefault();
        showNote(unnamedNote, 6000);
        return;
      }
      openPanelMenu(event, pathChoices(path, folder));
    };
    explorer.visible.push({ path, folder, named, parent: dir, level });
    return row;
  };
  // Changes to files: each is one request to the server, which refuses, with the reason,
  // anything that would replace what exists; a refusal shows as a note, and the tree is
  // listed again afterwards either way. Names are asked with prompt and deletions and
  // moves by dragging confirmed with confirm, as the panel does for its tabs and shells.
  // The clipboard is the Explorer's own: what was cut or copied, until pasted.
  const explorerHoverOpen = 700;
  const changeFiles = async (op, body) => {
    let response;
    try {
      response = await serverFetch(filesPath + "/" + op, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(body),
      });
    } catch {}
    if (response?.ok) return (await response.json()).path;
    const reason = response
      ? ((await response.text()) || "").trim() || "status " + response.status
      : "the server did not answer";
    return { error: reason };
  };
  // explorerChange runs one change, says why it failed if it did, and lists the tree again,
  // selecting what the change made and opening the folder it went into.
  const explorerChange = async (what, op, body, into) => {
    explorer.busy = what + "...";
    renderExplorer();
    const done = await changeFiles(op, body);
    explorer.busy = "";
    if (typeof done !== "string") {
      showNote(what + " failed: " + done.error, 6000);
      renderExplorer();
      await refreshExplorer();
      return null;
    }
    if (into && into !== explorer.root) explorer.expanded.add(into);
    if (op !== "delete") explorer.selected = done;
    await refreshExplorer();
    return done;
  };
  // Where something new or pasted goes: the selected folder, a selected file's folder, or
  // the top of the tree.
  const explorerTarget = () => {
    const row = explorer.visible.find(
      (item) => item.path === explorer.selected,
    );
    if (!row) return explorer.root;
    return row.folder ? row.path : row.parent;
  };
  const newExplorerItem = async (op, into = explorerTarget()) => {
    if (!into) return;
    const kind = op === "mkdir" ? "folder" : "file";
    const name = prompt("Name of the new " + kind + " in " + into + ":", "");
    if (!name) return;
    await explorerChange(
      "Making " + name,
      op,
      { path: joinPath(into, name) },
      into,
    );
  };
  const renameExplorerItem = async (path) => {
    const name = prompt("New name for " + path + ":", baseName(path));
    if (!name || name === baseName(path)) return;
    await explorerChange("Renaming " + baseName(path), "move", {
      from: path,
      to: joinPath(parentOf(path), name),
    });
  };
  const deleteExplorerItem = async (path, folder) => {
    let question = "Delete " + path + "? This cannot be undone.";
    if (folder) {
      // One listing, for how much it holds directly; its depth is not walked.
      const listed = await listDirectory("path=" + encodeURIComponent(path));
      const held = listed.error
        ? "what it holds"
        : listed.total === 1
          ? "the 1 entry in it"
          : "the " + listed.total + " entries in it";
      question =
        "Delete the folder " +
        path +
        ", " +
        held +
        ", and everything below? This cannot be undone.";
    }
    if (!confirm(question)) return;
    if (explorer.clipboard && under(explorer.clipboard.path, path))
      explorer.clipboard = null;
    await explorerChange("Deleting " + baseName(path), "delete", { path });
  };
  const setExplorerClipboard = (path, folder, cut) => {
    explorer.clipboard = { path, folder, cut };
    renderExplorer();
    showNote(
      (cut ? "Cut " : "Copied ") + path + ". Paste it into a folder.",
      2500,
    );
  };
  const pasteExplorerItem = async (into = explorerTarget()) => {
    const held = explorer.clipboard;
    if (!held || !into) return;
    const to = joinPath(into, baseName(held.path));
    if (held.cut) {
      const moved = await explorerChange(
        "Moving " + baseName(held.path),
        "move",
        { from: held.path, to },
        into,
      );
      if (moved) explorer.clipboard = null;
      renderExplorer();
      return;
    }
    await explorerChange(
      "Copying " + baseName(held.path),
      "copy",
      { from: held.path, to, unique: parentOf(held.path) === into },
      into,
    );
  };
  // moveByDrag moves what was dragged into a folder, after asking.
  const moveByDrag = async (path, into) => {
    if (!movableInto(path, into)) return;
    if (!confirm("Move " + path + " into " + into + "?")) return;
    await explorerChange(
      "Moving " + baseName(path),
      "move",
      { from: path, to: joinPath(into, baseName(path)) },
      into,
    );
  };
  // A folder can take what is dragged unless it is already there, or is it or below it.
  const movableInto = (path, into) =>
    Boolean(path && into) && parentOf(path) !== into && !under(into, path);
  const clearDragMarks = () => {
    clearTimeout(explorer.hoverTimer);
    explorer.hoverTimer = undefined;
    explorer.hoverPath = "";
    for (const marked of explorer.tree?.querySelectorAll(
      ".terminal-explorer-drop",
    ) || [])
      marked.classList.remove("terminal-explorer-drop");
    explorer.tree?.classList.remove("terminal-explorer-drop");
  };
  // takesDrops lets a row, or the tree's empty part, take a row dragged within the tree:
  // a folder takes it, a file's row gives it to its folder, and a closed folder held over
  // opens after a moment.
  // Files dragged in from outside the page, as from the desktop, rather than a row.
  const carriesFiles = (event) =>
    !explorer.dragging &&
    [...(event.dataTransfer?.types || [])].includes("Files");
  const takesDrops = (element, folder, closedFolder) => {
    if (demo) return;
    // The tree's own folder is its top, which moves with the shell.
    const target = () => (typeof folder === "function" ? folder() : folder);
    const fromTree = (event) =>
      element !== explorer.tree || event.target === explorer.tree;
    element.addEventListener("dragover", (event) => {
      const into = target();
      if (!fromTree(event) || !into) return;
      const files = carriesFiles(event);
      if (!files && !movableInto(explorer.dragging, into)) return;
      event.preventDefault();
      event.stopPropagation();
      if (event.dataTransfer)
        event.dataTransfer.dropEffect = files ? "copy" : "move";
      if (!element.classList.contains("terminal-explorer-drop")) {
        clearDragMarks();
        element.classList.add("terminal-explorer-drop");
      }
      if (closedFolder && explorer.hoverPath !== into) {
        explorer.hoverPath = into;
        explorer.hoverTimer = setTimeout(() => {
          if (explorer.hoverPath === into && !explorer.expanded.has(into))
            toggleFolder(into);
        }, explorerHoverOpen);
      }
    });
    element.addEventListener("dragleave", (event) => {
      const into = target();
      if (event.target === element) {
        element.classList.remove("terminal-explorer-drop");
        if (explorer.hoverPath === into) {
          clearTimeout(explorer.hoverTimer);
          explorer.hoverPath = "";
        }
      }
    });
    element.addEventListener("drop", (event) => {
      if (!fromTree(event)) return;
      const files = carriesFiles(event);
      if (!files && !explorer.dragging) return;
      event.preventDefault();
      event.stopPropagation();
      clearDragMarks();
      if (files) {
        uploadDropped(event.dataTransfer, target());
        return;
      }
      const path = explorer.dragging;
      explorer.dragging = "";
      moveByDrag(path, target());
    });
  };
  // Downloads and uploads. A folder downloads as a zip the server writes as it reads, and
  // a file as it is; the browser shows the progress. Uploads go one file at a time, each
  // refused rather than replacing a file of its name.
  const downloadPath = (path) =>
    filesPath + "/download?path=" + encodeURIComponent(path);
  const downloadExplorerItem = (path) => {
    const link = document.createElement("a");
    link.href = downloadPath(path);
    link.download = "";
    document.body.append(link);
    link.click();
    link.remove();
  };
  // sendUpload posts one file, saying how much has gone as it goes, which fetch cannot.
  // It answers the status and text, or null when the connection failed.
  const sendUpload = (address, file, progress) =>
    new Promise((resolve) => {
      const request = new XMLHttpRequest();
      request.open("POST", address);
      request.setRequestHeader("Content-Type", "application/octet-stream");
      request.upload.onprogress = (event) => {
        if (event.lengthComputable) progress(event.loaded, event.total);
      };
      request.onload = () =>
        resolve({
          ok: request.status >= 200 && request.status < 300,
          status: request.status,
          text: request.responseText,
        });
      request.onerror = request.onabort = () => resolve(null);
      request.send(file);
    });
  // showExplorerBusy says in the footer what waits, with a bar for how far it has come,
  // without drawing the tree again for each step.
  const showExplorerBusy = (text, done) => {
    explorer.busy = text;
    explorer.progress = done;
    if (!explorer.footer) return;
    explorer.footer.replaceChildren(text);
    if (done !== null && done !== undefined) {
      const bar = document.createElement("progress");
      bar.className = "terminal-explorer-progress";
      bar.max = 1;
      bar.value = done;
      explorer.footer.append(bar);
    }
    explorer.footer.title = text;
  };
  const uploadFiles = async (files, into) => {
    if (!files.length || !into) return;
    const failed = [];
    for (const [index, file] of files.entries()) {
      const which =
        "Uploading " +
        file.name +
        (files.length > 1 ? ", " + (index + 1) + " of " + files.length : "");
      showExplorerBusy(which + "...", 0);
      const answer = await sendUpload(
        filesPath +
          "/upload?dir=" +
          encodeURIComponent(into) +
          "&name=" +
          encodeURIComponent(file.name),
        file,
        (sent, total) =>
          showExplorerBusy(
            which +
              ": " +
              Math.floor((sent / total) * 100) +
              "% (" +
              formatBytes(sent) +
              " of " +
              formatBytes(total) +
              ")",
            sent / total,
          ),
      );
      if (!answer?.ok)
        failed.push(
          file.name +
            ": " +
            (answer
              ? (answer.text || "").trim() || "status " + answer.status
              : "the server did not answer"),
        );
    }
    explorer.progress = null;
    explorer.busy = "";
    const uploaded = files.length - failed.length;
    if (failed.length)
      showNote(
        (uploaded
          ? "Uploaded " + uploaded + " of " + files.length + ". "
          : "") +
          "Not uploaded: " +
          failed.join("; "),
        8000,
      );
    else
      showNote(
        "Uploaded " +
          (files.length === 1 ? files[0].name : files.length + " files") +
          " to " +
          into +
          ".",
        2500,
      );
    if (into !== explorer.root) explorer.expanded.add(into);
    await refreshExplorer();
  };
  // A dropped folder is not uploaded: only the files dropped with it are.
  const uploadDropped = (transfer, into) => {
    const folders = new Set(
      [...(transfer.items || [])]
        .map((item) => item.webkitGetAsEntry?.())
        .filter((entry) => entry?.isDirectory)
        .map((entry) => entry.name),
    );
    const files = [...(transfer.files || [])].filter(
      (file) => !folders.has(file.name),
    );
    if (folders.size)
      showNote(
        "Folders are not uploaded: " +
          [...folders].join(", ") +
          (files.length ? ". The files are." : "."),
        6000,
      );
    uploadFiles(files, into);
  };
  const chooseUploads = (into) => {
    const chooser = document.createElement("input");
    chooser.type = "file";
    chooser.multiple = true;
    chooser.hidden = true;
    chooser.onchange = () => {
      const files = [...chooser.files];
      chooser.remove();
      uploadFiles(files, into);
    };
    document.body.append(chooser);
    chooser.click();
  };
  // pathChoices is the menu of a file or folder, an Explorer row's or a link's in a shell's
  // output, which adds Show in the Explorer.
  const pathChoices = (path, folder, fromLink = null) => {
    const show = [
      "Show in the Explorer",
      () => showDirInExplorer(folder ? path : parentOf(path)),
      true,
    ];
    const copies = [
      ["Copy the path", () => copyText(path), true],
      [
        "Copy the path from here",
        () => copyText(pathFromShell(path)),
        Boolean(explorer.shellDir) && under(path, explorer.shellDir),
      ],
    ];
    if (demo)
      return [
        [
          "Open in the Table viewer",
          () => openInViewer(path),
          Boolean(demo.view(path)),
        ],
        ...(fromLink ? [show] : []),
        ...copies,
      ];
    return [
      ["Open in the Table viewer", () => openInViewer(path), true],
      ...(window.editorOffered()
        ? [
            [
              "Open in " +
                window.editorName() +
                (fromLink?.line ? " at line " + fromLink.line : ""),
              () =>
                window.openInEditor({
                  path,
                  folder,
                  line: fromLink?.line,
                  column: fromLink?.column,
                }),
              true,
            ],
          ]
        : []),
      ["Launch...", () => openPathLaunchDialog(path, folder), true],
      // A file's folder, as editors open a terminal for a file.
      [
        "Open in a new terminal tab",
        () => newShell(focused, folder ? path : parentOf(path)),
        true,
      ],
      ...(fromLink ? [show] : []),
      ["Send the path to the terminal", () => sendExplorerPath(path), true],
      ["Download", () => downloadExplorerItem(path), true],
      ["Upload...", () => chooseUploads(folder ? path : parentOf(path)), true],
      ...explorerChangeChoices(path, folder),
      ...copies,
    ];
  };
  // The menu of a row's changes, after its other choices.
  const explorerChangeChoices = (path, folder) => [
    [
      "New File...",
      () => newExplorerItem("create", folder ? path : parentOf(path)),
      true,
    ],
    [
      "New Folder...",
      () => newExplorerItem("mkdir", folder ? path : parentOf(path)),
      true,
    ],
    ["Cut", () => setExplorerClipboard(path, folder, true), true],
    ["Copy", () => setExplorerClipboard(path, folder, false), !folder],
    [
      "Paste",
      () => pasteExplorerItem(folder ? path : parentOf(path)),
      Boolean(explorer.clipboard),
    ],
    ["Rename...", () => renameExplorerItem(path), true],
    ["Delete...", () => deleteExplorerItem(path, folder), true],
  ];
  // drawEntries puts a directory's rows into the tree, and below each open folder its own.
  const drawEntries = (dir, level, rows) => {
    const listing = explorer.listings.get(dir);
    if (!listing) {
      rows.push(
        explorerNoteRow(level, "Listing...", "terminal-explorer-waiting"),
      );
      return;
    }
    if (listing.error) {
      rows.push(
        explorerNoteRow(level, listing.error, "terminal-explorer-problem"),
      );
      return;
    }
    if (!listing.entries.length)
      rows.push(explorerNoteRow(level, "Empty", "terminal-explorer-waiting"));
    for (const entry of listing.entries) {
      const row = explorerRow(entry, dir, level);
      rows.push(row);
      if (row.getAttribute("aria-expanded") === "true")
        drawEntries(row.explorerPath, level + 1, rows);
    }
    if (listing.total > listing.entries.length) {
      const more = document.createElement("button");
      more.type = "button";
      more.className = "terminal-explorer-more";
      more.textContent = "Open in the Table viewer";
      more.onclick = () => openInViewer(dir);
      rows.push(
        explorerNoteRow(
          level,
          listing.entries.length + " of " + listing.total + " shown.",
          "terminal-explorer-truncated",
          more,
        ),
      );
    }
  };
  const renderExplorer = () => {
    if (!explorer.element) return;
    const hadFocus = explorer.tree.contains(document.activeElement);
    // Replacing the rows resets the scroll, and focusing a row scrolls to it.
    const scrollTop = explorer.tree.scrollTop;
    explorer.visible = [];
    const shell = explorerShell();
    const label = shell ? shellName(shell) : "";
    explorer.title.textContent = explorer.root
      ? baseName(explorer.root)
      : "Explorer";
    explorer.where.textContent = explorer.root;
    explorer.where.title = explorer.root;
    const rows = [];
    if (explorer.problem)
      rows.push(
        explorerNoteRow(0, explorer.problem, "terminal-explorer-problem"),
      );
    else if (explorer.root) drawEntries(explorer.root, 0, rows);
    explorer.tree.replaceChildren(...rows);
    if (!explorer.visible.some((row) => row.path === explorer.selected))
      explorer.selected = "";
    const first = explorer.tree.querySelector('[role="treeitem"]');
    if (!explorer.selected && first) first.tabIndex = 0;
    explorer.tree.scrollTop = scrollTop;
    if (hadFocus)
      (rowOf(explorer.selected) || first)?.focus({ preventScroll: true });
    explorer.footer.replaceChildren();
    if (explorer.busy) showExplorerBusy(explorer.busy, explorer.progress);
    else if (!shell)
      explorer.footer.append(
        explorer.follow && explorer.root === here.dir
          ? "This pane shows no shell · a new one starts here"
          : "This pane shows no shell.",
      );
    else if (explorer.follow) explorer.footer.append("Following " + label);
    else {
      explorer.footer.append(
        "Not following" +
          (explorer.shellDir
            ? " · " + label + " is in " + explorer.shellDir
            : ""),
      );
      const back = document.createElement("button");
      back.type = "button";
      back.className = "terminal-explorer-follow-link";
      back.textContent = "Follow";
      back.onclick = () => setFollow(true);
      explorer.footer.append(back);
    }
    explorer.footer.title = explorer.footer.textContent;
  };
  const explorerKeys = (event) => {
    const index = explorer.visible.findIndex(
      (row) => row.path === explorer.selected,
    );
    const current = explorer.visible[index];
    const go = (row) => {
      if (row) selectRow(row.path);
      event.preventDefault();
    };
    switch (event.key) {
      case "ArrowDown":
        return go(
          explorer.visible[index + 1] ||
            (index < 0 ? explorer.visible[0] : null),
        );
      case "ArrowUp":
        return go(explorer.visible[index - 1]);
      case "Home":
        return go(explorer.visible[0]);
      case "End":
        return go(explorer.visible[explorer.visible.length - 1]);
      case "ArrowRight":
        if (!current?.folder || !current.named) return;
        event.preventDefault();
        if (!explorer.expanded.has(current.path)) toggleFolder(current.path);
        else
          go(
            explorer.visible[index + 1]?.parent === current.path
              ? explorer.visible[index + 1]
              : null,
          );
        return;
      case "ArrowLeft":
        if (!current) return;
        event.preventDefault();
        if (current.folder && explorer.expanded.has(current.path))
          toggleFolder(current.path);
        else go(explorer.visible.find((row) => row.path === current.parent));
        return;
      case "Enter":
        if (!current) return;
        event.preventDefault();
        if (!current.named) showNote(unnamedNote, 6000);
        else if (current.folder) toggleFolder(current.path);
        else openInViewer(current.path);
        return;
    }
    if (demo) return;
    switch (event.key) {
      case "F2":
        if (!current?.named) return;
        event.preventDefault();
        renameExplorerItem(current.path);
        return;
      case "Delete":
        if (!current?.named) return;
        event.preventDefault();
        deleteExplorerItem(current.path, current.folder);
        return;
    }
    if (!(event.ctrlKey || event.metaKey) || event.altKey) return;
    const key = event.key.toLowerCase();
    if (key === "v") {
      event.preventDefault();
      pasteExplorerItem();
    } else if ((key === "c" || key === "x") && current?.named) {
      event.preventDefault();
      if (key === "c" && current.folder)
        showNote("Folders are not copied here; use cp -r in the shell.", 6000);
      else setExplorerClipboard(current.path, current.folder, key === "x");
    }
  };
  const savedExplorerWidth = () => {
    try {
      return (
        Number(localStorage.getItem(explorerWidthKey)) || explorerDefaultWidth
      );
    } catch {
      return explorerDefaultWidth;
    }
  };
  const applyExplorerWidth = (width) => {
    const room = explorer.body?.getBoundingClientRect().width || 0;
    const most = room
      ? Math.max(explorerMinWidth, room - explorerPanesRoom)
      : width;
    const clamped = Math.round(
      Math.max(explorerMinWidth, Math.min(width, most)),
    );
    panel.style.setProperty("--terminal-explorer-width", clamped + "px");
    return clamped;
  };
  // applyExplorer shows the Explorer or hides it, at the width last chosen as far as the
  // panes leave room.
  const applyExplorer = () => {
    if (!explorer.element) return;
    explorer.element.hidden = !explorer.open;
    explorer.toggle.setAttribute("aria-pressed", String(explorer.open));
    applyExplorerWidth(savedExplorerWidth());
  };
  const setExplorerOpen = (open) => {
    explorer.open = open;
    try {
      localStorage.setItem(explorerOpenKey, open ? "1" : "0");
    } catch {}
    applyExplorer();
    fitPanes();
    if (open) {
      refreshExplorer();
      (
        rowOf(explorer.selected) ||
        explorer.tree.querySelector('[role="treeitem"]') ||
        explorer.tree
      ).focus();
    }
  };
  const buildExplorerResizer = () => {
    const handle = document.createElement("div");
    handle.className = "terminal-explorer-resizer";
    handle.setAttribute("role", "separator");
    handle.setAttribute("aria-orientation", "vertical");
    handle.setAttribute("aria-label", "Resize the Explorer");
    handle.tabIndex = 0;
    const resizeTo = (width) => {
      const applied = applyExplorerWidth(width);
      try {
        localStorage.setItem(explorerWidthKey, String(applied));
      } catch {}
      fitPanes();
    };
    handle.onpointerdown = (event) => {
      event.preventDefault();
      handle.setPointerCapture?.(event.pointerId);
      holdResizes();
      const left = explorer.body.getBoundingClientRect().left;
      handle.onpointermove = (move) => resizeTo(move.clientX - left);
      handle.onpointerup = handle.onpointercancel = () => {
        handle.onpointermove =
          handle.onpointerup =
          handle.onpointercancel =
            null;
        releaseResizes();
      };
    };
    handle.onkeydown = (event) => {
      const step =
        event.key === "ArrowLeft" ? -16 : event.key === "ArrowRight" ? 16 : 0;
      if (!step) return;
      event.preventDefault();
      resizeTo(explorer.element.getBoundingClientRect().width + step);
    };
    return handle;
  };
  // buildExplorer makes the Explorer and the body it shares with the panes.
  const buildExplorer = () => {
    const aside = document.createElement("aside");
    aside.className = "terminal-explorer";
    aside.setAttribute("aria-label", "Explorer");
    const head = document.createElement("div");
    head.className = "terminal-explorer-head";
    explorer.title = document.createElement("span");
    explorer.title.className = "terminal-explorer-title";
    explorer.followButton = explorerIconButton(
      "Follow the shell",
      explorerIcons.follow,
      () => setFollow(!explorer.follow),
    );
    explorer.followButton.title =
      "Follow the shell: the tree moves when this pane's shell changes directory";
    explorer.followButton.setAttribute("aria-pressed", String(explorer.follow));
    // A demo recorded only what is below its shells' directories.
    const up = explorerIconButton(
      "Up one directory",
      explorerIcons.up,
      explorerUp,
    );
    const makers = [
      explorerIconButton("New File", explorerIcons.newFile, () =>
        newExplorerItem("create"),
      ),
      explorerIconButton("New Folder", explorerIcons.newFolder, () =>
        newExplorerItem("mkdir"),
      ),
    ];
    head.append(
      explorer.title,
      ...(demo ? [] : [up]),
      explorer.followButton,
      ...(demo ? [] : makers),
      explorerIconButton("Refresh", explorerIcons.refresh, () =>
        refreshExplorer(),
      ),
      explorerIconButton("Collapse all", explorerIcons.collapse, () => {
        explorer.expanded.clear();
        renderExplorer();
      }),
    );
    explorer.where = document.createElement("div");
    explorer.where.className = "terminal-explorer-where";
    // The path at the top offers the shell's recent directories, as the bar's button does.
    if (!demo) {
      explorer.where.setAttribute("role", "button");
      explorer.where.tabIndex = 0;
      explorer.where.onclick = () => openDirs(explorer.where);
      explorer.where.onkeydown = (event) => {
        if (event.key !== "Enter" && event.key !== " ") return;
        event.preventDefault();
        openDirs(explorer.where);
      };
    }
    explorer.tree = document.createElement("div");
    explorer.tree.className = "terminal-explorer-tree";
    explorer.tree.setAttribute("role", "tree");
    explorer.tree.setAttribute("aria-label", "Files");
    explorer.tree.tabIndex = -1;
    explorer.tree.onkeydown = explorerKeys;
    // The tree's empty part stands for the top of the tree.
    takesDrops(explorer.tree, () => explorer.root, false);
    explorer.tree.oncontextmenu = (event) => {
      if (demo || event.target !== explorer.tree || !explorer.root) return;
      openPanelMenu(event, [
        ["New File...", () => newExplorerItem("create", explorer.root), true],
        ["New Folder...", () => newExplorerItem("mkdir", explorer.root), true],
        [
          "Paste",
          () => pasteExplorerItem(explorer.root),
          Boolean(explorer.clipboard),
        ],
        ["Upload...", () => chooseUploads(explorer.root), true],
      ]);
    };
    explorer.footer = document.createElement("div");
    explorer.footer.className = "terminal-explorer-footer";
    aside.append(
      head,
      explorer.where,
      explorer.tree,
      explorer.footer,
      buildExplorerResizer(),
    );
    explorer.element = aside;
    explorer.body = document.createElement("div");
    explorer.body.className = "terminal-body";
    explorer.body.append(aside, panesBox);
    // A file dropped beside the tree would make the browser open it in place of the page.
    explorer.body.addEventListener("dragover", (event) => {
      if (carriesFiles(event)) event.preventDefault();
    });
    explorer.body.addEventListener("drop", (event) => {
      if (!carriesFiles(event)) return;
      event.preventDefault();
      showNote(
        demo?.refusal ||
          "Drop files on a folder in the Explorer to upload them.",
        4000,
      );
    });
    new ResizeObserver(() => applyExplorer()).observe(explorer.body);
    return explorer.body;
  };
  // A path dragged from the Explorer onto a pane goes into that pane's shell.
  const takeExplorerDrops = (pane) => {
    const carries = (event) =>
      [...(event.dataTransfer?.types || [])].includes(explorerPathType);
    pane.element.addEventListener("dragover", (event) => {
      if (!carries(event)) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = "copy";
      pane.element.classList.add("terminal-pane-drop");
    });
    pane.element.addEventListener("dragleave", () =>
      pane.element.classList.remove("terminal-pane-drop"),
    );
    pane.element.addEventListener("drop", (event) => {
      pane.element.classList.remove("terminal-pane-drop");
      if (!carries(event)) return;
      event.preventDefault();
      const path = event.dataTransfer.getData(explorerPathType);
      if (focused !== pane) focusPane(pane);
      sendExplorerPath(path);
    });
  };
  const showBriefly = (pane, message) => {
    showStatus(pane, message);
    setTimeout(() => {
      if (pane.status.textContent === message) showStatus(pane, "");
    }, 4000);
  };
  const buildPane = (pane) => {
    pane.element = document.createElement("div");
    pane.element.className = "terminal-pane";
    pane.element.addEventListener("focusin", () => {
      if (focused !== pane) focusPane(pane);
    });
    const notice = document.createElement("div");
    notice.className = "terminal-pane-status";
    notice.hidden = true;
    pane.status = document.createElement("span");
    pane.status.className = "terminal-status";
    pane.status.setAttribute("role", "status");
    pane.status.hidden = true;
    pane.action = document.createElement("button");
    pane.action.type = "button";
    pane.action.className = "terminal-action";
    pane.action.hidden = true;
    notice.append(pane.status, pane.action);
    pane.viewport = document.createElement("div");
    pane.viewport.className = "terminal-viewport";
    // The pane's state, such as its blocks, from its element.
    pane.element.terminalPane = pane;
    pane.offer = makeElement("div", "terminal-port-offer");
    pane.offer.setAttribute("role", "status");
    pane.offer.hidden = true;
    pane.element.append(notice, pane.viewport, pane.offer);
    panesBox.append(pane.element);
    takeExplorerDrops(pane);
  };
  const build = () => {
    panel = document.createElement("section");
    panel.id = "terminal-panel";
    panel.setAttribute("aria-label", "Terminal");
    const bar = document.createElement("div");
    bar.className = "terminal-bar";
    const title = document.createElement("span");
    title.className = "terminal-title";
    title.textContent = "Terminal";
    groups = document.createElement("select");
    groups.className = "terminal-groups";
    groups.setAttribute("aria-label", "Project of these shells");
    groups.onchange = () => {
      if (!groups.value) return;
      const path = inWindow
        ? groups.value.slice(windowPath.length)
        : groups.value;
      if (projectLinked) goToPage(path);
      else switchGroup(path);
    };
    ownLabel = document.createElement("span");
    ownLabel.className = "terminal-own-label";
    ownLabel.textContent = "This project";
    ownLabel.hidden = true;
    tabs = document.createElement("div");
    tabs.className = "terminal-tabs";
    tabs.setAttribute("role", "tablist");
    tabs.setAttribute("aria-label", "Shells");
    add = document.createElement("button");
    add.type = "button";
    add.className = "terminal-add";
    add.setAttribute("aria-label", "New shell");
    add.textContent = "+";
    add.onclick = () => newShell(focused);
    add.onpointerenter = () => refreshHere().catch(() => {});
    // The state directory's own tabs, after a divider named as its All projects page, and
    // a + that starts another of them; the path, often long, is only in the title.
    sharedPart = document.createElement("span");
    sharedPart.className = "terminal-shared";
    sharedPart.hidden = true;
    const divider = document.createElement("span");
    divider.className = "terminal-tab-divider";
    divider.textContent = "Shared across projects";
    sharedTabs = document.createElement("div");
    sharedTabs.className = "terminal-shared-tabs";
    sharedTabs.setAttribute("role", "tablist");
    sharedTabs.setAttribute("aria-label", "Shells of all projects");
    sharedAdd = document.createElement("button");
    sharedAdd.type = "button";
    sharedAdd.className = "terminal-add terminal-shared-add";
    sharedAdd.setAttribute("aria-label", "New shell of all projects");
    sharedAdd.title =
      "New shell of all projects, where its All projects page starts one";
    sharedAdd.textContent = "+";
    sharedAdd.onclick = () => newSharedShell(focused);
    sharedPart.append(divider, sharedTabs, sharedAdd);
    const spacer = document.createElement("span");
    spacer.className = "terminal-spacer";
    const clear = document.createElement("button");
    clear.type = "button";
    drawIcon(clear, icons.clear);
    clear.setAttribute("aria-label", "Clear");
    clear.title =
      "Clear this shell's screen and scrollback, here and on the server";
    clear.onclick = () => {
      const pane = focused;
      const { term, socket } = pane;
      term?.focus();
      // Not connected, the server would bring it all back.
      if (socket?.readyState !== WebSocket.OPEN) return;
      // A full-screen program draws its own screen, and would not know it had gone.
      if (term.buffer.active.type === "alternate") {
        showBriefly(pane, "Clear is off while a full-screen program runs.");
        return;
      }
      term.clear();
      clearRecord(pane);
      send(pane, JSON.stringify({ type: "clear" }));
    };
    const barButton = (text, title, onclick) => {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = text;
      button.title = title;
      button.disabled = true;
      button.onclick = onclick;
      return button;
    };
    const iconButton = (label, shapes, onclick, title = label) => {
      const button = barButton("", title, onclick);
      button.setAttribute("aria-label", label);
      drawIcon(button, shapes);
      return button;
    };
    projectLinkButton = iconButton(
      "Link terminal and project",
      icons.projectLink,
      toggleProjectLink,
    );
    projectLinkButton.classList.add("terminal-project-link");
    projectLinkButton.disabled = false;
    updateProjectLinkButton();
    // The split and place pictures are the Table viewer's panes, for the same choices.
    splitRightButton = iconButton("Split right", [paneFrame, "M8 2.5v11"], () =>
      splitPane(true),
    );
    splitDownButton = iconButton("Split down", [paneFrame, "M1.5 8h13"], () =>
      splitPane(false),
    );
    placeButton = iconButton(
      "Panel position",
      [paneFrame, placeLines.bottom],
      openPlaceMenu,
    );
    placeButton.disabled = false;
    const optionsButton = iconButton("Options", icons.options, openOptionsMenu);
    optionsButton.disabled = false;
    launchButton = iconButton(
      "Launch here",
      icons.launch,
      () => {
        // A second click closes it, as the bar's other dialogs and lists do.
        if (launchDialog) {
          closeLaunchDialog();
          focused.term?.focus();
          return;
        }
        const shell = shells.find((item) => item.id === focused.shown);
        if (shell) openLaunchDialog(shell);
      },
      "Launch a registered command, such as TensorBoard, in the directory this pane's shell is in now",
    );
    viewerButton = iconButton(
      "Table viewer",
      explorerIcons.open,
      () => {
        const shell = shells.find((item) => item.id === focused.shown);
        if (shell) openShellInViewer(shell);
      },
      "Open the directory this pane's shell is in now in the Table viewer, in a new tab",
    );
    editorButton = window.editorAvailable()
      ? iconButton("Open in editor", explorerIcons.editor, () => {
          if (focused.shown !== null) openShellInEditor(focused.shown);
        })
      : null;
    if (editorButton) {
      editorButton.classList.add("editor-action");
      window.labelEditorAction(editorButton, {
        label: "Open",
        title: "Open the directory this pane's shell is in now",
      });
    }
    dirsButton = iconButton(
      "Recent directories",
      icons.recentDirs,
      () => openDirs(dirsButton),
      "Recent directories: where this project's shells have been, and where its runs started, to cd to",
    );
    portsButton = iconButton(
      "Ports",
      icons.ports,
      () => window.showPorts(),
      "Ports of the server's host, to open in the browser",
    );
    portsButton.disabled = false;
    commandsButton = iconButton(
      "Commands",
      icons.commands,
      () => openCommands(commandsButton),
      "Commands run in this pane, to go back to one or copy its output",
    );
    overviewButton = iconButton(
      "All shells",
      icons.overview,
      toggleOverview,
      "All shells, of every project, to choose one",
    );
    overviewButton.disabled = false;
    overviewButton.setAttribute("aria-pressed", "false");
    closePaneButton = iconButton(
      "Close pane",
      icons.closePane,
      () => {
        closePane(focused);
        focused.term?.focus();
      },
      "Close this pane; its shell keeps running",
    );
    maximize = document.createElement("button");
    maximize.type = "button";
    maximize.onclick = toggleMaximized;
    applyMaximized(rememberedMaximized());
    const hide = document.createElement("button");
    hide.type = "button";
    drawIcon(hide, icons.hide);
    hide.setAttribute("aria-label", "Hide");
    hide.title = "Hide the terminal; its shells keep running";
    hide.onclick = () => window.toggleTerminalPanel();
    explorer.toggle = document.createElement("button");
    explorer.toggle.type = "button";
    explorer.toggle.className = "terminal-explorer-toggle";
    drawIcon(explorer.toggle, explorerIcons.explorer);
    explorer.toggle.setAttribute("aria-label", "Explorer");
    explorer.toggle.title = "Explorer: the files where this pane's shell is";
    explorer.toggle.onclick = () => setExplorerOpen(!explorer.open);
    // Three parts, so that a bar too narrow for one row wraps between them.
    const barPart = (className, ...items) => {
      const part = document.createElement("div");
      part.className = className;
      part.append(...items);
      return part;
    };
    const lead = barPart(
      "terminal-bar-lead",
      explorer.toggle,
      title,
      groups,
      projectLinkButton,
    );
    const strip = barPart(
      "terminal-bar-tabs",
      barPart("terminal-own", ownLabel, tabs, add),
      sharedPart,
    );
    const tools = barPart(
      "terminal-bar-tools",
      overviewButton,
      viewerButton,
      ...(editorButton ? [editorButton] : []),
      launchButton,
      dirsButton,
      commandsButton,
      // A page has it in its top bar, which the terminal's own window does not have.
      ...(inWindow ? [portsButton] : []),
      spacer,
      fontButton("A-", "Smaller text", -1),
      fontButton("A+", "Larger text", 1),
      optionsButton,
      clear,
      splitRightButton,
      splitDownButton,
      closePaneButton,
      placeButton,
      maximize,
      hide,
    );
    bar.append(lead, strip, tools);
    panesBox = document.createElement("div");
    panesBox.className = "terminal-panes";
    buildPane(focused);
    if (demo)
      for (const item of [
        groups,
        projectLinkButton,
        ownLabel,
        add,
        sharedAdd,
        overviewButton,
        viewerButton,
        launchButton,
        dirsButton,
        clear,
      ])
        item.remove();
    // A window has the whole of itself, with nothing to resize, maximize, or hide it for.
    const body = buildExplorer();
    if (inWindow) {
      for (const button of [maximize, hide]) button.remove();
      panel.append(bar, body);
    } else {
      panel.append(buildResizer(), bar, body);
    }
    document.body.append(panel);
    applyPlace();
    applyExplorer();
    new ResizeObserver(() => {
      if (isStacked() !== laidStacked) applyLayout();
    }).observe(panesBox);
  };
  // Blocks: a shell or prompt that marks its prompts and commands with OSC 133 (A, the
  // prompt; B, the command line; C, its output; D;EXIT, its end) has its output kept as one
  // block per command. Only the page keeps them, from the stream it is given, so the
  // marks in the replay bring them back; a shell that sends none has none.
  const blockMark = 133;
  // blockPlace is where a mark was parsed: a marker on its line, and the column.
  const blockPlace = (term) => ({
    marker: term.registerMarker(0),
    x: term.buffer.active.cursorX,
  });
  const disposeBlock = (block) => {
    block.decoration?.dispose();
    block.fold?.decoration?.dispose();
    for (const place of [
      block.prompt,
      block.input,
      block.output,
      block.end,
      block.fold?.place,
    ])
      place?.marker?.dispose();
  };
  // blockState is what a block's mark shows: nothing at a prompt with no command yet, or
  // none at all; running; ok or failed by its exit code; unknown with none given.
  const blockState = (block) => {
    if (!block.output) return "prompt";
    if (!block.ended) return "running";
    if (block.exit === null) return "unknown";
    return block.exit === 0 ? "ok" : "failed";
  };
  const blockDuration = (ms) => {
    const seconds = Math.round(ms / 1000);
    if (ms < 10000) return (ms / 1000).toFixed(1) + " s";
    if (seconds < 60) return seconds + " s";
    if (seconds < 3600)
      return Math.floor(seconds / 60) + " min " + (seconds % 60) + " s";
    return (
      Math.floor(seconds / 3600) +
      " h " +
      Math.floor((seconds % 3600) / 60) +
      " min"
    );
  };
  // blockEnd says how a block's command ended, and for one seen running here, how long it
  // took.
  const blockEnd = (block) => {
    const state = blockState(block);
    let end;
    if (state === "running") end = "Running";
    else if (state === "unknown")
      end = block.end
        ? "Ended without an exit code"
        : "No exit code: another prompt came first";
    else end = "Exit " + block.exit;
    if (state !== "running" && block.endedAt !== null)
      end += " after " + blockDuration(block.endedAt - block.startedAt);
    return end;
  };
  // blockTitle is what hovering a block's mark says: its command line, and how it ended.
  const blockTitle = (block) => {
    const command = block.command();
    return command ? command + "\n" + blockEnd(block) : blockEnd(block);
  };
  // A failed command is marked on the scroll bar too, in the theme's red.
  const blockRulerWidth = 10;
  const blockRulerColour = () =>
    getComputedStyle(root).getPropertyValue("--terminal-red").trim() || "red";
  // paintBlock makes a block's decoration show its state, where xterm.js has drawn it.
  const paintBlock = (pane, block, element = block.decoration?.element) => {
    if (!element) return;
    // The decoration spans the prompt's line, so that a separator can, but only its mark
    // takes the pointer: the text under it stays the terminal's.
    element.classList.add("terminal-block");
    element.style.width = "100%";
    element.classList.toggle("terminal-block-separated", block.separated);
    element.classList.toggle("terminal-block-flash", Boolean(block.flash));
    let mark = element.querySelector(".terminal-block-mark");
    if (!mark) {
      mark = document.createElement("span");
      mark.className = "terminal-block-mark";
      // The mark is the block's, not a place in the text to select or click.
      for (const type of ["mousedown", "mouseup"])
        mark.addEventListener(type, (event) => event.stopPropagation());
      mark.addEventListener("click", (event) =>
        openBlockMenu(event, pane, block),
      );
      element.append(mark);
    }
    const state = blockState(block);
    mark.dataset.state = state;
    mark.hidden = state === "prompt";
    if (state === "prompt") mark.removeAttribute("title");
    else mark.title = blockTitle(block);
    // Copy command and Copy output, at the right of the prompt's line while the pointer is
    // over the block; Copy command only when the block has a command line.
    let actions = element.querySelector(".terminal-block-actions");
    if (!actions) {
      actions = blockActions(pane, () => block);
      element.append(actions);
    }
    fillActions(
      actions,
      pane,
      block,
      Boolean(block.output) && pane.hovered === block,
    );
    if (pane.stickyBlock === block) updateSticky(pane);
  };
  // blockActions makes the buttons of the block that of() gives: Fold, Copy command, and
  // Copy output, Fold first so that Copy output stays at the right end.
  const blockActions = (pane, of) => {
    const actions = document.createElement("span");
    actions.className = "terminal-block-actions";
    // The buttons are the block's, not a place in the text to select or click.
    for (const type of ["mousedown", "mouseup"])
      actions.addEventListener(type, (event) => event.stopPropagation());
    const button = (className, label, title, run) => {
      const made = document.createElement("button");
      made.type = "button";
      made.className = className;
      made.textContent = label;
      made.title = title;
      made.addEventListener("click", (event) => {
        event.stopPropagation();
        const block = of();
        if (block) run(block);
      });
      return made;
    };
    actions.append(
      button(
        "terminal-block-fold",
        "Fold",
        "Fold this command's output",
        (block) => toggleFold(pane, block),
      ),
      button(
        "terminal-block-copy-command",
        "Copy command",
        "Copy this command's line",
        (block) => copyText(block.command(), "the command"),
      ),
      button(
        "terminal-block-copy",
        "Copy output",
        "Copy this command's output",
        (block) => copyBlockOutput(pane, block),
      ),
    );
    return actions;
  };
  // fillActions shows a block's buttons, or hides them.
  const fillActions = (actions, pane, block, shown) => {
    actions.hidden = !shown;
    actions.querySelector(".terminal-block-copy").hidden = !shown;
    actions.querySelector(".terminal-block-copy-command").hidden =
      !shown || !block.command();
    const fold = actions.querySelector(".terminal-block-fold");
    const isFolded = folded(pane, block);
    fold.hidden = !shown || !(isFolded || block.foldable);
    fold.textContent = isFolded ? "Unfold" : "Fold";
    fold.title = isFolded
      ? "Bring back this command's whole output"
      : "Fold this command's output";
  };
  // updateFloat shows the hovered block's buttons at the pane's top right when its prompt's
  // line, where they would be, is above the view, so that a command's output can be folded
  // or copied from anywhere in it.
  const updateFloat = (pane) => {
    const { term, viewport } = pane;
    if (!term || !viewport) return;
    const block = pane.hovered;
    const buffer = term.buffer.active;
    const prompt = block?.prompt.marker.line ?? -1;
    const shows =
      Boolean(block?.output) &&
      buffer.type !== "alternate" &&
      prompt >= 0 &&
      prompt < buffer.viewportY;
    let float = pane.float;
    if (!shows) {
      if (float) float.hidden = true;
      return;
    }
    if (!float) {
      float = blockActions(pane, () => pane.hovered);
      float.classList.add("terminal-block-float");
      viewport.append(float);
      pane.float = float;
    }
    fillActions(float, pane, block, true);
    const screen = term.element?.querySelector(".xterm-screen");
    const row = screen && term.rows ? screen.clientHeight / term.rows : 0;
    float.style.height = row ? row + "px" : "";
  };
  // copyBlockOutput copies a block's output, read only now, since a long one takes time to
  // put together, or says there is none.
  const copyBlockOutput = (pane, block) => {
    const text = blockOutput(pane, block);
    if (text) copyText(text, "the output");
    else showNote("This command printed nothing.", 4000);
  };
  // placeAt is where the command whose prompt or output is on a buffer line ran, as its
  // shell said at that prompt, or null when it said nothing.
  const placeAt = (pane, line) => {
    let found = null;
    for (const block of pane.blocks || []) {
      const at = block.prompt.marker.line;
      if (at > line) break;
      if (at >= 0) found = block;
    }
    return found?.place || null;
  };
  // blockAt is the block of the command whose prompt or output is on a buffer line.
  const blockAt = (pane, line) => {
    let found = null;
    for (const block of pane.blocks) {
      const at = block.prompt.marker.line;
      if (at > line) break;
      if (at >= 0) found = block;
    }
    return found?.output ? found : null;
  };
  // Click to move: a plain click in the command line at a shell's prompt moves the cursor
  // there, as the arrow keys would, counted in characters from where the line starts (B).
  //
  // promptBlock is a pane's block whose command line is being typed, or null.
  const promptBlock = (pane) => {
    const last = pane.blocks.at(-1);
    return last && !last.ended && last.input && !last.output ? last : null;
  };
  // rowEnd is where a row's text ends: past its last cell that is not blank.
  const rowEnd = (line) => {
    for (let x = line.length - 1; x >= 0; x--) {
      const chars = line.getCell(x)?.getChars();
      if (chars && chars !== " ") return x + 1;
    }
    return 0;
  };
  // charsFrom counts the characters from one place in the buffer to another, later one: a
  // wide character's second cell is none, and a row that ends without wrapping is one, the
  // line break of a buffer of several lines.
  const charsFrom = (buffer, from, to) => {
    let count = 0;
    for (let y = from.y; y <= to.y; y++) {
      const line = buffer.getLine(y);
      if (!line) break;
      const start = y === from.y ? from.x : 0;
      const end = y === to.y ? to.x : rowEnd(line);
      for (let x = start; x < end; x++)
        if (line.getCell(x)?.getWidth() !== 0) count++;
      if (y < to.y && !buffer.getLine(y + 1)?.isWrapped) count++;
    }
    return count;
  };
  // clickTarget is where in a pane's command line a click at a screen cell lands, with the
  // cursor's place, or null when it is not in the command line.
  // walkBack is the place count characters before from, as charsFrom counts them, or null
  // past the buffer's start.
  const walkBack = (buffer, from, count) => {
    let { y, x } = from;
    while (count > 0) {
      if (x > 0) {
        x--;
        while (x > 0 && buffer.getLine(y)?.getCell(x)?.getWidth() === 0) x--;
        count--;
        continue;
      }
      const line = buffer.getLine(y);
      const above = buffer.getLine(y - 1);
      if (!line || !above) return null;
      y--;
      if (line.isWrapped) x = above.length;
      else {
        x = rowEnd(above);
        count--;
      }
    }
    return { y, x };
  };
  // commandLine is where the command line being typed at a pane's prompt lies: its start,
  // the cursor, and its last row; or null when there is none, or it cannot be told. A shell
  // that says where its cursor is in the line (rotari's zsh) has the start counted back from
  // the cursor, so that a prompt drawn again elsewhere (Ctrl+L, a list of completions) does
  // not mislead; otherwise it is B, unless the rows from B to the cursor are not one
  // wrapped line, as after such a redraw, when it cannot be told.
  const commandLine = (pane) => {
    const buffer = pane.term.buffer.active;
    const block = promptBlock(pane);
    if (!block || buffer.type === "alternate") return null;
    const cursor = { y: buffer.baseY + buffer.cursorY, x: buffer.cursorX };
    let start;
    if (block.lineCursor !== undefined) {
      start = walkBack(buffer, cursor, block.lineCursor);
    } else {
      start = { y: block.input.marker.line, x: block.input.x };
      for (let y = start.y + 1; y <= cursor.y && start; y++)
        if (!buffer.getLine(y)?.isWrapped) start = null;
    }
    if (!start || start.y < 0 || start.y > cursor.y) return null;
    let last = cursor.y;
    while (buffer.getLine(last + 1)?.isWrapped) last++;
    return { block, start, cursor, last };
  };
  const clickTarget = (pane, col, row) => {
    const buffer = pane.term.buffer.active;
    if (buffer.viewportY !== buffer.baseY) return null;
    const place = commandLine(pane);
    if (!place) return null;
    const { block, start, cursor, last } = place;
    const y = buffer.viewportY + row;
    if (y < start.y || y > last) return null;
    if (y === start.y && col < start.x) return null;
    // Past the text of its row, a click goes to the row's end, or the cursor's if further.
    const line = buffer.getLine(y);
    let x = Math.min(
      col,
      Math.max(rowEnd(line), y === cursor.y ? cursor.x : 0),
    );
    // The second cell of a wide character is the character's.
    while (x > 0 && line.getCell(x)?.getWidth() === 0) x--;
    return { block, start, cursor, target: { y, x } };
  };
  // moveByClick takes the cursor to where a click landed: by the line's character index for
  // a shell that said it takes one, else by arrow keys.
  const moveByClick = (pane, col, row) => {
    const place = clickTarget(pane, col, row);
    if (!place) return false;
    const buffer = pane.term.buffer.active;
    moveToIndex(pane, place, charsFrom(buffer, place.start, place.target));
    return true;
  };
  // moveToIndex takes the cursor to a character index of the command line that starts at
  // place.start, with the cursor at place.cursor.
  const moveToIndex = (pane, place, index) => {
    const buffer = pane.term.buffer.active;
    const steps = index - charsFrom(buffer, place.start, place.cursor);
    if (!steps) return;
    // A shell that said it can is told the index, and stops at its line's end; arrows past
    // it could take a suggestion shown there.
    if (place.block.goto) {
      send(pane, new TextEncoder().encode("\x1b[9998~" + index + ";"));
      return;
    }
    const prefix = pane.term.modes.applicationCursorKeysMode
      ? "\x1bO"
      : "\x1b[";
    const key = prefix + (steps > 0 ? "C" : "D");
    send(pane, new TextEncoder().encode(key.repeat(Math.abs(steps))));
  };
  // lineChars are the characters from one place in the buffer to another, later one, as
  // charsFrom counts them: a wide character once, and a row that ends without wrapping as a
  // line break.
  const lineChars = (buffer, from, to) => {
    const chars = [];
    for (let y = from.y; y <= to.y; y++) {
      const line = buffer.getLine(y);
      if (!line) break;
      const start = y === from.y ? from.x : 0;
      const end = y === to.y ? to.x : rowEnd(line);
      for (let x = start; x < end; x++) {
        const cell = line.getCell(x);
        if (cell?.getWidth() !== 0) chars.push(cell?.getChars() || " ");
      }
      if (y < to.y && !buffer.getLine(y + 1)?.isWrapped) chars.push("\n");
    }
    return chars;
  };
  // moveToText asks for some text and moves the cursor to where it next is in the command
  // line, after the cursor and then from the start, or says that it is not there.
  const moveToText = (pane, place, end) => {
    const wanted = prompt("Move the cursor to the text:", "");
    pane.term.focus();
    if (!wanted) return;
    const buffer = pane.term.buffer.active;
    const chars = lineChars(buffer, place.start, end);
    const needle = Array.from(wanted);
    const at = (index) =>
      needle.every((char, offset) => chars[index + offset] === char);
    const cursor = charsFrom(buffer, place.start, place.cursor);
    let found = -1;
    for (let step = 1; step <= chars.length && found < 0; step++) {
      const index = (cursor + step) % chars.length;
      if (at(index)) found = index;
    }
    if (found < 0 && at(cursor)) found = cursor;
    if (found < 0) {
      showNote('"' + wanted + '" is not in the command line.', 4000);
      return;
    }
    moveToIndex(pane, place, found);
  };
  // cutPlace is where the selection lies in the command line typed at the prompt, as its
  // first and past-last character indexes, or null when it is not wholly inside it.
  const cutPlace = (pane) => {
    const { term } = pane;
    const buffer = term.buffer.active;
    const selected = term.hasSelection() && term.getSelectionPosition();
    const place = selected && commandLine(pane);
    if (!place) return null;
    const { block, start, cursor, last } = place;
    const lastRow = buffer.getLine(last);
    const end = {
      y: last,
      x: Math.max(
        lastRow ? rowEnd(lastRow) : 0,
        last === cursor.y ? cursor.x : 0,
      ),
    };
    const before = (a, b) => a.y < b.y || (a.y === b.y && a.x < b.x);
    let to = selected.end;
    if (before(selected.start, start) || before(end, selected.start))
      return null;
    // A selection run past the line's text, on its last row, ends with the text.
    if (before(end, to)) to = end;
    const from = charsFrom(buffer, start, selected.start);
    const past = charsFrom(buffer, start, to);
    if (to.y > last || past <= from) return null;
    return { block, start, cursor, from, past };
  };
  // cutSelection copies the selection and then takes it out of the command line: the
  // cursor to its end, and a Backspace for each of its characters. A failed copy cuts
  // nothing, so that the text is not lost.
  const cutSelection = async (pane, place) => {
    const { term } = pane;
    if (!(await copyText(term.getSelection(), "the selection"))) return;
    moveToIndex(pane, place, place.past);
    send(
      pane,
      new TextEncoder().encode("\x7f".repeat(place.past - place.from)),
    );
    term.clearSelection();
    showNote("Cut the selection", 2500);
  };
  // screenCell is the screen cell under a pointer event, or null off the screen.
  const screenCell = (pane, event) => {
    const { term } = pane;
    const screen = term.element?.querySelector(".xterm-screen");
    if (!screen) return null;
    const box = screen.getBoundingClientRect();
    const col = Math.floor(
      ((event.clientX - box.left) * term.cols) / box.width,
    );
    const row = Math.floor(
      ((event.clientY - box.top) * term.rows) / box.height,
    );
    if (col < 0 || row < 0 || col >= term.cols || row >= term.rows) return null;
    return { col, row };
  };
  // A press and a release in one place, with the left button and no modifier, is a click
  // to move, unless it made a selection, was on a link, or the program takes the mouse.
  const clickToMove = (pane) => {
    let pressed = null;
    pane.viewport.addEventListener("mousedown", (event) => {
      const plain =
        event.button === 0 &&
        !event.altKey &&
        !event.ctrlKey &&
        !event.metaKey &&
        !event.shiftKey;
      pressed = plain ? { x: event.clientX, y: event.clientY } : null;
    });
    pane.viewport.addEventListener("mouseup", (event) => {
      const press = pressed;
      pressed = null;
      const { term } = pane;
      if (!press || event.button !== 0) return;
      if (Math.abs(event.clientX - press.x) > 2) return;
      if (Math.abs(event.clientY - press.y) > 2) return;
      if (term.hasSelection() || term.modes.mouseTrackingMode !== "none")
        return;
      if (term.element?.querySelector(".xterm-cursor-pointer")) return;
      const cell = screenCell(pane, event);
      if (cell) moveByClick(pane, cell.col, cell.row);
    });
  };
  // The right-click menu: the panel's in place of the browser's, which Shift+right-click
  // still opens, and none for a program that takes the mouse.
  const openTerminalMenu = (pane, event) => {
    const { term } = pane;
    if (event.shiftKey || term.modes.mouseTrackingMode !== "none") return;
    if (pane !== focused) focusPane(pane);
    // A path's link offers what its row in the Explorer does.
    const link = pane.hoveredLink;
    if (link?.kind === "dir" || link?.kind === "file") {
      openPanelMenu(event, pathChoices(link.path, link.kind === "dir", link));
      return;
    }
    // Any other link a program printed (OSC 8), with its address.
    if (link?.kind === "address") {
      openPanelMenu(event, [
        [
          "Open link",
          () => osc8Links(pane).activate(event, link.uri),
          Boolean(link.web),
        ],
        [
          "Copy link address",
          () => copyText(link.uri, "the link address"),
          true,
        ],
      ]);
      return;
    }
    const selection = term.hasSelection() ? term.getSelection() : "";
    const cut = selection ? cutPlace(pane) : null;
    const choices = [
      ["Cut", () => cutSelection(pane, cut), Boolean(cut)],
      ["Copy", () => copyText(selection, "the selection"), Boolean(selection)],
      ["Paste", () => pasteClipboard(pane), true],
      ["Select all", () => term.selectAll(), true],
    ];
    // While a command line is typed at the prompt, the cursor's moves, which a click in it
    // also makes, offered here where they can be seen.
    const cell = screenCell(pane, event);
    const line = commandLine(pane);
    if (line) {
      const buffer = term.buffer.active;
      const lastRow = buffer.getLine(line.last);
      const end = {
        y: line.last,
        x: Math.max(
          lastRow ? rowEnd(lastRow) : 0,
          line.last === line.cursor.y ? line.cursor.x : 0,
        ),
      };
      choices.push(
        ["Move the cursor to text...", () => moveToText(pane, line, end), true],
        [
          "Move the cursor to the start",
          () => moveToIndex(pane, line, 0),
          true,
        ],
        [
          "Move the cursor to the end",
          () => moveToIndex(pane, line, charsFrom(buffer, line.start, end)),
          true,
        ],
      );
    }
    // On a command's prompt or output, that command's copies, as its mark offers them.
    const block =
      cell && term.buffer.active.type !== "alternate"
        ? blockAt(pane, term.buffer.active.viewportY + cell.row)
        : null;
    if (block) {
      const command = block.command();
      choices.push(
        [
          "Copy command",
          () => copyText(command, "the command"),
          Boolean(command),
        ],
        ["Copy output", () => copyBlockOutput(pane, block), true],
      );
    }
    if (window.editorOffered())
      choices.push([
        "Open in " + window.editorName(),
        () => openShellInEditor(pane.shown),
        pane.shown !== null,
      ]);
    if (!demo)
      choices.push([
        "Open transcript",
        () => openTranscript(pane),
        pane.shown !== null && pane.record.end > pane.record.start,
      ]);
    // The sticky line's switch, for every pane, last.
    choices.push([
      "Keep the command at the top",
      () => setSticky(!stickyOn),
      true,
      stickyOn,
    ]);
    openPanelMenu(event, choices);
  };
  // pasteClipboard pastes what the clipboard holds, as Ctrl+V would: bracketed when the
  // program asked, and with no Enter of its own. The browser may refuse to let the page
  // read it, though not to Ctrl+V.
  const pasteClipboard = async (pane) => {
    let text;
    try {
      text = await navigator.clipboard.readText();
    } catch {}
    if (typeof text !== "string") {
      showNote(
        "The browser did not let this page read the clipboard. Paste with Ctrl+V (Cmd+V on a Mac) instead.",
        6000,
      );
      return;
    }
    if (!text) {
      showNote("The clipboard holds no text.", 3000);
      return;
    }
    pane.term.paste(text);
    pane.term.focus();
  };
  // hoverBlock follows the pointer over a pane's screen, or off it with no event, to show
  // the copy button of the block under it; none in vim or less.
  const hoverBlock = (pane, event) => {
    const { term } = pane;
    const screen = term.element?.querySelector(".xterm-screen");
    let block = null;
    if (event && screen && term.buffer.active.type !== "alternate") {
      const box = screen.getBoundingClientRect();
      const row = Math.floor(
        ((event.clientY - box.top) * term.rows) / box.height,
      );
      if (row >= 0 && row < term.rows)
        block = blockAt(pane, term.buffer.active.viewportY + row);
    }
    if (block === pane.hovered) {
      updateFloat(pane);
      return;
    }
    const before = pane.hovered;
    pane.hovered = block;
    if (before) paintBlock(pane, before);
    if (block) paintBlock(pane, block);
    updateFloat(pane);
  };
  // decorateBlock (re)makes a block's decoration: on its prompt's line, and on the scroll
  // bar once it has failed, which xterm.js takes only when a decoration is made.
  const decorateBlock = (pane, block) => {
    const { term } = pane;
    block.decoration?.dispose();
    const failed = blockState(block) === "failed";
    if (failed && !term.options.overviewRulerWidth)
      term.options.overviewRulerWidth = blockRulerWidth;
    block.decoration = term.registerDecoration({
      marker: block.prompt.marker,
      x: 0,
      width: 1,
      ...(failed && {
        overviewRulerOptions: { color: blockRulerColour(), position: "full" },
      }),
    });
    block.decoration?.onRender((element) => paintBlock(pane, block, element));
  };
  // The scroll bar's marks keep the colour they were made with, so a new theme remakes them.
  const recolourBlocks = (pane) => {
    for (const block of pane.blocks || [])
      if (blockState(block) === "failed") decorateBlock(pane, block);
  };
  // The gutter, left of the text, holds the marks; a shell that sends none has none.
  const showBlockGutter = (pane, shown) =>
    pane.viewport.classList.toggle("terminal-viewport-blocks", shown);
  // Folding (WEB-58). xterm.js cannot hide lines, so each pane keeps the raw bytes it has
  // written to its terminal since its last reset, up to foldKeepLimit, the oldest going
  // first, and folding a finished command's output writes them again with the middle of
  // that output given way to a line saying how much was folded. Each chunk is scanned for
  // OSC 133 marks before xterm.js parses it, so that readBlockMark, taking them in the
  // same order, knows where each block's output starts and ends in those bytes.
  const foldKeepLimit = 8 * 1024 * 1024;
  // A folded output keeps its first and last foldKeptLines lines; one of foldMinLines or
  // fewer is not offered to fold.
  const foldKeptLines = 3;
  const foldMinLines = 10;
  const resetRecord = (pane) => {
    pane.record = { chunks: [], start: 0, end: 0 };
    pane.recordSerial = (pane.recordSerial || 0) + 1;
    pane.markQueue = [];
    pane.marksLost = false;
    pane.scan = { state: 0, begin: 0, data: "" };
    pane.folds = new Map();
    pane.rewriting = null;
  };
  // recordBytes keeps a chunk and returns where it starts in the kept bytes.
  const recordBytes = (pane, bytes) => {
    const record = pane.record;
    const at = record.end;
    record.chunks.push({ at, bytes });
    record.end += bytes.length;
    while (
      record.end - record.start > foldKeepLimit &&
      record.chunks.length > 1
    ) {
      record.chunks.shift();
      record.start = record.chunks[0].at;
    }
    return at;
  };
  // Clear leaves only the line the cursor is on, the prompt's: the bytes from the last
  // prompt on are kept, so that writing them again brings back what Clear left.
  const clearRecord = (pane) => {
    const prompt = pane.blocks.at(-1)?.bytes?.prompt;
    const record = pane.record;
    const from =
      prompt !== null && prompt !== undefined && prompt >= record.start
        ? prompt
        : record.end;
    const kept = recordSlice(pane, from, record.end);
    record.chunks = kept.length ? [{ at: from, bytes: kept }] : [];
    record.start = from;
    pane.folds.clear();
  };
  // recordSlice is the kept bytes from one place to another, or null when they are gone.
  const recordSlice = (pane, from, to) => {
    const record = pane.record;
    if (from < record.start || to > record.end || to < from) return null;
    const out = new Uint8Array(to - from);
    for (const { at, bytes } of record.chunks) {
      const lo = Math.max(from, at);
      const hi = Math.min(to, at + bytes.length);
      if (lo < hi) out.set(bytes.subarray(lo - at, hi - at), lo - from);
    }
    return out;
  };
  // scanMarks finds the OSC 133 marks in a chunk, as xterm.js will parse them: ESC ] 133;
  // ... ended by BEL or ESC \ (an ESC alone ends it too), across chunks; each is queued
  // with where it starts and where its end is.
  const scanMarks = (pane, bytes, at) => {
    const scan = pane.scan;
    const finish = (after) => {
      if (scan.data === "133" || scan.data.startsWith("133;"))
        pane.markQueue.push({
          kind: scan.data.slice(4).split(";")[0],
          at: scan.begin,
          after,
        });
    };
    for (let i = 0; i < bytes.length; i++) {
      const byte = bytes[i];
      const where = at + i;
      if (scan.state === 4) {
        // After an ESC that ended an OSC: a backslash makes it ST, part of the mark.
        scan.state = 0;
        if (byte === 0x5c) {
          const last = pane.markQueue.at(-1);
          if (last && last.after === where) last.after = where + 1;
          continue;
        }
        scan.state = 1;
        scan.begin = where - 1;
      }
      if (scan.state === 0) {
        if (byte === 0x1b) {
          scan.state = 1;
          scan.begin = where;
        }
      } else if (scan.state === 1) {
        if (byte === 0x5d) {
          scan.state = 2;
          scan.data = "";
        } else if (byte === 0x1b) scan.begin = where;
        else scan.state = 0;
      } else if (byte === 0x07) {
        finish(where + 1);
        scan.state = 0;
      } else if (byte === 0x1b) {
        finish(where);
        scan.state = 4;
      } else if (byte === 0x18 || byte === 0x1a) scan.state = 0;
      else if (scan.data.length < 64) scan.data += String.fromCharCode(byte);
    }
  };
  // feed scans a chunk of the kept bytes at its place and writes it to the terminal.
  const feed = (pane, bytes, at, done) => {
    if (!bytes) throw new Error("output to write again is no longer kept");
    scanMarks(pane, bytes, at);
    pane.term.write(bytes, done);
  };
  // giveOutput gives xterm.js what waits in a pane's queue, a piece at a time, while little
  // of what it was given is unparsed: it throws away what it is given with 50 MB waiting,
  // which a large replay or a page whose timers the browser slows can reach. Output is
  // recorded as it is given, so that the record is what is on screen and a rewrite never
  // writes what still waits; nothing is given while the screen is written again.
  const giveLimit = 2 * 1024 * 1024;
  const givePiece = 256 * 1024;
  const giveOutput = (pane) => {
    const { queue } = pane;
    while (
      queue.messages.length &&
      queue.unparsed < giveLimit &&
      !pane.rewriting
    ) {
      const message = queue.messages[0];
      // What was answered before and what was not are never in one piece.
      const old = message.at < message.answered;
      const end = Math.min(
        message.at + givePiece,
        old ? message.answered : message.bytes.length,
      );
      // A copy, so that the record does not hold the whole of a large message.
      const bytes =
        end - message.at === message.bytes.length
          ? message.bytes
          : message.bytes.slice(message.at, end);
      message.at = end;
      if (old) pane.answered = true;
      const answeredEnd = old && end === message.answered;
      const last = message.at >= message.bytes.length;
      if (last) queue.messages.shift();
      if (!message.replay) queue.waiting -= bytes.length;
      queue.unparsed += bytes.length;
      feed(pane, bytes, recordBytes(pane, bytes), () => {
        queue.unparsed -= bytes.length;
        if (answeredEnd) pane.answered = false;
        if (last) message.done();
        // A queue given up for another is not this pane's any more.
        if (pane.queue === queue) giveOutput(pane);
      });
    }
  };
  // A pane with more than waitingLimit waiting, the replay aside, gives up its connection
  // rather than keep ever more of it, and the program goes on. The replay it comes back to
  // has only recent output, which the viewer is told once it is there to see.
  const waitingLimit = 8 * 1024 * 1024;
  const fallBehind = (pane) => {
    const { socket } = pane;
    pane.socket = null;
    pane.queue = emptyQueue();
    pane.fellBehind = pane.shown;
    socket?.close();
    settleSend(
      pane,
      "The terminal fell behind its output, so nothing was sent.",
    );
    reconnect(pane);
  };
  const sayFellBehind = (pane) => {
    // Said where the replay shows, so not before it does, nor to a page nobody sees.
    if (!pane.fellBehind || !pane.socket || !pane.blocksLive || document.hidden)
      return;
    const said = pane.fellBehind === pane.shown;
    pane.fellBehind = null;
    if (said)
      showNote(
        "The terminal fell behind this shell's output and shows only the most recent.",
        8000,
      );
  };
  // foldInfo says whether a block can fold, and where its kept and folded lines are: an
  // ended command, out of the alternate screen, whose output is wholly kept and is longer
  // than foldMinLines. Lines are counted by line feeds, as the program printed them.
  const foldInfo = (pane, block) => {
    const { prompt, outStart, outEnd } = block.bytes || {};
    if (
      !block.ended ||
      prompt === null ||
      outStart === null ||
      outEnd === null ||
      pane.marksLost ||
      pane.term.buffer.active.type === "alternate"
    )
      return null;
    const output = recordSlice(pane, outStart, outEnd);
    if (!output) return null;
    const feeds = [];
    for (let i = 0; i < output.length; i++)
      if (output[i] === 0x0a) feeds.push(i);
    // What follows the last line feed is a line only when it holds text: bash and zsh
    // started by rotari say their directory (OSC 7) there, before D.
    const trailing = output.subarray((feeds.at(-1) ?? -1) + 1);
    const endsLine = !trailing.length || !bytesText(trailing).trim();
    const lines = feeds.length + (endsLine ? 0 : 1);
    if (lines <= foldMinLines) return null;
    // The kept head ends after its last line's feed; the kept tail starts after the feed
    // before its first line.
    const tailFeed = endsLine
      ? feeds[feeds.length - 1 - foldKeptLines]
      : feeds[feeds.length - foldKeptLines];
    return {
      prompt,
      outStart,
      outEnd,
      headEnd: outStart + feeds[foldKeptLines - 1] + 1,
      tailStart: outStart + tailFeed + 1,
      hidden: lines - 2 * foldKeptLines,
      lines,
    };
  };
  // The line written in place of a folded output's middle: a mark the panel reads, then
  // the words, dim, at the start of a line.
  const foldLine = (fold) =>
    new TextEncoder().encode(
      "\r\x1b]133;rotari_fold\x07\x1b[0m\x1b[2m\u22ef " +
        fold.hidden.toLocaleString("en-US") +
        " lines folded \u2014 click to unfold\x1b[0m\r\n",
    );
  // rewrite writes a pane's kept bytes to its terminal again, each folded output's middle
  // given way to its line, keeping the blocks' times, and scrolls to the prompt of the
  // block at focus (a prompt's place in the bytes). Output that arrives meanwhile waits in
  // the pane's queue (see giveOutput).
  const rewrite = (pane, focus, then) => {
    if (pane.rewriting) {
      pane.rewriting.again = focus;
      return;
    }
    const { term } = pane;
    const serial = pane.recordSerial;
    const rewriting = { again: undefined };
    pane.rewriting = rewriting;
    const times = new Map(
      pane.blocks.map((block) => [
        block.bytes?.prompt,
        { startedAt: block.startedAt, endedAt: block.endedAt },
      ]),
    );
    const live = pane.blocksLive;
    // After what is waiting to be written, and in a task of its own rather than inside
    // xterm.js's write callback, which runs within its write loop, and at once after the
    // viewer's input, so that the reset and the writes are never made from inside it.
    term.write("", () =>
      setTimeout(() => {
        if (serial !== pane.recordSerial) return;
        dropBlocks(pane);
        pane.markQueue = [];
        pane.marksLost = false;
        pane.scan = { state: 0, begin: 0, data: "" };
        pane.blocksLive = false;
        resetTerm(term);
        pane.answered = true;
        const { start, end } = pane.record;
        const folds = [...pane.folds.values()]
          .filter((fold) => fold.outStart >= start && fold.outEnd <= end)
          .sort((a, b) => a.outStart - b.outStart);
        let at = start;
        for (const fold of folds) {
          feed(pane, recordSlice(pane, at, fold.headEnd), at);
          pane.markQueue.push({
            kind: "rotari_fold",
            at: fold.headEnd,
            after: fold.headEnd,
          });
          term.write(foldLine(fold));
          at = fold.tailStart;
        }
        feed(pane, recordSlice(pane, at, end), at, () => {
          pane.answered = false;
          if (serial !== pane.recordSerial) return;
          pane.blocksLive = live;
          for (const block of pane.blocks) {
            const kept = times.get(block.bytes?.prompt);
            if (!kept) continue;
            block.startedAt = kept.startedAt;
            block.endedAt = kept.endedAt;
            paintBlock(pane, block);
          }
          if (!pane.blocks.length) showBlockGutter(pane, false);
          pane.rewriting = null;
          const target = pane.blocks.find(
            (block) => block.bytes?.prompt === focus,
          );
          if (target && target.prompt.marker.line >= 0)
            holdScroll(pane, target.prompt.marker.line);
          if (target) then?.(target);
          updateSticky(pane);
          if (rewriting.again !== undefined) rewrite(pane, rewriting.again);
          giveOutput(pane);
        });
      }),
    );
  };
  // foldBlock and unfoldBlock fold a block's output, or bring it back, by writing the
  // screen again.
  const foldBlock = (pane, block) => {
    const fold = foldInfo(pane, block);
    if (!fold) return false;
    pane.folds.set(fold.prompt, fold);
    foldMemory(pane).add(foldHash(pane, block, fold));
    rewrite(pane, fold.prompt);
    return true;
  };
  // A pane remembers its shells' folds, for as long as the page lasts, by each folded
  // block's command line and output, so that a replay after a reconnect, a tab switch, or a
  // link followed is folded again where the same command and output come back.
  const foldMemory = (pane) => {
    let memory = pane.foldMemory.get(pane.shown);
    if (!memory) pane.foldMemory.set(pane.shown, (memory = new Set()));
    return memory;
  };
  // foldHash is FNV-1a over a block's command line and output bytes.
  const foldHash = (pane, block, fold) => {
    let hash = 0x811c9dc5;
    const add = (byte) => {
      hash ^= byte;
      hash = Math.imul(hash, 0x01000193) >>> 0;
    };
    for (const byte of new TextEncoder().encode(block.command())) add(byte);
    add(0);
    for (const byte of recordSlice(pane, fold.outStart, fold.outEnd) || [])
      add(byte);
    return hash.toString(16) + ":" + (fold.outEnd - fold.outStart);
  };
  // refold folds again, after a replay, the blocks this page had folded in the shell.
  const refold = (pane) => {
    const memory = pane.foldMemory.get(pane.shown);
    if (!memory?.size) return;
    let any = false;
    for (const block of pane.blocks) {
      const fold = foldInfo(pane, block);
      if (fold && memory.has(foldHash(pane, block, fold))) {
        pane.folds.set(fold.prompt, fold);
        any = true;
      }
    }
    if (any) rewrite(pane);
  };
  const unfoldBlock = (pane, block, then) => {
    const prompt = block.bytes?.prompt;
    const fold = pane.folds.get(prompt);
    if (!fold) return false;
    foldMemory(pane).delete(foldHash(pane, block, fold));
    pane.folds.delete(prompt);
    rewrite(pane, prompt, then);
    return true;
  };
  // toggleFold folds or unfolds, or says why a block cannot fold now.
  const toggleFold = (pane, block) => {
    if (folded(pane, block)) unfoldBlock(pane, block);
    else if (!foldBlock(pane, block))
      showNote(
        "This output cannot fold now: it is no longer all kept in this page, or a full-screen program is running.",
        6000,
      );
  };
  // Transcripts (WEB-60): a pane's commands on a page of their own, /_terminal/transcript,
  // which asks the tab that opened it for them by postMessage, so that the output never
  // goes through the server. The panel answers only the pages it opened, with the pane's
  // shell as it is when asked; Refresh on the page asks again.
  const transcriptPath = "/_terminal/transcript";
  const transcriptPages = new Map();
  const openTranscript = (pane, from = null) => {
    const page = window.open(transcriptPath, "_blank");
    if (!page) {
      showNote("The browser blocked opening the transcript.", 6000);
      return;
    }
    transcriptPages.set(page, {
      pane,
      shell: pane.shown,
      from: from?.bytes?.prompt ?? null,
    });
  };
  window.addEventListener("message", (event) => {
    if (
      event.origin !== location.origin ||
      event.data?.type !== "rotari-transcript-show" ||
      typeof event.data.path !== "string" ||
      !event.data.path.startsWith("/") ||
      !transcriptPages.has(event.source)
    )
      return;
    // A file a transcript page saved, its folder shown in the Explorer.
    setOpen(true);
    showDirInExplorer(parentOf(event.data.path));
  });
  window.addEventListener("message", (event) => {
    if (
      event.origin !== location.origin ||
      event.data?.type !== "rotari-transcript-ask"
    )
      return;
    for (const page of [...transcriptPages.keys()])
      if (page.closed) transcriptPages.delete(page);
    const asked = transcriptPages.get(event.source);
    if (!asked) return;
    const { pane, shell, from } = asked;
    let transcript = null;
    let reason = "";
    if (!panes.includes(pane) || !pane.term)
      reason = "The terminal pane it came from has closed.";
    else if (pane.shown !== shell)
      reason = "The terminal pane it came from shows another shell now.";
    else transcript = transcriptOf(pane, from);
    event.source.postMessage(
      { type: "rotari-transcript", transcript, reason },
      location.origin,
    );
  });
  // transcriptOf is a pane's transcript: its shell, when it was taken, and one card per
  // command whose output is all in the kept bytes, from the block whose prompt is at from
  // in the bytes, or from the start with any output before the first prompt as a card of
  // its own; a shell that marks nothing has its kept output as one card.
  const transcriptOf = (pane, from = null) => {
    const record = pane.record;
    const shell = shells.find((item) => item.id === pane.shown);
    const blocks = pane.blocks.filter(
      (block) =>
        block.bytes?.prompt !== null &&
        block.bytes?.prompt !== undefined &&
        block.bytes.prompt >= record.start,
    );
    const cards = [];
    const card = (fields, start, end) => {
      const bytes = recordSlice(pane, start, end);
      return { ...fields, runs: bytes ? sgrRuns(bytes) : [] };
    };
    const at =
      from === null ? 0 : blocks.findIndex((b) => b.bytes.prompt === from);
    if (from === null) {
      const until = blocks.length ? blocks[0].bytes.prompt : record.end;
      if (until > record.start) {
        const before = card(
          { command: null, state: "output" },
          record.start,
          until,
        );
        if (before.runs.some((run) => run.t.trim())) cards.push(before);
      }
    }
    blocks.slice(Math.max(at, 0)).forEach((block, index, rest) => {
      const { outStart, outEnd } = block.bytes;
      if (!block.output || outStart === null) return;
      const end = outEnd ?? rest[index + 1]?.bytes.prompt ?? record.end;
      cards.push(
        card(
          {
            command: block.command(),
            state: blockState(block),
            exit: block.exit,
            dir: block.place?.dir || null,
            startedAt: block.startedAt,
            endedAt: block.endedAt,
          },
          outStart,
          end,
        ),
      );
    });
    return {
      shell: {
        // For the page to ask where the shell is now, and where it started.
        id: pane.shown,
        dir: shell?.dir || "",
        name: shell ? shell.name || "Shell " + shell.number : "Shell",
        project: shell ? projectName(shell) : "",
        basedir: shell?.basedir || "",
      },
      takenAt: new Date().toISOString(),
      // Output before what the page keeps is not in it.
      partial: record.start > 0,
      cards,
    };
  };
  // sgrRuns turns output bytes into runs of text with their style, as the terminal showed
  // them: SGR colours (16, 256, and true colour) and bold, dim, italic, underline, and
  // inverse kept as { t, s: { fg, bg, b, d, i, u, v } }, line breaks as runs of "\n", other
  // escape sequences and control characters left out, and a line written over after a
  // carriage return read as what was written last.
  const sgrRuns = (bytes) => {
    const text = new TextDecoder().decode(bytes);
    let style = {};
    const runs = [];
    let line = [];
    const push = (t) => {
      const last = line.at(-1);
      if (last && JSON.stringify(last.s) === JSON.stringify(style)) last.t += t;
      else line.push({ t, s: { ...style } });
    };
    for (let i = 0; i < text.length;) {
      const c = text[i];
      if (c === "\x1b") {
        const next = text[i + 1];
        if (next === "[") {
          const csi = /^\x1b\[([0-?]*)([ -/]*)([@-~])/.exec(
            text.slice(i, i + 64),
          );
          if (csi) {
            if (csi[3] === "m" && !csi[2]) style = applySgr(style, csi[1]);
            i += csi[0].length;
          } else i += 2;
        } else if (next === "]") {
          const bel = text.indexOf("\x07", i);
          const st = text.indexOf("\x1b\\", i + 2);
          const end =
            bel >= 0 && (st < 0 || bel < st)
              ? bel + 1
              : st >= 0
                ? st + 2
                : text.length;
          i = end;
        } else i += 2;
      } else if (c === "\r") {
        // CR LF, or a CR at the end, ends a line; a CR before more text writes over it.
        if (text[i + 1] !== "\n" && i + 1 < text.length) line = [];
        i++;
      } else if (c === "\n") {
        runs.push(...line, { t: "\n", s: {} });
        line = [];
        i++;
      } else if ((c < " " && c !== "\t") || c === "\x7f") {
        i++;
      } else {
        let j = i;
        while (j < text.length) {
          const d = text[j];
          if (
            d === "\x1b" ||
            d === "\r" ||
            d === "\n" ||
            d === "\x7f" ||
            (d < " " && d !== "\t")
          )
            break;
          j++;
        }
        push(text.slice(i, j));
        i = j;
      }
    }
    runs.push(...line);
    while (runs.length && runs.at(-1).t === "\n") runs.pop();
    return runs;
  };
  // applySgr is a style after SGR parameters.
  const applySgr = (style, params) => {
    const codes =
      params === ""
        ? [0]
        : params.split(";").map((part) => Number(part.split(":")[0]) || 0);
    let s = { ...style };
    for (let k = 0; k < codes.length; k++) {
      const n = codes[k];
      if (n === 0) s = {};
      else if (n === 1) s.b = 1;
      else if (n === 2) s.d = 1;
      else if (n === 3) s.i = 1;
      else if (n === 4) s.u = 1;
      else if (n === 7) s.v = 1;
      else if (n === 22) {
        delete s.b;
        delete s.d;
      } else if (n === 23) delete s.i;
      else if (n === 24) delete s.u;
      else if (n === 27) delete s.v;
      else if (n >= 30 && n <= 37) s.fg = n - 30;
      else if (n >= 90 && n <= 97) s.fg = n - 82;
      else if (n === 39) delete s.fg;
      else if (n >= 40 && n <= 47) s.bg = n - 40;
      else if (n >= 100 && n <= 107) s.bg = n - 92;
      else if (n === 49) delete s.bg;
      else if (n === 38 || n === 48) {
        const key = n === 38 ? "fg" : "bg";
        if (codes[k + 1] === 5) {
          s[key] = Math.max(0, Math.min(255, codes[k + 2] || 0));
          k += 2;
        } else if (codes[k + 1] === 2) {
          s[key] =
            "#" +
            [codes[k + 2], codes[k + 3], codes[k + 4]]
              .map((v) =>
                Math.max(0, Math.min(255, v || 0))
                  .toString(16)
                  .padStart(2, "0"),
              )
              .join("");
          k += 4;
        }
      }
    }
    return s;
  };
  // bytesText is the text of kept output bytes, as copying the screen would give it:
  // escape sequences left out, and a line written over after a carriage return read as
  // what was written last.
  const bytesText = (bytes) =>
    new TextDecoder()
      .decode(bytes)
      .replace(/\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)?/g, "")
      .replace(/\x1b\[[0-?]*[ -\/]*[@-~]/g, "")
      .replace(/\x1b[@-_]/g, "")
      .split("\n")
      .map((line) => {
        const parts = line.replace(/\r+$/, "").split("\r");
        return parts.at(-1).trimEnd();
      })
      .join("\n")
      .trimEnd();
  const folded = (pane, block) =>
    Boolean(block.fold) && pane.folds.has(block.bytes?.prompt);
  // decorateFold makes the folded line a button that unfolds.
  const decorateFold = (pane, block) => {
    const { term } = pane;
    block.fold.decoration?.dispose();
    block.fold.decoration = term.registerDecoration({
      marker: block.fold.place.marker,
      x: 0,
      width: term.cols,
    });
    block.fold.decoration?.onRender((element) => {
      if (element.classList.contains("terminal-fold")) return;
      element.classList.add("terminal-fold");
      element.style.width = "100%";
      element.setAttribute("role", "button");
      element.title = "Unfold this command's output";
      for (const type of ["mousedown", "mouseup"])
        element.addEventListener(type, (event) => event.stopPropagation());
      element.addEventListener("click", (event) => {
        event.stopPropagation();
        unfoldBlock(pane, block);
      });
    });
  };
  // dropBlocks forgets a pane's blocks, as when its screen is reset for a replay.
  const dropBlocks = (pane) => {
    const blocks = pane.blocks || [];
    pane.blocks = [];
    pane.place = null;
    pane.hovered = null;
    blocks.forEach(disposeBlock);
    updateSticky(pane);
    updateFloat(pane);
  };
  // readBlockMark adds one mark to the pane's blocks. A block's times come only from
  // output after the replay, as the replay keeps none.
  const readBlockMark = (pane, data) => {
    const { term } = pane;
    const [kind, ...rest] = data.split(";");
    // Where in the kept bytes this mark is, as scanned before xterm.js parsed it; a scan
    // that saw another mark has lost its way, and no block folds until the next reset.
    let mark = pane.markQueue.shift();
    if (mark && mark.kind !== kind) {
      pane.markQueue = [];
      pane.marksLost = true;
      mark = undefined;
    }
    if (pane.marksLost) mark = undefined;
    // Marks in the alternate screen, under vim or less, say nothing of the shell's.
    if (term.buffer.active.type === "alternate") return true;
    const blocks = pane.blocks;
    const last = blocks.at(-1);
    // rotari's zsh says where its cursor is in the line before each redraw.
    if (kind.startsWith("rotari_cursor=")) {
      const index = Number(kind.slice("rotari_cursor=".length));
      if (last && !last.ended && !last.output && Number.isInteger(index))
        last.lineCursor = index;
      return true;
    }
    const now = pane.blocksLive ? Date.now() : null;
    if (kind === "A") {
      // A prompt without D before it ends the last command without an exit code.
      if (last && !last.ended) {
        last.ended = true;
        paintBlock(pane, last);
      }
      const block = {
        prompt: blockPlace(term),
        // Where its prompt, output, and end are in the kept bytes, for folding.
        bytes: { prompt: mark?.at ?? null, outStart: null, outEnd: null },
        input: null,
        output: null,
        end: null,
        ended: false,
        exit: null,
        startedAt: null,
        endedAt: null,
        command: () => blockCommand(pane, block),
        // A separator sets a prompt apart from the last command's output, not from an
        // empty prompt before it.
        separated: Boolean(last?.output),
        decoration: null,
        // rotari's zsh says on A that a click can put its cursor at a character index.
        goto: rest.includes("rotari_goto=1"),
        // Where the command runs, as the shell said before this prompt (OSC 7).
        place: pane.place,
      };
      const marker = block.prompt.marker;
      if (!marker || marker.isDisposed) return true;
      // Output scrolled out of the scrollback, or cleared, takes its blocks with it.
      marker.onDispose(() => {
        const at = pane.blocks.indexOf(block);
        if (at >= 0) pane.blocks.splice(at, 1);
        disposeBlock(block);
      });
      blocks.push(block);
      showBlockGutter(pane, true);
      decorateBlock(pane, block);
    } else if (!last || last.ended) {
      // A mark of a block whose prompt is not here, or after its end, has nothing to add to.
    } else if (kind === "rotari_fold") {
      // The line the page wrote in place of a folded output's middle.
      if (last.output) {
        last.fold = { place: blockPlace(term), decoration: null };
        decorateFold(pane, last);
      }
    } else if (kind === "B" && !last.output) {
      // bash says B again where it draws the prompt again, after Ctrl+L or a list of
      // completions: the command line starts there now.
      last.input?.marker?.dispose();
      last.input = blockPlace(term);
    } else if (kind === "C" && !last.output) {
      last.output = blockPlace(term);
      last.bytes.outStart = mark?.after ?? null;
      last.startedAt = now;
      // C may say the command line, percent-encoded, as kitty sends it and rotari's zsh
      // does; a line that does not decode is left to the screen's text.
      const said = rest.find((part) => part.startsWith("cmdline_url="));
      if (said !== undefined) {
        try {
          last.commandLine = decodeURIComponent(
            said.slice("cmdline_url=".length),
          );
        } catch {}
      }
      paintBlock(pane, last);
    } else if (kind === "D") {
      last.end = blockPlace(term);
      last.bytes.outEnd = mark?.at ?? null;
      last.ended = true;
      last.foldable = Boolean(foldInfo(pane, last));
      last.endedAt = last.startedAt === null ? null : now;
      const exit = rest[0] === undefined ? NaN : Number(rest[0]);
      last.exit = rest[0] !== "" && Number.isInteger(exit) ? exit : null;
      if (blockState(last) === "failed") decorateBlock(pane, last);
      else paintBlock(pane, last);
      // The sticky line and the buttons show its end, whether its decoration is drawn or not.
      if (pane.stickyBlock === last) updateSticky(pane);
      if (pane.hovered === last) updateFloat(pane);
    }
    return true;
  };
  // blockText is the buffer's text from one place to another, wrapped lines joined and
  // the ends of others trimmed.
  const blockText = (term, from, to) => {
    const buffer = term.buffer.active;
    const first = from?.marker?.line ?? -1;
    const last = to?.marker?.line ?? -1;
    if (first < 0 || last < first) return "";
    let text = "";
    for (let y = first; y <= last; y++) {
      const line = buffer.getLine(y);
      if (!line) break;
      if (y > first && !line.isWrapped) text = text.trimEnd() + "\n";
      text += line.translateToString(
        false,
        y === first ? from.x : 0,
        y === last ? to.x : line.length,
      );
    }
    return text.trimEnd();
  };
  // blockCommand is a block's command line, as the shell said it in C, or as the screen
  // shows it from B to C.
  // A command line the shell said in C is taken over the screen's, which a prompt may have
  // redrawn before the command ran, as a transient prompt does.
  const blockCommand = (pane, block) => {
    if (block.commandLine !== undefined) return block.commandLine.trim();
    return block.input && block.output
      ? blockText(pane.term, block.input, block.output).trim()
      : "";
  };
  // blockOutputEnd is where a block's output ends: at D, or else where the next prompt
  // starts, or else where the cursor is, while it runs.
  const blockOutputEnd = (pane, block) => {
    if (block.end) return block.end;
    const next = pane.blocks[pane.blocks.indexOf(block) + 1];
    if (next) return next.prompt;
    const buffer = pane.term.buffer.active;
    return {
      marker: { line: buffer.baseY + buffer.cursorY },
      x: buffer.cursorX,
    };
  };
  // A folded block's output is read from the kept bytes, not the folded screen.
  const blockOutput = (pane, block) => {
    if (!block.output) return "";
    if (folded(pane, block)) {
      const { outStart, outEnd } = block.bytes;
      const bytes = recordSlice(pane, outStart, outEnd);
      if (bytes) return bytesText(bytes);
    }
    return blockText(pane.term, block.output, blockOutputEnd(pane, block));
  };
  // selectBlockOutput selects a block's output in the terminal, as dragging over it would.
  const selectBlockOutput = (pane, block) => {
    const { term } = pane;
    const from = block.output;
    const to = blockOutputEnd(pane, block);
    const length =
      (to.marker.line - from.marker.line) * term.cols + to.x - from.x;
    if (from.marker.line < 0 || length <= 0) return;
    term.select(from.x, from.marker.line, length);
    term.focus();
  };
  // openBlockMenu is what clicking a block's mark offers. Typing the command again goes
  // through the send buttons' rules: never Enter, and only at the shell's prompt.
  const openBlockMenu = (event, pane, block) => {
    event.stopPropagation();
    if (pane !== focused) focusPane(pane);
    const output = blockOutput(pane, block);
    const command = block.command();
    const oneLine = !command.includes("\n");
    openPanelMenu(event, [
      [
        "Copy command",
        () => copyText(command, "the command"),
        Boolean(command),
      ],
      ["Copy output", () => copyText(output, "the output"), Boolean(output)],
      [
        "Select output",
        () =>
          folded(pane, block)
            ? unfoldBlock(pane, block, (shown) =>
                selectBlockOutput(pane, shown),
              )
            : selectBlockOutput(pane, block),
        Boolean(output),
      ],
      // Only an output long enough to fold, or folded, is offered either.
      ...(folded(pane, block)
        ? [["Unfold output", () => unfoldBlock(pane, block), true]]
        : block.foldable
          ? [["Fold output", () => toggleFold(pane, block), true]]
          : []),
      [
        oneLine
          ? "Type command again"
          : "Type command again (only a one-line command)",
        () => typeAtPrompt(pane.shown, command, "the command"),
        Boolean(command) && oneLine,
      ],
      ["Open transcript from here", () => openTranscript(pane, block), true],
    ]);
  };
  // holdScroll scrolls a pane to line, or without one to the bottom, wherever that is as
  // output comes, and keeps it there for a moment. xterm.js follows its scroll bar
  // asynchronously, so on a loaded page a scroll event for where the bar was a little
  // earlier, such as the bottom while a replay was still being written, can arrive after
  // this and move the view back. Anything the viewer does to scroll, or half a second,
  // ends the hold.
  const holdScroll = (pane, line = null) => {
    const { term, viewport } = pane;
    // A newer hold, such as a command chosen just after a replay, replaces the one before.
    pane.releaseScroll?.();
    const target = () => line ?? term.buffer.active.baseY;
    term.scrollToLine(target());
    const kinds = ["wheel", "keydown", "mousedown", "touchstart"];
    let release = null;
    // A late scroll comes as xterm.js's onScroll, or, when its scroll bar catches up with
    // where it was, as only the viewport's own scroll event, which xterm.js reads without
    // firing onScroll: both bring the view back. The viewer's own scroll ends the hold first.
    let held = true;
    const repin = () => {
      if (held && term.buffer.active.viewportY !== target())
        term.scrollToLine(target());
    };
    const watch = term.onScroll(repin);
    // xterm.js moves the view in its own listener on the scroll bar, which runs after this
    // one, capturing above it; so look once the event is over.
    const repinLater = () => setTimeout(repin, 0);
    viewport.addEventListener("scroll", repinLater, true);
    // Half a second, and longer, up to three, while xterm.js's scroll bar has not caught up
    // with the line: on a slow host its late scroll events come after half a second.
    const settled = () => {
      const bar = term.element?.querySelector(".xterm-viewport");
      const buffer = term.buffer.active;
      if (!bar || !buffer.length || !bar.scrollHeight) return true;
      const row = bar.scrollHeight / buffer.length;
      return Math.abs(bar.scrollTop - buffer.viewportY * row) < row;
    };
    const began = Date.now();
    let timer = null;
    const wait = (delay) => {
      timer = setTimeout(() => {
        if (settled() || Date.now() - began >= 3000) release();
        else wait(100);
      }, delay);
    };
    wait(500);
    release = () => {
      held = false;
      if (pane.releaseScroll === release) pane.releaseScroll = null;
      clearTimeout(timer);
      watch.dispose();
      viewport.removeEventListener("scroll", repinLater, true);
      for (const kind of kinds)
        viewport.removeEventListener(kind, release, true);
    };
    for (const kind of kinds) viewport.addEventListener(kind, release, true);
    pane.releaseScroll = release;
  };
  // The sticky line (WEB-59): while the top line in view is a command's output and its
  // prompt is above the view, a line over the pane's first row says which command it is,
  // with its mark; clicking it goes to the prompt. One switch, remembered by the browser,
  // turns it off for every pane.
  let stickyOn = true;
  try {
    stickyOn = localStorage.getItem(stickyKey) !== "0";
  } catch {}
  const updateSticky = (pane) => {
    const { term, viewport } = pane;
    if (!term || !viewport) return;
    const buffer = term.buffer.active;
    const top = buffer.viewportY;
    const block =
      stickyOn && buffer.type !== "alternate" && pane.blocks?.length
        ? blockAt(pane, top)
        : null;
    const shows =
      block &&
      block.output &&
      block.prompt.marker.line >= 0 &&
      block.prompt.marker.line < top &&
      block.output.marker.line >= 0 &&
      block.output.marker.line <= top;
    let sticky = pane.sticky;
    if (!shows) {
      if (sticky) sticky.hidden = true;
      pane.stickyBlock = null;
      return;
    }
    if (!sticky) {
      sticky = document.createElement("div");
      sticky.className = "terminal-sticky";
      sticky.setAttribute("role", "button");
      sticky.append(
        makeElement("span", "terminal-commands-state terminal-sticky-mark"),
        makeElement("span", "terminal-sticky-command"),
      );
      // The line is the panel's, not text to select or a click for the shell.
      for (const type of ["mousedown", "mouseup"])
        sticky.addEventListener(type, (event) => event.stopPropagation());
      sticky.addEventListener("click", (event) => {
        event.stopPropagation();
        if (pane.stickyBlock) goToBlock(pane, pane.stickyBlock);
      });
      viewport.append(sticky);
      pane.sticky = sticky;
    }
    pane.stickyBlock = block;
    sticky.hidden = false;
    const command = block.command();
    const first = command.split("\n")[0];
    sticky.querySelector(".terminal-sticky-command").textContent =
      "$ " + first + (command.includes("\n") ? " \u2026" : "");
    sticky.querySelector(".terminal-sticky-mark").dataset.state =
      blockState(block);
    sticky.title = blockTitle(block) + "\nClick to go to its prompt.";
    // The terminal's own font, a row high.
    const screen = term.element?.querySelector(".xterm-screen");
    const row = screen && term.rows ? screen.clientHeight / term.rows : 0;
    sticky.style.fontFamily = term.options.fontFamily || "";
    sticky.style.fontSize = (term.options.fontSize || 14) + "px";
    sticky.style.height = row ? row + "px" : "";
    sticky.style.lineHeight = row ? row + "px" : "";
  };
  const setSticky = (on) => {
    stickyOn = on;
    try {
      localStorage.setItem(stickyKey, on ? "1" : "0");
    } catch {}
    for (const pane of panes) updateSticky(pane);
  };
  // goToBlock scrolls a pane to a block's prompt, and lights the prompt up for a moment.
  const goToBlock = (pane, block) => {
    closeDropdown();
    const line = block.prompt.marker.line;
    if (line < 0) return;
    holdScroll(pane, line);
    updateSticky(pane);
    clearTimeout(block.flashTimer);
    block.flash = true;
    paintBlock(pane, block);
    block.flashTimer = setTimeout(() => {
      block.flash = false;
      paintBlock(pane, block);
    }, 1500);
    pane.term.focus();
  };
  // Commands: the focused pane's commands, newest first, from its blocks. Choosing one goes
  // to its prompt; a row copies its output or its command line. The pulldowns offer
  // the other basedirs and projects, whose commands the server heard from their shells: a
  // row of those copies its command line, or types it at the prompt without running it.
  const openCommands = (anchor) => {
    const pane = focused;
    if (pane.shown === null) {
      closeDropdown();
      return;
    }
    const id = pane.shown;
    // The basedir and project the pane's own commands belong to, which the server says.
    let own = null;
    openDropdown(anchor, {
      label: "Commands",
      items: "commands",
      className: "terminal-commands",
      failed: "Cannot list the commands: ",
      load: async (selection) => {
        const answer = await fetchShellJSON(id, "commands", selection);
        if (answer.error) return answer;
        own ||= { basedir: answer.basedir, project: answer.project };
        if (answer.basedir !== own.basedir || answer.project !== own.project)
          return { ...answer, others: answer.commands };
        return {
          ...answer,
          blocks: pane.blocks.filter((block) => block.output).reverse(),
        };
      },
      show: (list, wanted, { blocks, others }) => {
        if (others) {
          if (!others.length)
            list.append(
              makeElement(
                "div",
                "terminal-dirs-empty",
                "No commands yet in this project.",
              ),
            );
          for (const entry of others)
            if (!wanted || entry.command.toLowerCase().includes(wanted))
              list.append(otherCommandRow(id, entry));
          return;
        }
        if (!blocks.length) {
          list.append(
            makeElement(
              "div",
              "terminal-dirs-empty",
              "No commands yet. They are listed from shells that mark them, as bash and zsh do here unless --terminal-shell-integration=false.",
            ),
          );
          return;
        }
        for (const block of blocks) {
          const command = block.command();
          if (!wanted || command.toLowerCase().includes(wanted))
            list.append(commandRow(pane, block, command));
        }
      },
      choose: (row) =>
        row.block ? goToBlock(pane, row.block) : typeCommand(id, row.command),
    });
  };
  const typeCommand = async (id, command) => {
    closeDropdown();
    await typeAtPrompt(id, command, "the command");
  };
  // otherCommandRow is a command of another basedir or project, which has no block here.
  const otherCommandRow = (id, entry) => {
    const row = makeElement("div", "terminal-dirs-row");
    row.setAttribute("role", "option");
    row.command = entry.command;
    const state = makeElement("span", "terminal-commands-state");
    state.dataset.state =
      entry.exit === undefined ? "unknown" : entry.exit === 0 ? "ok" : "failed";
    const ended = new Date(entry.ended_at).toLocaleString();
    const detail =
      (entry.exit === undefined ? "" : "exit " + entry.exit + " \u00b7 ") +
      ended;
    row.append(
      state,
      makeElement("span", "terminal-dirs-path", entry.command),
      makeElement("span", "terminal-dirs-detail", detail),
    );
    row.title = entry.command + "\n" + detail;
    // A line break or other control character would run or edit the line when typed.
    const typable = !/[\x00-\x1f\x7f]/.test(entry.command);
    if (typable) {
      row.onclick = (event) => {
        if (!event.target.closest("button")) typeCommand(id, entry.command);
      };
    } else {
      row.setAttribute("aria-disabled", "true");
      row.title +=
        "\nIt has a control character, so it can be copied but not typed.";
    }
    const actions = makeElement(
      "span",
      "terminal-dirs-actions terminal-commands-actions",
    );
    const button = makeElement("button", "", "Copy command");
    button.type = "button";
    button.onclick = (event) => {
      event.stopPropagation();
      closeDropdown(true);
      copyText(entry.command, "the command");
    };
    actions.append(button);
    row.append(actions);
    return row;
  };
  const commandRow = (pane, block, command) => {
    const row = makeElement("div", "terminal-dirs-row");
    row.setAttribute("role", "option");
    row.block = block;
    const state = makeElement("span", "terminal-commands-state");
    state.dataset.state = blockState(block);
    const isFolded = folded(pane, block);
    row.append(
      state,
      makeElement("span", "terminal-dirs-path", command || "(no command line)"),
      makeElement(
        "span",
        "terminal-dirs-detail",
        blockEnd(block) + (isFolded ? " \u00b7 folded" : ""),
      ),
    );
    row.title = blockTitle(block);
    row.onclick = (event) => {
      if (!event.target.closest("button")) goToBlock(pane, block);
    };
    const actions = makeElement(
      "span",
      "terminal-dirs-actions terminal-commands-actions",
    );
    const copy = (label, enabled, run) => {
      const button = makeElement("button", "", label);
      button.type = "button";
      button.disabled = !enabled;
      button.onclick = (event) => {
        event.stopPropagation();
        closeDropdown(true);
        run();
      };
      actions.append(button);
    };
    // In the order of the buttons on a block's prompt line.
    if (isFolded || block.foldable)
      copy(isFolded ? "Unfold" : "Fold", true, () => toggleFold(pane, block));
    copy("Copy command", command, () => copyText(command, "the command"));
    copy("Copy output", block.output, () => copyBlockOutput(pane, block));
    row.append(actions);
    return row;
  };
  // isAnswer matches what xterm.js says by itself to output that asks: its attributes, its
  // status, the cursor's position, a mode, the size, a color, a setting, or the focus. Output
  // shown again asks again, and the answer would be typed into whatever runs by then. The
  // viewer's input comes to onData too, and is sent even meanwhile.
  const isAnswer =
    /^\u001b(?:\[(?:[?>]?[\d;]*c|0n|\??\d+;\d+R|\??\d+;\d+\$y|\d+;\d+;\d+t|[IO])|P[01]\$r[^]*\u001b\\|\](?:4;\d+|1[0-2]);rgb:[^]*\u001b\\)$/;
  // openTerminal gives a pane its screen, inside its viewport.
  const openTerminal = (pane) => {
    const { viewport } = pane;
    // xterm.js keeps 1000 lines by default, fewer than the 256 KiB replayed after a
    // link usually holds, so what the server kept would be cut short here.
    const term = new window.Terminal({
      scrollback: terminalScrollback,
      cursorBlink: true,
      fontFamily: fontFamily(),
      fontSize: savedFontSize(),
      macOptionIsMeta: optionMeta,
      theme: theme(),
      // Blocks' marks are decorations, which xterm.js 5.5 offers only as a proposed API.
      allowProposedApi: true,
      linkHandler: osc8Links(pane),
    });
    const fit = new window.FitAddon.FitAddon();
    pane.term = term;
    pane.fit = fit;
    term.loadAddon(fit);
    term.loadAddon(
      new window.WebLinksAddon.WebLinksAddon((event, uri) =>
        openWebAddress(uri, event),
      ),
    );
    term.registerLinkProvider(outputLinkProvider(pane));
    pane.blocks = [];
    pane.place = null;
    pane.blocksLive = false;
    pane.foldMemory = new Map();
    resetRecord(pane);
    term.parser.registerOscHandler(blockMark, (data) =>
      readBlockMark(pane, data),
    );
    term.parser.registerOscHandler(7, (data) => readDirMark(pane, data));
    term.parser.registerOscHandler(52, (data) => readProgramCopy(pane, data));
    term.open(viewport);
    // A wheel over a pane is the terminal's, never the page's: xterm.js leaves one that its
    // view cannot follow, past either end of the output, to scroll the page behind the
    // panel. Over the pane's own lines, such as the sticky one, it scrolls the terminal
    // under them. Ctrl+wheel still zooms the page.
    viewport.addEventListener(
      "wheel",
      (event) => {
        if (event.ctrlKey) return;
        event.preventDefault();
        if (!term.element.contains(event.target))
          term.element
            .querySelector(".xterm-screen")
            ?.dispatchEvent(new WheelEvent("wheel", event));
      },
      { passive: false },
    );
    viewport.addEventListener("mousemove", (event) => hoverBlock(pane, event));
    viewport.addEventListener("mouseleave", () => hoverBlock(pane, null));
    clickToMove(pane);
    viewport.addEventListener("contextmenu", (event) =>
      openTerminalMenu(pane, event),
    );
    fit.fit();
    term.onData((data) => {
      if (pane.answered && isAnswer.test(data)) return;
      send(pane, new TextEncoder().encode(data));
      // Enter may have changed the shell's directory, which the Explorer follows.
      if (pane === focused && data.includes("\r")) explorerSoon();
    });
    term.onBinary((data) =>
      send(
        pane,
        Uint8Array.from(data, (character) => character.charCodeAt(0)),
      ),
    );
    // xterm.js's onScroll is only for output moving the view: a scroll by the viewer, with
    // the wheel or the scroll bar, fires none, so the viewport's own scroll events count
    // too. They do not bubble; a listener here hears them while capturing, after xterm.js
    // has moved its view, as its listener is on the element itself.
    const followScroll = () => {
      updateSticky(pane);
      updateFloat(pane);
    };
    term.onScroll(followScroll);
    viewport.addEventListener("scroll", followScroll, true);
    term.onResize(({ rows, cols }) => {
      updateSticky(pane);
      if (dragging) pane.heldResize = { rows, cols };
      else send(pane, JSON.stringify({ type: "resize", rows, cols }));
    });
    // A pane just removed or out of sight measures as nothing.
    pane.observer = new ResizeObserver(() => {
      if (!panel.hidden && viewport.clientWidth) fit.fit();
    });
    pane.observer.observe(viewport);
  };
  const start = async () => {
    build();
    showStatus(focused, "Loading the terminal...");
    try {
      await loadAssets();
    } catch (error) {
      showStatus(focused, error.message);
      settleSend(focused, error.message);
      return;
    }
    openTerminal(focused);
    // The theme can change by the viewer's choice or by the system's.
    new MutationObserver(applyTheme).observe(root, {
      attributes: true,
      attributeFilter: ["data-theme"],
    });
    matchMedia?.("(prefers-color-scheme: dark)").addEventListener?.(
      "change",
      applyTheme,
    );
    // A font that arrives late changes the size of every cell.
    document.fonts?.ready.then(() => {
      for (const pane of panes) pane.term.options.fontFamily = fontFamily();
      fitPanes();
    });
    // A page opened in the background waits to be looked at before taking a shell.
    if (document.hidden) {
      showStatus(focused, "Waiting for this tab to be shown.");
      focused.whenVisible = () => begin();
    } else {
      await begin();
    }
    focused.term.focus();
  };
  const setOpen = (open) => {
    root.classList.toggle("terminal-open", open);
    document
      .getElementById("terminal-button")
      ?.setAttribute("aria-pressed", String(open));
    remember(open);
    if (!panel) {
      if (open)
        start().catch((error) => {
          console.error(error);
          showStatus(focused, "The terminal could not start: " + error.message);
          settleSend(focused, "The terminal could not start: " + error.message);
        });
      return;
    }
    panel.hidden = !open;
    if (!open) closeOverview();
    if (open && focused.term) {
      fitPanes();
      focused.term.focus();
      // Opened again with nothing to show, or asked for a new shell.
      if (newAsked || (startAsked && focused.shown === null)) begin();
    }
  };
  // tellOpener sends a window's news to the page that opened it, if it is still there and
  // still this server's.
  const tellOpener = (message) => {
    try {
      if (window.opener && !window.opener.closed)
        window.openerPage().postMessage(message, location.origin);
    } catch {}
  };
  // letGo gives up every pane's connection, saying nothing of it, and closes the panel
  // without remembering that, for the window to take the shells.
  const letGo = () => {
    groupSerial++;
    beginSerial++;
    for (const pane of panes) {
      clearTimeout(pane.retryTimer);
      pane.whenVisible = null;
      pane.connectSerial++;
      const { socket } = pane;
      pane.socket = null;
      socket?.close();
      pane.queue = emptyQueue();
      settleSend(
        pane,
        "The terminal moved to its own window, so nothing was sent.",
      );
    }
    closeOverview();
    root.classList.remove("terminal-open");
    document
      .getElementById("terminal-button")
      ?.setAttribute("aria-pressed", "false");
    if (panel) panel.hidden = true;
  };
  // A closed window sends no word, so the page looks.
  const watchWindow = () => {
    clearTimeout(windowTimer);
    windowTimer = setTimeout(() => {
      if (!terminalWindow) return;
      if (terminalWindow.closed) windowGone();
      else watchWindow();
    }, 500);
  };
  const useWindow = (opened, windowID = "") => {
    terminalWindow = opened;
    awaitingWindow = false;
    try {
      if (windowID) sessionStorage.setItem(windowTokenKey, windowID);
      sessionStorage.setItem(windowedKey, "1");
    } catch (error) {
      console.error("The terminal could not remember its window:", error);
      showNote("The browser could not remember the terminal's window.", 6000);
    }
    watchWindow();
  };
  const followed = () => {
    try {
      return sessionStorage.getItem(followedKey);
    } catch {
      return null;
    }
  };
  const rememberFollowed = (path) => {
    try {
      sessionStorage.setItem(followedKey, path);
    } catch {}
  };
  // followPage has the window show this page's project or basedir, when it is not the one
  // the window last followed. A page of no project, such as Activity, leaves it.
  const followPage = (force = false) => {
    if (!projectLinked) return;
    const path = projectPath();
    if (pageOfPath(path).global || (!force && path === followed())) return;
    rememberFollowed(path);
    terminalWindow.postMessage(
      { type: "rotari-terminal-follow", path },
      location.origin,
    );
  };
  // popOut moves the panel to a window of its own, with the panes this browser tab has for
  // each project. It opens the window before anything else, since a browser allows one only
  // straight from a click.
  const popOut = () => {
    rememberLayout();
    let windowID;
    try {
      windowID =
        "rotari-terminal-" +
        [...window.crypto.getRandomValues(new Uint8Array(16))]
          .map((byte) => byte.toString(16).padStart(2, "0"))
          .join("");
    } catch (error) {
      console.error("The terminal could not identify its window:", error);
      showBriefly(focused, "The terminal could not open its own window.");
      return;
    }
    const handover = {};
    try {
      for (let index = 0; index < sessionStorage.length; index++) {
        const key = sessionStorage.key(index);
        if (isHandoverKey(key)) handover[key] = sessionStorage.getItem(key);
      }
    } catch {}
    const address =
      windowPath +
      (projectLinked ? projectPath() : terminalPath) +
      "#" +
      encodeURIComponent(JSON.stringify(handover));
    const opened = window.openWindowFromPage(
      address,
      windowID,
      "popup,width=900,height=600",
    );
    if (!opened) {
      showBriefly(
        focused,
        "The browser blocked the window. Allow pop-ups for this site to use it.",
      );
      focused.term?.focus();
      return;
    }
    letGo();
    useWindow(opened, windowID);
    rememberFollowed(projectPath());
  };
  // windowGone puts the panel back where it was, with the panes the window last had for
  // this project.
  const windowGone = () => {
    if (!terminalWindow && !awaitingWindow) return;
    clearTimeout(windowTimer);
    readTerminalContext();
    if (projectLinked) {
      while (panes.length > 1) closePane(panes[panes.length - 1]);
      terminalPath = groupPath(pagePath());
    } else {
      groupSerial++;
      beginSerial++;
      groupPending = true;
      resetGroupPanes();
    }
    terminalWindow = null;
    awaitingWindow = false;
    try {
      sessionStorage.removeItem(windowedKey);
      sessionStorage.removeItem(windowTokenKey);
    } catch (error) {
      console.warn("The terminal could not forget its window:", error);
    }
    if (!panel) {
      setOpen(true);
      return;
    }
    setOpen(true);
    begin();
  };
  // Back to page closes the window, and the page that opened it shows the panel again.
  const backToPage = () => {
    if (!window.opener || window.opener.closed) {
      showBriefly(
        focused,
        "The page that opened this window is gone, so the terminal stays here.",
      );
      return;
    }
    tellOpener({ type: "rotari-terminal-back" });
    window.close();
  };
  // sendToWindow has the window type text into its focused pane, and returns what stopped
  // it. A pane in another project than the page's is named in sentToProject.
  let sendSerial = 0;
  let sentToProject = "";
  const sendsWaiting = new Map();
  const sendWait = 10000;
  const sendToWindow = (text) => {
    const id = ++sendSerial;
    const answer = new Promise((resolve) => {
      const timer = setTimeout(() => {
        sendsWaiting.delete(id);
        resolve("The terminal's window did not answer, so nothing was sent.");
      }, sendWait);
      sendsWaiting.set(id, (reply) => {
        clearTimeout(timer);
        sendsWaiting.delete(id);
        resolve(reply);
      });
    });
    terminalWindow.postMessage(
      { type: "rotari-terminal-send", id, text, path: projectPath() },
      location.origin,
    );
    terminalWindow.focus();
    return answer;
  };
  // In the window, only the page that opened it sends, from this server.
  addEventListener("message", async (event) => {
    if (
      !inWindow ||
      event.origin !== location.origin ||
      !window.opener ||
      event.source !== window.openerPage()
    )
      return;
    const { type, id, text, path, place } = event.data || {};
    if (type === "rotari-terminal-send" && typeof text === "string") {
      const problem = await sendToPane(focused, text);
      const elsewhere =
        !problem &&
        typeof path === "string" &&
        groupPath(path) !== terminalPath;
      tellOpener({
        type: "rotari-terminal-sent",
        id,
        problem,
        project: elsewhere ? projectName(here) : "",
      });
    } else if (type === "rotari-terminal-follow" && typeof path === "string") {
      if (!path.startsWith("/") || path.startsWith("//")) return;
      if (projectLinked && groupPath(path) !== terminalPath) {
        location.assign(windowPath + projectPath(path));
      }
    } else if (
      type === "rotari-terminal-here" &&
      typeof path === "string" &&
      typeof place === "string"
    ) {
      // Only a path on this server: one starting // would be another.
      if (!path.startsWith("/") || path.startsWith("//")) return;
      window.focus();
      if (!projectLinked) {
        switchGroup(path, false);
        placeOverride = place;
        newAsked = true;
        begin();
      } else if (groupPath(path) === terminalPath) {
        placeOverride = place;
        newAsked = true;
        begin();
      } else {
        location.assign(
          windowPath +
            projectPath(path) +
            (place ? "?start=" + encodeURIComponent(place) : ""),
        );
      }
    }
  });
  const goWithTerminal = (source, path) => {
    if (!terminalWindow || source !== terminalWindow || !localPath(path))
      return;
    rememberFollowed(projectPath(path));
    location.assign(path);
  };
  if (!inWindow) window.goWithTerminal = goWithTerminal;
  // Only this server's pages, and only the window this page opened, have a say. A page
  // loaded while the panel was in a window takes the first that says it is there.
  addEventListener("message", (event) => {
    if (
      inWindow ||
      event.origin !== location.origin ||
      typeof event.data?.type !== "string"
    )
      return;
    const { type } = event.data;
    const acceptContext = () => {
      const { linked, path, shared } = event.data;
      if (typeof linked !== "boolean" || !localPath(path)) return false;
      const wasLinked = projectLinked;
      if (!shared || !readTerminalContext()) {
        projectLinked = linked;
        terminalPath = groupPath(path);
        rememberTerminalContext();
        updateProjectLinkButton();
      }
      return !wasLinked && projectLinked;
    };
    if (type === "rotari-terminal-window" && awaitingWindow && event.source) {
      try {
        const expected = sessionStorage.getItem(windowTokenKey);
        if (expected && event.data.windowID !== expected) return;
      } catch (error) {
        console.warn("The terminal could not identify its window:", error);
      }
      const relinked = acceptContext();
      useWindow(event.source);
      followPage(relinked);
      return;
    }
    if (!terminalWindow || event.source !== terminalWindow) return;
    if (type === "rotari-terminal-context") {
      if (acceptContext()) followPage(true);
    } else if (type === "rotari-terminal-saved") {
      try {
        for (const [key, value] of Object.entries(event.data.entries || {})) {
          if (!isPaneKey(key)) continue;
          if (typeof value === "string") sessionStorage.setItem(key, value);
          else sessionStorage.removeItem(key);
        }
      } catch {}
    } else if (type === "rotari-terminal-back") {
      windowGone();
    } else if (type === "rotari-terminal-go") {
      goWithTerminal(event.source, event.data.path);
    } else if (
      type === "rotari-terminal-sent" &&
      sendsWaiting.has(event.data.id)
    ) {
      const { problem, project } = event.data;
      if (!problem && typeof project === "string") sentToProject = project;
      sendsWaiting.get(event.data.id)(
        typeof problem === "string" ? problem : null,
      );
    }
  });
  window.toggleTerminalPanel = () => {
    if (terminalWindow) {
      terminalWindow.focus();
      return;
    }
    // Opening the panel now would take the shells from a window about to answer.
    if (awaitingWindow) return;
    const open = !root.classList.contains("terminal-open");
    startAsked = open;
    setOpen(open);
  };
  // openTerminalHere starts a new shell in this page's place, such as the run's directory.
  window.openTerminalHere = () => {
    if (demo) {
      startAsked = true;
      setOpen(true);
      showNote(demo.refusal, 6000);
      return;
    }
    if (terminalWindow) {
      terminalWindow.postMessage(
        {
          type: "rotari-terminal-here",
          path: projectPath(),
          place: pagePlace(),
        },
        location.origin,
      );
      terminalWindow.focus();
      return;
    }
    if (awaitingWindow) return;
    if (!projectLinked) {
      switchGroup(groupPath(pagePath()), false);
      placeOverride = pagePlace();
    }
    newAsked = true;
    setOpen(true);
  };
  // Before the page is drawn, so a panel left open does not make it jump.
  applySavedSizes();
  applyPlace();
  wideWindow?.addEventListener?.("change", applyPlace);
  if (remembered() && !awaitingWindow) root.classList.add("terminal-open");
  if (rememberedMaximized()) root.classList.add("terminal-maximized");
  addEventListener("resize", applySavedSizes);
  // pastableText is text with only its lines and tabs left. A log's colours mean nothing
  // at a prompt, and an escape could end a bracketed paste and run what followed it.
  const pastableText = (text) =>
    text
      .replace(/\u001b\][^\u0007\u001b]*(?:\u0007|\u001b\\)?/g, "")
      .replace(/\u001b\[[0-?]*[ -/]*[@-~]/g, "")
      .replace(/\r\n?/g, "\n")
      .replace(/[\u0000-\u0008\u000b-\u001f\u007f-\u009f]/g, "")
      .replace(/\n+$/, "");
  // Well under what the server takes in one message, in any encoding.
  const pasteLimit = 256 * 1024;
  // sendToTerminal types a command into the focused pane's shell, without running it,
  // and returns what stopped it, if anything. It starts no shell and takes none from
  // another browser tab: having a command to hand is no reason for either.
  window.sendToTerminal = async (text, { pasted = false } = {}) => {
    if (demo) return demo.refusal;
    if (pasted) {
      text = pastableText(text);
      if (text.length > pasteLimit)
        return "This is too long to send, so nothing was sent.";
    } else if (/[\u0000-\u001f\u007f-\u009f]/.test(text)) {
      // A line break would run what came before it, and other control characters, from a
      // value in the state, could do anything a keyboard can.
      return "This command has control characters, so it was not sent.";
    }
    if (!text) return "There is nothing to send.";
    if (terminalWindow) return sendToWindow(text);
    if (awaitingWindow)
      return "The terminal's window has not answered yet, so nothing was sent.";
    const problem = await sendToPane(focused, text);
    if (!problem && !projectLinked && groupPath(pagePath()) !== terminalPath)
      sentToProject = projectName(here);
    return problem;
  };
  const sendToPane = async (pane, text) => {
    if (pane.pendingSend) return "The terminal is still connecting.";
    const serial = groupSerial;
    let refused, listed;
    try {
      refused = await refreshHere();
      if (serial !== groupSerial)
        return "The terminal's project changed, so nothing was sent.";
      listed = refused ? null : await refreshShells();
    } catch {}
    if (serial !== groupSerial)
      return "The terminal's project changed, so nothing was sent.";
    if (!listed?.ok) {
      const response = refused || listed?.response;
      return response?.status === 401 || response?.status === 403
        ? "Sign in again to use the terminal."
        : "The server did not answer, so nothing was sent.";
    }
    const inGroup = shellsInView();
    if (!inGroup.length) return noShellMessage();
    const showing =
      pane.term && inGroup.some((shell) => shell.id === pane.shown);
    // Between connect and open, it is only waiting for the old output to finish.
    if (showing && !pane.socket && !pane.waitingToOpen) {
      setOpen(true);
      return "This page is not connected to the shell, so nothing was sent.";
    }
    if (showing && pane.socket?.readyState === WebSocket.OPEN) {
      setOpen(true);
      const problem = pasteProblem(pane, text);
      if (problem) return problem;
      pane.term.paste(text);
      pane.term.focus();
      return null;
    }
    const waiting = new Promise((resolve) => {
      awaitSend(pane, text, resolve);
    });
    setOpen(true);
    // A panel already showing nothing has no shell to wait for until it looks again.
    if (pane.term && !showing) begin();
    return waiting;
  };
  let sendNote, sendNoteTimer;
  const showNote = (message, duration) => {
    if (!sendNote) {
      sendNote = document.createElement("div");
      sendNote.className = "terminal-send-note";
      sendNote.setAttribute("role", "status");
      document.body.append(sendNote);
    }
    sendNote.textContent = message;
    sendNote.hidden = false;
    clearTimeout(sendNoteTimer);
    sendNoteTimer = setTimeout(() => (sendNote.hidden = true), duration);
  };
  window.sendToTerminalAndSay = async (
    text,
    { word = false, pasted = false } = {},
  ) => {
    sentToProject = "";
    const problem = await window.sendToTerminal(word ? shellWord(text) : text, {
      pasted,
    });
    const sent = sentToProject
      ? "Sent to the " +
        (terminalWindow ? "terminal's window" : "terminal") +
        ", in " +
        sentToProject +
        ". Nothing runs until you press Enter there."
      : "Sent. Nothing runs until you press Enter in the terminal.";
    showNote(problem || sent, problem ? 6000 : sentToProject ? 4000 : 2500);
  };
  window.sendButtonPressed = (button) => {
    const { sendText, sendValue } = button.dataset;
    return window.sendToTerminalAndSay(sendText ?? (sendValue || ""), {
      word: sendText === undefined,
    });
  };
  // The Recent jobs page is drawn on the server, which leaves its copy buttons plain.
  // Rows the Recent jobs page asks for after it loads get theirs when they come in.
  const addJobsSendButtons = () => {
    for (const copy of document.querySelectorAll(".jobs-copy")) {
      if (copy.classList.contains("terminal-send")) continue;
      if (copy.nextElementSibling?.classList.contains("terminal-send"))
        continue;
      const send = copy.cloneNode(true);
      const label = (copy.getAttribute("aria-label") || "").replace(
        /^Copy /,
        "",
      );
      send.classList.add("terminal-send");
      send.title = "Send " + label + " to the terminal";
      send.setAttribute("aria-label", send.title);
      // A command is already a command, and anything else is one word of one.
      if (label === "command") send.dataset.sendText = copy.dataset.copyValue;
      else send.dataset.sendValue = copy.dataset.copyValue;
      delete send.dataset.copyValue;
      send.dataset.action = "sendToTerminal";
      const icon = send.querySelector("svg");
      icon.replaceChildren();
      for (const shape of ["M4 12h15", "m13 6 6 6-6 6"]) {
        const path = document.createElementNS(
          "http://www.w3.org/2000/svg",
          "path",
        );
        path.setAttribute("d", shape);
        icon.append(path);
      }
      copy.after(send);
    }
  };
  // Signing out ends every shell, so a page asks first when anything is running in one: a
  // command in its foreground, or processes it left in the background. It names each such
  // shell and what runs there. A shell it cannot look into counts too, saying so, and a page
  // that cannot list the shells asks anyway, rather than ending them unasked.
  let signingOut = false;
  const signOutLine = async (shell) => {
    let preview;
    try {
      const response = await serverFetch(
        shellsPath + "/" + encodeURIComponent(shell.id) + "/preview",
      );
      if (response.ok) preview = await response.json();
      else
        return (
          "  " +
          shellName(shell) +
          ": what runs is not known (" +
          ((await response.text()).trim() || "status " + response.status) +
          ")"
        );
    } catch {
      return (
        "  " +
        shellName(shell) +
        ": what runs is not known (the server did not answer)"
      );
    }
    const below = Array.isArray(preview.processes) ? preview.processes : [];
    const command = preview.command || (shell.running ? "a command" : "");
    if (!command && !below.length) {
      if (preview.processes_error)
        return (
          "  " +
          shellName(shell) +
          ": its processes are not known (" +
          preview.processes_error +
          ")"
        );
      return null;
    }
    const noun = below.length === 1 ? " process" : " processes";
    if (command)
      return (
        "  " +
        shellName(shell) +
        ": " +
        command +
        (below.length ? " (" + below.length + noun + ")" : "")
      );
    const named = below
      .slice(0, 3)
      .map((process) => process.command)
      .join(", ");
    return (
      "  " +
      shellName(shell) +
      ": " +
      below.length +
      " background" +
      noun +
      " (" +
      named +
      (below.length > 3 ? ", ..." : "") +
      ")"
    );
  };
  // confirmEndingShells asks before something that ends every shell, naming what runs in
  // them, or that this could not be checked; ending is "Signing out" or "Stopping the
  // server", and question what to ask. With nothing running, or on a page without the
  // terminal, it asks quietQuestion, or nothing when that is empty.
  const confirmEndingShells = async (
    ending,
    question,
    offered,
    quietQuestion,
  ) => {
    const quiet = () => !quietQuestion || confirm(quietQuestion);
    if (!offered) return quiet();
    let problem = "";
    let listed = [];
    try {
      const response = await serverFetch(shellsPath);
      if (response.ok) listed = (await response.json()).shells || [];
      else
        problem = (await response.text()).trim() || "status " + response.status;
    } catch {
      problem = "the server did not answer";
    }
    if (problem)
      return confirm(
        "Whether anything is running in a shell could not be checked: " +
          problem +
          ". " +
          ending +
          " ends every shell. " +
          question,
      );
    const lines = (await Promise.all(listed.map(signOutLine))).filter(Boolean);
    if (!lines.length) return quiet();
    const shown = lines.slice(0, 5);
    if (lines.length > 5) shown.push("  and " + (lines.length - 5) + " more");
    const head =
      lines.length === 1
        ? "Something is running in a shell"
        : "Something is running in " + lines.length + " shells";
    return confirm(
      head +
        ":\n" +
        shown.join("\n") +
        "\n" +
        ending +
        " ends every shell, and what runs in it. " +
        question,
    );
  };
  const confirmSignOut = async (form) => {
    if (
      !(await confirmEndingShells("Signing out", "Sign out anyway?", true, ""))
    )
      return;
    signingOut = true;
    form.submit();
  };
  // scheduledTasksNotice says how many scheduled tasks stopping the server leaves undone,
  // empty when none is on or the server does not say within 2 seconds: a slow answer must
  // not keep the server from being stopped.
  const scheduledTasksNotice = async () => {
    let on = 0;
    try {
      const response = await serverFetch("/api/schedules");
      if (!response.ok) return "";
      on = (await response.json()).tasks_on;
    } catch {
      return "";
    }
    if (!on) return "";
    return (
      on +
      (on === 1 ? " scheduled task runs" : " scheduled tasks run") +
      " only while the server does. "
    );
  };
  // Stop server asks, even with nothing running, since the page loses its server, then
  // sends the request and says what happened beside the button.
  const stopServer = async (button, offered) => {
    const status = document.getElementById("stop-server-status");
    const say = (text) => {
      if (status) status.textContent = text;
    };
    const tasks = await Promise.race([
      scheduledTasksNotice(),
      new Promise((resolve) => setTimeout(() => resolve(""), 2000)),
    ]);
    const asked = await confirmEndingShells(
      "Stopping the server",
      tasks + "Stop the rotari web server anyway?",
      offered,
      tasks + "Stop the rotari web server? This page will lose its connection.",
    );
    if (!asked) return;
    button.disabled = true;
    say("Stopping...");
    try {
      const response = await serverFetch("/_server/shutdown", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: "{}",
      });
      if (response.status !== 202) {
        button.disabled = false;
        say(
          "Not stopped: " +
            ((await response.text()).trim() || "status " + response.status),
        );
        return;
      }
    } catch {
      button.disabled = false;
      say("Not stopped: the server did not answer.");
      return;
    }
    say("The server stopped. Start rotari web again to use this page.");
    const banner = document.getElementById("disconnect-banner");
    if (banner)
      banner.textContent =
        "rotari web was stopped from this page. Start it again and reload to continue.";
  };
  // Check for updates asks the server, which asks where releases are published, only
  // when clicked, and says the answer beside the button as text, with a link to a newer
  // release's page.
  const checkForUpdates = async (button) => {
    const status = document.getElementById("update-check-status");
    if (!status) return;
    const say = (text) => status.replaceChildren(text);
    button.disabled = true;
    say("Checking…");
    try {
      const response = await serverFetch("/_server/update-check");
      let answer = null;
      try {
        answer = await response.json();
      } catch {}
      if (!response.ok || !answer) {
        say(
          "Could not check for updates: " +
            ((answer && answer.error) || "status " + response.status),
        );
        return;
      }
      if (answer.outcome === "update_available") {
        const link = document.createElement("a");
        link.href = answer.url;
        link.target = "_blank";
        link.rel = "noopener noreferrer";
        link.textContent = "Release notes";
        status.replaceChildren(
          "rotari " + answer.latest + " is available. ",
          link,
        );
      } else if (answer.outcome === "up_to_date") {
        say("This is the latest release (" + answer.latest + ").");
      } else if (answer.outcome === "unknown_current") {
        say(
          "This is a development build; the latest release is " +
            answer.latest +
            ".",
        );
      } else {
        say("Could not check for updates: an unknown answer.");
      }
    } catch {
      say("Could not check for updates: the server did not answer.");
    } finally {
      button.disabled = false;
    }
  };
  const guardSignOut = () =>
    document.addEventListener(
      "submit",
      (event) => {
        const form = event.target;
        if (
          signingOut ||
          !(form instanceof HTMLFormElement) ||
          form.getAttribute("action") !== "/_auth/logout"
        )
          return;
        event.preventDefault();
        confirmSignOut(form);
      },
      true,
    );
  const sayAlive = async () => {
    try {
      await serverFetch("/_terminal/alive", { method: "POST" });
    } catch {}
  };
  document.addEventListener("DOMContentLoaded", () => {
    const offered = inWindow || document.getElementById("terminal-button");
    const updateButton = document.getElementById("update-check-button");
    if (updateButton)
      updateButton.addEventListener("click", () =>
        checkForUpdates(updateButton),
      );
    const stopButton = document.getElementById("stop-server-button");
    if (stopButton)
      stopButton.addEventListener("click", () =>
        stopServer(stopButton, Boolean(offered)),
      );
    if (offered) {
      if (!inWindow) {
        addJobsSendButtons();
        document.addEventListener("rotari-jobs-rows", addJobsSendButtons);
        guardSignOut();
      }
      // The sidebar is drawn again with every refresh, without the marks.
      const sidebarList = document.getElementById("sidebar-basedirs");
      if (sidebarList)
        new MutationObserver(markSidebarProjects).observe(sidebarList, {
          childList: true,
          subtree: true,
        });
      if (demo) refreshShells();
      else {
        sayAlive();
        setInterval(sayAlive, aliveInterval);
      }
      if (!inWindow && !demo) {
        refreshPortCount();
        setInterval(() => {
          if (!document.hidden) refreshPortCount();
        }, portCountInterval);
      }
      applySavedSizes();
      // Only its width matters. Its height follows a panel at the bottom, so answering that
      // would put the panel back to its saved height while someone drags it.
      const sidebar = document.querySelector(".sidebar");
      if (sidebar) {
        let measured = sidebar.offsetWidth;
        new ResizeObserver(() => {
          if (sidebar.offsetWidth === measured) return;
          measured = sidebar.offsetWidth;
          if (savedSize("width")) applySize("width", savedSize("width"));
        }).observe(sidebar);
      }
      let hiddenRefreshAt = 0;
      setInterval(() => {
        if (
          panes.some((pane) => pane.whenVisible) ||
          (latestList?.pending && latestList.serial === listSerial)
        )
          return;
        // A page out of sight asks only to notify, and then less often.
        if (document.hidden) {
          if (!canNotify()) return;
          if (Date.now() - hiddenRefreshAt < hiddenShellsRefresh) return;
          hiddenRefreshAt = Date.now();
        }
        refreshShells();
      }, shellsRefresh);
    }
    // Opening a window asks for a shell, as opening the panel does.
    if (inWindow) {
      if (placeOverride) newAsked = true;
      else startAsked = true;
      setOpen(true);
      // The window goes with the browser tab that opened it. Following a link or reloading
      // keeps that tab, so only closing it closes the window; the shells keep running, as
      // when the panel is hidden. A window opened by its address has no tab to go with.
      const hadOpener = Boolean(window.opener);
      const openerGone = () => {
        try {
          return !window.opener || window.opener.closed;
        } catch {
          return false;
        }
      };
      const beat = () => {
        if (hadOpener && openerGone()) {
          window.close();
          return;
        }
        const shared = shareWithOpener({
          [projectLinkKey]: projectLinked ? "1" : "0",
          [projectPathKey]: terminalPath,
        });
        tellOpener({
          type: "rotari-terminal-window",
          linked: projectLinked,
          path: terminalPath,
          shared,
          windowID: window.name,
        });
        setTimeout(beat, windowBeat);
      };
      beat();
    } else if (offered && awaitingWindow) {
      setTimeout(() => {
        if (awaitingWindow) windowGone();
      }, windowWait);
    } else if (offered && remembered()) setOpen(true);
    else {
      root.classList.remove("terminal-open");
      // A page out of sight asks nothing until it is looked at.
      if (offered && !document.hidden) refreshShells();
    }
  });
})();

// The page frame shared by the application and Recent jobs pages, inlined
// in <head> of both: the viewer's theme, the Settings menu, the navigation
// drawer on narrow screens, the sidebar's width, and why notifications are
// unavailable.
//
// The theme is "light", "dark", or "system" to follow the OS. It is kept per
// browser and applied before the page is drawn, so a stored choice never
// flashes the other theme. web_tokens.css reads it from data-theme on <html>.
(() => {
  const key = "rotari-theme";
  const choices = ["system", "light", "dark"];
  const stored = () => {
    try {
      const value = localStorage.getItem(key);
      return choices.includes(value) ? value : "system";
    } catch {
      return "system";
    }
  };
  const apply = (choice) => {
    if (choice === "light" || choice === "dark") {
      document.documentElement.dataset.theme = choice;
    } else {
      delete document.documentElement.dataset.theme;
    }
  };
  apply(stored());

  // The Settings menu opens from its button and closes on Escape or a click
  // outside it.
  const setMenuOpen = (open) => {
    const button = document.getElementById("settings-button");
    const panel = document.getElementById("settings-panel");
    if (!button || !panel) return;
    panel.hidden = !open;
    button.setAttribute("aria-expanded", String(open));
  };
  window.toggleSettingsMenu = () =>
    setMenuOpen(document.getElementById("settings-panel")?.hidden ?? false);
  window.closeSettingsMenu = () => setMenuOpen(false);

  // The bells of basedirs and projects, kept by the server for every page: off
  // stops the inbox, desktop notifications, the Webhook, and the notification
  // command. bells is null until the first answer of /api/notifications, and
  // stays so on a page without an inbox, whose bells stay hidden.
  let bells = null;
  let bellsCanSwitch = false;
  // bellSwitches counts the switches begun, and bellSaves those not answered
  // yet: an answer from before one, or during it, must not switch it back.
  let bellSwitches = 0;
  let bellSaves = 0;
  const bellIsOff = (id, project) =>
    project === undefined
      ? bells.basedirs.includes(id)
      : (bells.projects[id] || []).includes(project);
  const setBell = (id, project, off) => {
    const names = (
      project === undefined ? bells.basedirs : bells.projects[id] || []
    ).filter((name) => name !== (project ?? id));
    if (off) names.push(project ?? id);
    if (project === undefined) bells.basedirs = names;
    else bells.projects[id] = names;
  };
  const basedirBells = () => [
    ...document.querySelectorAll(".basedir-notification-toggle"),
  ];
  const paintBell = (input, on, title, disabled) => {
    input.checked = on;
    input.disabled = disabled;
    const label = input.closest(".basedir-bell");
    label.hidden = false;
    // The tooltip empties the title of what it shows, so an unchanged one is
    // left alone.
    if (label.dataset.bellTitle === title) return;
    label.dataset.bellTitle = title;
    label.title = title;
  };
  const bellTitle = (on, what) =>
    "Notifications of " +
    what +
    " are " +
    (on ? "on" : "off") +
    (bellsCanSwitch
      ? ". Click to turn them " +
        (on ? "off: Inbox, desktop, Webhook, and command." : "on.")
      : ". This server is read-only and cannot switch them.");
  // paintNotificationBells shows every bell on the page as it is.
  window.paintNotificationBells = () => {
    if (!bells) return;
    for (const input of basedirBells()) {
      const on = !bellIsOff(input.dataset.basedirId);
      paintBell(
        input,
        on,
        bellTitle(on, "this state directory"),
        !bellsCanSwitch,
      );
    }
    for (const input of document.querySelectorAll(
      ".project-notification-toggle",
    )) {
      const { basedirId, projectName, bellNote } = input.dataset;
      const covered = bellIsOff(basedirId);
      const on = !covered && !bellIsOff(basedirId, projectName);
      paintBell(
        input,
        on,
        (covered
          ? "Notifications of the whole state directory are off. Turn on its bell first."
          : bellTitle(on, "project " + projectName)) +
          (bellNote ? " " + bellNote : ""),
        covered || !bellsCanSwitch,
      );
    }
    const all = document.querySelector(".basedir-notification-all");
    if (!all) return;
    const each = basedirBells();
    const on = each.filter((input) => input.checked).length;
    paintBell(
      all,
      each.length > 0 && on === each.length,
      bellTitle(on === each.length, "all state directories"),
      !bellsCanSwitch,
    );
    all.indeterminate = on > 0 && on < each.length;
    all.closest(".basedir-bell").hidden = each.length < 2;
  };
  // switchBells shows the switch at once, saves it, and puts back what could
  // not be saved.
  const switchBells = async (inputs, off) => {
    if (!bells) return;
    const changes = inputs
      .map((input) => ({
        basedir: input.dataset.basedirId,
        project: input.dataset.projectName,
        off,
      }))
      .filter((bell) => bellIsOff(bell.basedir, bell.project) !== off);
    if (!changes.length) return window.paintNotificationBells();
    changes.forEach((bell) => setBell(bell.basedir, bell.project, off));
    window.paintNotificationBells();
    bellSwitches++;
    bellSaves++;
    let problem = "";
    let saved;
    try {
      const response = await fetch("/api/notifications/bells", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ bells: changes }),
      });
      if (response.ok) saved = (await response.json()).muted;
      else problem = (await response.text()).trim();
    } catch (error) {
      problem = String(error);
    }
    bellSaves--;
    if (problem)
      changes.forEach((bell) => setBell(bell.basedir, bell.project, !off));
    else if (!bellSaves) bells = saved;
    window.paintNotificationBells();
    window.refreshNotificationInbox?.();
    if (problem) alert("Cannot switch notifications: " + problem);
  };
  window.toggleNotificationBell = (input) =>
    switchBells([input], !input.checked);
  window.toggleAllNotificationBells = (all) =>
    switchBells(basedirBells(), !all.checked);

  // The inbox shows the notifications runs recorded for the basedirs and
  // projects whose bells are on, read from /api/notifications on every 2-second poll. Each
  // basedir has its own read and cleared cursors, shared through the server,
  // so reading or clearing moves only those of the basedirs shown; on a
  // read-only server they stay in page memory. Entries seen for the first time after the
  // first poll with the same bells are announced and passed to options.desktop;
  // history, including what a bell turned on brings back, is not, whichever
  // page switched it.
  const zeroCursor = { created_at: "", id: "" };
  const after = (a, b) =>
    a.created_at !== b.created_at ? a.created_at > b.created_at : a.id > b.id;
  const later = (a, b) => (after(a, b) ? a : b);
  let inbox = [];
  let inboxProblems = [];
  let inboxError = "";
  const zeroCursors = { read: zeroCursor, cleared: zeroCursor };
  // Cursors by basedir ID: the server's and the page's own.
  let serverState = {};
  const localState = {};
  const seen = new Set();
  let bellsKey = null;
  let inboxPanel;
  let inboxButton;
  let inboxOptions;
  const cursorsOf = (id) => {
    const server = serverState[id] || zeroCursors;
    const local = localState[id] || zeroCursors;
    const cleared = later(server.cleared, local.cleared);
    return { cleared, read: later(later(server.read, local.read), cleared) };
  };
  // newestByBasedir returns each basedir's newest entry position; entries
  // come newest first.
  const newestByBasedir = (entries) => {
    const newest = {};
    for (const item of entries)
      newest[item.basedir] ??= { created_at: item.created_at, id: item.id };
    return newest;
  };
  // saveInboxState advances the shared cursors of the basedirs in changes,
  // or the page's own when the server cannot save them.
  const saveInboxState = async (changes) => {
    for (const [id, next] of Object.entries(changes)) {
      const local = localState[id] || zeroCursors;
      localState[id] = {
        read: later(local.read, next.read),
        cleared: later(local.cleared, next.cleared),
      };
    }
    try {
      const response = await fetch("/api/notifications/state", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ basedirs: changes }),
      });
      if (response.ok)
        Object.assign(serverState, (await response.json()).basedirs);
    } catch (error) {
      // The page keeps its own cursors until the server is reachable.
    }
  };
  window.initializeNotificationInbox = (options) => {
    const toggle = document.getElementById("notify-toggle");
    if (!toggle || inboxButton) return;
    inboxOptions = options;
    const container = document.createElement("div");
    container.className = "notification-inbox";
    inboxButton = document.createElement("button");
    inboxButton.type = "button";
    inboxButton.textContent = "Inbox (0)";
    inboxButton.setAttribute("aria-expanded", "false");
    inboxButton.setAttribute("aria-controls", "notification-inbox-panel");
    inboxPanel = document.createElement("section");
    inboxPanel.id = "notification-inbox-panel";
    inboxPanel.hidden = true;
    inboxPanel.setAttribute("aria-label", "Notifications");
    const clear = document.createElement("button");
    clear.type = "button";
    clear.textContent = "Clear notifications";
    const list = document.createElement("div");
    list.className = "notification-inbox-list";
    const announcement = document.createElement("span");
    announcement.className = "notification-announcement";
    announcement.setAttribute("role", "status");
    container.append(inboxButton, inboxPanel, announcement);
    inboxPanel.append(clear, list);
    toggle.before(container);
    const visible = () =>
      inbox.filter((item) => after(item, cursorsOf(item.basedir).cleared));
    const markRead = () => {
      const changes = {};
      for (const [id, newest] of Object.entries(newestByBasedir(visible())))
        if (after(newest, cursorsOf(id).read))
          changes[id] = { read: newest, cleared: cursorsOf(id).cleared };
      if (Object.keys(changes).length) saveInboxState(changes);
    };
    const render = () => {
      const entries = visible();
      const unread = entries.filter((item) =>
        after(item, cursorsOf(item.basedir).read),
      ).length;
      inboxButton.textContent = "Inbox (" + unread + ")";
      inboxButton.classList.toggle("notifications-on", unread > 0);
      list.replaceChildren();
      for (const message of [inboxError, ...inboxProblems]) {
        if (!message) continue;
        const note = document.createElement("p");
        note.className = "notification-inbox-error";
        note.textContent = message;
        list.append(note);
      }
      if (!entries.length) list.append("No notifications yet.");
      for (const item of entries) {
        const entry = document.createElement("article");
        const title = document.createElement(item.url ? "a" : "strong");
        title.textContent = item.title;
        if (item.url) title.href = item.url;
        const body = document.createElement("p");
        body.textContent = item.body;
        entry.append(title, body);
        list.append(entry);
      }
    };
    const load = async () => {
      const switches = bellSwitches;
      let response;
      try {
        response = await fetch("/api/notifications", { cache: "no-store" });
      } catch (error) {
        return; // Keep polling after temporary network failures.
      }
      if (!response.ok) {
        inboxError =
          "Cannot load notifications: " + (await response.text()).trim();
        render();
        return;
      }
      const data = await response.json();
      if (!Array.isArray(data.entries) || !data.basedirs || !data.muted)
        throw new Error("unexpected response from /api/notifications");
      // A bell was switched meanwhile; its own answer reads the inbox again.
      if (bellSaves || switches !== bellSwitches) return;
      inboxError = "";
      bells = data.muted;
      bellsCanSwitch = data.can_switch === true;
      window.paintNotificationBells();
      const key = JSON.stringify([Object.keys(data.basedirs).sort(), bells]);
      const baseline = key !== bellsKey;
      bellsKey = key;
      serverState = data.basedirs;
      inboxProblems = (data.problems || []).map(
        (problem) => "Unreadable notification record: " + problem,
      );
      const arrived = data.entries.filter((item) => !seen.has(item.id));
      data.entries.forEach((item) => seen.add(item.id));
      inbox = data.entries;
      const announced = baseline
        ? []
        : arrived.filter((item) =>
            after(item, cursorsOf(item.basedir).cleared),
          );
      if (announced.length) {
        announcement.textContent = announced[0].title;
        announced
          .slice()
          .reverse()
          .forEach((item) => inboxOptions.desktop?.(item));
        if (!inboxPanel.hidden) markRead();
      }
      render();
    };
    inboxButton.onclick = () => {
      inboxPanel.hidden = !inboxPanel.hidden;
      inboxButton.setAttribute("aria-expanded", String(!inboxPanel.hidden));
      if (!inboxPanel.hidden) markRead();
      render();
    };
    clear.onclick = () => {
      const changes = {};
      for (const [id, newest] of Object.entries(newestByBasedir(visible())))
        changes[id] = { read: newest, cleared: newest };
      if (Object.keys(changes).length) saveInboxState(changes);
      render();
    };
    const closeInbox = () => {
      inboxPanel.hidden = true;
      inboxButton.setAttribute("aria-expanded", "false");
    };
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape" && !inboxPanel.hidden) {
        closeInbox();
        inboxButton.focus();
      }
    });
    document.addEventListener("pointerdown", (event) => {
      if (!inboxPanel.hidden && !container.contains(event.target)) closeInbox();
    });
    const poll = () =>
      load().catch((error) => {
        inboxError = "Cannot load notifications: " + error;
        render();
      });
    // A switched bell is followed at once.
    window.refreshNotificationInbox = poll;
    render();
    poll();
    setInterval(poll, 2000);
  };

  // Below 760px the sidebar is a drawer over the page.
  const setDrawerOpen = (open) => {
    document.body.classList.toggle("drawer-open", open);
    document
      .querySelectorAll(".drawer-toggle")
      .forEach((button) => button.setAttribute("aria-expanded", String(open)));
  };
  window.toggleDrawer = () =>
    setDrawerOpen(!document.body.classList.contains("drawer-open"));
  window.closeDrawer = () => setDrawerOpen(false);

  // The reason the notification toggle cannot be used, or "" when it can.
  // Browsers allow notifications only in a secure context, so a page opened
  // over plain HTTP from a non-loopback host cannot enable them.
  window.notificationUnavailableReason = () => {
    if (window.isSecureContext === false)
      return "Browser notifications need HTTPS or a localhost address. Forward the port with ssh -L and open http://localhost:PORT.";
    if (
      typeof Notification !== "undefined" &&
      Notification.permission === "denied"
    )
      return "Notifications are blocked for this site in the browser's settings.";
    return "";
  };

  // watchNotificationPermission redraws the notification toggle with update
  // whenever the browser's permission may have changed since it was drawn.
  // A browser can withdraw a granted permission while the page is open
  // (Chrome does for sites that send many notifications that are rarely
  // clicked), and the toggle must not keep saying "Notification on".
  window.watchNotificationPermission = (update) => {
    document.addEventListener("visibilitychange", update);
    window.addEventListener("focus", update);
    // Browsers without a queryable notifications permission still redraw on
    // the events above and before each desktop notification.
    navigator.permissions
      ?.query({ name: "notifications" })
      .then((status) => status.addEventListener("change", update))
      .catch(() => {});
  };

  const widthKey = "rotari-sidebar-width";
  const clampWidth = (width) => Math.max(190, Math.min(520, width));
  const saveWidth = (width) => {
    try {
      localStorage.setItem(widthKey, String(width));
    } catch {
      // The width then lasts for this page.
    }
  };
  function initSidebarResizer() {
    const sidebar = document.querySelector(".sidebar");
    const handle = document.querySelector(".sidebar-resizer");
    if (!sidebar || !handle) return;
    const applySavedWidth = () => {
      if (window.innerWidth <= 760) {
        sidebar.style.width = "";
        return;
      }
      let saved = 0;
      try {
        saved = Number(localStorage.getItem(widthKey));
      } catch {
        saved = 0;
      }
      if (Number.isFinite(saved) && saved > 0)
        sidebar.style.width = clampWidth(saved) + "px";
    };
    applySavedWidth();
    window.addEventListener("resize", applySavedWidth);
    handle.addEventListener("pointerdown", (event) => {
      event.preventDefault();
      const startX = event.clientX;
      const startWidth = sidebar.getBoundingClientRect().width;
      handle.classList.add("dragging");
      const move = (moveEvent) => {
        const width = clampWidth(startWidth + moveEvent.clientX - startX);
        sidebar.style.width = width + "px";
        saveWidth(width);
      };
      const end = () => {
        handle.classList.remove("dragging");
        window.removeEventListener("pointermove", move);
        window.removeEventListener("pointerup", end);
      };
      window.addEventListener("pointermove", move);
      window.addEventListener("pointerup", end);
    });
    handle.addEventListener("keydown", (event) => {
      if (event.key !== "ArrowLeft" && event.key !== "ArrowRight") return;
      event.preventDefault();
      const direction = event.key === "ArrowRight" ? 1 : -1;
      const width = clampWidth(
        sidebar.getBoundingClientRect().width + direction * 12,
      );
      sidebar.style.width = width + "px";
      saveWidth(width);
    });
  }

  document.addEventListener("DOMContentLoaded", () => {
    initSidebarResizer();
    document.addEventListener("click", (event) => {
      const menu = document.querySelector(".settings-menu");
      if (menu && !menu.contains(event.target)) setMenuOpen(false);
      // Following a link in the drawer closes it.
      if (event.target.closest && event.target.closest(".sidebar a"))
        setDrawerOpen(false);
    });
    document.addEventListener("keydown", (event) => {
      if (event.key !== "Escape") return;
      setMenuOpen(false);
      setDrawerOpen(false);
    });
    const select = document.getElementById("theme-choice");
    if (!select) return;
    select.value = stored();
    select.addEventListener("change", () => {
      try {
        localStorage.setItem(key, select.value);
      } catch {
        // Storage can be unavailable; the choice then lasts for this page.
      }
      apply(select.value);
    });
    // A choice made in another tab applies here too.
    window.addEventListener("storage", (event) => {
      if (event.key !== key) return;
      select.value = stored();
      apply(select.value);
    });
  });
})();
