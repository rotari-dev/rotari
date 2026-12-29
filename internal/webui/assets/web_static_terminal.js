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
  return {
    refusal,
    // pagePath is the page's path as the live server's, without where the demo is.
    pagePath: () =>
      "/" +
      location.pathname.slice(root.pathname.length).replace(/index\.html$/, ""),
    asset: (path) => new URL("terminal/" + path.split("/").pop(), root).href,
    fetch: async (path, init) => {
      if ((init?.method || "GET").toUpperCase() !== "GET")
        return answer(refusal, 403);
      const url = new URL(path, location.origin);
      let key = url.pathname;
      if (key === "/_terminal/here") {
        // The shells are the state directory's, which pages of no project show too. A
        // run's place is its project's.
        const project = url.searchParams.get("project");
        key += project ? "?project=" + project : "?basedir=";
      } else key += url.search;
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
