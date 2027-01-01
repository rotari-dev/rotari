// Headless Chrome over the DevTools protocol, shared by screenshot-web.mjs
// and web-structure.mjs. The protocol, unlike `chrome --screenshot`, sets the
// exact viewport (the window-size flag leaves the bottom of the image outside
// the viewport) and emulates prefers-color-scheme. Each page opens in its own
// browser context, so localStorage from one page does not leak into the
// next. Needs Node 22 or later for WebSocket.
import { spawn } from "node:child_process";
import {
  existsSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  rmSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

// listStaticPages names each page of a static export by its place in it.
// Runs are numbered by run ID, which starts with the start time, so names
// match across exports of the same state.
export function listStaticPages(staticDir) {
  const pages = [
    ["home", "index.html"],
    ["jobs", "jobs/index.html"],
    ["search", "search/index.html"],
  ];
  const projectsDir = join(staticDir, "project");
  for (const project of readdirSync(projectsDir).sort()) {
    pages.push([`project-${project}`, `project/${project}/index.html`]);
    const runsDir = join(projectsDir, project, "run");
    if (!existsSync(runsDir)) continue;
    readdirSync(runsDir)
      .sort()
      .forEach((runID, index) => {
        pages.push([
          `project-${project}-run-${index + 1}`,
          `project/${project}/run/${runID}/index.html`,
        ]);
      });
  }
  return pages.filter(([, path]) => existsSync(join(staticDir, path)));
}

// connect opens a protocol connection. Nothing waits on it without end: a call
// fails after answerMs without an answer, an event wait after eventMs, and both
// when the connection is lost, as when Chrome crashes. An answer can go missing
// while a page navigates, and callers that retry then get to.
function connect(url, { answerMs, eventMs }) {
  const socket = new WebSocket(url);
  const waits = new Set();
  let lost = "";
  // settleWithin gives start the functions that settle its promise, and rejects
  // it after ms or when the connection is lost.
  const settleWithin = (ms, problem, start) => {
    const promise = new Promise((resolve, reject) => {
      const wait = {
        timer: setTimeout(() => wait.fail(problem), ms),
        end() {
          clearTimeout(wait.timer);
          waits.delete(wait);
        },
        fail(reason) {
          wait.end();
          reject(new Error(reason));
        },
      };
      waits.add(wait);
      start(
        (value) => {
          wait.end();
          resolve(value);
        },
        (error) => {
          wait.end();
          reject(error);
        },
      );
      if (lost) wait.fail(lost);
    });
    // An event can be waited for before the step that fails first; whoever
    // awaits the promise still gets its error.
    promise.catch(() => {});
    return promise;
  };
  socket.addEventListener("close", () => {
    lost = "the connection to Chrome was lost";
    for (const wait of [...waits]) wait.fail(lost);
  });
  let nextID = 0;
  const pending = new Map();
  const listeners = [];
  socket.addEventListener("message", (event) => {
    const message = JSON.parse(event.data);
    if (message.id !== undefined && pending.has(message.id)) {
      const { resolve, reject } = pending.get(message.id);
      pending.delete(message.id);
      message.error
        ? reject(new Error(message.error.message))
        : resolve(message.result);
    } else if (message.method) {
      listeners.forEach((listener) => listener(message));
    }
  });
  const send = (method, params = {}, sessionId) =>
    settleWithin(
      answerMs,
      `Chrome did not answer ${method} within ${answerMs} ms`,
      (resolve, reject) => {
        const id = ++nextID;
        pending.set(id, { resolve, reject });
        socket.send(JSON.stringify({ id, method, params, sessionId }));
      },
    );
  const waitFor = (method, sessionId) =>
    settleWithin(
      eventMs,
      `Chrome did not send ${method} within ${eventMs} ms`,
      (resolve) => {
        const listener = (message) => {
          if (message.method === method && message.sessionId === sessionId) {
            listeners.splice(listeners.indexOf(listener), 1);
            resolve(message.params);
          }
        };
        listeners.push(listener);
      },
    );
  return new Promise((resolve, reject) => {
    socket.addEventListener("open", () =>
      resolve({
        send,
        waitFor,
        close() {
          // What is still waited for when the caller is done is not a failure.
          for (const wait of [...waits]) wait.end();
          socket.close();
        },
      }),
    );
    socket.addEventListener("error", reject);
  });
}

// launchChrome starts a headless Chrome and returns its protocol connection
// and a close function that stops it. answerMs and eventMs bound the waits for an
// answer and for an event.
export async function launchChrome(
  chrome,
  { answerMs = 20_000, eventMs = 60_000 } = {},
) {
  const profile = mkdtempSync(join(tmpdir(), "rotari-chrome-"));
  const browser = spawn(
    chrome,
    [
      "--headless=new",
      "--no-sandbox",
      "--disable-gpu",
      "--hide-scrollbars",
      "--no-proxy-server",
      "--remote-debugging-port=0",
      `--user-data-dir=${profile}`,
      "about:blank",
    ],
    // Its own process group, so that close stops Chrome's helpers too.
    { stdio: "ignore", detached: true },
  );
  const portFile = join(profile, "DevToolsActivePort");
  // The file can exist before Chrome has written to it, so what counts is its
  // contents: the port, then the path. A loaded CI host can take well over ten
  // seconds to start Chrome.
  const devToolsAddress = () => {
    if (!existsSync(portFile)) return null;
    const match = /^(\d+)\n(\/\S+)/.exec(readFileSync(portFile, "utf8"));
    return match && `ws://127.0.0.1:${match[1]}${match[2]}`;
  };
  let address = devToolsAddress();
  for (let i = 0; i < 600 && !address; i++) {
    await sleep(100);
    address = devToolsAddress();
  }
  if (!address) throw new Error("Chrome did not open a DevTools port");
  const cdp = await connect(address, { answerMs, eventMs });
  return {
    cdp,
    async close() {
      cdp.close();
      await stopProcessGroup(browser.pid);
      rmSync(profile, { recursive: true, force: true });
    },
  };
}

// stopProcessGroup ends the process group pgid leads, Chrome and the helpers
// it started, and returns once none of them is left: Chrome writes its
// profile while it shuts down, so removing the profile any earlier failed
// with ENOTEMPTY on a loaded host. SIGKILL follows after ten seconds.
async function stopProcessGroup(pgid) {
  const signal = (name) => {
    try {
      process.kill(-pgid, name);
      return true;
    } catch (error) {
      if (error.code === "ESRCH") return false;
      // macOS refuses to signal a group whose members have all exited but
      // are not yet reaped, with EPERM; Linux signals them. This group is
      // ours, started by this user, so EPERM there means only such exited
      // members are left.
      if (error.code === "EPERM" && process.platform === "darwin") return false;
      throw error;
    }
  };
  const waitGone = async () => {
    for (let i = 0; i < 100; i++) {
      if (!signal(0)) return true;
      await sleep(100);
    }
    return !signal(0);
  };
  signal("SIGTERM");
  if (await waitGone()) return;
  signal("SIGKILL");
  if (!(await waitGone())) {
    throw new Error(`Chrome's process group ${pgid} survived SIGKILL`);
  }
}

// withPage opens url at the given viewport and colour scheme, waits for the
// load event and settleMs more, runs use(page), and closes the page.
// page.send calls a protocol method on the page; page.waitFor waits for its next
// event of a name; page.evaluate returns the
// value of a JavaScript expression in it. beforeNavigate(page), if given, runs
// before the page opens, to add a script or headers.
export async function withPage(cdp, url, options, use) {
  const {
    width,
    height,
    mobile = false,
    scheme = "light",
    settleMs = 1500,
    beforeNavigate,
  } = options;
  const { browserContextId } = await cdp.send("Target.createBrowserContext");
  const { targetId } = await cdp.send("Target.createTarget", {
    url: "about:blank",
    browserContextId,
  });
  const { sessionId } = await cdp.send("Target.attachToTarget", {
    targetId,
    flatten: true,
  });
  const page = {
    send: (method, params) => cdp.send(method, params, sessionId),
    waitFor: (method) => cdp.waitFor(method, sessionId),
    async evaluate(expression) {
      const result = await cdp.send(
        "Runtime.evaluate",
        { expression, returnByValue: true, awaitPromise: true },
        sessionId,
      );
      if (result.exceptionDetails)
        throw new Error(
          result.exceptionDetails.exception?.description ||
            result.exceptionDetails.text,
        );
      return result.result.value;
    },
  };
  const closePage = async () => {
    await cdp.send("Target.closeTarget", { targetId });
    await cdp.send("Target.disposeBrowserContext", { browserContextId });
  };
  let result;
  try {
    await page.send("Page.enable");
    await page.send("Emulation.setDeviceMetricsOverride", {
      width,
      height,
      deviceScaleFactor: 1,
      mobile,
    });
    await page.send("Emulation.setEmulatedMedia", {
      features: [{ name: "prefers-color-scheme", value: scheme }],
    });
    if (beforeNavigate) await beforeNavigate(page);
    const loaded = cdp.waitFor("Page.loadEventFired", sessionId);
    await page.send("Page.navigate", { url });
    await loaded;
    await sleep(settleMs);
    result = await use(page);
  } catch (error) {
    // What failed first is the cause, also when the page then cannot be closed.
    await closePage().catch((closing) => {
      console.error("closing the page:", closing.message);
    });
    throw error;
  }
  await closePage();
  return result;
}
