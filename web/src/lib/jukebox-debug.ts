// ?debug=input on a jukebox address: a small panel listing the last pointer, touch,
// mouse, click and scroll events and any script errors, so a kiosk browser that ignores
// touches can be diagnosed on the screen itself. Event names only; never what was tapped.

const KINDS = [
  "pointerdown",
  "pointerup",
  "pointercancel",
  "touchstart",
  "touchend",
  "touchcancel",
  "mousedown",
  "mouseup",
  "click",
  "wheel",
  "scroll",
];

export function pageDebug(search: string): boolean {
  return new URLSearchParams(search).get("debug") === "input";
}

export function showInputDebug(doc: Document): void {
  const panel = doc.createElement("pre");
  panel.setAttribute("aria-hidden", "true");
  panel.style.cssText =
    "position:fixed;right:4px;bottom:4px;z-index:2147483647;margin:0;padding:6px 8px;max-width:22rem;font:11px/1.35 monospace;" +
    "background:rgba(0,0,0,.78);color:#fff;border-radius:6px;pointer-events:none;white-space:pre-wrap";
  const lines: string[] = [];
  const add = (line: string) => {
    lines.unshift(`${new Date().toISOString().slice(17, 23)} ${line}`);
    lines.length = Math.min(lines.length, 14);
    panel.textContent = lines.join("\n");
  };
  add(
    `touch points ${navigator.maxTouchPoints}, pointer events ${"PointerEvent" in globalThis}, touch events ${"ontouchstart" in globalThis}`,
  );
  for (const kind of KINDS) {
    doc.addEventListener(
      kind,
      (event) => {
        const where =
          event.target instanceof Element
            ? event.target.tagName.toLowerCase() +
              (event.target.classList[0] ? "." + event.target.classList[0] : "")
            : "";
        const type = event instanceof PointerEvent ? ` ${event.pointerType}` : "";
        add(`${kind}${type}${event.defaultPrevented ? " prevented" : ""} ${where}`);
      },
      { capture: true, passive: true },
    );
  }
  globalThis.addEventListener("error", (event) => add(`error ${event.message}`));
  globalThis.addEventListener("unhandledrejection", (event) =>
    add(`rejection ${String(event.reason)}`),
  );
  doc.body.append(panel);
}
