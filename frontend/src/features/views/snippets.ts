import { h, clear, relativeTime } from "../../components/dom";
import { icon } from "../../components/icons";
import { sprig } from "../../components/art";
import { openDialog, confirmDialog } from "../../components/dialog";
import { toast } from "../../components/toast";
import { backend, errorMessage, type SnippetInput, type SnippetSummary } from "../../services/backend";

export interface SnippetActions {
  load(id: string): void;
  currentCode(): string;
  currentName(): string;
  onSaved(id: string, name: string): void;
}

/** Form used for "Save snippet" and "Edit details". */
export function snippetForm(initial: Partial<SnippetInput>, categories: string[]) {
  const name = h("input", { class: "input", value: initial.name ?? "", placeholder: "Worker pool with results", maxlength: "120", required: true });
  const category = h("input", { class: "input", value: initial.category ?? "", placeholder: "Concurrency", list: "snippet-cats" });
  const tags = h("input", { class: "input", value: (initial.tags ?? []).join(", "), placeholder: "channels, waitgroup" });
  const desc = h("textarea", { class: "textarea", placeholder: "What were you trying out?" }, initial.description ?? "");
  const form = h("div", { class: "form-grid" },
    h("label", { class: "field span-2" }, h("span", {}, "Name"), name),
    h("label", { class: "field" }, h("span", {}, "Category"), category),
    h("label", { class: "field" }, h("span", {}, "Tags (comma separated)"), tags),
    h("label", { class: "field span-2" }, h("span", {}, "Description"), desc),
    h("datalist", { id: "snippet-cats" }, ...categories.map((c) => h("option", { value: c }))));
  return {
    form,
    value: (code: string): SnippetInput => ({
      name: name.value, category: category.value, description: desc.value,
      tags: tags.value.split(",").map((t) => t.trim()).filter(Boolean), code,
    }),
    valid: () => { const ok = name.value.trim() !== ""; if (!ok) name.focus(); return ok; },
  };
}

export class SnippetsView {
  readonly el: HTMLElement;
  private list: HTMLElement;
  private search: HTMLInputElement;
  private catSel: HTMLSelectElement;
  private sortSel: HTMLSelectElement;
  private tagRow: HTMLElement;
  private tag = "";
  private timer = 0;

  constructor(private a: SnippetActions) {
    this.search = h("input", { class: "input", type: "search", placeholder: "Search names, tags and code…", "aria-label": "Search snippets" });
    this.search.addEventListener("input", () => { clearTimeout(this.timer); this.timer = window.setTimeout(() => this.refresh(), 150); });
    this.catSel = h("select", { class: "select", "aria-label": "Category", onchange: () => this.refresh() });
    this.sortSel = h("select", { class: "select", "aria-label": "Sort", onchange: () => this.refresh() },
      h("option", { value: "updated" }, "Recently edited"), h("option", { value: "created" }, "Recently created"), h("option", { value: "name" }, "Name A–Z"));
    this.tagRow = h("div", { class: "chips tag-row" });
    this.list = h("div", { class: "snip-list", role: "list" });
    this.el = h("section", { class: "view view-page view-snippets", "aria-label": "Snippets" },
      h("div", { class: "page" },
        h("header", { class: "page-head" },
          h("div", {},
            h("p", { class: "kicker" }, "Your collection"),
            h("h1", {}, "Snippets"),
            h("p", { class: "lede" }, "Experiments worth keeping. Load one into the editor, or export it as a .go file.")),
          h("div", { class: "head-actions" },
            h("button", { class: "btn", onclick: () => this.importFiles() }, icon("upload", 15), "Import .go"),
            h("button", { class: "btn btn-primary", onclick: () => this.saveCurrent() }, icon("plus", 15), "Save current"))),
        h("div", { class: "toolbar-row" },
          h("div", { class: "input-icon grow" }, icon("search", 14), this.search),
          this.catSel, this.sortSel),
        this.tagRow,
        this.list));
  }

  focusSearch() { this.search.focus(); }

  async refresh() {
    try {
      const facets = await backend.snippetFacets();
      const cat = this.catSel.value;
      clear(this.catSel);
      this.catSel.append(h("option", { value: "" }, "All categories"), ...facets.categories.map((c) => h("option", { value: c }, c)));
      this.catSel.value = facets.categories.includes(cat) ? cat : "";
      if (this.tag && !facets.tags.includes(this.tag)) this.tag = "";
      clear(this.tagRow);
      for (const t of facets.tags) {
        this.tagRow.appendChild(h("button", { class: "chip", "aria-pressed": String(t === this.tag),
          onclick: () => { this.tag = this.tag === t ? "" : t; this.refresh(); } }, `#${t}`));
      }
      const items = await backend.listSnippets({ text: this.search.value, category: this.catSel.value, tag: this.tag, sort: this.sortSel.value });
      this.render(items ?? [], facets.categories.length > 0 || Boolean(this.search.value));
    } catch (e) {
      toast(errorMessage(e), "error");
    }
  }

  private render(items: SnippetSummary[], filtered: boolean) {
    clear(this.list);
    if (!items.length) {
      this.list.appendChild(h("div", { class: "empty" },
        h("div", { class: "empty-art" }),
        h("p", {}, filtered ? "Nothing matches those filters." : "Your collection is empty."),
        h("small", {}, filtered ? "Try another word or clear the filters." : "Press Ctrl+S in the editor to keep the current experiment.")));
      (this.list.querySelector(".empty-art") as HTMLElement).innerHTML = sprig();
      return;
    }
    for (const s of items) {
      this.list.appendChild(h("article", { class: "snip", role: "listitem" },
        h("button", { class: "snip-main", onclick: () => this.a.load(s.id), title: "Load into editor" },
          h("div", { class: "snip-top" },
            h("span", { class: "snip-name" }, s.name),
            h("span", { class: "snip-cat" }, s.category),
            h("span", { class: "snip-date", title: new Date(s.updatedAt).toLocaleString() }, relativeTime(s.updatedAt))),
          s.description ? h("p", { class: "snip-desc" }, s.description) : null,
          h("pre", { class: "snip-code" }, s.preview || "// empty"),
          s.tags.length ? h("div", { class: "snip-tags" }, ...s.tags.map((t) => h("span", { class: "chip" }, `#${t}`))) : null),
        h("div", { class: "snip-actions" },
          h("button", { class: "icon-btn sm", title: "Edit details", onclick: () => this.edit(s) }, icon("edit", 14)),
          h("button", { class: "icon-btn sm", title: "Duplicate", onclick: () => this.duplicate(s.id) }, icon("duplicate", 14)),
          h("button", { class: "icon-btn sm", title: "Export as .go", onclick: () => this.exportOne(s.id) }, icon("download", 14)),
          h("button", { class: "icon-btn sm danger", title: "Delete", onclick: () => this.remove(s) }, icon("trash", 14)))));
    }
  }

  async saveCurrent() {
    const facets = await backend.snippetFacets().catch(() => ({ categories: [], tags: [] }));
    const f = snippetForm({ name: this.a.currentName().replace(/\.go$/, "") }, facets.categories);
    await openDialog({
      title: "Save as snippet", body: f.form, confirm: "Save snippet",
      onConfirm: async () => {
        if (!f.valid()) return false;
        try {
          const s = await backend.createSnippet(f.value(this.a.currentCode()));
          this.a.onSaved(s.id, s.name);
          toast(`Saved “${s.name}”`, "success");
          this.refresh();
        } catch (e) { toast(errorMessage(e), "error"); return false; }
      },
    });
  }

  private async edit(s: SnippetSummary) {
    const facets = await backend.snippetFacets();
    const f = snippetForm(s, facets.categories);
    await openDialog({
      title: "Edit snippet", body: f.form, confirm: "Save changes",
      onConfirm: async () => {
        if (!f.valid()) return false;
        try {
          const full = await backend.getSnippet(s.id);
          await backend.updateSnippet(s.id, f.value(full.code));
          toast("Snippet updated", "success");
          this.refresh();
        } catch (e) { toast(errorMessage(e), "error"); return false; }
      },
    });
  }

  private async duplicate(id: string) {
    try { const d = await backend.duplicateSnippet(id); toast(`Created “${d.name}”`, "success"); this.refresh(); }
    catch (e) { toast(errorMessage(e), "error"); }
  }

  private async exportOne(id: string) {
    try { const p = await backend.exportSnippet(id); if (p) toast(`Exported to ${p}`, "success", 4500); }
    catch (e) { toast(errorMessage(e), "error"); }
  }

  private async remove(s: SnippetSummary) {
    if (!(await confirmDialog("Delete snippet?", `“${s.name}” will be removed from your collection. This cannot be undone.`, "Delete", true))) return;
    try { await backend.deleteSnippet(s.id); toast("Snippet deleted"); this.refresh(); }
    catch (e) { toast(errorMessage(e), "error"); }
  }

  private async importFiles() {
    try {
      const res = await backend.importSnippets();
      if (res?.length) { toast(`Imported ${res.length} file${res.length > 1 ? "s" : ""}. Nothing was run.`, "success"); this.refresh(); }
    } catch (e) {
      toast(errorMessage(e), "error", 6000);
      this.refresh();
    }
  }
}
