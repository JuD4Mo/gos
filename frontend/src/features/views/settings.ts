import { h, clear, mod } from "../../components/dom";
import { icon } from "../../components/icons";
import { openDialog, confirmDialog } from "../../components/dialog";
import { toast } from "../../components/toast";
import { backend, errorMessage, type Bootstrap, type LSPStatus, type SDKInfo, type Settings } from "../../services/backend";

export interface SettingsHost {
  settings(): Settings;
  apply(s: Settings): void;
  sdk(): SDKInfo;
  lsp(): LSPStatus;
  paths(): Bootstrap["paths"];
  setSDK(info: SDKInfo): void;
  afterDataDeleted(): void;
}

type Key = keyof Settings;

/** Settings are saved as soon as a control changes; there is no Save button to forget. */
export class SettingsView {
  readonly el: HTMLElement;
  private body: HTMLElement;
  private timer = 0;

  constructor(private host: SettingsHost) {
    this.body = h("div", { class: "settings" });
    this.el = h("section", { class: "view view-page view-settings", "aria-label": "Settings" },
      h("div", { class: "page narrow" },
        h("header", { class: "page-head" },
          h("div", {},
            h("p", { class: "kicker" }, "Preferences"),
            h("h1", {}, "Settings"),
            h("p", { class: "lede" }, "Changes are saved automatically.")),
          h("div", { class: "head-actions" },
            h("button", { class: "btn btn-ghost", onclick: () => this.reset() }, icon("restore", 15), "Restore defaults"))),
        this.body));
  }

  render() {
    const s = this.host.settings();
    clear(this.body);
    const update = (k: Key, v: unknown) => this.save({ ...this.host.settings(), [k]: v } as Settings);

    const toggle = (k: Key, label: string, hint?: string) => {
      const input = h("input", { type: "checkbox", onchange: (e: Event) => update(k, (e.target as HTMLInputElement).checked) });
      input.checked = Boolean(s[k]);
      return row(label, hint, h("label", { class: "switch" }, input, h("span", { class: "track" }), h("span", { class: "sr-only" }, label)));
    };
    const number = (k: Key, label: string, min: number, max: number, unit: string, hint?: string) => {
      const input = h("input", { class: "input num", type: "number", min, max, value: Number(s[k]), "aria-label": label });
      input.addEventListener("change", () => {
        const v = Math.round(Number(input.value));
        if (Number.isFinite(v)) update(k, Math.min(max, Math.max(min, v)));
      });
      return row(label, hint, h("div", { class: "with-unit" }, input, h("span", {}, unit)));
    };
    const select = (k: Key, label: string, options: [string | number, string][], hint?: string) => {
      const sel = h("select", { class: "select", "aria-label": label, onchange: (e: Event) => {
        const raw = (e.target as HTMLSelectElement).value;
        update(k, typeof s[k] === "number" ? Number(raw) : raw);
      } }, ...options.map(([v, l]) => h("option", { value: String(v) }, l)));
      sel.value = String(s[k]);
      return row(label, hint, sel);
    };
    const path = (k: "goBinary" | "goplsBinary", label: string, hint: string) => {
      const input = h("input", { class: "input mono", value: s[k], placeholder: "Auto-detect", spellcheck: "false", "aria-label": label });
      input.addEventListener("change", () => update(k, input.value.trim()));
      const browse = h("button", { class: "btn", onclick: async () => {
        try { const p = await backend.pickExecutable(`Choose the ${k === "goBinary" ? "go" : "gopls"} executable`); if (p) { input.value = p; update(k, p); } }
        catch (e) { toast(errorMessage(e), "error"); }
      } }, icon("folder", 14), "Browse");
      return row(label, hint, h("div", { class: "path-row" }, input, browse));
    };

    const sdk = this.host.sdk();
    const lsp = this.host.lsp();
    const paths = this.host.paths();

    this.body.append(
      group("Appearance",
        select("theme", "Theme", [["songs-of-go", "Songs of Go — dark"], ["invitation-to-go", "Invitation to Go — light"]]),
        select("zoom", "Interface zoom", [[0.5, "50 %"], [0.67, "67 %"], [0.75, "75 %"], [0.8, "80 %"], [0.9, "90 %"], [1, "100 %"], [1.1, "110 %"], [1.25, "125 %"], [1.5, "150 %"], [1.75, "175 %"], [2, "200 %"]],
          `Scales the whole app. Shortcuts: ${mod}++ / ${mod}+- / ${mod}+0, or ${mod} + mouse wheel.`),
        number("fontSize", "Editor font size", 10, 32, "px"),
        toggle("ligatures", "Font ligatures", "JetBrains Mono ligatures such as := and != rendered as single glyphs."),
      ),
      group("Editor",
        select("tabSize", "Tab width", [[2, "2"], [4, "4"], [8, "8"]]),
        toggle("insertSpaces", "Indent with spaces", "gofmt uses tabs; Format always produces tabs."),
        toggle("wordWrap", "Word wrap"),
        toggle("minimap", "Minimap"),
        toggle("formatOnRun", "Format before running", "Runs gofmt on the code each time you press Run."),
        toggle("autosave", "Autosave the experiment", "The code is saved locally and restored when you reopen Go's."),
        number("autosaveDelayMs", "Autosave delay", 200, 10000, "ms"),
      ),
      group("Integrations",
        toggle("learnHarness", "LearnHarness integration", "Open Go exercises from LearnHarness and submit them from this editor."),
      ),
      group("Execution",
        number("compileTimeoutSec", "Compile timeout", 5, 600, "s"),
        number("runTimeoutSec", "Run timeout", 1, 3600, "s"),
        number("maxOutputKiB", "Output limit", 16, 65536, "KiB", "The program is stopped when its output exceeds this size."),
        toggle("enforceStdlib", "Standard library only", "Reject imports outside the Go standard library before compiling. Modules are never downloaded either way."),
        toggle("raceDetector", "Race detector (-race)", sdk.sdk?.cgo ? "Builds with -race to report data races. Slower builds and runs." : "Requires cgo and a C compiler, which were not detected."),
        h("p", { class: "note" }, icon("info", 14), h("span", {}, "These limits keep Go's responsive. They are not a sandbox: your programs run with your user's permissions, like `go run` in a terminal.")),
      ),
      group("Toolchain",
        h("div", { class: "tool-card" },
          h("div", { class: "tool-state" }, h("span", { class: `led ${sdk.found && !sdk.error ? "ok" : "bad"}` }),
            h("strong", {}, "Go SDK"), h("span", {}, sdk.found ? `${sdk.sdk.version} · ${sdk.sdk.goos}/${sdk.sdk.goarch}` : "not found")),
          h("code", {}, sdk.found ? sdk.sdk.path : sdk.error ?? ""),
          h("button", { class: "btn btn-ghost", onclick: async () => {
            const info = await backend.redetectSDK(); this.host.setSDK(info); this.render();
            toast(info.found ? `Found ${info.sdk.version}` : "Go SDK not found", info.found ? "success" : "error");
          } }, icon("refresh", 14), "Detect again")),
        path("goBinary", "Go executable", "Leave empty to detect it from PATH and common install locations."),
        h("div", { class: "tool-card" },
          h("div", { class: "tool-state" }, h("span", { class: `led ${lsp.state === "ready" ? "ok" : lsp.state === "starting" || lsp.state === "restarting" ? "busy" : "bad"}` }),
            h("strong", {}, "gopls"), h("span", {}, lsp.state === "ready" ? `ready · ${lsp.version ?? ""}` : lsp.state)),
          h("code", {}, lsp.path || lsp.message || ""),
          lsp.state === "unavailable"
            ? h("button", { class: "btn", onclick: () => this.installGopls() }, icon("download", 14), "Install gopls…")
            : h("button", { class: "btn btn-ghost", onclick: () => { backend.lspRestart(); toast("Restarting gopls…"); } }, icon("refresh", 14), "Restart")),
        path("goplsBinary", "gopls executable", "Leave empty to use gopls from PATH or $GOPATH/bin."),
      ),
      group("History",
        toggle("historyEnabled", "Record runs"),
        number("historyMaxEntries", "Keep at most", 1, 5000, "runs"),
        number("historyMaxAgeDays", "Delete runs older than", 0, 3650, "days", "0 keeps runs forever."),
      ),
      group("Local data",
        h("p", { class: "muted" }, "Everything stays on this computer. Go's has no telemetry and never uploads code or output."),
        h("dl", { class: "paths" },
          h("dt", {}, "Settings"), h("dd", {}, h("code", {}, paths.config)),
          h("dt", {}, "Snippets & history"), h("dd", {}, h("code", {}, paths.data)),
          h("dt", {}, "Session"), h("dd", {}, h("code", {}, paths.state)),
          h("dt", {}, "Cache"), h("dd", {}, h("code", {}, paths.cache))),
        h("div", {}, h("button", { class: "btn btn-danger", onclick: () => this.deleteData() }, icon("trash", 14), "Delete all local data…")),
      ),
    );
  }

  private save(next: Settings) {
    this.host.apply(next); // optimistic: the UI reflects the change at once
    clearTimeout(this.timer);
    this.timer = window.setTimeout(async () => {
      try {
        const saved = await backend.saveSettings(next);
        this.host.apply(saved);
      } catch (e) { toast(`Could not save settings: ${errorMessage(e)}`, "error"); }
    }, 250);
  }

  private async reset() {
    if (!(await confirmDialog("Restore defaults?", "All preferences return to their original values.", "Restore"))) return;
    try { this.host.apply(await backend.resetSettings()); this.render(); toast("Defaults restored", "success"); }
    catch (e) { toast(errorMessage(e), "error"); }
  }

  private async installGopls() {
    const ok = await confirmDialog("Install gopls?",
      "This runs `go install golang.org/x/tools/gopls@latest`, which downloads gopls through the Go module proxy. It is the only action in Go's that uses the network, and it only happens now because you asked.",
      "Download and install");
    if (!ok) return;
    toast("Installing gopls… this can take a minute.", "info", 6000);
    try {
      const out = await backend.installGopls();
      toast("gopls installed. Starting the language server…", "success");
      if (out.trim()) console.info(out);
    } catch (e) {
      openDialog({ title: "Installation failed", body: h("pre", {}, errorMessage(e)), cancel: null, confirm: "Close" });
    }
  }

  private async deleteData() {
    const ok = await confirmDialog("Delete all local data?",
      "Snippets, history and the saved session are deleted and settings are reset. Exported .go files are not touched. This cannot be undone.",
      "Delete everything", true);
    if (!ok) return;
    try { await backend.deleteLocalData(); this.host.afterDataDeleted(); toast("Local data deleted"); }
    catch (e) { toast(errorMessage(e), "error"); }
  }
}

function group(title: string, ...rows: Node[]) {
  return h("section", { class: "set-group" }, h("h2", {}, title), h("div", { class: "set-rows" }, ...rows));
}

function row(label: string, hint: string | undefined, control: Node) {
  return h("div", { class: "set-row" },
    h("div", { class: "set-label" }, h("span", {}, label), hint ? h("small", {}, hint) : null),
    h("div", { class: "set-control" }, control));
}
