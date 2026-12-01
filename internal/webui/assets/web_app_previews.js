// Shared document-preview markup used by artifact and Table viewer panes.
"use strict";

function pdfPreviewMarkup(url, title, frameClass) {
  const safeURL = highlightEscape(url);
  const safeTitle = highlightEscape(title);
  const classes = "artifact-pdf-frame" + (frameClass ? " " + frameClass : "");
  return (
    '<iframe class="' +
    classes +
    '" src="' +
    safeURL +
    '" title="PDF preview: ' +
    safeTitle +
    '" loading="lazy"></iframe>' +
    '<p class="meta"><a href="' +
    safeURL +
    '" target="_blank" rel="noopener">Open PDF in a new tab</a></p>'
  );
}

// parseDelimited splits CSV or TSV text into rows of cells, honoring double
// quotes.
function parseDelimited(text, delimiter) {
  const rows = [];
  let row = [];
  let cell = "";
  let quoted = false;
  for (let index = 0; index < text.length; index++) {
    const character = text[index];
    if (quoted) {
      if (character === '"' && text[index + 1] === '"') {
        cell += '"';
        index++;
      } else if (character === '"') {
        quoted = false;
      } else {
        cell += character;
      }
    } else if (character === '"' && cell === "") {
      quoted = true;
    } else if (character === delimiter) {
      row.push(cell);
      cell = "";
    } else if (character === "\n") {
      row.push(cell.replace(/\r$/, ""));
      rows.push(row);
      row = [];
      cell = "";
    } else {
      cell += character;
    }
  }
  if (cell !== "" || row.length) {
    row.push(cell);
    rows.push(row);
  }
  return rows;
}
