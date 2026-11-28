import { h } from "./dom";
import { icon } from "./icons";

export interface DialogOptions {
  title: string;
  body: Node | string;
  confirm?: string;
  cancel?: string | null;
  danger?: boolean;
  wide?: boolean;
  /** Called on confirm; return false to keep the dialog open. */
  onConfirm?: () => boolean | void | Promise<boolean | void>;
}

/** Opens a modal dialog; resolves true when confirmed. */
export function openDialog(o: DialogOptions): Promise<boolean> {
  return new Promise((resolve) => {
    const previous = document.activeElement as HTMLElement | null;
    const close = (ok: boolean) => {
      overlay.classList.remove("in");
      window.setTimeout(() => overlay.remove(), 160);
      document.removeEventListener("keydown", onKey, true);
      previous?.focus?.();
      resolve(ok);
    };
    const confirm = async () => {
      if (o.onConfirm) {
        const r = await o.onConfirm();
        if (r === false) return;
      }
      close(true);
    };
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); close(false); }
      if (e.key === "Enter" && !(e.target instanceof HTMLTextAreaElement) && (e.ctrlKey || e.metaKey || !(e.target instanceof HTMLInputElement) || o.onConfirm)) {
        if (e.target instanceof HTMLButtonElement) return;
        e.preventDefault(); confirm();
      }
    };
    const okBtn = o.confirm === undefined && o.cancel === null ? null :
      h("button", { class: `btn ${o.danger ? "btn-danger" : "btn-primary"}`, onclick: confirm }, o.confirm ?? "OK");
    const dialog = h("div", { class: `dialog${o.wide ? " dialog-wide" : ""}`, role: "dialog", "aria-modal": "true", "aria-labelledby": "dlg-title" },
      h("header", { class: "dialog-head" },
        h("h2", { id: "dlg-title" }, o.title),
        h("button", { class: "icon-btn", "aria-label": "Close", onclick: () => close(false) }, icon("close", 16))),
      h("div", { class: "dialog-body" }, o.body),
      h("footer", { class: "dialog-foot" },
        o.cancel === null ? null : h("button", { class: "btn btn-ghost", onclick: () => close(false) }, o.cancel ?? "Cancel"),
        okBtn));
    const overlay = h("div", { class: "overlay", onmousedown: (e: Event) => { if (e.target === overlay) close(false); } }, dialog);
    document.body.appendChild(overlay);
    document.addEventListener("keydown", onKey, true);
    requestAnimationFrame(() => {
      overlay.classList.add("in");
      const first = dialog.querySelector<HTMLElement>("input, textarea, select") ?? okBtn;
      first?.focus();
    });
  });
}

export function confirmDialog(title: string, message: string, confirm = "Continue", danger = false) {
  return openDialog({ title, body: h("p", {}, message), confirm, danger });
}
