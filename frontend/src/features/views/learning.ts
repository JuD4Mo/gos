import { h, clear } from "../../components/dom";
import { icon } from "../../components/icons";
import { ornament, sprig } from "../../components/art";
import type { Category, Example } from "../../services/backend";

/** Drops the "INTENTIONALLY BROKEN:" prefix (shown as a flag instead) and re-capitalises. */
export function cleanSummary(s: string): string {
  const t = s.replace(/^INTENTIONALLY BROKEN:\s*/, "");
  return t.charAt(0).toUpperCase() + t.slice(1);
}

const outcomeLabel: Record<Example["outcome"], string> = {
  success: "", deadlock: "Deadlock", panic: "Panics", race: "Data race", leak: "Leaks goroutines",
};

/** The editorial library of built-in examples. */
export class LearningView {
  readonly el: HTMLElement;
  private list: HTMLElement;
  private search: HTMLInputElement;
  private filterLevel = "";
  private catalog: Category[] = [];
  private pendingConcept = "";

  constructor(private open: (ex: Example) => void, private preview: (ex: Example) => void) {
    this.search = h("input", { class: "input", type: "search", placeholder: "Search concepts — select, mutex, context…", "aria-label": "Search examples" });
    this.search.addEventListener("input", () => this.render());
    const level = (id: string, label: string) => h("button", {
      class: "chip", "aria-pressed": id === "" ? "true" : "false", "data-level": id,
      onclick: (e: Event) => {
        this.filterLevel = id;
        (e.currentTarget as HTMLElement).parentElement!.querySelectorAll(".chip").forEach((c) =>
          c.setAttribute("aria-pressed", String((c as HTMLElement).dataset.level === id)));
        this.render();
      },
    }, label);
    this.list = h("div", { class: "lib-list" });
    this.el = h("section", { class: "view view-page view-learning", "aria-label": "Learning library" },
      h("div", { class: "page" },
        h("header", { class: "page-head editorial" },
          h("div", {},
            h("p", { class: "kicker" }, "Learn · Side B"),
            h("h1", {}, "Liner notes for ", h("em", {}, "concurrent"), " Go"),
            h("p", { class: "lede" }, "Small, runnable programs organised by concept. Load one into the editor, run it, break it, read what the runtime tells you. The originals stay untouched."),
          ),
          h("div", { class: "page-art" })),
        h("div", { class: "toolbar-row" },
          h("div", { class: "input-icon grow" }, icon("search", 14), this.search),
          h("div", { class: "chips" }, level("", "All levels"), level("beginner", "Beginner"), level("intermediate", "Intermediate"), level("advanced", "Advanced"))),
        this.list));
    (this.el.querySelector(".page-art") as HTMLElement).innerHTML = sprig();
  }

  setCatalog(c: Category[]) { this.catalog = c; this.render(); }

  /** Called from the sidebar's concept shortcuts. */
  focusConcept(concept: string) {
    this.search.value = concept;
    this.pendingConcept = concept;
    this.render();
  }

  focusSearch() { this.search.focus(); }

  private render() {
    clear(this.list);
    const q = this.search.value.trim().toLowerCase();
    let total = 0;
    for (const cat of this.catalog) {
      const items = cat.examples.filter((ex) =>
        (!this.filterLevel || ex.level === this.filterLevel) &&
        (!q || `${ex.title} ${ex.concept} ${ex.summary} ${cat.title}`.toLowerCase().includes(q)));
      if (!items.length) continue;
      total += items.length;
      const problems = cat.id.includes("problems");
      this.list.appendChild(h("section", { class: `lib-cat${problems ? " lib-problems" : ""}` },
        h("div", { class: "lib-cat-head" },
          h("span", { class: "lib-num" }, cat.id.slice(0, 2)),
          h("div", {}, h("h2", {}, cat.title), h("p", {}, cat.blurb)),
          h("span", { class: "lib-count" }, `${items.length} ${items.length === 1 ? "track" : "tracks"}`)),
        h("div", { class: "lib-sep" }),
        h("ol", { class: "lib-items" }, ...items.map((ex, i) => this.item(ex, i)))));
    }
    this.list.querySelectorAll(".lib-sep").forEach((s) => ((s as HTMLElement).innerHTML = ornament()));
    if (!total) {
      this.list.appendChild(h("div", { class: "empty" },
        h("div", { class: "empty-art", innerHTML: sprig() }),
        h("p", {}, "No examples match that search."), h("small", {}, "Try a concept like “channel” or “deadlock”.")));
    }
    if (this.pendingConcept) {
      this.pendingConcept = "";
      this.list.querySelector<HTMLElement>(".lib-item button")?.focus();
    }
  }

  private item(ex: Example, i: number) {
    return h("li", { class: "lib-item" },
      h("button", { class: "lib-open", onclick: () => this.open(ex), title: "Load a copy into the editor" },
        h("span", { class: "lib-track" }, String(i + 1).padStart(2, "0")),
        h("span", { class: "lib-body" },
          h("span", { class: "lib-title" }, ex.title,
            ex.problematic ? h("span", { class: "flag" }, icon("warning", 12), outcomeLabel[ex.outcome] || "Intentionally broken") : null),
          h("span", { class: "lib-summary" }, cleanSummary(ex.summary))),
        h("span", { class: `level level-${ex.level}`, title: `Difficulty: ${ex.level}` }, h("i"), h("i"), h("i"), h("span", { class: "sr-only" }, ex.level))),
      h("button", { class: "icon-btn sm lib-peek", title: "What to expect", "aria-label": `About ${ex.title}`, onclick: () => this.preview(ex) }, icon("info", 15)));
  }
}
