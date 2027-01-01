"use strict";

// Bundles CodeMirror for the Table viewer's editor into internal/webui/assets/vendor/,
// with the licenses of every package the bundle holds.

const fs = require("fs");
const path = require("path");
const esbuild = require("esbuild");

const root = path.resolve(__dirname, "..");
const outputDir = path.join(root, "internal", "webui", "assets", "vendor");

const result = esbuild.buildSync({
  entryPoints: [path.join(__dirname, "editor_bundle.js")],
  absWorkingDir: root,
  bundle: true,
  minify: true,
  format: "iife",
  globalName: "CodeMirrorBundle",
  target: "es2022",
  legalComments: "none",
  charset: "ascii",
  metafile: true,
  write: false,
});

const packages = new Map();
for (const input of Object.keys(result.metafile.inputs)) {
  const match = input.match(/^(.*node_modules\/((?:@[^/]+\/)?[^/]+))\//);
  if (match) packages.set(match[2], path.join(root, match[1]));
}
const licenses = [...packages.keys()].sort().map((name) => {
  const dir = packages.get(name);
  const { version, license } = JSON.parse(
    fs.readFileSync(path.join(dir, "package.json"), "utf8"),
  );
  const file = fs.readdirSync(dir).find((entry) => /^licen[cs]e/i.test(entry));
  if (!file) throw new Error(`${name} has no license file`);
  const text = fs.readFileSync(path.join(dir, file), "utf8").trim();
  return `${name} ${version} (${license})\n\n${text}\n`;
});

fs.mkdirSync(outputDir, { recursive: true });
fs.writeFileSync(
  path.join(outputDir, "codemirror.min.js"),
  "/* CodeMirror and its packages; licenses in codemirror-license.txt */\n" +
    result.outputFiles[0].text,
);
fs.writeFileSync(
  path.join(outputDir, "codemirror-license.txt"),
  licenses.join("\n" + "-".repeat(72) + "\n\n"),
);
