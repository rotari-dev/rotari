const historySearchFieldOptions = {
  project: [
    { target: "project", value: "project_name", label: "Project · Name" },
  ],
  run: [
    { target: "project", value: "project_name", label: "Project · Name" },
    { target: "run", value: "run_id", label: "Run · ID" },
    { target: "run", value: "run_name", label: "Run · Name" },
    { target: "run", value: "status", label: "Run · Status" },
    { target: "run", value: "exit_code", label: "Run · Exit code" },
    { target: "run", value: "host", label: "Run · Host" },
    {
      target: "run",
      value: "working_directory",
      label: "Run · Working directory",
    },
    { target: "run", value: "started_by", label: "Run · Started by" },
    { target: "run", value: "commit", label: "Run · Commit" },
    { target: "run", value: "note", label: "Run · Note" },
  ],
  job: [
    { target: "project", value: "project_name", label: "Project · Name" },
    { target: "run", value: "run_id", label: "Run · ID" },
    { target: "run", value: "run_name", label: "Run · Name" },
    { target: "run", value: "status", label: "Run · Status" },
    { target: "run", value: "exit_code", label: "Run · Exit code" },
    { target: "run", value: "host", label: "Run · Host" },
    {
      target: "run",
      value: "working_directory",
      label: "Run · Working directory",
    },
    { target: "run", value: "started_by", label: "Run · Started by" },
    { target: "run", value: "commit", label: "Run · Commit" },
    { target: "run", value: "note", label: "Run · Note" },
    { target: "job", value: "command", label: "Job · Command" },
    { target: "job", value: "status", label: "Job · Status" },
    { target: "job", value: "host", label: "Job · Host" },
    {
      target: "job",
      value: "working_directory",
      label: "Job · Working directory",
    },
    { target: "job", value: "tag", label: "Job · Tag" },
    { target: "job", value: "label", label: "Job · Label" },
    { target: "job", value: "failure_kind", label: "Job · Failure kind" },
    { target: "job", value: "diagnosis", label: "Job · Diagnosis" },
    { target: "job", value: "job_id", label: "Job · ID" },
    { target: "job", value: "job_name", label: "Job · Name" },
    { target: "job", value: "stage", label: "Job · Stage" },
    { target: "job", value: "matrix", label: "Job · Matrix" },
    { target: "job", value: "executor", label: "Job · Executor" },
    { target: "job", value: "attempt_id", label: "Job · Attempt ID" },
    { target: "job", value: "exit_code", label: "Job · Exit code" },
    { target: "job", value: "note", label: "Job · Note" },
    { target: "job", value: "log", label: "Job · Log" },
  ],
};
// Basedir IDs are base64url, so this value cannot name a basedir.
const historySearchAllBasedirs = "*";
let historySearchLastRequest = null;
let historySearchOffset = 0;
// Stops the search that a newer one replaces; one in logs can take long.
let historySearchAbort = null;
let historySearchFocusedJobURL = "";
let historySearchDiagnosisOptions = [];
let historySearchInitialScopesPromise = null;

const historySearchStatusOptions = {
  run: ["running", "finished", "failed", "cancelled", "unreadable"],
  job: [
    "running (recorded)",
    "waiting (recorded)",
    "pending",
    "suspended (recorded)",
    "unknown",
    "success",
    "success (accepted)",
    "success (accepted) (carried)",
    "success (carried)",
    "failed",
    "failed (carried)",
    "cancelled",
    "cancelled (carried)",
    "blocked",
    "blocked (carried)",
  ],
};

// The failure kinds of model.FailureKindValues, in its order.
const historySearchFailureKinds = [
  "timeout",
  "cancelled",
  "blocked",
  "oom",
  "signal",
  "missing_written",
  "unreadable_path",
  "unmet_requirement",
  "budget",
  "error",
];

// What to type for the attributes that do not simply match part of their text.
const historySearchWordHints = {
  tag: "KEY=VALUE, or part of a key or value",
  commit: "Start of a commit or change ID",
};

const historySearchChoiceHints = {
  status: "Choose status",
  executor: "Choose executor",
  failure_kind: "Choose failure kind",
  diagnosis: "Choose diagnosis",
};

function historySearchConditionHTML(join = "and", target = "job") {
  return `<div class="history-search-condition">
    <select class="history-search-field" aria-label="Search field" data-change-action="historySearchUpdateValueControl">${historySearchOptionsHTML(target)}</select>
    ${historySearchValueControl("job", "command")}
    <select class="history-search-join" aria-label="Combine condition" ${join === "first" ? "hidden" : ""}>
      <option value="and" ${join === "and" ? "selected" : ""}>AND</option>
      <option value="or" ${join === "or" ? "selected" : ""}>OR</option>
    </select>
    ${join !== "first" ? '<button type="button" class="history-search-remove" aria-label="Remove condition" data-action="historySearchRemoveCondition">−</button>' : ""}
  </div>`;
}

function historySearchOptionsHTML(target, selected = "") {
  return (historySearchFieldOptions[target] || [])
    .map((field) => {
      const value = `${field.target}:${field.value}`;
      return `<option value="${value}" ${value === selected ? "selected" : ""}>${field.label}</option>`;
    })
    .join("");
}

function historySearchValueControl(target, field, selectedValue = "") {
  let options = [];
  if (field === "status") options = historySearchStatusOptions[target] || [];
  if (field === "executor") options = executorNames || [];
  if (field === "failure_kind") options = historySearchFailureKinds;
  if (field === "diagnosis") options = historySearchDiagnosisOptions;
  if (!options.length && field !== "diagnosis")
    return `<input class="history-search-word" type="search" maxlength="256" placeholder="${historySearchWordHints[field] || "Search word"}" aria-label="Search word" value="${esc(selectedValue)}" required />`;
  const placeholder = historySearchChoiceHints[field];
  const optionHTML = historySearchSelectOptions(
    options,
    placeholder,
    selectedValue,
  );
  const disabled =
    field === "diagnosis" && options.length === 0 ? "disabled" : "";
  return `<select class="history-search-word" aria-label="Search value" ${disabled} required>${optionHTML}</select>`;
}

function historySearchSelectOptions(options, placeholder, selectedValue = "") {
  return [""]
    .concat(options)
    .map((value) => {
      const label = value || placeholder;
      return `<option value="${esc(value)}" ${value === selectedValue ? "selected" : ""}>${esc(label)}</option>`;
    })
    .join("");
}

async function historySearchUpdateValueControl(select, resetDiagnosis = true) {
  const condition = select.closest(".history-search-condition");
  const current = condition.querySelector(".history-search-word");
  const [target, field] = select.value.split(":", 2);
  const control = historySearchValueControl(target, field);
  current.outerHTML = control;
  if (field === "diagnosis") {
    const diagnosisSelect = condition.querySelector(".history-search-word");
    await historySearchLoadDiagnosisOptions(diagnosisSelect, resetDiagnosis);
  }
}

function historySearchUpdateTarget(select) {
  const conditions = document.getElementById("history-search-conditions");
  [...conditions.querySelectorAll(".history-search-condition")].forEach(
    (condition) => {
      const field = condition.querySelector(".history-search-field");
      const selected = field.value;
      field.innerHTML = historySearchOptionsHTML(select.value, selected);
      if (field.value !== selected && field.options.length)
        field.selectedIndex = 0;
      void historySearchUpdateValueControl(field);
    },
  );
}

function historySearchAddCondition() {
  const conditions = document.getElementById("history-search-conditions");
  if (!conditions || conditions.children.length >= 20) return;
  const target = document.getElementById("history-search-target").value;
  conditions.insertAdjacentHTML(
    "beforeend",
    historySearchConditionHTML("and", target),
  );
  historySearchUpdateConditionControls(conditions);
}

function historySearchRemoveCondition(button) {
  const conditions = document.getElementById("history-search-conditions");
  button.closest(".history-search-condition").remove();
  historySearchUpdateConditionControls(conditions);
}

function historySearchUpdateConditionControls(conditions) {
  [...conditions.children].forEach((condition) => {
    const remove = condition.querySelector(".history-search-remove");
    if (remove) remove.hidden = false;
  });
}

function historySearchToggleCustomRange(select) {
  const custom = document.getElementById("history-search-custom-range");
  if (custom) custom.hidden = select.value !== "custom";
}

function historySearchScopeHTML() {
  const currentBasedirID =
    mountedBasedirID ||
    registeredBasedirs.find((entry) => entry.current)?.id ||
    registeredBasedirs[0]?.id ||
    "";
  const basedirOptions = registeredBasedirs
    .map(
      (entry) =>
        `<option title="${esc(entry.path)}" ${idIconData(basedirIconKey(entry))} value="${esc(entry.id)}" ${entry.id === currentBasedirID ? "selected" : ""}>${esc(basedirLabelText(entry))}</option>`,
    )
    .join("");
  const basedirSelect = `<select class="history-search-scope-basedir" aria-label="Basedir" data-change-action="historySearchBasedirChanged">
      <option value="">Choose basedir</option>
      <option value="${historySearchAllBasedirs}">All basedirs</option>${basedirOptions}
    </select>`;
  const projectSelect = `<select class="history-search-scope-project" aria-label="Project" data-change-action="historySearchProjectChanged" disabled>
      <option value="">All projects</option>
    </select>`;
  const runSelect = `<select class="history-search-scope-run" aria-label="Run" disabled>
      <option value="">All runs</option>
    </select>`;
  return `<div class="history-search-scope-row">
    ${idIconSelectHTML("basedir", basedirSelect)}
    ${idIconSelectHTML("project", projectSelect)}
    ${idIconSelectHTML("run", runSelect)}
    <button type="button" class="history-search-scope-remove" aria-label="Remove search range" data-action="historySearchRemoveScope">−</button>
  </div>`;
}

function historySearchInitialScopeHTML() {
  return historySearchScopeHTML().replace(
    '<button type="button" class="history-search-scope-remove" aria-label="Remove search range" data-action="historySearchRemoveScope">−</button>',
    "",
  );
}

function historySearchPageHTML() {
  return `<div class="history-search-page">
    <form id="history-search-form" class="history-search-form">
      <fieldset class="history-search-scope">
        <legend>Search range</legend>
        <p class="history-search-scope-help">Choose a basedir or all basedirs; a single basedir can be narrowed to a project and run. Added ranges are searched together.</p>
        <div id="history-search-scopes">${historySearchInitialScopeHTML()}</div>
        <button type="button" class="history-search-add-scope" data-action="historySearchAddScope">＋ Add search range</button>
      </fieldset>
      <fieldset class="history-search-query">
        <legend>Conditions</legend>
        <div class="history-search-controls-row">
          <label class="history-search-result-target">Search for
            <select id="history-search-target" data-change-action="historySearchUpdateTarget">
              <option value="project">Projects</option>
              <option value="run">Runs</option>
              <option value="job" selected>Jobs</option>
            </select>
          </label>
          <div class="history-search-match-options">
            <label><input id="history-search-ignore-case" type="checkbox" checked /> Ignore case</label>
            <label><input id="history-search-fuzzy" type="checkbox" /> Fuzzy search</label>
          </div>
        </div>
        <div id="history-search-conditions">${historySearchConditionHTML("first", "job")}</div>
        <button type="button" class="history-search-add" data-action="historySearchAddCondition">＋ Add condition</button>
      </fieldset>
      <div class="history-search-time-row">
        <label>Time range
          <select id="history-search-time-range" data-change-action="historySearchToggleCustomRange">
            <option value="24h" selected>Last 24 hours</option>
            <option value="7d">Last 7 days</option>
            <option value="30d">Last 30 days</option>
            <option value="all">All history</option>
            <option value="custom">Custom range</option>
          </select>
        </label>
        <div id="history-search-custom-range" class="history-search-custom-range" hidden>
          <label>From <input id="history-search-from" type="datetime-local" /></label>
          <label>To <input id="history-search-to" type="datetime-local" /></label>
        </div>
        <button class="primary" type="submit">Search</button>
      </div>
    </form>
    <div id="history-search-message" class="history-search-message" role="status"></div>
    <div id="history-search-results"></div>
    <div id="history-search-pagination" class="history-search-pagination" hidden>
      <button type="button" data-action="historySearchPage" data-args="[-1]">Previous</button>
      <span id="history-search-page-label"></span>
      <button type="button" data-action="historySearchPage" data-args="[1]">Next</button>
    </div>
  </div>`;
}

// staticWithoutSearch says whether History search cannot search: a static
// export, unless it is a demo with recorded example searches
// (staticDemoSearches in web_static_bootstrap.js). The sidebar of
// web_app_core.js asks it too.
function staticWithoutSearch() {
  return (
    typeof rewriteStaticLinks === "function" &&
    !(
      typeof staticDemoSearches === "function" &&
      staticDemoSearches().length > 0
    )
  );
}

// historySearchExamplesHTML offers a demo's recorded example searches, which
// fill the form and search through it; nothing elsewhere.
function historySearchExamplesHTML() {
  if (typeof staticDemoSearches !== "function") return "";
  const examples = staticDemoSearches();
  if (!examples.length) return "";
  return `<div class="history-search-examples">
    <p class="history-search-examples-help">This demo recorded these searches; any other search needs the rotari web server.</p>
    <div class="history-search-examples-buttons">${examples
      .map(
        (example, index) =>
          `<button type="button" ${actionAttributes("historySearchExample", index)}>${esc(example.label)}</button>`,
      )
      .join("")}</div>
  </div>`;
}

// historySearchExample fills the form with a demo's example search and
// searches, as a visitor who chose the same would.
async function historySearchExample(index) {
  const example = staticDemoSearches()[index];
  try {
    await historySearchFillForm(example.request);
  } catch (error) {
    document.getElementById("history-search-message").textContent =
      `This example cannot be shown: ${error.message}`;
    return;
  }
  await historySearchSubmit();
}

// historySearchFillForm puts a request, as historySearchRequestFromForm
// builds it, into the form with all history as its time range, and fails
// when the form has no choice the request names.
async function historySearchFillForm(request) {
  const choose = (select, value) => {
    select.value = value;
    if (select.value !== value)
      throw new Error(
        `${select.getAttribute("aria-label") || select.id} has no choice ${value}`,
      );
  };
  if (request.scopes.length !== 1)
    throw new Error("an example searches one range");
  const [scope] = request.scopes;
  // The first range's projects load when the page opens; wait for them so
  // they do not replace the example's.
  await historySearchInitializeScopes();
  const scopes = document.getElementById("history-search-scopes");
  [...scopes.children].slice(1).forEach((row) => row.remove());
  const row = scopes.firstElementChild;
  const basedir = row.querySelector(".history-search-scope-basedir");
  choose(
    basedir,
    scope.all_basedirs ? historySearchAllBasedirs : scope.basedir_id,
  );
  await historySearchBasedirChanged(basedir);
  const project = row.querySelector(".history-search-scope-project");
  choose(project, scope.project_name || "");
  await historySearchProjectChanged(project);
  choose(row.querySelector(".history-search-scope-run"), scope.run_id || "");
  syncIdIconSelects(row);
  choose(document.getElementById("history-search-target"), request.target);
  document.getElementById("history-search-ignore-case").checked =
    !request.case_sensitive;
  document.getElementById("history-search-fuzzy").checked = request.fuzzy;
  const conditions = document.getElementById("history-search-conditions");
  conditions.innerHTML = request.filters
    .map((_, index) =>
      historySearchConditionHTML(index === 0 ? "first" : "and", request.target),
    )
    .join("");
  const rows = [...conditions.children];
  for (const [index, filter] of request.filters.entries()) {
    const field = rows[index].querySelector(".history-search-field");
    choose(field, `${filter.target}:${filter.field}`);
    await historySearchUpdateValueControl(field);
    const word = rows[index].querySelector(".history-search-word");
    if (word.tagName === "SELECT") choose(word, filter.word);
    else word.value = filter.word;
    if (index > 0)
      choose(rows[index].querySelector(".history-search-join"), filter.join);
  }
  const range = document.getElementById("history-search-time-range");
  choose(range, "all");
  historySearchToggleCustomRange(range);
}

function renderHistorySearchPage() {
  const app = document.getElementById("app");
  setCrumbs([["History search"]], "");
  document.getElementById("page-title").textContent = "History search";
  document.getElementById("summary").textContent =
    "Search project, run, and job history in the ranges you choose.";
  if (staticWithoutSearch()) {
    app.innerHTML =
      '<div class="empty">History search runs on the rotari web server, so this static export cannot search. Run <code>rotari web</code> to search this state directory.</div>';
    return;
  }
  if (document.getElementById("history-search-form")) return;
  app.innerHTML = historySearchExamplesHTML() + historySearchPageHTML();
  syncIdIconSelects(app);
  document
    .getElementById("history-search-form")
    .addEventListener("submit", historySearchSubmit);
  void historySearchInitializeScopes();
}

function historySearchInitializeScopes() {
  if (!historySearchInitialScopesPromise) {
    const basedirs = [
      ...document.querySelectorAll(".history-search-scope-basedir"),
    ].filter((select) => select.value);
    historySearchInitialScopesPromise = Promise.all(
      basedirs.map((select) => historySearchBasedirChanged(select)),
    );
  }
  return historySearchInitialScopesPromise;
}

function historySearchAddScope() {
  const scopes = document.getElementById("history-search-scopes");
  if (!scopes) return;
  scopes.insertAdjacentHTML("beforeend", historySearchScopeHTML());
  syncIdIconSelects(scopes.lastElementChild);
  historySearchUpdateScopeControls(scopes);
}

function historySearchRemoveScope(button) {
  const scopes = document.getElementById("history-search-scopes");
  button.closest(".history-search-scope-row").remove();
  historySearchUpdateScopeControls(scopes);
}

function historySearchUpdateScopeControls(scopes) {
  [...scopes.children].forEach((scope, index) => {
    if (index > 0 && !scope.querySelector(".history-search-scope-remove"))
      scope.insertAdjacentHTML(
        "beforeend",
        '<button type="button" class="history-search-scope-remove" aria-label="Remove search range" data-action="historySearchRemoveScope">−</button>',
      );
    if (index === 0)
      scope.querySelector(".history-search-scope-remove")?.remove();
  });
}

async function historySearchBasedirChanged(select) {
  const row = select.closest(".history-search-scope-row");
  const project = row.querySelector(".history-search-scope-project");
  const run = row.querySelector(".history-search-scope-run");
  project.innerHTML = '<option value="">All projects</option>';
  run.innerHTML = '<option value="">All runs</option>';
  syncIdIconSelects(row);
  const allBasedirs = select.value === historySearchAllBasedirs;
  project.disabled = !select.value || allBasedirs;
  run.disabled = true;
  if (!select.value || allBasedirs) return;
  const selectedID = select.value;
  try {
    const response = await fetch(
      basedirURL(
        selectedID,
        "/api/history-search-options?basedir_id=" +
          encodeURIComponent(selectedID),
      ),
    );
    if (!response.ok || select.value !== selectedID) return;
    const options = await response.json();
    project.insertAdjacentHTML(
      "beforeend",
      (options.projects || [])
        .map(
          (name) =>
            `<option${idIconData(basedirIconKeyByID(selectedID), name)} value="${esc(name)}">${esc(name)}</option>`,
        )
        .join(""),
    );
  } catch (error) {
    // Keep the project selector empty if the selected basedir is unavailable.
  }
}

async function historySearchProjectChanged(select) {
  const row = select.closest(".history-search-scope-row");
  const basedir = row.querySelector(".history-search-scope-basedir");
  const run = row.querySelector(".history-search-scope-run");
  run.innerHTML = '<option value="">All runs</option>';
  syncIdIconSelect(run);
  run.disabled = !select.value;
  if (!select.value) return;
  const selectedProject = select.value;
  const selectedID = basedir.value;
  const query = new URLSearchParams({
    basedir_id: selectedID,
    project_name: selectedProject,
  });
  try {
    const response = await fetch(
      basedirURL(selectedID, "/api/history-search-options?" + query),
    );
    if (
      !response.ok ||
      basedir.value !== selectedID ||
      select.value !== selectedProject
    )
      return;
    const options = await response.json();
    run.insertAdjacentHTML(
      "beforeend",
      (options.runs || [])
        .map((item) => {
          const label = item.name
            ? `${item.name} · ${item.id}`
            : `${item.id}${item.status ? ` · ${item.status}` : ""}`;
          return `<option${idIconData(basedirIconKeyByID(selectedID), selectedProject, item.id)} value="${esc(item.id)}">${esc(label)}</option>`;
        })
        .join(""),
    );
  } catch (error) {
    // Keep the run selector empty if the selected project is unavailable.
  }
}

function historySearchSelectedScopes() {
  return [...document.querySelectorAll(".history-search-scope-row")]
    .map((row) => ({
      basedir_id: row.querySelector(".history-search-scope-basedir").value,
      project_name: row.querySelector(".history-search-scope-project").value,
      run_id: row.querySelector(".history-search-scope-run").value,
    }))
    .filter((scope) => scope.basedir_id)
    .map((scope) =>
      scope.basedir_id === historySearchAllBasedirs
        ? { all_basedirs: true }
        : historySearchBasedirScope(scope),
    );
}

function historySearchBasedirScope(scope) {
  return {
    basedir_id: scope.basedir_id,
    ...(scope.project_name ? { project_name: scope.project_name } : {}),
    ...(scope.run_id ? { run_id: scope.run_id } : {}),
  };
}

// Results of a search over one basedir need not repeat it; rows of several
// basedirs can otherwise look identical, because project names recur.
function historySearchSpansBasedirs(scopes) {
  return (
    scopes.some((scope) => scope.all_basedirs) ||
    new Set(scopes.map((scope) => scope.basedir_id)).size > 1
  );
}

function historySearchBasedirLabel(id, path) {
  const entry = registeredBasedirs.find((item) => item.id === id);
  return entry ? basedirLabelText(entry) : path;
}

function historySearchResultMessage(data) {
  const count = `${data.total} result${data.total === 1 ? "" : "s"}`;
  const unsearched = (data.unsearched || []).map(
    (item) =>
      `${historySearchBasedirLabel(item.basedir_id, item.basedir_path)} (${item.error})`,
  );
  const unread = data.unread || [];
  const runs = unread
    .slice(0, 3)
    .map((item) => `${item.project_name} / ${item.run_id} (${item.error})`);
  if (unread.length > runs.length)
    runs.push(`and ${unread.length - runs.length} more`);
  return [
    count,
    ...(unsearched.length ? [`Not searched: ${unsearched.join("; ")}`] : []),
    ...(runs.length
      ? [`Could not be read, so may also match: ${runs.join("; ")}`]
      : []),
  ].join(". ");
}

async function historySearchLoadDiagnosisOptions(
  select,
  resetSelection = true,
) {
  const selectedValue = resetSelection ? "" : select.value;
  if (historySearchDiagnosisOptions.length) {
    select.innerHTML = historySearchSelectOptions(
      historySearchDiagnosisOptions,
      "Choose diagnosis",
      selectedValue,
    );
    select.disabled = false;
    return;
  }
  select.disabled = true;
  try {
    const response = await fetch("/api/history-search-diagnoses");
    if (!response.ok || !select.isConnected) return;
    const options = await response.json();
    historySearchDiagnosisOptions = options.diagnoses || [];
    select.innerHTML = historySearchSelectOptions(
      historySearchDiagnosisOptions,
      "Choose diagnosis",
      selectedValue,
    );
    select.disabled = historySearchDiagnosisOptions.length === 0;
  } catch (error) {
    // Keep the diagnosis selector empty if reading saved diagnoses failed.
    select.disabled = true;
  }
}

function historySearchRequestFromForm() {
  const scopes = historySearchSelectedScopes();
  const filters = [
    ...document.querySelectorAll(".history-search-condition"),
  ].map((condition, index) => {
    const [target, field] = condition
      .querySelector(".history-search-field")
      .value.split(":", 2);
    return {
      target,
      field,
      word: condition.querySelector(".history-search-word").value.trim(),
      ...(index > 0
        ? { join: condition.querySelector(".history-search-join").value }
        : {}),
    };
  });
  const request = {
    scopes,
    target: document.getElementById("history-search-target").value,
    case_sensitive: !document.getElementById("history-search-ignore-case")
      .checked,
    fuzzy: document.getElementById("history-search-fuzzy").checked,
    filters,
    limit: 50,
    offset: 0,
  };
  const range = document.getElementById("history-search-time-range").value;
  if (range !== "all" && range !== "custom") {
    const duration = {
      "24h": 24 * 60 * 60 * 1000,
      "7d": 7 * 86400000,
      "30d": 30 * 86400000,
    }[range];
    request.from = new Date(Date.now() - duration).toISOString();
    request.to = new Date().toISOString();
  } else if (range === "custom") {
    const from = document.getElementById("history-search-from").value;
    const to = document.getElementById("history-search-to").value;
    if (from) request.from = new Date(from).toISOString();
    if (to) {
      const end = new Date(to);
      end.setSeconds(59, 999);
      request.to = end.toISOString();
    }
  }
  return request;
}

async function historySearchSubmit(event) {
  event?.preventDefault();
  historySearchLastRequest = historySearchRequestFromForm();
  historySearchOffset = 0;
  await historySearchExecute();
}

async function historySearchPage(direction) {
  if (!historySearchLastRequest) return;
  historySearchOffset = Math.max(0, historySearchOffset + direction * 50);
  await historySearchExecute();
}

async function historySearchExecute() {
  const message = document.getElementById("history-search-message");
  const results = document.getElementById("history-search-results");
  const pagination = document.getElementById("history-search-pagination");
  historySearchAbort?.abort();
  const abort = new AbortController();
  historySearchAbort = abort;
  message.textContent = "Searching…";
  pagination.hidden = true;
  results.replaceChildren();
  if (!historySearchLastRequest.scopes.length) {
    message.textContent = "Choose at least one search range.";
    return;
  }
  const request = {
    ...historySearchLastRequest,
    offset: historySearchOffset,
  };
  try {
    const response = await fetch("/api/history-search", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(request),
      signal: abort.signal,
    });
    if (!response.ok) {
      message.textContent = await response.text();
      return;
    }
    const data = await response.json();
    message.textContent = historySearchResultMessage(data);
    historySearchRenderResults(data.rows || []);
    pagination.hidden = data.total <= data.limit;
    document.getElementById("history-search-page-label").textContent =
      `${data.offset + 1}–${Math.min(data.offset + data.limit, data.total)} of ${data.total}`;
    pagination.querySelector("button").disabled = data.offset === 0;
    pagination.querySelectorAll("button")[1].disabled =
      data.offset + data.limit >= data.total;
  } catch (error) {
    if (abort.signal.aborted) return;
    // Report transport and response errors inline so the user can retry.
    message.textContent =
      "History search failed. Check the Web server connection and try again.";
  }
}

function historySearchRenderResults(rows) {
  const container = document.getElementById("history-search-results");
  if (!rows.length) {
    container.innerHTML =
      '<p class="history-search-empty">No matching history found.</p>';
    return;
  }
  const spansBasedirs = historySearchSpansBasedirs(
    historySearchLastRequest?.scopes || [],
  );
  const body = rows
    .map((row) => {
      const runPath =
        "/project/" +
        encodeURIComponent(row.project_name) +
        "/run/" +
        encodeURIComponent(row.run_id);
      const targetURL =
        row.target === "project"
          ? basedirURL(
              row.basedir_id,
              "/project/" + encodeURIComponent(row.project_name),
            )
          : basedirURL(
              row.basedir_id,
              row.target === "job"
                ? runPath + "?job_id=" + encodeURIComponent(row.job_id)
                : runPath,
            );
      let title;
      let details;
      let command = "";
      let icon = "";
      // One span per icon and name, so the spaces between them stay
      // ordinary text rather than ends of flex items.
      const named = (iconHTML, text) =>
        "<span>" + iconHTML + esc(text) + "</span>";
      const basedirKey = row.basedir_path || row.basedir_id;
      const basedirIcon = idIconHTML("basedir", basedirKey);
      const projectIcon = idIconHTML("project", basedirKey, row.project_name);
      const runIcon = idIconHTML(
        "run",
        basedirKey,
        row.project_name,
        row.run_id,
      );
      const project = named(projectIcon, row.project_name);
      if (row.target === "project") {
        title = row.project_name;
        details = named(basedirIcon, row.basedir_path);
        icon = projectIcon;
      } else if (row.target === "run") {
        title = row.run_name || row.run_id;
        details = project;
        icon = runIcon;
      } else {
        title = row.job_name || row.job_id;
        details = `${project} / ${named(runIcon, row.run_name || row.run_id)} · ${esc(row.job_id)}`;
        command = row.command || "";
      }
      if (spansBasedirs && row.target !== "project")
        details = `${named(basedirIcon, historySearchBasedirLabel(row.basedir_id, row.basedir_path))} · ${details}`;
      const status = row.job_status || row.run_status || "";
      const timestamp = row.timestamp ? formatDateTime(row.timestamp) : "";
      return `<tr>
        <td><span class="history-search-kind">${esc(row.target)}</span></td>
        <td><a href="${esc(targetURL)}">${icon}${esc(title)}</a><div class="history-search-detail">${details}</div>${command ? `<div class="history-search-command" title="${esc(command)}">${esc(command)}</div>` : ""}</td>
        <td>${status ? statusPill(status) : ""}</td>
        <td class="history-search-time">${esc(timestamp)}</td>
      </tr>`;
    })
    .join("");
  container.innerHTML = `<div class="table-scroll"><table class="history-search-table">
    <thead><tr><th>Type</th><th>Match</th><th>Status</th><th>Time</th></tr></thead>
    <tbody>${body}</tbody>
  </table></div>`;
}

function focusHistorySearchJob() {
  const parts = pageParts();
  if (parts[0] !== "project" || parts[2] !== "run") return;
  const jobID = new URLSearchParams(location.search).get("job_id");
  if (!jobID) return;
  const focusKey = location.pathname + location.search;
  if (historySearchFocusedJobURL === focusKey) return;
  const table = [...document.querySelectorAll("#app table.runs")].find(
    (item) => !item.closest(".web-queue-commands"),
  );
  if (!table) return;
  const rows = [...table.querySelectorAll("tbody tr[data-job-id]")];
  const index = rows.findIndex((row) => row.dataset.jobId === jobID);
  if (index < 0) return;
  paginationState.job.page = Math.floor(index / paginationPageSize);
  paginateTable(table, "job");
  const row = rows[index];
  row.classList.add("history-search-job-match");
  row.scrollIntoView({ behavior: "smooth", block: "center" });
  historySearchFocusedJobURL = focusKey;
}
