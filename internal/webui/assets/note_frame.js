// Runs first in every HTML page of a note's document, whose sandbox gives the
// page an origin of its own (note_documents.go).
(() => {
  // That origin has no storage, and reading it throws, which stops the scripts
  // of many site generators. They get one that lasts as long as the page.
  for (const name of ["localStorage", "sessionStorage"]) {
    try {
      window[name].length;
    } catch {
      const values = new Map();
      Object.defineProperty(window, name, {
        value: {
          getItem: (key) => values.get(String(key)) ?? null,
          setItem: (key, value) => void values.set(String(key), String(value)),
          removeItem: (key) => void values.delete(String(key)),
          clear: () => values.clear(),
          key: (index) => [...values.keys()][index] ?? null,
          get length() {
            return values.size;
          },
        },
      });
    }
  }
  if (window.parent === window) return;
  // The document's files are under /_note_files/TICKET/.
  const base =
    location.origin + location.pathname.split("/").slice(0, 3).join("/") + "/";
  const tell = (message) => window.parent.postMessage(message, "*");
  tell({ rotariNote: "shown", url: location.href });
  // The frame may show only the document's pages, so the page around it opens
  // every other link.
  addEventListener("click", (event) => {
    const link =
      event.target instanceof Element && event.target.closest("a[href]");
    if (!link || event.defaultPrevented || event.button !== 0) return;
    if (link.hasAttribute("download")) return;
    const url = new URL(link.href, document.baseURI);
    if (url.protocol !== "http:" && url.protocol !== "https:") return;
    const page = /(\/|\.html?)$/i.test(url.pathname);
    if (url.href.startsWith(base) && page) {
      // A new tab would show the page without its note around it.
      if (link.target && link.target !== "_self") link.target = "_self";
      return;
    }
    event.preventDefault();
    tell({ rotariNote: "open", url: url.href });
  });
})();
