// The page at /_views/: the rotari page and the Table viewers, launched apps, and ports
// opened from it, each in an iframe behind a tab. A rotari link loads a new page, which would
// reload anything inside it, so the rotari page is a tab like the others.
//
// The address's fragment names the rotari page, and, only when arriving, a view to open
// (web_views.js writes it), or several, each open with its name in the same place. With
// show=page the views' tabs wait behind the page, for a link that offers them all. The
// tabs are kept in session storage, for a reload.
(() => {
  "use strict";
  const storageKey = "rotari-views";
  const placeKey = "rotari-open-views";
  // The server's root, or a static demo's, which is in a directory of its server.
  const root = location.pathname.replace(/\/_views\/.*$/, "");
  const framePath = root + "/_views/";
  // A static demo has no server to ask about apps.
  const isStatic = document.body.hasAttribute("data-static");
  const blank = "about:blank";
  const byID = (id) => document.getElementById(id);
  const strip = byID("views-tabs");
  const area = byID("views-area");
  const menu = byID("views-menu");
  const tabMenu = byID("views-tab-menu");
  const more = byID("views-more");
  const stop = byID("views-stop");
  const outside = byID("views-outside");
  const note = byID("views-note");
  const card = byID("views-card");

  const applyTheme = () => {
    let theme = null;
    try {
      theme = localStorage.getItem("rotari-theme");
    } catch {}
    if (theme === "light" || theme === "dark")
      document.documentElement.dataset.theme = theme;
    else delete document.documentElement.dataset.theme;
  };
  applyTheme();
  addEventListener("storage", applyTheme);

  // localAddress is a page of this server, and not this one, as a full URL, or "".
  const localAddress = (value) => {
    if (typeof value !== "string" || !value) return "";
    let url;
    try {
      url = new URL(value, location.href);
    } catch {
      return "";
    }
    return url.protocol === location.protocol &&
      url.origin === location.origin &&
      !url.pathname.startsWith(framePath)
      ? url.href
      : "";
  };
  const launchOf = (address) =>
    new URL(address).pathname.match(/^\/_launch\/([^/]+)\//)?.[1] || "";
  // portOf is the port an address opens. The address leads on to the port's own name,
  // another site, whose pages this one cannot look into.
  const portOf = (address) => {
    const url = new URL(address);
    if (url.pathname !== root + "/_auth/port") return "";
    // A job's port, on another host, may have the number of one here.
    const job = url.searchParams.get("job");
    return (url.searchParams.get("port") || "") + (job ? "-" + job : "");
  };
  // viewKey tells whether two addresses are the same view. An app, and a port, is one
  // view wherever in it one is.
  const viewKey = (address) => {
    const launch = launchOf(address);
    if (launch) return "launch " + launch;
    const port = portOf(address);
    return port ? "port " + port : address;
  };

  // notePageOf is the page whose note an address shows (note_page.js), or "".
  const notePageOf = (address) => {
    const url = new URL(address);
    return url.pathname === root + "/note/"
      ? url.searchParams.get("page") || "/"
      : "";
  };

  // A tab: address is what was asked for, href where its page is now, and frame its
  // iframe once it has been shown. opened is when it was opened, from the label of the tab
  // it was opened from, and left when another tab was last shown in its place; for the
  // rotari page, opened and from are of the page it is at.
  const tabs = [];
  const closed = [];
  let selected = null;
  // The server's launches by ID, or null while they are not known.
  let launches = null;
  let arrived = false;

  const currentWindow = (tab) => tab.frame?.contentWindow || null;
  const base = (path) => String(path).replace(/\/+$/, "").split("/").pop();
  const launchLabel = (launch) =>
    launch.name + (launch.target ? " · " + base(launch.target) : "");
  const labelOf = (tab) => {
    if (tab.page)
      return (tab.title || "rotari").replace(/ · rotari$/, "") || "rotari";
    const launch = launches?.get(launchOf(tab.address));
    if (launch) return launchLabel(launch);
    const notePage = notePageOf(tab.address);
    if (notePage) {
      // The page's title also says where the note is, which would hide its own.
      const rest = " · " + notePage + " · rotari";
      return tab.title.endsWith(rest)
        ? tab.title.slice(0, -rest.length)
        : tab.name || "Note";
    }
    return (
      (tab.title || "").replace(/^rotari Table viewer · /, "") ||
      tab.name ||
      "View"
    );
  };

  // Pictures for a view without its own icon, in a 16 by 16 box: a table, a
  // window, and a sheet of text.
  const shapes = {
    table: "M2 3h12v10H2zM2 6.5h12M2 9.8h12M6.5 3v10",
    app: "M2 3h12v10H2zM2 6h12M4.2 4.5h.1M6.2 4.5h.1",
    note: "M3.5 2h9v12h-9zM5.5 5.2h5M5.5 8h5M5.5 10.8h3",
  };
  const pageShape = (tab) =>
    new URL(tab.address).pathname.startsWith(root + "/tableview/")
      ? "table"
      : notePageOf(tab.address)
        ? "note"
        : "app";
  const mediaMatches = (link) => !link.media || matchMedia(link.media).matches;
  // rotariIcon follows the theme chosen in Settings, or the browser's.
  const rotariIcon = () => {
    const links = [...document.querySelectorAll('link[rel="icon"]')];
    const theme = document.documentElement.dataset.theme;
    return (
      links.find((link) =>
        theme ? link.media.includes(theme) : mediaMatches(link),
      ) || links[0]
    ).href;
  };
  // iconAddress is an image this page may load, on this server or in the address, or "".
  const iconAddress = (value) => {
    const text = String(value || "");
    return /^data:image\//i.test(text) ? text : localAddress(text);
  };
  const drawIcon = (tab) => {
    const address = tab.page ? rotariIcon() : tab.icon;
    const wanted = address && address !== tab.badIcon ? address : "";
    const drawn = wanted || pageShape(tab);
    if (tab.drawnIcon === drawn) return;
    tab.drawnIcon = drawn;
    let picture;
    if (wanted) {
      picture = document.createElement("img");
      picture.alt = "";
      picture.draggable = false;
      picture.addEventListener("error", () => {
        tab.badIcon = wanted;
        drawIcon(tab);
      });
      picture.src = wanted;
    } else {
      const svgNS = "http://www.w3.org/2000/svg";
      picture = document.createElementNS(svgNS, "svg");
      picture.setAttribute("viewBox", "0 0 16 16");
      picture.setAttribute("aria-hidden", "true");
      const path = document.createElementNS(svgNS, "path");
      path.setAttribute("d", shapes[drawn]);
      picture.append(path);
    }
    tab.picture.replaceChildren(picture, tab.state);
  };

  const save = () => {
    if (!arrived) return;
    const page = tabs[0];
    const kept = {
      page: page.href,
      pageOpened: page.opened,
      pageFrom: page.from,
      pageLeft: page.left,
      selected: tabs.indexOf(selected),
      tabs: tabs.slice(1).map((tab) => ({
        address: tab.address,
        href: tab.href,
        name: labelOf(tab),
        windowName: tab.windowName,
        opened: tab.opened,
        from: tab.from,
        left: tab.left,
        // An icon held in the address can be large, and storage is small.
        icon: tab.icon.length > 8192 ? "" : tab.icon,
      })),
    };
    try {
      sessionStorage.setItem(storageKey, JSON.stringify(kept));
    } catch (error) {
      console.warn("The open tabs could not be kept:", error);
    }
    const fragment =
      "#" +
      new URLSearchParams({ page: page.href.slice(location.origin.length) });
    if (location.hash !== fragment) history.replaceState(null, "", fragment);
  };

  const showNote = (text) => {
    note.textContent = text;
    note.hidden = !text;
  };

  // draw brings the bar up to date with the tabs.
  const draw = () => {
    for (const tab of tabs) {
      const label = labelOf(tab);
      drawIcon(tab);
      if (tab.button.textContent !== label) tab.button.textContent = label;
      tab.element.classList.toggle("selected", tab === selected);
      tab.button.setAttribute("aria-selected", String(tab === selected));
      tab.button.tabIndex = tab === selected ? 0 : -1;
      if (tab.close) tab.close.setAttribute("aria-label", "Close " + label);
      if (tab.frame) {
        tab.frame.title = label;
        tab.frame.classList.toggle("selected", tab === selected);
        tab.frame.inert = tab !== selected;
      }
      const id = launchOf(tab.address);
      tab.state.hidden = !id;
      if (id) {
        const state = launches
          ? launches.get(id)?.state || "no longer listed"
          : "not known";
        tab.state.dataset.state = state;
        tab.button.setAttribute("aria-description", "App: " + state);
      }
    }
    if (cardTab) fillCard();
    if (!selected) return;
    document.title = labelOf(selected) + " · rotari";
    outside.href = selected.href;
    const launch = launches?.get(launchOf(selected.address));
    stop.hidden = !launch || launch.state !== "running";
    if (selected.refused)
      showNote(
        labelOf(selected) +
          " could not be shown in a tab here; it may not allow it. Use ↗ to open it in a new browser tab.",
      );
    else if (note.dataset.tab !== selected.id) showNote("");
    note.dataset.tab = selected.id;
  };

  // A rotari page is called just "rotari" until its script names it.
  const isNamed = (tab) => tab.title !== "" && tab.title !== "rotari";
  const pathOf = (address) => new URL(address).pathname.replace(/\/+$/, "");
  // look reads where a tab's page is and what it is called.
  const look = (tab) => {
    const inside = currentWindow(tab);
    if (!inside || tab.closing) return;
    try {
      const href = localAddress(inside.location.href);
      if (!href) return;
      if (tab.page && tab.title && pathOf(href) !== pathOf(tab.href)) {
        tab.from = isNamed(tab) ? labelOf(tab) : "";
        tab.opened = Date.now();
        // What was opened from the page before is not from this one.
        for (const other of tabs) other.fromPage = false;
      }
      tab.href = href;
      tab.title = inside.document.title;
      tab.windowName = inside.name;
      // An app is known by its own icon.
      if (launchOf(tab.address)) {
        const link = [
          ...inside.document.querySelectorAll('link[rel~="icon" i][href]'),
        ].find(mediaMatches);
        tab.icon = iconAddress(link?.href) || tab.icon;
      }
    } catch {
      // The browser shows its own page in place of one that refuses to be framed.
    }
  };

  const remove = (tab) => {
    const index = tabs.indexOf(tab);
    if (index < 1) return;
    if (tab === cardTab) hideCard();
    if (tab === drag?.tab) stopDragging();
    closed.unshift({
      address: tab.address,
      href: tab.href,
      name: labelOf(tab),
      from: tab.from,
    });
    closed.length = Math.min(closed.length, 10);
    tabs.splice(index, 1);
    tab.element.remove();
    tab.frame?.remove();
    if (selected === tab) select(tabs[index] || tabs[index - 1]);
    else update();
  };
  // moveTab puts a tab before the one now at index to, or last. The rotari page stays first.
  const moveTab = (tab, to) => {
    const index = tabs.indexOf(tab);
    if (index < 1 || to < 1 || to === index || to === index + 1) return;
    const focused = document.activeElement === tab.button;
    strip.insertBefore(tab.element, tabs[to]?.element || null);
    tabs.splice(index, 1);
    tabs.splice(to > index ? to - 1 : to, 0, tab);
    if (focused) tab.button.focus();
    tab.element.scrollIntoView?.({ block: "nearest", inline: "nearest" });
    save();
  };

  // The tab pressed, and, once it has been pulled a little, dragged to another place. The
  // pointer is captured, so that a tab's page under it does not take the drag over.
  let drag = null;
  // dragX is where a tab, or an address from elsewhere, is over the bar.
  let dragX = 0;
  const clearDropMark = () => {
    for (const tab of tabs)
      tab.element.classList.remove("views-drop-before", "views-drop-after");
  };
  // dropIndex is where in tabs what is dragged would go, for moveTab.
  const dropIndex = () => {
    const index = tabs.findIndex((tab) => {
      if (tab.page) return false;
      const box = tab.element.getBoundingClientRect();
      return dragX < box.left + box.width / 2;
    });
    return index < 0 ? tabs.length : index;
  };
  const markAt = (to) => {
    if (tabs[to]) tabs[to].element.classList.add("views-drop-before");
    else tabs[to - 1].element.classList.add("views-drop-after");
  };
  const markDrop = () => {
    clearDropMark();
    const index = tabs.indexOf(drag.tab);
    const to = dropIndex();
    if (to !== index && to !== index + 1) markAt(to);
  };
  // scrollWhileDragging brings tabs out of sight under a pointer held at an end of the bar.
  const scrollWhileDragging = () => {
    const box = strip.getBoundingClientRect();
    const before = strip.scrollLeft;
    if (dragX < box.left + 24) strip.scrollLeft -= 12;
    else if (dragX > box.right - 24) strip.scrollLeft += 12;
    if (strip.scrollLeft !== before) markDrop();
  };
  // stopDragging leaves the tabs where they are. The press is over only when released, and
  // that is no click.
  const stopDragging = () => {
    if (!drag?.moving) return;
    drag.moving = false;
    clearInterval(drag.scrolling);
    clearDropMark();
    drag.tab.element.classList.remove("views-dragged");
  };
  const pressTab = (tab, event) => {
    // The release of an earlier press may have gone to a tab's page.
    stopDragging();
    drag = null;
    // A finger scrolls the bar.
    if (event.button !== 0 || event.pointerType === "touch") return;
    if (tab.page || tab.close.contains(event.target)) return;
    drag = {
      tab,
      pointer: event.pointerId,
      from: event.clientX,
      moving: false,
      moved: false,
      scrolling: 0,
    };
  };
  const pullTab = (event) => {
    if (!drag || event.pointerId !== drag.pointer) return;
    // Released over a tab's page, which did not say so.
    if (!(event.buttons & 1)) {
      stopDragging();
      drag = null;
      return;
    }
    dragX = event.clientX;
    if (!drag.moved && Math.abs(dragX - drag.from) > 5) {
      drag.moved = drag.moving = true;
      hideCard();
      drag.tab.element.setPointerCapture(drag.pointer);
      drag.tab.element.classList.add("views-dragged");
      drag.scrolling = setInterval(scrollWhileDragging, 30);
    }
    if (drag.moving) markDrop();
  };
  const releaseTab = (event) => {
    if (!drag || event.pointerId !== drag.pointer) return;
    dragX = event.clientX;
    const { tab, moving } = drag;
    const to = dropIndex();
    const index = tabs.indexOf(tab);
    stopDragging();
    // A tab let go in its own place was clicked by a hand that slipped.
    if (moving && (to === index || to === index + 1)) select(tab);
    else if (moving) moveTab(tab, to);
    // The click that follows the release comes before this.
    const released = drag;
    setTimeout(() => {
      if (drag === released) drag = null;
    });
  };
  addEventListener("pointermove", pullTab);
  addEventListener("pointerup", releaseTab);
  addEventListener("pointercancel", () => {
    stopDragging();
    drag = null;
  });
  strip.addEventListener(
    "click",
    (event) => {
      if (drag?.moved) event.stopPropagation();
    },
    true,
  );

  // closeTab leaves the page before removing it, so that one with unsaved work can ask.
  const closeTab = (tab) => {
    if (tab.page) return;
    if (!tab.frame) {
      remove(tab);
      return;
    }
    look(tab);
    tab.closing = true;
    tab.frame.src = blank;
  };

  const loaded = (tab) => {
    let href = "";
    try {
      href = currentWindow(tab).location.href;
    } catch {}
    if (tab.closing && href === blank) {
      remove(tab);
      return;
    }
    // The first document of an iframe is blank and may be reported as loaded.
    if (href === blank) return;
    tab.closing = false;
    tab.refused = href === "" && !portOf(tab.address);
    update();
  };

  const load = (tab) => {
    if (tab.frame) return;
    const frame = document.createElement("iframe");
    frame.name = tab.windowName || "";
    // A port's page is not of the site its address is.
    frame.allow = portOf(tab.address)
      ? "fullscreen *; clipboard-write *"
      : "fullscreen; clipboard-read; clipboard-write";
    frame.addEventListener("load", () => loaded(tab));
    frame.src = tab.href;
    tab.frame = frame;
    area.append(frame);
  };

  const update = () => {
    for (const tab of tabs) {
      look(tab);
      // A view opened early came from a page that had no title yet.
      if (tab.fromPage && isNamed(tabs[0])) {
        tab.from = labelOf(tabs[0]);
        tab.fromPage = false;
      }
    }
    draw();
    save();
  };

  const select = (tab, focusTab = false) => {
    hideCard();
    if (selected && selected !== tab) selected.left = Date.now();
    selected = tab;
    load(tab);
    update();
    tab.element.scrollIntoView?.({ block: "nearest", inline: "nearest" });
    if (focusTab) tab.button.focus();
    else tab.frame.focus();
    if (launchOf(tab.address)) refreshLaunches();
  };

  let serial = 0;
  const addTab = ({
    address,
    href = "",
    name = "",
    windowName = "",
    icon = "",
    page,
    opened = Date.now(),
    from = "",
    fromPage = false,
    left = 0,
  }) => {
    const tab = {
      id: String(++serial),
      address,
      href: href || address,
      name,
      windowName,
      icon: iconAddress(icon),
      badIcon: "",
      drawnIcon: "",
      page: Boolean(page),
      opened,
      from,
      fromPage,
      left,
      title: "",
      frame: null,
      closing: false,
      refused: false,
      element: document.createElement("div"),
      button: document.createElement("button"),
      picture: document.createElement("span"),
      state: document.createElement("span"),
      close: null,
    };
    tab.element.className = "views-tab";
    tab.element.setAttribute("role", "presentation");
    tab.picture.className = "views-icon";
    tab.state.className = "views-state";
    tab.button.type = "button";
    tab.button.setAttribute("role", "tab");
    tab.element.append(tab.picture, tab.button);
    tab.element.addEventListener("click", (event) => {
      if (!tab.close?.contains(event.target)) select(tab);
    });
    tab.element.addEventListener("pointerover", (event) => {
      if (event.pointerType === "touch") return;
      // The close button has a title of its own.
      if (tab.close?.contains(event.target)) hideCard();
      else planCard(tab);
    });
    tab.element.addEventListener("pointerleave", leaveCard);
    tab.element.addEventListener("pointerdown", (event) =>
      pressTab(tab, event),
    );
    tab.button.addEventListener("focus", () => {
      if (tab.button.matches(":focus-visible")) planCard(tab);
    });
    tab.button.addEventListener("blur", hideCard);
    if (!tab.page) {
      tab.close = document.createElement("button");
      tab.close.type = "button";
      tab.close.className = "views-close";
      tab.close.textContent = "×";
      tab.close.title = "Close (an app keeps running)";
      tab.close.addEventListener("click", () => closeTab(tab));
      tab.element.append(tab.close);
      tab.element.addEventListener("auxclick", (event) => {
        if (event.button === 1) closeTab(tab);
      });
    }
    tabs.push(tab);
    strip.append(tab.element);
    return tab;
  };

  // tabFor is the tab that has a view already, or a new one; null for an address elsewhere.
  const tabFor = ({ address, href = "", name = "", from = "", fromPage }) => {
    const local = localAddress(address);
    if (!local) return null;
    return (
      tabs.find(
        (tab) => !tab.page && viewKey(tab.address) === viewKey(local),
      ) ||
      addTab({ address: local, href: localAddress(href), name, from, fromPage })
    );
  };
  // openView shows a view, and says whether it did.
  const openView = (view) => {
    const tab = tabFor(view);
    if (tab && portOf(tab.address)) {
      // A port may be asked for at another path than its tab was.
      const address = localAddress(view.address);
      if (view.name) tab.name = view.name;
      if (tab.address !== address) {
        tab.address = tab.href = address;
        if (tab.frame) tab.frame.src = address;
      }
    }
    if (tab) select(tab);
    return Boolean(tab);
  };

  // givenView is the view for an address the user gave, as a browser's address bar has it:
  // of a port its own name, and of this page the rotari page in it. It is null for an
  // address that is not this server's.
  const givenView = (text) => {
    if (!/^https?:\/\//i.test(text)) return null;
    let url;
    try {
      url = new URL(text);
    } catch {
      return null;
    }
    const port = url.hostname.match(
      /^p([1-9][0-9]{0,4})(?:-([0-9a-f]{16}))?\.localhost$/,
    );
    if (
      port &&
      !isStatic &&
      url.protocol === location.protocol &&
      url.port === location.port
    ) {
      // As the server writes it (portTabAddress).
      const query = new URLSearchParams({
        ...(port[2] && { job: port[2] }),
        next: url.pathname + url.search + url.hash,
        port: port[1],
      });
      return {
        address: localAddress(root + "/_auth/port?" + query),
        name: "Port " + port[1],
      };
    }
    const inside =
      url.origin === location.origin && url.pathname.startsWith(framePath)
        ? new URLSearchParams(url.hash.slice(1)).get("page")
        : text;
    const address = localAddress(inside);
    return address ? { address } : null;
  };
  // openGiven opens an address the user gave, a new tab before the one now at index to, or
  // last. It returns what is wrong with the address, or "".
  const openGiven = (text, to = tabs.length) => {
    const view = givenView(text.trim());
    if (!view)
      return (
        "Only a page of this server, " +
        location.origin +
        ", or a port opened from it can be a tab here. Give its whole address."
      );
    const count = tabs.length;
    const has = tabs.some(
      (tab) => !tab.page && viewKey(tab.address) === viewKey(view.address),
    );
    showNote("");
    // A tab it has keeps its name.
    openView(has ? { address: view.address } : view);
    if (tabs.length > count) moveTab(selected, Math.max(to, 1));
    return "";
  };

  // An address dragged from the browser's address bar, a link, or selected text. What may
  // only be moved, such as a terminal's tab, is not one, and the browser refuses it here.
  const bar = strip.parentElement;
  const holdsAddress = (event) => {
    const types = [...(event.dataTransfer?.types || [])];
    return (
      !types.includes("Files") &&
      (types.includes("text/uri-list") || types.includes("text/plain"))
    );
  };
  bar.addEventListener("dragover", (event) => {
    if (!holdsAddress(event)) return;
    event.preventDefault();
    event.dataTransfer.dropEffect = "copy";
    hideCard();
    dragX = event.clientX;
    // This event repeats while the pointer rests.
    scrollWhileDragging();
    clearDropMark();
    markAt(dropIndex());
  });
  bar.addEventListener("dragleave", (event) => {
    if (!bar.contains(event.relatedTarget)) clearDropMark();
  });
  bar.addEventListener("drop", (event) => {
    clearDropMark();
    if (!holdsAddress(event)) return;
    // Otherwise the browser leaves this page for the address.
    event.preventDefault();
    dragX = event.clientX;
    const listed = event.dataTransfer
      .getData("text/uri-list")
      .split(/\r?\n/)
      .filter((line) => line.trim() && !line.startsWith("#"));
    const given = listed.length
      ? listed
      : [event.dataTransfer.getData("text/plain")];
    let to = dropIndex();
    let problem = "";
    for (const address of given) {
      const count = tabs.length;
      problem = openGiven(address, to) || problem;
      if (tabs.length > count) to++;
    }
    if (problem) showNote(problem);
  });

  strip.addEventListener("keydown", (event) => {
    const index = tabs.findIndex((tab) => tab.button === event.target);
    if (index < 0) return;
    const to = {
      ArrowLeft: (index + tabs.length - 1) % tabs.length,
      ArrowRight: (index + 1) % tabs.length,
      Home: 0,
      End: tabs.length - 1,
    }[event.key];
    if (to !== undefined) {
      event.preventDefault();
      select(tabs[to], true);
    } else if (event.key === "Delete") {
      closeTab(tabs[index]);
    }
  });

  // refreshLaunches asks which apps run. A server that does not launch has none; when it
  // cannot say, the tabs say so rather than showing the last answer.
  const refreshLaunches = async () => {
    if (isStatic) {
      launches = new Map();
      return;
    }
    try {
      const response = await fetch("/api/launches");
      if (response.status === 403) launches = new Map();
      else if (!response.ok) launches = null;
      else
        launches = new Map(
          ((await response.json()).launches || []).map((launch) => [
            launch.id,
            launch,
          ]),
        );
    } catch {
      launches = null;
    }
    draw();
  };

  // stopApp asks first, and says whether the app was stopped.
  const stopApp = async (id, label) => {
    if (!confirm("Stop " + label + "? It ends for every tab that shows it."))
      return false;
    let problem = "";
    try {
      const response = await fetch("/api/launch-stop", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ id }),
      });
      if (!response.ok)
        problem =
          (await response.json().catch(() => ({}))).error ||
          "HTTP " + response.status;
    } catch (error) {
      problem = error.message;
    }
    if (problem) showNote("Could not stop " + label + ": " + problem);
    await refreshLaunches();
    return !problem;
  };
  stop.addEventListener("click", () =>
    stopApp(launchOf(selected.address), labelOf(selected)),
  );
  const reload = (tab) => {
    if (!tab.frame) {
      select(tab);
      return;
    }
    try {
      currentWindow(tab).location.reload();
    } catch {
      tab.frame.src = tab.href;
    }
  };
  byID("views-reload").addEventListener("click", () => reload(selected));

  // The card of the tab under the pointer, or focused with the keyboard.
  let cardTab = null;
  let cardTimer = 0;
  const hideCard = () => {
    clearTimeout(cardTimer);
    if (!cardTab) return;
    cardTab.button.removeAttribute("aria-describedby");
    cardTab.frame?.classList.remove("pictured");
    if (cardTab.frame) cardTab.frame.style.transform = "";
    cardTab = null;
    card.hidden = true;
  };
  // leaveCard waits a little, so that the next tab's card follows without a gap.
  const leaveCard = () => {
    clearTimeout(cardTimer);
    cardTimer = setTimeout(hideCard, 100);
  };
  const planCard = (tab) => {
    clearTimeout(cardTimer);
    if (tab === cardTab || drag?.moving || !menu.hidden || !tabMenu.hidden)
      return;
    cardTimer = setTimeout(() => showCard(tab), cardTab ? 0 : 400);
  };
  const two = (number) => String(number).padStart(2, "0");
  // whenText is a time as the other pages write it, and how long ago that was.
  const whenText = (time) => {
    const date = new Date(time);
    const day = (value) =>
      [
        value.getFullYear(),
        two(value.getMonth() + 1),
        two(value.getDate()),
      ].join("-");
    const clock = two(date.getHours()) + ":" + two(date.getMinutes());
    const minutes = Math.floor((Date.now() - time) / 60000);
    let ago = "just now";
    if (minutes >= 2880) ago = Math.floor(minutes / 1440) + " days ago";
    else if (minutes >= 60) ago = Math.floor(minutes / 60) + " h ago";
    else if (minutes >= 1) ago = minutes + " min ago";
    const today = day(date) === day(new Date());
    return (today ? "" : day(date) + " ") + clock + " (" + ago + ")";
  };
  const kindOf = (tab) => {
    if (tab.page) return "Rotari page";
    const id = launchOf(tab.address);
    if (id)
      return (
        "App, " +
        (launches
          ? launches.get(id)?.state || "no longer listed"
          : "state not known")
      );
    const port = new URL(tab.address).searchParams.get("port");
    if (portOf(tab.address)) return "Port " + port;
    return pageShape(tab) === "table" ? "Table viewer" : "";
  };
  const isPictured = (tab) => tab.frame && tab !== selected && !tab.refused;
  // fillCard writes the card's text, again each second while it is shown.
  const fillCard = () => {
    const tab = cardTab;
    const text = (tag, value) => {
      const element = document.createElement(tag);
      element.textContent = value;
      return element;
    };
    const parts = [text("h2", labelOf(tab))];
    const kind = kindOf(tab);
    if (kind) parts.push(text("p", kind));
    if (tab.refused) parts.push(text("p", "Could not be shown in a tab here."));
    else if (!tab.frame) parts.push(text("p", "Loads when you show it."));
    const launch = launches?.get(launchOf(tab.address));
    const facts = document.createElement("dl");
    for (const [name, value] of [
      ["Target", launch?.target],
      ["Opened", tab.opened && whenText(tab.opened)],
      ["From", tab.from],
      ["Last shown", tab !== selected && tab.left && whenText(tab.left)],
    ])
      if (value) facts.append(text("dt", name), text("dd", value));
    if (facts.childElementCount) parts.push(facts);
    const shot = card.querySelector(".views-shot");
    card.replaceChildren(...(shot ? [shot] : []), ...parts);
  };
  const showCard = (tab) => {
    hideCard();
    if (!tabs.includes(tab)) return;
    cardTab = tab;
    card.replaceChildren();
    card.hidden = false;
    tab.button.setAttribute("aria-describedby", card.id);
    const around = area.getBoundingClientRect();
    const left = tab.element.getBoundingClientRect().left - around.left;
    const most = around.width - card.offsetWidth - 6;
    card.style.left = Math.max(6, Math.min(left, most)) + "px";
    if (isPictured(tab) && around.width && around.height) {
      const style = getComputedStyle(card);
      const room =
        card.clientWidth -
        parseFloat(style.paddingLeft) -
        parseFloat(style.paddingRight);
      const scale = Math.min(room / around.width, 200 / around.height);
      const shot = document.createElement("div");
      shot.className = "views-shot";
      shot.style.width = around.width * scale + "px";
      shot.style.height = around.height * scale + "px";
      card.append(shot);
      const box = shot.getBoundingClientRect();
      tab.frame.style.transform = `translate(${box.left - around.left}px, ${box.top - around.top}px) scale(${scale})`;
      tab.frame.classList.add("pictured");
    }
    fillCard();
  };
  strip.addEventListener("scroll", hideCard);
  addEventListener("resize", hideCard);

  const closeMenu = () => {
    menu.hidden = true;
    tabMenu.hidden = true;
    more.setAttribute("aria-expanded", "false");
  };
  const menuText = (tag, text) => {
    const element = document.createElement(tag);
    element.textContent = text;
    menu.append(element);
  };
  // menuPart lists items under a heading, and is left out when there is nothing to say.
  const menuPart = (heading, items, about = "") => {
    if (!items.length && !about) return;
    menuText("h2", heading);
    if (about) menuText("p", about);
    for (const { label, open, end, forget } of items) {
      const button = document.createElement("button");
      button.type = "button";
      button.textContent = button.title = label;
      button.addEventListener("click", () => {
        closeMenu();
        open();
      });
      const row = document.createElement("div");
      row.className = "views-menu-row";
      row.append(button);
      if (end) {
        const ending = document.createElement("button");
        ending.type = "button";
        ending.className = "views-menu-stop";
        ending.textContent = "Stop";
        ending.setAttribute("aria-label", "Stop " + label);
        ending.addEventListener("click", end);
        row.append(ending);
      }
      if (forget) {
        const forgetting = document.createElement("button");
        forgetting.type = "button";
        forgetting.className = "views-menu-forget";
        forgetting.textContent = "×";
        forgetting.title = "Remove from this list";
        forgetting.setAttribute("aria-label", "Remove " + label);
        forgetting.addEventListener("click", forget);
        row.append(forgetting);
      }
      menu.append(row);
    }
  };
  // addressForm is the menu's field for an address to open.
  const addressForm = () => {
    const form = document.createElement("form");
    form.className = "views-menu-address";
    form.noValidate = true;
    const field = document.createElement("input");
    field.type = "url";
    field.placeholder = "Paste the address of a page here";
    field.autocomplete = "off";
    field.setAttribute("aria-label", "Address to open in a tab");
    const button = document.createElement("button");
    button.type = "submit";
    button.textContent = "Open";
    const problem = document.createElement("p");
    problem.id = "views-address-problem";
    problem.setAttribute("role", "alert");
    field.setAttribute("aria-describedby", problem.id);
    form.append(field, button, problem);
    form.addEventListener("submit", (event) => {
      event.preventDefault();
      problem.textContent = openGiven(field.value);
      if (problem.textContent) field.focus();
      else closeMenu();
    });
    return form;
  };
  const showMenu = () => {
    hideCard();
    menu.replaceChildren(addressForm());
    const running = [...(launches || new Map()).values()].filter(
      (launch) => launch.mode === "service" && launch.state === "running",
    );
    let about = "";
    if (!launches) about = "The server did not say which apps run.";
    else if (running.length)
      about = "Closing a tab does not stop its app. Use Stop.";
    menuPart(
      "Running apps",
      running.map((launch) => ({
        label: launchLabel(launch),
        open: () =>
          openView({ address: launch.base_path + "/", name: launch.name }),
        end: async () => {
          if (await stopApp(launch.id, launchLabel(launch))) showMenu();
        },
      })),
      about,
    );
    // A running app is listed above, and one that has ended has nothing to show again.
    const again = closed.filter((view) => {
      const id = launchOf(view.address);
      return !id || !launches || launches.get(id)?.state === "starting";
    });
    menuPart(
      "Reopen a closed tab",
      again.map((view) => ({
        label: view.name,
        open: () => {
          closed.splice(closed.indexOf(view), 1);
          openView(view);
        },
        forget: () => {
          closed.splice(closed.indexOf(view), 1);
          showMenu();
        },
      })),
    );
    if (again.length > 1) {
      const clear = document.createElement("button");
      clear.type = "button";
      clear.className = "views-menu-clear";
      clear.textContent = "Clear closed tabs";
      clear.addEventListener("click", () => {
        closed.length = 0;
        showMenu();
      });
      menu.append(clear);
    }
    if (menu.childElementCount === 1)
      menuText("p", "No running apps or closed tabs.");
    menu.hidden = false;
    more.setAttribute("aria-expanded", "true");
    menu.querySelector("input").focus();
  };
  // The menu of one tab, for a right click or the keyboard's menu key.
  let menuTab = null;
  const showTabMenu = (tab, x, y) => {
    closeMenu();
    hideCard();
    menuTab = tab;
    const index = tabs.indexOf(tab);
    const id = launchOf(tab.address);
    const others = tabs.filter((other) => !other.page && other !== tab);
    const right = tabs.slice(index + 1);
    const closeAll = (list) => {
      for (const other of list) closeTab(other);
    };
    const groups = [
      [
        ["Reload", () => reload(tab)],
        [
          "Open in a new browser tab",
          () => window.open(tab.href, "_blank", "noopener"),
        ],
      ],
      launches?.get(id)?.state === "running"
        ? [
            ["Stop app", () => stopApp(id, labelOf(tab))],
            [
              "Stop app and close tab",
              async () => {
                if (await stopApp(id, labelOf(tab))) closeTab(tab);
              },
            ],
          ]
        : [],
      [
        index > 1 && ["Move left", () => moveTab(tab, index - 1)],
        index > 0 &&
          right.length && ["Move right", () => moveTab(tab, index + 2)],
      ].filter(Boolean),
      [
        !tab.page && ["Close", () => closeTab(tab)],
        others.length && ["Close other tabs", () => closeAll(others)],
        right.length && ["Close tabs to the right", () => closeAll(right)],
      ].filter(Boolean),
    ];
    tabMenu.replaceChildren();
    tabMenu.setAttribute("aria-label", "Actions for " + labelOf(tab));
    for (const group of groups) {
      if (!group.length) continue;
      if (tabMenu.childElementCount)
        tabMenu.append(document.createElement("hr"));
      for (const [label, act] of group) {
        const item = document.createElement("button");
        item.type = "button";
        item.setAttribute("role", "menuitem");
        item.textContent = label;
        item.addEventListener("click", () => {
          closeMenu();
          act();
        });
        tabMenu.append(item);
      }
    }
    tabMenu.hidden = false;
    const box = tabMenu.getBoundingClientRect();
    tabMenu.style.left =
      Math.max(0, Math.min(x, innerWidth - box.width)) + "px";
    tabMenu.style.top =
      Math.max(0, Math.min(y, innerHeight - box.height)) + "px";
    tabMenu.querySelector("button").focus();
  };
  strip.addEventListener("contextmenu", (event) => {
    const tab = tabs.find((item) => item.element.contains(event.target));
    if (!tab) return;
    event.preventDefault();
    const box = tab.element.getBoundingClientRect();
    // A key press gives no useful place.
    const pointed = event.button === 2;
    showTabMenu(
      tab,
      pointed ? event.clientX : box.left,
      pointed ? event.clientY : box.bottom,
    );
  });
  tabMenu.addEventListener("contextmenu", (event) => event.preventDefault());
  tabMenu.addEventListener("keydown", (event) => {
    const items = [...tabMenu.querySelectorAll("button")];
    const index = items.indexOf(event.target);
    const to = {
      ArrowUp: (index + items.length - 1) % items.length,
      ArrowDown: (index + 1) % items.length,
      Home: 0,
      End: items.length - 1,
    }[event.key];
    if (event.key === "Tab") closeMenu();
    if (to === undefined) return;
    event.preventDefault();
    items[to].focus();
  });

  more.addEventListener("click", async () => {
    if (!menu.hidden) {
      closeMenu();
      return;
    }
    closeMenu();
    await refreshLaunches();
    showMenu();
  });
  addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      hideCard();
      stopDragging();
    }
    if (event.key !== "Escape" || (menu.hidden && tabMenu.hidden)) return;
    const back = menu.hidden ? menuTab.button : more;
    closeMenu();
    back.focus();
  });
  addEventListener("click", (event) => {
    // A button in the menu may have redrawn it, and be in it no longer.
    const path = event.composedPath();
    if (![menu, tabMenu, more].some((part) => path.includes(part))) closeMenu();
  });
  // A click in a tab's page reaches only that page, but takes the focus there.
  addEventListener("blur", () => {
    closeMenu();
    hideCard();
    stopDragging();
  });

  // What the pages in the tabs use (web_views.js, table_view.js,
  // note_page.js).
  window.rotariViews = {
    // open shows a view and says whether it did; it does not when this browser's
    // Settings chose browser tabs.
    open(view) {
      try {
        if (localStorage.getItem(placeKey) === "browser") return false;
      } catch {}
      // What is clicked is in the tab that is shown.
      look(selected);
      return openView({
        address: view.href,
        name: view.name,
        from: labelOf(selected),
        fromPage: selected.page && !isNamed(selected),
      });
    },
    page: () => currentWindow(tabs[0]),
    // showPage shows the rotari page at an address, which it loads only when it is not
    // there, and says whether it did; it does not for an address elsewhere.
    showPage(href) {
      const address = localAddress(href);
      if (!address) return false;
      const [page] = tabs;
      look(page);
      select(page);
      if (pathOf(page.href) !== pathOf(address))
        currentWindow(page).location.assign(address);
      return true;
    },
  };
  // A window opened from here outlives a reload of this page, which replaces the iframes.
  // Handling an event makes this page the opener; a call from an iframe would not.
  addEventListener("rotari-open-window", (event) => {
    const { address, name, features } = event.detail;
    event.detail.opened = window.open(address, name, features);
  });

  const start = () => {
    const asked = new URLSearchParams(location.hash.slice(1));
    let kept = {};
    try {
      kept = JSON.parse(sessionStorage.getItem(storageKey)) || {};
    } catch {}
    const page =
      localAddress(asked.get("page")) ||
      localAddress(kept.page) ||
      location.origin + root + "/";
    const samePage = page === localAddress(kept.page);
    addTab({
      address: page,
      page: true,
      opened: samePage ? Number(kept.pageOpened) || 0 : Date.now(),
      from: samePage ? String(kept.pageFrom || "") : "",
      left: samePage ? Number(kept.pageLeft) || 0 : 0,
    });
    // A window's name is its identity to the Table viewer's other windows, so it is given
    // again only to the same browser tab, reloaded, and not to a copy of it.
    const reloaded =
      performance.getEntriesByType?.("navigation")[0]?.type === "reload";
    for (const view of Array.isArray(kept.tabs) ? kept.tabs : []) {
      const address = localAddress(view?.address);
      if (!address) continue;
      addTab({
        address,
        href: localAddress(view.href),
        name: String(view.name || ""),
        windowName: reloaded ? String(view.windowName || "") : "",
        icon: view.icon,
        opened: Number(view.opened) || 0,
        from: String(view.from || ""),
        left: Number(view.left) || 0,
      });
    }
    arrived = true;
    load(tabs[0]);
    const names = asked.getAll("name");
    const [opened] = asked
      .getAll("open")
      .map((address, index) =>
        tabFor({
          address,
          name: names[index] || "",
          // A link that only offers views did not open them from the page.
          fromPage: asked.get("show") !== "page",
        }),
      )
      .filter(Boolean);
    if (asked.has("open"))
      select((asked.get("show") !== "page" && opened) || tabs[0]);
    else select(tabs[kept.selected] || tabs[0]);
    refreshLaunches();
  };
  start();
  // A page's title and address change without telling this one.
  setInterval(update, 1000);
  setInterval(() => {
    if (!document.hidden && tabs.some((tab) => launchOf(tab.address)))
      refreshLaunches();
  }, 5000);
  addEventListener("pagehide", update);
})();
