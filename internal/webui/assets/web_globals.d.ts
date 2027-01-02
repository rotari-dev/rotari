// Types for the Web UI scripts, which share one global scope (see
// contracts/05-web-assets-and-static-export.md). Checked by
// `npm run typecheck`; nothing here is shipped.

// Values assets.go writes into the page script.
declare const __ROTARI_EXECUTORS__: string[];
declare const __ROTARI_BASEDIRS__: {
  id: string;
  path: string;
  current: boolean;
}[];
declare const __ROTARI_STATUS_TONES__: Record<string, string>;
declare const diagnosisGuidance: {
  noMatchNext: string;
  unavailableNext: string;
  outdatedNote: string;
};

// Defined by web_shell.js, which runs before the page script.
declare function notificationUnavailableReason(): string;
// web_shell.js, which every page loads before the application script.
declare function shellQuote(value: unknown): string;
declare function formatBytes(size: number): string;

// Static-export data that web_static_bootstrap.js puts on the window.
interface Window {
  // web_editor.js, which every page loads first.
  editorAvailable(): boolean;
  editorOffered(): boolean;
  openInEditor(target: {
    path: string;
    folder?: boolean;
    line?: number;
    column?: number;
  }): void;
  showEditorNote(message: string): void;
  editorName(): string;
  labelEditorAction(
    element: HTMLElement,
    names: { title?: string; label?: string; text?: string; after?: string },
  ): void;
  // web_views.js, which every page loads.
  // web_static_bootstrap.js, in a static export only.
  staticRootPath?(): string;
  opensViewTabs(): boolean;
  openViewTab(href: string, name: string): boolean;
  // Chrome and Edge only.
  queryLocalFonts?(): Promise<{ family: string }[]>;
  // web_shell.js: the words of a line that may be paths.
  outputPathCandidates(
    text: string,
  ): { text: string; start: number; end: number }[];
  __ROTARI_STATIC_STATE__?: unknown;
  __ROTARI_STATIC_RECORDED__?: Record<
    string,
    { status: number; content_type?: string; body: string }
  >;
  __ROTARI_STATIC_SEARCH_EXAMPLES__?: { label: string; request: unknown }[];
  __ROTARI_STATIC_WORD_CLOUDS__?: Record<string, unknown>;
  __ROTARI_STATIC_LOGS__?: Record<string, string>;
}

// The run, job, and project shapes the scripts read from /api/state,
// /api/project, and /api/run (internal/web models), as far as the checked
// scripts use them.
interface WebJobResult {
  exit_code: number;
  error?: string;
  hosts?: string[];
  retry_skipped?: string;
}
interface WebJob {
  id: string;
  name?: string;
  log_mode?: string;
  array_task_id?: number;
  elapsed?: string;
  result?: WebJobResult | null;
  matrix?: {
    dimensions: { name: string; values: string[] }[];
    values?: { name: string; value: string }[];
  };
}
// WebGraph is web.Graph.
interface WebGraph {
  nodes: WebGraphNode[];
  edges: WebGraphEdge[];
  unconnected?: number;
}
interface WebGraphNode {
  id: string;
  kind: "job" | "array" | "matrix";
  name: string;
  job_ids: string[];
}
// from and to index nodes; links pair indexes into their job_ids, and are
// absent when every job of to waits for every job of from.
interface WebGraphEdge {
  from: number;
  to: number;
  finished?: boolean;
  links?: [number, number][];
}
interface WebTimelinePoint {
  at: string;
  pending?: number;
  running?: number;
  success?: number;
  failed?: number;
}
interface WebJobLane {
  job_id: string;
  start?: string;
  end?: string;
  carried?: boolean;
}
interface WebLoadAverage {
  one: number;
  five: number;
  fifteen: number;
}
interface WebLoadSample extends WebLoadAverage {
  at: string;
}
// WebFailureGroup is runlineage.FailureGroup.
interface WebFailureGroup {
  kind: string;
  cause: string;
  suggestion?: string;
  count: number;
  carried?: number;
  exit_codes: number[];
  example: { job_id: string; attempt_id?: string; evidence?: string };
  hosts?: { host: string; count: number }[];
  jobs: {
    id: string;
    name?: string;
    array_task_id?: number;
    carried?: boolean;
  }[];
}
// WebNodeLoad is model.NodeLoad.
interface WebNodeLoad {
  load?: { one: number; five: number; fifteen: number };
  cpus?: number;
  memory_available_bytes?: number;
  memory_total_bytes?: number;
}
// WebProbeTarget is runlineage.ProbeTarget.
interface WebProbeTarget {
  executor: string;
  host: string;
  require_gpus?: string;
  require_cuda?: string;
  require_cuda_init?: boolean;
  require_free?: string[];
  require_writable?: string[];
  require_readable?: string[];
  not_checked?: string[];
}
// WebGPUFault is runlineage.GPUFault.
interface WebGPUFault {
  job_id: string;
  evidence: string;
}
// WebNodeFailure is runlineage.NodeFailure.
interface WebNodeFailure {
  host: string;
  failed: number;
  quick_failed: number;
  succeeded: number;
  running?: number;
  suggestion?: string;
  exclude_option?: string;
  own_executor_options?: boolean;
  probe_target?: WebProbeTarget;
  highest_load?: WebNodeLoad;
  gpu_fault?: WebGPUFault;
}
interface WebRun {
  run_id: string;
  run_name?: string;
  // Why the run failed after it was accepted (model.RunSummary.Error).
  error?: string;
  // The warnings the run journaled (state.RunWarnings), on the run detail.
  warnings?: { count: number; recent?: string[] };
  running?: boolean;
  cwd?: string;
  status?: string;
  lifecycle?: string;
  source_key?: string;
  source_error?: string;
  sources?: WebRecordedSource[];
  jobs?: WebJob[];
  lineage_summary?: { failures?: WebFailureGroup[]; nodes?: WebNodeFailure[] };
  timeline?: WebTimelinePoint[];
  lanes?: WebJobLane[];
  graph?: WebGraph;
  context?: {
    hostname?: string;
    load_samples?: WebLoadSample[];
    started_load?: WebLoadAverage;
  };
}
interface WebProject {
  project_name: string;
  runs: WebRun[];
  // Only in a static export; a live page asks /api/source-graph.
  source_graph?: WebSourceGraph;
}
// model.SourceRevision
interface WebRecordedSource {
  root?: string;
  vcs?: string;
  commit_id?: string;
  change_id?: string;
  dirty?: boolean;
}
interface WebSourcePage {
  host: string;
  repository: string;
  commit_id?: string;
}
// web.SourceCommit
interface WebSourceCommitFile {
  path: string;
  from?: string;
  notes?: string[];
  binary?: boolean;
  added: number;
  removed: number;
  lines?: string[];
  cut_lines?: number;
}
interface WebSourceCommit extends WebSourceLinks {
  root: string;
  vcs: string;
  commit_id: string;
  change_id?: string;
  hidden?: boolean;
  conflict?: boolean;
  message?: string;
  author?: string;
  time?: string;
  parents: number;
  files: WebSourceCommitFile[];
  other_files?: number;
}
// web.SourceLinks
interface WebSourceLinks {
  // null for a commit that no remote has.
  pages?: Record<string, WebSourcePage | null>;
  page_errors?: { root: string; error: string }[];
}
// web.SourceGraph
interface WebSourceVersion {
  commit_id: string;
  earlier?: boolean;
  runs: { run_id: string; dirty?: boolean; untracked?: number }[];
}
interface WebSourceRow {
  commit_id?: string;
  change_id?: string;
  title?: string;
  hidden?: boolean;
  folded?: number;
  lane: number;
  continues?: boolean;
  versions?: WebSourceVersion[];
}
interface WebSourceRepository {
  root: string;
  vcs: string;
  error?: string;
  rows?: WebSourceRow[];
  edges?: { from: number; to: number; lane: number }[];
  lanes?: number;
  cut?: boolean;
  unplaced?: WebSourceVersion[];
  failed?: { run_id: string; error: string }[];
  older?: number;
}
interface WebSourceGraph extends WebSourceLinks {
  repositories: WebSourceRepository[];
  unrecorded?: number;
  unreadable?: { run_id: string; error: string }[];
  titles_omitted?: boolean;
}
