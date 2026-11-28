import { h, clear, relativeTime, duration } from "../../components/dom";
import { icon, type IconName } from "../../components/icons";
import { sprig } from "../../components/art";
import { confirmDialog } from "../../components/dialog";
import { toast } from "../../components/toast";
import { backend, errorMessage, type HistoryEntry, type HistorySummary, type Status } from "../../services/backend";
import { statusLabel } from "../../application/store";

const statusIcon: Record<Status, IconName> = {
  idle: "info", compiling: "loader", running: "loader", success: "success", compilation_error: "error",
  runtime_error: "panic", cancelled: "ban", timeout: "hourglass", output_limit: "warning", internal_error: "error",
};
const statusClass = (s: Status) =>
  s === "success" ? "ok" : s === "cancelled" || s === "timeout" || s === "output_limit" ? "warn" : "bad";

export interface HistoryActions {
  restore(entry: HistoryEntry): void;
  showOutput(entry: HistoryEntry): void;
}

export class HistoryView {
  readonly el: HTMLElement;
  private list: HTMLElement;
  private filter: HTMLSelectElement;
  private items: HistorySummary[] = [];

  constructor(private a: HistoryActions) {
    this.filter = h("select", { class: "select", "aria-label": "Filter by status", onchange: () => this.render() },
      h("option", { value: "" }, "All results"), h("option", { value: "ok" }, "Successful"),
      h("option", { value: "bad" }, "Errors"), h("option", { value: "warn" }, "Stopped / timed out"));
    this.list = h("div", { class: "hist-list", role: "list" });
    this.el = h("section", { class: "view view-page view-history", "aria-label": "History" },
      h("div", { class: "page" },
        h("header", { class: "page-head" },
          h("div", {},
            h("p", { class: "kicker" }, "Every take"),
            h("h1", {}, "History"),
            h("p", { class: "lede" }, "Each run is recorded with its code and output. Restoring loads the code into the editor; it never runs it.")),
          h("div", { class: "head-actions" },
            this.filter,
            h("button", { class: "btn btn-danger", onclick: () => this.clearAll() }, icon("trash", 15), "Clear history"))),
        this.list));
  }

  async refresh() {
    try { this.items = (await backend.listHistory()) ?? []; this.render(); }
    catch (e) { toast(errorMessage(e), "error"); }
  }

  private render() {
    clear(this.list);
    const f = this.filter.value;
    const items = this.items.filter((i) => !f || statusClass(i.status) === f);
    if (!items.length) {
      const empty = h("div", { class: "empty" }, h("div", { class: "empty-art" }),
        h("p", {}, this.items.length ? "No runs with that result." : "No runs yet."),
        h("small", {}, "Every time you press Run, a take is kept here."));
      (empty.firstChild as HTMLElement).innerHTML = sprig();
      this.list.appendChild(empty);
      return;
    }
    for (const it of items) {
      const cls = statusClass(it.status);
      this.list.appendChild(h("article", { class: "hist", role: "listitem" },
        h("span", { class: `hist-status ${cls}` }, icon(statusIcon[it.status], 15), h("span", {}, statusLabel[it.status])),
        h("div", { class: "hist-main" },
          h("div", { class: "hist-top" },
            h("span", { class: "hist-name" }, it.name || "main.go"),
            h("span", { class: "hist-when", title: new Date(it.startedAt).toLocaleString() }, relativeTime(it.startedAt))),
          h("code", { class: "hist-code" }, it.preview || "—")),
        h("div", { class: "hist-meta" },
          h("span", {}, `build ${duration(it.compileMs)}`),
          it.status !== "compilation_error" ? h("span", {}, `run ${duration(it.runMs)}`) : null,
          it.exitCode !== undefined && it.exitCode !== null ? h("span", {}, `exit ${it.exitCode}`) : null,
          it.truncated ? h("span", { title: "Output was truncated" }, "truncated") : null),
        h("div", { class: "hist-actions" },
          h("button", { class: "btn btn-ghost", title: "Show this run's output in the console", onclick: () => this.open(it.id, "output") }, icon("terminal", 14), "Output"),
          h("button", { class: "btn", title: "Load this code into the editor (does not run it)", onclick: () => this.open(it.id, "restore") }, icon("restore", 14), "Restore"),
          h("button", { class: "icon-btn sm danger", title: "Delete entry", onclick: () => this.remove(it.id) }, icon("trash", 14)))));
    }
  }

  private async open(id: string, what: "output" | "restore") {
    try {
      const e = await backend.getHistory(id);
      if (what === "restore") this.a.restore(e); else this.a.showOutput(e);
    } catch (err) { toast(errorMessage(err), "error"); }
  }

  private async remove(id: string) {
    try { await backend.deleteHistory(id); this.items = this.items.filter((i) => i.id !== id); this.render(); }
    catch (e) { toast(errorMessage(e), "error"); }
  }

  private async clearAll() {
    if (!this.items.length) return;
    if (!(await confirmDialog("Clear history?", `All ${this.items.length} recorded runs and their output will be deleted.`, "Clear history", true))) return;
    try { await backend.clearHistory(); this.items = []; this.render(); toast("History cleared"); }
    catch (e) { toast(errorMessage(e), "error"); }
  }
}
