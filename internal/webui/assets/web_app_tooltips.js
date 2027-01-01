// Tooltips of the application pages: what the thing under the pointer, or
// focused with the keyboard, is for. One element shows both tooltipHelp's
// texts and the title attributes written all over the UI, which the browser
// shows late, unstyled, and never for the keyboard. Settings turns them off,
// which gives the titles back to the browser.

// tooltipHelp is what to say about parts of the UI that a title does not
// already explain: [selector, text], the heading being the element's own
// text, or [selector, text, heading, reason]. It replaces the element's
// title, so a title that holds facts of its own needs no entry here. A
// disabled element also shows why it is: reason, or else its title.
const tooltipHelp = [
  // Sidebar.
  [
    ".sidebar-home-link",
    "Which server this is, every registered state directory, and the runs running now.",
    "Home",
  ],
  [
    ".sidebar-jobs-link",
    "Running and recently finished jobs of every state directory on one page, and why the failed ones failed.",
    "Recent jobs",
  ],
  [
    ".sidebar-activity-link",
    "A calendar of which projects ran on which days, across state directories.",
    "Activity",
  ],
  [
    ".sidebar-search-link",
    "Find past projects, runs, and jobs by name, command, status, host, failure cause, and more.",
    "History search",
  ],
  [
    ".sidebar-usage-link",
    "Wall time, CPU core-hours, and GPU hours used, grouped by project, tag, script, and more.",
    "Usage",
  ],
  [
    ".sidebar-hosts-link",
    "Find faulty nodes: hosts on which jobs keep failing, whatever the run or project, and why. A probe can check a node now.",
    "Host report",
  ],
  [
    ".sidebar-scheduled-link",
    "What this server runs at set times: your queues, node probes, and continuing interrupted runs on clusters.",
    "Scheduled",
  ],
  // Top bar.
  [
    "#notify-toggle",
    "Desktop notifications from this browser when runs finish or need attention.",
    "Notifications",
  ],
  [
    ".notification-inbox > button",
    "Notifications recorded for runs, kept until you clear them.",
    "Inbox",
  ],
  [
    "#notes-button",
    "Notes in Markdown on this page, to read: what a run was for, or what its results showed. rotari notes writes them too.",
    "Notes",
  ],
  [
    "#stickies-button",
    "Short notes you can pin on any page. Everyone who opens this state directory's Web UI sees them; they change nothing about runs.",
    "Stickies",
  ],
  [
    "#terminal-button",
    "Shells on the server's host, in a panel of this page.",
    "Terminal",
  ],
  [
    "#ports-button",
    "Open a program that listens on a port of the server's host, such as TensorBoard, in this browser.",
    "Ports",
  ],
  [
    "#launches-button",
    "Viewers and commands started on artifacts from this Web UI, and their state.",
    "Launches",
  ],
  [
    "#refresh-button",
    "Read everything again now, including the list of state directories.",
    "Refresh",
  ],
  [
    "#settings-button",
    "Theme, editor, config files, and which rotari this is.",
    "Settings",
  ],
  // A run's jobs and toolbar.
  [
    ".select-failed",
    "Check every job that failed, to rerun or report just those.",
    "",
    "No job failed.",
  ],
  [
    ".select-failed-unfinished",
    "Check every job that failed or has not finished.",
    "",
    "No job failed or is unfinished.",
  ],
  [
    ".create-selected",
    "Replace the project's queue with copies of the checked jobs. Nothing runs until you run the queue.",
    "",
    "Check the jobs to copy first.",
  ],
  [
    ".append-selected",
    "Add copies of the checked jobs to the project's queue. Nothing runs until you run the queue.",
    "",
    "Check the jobs to copy first.",
  ],
  [
    ".run-ai",
    "This run's notes, jobs, and failure evidence as Markdown, to read or to paste to an AI assistant. It is sent nowhere.",
    "",
    "Check the jobs to report on first.",
  ],
  [
    ".cancel-selected-jobs",
    "Stop the checked jobs that have not finished, including those waiting in a scheduler. The other jobs go on.",
    "",
    "No checked job is unfinished.",
  ],
  [
    ".suspend-resume-selected-jobs",
    "Pause the checked running jobs, or let paused ones go on.",
    "",
    "No checked job is running or suspended.",
  ],
  [
    ".resubmit-selected-jobs",
    "Run the checked jobs again in this run, optionally with other executor options.",
  ],
  [
    ".run-config-snapshot",
    "The configuration as it was when this run started. Later edits to the config do not change it.",
  ],
  [".cancel-run", "Stop the whole run and all of its unfinished jobs."],
  [
    ".delete-run",
    "Delete this run's records and logs from the state directory.",
  ],
  // A job's buttons.
  [".view-log", "What the job printed, stdout and stderr."],
  [
    ".view-artifacts",
    "The files this job wrote or was given: preview, download, or open them in a viewer.",
  ],
  [
    ".diagnosis",
    "What rotari found in the log of this failure: the likely cause and what to do about it.",
  ],
  [".view-probes", "What rotari probe saw on the node before the job started."],
  [
    ".view-notes",
    "Notes people and agents left on this job with rotari notes.",
    "Notes",
  ],
  [
    ".job-ai",
    "This job's command, result, and failure evidence as Markdown, to read or to paste to an AI assistant. It is sent nowhere.",
  ],
  // The queue.
  [
    ".save-job",
    "Save the changes made in this row to the queued job.",
    "",
    "Nothing in this row has changed.",
  ],
  [
    ".remove-job",
    "Take this job out of the queue. The run it was copied from keeps it.",
  ],
  // Table columns whose names do not say it.
  [
    'th[data-sort="client"]',
    "Whether a terminal is following the run. A run started with --async, or detached, goes on without one.",
  ],
  [
    'th[data-sort="exit"]',
    "The exit code: 0 is success, anything else a failure.",
  ],
  ['th[data-sort="queued"]', "Jobs in the queue, waiting for the next run."],
  [
    'th[data-sort="interrupted"]',
    "Runs whose coordinator stopped before they finished. Open the project to recover them.",
  ],
  [
    'th[data-sort="attempt"]',
    "Which try of the job is shown. Retries and resubmits add attempts; choose another from the row's menu.",
  ],
  [
    'th[data-sort="executor"]',
    "What runs the job: this host, ssh, or a scheduler such as Slurm.",
  ],
  [
    'th[data-sort="options"]',
    "Options passed on to the executor, such as --mem=56G for Slurm.",
  ],
  [
    'th[data-sort="stage"]',
    "A named group of jobs. A job that depends on a stage starts once every job in it has succeeded.",
  ],
  [
    'th[data-sort="tags"]',
    "Labels given with the job, which filters and Usage can group by.",
  ],
  [
    'th[data-sort="probe"]',
    "Whether the node met what rotari probe checked before the job started.",
  ],
  [
    'th[data-sort="cpu_hours"]',
    "Wall time × the CPUs recorded as allocated, not how busy they were.",
  ],
  [
    'th[data-sort="gpu_hours"]',
    "Wall time × the GPUs recorded as allocated, not how busy they were.",
  ],
  [
    'th[data-sort="depends"]',
    "Jobs or stages that must succeed before this job starts.",
  ],
  [
    'th[data-sort="estimate"]',
    "How long the job is likely to take, from successful runs of the last 90 days.",
  ],
  [
    '.project-runs th[data-sort="source"]',
    "The jj change or git commit that the jobs this run executed ran from. Jobs carried from earlier runs are not covered. Point at one to light the runs of the same code.",
  ],
  [
    'th[data-sort="source_run"]',
    "The run and job this queued job was copied from.",
  ],
  [
    'th[data-sort="source_status"]',
    "How the job ended in the run it was copied from.",
  ],
];

// tooltipStatuses explains a status pill by its base word (statusBase).
const tooltipStatuses = {
  success: "It finished with exit code 0.",
  finished: "Every job of the run finished successfully.",
  failed: "It ended without success. Its page has the cause and the log.",
  running: "It has started and has not finished.",
  pending:
    "rotari has not submitted it yet: it waits for a dependency, a free slot, or its turn.",
  waiting: "The scheduler has accepted it but has not started it.",
  suspended: "It is paused, and goes on when resumed.",
  blocked: "It never ran, because a job it depends on failed.",
  cancelled: "It was stopped before it finished.",
  "not started": "The run failed before it could start this job.",
  interrupted:
    "The run's coordinator stopped before the run finished. Its jobs may still be running; Recover… continues or releases it.",
  incomplete:
    "The run has no result and nothing is running it, usually because it was released after an interruption.",
  unknown:
    "Its outcome could not be established from the records. Check the log or the scheduler before running it again.",
  unreadable: "Its record could not be read; the page says why.",
};

const tooltipKey = "rotari-tooltips";
const tooltipTitleDelay = 400;
// Explanations wait longer, so that they stay out of the way of someone who
// knows the button.
const tooltipHelpDelay = 800;
const tooltipSelector =
  tooltipHelp.map(([selector]) => selector).join(",") +
  ',.status-pill,[title]:not([title=""])';

// tooltipStatusHelp explains a pill, or returns "" for one that shows
// something other than a status, such as a smoke run's verdict.
function tooltipStatusHelp(label) {
  const base = statusBase(label);
  if (!Object.hasOwn(tooltipStatuses, base)) return "";
  const lower = label.toLowerCase();
  return (
    tooltipStatuses[base] +
    (lower.includes("(carried)")
      ? " Carried: the result is from an earlier run, and the job did not run again."
      : "") +
    (lower.includes("(accepted)")
      ? " Accepted: it failed, and was marked as good enough."
      : "") +
    (lower.includes("(recorded)")
      ? " Recorded: this was last written down, and is not a live check."
      : "")
  );
}
// tooltipContent is what to show for element, whose title is title: a
// heading, a text, and the reason a disabled element gives; null for nothing.
function tooltipContent(element, title) {
  const label = element.textContent.trim();
  const entry = tooltipHelp.find(([selector]) => element.matches(selector));
  let text = "";
  if (entry) text = entry[1];
  else if (element.matches(".status-pill")) {
    // A pill with a title says something of its own.
    if (!title) text = tooltipStatusHelp(label);
  }
  if (text)
    return {
      heading: (entry && entry[2]) || label,
      text,
      reason: element.matches(":disabled")
        ? (entry && entry[3]) || title || ""
        : "",
    };
  return title ? { heading: "", text: title, reason: "" } : null;
}

function initTooltips() {
  const box = document.createElement("div");
  box.id = "tooltip";
  box.className = "tooltip";
  box.setAttribute("role", "tooltip");
  // In the top layer, a dialog cannot cover it.
  if (typeof box.showPopover === "function") box.popover = "manual";
  else box.hidden = true;
  document.body.append(box);

  // held is the element pointed at or focused. Its title is kept here, and
  // in data-tooltip-title for code that reads it, and emptied while held, so
  // that the browser does not show it, or an ancestor's, as well.
  let held = null;
  let timer = 0;
  let follower = 0;
  let point = { x: 0, y: 0 };
  const enabled = () => {
    try {
      return localStorage.getItem(tooltipKey) !== "off";
    } catch {
      return true;
    }
  };
  let on = enabled();

  const hide = () => {
    clearTimeout(timer);
    if (!held?.shown) return;
    held.shown = false;
    if (box.popover) box.hidePopover();
    else box.hidden = true;
    if (held.describedBy === null)
      held.element.removeAttribute("aria-describedby");
    else held.element.setAttribute("aria-describedby", held.describedBy);
  };
  const place = () => {
    const anchor = held.element.getBoundingClientRect();
    const size = box.getBoundingClientRect();
    const gap = 8;
    // Beside the sidebar, where it covers no other link.
    const sidebar = held.element.closest(".sidebar")?.getBoundingClientRect();
    if (sidebar && sidebar.right + gap + size.width <= innerWidth) {
      box.style.top =
        Math.max(gap, Math.min(anchor.top, innerHeight - size.height - gap)) +
        "px";
      box.style.left = sidebar.right + gap + "px";
      return;
    }
    const below = anchor.bottom + gap;
    const top =
      below + size.height <= innerHeight
        ? below
        : Math.max(gap, anchor.top - gap - size.height);
    // A wide element, such as a row, has it by the pointer.
    const start =
      held.pointer && anchor.width > size.width ? point.x : anchor.left;
    const left = Math.max(gap, Math.min(start, innerWidth - size.width - gap));
    box.style.top = top + "px";
    box.style.left = left + "px";
  };
  const draw = () => {
    const content = tooltipContent(held.element, held.title);
    if (!content) return false;
    box.replaceChildren(
      ...["heading", "text", "reason"]
        .filter((part) => content[part])
        .map((part) => {
          const line = document.createElement("div");
          line.className = "tooltip-" + part;
          line.textContent = content[part];
          return line;
        }),
    );
    return true;
  };
  const show = () => {
    follow();
    if (!held || held.shown || held.dismissed || !draw()) return;
    held.shown = true;
    held.describedBy = held.element.getAttribute("aria-describedby");
    held.element.setAttribute(
      "aria-describedby",
      (held.describedBy ? held.describedBy + " " : "") + box.id,
    );
    if (box.popover) box.showPopover();
    else box.hidden = false;
    place();
  };
  const titleObserver = new MutationObserver(() => {
    // The page gave the held element another title, or took it away.
    const title = held?.element.getAttribute("title");
    if (!held || title === "") return;
    keepTitle(title);
    if (!held.shown) return;
    if (draw()) place();
    else hide();
  });
  const keepTitle = (title) => {
    held.title = title;
    if (title) held.element.dataset.tooltipTitle = title;
    else delete held.element.dataset.tooltipTitle;
    held.element.setAttribute("title", "");
  };
  const release = () => {
    if (!held) return;
    hide();
    clearInterval(follower);
    // A title given just now, which the observer has not reported yet.
    const late = titleObserver.takeRecords().length
      ? held.element.getAttribute("title")
      : "";
    titleObserver.disconnect();
    const title = late === "" ? held.title : late;
    if (title === null) held.element.removeAttribute("title");
    else held.element.setAttribute("title", title);
    delete held.element.dataset.tooltipTitle;
    if (held.named) held.element.removeAttribute("aria-label");
    held = null;
  };
  const hold = (element, pointer) => {
    release();
    held = { element, pointer, shown: false, dismissed: false };
    const title = element.getAttribute("title");
    // An icon named only by its title keeps its name.
    held.named =
      !!title &&
      element.matches("button, a") &&
      !element.hasAttribute("aria-label") &&
      !element.textContent.trim();
    if (held.named) element.setAttribute("aria-label", title);
    keepTitle(title);
    titleObserver.observe(element, { attributeFilter: ["title"] });
    titleObserver.takeRecords();
    follower = setInterval(follow, 250);
    const helped = tooltipContent(element, title)?.text !== title;
    timer = setTimeout(show, helped ? tooltipHelpDelay : tooltipTitleDelay);
  };
  // find is the nearest element with something to say, but none in a
  // terminal's screen, whose links have titles that change as it is drawn.
  const find = (target) => {
    if (!on || !target?.closest || target.closest(".terminal-viewport"))
      return null;
    let element = target.closest(tooltipSelector);
    while (
      element &&
      element !== held?.element &&
      !tooltipContent(element, element.getAttribute("title"))
    )
      element = element.parentElement?.closest(tooltipSelector);
    // The held element has no title to be found by.
    if (
      held?.element.contains(target) &&
      (!element || element.contains(held.element))
    )
      return held.element;
    return element || null;
  };
  // follow keeps to the held element as the page scrolls and is drawn again:
  // a page that polls replaces it with one that says the same.
  const follow = () => {
    if (!held) return;
    const { element, shown, dismissed, pointer } = held;
    const visible = element.isConnected && element.getClientRects().length > 0;
    if (visible && !pointer) {
      if (shown) place();
      return;
    }
    if (!document.elementFromPoint) {
      if (!element.isConnected) release();
      return;
    }
    const next = pointer
      ? find(document.elementFromPoint(point.x, point.y))
      : null;
    if (next === element) {
      if (shown) place();
      return;
    }
    const said = JSON.stringify(tooltipContent(element, held.title));
    release();
    if (!next) return;
    const same =
      said === JSON.stringify(tooltipContent(next, next.getAttribute("title")));
    hold(next, true);
    if (!same) return;
    held.dismissed = dismissed;
    if (shown) show();
  };
  // dismiss hides it until another element is pointed at or focused.
  const dismiss = () => {
    if (!held) return;
    hide();
    held.dismissed = true;
  };

  document.addEventListener(
    "pointerover",
    (event) => {
      if (event.pointerType === "touch") return;
      point = { x: event.clientX, y: event.clientY };
      // The page was drawn again under a resting pointer.
      if (held?.pointer && !held.element.isConnected) {
        follow();
        return;
      }
      const element = find(event.target);
      if (element && element === held?.element) return;
      if (element) hold(element, true);
      else if (held?.pointer) release();
    },
    true,
  );
  document.addEventListener(
    "pointermove",
    (event) => {
      point = { x: event.clientX, y: event.clientY };
    },
    { capture: true, passive: true },
  );
  document.documentElement.addEventListener("pointerleave", () => {
    if (held?.pointer) release();
  });
  document.addEventListener("pointerdown", dismiss, true);
  document.addEventListener("keydown", dismiss, true);
  document.addEventListener("focusin", (event) => {
    if (!event.target.matches?.(":focus-visible")) return;
    const element = find(event.target);
    if (element && element !== held?.element) hold(element, false);
  });
  document.addEventListener("focusout", () => {
    if (held && !held.pointer) release();
  });
  document.addEventListener(
    "scroll",
    (event) => {
      if (held && event.target.contains(held.element)) follow();
    },
    { capture: true, passive: true },
  );
  window.addEventListener("blur", release);

  const choice = document.getElementById("tooltips-choice");
  const apply = () => {
    if (choice) choice.checked = on;
    if (!on) release();
  };
  apply();
  choice?.addEventListener("change", () => {
    on = choice.checked;
    try {
      localStorage.setItem(tooltipKey, on ? "on" : "off");
    } catch {
      // Storage can be unavailable; the choice then lasts for this page.
    }
    apply();
  });
  // A choice made in another tab applies here too.
  window.addEventListener("storage", (event) => {
    if (event.key !== tooltipKey) return;
    on = enabled();
    apply();
  });
}
