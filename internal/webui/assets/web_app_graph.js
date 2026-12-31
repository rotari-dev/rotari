// @ts-check
// The run page's dependency graph (run.graph, folded by the server): one node
// per plain job, array, or matrix, with a cell per job inside, in columns by
// dependency depth. A matrix member that is an array shares one cell among
// its tasks, and a group of more than graphCellLimit cells becomes a bar with
// a segment per status.
//
// Pointing at a cell lights what its jobs wait for and what waits for them,
// one step each way and on through blocked jobs: from a failure to all it
// blocked, and from a blocked job back to the failure.
const graphCellLimit = 200;
const graphCellsPerRow = 20;
// The action box lists each of a cell's jobs; with more than this many, a
// click goes to the most notable one's row instead.
const graphActionLimit = 20;
const graphCellSize = 14;
const graphCellPitch = 17;
const graphNodeMinWidth = 150;
const graphNodeHeader = 46;
const graphNodePadding = 10;
const graphColumnGap = 48;
const graphRowGap = 18;
// The height kept free in a column for an edge that passes it.
const graphPassHeight = 6;

/**
 * @typedef {{key: string, jobs: WebJob[], tone: string, x: number, y: number,
 *   width: number}} GraphCell a cell or bar segment, placed in its node's body
 * @typedef {{index: number, node: WebGraphNode, jobs: WebJob[],
 *   cells: GraphCell[], x: number, y: number, width: number,
 *   height: number}} GraphBox
 */

// What a re-render of the page must keep: the cell pointed at and the scroll
// position.
let graphPointedKey = "";
let graphScroll = { run: "", left: 0, top: 0 };

/**
 * @param {WebJob[]} jobs
 * @param {WebRun} run
 * @returns {string} the tone of the most notable job
 */
function graphTone(jobs, run) {
  const tones = jobs.map((job) => statusTone(jobDisplayStatus(job, run)));
  return (
    ["bad", "warn", "run", "off", "ok"].find((tone) => tones.includes(tone)) ||
    "off"
  );
}

/**
 * The cells of a matrix node by its first two dimensions, with further
 * dimensions stacked below each other. Null when a member lacks a value or
 * the grid would be too large, which leaves the cells to graphCells.
 * @param {WebGraphNode} node
 * @param {WebJob[]} jobs
 * @param {WebRun} run
 * @returns {GraphCell[] | null}
 */
function graphMatrixCells(node, jobs, run) {
  const dimensions = jobs[0]?.matrix?.dimensions || [];
  if (!dimensions.length) return null;
  const [rows, columns, ...rest] = dimensions;
  const width = columns ? columns.values.length : 1;
  const slices = rest.reduce((count, item) => count * item.values.length, 1);
  if (
    width > graphCellsPerRow ||
    width * rows.values.length * slices > graphCellLimit
  )
    return null;
  /** @type {Map<string, GraphCell>} */
  const cells = new Map();
  for (const job of jobs) {
    /** @param {{name: string, values: string[]}} dimension */
    const position = (dimension) =>
      dimension.values.indexOf(
        (job.matrix?.values || []).find((item) => item.name === dimension.name)
          ?.value ?? "",
      );
    if (dimensions.some((dimension) => position(dimension) < 0)) return null;
    const slice = rest.reduce(
      (index, dimension) =>
        index * dimension.values.length + position(dimension),
      0,
    );
    const column = columns ? position(columns) : 0;
    const row = slice * rows.values.length + position(rows);
    const key = node.id + "\u0001" + row + "\u0001" + column;
    const cell = cells.get(key);
    if (cell) cell.jobs.push(job);
    else
      cells.set(key, {
        key,
        jobs: [job],
        tone: "off",
        x: column * graphCellPitch,
        y: row * graphCellPitch + slice * 6,
        width: graphCellSize,
      });
  }
  for (const cell of cells.values()) cell.tone = graphTone(cell.jobs, run);
  return [...cells.values()];
}

/**
 * @param {WebGraphNode} node
 * @param {WebJob[]} jobs
 * @param {WebRun} run
 * @returns {GraphCell[]}
 */
function graphCells(node, jobs, run) {
  if (node.kind === "matrix") {
    const cells = graphMatrixCells(node, jobs, run);
    if (cells) return cells;
  }
  if (jobs.length <= graphCellLimit)
    return jobs.map((job, index) => ({
      key: node.id + "\u0001" + job.id,
      jobs: [job],
      tone: graphTone([job], run),
      x: (index % graphCellsPerRow) * graphCellPitch,
      y: Math.floor(index / graphCellsPerRow) * graphCellPitch,
      width: graphCellSize,
    }));
  const total = graphCellsPerRow * graphCellPitch;
  const groups = ["ok", "run", "bad", "warn", "off"]
    .map((tone) => ({
      tone,
      jobs: jobs.filter((job) => graphTone([job], run) === tone),
    }))
    .filter((group) => group.jobs.length);
  // Every status present stays wide enough to see and point at.
  const spare = total - groups.length * 6;
  let x = 0;
  return groups.map((group) => {
    const width = 6 + (spare * group.jobs.length) / jobs.length;
    const cell = {
      key: node.id + "\u0001" + group.tone,
      jobs: group.jobs,
      tone: group.tone,
      x,
      y: 0,
      width: width - 1,
    };
    x += width;
    return cell;
  });
}

/**
 * Each node's column: its longest path from a node without prerequisites.
 * Folding can close a cycle that the jobs do not have; an edge back to a node
 * on the current path is then left out of the depth.
 * @param {WebGraph} graph
 */
function graphLevels(graph) {
  const incoming = graph.nodes.map(() => /** @type {number[]} */ ([]));
  for (const edge of graph.edges)
    if (edge.from !== edge.to) incoming[edge.to].push(edge.from);
  /** @type {number[]} */
  const levels = [];
  const onPath = new Set();
  /** @param {number} start */
  const visit = (start) => {
    // An explicit stack: a long chain of jobs would overflow the call stack.
    const stack = [{ node: start, next: 0, level: 0 }];
    onPath.add(start);
    while (stack.length) {
      const top = stack[stack.length - 1];
      if (top.next < incoming[top.node].length) {
        const from = incoming[top.node][top.next];
        if (levels[from] !== undefined) {
          top.level = Math.max(top.level, levels[from] + 1);
          top.next++;
        } else if (onPath.has(from)) {
          top.next++;
        } else {
          onPath.add(from);
          stack.push({ node: from, next: 0, level: 0 });
        }
        continue;
      }
      levels[top.node] = top.level;
      onPath.delete(top.node);
      stack.pop();
    }
  };
  graph.nodes.forEach((_, index) => {
    if (levels[index] === undefined) visit(index);
  });
  return levels;
}

/**
 * @param {WebGraph} graph
 * @param {WebRun} run
 */
function layoutGraph(graph, run) {
  const jobsByID = new Map((run.jobs || []).map((job) => [job.id, job]));
  /** @type {GraphBox[]} */
  const boxes = graph.nodes.map((node, index) => {
    const jobs = node.job_ids.flatMap((id) => jobsByID.get(id) || []);
    const cells = node.kind === "job" ? [] : graphCells(node, jobs, run);
    const right = Math.max(0, ...cells.map((cell) => cell.x + cell.width));
    const bottom = Math.max(0, ...cells.map((cell) => cell.y + graphCellSize));
    return {
      index,
      node,
      jobs,
      cells,
      x: 0,
      y: 0,
      width: Math.max(graphNodeMinWidth, right + 2 * graphNodePadding + 2),
      height: graphNodeHeader + (cells.length ? bottom + graphNodePadding : 0),
    };
  });
  const levels = graphLevels(graph);
  // A column holds its nodes and, for each node with an edge that passes the
  // column, a gap for that node's passing edges.
  /** @typedef {{from: number, box: GraphBox | null, height: number,
   *   y: number, sources: GraphSlot[]}} GraphSlot */
  /** @type {GraphSlot[][]} */
  const columns = [];
  while (columns.length <= Math.max(...levels)) columns.push([]);
  const slots = boxes.map((box) => {
    /** @type {GraphSlot} */
    const slot = {
      from: box.index,
      box,
      height: box.height,
      y: 0,
      sources: [],
    };
    columns[levels[box.index]].push(slot);
    return slot;
  });
  /** @type {Map<string, GraphSlot>} */
  const passes = new Map();
  /** @type {GraphSlot[][]} the gaps each edge goes through */
  const routes = graph.edges.map((edge) => {
    const route = [];
    let source = slots[edge.from];
    for (let level = levels[edge.from] + 1; level < levels[edge.to]; level++) {
      const key = edge.from + ":" + level;
      let pass = passes.get(key);
      if (!pass) {
        pass = {
          from: edge.from,
          box: null,
          height: graphPassHeight,
          y: 0,
          sources: [source],
        };
        passes.set(key, pass);
        columns[level].push(pass);
      }
      route.push(pass);
      source = pass;
    }
    if (levels[edge.from] < levels[edge.to])
      slots[edge.to].sources.push(source);
    return route;
  });
  /** @param {GraphSlot[]} column */
  const columnHeight = (column) =>
    column.reduce((sum, slot) => sum + slot.height + graphRowGap, -graphRowGap);
  const height = Math.max(...columns.map(columnHeight));
  /** @type {{left: number, right: number}[]} */
  const spans = [];
  let x = 0;
  for (const column of columns) {
    // Next to what the edges come from, which shortens them.
    /** @param {GraphSlot} slot */
    const wanted = (slot) =>
      slot.sources.reduce(
        (sum, source) => sum + source.y + source.height / 2,
        0,
      ) / Math.max(1, slot.sources.length);
    const order = new Map(column.map((slot) => [slot, wanted(slot)]));
    column.sort(
      (a, b) => (order.get(a) || 0) - (order.get(b) || 0) || a.from - b.from,
    );
    const width = Math.max(...column.map((slot) => slot.box?.width || 0));
    let y = (height - columnHeight(column)) / 2;
    for (const slot of column) {
      slot.y = y;
      if (slot.box) {
        slot.box.x = x;
        slot.box.y = y;
      }
      y += slot.height + graphRowGap;
    }
    spans.push({ left: x, right: x + width });
    x += width + graphColumnGap;
  }
  const paths = graph.edges.map((edge, index) =>
    graphEdgePath(
      boxes[edge.from],
      boxes[edge.to],
      routes[index].map((pass, step) => ({
        ...spans[levels[edge.from] + 1 + step],
        y: pass.y + pass.height / 2,
      })),
    ),
  );
  return { boxes, paths, width: x - graphColumnGap, height };
}

/**
 * The jobs to light for the jobs pointed at, and the edges that led to them.
 * @param {WebGraph} graph
 * @param {string[]} jobIDs
 * @param {(jobID: string) => boolean} blocked
 */
function relatedGraphJobs(graph, jobIDs, blocked) {
  /** @type {Map<string, {node: number, job: number}>} */
  const places = new Map();
  graph.nodes.forEach((node, index) =>
    node.job_ids.forEach((id, job) => places.set(id, { node: index, job })),
  );
  const jobs = new Set(jobIDs);
  /** @type {Set<number>} */
  const edges = new Set();
  for (const up of [true, false]) {
    /** @type {Map<number, {index: number, other: WebGraphNode,
     *   pairs: Map<number, number[]> | null}[]>} */
    const byNode = new Map();
    graph.edges.forEach((edge, index) => {
      const here = up ? edge.to : edge.from;
      /** @type {Map<number, number[]> | null} */
      let pairs = null;
      if (edge.links) {
        pairs = new Map();
        for (const [from, to] of edge.links) {
          const [key, value] = up ? [to, from] : [from, to];
          const list = pairs.get(key);
          if (list) list.push(value);
          else pairs.set(key, [value]);
        }
      }
      const list = byNode.get(here) || [];
      list.push({ index, other: graph.nodes[up ? edge.from : edge.to], pairs });
      byNode.set(here, list);
    });
    const seen = new Set(jobIDs);
    const queue = [...jobIDs];
    // An edge between all jobs leads to the same jobs from each of them.
    const followed = new Set();
    for (let next = 0; next < queue.length; next++) {
      const place = places.get(queue[next]);
      if (!place) continue;
      for (const edge of byNode.get(place.node) || []) {
        if (followed.has(edge.index)) continue;
        if (!edge.pairs) followed.add(edge.index);
        const reached = edge.pairs
          ? (edge.pairs.get(place.job) || []).map(
              (job) => edge.other.job_ids[job],
            )
          : edge.other.job_ids;
        if (reached.length) edges.add(edge.index);
        for (const id of reached) {
          jobs.add(id);
          if (seen.has(id)) continue;
          seen.add(id);
          if (blocked(id)) queue.push(id);
        }
      }
    }
  }
  return { jobs, edges };
}

/**
 * @param {GraphBox} from
 * @param {GraphBox} to
 * @param {{left: number, right: number, y: number}[]} passes the columns the
 *   edge crosses, and where
 */
function graphEdgePath(from, to, passes) {
  let x = from.x + from.width;
  let y = from.y + from.height / 2;
  let path = "M" + x + " " + y.toFixed(1);
  /**
   * @param {number} nextX
   * @param {number} nextY
   */
  const curve = (nextX, nextY) => {
    // An edge that closes a folded cycle goes back to the left.
    const bend = nextX > x ? (nextX - x) / 2 : graphColumnGap;
    path +=
      " C" +
      [x + bend, y, nextX - bend, nextY, nextX, nextY]
        .map((value) => value.toFixed(1))
        .join(" ");
    x = nextX;
    y = nextY;
  };
  for (const pass of passes) {
    curve(pass.left, pass.y);
    path += " H" + pass.right;
    x = pass.right;
  }
  curve(to.x - 5, to.y + to.height / 2);
  return path;
}

/**
 * @param {WebJob[]} jobs
 * @param {WebRun} run
 */
function graphJobsTitle(jobs, run) {
  if (jobs.length > graphActionLimit)
    return jobs.length + " jobs: " + jobDisplayStatus(jobs[0], run);
  return jobs
    .map((job) => (job.name || job.id) + ": " + jobDisplayStatus(job, run))
    .join("\n");
}

/**
 * @param {GraphBox} box
 * @param {WebGraph} graph
 * @param {WebRun} run
 */
function graphNodeElement(box, graph, run) {
  const { node, jobs } = box;
  const element = document.createElement("div");
  element.className = "graph-node tone-" + graphTone(jobs, run);
  element.dataset.nodeId = node.id;
  element.style.cssText =
    "left:" +
    box.x +
    "px;top:" +
    box.y +
    "px;width:" +
    box.width +
    "px;height:" +
    box.height +
    "px";
  const name = document.createElement("button");
  name.type = "button";
  name.className = "graph-name";
  name.textContent = node.name;
  name.title = "Show " + node.name + " in the table";
  name.onclick = () => focusMatrixJob(node.job_ids[0]);
  const detail = document.createElement("div");
  detail.className = "graph-detail";
  if (node.kind === "job") {
    detail.textContent = jobs.length ? jobDisplayStatus(jobs[0], run) : "";
  } else {
    const succeeded = jobs.filter((job) => graphTone([job], run) === "ok");
    const dimensions = jobs[0]?.matrix?.dimensions || [];
    detail.textContent =
      (node.kind === "array"
        ? "array"
        : dimensions.map((dimension) => dimension.name).join(" × ")) +
      " · " +
      succeeded.length +
      "/" +
      jobs.length;
  }
  if (
    graph.edges.some((edge) => edge.from === box.index && edge.to === box.index)
  )
    detail.textContent += " · waits within";
  detail.title =
    detail.textContent + (node.kind === "job" ? "" : " (jobs that succeeded)");
  element.append(name, detail);
  for (const cell of box.cells) {
    const button = document.createElement("button");
    button.type = "button";
    // The jobs table is the keyboard's way to each job; the node's name
    // leads there.
    button.tabIndex = -1;
    button.className = "graph-cell tone-" + cell.tone;
    button.dataset.cellKey = "graph\u0001" + cell.key;
    button.title = graphJobsTitle(cell.jobs, run);
    button.setAttribute("aria-label", button.title);
    button.style.cssText =
      "left:" +
      (graphNodePadding + cell.x) +
      "px;top:" +
      (graphNodeHeader + cell.y) +
      "px;width:" +
      cell.width +
      "px";
    if (cell.jobs.length <= graphActionLimit) {
      button.dataset.jobs = JSON.stringify(
        cell.jobs.map((job) => ({
          id: job.id,
          name: job.name || job.id,
          state: matrixJobState(job, !!run.running),
        })),
      );
      button.onclick = () => openMatrixCell(button);
    } else {
      button.onclick = () => {
        const notable =
          cell.jobs.find((job) => graphTone([job], run) === cell.tone) ||
          cell.jobs[0];
        focusMatrixJob(notable.id);
      };
    }
    element.append(button);
  }
  return element;
}

/**
 * @param {WebRun} run
 * @returns {HTMLElement | null} null for a run without dependencies
 */
function jobGraphSection(run) {
  const graph = run.graph;
  if (!graph || !graph.nodes.length) return null;
  const layout = layoutGraph(graph, run);
  const section = runGraphicSection(
    "job-graph",
    "Dependencies",
    graphicNote(
      graph.unconnected
        ? graph.unconnected +
            (graph.unconnected === 1 ? " job" : " jobs") +
            " without dependencies not shown"
        : "",
      "meta",
    ),
  );
  const chart = document.createElement("div");
  chart.className = "graph-chart";
  const canvas = document.createElement("div");
  canvas.className = "graph-canvas";
  canvas.style.cssText =
    "width:" + layout.width + "px;height:" + layout.height + "px";
  const drawn = graph.edges
    .map((edge, index) => ({ edge, index }))
    .filter(({ edge }) => edge.from !== edge.to);
  canvas.innerHTML =
    '<svg class="graph-edges" width="' +
    layout.width +
    '" height="' +
    layout.height +
    '" aria-hidden="true"><defs><marker id="graph-arrow" viewBox="0 0 8 8" refX="4" refY="4" markerWidth="8" markerHeight="8" markerUnits="userSpaceOnUse" orient="auto"><path d="M0 0 8 4 0 8z"></path></marker></defs>' +
    drawn
      .map(
        ({ edge, index }) =>
          '<path class="graph-edge' +
          (edge.links ? " partial" : "") +
          (edge.finished ? " finished" : "") +
          '" data-edge="' +
          index +
          '" marker-end="url(#graph-arrow)" d="' +
          layout.paths[index] +
          '"></path>',
      )
      .join("") +
    "</svg>";
  /** @type {{element: HTMLElement, key: string, jobs: string[]}[]} */
  const targets = [];
  for (const box of layout.boxes) {
    const element = graphNodeElement(box, graph, run);
    canvas.append(element);
    if (!box.cells.length)
      targets.push({ element, key: box.node.id, jobs: box.node.job_ids });
    const cells = /** @type {NodeListOf<HTMLElement>} */ (
      element.querySelectorAll(".graph-cell")
    );
    cells.forEach((cell, index) =>
      targets.push({
        element: cell,
        key: box.cells[index].key,
        jobs: box.cells[index].jobs.map((job) => job.id),
      }),
    );
  }
  const jobsByID = new Map((run.jobs || []).map((job) => [job.id, job]));
  /** @param {string} id */
  const blocked = (id) => {
    const job = jobsByID.get(id);
    return !!job && statusBase(jobDisplayStatus(job, run)) === "blocked";
  };
  /** @param {string} key the target pointed at, or "" */
  const point = (key) => {
    graphPointedKey = key;
    const pointed = targets.find((target) => target.key === key);
    canvas.classList.toggle("pointing", !!pointed);
    const related = pointed && relatedGraphJobs(graph, pointed.jobs, blocked);
    for (const target of targets)
      target.element.classList.toggle(
        "lit",
        !!related && target.jobs.some((id) => related.jobs.has(id)),
      );
    canvas
      .querySelectorAll(".graph-edge")
      .forEach((path) =>
        path.classList.toggle(
          "lit",
          !!related &&
            related.edges.has(Number(path.getAttribute("data-edge"))),
        ),
      );
  };
  for (const target of targets) {
    target.element.addEventListener("pointerenter", () => point(target.key));
    target.element.addEventListener("pointerleave", () => point(""));
  }
  const kinds = [
    ["", "waits for all"],
    ["partial", "waits for matching jobs"],
    ["finished", "waits for the finish, whatever the result"],
  ].filter(([kind]) =>
    drawn.some(({ edge }) =>
      kind === "partial"
        ? edge.links
        : kind === "finished"
          ? edge.finished
          : !edge.links && !edge.finished,
    ),
  );
  const legend = document.createElement("div");
  legend.className = "graph-legend meta";
  legend.innerHTML = kinds
    .map(
      ([kind, label]) =>
        '<span><svg width="28" height="8" aria-hidden="true"><path class="graph-edge ' +
        kind +
        '" d="M0 4H28"></path></svg>' +
        esc(label) +
        "</span>",
    )
    .join("");
  chart.append(canvas);
  section.append(chart, legend);
  if (graphPointedKey) point(graphPointedKey);
  chart.addEventListener("scroll", () => {
    graphScroll = {
      run: run.run_id,
      left: chart.scrollLeft,
      top: chart.scrollTop,
    };
  });
  // Once the caller has put the section in the page.
  queueMicrotask(() => {
    if (graphScroll.run !== run.run_id) return;
    chart.scrollLeft = graphScroll.left;
    chart.scrollTop = graphScroll.top;
  });
  return section;
}
