import { monaco } from "./monaco";
import { attachLsp, toMarkers, type LspBridge } from "./lsp";
import { backend, type LspDiagnostic, type Settings } from "../../services/backend";

export interface EditorCallbacks {
  /** Content of tab `id` changed. */
  onChange(id: string, code: string): void;
  onCursor(line: number, column: number): void;
  onCommand(id: string): void;
}

/**
 * Thin wrapper over the Monaco instance; the rest of the app never imports
 * monaco directly. Each tab has its own model (own undo stack); the editor
 * shows one at a time and remembers each tab's view state (cursor, scroll,
 * folding) while the app runs.
 */
export class Editor {
  readonly instance: monaco.editor.IStandaloneCodeEditor;
  readonly lsp: LspBridge;
  private models = new Map<string, monaco.editor.ITextModel>();
  private viewStates = new Map<string, monaco.editor.ICodeEditorViewState | null>();
  private activeId = "";
  private suppress = false;
  private settings: Settings;

  constructor(host: HTMLElement, first: { id: string; code: string }, settings: Settings, private cb: EditorCallbacks) {
    this.settings = settings;
    const model = this.createModel(first.id, first.code);
    this.activeId = first.id;
    this.instance = monaco.editor.create(host, {
      model,
      theme: settings.theme,
      automaticLayout: true,
      fontFamily: "'JetBrains Mono Variable', 'JetBrains Mono', monospace",
      fontLigatures: settings.ligatures,
      fontSize: settings.fontSize,
      lineHeight: 1.6,
      tabSize: settings.tabSize,
      insertSpaces: settings.insertSpaces,
      detectIndentation: false,
      wordWrap: settings.wordWrap ? "on" : "off",
      minimap: { enabled: settings.minimap, renderCharacters: false, scale: 1 },
      renderLineHighlight: "all",
      cursorBlinking: "phase",
      cursorSmoothCaretAnimation: "on",
      cursorWidth: 2,
      smoothScrolling: true,
      scrollBeyondLastLine: false,
      padding: { top: 14, bottom: 14 },
      bracketPairColorization: { enabled: true, independentColorPoolPerBracketType: false },
      guides: { indentation: true, bracketPairs: false, highlightActiveIndentation: true },
      autoClosingBrackets: "languageDefined",
      autoClosingQuotes: "languageDefined",
      autoIndent: "full",
      formatOnPaste: false,
      suggest: { showStatusBar: true, preview: true, snippetsPreventQuickSuggestions: false },
      quickSuggestions: { other: true, comments: false, strings: false },
      parameterHints: { enabled: true },
      hover: { delay: 350 },
      fixedOverflowWidgets: true,
      scrollbar: { verticalScrollbarSize: 10, horizontalScrollbarSize: 10, useShadows: false },
      overviewRulerBorder: false,
      stickyScroll: { enabled: false },
      unicodeHighlight: { ambiguousCharacters: false },
      ariaLabel: "Go source editor",
      contextmenu: true,
    });

    this.lsp = attachLsp(model);
    this.instance.onDidChangeCursorPosition((e) => cb.onCursor(e.position.lineNumber, e.position.column));

    // App shortcuts that must win over Monaco's defaults while the editor
    // has focus (Ctrl+Enter = "insert line below" in Monaco, etc.).
    const K = monaco.KeyCode, M = monaco.KeyMod;
    const bind = (keys: number, id: string) => this.instance.addCommand(keys, () => cb.onCommand(id));
    bind(M.CtrlCmd | K.Enter, "run");
    bind(M.CtrlCmd | M.Shift | K.Enter, "stop");
    bind(M.CtrlCmd | K.KeyS, "saveSnippet");
    bind(M.CtrlCmd | K.KeyN, "newExperiment");
    bind(M.CtrlCmd | K.Comma, "settings");
    bind(M.CtrlCmd | K.KeyB, "toggleSidebar");
    bind(M.CtrlCmd | M.Shift | K.KeyP, "palette");
    bind(M.CtrlCmd | K.KeyJ, "toggleConsole");
    bind(M.Shift | M.Alt | K.KeyF, "format");
    // Monaco's own command palette stays on F1.

    // Shift+Alt+F and the context menu "Format Document" both route here.
    monaco.languages.registerDocumentFormattingEditProvider("go", {
      provideDocumentFormattingEdits: async (m) => {
        const res = await backend.format(m.getValue());
        if (res.errors?.length || !res.changed) return [];
        return [{ range: m.getFullModelRange(), text: res.code }];
      },
    });
  }

  private createModel(id: string, code: string) {
    const m = monaco.editor.createModel(code, "go", monaco.Uri.parse(`file:///gos/${id}.go`));
    m.updateOptions({ tabSize: this.settings.tabSize, insertSpaces: this.settings.insertSpaces });
    m.onDidChangeContent(() => {
      if (!this.suppress) this.cb.onChange(id, m.getValue());
    });
    this.models.set(id, m);
    return m;
  }

  /** The model of the active tab. */
  get model(): monaco.editor.ITextModel { return this.models.get(this.activeId)!; }
  get active() { return this.activeId; }
  get code() { return this.model.getValue(); }
  has(id: string) { return this.models.has(id); }
  codeOf(id: string) { return this.models.get(id)?.getValue() ?? ""; }

  /**
   * Shows tab `id`, creating its model with `code` the first time. The view
   * state of the tab being left is kept for when the user comes back.
   */
  open(id: string, code: string, pos?: { line: number; column: number; scrollTop?: number }) {
    if (id === this.activeId && this.models.has(id)) return;
    if (this.models.has(this.activeId)) this.viewStates.set(this.activeId, this.instance.saveViewState());
    const m = this.models.get(id) ?? this.createModel(id, code);
    this.activeId = id;
    this.instance.setModel(m);
    const vs = this.viewStates.get(id);
    if (vs) this.instance.restoreViewState(vs);
    else if (pos) this.setCursor(pos.line, pos.column, pos.scrollTop);
    this.lsp.setModel(m);
  }

  /** Disposes the model of a closed tab. Never the active one. */
  close(id: string) {
    if (id === this.activeId) return;
    this.models.get(id)?.dispose();
    this.models.delete(id);
    this.viewStates.delete(id);
  }

  /** Replace the whole document as one undoable edit. */
  replace(code: string, opts: { silent?: boolean; resetUndo?: boolean } = {}) {
    this.suppress = Boolean(opts.silent);
    try {
      if (opts.resetUndo) {
        this.model.setValue(code);
      } else {
        this.instance.pushUndoStop();
        this.model.pushEditOperations([], [{ range: this.model.getFullModelRange(), text: code }], () => null);
        this.instance.pushUndoStop();
      }
    } finally {
      this.suppress = false;
    }
  }

  /** Apply formatted code while keeping the cursor near where it was. */
  applyFormatted(code: string) {
    const pos = this.instance.getPosition();
    const top = this.instance.getScrollTop();
    this.instance.executeEdits("gofmt", [{ range: this.model.getFullModelRange(), text: code }]);
    this.instance.pushUndoStop();
    if (pos) this.instance.setPosition(this.model.validatePosition(pos));
    this.instance.setScrollTop(top);
  }

  setCursor(line: number, column: number, scrollTop?: number) {
    const p = this.model.validatePosition({ lineNumber: line, column });
    this.instance.setPosition(p);
    if (scrollTop !== undefined) this.instance.setScrollTop(scrollTop);
    else this.instance.revealPositionInCenterIfOutsideViewport(p);
  }

  reveal(line: number, column: number) {
    this.setCursor(line, column);
    this.instance.revealLineInCenter(line);
    this.focus();
  }

  scrollTop() { return this.instance.getScrollTop(); }
  focus() { this.instance.focus(); }
  hasFocus() { return this.instance.hasTextFocus(); }
  find() { this.focus(); this.instance.getAction("actions.find")?.run(); }

  apply(s: Settings) {
    monaco.editor.setTheme(s.theme);
    this.instance.updateOptions({
      fontSize: s.fontSize, fontLigatures: s.ligatures,
      wordWrap: s.wordWrap ? "on" : "off", minimap: { enabled: s.minimap },
    });
    this.settings = s;
    for (const m of this.models.values()) m.updateOptions({ tabSize: s.tabSize, insertSpaces: s.insertSpaces });
  }

  setDiagnostics(d: LspDiagnostic[]) {
    monaco.editor.setModelMarkers(this.model, "gopls", toMarkers(d));
  }

  /** Markers from `go build` / gofmt output (used with or without gopls). */
  setBuildMarkers(items: { line: number; column: number; message: string }[], owner = "build") {
    monaco.editor.setModelMarkers(this.model, owner, items.map((i) => {
      const line = Math.min(Math.max(1, i.line), this.model.getLineCount());
      const col = Math.max(1, i.column || 1);
      const endCol = Math.max(col + 1, this.model.getLineMaxColumn(line));
      return {
        startLineNumber: line, startColumn: col, endLineNumber: line, endColumn: endCol,
        message: i.message, severity: monaco.MarkerSeverity.Error, source: owner === "build" ? "go build" : "gofmt",
      };
    }));
  }
}

/** Parses "./main.go:12:5: message" lines produced by the go command. */
export function parseCompilerErrors(out: string): { line: number; column: number; message: string }[] {
  const res: { line: number; column: number; message: string }[] = [];
  const re = /^(?:\.\/)?main\.go:(\d+)(?::(\d+))?:\s*(.*)$/gm;
  for (let m; (m = re.exec(out)); ) res.push({ line: +m[1], column: m[2] ? +m[2] : 1, message: m[3] });
  return res;
}
