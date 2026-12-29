// What answers the terminal panel (web_shell.js) in a static demo, in place of a
// server: shells recorded as the demo was exported (static_demo_terminal.go). Every
// page of the demo loads this before web_shell.js, which looks for staticTerminal.
window.staticTerminal = (() => {
  const recorded = __ROTARI_STATIC_TERMINAL_DATA__;
  // This script is at the export's root.
  const root = new URL(".", document.currentScript.src);
  const refusal =
    "This is a static demo: its shells are recordings, and nothing can be run in them.";
  const answer = (body, status, type = "text/plain") =>
    new Response(body, { status, headers: { "Content-Type": type } });
  // What a request's key is made of, after its path: the one parameter that tells its
  // answers apart, as it is.
  const parameters = {
    // A run's place is its project's. Pages of no project show the state directory's
    // shells too.
    "/_terminal/here": (query) =>
      query.get("project") ? "project" : "basedir",
    "/_terminal/files": (query) => (query.has("shell") ? "shell" : "path"),
  };
  // links answers which words of a shell's output are links. The export asked about every
  // word there, so one it did not keep is none.
  const links = (id, asked) => {
    const known = recorded.links[id]?.[asked.dir || ""] || [];
    return answer(
      JSON.stringify({
        links: known.filter((link) => asked.candidates.includes(link.text)),
      }),
      200,
      "application/json",
    );
  };
  // Recent jobs has no bootstrap to say where the root is, which web_views.js asks.
  window.staticRootPath = () => root.pathname.replace(/\/$/, "");
  return {
    refusal,
    // href is where the demo has a page of the live server.
    href: (path) => new URL(path.replace(/^\/|\/$/g, "") + "/", root).href,
    // view is what the demo opens a file in, or null when it has nothing.
    view: (path) => {
      const view = recorded.views[path];
      return view
        ? { table: view.table, href: new URL(view.path, root).href }
        : null;
    },
    // pagePath is the page's path as the live server's, without where the demo is.
    pagePath: () =>
      "/" +
      location.pathname.slice(root.pathname.length).replace(/index\.html$/, ""),
    asset: (path) => new URL("terminal/" + path.split("/").pop(), root).href,
    fetch: async (path, init) => {
      const url = new URL(path, location.origin);
      const asksLinks = /^\/_terminal\/shells\/([^/]+)\/links$/.exec(
        url.pathname,
      );
      if (asksLinks) return links(asksLinks[1], JSON.parse(init.body));
      if ((init?.method || "GET").toUpperCase() !== "GET")
        return answer(refusal, 403);
      let key = url.pathname;
      const parameter = parameters[key]?.(url.searchParams);
      if (parameter)
        key += "?" + parameter + "=" + (url.searchParams.get(parameter) || "");
      else key += url.search;
      const found = recorded.answers[key];
      return found
        ? answer(found.body, found.status, found.content_type)
        : answer("Not recorded in this demo.", 404);
    },
    // connect stands in for the shell's WebSocket: it replays what the shell printed, all
    // of it answered already, and stays open.
    connect: (id) => {
      const socket = {
        readyState: WebSocket.CONNECTING,
        send: () => {},
        close: () => (socket.readyState = WebSocket.CLOSED),
      };
      setTimeout(() => {
        if (socket.readyState === WebSocket.CLOSED) return;
        const output = Uint8Array.from(atob(recorded.output[id]), (character) =>
          character.charCodeAt(0),
        );
        socket.readyState = WebSocket.OPEN;
        socket.onopen();
        socket.onmessage({
          data: JSON.stringify({ type: "replay", answered: output.length }),
        });
        socket.onmessage({ data: output.buffer });
      });
      return socket;
    },
  };
})();
