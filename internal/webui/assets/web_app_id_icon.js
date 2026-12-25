// Identicons, for the application pages and the Recent jobs page.
// idIconHTML is a small identicon for a basedir, project, or run: a mirrored
// 5x5 pattern and a hue, both fixed by a hash of kind and parts, inside a
// shape that says which kind it is (square, circle, hexagon). A basedir's
// parts are its key (basedirIconKey); a project's are its basedir's key and
// its name, and a run's those and its ID, so that same-named projects or runs
// in other basedirs or projects look different. Go's idIconHTML (id_icon.go)
// draws the same markup for the pages the server renders.
const idIconCache = new Map();
const idIconOutlines = {
  basedir: '<rect x="0.5" y="0.5" width="17" height="17" rx="3.5"',
  project: '<circle cx="9" cy="9" r="8.5"',
  run: '<path d="M9 0.5 16.4 4.75V13.25L9 17.5 1.6 13.25V4.75z"',
};
/** @param {string} kind @param {...string} parts */
function idIconHTML(kind, ...parts) {
  const key = kind + "\u0000" + parts.join("\u0000");
  const cached = idIconCache.get(key);
  if (cached) return cached;
  let hash = 0x811c9dc5;
  for (const char of key) {
    hash ^= char.codePointAt(0);
    hash = Math.imul(hash, 0x01000193) >>> 0;
  }
  hash ^= hash >>> 15;
  hash = Math.imul(hash, 0x2c1b3c6d) >>> 0;
  hash = (hash ^ (hash >>> 12)) >>> 0;
  let cells = "";
  for (let row = 0; row < 5; row++)
    for (let col = 0; col < 3; col++)
      if ((hash >>> (9 + row * 3 + col)) & 1)
        for (const x of col === 2 ? [2] : [col, 4 - col])
          cells += "M" + (4 + x * 2) + " " + (4 + row * 2) + "h2v2h-2z";
  const html =
    '<svg class="id-icon id-icon-' +
    kind +
    '" style="--id-hue: ' +
    (hash % 360) +
    '" viewBox="0 0 18 18" aria-hidden="true">' +
    idIconOutlines[kind] +
    ' fill="currentColor" fill-opacity="0.18" stroke="currentColor"/><path d="' +
    cells +
    '" fill="currentColor"/></svg>';
  idIconCache.set(key, html);
  return html;
}
// basedirIconKey is the part that names a basedir in identicons: its path,
// or its ID when the path is unknown.
function basedirIconKey(entry) {
  return entry ? entry.path || entry.id || "" : "";
}
