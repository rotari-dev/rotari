// Artifact candidates of a job attempt, and previews of their contents on
// the live server. The server decides which entries may be previewed and
// computes every field; this file only lays them out.
let selectedArtifacts = null;
const artifactImageTypes = ["png", "jpg", "jpeg", "gif", "svg"];
const artifactAudioTypes = ["wav", "mp3", "flac", "ogg", "oga", "opus", "m4a"];
const artifactVideoTypes = ["mp4", "webm", "mov"];
// Text shown from the end, like a job log; other text starts at the top.
const artifactTailTypes = ["log", "txt"];
const artifactTextTypes = [
  "json",
  "jsonl",
  "yaml",
  "yml",
  "toml",
  "py",
  "sh",
  "bash",
  "zsh",
  "js",
  "mjs",
  "cjs",
  "ts",
  "tsx",
  "go",
  "rs",
  "java",
  "c",
  "h",
  "cc",
  "cpp",
  "cxx",
  "hpp",
  "cs",
  "rb",
  "php",
  "swift",
  "kt",
  "kts",
  "lua",
  "pl",
  "r",
  "sql",
  "md",
  "markdown",
  "xml",
  "html",
  "htm",
  "css",
  "dockerfile",
  "makefile",
  "diff",
  "patch",
  "cfg",
  "ini",
  "conf",
  "out",
  "err",
];
async function showArtifacts(queue, run, job, attemptID) {
  const modal = document.getElementById("output-modal");
  modal.dataset.view = "artifacts";
  modal.querySelector("strong").textContent = "Artifacts";
  if (followTimer) clearInterval(followTimer);
  followTimer = null;
  selectedLog = null;
  selectedArtifacts = { queue, run, job, attemptID, listing: null };
  selectedOutput = "Loading...";
  artifactView().textContent = selectedOutput;
  openOutputModal(false);
  try {
    const response = await fetch(
      "/api/artifacts?" + artifactParams(selectedArtifacts),
    );
    if (!response.ok) throw new Error(await response.text());
    selectedArtifacts.listing = await response.json();
    selectedOutput = formatArtifactListing(selectedArtifacts.listing);
    // The working directory is a row even without candidates.
    if (
      (selectedArtifacts.listing.entries || []).length ||
      selectedArtifacts.listing.working_directory_type ||
      writtenEntries(selectedArtifacts.listing).length
    ) {
      renderArtifactListing();
    } else {
      showArtifactText();
    }
  } catch (error) {
    selectedOutput = "Failed to load artifacts: " + error.message;
    showArtifactText();
  }
}
// showArtifactText shows a listing without entries, or a failure, as plain
// text in the log box, where the copy button sits as it does for logs.
function showArtifactText() {
  document.getElementById("output-modal").dataset.view = "artifacts-text";
  ensureModalOutput().textContent = selectedOutput;
  openOutputModal(isCompactOutput(selectedOutput));
}
function artifactView() {
  return document.getElementById("artifact-view");
}
function artifactParams(context, extra) {
  const params = new URLSearchParams({
    project_name: context.queue,
    run_id: context.run,
    job_id: context.job,
  });
  if (context.attemptID) params.set("attempt_id", context.attemptID);
  Object.entries(extra || {}).forEach(([key, value]) => {
    if (value !== undefined && value !== "") params.set(key, value);
  });
  return params;
}
// formatArtifactListing lays out a listing from /api/artifacts line for
// line as `rotari show -j JOB --artifacts` prints it; the copy button copies
// this text.
function formatArtifactListing(listing) {
  if (listing.error) return "Artifacts: unreadable (" + listing.error + ")";
  if (!listing.recorded && !listing.written) return "Artifacts: (not recorded)";
  const entries = listing.entries || [];
  const lines = [];
  if (!listing.recorded) {
    lines.push("Artifacts: (not recorded)");
  } else if (!entries.length) {
    lines.push("Artifacts: none found");
  } else {
    lines.push(
      listing.working_directory
        ? "Artifacts: relative to " + listing.working_directory
        : "Artifacts:",
    );
    entries.forEach((entry) =>
      lines.push(
        "  " +
          entry.type.padEnd(9) +
          "  " +
          entry.display_path +
          "  (" +
          entry.origin +
          ")",
      ),
    );
  }
  const notes = listing.diagnostics || [];
  if (notes.length) {
    lines.push("Discovery notes:");
    notes.forEach((note) =>
      lines.push("  " + (note.source ? note.source + ": " : "") + note.message),
    );
  }
  const written = listing.written;
  if (written) {
    lines.push("Written by this attempt: " + written.entries.length);
    written.entries.forEach((entry) =>
      lines.push(
        ((entry.overlaps || []).length ? "! " : "  ") +
          entry.type.padEnd(9) +
          "  " +
          entry.display_path,
      ),
    );
    if (written.limit_reached)
      lines.push("  listing stopped at the file limit");
    (written.overlaps || []).forEach((overlap) =>
      lines.push("! " + describeWrittenOverlap(overlap)),
    );
    if (written.overlaps_omitted)
      lines.push("! " + describeOmittedOverlaps(written.overlaps_omitted));
    if ((written.missing_written || []).length)
      lines.push(
        "! wrote nothing matching: " + written.missing_written.join(", "),
      );
    if ((written.required_written_missing || []).length)
      lines.push(
        "! required output missing: " +
          written.required_written_missing.join(", "),
      );
    if (written.error) lines.push("! " + written.error);
  }
  return lines.join("\n") + "\n";
}
// WRITTEN_ENTRY_PREFIX, followed by an index, names a file the attempt
// wrote; matches artifactWrittenEntryPrefix in
// internal/webui/artifact_files.go.
const WRITTEN_ENTRY_PREFIX = "w";
function writtenEntries(listing) {
  return (listing && listing.written && listing.written.entries) || [];
}
function writtenEntryIndex(index) {
  const match = /^w(\d+)$/.exec(String(index));
  return match ? Number(match[1]) : -1;
}
// describeWrittenOverlap says what an overlap means for the attempt, as
// written.Describe does for the CLI.
function describeWrittenOverlap(overlap) {
  const job = overlap.job_name || overlap.job_id;
  const files =
    overlap.path_count + (overlap.path_count === 1 ? " file" : " files");
  const other =
    "job " +
    job +
    " (project " +
    overlap.project +
    ", run " +
    overlap.run_id +
    ")";
  return overlap.kind === "written_while_both_ran"
    ? files + " also written by " + other + " while both ran"
    : "overwrote " + files + " written by " + other;
}
// describeOmittedOverlaps counts the overlaps a result left out, as
// written.DescribeOmitted does for the CLI.
function describeOmittedOverlaps(omitted) {
  return omitted === 1
    ? "and 1 more job's attempt wrote files this attempt wrote"
    : "and " + omitted + " more jobs' attempts wrote files this attempt wrote";
}
function writtenOverlapLink(overlap) {
  const href = appURL(
    "/project/" +
      encodeURIComponent(overlap.project) +
      "/run/" +
      encodeURIComponent(overlap.run_id) +
      "?job_id=" +
      encodeURIComponent(overlap.job_id),
  );
  return (
    '<a class="link written-overlap-link" href="' +
    esc(href) +
    '">' +
    esc(overlap.job_name || overlap.job_id) +
    "</a>"
  );
}
function renderArtifactListing() {
  const listing = selectedArtifacts.listing;
  const entries = listing.entries || [];
  const previewable = listing.previewable || [];
  // Download and Launch with need the live server or copied contents.
  const actions = !!listing.previewable;
  // The working directory is listed first, apart from the candidates: it
  // holds what a job writes without naming it, such as a tracker's store.
  const rowEntries = entries.map((entry, index) => ({
    entry,
    index,
    open: previewable[index],
  }));
  if (listing.working_directory_type) {
    rowEntries.unshift({
      entry: {
        type: listing.working_directory_type,
        display_path: ".",
        origin: "working directory",
      },
      index: WORKING_DIRECTORY_ENTRY,
      open: listing.working_directory_previewable,
    });
  }
  const rows = rowEntries
    .map(({ entry, index, open }) => {
      const path = open
        ? '<button type="button" class="artifact-open" ' +
          actionAttributes("openArtifact", index, "", entry.type) +
          ">" +
          esc(entry.display_path) +
          "</button>"
        : esc(entry.display_path);
      return (
        '<tr class="artifact-row artifact-type-' +
        esc(entry.type) +
        '" data-entry="' +
        esc(String(index)) +
        '"><td>' +
        artifactTypeBadge(entry.type) +
        "</td><td>" +
        esc(entry.origin) +
        "</td><td>" +
        path +
        "</td>" +
        (actions
          ? artifactActionCells(index, "", open ? entry.type : "")
          : "") +
        "</tr>"
      );
    })
    .join("");
  const written = listing.written;
  const writtenPreviewable = listing.written_previewable || [];
  const overlaps = (written && written.overlaps) || [];
  const writtenRows = writtenEntries(listing)
    .map((entry, position) => {
      const index = WRITTEN_ENTRY_PREFIX + position;
      const open = writtenPreviewable[position];
      const marked = (entry.overlaps || []).map((at) => overlaps[at]);
      const path = open
        ? '<button type="button" class="artifact-open" ' +
          actionAttributes("openArtifact", index, "", entry.type) +
          ">" +
          esc(entry.display_path) +
          "</button>"
        : esc(entry.display_path);
      return (
        '<tr class="artifact-row artifact-written artifact-type-' +
        esc(entry.type) +
        (marked.length ? " artifact-overwritten" : "") +
        '" data-entry="' +
        esc(index) +
        '"><td>' +
        artifactTypeBadge(entry.type) +
        "</td><td>" +
        (marked.length
          ? '<span class="written-warning" title="Another job also wrote this file">⚠</span> also by ' +
            marked.map(writtenOverlapLink).join(", ")
          : "written by this attempt") +
        "</td><td>" +
        path +
        "</td>" +
        (actions
          ? artifactActionCells(index, "", open ? entry.type : "")
          : "") +
        "</tr>"
      );
    })
    .join("");
  const writtenGroup = written
    ? '<tr class="artifact-group"><th colspan="' +
      (actions ? 5 : 3) +
      '">Written by this attempt (' +
      written.entries.length +
      (written.limit_reached ? ", listing stopped at the file limit" : "") +
      ")</th></tr>" +
      writtenRows
    : "";
  const writtenNotes =
    overlaps
      .map(
        (overlap) =>
          '<li><span class="written-warning">⚠</span> ' +
          esc(describeWrittenOverlap(overlap)) +
          ": " +
          writtenOverlapLink(overlap) +
          "</li>",
      )
      .join("") +
    (written && written.overlaps_omitted
      ? '<li><span class="written-warning">⚠</span> ' +
        esc(describeOmittedOverlaps(written.overlaps_omitted)) +
        "</li>"
      : "") +
    (written && written.missing_written && written.missing_written.length
      ? '<li><span class="written-warning">⚠</span> wrote nothing matching: ' +
        esc(written.missing_written.join(", ")) +
        "</li>"
      : "") +
    (written &&
    written.required_written_missing &&
    written.required_written_missing.length
      ? '<li><span class="written-warning">⚠</span> required output missing: ' +
        esc(written.required_written_missing.join(", ")) +
        "</li>"
      : "") +
    (written && written.error
      ? '<li><span class="written-warning">⚠</span> ' +
        esc(written.error) +
        "</li>"
      : "");
  const notes = (listing.diagnostics || [])
    .map(
      (note) =>
        "<li>" +
        esc((note.source ? note.source + ": " : "") + note.message) +
        "</li>",
    )
    .join("");
  const hint =
    (listing.previewable
      ? ""
      : '<p class="meta">Previews need the live Web UI, or a static export made with --static-artifact-contents.</p>') +
    (listing.roots_note
      ? '<p class="meta artifact-roots-note">' +
        esc(listing.roots_note) +
        "</p>"
      : "");
  artifactView().innerHTML =
    (listing.working_directory
      ? '<p class="meta">Relative to ' + esc(listing.working_directory) + "</p>"
      : "") +
    hint +
    '<table class="runs artifact-table"><thead><tr><th>Type</th><th>Found in</th><th>Path</th>' +
    (actions ? "<th>Launch</th><th>Download</th>" : "") +
    "</tr></thead><tbody>" +
    rows +
    writtenGroup +
    "</tbody></table>" +
    (writtenNotes
      ? '<ul class="artifact-notes written-overlaps">' + writtenNotes + "</ul>"
      : "") +
    (notes
      ? '<p class="meta">Discovery notes</p><ul class="artifact-notes">' +
        notes +
        "</ul>"
      : "") +
    '<div id="artifact-preview" class="artifact-preview"></div>';
  fillArtifactLaunchButtons(artifactView());
}
function artifactPreview() {
  return document.getElementById("artifact-preview");
}
// setArtifactPreview shows a preview and fills its title line's launch
// buttons.
function setArtifactPreview(html) {
  const preview = artifactPreview();
  preview.innerHTML = html;
  fillArtifactLaunchButtons(preview);
}
// artifactPath is a content route with its query, for fetch, which adds
// the basedir prefix itself; artifactURL adds it for img and a elements.
function artifactPath(path, index, child, extra) {
  return (
    path +
    "?" +
    artifactParams(
      selectedArtifacts,
      Object.assign({ entry: String(index), child }, extra || {}),
    )
  );
}
function artifactURL(path, index, child, extra) {
  // A static export made with --static-artifact-contents serves its copy.
  if (typeof staticArtifactFileURL === "function") {
    const copy = staticArtifactFileURL(
      artifactParams(selectedArtifacts, { entry: String(index), child }),
    );
    if (copy) return copy;
  }
  return appURL(artifactPath(path, index, child, extra));
}
// WORKING_DIRECTORY_ENTRY names the listing's working directory where an
// entry index is taken; matches artifactWorkingDirectoryEntry in
// internal/webui/artifact_files.go.
const WORKING_DIRECTORY_ENTRY = "wd";
// BASEDIR_PARENT_ENTRY names, for a launch on a run without a job, the
// directory holding the basedir; matches launchBasedirParentEntry in
// internal/webui/launches.go.
const BASEDIR_PARENT_ENTRY = "basedir_parent";
function artifactEntry(index) {
  if (index === BASEDIR_PARENT_ENTRY)
    return {
      path: selectedArtifacts.basedirParent,
      display_path: selectedArtifacts.basedirParent,
    };
  const listing = selectedArtifacts.listing;
  const written = writtenEntryIndex(index);
  if (written >= 0) return writtenEntries(listing)[written];
  return index === WORKING_DIRECTORY_ENTRY
    ? { path: listing.working_directory, display_path: "." }
    : listing.entries[index];
}
function artifactExtension(index, child) {
  const name = child || artifactEntry(index).path;
  const dot = name.lastIndexOf(".");
  return dot > name.lastIndexOf("/") ? name.slice(dot + 1).toLowerCase() : "";
}
function artifactTitle(index, child) {
  const entry = artifactEntry(index);
  return entry.display_path + (child ? "/" + child : "");
}
function artifactDownloadLink(index, child) {
  return (
    '<a class="artifact-download" href="' +
    esc(artifactURL("/api/artifact-file", index, child, { download: "1" })) +
    '" download>Download</a>'
  );
}
// openArtifact previews a listed entry, or a child of a listed directory:
// a directory's children, an image, text a page at a time, a table, or
// otherwise the file's size and time with a download.
async function openArtifact(index, child, type) {
  try {
    await renderArtifactPreview(index, child, type);
  } finally {
    // Wait for the contents so the scroll is not limited by a short loading
    // placeholder. Only opening an entry moves the view, not loading a page.
    artifactPreview().scrollIntoView({ block: "start", inline: "nearest" });
  }
}
// categoryAttribute colours an element by a file's extension category, as
// the Explorer does; "" for none.
function categoryAttribute(category) {
  return category ? ' data-category="' + esc(category) + '"' : "";
}
// artifactTypeBadge shows an entry type in a colour per type.
function artifactTypeBadge(type, category) {
  return (
    '<span class="artifact-type artifact-type-' +
    esc(type) +
    '"' +
    categoryAttribute(category) +
    ">" +
    esc(type) +
    "</span>"
  );
}
// artifactEditorButton opens the artifact in the editor, on a live page.
function artifactEditorButton(index, child) {
  return window.editorAvailable()
    ? ' <button type="button" class="artifact-editor editor-action" data-editor-text="Open" data-editor-title="' +
        esc("Open " + artifactTitle(index, child)) +
        '" title="' +
        esc(
          "Open " + artifactTitle(index, child) + " in " + window.editorName(),
        ) +
        '" ' +
        actionAttributes("openArtifactInEditor", index, child) +
        ">Open in " +
        esc(window.editorName()) +
        "</button>"
    : "";
}
// openArtifactInEditor asks the server where the artifact is, under the rules
// of its previews, and opens that.
async function openArtifactInEditor(index, child) {
  const title = artifactTitle(index, child);
  try {
    const target = await fetchArtifactJSON("/api/editor-target", index, child);
    window.openInEditor({
      path: target.path,
      folder: target.kind === "directory",
    });
  } catch (error) {
    window.showEditorNote(
      "Cannot open " +
        title +
        " in " +
        window.editorName() +
        ": " +
        error.message,
    );
  }
}
// artifactActionCells are a row's Launch and Download cells: a file can be
// downloaded, and a file or a directory launched on with a button per
// command that accepts it. Other types, and rows that cannot be opened
// (type ""), get empty cells.
function artifactActionCells(index, child, type) {
  const launchable = type === "file" || type === "directory";
  return (
    '<td class="artifact-action">' +
    (launchable
      ? artifactLaunchButtons(index, child, type) +
        artifactEditorButton(index, child)
      : "") +
    '</td><td class="artifact-action">' +
    (type === "file" ? artifactDownloadLink(index, child) : "") +
    "</td>"
  );
}
// artifactHeader is a preview's title line: the name, a file's download
// link, and its launch buttons; a directory below the opened entry has Up.
function artifactHeader(index, child, type) {
  return (
    '<p class="artifact-preview-title"><strong>' +
    esc(artifactTitle(index, child)) +
    "</strong> " +
    (type === "directory" ? "" : artifactDownloadLink(index, child)) +
    (type === "directory" && child
      ? '<button type="button" class="artifact-up" ' +
        actionAttributes(
          "openArtifact",
          index,
          child.includes("/") ? child.slice(0, child.lastIndexOf("/")) : "",
          "directory",
        ) +
        ">Up</button>"
      : "") +
    artifactLaunchButtons(index, child, type) +
    artifactEditorButton(index, child) +
    "</p>"
  );
}
async function renderArtifactPreview(index, child, type) {
  const extension = artifactExtension(index, child);
  const header = artifactHeader(index, child, type);
  const preview = artifactPreview();
  preview.innerHTML = header + '<p class="meta">Loading...</p>';
  preview.dataset.index = String(index);
  preview.dataset.child = child;
  if (type === "directory") return loadArtifactDirectory(index, child, 0);
  if (artifactImageTypes.includes(extension)) {
    setArtifactPreview(
      header +
        '<img class="artifact-image" alt="' +
        esc(artifactTitle(index, child)) +
        '" src="' +
        esc(artifactURL("/api/artifact-file", index, child)) +
        '">',
    );
    return;
  }
  if (extension === "pdf") {
    setArtifactPreview(
      header +
        pdfPreviewMarkup(
          artifactURL("/api/artifact-file", index, child),
          artifactTitle(index, child),
          "",
        ),
    );
    return;
  }
  if (
    artifactAudioTypes.includes(extension) ||
    artifactVideoTypes.includes(extension)
  ) {
    const tag = artifactAudioTypes.includes(extension) ? "audio" : "video";
    setArtifactPreview(
      header +
        "<" +
        tag +
        ' class="artifact-media" controls preload="metadata" src="' +
        esc(artifactURL("/api/artifact-file", index, child)) +
        '"></' +
        tag +
        ">",
    );
    return;
  }
  if (extension === "npy" || extension === "npz") {
    return loadArtifactArrays(index, child, header);
  }
  if (extension === "csv" || extension === "tsv") {
    return loadArtifactTable(index, child, extension === "tsv" ? "\t" : ",");
  }
  if (artifactTailTypes.includes(extension)) {
    return loadArtifactText(index, child, "end");
  }
  if (artifactTextTypes.includes(extension)) {
    return loadArtifactText(index, child, "start");
  }
  const response = await fetch(
    artifactPath("/api/artifact-file", index, child),
    {
      method: "HEAD",
    },
  );
  // Many text files have no extension, or one not listed; Open as text
  // reads it as one, and a binary file is refused. A static export holds
  // no text for such files.
  const openAsText =
    typeof staticArtifactFileURL === "function"
      ? ""
      : '<button type="button" class="artifact-open-text" ' +
        actionAttributes("loadArtifactText", index, child, "start") +
        ">Open as text</button>";
  setArtifactPreview(
    header +
      (response.ok
        ? '<p class="meta">No preview for this file type. ' +
          esc(
            formatBytes(Number(response.headers.get("Content-Length") || 0)),
          ) +
          ", modified " +
          esc(response.headers.get("Last-Modified") || "-") +
          ".</p>" +
          openAsText
        : '<p class="meta">' +
          esc(
            "Failed to open: " +
              (response.statusText || "HTTP " + response.status),
          ) +
          "</p>"),
  );
}
async function fetchArtifactJSON(path, index, child, extra) {
  const response = await fetch(artifactPath(path, index, child, extra));
  const body = await response.text();
  if (!response.ok) throw new Error(body.trim() || "HTTP " + response.status);
  return JSON.parse(body);
}
function artifactFailure(index, child, error) {
  artifactPreview().innerHTML =
    '<p class="artifact-preview-title"><strong>' +
    esc(artifactTitle(index, child)) +
    '</strong></p><p class="meta">' +
    esc("Failed to open: " + error.message) +
    "</p>";
}
// loadArtifactText shows a text file a page at a time: from the end with
// earlier pages on demand, or from the start with later pages on demand.
async function loadArtifactText(index, child, from) {
  const state = {
    index,
    child,
    from,
    text: "",
    start: 0,
    end: 0,
    size: 0,
    showSource: false,
  };
  selectedArtifacts.text = state;
  await moreArtifactText();
}

function artifactTextMarkup(state) {
  const extension = artifactExtension(state.index, state.child);
  const language = scriptLanguage(artifactTitle(state.index, state.child));
  const markdown = extension === "md" || extension === "markdown";
  const canRenderMarkdown = state.end <= markdownPreviewByteLimit;
  const more =
    state.from === "end"
      ? state.start > 0
        ? '<button type="button" data-action="moreArtifactText">Load earlier</button>'
        : ""
      : state.end < state.size
        ? '<button type="button" data-action="moreArtifactText">Load more</button>'
        : "";

  if (markdown && canRenderMarkdown) {
    const toggle =
      '<button type="button" data-action="toggleArtifactMarkdown">' +
      (state.showSource ? "Render Markdown" : "Show source") +
      "</button>";
    const content = state.showSource
      ? '<pre class="log artifact-text">' + esc(state.text) + "</pre>"
      : '<div class="artifact-markdown markdown-view">' +
        renderMarkdown(state.text) +
        "</div>";
    return toggle + more + content;
  }

  const content = language
    ? '<pre class="log artifact-text"><code class="tv-highlighted">' +
      highlightScriptCode(state.text, language) +
      "</code></pre>"
    : '<pre class="log artifact-text">' + esc(state.text) + "</pre>";
  const note = markdown
    ? '<p class="meta">Markdown preview limit is 2 MiB; showing source.</p>'
    : language && state.end > highlightPreviewByteLimit
      ? '<p class="meta">Syntax highlighting limit is 2 MiB; showing source.</p>'
      : "";
  return note + more + content;
}

function toggleArtifactMarkdown() {
  const state = selectedArtifacts.text;
  if (!state) return;
  state.showSource = !state.showSource;
  setArtifactPreview(
    artifactHeader(state.index, state.child, "file") +
      artifactTextMarkup(state),
  );
}

async function moreArtifactText() {
  const state = selectedArtifacts.text;
  const offset =
    state.text === ""
      ? ""
      : String(state.from === "end" ? state.start : state.end);
  try {
    const page = await fetchArtifactJSON(
      "/api/artifact-text",
      state.index,
      state.child,
      { from: state.from, offset },
    );
    if (state.text === "") {
      state.start = page.start;
      state.end = page.end;
      state.text = page.text;
    } else if (state.from === "end") {
      state.start = page.start;
      state.text = page.text + state.text;
    } else {
      state.end = page.end;
      state.text += page.text;
    }
    state.size = page.size;
  } catch (error) {
    return artifactFailure(state.index, state.child, error);
  }
  setArtifactPreview(
    artifactHeader(state.index, state.child, "file") +
      artifactTextMarkup(state),
  );
}
// loadArtifactTable shows a CSV or TSV file as a table of the rows loaded so
// far, loading more on demand.
async function loadArtifactTable(index, child, delimiter) {
  selectedArtifacts.text = {
    index,
    child,
    from: "start",
    text: "",
    start: 0,
    end: 0,
    size: 0,
    delimiter,
  };
  await moreArtifactTable();
}
async function moreArtifactTable() {
  const state = selectedArtifacts.text;
  try {
    const page = await fetchArtifactJSON(
      "/api/artifact-text",
      state.index,
      state.child,
      { from: "start", offset: state.text === "" ? "" : String(state.end) },
    );
    state.text += page.text;
    state.end = page.end;
    state.size = page.size;
  } catch (error) {
    return artifactFailure(state.index, state.child, error);
  }
  const rows = parseDelimited(state.text, state.delimiter);
  const [head, ...body] = rows;
  const cells = (row, tag) =>
    row.map((cell) => "<" + tag + ">" + esc(cell) + "</" + tag + ">").join("");
  setArtifactPreview(
    artifactHeader(state.index, state.child, "file") +
      '<div class="artifact-table-scroll"><table class="runs"><thead><tr>' +
      cells(head || [], "th") +
      "</tr></thead><tbody>" +
      body.map((row) => "<tr>" + cells(row, "td") + "</tr>").join("") +
      "</tbody></table></div>" +
      (state.end < state.size
        ? '<button type="button" data-action="moreArtifactTable">Load more rows</button>'
        : ""),
  );
}
// loadArtifactDirectory lists a page of a directory's immediate children;
// each opens under the same rules, and later pages load on demand.
async function loadArtifactDirectory(index, child, offset) {
  let page;
  try {
    page = await fetchArtifactJSON("/api/artifact-directory", index, child, {
      offset: String(offset),
    });
  } catch (error) {
    return artifactFailure(index, child, error);
  }
  const rows = page.entries
    .map((entry) => {
      const path = child ? child + "/" + entry.name : entry.name;
      const type = entry.type === "symlink" ? "file" : entry.type;
      const category =
        type === "directory" ? "dir" : window.fileCategory(entry.name);
      const open =
        entry.type === "other"
          ? esc(entry.name)
          : '<button type="button" class="artifact-open" ' +
            actionAttributes("openArtifact", index, path, type) +
            ">" +
            esc(entry.name) +
            "</button>";
      return (
        '<tr class="artifact-row artifact-type-' +
        esc(entry.type) +
        '"' +
        categoryAttribute(category) +
        "><td>" +
        artifactTypeBadge(entry.type, category) +
        "</td><td>" +
        open +
        "</td><td>" +
        esc(entry.type === "file" ? formatBytes(entry.size || 0) : "") +
        "</td><td>" +
        esc(entry.modified || "") +
        "</td>" +
        artifactActionCells(index, path, entry.type === "other" ? "" : type) +
        "</tr>"
      );
    })
    .join("");
  const end = page.offset + page.entries.length;
  setArtifactPreview(
    artifactHeader(index, child, "directory") +
      '<p class="meta">' +
      esc(
        (page.total
          ? page.offset + 1 + "–" + end + " of " + page.total
          : "Empty") +
          (page.truncated
            ? "; only the first " + page.total + " entries are listed"
            : ""),
      ) +
      "</p>" +
      '<table class="runs"><thead><tr><th>Type</th><th>Name</th><th>Size</th><th>Modified</th><th>Launch</th><th>Download</th></tr></thead><tbody>' +
      rows +
      "</tbody></table>" +
      (end < page.total
        ? '<button type="button" ' +
          actionAttributes("loadArtifactDirectory", index, child, end) +
          ">More</button>"
        : ""),
  );
}
// loadArtifactArrays describes a .npy file, or each array of a .npz file:
// dtype, shape, and its first values, which the server reads from the
// file's headers without numpy.
async function loadArtifactArrays(index, child, header) {
  let result;
  try {
    result = await fetchArtifactJSON("/api/artifact-array", index, child);
  } catch (error) {
    return artifactFailure(index, child, error);
  }
  const arrays = result.arrays
    .map(
      (array) =>
        '<div class="artifact-array"><p>' +
        (array.name ? "<strong>" + esc(array.name) + "</strong> " : "") +
        esc(
          (array.dtype || "?") +
            " shape (" +
            (array.shape || []).join(", ") +
            (array.shape && array.shape.length === 1 ? "," : "") +
            ")" +
            (array.fortran_order ? " Fortran order" : "") +
            (array.dtype ? ", " + array.size + " values" : ""),
        ) +
        "</p>" +
        (array.values && array.values.length
          ? '<pre class="log artifact-values">[' +
            esc(array.values.join(", ")) +
            (array.values.length < array.size ? ", …" : "") +
            "]</pre>"
          : "") +
        (array.note ? '<p class="meta">' + esc(array.note) + "</p>" : "") +
        "</div>",
    )
    .join("");
  setArtifactPreview(
    header +
      (arrays || '<p class="meta">No arrays.</p>') +
      (result.truncated
        ? '<p class="meta">Only the first arrays are listed.</p>'
        : ""),
  );
}
