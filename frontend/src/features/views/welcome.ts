import { h, kbd } from "../../components/dom";
import { icon } from "../../components/icons";
import { bouquet, logo } from "../../components/art";

export interface WelcomeActions {
  start(): void;
  continueLast(): void;
  examples(): void;
  snippets(): void;
}

/**
 * The record-sleeve welcome screen: the one place where the Her's-inspired
 * art direction takes the lead.
 */
export function welcomeScreen(a: WelcomeActions, hasPrevious: boolean): HTMLElement {
  const close = (fn: () => void) => () => { dismiss(); fn(); };
  const action = (n: string, label: string, hint: string, fn: () => void, primary = false) =>
    h("button", { class: `w-action${primary ? " primary" : ""}`, onclick: close(fn) },
      h("span", { class: "w-n" }, n), h("span", { class: "w-label" }, label), h("span", { class: "w-hint" }, hint));

  const el = h("div", { class: "welcome", role: "dialog", "aria-modal": "true", "aria-label": "Welcome to Go's" },
    h("div", { class: "w-sleeve" },
      h("div", { class: "w-text" },
        h("p", { class: "w-cat" }, "GO'S · LP-001 · ", h("span", {}, "Side A: Write · Run — Side B: Experiment · Repeat")),
        h("div", { class: "w-logo" }),
        h("h1", { class: "w-tagline" }, "A little space for ", h("em", {}, "Go"), "."),
        h("p", { class: "w-second" }, "Make mistakes. Stay curious. Keep going."),
        h("div", { class: "w-actions" },
          action("A1", "Start coding", "A fresh experiment", a.start, !hasPrevious),
          hasPrevious ? action("A2", "Continue last experiment", "Right where you left it", a.continueLast, true) : null,
          action(hasPrevious ? "B1" : "A2", "Explore examples", "Goroutines, channels, context…", a.examples),
          action(hasPrevious ? "B2" : "B1", "Browse snippets", "Your personal collection", a.snippets)),
        h("p", { class: "w-foot" }, kbd("Mod+Enter"), " run · ", kbd("Mod+Shift+P"), " commands · ", kbd("Esc"), " close")),
      h("div", { class: "w-art" }),
      h("button", { class: "icon-btn w-close", "aria-label": "Close welcome", onclick: close(a.continueLast) }, icon("close", 18))));
  (el.querySelector(".w-logo") as HTMLElement).innerHTML = logo({ animate: true, title: true });
  (el.querySelector(".w-art") as HTMLElement).innerHTML = bouquet();

  const onKey = (e: KeyboardEvent) => { if (e.key === "Escape") { e.preventDefault(); close(a.continueLast)(); } };
  document.addEventListener("keydown", onKey, true);
  function dismiss() {
    document.removeEventListener("keydown", onKey, true);
    el.classList.add("out");
    window.setTimeout(() => el.remove(), 260);
  }
  requestAnimationFrame(() => {
    el.classList.add("in");
    el.querySelector<HTMLButtonElement>(".w-action.primary")?.focus();
  });
  return el;
}
