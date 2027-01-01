async function loadLogChunk(queue, run, job, attemptID, stream, before) {
  const response = await fetch(
    "/api/log?project_name=" +
      encodeURIComponent(queue) +
      "&run_id=" +
      encodeURIComponent(run) +
      "&job_id=" +
      encodeURIComponent(job) +
      "&stream=" +
      encodeURIComponent(stream) +
      (attemptID ? "&attempt_id=" + encodeURIComponent(attemptID) : "") +
      "&tail=200&before=" +
      before,
  );
  const text = await response.text();
  if (!response.ok) throw new Error(text.trim() || "HTTP " + response.status);
  return text;
}
// loadLogAt loads the part of a log around a line, counted from 1: its text, the line's
// index in it, and how many lines follow it. A static export answers with the whole log.
async function loadLogAt(queue, run, job, attemptID, stream, line) {
  const query = new URLSearchParams({
    project_name: queue,
    run_id: run,
    job_id: job,
    stream,
    tail: "200",
    line: String(line),
  });
  if (attemptID) query.set("attempt_id", attemptID);
  const response = await fetch("/api/log?" + query);
  const text = await response.text();
  if (!response.ok) throw new Error(text.trim() || "HTTP " + response.status);
  return {
    text,
    index: Number(response.headers.get("X-Rotari-Log-Line") ?? line - 1),
    after: Number(response.headers.get("X-Rotari-Log-Before") ?? 0),
  };
}
// Paths in a job's log that name a file open in the editor, at the line printed
// with them. The lines in view are asked about, and the server says which
// paths exist; the log stays text otherwise.
const logLinkAskLimit = 64;
// A longer line is not searched.
const logLinkLineLimit = 4096;
// A path that is no file is asked about again, since a running job makes files.
const logLinkMissingLife = 10000;
let logLinkObserver = null;
// Web addresses in a job's log. One that says no more than "this host", such as
// http://127.0.0.1:8888, is on the host the job ran on, and one with a port may be, so
// the server says how those open (log_addresses.go). The others are plain links, also
// without an editor and in a static export, which asks nothing.
const logAddressForm = /https?:\/\/[^\s"'`<>\\^{}|\x00-\x1f\x7f]+/gi;
// A cluster of the Python client says where its page is, on the host of its script.
const logClusterPageForm =
  /^rotari: (?:Spark|Dask|Ray)'s page: \S+ on ([^\s]+)\s*$/;
const logLoopbackName = /^(localhost|127(\.[0-9]+){3}|0\.0\.0\.0|\[::1?\])$/;
const logPageIsStatic = () =>
  typeof window.__ROTARI_STATIC_STATE__ !== "undefined";
// logAddresses finds the addresses in a line: where each is, whether the server is to be
// asked about it, and the host named after it.
function logAddresses(line) {
  const found = [];
  for (const match of line.matchAll(logAddressForm)) {
    let text = match[0];
    // What ends the sentence, or closes a bracket opened before it, is not the address's.
    for (;;) {
      const last = text.at(-1);
      const open = { ")": "(", "]": "[" }[last];
      if (
        /[.,:;!?*]/.test(last) ||
        (open && text.split(last).length > text.split(open).length)
      )
        text = text.slice(0, -1);
      else break;
    }
    let url;
    try {
      url = new URL(text);
    } catch {
      continue;
    }
    const loopback = logLoopbackName.test(url.hostname);
    if (loopback && logPageIsStatic()) continue;
    found.push({
      start: match.index,
      end: match.index + text.length,
      text,
      url,
      ask: !logPageIsStatic() && (loopback || url.port !== ""),
      host: (loopback && line.match(logClusterPageForm)?.[1]) || "",
    });
  }
  return found;
}
const logAddressKey = (item) => item.host + "\n" + item.text;
const logJobOf = (log) => ({
  project_name: log.queue,
  run_id: log.run,
  job_id: log.job,
  attempt_id: log.attemptID || "",
});
// askLogAddresses is the server's answer on each address, in the order asked.
async function askLogAddresses(log, items) {
  const response = await fetch("/api/log-addresses", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      ...logJobOf(log),
      addresses: items.map(({ text, host }) => ({ address: text, host })),
    }),
  });
  if (!response.ok)
    throw new Error(
      (await response.text()).trim() || "HTTP " + response.status,
    );
  return (await response.json()).addresses;
}
// learnLogAddresses asks about lines' addresses that are not known, or were long ago:
// what opens changes as programs start and jobs end.
async function learnLogAddresses(log, lines) {
  const now = Date.now();
  const unknown = new Map();
  for (const { addresses } of lines)
    for (const item of addresses)
      if (item.ask && !(log.addresses.get(logAddressKey(item))?.until > now))
        unknown.set(logAddressKey(item), item);
  const items = [...unknown.values()];
  for (let start = 0; start < items.length; start += logLinkAskLimit) {
    const asked = items.slice(start, start + logLinkAskLimit);
    let answers;
    try {
      answers = await askLogAddresses(log, asked);
    } catch (error) {
      if (!log.addressesFailed && log === selectedLog)
        window.showEditorNote(
          "Addresses of this job's host are not links: " + error.message,
        );
      log.addressesFailed = true;
      return;
    }
    const until = Date.now() + logLinkMissingLife;
    asked.forEach((item, index) =>
      log.addresses.set(logAddressKey(item), { answer: answers[index], until }),
    );
  }
}
// logAddressLink is the link of an address, or null while it is not known to be one.
function logAddressLink(log, item) {
  const answer = item.ask
    ? log.addresses.get(logAddressKey(item))?.answer
    : { kind: "web" };
  if (!answer) return null;
  if (answer.kind === "web") {
    const link = document.createElement("a");
    link.className = "log-address";
    link.href = item.url.href;
    link.target = "_blank";
    link.rel = "noopener noreferrer";
    link.textContent = item.text;
    return link;
  }
  const link = document.createElement("span");
  link.className = "log-address log-address-" + answer.kind;
  link.textContent = item.text;
  link.tabIndex = 0;
  link.setAttribute("role", "link");
  link.title =
    answer.kind === "closed"
      ? answer.reason
      : "Port " +
        logAddressPort(item) +
        " on " +
        answer.at +
        (answer.kind === "port"
          ? "; opens through rotari web"
          : "; click for how to open it");
  const open = (event) => {
    if (answer.kind === "port")
      window.openLogAddress(
        { ...logJobOf(log), address: item.text, host: item.host },
        event,
      );
    else showLogAddress(log, item, answer);
  };
  link.onclick = (event) => {
    // Selecting text ends in a click too.
    if (getSelection()?.isCollapsed ?? true) open(event);
  };
  link.onkeydown = (event) => {
    if (event.key === "Enter") open(event);
  };
  return link;
}
const logAddressPort = (item) =>
  item.url.port || (item.url.protocol === "https:" ? "443" : "80");
// showLogAddress says where an address is that this browser does not reach, and offers to
// connect there, and a command that brings the port to the user's own computer. What was
// known of it is shown at once, and then what is so now.
async function showLogAddress(log, item, known) {
  document.getElementById("log-address-dialog")?.remove();
  const make = (tag, className, text) => {
    const made = document.createElement(tag);
    if (className) made.className = className;
    if (text !== undefined) made.textContent = text;
    return made;
  };
  const button = (text, onclick) => {
    const made = make("button", "", text);
    made.type = "button";
    made.onclick = onclick;
    return made;
  };
  const dialog = make("dialog", "ports-dialog log-address-dialog");
  dialog.id = "log-address-dialog";
  const title = make("strong");
  title.id = "log-address-title";
  dialog.setAttribute("aria-labelledby", title.id);
  const head = make("div", "ports-head");
  head.append(
    title,
    button("Close", () => dialog.close()),
  );
  const problem = make("div", "ports-problem");
  problem.setAttribute("role", "alert");
  const body = make("div");
  dialog.append(head, make("p", "ports-note", item.text), problem, body);
  const say = (message) => (problem.textContent = message);
  const show = (answer) => {
    title.textContent =
      "Port " + logAddressPort(item) + (answer.at ? " on " + answer.at : "");
    body.replaceChildren();
    if (answer.reason) body.append(make("p", "ports-note", answer.reason));
    if (answer.connect || answer.kind === "port") {
      const open = button("Open", async (event) => {
        say("");
        open.disabled = true;
        open.textContent = answer.connect ? "Connecting…" : "Opening…";
        const opened = await window.openLogAddress(
          { ...logJobOf(log), address: item.text, host: item.host },
          event,
          say,
        );
        open.disabled = false;
        open.textContent = "Open";
        if (opened) dialog.close();
      });
      const line = make("p", "log-address-open");
      line.append(
        open,
        make(
          "span",
          "",
          answer.connect
            ? "Connects from the host of rotari web with your ssh, until the job ends."
            : "",
        ),
      );
      body.append(line);
    }
    if (answer.command) {
      const command = make("code", "", answer.command);
      const copy = button("Copy", async () => {
        await copyText(answer.command);
        copy.textContent = "Copied";
      });
      const line = make("div", "log-address-command");
      line.append(command, copy);
      const there = new URL(item.url.href);
      there.hostname = "127.0.0.1";
      const link = make("a", "", there.origin + there.pathname);
      link.href = there.href;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      const then = make("p", "ports-note", "While it runs, open ");
      then.append(link, " there.");
      body.append(
        make(
          "p",
          "ports-note",
          (answer.connect ? "Or run" : "Run") +
            " this on your own computer, not on the server:",
        ),
        line,
        then,
        make(
          "p",
          "ports-note",
          "The server is named as it names itself. Use the name you log in with if that is another one.",
        ),
      );
    }
  };
  dialog.addEventListener("close", () => dialog.remove());
  dialog.addEventListener("click", (event) => {
    if (event.target === dialog) dialog.close();
  });
  show(known);
  document.body.append(dialog);
  dialog.showModal();
  try {
    const [answer] = await askLogAddresses(log, [item]);
    log.addresses.set(logAddressKey(item), {
      answer,
      until: Date.now() + logLinkMissingLife,
    });
    if (JSON.stringify(answer) !== JSON.stringify(known)) show(answer);
  } catch (error) {
    say("Could not ask how it opens now: " + error.message);
  }
}
// showLogOutput shows the text of the open log, and nothing else's.
function showLogOutput(output, text) {
  const log = selectedLog;
  // Drawing the same text again would lose a selection in it.
  if (log && log.drawn === text && output.textContent === text) return;
  logLinkObserver?.disconnect();
  logLinkObserver = null;
  if (log) log.drawn = text;
  if (!log || log.error) {
    output.textContent = text;
    return;
  }
  const observes = typeof IntersectionObserver !== "undefined";
  const findsPaths = observes && window.editorOffered();
  log.links ||= new Map();
  log.addresses ||= new Map();
  const content = document.createDocumentFragment();
  const searched = [];
  let plain = "";
  text.split("\n").forEach((line, index) => {
    if (index) plain += "\n";
    const short = line.length <= logLinkLineLimit;
    const addresses = short ? logAddresses(line) : [];
    const candidates =
      short && findsPaths
        ? window
            .outputPathCandidates(line)
            .filter(
              ({ start, end }) =>
                !addresses.some((item) => start < item.end && item.start < end),
            )
        : [];
    const target = index === log.at?.index;
    if (!candidates.length && !addresses.length && !target) {
      plain += line;
      return;
    }
    content.append(plain);
    plain = "";
    const element = document.createElement("span");
    element.textContent = line;
    if (target) element.className = "log-line-shown";
    const item = { element, line, candidates, addresses };
    // What needs no answer is a link at once.
    if (addresses.length) linkLogLine(log, { ...item, candidates: [] });
    if (candidates.length || addresses.some(({ ask }) => ask))
      searched.push(item);
    content.append(element);
  });
  content.append(plain);
  if (log.at) content.append(logLatestButton(log));
  output.replaceChildren(content);
  if (!observes || !searched.length) return;
  const bySpan = new Map(searched.map((item) => [item.element, item]));
  logLinkObserver = new IntersectionObserver(
    (entries, observer) => {
      const inView = entries.filter((entry) => entry.isIntersecting);
      for (const entry of inView) observer.unobserve(entry.target);
      if (!inView.length) return;
      const lines = inView.map((entry) => bySpan.get(entry.target));
      const draw = () => {
        if (log !== selectedLog) return;
        for (const line of lines)
          if (line.element.isConnected) linkLogLine(log, line);
      };
      learnLogLinks(log, lines).then(draw);
      learnLogAddresses(log, lines).then(draw);
    },
    { root: output },
  );
  for (const { element } of searched) logLinkObserver.observe(element);
}
// learnLogLinks asks about lines' candidates.
async function learnLogLinks(log, lines) {
  const now = Date.now();
  const unknown = [
    ...new Set(
      lines.flatMap((line) => line.candidates.map((item) => item.text)),
    ),
  ].filter((text) => !(log.links.get(text)?.until > now));
  for (let start = 0; start < unknown.length; start += logLinkAskLimit) {
    const candidates = unknown.slice(start, start + logLinkAskLimit);
    let answer;
    try {
      const response = await fetch("/api/log-links", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ ...logJobOf(log), candidates }),
      });
      if (!response.ok)
        throw new Error(
          (await response.text()).trim() || "HTTP " + response.status,
        );
      answer = await response.json();
    } catch (error) {
      if (!log.linksFailed && log === selectedLog)
        window.showEditorNote(
          "Paths in this log are not links: " + error.message,
        );
      log.linksFailed = true;
      return;
    }
    const until = Date.now() + logLinkMissingLife;
    for (const text of candidates) log.links.set(text, { link: null, until });
    for (const link of answer.links || [])
      log.links.set(link.text, { link, until: Infinity });
  }
}
// linkLogLine makes links of a line's addresses and paths, a longer path holding a shorter.
function linkLogLine(log, { element, line, candidates, addresses }) {
  const linked = [
    ...candidates.map((item) => ({
      ...item,
      link: log.links.get(item.text)?.link,
    })),
    ...addresses.map((item) => ({
      ...item,
      address: logAddressLink(log, item),
    })),
  ]
    .filter((item) => item.link || item.address)
    .sort((a, b) => a.start - b.start || b.end - a.end);
  const content = document.createDocumentFragment();
  let at = 0;
  for (const { start, end, link, address } of linked) {
    if (start < at) continue;
    if (address) {
      content.append(line.slice(at, start), address);
      at = end;
      continue;
    }
    const path = document.createElement("span");
    path.className = "log-path";
    path.textContent = line.slice(start, end);
    window.labelEditorAction(path, {
      title: "Open " + link.path,
      after: link.line ? " at line " + link.line : "",
    });
    path.tabIndex = 0;
    path.setAttribute("role", "link");
    const open = () =>
      window.openInEditor({
        path: link.path,
        folder: false,
        line: link.line,
        column: link.column,
      });
    path.onclick = () => {
      // Selecting text ends in a click too.
      if (getSelection()?.isCollapsed ?? true) open();
    };
    path.onkeydown = (event) => {
      if (event.key === "Enter") open();
    };
    content.append(line.slice(at, start), path);
    at = end;
  }
  if (!at) return;
  content.append(line.slice(at));
  element.replaceChildren(content);
}
// logLatestButton ends a log opened at a line, which shows what it held then and not what
// follows.
function logLatestButton(log) {
  const button = document.createElement("button");
  button.type = "button";
  button.className = "log-latest";
  button.textContent =
    (log.at.after
      ? log.at.after.toLocaleString(uiLocale) + " more lines follow. "
      : "") + "Show the latest output";
  button.onclick = () =>
    showLog(
      log.queue,
      log.run,
      log.job,
      log.attemptID,
      log.stream,
      log.logMode,
    );
  return button;
}
function attachLogLoader(output) {
  output.onscroll = async () => {
    if (
      output.scrollTop > 20 ||
      !selectedLog ||
      selectedLog.loading ||
      selectedLog.done ||
      selectedLog.error
    )
      return;
    if (followTimer) clearInterval(followTimer);
    followTimer = null;
    selectedLog.loading = true;
    const previousHeight = output.scrollHeight;
    let chunk = "";
    try {
      chunk = await loadLogChunk(
        selectedLog.queue,
        selectedLog.run,
        selectedLog.job,
        selectedLog.attemptID,
        selectedLog.stream,
        selectedLog.before + 200,
      );
    } catch (error) {
      chunk = "";
    }
    if (!chunk) {
      selectedLog.done = true;
    } else {
      selectedLog.before += 200;
      if (selectedLog.at) selectedLog.at.index += chunk.split("\n").length;
      selectedOutput = chunk + "\n" + selectedOutput;
      showLogOutput(output, selectedOutput);
      openOutputModal(isCompactOutput(selectedOutput));
      output.scrollTop = output.scrollHeight - previousHeight;
    }
    selectedLog.loading = false;
  };
}
async function showOriginalOutput(run, job, trigger) {
  const parts = pageParts();
  await showLog(decodeURIComponent(parts[1]), run, job, "");
}
// showLog opens a job's log at its end, or at a line of it, counted from 1.
async function showLog(queue, run, job, attemptID, stream, logMode, line) {
  const modal = document.getElementById("output-modal");
  modal.dataset.view = "log";
  logMode = logMode === "separate" ? "separate" : "merge";
  stream = stream || "stdout";
  modal.querySelector("strong").textContent =
    logMode === "separate" ? "Job log — " + stream : "Job log — merged";
  const streamSelect = document.getElementById("log-stream");
  streamSelect.value = stream;
  streamSelect.hidden = logMode !== "separate";
  if (followTimer) clearInterval(followTimer);
  selectedLog = {
    queue: queue,
    run: run,
    job: job,
    attemptID: attemptID,
    stream: stream,
    logMode: logMode,
    before: 0,
    loading: false,
    // A static export gives the whole log at once.
    done: logPageIsStatic(),
    error: "",
  };
  try {
    if (line) {
      const part = await loadLogAt(queue, run, job, attemptID, stream, line);
      selectedOutput = part.text;
      selectedLog.at = part;
      // Scrolling up loads the 200 lines before these.
      selectedLog.before = part.after + part.text.split("\n").length - 200;
    } else {
      selectedOutput = await loadLogChunk(
        queue,
        run,
        job,
        attemptID,
        stream,
        0,
      );
    }
  } catch (error) {
    selectedLog.error = error.message;
    selectedOutput = "Failed to load log: " + error.message;
  }
  const output = ensureModalOutput();
  showLogOutput(output, selectedOutput);
  openOutputModal(isCompactOutput(selectedOutput));
  const shown = output.querySelector(".log-line-shown");
  if (shown) shown.scrollIntoView?.({ block: "center" });
  else output.scrollTop = output.scrollHeight;
  attachLogLoader(output);
  followTimer = setInterval(followOutput, 2000);
}
// showNotes shows a job's notes in the output modal as Markdown.
function showNotes(trigger) {
  if (followTimer) clearInterval(followTimer);
  followTimer = null;
  selectedLog = null;
  selectedOutput = JSON.parse(trigger.dataset.notes || "[]").join("\n\n");
  const modal = document.getElementById("output-modal");
  modal.dataset.view = "notes";
  modal.querySelector("strong").textContent = "Notes";
  showMarkdownOutput();
  openOutputModal(true);
}

// showProbes shows what rotari probe found in an attempt, each report with
// the requirements it did not meet first.
function showProbes(trigger) {
  if (followTimer) clearInterval(followTimer);
  followTimer = null;
  selectedLog = null;
  const data = JSON.parse(trigger.dataset.probes || "{}");
  const sections = (data.probes || []).map((probe) =>
    probe.report
      ? probeReportText(probe.report)
      : probe.name + ": unreadable (" + probe.error + ")",
  );
  if (data.error) sections.push("Probe reports unreadable: " + data.error);
  selectedOutput = sections.join("\n\n");
  const output = ensureModalOutput();
  output.textContent = selectedOutput;
  const modal = document.getElementById("output-modal");
  modal.dataset.view = "probes";
  modal.querySelector("strong").textContent = "What the job saw";
  openOutputModal(true);
}
// probeReportText gives one probe report as rotari probe prints it.
function probeReportText(report) {
  const lines = [
    "Probed " + (report.probed_at || "") + " on " + (report.host || "unknown"),
  ];
  const requirements = [...(report.requirements || [])].sort(
    (a, b) => Number(a.met) - Number(b.met),
  );
  if (requirements.length) {
    lines.push("Requirements:");
    for (const verdict of requirements)
      lines.push(
        "  " +
          (verdict.met ? "ok   " : "FAIL ") +
          probeRequirementText(verdict) +
          ": " +
          verdict.have,
      );
  }
  const cpus = report.cpus || {};
  lines.push(
    "CPUs: " +
      cpus.usable +
      " usable" +
      (cpus.quota_status === "set" ? ", cgroup quota " + cpus.quota : "") +
      (cpus.quota_status === "unknown" ? ", cgroup quota unknown" : ""),
  );
  const memory = report.memory || {};
  lines.push(
    "Memory: " +
      (memory.effective_bytes != null
        ? formatBytes(memory.effective_bytes) + " usable"
        : "unknown") +
      (memory.cgroup_limit_status === "set"
        ? " (cgroup limit " + formatBytes(memory.cgroup_limit_bytes) + ")"
        : ""),
  );
  if (report.node) lines.push("Node: " + nodeLoadText(report.node));
  const gpus = report.gpus || {};
  lines.push(
    "GPUs: " +
      (gpus.usable != null ? gpus.usable + " usable" : "unknown") +
      (gpus.driver_cuda_version
        ? ", driver supports CUDA " + gpus.driver_cuda_version
        : "") +
      (gpus.cuda_visible_devices != null
        ? ", CUDA_VISIBLE_DEVICES=" + gpus.cuda_visible_devices
        : ""),
  );
  for (const source of gpus.sources || [])
    if (source.status !== "ok")
      lines.push(
        "  " +
          source.name +
          " " +
          source.status.replace(/_/g, " ") +
          (source.detail ? ": " + source.detail : ""),
      );
  for (const device of gpus.devices || [])
    lines.push(
      "  " +
        device.index +
        "  " +
        device.name +
        "  " +
        device.memory_total_mib +
        " MiB  driver " +
        device.driver_version,
    );
  if ((report.disks || []).length) lines.push("Disks:");
  for (const disk of report.disks || []) {
    let text = "  " + disk.path + "  ";
    if (disk.status !== "ok") {
      text += disk.status.replace(/_/g, " ") + ": " + (disk.detail || "");
    } else {
      text +=
        disk.fs_type +
        ", " +
        formatBytes(disk.free_bytes) +
        " free" +
        (disk.read_only ? ", read-only" : "");
      if (disk.write)
        text +=
          disk.write.status === "ok"
            ? ", writable"
            : ", write " +
              disk.write.status.replace(/_/g, " ") +
              ": " +
              (disk.write.detail || "");
    }
    lines.push(text);
  }
  return lines.join("\n");
}
function probeRequirementText(verdict) {
  if (verdict.kind === "free")
    return "free " + verdict.path + " >= " + verdict.want;
  if (verdict.kind === "writable") return "writable " + verdict.path;
  if (verdict.kind === "readable") return "readable " + verdict.path;
  if (verdict.kind === "cuda_init") return "CUDA starts";
  return verdict.kind + " >= " + verdict.want;
}

function showDiagnosis(trigger) {
  if (followTimer) clearInterval(followTimer);
  followTimer = null;
  selectedLog = null;
  const analysis = JSON.parse(trigger.dataset.diagnoses || "{}");
  const sections = (analysis.diagnoses || []).map(
    (item) =>
      item.name + "\nEvidence: " + item.evidence + "\nNext: " + item.suggestion,
  );
  if (analysis.status === "no_match") {
    sections.push(
      "No known rule matched.\nNext: " + diagnosisGuidance.noMatchNext,
    );
  } else if (analysis.status === "unavailable") {
    sections.push(
      "Unavailable: " +
        analysis.note +
        "\nNext: " +
        diagnosisGuidance.unavailableNext,
    );
  }
  if (analysis.outdated) {
    sections.push("Note: " + diagnosisGuidance.outdatedNote);
  }
  selectedOutput = sections.join("\n\n");
  const output = ensureModalOutput();
  output.textContent = selectedOutput;
  const modal = document.getElementById("output-modal");
  modal.dataset.view = "diagnosis";
  modal.querySelector("strong").textContent = "Diagnosis";
  openOutputModal(true);
}
async function followOutput() {
  if (
    !selectedLog ||
    selectedLog.at ||
    selectedLog.before > 0 ||
    selectedLog.loading
  )
    return;
  let latest = "";
  try {
    latest = await loadLogChunk(
      selectedLog.queue,
      selectedLog.run,
      selectedLog.job,
      selectedLog.attemptID,
      selectedLog.stream,
      0,
    );
  } catch (error) {
    return;
  }
  if (latest && (selectedLog.error || latest !== selectedOutput)) {
    selectedLog.error = "";
    selectedOutput = latest;
    const output = ensureModalOutput();
    showLogOutput(output, latest);
    output.scrollTop = output.scrollHeight;
    openOutputModal(isCompactOutput(latest));
  }
}
async function log(queue, run, job, attemptID, logMode) {
  await showLog(queue, run, job, attemptID, "stdout", logMode);
}
async function changeLogStream(stream) {
  if (!selectedLog) return;
  await showLog(
    selectedLog.queue,
    selectedLog.run,
    selectedLog.job,
    selectedLog.attemptID,
    stream,
    selectedLog.logMode,
  );
}
function lastLogLines(value, count) {
  const lines = String(value || "").split("\n");
  return lines.slice(Math.max(0, lines.length - count)).join("\n");
}
async function copyText(value) {
  if (navigator.clipboard && navigator.clipboard.writeText) {
    await navigator.clipboard.writeText(value);
    return;
  }
  const area = document.createElement("textarea");
  area.value = value;
  area.style.position = "fixed";
  area.style.opacity = "0";
  document.body.append(area);
  area.select();
  document.execCommand("copy");
  area.remove();
}
function copied(button) {
  const status = button
    .closest(".output-box")
    ?.querySelector(".modal-copy-status");
  clearTimeout(button.copyResetTimer);
  button.classList.add("copied");
  if (status) status.classList.add("visible");
  button.title = "Copied!";
  button.setAttribute("aria-label", "Copied!");
  button.innerHTML =
    '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="m5 12 4 4L19 6"></path></svg>';
  button.copyResetTimer = setTimeout(() => {
    button.classList.remove("copied");
    if (status) status.classList.remove("visible");
    button.title = button.dataset.copyTitle;
    button.setAttribute("aria-label", button.dataset.copyTitle);
    button.innerHTML = button.dataset.copyIcon;
  }, 1200);
}
function copiedTextButton(button) {
  const label = button.textContent;
  button.textContent = "Copied";
  clearTimeout(button.copyResetTimer);
  button.copyResetTimer = setTimeout(() => (button.textContent = label), 1200);
}
async function fetchSelectedLog(tail) {
  if (!selectedLog || selectedLog.error) return selectedOutput;
  const suffix = tail ? "&tail=" + tail : "";
  const response = await fetch(
    "/api/log?project_name=" +
      encodeURIComponent(selectedLog.queue) +
      "&run_id=" +
      encodeURIComponent(selectedLog.run) +
      "&job_id=" +
      encodeURIComponent(selectedLog.job) +
      "&stream=" +
      encodeURIComponent(selectedLog.stream) +
      (selectedLog.attemptID
        ? "&attempt_id=" + encodeURIComponent(selectedLog.attemptID)
        : "") +
      suffix,
  );
  if (!response.ok) throw new Error(await response.text());
  const value = await response.text();
  return tail ? lastLogLines(value, tail) : value;
}
async function copyModalOutput(button) {
  try {
    await copyText(
      document.getElementById("output-modal").dataset.view === "log"
        ? await fetchSelectedLog(0)
        : selectedOutput,
    );
    copied(button);
  } catch (error) {
    alert(error.message);
  }
}
// sendModalOutput sends what the dialog's copy button copies. A path is one word of a
// command, and anything else is pasted text.
async function sendModalOutput() {
  const view = document.getElementById("output-modal").dataset.view;
  try {
    const text = view === "log" ? await fetchSelectedLog(0) : selectedOutput;
    await window.sendToTerminalAndSay(
      text,
      view === "path" ? { word: true } : { pasted: true },
    );
  } catch (error) {
    alert(error.message);
  }
}
async function sendLogTail() {
  try {
    await window.sendToTerminalAndSay(await fetchSelectedLog(100), {
      pasted: true,
    });
  } catch (error) {
    alert(error.message);
  }
}
async function copyLogTail(button) {
  try {
    await copyText(await fetchSelectedLog(100));
    copiedTextButton(button);
  } catch (error) {
    alert(error.message);
  }
}
function updateModalActions() {
  const modal = document.getElementById("output-modal");
  const view = modal.dataset.view;
  document.getElementById("log-stream").hidden =
    view !== "log" || !selectedLog || selectedLog.logMode !== "separate";
  const copyTail = document.getElementById("copy-tail");
  copyTail.hidden = view !== "log";
  copyTail.dataset.copyTitle = "Copy last 100 lines";
  copyTail.dataset.copyIcon ||= copyTail.innerHTML;
  const offersTerminal = Boolean(document.getElementById("terminal-button"));
  document.getElementById("send-tail").hidden =
    view !== "log" || !offersTerminal;
  document.getElementById("report-note").hidden = view !== "ai";
  const redactToggle = document.getElementById("report-redact-toggle");
  redactToggle.hidden = view !== "ai";
  const sourceToggle = document.getElementById("report-source-toggle");
  sourceToggle.hidden = view !== "ai";
  sourceToggle.textContent = reportShowsSource
    ? "Show rendered"
    : "Show Markdown";
  sourceToggle.setAttribute("aria-pressed", String(reportShowsSource));
  const copyButton = document.getElementById("copy-modal");
  copyButton.hidden =
    view === "generate-config" ||
    view === "notification-config" ||
    view === "notification-config-generate" ||
    modal.dataset.editing === "true";
  document.getElementById("send-modal").hidden =
    copyButton.hidden || !offersTerminal;
  document.getElementById("notification-config-save").hidden =
    view !== "notification-config" ||
    document.getElementById("notification-config-editor").dataset.editable !==
      "true";
  document.getElementById("notification-config-reload").hidden =
    view !== "notification-config" ||
    document.getElementById("notification-config-editor").dataset.editable !==
      "true";
  const copyTitle = view === "log" ? "Copy log" : "Copy";
  copyButton.title = copyTitle;
  copyButton.setAttribute("aria-label", copyTitle);
  copyButton.dataset.copyTitle = copyTitle;
  copyButton.dataset.copyIcon ||= copyButton.innerHTML;
}
// reportShowsSource is whether the report modal shows the report's
// Markdown source instead of rendering it.
let reportShowsSource = false;
// showMarkdownOutput puts selectedOutput in the modal both as source and
// rendered; openOutputModal shows the view appropriate for the modal.
function showMarkdownOutput() {
  ensureModalOutput().textContent = selectedOutput;
  document.getElementById("modal-markdown").innerHTML =
    renderMarkdown(selectedOutput);
}
function toggleReportSource() {
  reportShowsSource = !reportShowsSource;
  openOutputModal(false);
}
async function showAIReport(project, run, job, jobIDs) {
  const modal = document.getElementById("output-modal");
  modal.dataset.view = "ai";
  modal.querySelector("strong").textContent = job ? "Job report" : "Run report";
  selectedLog = null;
  selectedOutput = "Preparing...";
  reportShowsSource = false;
  showMarkdownOutput();
  openOutputModal(false);
  selectedReportContext = { project, run, job, jobIDs };
  setReportRedactionButton(true);
  await fetchAIReport(true);
}
async function fetchAIReport(redact) {
  const { project, run, job, jobIDs } = selectedReportContext;
  const params = new URLSearchParams({
    project_name: project.project_name,
    run_id: run.run_id,
  });
  if (job) params.set("job_id", job.id);
  if (!job && jobIDs)
    jobIDs.forEach((jobID) => params.append("job_ids", jobID));
  if (!redact) params.set("redact", "false");
  const response = await fetch("/api/report?" + params);
  selectedOutput = await response.text();
  if (!response.ok)
    selectedOutput = "Failed to prepare report: " + selectedOutput;
  showMarkdownOutput();
  openOutputModal(false);
}
function setReportRedactionButton(redact) {
  const button = document.getElementById("report-redact-toggle");
  button.textContent = `Redact: ${redact ? "On" : "Off"}`;
  button.setAttribute("aria-pressed", String(redact));
  button.dataset.redact = String(redact);
}
async function toggleReportRedaction() {
  if (!selectedReportContext) return;
  const redact =
    document.getElementById("report-redact-toggle").dataset.redact !== "true";
  setReportRedactionButton(redact);
  selectedOutput = "Preparing...";
  showMarkdownOutput();
  await fetchAIReport(redact);
}
function ensureOutputBox() {
  let output = document.getElementById("log");
  if (!output) {
    output = document.createElement("pre");
    output.id = "log";
    output.className = "log";
    const main = document.querySelector("main");
    const pageTitle = document.getElementById("page-title");
    const section = pageTitle && pageTitle.parentElement;
    if (main && section) main.insertBefore(output, section);
  }
  return output;
}
function ensureModalOutput() {
  return document.getElementById("modal-log") || ensureOutputBox();
}
function openOutputModal(compact) {
  const modal = document.getElementById("output-modal");
  const view = modal.dataset.view;
  const readOnlyNote = document.getElementById("config-readonly-note");
  if (readOnlyNote) readOnlyNote.hidden = view !== "config-snapshot";
  document.getElementById("config-current-note").hidden =
    (view !== "config" && view !== "notification-config") ||
    pageParts()[2] !== "run";
  const configSource = document.getElementById("config-source-select");
  if (configSource) configSource.hidden = view !== "config";
  const editingConfig = view === "config" && modal.dataset.editing === "true";
  const editingNotificationConfig = view === "notification-config";
  const generatingConfig =
    view === "generate-config" || view === "notification-config-generate";
  const configPaths = document.getElementById("modal-config-paths");
  configPaths.hidden =
    (view !== "config" &&
      view !== "config-snapshot" &&
      view !== "notification-config") ||
    configPaths.childElementCount === 0;
  document
    .querySelector(".output-box")
    .classList.toggle("notification-config-output", editingNotificationConfig);
  const renderedMarkdown =
    (view === "ai" && !reportShowsSource) || view === "notes";
  ensureModalOutput().hidden =
    editingConfig ||
    editingNotificationConfig ||
    generatingConfig ||
    view === "artifacts" ||
    view === "launches" ||
    view === "launcher-config" ||
    view === "recover" ||
    renderedMarkdown;
  document.getElementById("modal-markdown").hidden = !renderedMarkdown;
  document.getElementById("artifact-view").hidden = view !== "artifacts";
  document.getElementById("launch-view").hidden =
    view !== "launches" && view !== "launcher-config";
  document.getElementById("recover-view").hidden = view !== "recover";
  ensureModalOutput().classList.toggle(
    "log-error",
    view === "log" && !!selectedLog && !!selectedLog.error,
  );
  document.getElementById("config-editor").hidden = !editingConfig;
  document.getElementById("config-generator").hidden = !generatingConfig;
  document.getElementById("notification-config-editor").hidden =
    !editingNotificationConfig;
  if (!editingConfig) delete modal.dataset.editing;
  updateModalActions();
  modal.style.display = "flex";
  modal.querySelector(".output-panel").classList.toggle("compact", !!compact);
}
function closeOutputModal() {
  document.getElementById("output-modal").style.display = "none";
  delete document.getElementById("output-modal").dataset.view;
  delete document.getElementById("output-modal").dataset.editing;
  if (followTimer) clearInterval(followTimer);
  followTimer = null;
  selectedLog = null;
  selectedOutput = "";
  selectedReportContext = null;
}
function restoreSelectedOutput() {
  if (selectedLog && selectedOutput) {
    const output = ensureModalOutput();
    showLogOutput(output, selectedOutput);
    openOutputModal(isCompactOutput(selectedOutput));
    attachLogLoader(output);
  }
}
