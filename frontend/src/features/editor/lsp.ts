// Bridges Monaco's language-feature providers to gopls (via the Go
// backend). LSP positions are 0-based UTF-16 offsets; Monaco's are 1-based
// UTF-16 columns, so conversion is a simple ±1.
import { monaco } from "./monaco";
import { backend, type LspDiagnostic } from "../../services/backend";

type LspPos = { line: number; character: number };
type LspRange = { start: LspPos; end: LspPos };
type TextEdit = { range: LspRange; newText: string };

const toPos = (p: monaco.IPosition): LspPos => ({ line: p.lineNumber - 1, character: p.column - 1 });
export const toRange = (r: LspRange): monaco.IRange => ({
  startLineNumber: r.start.line + 1, startColumn: r.start.character + 1,
  endLineNumber: r.end.line + 1, endColumn: r.end.character + 1,
});
const toLspRange = (r: monaco.IRange): LspRange => ({
  start: { line: r.startLineNumber - 1, character: r.startColumn - 1 },
  end: { line: r.endLineNumber - 1, character: r.endColumn - 1 },
});

const K = monaco.languages.CompletionItemKind;
// LSP CompletionItemKind (1-based) -> Monaco
const kindMap: Record<number, monaco.languages.CompletionItemKind> = {
  1: K.Text, 2: K.Method, 3: K.Function, 4: K.Constructor, 5: K.Field, 6: K.Variable, 7: K.Class,
  8: K.Interface, 9: K.Module, 10: K.Property, 11: K.Unit, 12: K.Value, 13: K.Enum, 14: K.Keyword,
  15: K.Snippet, 16: K.Color, 17: K.File, 18: K.Reference, 19: K.Folder, 20: K.EnumMember,
  21: K.Constant, 22: K.Struct, 23: K.Event, 24: K.Operator, 25: K.TypeParameter,
};

function markdown(doc: unknown): monaco.IMarkdownString | string | undefined {
  if (!doc) return undefined;
  if (typeof doc === "string") return doc;
  const d = doc as { kind?: string; value?: string };
  if (d.value === undefined) return undefined;
  return d.kind === "markdown" ? { value: d.value } : d.value;
}

function edit(e: TextEdit): monaco.languages.TextEdit {
  return { range: toRange(e.range), text: e.newText };
}

interface LspCompletionItem {
  label: string; kind?: number; detail?: string; documentation?: unknown; sortText?: string;
  filterText?: string; insertText?: string; insertTextFormat?: number; preselect?: boolean;
  textEdit?: TextEdit; additionalTextEdits?: TextEdit[]; deprecated?: boolean; tags?: number[];
  command?: unknown; data?: unknown;
}

type MonacoItem = monaco.languages.CompletionItem & { _lsp?: LspCompletionItem };

export interface LspBridge {
  /** Flush pending document sync (call before relying on fresh analysis). */
  flush(): Promise<void>;
  /** Point gopls at another model (the newly active tab) and resync. */
  setModel(m: monaco.editor.ITextModel): void;
  /** Latest version sent to gopls. */
  version(): number;
  setEnabled(on: boolean): void;
  dispose(): void;
}

/**
 * Registers providers that serve the *active* model. gopls sees a single
 * document; switching tabs re-sends the new tab's text. Requests are only
 * sent while `enabled` is true (gopls ready); otherwise providers return
 * nothing and the editor keeps working as a plain code editor.
 */
export function attachLsp(initial: monaco.editor.ITextModel): LspBridge {
  let model = initial;
  let enabled = false;
  let version = 0;
  let timer: number | undefined;
  let inflight: Promise<void> = Promise.resolve();

  const sync = () => {
    timer = undefined;
    const text = model.getValue();
    inflight = backend.lspSync(text).then((v) => { version = v; }).catch(() => {});
    return inflight;
  };
  const flush = async () => {
    if (timer !== undefined) { clearTimeout(timer); await sync(); }
    await inflight;
  };
  const listen = (m: monaco.editor.ITextModel) => m.onDidChangeContent(() => {
    if (!enabled) return;
    clearTimeout(timer);
    timer = window.setTimeout(sync, 120);
  });
  let sub = listen(model);

  const request = async <T>(method: string, params: unknown, token?: monaco.CancellationToken): Promise<T | null> => {
    if (!enabled) return null;
    await flush();
    if (token?.isCancellationRequested) return null;
    try {
      return await backend.lspRequest<T>(method, params);
    } catch {
      return null; // gopls restarting or request cancelled: degrade quietly
    }
  };

  const owns = (m: monaco.editor.ITextModel) => m === model;
  const disposables: monaco.IDisposable[] = [{ dispose: () => sub.dispose() }];

  disposables.push(monaco.languages.registerCompletionItemProvider("go", {
    triggerCharacters: [".", '"', "/"],
    async provideCompletionItems(m, position, ctx, token) {
      if (!owns(m)) return { suggestions: [] };
      const res = await request<{ items?: LspCompletionItem[]; isIncomplete?: boolean } | LspCompletionItem[]>(
        "textDocument/completion",
        { position: toPos(position), context: { triggerKind: ctx.triggerKind + 1, triggerCharacter: ctx.triggerCharacter } },
        token,
      );
      if (!res) return { suggestions: [] };
      const items = Array.isArray(res) ? res : res.items ?? [];
      const word = m.getWordUntilPosition(position);
      const fallback: monaco.IRange = { startLineNumber: position.lineNumber, endLineNumber: position.lineNumber, startColumn: word.startColumn, endColumn: word.endColumn };
      const suggestions: MonacoItem[] = items.map((it) => ({
        label: it.label,
        kind: kindMap[it.kind ?? 1] ?? K.Text,
        detail: it.detail,
        documentation: markdown(it.documentation),
        sortText: it.sortText,
        filterText: it.filterText,
        preselect: it.preselect,
        insertText: it.textEdit?.newText ?? it.insertText ?? it.label,
        insertTextRules: it.insertTextFormat === 2 ? monaco.languages.CompletionItemInsertTextRule.InsertAsSnippet : undefined,
        range: it.textEdit ? toRange(it.textEdit.range) : fallback,
        additionalTextEdits: it.additionalTextEdits?.map(edit),
        tags: it.deprecated || it.tags?.includes(1) ? [monaco.languages.CompletionItemTag.Deprecated] : undefined,
        _lsp: it,
      }));
      return { suggestions, incomplete: !Array.isArray(res) && res.isIncomplete };
    },
    async resolveCompletionItem(item: MonacoItem, token) {
      if (!item._lsp || (item.documentation && item.additionalTextEdits)) return item;
      const r = await request<LspCompletionItem>("completionItem/resolve", item._lsp, token);
      if (!r) return item;
      item.documentation = markdown(r.documentation) ?? item.documentation;
      item.detail = r.detail ?? item.detail;
      if (r.additionalTextEdits) item.additionalTextEdits = r.additionalTextEdits.map(edit);
      return item;
    },
  }));

  disposables.push(monaco.languages.registerHoverProvider("go", {
    async provideHover(m, position, token) {
      if (!owns(m)) return null;
      const r = await request<{ contents: unknown; range?: LspRange }>("textDocument/hover", { position: toPos(position) }, token);
      if (!r?.contents) return null;
      const list = Array.isArray(r.contents) ? r.contents : [r.contents];
      const contents = list.map((c) => {
        const md = markdown(c);
        return typeof md === "string" ? { value: md } : md!;
      }).filter(Boolean);
      return { contents, range: r.range ? toRange(r.range) : undefined };
    },
  }));

  disposables.push(monaco.languages.registerSignatureHelpProvider("go", {
    signatureHelpTriggerCharacters: ["(", ","],
    signatureHelpRetriggerCharacters: [")"],
    async provideSignatureHelp(m, position, token, ctx) {
      if (!owns(m)) return null;
      const r = await request<{
        signatures: { label: string; documentation?: unknown; parameters?: { label: string | [number, number]; documentation?: unknown }[]; activeParameter?: number }[];
        activeSignature?: number; activeParameter?: number;
      }>("textDocument/signatureHelp", {
        position: toPos(position),
        context: { triggerKind: ctx.triggerKind, triggerCharacter: ctx.triggerCharacter, isRetrigger: ctx.isRetrigger },
      }, token);
      if (!r?.signatures?.length) return null;
      return {
        value: {
          signatures: r.signatures.map((s) => ({
            label: s.label,
            documentation: markdown(s.documentation),
            parameters: (s.parameters ?? []).map((p) => ({ label: p.label, documentation: markdown(p.documentation) })),
            activeParameter: s.activeParameter,
          })),
          activeSignature: r.activeSignature ?? 0,
          activeParameter: r.activeParameter ?? 0,
        },
        dispose() {},
      };
    },
  }));

  const sameDocument = (uri: string) => uri.endsWith("/lsp-workspace/main.go");

  disposables.push(monaco.languages.registerDefinitionProvider("go", {
    async provideDefinition(m, position, token) {
      if (!owns(m)) return null;
      const r = await request<{ uri: string; range: LspRange } | { uri: string; range: LspRange }[]>(
        "textDocument/definition", { position: toPos(position) }, token);
      if (!r) return null;
      const locs = (Array.isArray(r) ? r : [r]).filter((l) => sameDocument(l.uri));
      return locs.map((l) => ({ uri: m.uri, range: toRange(l.range) }));
    },
  }));

  disposables.push(monaco.languages.registerDocumentHighlightProvider("go", {
    async provideDocumentHighlights(m, position, token) {
      if (!owns(m)) return null;
      const r = await request<{ range: LspRange; kind?: number }[]>("textDocument/documentHighlight", { position: toPos(position) }, token);
      return (r ?? []).map((h) => ({ range: toRange(h.range), kind: (h.kind ?? 1) - 1 }));
    },
  }));

  disposables.push(monaco.languages.registerCodeActionProvider("go", {
    async provideCodeActions(m, range, ctx, token) {
      if (!owns(m)) return { actions: [], dispose() {} };
      const diagnostics = ctx.markers.filter((mk) => mk.source !== "go build" && mk.source !== "gofmt").map((mk) => ({
        range: toLspRange(mk), message: mk.message, severity: mk.severity === monaco.MarkerSeverity.Error ? 1 : 2,
        source: mk.source, code: typeof mk.code === "string" ? mk.code : mk.code?.value,
      }));
      const r = await request<{
        title: string; kind?: string; isPreferred?: boolean;
        edit?: { changes?: Record<string, TextEdit[]>; documentChanges?: { textDocument: { uri: string }; edits: TextEdit[] }[] };
      }[]>("textDocument/codeAction", { range: toLspRange(range), context: { diagnostics, only: ["quickfix", "source.organizeImports"] } }, token);
      const actions: monaco.languages.CodeAction[] = [];
      for (const a of r ?? []) {
        const edits: TextEdit[] = [];
        for (const [uri, es] of Object.entries(a.edit?.changes ?? {})) if (sameDocument(uri)) edits.push(...es);
        for (const dc of a.edit?.documentChanges ?? []) if (sameDocument(dc.textDocument.uri)) edits.push(...dc.edits);
        if (!edits.length) continue; // command-only actions are not supported
        actions.push({
          title: a.title, kind: a.kind, isPreferred: a.isPreferred,
          edit: { edits: edits.map((e) => ({ resource: m.uri, textEdit: edit(e), versionId: m.getVersionId() })) },
        });
      }
      return { actions, dispose() {} };
    },
  }));

  return {
    flush,
    version: () => version,
    setModel(m: monaco.editor.ITextModel) {
      if (m === model) return;
      clearTimeout(timer);
      timer = undefined;
      sub.dispose();
      if (!model.isDisposed()) monaco.editor.setModelMarkers(model, "gopls", []);
      model = m;
      sub = listen(m);
      if (enabled) sync();
    },
    setEnabled(on: boolean) {
      if (on && !enabled) { enabled = true; sync(); }
      if (!on) { enabled = false; monaco.editor.setModelMarkers(model, "gopls", []); }
    },
    dispose() { disposables.forEach((d) => d.dispose()); },
  };
}

export function toMarkers(diags: LspDiagnostic[]): monaco.editor.IMarkerData[] {
  return diags.map((d) => ({
    ...toRange(d.range),
    message: d.message,
    source: d.source,
    code: d.code !== undefined ? String(d.code) : undefined,
    severity: d.severity === 1 ? monaco.MarkerSeverity.Error
      : d.severity === 2 ? monaco.MarkerSeverity.Warning
      : d.severity === 3 ? monaco.MarkerSeverity.Info : monaco.MarkerSeverity.Hint,
  }));
}
