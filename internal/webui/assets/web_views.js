// Opening the Table viewer, launched apps, and ports in tabs of the page at /_views/
// (view_tabs.js). A page not in it goes there, taking itself along as its first tab. A
// live page has the choice in Settings; one without it, such as a static export or the
// terminal's own window, opens browser tabs as links do.
(() => {
  const placeKey = "rotari-open-views";
  const choice = () => document.getElementById("views-choice");
  const views = () => {
    try {
      return (window.parent !== window && window.parent.rotariViews) || null;
    } catch {
      return null;
    }
  };
  const inBrowserTabs = () => {
    try {
      return localStorage.getItem(placeKey) === "browser";
    } catch {
      return false;
    }
  };
  // A page opened from disk may not look into another, so its views are browser tabs.
  window.opensViewTabs = () =>
    Boolean(choice()) && !inBrowserTabs() && location.protocol !== "file:";
  // A static demo is not at the root of its server.
  const root = () =>
    typeof window.staticRootPath === "function"
      ? window.staticRootPath().replace(/\/$/, "")
      : "";
  // openViewTab opens a view of this server in a tab, and says whether it did.
  window.openViewTab = (href, name) => {
    if (!window.opensViewTabs()) return false;
    const outer = views();
    if (outer) return outer.open({ href, name });
    location.assign(
      root() +
        "/_views/#" +
        new URLSearchParams({
          page: location.pathname + location.search + location.hash,
          open: href,
          name,
        }),
    );
    return true;
  };
  // Links to views name them in data-view. A click with a modifier stays the browser's.
  document.addEventListener(
    "click",
    (event) => {
      if (
        event.button !== 0 ||
        event.metaKey ||
        event.ctrlKey ||
        event.shiftKey ||
        event.altKey
      )
        return;
      const link = event.target.closest?.("a[data-view]");
      if (link && window.openViewTab(link.href, link.dataset.view))
        event.preventDefault();
    },
    true,
  );

  // openWindowFromPage opens a window that keeps its opener when the page in the tab, or
  // the page of tabs, reloads.
  window.openWindowFromPage = (address, name, features) => {
    if (!views()) return window.open(address, name, features);
    const detail = { address, name, features, opened: null };
    window.parent.dispatchEvent(
      new CustomEvent("rotari-open-window", { detail }),
    );
    return detail.opened;
  };
  // openerPage is the rotari page a window was opened from, which may be in a tab.
  window.openerPage = () => {
    const { opener } = window;
    try {
      return opener?.rotariViews?.page() || opener;
    } catch {
      return opener;
    }
  };

  document.addEventListener("DOMContentLoaded", () => {
    const select = choice();
    if (!select) return;
    select.value = inBrowserTabs() ? "browser" : "tabs";
    select.addEventListener("change", () => {
      try {
        localStorage.setItem(placeKey, select.value);
      } catch (error) {
        select.value = inBrowserTabs() ? "browser" : "tabs";
        window.showEditorNote("The choice was not kept: " + error.message);
      }
    });
  });
})();
