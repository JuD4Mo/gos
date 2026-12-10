import "@fontsource-variable/fraunces/full.css";
import "@fontsource-variable/fraunces/full-italic.css";
import "@fontsource-variable/dm-sans";
import "@fontsource-variable/jetbrains-mono";
import "./styles/tokens.css";
import "./styles/app.css";
import "./styles/views.css";

import { h, $, debounce, kbd, mod } from "./components/dom";
import { icon } from "./components/icons";
import { logo, sprig } from "./components/art";
import { toast } from "./components/toast";
import { confirmDialog, openDialog } from "./components/dialog";
import { makeSplitter } from "./components/splitter";
import { Store, isActive, statusLabel, type View } from "./application/store";
import { backend, on, errorMessage, type Bootstrap, type Diagnostics, type ExecEvent, type Example, type ExerciseDraft, type HistoryEntry, type LSPStatus, type Origin, type SDKInfo, type Settings, type Tab } from "./services/backend";
import { Editor, parseCompilerErrors } from "./features/editor/editor";
import { Console } from "./features/console/console";
import { LearningView, cleanSummary } from "./features/views/learning";
import { SnippetsView } from "./features/views/snippets";
import { HistoryView } from "./features/views/history";
import { SettingsView } from "./features/views/settings";
import { welcomeScreen } from "./features/views/welcome";
import { aboutView } from "./features/views/about";
import { openPalette, type Command } from "./features/palette/palette";

const NEW_CODE = `package main

import "fmt"

func main() {
\tfmt.Println("Hello from a little space for Go.")
}
`;

/** Zoom steps, like a browser's. */
const ZOOM_STEPS = [0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2];

const CONCEPTS = ["Goroutines", "Channels", "Select", "WaitGroups", "Mutexes", "Context", "Patterns"];

class App {
  store!: Store;
  editor!: Editor;
  console!: Console;
  learning!: LearningView;
  snippets!: SnippetsView;
  history!: HistoryView;
  settingsView!: SettingsView;
  boot!: Bootstrap;
  root = $("#app");
  /** One debounced autosave per tab, so typing in two tabs never drops a save. */
  private codeSavers = new Map<string, ReturnType<typeof debounce<[string]>>>();
  private exerciseBusy = new Set<string>();
  private exerciseConnected = new Set<string>();
  private exerciseViewRevision = 0;
  private saveState!: ReturnType<typeof debounce<[]>>;
  private views = new Map<View, HTMLElement>();
  private els: Record<string, HTMLElement> = {};

  async start() {
    if (!backend.available()) {
      this.root.appendChild(h("div", { class: "fatal" }, h("div", { class: "fatal-logo" }), h("h1", {}, "Go's needs its desktop shell"),
        h("p", {}, "This interface talks to the local Go backend through Wails. Start it with `wails dev` or run the built app.")));
      (this.root.querySelector(".fatal-logo") as HTMLElement).innerHTML = logo();
      return;
    }
    this.boot = await backend.bootstrap();
    const b = this.boot;
    this.store = new Store({
      view: "editor", settings: b.settings, workspace: b.session.state, dirty: false, saved: "saved",
      sdk: b.sdk, lsp: b.lsp, run: { id: null, status: "idle", startedAt: 0 },
      cursor: (b.session.tabs.find((t) => t.id === b.session.state.active) ?? b.session.tabs[0]).cursor, diagnostics: [], version: b.version, platform: b.platform,
    });
    this.applyTheme(b.settings.theme, false);
    this.applyZoom(b.settings.zoom || 1, false);
    this.buildShell();

    const tabs = b.session.tabs;
    await Promise.all(tabs.map(async tab => {
      if (tab.origin.kind !== "learnharness" || !tab.origin.ref) return;
      try {
        const draft = await backend.readExercise(tab.origin.ref);
        tab.code = draft.code;
        tab.baseline = draft.baseline;
      } catch { /* Keep the workspace copy if its draft cannot be read. */ }
    }));
    const first = tabs.find((t) => t.id === b.session.state.active) ?? tabs[0];
    this.editor = new Editor($(".editor-host", this.root), { id: first.id, code: first.code }, b.settings, {
      onChange: (id, code) => this.onCodeChange(id, code),
      onCursor: (line, column) => { this.store.set({ cursor: { line, column } }); this.saveState(); },
      onCommand: (id) => this.command(id),
    });
    // Create the other tabs' models now (their code came with the session).
    for (const t of tabs) if (t.id !== first.id) { this.editor.open(t.id, t.code, t.cursor); }
    this.editor.open(first.id, first.code);
    this.editor.setCursor(first.cursor.line, first.cursor.column, first.scrollTop);
    this.editor.instance.onDidScrollChange(() => this.saveState());

    this.saveState = debounce(() => this.persistState(), 800);

    this.wireEvents();
    this.wireShortcuts();
    this.restoreLayout();
    this.renderTabs();
    this.renderStatus();
    this.refreshDirty();
    on("learnharness:open", () => void this.takeExercise());
    void this.takeExercise();
    void this.renderExercise();

    backend.learningCatalog().then((c) => this.learning.setCatalog(c));
    backend.startLanguageServer(first.code);

    for (const w of b.warnings ?? []) toast(w, "warning", 7000);
    if (!b.sdk.found || b.sdk.error) this.sdkMissingNotice(b.sdk);
    if (!b.session.state.welcomeSeen) this.showWelcome();
    else this.editor.focus();
  }

  // ======================= shell =======================

  private buildShell() {
    const s = this.store.state;
    const themeBtn = h("button", { class: "icon-btn theme-toggle", title: "Switch theme", onclick: () => this.toggleTheme() });
    const activeName = s.workspace.tabs.find((t) => t.id === s.workspace.active)?.name ?? "main.go";
    const name = h("input", { class: "exp-name", value: activeName, "aria-label": "Name of the current tab", title: "Rename this tab", spellcheck: "false" });
    name.addEventListener("change", () => this.rename(name.value));
    name.addEventListener("keydown", (e) => { if (e.key === "Enter" || e.key === "Escape") { if (e.key === "Escape") name.value = this.activeTab().name; this.editor.focus(); } });
    const pill = h("span", { class: "run-pill", "data-status": "idle", role: "status" }, h("span", { class: "dot" }), h("span", { class: "label" }, "Ready"));

    const brand = h("button", { class: "brand", title: "Welcome screen", onclick: () => this.showWelcome() },
      h("span", { class: "logo-slot" }), h("span", { class: "tagline" }, "A little space for Go."));
    (brand.querySelector(".logo-slot") as HTMLElement).outerHTML = logo({ swash: false });

    const topbar = h("header", { class: "topbar" },
      brand,
      h("div", { class: "topbar-center" }, name, pill),
      h("div", { class: "topbar-actions" },
        themeBtn,
        h("button", { class: "icon-btn", title: `Command palette (${mod}+Shift+P)`, onclick: () => this.command("palette") }, icon("command", 17)),
        h("button", { class: "icon-btn", title: `Settings (${mod}+,)`, onclick: () => this.go("settings") }, icon("settings", 17))));

    const nav = (view: View, label: string, ic: Parameters<typeof icon>[0], keys?: string) =>
      h("button", { class: "nav-item", "data-view": view, title: keys ? `${label} (${keys})` : label, onclick: () => this.go(view) }, icon(ic, 17), h("span", {}, label));

    const concepts = h("div", { class: "concepts side-section" },
      ...CONCEPTS.map((c) => h("button", { class: "nav-item concept", title: `Examples about ${c}`, onclick: () => { this.go("learning"); this.learning.focusConcept(c === "Patterns" ? "pattern" : c.replace(/s$/, "")); } },
        h("span", { class: "bullet" }), h("span", {}, c))));

    const sidebar = h("nav", { class: "sidebar", "aria-label": "Main" },
      h("div", { class: "side-section" },
        h("div", { class: "side-label" }, "Workspace"),
        nav("editor", "Editor", "editor"),
        nav("snippets", "Snippets", "bookmark"),
        nav("history", "History", "history")),
      h("div", { class: "side-section" },
        h("div", { class: "side-label" }, "Learn"),
        nav("learning", "Library", "book"),
        concepts),
      h("div", { class: "side-art" }),
      h("div", { class: "side-foot" },
        nav("settings", "Settings", "settings", `${mod}+,`),
        nav("about", "About Go's", "disc"),
        h("button", { class: "nav-item", title: `Toggle sidebar (${mod}+B)`, onclick: () => this.toggleSidebar() }, icon("collapse", 17), h("span", {}, "Collapse"))));
    (sidebar.querySelector(".side-art") as HTMLElement).innerHTML = sprig();

    // editor view
    const tabStrip = h("div", { class: "tab-strip", role: "tablist", "aria-label": "Open experiments" });
    tabStrip.addEventListener("wheel", (e) => {
      if (e.ctrlKey || Math.abs(e.deltaX) > Math.abs(e.deltaY)) return;
      tabStrip.scrollLeft += e.deltaY; // vertical wheel scrolls the strip
    }, { passive: true });
    const newTabBtn = h("button", { class: "icon-btn sm new-tab", title: `New experiment (${mod}+N)`, "aria-label": "New experiment", onclick: () => this.newExperiment() }, icon("plus", 15));
    const runBtn = h("button", { class: "btn btn-primary btn-run", title: `Run (${mod}+Enter)`, onclick: () => this.run() }, icon("play", 14), "Run", kbd("Mod+Enter"));
    const stopBtn = h("button", { class: "btn btn-stop", title: `Stop (${mod}+Shift+Enter)`, onclick: () => this.stop(), hidden: true }, icon("stop", 13), "Stop");
    const toolbar = h("div", { class: "editor-toolbar" },
      h("div", { class: "tabs-wrap" }, tabStrip, newTabBtn),
      h("div", { class: "tb-actions" },
        h("button", { class: "btn btn-ghost", title: "Format with gofmt (Shift+Alt+F)", onclick: () => this.format() }, icon("format", 14), "Format"),
        h("button", { class: "btn btn-ghost", title: `Save as snippet (${mod}+S)`, onclick: () => this.saveSnippet() }, icon("bookmark", 14), h("span", {}, "Save", h("span", { class: "btn-label-long" }, " snippet"))),
        stopBtn, runBtn));

    this.console = new Console({
      reveal: (l, c) => { this.go("editor"); this.editor.reveal(l, c); },
      sendStdin: (t) => { const id = this.store.state.run.id; if (id) backend.sendStdin(id, t).catch((e) => toast(errorMessage(e), "warning")); },
      leaveStdin: () => this.editor.focus(),
      closeStdin: () => { const id = this.store.state.run.id; if (id) backend.closeStdin(id).catch((e) => toast(errorMessage(e), "warning")); },
      copy: (t) => backend.copyText(t).then(() => toast("Output copied", "success", 1600)).catch((e) => toast(errorMessage(e), "error")),
      layoutChanged: () => { this.layoutConsole(); this.saveState(); },
    });
    const consoleResizer = h("div", { class: "console-resizer", "aria-label": "Resize console" });
    const editorArea = h("div", { class: "editor-area" }, h("div", { class: "editor-host" }), consoleResizer, this.console.el);
    const exerciseBar = h("div", { class: "exercise-bar", hidden: true });
    const editorView = h("section", { class: "view view-editor", "aria-label": "Editor" }, toolbar, exerciseBar, editorArea);

    this.learning = new LearningView((ex) => this.loadExample(ex), (ex) => this.previewExample(ex));
    this.snippets = new SnippetsView({
      load: (id) => this.loadSnippet(id),
      currentCode: () => this.editor.code,
      currentName: () => this.activeTab().name,
      onSaved: (id, n) => this.markSaved(id, n),
    });
    this.history = new HistoryView({
      restore: (e) => this.restoreHistory(e),
      showOutput: (e) => { this.go("editor"); this.console.showRecord(e, `${e.name || "main.go"} · ${new Date(e.startedAt).toLocaleString()} (from history)`); },
    });
    this.settingsView = new SettingsView({
      settings: () => this.store.state.settings,
      apply: (st) => this.applySettings(st),
      sdk: () => this.store.state.sdk,
      lsp: () => this.store.state.lsp,
      paths: () => this.boot.paths,
      setSDK: (info) => this.store.set({ sdk: info }),
      afterDataDeleted: () => this.afterDataDeleted(),
    });
    const about = aboutView(this.boot.version, this.boot.sdk.found ? this.boot.sdk.sdk.version : "", "");

    const main = h("main", { class: "main" }, editorView, this.snippets.el, this.history.el, this.learning.el, this.settingsView.el, about);
    this.views.set("editor", editorView).set("snippets", this.snippets.el).set("history", this.history.el)
      .set("learning", this.learning.el).set("settings", this.settingsView.el).set("about", about);

    const sidebarResizer = h("div", { class: "sidebar-resizer", "aria-label": "Resize sidebar" });
    const statusbar = h("footer", { class: "statusbar" });
    const shell = h("div", { class: "app" }, topbar, h("div", { class: "body" }, sidebar, sidebarResizer, main), statusbar);
    this.root.appendChild(shell);
    this.els = { shell, themeBtn, name, pill, tabStrip, runBtn, stopBtn, statusbar, editorArea, consoleResizer, sidebarResizer, exerciseBar };

    makeSplitter(consoleResizer, {
      axis: "y",
      onStart: () => editorArea.classList.add("no-anim"),
      onMove: (y) => {
        const r = editorArea.getBoundingClientRect();
        this.setConsoleRatio((r.bottom - y) / r.height);
      },
      onKey: (d) => this.setConsoleRatio(this.store.state.workspace.layout.consoleRatio - d / editorArea.clientHeight),
      onEnd: () => { editorArea.classList.remove("no-anim"); this.saveState(); },
    });
    makeSplitter(sidebarResizer, {
      axis: "x",
      onMove: (x) => this.setSidebarWidth(x),
      onKey: (d) => this.setSidebarWidth(this.store.state.workspace.layout.sidebarWidth + d),
      onEnd: () => this.saveState(),
    });

    this.store.subscribe(() => this.renderRun(), ["run"]);
    this.store.subscribe(() => this.renderStatus(), ["sdk", "lsp", "run", "cursor", "saved", "diagnostics", "settings"]);
    this.store.subscribe(() => { this.renderTabs(); this.renderTitle(); }, ["dirty", "workspace"]);
    this.store.subscribe(() => this.renderView(), ["view"]);
    this.renderThemeButton();
  }

  // ======================= views =======================

  go(view: View) {
    this.store.set({ view });
    if (view === "snippets") this.snippets.refresh();
    if (view === "history") this.history.refresh();
    if (view === "settings") this.settingsView.render();
    if (view === "editor") requestAnimationFrame(() => this.editor.focus());
    if (view === "learning") requestAnimationFrame(() => this.learning.focusSearch());
    this.saveState();
  }

  private renderView() {
    const v = this.store.state.view;
    for (const [id, el] of this.views) el.classList.toggle("active", id === v);
    this.root.querySelectorAll<HTMLElement>(".nav-item[data-view]").forEach((n) => {
      if (n.dataset.view === v) n.setAttribute("aria-current", "page"); else n.removeAttribute("aria-current");
    });
  }

  private showWelcome() {
    const saved = this.store.state.workspace.savedAt ?? "";
    // Go encodes a zero time as 0001-01-01: that means "never saved".
    const hasPrevious = saved !== "" && !saved.startsWith("0001") &&
      (this.store.state.workspace.tabs.length > 1 || (this.editor.code.trim() !== "" && this.editor.code !== NEW_CODE));
    document.body.appendChild(welcomeScreen({
      start: () => this.newExperiment(),
      continueLast: () => { this.go("editor"); },
      examples: () => this.go("learning"),
      snippets: () => this.go("snippets"),
    }, hasPrevious));
    if (!this.store.state.workspace.welcomeSeen) {
      this.store.set({ workspace: { ...this.store.state.workspace, welcomeSeen: true } });
      this.persistState();
    }
  }

  // ======================= tabs =======================

  activeTab(): Tab {
    const ws = this.store.state.workspace;
    return ws.tabs.find((t) => t.id === ws.active) ?? ws.tabs[0];
  }

  /**
   * A tab is dirty when its code differs from what was loaded or last saved
   * as a snippet. A scratch tab still holding the template is not dirty.
   */
  private isDirty(t: Tab, code = this.editor.codeOf(t.id)) {
    if (t.origin.kind === "scratch") return code.trim() !== "" && code !== NEW_CODE && code !== t.baseline;
    return code !== t.baseline;
  }

  private refreshDirty() {
    this.store.set({ dirty: this.isDirty(this.activeTab()) });
    this.renderTabs();
  }

  private setTabs(tabs: Tab[], active = this.store.state.workspace.active) {
    this.store.set({ workspace: { ...this.store.state.workspace, tabs, active } });
    this.saveState();
  }

  private patchTab(id: string, patch: Partial<Tab>) {
    this.setTabs(this.store.state.workspace.tabs.map((t) => (t.id === id ? { ...t, ...patch } : t)));
  }

  private uniqueName(base: string) {
    const names = new Set(this.store.state.workspace.tabs.map((t) => t.name));
    if (!names.has(base)) return base;
    const stem = base.replace(/\.go$/, "");
    for (let i = 2; ; i++) if (!names.has(`${stem}-${i}.go`)) return `${stem}-${i}.go`;
  }

  /** Remember where the cursor is in the active tab before leaving it. */
  private captureActive() {
    const ws = this.store.state.workspace;
    return ws.tabs.map((t) => (t.id === ws.active
      ? { ...t, cursor: { ...this.store.state.cursor }, scrollTop: this.editor?.scrollTop() ?? t.scrollTop } : t));
  }

  /**
   * Opens code in a new tab. Examples, snippets and history entries that are
   * already open are focused instead of opened twice.
   */
  private openTab(o: { code: string; name: string; origin: Origin; baseline: string; cursor?: { line: number; column: number }; exactName?: boolean }) {
    this.go("editor");
    const ws = this.store.state.workspace;
    if (o.origin.kind !== "scratch" && o.origin.ref) {
      const existing = ws.tabs.find((t) => t.origin.kind === o.origin.kind && t.origin.ref === o.origin.ref);
      if (existing) { this.activate(existing.id); return existing; }
    }
    const tab: Tab = {
      id: "t" + Array.from(crypto.getRandomValues(new Uint8Array(6)), (b) => b.toString(16).padStart(2, "0")).join(""),
      name: o.exactName ? o.name : this.uniqueName(o.name), origin: o.origin, baseline: o.baseline,
      cursor: o.cursor ?? { line: 1, column: 1 }, scrollTop: 0,
    };
    const tabs = this.captureActive();
    const at = tabs.findIndex((t) => t.id === ws.active);
    tabs.splice(at + 1, 0, tab); // open next to the current tab
    this.editor.open(tab.id, o.code, { ...tab.cursor, scrollTop: 0 });
    this.setTabs(tabs, tab.id);
    backend.saveTab(tab.id, o.code).catch((e) => toast(`Autosave failed: ${errorMessage(e)}`, "error"));
    this.afterSwitch();
    return tab;
  }

  activate(id: string) {
    const ws = this.store.state.workspace;
    if (!ws.tabs.some((t) => t.id === id)) return;
    if (id === ws.active) { this.go("editor"); this.editor.focus(); return; }
    const tabs = this.captureActive();
    const t = tabs.find((x) => x.id === id)!;
    this.editor.open(id, "", { ...t.cursor, scrollTop: t.scrollTop });
    this.setTabs(tabs, id);
    this.afterSwitch();
  }

  /** Per-tab UI that must follow the active tab. */
  private afterSwitch() {
    const t = this.activeTab();
    void this.renderExercise();
    (this.els.name as HTMLInputElement).value = t.name;
    this.editor.setBuildMarkers([]);
    this.editor.setBuildMarkers([], "gofmt");
    this.store.set({ diagnostics: [] }); // fresh ones arrive from gopls for this tab
    this.console.setDiagnostics([]);
    this.console.setBuildProblems([]);
    this.refreshDirty();
    this.go("editor");
    requestAnimationFrame(() => {
      this.els.tabStrip.querySelector<HTMLElement>(`[data-id="${t.id}"]`)?.scrollIntoView({ block: "nearest", inline: "nearest" });
      this.editor.focus();
    });
  }

  cycleTab(dir: number) {
    const { tabs, active } = this.store.state.workspace;
    if (tabs.length < 2) return;
    const i = tabs.findIndex((t) => t.id === active);
    this.activate(tabs[(i + dir + tabs.length) % tabs.length].id);
  }

  /** Closes a tab, asking first if it holds work not saved as a snippet. */
  async closeTab(id: string) {
    const ws = this.store.state.workspace;
    const tab = ws.tabs.find((t) => t.id === id);
    if (!tab) return;
    if (tab.origin.kind === "learnharness" && tab.origin.ref) {
      try { await backend.saveExercise(tab.origin.ref, this.editor.codeOf(id)); }
      catch (e) { toast(errorMessage(e), "error"); return; }
      this.codeSavers.get(id)?.cancel();
    } else if (this.isDirty(tab)) {
      let saveFirst = false;
      const ok = await openDialog({
        title: `Close ${tab.name}?`,
        body: h("div", { class: "stack" },
          h("p", {}, "This tab has changes that aren't saved as a snippet. Closing it discards them."),
          h("label", { class: "switch" }, h("input", { type: "checkbox", onchange: (e: Event) => { saveFirst = (e.target as HTMLInputElement).checked; } }), h("span", { class: "track" }), h("span", {}, "Save it as a snippet first"))),
        confirm: "Close tab", danger: true,
      });
      if (!ok) return;
      if (saveFirst) {
        try {
          const s = await backend.createSnippet({ name: tab.name.replace(/\.go$/, ""), description: "Saved when its tab was closed.", category: "General", tags: [], code: this.editor.codeOf(id) });
          toast(`Saved as “${s.name}”`, "success");
        } catch (e) { toast(errorMessage(e), "error"); return; }
      }
    }
    const tabs = this.captureActive();
    const i = tabs.findIndex((t) => t.id === id);
    tabs.splice(i, 1);
    this.codeSavers.get(id)?.flush();
    this.codeSavers.delete(id);
    if (!tabs.length) {
      // Never leave the playground empty: closing the last tab gives a fresh
      // main.go. Open it first, then drop the old tab, so the list is never empty.
      this.openTab({ code: NEW_CODE, name: "main.go", origin: { kind: "scratch" }, baseline: "", cursor: { line: 6, column: 2 }, exactName: true });
      this.setTabs(this.store.state.workspace.tabs.filter((t) => t.id !== id));
      this.editor.close(id);
      this.renderTabs();
      return;
    }
    if (id === ws.active) {
      const next = tabs[Math.min(i, tabs.length - 1)];
      this.editor.open(next.id, "", { ...next.cursor, scrollTop: next.scrollTop });
      this.setTabs(tabs, next.id);
      this.afterSwitch();
    } else {
      this.setTabs(tabs);
    }
    this.editor.close(id);
  }

  private renderTabs() {
    const strip = this.els.tabStrip;
    if (!strip || !this.editor) return;
    const { tabs, active } = this.store.state.workspace;
    const originIcon = { example: "sprout", snippet: "bookmark", history: "history" } as const;
    const originText = (t: Tab) => t.origin.kind === "example" ? "A copy of a built-in example"
      : t.origin.kind === "snippet" ? "From your snippets" : t.origin.kind === "history" ? "Restored from history" : "Playground";
    strip.replaceChildren(...tabs.map((t) => {
      const dirty = this.isDirty(t);
      const ic = originIcon[t.origin.kind as keyof typeof originIcon] ?? "file";
      const el = h("div", {
        class: `tab-item${t.id === active ? " active" : ""}${dirty ? " is-dirty" : ""}`,
        role: "tab", "aria-selected": String(t.id === active), "data-id": t.id, tabindex: t.id === active ? "0" : "-1",
        title: `${t.name} — ${originText(t)}${dirty ? " · not saved as a snippet" : ""}`,
        onclick: () => this.activate(t.id),
        onauxclick: (e: Event) => { if ((e as MouseEvent).button === 1) { e.preventDefault(); this.closeTab(t.id); } },
        onkeydown: (e: Event) => { const k = (e as KeyboardEvent).key; if (k === "Enter" || k === " ") { e.preventDefault(); this.activate(t.id); } },
      },
        icon(ic, 13),
        h("span", { class: "name" }, t.name),
        h("span", { class: "dirty", "aria-hidden": "true" }),
        h("button", { class: "tab-close", title: `Close (${mod}+W)`, "aria-label": `Close ${t.name}`,
          onclick: (e: Event) => { e.stopPropagation(); this.closeTab(t.id); } }, icon("close", 13)));
      return el;
    }));
  }

  private onCodeChange(id: string, code: string) {
    if (id === this.store.state.workspace.active) {
      this.store.set({ dirty: this.isDirty(this.activeTab(), code) });
      // Stale build markers would point at the wrong lines now.
      this.editor.setBuildMarkers([]);
    }
    const tabEl = this.els.tabStrip.querySelector(`[data-id="${id}"]`);
    const tab = this.store.state.workspace.tabs.find((t) => t.id === id);
    if (tabEl && tab) tabEl.classList.toggle("is-dirty", this.isDirty(tab, code));
    if (this.store.state.settings.autosave || tab?.origin.kind === "learnharness") {
      this.store.set({ saved: "saving" });
      let saver = this.codeSavers.get(id);
      if (!saver) {
        saver = debounce((c: string) => this.persistCode(id, c), this.store.state.settings.autosaveDelayMs);
        this.codeSavers.set(id, saver);
      }
      saver(code);
    }
  }

  private async persistCode(id: string, code: string) {
    const tab = this.store.state.workspace.tabs.find((t) => t.id === id);
    if (!tab) return;
    try {
      if (tab.origin.kind === "learnharness" && tab.origin.ref) await backend.saveExercise(tab.origin.ref, code);
      await backend.saveTab(id, code); this.store.set({ saved: "saved" }); this.flashSaved();
    }
    catch (e) { this.store.set({ saved: "error" }); toast(`Autosave failed: ${errorMessage(e)}`, "error"); }
  }

  private async persistState() {
    const s = this.store.state;
    const st = { ...s.workspace, tabs: this.captureActive(),
      layout: { ...s.workspace.layout, activeView: s.view, consoleCollapsed: this.console?.collapsed ?? false } };
    try { await backend.saveState(st); } catch { /* reported by code autosave */ }
  }

  private async flushAll() {
    for (const saver of this.codeSavers.values()) saver.flush();
    await Promise.all(this.store.state.workspace.tabs
      .filter((t) => this.store.state.settings.autosave || t.origin.kind === "learnharness")
      .map((t) => this.persistCode(t.id, this.editor.codeOf(t.id))));
    this.saveState.flush();
    await this.persistState();
  }

  private flashSaved() {
    const el = this.els.statusbar.querySelector(".sb-saved");
    el?.classList.add("flash");
    window.setTimeout(() => el?.classList.remove("flash"), 900);
  }

  newExperiment() {
    this.openTab({ code: NEW_CODE, name: "main.go", origin: { kind: "scratch" }, baseline: "", cursor: { line: 6, column: 2 } });
  }

  loadExample(ex: Example) {
    const name = `${ex.id.split("/")[1].replace(/^\d+-/, "")}.go`;
    const already = this.store.state.workspace.tabs.some((t) => t.origin.kind === "example" && t.origin.ref === ex.id);
    this.openTab({ code: ex.code, name, origin: { kind: "example", ref: ex.id }, baseline: ex.code });
    if (ex.problematic && !already) toast(`“${ex.title}” is intentionally broken. Run it to see what happens.`, "warning", 5000);
  }

  private previewExample(ex: Example) {
    openDialog({
      title: ex.title, wide: true, confirm: "Open in a new tab",
      body: h("div", { class: "stack" },
        h("p", { class: "ex-meta" }, `${ex.concept} · ${ex.level}`, ex.problematic ? h("strong", { class: "flag" }, " · intentionally broken") : null),
        h("p", {}, cleanSummary(ex.summary)),
        h("h3", { class: "sub" }, "What to expect"),
        h("p", {}, ex.expected),
        h("pre", { class: "code-preview" }, ex.code)),
      onConfirm: () => { this.loadExample(ex); },
    });
  }

  private async loadSnippet(id: string) {
    try {
      const s = await backend.getSnippet(id);
      this.openTab({ code: s.code, name: `${s.name}.go`.replace(/\.go\.go$/, ".go"), origin: { kind: "snippet", ref: s.id }, baseline: s.code });
    } catch (e) { toast(errorMessage(e), "error"); }
  }

  private restoreHistory(e: HistoryEntry) {
    this.openTab({ code: e.code, name: e.name || "main.go", origin: { kind: "history", ref: e.id }, baseline: e.code });
    this.console.showRecord(e, `${e.name || "main.go"} · ${new Date(e.startedAt).toLocaleString()} (restored, not run)`);
    toast("Opened in a new tab. Press Run when you're ready.", "success");
  }

  private markSaved(id: string, name: string) {
    if (this.activeTab().origin.kind === "learnharness") return;
    const n = name.endsWith(".go") ? name : `${name}.go`;
    (this.els.name as HTMLInputElement).value = n;
    this.patchTab(this.store.state.workspace.active, { name: n, origin: { kind: "snippet", ref: id }, baseline: this.editor.code });
    this.refreshDirty();
  }

  private rename(raw: string) {
    let name = raw.trim().replace(/[\\/]/g, "-") || "main.go";
    if (!name.endsWith(".go")) name += ".go";
    (this.els.name as HTMLInputElement).value = name;
    this.patchTab(this.store.state.workspace.active, { name });
  }

  async saveSnippet() {
    const tab = this.activeTab();
    if (tab.origin.kind === "snippet" && tab.origin.ref) {
      try {
        const cur = await backend.getSnippet(tab.origin.ref);
        await backend.updateSnippet(cur.id, { name: cur.name, description: cur.description, category: cur.category, tags: cur.tags, code: this.editor.code });
        this.markSaved(cur.id, cur.name);
        toast(`Updated “${cur.name}”`, "success", 1800);
        return;
      } catch { /* snippet deleted meanwhile: fall through to "save as" */ }
    }
    await this.snippets.saveCurrent();
  }

  private async takeExercise() {
    try {
      const exercise = await backend.takeLearnHarness();
      if (!exercise) return;
      this.exerciseConnected.add(exercise.id);
      this.openTab({ code: exercise.code, name: "exercise.go", baseline: exercise.baseline,
        origin: { kind: "learnharness", ref: exercise.id } });
      void this.renderExercise();
    } catch (e) { toast(errorMessage(e), "warning", 7000); }
  }

  private async renderExercise() {
    const bar = this.els.exerciseBar;
    const tab = this.activeTab();
    const ref = tab.origin.ref;
    const revision = ++this.exerciseViewRevision;
    bar.hidden = true;
    if (tab.origin.kind !== "learnharness" || !ref) return;
    let exercise: ExerciseDraft;
    try { exercise = await backend.readExercise(ref); }
    catch (e) { if (revision === this.exerciseViewRevision) toast(errorMessage(e), "error"); return; }
    if (revision !== this.exerciseViewRevision) return;
    const ready = this.store.state.settings.learnHarness && this.exerciseConnected.has(ref) && !exercise.closed;
    const busy = this.exerciseBusy.has(ref);
    bar.replaceChildren(
      h("details", { open: true }, h("summary", {}, `LearnHarness · ${exercise.mode === "lesson" ? "Lesson" : "Practice"}`),
        h("div", { class: "exercise-statement" }, exercise.statement)),
      h("div", { class: "exercise-actions" },
        h("button", { class: "btn btn-ghost", disabled: busy, onclick: () => void this.discardExercise(tab.id, ref) }, "Discard draft"),
        h("button", { class: "btn btn-primary", disabled: !ready || busy,
          title: exercise.closed ? "This exercise is closed" : ready ? "Submit the current code" : "Enable the integration and reopen from LearnHarness",
          onclick: () => this.submitExercise(tab.id, exercise) }, busy ? "Submitting…" : "Submit to LearnHarness")),
    );
    bar.hidden = false;
  }

  private async discardExercise(tabId: string, ref: string) {
    if (!await confirmDialog("Discard draft?", "Restore the last submitted code or the starter. Saved snippets and deliveries are kept.", "Discard")) return;
    if (this.store.state.workspace.active !== tabId || this.exerciseBusy.has(ref)) return;
    this.codeSavers.get(tabId)?.cancel();
    try {
      const restored = await backend.discardExercise(ref);
      if (this.store.state.workspace.active === tabId) {
        this.editor.replace(restored.code, { silent: true, resetUndo: true });
        this.patchTab(tabId, { baseline: restored.baseline });
        this.refreshDirty();
      }
      await backend.saveTab(tabId, restored.code);
      void this.renderExercise();
    } catch (e) { toast(errorMessage(e), "error"); }
  }

  private submitExercise(tabId: string, exercise: ExerciseDraft) {
    const thinking = h("textarea", { class: "input", rows: 4, "aria-label": "Reasoning (optional)" });
    thinking.value = exercise.thinking;
    void openDialog({
      title: "Submit to LearnHarness", confirm: "Submit", body: h("div", { class: "stack" },
        h("p", {}, "Send the current code and, optionally, explain your reasoning."), thinking),
      onConfirm: () => {
        if (this.store.state.workspace.active !== tabId || this.exerciseBusy.has(exercise.id)) return false;
        const code = this.editor.codeOf(tabId);
        this.exerciseBusy.add(exercise.id);
        void this.renderExercise();
        void backend.submitExercise(exercise.id, code, thinking.value).then(async (result) => {
          if (result === "saved") {
            const saved = await backend.readExercise(exercise.id);
            if (this.store.state.workspace.tabs.some(t => t.id === tabId)) this.patchTab(tabId, { baseline: saved.baseline });
            toast("Saved in LearnHarness", "success");
          } else if (result === "refused") {
            toast("Open the exercise in LearnHarness and try again. Your draft is saved.", "warning", 7000);
          } else {
            toast("Delivery could not be confirmed. Check the exercise in LearnHarness before submitting again.", "warning", 9000);
          }
        }).catch(e => toast(errorMessage(e), "error", 7000)).finally(() => {
          this.exerciseBusy.delete(exercise.id);
          void this.renderExercise();
        });
      },
    });
  }

  // ======================= run / stop / format =======================

  async run() {
    const st = this.store.state;
    if (isActive(st.run.status)) return;
    if (!st.sdk.found) { this.sdkMissingNotice(st.sdk); return; }
    this.go("editor");
    let code = this.editor.code;
    if (st.settings.formatOnRun) {
      const f = await backend.format(code);
      if (!f.errors?.length && f.changed) { this.editor.applyFormatted(f.code); code = f.code; }
    }
    this.editor.setBuildMarkers([]);
    try {
      this.store.set({ run: { id: null, status: "compiling", startedAt: Date.now() } });
      const id = await backend.run(this.activeTab().name, code);
      this.store.set({ run: { id, status: this.store.state.run.status === "compiling" ? "compiling" : this.store.state.run.status, startedAt: Date.now() } });
      this.console.begin(id, this.activeTab().name);
      // Events may have arrived before we knew the id; replay them.
      for (const e of this.early.splice(0)) if (e.executionId === id) this.onExec(e);
    } catch (e) {
      this.store.set({ run: { id: null, status: "idle", startedAt: 0 } });
      toast(errorMessage(e), "error");
    }
  }

  private early: ExecEvent[] = [];

  private onExec(e: ExecEvent) {
    const run = this.store.state.run;
    if (!run.id) { this.early.push(e); return; }
    if (e.executionId !== run.id) return;
    this.console.handle(e);
    if (e.type === "status" && e.status) this.store.set({ run: { ...run, status: e.status } });
    if (e.type === "result" && e.result) {
      const r = e.result;
      this.store.set({ run: { ...run, status: r.status } });
      if (r.status === "compilation_error") {
        const errs = parseCompilerErrors(r.compiler);
        this.editor.setBuildMarkers(errs);
        this.console.setBuildProblems(errs.map((x) => ({ ...x, severity: "err", source: "go build" })));
      }
    }
  }

  stop() {
    const id = this.store.state.run.id;
    if (id && isActive(this.store.state.run.status)) backend.stop(id).catch((e) => toast(errorMessage(e), "error"));
  }

  async format() {
    try {
      const r = await backend.format(this.editor.code);
      if (r.errors?.length) {
        this.editor.setBuildMarkers(r.errors.map((e) => ({ line: e.line, column: e.column, message: e.message })), "gofmt");
        const first = r.errors[0];
        toast(`Can't format: line ${first.line}: ${first.message}. Your code was not changed.`, "error", 5000);
        return;
      }
      this.editor.setBuildMarkers([], "gofmt");
      if (r.changed) { this.editor.applyFormatted(r.code); toast("Formatted with gofmt", "success", 1400); }
      else toast("Already gofmt-clean", "info", 1400);
    } catch (e) { toast(errorMessage(e), "error"); }
  }

  private renderRun() {
    const { status } = this.store.state.run;
    const active = isActive(status);
    this.els.pill.dataset.status = status;
    (this.els.pill.querySelector(".label") as HTMLElement).textContent = statusLabel[status];
    this.els.stopBtn.hidden = !active;
    (this.els.runBtn as HTMLButtonElement).disabled = active;
    this.els.runBtn.replaceChildren(active ? icon("loader", 14, "spin") : icon("play", 14), active ? statusLabel[status] + "…" : "Run", active ? "" : kbd("Mod+Enter"));
    // A running program may wait for input: put the caret where input goes.
    if (status === "running") window.setTimeout(() => { if (this.store.state.run.status === "running") this.console.focusStdin(); }, 0);
  }

  // ======================= settings & theme =======================

  private applySettings(s: Settings) {
    const prev = this.store.state.settings;
    this.store.set({ settings: s });
    if (s.theme !== prev.theme) this.applyTheme(s.theme, true);
    if (s.zoom !== prev.zoom) this.applyZoom(s.zoom, true);
    this.editor.apply(s);
    if (s.learnHarness !== prev.learnHarness) void this.renderExercise();
    if (s.autosaveDelayMs !== prev.autosaveDelayMs) { for (const sv of this.codeSavers.values()) sv.flush(); this.codeSavers.clear(); }
  }

  private applyTheme(theme: string, animate: boolean) {
    if (animate && !matchMedia("(prefers-reduced-motion: reduce)").matches) {
      document.body.classList.add("theme-transition");
      window.setTimeout(() => document.body.classList.remove("theme-transition"), 500);
    }
    document.documentElement.dataset.theme = theme;
    this.renderThemeButton();
  }

  private renderThemeButton() {
    const btn = this.els.themeBtn;
    if (!btn) return;
    const dark = this.store.state.settings.theme === "songs-of-go";
    btn.replaceChildren(icon(dark ? "moon" : "sun", 16), h("span", { class: "label" }, dark ? "Songs of Go" : "Invitation to Go"));
    btn.title = `Theme: ${dark ? "Songs of Go (dark)" : "Invitation to Go (light)"} — click to switch`;
  }

  // ---------- zoom ----------

  private zoomSaveTimer = 0;
  private hudTimer = 0;

  /** Applies a zoom level: native WebKit page zoom, CSS zoom as a fallback. */
  private applyZoom(z: number, showHud: boolean) {
    backend.setZoom(z).then((native) => {
      document.documentElement.style.setProperty("zoom", native ? "" : String(z));
    }).catch(() => document.documentElement.style.setProperty("zoom", String(z)));
    if (showHud) this.showZoomHud(z);
  }

  private showZoomHud(z: number) {
    let hud = document.querySelector<HTMLElement>(".zoom-hud");
    if (!hud) { hud = h("div", { class: "zoom-hud", role: "status", "aria-live": "polite" }); document.body.appendChild(hud); }
    hud.replaceChildren(icon("search", 15), h("span", {}, `${Math.round(z * 100)} %`));
    hud.classList.add("in");
    clearTimeout(this.hudTimer);
    this.hudTimer = window.setTimeout(() => hud!.classList.remove("in"), 900);
  }

  /** dir: +1 zoom in, -1 zoom out, 0 reset. */
  zoom(dir: number) {
    const cur = this.store.state.settings.zoom || 1;
    let next = 1;
    if (dir > 0) next = ZOOM_STEPS.find((s) => s > cur + 0.001) ?? ZOOM_STEPS[ZOOM_STEPS.length - 1];
    if (dir < 0) next = [...ZOOM_STEPS].reverse().find((s) => s < cur - 0.001) ?? ZOOM_STEPS[0];
    if (next === cur) { this.showZoomHud(cur); return; }
    const s = { ...this.store.state.settings, zoom: next };
    this.applySettings(s);
    clearTimeout(this.zoomSaveTimer); // many quick presses → one write
    this.zoomSaveTimer = window.setTimeout(() => backend.saveSettings(s).catch((e) => toast(errorMessage(e), "error")), 400);
    if (this.store.state.view === "settings") this.settingsView.render();
  }

  async toggleTheme() {
    const s = this.store.state.settings;
    const next = { ...s, theme: s.theme === "songs-of-go" ? "invitation-to-go" : "songs-of-go" };
    this.applySettings(next);
    try { this.applySettings(await backend.saveSettings(next)); } catch (e) { toast(errorMessage(e), "error"); }
    if (this.store.state.view === "settings") this.settingsView.render();
  }

  // ======================= layout =======================

  private restoreLayout() {
    const l = this.store.state.workspace.layout;
    this.setSidebarWidth(l.sidebarWidth);
    if (l.sidebarCollapsed) this.els.shell.classList.add("sidebar-collapsed");
    if (l.consoleCollapsed) this.console.toggleCollapsed(true);
    this.layoutConsole();
    const v = (["editor", "snippets", "history", "learning", "settings", "about"] as View[]).includes(l.activeView as View) ? l.activeView as View : "editor";
    this.go(v);
    this.renderView(); // the store only notifies on change; render the initial view explicitly
    window.addEventListener("resize", () => this.layoutConsole());
  }

  private setSidebarWidth(px: number) {
    const w = Math.round(Math.min(420, Math.max(190, px)));
    document.documentElement.style.setProperty("--sidebar-w", `${w}px`);
    this.store.set({ workspace: { ...this.store.state.workspace, layout: { ...this.store.state.workspace.layout, sidebarWidth: w } } });
  }

  private setConsoleRatio(r: number) {
    const ratio = Math.min(0.85, Math.max(0.12, r));
    this.store.set({ workspace: { ...this.store.state.workspace, layout: { ...this.store.state.workspace.layout, consoleRatio: ratio } } });
    if (this.console.collapsed) this.console.toggleCollapsed(false);
    if (this.console.maximized) this.console.toggleMaximized(false);
    this.layoutConsole();
  }

  private layoutConsole() {
    const area = this.els.editorArea;
    area.classList.toggle("console-max", this.console.maximized);
    if (this.console.collapsed || this.console.maximized) { this.console.el.style.height = ""; return; }
    const ratio = this.store.state.workspace.layout.consoleRatio;
    const total = area.clientHeight || window.innerHeight - 120;
    const px = Math.max(96, Math.min(total - 96, Math.round(total * ratio)));
    this.console.el.style.height = `${px}px`;
  }

  toggleSidebar() {
    const collapsed = !this.els.shell.classList.contains("sidebar-collapsed");
    this.els.shell.classList.toggle("sidebar-collapsed", collapsed);
    this.store.set({ workspace: { ...this.store.state.workspace, layout: { ...this.store.state.workspace.layout, sidebarCollapsed: collapsed } } });
    this.saveState();
  }

  // ======================= status bar =======================

  private renderStatus() {
    const s = this.store.state;
    const sb = this.els.statusbar;
    if (!sb) return;
    const lspLed = s.lsp.state === "ready" ? "ok" : s.lsp.state === "starting" || s.lsp.state === "restarting" ? "busy" : "bad";
    const lspText = s.lsp.state === "ready" ? "gopls" : s.lsp.state === "unavailable" ? "gopls not found" : `gopls ${s.lsp.state}`;
    const errors = s.diagnostics.filter((d) => d.severity === 1).length;
    const warnings = s.diagnostics.length - errors;
    sb.replaceChildren(
      h("button", { class: "sb-item", title: s.sdk.found ? `${s.sdk.sdk.path}` : s.sdk.error ?? "Go not found", onclick: () => this.go("settings") },
        h("span", { class: `led ${s.sdk.found && !s.sdk.error ? "ok" : "bad"}` }), s.sdk.found ? s.sdk.sdk.version.replace(/^go/, "Go ") : "Go SDK missing"),
      h("button", { class: "sb-item", title: s.lsp.message || `gopls ${s.lsp.version ?? ""} — click to ${s.lsp.state === "unavailable" ? "set up" : "restart"}`,
        onclick: () => { if (s.lsp.state === "unavailable") this.go("settings"); else { backend.lspRestart(); toast("Restarting gopls…", "info", 1500); } } },
        h("span", { class: `led ${lspLed}` }), lspText),
      h("span", { class: "sb-item", title: "Programs run with your user's permissions; limits are not a sandbox." }, icon("terminal", 12), "Local runtime"),
      h("button", { class: "sb-item", title: "Problems", onclick: () => { this.go("editor"); this.console.showTab("problems"); } },
        icon("error", 12), String(errors), icon("warning", 12), String(warnings)),
      h("span", { class: "sb-spacer" }),
      h("span", { class: "sb-item" }, statusLabel[s.run.status]),
      h("span", { class: "sb-item mono" }, `Ln ${s.cursor.line}, Col ${s.cursor.column}`),
      Math.abs((s.settings.zoom || 1) - 1) > 0.001
        ? h("button", { class: "sb-item mono", title: `Interface zoom — click to reset (${mod}+0)`, onclick: () => this.zoom(0) }, icon("search", 12), `${Math.round(s.settings.zoom * 100)} %`)
        : "",
      h("span", { class: "sb-item" }, "UTF-8"),
      h("span", { class: "sb-item" }, "Go"),
      h("span", { class: "sb-item sb-saved", title: "Autosave" },
        s.saved === "error" ? icon("warning", 12) : icon("success", 12),
        !s.settings.autosave ? "Autosave off" : s.saved === "saving" ? "Saving…" : s.saved === "error" ? "Not saved" : "Saved"));
  }

  private renderTitle() {
    const s = this.store.state;
    const t = this.activeTab();
    if (t) window.runtime?.WindowSetTitle(`${s.dirty ? "• " : ""}${t.name} — Go's`);
  }

  private sdkMissingNotice(info: SDKInfo) {
    openDialog({
      title: info.found ? "Go SDK not supported" : "Go SDK not found",
      body: h("div", { class: "stack" },
        h("p", {}, info.error ?? "Go's uses the Go toolchain installed on this computer to compile and run programs."),
        h("p", { class: "muted" }, "You can still write, format and save code. Install Go 1.22 or newer from go.dev/dl, or point Go's to an existing installation in Settings.")),
      confirm: "Open Settings",
      onConfirm: () => { this.go("settings"); },
    });
  }

  private async afterDataDeleted() {
    this.applySettings(await backend.getSettings());
    // Start over with a single fresh playground tab.
    const old = new Set(this.store.state.workspace.tabs.map((t) => t.id));
    this.codeSavers.clear();
    const fresh = this.openTab({ code: NEW_CODE, name: "main.go", origin: { kind: "scratch" }, baseline: "", cursor: { line: 6, column: 2 }, exactName: true });
    this.setTabs([fresh], fresh.id);
    for (const id of old) this.editor.close(id);
    this.renderTabs();
    this.console.clear();
    this.settingsView.render();
  }

  // ======================= events & shortcuts =======================

  private wireEvents() {
    on<ExecEvent>("exec:event", (e) => this.onExec(e));
    on<LSPStatus>("lsp:status", (s) => {
      const was = this.store.state.lsp.state;
      this.store.set({ lsp: s });
      this.editor.lsp.setEnabled(s.state === "ready");
      if (s.state !== "ready") { this.store.set({ diagnostics: [] }); this.console.setDiagnostics([]); }
      if (s.state === "failed" && was !== "failed") toast("gopls stopped working. Editing and running still work.", "warning", 6000);
      if (this.store.state.view === "settings") this.settingsView.render();
    });
    on<Diagnostics>("lsp:diagnostics", (d) => {
      // Ignore diagnostics for an older version of the text.
      if (d.version && d.version < this.editor.lsp.version()) return;
      const list = d.diagnostics ?? [];
      this.editor.setDiagnostics(list);
      this.console.setDiagnostics(list);
      this.store.set({ diagnostics: list });
    });
    on<SDKInfo>("sdk:changed", (info) => this.store.set({ sdk: info }));
    on("app:before-close", async () => { await this.flushAll(); backend.flushDone(); });
    // Initial status may have changed before listeners existed.
    backend.lspStatus().then((s) => { this.store.set({ lsp: s }); this.editor.lsp.setEnabled(s.state === "ready"); });
  }

  private wireShortcuts() {
    // Zoom is handled in the capture phase, before Monaco sees the key, and by
    // e.key so it works on any keyboard layout (e.g. the "+" key on Spanish layouts).
    window.addEventListener("keydown", (e) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey) return;
      let dir: number | null = null;
      if (e.key === "+" || e.key === "=" || e.code === "NumpadAdd") dir = 1;
      else if (e.key === "-" || e.key === "_" || e.code === "NumpadSubtract") dir = -1;
      else if (e.key === "0" || e.code === "Numpad0") dir = 0;
      if (dir === null) return;
      e.preventDefault();
      e.stopPropagation();
      this.zoom(dir);
    }, true);
    // Tab shortcuts, also in the capture phase so Monaco and WebKit don't take them.
    window.addEventListener("keydown", (e) => {
      if (!(e.ctrlKey || e.metaKey) || e.altKey || document.querySelector(".overlay, .welcome")) return;
      const k = e.key.toLowerCase();
      let act: (() => void) | null = null;
      if (k === "w" && !e.shiftKey) act = () => this.closeTab(this.store.state.workspace.active);
      // Ctrl+Shift+Tab is usually taken by GTK focus navigation on Linux;
      // Ctrl+PageUp is the reliable "previous tab" shortcut.
      else if (e.key === "Tab") act = () => this.cycleTab(e.shiftKey ? -1 : 1);
      else if (e.key === "PageDown") act = () => this.cycleTab(1);
      else if (e.key === "PageUp") act = () => this.cycleTab(-1);
      else if (k === "n" && !e.shiftKey) act = () => this.newExperiment();
      if (!act) return;
      e.preventDefault();
      e.stopPropagation();
      act();
    }, true);
    window.addEventListener("wheel", (e) => {
      if (!(e.ctrlKey || e.metaKey)) return;
      e.preventDefault();
      e.stopPropagation();
      this.zoom(e.deltaY < 0 ? 1 : -1);
    }, { capture: true, passive: false });
    document.addEventListener("keydown", (e) => {
      const m = e.ctrlKey || e.metaKey;
      if (this.editor.hasFocus() && !(m && e.key === "f")) return; // the editor has its own bindings
      if (document.querySelector(".overlay, .welcome")) return;
      const k = e.key.toLowerCase();
      let id = "";
      if (m && e.shiftKey && e.key === "Enter") id = "stop";
      else if (m && e.key === "Enter") id = "run";
      else if (m && e.shiftKey && k === "p") id = "palette";
      else if (m && k === "s") id = "saveSnippet";
      else if (m && k === "n") id = "newExperiment";
      else if (m && e.key === ",") id = "settings";
      else if (m && k === "b") id = "toggleSidebar";
      else if (m && k === "j") id = "toggleConsole";
      else if (m && k === "f" && this.store.state.view === "editor" && !this.editor.hasFocus()) id = "findOutput";
      else if (e.shiftKey && e.altKey && k === "f") id = "format";
      else if (e.key === "F1") id = "palette";
      if (id) { e.preventDefault(); this.command(id); }
    });
  }

  command(id: string) {
    const run: Record<string, () => void> = {
      run: () => this.run(),
      stop: () => this.stop(),
      saveSnippet: () => this.saveSnippet(),
      newExperiment: () => this.newExperiment(),
      settings: () => this.go("settings"),
      toggleSidebar: () => this.toggleSidebar(),
      toggleConsole: () => this.console.toggleCollapsed(),
      format: () => this.format(),
      findOutput: () => this.console.toggleSearch(true),
      palette: () => openPalette(this.commands()),
    };
    run[id]?.();
  }

  private commands(): Command[] {
    const idle = () => !isActive(this.store.state.run.status);
    const cmds: Command[] = [
      { id: "run", title: "Run", group: "Execution", icon: "play", keys: "Mod+Enter", enabled: idle, run: () => this.run() },
      { id: "stop", title: "Stop", group: "Execution", icon: "stop", keys: "Mod+Shift+Enter", enabled: () => !idle(), run: () => this.stop() },
      { id: "format", title: "Format with gofmt", group: "Editor", icon: "format", keys: "Shift+Alt+F", run: () => this.format() },
      { id: "find", title: "Find in editor", group: "Editor", icon: "search", keys: "Mod+F", run: () => { this.go("editor"); this.editor.find(); } },
      { id: "new", title: "New experiment (new tab)", group: "Workspace", icon: "plus", keys: "Mod+N", run: () => this.newExperiment() },
      { id: "closeTab", title: "Close tab", group: "Workspace", icon: "close", keys: "Mod+W", run: () => this.closeTab(this.store.state.workspace.active) },
      { id: "nextTab", title: "Next tab", group: "Workspace", icon: "editor", keys: "Mod+PageDown", run: () => this.cycleTab(1) },
      { id: "prevTab", title: "Previous tab", group: "Workspace", icon: "editor", keys: "Mod+PageUp", run: () => this.cycleTab(-1) },
      { id: "save", title: "Save as snippet", group: "Workspace", icon: "bookmark", keys: "Mod+S", run: () => this.saveSnippet() },
      { id: "export", title: "Export current code as .go file", group: "Workspace", icon: "download", run: async () => {
        try { const p = await backend.exportCode(this.activeTab().name, this.editor.code); if (p) toast(`Exported to ${p}`, "success"); } catch (e) { toast(errorMessage(e), "error"); } } },
      { id: "editor", title: "Go to Editor", group: "Navigate", icon: "editor", run: () => this.go("editor") },
      { id: "snippets", title: "Go to Snippets", group: "Navigate", icon: "bookmark", run: () => this.go("snippets") },
      { id: "history", title: "Go to History", group: "Navigate", icon: "history", run: () => this.go("history") },
      { id: "learning", title: "Go to Learning library", group: "Navigate", icon: "book", run: () => this.go("learning") },
      { id: "settings", title: "Open Settings", group: "Navigate", icon: "settings", keys: "Mod+,", run: () => this.go("settings") },
      { id: "about", title: "About Go's", group: "Navigate", icon: "disc", run: () => this.go("about") },
      { id: "welcome", title: "Show welcome screen", group: "Navigate", icon: "flower", run: () => this.showWelcome() },
      { id: "theme", title: "Switch theme", group: "Appearance", icon: "moon", run: () => this.toggleTheme() },
      { id: "zoomIn", title: "Zoom in", group: "Appearance", icon: "plus", keys: "Mod++", run: () => this.zoom(1) },
      { id: "zoomOut", title: "Zoom out", group: "Appearance", icon: "minimize", keys: "Mod+-", run: () => this.zoom(-1) },
      { id: "zoomReset", title: "Reset zoom (100 %)", group: "Appearance", icon: "restore", keys: "Mod+0", run: () => this.zoom(0) },
      { id: "sidebar", title: "Toggle sidebar", group: "Appearance", icon: "collapse", keys: "Mod+B", run: () => this.toggleSidebar() },
      { id: "console", title: "Toggle console", group: "Appearance", icon: "terminal", keys: "Mod+J", run: () => this.console.toggleCollapsed() },
      { id: "clear", title: "Clear console", group: "Console", icon: "clear", run: () => this.console.clear() },
      { id: "problems", title: "Show problems", group: "Console", icon: "warning", run: () => { this.go("editor"); this.console.showTab("problems"); } },
      { id: "lsp", title: "Restart language server (gopls)", group: "Toolchain", icon: "refresh", run: () => backend.lspRestart() },
      { id: "sdk", title: "Detect Go SDK again", group: "Toolchain", icon: "refresh", run: async () => { const i = await backend.redetectSDK(); this.store.set({ sdk: i }); toast(i.found ? `Using ${i.sdk.version}` : "Go SDK not found", i.found ? "success" : "error"); } },
      { id: "shortcuts", title: "Keyboard shortcuts", group: "Help", icon: "keyboard", run: () => this.showShortcuts() },
    ];
    return cmds.concat(this.exampleCommands);
  }

  private exampleCommands: Command[] = [];

  private showShortcuts() {
    const rows: [string, string][] = [
      ["Run", "Mod+Enter"], ["Stop", "Mod+Shift+Enter"], ["Save snippet", "Mod+S"], ["Format", "Shift+Alt+F"],
      ["New experiment (tab)", "Mod+N"], ["Close tab", "Mod+W"], ["Next tab", "Mod+Tab"], ["Next tab", "Mod+PageDown"], ["Previous tab", "Mod+PageUp"], ["Find in editor", "Mod+F"], ["Settings", "Mod+,"], ["Toggle sidebar", "Mod+B"],
      ["Toggle console", "Mod+J"], ["Zoom in", "Mod++"], ["Zoom out", "Mod+-"], ["Reset zoom", "Mod+0"], ["Command palette", "Mod+Shift+P"], ["Monaco commands", "F1"], ["Send EOF to stdin", "Ctrl+D"],
    ];
    openDialog({
      title: "Keyboard shortcuts", cancel: null, confirm: "Close",
      body: h("table", { class: "shortcuts" }, ...rows.map(([a, k]) => h("tr", {}, h("td", {}, a), h("td", {}, kbd(k))))),
    });
  }

  setExamples(cmds: Command[]) { this.exampleCommands = cmds; }
}

const app = new App();
app.start().then(() => {
  if (!backend.available()) return;
  backend.learningCatalog().then((cats) => {
    app.setExamples(cats.flatMap((c) => c.examples.map((ex) => ({
      id: `ex:${ex.id}`, title: ex.title, group: `Example · ${c.title}`, icon: ex.problematic ? "warning" as const : "sprout" as const,
      run: () => app.loadExample(ex),
    }))));
  });
}).catch((e) => {
  document.body.appendChild(h("pre", { class: "fatal" }, `Go's failed to start:\n${errorMessage(e)}`));
});
