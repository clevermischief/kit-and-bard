import { pageScroller } from "./page-scroll";

// Loading ahead of the reader: the Library adds tiles and starts covers while they are
// still a few screens below, so scrolling never reaches a blank. The distance is measured in
// the element that actually scrolls the page (#app on phones, the window otherwise), because
// a margin on the window does not reach past a scrolling element.

export interface NearView {
  /** Calls near each time element comes within range, until the returned stop is called. */
  watch(element: Element, near: () => void): () => void;
  /** Stops watching everything. */
  stop(): void;
}

type ObserverFactory = (
  callback: IntersectionObserverCallback,
  options: IntersectionObserverInit,
) => Pick<IntersectionObserver, "observe" | "unobserve" | "disconnect">;

export interface NearEnvironment {
  scroller(): Element | null;
  observer: ObserverFactory | null;
  onResize(listener: () => void): () => void;
}

export function browserEnvironment(): NearEnvironment {
  return {
    scroller: () => {
      const scroller = pageScroller();
      return scroller instanceof Element ? scroller : null;
    },
    observer:
      typeof IntersectionObserver === "undefined"
        ? null
        : (callback, options) => new IntersectionObserver(callback, options),
    onResize: (listener) => {
      addEventListener("resize", listener);
      return () => removeEventListener("resize", listener);
    },
  };
}

export function nearView(screens: number, env: NearEnvironment = browserEnvironment()): NearView {
  const watched = new Map<Element, () => void>();
  let observer: ReturnType<ObserverFactory> | null = null,
    root: Element | null = null,
    unlisten = () => {};
  const margin = `${screens * 100}% 0px`;
  const connect = (factory: ObserverFactory) => {
    const next = env.scroller();
    if (observer && next === root) return;
    observer?.disconnect();
    root = next;
    observer = factory(
      (entries) => {
        for (const entry of entries) if (entry.isIntersecting) watched.get(entry.target)?.();
      },
      { root, rootMargin: margin },
    );
    for (const element of watched.keys()) observer.observe(element);
  };
  return {
    watch(element, near) {
      const factory = env.observer;
      if (!factory) {
        near();
        return () => {};
      }
      if (!observer) {
        connect(factory);
        unlisten = env.onResize(() => connect(factory));
      }
      watched.set(element, near);
      observer?.observe(element);
      return () => {
        watched.delete(element);
        observer?.unobserve(element);
      };
    },
    stop() {
      observer?.disconnect();
      observer = null;
      watched.clear();
      unlisten();
      unlisten = () => {};
    },
  };
}
