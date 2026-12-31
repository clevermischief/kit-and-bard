import { pageScroller } from "./page-scroll";

interface Gestures {
  start: (id: string) => boolean;
  drag: (id: string) => void;
}
function idAt(target: EventTarget | null): string | undefined {
  return target instanceof Element
    ? target.closest<HTMLElement>("[data-card-id]")?.dataset["cardId"]
    : undefined;
}

interface GestureListeners {
  down: (event: PointerEvent) => void;
  move: (event: PointerEvent) => void;
  up: (event: PointerEvent) => void;
  click: (event: MouseEvent) => void;
  touchMove: (event: TouchEvent) => void;
  menu: (event: MouseEvent) => void;
  finish: () => void;
}

function attachListeners(root: HTMLElement, listeners: GestureListeners): () => void {
  root.addEventListener("pointerdown", listeners.down);
  window.addEventListener("pointermove", listeners.move, { passive: false });
  window.addEventListener("pointerup", listeners.up);
  window.addEventListener("pointercancel", listeners.up);
  root.addEventListener("click", listeners.click, true);
  root.addEventListener("touchmove", listeners.touchMove, { passive: false });
  root.addEventListener("contextmenu", listeners.menu);
  return () => {
    listeners.finish();
    root.removeEventListener("pointerdown", listeners.down);
    window.removeEventListener("pointermove", listeners.move);
    window.removeEventListener("pointerup", listeners.up);
    window.removeEventListener("pointercancel", listeners.up);
    root.removeEventListener("click", listeners.click, true);
    root.removeEventListener("touchmove", listeners.touchMove);
    root.removeEventListener("contextmenu", listeners.menu);
  };
}

// Normal touch scrolling cancels the hold before it can enter selection.
export function selectionGestures(root: HTMLElement, handlers: Gestures): () => void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  let active = false,
    pointer = -1,
    x = 0,
    y = 0,
    startX = 0,
    startY = 0,
    suppressUntil = 0,
    frame = 0;
  const dragAt = () => {
    const id = idAt(document.elementFromPoint(x, y));
    if (id) handlers.drag(id);
  };
  const scroll = () => {
    if (!active) return;
    const speed = y < 60 ? -12 : y > innerHeight - 60 ? 12 : 0;
    if (speed) {
      pageScroller().scrollBy(0, speed);
      dragAt();
    }
    frame = requestAnimationFrame(scroll);
  };
  const finish = () => {
    clearTimeout(timer);
    cancelAnimationFrame(frame);
    if (active) suppressUntil = performance.now() + 600;
    active = false;
    pointer = -1;
  };
  const down = (event: PointerEvent) => {
    if (
      event.pointerType !== "touch" ||
      !event.isPrimary ||
      !(event.target instanceof Element) ||
      !event.target.closest(".cover-button")
    )
      return;
    finish();
    const id = idAt(event.target);
    if (!id) return;
    pointer = event.pointerId;
    x = startX = event.clientX;
    y = startY = event.clientY;
    timer = setTimeout(() => {
      active = handlers.start(id);
      if (active) frame = requestAnimationFrame(scroll);
    }, 450);
  };
  const move = (event: PointerEvent) => {
    if (event.pointerId !== pointer) return;
    x = event.clientX;
    y = event.clientY;
    if (!active) {
      if (Math.hypot(x - startX, y - startY) > 10) finish();
      return;
    }
    if (event.cancelable) event.preventDefault();
    dragAt();
  };
  const up = (event: PointerEvent) => {
    if (event.pointerId === pointer) finish();
  };
  const click = (event: MouseEvent) => {
    if (active || performance.now() < suppressUntil) {
      event.preventDefault();
      event.stopImmediatePropagation();
    }
  };
  const touchMove = (event: TouchEvent) => {
    if (active && event.cancelable) event.preventDefault();
  };
  const menu = (event: MouseEvent) => {
    if (active || performance.now() < suppressUntil) event.preventDefault();
  };
  return attachListeners(root, { down, move, up, click, touchMove, menu, finish });
}
