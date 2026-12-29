// Add the Context7 chat button, which answers from this documentation.
// Context7 accepts questions only from the published site, so a local preview
// does not load it.
if (window.location.hostname === "rotari-dev.github.io") {
  const widget = document.createElement("script");
  widget.src = "https://context7.com/widget.js";
  widget.dataset.library = "/rotari-dev/rotari";
  widget.dataset.color = "#4051b5";
  widget.dataset.placeholder = "Ask about rotari...";
  widget.dataset.welcomeMessage =
    "Ask a question about using rotari. AI writes the answers, so check them " +
    "against the documentation. Your questions are sent to Context7, an " +
    "outside service: leave out passwords and other private information.";
  document.body.appendChild(widget);
}
