import type { LSPStatus, SDKInfo, Settings, Status, WorkspaceState, LspDiagnostic } from "../services/backend";

export type View = "editor" | "snippets" | "history" | "learning" | "settings" | "about";

export interface AppState {
  view: View;
  settings: Settings;
  workspace: WorkspaceState;
  dirty: boolean;          // active tab changed since it was loaded / saved as a snippet
  saved: "saved" | "saving" | "error";
  sdk: SDKInfo;
  lsp: LSPStatus;
  run: { id: string | null; status: Status; startedAt: number };
  cursor: { line: number; column: number };
  diagnostics: LspDiagnostic[];
  version: string;
  platform: string;
}

type Listener = (s: AppState, changed: Set<keyof AppState>) => void;

/**
 * A tiny observable store. set() merges a patch and notifies listeners
 * with the set of changed keys, so views re-render only what they need.
 */
export class Store {
  private listeners = new Set<Listener>();
  constructor(public state: AppState) {}

  set(patch: Partial<AppState>) {
    const changed = new Set<keyof AppState>();
    for (const k of Object.keys(patch) as (keyof AppState)[]) {
      if (this.state[k] !== patch[k]) changed.add(k);
    }
    if (!changed.size) return;
    this.state = { ...this.state, ...patch };
    for (const l of this.listeners) l(this.state, changed);
  }

  subscribe(l: Listener, keys?: (keyof AppState)[]): () => void {
    const wrapped: Listener = keys ? (s, c) => { if (keys.some((k) => c.has(k))) l(s, c); } : l;
    this.listeners.add(wrapped);
    return () => this.listeners.delete(wrapped);
  }
}

export const isActive = (s: Status) => s === "compiling" || s === "running";

export const statusLabel: Record<Status, string> = {
  idle: "Ready",
  compiling: "Compiling",
  running: "Running",
  success: "Success",
  compilation_error: "Compilation error",
  runtime_error: "Runtime error",
  cancelled: "Cancelled",
  timeout: "Timeout",
  output_limit: "Output limit",
  internal_error: "Internal error",
};
