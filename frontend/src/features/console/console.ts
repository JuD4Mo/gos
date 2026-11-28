import { h, clear, duration, kbd } from "../../components/dom";
import { icon, type IconName } from "../../components/icons";
import type { ExecEvent, ExecResult, LspDiagnostic, Status, Stream } from "../../services/backend";

/** The parts of a result the console displays (shared by live runs and history). */
type RunRecord = Pick<ExecResult, "status" | "exitCode" | "stdout" | "stderr" | "compiler" | "truncated" | "compileMs" | "runMs" | "message">;
import { statusLabel } from "../../application/store";

export interface ConsoleCallbacks {
  reveal(line: number, column: number): void;
  sendStdin(text: string): void;
  closeStdin(): void;
  /** Escape in the stdin field: hand focus back to the editor. */
  leaveStdin(): void;
  copy(text: string): void;
  layoutChanged(): void;
}

export interface Problem { line: number; column: number; message: string; severity: "err" | "warn" | "info"; source: string }

const LINK_RE = /((?:\.\/|\/[^\s:]*\/)?main\.go):(\d+)(?::(\d+))?/g;

const resultStyle: Record<Status, { cls: string; icon: IconName }> = {
  idle: { cls: "", icon: "info" },
  compiling: { cls: "", icon: "loader" },
  running: { cls: "", icon: "loader" },
  success: { cls: "ok", icon: "success" },
  compilation_error: { cls: "bad", icon: "error" },
  runtime_error: { cls: "bad", icon: "panic" },
  cancelled: { cls: "warn", icon: "ban" },
  timeout: { cls: "warn", icon: "hourglass" },
  output_limit: { cls: "warn", icon: "warning" },
  internal_error: { cls: "bad", icon: "error" },
};

/**
 * The output console. Incoming chunks are queued and painted once per
 * animation frame, so a program printing thousands of lines per second
 * costs at most one DOM update per frame.
 */
export class Console {
  readonly el: HTMLElement;
  private output: HTMLPreElement;
  private empty: HTMLElement;
  private problemsEl: HTMLElement;
  private badge: HTMLElement;
  private meta: HTMLElement;
  private stdinRow: HTMLElement;
  private stdinInput: HTMLInputElement;
  private searchRow: HTMLElement;
  private searchInput: HTMLInputElement;
  private hits: HTMLElement;
  private autoBtn: HTMLButtonElement;
  private collapseBtn: HTMLButtonElement;
  private maxBtn: HTMLButtonElement;

  private queue: { stream: Stream; text: string }[] = [];
  private frame = 0;
  private lastSpan: HTMLSpanElement | null = null;
  private lastStream: Stream | null = null;
  private currentId: string | null = null;
  private autoscroll = true;
  private stuckToBottom = true;
  private marks: HTMLElement[] = [];
  private markIndex = -1;
  private buildProblems: Problem[] = [];
  private lspProblems: Problem[] = [];

  collapsed = false;
  maximized = false;

  constructor(private cb: ConsoleCallbacks) {
    this.output = h("pre", { class: "output", tabindex: "0", "aria-label": "Program output", "aria-live": "off" });
    this.empty = h("div", { class: "empty-console" },
      h("div", {}, "Nothing played yet.", h("small", {}, "Press ", kbd("Mod+Enter"), " to run your experiment.")));
    this.problemsEl = h("div", { class: "problems", role: "list" });
    this.badge = h("span", { class: "badge" }, "0");
    this.meta = h("div", { class: "console-meta" });

    this.autoBtn = h("button", { class: "icon-btn sm", title: "Auto-scroll", "aria-pressed": "true", onclick: () => this.setAutoscroll(!this.autoscroll) }, icon("autoscroll", 15));
    this.collapseBtn = h("button", { class: "icon-btn sm", title: "Collapse console (Ctrl+J)", onclick: () => this.toggleCollapsed() }, icon("down", 15));
    this.maxBtn = h("button", { class: "icon-btn sm", title: "Maximize console", onclick: () => this.toggleMaximized() }, icon("maximize", 14));

    this.searchInput = h("input", { class: "input", type: "search", placeholder: "Find in output…", "aria-label": "Find in output" });
    this.hits = h("span", { class: "hits" });
    this.searchRow = h("div", { class: "console-search" },
      h("div", { class: "input-icon" }, icon("search", 14), this.searchInput), this.hits,
      h("button", { class: "icon-btn sm", title: "Previous match", onclick: () => this.step(-1) }, icon("up", 14)),
      h("button", { class: "icon-btn sm", title: "Next match", onclick: () => this.step(1) }, icon("down", 14)),
      h("button", { class: "icon-btn sm", title: "Close search", onclick: () => this.toggleSearch(false) }, icon("close", 14)));
    let searchTimer = 0;
    this.searchInput.addEventListener("input", () => { clearTimeout(searchTimer); searchTimer = window.setTimeout(() => this.search(), 120); });
    this.searchInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") { e.preventDefault(); this.step(e.shiftKey ? -1 : 1); }
      if (e.key === "Escape") { e.preventDefault(); this.toggleSearch(false); }
    });

    this.stdinInput = h("input", { class: "input", placeholder: "Input for the program · Enter sends a line · Ctrl+D sends EOF · Esc returns to the editor", "aria-label": "Standard input", autocomplete: "off", spellcheck: "false" });
    this.stdinInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") { e.preventDefault(); this.submitStdin(); }
      if (e.key.toLowerCase() === "d" && e.ctrlKey) { e.preventDefault(); this.cb.closeStdin(); }
      if (e.key === "Escape") { e.preventDefault(); this.cb.leaveStdin(); }
    });
    this.stdinRow = h("div", { class: "console-stdin" },
      h("label", { for: "stdin" }, "STDIN ›"), this.stdinInput,
      h("button", { class: "btn btn-ghost", title: "Send line (Enter)", onclick: () => this.submitStdin() }, icon("enter", 14), "Send"),
      h("button", { class: "btn btn-ghost", title: "Close stdin — sends EOF (Ctrl+D)", onclick: () => this.cb.closeStdin() }, "EOF"));
    this.stdinInput.id = "stdin";

    const tab = (id: string, label: string, extra?: Node) =>
      h("button", { class: "tab", role: "tab", "aria-selected": id === "output" ? "true" : "false", "data-tab": id, onclick: () => this.showTab(id) }, label, extra);

    this.el = h("section", { class: "console", "data-tab": "output", "aria-label": "Console" },
      h("div", { class: "console-head" },
        h("div", { class: "tabs", role: "tablist" }, tab("output", "Output"), tab("problems", "Problems", this.badge)),
        this.meta,
        h("div", { class: "console-actions" },
          h("button", { class: "icon-btn sm", title: "Find in output", onclick: () => this.toggleSearch() }, icon("search", 15)),
          this.autoBtn,
          h("button", { class: "icon-btn sm", title: "Copy output", onclick: () => this.cb.copy(this.text()) }, icon("copy", 15)),
          h("button", { class: "icon-btn sm", title: "Clear output", onclick: () => this.clear() }, icon("clear", 15)),
          this.maxBtn, this.collapseBtn)),
      this.searchRow,
      h("div", { class: "console-main" }, this.output, this.empty, this.problemsEl),
      this.stdinRow);

    this.output.addEventListener("scroll", () => {
      const o = this.output;
      this.stuckToBottom = o.scrollHeight - o.scrollTop - o.clientHeight < 24;
    });
    this.output.addEventListener("click", (e) => {
      const a = (e.target as HTMLElement).closest<HTMLElement>(".o-link");
      if (a) this.cb.reveal(+a.dataset.line!, +(a.dataset.col ?? 1));
    });
    this.renderProblems();
  }

  // ---------- run lifecycle ----------

  begin(id: string, name: string) {
    this.clear();
    this.currentId = id;
    this.empty.style.display = "none";
    const time = new Date().toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit" });
    this.output.appendChild(h("div", { class: "run-head" }, icon("disc", 13), `${name} · ${time}`));
    this.setMeta([{ text: "compiling…", icon: "loader", spin: true }]);
    this.setBuildProblems([]);
    if (this.collapsed) this.toggleCollapsed(false);
  }

  handle(e: ExecEvent) {
    if (e.executionId !== this.currentId) return; // stale run
    if (e.type === "status" && e.status === "running") {
      this.setMeta([{ text: "running…", icon: "loader", spin: true }]);
      this.setStdinOpen(true);
    }
    if (e.type === "output" && e.data) {
      this.queue.push({ stream: e.stream ?? "stdout", text: e.data });
      if (!this.frame) this.frame = requestAnimationFrame(() => this.paint());
    }
    if (e.type === "result" && e.result) {
      this.paint();
      this.finish(e.result);
    }
  }

  private paint() {
    this.frame = 0;
    if (!this.queue.length) return;
    const atBottom = this.stuckToBottom;
    const frag = document.createDocumentFragment();
    for (const { stream, text } of this.queue) {
      if (this.lastSpan && this.lastStream === stream && this.lastSpan.isConnected) {
        this.lastSpan.appendChild(document.createTextNode(text));
      } else {
        this.lastSpan = h("span", { class: `o-${stream}` }, text);
        this.lastStream = stream;
        frag.appendChild(this.lastSpan);
      }
    }
    this.queue = [];
    this.output.appendChild(frag);
    if (this.autoscroll && atBottom) this.output.scrollTop = this.output.scrollHeight;
  }

  private finish(r: RunRecord) {
    this.setStdinOpen(false);
    this.linkify();
    const st = resultStyle[r.status];
    const parts: Node[] = [icon(st.icon, 15), h("span", {}, statusLabel[r.status])];
    if (r.exitCode !== undefined && r.exitCode !== null) parts.push(h("span", { class: "muted" }, `· exit ${r.exitCode}`));
    if (r.status === "runtime_error" && /all goroutines are asleep - deadlock!/.test(r.stderr)) parts.push(h("span", { class: "muted" }, "· deadlock detected by the Go runtime"));
    else if (r.status === "runtime_error" && /WARNING: DATA RACE/.test(r.stderr)) parts.push(h("span", { class: "muted" }, "· data race reported by the race detector"));
    else if (r.status === "runtime_error" && /^panic: /m.test(r.stderr)) parts.push(h("span", { class: "muted" }, "· panic"));
    if (r.truncated) parts.push(h("span", { class: "muted" }, "· output truncated"));
    this.output.appendChild(h("div", { class: `run-end ${st.cls}` }, ...parts));
    if (this.autoscroll) this.output.scrollTop = this.output.scrollHeight;

    const meta: MetaItem[] = [{ text: statusLabel[r.status], icon: st.icon, cls: st.cls }];
    if (r.compileMs) meta.push({ text: `build ${duration(r.compileMs)}`, icon: "timer" });
    if (r.status !== "compilation_error" && r.runMs) meta.push({ text: `run ${duration(r.runMs)}` });
    if (r.exitCode !== undefined && r.exitCode !== null) meta.push({ text: `exit ${r.exitCode}` });
    this.setMeta(meta);
    if (this.searchRow.classList.contains("open")) this.search();
  }

  /** Turns main.go:LINE[:COL] in errors and stack traces into links. */
  private linkify() {
    const spans = this.output.querySelectorAll<HTMLElement>(".o-stderr, .o-compiler");
    spans.forEach((span) => {
      const text = span.textContent ?? "";
      if (!LINK_RE.test(text)) return;
      LINK_RE.lastIndex = 0;
      clear(span);
      let last = 0;
      for (let m; (m = LINK_RE.exec(text)); ) {
        span.appendChild(document.createTextNode(text.slice(last, m.index)));
        span.appendChild(h("a", { class: "o-link", "data-line": m[2], "data-col": m[3] ?? "1", title: `Go to line ${m[2]}` }, m[0]));
        last = m.index + m[0].length;
      }
      span.appendChild(document.createTextNode(text.slice(last)));
    });
    this.lastSpan = null;
  }

  // ---------- meta, stdin, tabs ----------

  private setMeta(items: MetaItem[]) {
    clear(this.meta);
    for (const it of items) {
      this.meta.appendChild(h("span", { class: `m ${it.cls ?? ""}` },
        it.icon ? icon(it.icon, 13, it.spin ? "spin" : "") : null, it.text));
    }
  }

  setStdinOpen(open: boolean) {
    const hadFocus = document.activeElement === this.stdinInput;
    this.stdinRow.classList.toggle("open", open);
    if (!open) { this.stdinInput.value = ""; if (hadFocus) this.cb.leaveStdin(); }
  }

  focusStdin() { this.stdinInput.focus(); }

  private submitStdin() {
    this.cb.sendStdin(this.stdinInput.value + "\n");
    this.stdinInput.value = "";
  }

  showTab(id: string) {
    this.el.dataset.tab = id;
    this.el.querySelectorAll(".tab").forEach((t) => t.setAttribute("aria-selected", String((t as HTMLElement).dataset.tab === id)));
    if (this.collapsed) this.toggleCollapsed(false);
  }

  // ---------- problems ----------

  setBuildProblems(p: Problem[]) { this.buildProblems = p; this.renderProblems(); }

  setDiagnostics(d: LspDiagnostic[]) {
    this.lspProblems = d.map((x) => ({
      line: x.range.start.line + 1, column: x.range.start.character + 1, message: x.message,
      severity: x.severity === 1 ? "err" : x.severity === 2 ? "warn" : "info", source: x.source ?? "gopls",
    }));
    this.renderProblems();
  }

  private renderProblems() {
    const all = [...this.lspProblems, ...this.buildProblems].sort((a, b) => a.line - b.line || a.column - b.column);
    const errors = all.filter((p) => p.severity === "err").length;
    this.badge.textContent = String(all.length);
    this.badge.classList.toggle("has-errors", errors > 0);
    clear(this.problemsEl);
    if (!all.length) {
      this.problemsEl.appendChild(h("div", { class: "none" }, "No problems. Everything is in tune."));
      return;
    }
    for (const p of all) {
      this.problemsEl.appendChild(h("button", { class: `problem ${p.severity}`, role: "listitem", onclick: () => this.cb.reveal(p.line, p.column) },
        icon(p.severity === "err" ? "error" : p.severity === "warn" ? "warning" : "info", 14),
        h("span", {}, p.message),
        h("span", { class: "pos" }, `${p.source} · ${p.line}:${p.column}`)));
    }
  }

  // ---------- search ----------

  toggleSearch(open = !this.searchRow.classList.contains("open")) {
    this.searchRow.classList.toggle("open", open);
    if (open) { this.showTab("output"); this.searchInput.focus(); this.searchInput.select(); this.search(); }
    else { this.unmark(); this.hits.textContent = ""; }
  }

  private unmark() {
    for (const m of this.marks) {
      const parent = m.parentNode;
      if (!parent) continue;
      parent.replaceChild(document.createTextNode(m.textContent ?? ""), m);
      parent.normalize();
    }
    this.marks = [];
    this.markIndex = -1;
  }

  private search() {
    this.unmark();
    const q = this.searchInput.value;
    if (!q) { this.hits.textContent = ""; return; }
    const needle = q.toLowerCase();
    const walker = document.createTreeWalker(this.output, NodeFilter.SHOW_TEXT);
    const nodes: Text[] = [];
    for (let n = walker.nextNode(); n; n = walker.nextNode()) nodes.push(n as Text);
    for (const node of nodes) {
      const text = node.data;
      const lower = text.toLowerCase();
      let idx = lower.indexOf(needle);
      if (idx < 0) continue;
      const frag = document.createDocumentFragment();
      let last = 0;
      while (idx >= 0 && this.marks.length < 5000) {
        frag.appendChild(document.createTextNode(text.slice(last, idx)));
        const mark = h("mark", { class: "o-mark" }, text.slice(idx, idx + q.length));
        this.marks.push(mark);
        frag.appendChild(mark);
        last = idx + q.length;
        idx = lower.indexOf(needle, last);
      }
      frag.appendChild(document.createTextNode(text.slice(last)));
      node.parentNode?.replaceChild(frag, node);
    }
    this.lastSpan = null;
    this.step(1);
  }

  private step(dir: number) {
    if (!this.marks.length) { this.hits.textContent = this.searchInput.value ? "no matches" : ""; return; }
    this.marks[this.markIndex]?.classList.remove("current");
    this.markIndex = (this.markIndex + dir + this.marks.length) % this.marks.length;
    const m = this.marks[this.markIndex];
    m.classList.add("current");
    m.scrollIntoView({ block: "center" });
    this.hits.textContent = `${this.markIndex + 1} / ${this.marks.length}`;
  }

  // ---------- misc ----------

  private setAutoscroll(on: boolean) {
    this.autoscroll = on;
    this.autoBtn.setAttribute("aria-pressed", String(on));
    if (on) this.output.scrollTop = this.output.scrollHeight;
  }

  toggleCollapsed(force?: boolean) {
    this.collapsed = force ?? !this.collapsed;
    if (this.collapsed && this.maximized) this.toggleMaximized(false);
    this.el.classList.toggle("collapsed", this.collapsed);
    this.collapseBtn.replaceChildren(icon(this.collapsed ? "up" : "down", 15));
    this.collapseBtn.title = this.collapsed ? "Expand console (Ctrl+J)" : "Collapse console (Ctrl+J)";
    this.cb.layoutChanged();
  }

  toggleMaximized(force?: boolean) {
    this.maximized = force ?? !this.maximized;
    if (this.maximized && this.collapsed) this.toggleCollapsed(false);
    this.el.classList.toggle("maximized", this.maximized);
    this.maxBtn.replaceChildren(icon(this.maximized ? "minimize" : "maximize", 14));
    this.maxBtn.title = this.maximized ? "Restore console" : "Maximize console";
    this.cb.layoutChanged();
  }

  text(): string {
    return Array.from(this.output.querySelectorAll(".o-stdout, .o-stderr, .o-compiler, .o-system, .o-stdin"))
      .map((n) => n.textContent).join("");
  }

  clear() {
    cancelAnimationFrame(this.frame);
    this.frame = 0;
    this.queue = [];
    this.marks = [];
    clear(this.output);
    this.lastSpan = null;
    this.lastStream = null;
    this.empty.style.display = "";
    this.setMeta([]);
    this.stuckToBottom = true;
  }

  /** Shows a past execution (from History) without running anything. */
  showRecord(r: RunRecord, label: string) {
    this.clear();
    this.currentId = null;
    this.empty.style.display = "none";
    this.output.appendChild(h("div", { class: "run-head" }, icon("history", 13), label));
    const add = (stream: Stream, text: string) => { if (text) this.output.appendChild(h("span", { class: `o-${stream}` }, text)); };
    add("compiler", r.compiler);
    add("stdout", r.stdout);
    add("stderr", r.stderr);
    if (r.message) add("system", r.message + "\n");
    this.finish(r);
  }
}

interface MetaItem { text: string; icon?: IconName; cls?: string; spin?: boolean }
