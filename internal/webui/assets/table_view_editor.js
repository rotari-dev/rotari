// The Table viewer's editor: one text file of a pane, in CodeMirror, which is loaded when
// the first file is edited. It knows the text of its file and nothing else of a project;
// Open in EDITOR is for more. It is offered where the server says so (the body's
// data-editing), which decides again at each request.
"use strict";

// The page runs only scripts that carry its nonce, which a loaded one takes from this one.
const editorNonce = document.currentScript ? document.currentScript.nonce : "";
const editorVimKey = "rotari-edit-vim";
const editorWrapKey = "rotari-edit-wrap";
// A file's indent is read from its first lines.
const indentSampleLines = 1000;

let editorLibrary = null;

function editingOffered() {
  return document.body.dataset.editing === "true";
}

// loadEditorLibrary answers window.CodeMirrorBundle, loading it once. A failed load is
// tried again by the next call.
function loadEditorLibrary() {
  if (!editorLibrary) {
    editorLibrary = new Promise((resolve, reject) => {
      const script = document.createElement("script");
      script.nonce = editorNonce;
      script.src = "codemirror.min.js";
      script.onload = () => resolve(window.CodeMirrorBundle);
      script.onerror = () => {
        script.remove();
        reject(new Error("the editor could not be loaded from the server"));
      };
      document.head.append(script);
    });
    editorLibrary.catch(() => (editorLibrary = null));
  }
  return editorLibrary;
}

function editorSetting(key) {
  try {
    return localStorage.getItem(key) === "on";
  } catch {
    return false;
  }
}

function keepEditorSetting(key, on) {
  try {
    localStorage.setItem(key, on ? "on" : "off");
  } catch {
    // Without storage the choice lasts as long as the editor.
  }
}

// editorLanguage is CodeMirror's language for a file name, or null for plain text.
function editorLanguage(cm, ref) {
  const name = ref.slice(ref.lastIndexOf("/") + 1).toLowerCase();
  const extension = name.slice(name.lastIndexOf(".") + 1);
  const tokens = (mode) => cm.StreamLanguage.define(mode);
  if (/^dockerfile/.test(name)) return tokens(cm.dockerFile);
  switch (extension) {
    case "py":
    case "pyi":
      return cm.python();
    case "json":
    case "jsonl":
    case "ipynb":
      return cm.json();
    case "yaml":
    case "yml":
      return cm.yaml();
    case "md":
    case "markdown":
    case "qmd":
      return cm.markdown();
    case "js":
    case "mjs":
    case "cjs":
    case "jsx":
      return cm.javascript({ jsx: true });
    case "ts":
      return cm.javascript({ typescript: true });
    case "tsx":
      return cm.javascript({ typescript: true, jsx: true });
    case "c":
    case "h":
    case "cc":
    case "cpp":
    case "cxx":
    case "hpp":
    case "cu":
      return cm.cpp();
    case "html":
    case "htm":
      return cm.html();
    case "css":
      return cm.css();
    case "sh":
    case "bash":
    case "zsh":
    case "sbatch":
    case "slurm":
      return tokens(cm.shell);
    case "toml":
      return tokens(cm.toml);
    case "ini":
    case "cfg":
    case "conf":
    case "properties":
      return tokens(cm.properties);
    case "diff":
    case "patch":
      return tokens(cm.diff);
    case "go":
      return tokens(cm.go);
    case "rs":
      return tokens(cm.rust);
    case "java":
      return tokens(cm.java);
    case "cs":
      return tokens(cm.csharp);
    case "kt":
    case "kts":
      return tokens(cm.kotlin);
    case "sql":
      return tokens(cm.standardSQL);
    case "xml":
      return tokens(cm.xml);
    case "lua":
      return tokens(cm.lua);
    case "pl":
      return tokens(cm.perl);
    case "r":
      return tokens(cm.r);
    case "rb":
      return tokens(cm.ruby);
    case "swift":
      return tokens(cm.swift);
    default:
      return null;
  }
}

// editorIndent is the indent a file uses: a tab, or the smallest step between its lines'
// leading spaces, of 2 to 8. A file without one gets its language's habit.
function editorIndent(text, ref) {
  let tabs = 0;
  let spaces = 0;
  let before = 0;
  const steps = new Map();
  for (const line of text.split("\n", indentSampleLines)) {
    if (!line.trim()) continue;
    if (line.startsWith("\t")) {
      tabs++;
      continue;
    }
    const lead = line.length - line.trimStart().length;
    if (lead) spaces++;
    const step = Math.abs(lead - before);
    if (step >= 2 && step <= 8) steps.set(step, (steps.get(step) || 0) + 1);
    before = lead;
  }
  if (tabs > spaces) return "\t";
  const common = [...steps].sort((a, b) => b[1] - a[1] || a[0] - b[0])[0];
  if (common) return " ".repeat(common[0]);
  if (/(^|\/)makefile$|\.(mk|go)$/i.test(ref)) return "\t";
  return /\.pyi?$/i.test(ref) ? "    " : "  ";
}

// editorLook is the Web UI's own colours, which follow its theme by themselves.
function editorLook(cm) {
  const { tags } = cm;
  const style = cm.HighlightStyle.define([
    {
      tag: [tags.keyword, tags.bool, tags.null, tags.modifier],
      color: "var(--c5)",
      fontWeight: "600",
    },
    {
      tag: [
        tags.typeName,
        tags.className,
        tags.tagName,
        tags.propertyName,
        tags.attributeName,
        tags.standard(tags.name),
        tags.definition(tags.variableName),
        tags.function(tags.variableName),
      ],
      color: "var(--link)",
    },
    {
      tag: [tags.string, tags.regexp, tags.inserted],
      color: "var(--s-ok)",
    },
    { tag: tags.deleted, color: "var(--s-bad)" },
    {
      tag: [tags.comment, tags.quote],
      color: "var(--muted)",
      fontStyle: "italic",
    },
    { tag: [tags.number, tags.atom], color: "var(--accent-text)" },
    { tag: tags.heading, color: "var(--link)", fontWeight: "600" },
    { tag: tags.strong, fontWeight: "600" },
    { tag: tags.emphasis, fontStyle: "italic" },
    { tag: [tags.link, tags.url], color: "var(--link)" },
  ]);
  const popup = {
    border: "1px solid var(--line)",
    backgroundColor: "var(--surface)",
    color: "var(--text)",
  };
  const theme = cm.EditorView.theme({
    "&": {
      height: "100%",
      fontSize: "12px",
      color: "var(--text)",
      backgroundColor: "var(--surface)",
    },
    "&.cm-focused": { outline: "none" },
    ".cm-scroller": { fontFamily: "var(--font-mono)", lineHeight: "1.5" },
    ".cm-content": { caretColor: "var(--text)" },
    ".cm-cursor, .cm-dropCursor": { borderLeftColor: "var(--text)" },
    "&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground":
      { backgroundColor: "var(--terminal-selection)" },
    ".cm-gutters": {
      backgroundColor: "var(--surface)",
      color: "var(--muted)",
      borderRight: "1px solid var(--line)",
    },
    ".cm-activeLine, .cm-activeLineGutter": {
      backgroundColor: "var(--highlight)",
    },
    ".cm-searchMatch, .cm-selectionMatch": {
      backgroundColor: "var(--match)",
    },
    ".cm-searchMatch-selected": { outline: "1px solid var(--focus)" },
    ".cm-panels": {
      backgroundColor: "var(--surface-2)",
      color: "var(--text)",
    },
    ".cm-textfield": popup,
    ".cm-button": { ...popup, backgroundImage: "none" },
    ".cm-tooltip": popup,
    ".cm-tooltip-autocomplete > ul > li[aria-selected]": {
      backgroundColor: "var(--highlight)",
      color: "var(--text)",
    },
    ".cm-foldPlaceholder": { ...popup, backgroundColor: "var(--surface-2)" },
    ".cm-changedLine": { backgroundColor: "var(--s-ok-bg)" },
    ".cm-deletedChunk": { backgroundColor: "var(--s-bad-bg)" },
  });
  return [theme, cm.syntaxHighlighting(style)];
}

// Vim's commands are shared by every editor of the page; these find the one they came from.
const vimEditors = new WeakMap();
let vimCommandsDefined = false;

function defineVimCommands(cm) {
  if (vimCommandsDefined) return;
  vimCommandsDefined = true;
  const command = (name, short, run) =>
    cm.Vim.defineEx(name, short, (adapter, params) => {
      const editor = vimEditors.get(adapter.cm6);
      const argument = (params.argString || "").trim();
      if (!editor) return;
      if (argument && argument !== "!") {
        editor.say(":" + name + " takes no file name here", true);
        return;
      }
      run(editor, argument === "!");
    });
  const saveAndLeave = async (editor) => {
    if (await editor.save()) editor.onDone(false);
  };
  command("write", "w", (editor) => editor.save());
  command("quit", "q", (editor, force) => editor.onDone(force));
  command("wq", "wq", saveAndLeave);
  command("xit", "x", saveAndLeave);
}

// openEditor reads a file to edit it, and throws what the server refuses it for.
async function openEditor(media, options) {
  const address = apiURL(
    "api/edit",
    { ref: media.ref, base: media.base || undefined },
    media.source,
  );
  const [cm, file] = await Promise.all([
    loadEditorLibrary(),
    fetchJSON(address),
  ]);
  return new FileEditor(cm, media, address, file, options);
}

// FileEditor is the editor of one file. options has line, the first line to show;
// onDone(force), called to leave it; onChange, when whether it is unsaved may have
// changed; and onSaved.
class FileEditor {
  constructor(cm, media, address, file, options) {
    this.cm = cm;
    this.address = address;
    this.name = media.ref.slice(media.ref.lastIndexOf("/") + 1);
    this.onDone = options.onDone;
    this.onChange = options.onChange;
    this.onSaved = options.onSaved;
    // base is the contents last read or saved, which a save may replace.
    this.base = { text: this.textOf(file.text), hash: file.hash };
    // disk is the file as it is after another program changed it, until that is settled.
    this.disk = null;
    this.saving = null;
    this.changed = false;
    this.comparing = false;
    this.scrollTop = 0;
    this.vim = new cm.Compartment();
    this.wrap = new cm.Compartment();
    this.changes = new cm.Compartment();
    this.vimOn = editorSetting(editorVimKey);
    this.wrapOn = editorSetting(editorWrapKey);

    const button = (label, title, onclick) =>
      el("button", { type: "button", title, onclick }, label);
    this.saveButton = button("Save", "Save (Ctrl+S or Cmd+S)", () =>
      this.save(),
    );
    this.changesButton = button(
      "Show changes",
      "Compare with the saved file",
      () => this.compare(!this.comparing),
    );
    this.wrapButton = button("Wrap lines", "Wrap long lines", () =>
      this.setWrap(!this.wrapOn),
    );
    this.vimButton = button("Vim", "Vim keys; :w saves and :q leaves", () =>
      this.setVim(!this.vimOn),
    );
    this.status = el("span", { className: "tv-editor-status", role: "status" });
    this.notice = el("div", { className: "tv-editor-notice", role: "alert" });
    this.notice.hidden = true;
    this.host = el("div", { className: "tv-editor-host" });
    // The page's keys move the table's rows and directories; these are the editor's.
    this.host.addEventListener("keydown", (event) => event.stopPropagation());
    // Before the editor sees the key, so that Vim's keys leave it alone.
    this.host.addEventListener(
      "keydown",
      (event) => {
        if (!(event.ctrlKey || event.metaKey) || event.altKey || event.shiftKey)
          return;
        if (event.key !== "s") return;
        event.preventDefault();
        event.stopPropagation();
        this.save();
      },
      true,
    );
    this.root = el(
      "div",
      { className: "tv-editor" },
      el(
        "div",
        { className: "tv-tab-title" },
        el("strong", {}, media.path || media.ref),
        this.saveButton,
        button("Done", "Return to reading", () => this.onDone(false)),
        this.changesButton,
        button("Find", "Find and replace (Ctrl+F or Cmd+F)", () =>
          cm.openSearchPanel(this.view),
        ),
        this.wrapButton,
        this.vimButton,
        el(
          "span",
          { className: "tv-muted" },
          [file.newline === "crlf" && "CRLF", file.bom && "BOM"]
            .filter(Boolean)
            .join(" · "),
        ),
        this.status,
      ),
      this.notice,
      this.host,
    );
    defineVimCommands(cm);
    this.view = new cm.EditorView({
      parent: this.host,
      state: cm.EditorState.create({
        doc: this.base.text,
        extensions: this.extensions(media, file.text),
      }),
    });
    vimEditors.set(this.view, this);
    this.view.scrollDOM.addEventListener("scroll", () => {
      if (this.root.isConnected) this.scrollTop = this.view.scrollDOM.scrollTop;
    });
    this.showLine(options.line || 1);
    this.renderState();
  }

  textOf(text) {
    return this.cm.Text.of(text.split("\n"));
  }

  extensions(media, text) {
    const cm = this.cm;
    const ref = media.language || media.ref;
    const indent = editorIndent(text, ref);
    const prose = /\.(md|markdown|qmd|txt)$/i.test(ref);
    return [
      // First, or an open completion would take Vim's Escape: CodeMirror handles every
      // keymap where the first of them stands.
      this.vim.of(this.vimOn ? cm.vim({ status: true }) : []),
      this.wrap.of(this.wrapOn ? cm.EditorView.lineWrapping : []),
      this.changes.of([]),
      cm.lineNumbers(),
      cm.foldGutter(),
      cm.highlightSpecialChars(),
      cm.history(),
      cm.drawSelection(),
      cm.dropCursor(),
      cm.EditorState.allowMultipleSelections.of(true),
      cm.rectangularSelection(),
      cm.crosshairCursor(),
      cm.indentUnit.of(indent),
      cm.EditorState.tabSize.of(indent === "\t" ? 4 : indent.length),
      cm.indentOnInput(),
      cm.bracketMatching(),
      cm.closeBrackets(),
      // Words of this file. Enter stays a line break: Tab takes a word.
      cm.autocompletion({
        override: [cm.completeAnyWord],
        activateOnTyping: !prose,
        defaultKeymap: false,
        icons: false,
      }),
      cm.highlightActiveLine(),
      cm.highlightActiveLineGutter(),
      cm.highlightSelectionMatches(),
      cm.search({ top: true }),
      cm.keymap.of([
        { key: "Ctrl-Space", run: cm.startCompletion },
        { key: "Escape", run: cm.closeCompletion },
        { key: "ArrowDown", run: cm.moveCompletionSelection(true) },
        { key: "ArrowUp", run: cm.moveCompletionSelection(false) },
        { key: "Tab", run: cm.acceptCompletion },
        ...cm.closeBracketsKeymap,
        ...cm.searchKeymap,
        ...cm.historyKeymap,
        ...cm.foldKeymap,
        ...cm.defaultKeymap,
        cm.indentWithTab,
      ]),
      editorLanguage(cm, ref) || [],
      editorLook(cm),
      cm.EditorView.contentAttributes.of({ "aria-label": "Edit " + this.name }),
      cm.EditorView.updateListener.of((update) => {
        if (update.docChanged) this.noteChange();
      }),
    ];
  }

  noteChange() {
    this.changed = !this.view.state.doc.eq(this.base.text);
    this.say("");
    this.renderState();
  }

  unsaved() {
    return this.changed;
  }

  say(message, failed) {
    this.status.textContent = message;
    this.status.classList.toggle("tv-editor-failed", !!failed);
  }

  renderState() {
    this.saveButton.disabled = !this.changed || !!this.saving;
    this.changesButton.setAttribute("aria-pressed", String(this.comparing));
    this.wrapButton.setAttribute("aria-pressed", String(this.wrapOn));
    this.vimButton.setAttribute("aria-pressed", String(this.vimOn));
    this.onChange();
  }

  setVim(on) {
    this.vimOn = on;
    keepEditorSetting(editorVimKey, on);
    this.view.dispatch({
      effects: this.vim.reconfigure(on ? this.cm.vim({ status: true }) : []),
    });
    this.renderState();
    this.view.focus();
  }

  setWrap(on) {
    this.wrapOn = on;
    keepEditorSetting(editorWrapKey, on);
    this.view.dispatch({
      effects: this.wrap.reconfigure(on ? this.cm.EditorView.lineWrapping : []),
    });
    this.renderState();
    this.view.focus();
  }

  // compare shows or hides what differs from the saved file: the one on disk now, once
  // another program is known to have changed it.
  compare(on) {
    this.comparing = on;
    this.view.dispatch({
      effects: this.changes.reconfigure(
        on
          ? this.cm.unifiedMergeView({
              original: (this.disk || this.base).text,
              diffConfig: { scanLimit: 500, timeout: 500 },
              mergeControls: (type, action) =>
                type === "reject"
                  ? el(
                      "button",
                      { type: "button", name: "reject", onmousedown: action },
                      "Revert",
                    )
                  : el("span", {}),
            })
          : [],
      ),
    });
    this.renderState();
  }

  // save writes the text over the contents last read, and answers whether the file now
  // holds it. Typing goes on meanwhile.
  save() {
    if (this.saving) return this.saving;
    if (!this.changed) {
      this.say("No changes to save");
      return Promise.resolve(true);
    }
    this.saving = this.write().finally(() => {
      this.saving = null;
      this.renderState();
    });
    this.say("Saving…");
    this.renderState();
    return this.saving;
  }

  async write() {
    const text = this.view.state.doc;
    try {
      const response = await fetch(this.address, {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          text: text.sliceString(0, text.length, "\n"),
          hash: this.base.hash,
        }),
      });
      const body = await response.text();
      if (response.status === 409) {
        await this.findConflict();
        return false;
      }
      if (!response.ok)
        throw new Error(body.trim() || "HTTP " + response.status);
      this.settle({ text, hash: JSON.parse(body).hash });
      this.say("Saved " + new Date().toLocaleTimeString());
      this.onSaved();
      return true;
    } catch (error) {
      this.say("Not saved: " + error.message, true);
      return false;
    }
  }

  // settle makes contents of the file what the text is compared with.
  settle(base) {
    this.base = base;
    this.disk = null;
    this.notice.hidden = true;
    this.changed = !this.view.state.doc.eq(base.text);
    if (this.comparing) this.compare(true);
  }

  // findConflict reads what another program wrote, and asks what to do with it.
  async findConflict() {
    const file = await fetchJSON(this.address);
    this.disk = { text: this.textOf(file.text), hash: file.hash };
    this.say("Not saved", true);
    const choice = (label, title, onclick) =>
      el("button", { type: "button", title, onclick }, label);
    setChildren(
      this.notice,
      el(
        "span",
        {},
        this.name + " was changed by something else since you opened it.",
      ),
      choice("Show changes", "Compare your text with the file as it is", () =>
        this.compare(true),
      ),
      choice("Reload", "Take the file as it is and drop your changes", () => {
        if (!confirm("Drop your changes to " + this.name + "?")) return;
        const disk = this.disk;
        this.view.dispatch({
          changes: {
            from: 0,
            to: this.view.state.doc.length,
            insert: disk.text,
          },
        });
        this.settle(disk);
        this.say("Reloaded");
        this.renderState();
      }),
      choice("Overwrite", "Save your text in place of the file", () => {
        this.settle(this.disk);
        this.save();
      }),
    );
    this.notice.hidden = false;
    if (this.comparing) this.compare(true);
  }

  // topLine is the number of the first line in view.
  topLine() {
    const block = this.view.lineBlockAtHeight(this.view.scrollDOM.scrollTop);
    return this.view.state.doc.lineAt(block.from).number;
  }

  showLine(number) {
    const doc = this.view.state.doc;
    const line = doc.line(Math.min(Math.max(1, number), doc.lines));
    this.view.dispatch({
      selection: { anchor: line.from },
      effects: this.cm.EditorView.scrollIntoView(line.from, { y: "start" }),
    });
  }

  // redraw puts back the scroll position, which an element loses when it is moved.
  redraw() {
    this.view.scrollDOM.scrollTop = this.scrollTop;
    this.view.requestMeasure();
  }

  focus() {
    this.view.focus();
  }

  destroy() {
    this.view.destroy();
    this.root.remove();
  }
}

// unsavedNames are the files among tabs with text that is not saved.
function unsavedNames(tabs) {
  return tabs
    .map((tab) => tabViews.get(tab.id))
    .filter((view) => view && view.unsaved())
    .map((view) => view.editor.name);
}

// mayDiscard asks before the unsaved text of any of tabs is dropped.
function mayDiscard(tabs) {
  const names = unsavedNames(tabs);
  return (
    !names.length ||
    confirm("Drop the unsaved changes to " + names.join(", ") + "?")
  );
}

// markUnsaved marks the tabs of files with unsaved text.
function markUnsaved() {
  tabViews.forEach((view, id) => {
    const tab = document.querySelector('.tv-tab[data-tab="' + id + '"]');
    if (tab) tab.classList.toggle("tv-tab-unsaved", view.unsaved());
  });
}

// Closing the page, or its tab among the Web UI's views, asks too.
window.addEventListener("beforeunload", (event) => {
  if ([...tabViews.values()].some((view) => view.unsaved()))
    event.preventDefault();
});
