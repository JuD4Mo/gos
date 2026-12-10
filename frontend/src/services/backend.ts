// Typed bridge to the Go backend. Wails exposes bound methods on
// window.go.<package>.<Struct> and its runtime on window.runtime; this
// module is the only place in the frontend that touches either.

export type Status =
  | "idle" | "compiling" | "running" | "success" | "compilation_error"
  | "runtime_error" | "cancelled" | "timeout" | "output_limit" | "internal_error";

export type Stream = "stdout" | "stderr" | "compiler" | "system" | "stdin";

export interface ExecResult {
  executionId: string; name: string; code: string; status: Status;
  exitCode?: number; startedAt: string; compileMs: number; runMs: number;
  stdout: string; stderr: string; compiler: string; truncated: boolean;
  message?: string; goVersion: string; race: boolean;
}

export interface ExecEvent {
  executionId: string; seq: number; type: "status" | "output" | "result";
  stream?: Stream; data?: string; status?: Status; time: string; result?: ExecResult;
}

export interface Settings {
  learnHarness: boolean;
  schemaVersion: number; theme: string;
  fontSize: number; tabSize: number; insertSpaces: boolean; wordWrap: boolean; minimap: boolean; ligatures: boolean;
  zoom: number;
  goBinary: string; goplsBinary: string; enforceStdlib: boolean; raceDetector: boolean;
  compileTimeoutSec: number; runTimeoutSec: number; maxOutputKiB: number;
  historyEnabled: boolean; historyMaxEntries: number; historyMaxAgeDays: number;
  formatOnRun: boolean; autosave: boolean; autosaveDelayMs: number;
}

export interface Layout {
  sidebarCollapsed: boolean; sidebarWidth: number; consoleRatio: number;
  consoleCollapsed: boolean; activeView: string;
}

export type OriginKind = "scratch" | "snippet" | "example" | "history";
export interface Origin { kind: OriginKind | string; ref?: string }

export interface ExerciseDraft {
  id: string; mode: "lesson" | "practice"; statement: string; starterCode: string;
  code: string; baseline: string; thinking: string; closed: boolean;
}

/** An open editor tab (its code lives in the editor model). */
export interface Tab {
  id: string; name: string; origin: Origin;
  cursor: { line: number; column: number }; scrollTop: number;
  /** Code as loaded or last saved as a snippet; differs from it = dirty. */
  baseline: string;
}

export interface WorkspaceState {
  schemaVersion: number; tabs: Tab[]; active: string; layout: Layout;
  welcomeSeen: boolean; savedAt?: string;
}

export interface SDK {
  path: string; version: string; goroot: string; gopath: string; goos: string; goarch: string;
  cgo: boolean; supported: boolean; problem?: string;
}
export interface SDKInfo { found: boolean; sdk: SDK; error?: string }

export type LSPState = "unavailable" | "starting" | "ready" | "restarting" | "failed" | "stopped";
export interface LSPStatus { state: LSPState; version?: string; path?: string; message?: string }

export interface Bootstrap {
  version: string; platform: string;
  session: { tabs: (Tab & { code: string })[]; state: WorkspaceState; warning?: string };
  settings: Settings; sdk: SDKInfo; lsp: LSPStatus;
  paths: { config: string; data: string; state: string; cache: string };
  warnings: string[] | null;
}

export interface FormatError { message: string; line: number; column: number }
export interface FormatResult { code: string; changed: boolean; errors: FormatError[] | null }

export interface SnippetMeta {
  id: string; name: string; description: string; category: string; tags: string[];
  createdAt: string; updatedAt: string;
}
export interface Snippet extends SnippetMeta { code: string }
export interface SnippetSummary extends SnippetMeta { preview: string }
export interface SnippetInput { name: string; description: string; category: string; tags: string[]; code: string }
export interface SnippetQuery { text: string; category: string; tag: string; sort: string }

export interface HistorySummary {
  id: string; name: string; startedAt: string; status: Status; exitCode?: number;
  compileMs: number; runMs: number; truncated: boolean; preview: string; goVersion: string;
}
export interface HistoryEntry extends HistorySummary {
  code: string; stdout: string; stderr: string; compiler: string; message: string;
}

export interface Example {
  id: string; category: string; title: string; concept: string;
  level: "beginner" | "intermediate" | "advanced";
  outcome: "success" | "deadlock" | "panic" | "race" | "leak";
  problematic: boolean; summary: string; expected: string; code: string;
}
export interface Category { id: string; title: string; blurb: string; examples: Example[] }

export interface Diagnostics { version: number; diagnostics: LspDiagnostic[] | null }
export interface LspDiagnostic {
  range: { start: { line: number; character: number }; end: { line: number; character: number } };
  severity?: number; message: string; source?: string; code?: string | number;
}

declare global {
  interface Window {
    go?: { desktop: { App: Record<string, (...args: any[]) => Promise<any>> } };
    runtime?: {
      EventsOn(name: string, cb: (...data: any[]) => void): () => void;
      EventsOff(name: string): void;
      WindowSetTitle(title: string): void;
      BrowserOpenURL(url: string): void;
      Quit(): void;
    };
  }
}

function call<T>(method: string, ...args: unknown[]): Promise<T> {
  const fn = window.go?.desktop?.App?.[method];
  if (!fn) return Promise.reject(new Error(`Backend method ${method} is not available (is Go's running inside Wails?)`));
  return fn(...args) as Promise<T>;
}

export const backend = {
  available: () => Boolean(window.go?.desktop?.App),

  bootstrap: () => call<Bootstrap>("Bootstrap"),
  startLanguageServer: (code: string) => call<void>("StartLanguageServer", code),
  redetectSDK: () => call<SDKInfo>("RedetectSDK"),
  installGopls: () => call<string>("InstallGopls"),

  run: (name: string, code: string) => call<string>("Run", { name, code }),
  stop: (id: string) => call<void>("Stop", id),
  sendStdin: (id: string, text: string) => call<void>("SendStdin", id, text),
  closeStdin: (id: string) => call<void>("CloseStdin", id),
  format: (code: string) => call<FormatResult>("Format", code),

  saveTab: (id: string, code: string) => call<void>("SaveTab", id, code),
  saveState: (st: WorkspaceState) => call<void>("SaveState", st),
  takeLearnHarness: () => call<ExerciseDraft | null>("TakeLearnHarness"),
  readExercise: (id: string) => call<ExerciseDraft>("ReadExercise", id),
  saveExercise: (id: string, code: string) => call<void>("SaveExercise", id, code),
  discardExercise: (id: string) => call<ExerciseDraft>("DiscardExercise", id),
  submitExercise: (id: string, code: string, thinking: string) => call<string>("SubmitExercise", id, code, thinking),
  flushDone: () => call<void>("FlushDone"),

  lspSync: (text: string) => call<number>("LSPSync", text),
  lspRequest: async <T>(method: string, params: unknown): Promise<T | null> => {
    const raw = await call<string>("LSPRequest", method, JSON.stringify(params));
    return raw ? (JSON.parse(raw) as T) : null;
  },
  lspStatus: () => call<LSPStatus>("LSPStatus"),
  lspRestart: () => call<void>("LSPRestart"),

  getSettings: () => call<Settings>("GetSettings"),
  saveSettings: (s: Settings) => call<Settings>("SaveSettings", s),
  resetSettings: () => call<Settings>("ResetSettings"),
  pickExecutable: (title: string) => call<string>("PickExecutable", title),

  listSnippets: (q: SnippetQuery) => call<SnippetSummary[]>("ListSnippets", q),
  getSnippet: (id: string) => call<Snippet>("GetSnippet", id),
  createSnippet: (i: SnippetInput) => call<Snippet>("CreateSnippet", i),
  updateSnippet: (id: string, i: SnippetInput) => call<Snippet>("UpdateSnippet", id, i),
  deleteSnippet: (id: string) => call<void>("DeleteSnippet", id),
  duplicateSnippet: (id: string) => call<Snippet>("DuplicateSnippet", id),
  snippetFacets: () => call<{ categories: string[]; tags: string[] }>("SnippetFacets"),
  importSnippets: () => call<Snippet[] | null>("ImportSnippets"),
  exportSnippet: (id: string) => call<string>("ExportSnippet", id),
  exportCode: (name: string, code: string) => call<string>("ExportCode", name, code),

  listHistory: () => call<HistorySummary[] | null>("ListHistory"),
  getHistory: (id: string) => call<HistoryEntry>("GetHistory", id),
  deleteHistory: (id: string) => call<void>("DeleteHistory", id),
  clearHistory: () => call<void>("ClearHistory"),

  learningCatalog: () => call<Category[]>("LearningCatalog"),
  deleteLocalData: () => call<void>("DeleteLocalData"),
  copyText: (text: string) => call<void>("CopyText", text),
  setZoom: (level: number) => call<boolean>("SetZoom", level),
};

export function on<T = unknown>(event: string, cb: (data: T) => void): () => void {
  if (!window.runtime) return () => {};
  return window.runtime.EventsOn(event, (d: T) => cb(d));
}

export function errorMessage(e: unknown): string {
  if (e instanceof Error) return e.message;
  return String(e);
}
