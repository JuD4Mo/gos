import { h, clear, kbd } from "../../components/dom";
import { icon, type IconName } from "../../components/icons";

export interface Command {
  id: string;
  title: string;
  group: string;
  icon?: IconName;
  keys?: string;
  enabled?: () => boolean;
  run: () => void;
}

/** Ctrl+Shift+P: fuzzy-ish command search over every app action and example. */
export function openPalette(commands: Command[]) {
  if (document.querySelector(".palette")) return;
  const input = h("input", { class: "input", placeholder: "Type a command or an example…", "aria-label": "Command", role: "combobox", "aria-expanded": "true", "aria-controls": "palette-list" });
  const list = h("ul", { id: "palette-list", role: "listbox" });
  const overlay = h("div", { class: "overlay", onmousedown: (e: Event) => { if (e.target === overlay) close(); } },
    h("div", { class: "palette" }, input, list));
  let shown: Command[] = [];
  let sel = 0;
  const previous = document.activeElement as HTMLElement | null;

  const score = (title: string, q: string) => {
    const t = title.toLowerCase();
    if (!q) return 1;
    if (t.startsWith(q)) return 3;
    if (t.includes(q)) return 2;
    // subsequence match
    let i = 0;
    for (const ch of t) if (ch === q[i]) i++;
    return i === q.length ? 1 : 0;
  };

  const render = () => {
    const q = input.value.trim().toLowerCase();
    shown = commands
      .filter((c) => c.enabled?.() ?? true)
      .map((c) => ({ c, s: score(`${c.group} ${c.title}`, q) + score(c.title, q) }))
      .filter((x) => x.s > 0)
      .sort((a, b) => b.s - a.s)
      .slice(0, 60)
      .map((x) => x.c);
    sel = Math.min(sel, Math.max(0, shown.length - 1));
    clear(list);
    shown.forEach((c, i) => {
      const li = h("li", { role: "option", "aria-selected": String(i === sel), onmousemove: () => { if (sel !== i) { sel = i; mark(); } }, onclick: () => exec(c) },
        c.icon ? icon(c.icon, 15) : h("span", { style: "width:15px" }), h("span", {}, c.title),
        h("span", { class: "group" }, c.group), c.keys ? kbd(c.keys) : null);
      list.appendChild(li);
    });
    if (!shown.length) list.appendChild(h("li", { "aria-disabled": "true" }, "No matching commands"));
  };
  const mark = () => list.querySelectorAll("li").forEach((li, i) => {
    li.setAttribute("aria-selected", String(i === sel));
    if (i === sel) li.scrollIntoView({ block: "nearest" });
  });
  const exec = (c: Command) => { close(); window.setTimeout(c.run, 0); };
  function close() {
    overlay.remove();
    previous?.focus?.();
  }
  input.addEventListener("input", () => { sel = 0; render(); });
  input.addEventListener("keydown", (e) => {
    if (e.key === "ArrowDown") { e.preventDefault(); sel = Math.min(sel + 1, shown.length - 1); mark(); }
    if (e.key === "ArrowUp") { e.preventDefault(); sel = Math.max(sel - 1, 0); mark(); }
    if (e.key === "Enter") { e.preventDefault(); if (shown[sel]) exec(shown[sel]); }
    if (e.key === "Escape") { e.preventDefault(); close(); }
  });
  document.body.appendChild(overlay);
  render();
  requestAnimationFrame(() => { overlay.classList.add("in"); input.focus(); });
}
