// A draggable divider. It reports a value via onMove and supports the
// keyboard (arrow keys) so resizing is accessible.
export function makeSplitter(el: HTMLElement, opts: {
  axis: "x" | "y";
  onStart?: () => void;
  onMove: (clientPos: number) => void;
  onEnd?: () => void;
  onKey?: (delta: number) => void;
}) {
  el.setAttribute("role", "separator");
  el.setAttribute("tabindex", "0");
  el.setAttribute("aria-orientation", opts.axis === "x" ? "vertical" : "horizontal");
  el.addEventListener("pointerdown", (e) => {
    e.preventDefault();
    el.setPointerCapture(e.pointerId);
    el.classList.add("dragging");
    document.body.classList.add(opts.axis === "x" ? "resizing-x" : "resizing-y");
    opts.onStart?.();
    const move = (ev: PointerEvent) => opts.onMove(opts.axis === "x" ? ev.clientX : ev.clientY);
    const up = () => {
      el.classList.remove("dragging");
      document.body.classList.remove("resizing-x", "resizing-y");
      el.removeEventListener("pointermove", move);
      el.removeEventListener("pointerup", up);
      el.removeEventListener("pointercancel", up);
      opts.onEnd?.();
    };
    el.addEventListener("pointermove", move);
    el.addEventListener("pointerup", up);
    el.addEventListener("pointercancel", up);
  });
  el.addEventListener("keydown", (e) => {
    const step = e.shiftKey ? 48 : 16;
    const back = opts.axis === "x" ? "ArrowLeft" : "ArrowUp";
    const fwd = opts.axis === "x" ? "ArrowRight" : "ArrowDown";
    if (e.key === back) { e.preventDefault(); opts.onKey?.(-step); opts.onEnd?.(); }
    if (e.key === fwd) { e.preventDefault(); opts.onKey?.(step); opts.onEnd?.(); }
  });
}
