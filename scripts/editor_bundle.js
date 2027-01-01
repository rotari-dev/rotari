// What the Table viewer's editor (internal/webui/assets/table_view_editor.js) uses of
// CodeMirror, bundled by scripts/build_editor.js as window.CodeMirrorBundle. Only names
// are listed here; how they are used is in that file, which needs no rebuild.
export { Compartment, EditorState, Text } from "@codemirror/state";
export {
  EditorView,
  crosshairCursor,
  drawSelection,
  dropCursor,
  highlightActiveLine,
  highlightActiveLineGutter,
  highlightSpecialChars,
  keymap,
  lineNumbers,
  rectangularSelection,
} from "@codemirror/view";
export {
  defaultKeymap,
  history,
  historyKeymap,
  indentWithTab,
} from "@codemirror/commands";
export {
  highlightSelectionMatches,
  openSearchPanel,
  search,
  searchKeymap,
} from "@codemirror/search";
export {
  HighlightStyle,
  StreamLanguage,
  bracketMatching,
  foldGutter,
  foldKeymap,
  indentOnInput,
  indentUnit,
  syntaxHighlighting,
} from "@codemirror/language";
export {
  acceptCompletion,
  autocompletion,
  closeBrackets,
  closeBracketsKeymap,
  closeCompletion,
  completeAnyWord,
  moveCompletionSelection,
  startCompletion,
} from "@codemirror/autocomplete";
export { unifiedMergeView } from "@codemirror/merge";
export { Vim, vim } from "@replit/codemirror-vim";
export { tags } from "@lezer/highlight";

// Languages with a parser of their own: folding, indenting, and comment keys follow the
// syntax. HTML, CSS, and JavaScript come with Markdown, whose code blocks use them.
export { cpp } from "@codemirror/lang-cpp";
export { css } from "@codemirror/lang-css";
export { html } from "@codemirror/lang-html";
export { javascript } from "@codemirror/lang-javascript";
export { json } from "@codemirror/lang-json";
export { markdown } from "@codemirror/lang-markdown";
export { python } from "@codemirror/lang-python";
export { yaml } from "@codemirror/lang-yaml";
// The rest have a tokenizer, a few KB each where a parser takes tens.
export { csharp, java, kotlin } from "@codemirror/legacy-modes/mode/clike";
export { diff } from "@codemirror/legacy-modes/mode/diff";
export { dockerFile } from "@codemirror/legacy-modes/mode/dockerfile";
export { go } from "@codemirror/legacy-modes/mode/go";
export { lua } from "@codemirror/legacy-modes/mode/lua";
export { perl } from "@codemirror/legacy-modes/mode/perl";
export { properties } from "@codemirror/legacy-modes/mode/properties";
export { r } from "@codemirror/legacy-modes/mode/r";
export { ruby } from "@codemirror/legacy-modes/mode/ruby";
export { rust } from "@codemirror/legacy-modes/mode/rust";
export { shell } from "@codemirror/legacy-modes/mode/shell";
export { standardSQL } from "@codemirror/legacy-modes/mode/sql";
export { swift } from "@codemirror/legacy-modes/mode/swift";
export { toml } from "@codemirror/legacy-modes/mode/toml";
export { xml } from "@codemirror/legacy-modes/mode/xml";
