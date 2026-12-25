window.__ROTARI_STATIC_STATE__ = __ROTARI_STATIC_STATE_DATA__;
window.__ROTARI_STATIC_LOGS__ = __ROTARI_STATIC_LOGS_DATA__;
window.__ROTARI_STATIC_REPORTS__ = __ROTARI_STATIC_REPORTS_DATA__;
window.__ROTARI_STATIC_CONFIG_TARGETS__ = __ROTARI_STATIC_CONFIG_TARGETS_DATA__;
window.__ROTARI_STATIC_CONFIGS__ = __ROTARI_STATIC_CONFIGS_DATA__;
window.__ROTARI_STATIC_WORD_CLOUDS__ = __ROTARI_STATIC_WORD_CLOUDS_DATA__;
window.__ROTARI_STATIC_ARTIFACTS__ = __ROTARI_STATIC_ARTIFACTS_DATA__;
window.__ROTARI_STATIC_ARTIFACT_CONTENTS__ =
  __ROTARI_STATIC_ARTIFACT_CONTENTS_DATA__;
// Every run of the exported basedir; the Activity page sorts them into days.
window.__ROTARI_STATIC_ACTIVITY__ = __ROTARI_STATIC_ACTIVITY_DATA__;
// Why launching is unavailable, worded by the server (launches.go).
window.__ROTARI_STATIC_LAUNCHERS__ = __ROTARI_STATIC_LAUNCHERS_DATA__;

window.fetch = async function (input, init) {
  const request = new URL(input, window.location.href);
  const recorded = staticRecordedResponse(request, init);
  if (recorded) return recorded;
  if (request.pathname.endsWith("/api/activity")) {
    return new Response(JSON.stringify(window.__ROTARI_STATIC_ACTIVITY__), {
      headers: { "Content-Type": "application/json" },
    });
  }
  if (request.pathname.endsWith("/api/launchers")) {
    return new Response(JSON.stringify(window.__ROTARI_STATIC_LAUNCHERS__), {
      headers: { "Content-Type": "application/json" },
    });
  }
  if (request.pathname.endsWith("/api/state")) {
    return new Response(JSON.stringify(window.__ROTARI_STATIC_STATE__), {
      headers: { "Content-Type": "application/json" },
    });
  }
  if (request.pathname.endsWith("/api/config-targets")) {
    const project = request.searchParams.get("project_name") || "";
    const targets = window.__ROTARI_STATIC_CONFIG_TARGETS__[project];
    if (!targets) {
      return new Response("invalid project_name " + JSON.stringify(project), {
        status: 400,
      });
    }
    return new Response(JSON.stringify({ targets }), {
      headers: { "Content-Type": "application/json" },
    });
  }
  if (request.pathname.endsWith("/api/config")) {
    const key = staticConfigKey(
      request.searchParams.get("project_name") || "",
      request.searchParams.get("run_id") || "",
    );
    const configs = window.__ROTARI_STATIC_CONFIGS__[key];
    if (!configs) return new Response("Config not found", { status: 404 });
    return new Response(JSON.stringify({ configs }), {
      headers: { "Content-Type": "application/json" },
    });
  }
  if (request.pathname.endsWith("/api/output-word-cloud")) {
    const key = staticWordCloudKey(
      request.searchParams.get("project_name"),
      request.searchParams.get("run_id"),
    );
    const cloud = window.__ROTARI_STATIC_WORD_CLOUDS__[key];
    return new Response(JSON.stringify(cloud || { terms: [] }), {
      status: cloud ? 200 : 404,
      headers: { "Content-Type": "application/json" },
    });
  }
  if (request.pathname.endsWith("/api/artifacts")) {
    const listing =
      window.__ROTARI_STATIC_ARTIFACTS__[
        staticArtifactsKey(
          request.searchParams.get("project_name"),
          request.searchParams.get("run_id"),
          request.searchParams.get("job_id"),
          request.searchParams.get("attempt_id"),
        )
      ];
    if (!listing) return new Response("Artifacts not found", { status: 404 });
    return new Response(JSON.stringify(listing), {
      headers: { "Content-Type": "application/json" },
    });
  }
  const artifactRoute = request.pathname.match(
    /\/api\/artifact-(text|array|directory|file)$/,
  );
  if (artifactRoute) {
    const contents = window.__ROTARI_STATIC_ARTIFACT_CONTENTS__;
    const key = staticArtifactEntryKey(request.searchParams);
    if (artifactRoute[1] === "file") {
      const meta = (contents.meta || {})[key];
      if (!meta)
        return new Response("Not included in this static export", {
          status: 404,
        });
      return new Response(null, {
        headers: {
          "Content-Length": String(meta.size),
          "Last-Modified": meta.modified,
        },
      });
    }
    const page = (contents.pages || {})[key + artifactRoute[1]];
    if (!page || (request.searchParams.get("offset") || "0") !== "0") {
      return new Response("Not included in this static export", {
        status: 404,
      });
    }
    return new Response(JSON.stringify(page), {
      headers: { "Content-Type": "application/json" },
    });
  }
  if (request.pathname.endsWith("/api/log")) {
    const key = staticLogKey(
      request.searchParams.get("project_name"),
      request.searchParams.get("run_id"),
      request.searchParams.get("job_id"),
      request.searchParams.get("stream") || "stdout",
      request.searchParams.get("attempt_id"),
    );
    return new Response(window.__ROTARI_STATIC_LOGS__[key] || "", {
      headers: { "Content-Type": "text/plain" },
    });
  }
  if (request.pathname.endsWith("/api/report")) {
    const redact = request.searchParams.get("redact") !== "false";
    const jobIDs = request.searchParams.getAll("job_ids");
    if (jobIDs.length) {
      const selectedReports = jobIDs.map(
        (jobID) =>
          window.__ROTARI_STATIC_REPORTS__[
            staticReportKey(
              request.searchParams.get("project_name"),
              request.searchParams.get("run_id"),
              jobID,
            )
          ]?.[redact ? "redacted" : "unredacted"],
      );
      const found = selectedReports.every(Boolean);
      if (!found) {
        return new Response("Report not found", {
          status: 404,
          headers: { "Content-Type": "text/markdown" },
        });
      }
      // Each precomputed per-job report ends with its own redaction notice;
      // keep only one when joining them into a single selected-jobs report.
      const noticePattern = /\n> [^\n]*\n$/;
      const notices = selectedReports.map((report) =>
        report.match(noticePattern),
      );
      const bodies = selectedReports.map((report, index) =>
        notices[index]
          ? report.slice(0, report.length - notices[index][0].length)
          : report,
      );
      const notice = notices.find(Boolean);
      return new Response(bodies.join("\n\n") + (notice ? notice[0] : ""), {
        status: 200,
        headers: { "Content-Type": "text/markdown" },
      });
    }
    const key = staticReportKey(
      request.searchParams.get("project_name"),
      request.searchParams.get("run_id"),
      request.searchParams.get("job_id"),
    );
    const report =
      window.__ROTARI_STATIC_REPORTS__[key]?.[
        redact ? "redacted" : "unredacted"
      ];
    return new Response(report || "Report not found", {
      status: report ? 200 : 404,
      headers: { "Content-Type": "text/markdown" },
    });
  }
  if (
    staticDemo() &&
    ((init?.method || "GET").toUpperCase() === "GET" ||
      staticIsDemoSearch(request, init))
  ) {
    return new Response(
      "Not recorded in this demo; the rotari web server answers this.\n",
      { status: 404, headers: { "Content-Type": "text/plain" } },
    );
  }
  return new Response(
    "the web UI is read-only; restart with --allow-control to enable job control\n",
    { status: 403 },
  );
};

// staticDemo says whether this export is a demo, which recorded the live
// server's answers for Home, Usage, duration estimates, stickies, and the
// inbox (internal/webui/static_demo.go) in static-recorded.js.
function staticDemo() {
  return (
    typeof window.__ROTARI_STATIC_RECORDED__ === "object" &&
    window.__ROTARI_STATIC_RECORDED__ !== null
  );
}

// staticDemoSearches are the example History searches a demo recorded, each
// a label and the request the History search form sends for it; none in an
// export that is not a demo.
function staticDemoSearches() {
  return staticDemo() && Array.isArray(window.__ROTARI_STATIC_SEARCH_EXAMPLES__)
    ? window.__ROTARI_STATIC_SEARCH_EXAMPLES__
    : [];
}

// staticIsDemoSearch says whether a request is a History search, the one POST
// a demo records (staticDemoSearchPath in internal/webui/static_demo.go).
function staticIsDemoSearch(request, init) {
  return (
    (init?.method || "GET").toUpperCase() === "POST" &&
    request.pathname.endsWith("/api/history-search")
  );
}

// staticCanonicalJSON writes a JSON value with object keys sorted, as
// staticRecordingBodyKey in internal/webui/static_demo.go does.
function staticCanonicalJSON(value) {
  if (Array.isArray(value))
    return "[" + value.map(staticCanonicalJSON).join(",") + "]";
  if (value !== null && typeof value === "object")
    return (
      "{" +
      Object.keys(value)
        .sort()
        .map(
          (key) => JSON.stringify(key) + ":" + staticCanonicalJSON(value[key]),
        )
        .join(",") +
      "}"
    );
  return JSON.stringify(value);
}

// staticRecordingBodyKey names a POST as staticRecordingBodyKey in
// internal/webui/static_demo.go does: its /api/ path and its JSON body with
// sorted keys.
function staticRecordingBodyKey(request, body) {
  const path = request.pathname.slice(request.pathname.indexOf("/api/"));
  return "POST " + path + " " + staticCanonicalJSON(JSON.parse(body));
}

// staticRecordingKey names a request as staticRecordingKey in
// internal/webui/static_demo.go does: its /api/ path, then its parameters
// sorted by name, each name's values in order, without the ones computed
// from the time or asking for fresh data.
function staticRecordingKey(request) {
  const path = request.pathname.slice(request.pathname.indexOf("/api/"));
  const escape = (text) =>
    text.replace(/%/g, "%25").replace(/&/g, "%26").replace(/=/g, "%3D");
  const names = [...new Set(request.searchParams.keys())]
    .filter((name) => !["from", "to", "refresh"].includes(name))
    .sort();
  const pairs = names.flatMap((name) =>
    request.searchParams
      .getAll(name)
      .map((value) => escape(name) + "=" + escape(value)),
  );
  return path + "?" + pairs.join("&");
}

// staticRecordedResponse answers a read request of a demo, or a History
// search, with the live server's recorded answer, or returns null. A page's stickies come from the
// recorded list of every page's notes, so a page without notes gets the
// empty list the server would give.
function staticRecordedResponse(request, init) {
  if (!staticDemo()) return null;
  if (!request.pathname.includes("/api/")) return null;
  const recordings = window.__ROTARI_STATIC_RECORDED__;
  const answer = (recording) =>
    new Response(recording.body, {
      status: recording.status,
      headers: { "Content-Type": recording.content_type || "text/plain" },
    });
  if (staticIsDemoSearch(request, init)) {
    const recording =
      recordings[staticRecordingBodyKey(request, String(init.body))];
    return recording ? answer(recording) : null;
  }
  if ((init?.method || "GET").toUpperCase() !== "GET") return null;
  const recording = recordings[staticRecordingKey(request)];
  if (recording) return answer(recording);
  const page = request.searchParams.get("page");
  const pages = recordings["/api/stickies?"];
  if (
    request.pathname.endsWith("/api/stickies") &&
    page !== null &&
    [...request.searchParams.keys()].every((name) => name === "page") &&
    pages
  ) {
    const listed = JSON.parse(pages.body).pages || [];
    const found = listed.find((item) => item.page === page);
    return new Response(JSON.stringify({ page, notes: found?.notes || [] }), {
      headers: { "Content-Type": "application/json" },
    });
  }
  return null;
}

function staticLogKey(queue, run, job, stream, attempt) {
  return [queue, run, job, stream, attempt || ""].join("/");
}

function staticArtifactsKey(project, run, job, attempt) {
  return [project, run, job, attempt || ""].join("/");
}

// staticArtifactEntryKey identifies a listed entry's embedded contents,
// matching staticArtifactEntryKey in internal/webui/static_artifacts.go.
// Children of a listed directory are not embedded, so their keys match
// nothing.
function staticArtifactEntryKey(params) {
  return [
    params.get("project_name"),
    params.get("run_id"),
    params.get("job_id"),
    params.get("attempt_id") || "",
    params.get("entry"),
    params.get("child") || "",
  ].join("/");
}

// staticArtifactFileURL is the export's copy of a listed file, for img,
// audio, video, and download links, or "" when none was copied. The copy is
// under the export's root, which a nested page such as project/P/run/R/ is
// not, so the path starts from the root.
function staticArtifactFileURL(params) {
  const files = window.__ROTARI_STATIC_ARTIFACT_CONTENTS__.files || {};
  const copy = files[staticArtifactEntryKey(params)];
  return copy ? staticRootPath().replace(/\/$/, "") + "/" + copy : "";
}

// staticTableViewURL is the Table viewer's snapshot of a listed table in a demo, or "".
function staticTableViewURL(params) {
  const tables = window.__ROTARI_STATIC_ARTIFACT_CONTENTS__.tables || {};
  const snapshot = tables[staticArtifactEntryKey(params)];
  return snapshot
    ? staticRootPath().replace(/\/$/, "") + "/" + snapshot + "/"
    : "";
}

function staticReportKey(project, run, job) {
  return [project, run, job || ""].join("/");
}

function staticConfigKey(project, run) {
  return [project, run].join("/");
}

function staticWordCloudKey(project, run) {
  return [project, run].join("/");
}

function staticRootPath() {
  const pathname = window.location.pathname;
  const parts = pathname.split("/").filter(Boolean);
  // The export's top-level pages besides its root: /search/ and
  // /activity/, and in a demo /projects/, /usage/, and /hosts/, each a
  // directory of its own.
  const page =
    parts.at(-1) === "index.html" ? parts.length - 2 : parts.length - 1;
  if (
    page >= 0 &&
    ["search", "activity", "projects", "usage", "hosts"].includes(parts[page])
  )
    return "/" + parts.slice(0, page).join("/");
  const projectIndex = parts.indexOf("project");
  if (projectIndex >= 0) {
    return "/" + parts.slice(0, projectIndex).join("/");
  }
  if (pathname.endsWith("/index.html")) {
    return "/" + parts.slice(0, -1).join("/");
  }
  if (pathname.endsWith("/")) {
    return parts.length ? "/" + parts.join("/") : "";
  }
  return "/" + parts.slice(0, -1).join("/");
}

// routeParts names the page as the live server's path does. A page opened
// from disk ends in index.html, which is the file, not part of the route.
function routeParts() {
  const root = staticRootPath().split("/").filter(Boolean);
  const parts = window.location.pathname
    .split("/")
    .filter(Boolean)
    .slice(root.length);
  if (parts[parts.length - 1] === "index.html") parts.pop();
  return parts;
}

function staticPath(path) {
  const root = staticRootPath().replace(/\/$/, "");
  return path === root || path.startsWith(root + "/") ? path : root + path;
}

function rewriteStaticLinks() {
  document.querySelectorAll('a[href^="/"]').forEach((link) => {
    link.setAttribute("href", staticPath(link.getAttribute("href")));
  });
}

rewriteStaticLinks();
new MutationObserver(rewriteStaticLinks).observe(document.body, {
  childList: true,
  subtree: true,
});
