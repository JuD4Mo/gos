import { h } from "./dom";
import { icon, type IconName } from "./icons";

type Kind = "info" | "success" | "error" | "warning";
const icons: Record<Kind, IconName> = { info: "info", success: "success", error: "error", warning: "warning" };

let host: HTMLElement | null = null;

export function toast(message: string, kind: Kind = "info", ms = 3200) {
  if (!host) {
    host = h("div", { class: "toasts", role: "status", "aria-live": "polite" });
    document.body.appendChild(host);
  }
  const el = h("div", { class: `toast toast-${kind}` }, icon(icons[kind], 16), h("span", {}, message));
  host.appendChild(el);
  requestAnimationFrame(() => el.classList.add("in"));
  window.setTimeout(() => {
    el.classList.remove("in");
    el.addEventListener("transitionend", () => el.remove(), { once: true });
    window.setTimeout(() => el.remove(), 400);
  }, ms);
}
